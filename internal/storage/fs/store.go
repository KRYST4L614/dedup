// Локальное хранилище уникальных блоков в бинарных контейнерах. Читает блоки по смещению и
// длине, синхронизирует запись и кеширует открытые файлы чтения.
package fs

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"dedup/internal/dedup"
)

const containerLimit = 256 * 1024 * 1024

type Store struct {
	dir         string
	file        *os.File
	name        string
	offset      int64
	readers     map[string]*os.File
	readerOrder []string
	dirty       bool
}

// Open создаёт каталог при необходимости и подготавливает файловое хранилище к работе.
func Open(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, err
	}

	return &Store{dir: dir, readers: make(map[string]*os.File)}, nil
}

// Append дописывает байты блока и возвращает имя контейнера со смещением. При заполнении
// контейнера синхронизирует его и открывает следующий.
func (s *Store) Append(data []byte) (string, int64, error) {
	if s.file == nil || s.offset+int64(len(data)) > containerLimit {
		if err := s.closeWriter(); err != nil {
			return "", 0, err
		}

		s.name = "data-" + dedup.NewID() + ".bin"
		f, err := os.OpenFile(filepath.Join(s.dir, s.name), os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if err != nil {
			return "", 0, err
		}

		s.file, s.offset = f, 0
	}

	offset := s.offset
	n, err := s.file.Write(data)
	s.offset += int64(n)
	s.dirty = s.dirty || n > 0
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}

	return s.name, offset, err
}

// Read читает блок в отдельный буфер по сохранённым метаданным его расположения.
func (s *Store) Read(c dedup.Chunk) ([]byte, error) {
	return s.ReadInto(c, nil)
}

// ReadInto проверяет расположение блока и читает его, переиспользуя буфер достаточной ёмкости.
// Возвращённые байты действуют до следующего использования этого буфера.
func (s *Store) ReadInto(c dedup.Chunk, buffer []byte) ([]byte, error) {
	if filepath.Base(c.File) != c.File || strings.ContainsAny(c.File, `/\:`) ||
		c.Offset < 0 || c.Size < 1 || c.Size > 16*1024*1024 {
		return nil, fmt.Errorf("invalid chunk location: %s", c.ID)
	}

	f := s.file
	if f == nil || c.File != s.name {
		var err error

		f = s.readers[c.File]
		if f == nil {
			f, err = os.Open(filepath.Join(s.dir, c.File))
			if err != nil {
				return nil, err
			}

			if len(s.readerOrder) >= 16 {
				old := s.readerOrder[0]
				_ = s.readers[old].Close()
				delete(s.readers, old)
				s.readerOrder = s.readerOrder[1:]
			}

			s.readers[c.File] = f
			s.readerOrder = append(s.readerOrder, c.File)
		}
	}

	data := buffer
	if cap(data) < c.Size {
		data = make([]byte, c.Size)
	} else {
		data = data[:c.Size]
	}

	_, err := f.ReadAt(data, c.Offset)
	return data, err
}

// Sync синхронизирует изменённый контейнер с диском перед публикацией расположений блоков в БД.
func (s *Store) Sync() error {
	if s.file == nil || !s.dirty {
		return nil
	}

	if err := s.file.Sync(); err != nil {
		return err
	}

	s.dirty = false
	return nil
}

// closeWriter синхронизирует и закрывает активный контейнер перед сменой файла или завершением
// работы.
func (s *Store) closeWriter() error {
	if s.file == nil {
		return nil
	}

	if err := s.Sync(); err != nil {
		return err
	}

	err := s.file.Close()
	s.file = nil
	return err
}

// Close завершает запись и закрывает кешированные файлы чтения, освобождая дескрипторы.
func (s *Store) Close() error {
	err := s.closeWriter()
	for name, f := range s.readers {
		if closeErr := f.Close(); err == nil {
			err = closeErr
		}

		delete(s.readers, name)
	}

	s.readerOrder = nil
	return err
}

// Bytes суммирует длины бинарных контейнеров для учёта фактически записанных байтов.
func (s *Store) Bytes() (int64, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return 0, err
	}

	var size int64

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".bin") {
			continue
		}

		info, err := entry.Info()
		if err != nil {
			return 0, err
		}

		size += info.Size()
	}

	return size, nil
}
