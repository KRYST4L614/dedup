// Разбиение потока на блоки фиксированного размера независимо от порций чтения источника.
// Последний блок может быть короче; пакетное чтение использует буфер вызывающего кода.
package chunker

import (
	"fmt"
	"io"
)

const MaxBlockSize = 16 * 1024 * 1024

// ValidateSize проверяет, что размер блока находится в диапазоне от 1 байта до 16 МиБ.
func ValidateSize(size int) error {
	if size < 1 || size > MaxBlockSize {
		return fmt.Errorf("block size must be between 1 and %d bytes", MaxBlockSize)
	}

	return nil
}

// Next читает один блок и возвращает неполный последний блок как обычные данные.
func Next(r io.Reader, size int) ([]byte, error) {
	b := make([]byte, size)
	n, err := io.ReadFull(r, b)
	if err == io.ErrUnexpectedEOF {
		err = nil
	}

	return b[:n], err
}

// ReadBatch заполняет переданный буфер последовательными блоками для пакетной обработки. Срезы
// результата ссылаются на этот буфер и действуют до его повторного заполнения.
func ReadBatch(r io.Reader, buffer []byte, size int) ([][]byte, error) {
	if err := ValidateSize(size); err != nil {
		return nil, err
	}

	if len(buffer) < size {
		return nil, fmt.Errorf("batch buffer is smaller than a block")
	}

	var blocks [][]byte

	for offset := 0; offset+size <= len(buffer); offset += size {
		n, err := io.ReadFull(r, buffer[offset:offset+size])
		if err == io.EOF {
			return blocks, nil
		}

		if err != nil && err != io.ErrUnexpectedEOF {
			return nil, err
		}

		blocks = append(blocks, buffer[offset:offset+n])
		if err == io.ErrUnexpectedEOF {
			return blocks, nil
		}
	}

	return blocks, nil
}
