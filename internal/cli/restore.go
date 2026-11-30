// Команда restore: восстанавливает один загруженный файл по ID. Сохраняет результат только после
// проверки его целостности.
package cli

import (
	"os"

	"dedup/internal/dedup"
	"dedup/internal/storage/fs"
	"dedup/internal/storage/mongodb"

	"github.com/spf13/cobra"
)

// restoreCommand создаёт команду восстановления, требует путь назначения и удаляет непроверенный
// выходной файл при ошибке.
func (a *app) restoreCommand() *cobra.Command {
	var output string

	cmd := &cobra.Command{
		Use:   "restore <object-id>",
		Short: "Restore one file and verify its full SHA-256",
		Args:  cobra.ExactArgs(1),

		// Открывает хранилище для восстановления объекта, указанного в аргументах.
		RunE: func(cmd *cobra.Command, args []string) error {
			// Создаёт выходной файл, восстанавливает содержимое и подтверждает успешную проверку.
			return a.withStore(cmd.Context(), func(s *dedup.Service, _ *mongodb.Repository, _ *fs.Store) error {
				f, err := createOutput(output)
				if err != nil {
					return err
				}

				ok := false
				// Закрывает выходной файл и удаляет его, если восстановление не было подтверждено.
				defer func() {
					_ = f.Close()
					if !ok {
						_ = os.Remove(output)
					}
				}()

				object, err := s.Restore(cmd.Context(), args[0], f)
				if err != nil {
					return err
				}

				if err := f.Sync(); err != nil {
					return err
				}

				if err := f.Close(); err != nil {
					return err
				}

				ok = true
				return printJSON(
					cmd,
					map[string]any{
						"object_id": object.ID,
						"output":    output,
						"bytes":     object.Size,
						"verified":  true,
					},
				)
			})
		},
	}
	cmd.Flags().StringVarP(&output, "output", "o", "", "Output file (must not exist)")
	_ = cmd.MarkFlagRequired("output")
	return cmd
}
