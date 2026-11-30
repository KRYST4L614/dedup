// Сборка CLI: регистрирует команды и общие флаги, открывает хранилища. Содержит общие операции
// вывода JSON и безопасного создания выходных файлов.
package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"dedup/internal/config"
	"dedup/internal/dedup"
	"dedup/internal/storage/fs"
	"dedup/internal/storage/mongodb"

	"github.com/spf13/cobra"
)

type app struct{ config config.Config }

// NewRoot создаёт корневую команду Cobra и подключает команды с общими настройками.
func NewRoot() *cobra.Command {
	a := &app{config: config.Default()}
	root := &cobra.Command{
		Use:           "dedup",
		Short:         "Block-level deduplication research prototype",
		SilenceUsage:  true,
		SilenceErrors: true,
		CompletionOptions: cobra.CompletionOptions{
			DisableDefaultCmd: true,
		},
	}
	root.PersistentFlags().StringVar(
		&a.config.MongoURI,
		"mongo-uri",
		a.config.MongoURI,
		"MongoDB replica-set URI",
	)
	root.PersistentFlags().StringVar(
		&a.config.Database,
		"database",
		a.config.Database,
		"MongoDB database",
	)
	root.PersistentFlags().StringVar(
		&a.config.DataDir,
		"data-dir",
		a.config.DataDir,
		"Block storage directory",
	)
	root.AddCommand(
		a.uploadCommand(),
		a.restoreCommand(),
		a.statsCommand(),
		a.listCommand(),
		a.benchCommand(),
	)
	return root
}

// withStore блокирует каталог, открывает MongoDB и контейнеры, восстанавливает незавершённые
// операции и вызывает обработчик с готовыми зависимостями.
func (a *app) withStore(ctx context.Context, fn func(*dedup.Service, *mongodb.Repository, *fs.Store) error) error {
	if err := a.config.Validate(); err != nil {
		return err
	}

	unlock, err := fs.Lock(a.config.DataDir)
	if err != nil {
		return err
	}

	defer unlock()

	store, err := fs.Open(filepath.Join(a.config.DataDir, "blocks"))
	if err != nil {
		return err
	}

	defer store.Close()

	repo, err := mongodb.Open(ctx, a.config.MongoURI, a.config.Database, a.config.DataDir)
	if err != nil {
		return err
	}

	// Закрывает MongoDB с отдельным таймаутом даже после отмены основной команды.
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		_ = repo.Close(cleanup)
	}()

	service := &dedup.Service{Repo: repo, Store: store, CacheEntries: dedup.DefaultCacheEntries}
	if err := service.Recover(ctx); err != nil {
		return fmt.Errorf("recover pending objects: %w", err)
	}

	return fn(service, repo, store)
}

// printJSON печатает результат команды как форматированный JSON в её выходной поток.
func printJSON(cmd *cobra.Command, value any) error {
	encoder := json.NewEncoder(cmd.OutOrStdout())
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

// createOutput создаёт родительские каталоги и новый выходной файл, исключая перезапись
// существующего.
func createOutput(filename string) (*os.File, error) {
	if err := os.MkdirAll(filepath.Dir(filename), 0755); err != nil {
		return nil, err
	}

	return os.OpenFile(filename, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
}
