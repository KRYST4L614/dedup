// Восстановление исходного файла по страницам ссылок на блоки. Проверяет размер, количество
// блоков и полный SHA-256 восстановленного содержимого.
package dedup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
)

var ErrVerification = errors.New("restoration verification failed")

// Restore читает блоки завершённого объекта в исходном порядке и записывает их получателю,
// возвращая ошибку при несовпадении контрольных характеристик.
func (s *Service) Restore(ctx context.Context, id string, w io.Writer) (Object, error) {
	object, err := s.Repo.Object(ctx, id)
	if err != nil {
		return object, err
	}

	if object.State != "complete" {
		return object, fmt.Errorf("object %s is %s", id, object.State)
	}

	checksum := sha256.New()
	writer := io.MultiWriter(w, checksum)

	var size, count int64

	// Получает блоки страницы и передаёт их байты получателю в исходном порядке.
	err = s.Repo.Pages(ctx, id, func(page Page) error {
		if err := ctx.Err(); err != nil {
			return err
		}

		chunks, err := s.Repo.Chunks(ctx, page.Chunks)
		if err != nil {
			return err
		}

		byID := make(map[string]Chunk, len(chunks))
		for _, c := range chunks {
			byID[c.ID] = c
		}

		for _, chunkID := range page.Chunks {
			c, ok := byID[chunkID]
			if !ok {
				return fmt.Errorf("missing chunk %s", chunkID)
			}

			data, err := s.read(c)
			if err != nil {
				return err
			}

			if err := writeAll(writer, data); err != nil {
				return err
			}

			size += int64(len(data))
			count++
		}

		return nil
	})
	if err != nil {
		return object, err
	}

	if size != object.Size || count != object.Blocks || hex.EncodeToString(checksum.Sum(nil)) != object.SHA256 {
		return object, fmt.Errorf("%w for %s", ErrVerification, id)
	}

	return object, nil
}
