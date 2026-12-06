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

func runUndedup(ctx context.Context, cfg Config, root string, repeat int, log io.Writer) (result Result, err error) {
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

	type fileInfo struct{ name, filename, checksum string }

	var files []fileInfo

	writeProgress := newRunProgress(log, "Write")
	start := time.Now()

	err = walkSources(ctx, cfg, func(name string, reader io.Reader) error {
		writeProgress.beginFile(name)
		filename := filepath.Join(dir, fmt.Sprintf("%08d.bin", len(files)))
		f, err := os.OpenFile(filename, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}

		h := sha256.New()
		writer := &progressWriter{writer: io.MultiWriter(f, h), progress: writeProgress}
		n, copyErr := io.Copy(writer, reader)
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

		files = append(files, fileInfo{name: name, filename: filename, checksum: hex.EncodeToString(h.Sum(nil))})
		result.Files++
		result.LogicalBytes += n
		writeProgress.completeFile(n)
		return nil
	})
	result.WriteSeconds = time.Since(start).Seconds()
	if err != nil {
		return result, err
	}
	writeProgress.print(true)

	if result.Files == 0 {
		return result, fmt.Errorf("no files selected for undedup")
	}

	readProgress := newRunProgress(log, "Read")
	start = time.Now()
	for _, info := range files {
		if err := ctx.Err(); err != nil {
			return result, err
		}

		readProgress.beginFile(info.name)
		f, err := os.Open(info.filename)
		if err != nil {
			return result, err
		}

		h := sha256.New()
		writer := &progressWriter{writer: h, progress: readProgress}
		n, copyErr := io.Copy(writer, f)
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
		readProgress.completeFile(n)
	}

	result.ReadSeconds = time.Since(start).Seconds()
	readProgress.print(true)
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
