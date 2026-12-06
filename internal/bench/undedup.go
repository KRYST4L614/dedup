package bench

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"dedup/internal/dedup"
)

func runUndedup(ctx context.Context, cfg Config, root string, repeat int) (result Result, err error) {
	id := dedup.NewID()
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return result, err
	}

	defer func() {
		if e := removeRun(root, dir); err == nil {
			err = e
		}
	}()

	result = Result{Mode: "undedup", Repeat: repeat}

	type fileInfo struct{ filename, checksum string }

	var files []fileInfo

	start := time.Now()

	err = walkSources(ctx, cfg, func(_ string, reader io.Reader) error {
		filename := filepath.Join(dir, fmt.Sprintf("%08d.bin", len(files)))
		f, err := os.OpenFile(filename, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}

		h := sha256.New()
		n, copyErr := io.Copy(io.MultiWriter(f, h), reader)
		if copyErr == nil {
			copyErr = f.Sync()
		}

		closeErr := f.Close()
		if copyErr != nil {
			return copyErr
		}

		if closeErr != nil {
			return closeErr
		}

		files = append(files, fileInfo{filename: filename, checksum: hex.EncodeToString(h.Sum(nil))})
		result.Files++
		result.LogicalBytes += n
		return nil
	})
	result.WriteSeconds = time.Since(start).Seconds()
	if err != nil {
		return result, err
	}

	if result.Files == 0 {
		return result, fmt.Errorf("no files selected for undedup")
	}

	start = time.Now()
	for _, info := range files {
		if err := ctx.Err(); err != nil {
			return result, err
		}

		f, err := os.Open(info.filename)
		if err != nil {
			return result, err
		}

		h := sha256.New()
		_, copyErr := io.Copy(h, f)
		closeErr := f.Close()
		if copyErr != nil {
			return result, copyErr
		}

		if closeErr != nil {
			return result, closeErr
		}

		if hex.EncodeToString(h.Sum(nil)) != info.checksum {
			return result, fmt.Errorf("verification failed for %s", info.filename)
		}
	}

	result.ReadSeconds = time.Since(start).Seconds()
	result.Stats = dedup.Stats{
		Objects:         result.Files,
		LogicalBytes:    result.LogicalBytes,
		LiveUniqueBytes: result.LogicalBytes,
		ContainerBytes:  result.LogicalBytes,
	}
	if result.LogicalBytes > 0 {
		result.Stats.DedupRatio = 1
		result.Stats.StorageRatio = 1
	}

	return result, nil
}
