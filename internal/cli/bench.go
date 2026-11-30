// Команда bench: читает конфигурацию измерений и запускает сравнение вариантов хранилища.
// Направляет таблицы результатов в CLI, а сообщения о ходе работы — в поток ошибок.
package cli

import (
	"dedup/internal/bench"

	"github.com/spf13/cobra"
)

// benchCommand создаёт команду измерений с флагом конфигурации и запускает исполнитель bench.
func (a *app) benchCommand() *cobra.Command {
	var filename string

	cmd := &cobra.Command{
		Use:   "bench",
		Short: "Run isolated benchmarks and print performance and storage tables",
		Args:  cobra.NoArgs,

		// Загружает конфигурацию bench и передаёт результаты измерений в выходной поток CLI.
		RunE: func(cmd *cobra.Command, _ []string) error {
			cfg, err := bench.Load(filename)
			if err != nil {
				return err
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
