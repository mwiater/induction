package cli

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

func newDatabaseCommand(configPath *string) *cobra.Command {
	database := &cobra.Command{Use: "database", Short: "manage Induction database setup"}
	check := newPostgresqlCheckCommand(configPath)
	check.Use = "check"
	check.Short = "check database configuration and connectivity"
	check.Flags().String("backend", "postgres", "database backend")
	check.PreRunE = validatePostgresBackend
	database.AddCommand(check)

	for _, action := range []string{"init", "status", "migrate"} {
		name := action
		short := map[string]string{"init": "initialize the Induction database", "status": "inspect the Induction database state", "migrate": "migrate the Induction database schema"}[name]
		command := &cobra.Command{Use: name, Short: short, Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
			_, resolver, err := loadPostgresResolver(*configPath)
			if err != nil {
				return err
			}
			defer resolver.Close()
			switch name {
			case "init":
				if err := resolver.InitPostgres(cmd.Context()); err != nil {
					return err
				}
				_, err = fmt.Fprintln(cmd.OutOrStdout(), "Induction database initialized")
				return err
			case "migrate":
				if err := resolver.MigratePostgres(cmd.Context()); err != nil {
					return err
				}
				_, err = fmt.Fprintln(cmd.OutOrStdout(), "Induction database migrated")
				return err
			case "status":
				status, err := resolver.StatusPostgres(cmd.Context())
				if err != nil {
					return err
				}
				return json.NewEncoder(cmd.OutOrStdout()).Encode(status)
			default:
				return fmt.Errorf("unsupported database action %s", name)
			}
		}}
		command.Flags().String("backend", "postgres", "database backend")
		command.PreRunE = validatePostgresBackend
		database.AddCommand(command)
	}
	return database
}

func validatePostgresBackend(cmd *cobra.Command, _ []string) error {
	backend, _ := cmd.Flags().GetString("backend")
	if backend != "postgres" {
		return fmt.Errorf("unsupported database backend %q; only postgres is available", backend)
	}
	return nil
}
