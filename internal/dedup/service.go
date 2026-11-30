// Контракты хранилищ и общее состояние сервиса дедупликации. Содержит чтение с
// переиспользованием буфера и откат незавершённых загрузок.
package dedup

import (
	"context"
	"io"

	"dedup/internal/hash"
)

type Repository interface {
	// CreateObject регистрирует исходный файл перед сохранением его блоков.
	CreateObject(context.Context, Object) error
	// CompleteObject публикует метаданные полностью загруженного файла.
	CompleteObject(context.Context, Object) error
	// Object получает сведения об исходном файле по его ID.
	Object(context.Context, string) (Object, error)
	// Pending перечисляет незавершённые загрузки для последующего отката.
	Pending(context.Context) ([]Object, error)
	// Abort удаляет ссылки незавершённого объекта и корректирует счётчики блоков.
	Abort(context.Context, string) error
	// Candidates ищет блоки по алгоритму и хешам для проверки совпадения содержимого.
	Candidates(context.Context, string, []string) ([]Chunk, error)
	// AddChunks сохраняет метаданные новых уникальных блоков.
	AddChunks(context.Context, []Chunk) error
	// AddPage сохраняет упорядоченные ссылки страницы и увеличивает счётчики её блоков.
	AddPage(context.Context, Page) error
	// Pages передаёт страницы обработчику в порядке сборки исходного файла.
	Pages(context.Context, string, func(Page) error) error
	// Chunks получает расположение блоков по их ID для чтения содержимого.
	Chunks(context.Context, []string) ([]Chunk, error)
}

type BlockStore interface {
	// Append записывает байты блока и возвращает имя контейнера со смещением.
	Append([]byte) (file string, offset int64, err error)
	// Read возвращает содержимое блока по его расположению в контейнере.
	Read(Chunk) ([]byte, error)
	// Sync подтверждает запись изменённых байтов перед публикацией метаданных.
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

// read читает блок в переиспользуемый буфер, если реализация хранилища поддерживает такой режим.
func (s *Service) read(c Chunk) ([]byte, error) {
	if store, ok := s.Store.(interface {
		// ReadInto читает блок в переданный буфер, сокращая выделение памяти при повторных чтениях.
		ReadInto(Chunk, []byte) ([]byte, error)
	}); ok {
		data, err := store.ReadInto(c, s.readBuffer)
		s.readBuffer = data
		return data, err
	}

	return s.Store.Read(c)
}

// Recover откатывает оставшиеся pending-объекты, чтобы убрать ссылки прерванных загрузок.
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

// writeAll записывает срез получателю и превращает запись без ошибки, но неполной длины в
// io.ErrShortWrite.
func writeAll(w io.Writer, p []byte) error {
	n, err := w.Write(p)
	if err == nil && n != len(p) {
		return io.ErrShortWrite
	}

	return err
}
