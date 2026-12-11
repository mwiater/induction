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
	"sort"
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
	root := &cobra.Command{Use: "induction [PROMPT]", Short: "run inference and manage Induction", Long: "Run inference and manage Induction. With no flags, opens the interactive model selector and waits for chat input. With one positional PROMPT and no flags, it sends that prompt after model selection and keeps the chat open for follow-up questions. The positional shortcut accepts exactly one argument and cannot be combined with flags; existing flag-based workflows and subcommands remain available.", Example: "  induction\n  induction \"Hello!\"\n  induction \"Explain how transformers work\"\n  induction --model <model-id> --user-prompt \"Hello!\"", SilenceUsage: true, SilenceErrors: true,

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
	root.AddCommand(newRuntimeCommand(&configPath))
	server := newServerCommand(&configPath)
	root.AddCommand(server)
	root.AddCommand(newPipelineCommand(&configPath))
	root.AddCommand(newDatabaseCommand(&configPath))
	root.AddCommand(newToolsCommand(root))
	sessions := newSessionsCommand()
	root.AddCommand(sessions)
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

// commandInfo holds the command path and short description used by the
// commands listing.
// commandInfo is an internal data type used by this package.
type commandInfo struct {
	// path stores the value represented by this member.
	path string
	// description stores the value represented by this member.
	description string
	// requiredFlags stores flags required by the command.
	requiredFlags string
	// optionalFlags stores flags accepted optionally by the command.
	optionalFlags string
	// executable reports whether the command has no subcommands.
	executable bool
}

const requiredFlagsAnnotation = "induction_required_flags"

// newListCommand performs the internal operation described by its signature.
func newListCommandsCommand(root *cobra.Command) *cobra.Command {
	var simple bool
	commands := &cobra.Command{
		Use:   "list-commands",
		Short: "list all commands and subcommands",
		Long:  "List all commands and subcommands in a hierarchical table with the command path and its short description. Use --simple to print only executable leaf commands in alphabetical order.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			commandData := collectCommandData(root, "", "")
			if simple {
				paths := make([]string, 0, len(commandData))
				for _, data := range commandData {
					if data.executable && !strings.Contains(data.path, "completion") {
						paths = append(paths, strings.TrimSpace(data.path))
					}
				}
				sort.Strings(paths)
				for _, path := range paths {
					if _, err := fmt.Fprintln(cmd.OutOrStdout(), path); err != nil {
						return err
					}
				}
				return nil
			}
			writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			_, _ = fmt.Fprintln(writer, "COMMAND\tDESCRIPTION\tREQUIRED FLAGS\tOPTIONAL FLAGS")
			_, _ = fmt.Fprintln(writer, "-------\t-----------\t--------------\t--------------")
			for _, data := range commandData {
				if strings.Contains(data.path, "completion") {
					continue
				}
				_, _ = fmt.Fprintf(writer, "%s\t%s\t%s\t%s\n", data.path, data.description, data.requiredFlags, data.optionalFlags)
			}
			return writer.Flush()
		},
	}
	commands.Flags().BoolVar(&simple, "simple", false, "print only executable commands in alphabetical order")

	return commands
}

// newApplicationToolsListCommand performs the internal operation described by its signature.
func newApplicationToolsListCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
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

	requiredFlags, optionalFlags := commandFlags(cmd)
	data := []commandInfo{{path: indent + fullPath, description: cmd.Short, requiredFlags: requiredFlags, optionalFlags: optionalFlags, executable: len(cmd.Commands()) == 0}}
	for _, subCmd := range cmd.Commands() {
		data = append(data, collectCommandData(subCmd, fullPath, indent+"  ")...)
	}
	return data
}

func commandFlags(cmd *cobra.Command) (string, string) {
	requiredFlags := make([]string, 0)
	optionalFlags := make([]string, 0)
	displayRequired := make(map[string]bool)
	if cmd.Annotations != nil {
		for _, name := range strings.Split(cmd.Annotations[requiredFlagsAnnotation], ",") {
			if name = strings.TrimSpace(name); name != "" {
				displayRequired[name] = true
			}
		}
	}
	cmd.Flags().VisitAll(func(flag *pflag.Flag) {
		if flag.Name == "help" {
			return
		}
		name := "--" + flag.Name
		if flag.Shorthand != "" {
			name = "-" + flag.Shorthand + ", " + name
		}
		if _, required := flag.Annotations[cobra.BashCompOneRequiredFlag]; required || displayRequired[flag.Name] {
			requiredFlags = append(requiredFlags, name)
		} else {
			optionalFlags = append(optionalFlags, name)
		}
	})
	for name := range displayRequired {
		if cmd.Flags().Lookup(name) == nil {
			requiredFlags = append(requiredFlags, "--"+name)
		}
	}
	sort.Strings(requiredFlags)
	sort.Strings(optionalFlags)
	return strings.Join(requiredFlags, ", "), strings.Join(optionalFlags, ", ")
}

func markRequiredFlagsForDisplay(cmd *cobra.Command, names ...string) {
	if cmd.Annotations == nil {
		cmd.Annotations = make(map[string]string)
	}
	cmd.Annotations[requiredFlagsAnnotation] = strings.Join(names, ",")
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
func newListFailedSessionsCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list-failed",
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

func newListSessionsCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "list persisted inference sessions",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			entries, err := os.ReadDir(induction.DefaultDashboardSessionsDirectory)
			if os.IsNotExist(err) {
				return nil
			}
			if err != nil {
				return err
			}
			for _, entry := range entries {
				if entry.IsDir() || strings.ToLower(filepath.Ext(entry.Name())) != ".json" {
					continue
				}
				if _, err := fmt.Fprintln(cmd.OutOrStdout(), strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))); err != nil {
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
			_, _ = fmt.Fprint(cmd.ErrOrStderr(), "Purge all persisted inference data from .sessions, .batches, and .pipeline-artifacts? [y/N] ")
			answer, readErr := bufio.NewReader(cmd.InOrStdin()).ReadString('\n')
			if readErr != nil && answer == "" {
				return fmt.Errorf("purge confirmation required")
			}
			if strings.ToLower(strings.TrimSpace(answer)) != "y" && strings.ToLower(strings.TrimSpace(answer)) != "yes" {
				return fmt.Errorf("purge cancelled")
			}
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
	sessions.AddCommand(newListSessionsCommand())
	sessions.AddCommand(newListFailedSessionsCommand())
	sessions.AddCommand(newSummarizeSessionsCommand())
	sessions.AddCommand(newModelsFitCommand())
	sessions.AddCommand(newPurgeSessionsCommand())
	sessions.AddCommand(newInspectSessionCommand())
	return sessions
}

// newUICommand performs the internal operation described by its signature.
func newUICommand() *cobra.Command {
	theme := &cobra.Command{
		Use:   "inspect-ui-theme",
		Args:  cobra.NoArgs,
		Short: "inspect console UI theme colors and styles",
		RunE: func(cmd *cobra.Command, _ []string) error {
			return induction.RunConsoleThemePreview(cmd.Context(), cmd.InOrStdin(), cmd.OutOrStdout())
		},
	}
	return theme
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

// newServerCommand constructs the server inspection and health commands.
func newServerCommand(configPath *string) *cobra.Command {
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
	server := &cobra.Command{Use: "server", Short: "inspect the configured inference server"}
	server.AddCommand(serverInspect, newServerStatusCommand(configPath))
	return server
}

func newServerStatusCommand(configPath *string) *cobra.Command {
	return &cobra.Command{Use: "status", Short: "check inference server availability", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		client, err := configuredClient(cmd, *configPath)
		if err != nil {
			return err
		}
		result, err := client.InspectServer(cmd.Context())
		if err != nil {
			return err
		}
		if !result.Healthy {
			return fmt.Errorf("inference server is unavailable")
		}
		_, err = fmt.Fprintln(cmd.OutOrStdout(), "inference server is healthy")
		return err
	}}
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

// boolLabel performs the internal operation described by its signature.
func boolLabel(value bool) string {
	if value {
		return "yes"
	}
	return "no"
}

// newRuntimeCommand performs the internal operation described by its signature.
func newRuntimeCommand(configPath *string) *cobra.Command {
	var listJSON, statusJSON bool
	clientFor := func(cmd *cobra.Command) (*induction.Client, error) {
		return configuredClient(cmd, *configPath)
	}
	listModels := &cobra.Command{Use: "list-models", Short: "list models managed by the runtime", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		client, err := clientFor(cmd)
		if err != nil {
			return err
		}
		result, err := client.GetRuntimeStatus(cmd.Context())
		if err != nil {
			return err
		}
		if listJSON {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(result.Models)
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
	listModels.Flags().BoolVar(&listJSON, "json", false, "write JSON output")
	status := &cobra.Command{Use: "status", Short: "inspect the server's runtime model state", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		client, err := clientFor(cmd)
		if err != nil {
			return err
		}
		result, err := client.GetRuntimeStatus(cmd.Context())
		if err != nil {
			return err
		}
		if statusJSON {
			return json.NewEncoder(cmd.OutOrStdout()).Encode(result)
		}
		writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
		_, _ = fmt.Fprintln(writer, "MODEL\tSTATE\tFAILED")
		for _, model := range result.Models {
			_, _ = fmt.Fprintf(writer, "%s\t%s\t%t\n", model.ID, model.State, model.Failed)
		}
		return writer.Flush()
	}}
	status.Flags().BoolVar(&statusJSON, "json", false, "write JSON output")
	operation := func(name string, action func(*induction.Client, context.Context, string) (*induction.RuntimeOperation, error)) *cobra.Command {
		var model string
		var outputJSON bool
		cmd := &cobra.Command{Use: name + "-model", Short: strings.ToLower(name) + " a runtime model", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
			client, err := clientFor(cmd)
			if err != nil {
				return err
			}
			op, err := action(client, cmd.Context(), model)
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
		cmd.Flags().StringVar(&model, "model", "", "runtime model ID")
		if err := cmd.MarkFlagRequired("model"); err != nil {
			panic(fmt.Sprintf("mark runtime model flag as required: %v", err))
		}
		cmd.Flags().BoolVar(&outputJSON, "json", false, "write JSON output")
		return cmd
	}
	root := &cobra.Command{Use: "runtime", Short: "manage the server's runtime models"}
	root.AddCommand(listModels, status, operation("load", func(c *induction.Client, ctx context.Context, model string) (*induction.RuntimeOperation, error) {
		return c.LoadModel(ctx, model)
	}), operation("unload", func(c *induction.Client, ctx context.Context, model string) (*induction.RuntimeOperation, error) {
		return c.UnloadModel(ctx, model)
	}))
	var switchJSON bool
	var switchModel string
	switchCmd := &cobra.Command{Use: "switch-model", Short: "switch the active runtime model", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		client, err := clientFor(cmd)
		if err != nil {
			return err
		}
		result, err := client.SwitchModel(cmd.Context(), switchModel)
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
	switchCmd.Flags().StringVar(&switchModel, "model", "", "runtime model ID")
	if err := switchCmd.MarkFlagRequired("model"); err != nil {
		panic(fmt.Sprintf("mark runtime model flag as required: %v", err))
	}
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
		Use:   "model-manager",
		Short: "discover, inspect, and manage models",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
	}
	cmd.PersistentFlags().StringVar(&modelsPath, "models-path", "", "directory used to store models")
	cmd.PersistentFlags().IntVar(&searchResults, "search-results", 0, "maximum search results")
	cmd.PersistentFlags().StringSliceVar(&providers, "preferred-provider", nil, "preferred provider (repeatable)")
	search := newSearchCommand(configPath, func() (string, int, []string) { return modelsPath, searchResults, providers })
	download := newSearchCommand(configPath, func() (string, int, []string) { return modelsPath, searchResults, providers })
	download.Use = "download [QUERY]"
	download.Short = "search for a model and download it from the selection UI"
	cmd.AddCommand(search, download)
	cmd.AddCommand(newFilesCommand(configPath, func() (string, int, []string) { return modelsPath, searchResults, providers }))
	cmd.AddCommand(newInstalledCommands(configPath, func() (string, int, []string) { return modelsPath, searchResults, providers })...)
	cmd.AddCommand(newUpdateCommand(configPath, func() (string, int, []string) { return modelsPath, searchResults, providers }))
	cmd.AddCommand(newMMProjCommand(configPath, func() (string, int, []string) { return modelsPath, searchResults, providers }))
	cmd.AddCommand(newModelsRefreshCommand(configPath))
	cmd.AddCommand(newModelsEvalsCommand(configPath))
	cmd.AddCommand(newHFModelCommands(configPath)...)
	return cmd
}

// newMMProjCommand performs the internal operation described by its signature.
// Additional context: The artifact was confirmed missing above. Overwrite also permits replacing the stale manifest left behind by a manual cleanup.
func newMMProjCommand(configPath *string, inherited func() (string, int, []string)) *cobra.Command {
	var yes, outputJSON bool
	command := &cobra.Command{
		Use:   "check-mmproj",
		Short: "check installed vision models for downloaded mmproj files",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			modelsPath, searchResults, providers := inherited()
			cfg, err := loadModelManagerConfig(*configPath, cmd.Parent(), modelsPath, searchResults, providers)
			if err != nil {
				return err
			}
			if err := requireHuggingFaceToken(cfg.HuggingFaceToken, *configPath); err != nil {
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
		if err := requireHuggingFaceToken(cfg.HuggingFaceToken, *configPath); err != nil {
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
			if err := requireHuggingFaceToken(cfg.HuggingFaceToken, *configPath); err != nil {
				return err
			}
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
	var listJSON bool
	listCmd := &cobra.Command{Use: "list", Short: "list locally managed models", RunE: func(cmd *cobra.Command, _ []string) error {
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
	listCmd.Flags().BoolVar(&listJSON, "json", false, "write JSON output")
	var detailsJSON bool
	var inspectModel string
	detailsCmd := &cobra.Command{Use: "inspect [MODEL]", Short: "inspect a locally managed model", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if inspectModel != "" {
			args = []string{inspectModel}
		}
		if !detailsJSON {
			return runInteractive(cmd, args, modelmanager.ActionDetails)
		}
		if len(args) != 1 {
			return fmt.Errorf("inspect --json requires MODEL")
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
	detailsCmd.Flags().StringVar(&inspectModel, "model", "", "model identifier to inspect")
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

// newFilesCommand performs the internal operation described by its signature.
func newFilesCommand(configPath *string, inherited func() (string, int, []string)) *cobra.Command {
	var outputJSON, revealAll bool
	var modelID string
	cmd := &cobra.Command{Use: "list-files [REPOSITORY]", Short: "list files in a model repository", Args: cobra.MaximumNArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if modelID != "" {
			args = []string{modelID}
		}
		if len(args) != 1 {
			return fmt.Errorf("--model or REPOSITORY is required")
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
	cmd.Flags().StringVar(&modelID, "model", "", "model repository identifier")
	cmd.Flags().BoolVar(&outputJSON, "json", false, "write JSON output")
	cmd.Flags().BoolVar(&revealAll, "all", false, "show all repository files")
	return cmd
}

// newSearchCommand performs the internal operation described by its signature.
func newSearchCommand(configPath *string, inherited func() (string, int, []string)) *cobra.Command {
	run := func(cmd *cobra.Command, args []string) error {
		modelsPath, searchResults, providers := inherited()
		parent := cmd.Parent()
		cfg, err := loadModelManagerConfig(*configPath, parent, modelsPath, searchResults, providers)
		if err != nil {
			return err
		}
		if err := requireHuggingFaceToken(cfg.HuggingFaceToken, *configPath); err != nil {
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
	}
	return &cobra.Command{Use: "search [QUERY]", Args: cobra.MaximumNArgs(1), Short: "search model repositories", RunE: run}
}

// interactiveOptions performs the internal operation described by its signature.
func interactiveOptions(cfg induction.ModelManagerConfig, client *modelmanager.HFCLIClient) modelmanager.InteractiveOptions {
	return modelmanager.InteractiveOptions{SearchResults: cfg.SearchResults, PreferredProviders: cfg.PreferredProviders, PreferredQuantizations: cfg.PreferredQuantizations, IncludePatterns: cfg.IncludePatterns, ExcludePatterns: cfg.ExcludePatterns, ModelsPath: cfg.ModelsPath, HFPath: client.Path, HuggingFaceToken: cfg.HuggingFaceToken}
}

func requireHuggingFaceToken(token, configPath string) error {
	if strings.TrimSpace(token) == "" {
		return fmt.Errorf("Hugging Face API key is required for this command; set modelManager.huggingFaceToken in %s", configPath)
	}
	return nil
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
