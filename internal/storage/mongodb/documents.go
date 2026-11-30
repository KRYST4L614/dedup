package mongodb

import (
	"encoding/hex"
	"fmt"

	"dedup/internal/dedup"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type binaryHex string

func (h binaryHex) MarshalBSONValue() (byte, []byte, error) {
	b, err := hex.DecodeString(string(h))
	if err != nil {
		return 0, nil, fmt.Errorf("invalid hexadecimal value: %w", err)
	}

	t, data, err := bson.MarshalValue(bson.Binary{Subtype: 0, Data: b})
	return byte(t), data, err
}

func (h *binaryHex) UnmarshalBSONValue(t byte, data []byte) error {
	v := bson.RawValue{Type: bson.Type(t), Value: data}

	if subtype, b, ok := v.BinaryOK(); ok && subtype == 0 {
		*h = binaryHex(hex.EncodeToString(b))
		return nil
	}

	return fmt.Errorf("expected BSON binary, got %s", v.Type)
}

func binaryValues(values []string) []binaryHex {
	result := make([]binaryHex, len(values))
	for i, value := range values {
		result[i] = binaryHex(value)
	}

	return result
}

func hexFilter(field, value string) bson.M { return bson.M{field: binaryHex(value)} }

type chunkDocument struct {
	ID        binaryHex `bson:"_id"`
	Algorithm string    `bson:"algorithm"`
	Hash      binaryHex `bson:"hash"`
	File      string    `bson:"file"`
	Offset    int64     `bson:"offset"`
	Size      int       `bson:"size"`
	RefCount  int64     `bson:"ref_count"`
}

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
	ID        binaryHex `bson:"_id"`
	Name      string    `bson:"name"`
	Size      int64     `bson:"size"`
	Blocks    int64     `bson:"blocks"`
	BlockSize int       `bson:"block_size"`
	Algorithm string    `bson:"algorithm"`
	SHA256    binaryHex `bson:"sha256"`
}

func objectDoc(o dedup.Object) objectDocument {
	return objectDocument{
		binaryHex(o.ID),
		o.Name,
		o.Size,
		o.Blocks,
		o.BlockSize,
		o.Algorithm,
		binaryHex(o.SHA256),
	}
}

func (o objectDocument) model() dedup.Object {
	return dedup.Object{
		ID:        string(o.ID),
		Name:      o.Name,
		Size:      o.Size,
		Blocks:    o.Blocks,
		BlockSize: o.BlockSize,
		Algorithm: o.Algorithm,
		SHA256:    string(o.SHA256),
	}
}

type pageDocument struct {
	ObjectID binaryHex   `bson:"object_id"`
	Number   int         `bson:"number"`
	Chunks   []binaryHex `bson:"chunks"`
}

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
