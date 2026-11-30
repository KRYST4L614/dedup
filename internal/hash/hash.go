// Вычисление хешей блоков: выбор алгоритма, усечение отпечатков и пакетная обработка.
package hash

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	stdhash "hash"
	"runtime"
	"sync"
)

type Hasher struct {
	Algorithm string
	Bits      int
	newHash   func() stdhash.Hash
}

// SumBatch вычисляет хеши пакета с учётом отмены, сохраняя порядок блоков; большие пакеты обрабатывает параллельно.
func (h Hasher) SumBatch(ctx context.Context, blocks [][]byte, workers int) ([]string, error) {
	if workers < 0 || workers > 256 {
		return nil, fmt.Errorf("workers must be between 0 and 256")
	}

	if workers == 0 {
		workers = runtime.GOMAXPROCS(0)
		if workers > 8 {
			workers = 8
		}
	}

	var size int

	for _, block := range blocks {
		size += len(block)
	}

	if size < 256*1024 {
		workers = 1
	}

	if workers > len(blocks) {
		workers = len(blocks)
	}

	results := make([]string, len(blocks))

	var wg sync.WaitGroup

	run := func(worker int) {
		x := h.newHash()
		buffer := make([]byte, 0, x.Size())
		for i := worker; i < len(blocks); i += workers {
			if ctx.Err() != nil {
				return
			}

			x.Reset()
			_, _ = x.Write(blocks[i])
			b := x.Sum(buffer[:0])[:(h.Bits+7)/8]
			if remainder := h.Bits % 8; remainder != 0 {
				b[len(b)-1] &= byte(0xff << (8 - remainder))
			}

			results[i] = hex.EncodeToString(b)
		}
	}
	if workers == 1 {
		run(0)
		return results, ctx.Err()
	}

	for worker := 0; worker < workers; worker++ {
		wg.Add(1)

		go func(worker int) { defer wg.Done(); run(worker) }(worker)
	}

	wg.Wait()
	return results, ctx.Err()
}

// New проверяет алгоритм и длину отпечатка и создаёт хешер; ноль бит означает полный хеш.
func New(algorithm string, bits int) (Hasher, error) {
	h := Hasher{Algorithm: algorithm}
	switch algorithm {
	case "md5":
		h.newHash = md5.New
	case "sha256":
		h.newHash = sha256.New
	case "sha512":
		h.newHash = sha512.New
	default:
		return h, fmt.Errorf("unsupported hash %q (use md5, sha256 or sha512)", algorithm)
	}

	max := h.newHash().Size() * 8
	if bits < 0 || bits > max {
		return h, fmt.Errorf("hash bits must be between 0 and %d", max)
	}

	if bits == 0 {
		bits = max
	}

	h.Bits = bits
	return h, nil
}

// Key возвращает ключ алгоритма и длины отпечатка для поиска совместимых блоков.
func (h Hasher) Key() string { return fmt.Sprintf("%s:%d", h.Algorithm, h.Bits) }

// Sum возвращает hex-отпечаток блока заданной длины для поиска совпадений.
func (h Hasher) Sum(data []byte) string {
	x := h.newHash()
	_, _ = x.Write(data)
	b := x.Sum(nil)[:(h.Bits+7)/8]
	if remainder := h.Bits % 8; remainder != 0 {
		b[len(b)-1] &= byte(0xff << (8 - remainder))
	}

	return hex.EncodeToString(b)
}
