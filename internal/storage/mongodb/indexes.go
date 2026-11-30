// Индексы коллекций MongoDB для поиска блоков, объектов и страниц ссылок. Разрешает коллизии
// хешей и обеспечивает уникальность номера страницы внутри объекта.
package mongodb

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// ensureIndexes создаёт индексы поиска и уникальный индекс страниц перед работой репозитория.
func (r *Repository) ensureIndexes(ctx context.Context) error {
	indexes := map[string][]mongo.IndexModel{
		"chunks": {

			{Keys: bson.D{{Key: "algorithm", Value: 1}, {Key: "hash", Value: 1}}},
			{Keys: bson.D{{Key: "ref_count", Value: 1}}},
		},
		"objects": {
			{Keys: bson.D{{Key: "state", Value: 1}, {Key: "batch_id", Value: 1}}},
		},
		"pages": {
			{
				Keys: bson.D{
					{
						Key:   "object_id",
						Value: 1,
					},
					{
						Key:   "number",
						Value: 1,
					},
				},
				Options: options.Index().SetUnique(true),
			},
		},
	}
	for collection, models := range indexes {
		if _, err := r.db.Collection(collection).Indexes().CreateMany(ctx, models); err != nil {
			return err
		}
	}

	return nil
}
