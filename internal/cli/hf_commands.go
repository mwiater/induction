package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	induction "github.com/mwiater/induction"
	"github.com/spf13/cobra"
)

type hfCommandOptions struct {
	revision, out, model            string
	limit                           int
	json                            bool
	ctx                             int
	file, direction                 string
	depth, maxNodes, offset, length int
}

func addHFCommonFlags(c *cobra.Command, o *hfCommandOptions) {
	c.Flags().StringVar(&o.model, "model", "", "model repository identifier")
	c.Flags().StringVar(&o.revision, "revision", "main", "repository revision")
	c.Flags().IntVar(&o.limit, "limit", hfDefaultLimit, "maximum results (1-500)")
	c.Flags().StringVar(&o.out, "output", "", "explicit export destination")
	c.Flags().BoolVar(&o.json, "json", false, "write JSON output")
}

func hfRepository(o hfCommandOptions, args []string) (string, error) {
	if o.model != "" {
		if len(args) != 0 {
			return "", fmt.Errorf("--model cannot be combined with a repository argument")
		}
		return o.model, nil
	}
	if len(args) != 1 {
		return "", fmt.Errorf("--model or REPOSITORY is required")
	}
	return args[0], nil
}

func newHFModelCommands(configPath *string) []*cobra.Command {
	return []*cobra.Command{newHFModelCard(configPath), newHFLineage(configPath), newHFGGUF(configPath), newHFTree(configPath)}
}

func hfToken(configPath string) (string, error) {
	cfg, err := induction.LoadConfig(configPath)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(cfg.ModelManager.HuggingFaceToken) == "" {
		return "", fmt.Errorf("Hugging Face API key is required for this command; set modelManager.huggingFaceToken in %s", configPath)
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
	c := &cobra.Command{Use: "inspect-card [REPOSITORY]", Short: "inspect a model card from the model provider", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		repo, err := hfRepository(o, args)
		if err != nil {
			return err
		}
		t, e := hfToken(*configPath)
		if e != nil {
			return e
		}
		return runHF(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), t, func(h *hfClient) (hfEnvelope, error) { return h.model(cmd.Context(), repo, o.revision) }, o)
	}}
	addHFCommonFlags(c, &o)
	return c
}

func newHFLineage(configPath *string) *cobra.Command {
	var o hfCommandOptions
	c := &cobra.Command{Use: "inspect-lineage [REPOSITORY]", Short: "inspect model lineage metadata", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		repo, err := hfRepository(o, args)
		if err != nil {
			return err
		}
		t, e := hfToken(*configPath)
		if e != nil {
			return e
		}
		return runHF(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), t, func(h *hfClient) (hfEnvelope, error) {
			r, e := h.model(cmd.Context(), repo, o.revision)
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
	c := &cobra.Command{Use: "inspect-tree [REPOSITORY]", Short: "inspect a model repository tree", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		repo, err := hfRepository(o, args)
		if err != nil {
			return err
		}
		t, e := hfToken(*configPath)
		if e != nil {
			return e
		}
		return runHF(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), t, func(h *hfClient) (hfEnvelope, error) { return h.tree(cmd.Context(), repo, o.revision, false) }, o)
	}}
	addHFCommonFlags(c, &o)
	c.Flags().BoolVar(&recursive, "recursive", true, "include descendants")
	c.Flags().BoolVar(&expand, "expand", false, "request expanded metadata")
	return c
}

func newHFGGUF(configPath *string) *cobra.Command {
	var o hfCommandOptions
	c := &cobra.Command{Use: "inspect-gguf [REPOSITORY]", Short: "inspect GGUF repository metadata", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		repo, err := hfRepository(o, args)
		if err != nil {
			return err
		}
		t, err := hfToken(*configPath)
		if err != nil {
			return err
		}
		return runHF(cmd.Context(), cmd.OutOrStdout(), cmd.ErrOrStderr(), t, func(h *hfClient) (hfEnvelope, error) {
			r, err := h.model(cmd.Context(), repo, o.revision)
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
