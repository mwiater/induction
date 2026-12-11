package cli

import (
	"crypto/sha256"
	"encoding/hex"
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
		Use:   "postgresql",
		Short: "inspect and synchronize PostgreSQL pipeline configurations",
		Long:  "Inspect PostgreSQL-backed pipeline configurations with the reader connection, or manage them with the separately configured writer connection. The PostgreSQL source must be enabled in induction.yaml.",
		Example: `  induction postgresql check
  induction postgresql listPipelines
  induction postgresql syncPipelines
  induction postgresql addPipelines --pipeline pipelines/research.yaml
  induction postgresql removePipelines`,
	}
	command.AddCommand(newPostgresqlListCommand(configPath))
	command.AddCommand(newPostgresqlShowCommand(configPath))
	command.AddCommand(newPostgresqlValidateCommand(configPath))
	command.AddCommand(newPostgresqlExportCommand(configPath))
	command.AddCommand(newPostgresqlCompareCommand(configPath))
	command.AddCommand(newPostgresqlCheckCommand(configPath))
	command.AddCommand(newPostgresqlSyncCommand(configPath))
	command.AddCommand(newPostgresqlAddCommand(configPath))
	command.AddCommand(newPostgresqlRemoveCommand(configPath))
	command.AddCommand(newPostgresqlRunCommand(configPath))
	return command
}

func newPostgresqlAddCommand(configPath *string) *cobra.Command {
	var pipelinePath string
	command := &cobra.Command{
		Use:   "addPipelines",
		Short: "add one local pipeline to PostgreSQL",
		Long:  "Read one local YAML file and insert it into PostgreSQL. The filename stem becomes the remote pipeline name. The command fails if the local file is missing or that name already exists remotely; it never overwrites an existing row.",
		Example: `  induction postgresql addPipelines --pipeline pipelines/research.yaml
  induction --config production.yaml postgresql addPipelines --pipeline ./pipelines/cross-domain-research.yml`,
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
	return command
}

func newPostgresqlSyncCommand(configPath *string) *cobra.Command {
	var directory string
	command := &cobra.Command{
		Use:   "syncPipelines",
		Short: "add or update root pipeline YAML files in PostgreSQL",
		Long:  "Synchronize immediate .yaml and .yml files from the selected directory. Each filename stem is the database name. Missing rows are inserted and changed rows are updated in one transaction; database rows without a matching local file are preserved.",
		Example: `  induction postgresql syncPipelines
  induction postgresql syncPipelines --directory ./pipelines`,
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
		Use:   "listPipelines",
		Short: "list current PostgreSQL pipelines",
		Long:  "List current pipeline names, descriptions, versions, and update timestamps using the configured reader connection. This command does not modify the database.",
		Example: `  induction postgresql listPipelines
  induction --config production.yaml postgresql listPipelines`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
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

func newPostgresqlShowCommand(configPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "showPipelines NAME",
		Short: "print the exact YAML for a PostgreSQL pipeline",
		Long:  "Fetch one pipeline by its exact database name and write the stored YAML to stdout without parsing, trimming, or reformatting it.",
		Example: `  induction postgresql showPipelines research
  induction postgresql showPipelines research > /tmp/research.yaml`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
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
}

func newPostgresqlValidateCommand(configPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "validatePipelines NAME",
		Short: "fetch and validate a PostgreSQL pipeline",
		Long:  "Fetch one PostgreSQL pipeline and pass its exact YAML through the shared Induction parser, defaults, resource resolution, and validation path. No inference is started.",
		Example: `  induction postgresql validatePipelines research
  induction --config production.yaml postgresql validatePipelines cross-domain-research`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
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

func newPostgresqlExportCommand(configPath *string) *cobra.Command {
	var output string
	command := &cobra.Command{
		Use:   "exportPipelines NAME",
		Short: "write the exact PostgreSQL YAML to a local file",
		Long:  "Fetch one pipeline and save its exact stored YAML bytes to a local file with owner-only permissions. Existing files are overwritten by the operating system write operation.",
		Example: `  induction postgresql exportPipelines research --output ./tmp/research.yaml
  induction postgresql exportPipelines research --output /secure/pipelines/research.yaml`,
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
	return command
}

func newPostgresqlCompareCommand(configPath *string) *cobra.Command {
	var file string
	command := &cobra.Command{
		Use:   "comparePipelines NAME",
		Short: "compare PostgreSQL YAML with a local file",
		Long:  "Compare the exact PostgreSQL content with a local file using SHA-256. The command prints a match on success and exits nonzero with both hashes when the files differ.",
		Example: `  induction postgresql comparePipelines research --file pipelines/research.yaml
  induction postgresql comparePipelines cross-domain-research --file /tmp/exported.yaml`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if file == "" {
				return fmt.Errorf("--file is required")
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
			local, err := os.ReadFile(file)
			if err != nil {
				return fmt.Errorf("read comparison file %q: %w", file, err)
			}
			localHash := sha256.Sum256(local)
			localSHA := hex.EncodeToString(localHash[:])
			if localSHA != result.SHA256 {
				return fmt.Errorf("pipeline %q differs (postgres sha256=%s local sha256=%s)", args[0], result.SHA256, localSHA)
			}
			_, err = fmt.Fprintf(cmd.OutOrStdout(), "match: %s sha256=%s\n", args[0], result.SHA256)
			return err
		},
	}
	command.Flags().StringVar(&file, "file", "", "local YAML file")
	return command
}

func newPostgresqlCheckCommand(configPath *string) *cobra.Command {
	return &cobra.Command{
		Use:   "check",
		Short: "check PostgreSQL configuration and connectivity",
		Long:  "Validate the enabled PostgreSQL configuration and establish a live connection using the reader DSN. Passwords are obtained through .pgpass or PGPASSFILE and are never printed.",
		Example: `  induction postgresql check
  induction --config production.yaml postgresql check`,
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
