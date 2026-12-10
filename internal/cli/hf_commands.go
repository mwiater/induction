package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	induction "github.com/mwiater/induction"
	"github.com/spf13/cobra"
)

type hfCommandOptions struct {
	revision, out                   string
	limit                           int
	json                            bool
	ctx                             int
	file, direction                 string
	depth, maxNodes, offset, length int
	config, split, owner, query     string
}

func addHFCommonFlags(c *cobra.Command, o *hfCommandOptions) {
	c.Flags().StringVar(&o.revision, "revision", "main", "repository revision")
	c.Flags().IntVar(&o.limit, "limit", hfDefaultLimit, "maximum results (1-500)")
	c.Flags().StringVar(&o.out, "out", "", "explicit export destination")
	c.Flags().BoolVar(&o.json, "json", false, "write JSON output")
}

func newHFModelCommands(configPath *string) []*cobra.Command {
	return []*cobra.Command{newHFModelCard(configPath), newHFLineage(configPath), newHFGGUF(configPath), newHFEvaluations(configPath), newHFTree(configPath), newHFCollections(configPath)}
}

func newHFDatasetCommand(configPath *string) *cobra.Command {
	c := &cobra.Command{Use: "datasets", Short: "inspect Hugging Face datasets"}
	c.AddCommand(newHFDatasetSearch(configPath), newHFDatasetViewer(configPath))
	return c
}

func hfToken(configPath string) (string, error) {
	cfg, err := induction.LoadConfig(configPath)
	if err != nil {
		return "", err
	}
	return cfg.ModelManager.HuggingFaceToken, nil
}

func runHF(ctx context.Context, out, errOut io.Writer, token string, operation func(*hfClient) (hfEnvelope, error), opts hfCommandOptions) error {
	if opts.limit < 1 || opts.limit > hfMaximumLimit {
		return fmt.Errorf("--limit must be between 1 and %d", hfMaximumLimit)
	}
	result, err := operation(newHFClient(token, nil))
	if err != nil {
		return err
	}
	if opts.out != "" {
		if err := writeHFExport(opts.out, result); err != nil {
			return err
		}
	}
	if opts.json || opts.out != "" {
		return json.NewEncoder(out).Encode(result)
	}
	return runHFView(ctx, out, errOut, result)
}

type hfView struct {
	content string
	done    bool
}

func (m hfView) Init() tea.Cmd { return nil }
func (m hfView) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if _, ok := msg.(tea.KeyMsg); ok {
		m.done = true
		return m, tea.Quit
	}
	return m, nil
}
func (m hfView) View() string { return m.content + "\n\nPress any key to return.\n" }
func runHFView(ctx context.Context, out, errOut io.Writer, result hfEnvelope) error {
	b, _ := json.MarshalIndent(result.Data, "", "  ")
	model := hfView{content: string(b)}
	p := tea.NewProgram(model, tea.WithContext(ctx), tea.WithInput(nil), tea.WithOutput(out))
	_, err := p.Run()
	return err
}

func writeHFExport(destination string, v any) error {
	if strings.TrimSpace(destination) == "" {
		return fmt.Errorf("export destination is empty")
	}
	abs, err := filepath.Abs(destination)
	if err != nil {
		return err
	}
	if filepath.Base(abs) == "." || filepath.Base(abs) == ".." {
		return fmt.Errorf("invalid export destination")
	}
	if info, err := os.Lstat(abs); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("refusing symlink export destination")
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(abs), ".hf-export-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	enc := json.NewEncoder(tmp)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, abs)
}

func newHFModelCard(configPath *string) *cobra.Command {
	var o hfCommandOptions
	c := &cobra.Command{Use: "card [repo]", Short: "show a Hugging Face model card", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		t, e := hfToken(*configPath)
		if e != nil {
			return e
		}
		return runHF(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), t, func(h *hfClient) (hfEnvelope, error) { return h.model(cmd.Context(), args[0], o.revision) }, o)
	}}
	addHFCommonFlags(c, &o)
	return c
}

func newHFLineage(configPath *string) *cobra.Command {
	var o hfCommandOptions
	c := &cobra.Command{Use: "lineage [repo]", Short: "inspect model lineage metadata", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		t, e := hfToken(*configPath)
		if e != nil {
			return e
		}
		return runHF(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), t, func(h *hfClient) (hfEnvelope, error) {
			r, e := h.model(cmd.Context(), args[0], o.revision)
			if e == nil {
				r.Warnings = append(r.Warnings, hfWarning{Code: "lineage_metadata_only", Message: "lineage edges are shown only when present in the repository metadata"})
			}
			return r, e
		}, o)
	}}
	addHFCommonFlags(c, &o)
	c.Flags().IntVar(&o.depth, "depth", 2, "lineage depth (max 4)")
	c.Flags().IntVar(&o.maxNodes, "max-nodes", 100, "maximum nodes (max 500)")
	c.Flags().StringVar(&o.direction, "direction", "both", "ancestors, descendants, or both")
	return c
}

func newHFTree(configPath *string) *cobra.Command {
	var o hfCommandOptions
	var recursive, expand bool
	c := &cobra.Command{Use: "tree [repo]", Short: "browse a repository tree", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		t, e := hfToken(*configPath)
		if e != nil {
			return e
		}
		return runHF(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), t, func(h *hfClient) (hfEnvelope, error) { return h.tree(cmd.Context(), args[0], o.revision, false) }, o)
	}}
	addHFCommonFlags(c, &o)
	c.Flags().BoolVar(&recursive, "recursive", true, "include descendants")
	c.Flags().BoolVar(&expand, "expand", false, "request expanded metadata")
	return c
}

func newHFGGUF(configPath *string) *cobra.Command {
	var o hfCommandOptions
	c := &cobra.Command{Use: "gguf [repo]", Short: "inspect GGUF repository metadata", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		t, err := hfToken(*configPath)
		if err != nil {
			return err
		}
		return runHF(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), t, func(h *hfClient) (hfEnvelope, error) {
			r, err := h.model(cmd.Context(), args[0], o.revision)
			if err == nil {
				r.Warnings = append(r.Warnings, hfWarning{Code: "gguf_header_not_fetched", Message: "repository metadata is shown; use --file only with a future range-inspection implementation"})
			}
			return r, err
		}, o)
	}}
	addHFCommonFlags(c, &o)
	c.Flags().StringVar(&o.file, "file", "", "GGUF file path")
	c.Flags().IntVar(&o.ctx, "ctx", 8192, "planning context length")
	return c
}

func newHFEvaluations(configPath *string) *cobra.Command {
	var o hfCommandOptions
	c := &cobra.Command{Use: "evaluations [repo]", Short: "show published evaluation metadata", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		t, err := hfToken(*configPath)
		if err != nil {
			return err
		}
		return runHF(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), t, func(h *hfClient) (hfEnvelope, error) { return h.model(cmd.Context(), args[0], o.revision) }, o)
	}}
	addHFCommonFlags(c, &o)
	return c
}

func newHFCollections(configPath *string) *cobra.Command {
	var o hfCommandOptions
	c := &cobra.Command{Use: "collections [slug]", Short: "browse Hugging Face collections", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		t, e := hfToken(*configPath)
		if e != nil {
			return e
		}
		route := "/api/collections"
		if len(args) > 0 {
			route += "/" + args[0]
		}
		return runHF(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), t, func(h *hfClient) (hfEnvelope, error) {
			v, s, e := h.json(cmd.Context(), route, urlValues(o.owner, o.query, o.limit))
			return hfEnvelope{SchemaVersion: 1, Data: v, Sources: []hfSource{s}}, e
		}, o)
	}}
	addHFCommonFlags(c, &o)
	c.Flags().StringVar(&o.owner, "owner", "", "collection owner")
	c.Flags().StringVar(&o.query, "query", "", "local/query filter")
	return c
}

func urlValues(owner, query string, limit int) url.Values {
	q := url.Values{}
	if owner != "" {
		q.Set("owner", owner)
	}
	if query != "" {
		q.Set("search", query)
	}
	if limit > 0 {
		q.Set("limit", fmt.Sprint(limit))
	}
	return q
}

func newHFDatasetSearch(configPath *string) *cobra.Command {
	var o hfCommandOptions
	c := &cobra.Command{Use: "search [query]", Short: "search Hugging Face datasets", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) > 0 {
			o.query = args[0]
		}
		t, e := hfToken(*configPath)
		if e != nil {
			return e
		}
		return runHF(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), t, func(h *hfClient) (hfEnvelope, error) {
			qv := url.Values{}
			if o.query != "" {
				qv.Set("search", o.query)
			}
			v, s, e := h.json(cmd.Context(), "/api/datasets", qv)
			return hfEnvelope{SchemaVersion: 1, Data: v, Sources: []hfSource{s}}, e
		}, o)
	}}
	addHFCommonFlags(c, &o)
	c.Flags().StringVar(&o.query, "query", "", "search query")
	return c
}

func newHFDatasetViewer(configPath *string) *cobra.Command {
	var o hfCommandOptions
	c := &cobra.Command{Use: "view [repo]", Short: "view dataset rows", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		t, e := hfToken(*configPath)
		if e != nil {
			return e
		}
		return runHF(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), t, func(h *hfClient) (hfEnvelope, error) {
			if e := validateHFRepo(args[0]); e != nil {
				return hfEnvelope{}, e
			}
			q := map[string]string{"dataset": args[0], "config": o.config, "split": o.split, "offset": fmt.Sprint(o.offset), "length": fmt.Sprint(o.length)}
			v, s, e := h.get(cmd.Context(), h.viewer, "/rows", queryFromMap(q), hfJSONLimit)
			if e != nil {
				return hfEnvelope{}, e
			}
			var data any
			e = json.Unmarshal(v, &data)
			return hfEnvelope{SchemaVersion: 1, Data: data, Sources: []hfSource{{URL: s, Repo: args[0], FetchedAt: h.now().UTC().Format("2006-01-02T15:04:05Z"), Method: "GET"}}}, e
		}, o)
	}}
	addHFCommonFlags(c, &o)
	c.Flags().StringVar(&o.config, "config", "main", "dataset config")
	c.Flags().StringVar(&o.split, "split", "", "dataset split")
	c.Flags().IntVar(&o.offset, "offset", 0, "row offset")
	c.Flags().IntVar(&o.length, "length", 20, "number of rows (max 100)")
	return c
}

func queryFromMap(m map[string]string) url.Values {
	q := url.Values{}
	for k, v := range m {
		if v != "" {
			q.Set(k, v)
		}
	}
	return q
}
