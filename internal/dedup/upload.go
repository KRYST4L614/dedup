package dedup

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"io"

	"dedup/internal/chunker"
)

func NewID() string {

	var value [16]byte

	if _, err := rand.Read(value[:]); err != nil {
		panic(err)
	}

	return hex.EncodeToString(value[:])
}

func (s *Service) Upload(ctx context.Context, r io.Reader, opt UploadOptions) (object Object, err error) {
	if err = chunker.ValidateSize(opt.BlockSize); err != nil {
		return object, err
	}

	algorithm := opt.Hasher.Key()
	object = Object{ID: NewID(), Name: opt.Name,
		BlockSize: opt.BlockSize, Algorithm: algorithm}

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

		hashes, hashErr := opt.Hasher.SumBatch(ctx, blocks)
		if hashErr != nil {
			return object, hashErr
		}

		byHash, findErr := s.candidates(ctx, algorithm, hashes)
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
					Algorithm: algorithm,
					Hash:      hashes[i],
					File:      file,
					Offset:    offset,
					Size:      len(block),
				}
				added = append(added, c)
				byHash[c.Hash] = append(byHash[c.Hash], c)
				match = &c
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

		for h, candidates := range byHash {
			s.cache.put(algorithm+"/"+h, candidates)
		}

		if err = s.Repo.AddPage(ctx, page); err != nil {
			return object, err
		}
		if opt.Progress != nil {
			opt.Progress(object.Size)
		}
	}

	object.SHA256 = hex.EncodeToString(checksum.Sum(nil))

	err = s.Repo.CreateObject(ctx, object)
	return object, err
}
