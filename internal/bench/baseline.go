// Базовый прогон без дедупликации для сравнения с блочным хранилищем. Измеряет запись обычных
// файлов и чтение с проверкой SHA-256, затем удаляет временные данные.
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

// runBaseline измеряет обычную запись с синхронизацией и последующее чтение файлов, проверяя
// контрольные суммы для сравнения с дедупликацией.
func runBaseline(ctx context.Context, cfg Config, root string, repeat int) (result Result, err error) {
	id := dedup.NewID()
	dir := filepath.Join(root, id)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return result, err
	}

	// Удаляет обычные файлы базового прогона после измерений или при ошибке.
	defer func() {
		if e := removeRun(root, dir); err == nil {
			err = e
		}
	}()

	result = Result{Mode: "baseline", RunID: id, Repeat: repeat}
	type fileInfo struct{ filename, checksum string }

	var files []fileInfo

	start := time.Now()
	// Записывает очередной исходный файл и сохраняет его контрольную сумму для проверки чтения.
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
		return result, fmt.Errorf("no files selected for baseline")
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
			result.ErrorFiles++
		}
	}

	result.ReadSeconds = time.Since(start).Seconds()
	result.Stats = dedup.Stats{
		Objects:         result.Files,
		LogicalBytes:    result.LogicalBytes,
		UniqueBytes:     result.LogicalBytes,
		LiveUniqueBytes: result.LogicalBytes,
		ContainerBytes:  result.LogicalBytes,
		TotalBytes:      result.LogicalBytes,
	}
	return result, nil
}
