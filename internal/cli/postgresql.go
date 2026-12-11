package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/tabwriter"

	induction "github.com/mwiater/induction"
	"github.com/mwiater/induction/internal/configsource"
	"github.com/spf13/cobra"
)

// newPostgresqlCommand constructs PostgreSQL pipeline utilities.
func newPostgresqlCommand(configPath *string) *cobra.Command {
	command := &cobra.Command{
		Use:   "postgresql-commands",
		Short: "inspect and synchronize PostgreSQL pipeline configurations",
		Long:  "Inspect PostgreSQL-backed pipeline configurations with the reader connection, or manage them with the separately configured writer connection. The PostgreSQL source must be enabled in induction.yaml.",
		Example: `  induction database check --backend postgres
  induction pipelines list --store postgres
  induction pipelines sync --store postgres
  induction pipelines add --store postgres --pipeline pipelines/research.yaml
  induction pipelines remove --store postgres`,
	}
	commands := []*cobra.Command{
		newPostgresqlListCommand(configPath), newPostgresqlShowCommand(configPath),
		newPostgresqlValidateCommand(configPath), newPostgresqlExportCommand(configPath),
		newPostgresqlSyncCommand(configPath), newPostgresqlAddCommand(configPath),
		newPostgresqlRemoveCommand(configPath), newPostgresqlRunCommand(configPath),
	}
	for _, child := range commands {
		if child.Name() == "add" || child.Name() == "export" || child.Name() == "remove" || child.Name() == "sync" {
			child.PreRunE = requirePostgresStore
		}
		command.AddCommand(child)
	}
	return command
}

func requirePostgresStore(cmd *cobra.Command, _ []string) error {
	store, _ := cmd.Flags().GetString("store")
	if store != "postgres" {
		return fmt.Errorf("%s requires --store postgres", cmd.CommandPath())
	}
	return nil
}

func newPostgresqlAddCommand(configPath *string) *cobra.Command {
	var pipelinePath string
	command := &cobra.Command{
		Use:   "add",
		Short: "add one local pipeline to PostgreSQL",
		Long:  "Read one local YAML file and insert it into PostgreSQL. The filename stem becomes the remote pipeline name. The command fails if the local file is missing or that name already exists remotely; it never overwrites an existing row.",
		Example: `  induction pipelines add --store postgres --pipeline pipelines/research.yaml
  induction --config production.yaml pipelines add --store postgres --pipeline ./pipelines/cross-domain-research.yml`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if strings.TrimSpace(pipelinePath) == "" {
				return fmt.Errorf("--pipeline is required")
			}
			info, err := os.Stat(pipelinePath)
			if err != nil {
				return fmt.Errorf("local pipeline %q does not exist: %w", pipelinePath, err)
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("local pipeline %q is not a regular file", pipelinePath)
			}
			content, err := os.ReadFile(pipelinePath)
			if err != nil {
				return fmt.Errorf("read local pipeline %q: %w", pipelinePath, err)
			}
			name := strings.TrimSuffix(filepath.Base(pipelinePath), filepath.Ext(pipelinePath))
			_, resolver, err := loadPostgresResolver(*configPath)
			if err != nil {
				return err
			}
			defer resolver.Close()
			if err := resolver.AddPipeline(cmd.Context(), name, content); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "added pipeline %s\n", name)
			return err
		},
	}
	command.Flags().StringVar(&pipelinePath, "pipeline", "", "local pipeline YAML file")
	markRequiredFlagsForDisplay(command, "store", "pipeline")
	return command
}

func newPostgresqlSyncCommand(configPath *string) *cobra.Command {
	var directory string
	command := &cobra.Command{
		Use:   "sync",
		Short: "add or update root pipeline YAML files in PostgreSQL",
		Long:  "Synchronize immediate .yaml and .yml files from the selected directory. Each filename stem is the database name. Missing rows are inserted and changed rows are updated in one transaction; database rows without a matching local file are preserved.",
		Example: `  induction pipelines sync --store postgres
  induction pipelines sync --store postgres --directory ./pipelines`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if directory == "" {
				return fmt.Errorf("--directory cannot be empty")
			}
			_, resolver, err := loadPostgresResolver(*configPath)
			if err != nil {
				return err
			}
			defer resolver.Close()
			result, err := resolver.SyncPipelines(cmd.Context(), directory)
			if err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "synced %d pipeline files (%d rows added or updated); no rows removed\n", result.Files, result.Changed)
			return err
		},
	}
	command.Flags().StringVar(&directory, "directory", "pipelines", "root directory containing pipeline YAML files")
	markRequiredFlagsForDisplay(command, "store")
	return command
}

func loadPostgresResolver(configPath string) (*induction.Config, *configsource.Resolver, error) {
	cfg, err := induction.LoadConfig(configPath)
	if err != nil {
		return nil, nil, err
	}
	return cfg, configsource.NewResolver(cfg.PostgresSource()), nil
}

func newPostgresqlListCommand(configPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "list pipelines from the selected store",
		Long:  "List pipeline names from local YAML files by default, or from the PostgreSQL store when --store postgres is selected. This command does not modify either store.",
		Example: `  induction pipelines list
  induction pipelines list --store postgres`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			store, _ := cmd.Flags().GetString("store")
			if store != "postgres" {
				return listLocalPipelines(cmd)
			}
			_, resolver, err := loadPostgresResolver(*configPath)
			if err != nil {
				return err
			}
			defer resolver.Close()
			records, err := resolver.ListPipelines(cmd.Context())
			if err != nil {
				return err
			}
			writer := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 4, 2, ' ', 0)
			_, _ = fmt.Fprintln(writer, "NAME\tDESCRIPTION\tVERSION\tUPDATED")
			for _, record := range records {
				_, _ = fmt.Fprintf(writer, "%s\t%s\t%d\t%s\n", record.Name, record.Description, record.Version, record.UpdatedAt.UTC().Format("2006-01-02T15:04:05Z07:00"))
			}
			return writer.Flush()
		},
	}
}

func listLocalPipelines(cmd *cobra.Command) error {
	entries, err := os.ReadDir("pipelines")
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(entry.Name()))
		if ext != ".yaml" && ext != ".yml" {
			continue
		}
		if _, err := fmt.Fprintln(cmd.OutOrStdout(), strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))); err != nil {
			return err
		}
	}
	return nil
}

func newPostgresqlShowCommand(configPath *string) *cobra.Command {
	var pipelineName string
	command := &cobra.Command{
		Use:   "inspect [NAME]",
		Short: "inspect a pipeline from the selected store",
		Long:  "Inspect one pipeline from the selected store and write its YAML to stdout without parsing, trimming, or reformatting it.",
		Example: `  induction pipelines inspect --pipeline research
  induction pipelines inspect --store postgres --pipeline research`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if pipelineName != "" {
				args = []string{pipelineName}
			}
			if len(args) != 1 {
				return fmt.Errorf("--pipeline or NAME is required")
			}
			store, _ := cmd.Flags().GetString("store")
			if store != "postgres" {
				for _, extension := range []string{".yaml", ".yml"} {
					path := filepath.Join("pipelines", args[0]+extension)
					if data, readErr := os.ReadFile(path); readErr == nil {
						_, writeErr := cmd.OutOrStdout().Write(data)
						return writeErr
					}
				}
				return fmt.Errorf("local pipeline %q was not found", args[0])
			}
			_, resolver, err := loadPostgresResolver(*configPath)
			if err != nil {
				return err
			}
			defer resolver.Close()
			reference, err := configsource.PostgresReference(args[0])
			if err != nil {
				return err
			}
			result, err := resolver.Fetch(cmd.Context(), reference)
			if err != nil {
				return err
			}
			_, err = cmd.OutOrStdout().Write(result.Data)
			return err
		},
	}
	command.Flags().StringVar(&pipelineName, "pipeline", "", "pipeline name")
	return command
}

func newPostgresqlValidateCommand(configPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "validate NAME",
		Short: "fetch and validate a PostgreSQL pipeline",
		Long:  "Fetch one PostgreSQL pipeline and pass its exact YAML through the shared Induction parser, defaults, resource resolution, and validation path. No inference is started.",
		Example: `  induction pipelines validate --store postgres research
  induction --config production.yaml pipelines validate --store postgres cross-domain-research`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			store, _ := cmd.Flags().GetString("store")
			if store != "postgres" {
				path, err := localPipelinePath(args[0])
				if err != nil {
					return err
				}
				if _, err := induction.LoadPipeline(path); err != nil {
					return err
				}
				_, err = fmt.Fprintf(cmd.OutOrStdout(), "valid: %s\n", args[0])
				return err
			}
			cfg, resolver, err := loadPostgresResolver(*configPath)
			if err != nil {
				return err
			}
			defer resolver.Close()
			reference, err := configsource.PostgresReference(args[0])
			if err != nil {
				return err
			}
			if _, err := induction.LoadPipelineWithConfig(reference, cfg); err != nil {
				return err
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "valid: %s\n", args[0])
			return err
		},
	}
}

func localPipelinePath(name string) (string, error) {
	for _, extension := range []string{".yaml", ".yml"} {
		path := filepath.Join("pipelines", name+extension)
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
	}
	return "", fmt.Errorf("local pipeline %q was not found", name)
}

func newPostgresqlExportCommand(configPath *string) *cobra.Command {
	var output string
	command := &cobra.Command{
		Use:   "export NAME",
		Short: "write the exact PostgreSQL YAML to a local file",
		Long:  "Fetch one pipeline and save its exact stored YAML bytes to a local file with owner-only permissions. Existing files are overwritten by the operating system write operation.",
		Example: `  induction pipelines export --store postgres research --output ./tmp/research.yaml
  induction pipelines export --store postgres research --output /secure/pipelines/research.yaml`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if output == "" {
				return fmt.Errorf("--output is required")
			}
			_, resolver, err := loadPostgresResolver(*configPath)
			if err != nil {
				return err
			}
			defer resolver.Close()
			reference, err := configsource.PostgresReference(args[0])
			if err != nil {
				return err
			}
			result, err := resolver.Fetch(cmd.Context(), reference)
			if err != nil {
				return err
			}
			if err := os.WriteFile(output, result.Data, 0o600); err != nil {
				return fmt.Errorf("write exported pipeline %q: %w", output, err)
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "exported %s to %s\n", args[0], output)
			return err
		},
	}
	command.Flags().StringVar(&output, "output", "", "destination file")
	markRequiredFlagsForDisplay(command, "store", "output")
	return command
}

func newPostgresqlCheckCommand(configPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "check PostgreSQL configuration and connectivity",
		Long:  "Validate the enabled PostgreSQL configuration and establish a live connection using the reader DSN. Passwords are obtained through .pgpass or PGPASSFILE and are never printed.",
		Example: `  induction database check --backend postgres
  induction --config production.yaml database check --backend postgres`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, resolver, err := loadPostgresResolver(*configPath)
			if err != nil {
				return err
			}
			defer resolver.Close()
			if err := resolver.CheckPostgres(cmd.Context()); err != nil {
				return err
			}
			_, err = fmt.Fprintln(cmd.OutOrStdout(), "PostgreSQL connection ok")
			return err
		},
	}
}
