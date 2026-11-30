// Потоковая распаковка gzip/tar и применение лимитов выборки файлов. Пропускает служебные записи
// архива и проверяет имена перед передачей содержимого обработчику.
package source

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
)

var errLimit = errors.New("source limit reached")

type Options struct {
	Archive  string
	MaxFiles int
	MaxBytes int64
}

type Visitor func(name string, r io.Reader) error

type walker struct {
	ctx   context.Context
	opt   Options
	visit Visitor
	files int
	bytes int64
}

// entry проверяет отмену и лимиты, передаёт очередной файл обработчику и учитывает его объём.
func (w *walker) entry(name string, size int64, r io.Reader) error {
	if err := w.ctx.Err(); err != nil {
		return err
	}

	if w.opt.MaxFiles > 0 && w.files >= w.opt.MaxFiles {
		return errLimit
	}

	if w.opt.MaxBytes > 0 && (size < 0 || w.bytes+size > w.opt.MaxBytes) {
		return errLimit
	}

	if err := w.visit(name, &contextReader{ctx: w.ctx, reader: r}); err != nil {
		return err
	}

	w.files++
	if size > 0 {
		w.bytes += size
	}

	return nil
}

// stream выбирает обычное чтение или распаковку tar.gz; при полном чтении проверяет хвост gzip.
func (w *walker) stream(name string, size int64, r io.Reader) error {
	mode := w.opt.Archive
	if mode == "auto" {
		mode = "none"
		if strings.HasSuffix(strings.ToLower(name), ".tar.gz") || strings.HasSuffix(strings.ToLower(name), ".tgz") {
			mode = "tar.gz"
		}
	}

	if mode == "none" {
		return w.entry(name, size, r)
	}

	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}

	defer gz.Close()

	tr := tar.NewReader(gz)
	for {
		header, err := tr.Next()
		if err == io.EOF {

			_, err = io.Copy(io.Discard, &contextReader{ctx: w.ctx, reader: gz})
			return err
		}

		if err != nil {
			return err
		}

		if header.Typeflag != tar.TypeReg && header.Typeflag != tar.TypeRegA {
			continue
		}

		clean := path.Clean(header.Name)
		if clean == "." || strings.HasPrefix(clean, "../") || path.IsAbs(clean) || strings.ContainsAny(clean, `\:`) {
			return fmt.Errorf("unsafe archive entry %q", header.Name)
		}

		if err := w.entry(clean, header.Size, tr); err != nil {
			return err
		}
	}
}

type contextReader struct {
	ctx    context.Context
	reader io.Reader
}

// Read проверяет отмену контекста перед очередным чтением, чтобы остановить обработку потока.
func (r *contextReader) Read(p []byte) (int, error) {
	if err := r.ctx.Err(); err != nil {
		return 0, err
	}

	return r.reader.Read(p)
}
