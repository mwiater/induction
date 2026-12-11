// Package modelmanager provides model search, download, verification, and runtime management.
package modelmanager

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// TransferPhase identifies the stage represented by a ProgressUpdate.
// TransferPhase is an exported type in this package's public data model.
type TransferPhase string

const (
	// PhaseDownloading indicates that artifact bytes are being transferred.
	PhaseDownloading TransferPhase = "downloading"
	// PhaseValidating indicates that a downloaded artifact is being hashed.
	PhaseValidating TransferPhase = "validating"
)

// ProgressUpdate reports transfer progress for one artifact.
// ProgressUpdate is an exported type in this package's public data model.
type ProgressUpdate struct {
	// File identifies the repository-relative artifact being transferred.
	File string
	// Phase stores the value represented by this member.
	Phase TransferPhase
	// TotalBytes stores the value represented by this member.
	// CompletedBytes stores the value represented by this member.
	CompletedBytes, TotalBytes int64
}

// ProgressFunc receives download progress updates.
// ProgressFunc is an exported type in this package's public data model.
type ProgressFunc func(ProgressUpdate)

// DownloadHTTP streams one immutable Hub artifact into a same-directory
// staging file, reports byte progress, validates it, and atomically installs
// the artifact before writing its provenance manifest.
func DownloadHTTP(ctx context.Context, client *http.Client, request DownloadRequest, progress ProgressFunc) (Manifest, error) {
	progress = progressForFile(request.File, progress)
	destination, err := ResolveDestination(request.ModelsPath, request.Repository, request.File)
	if err != nil {
		return Manifest{}, err
	}
	if manifest, ok := verifiedExistingArtifact(ctx, destination, request, progress); ok {
		return manifest, nil
	}
	if !request.Overwrite {
		if fileExists(destination.Artifact) || fileExists(destination.Manifest) {
			return Manifest{}, fmt.Errorf("artifact or manifest already exists; explicit overwrite approval is required")
		}
	}
	preflight, err := CheckDisk(destination.Directory, request.Size)
	if err != nil {
		return Manifest{}, err
	}
	if !preflight.Sufficient {
		return Manifest{}, fmt.Errorf("insufficient disk space: need %d bytes, have %d", preflight.RequiredBytes, preflight.AvailableBytes)
	}
	if err := os.MkdirAll(filepath.Dir(destination.Artifact), 0o755); err != nil {
		return Manifest{}, err
	}
	url, err := DownloadURL(request.Repository, request.Revision, request.File)
	if err != nil {
		return Manifest{}, err
	}
	staging := destination.Artifact + ".part"
	completed, err := streamHubFile(ctx, client, url, staging, request.Size, request.Token, progress)
	if err != nil {
		return Manifest{}, err
	}
	if request.Size > 0 && completed != request.Size {
		return Manifest{}, fmt.Errorf("download size mismatch: expected %d bytes, received %d", request.Size, completed)
	}
	hash, err := hashFileProgress(ctx, staging, completed, progress)
	if err != nil {
		return Manifest{}, err
	}
	if err = os.Rename(staging, destination.Artifact); err != nil {
		return Manifest{}, fmt.Errorf("install downloaded artifact: %w", err)
	}
	manifest := Manifest{SchemaVersion: 1, ModelFile: filepath.ToSlash(request.File), RepositoryID: request.Repository, Revision: request.Revision, DownloadURL: url, DownloadedAt: time.Now().UTC(), SizeBytes: completed, ETag: request.ETag, LFSOID: request.LFSOID, SHA256: hash}
	if err = WriteManifestAtomic(destination.Manifest, manifest); err != nil {
		return Manifest{}, fmt.Errorf("model downloaded but manifest is incomplete: %w", err)
	}
	return manifest, nil
}

func progressForFile(file string, progress ProgressFunc) ProgressFunc {
	if progress == nil {
		return nil
	}
	return func(update ProgressUpdate) {
		update.File = file
		progress(update)
	}
}

// verifiedExistingArtifact returns a completed installation only when its
// manifest describes this exact request and its recorded digest still
// matches the artifact. A mismatched or incomplete installation falls through
// to the normal download/resume path.
func verifiedExistingArtifact(ctx context.Context, destination Destination, request DownloadRequest, progress ProgressFunc) (Manifest, bool) {
	data, err := os.ReadFile(destination.Manifest)
	if err != nil {
		return Manifest{}, false
	}
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil || manifest.SchemaVersion != 1 || manifest.ModelFile != filepath.ToSlash(request.File) || manifest.RepositoryID != request.Repository || manifest.Revision != request.Revision || manifest.SHA256 == "" {
		return Manifest{}, false
	}
	if request.Size > 0 && manifest.SizeBytes != request.Size {
		return Manifest{}, false
	}
	if request.ETag != "" && manifest.ETag != request.ETag {
		return Manifest{}, false
	}
	if request.LFSOID != "" && manifest.LFSOID != request.LFSOID {
		return Manifest{}, false
	}
	info, err := os.Stat(destination.Artifact)
	if err != nil || info.Size() != manifest.SizeBytes {
		return Manifest{}, false
	}
	actual, err := hashFileProgress(ctx, destination.Artifact, info.Size(), progress)
	if err != nil || !strings.EqualFold(actual, manifest.SHA256) {
		return Manifest{}, false
	}
	return manifest, true
}

// DownloadMultiHTTP applies the same measured transfer and validation path to
// every shard and then writes one schema-v2 logical-installation manifest.
func DownloadMultiHTTP(ctx context.Context, client *http.Client, modelsPath, repository, revision string, files []ModelFile, overwrite bool, progress ProgressFunc, configuredToken ...string) (Manifest, string, error) {
	if len(files) < 2 {
		return Manifest{}, "", fmt.Errorf("multiple shards are required")
	}
	stem, set, err := ShardSet(files[0], files)
	if err != nil {
		return Manifest{}, "", err
	}
	logical, err := ResolveDestination(modelsPath, repository, stem)
	if err != nil {
		return Manifest{}, "", err
	}
	manifestPath := logical.Artifact + ".json"
	if manifest, ok := verifiedExistingShardSet(ctx, manifestPath, modelsPath, repository, revision, set, progress); ok {
		return manifest, manifestPath, nil
	}
	var aggregate int64
	for _, file := range set {
		aggregate += file.Size
	}
	preflight, err := CheckDisk(logical.Directory, aggregate)
	if err != nil {
		return Manifest{}, "", err
	}
	if !preflight.Sufficient {
		return Manifest{}, "", fmt.Errorf("insufficient disk space for shard set: need %d bytes, have %d", preflight.RequiredBytes, preflight.AvailableBytes)
	}
	manifest := Manifest{SchemaVersion: 2, RepositoryID: repository, Revision: revision, DownloadedAt: time.Now().UTC()}
	singleManifests := make([]string, 0, len(set))
	token := ""
	if len(configuredToken) > 0 {
		token = configuredToken[0]
	}
	for _, file := range set {
		installed, err := DownloadHTTP(ctx, client, DownloadRequest{Repository: repository, File: file.Path, Revision: revision, ModelsPath: modelsPath, Size: file.Size, ETag: file.ETag, LFSOID: file.LFSOID, Overwrite: overwrite, Token: token}, progress)
		if err != nil {
			return Manifest{}, "", err
		}
		manifest.Files = append(manifest.Files, ManifestFile{ModelFile: installed.ModelFile, DownloadURL: installed.DownloadURL, SizeBytes: installed.SizeBytes, SHA256: installed.SHA256, ETag: installed.ETag, LFSOID: installed.LFSOID})
		destination, _ := ResolveDestination(modelsPath, repository, file.Path)
		singleManifests = append(singleManifests, destination.Manifest)
	}
	if err := WriteManifestAtomic(manifestPath, manifest); err != nil {
		return Manifest{}, "", err
	}
	for _, path := range singleManifests {
		if path != manifestPath {
			_ = os.Remove(path)
		}
	}
	return manifest, manifestPath, nil
}

func verifiedExistingShardSet(ctx context.Context, manifestPath, modelsPath, repository, revision string, files []ModelFile, progress ProgressFunc) (Manifest, bool) {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return Manifest{}, false
	}
	var manifest Manifest
	if err := json.Unmarshal(data, &manifest); err != nil || manifest.SchemaVersion != 2 || manifest.RepositoryID != repository || manifest.Revision != revision || len(manifest.Files) != len(files) {
		return Manifest{}, false
	}
	byPath := make(map[string]ManifestFile, len(manifest.Files))
	for _, file := range manifest.Files {
		byPath[file.ModelFile] = file
	}
	for _, file := range files {
		recorded, ok := byPath[file.Path]
		if !ok || recorded.SHA256 == "" || recorded.SizeBytes != file.Size || (file.ETag != "" && recorded.ETag != file.ETag) || (file.LFSOID != "" && recorded.LFSOID != file.LFSOID) {
			return Manifest{}, false
		}
		destination, err := ResolveDestination(modelsPath, repository, file.Path)
		if err != nil {
			return Manifest{}, false
		}
		info, err := os.Stat(destination.Artifact)
		if err != nil || info.Size() != recorded.SizeBytes {
			return Manifest{}, false
		}
		actual, err := hashFileProgress(ctx, destination.Artifact, info.Size(), progress)
		if err != nil || !strings.EqualFold(actual, recorded.SHA256) {
			return Manifest{}, false
		}
	}
	return manifest, true
}

// streamHubFile performs the internal operation described by its signature.
func streamHubFile(ctx context.Context, client *http.Client, url, staging string, expected int64, token string, progress ProgressFunc) (int64, error) {
	if client == nil {
		client = &http.Client{Timeout: 30 * time.Minute}
	}
	existing := int64(0)
	if info, err := os.Stat(staging); err == nil {
		existing = info.Size()
		if expected > 0 && existing > expected {
			existing = 0
		}
	}
	if expected > 0 && existing == expected {
		reportProgress(progress, PhaseDownloading, existing, expected)
		return existing, nil
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return 0, err
	}
	if token == "" {
		token = os.Getenv("HF_TOKEN")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	if existing > 0 {
		request.Header.Set("Range", "bytes="+strconv.FormatInt(existing, 10)+"-")
	}
	response, err := client.Do(request)
	if err != nil {
		return existing, fmt.Errorf("download model artifact: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	appendMode := existing > 0 && response.StatusCode == http.StatusPartialContent
	if response.StatusCode != http.StatusOK && response.StatusCode != http.StatusPartialContent {
		return existing, fmt.Errorf("download model artifact: Hub returned %s", response.Status)
	}
	flags := os.O_CREATE | os.O_WRONLY
	if appendMode {
		flags |= os.O_APPEND
	} else {
		flags |= os.O_TRUNC
		existing = 0
	}
	file, err := os.OpenFile(staging, flags, 0o644)
	if err != nil {
		return existing, err
	}
	defer func() { _ = file.Close() }()
	total := expected
	if total <= 0 && response.ContentLength >= 0 {
		total = existing + response.ContentLength
	}
	done := existing
	reportProgress(progress, PhaseDownloading, done, total)
	buffer := make([]byte, 1024*1024)
	last := time.Now()
	for {
		if err := ctx.Err(); err != nil {
			return done, err
		}
		n, readErr := response.Body.Read(buffer)
		if n > 0 {
			if _, err = file.Write(buffer[:n]); err != nil {
				return done, err
			}
			done += int64(n)
			if time.Since(last) >= 100*time.Millisecond {
				reportProgress(progress, PhaseDownloading, done, total)
				last = time.Now()
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return done, readErr
		}
	}
	if err := file.Sync(); err != nil {
		return done, err
	}
	reportProgress(progress, PhaseDownloading, done, total)
	return done, nil
}

// hashFileProgress performs the internal operation described by its signature.
func hashFileProgress(ctx context.Context, path string, total int64, progress ProgressFunc) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	hash := sha256.New()
	buffer := make([]byte, 1024*1024)
	done := int64(0)
	reportProgress(progress, PhaseValidating, 0, total)
	last := time.Now()
	for {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		n, readErr := file.Read(buffer)
		if n > 0 {
			_, _ = hash.Write(buffer[:n])
			done += int64(n)
			if time.Since(last) >= 100*time.Millisecond {
				reportProgress(progress, PhaseValidating, done, total)
				last = time.Now()
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return "", readErr
		}
	}
	reportProgress(progress, PhaseValidating, done, total)
	return hex.EncodeToString(hash.Sum(nil)), nil
}

// reportProgress performs the internal operation described by its signature.
func reportProgress(callback ProgressFunc, phase TransferPhase, done, total int64) {
	if callback != nil {
		callback(ProgressUpdate{Phase: phase, CompletedBytes: done, TotalBytes: total})
	}
}
