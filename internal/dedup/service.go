package dedup

import (
	"context"
	"io"

	"dedup/internal/hash"
)

type Repository interface {
	CreateObject(context.Context, Object) error

	Object(context.Context, string) (Object, error)

	Candidates(context.Context, string, []string) ([]Chunk, error)

	AddChunks(context.Context, []Chunk) error

	AddPage(context.Context, Page) error

	Pages(context.Context, string, func(Page) error) error

	Chunks(context.Context, []string) ([]Chunk, error)
}

type BlockStore interface {
	Append([]byte) (file string, offset int64, err error)

	Read(Chunk) ([]byte, error)

	Sync() error
}

type Service struct {
	Repo         Repository
	Store        BlockStore
	cache        *candidateCache
	uploadBuffer []byte
	readBuffer   []byte
}

type UploadOptions struct {
	Name      string
	BlockSize int
	Hasher    hash.Hasher

	// Progress receives the cumulative file size after each stored manifest page.
	Progress func(int64)
}

func (s *Service) read(c Chunk) ([]byte, error) {
	if store, ok := s.Store.(interface {
		ReadInto(Chunk, []byte) ([]byte, error)
	}); ok {
		data, err := store.ReadInto(c, s.readBuffer)
		s.readBuffer = data
		return data, err
	}

	return s.Store.Read(c)
}

func writeAll(w io.Writer, p []byte) error {
	n, err := w.Write(p)
	if err == nil && n != len(p) {
		return io.ErrShortWrite
	}

	return err
}
