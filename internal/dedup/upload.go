// Сценарий загрузки: разбивает файл, ищет совпадающие блоки и сохраняет новые. Публикует
// страницы ссылок после записи данных и завершает объект с контрольной суммой файла.
package dedup

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"time"

	"dedup/internal/chunker"
)

// NewID создаёт случайный 128-битный ID и возвращает hex-строку для объектов, блоков и партий.
func NewID() string {
	var value [16]byte

	if _, err := rand.Read(value[:]); err != nil {
		panic(err)
	}

	return hex.EncodeToString(value[:])
}

// Upload загружает поток пакетами, сравнивает кандидатов побайтово и сохраняет порядок блоков.
// При успехе публикует объект, при ошибке откатывает его ссылки.
func (s *Service) Upload(ctx context.Context, r io.Reader, opt UploadOptions) (object Object, err error) {
	if err = chunker.ValidateSize(opt.BlockSize); err != nil {
		return object, err
	}

	if opt.Workers < 0 || opt.Workers > 256 {
		return object, fmt.Errorf("workers must be between 0 and 256")
	}

	object = Object{ID: NewID(), BatchID: opt.BatchID, Name: opt.Name,
		State: "pending", BlockSize: opt.BlockSize, Algorithm: opt.Hasher.Key(),
		CreatedAt: time.Now().UTC()}
	if err = s.Repo.CreateObject(ctx, object); err != nil {
		return object, err
	}

	// При ошибке откатывает ссылки объекта с отдельным контекстом для завершения очистки.
	defer func() {
		if err != nil {
			cleanup, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()

			if abortErr := s.Repo.Abort(cleanup, object.ID); abortErr != nil {
				err = fmt.Errorf("%w; rollback pending (will retry next write): %v", err, abortErr)
			}
		}
	}()

	checksum := sha256.New()
	reader := io.TeeReader(r, checksum)
	batchSize := (4 * 1024 * 1024) / opt.BlockSize
	if batchSize < 1 {
		batchSize = 1
	}

	if batchSize > 256 {
		batchSize = 256
	}

	bufferSize := batchSize * opt.BlockSize
	if cap(s.uploadBuffer) < bufferSize {
		s.uploadBuffer = make([]byte, bufferSize)
	}

	s.uploadBuffer = s.uploadBuffer[:bufferSize]
	for pageNumber := 0; ; pageNumber++ {
		if err = ctx.Err(); err != nil {
			return object, err
		}

		blocks, readErr := chunker.ReadBatch(reader, s.uploadBuffer, opt.BlockSize)
		if readErr != nil {
			return object, readErr
		}

		if len(blocks) == 0 {
			break
		}

		hashes, hashErr := opt.Hasher.SumBatch(ctx, blocks, opt.Workers)
		if hashErr != nil {
			return object, hashErr
		}

		byHash, findErr := s.candidates(ctx, opt.Hasher.Key(), hashes)
		if findErr != nil {
			return object, findErr
		}

		page := Page{ObjectID: object.ID, Number: pageNumber}

		var added []Chunk

		for i, block := range blocks {
			var match *Chunk

			for _, candidate := range byHash[hashes[i]] {
				if candidate.Size != len(block) {
					continue
				}

				stored, readErr := s.read(candidate)
				if readErr != nil {
					return object, readErr
				}

				if bytes.Equal(stored, block) {
					copy := candidate
					match = &copy
					break
				}
			}

			if match == nil {
				file, offset, appendErr := s.Store.Append(block)
				if appendErr != nil {
					return object, appendErr
				}

				c := Chunk{
					ID:        NewID(),
					Algorithm: opt.Hasher.Key(),
					Hash:      hashes[i],
					File:      file,
					Offset:    offset,
					Size:      len(block),
				}
				added = append(added, c)
				byHash[c.Hash] = append(byHash[c.Hash], c)
				match = &c
				object.NewChunks++
				object.NewBytes += int64(len(block))
			} else {
				object.ReusedChunks++
				object.ReusedBytes += int64(len(block))
			}

			page.Chunks = append(page.Chunks, match.ID)
			object.Size += int64(len(block))
			object.Blocks++
		}

		if len(added) > 0 {
			if err = s.Store.Sync(); err != nil {
				return object, err
			}

			if err = s.Repo.AddChunks(ctx, added); err != nil {
				return object, err
			}
		}

		if s.cache != nil {
			for h, candidates := range byHash {
				s.cache.put(opt.Hasher.Key()+"/"+h, candidates)
			}
		}

		if err = s.Repo.AddPage(ctx, page); err != nil {
			return object, err
		}
	}

	object.SHA256 = hex.EncodeToString(checksum.Sum(nil))
	object.State = "complete"
	err = s.Repo.CompleteObject(ctx, object)
	return object, err
}
