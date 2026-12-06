package hash

import (
	"context"
	"crypto/md5"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"fmt"
	stdhash "hash"
	"sync"
)

const maxWorkers = 12

type Hasher struct {
	Algorithm string
	newHash   func() stdhash.Hash
}

func (h Hasher) SumBatch(ctx context.Context, blocks [][]byte) ([]string, error) {
	results := make([]string, len(blocks))

	var wg sync.WaitGroup

	run := func(worker int) {
		x := h.newHash()
		buffer := make([]byte, 0, x.Size())
		for i := worker; i < len(blocks); i += maxWorkers {
			if ctx.Err() != nil {
				return
			}

			x.Reset()
			_, _ = x.Write(blocks[i])
			b := x.Sum(buffer[:0])

			results[i] = hex.EncodeToString(b)
		}
	}
	for worker := 0; worker < maxWorkers; worker++ {
		wg.Add(1)

		go func(worker int) { defer wg.Done(); run(worker) }(worker)
	}

	wg.Wait()
	return results, ctx.Err()
}

func New(algorithm string) (Hasher, error) {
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

	return h, nil
}

func (h Hasher) Key() string { return fmt.Sprintf("%s:%d", h.Algorithm, h.newHash().Size()*8) }

func (h Hasher) Sum(data []byte) string {
	x := h.newHash()
	_, _ = x.Write(data)
	b := x.Sum(nil)

	return hex.EncodeToString(b)
}
