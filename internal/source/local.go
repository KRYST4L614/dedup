package source

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
)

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

func (w *walker) walk(target string) error {
	if strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") {
		r, err := OpenHTTP(w.ctx, target)
		if err != nil {
			return err
		}

		defer r.Close()

		u, _ := url.Parse(target)
		return w.stream(path.Base(u.Path), -1, r)
	}

	info, err := os.Stat(target)
	if err != nil {
		return err
	}

	if !info.IsDir() {
		return w.local(target, filepath.Base(target))
	}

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
