// Выбор и обход локального источника: отдельного файла или каталога. Передаёт содержимое
// обработчику и завершает выборку при достижении заданных лимитов.
package source

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Walk проверяет параметры источника и запускает обход, считая достижение лимита штатным
// завершением.
func Walk(ctx context.Context, target string, opt Options, visit Visitor) error {
	if opt.Archive == "" {
		opt.Archive = "auto"
	}

	if opt.Archive != "auto" && opt.Archive != "none" && opt.Archive != "tar.gz" {
		return fmt.Errorf("archive must be auto, none or tar.gz")
	}

	if opt.MaxFiles < 0 || opt.MaxBytes < 0 {
		return fmt.Errorf("source limits cannot be negative")
	}

	w := &walker{ctx: ctx, opt: opt, visit: visit}
	err := w.walk(target)
	if errors.Is(err, errLimit) {
		return nil
	}

	return err
}

// walk открывает локальный файл или обходит каталог для обработки содержащихся в нём файлов.
func (w *walker) walk(target string) error {
	info, err := os.Stat(target)
	if err != nil {
		return err
	}

	if !info.IsDir() {
		return w.local(target, filepath.Base(target))
	}

	// Обрабатывает обычные файлы каталога, пропуская каталоги и символические ссылки.
	return filepath.WalkDir(target, func(filename string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			return nil
		}

		info, err := entry.Info()
		if err != nil {
			return err
		}

		if !info.Mode().IsRegular() {
			return nil
		}

		name, err := filepath.Rel(target, filename)
		if err != nil {
			return err
		}

		return w.local(filename, filepath.ToSlash(name))
	})
}

// local открывает обычный локальный файл и передаёт его поток на распаковку или обработку.
func (w *walker) local(filename, name string) error {
	f, err := os.Open(filename)
	if err != nil {
		return err
	}

	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return err
	}

	if !info.Mode().IsRegular() {
		return fmt.Errorf("source is not a regular file: %s", filename)
	}

	return w.stream(name, info.Size(), f)
}
