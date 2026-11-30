// Зависимости и общие операции сервиса дедупликации: чтение блоков и откат незавершённых загрузок.
package dedup

import (
	"context"
	"io"

	"dedup/internal/hash"
)

type Repository interface {
	CreateObject(context.Context, Object) error

	CompleteObject(context.Context, Object) error

	Object(context.Context, string) (Object, error)

	Pending(context.Context) ([]Object, error)

	Abort(context.Context, string) error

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
	Repo             Repository
	Store            BlockStore
	CacheEntries     int
	CandidateQueries int64
	CacheHits        int64
	cache            *candidateCache
	uploadBuffer     []byte
	readBuffer       []byte
}

type UploadOptions struct {
	BatchID   string
	Name      string
	BlockSize int
	Hasher    hash.Hasher
	Workers   int
}

// read читает блок, по возможности переиспользуя буфер для сокращения выделений памяти.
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

// Recover откатывает незавершённые загрузки, чтобы убрать их ссылки после сбоя.
func (s *Service) Recover(ctx context.Context) error {
	objects, err := s.Repo.Pending(ctx)
	if err != nil {
		return err
	}

	for _, object := range objects {
		if err := s.Repo.Abort(ctx, object.ID); err != nil {
			return err
		}
	}

	return nil
}

// writeAll записывает переданные байты и сообщает о неполной записи, даже если получатель не вернул ошибку.
func writeAll(w io.Writer, p []byte) error {
	n, err := w.Write(p)
	if err == nil && n != len(p) {
		return io.ErrShortWrite
	}

	return err
}
