package mongodb

import (
	"context"

	"dedup/internal/dedup"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func (r *Repository) Candidates(ctx context.Context, algorithm string, hashes []string) ([]dedup.Chunk, error) {
	return r.findChunks(
		ctx,
		bson.M{"algorithm": algorithm, "hash": bson.M{"$in": binaryValues(hashes)}},
	)
}

func (r *Repository) Chunks(ctx context.Context, ids []string) ([]dedup.Chunk, error) {
	return r.findChunks(ctx, bson.M{"_id": bson.M{"$in": binaryValues(ids)}})
}

func (r *Repository) findChunks(ctx context.Context, filter bson.M) ([]dedup.Chunk, error) {
	cursor, err := r.db.Collection("chunks").Find(ctx, filter)
	if err != nil {
		return nil, err
	}

	defer cursor.Close(ctx)

	var docs []chunkDocument

	err = cursor.All(ctx, &docs)
	result := make([]dedup.Chunk, len(docs))
	for i, doc := range docs {
		result[i] = doc.model()
	}

	return result, err
}

func (r *Repository) AddChunks(ctx context.Context, chunks []dedup.Chunk) error {
	if len(chunks) == 0 {
		return nil
	}

	docs := make([]any, len(chunks))
	for i := range chunks {
		docs[i] = chunkDoc(chunks[i])
	}

	_, err := r.db.Collection("chunks").InsertMany(ctx, docs)
	return err
}
