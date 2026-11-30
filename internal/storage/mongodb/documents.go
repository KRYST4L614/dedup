// BSON-модели и преобразования между MongoDB и общими моделями приложения. Сохраняет ID и хеши в
// Binary и поддерживает чтение прежних hex-строк.
package mongodb

import (
	"encoding/hex"
	"fmt"
	"time"

	"dedup/internal/dedup"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type binaryHex string

// MarshalBSONValue кодирует hex-строку в BSON Binary subtype 0, сокращая размер ID и хешей.
func (h binaryHex) MarshalBSONValue() (byte, []byte, error) {
	b, err := hex.DecodeString(string(h))
	if err != nil {
		return 0, nil, fmt.Errorf("invalid hexadecimal value: %w", err)
	}

	t, data, err := bson.MarshalValue(bson.Binary{Subtype: 0, Data: b})
	return byte(t), data, err
}

// UnmarshalBSONValue читает Binary или прежнюю строку и возвращает единое hex-представление.
func (h *binaryHex) UnmarshalBSONValue(t byte, data []byte) error {
	v := bson.RawValue{Type: bson.Type(t), Value: data}
	if legacy, ok := v.StringValueOK(); ok {
		if _, err := hex.DecodeString(legacy); err != nil {
			return err
		}

		*h = binaryHex(legacy)
		return nil
	}

	if subtype, b, ok := v.BinaryOK(); ok && subtype == 0 {
		*h = binaryHex(hex.EncodeToString(b))
		return nil
	}

	return fmt.Errorf("expected BSON binary or legacy hex string, got %s", v.Type)
}

// hexVariants строит уникальный список строковых и бинарных значений для поиска записей обоих
// форматов.
func hexVariants(values ...string) bson.A {
	result := make(bson.A, 0, len(values)*2)
	seen := make(map[string]bool, len(values))
	for _, value := range values {
		if seen[value] {
			continue
		}

		seen[value] = true
		result = append(result, value)
		if data, err := hex.DecodeString(value); err == nil {
			result = append(result, bson.Binary{Subtype: 0, Data: data})
		}
	}

	return result
}

// hexFilter создаёт фильтр одного поля с поддержкой прежнего строкового и нового бинарного
// формата.
func hexFilter(field, value string) bson.M { return bson.M{field: bson.M{"$in": hexVariants(value)}} }

type chunkDocument struct {
	ID        binaryHex `bson:"_id"`
	Algorithm string    `bson:"algorithm"`
	Hash      binaryHex `bson:"hash"`
	File      string    `bson:"file"`
	Offset    int64     `bson:"offset"`
	Size      int       `bson:"size"`
	RefCount  int64     `bson:"ref_count"`
}

// chunkDoc преобразует метаданные блока в BSON-модель с бинарными ID и хешем для записи в
// MongoDB.
func chunkDoc(c dedup.Chunk) chunkDocument {
	return chunkDocument{
		binaryHex(c.ID),
		c.Algorithm,
		binaryHex(c.Hash),
		c.File,
		c.Offset,
		c.Size,
		c.RefCount,
	}
}

// model преобразует BSON-документ блока в общую модель сервиса с hex-строками.
func (c chunkDocument) model() dedup.Chunk {
	return dedup.Chunk{
		ID:        string(c.ID),
		Algorithm: c.Algorithm,
		Hash:      string(c.Hash),
		File:      c.File,
		Offset:    c.Offset,
		Size:      c.Size,
		RefCount:  c.RefCount,
	}
}

type objectDocument struct {
	ID           binaryHex `bson:"_id"`
	BatchID      binaryHex `bson:"batch_id"`
	Name         string    `bson:"name"`
	State        string    `bson:"state"`
	Size         int64     `bson:"size"`
	Blocks       int64     `bson:"blocks"`
	BlockSize    int       `bson:"block_size"`
	Algorithm    string    `bson:"algorithm"`
	SHA256       binaryHex `bson:"sha256"`
	CreatedAt    time.Time `bson:"created_at"`
	NewChunks    int64     `bson:"new_chunks,omitempty"`
	ReusedChunks int64     `bson:"reused_chunks,omitempty"`
	NewBytes     int64     `bson:"new_bytes,omitempty"`
	ReusedBytes  int64     `bson:"reused_bytes,omitempty"`
}

// objectDoc преобразует сведения об исходном файле в BSON-модель для сохранения объекта.
func objectDoc(o dedup.Object) objectDocument {
	return objectDocument{
		binaryHex(o.ID),
		binaryHex(o.BatchID),
		o.Name,
		o.State,
		o.Size,
		o.Blocks,
		o.BlockSize,
		o.Algorithm,
		binaryHex(o.SHA256),
		o.CreatedAt,
		o.NewChunks,
		o.ReusedChunks,
		o.NewBytes,
		o.ReusedBytes,
	}
}

// model возвращает общую модель исходного файла из BSON-документа MongoDB.
func (o objectDocument) model() dedup.Object {
	return dedup.Object{
		ID:           string(o.ID),
		BatchID:      string(o.BatchID),
		Name:         o.Name,
		State:        o.State,
		Size:         o.Size,
		Blocks:       o.Blocks,
		BlockSize:    o.BlockSize,
		Algorithm:    o.Algorithm,
		SHA256:       string(o.SHA256),
		CreatedAt:    o.CreatedAt,
		NewChunks:    o.NewChunks,
		ReusedChunks: o.ReusedChunks,
		NewBytes:     o.NewBytes,
		ReusedBytes:  o.ReusedBytes,
	}
}

type pageDocument struct {
	ObjectID binaryHex   `bson:"object_id"`
	Number   int         `bson:"number"`
	Chunks   []binaryHex `bson:"chunks"`
}

// pageDoc преобразует страницу ссылок в BSON-модель с бинарными ID объекта и блоков.
func pageDoc(p dedup.Page) pageDocument {
	d := pageDocument{
		ObjectID: binaryHex(p.ObjectID),
		Number:   p.Number,
		Chunks:   make([]binaryHex, len(p.Chunks)),
	}
	for i, id := range p.Chunks {
		d.Chunks[i] = binaryHex(id)
	}

	return d
}

// model возвращает общую модель страницы, сохраняя порядок ID блоков.
func (p pageDocument) model() dedup.Page {
	d := dedup.Page{
		ObjectID: string(p.ObjectID),
		Number:   p.Number,
		Chunks:   make([]string, len(p.Chunks)),
	}
	for i, id := range p.Chunks {
		d.Chunks[i] = string(id)
	}

	return d
}
