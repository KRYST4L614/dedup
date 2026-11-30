// Операции MongoDB над метаданными уникальных блоков. Выполняет пакетный поиск, вставку новых
// блоков и изменение числа ссылок.
package mongodb

import (
	"context"
	"fmt"

	"dedup/internal/dedup"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// Candidates находит кандидатов по алгоритму и набору хешей для последующего сравнения байтов.
func (r *Repository) Candidates(ctx context.Context, algorithm string, hashes []string) ([]dedup.Chunk, error) {
	return r.findChunks(
		ctx,
		bson.M{"algorithm": algorithm, "hash": bson.M{"$in": hexVariants(hashes...)}},
	)
}

// Chunks получает метаданные блоков по ID для восстановления файла по странице ссылок.
func (r *Repository) Chunks(ctx context.Context, ids []string) ([]dedup.Chunk, error) {
	return r.findChunks(ctx, bson.M{"_id": bson.M{"$in": hexVariants(ids...)}})
}

// findChunks выполняет запрос блоков и преобразует BSON-документы в модели сервиса.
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

// AddChunks вставляет пакет метаданных после синхронизации соответствующих байтов на диске.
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

// changeRefs суммирует повторные ID и пакетно меняет счётчики ссылок, проверяя наличие всех
// блоков.
func (r *Repository) changeRefs(ctx context.Context, ids []string, direction int64) error {
	counts := make(map[string]int64)
	for _, id := range ids {
		counts[id] += direction
	}

	writes := make([]mongo.WriteModel, 0, len(counts))
	for id, count := range counts {
		update := mongo.NewUpdateOneModel().
			SetFilter(hexFilter("_id", id)).
			SetUpdate(bson.M{"$inc": bson.M{"ref_count": count}})
		writes = append(writes, update)
	}

	if len(writes) == 0 {
		return nil
	}

	result, err := r.db.Collection("chunks").BulkWrite(ctx, writes)
	if err == nil && result.MatchedCount != int64(len(writes)) {
		return fmt.Errorf("manifest refers to missing chunks")
	}

	return err
}
