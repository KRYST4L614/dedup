package fs

import (
	"fmt"
	"os"
	"path/filepath"
)

func Lock(dir string) (func(), error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}

	path := filepath.Join(dir, ".dedup.lock")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return nil, fmt.Errorf(
			"lock %s: %w; after a crash, confirm no dedup process is running before removing this file",
			path,
			err,
		)
	}

	_, err = fmt.Fprintf(f, "pid=%d\n", os.Getpid())
	closeErr := f.Close()
	if err != nil || closeErr != nil {
		_ = os.Remove(path)
		if err != nil {
			return nil, err
		}

		return nil, closeErr
	}

	return func() { _ = os.Remove(path) }, nil
}
