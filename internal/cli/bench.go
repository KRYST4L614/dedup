package cli

import (
	"fmt"

	"sabd/internal/bench"

	"github.com/spf13/cobra"
)

func (a *app) benchCommand() *cobra.Command {
	var filename string

	cmd := &cobra.Command{
		Use:   "bench",
		Short: "Run isolated benchmarks and print performance and storage tables",
		Args:  cobra.NoArgs,

		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := bench.Load(filename)
			if err != nil {
				return err
			}

			if cfg.HashOnly {
				fmt.Fprintln(cmd.ErrOrStderr(), "WARNING: unsafe hash-only collision benchmark")
			}

			return bench.Run(cmd.Context(), a.config, cfg, cmd.OutOrStdout(), cmd.ErrOrStderr())
		},
	}
	cmd.Flags().StringVar(
		&filename,
		"config",
		"configs/bench.example.json",
		"Bench JSON configuration",
	)
	return cmd
}
