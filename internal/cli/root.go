// Package cli implements the induction command-line interface.
package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	induction "github.com/mwiater/induction"
	"github.com/mwiater/induction/internal/modelmanager"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// NewRootCommand constructs the induction CLI.
// Additional context: An explicit validator prevents Cobra's legacy root validation from treating an unmatched token as an unknown subcommand. Registered subcommands are still resolved first by Cobra.
func NewRootCommand() *cobra.Command {
	var configPath string
	var inference inferenceFlags
	root := &cobra.Command{Use: "induction [PROMPT]", Short: "run inference and manage Induction", Long: "Run inference and manage Induction. With no flags, opens the interactive model selector and waits for chat input. With one positional PROMPT and no flags, it sends that prompt after model selection and keeps the chat open for follow-up questions. The positional shortcut accepts exactly one argument and cannot be combined with flags; existing flag-based workflows and subcommands remain available.", Example: "  induction\n  induction \"Hello!\"\n  induction \"Explain how transformers work\"\n  induction --model <model-id> --userPrompt \"Hello!\"", SilenceUsage: true, SilenceErrors: true,

		Args: func(_ *cobra.Command, _ []string) error { return nil },
		RunE: func(cmd *cobra.Command, args []string) error {
			route, err := classifyRootInvocation(args, explicitlySetFlags(cmd), cmd.Flags().ArgsLenAtDash() >= 0)
			if err != nil {
				return err
			}
			if route == rootModelSelection {
				return runRootChat(cmd, configPath, "", false)
			}
			if route == rootPositionalChat {
				return runRootChat(cmd, configPath, args[0], true)
			}
			inference.parameterSet = map[string]bool{}
			for _, name := range []string{"temperature", "top-p", "top-k", "max-tokens", "repeat-penalty", "seed", "min-p", "xtc-probability", "xtc-threshold", "typical-p", "presence-penalty", "frequency-penalty", "repeat-last-n"} {
				inference.parameterSet[name] = cmd.Flags().Changed(name)
			}
			inference.parameterOverrides = false
			for _, set := range inference.parameterSet {
				if set {
					inference.parameterOverrides = true
					break
				}
			}
			if inference.model == "" && inference.pipeline == "" && inference.image == "" && inference.document == "" && inference.documents == "" && inference.userPrompt == "" && inference.systemPrompt == "" && inference.responseFormat == "" && inference.jsonSchema == "" && !inference.parameterOverrides {
				return cmd.Help()
			}
			inference.config = configPath
			return runInference(cmd.Context(), inference, cmd.InOrStdin(), cmd.OutOrStdout())
		},
	}
	root.PersistentFlags().StringVar(&configPath, "config", "induction.yaml", "configuration file")
	addInferenceFlags(root, &inference)
	models := newModelManagerCommand(&configPath)
	root.AddCommand(models)
	root.AddCommand(newHFDatasetCommand(&configPath))
	root.AddCommand(newListCommand(root))
	root.AddCommand(newRuntimeCommand(&configPath))
	server, modelInspect := newInspectCommands(&configPath)
	root.AddCommand(server)
	root.AddCommand(newDashboardCommand())
	root.AddCommand(newUICommand())
	root.AddCommand(newPipelineCommand(&configPath))
	root.AddCommand(newChainCommand())
	root.AddCommand(newRunCommand(&configPath))
	root.AddCommand(newPostgresqlCommand(&configPath))
	root.AddCommand(newChallengesCommand())
	root.AddCommand(newPDFCommand())
	sessions := newSessionsCommand()
	root.AddCommand(sessions)
	models.AddCommand(modelInspect)
	markBetaCommandTree(models)
	return root
}

// rootInvocationRoute is an internal data type used by this package.
type rootInvocationRoute uint8

const (
	// rootNormal identifies a fixed value used internally by this package.
	rootNormal rootInvocationRoute = iota
	// rootModelSelection identifies a fixed value used internally by this package.
	rootModelSelection
	// rootPositionalChat identifies a fixed value used internally by this package.
	rootPositionalChat
)

// classifyRootInvocation performs the internal operation described by its signature.
func classifyRootInvocation(args, explicitlySet []string, delimiter bool) (rootInvocationRoute, error) {
	if len(args) == 0 {
		if len(explicitlySet) == 0 {
			return rootModelSelection, nil
		}
		return rootNormal, nil
	}
	if delimiter {
		return rootNormal, fmt.Errorf("the positional chat shortcut does not support the -- delimiter")
	}
	if len(args) != 1 {
		return rootNormal, fmt.Errorf("accepts exactly one positional prompt argument, got %d", len(args))
	}
	if strings.TrimSpace(args[0]) == "" {
		return rootNormal, fmt.Errorf("positional prompt cannot be empty")
	}
	if len(explicitlySet) != 0 {
		return rootNormal, fmt.Errorf("positional chat shortcut cannot be combined with flags")
	}
	return rootPositionalChat, nil
}

// explicitlySetFlags performs the internal operation described by its signature.
func explicitlySetFlags(cmd *cobra.Command) []string {
	seen := map[string]bool{}
	var names []string
	collect := func(flags *pflag.FlagSet) {
		if flags == nil {
			return
		}
		flags.Visit(func(flag *pflag.Flag) {
			if !seen[flag.Name] {
				seen[flag.Name] = true
				names = append(names, flag.Name)
			}
		})
	}
	collect(cmd.Flags())
	collect(cmd.InheritedFlags())
	return names
}

// runRootChat performs the internal operation described by its signature.
func runRootChat(cmd *cobra.Command, configPath, prompt string, submit bool) error {
	request := &induction.ChatRequest{Messages: []induction.Message{{Role: "system", Content: "You are a precise technical assistant."}}}
	options := []induction.ClientOption{
		induction.WithConfigPath(configPath),
		induction.WithInitialModelSelection(true),
	}
	if submit {
		options = append(options, induction.WithInitialChatPrompt(prompt, true))
	}
	cfg, err := induction.LoadConfig(configPath)
	if err != nil {
		return err
	}
	if len(cfg.MCPServers) > 0 {
		return runMCP(cmd.Context(), request, cmd.InOrStdin(), cmd.OutOrStdout(), options...)
	}
	return runApplicationTools(cmd.Context(), request, cmd.InOrStdin(), cmd.OutOrStdout(), cfg.Server, options...)
}

// markBetaCommandTree marks an experimental command and every descendant as
// requiring an explicit --beta acknowledgement. Each command gets a local
// flag so Cobra enforces the requirement whether the user invokes a group or
// one of its subcommands (for example, "models --beta" or
// "models list --beta").
func markBetaCommandTree(cmd *cobra.Command) {
	cmd.Flags().Bool("beta", false, "acknowledge that this feature is in development")
	if err := cmd.MarkFlagRequired("beta"); err != nil {
		panic(fmt.Sprintf("mark %s as beta: %v", cmd.CommandPath(), err))
	}
	for _, child := range cmd.Commands() {
		markBetaCommandTree(child)
	}
}

// commandInfo holds the command path and short description used by the
// commands listing.
// commandInfo is an internal data type used by this package.
type commandInfo struct {
	// path stores the value represented by this member.
	path string
	// description stores the value represented by this member.
	description string
}

// newListCommand performs the internal operation described by its signature.
func newListCommand(root *cobra.Command) *cobra.Command {
	commands := &cobra.Command{
		Use:   "commands",
		Short: "list all commands and subcommands",
		Long:  "The 'commands' subcommand lists all commands and subcommands in a hierarchical, indented format, with the command path in the first column and its short description in the second column.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			commandData := collectCommandData(root, "", "")
			maxPathLength := 0
			for _, data := range commandData {
				if strings.Contains(data.path, "completion") {
					continue
				}
				if len(data.path) > maxPathLength {
					maxPathLength = len(data.path)
				}
			}

			out := cmd.OutOrStdout()
			_, _ = fmt.Fprintln(out, "Commands and Subcommands:")
			for _, data := range commandData {
				if strings.Contains(data.path, "completion") {
					continue
				}
				_, _ = fmt.Fprintf(out, "  %s%s%s\n", data.path, strings.Repeat(" ", maxPathLength-len(data.path)+2), data.description)
			}
			return nil
		},
	}

	list := &cobra.Command{Use: "list", Short: "list available command groups"}
	list.AddCommand(commands)
	list.AddCommand(newApplicationToolsListCommand())
	return list
}

// newApplicationToolsListCommand performs the internal operation described by its signature.
func newApplicationToolsListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "applicationTools",
		Short: "list application tools",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			for _, tool := range applicationToolDefinitions() {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s: %s\n", tool.Name, tool.Description); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

// collectCommandData recursively flattens the command tree into display rows.
func collectCommandData(cmd *cobra.Command, currentPath, indent string) []commandInfo {
	fullPath := currentPath + cmd.Name()
	if currentPath != "" {
		fullPath = currentPath + " " + cmd.Name()
	}

	data := []commandInfo{{path: indent + fullPath, description: cmd.Short}}
	for _, subCmd := range cmd.Commands() {
		data = append(data, collectCommandData(subCmd, fullPath, indent+"  ")...)
	}
	return data
}

// newCleanSessionsCommand performs the internal operation described by its signature.
func newCleanSessionsCommand() *cobra.Command {
	var includeFailed bool
	command := &cobra.Command{
		Use: "clean", Args: cobra.NoArgs,
		Short: "remove empty and invalid persisted sessions",
		RunE: func(cmd *cobra.Command, _ []string) error {
			clean := induction.CleanSessions
			if includeFailed {
				clean = induction.CleanSessionsIncludingFailed
			}
			result, err := clean("")
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Sessions scanned: %d\nSessions deleted: %d\nInvalid sessions deleted: %d\nNull-snapshot sessions deleted: %d\nEmpty sessions deleted: %d\nFailed sessions deleted: %d\n", result.Scanned, result.Deleted, result.InvalidDeleted, result.NullSnapshotsDeleted, result.EmptyDeleted, result.FailedDeleted)
			return nil
		},
	}
	command.Flags().BoolVar(&includeFailed, "failed", false, "also remove failed persisted sessions")
	return command
}

// newFailedSessionsCommand performs the internal operation described by its signature.
func newFailedSessionsCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "failed",
		Args:  cobra.NoArgs,
		Short: "list failed persisted sessions",
		RunE: func(cmd *cobra.Command, _ []string) error {
			sessions, err := induction.ListFailedSessions(induction.DefaultDashboardSessionsDirectory)
			if err != nil {
				return err
			}
			for _, session := range sessions {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s: %s\n", session.Filename, strings.TrimSpace(session.Error)); err != nil {
					return err
				}
			}
			return nil
		},
	}
}

// newPurgeSessionsCommand performs the internal operation described by its signature.
func newPurgeSessionsCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "purge",
		Args:  cobra.NoArgs,
		Short: "remove all persisted inference data",
		Long:  "Remove all contents of .sessions, .pipeline-artifacts, and .batches. The directories themselves are preserved.",
		RunE: func(cmd *cobra.Command, _ []string) error {
			result, err := induction.PurgeInferenceData()
			if err != nil {
				return err
			}
			_, _ = fmt.Fprintf(cmd.OutOrStdout(), "Inference data purged: %d entries from %d directories\n", result.Entries, result.Directories)
			return nil
		},
	}
}

// newSessionsCommand performs the internal operation described by its signature.
func newSessionsCommand() *cobra.Command {
	sessions := &cobra.Command{Use: "sessions", Short: "manage persisted inference sessions"}
	sessions.AddCommand(newCleanSessionsCommand())
	sessions.AddCommand(newFailedSessionsCommand())
	sessions.AddCommand(newSummarizeSessionsCommand())
	sessions.AddCommand(newPurgeSessionsCommand())
	sessions.AddCommand(newInspectSessionCommand())
	return sessions
}

// newUICommand performs the internal operation described by its signature.
func newUICommand() *cobra.Command {
	ui := &cobra.Command{Use: "ui", Short: "preview console UI options"}
	theme := &cobra.Command{
		Use:   "theme",
		Args:  cobra.NoArgs,
		Short: "preview console UI theme colors and styles",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return induction.RunConsoleThemePreview(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout())
		},
	}
	ui.AddCommand(theme)
	return ui
}

// configuredClient performs the internal operation described by its signature.
func configuredClient(cmd *cobra.Command, configPath string) (*induction.Client, error) {
	cfg, err := induction.LoadConfig(configPath)
	if err != nil {
		return nil, err
	}
	return induction.NewClient(cmd.Context(), cfg.Server,
		induction.WithLoadWaitInterval(time.Duration(cfg.LoadWaitInterval)),
		induction.WithHTTPClient(&http.Client{Timeout: time.Duration(cfg.Timeout)}),
		induction.WithLogger(induction.NewConfiguredLogger(cfg.Log))), nil
}

// newInspectCommands performs the internal operation described by its signature.
func newInspectCommands(configPath *string) (*cobra.Command, *cobra.Command) {
	serverInspect := &cobra.Command{Use: "inspect", Short: "inspect the configured inference server", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		client, err := configuredClient(cmd, *configPath)
		if err != nil {
			return err
		}
		result, err := client.InspectServer(cmd.Context())
		if err != nil {
			return err
		}
		if outputJSON, _ := cmd.Flags().GetBool("json"); outputJSON {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
		}
		return renderServerInspection(cmd.OutOrStdout(), result)
	}}
	serverInspect.Flags().Bool("json", false, "write JSON output")
	modelInspect := &cobra.Command{Use: "inspect MODEL", Short: "inspect a model's capabilities and runtime", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		client, err := configuredClient(cmd, *configPath)
		if err != nil {
			return err
		}
		result, err := client.InspectModel(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		if outputJSON, _ := cmd.Flags().GetBool("json"); outputJSON {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
		}
		return renderModelInspection(cmd.OutOrStdout(), result)
	}}
	modelInspect.Flags().Bool("json", false, "write JSON output")
	server := &cobra.Command{Use: "server", Short: "inspect the configured inference server"}
	server.AddCommand(serverInspect)
	return server, modelInspect
}

// newInspectSessionCommand performs the internal operation described by its signature.
func newInspectSessionCommand() *cobra.Command {
	var sessionPath string
	var latest bool
	session := &cobra.Command{
		Use:   "inspect",
		Short: "replay a persisted chat session as an instant transcript",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if latest && strings.TrimSpace(sessionPath) != "" {
				return fmt.Errorf("--latest cannot be combined with --session")
			}
			selectedPath := sessionPath
			if latest {
				var err error
				selectedPath, err = latestPersistedSessionPath(induction.DefaultDashboardSessionsDirectory)
				if err != nil {
					return err
				}
			}
			if strings.TrimSpace(selectedPath) == "" {
				return fmt.Errorf("--session is required")
			}
			chatSession, err := induction.LoadChatSession(selectedPath)
			if err != nil {
				return err
			}
			return induction.RenderSessionTranscript(cmd.OutOrStdout(), chatSession)
		},
	}
	session.Flags().StringVar(&sessionPath, "session", "", "path to the persisted session file")
	session.Flags().BoolVar(&latest, "latest", false, "inspect the most recently updated persisted session")
	return session
}

func latestPersistedSessionPath(directory string) (string, error) {
	entries, err := os.ReadDir(directory)
	if os.IsNotExist(err) {
		return "", fmt.Errorf("no persisted sessions found in %s", directory)
	}
	if err != nil {
		return "", fmt.Errorf("list persisted sessions: %w", err)
	}
	var latestPath string
	var latestTime time.Time
	for _, entry := range entries {
		if entry.IsDir() || strings.ToLower(filepath.Ext(entry.Name())) != ".json" {
			continue
		}
		path := filepath.Join(directory, entry.Name())
		chatSession, loadErr := induction.LoadChatSession(path)
		if loadErr != nil {
			continue
		}
		candidateTime := chatSession.UpdatedAt
		if candidateTime.IsZero() {
			candidateTime = chatSession.CreatedAt
		}
		if candidateTime.IsZero() {
			if info, statErr := entry.Info(); statErr == nil {
				candidateTime = info.ModTime()
			}
		}
		if latestPath == "" || candidateTime.After(latestTime) || candidateTime.Equal(latestTime) && path > latestPath {
			latestPath, latestTime = path, candidateTime
		}
	}
	if latestPath == "" {
		return "", fmt.Errorf("no valid persisted sessions found in %s", directory)
	}
	return latestPath, nil
}

// renderServerInspection performs the internal operation described by its signature.
func renderServerInspection(out io.Writer, result *induction.ServerInspection) error {
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "Server")
	_, _ = fmt.Fprintf(w, "  Endpoint\t%s\n  Health\t%s\n  Role\t%s\n  Models\t%d\n  Loaded\t%d\n", result.Endpoint, boolLabel(result.Healthy), result.Role, len(result.Models), len(result.LoadedModels))
	if len(result.LoadedModels) > 0 {
		_, _ = fmt.Fprintln(w, "\nLoaded Models")
		for _, model := range result.LoadedModels {
			_, _ = fmt.Fprintf(w, "  %s\n", model)
		}
	}
	return w.Flush()
}

// renderModelInspection performs the internal operation described by its signature.
func renderModelInspection(out io.Writer, result *induction.ModelInspection) error {
	w := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(w, "Model")
	_, _ = fmt.Fprintf(w, "  ID\t%s\n  State\t%s\n  Path\t%s\n\nCapabilities\n  Text input\t%s\n  Image input\t%s\n  Audio input\t%s\n  Text output\t%s\n\nRuntime\n", result.ID, result.State, valueOrUnknown(result.Path), boolLabel(result.Capabilities.TextInput), boolLabel(result.Capabilities.ImageInput), boolLabel(result.Capabilities.AudioInput), boolLabel(result.Capabilities.TextOutput))
	r := result.Runtime
	if r.ContextSize != nil {
		_, _ = fmt.Fprintf(w, "  Context\t%d\n", *r.ContextSize)
	} else {
		_, _ = fmt.Fprintln(w, "  Context\tunknown")
	}
	if r.BatchSize != nil {
		_, _ = fmt.Fprintf(w, "  Batch\t%d\n", *r.BatchSize)
	} else {
		_, _ = fmt.Fprintln(w, "  Batch\tunknown")
	}
	if r.UBatchSize != nil {
		_, _ = fmt.Fprintf(w, "  UBatch\t%d\n", *r.UBatchSize)
	} else {
		_, _ = fmt.Fprintln(w, "  UBatch\tunknown")
	}
	if r.Parallel != nil {
		_, _ = fmt.Fprintf(w, "  Parallel\t%d\n", *r.Parallel)
	} else {
		_, _ = fmt.Fprintln(w, "  Parallel\tunknown")
	}
	_, _ = fmt.Fprintf(w, "  Cache K\t%s\n  Cache V\t%s\n", valueOrUnknown(r.CacheTypeK), valueOrUnknown(r.CacheTypeV))
	if r.FlashAttention == nil {
		_, _ = fmt.Fprintln(w, "  Flash Attn\tunknown")
	} else {
		_, _ = fmt.Fprintf(w, "  Flash Attn\t%s\n", boolLabel(*r.FlashAttention))
	}
	return w.Flush()
}

// boolLabel performs the internal operation described by its signature.
func boolLabel(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}

// valueOrUnknown performs the internal operation described by its signature.
func valueOrUnknown(value string) string {
	if value == "" {
		return "unknown"
	}
	return value
}

// newRuntimeCommand performs the internal operation described by its signature.
func newRuntimeCommand(configPath *string) *cobra.Command {
	var jsonOutput bool
	clientFor := func(cmd *cobra.Command) (*induction.Client, error) {
		return configuredClient(cmd, *configPath)
	}
	status := &cobra.Command{Use: "status", Short: "show the server's runtime model state", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		client, err := clientFor(cmd)
		if err != nil {
			return err
		}
		result, err := client.GetRuntimeStatus(cmd.Context())
		if err != nil {
			return err
		}
		if jsonOutput {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
		}
		writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
		_, _ = fmt.Fprintln(writer, "MODEL\tSTATE\tFAILED")
		for _, model := range result.Models {
			if _, err := fmt.Fprintf(writer, "%s\t%s\t%t\n", model.ID, model.State, model.Failed); err != nil {
				return err
			}
		}
		return writer.Flush()
	}}
	status.Flags().BoolVar(&jsonOutput, "json", false, "write JSON output")
	operation := func(name string, action func(*induction.Client, context.Context, string) (*induction.RuntimeOperation, error)) *cobra.Command {
		var outputJSON bool
		cmd := &cobra.Command{Use: name + " MODEL", Short: strings.ToLower(name) + " a runtime model", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
			client, err := clientFor(cmd)
			if err != nil {
				return err
			}
			op, err := action(client, cmd.Context(), args[0])
			if outputJSON {
				if op != nil {
					_ = json.NewEncoder(cmd.OutOrStdout()).Encode(op)
				}
				return err
			}
			if err != nil {
				return err
			}
			if !op.Changed {
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s is already %s.\n", op.Model, op.To); err != nil {
					return err
				}
				return nil
			}
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s %s in %s.\n", strings.ToUpper(name[:1])+name[1:], op.Model, op.Duration.Round(time.Millisecond)); err != nil {
				return err
			}
			return nil
		}}
		cmd.Flags().BoolVar(&outputJSON, "json", false, "write JSON output")
		return cmd
	}
	root := &cobra.Command{Use: "runtime", Short: "manage the server's runtime models"}
	root.AddCommand(status, operation("load", func(c *induction.Client, ctx context.Context, model string) (*induction.RuntimeOperation, error) {
		return c.LoadModel(ctx, model)
	}), operation("unload", func(c *induction.Client, ctx context.Context, model string) (*induction.RuntimeOperation, error) {
		return c.UnloadModel(ctx, model)
	}))
	var switchJSON bool
	switchCmd := &cobra.Command{Use: "switch MODEL", Short: "switch the active runtime model", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		client, err := clientFor(cmd)
		if err != nil {
			return err
		}
		result, err := client.SwitchModel(cmd.Context(), args[0])
		if switchJSON {
			if result != nil {
				_ = json.NewEncoder(cmd.OutOrStdout()).Encode(result)
			}
			return err
		}
		if err != nil {
			return err
		}
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "Switched runtime to %s in %s.\n", result.Target, result.Duration.Round(time.Millisecond))
		return err
	}}
	switchCmd.Flags().BoolVar(&switchJSON, "json", false, "write JSON output")
	root.AddCommand(switchCmd)
	return root
}

// newModelManagerCommand performs the internal operation described by its signature.
func newModelManagerCommand(configPath *string) *cobra.Command {
	var modelsPath string
	var searchResults int
	var providers []string
	cmd := &cobra.Command{
		Use:     "models [initial-query]",
		Aliases: []string{"model-manager"},
		Short:   "search, download, and manage models",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadModelManagerConfig(*configPath, cmd, modelsPath, searchResults, providers)
			if err != nil {
				return err
			}
			client, err := modelmanager.NewHFCLIClient(cfg.HuggingFaceToken)
			if err != nil {
				return err
			}
			query := ""
			if len(args) > 0 {
				query = args[0]
			}
			return modelmanager.RunInteractive(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout(), client, interactiveOptions(cfg, client), query)
		},
	}
	cmd.PersistentFlags().StringVar(&modelsPath, "models-path", "", "directory used to store models")
	cmd.PersistentFlags().IntVar(&searchResults, "search-results", 0, "maximum search results")
	cmd.PersistentFlags().StringSliceVar(&providers, "preferred-provider", nil, "preferred provider (repeatable)")
	cmd.AddCommand(newSearchCommand(configPath, func() (string, int, []string) { return modelsPath, searchResults, providers }))
	cmd.AddCommand(newFilesCommand(configPath, func() (string, int, []string) { return modelsPath, searchResults, providers }))
	cmd.AddCommand(newDownloadCommand(configPath, func() (string, int, []string) { return modelsPath, searchResults, providers }))
	cmd.AddCommand(newInstalledCommands(configPath, func() (string, int, []string) { return modelsPath, searchResults, providers })...)
	cmd.AddCommand(newUpdateCommand(configPath, func() (string, int, []string) { return modelsPath, searchResults, providers }))
	cmd.AddCommand(newMMProjCommand(configPath, func() (string, int, []string) { return modelsPath, searchResults, providers }))
	cmd.AddCommand(newModelsRefreshCommand(configPath))
	cmd.AddCommand(newModelsFitCommand())
	cmd.AddCommand(newModelsEvalsCommand(configPath))
	cmd.AddCommand(newModelsRedistributeCommand(configPath))
	cmd.AddCommand(newHFModelCommands(configPath)...)
	return cmd
}

// newMMProjCommand performs the internal operation described by its signature.
// Additional context: The artifact was confirmed missing above. Overwrite also permits replacing the stale manifest left behind by a manual cleanup.
func newMMProjCommand(configPath *string, inherited func() (string, int, []string)) *cobra.Command {
	var yes, outputJSON bool
	command := &cobra.Command{
		Use:   "mmproj",
		Short: "check installed vision models for downloaded mmproj files",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			modelsPath, searchResults, providers := inherited()
			cfg, err := loadModelManagerConfig(*configPath, cmd.Parent(), modelsPath, searchResults, providers)
			if err != nil {
				return err
			}
			index, err := modelmanager.BuildInstalledIndex(cfg.ModelsPath)
			if err != nil {
				return err
			}
			client, err := modelmanager.NewHFCLIClient(cfg.HuggingFaceToken)
			if err != nil {
				return err
			}
			input := bufio.NewReader(cmd.InOrStdin())

			type result struct {
				Repository string                   `json:"repository"`
				Vision     bool                     `json:"vision"`
				Files      []modelmanager.ModelFile `json:"mmprojFiles,omitempty"`
				Missing    []string                 `json:"missing,omitempty"`
				Downloaded []string                 `json:"downloaded,omitempty"`
				Error      string                   `json:"error,omitempty"`
			}
			results := make([]result, 0)
			failed := 0
			for _, repository := range modelmanager.InstalledRepositories(index) {
				item := result{Repository: repository}
				revision, files, listErr := client.ListFiles(cmd.Context(), repository)
				if listErr != nil {
					item.Error = listErr.Error()
					failed++
					results = append(results, item)
					continue
				}
				mmprojs := modelmanager.MMProjFiles(files)
				item.Files = mmprojs
				item.Vision = len(mmprojs) > 0
				if !item.Vision {
					results = append(results, item)
					continue
				}
				missing := make([]modelmanager.ModelFile, 0, len(mmprojs))
				for _, file := range mmprojs {
					if modelmanager.MMProjInstalled(cfg.ModelsPath, repository, file.Path) {
						item.Downloaded = append(item.Downloaded, file.Path)
						continue
					}
					item.Missing = append(item.Missing, file.Path)
					missing = append(missing, file)
				}
				if !yes && len(missing) > 1 {
					if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "Missing mmproj files for %s:\n", repository); err != nil {
						return err
					}
					for i, file := range missing {
						if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "  %d) %s\n", i+1, file.Path); err != nil {
							return err
						}
					}
					_, _ = fmt.Fprint(cmd.ErrOrStderr(), "Choose an mmproj file to download [1-", len(missing), ", Enter to skip]: ")
					answer, readErr := input.ReadString('\n')
					if readErr != nil && answer == "" {
						missing = nil
					} else {
						choice, parseErr := strconv.Atoi(strings.TrimSpace(answer))
						if parseErr != nil || choice < 1 || choice > len(missing) {
							missing = nil
						} else {
							missing = []modelmanager.ModelFile{missing[choice-1]}
						}
					}
				} else if !yes && len(missing) == 1 {
					file := missing[0]
					if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "Download mmproj %s for %s? [y/N] ", file.Path, repository); err != nil {
						return err
					}
					answer, readErr := input.ReadString('\n')
					if (readErr != nil && answer == "") || (strings.ToLower(strings.TrimSpace(answer)) != "y" && strings.ToLower(strings.TrimSpace(answer)) != "yes") {
						missing = nil
					}
				}
				for _, file := range missing {
					if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "[mmproj] downloading %s/%s\n", repository, file.Path); err != nil {
						return err
					}

					_, downloadErr := modelmanager.Download(cmd.Context(), client.Path, modelmanager.DownloadRequest{Repository: repository, File: file.Path, Revision: revision, ModelsPath: cfg.ModelsPath, Size: file.Size, ETag: file.ETag, LFSOID: file.LFSOID, Overwrite: true, Token: cfg.HuggingFaceToken})
					if downloadErr != nil {
						item.Error = downloadErr.Error()
						failed++
						continue
					}
					item.Downloaded = append(item.Downloaded, file.Path)
				}
				results = append(results, item)
			}
			if outputJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(results)
			}
			for _, item := range results {
				status := "text-only"
				if item.Vision {
					status = fmt.Sprintf("vision (%d/%d mmproj files downloaded)", len(item.Downloaded), len(item.Files))
				}
				if item.Error != "" {
					status = "ERROR: " + item.Error
				}
				if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s  %s\n", item.Repository, status); err != nil {
					return err
				}
			}
			if failed > 0 {
				return fmt.Errorf("mmproj check failed for %d operation(s)", failed)
			}
			return nil
		},
	}
	command.Flags().BoolVar(&yes, "yes", false, "download all missing mmproj files without prompting")
	command.Flags().BoolVar(&outputJSON, "json", false, "write JSON output")
	return command
}

// newUpdateCommand performs the internal operation described by its signature.
func newUpdateCommand(configPath *string, inherited func() (string, int, []string)) *cobra.Command {
	var yes bool
	cmd := &cobra.Command{Use: "update [MODEL]", Short: "update an installed model", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		modelsPath, searchResults, providers := inherited()
		cfg, err := loadModelManagerConfig(*configPath, cmd.Parent(), modelsPath, searchResults, providers)
		if err != nil {
			return err
		}
		client, err := modelmanager.NewHFCLIClient(cfg.HuggingFaceToken)
		if err != nil {
			return err
		}
		if !yes {
			initial := ""
			if len(args) > 0 {
				initial = args[0]
			}
			return modelmanager.RunInstalledInteractive(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout(), client, interactiveOptions(cfg, client), modelmanager.ActionUpdate, initial)
		}
		if len(args) != 1 {
			return fmt.Errorf("update --yes requires MODEL")
		}
		index, err := modelmanager.BuildInstalledIndex(cfg.ModelsPath)
		if err != nil {
			return err
		}
		installed, err := modelmanager.FindInstallation(index, args[0])
		if err != nil {
			return err
		}
		revision, files, err := client.ListFiles(cmd.Context(), installed.Manifest.RepositoryID)
		if err != nil {
			return err
		}
		var remote *modelmanager.ModelFile
		for i := range files {
			if files[i].Path == installed.Manifest.ModelFile {
				remote = &files[i]
				break
			}
		}
		if remote == nil {
			return fmt.Errorf("remote artifact no longer exists; select a replacement manually")
		}
		if revision == installed.Manifest.Revision {
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), "CURRENT")
			return nil
		}
		manifest, err := modelmanager.UpdateInstallation(cmd.Context(), client.Path, cfg.ModelsPath, installed, revision, *remote)
		if err != nil {
			return err
		}
		return json.NewEncoder(cmd.OutOrStdout()).Encode(manifest)
	}}
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm update")
	return cmd
}

// newInstalledCommands performs the internal operation described by its signature.
func newInstalledCommands(configPath *string, inherited func() (string, int, []string)) []*cobra.Command {
	load := func(cmd *cobra.Command) (induction.ModelManagerConfig, modelmanager.InstalledIndex, error) {
		modelsPath, searchResults, providers := inherited()
		cfg, err := loadModelManagerConfig(*configPath, cmd.Parent(), modelsPath, searchResults, providers)
		if err != nil {
			return cfg, modelmanager.InstalledIndex{}, err
		}
		index, err := modelmanager.BuildInstalledIndex(cfg.ModelsPath)
		return cfg, index, err
	}
	runInteractive := func(cmd *cobra.Command, args []string, action modelmanager.InstalledAction) error {
		modelsPath, searchResults, providers := inherited()
		cfg, err := loadModelManagerConfig(*configPath, cmd.Parent(), modelsPath, searchResults, providers)
		if err != nil {
			return err
		}
		client := &modelmanager.HFCLIClient{}
		if action == modelmanager.ActionUpdate {
			client, err = modelmanager.NewHFCLIClient(cfg.HuggingFaceToken)
			if err != nil {
				return err
			}
		}
		initial := ""
		if len(args) > 0 {
			initial = args[0]
		}
		return modelmanager.RunInstalledInteractive(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout(), client, interactiveOptions(cfg, client), action, initial)
	}
	var listJSON, installed, loaded bool
	listCmd := &cobra.Command{Use: "list", Short: "list installed or loaded models", RunE: func(cmd *cobra.Command, _ []string) error {
		if !installed && !loaded {
			return fmt.Errorf("list currently requires --installed or --loaded")
		}
		if installed && loaded {
			return fmt.Errorf("list accepts only one of --installed or --loaded")
		}
		if loaded {
			client, err := configuredClient(cmd, *configPath)
			if err != nil {
				return err
			}
			names, err := client.LoadedModelNames(cmd.Context())
			if err != nil {
				return err
			}
			if listJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(names)
			}
			if len(names) == 0 {
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), "No models currently loaded.")
				return nil
			}
			for _, name := range names {
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), name)
			}
			return nil
		}
		_, index, err := load(cmd)
		if err != nil {
			return err
		}
		for _, warning := range index.Warnings {
			_, _ = fmt.Fprintln(cmd.ErrOrStderr(), "warning:", warning)
		}
		if listJSON {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(index.Installations)
		}
		for _, item := range index.Installations {
			_, _ = fmt.Fprintln(cmd.OutOrStdout(), item.Manifest.RepositoryID+"/"+item.Manifest.ModelFile)
		}
		return nil
	}}
	listCmd.Flags().BoolVar(&installed, "installed", false, "list installed models")
	listCmd.Flags().BoolVar(&loaded, "loaded", false, "list currently loaded models")
	listCmd.Flags().BoolVar(&listJSON, "json", false, "write JSON output")
	var detailsJSON bool
	detailsCmd := &cobra.Command{Use: "details [MODEL]", Short: "show installed model details", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if !detailsJSON {
			return runInteractive(cmd, args, modelmanager.ActionDetails)
		}
		if len(args) != 1 {
			return fmt.Errorf("details --json requires MODEL")
		}
		_, index, err := load(cmd)
		if err != nil {
			return err
		}
		item, err := modelmanager.FindInstallation(index, args[0])
		if err != nil {
			return err
		}
		if detailsJSON {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(item)
		}
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s\nrevision: %s\nartifact: %s\nmanifest: %s\n", args[0], item.Manifest.Revision, item.ArtifactPath, item.ManifestPath)
		return err
	}}
	detailsCmd.Flags().BoolVar(&detailsJSON, "json", false, "write JSON output")
	var verifyJSON bool
	verifyCmd := &cobra.Command{Use: "verify [MODEL]", Short: "verify an installed model", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if !verifyJSON {
			return runInteractive(cmd, args, modelmanager.ActionVerify)
		}
		if len(args) != 1 {
			return fmt.Errorf("verify --json requires MODEL")
		}
		_, index, err := load(cmd)
		if err != nil {
			return err
		}
		item, err := modelmanager.FindInstallation(index, args[0])
		if err != nil {
			return err
		}
		result, err := modelmanager.Verify(cmd.Context(), item)
		if err != nil {
			return err
		}
		if verifyJSON {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
		}
		_, _ = fmt.Fprintln(cmd.OutOrStdout(), result.Status)
		if result.Status != "VERIFIED" {
			return fmt.Errorf("verification status: %s", result.Status)
		}
		return nil
	}}
	verifyCmd.Flags().BoolVar(&verifyJSON, "json", false, "write JSON output")
	var removeYes bool
	removeCmd := &cobra.Command{Use: "remove [MODEL]", Short: "remove an installed model", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if !removeYes {
			return runInteractive(cmd, args, modelmanager.ActionRemove)
		}
		if len(args) != 1 {
			return fmt.Errorf("remove --yes requires MODEL")
		}
		cfg, index, err := load(cmd)
		if err != nil {
			return err
		}
		item, err := modelmanager.FindInstallation(index, args[0])
		if err != nil {
			return err
		}
		if err := modelmanager.RemoveInstallation(cfg.ModelsPath, item); err != nil {
			return err
		}
		_, _ = fmt.Fprintln(cmd.OutOrStdout(), args[0])
		return nil
	}}
	removeCmd.Flags().BoolVar(&removeYes, "yes", false, "confirm removal")
	return []*cobra.Command{listCmd, detailsCmd, verifyCmd, removeCmd}
}

// newDownloadCommand performs the internal operation described by its signature.
func newDownloadCommand(configPath *string, inherited func() (string, int, []string)) *cobra.Command {
	var revision string
	var yes bool
	cmd := &cobra.Command{Use: "download REPOSITORY FILE", Short: "download a model file", Args: cobra.ExactArgs(2), RunE: func(cmd *cobra.Command, args []string) error {
		if !yes {
			return fmt.Errorf("download requires --yes")
		}
		modelsPath, searchResults, providers := inherited()
		cfg, err := loadModelManagerConfig(*configPath, cmd.Parent(), modelsPath, searchResults, providers)
		if err != nil {
			return err
		}
		client, err := modelmanager.NewHFCLIClient(cfg.HuggingFaceToken)
		if err != nil {
			return err
		}
		resolved, files, err := client.ListFiles(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		if revision == "" {
			revision = resolved
		}
		var selected *modelmanager.ModelFile
		for i := range files {
			if files[i].Path == args[1] {
				selected = &files[i]
				break
			}
		}
		if selected == nil {
			return fmt.Errorf("file %q does not exist in repository", args[1])
		}
		_, shards, shardErr := modelmanager.ShardSet(*selected, files)
		if shardErr != nil {
			return shardErr
		}
		if len(shards) > 1 {
			manifest, _, err := modelmanager.DownloadMulti(cmd.Context(), client.Path, cfg.ModelsPath, args[0], revision, shards, cfg.HuggingFaceToken)
			if err != nil {
				return err
			}
			if err := json.NewEncoder(cmd.OutOrStdout()).Encode(manifest); err != nil {
				return err
			}
			return nil
		}
		manifest, err := modelmanager.Download(cmd.Context(), client.Path, modelmanager.DownloadRequest{Repository: args[0], File: args[1], Revision: revision, ModelsPath: cfg.ModelsPath, Size: selected.Size, ETag: selected.ETag, LFSOID: selected.LFSOID, Overwrite: yes, Token: cfg.HuggingFaceToken})
		if err != nil {
			return err
		}
		if err := json.NewEncoder(cmd.OutOrStdout()).Encode(manifest); err != nil {
			return err
		}
		return nil
	}}
	cmd.Flags().StringVar(&revision, "revision", "", "immutable revision SHA")
	cmd.Flags().BoolVar(&yes, "yes", false, "confirm download")
	return cmd
}

// newFilesCommand performs the internal operation described by its signature.
func newFilesCommand(configPath *string, inherited func() (string, int, []string)) *cobra.Command {
	var outputJSON, revealAll bool
	cmd := &cobra.Command{Use: "files REPOSITORY", Short: "list files in a model repository", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		modelsPath, searchResults, providers := inherited()
		cfg, err := loadModelManagerConfig(*configPath, cmd.Parent(), modelsPath, searchResults, providers)
		if err != nil {
			return err
		}
		client, err := modelmanager.NewHFCLIClient(cfg.HuggingFaceToken)
		if err != nil {
			return err
		}
		revision, files, err := client.ListFiles(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		files = modelmanager.FilterFiles(files, cfg.IncludePatterns, cfg.ExcludePatterns, cfg.PreferredQuantizations, revealAll)
		result := map[string]any{"schemaVersion": 1, "repositoryId": args[0], "revision": revision, "files": files}
		if outputJSON {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
		}
		if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Revision: %s\n", revision); err != nil {
			return err
		}
		for _, file := range files {
			if _, err := fmt.Fprintf(cmd.OutOrStdout(), "%s\t%d\n", file.Path, file.Size); err != nil {
				return err
			}
		}
		return nil
	}}
	cmd.Flags().BoolVar(&outputJSON, "json", false, "write JSON output")
	cmd.Flags().BoolVar(&revealAll, "all", false, "show all repository files")
	return cmd
}

// newSearchCommand performs the internal operation described by its signature.
func newSearchCommand(configPath *string, inherited func() (string, int, []string)) *cobra.Command {
	var outputJSON bool
	cmd := &cobra.Command{
		Use: "search [QUERY]", Args: cobra.MaximumNArgs(1),
		Short: "search model repositories",
		RunE: func(cmd *cobra.Command, args []string) error {
			modelsPath, searchResults, providers := inherited()
			parent := cmd.Parent()
			cfg, err := loadModelManagerConfig(*configPath, parent, modelsPath, searchResults, providers)
			if err != nil {
				return err
			}
			client, err := modelmanager.NewHFCLIClient(cfg.HuggingFaceToken)
			if err != nil {
				return err
			}
			query := ""
			if len(args) > 0 {
				query = args[0]
			}
			if !outputJSON {
				return modelmanager.RunInteractive(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout(), client, interactiveOptions(cfg, client), query)
			}
			results, err := modelmanager.SearchRanked(cmd.Context(), client, query, cfg.SearchResults, cfg.PreferredProviders)
			if err != nil {
				return err
			}
			if outputJSON {
				return json.NewEncoder(cmd.OutOrStdout()).Encode(results)
			}
			for _, result := range results {
				_, _ = fmt.Fprintln(cmd.OutOrStdout(), result.ID)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&outputJSON, "json", false, "write JSON output")
	return cmd
}

// interactiveOptions performs the internal operation described by its signature.
func interactiveOptions(cfg induction.ModelManagerConfig, client *modelmanager.HFCLIClient) modelmanager.InteractiveOptions {
	return modelmanager.InteractiveOptions{SearchResults: cfg.SearchResults, PreferredProviders: cfg.PreferredProviders, PreferredQuantizations: cfg.PreferredQuantizations, IncludePatterns: cfg.IncludePatterns, ExcludePatterns: cfg.ExcludePatterns, ModelsPath: cfg.ModelsPath, HFPath: client.Path, HuggingFaceToken: cfg.HuggingFaceToken}
}

// loadModelManagerConfig performs the internal operation described by its signature.
// Additional context: Read environment overrides explicitly so they retain precedence when a subsection is decoded independently of the root Viper instance.
func loadModelManagerConfig(path string, cmd *cobra.Command, modelsPath string, searchResults int, providers []string) (induction.ModelManagerConfig, error) {
	v := viper.New()
	v.SetConfigFile(path)
	v.SetConfigType("yaml")
	v.SetEnvPrefix("INDUCTION")
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()
	v.SetDefault("modelManager.searchResults", 10)
	if err := v.ReadInConfig(); err != nil {
		return induction.ModelManagerConfig{}, fmt.Errorf("load config %q: %w", path, err)
	}
	if strings.TrimSpace(modelsPath) == "" && strings.TrimSpace(v.GetString("modelManager.modelsPath")) == "" {
		return induction.ModelManagerConfig{}, fmt.Errorf("You must configure modelManager settings in your induction configuration file, e.g.:\n\nmodelManager:\n  searchResults: 20\n  preferredProviders:\n    - unsloth\n  modelsPath: /path/to/saved/models\n  huggingFaceToken: {optional-hugging-face-token}")
	}
	manager := v.Sub("modelManager")
	if manager == nil {
		manager = viper.New()
		manager.SetDefault("searchResults", v.GetInt("modelManager.searchResults"))
		manager.SetDefault("modelsPath", v.GetString("modelManager.modelsPath"))
	}
	var cfg induction.ModelManagerConfig
	if err := manager.UnmarshalExact(&cfg); err != nil {
		return induction.ModelManagerConfig{}, fmt.Errorf("decode config: %w", err)
	}

	if value := v.GetString("modelManager.modelsPath"); value != "" {
		cfg.ModelsPath = value
	}
	if value := v.GetInt("modelManager.searchResults"); value != 0 {
		cfg.SearchResults = value
	}
	if value := v.GetStringSlice("modelManager.preferredProviders"); len(value) > 0 {
		cfg.PreferredProviders = value
	}
	if cmd.Flags().Changed("models-path") {
		cfg.ModelsPath = modelsPath
	}
	if cmd.Flags().Changed("search-results") {
		cfg.SearchResults = searchResults
	}
	if cmd.Flags().Changed("preferred-provider") {
		cfg.PreferredProviders = providers
	}
	if err := cfg.NormalizeAndValidate(); err != nil {
		return induction.ModelManagerConfig{}, err
	}
	return cfg, nil
}

// Execute runs the root command and returns a process exit status.
func Execute() int {
	root := NewRootCommand()
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
