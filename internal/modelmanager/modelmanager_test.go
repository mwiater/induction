package modelmanager

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type fakeHub struct{ searches map[string][]SearchResult }

func (f fakeHub) Search(_ context.Context, _ string, _ int, provider string) ([]SearchResult, error) {
	return f.searches[provider], nil
}
func (fakeHub) ListFiles(context.Context, string) (string, []ModelFile, error) {
	return "sha", nil, nil
}

func TestRankPreferredAndDeduplicate(t *testing.T) {
	client := fakeHub{map[string][]SearchResult{"": {{ID: "other/x", Provider: "other"}, {ID: "acme/a", Provider: "acme"}}, "acme": {{ID: "acme/a", Provider: "acme"}, {ID: "acme/b", Provider: "acme"}}}}
	got, err := SearchRanked(context.Background(), client, "x", 3, []string{"acme"})
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{got[0].ID, got[1].ID, got[2].ID}
	if !reflect.DeepEqual(ids, []string{"acme/a", "acme/b", "other/x"}) {
		t.Fatalf("unexpected ranking: %v", ids)
	}
}

func TestDestinationConfinement(t *testing.T) {
	base := t.TempDir()
	if _, err := ResolveDestination(base, "org/repo", "../escape.gguf"); err == nil {
		t.Fatal("expected traversal rejection")
	}
	destination, err := ResolveDestination(base, "org/repo", "nested/model.gguf")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(destination.Directory) != filepath.Join(base, "org") {
		t.Fatalf("unexpected destination: %+v", destination)
	}
}

func TestFilterAndShardSet(t *testing.T) {
	files := []ModelFile{{Path: "readme.md"}, {Path: "model-Q5_K_M.gguf", Quantization: "Q5_K_M"}, {Path: "model-Q4_K_M.gguf", Quantization: "Q4_K_M"}}
	got := FilterFiles(files, nil, nil, []string{"Q4_K_M"}, false)
	if len(got) != 2 || got[0].Path != "model-Q4_K_M.gguf" {
		t.Fatalf("unexpected filter: %+v", got)
	}
	shards := []ModelFile{{Path: "model-00002-of-00002.gguf"}, {Path: "model-00001-of-00002.gguf"}}
	stem, set, err := ShardSet(shards[0], shards)
	if err != nil || stem != "model.gguf" || set[0].Path != "model-00001-of-00002.gguf" {
		t.Fatalf("unexpected shard set %q %+v %v", stem, set, err)
	}
}

func TestPrioritizeShard(t *testing.T) {
	shards := []ModelFile{{Path: "model-00001-of-00002.gguf"}, {Path: "model-00002-of-00002.gguf"}}
	got := prioritizeShard(shards[1], shards)
	if len(got) != 2 || got[0].Path != shards[1].Path || got[1].Path != shards[0].Path {
		t.Fatalf("unexpected shard order: %+v", got)
	}
	if shards[0].Path != "model-00001-of-00002.gguf" {
		t.Fatal("prioritizeShard mutated its input")
	}
}

func TestManifestIndexVerifyRemove(t *testing.T) {
	base := t.TempDir()
	destination, err := ResolveDestination(base, "org/repo", "model.gguf")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(destination.Directory, 0o755); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(destination.Artifact, []byte("model"), 0o644); err != nil {
		t.Fatal(err)
	}
	hash, err := HashFile(context.Background(), destination.Artifact)
	if err != nil {
		t.Fatal(err)
	}
	manifest := Manifest{SchemaVersion: 1, ModelFile: "model.gguf", RepositoryID: "org/repo", Revision: "abc", DownloadURL: "https://example.invalid", DownloadedAt: time.Now(), SizeBytes: 5, SHA256: hash}
	if err = WriteManifestAtomic(destination.Manifest, manifest); err != nil {
		t.Fatal(err)
	}
	index, err := BuildInstalledIndex(base)
	if err != nil || len(index.Installations) != 1 {
		t.Fatalf("index: %+v %v", index, err)
	}
	verification, err := Verify(context.Background(), index.Installations[0])
	if err != nil || verification.Status != "VERIFIED" {
		t.Fatalf("verify: %+v %v", verification, err)
	}
	if err = RemoveInstallation(base, index.Installations[0]); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(destination.Artifact); !os.IsNotExist(err) {
		t.Fatalf("artifact still exists: %v", err)
	}
}

func TestFindInstallationMatchesNestedShardedModel(t *testing.T) {
	base := t.TempDir()
	repository := "org/repo"
	files := []ManifestFile{
		{ModelFile: "nested/model-00001-of-00002.gguf", SizeBytes: 6, SHA256: ""},
		{ModelFile: "nested/model-00002-of-00002.gguf", SizeBytes: 6, SHA256: ""},
	}
	for i := range files {
		destination, err := ResolveDestination(base, repository, files[i].ModelFile)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(destination.Artifact), 0o755); err != nil {
			t.Fatal(err)
		}
		payload := []byte("part-" + string(rune('1'+i)))
		if err := os.WriteFile(destination.Artifact, payload, 0o644); err != nil {
			t.Fatal(err)
		}
		files[i].SHA256, err = HashFile(context.Background(), destination.Artifact)
		if err != nil {
			t.Fatal(err)
		}
	}
	stem, _, err := ShardSet(ModelFile{Path: files[0].ModelFile}, []ModelFile{{Path: files[0].ModelFile, Size: files[0].SizeBytes}, {Path: files[1].ModelFile, Size: files[1].SizeBytes}})
	if err != nil {
		t.Fatal(err)
	}
	manifestDestination, err := ResolveDestination(base, repository, stem)
	if err != nil {
		t.Fatal(err)
	}
	manifest := Manifest{SchemaVersion: 2, RepositoryID: repository, Revision: "abc", Files: files}
	if err := WriteManifestAtomic(manifestDestination.Artifact+".json", manifest); err != nil {
		t.Fatal(err)
	}
	index, err := BuildInstalledIndex(base)
	if err != nil || len(index.Installations) != 1 {
		t.Fatalf("index: %+v %v", index, err)
	}
	if _, err := FindInstallation(index, repository+"/"+stem); err != nil {
		t.Fatalf("logical nested model lookup failed: %v", err)
	}
	if _, err := FindInstallation(index, repository+"/"+files[0].ModelFile); err != nil {
		t.Fatalf("nested shard lookup failed: %v", err)
	}
	verification, err := Verify(context.Background(), index.Installations[0])
	if err != nil || verification.Status != "VERIFIED" || len(verification.Files) != 2 || verification.Files[0].ActualSHA256 == "" {
		t.Fatalf("nested shard verification: %+v %v", verification, err)
	}
}

func TestCollapseShardInstallations(t *testing.T) {
	aggregate := Installation{Manifest: Manifest{SchemaVersion: 2, RepositoryID: "org/model", Files: []ManifestFile{{ModelFile: "model-00001-of-00002.gguf"}, {ModelFile: "model-00002-of-00002.gguf"}}}}
	shard := Installation{Manifest: Manifest{SchemaVersion: 1, RepositoryID: "org/model", ModelFile: "model-00001-of-00002.gguf"}}
	other := Installation{Manifest: Manifest{SchemaVersion: 1, RepositoryID: "org/model", ModelFile: "mmproj-model.gguf"}}
	got := collapseShardInstallations([]Installation{shard, aggregate, other})
	if len(got) != 2 || got[0].Manifest.SchemaVersion != 2 || got[1].Manifest.ModelFile != "mmproj-model.gguf" {
		t.Fatalf("unexpected collapsed installations: %+v", got)
	}
}

func TestFitBoundaries(t *testing.T) {
	if got := EstimateFit(70, 100, 0, 0).Classification; got != FitLikely {
		t.Fatal(got)
	}
	if got := EstimateFit(95, 100, 0, 0).Classification; got != FitMarginal {
		t.Fatal(got)
	}
	if got := EstimateFit(101, 100, 0, 0).Classification; got != FitTooLarge {
		t.Fatal(got)
	}
	if got := EstimateFit(0, 100, 0, 0).Classification; got != FitUnknown {
		t.Fatal(got)
	}
}

func TestParseByteSizeAndCheckUpdate(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  int64
	}{
		{"1KB", 1000}, {"2MiB", 2 << 20}, {"1.5GB", 1500000000},
	} {
		got, err := ParseByteSize(tc.input)
		if err != nil || got != tc.want {
			t.Errorf("ParseByteSize(%q) = %d, %v; want %d", tc.input, got, err, tc.want)
		}
	}
	for _, input := range []string{"12", "bad", "-1GB"} {
		if _, err := ParseByteSize(input); err == nil {
			t.Errorf("ParseByteSize(%q) unexpectedly succeeded", input)
		}
	}
	installation := Installation{Manifest: Manifest{RepositoryID: "acme/model", ModelFile: "model.gguf", Revision: "old"}}
	if got := CheckUpdate(installation, "", nil); got != UpdateUnknown {
		t.Errorf("empty revision state = %q", got)
	}
	if got := CheckUpdate(installation, "new", nil); got != RemoteMissing {
		t.Errorf("missing file state = %q", got)
	}
	files := []ModelFile{{Path: "model.gguf"}}
	if got := CheckUpdate(installation, "old", files); got != Current {
		t.Errorf("current state = %q", got)
	}
	if got := CheckUpdate(installation, "new", files); got != UpdateAvailable {
		t.Errorf("update state = %q", got)
	}
}

func TestInstalledIndexLookups(t *testing.T) {
	index := InstalledIndex{Installations: []Installation{{Manifest: Manifest{RepositoryID: "acme/model", ModelFile: "model.gguf", Revision: "rev"}}}}
	if index.RepositoryCount("acme/model") != 1 || index.RepositoryCount("other/model") != 0 {
		t.Fatalf("unexpected repository counts")
	}
	if index.FileState(t.TempDir(), "acme/model", "model.gguf", "rev") != FileInstalled {
		t.Fatal("expected installed file")
	}
	if index.FileState(t.TempDir(), "acme/model", "model.gguf", "other") != FileDifferentRevision {
		t.Fatal("expected different revision")
	}
	sharded := InstalledIndex{Installations: []Installation{{Manifest: Manifest{
		SchemaVersion: 2, RepositoryID: "acme/sharded", Revision: "rev",
		Files: []ManifestFile{{ModelFile: "model-00001-of-00002.gguf"}, {ModelFile: "model-00002-of-00002.gguf"}},
	}}}}
	if sharded.FileState(t.TempDir(), "acme/sharded", "model-00002-of-00002.gguf", "rev") != FileInstalled {
		t.Fatal("expected shard to be installed")
	}
}

func TestOldHFModelsCommandFallsBackToHubAPI(t *testing.T) {
	hf := filepath.Join(t.TempDir(), "hf")
	script := "#!/bin/sh\necho \"hf: error: invalid choice: 'models'\" >&2\nexit 2\n"
	if err := os.WriteFile(hf, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	client := &HFCLIClient{Path: hf, APIBaseURL: "https://hub.test", HTTPClient: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		body := `[{"id":"acme/model","sha":"abc","downloads":3}]`
		if request.URL.Path == "/api/models/acme/model" {
			body = `{"id":"acme/model","sha":"abc","siblings":[{"rfilename":"model.gguf","size":5}]}`
		}
		return &http.Response{StatusCode: 200, Status: "200 OK", Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}}
	results, err := client.Search(context.Background(), "model", 1, "")
	if err != nil || len(results) != 1 || results[0].ID != "acme/model" {
		t.Fatalf("search fallback: %+v %v", results, err)
	}
	revision, files, err := client.ListFiles(context.Background(), "acme/model")
	if err != nil || revision != "abc" || len(files) != 1 || files[0].Path != "model.gguf" {
		t.Fatalf("files fallback: %q %+v %v", revision, files, err)
	}
}

func TestModelInfoUsesCLIExpansionsAndConfiguredToken(t *testing.T) {
	hf := filepath.Join(t.TempDir(), "hf")
	script := "#!/bin/sh\n" +
		"[ \"$1\" = models ] && [ \"$2\" = info ] && [ \"$3\" = acme/model ] && [ \"$4\" = --expand ] && [ \"$5\" = evalResults,cardData ] && [ \"$6\" = --format ] && [ \"$7\" = json ] && [ \"$HF_TOKEN\" = configured-token ] || exit 2\n" +
		"printf '%s' '{\"id\":\"acme/model\",\"evalResults\":[{\"value\":0.8}]}'\n"
	if err := os.WriteFile(hf, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	client := &HFCLIClient{Path: hf, Token: "configured-token", APIBaseURL: "https://hub.test", HTTPClient: &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if request.Header.Get("Authorization") != "Bearer configured-token" {
			t.Error("configured token not sent to Hub API")
		}
		body := `{"id":"acme/model","evalResults":[{"filename":".eval_results/test.yaml","data":{"dataset":{"id":"acme/task"},"value":0.8}}]}`
		return &http.Response{StatusCode: 200, Status: "200 OK", Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}}
	info, err := client.ModelInfo(context.Background(), "acme/model", []string{"evalResults", "cardData"})
	if err != nil {
		t.Fatal(err)
	}
	if info["id"] != "acme/model" {
		t.Fatalf("model info = %#v", info)
	}
}

func TestModelInfoFallsBackToDocumentedLegacyDownload(t *testing.T) {
	hf := filepath.Join(t.TempDir(), "huggingface-cli")
	script := "#!/bin/sh\n" +
		"if [ \"$1\" = models ]; then echo \"invalid choice: 'models'\" >&2; exit 2; fi\n" +
		"[ \"$1\" = download ] && [ \"$2\" = acme/model ] || exit 3\n" +
		"case \"$*\" in *\".eval_results/*\"*) ;; *) exit 4 ;; esac\n" +
		"directory=\nwhile [ \"$#\" -gt 0 ]; do if [ \"$1\" = --local-dir ]; then shift; directory=$1; fi; shift; done\n" +
		"mkdir -p \"$directory/.eval_results\"\n" +
		"printf '%s\\n' '---' 'base_model: acme/base' 'model-index:' '  - name: acme/model' '    results:' '      - dataset:' '          name: Legacy benchmark' '        metrics:' '          - name: accuracy' '            value: 0.9' '---' > \"$directory/README.md\"\n" +
		"printf '%s\\n' '- dataset:' '    id: acme/benchmark' '  value: 0.8' > \"$directory/.eval_results/result.yaml\"\n"
	if err := os.WriteFile(hf, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	client := &HFCLIClient{Path: hf}
	info, err := client.ModelInfo(context.Background(), "acme/model", []string{"evalResults", "cardData"})
	if err != nil {
		t.Fatal(err)
	}
	if len(info["eval_results"].([]any)) != 1 || info["card_data"].(map[string]any)["base_model"] != "acme/base" {
		t.Fatalf("downloaded model metadata = %#v", info)
	}
}

func TestInteractiveRepositoryFileConfirmationFlow(t *testing.T) {
	m := NewInteractiveModel(context.Background(), fakeHub{}, InteractiveOptions{SearchResults: 10, ModelsPath: t.TempDir(), HFPath: "hf"}, "tiny")
	updated, _ := m.Update(searchCompletedMsg{query: "tiny", results: []SearchResult{{ID: "acme/model", Provider: "acme"}}})
	m = updated.(Model)
	if m.Screen != ScreenRepositories {
		t.Fatalf("screen=%v", m.Screen)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.Screen != ScreenLoadingFiles {
		t.Fatalf("screen=%v", m.Screen)
	}
	updated, _ = m.Update(filesCompletedMsg{repository: "acme/model", revision: "abc", files: []ModelFile{{Path: "model-Q4_K_M.gguf", Size: 1024}}})
	m = updated.(Model)
	if m.Screen != ScreenFiles {
		t.Fatalf("screen=%v", m.Screen)
	}
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.Screen != ScreenConfirm || !strings.Contains(m.View(), "y confirm") {
		t.Fatalf("confirmation not shown: screen=%v view=%q", m.Screen, m.View())
	}
}

func TestInstalledActionsUseListAndConfirmation(t *testing.T) {
	installation := Installation{Manifest: Manifest{SchemaVersion: 1, RepositoryID: "acme/model", ModelFile: "model.gguf", Revision: "abc"}, ArtifactPath: "/models/acme/model/model.gguf", ManifestPath: "/models/acme/model/model.gguf.json"}
	index := InstalledIndex{Installations: []Installation{installation}}
	details := NewInstalledModel(context.Background(), nil, InteractiveOptions{}, ActionDetails, index, "")
	updated, _ := details.Update(tea.KeyMsg{Type: tea.KeyEnter})
	details = updated.(InstalledModel)
	if details.screen != "details" || !strings.Contains(details.View(), "acme/model/model.gguf") {
		t.Fatalf("details screen: %q", details.View())
	}
	remove := NewInstalledModel(context.Background(), nil, InteractiveOptions{}, ActionRemove, index, "")
	updated, _ = remove.Update(tea.KeyMsg{Type: tea.KeyEnter})
	remove = updated.(InstalledModel)
	if remove.screen != "confirm" || !strings.Contains(remove.View(), "y confirm") {
		t.Fatalf("remove confirmation: %q", remove.View())
	}
	verify := NewInstalledModel(context.Background(), nil, InteractiveOptions{}, ActionVerify, index, "")
	updated, cmd := verify.Update(tea.KeyMsg{Type: tea.KeyEnter})
	verify = updated.(InstalledModel)
	if verify.screen != "working" || cmd == nil {
		t.Fatalf("verify did not start asynchronously")
	}
}

func TestHTTPDownloadReportsDownloadAndValidationProgress(t *testing.T) {
	payload := []byte("model payload")
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", ContentLength: int64(len(payload)), Body: io.NopCloser(strings.NewReader(string(payload))), Header: make(http.Header)}, nil
	})}
	base := t.TempDir()
	updates := []ProgressUpdate{}
	manifest, err := DownloadHTTP(context.Background(), client, DownloadRequest{Repository: "acme/model", File: "model.gguf", Revision: "abc", ModelsPath: base, Size: int64(len(payload))}, func(update ProgressUpdate) { updates = append(updates, update) })
	if err != nil {
		t.Fatal(err)
	}
	if manifest.SHA256 == "" {
		t.Fatal("missing SHA-256")
	}
	sawDownload, sawValidation := false, false
	for _, update := range updates {
		if update.Phase == PhaseDownloading && update.CompletedBytes == int64(len(payload)) {
			sawDownload = true
		}
		if update.Phase == PhaseValidating && update.CompletedBytes == int64(len(payload)) {
			sawValidation = true
		}
	}
	if !sawDownload || !sawValidation {
		t.Fatalf("incomplete progress: %+v", updates)
	}
	destination, _ := ResolveDestination(base, "acme/model", "model.gguf")
	if data, err := os.ReadFile(destination.Artifact); err != nil || !reflect.DeepEqual(data, payload) {
		t.Fatalf("artifact: %q %v", data, err)
	}
}

func TestHTTPDownloadSkipsVerifiedExistingArtifact(t *testing.T) {
	payload := []byte("model payload")
	requests := 0
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		requests++
		return &http.Response{StatusCode: http.StatusOK, Status: "200 OK", ContentLength: int64(len(payload)), Body: io.NopCloser(strings.NewReader(string(payload))), Header: make(http.Header)}, nil
	})}
	base := t.TempDir()
	request := DownloadRequest{Repository: "acme/model", File: "model.gguf", Revision: "abc", ModelsPath: base, Size: int64(len(payload))}
	if _, err := DownloadHTTP(context.Background(), client, request, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := DownloadHTTP(context.Background(), client, request, nil); err != nil {
		t.Fatal(err)
	}
	if requests != 1 {
		t.Fatalf("HTTP requests = %d, want 1 for a verified existing artifact", requests)
	}
}

func TestHTTPDownloadRejectsHubErrorWithoutInstallingArtifact(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusServiceUnavailable, Status: "503 Service Unavailable", Body: io.NopCloser(strings.NewReader("unavailable")), Header: make(http.Header)}, nil
	})}
	base := t.TempDir()
	_, err := DownloadHTTP(context.Background(), client, DownloadRequest{Repository: "acme/model", File: "model.gguf", Revision: "abc", ModelsPath: base, Size: 7}, nil)
	if err == nil || !strings.Contains(err.Error(), "503 Service Unavailable") {
		t.Fatalf("DownloadHTTP error = %v", err)
	}
	destination, destinationErr := ResolveDestination(base, "acme/model", "model.gguf")
	if destinationErr != nil {
		t.Fatal(destinationErr)
	}
	if _, statErr := os.Stat(destination.Artifact); !os.IsNotExist(statErr) {
		t.Fatalf("artifact was installed after failed download: %v", statErr)
	}
	if _, statErr := os.Stat(destination.Manifest); !os.IsNotExist(statErr) {
		t.Fatalf("manifest was installed after failed download: %v", statErr)
	}
}

func TestHTTPDownloadHonorsCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		return nil, context.Canceled
	})}
	_, err := DownloadHTTP(ctx, client, DownloadRequest{Repository: "acme/model", File: "model.gguf", Revision: "abc", ModelsPath: t.TempDir(), Size: 7}, nil)
	if err == nil || !strings.Contains(err.Error(), "context canceled") {
		t.Fatalf("DownloadHTTP cancellation error = %v", err)
	}
}

func TestProgressETAFormatting(t *testing.T) {
	cases := []struct {
		remaining int64
		rate      float64
		want      string
	}{{100, 0, "calculating…"}, {0, 10, "0s"}, {120, 2, "1m00s"}, {7320, 2, "1h01m"}}
	for _, test := range cases {
		if got := formatETA(test.remaining, test.rate); got != test.want {
			t.Fatalf("formatETA(%d,%f)=%q want %q", test.remaining, test.rate, got, test.want)
		}
	}
}
