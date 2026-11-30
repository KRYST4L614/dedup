// Агрегация характеристик хранилища по объектам и уникальным блокам. Разделяет сокращение
// содержимого и общий расход контейнеров, коллекций и индексов.
package mongodb

import (
	"context"

	"dedup/internal/dedup"

	"go.mongodb.org/mongo-driver/v2/bson"
)

// Stats считает объёмы и ссылки через агрегации, получает выделенное MongoDB место и вычисляет
// показатели экономии с учётом контейнеров.
func (r *Repository) Stats(ctx context.Context, containerBytes int64) (dedup.Stats, error) {
	s := dedup.Stats{ContainerBytes: containerBytes}
	for _, spec := range []struct {
		collection string
		filter     bson.M
	}{
		{"objects", bson.M{"state": "complete"}},
		{"chunks", bson.M{}},
	} {

		group := bson.M{"_id": nil}
		if spec.collection == "objects" {
			group["count"], group["bytes"] = bson.M{"$sum": 1}, bson.M{"$sum": "$size"}
		} else {
			group["count"] = bson.M{"$sum": 1}
			group["bytes"] = bson.M{"$sum": "$size"}
			group["refs"] = bson.M{"$sum": "$ref_count"}
			group["orphans"] = bson.M{"$sum": bson.M{"$cond": bson.A{bson.M{"$eq": bson.A{"$ref_count", 0}}, 1, 0}}}
			group["live_bytes"] = bson.M{
				"$sum": bson.M{
					"$cond": bson.A{
						bson.M{
							"$gt": bson.A{
								"$ref_count",
								0,
							},
						},
						"$size",
						0,
					},
				},
			}
		}

		cursor, err := r.db.Collection(spec.collection).Aggregate(
			ctx,
			bson.A{
				bson.M{
					"$match": spec.filter,
				},
				bson.M{
					"$group": group,
				},
			},
		)
		if err != nil {
			return s, err
		}

		var rows []struct {
			Count     int64 `bson:"count"`
			Bytes     int64 `bson:"bytes"`
			Refs      int64 `bson:"refs"`
			Orphans   int64 `bson:"orphans"`
			LiveBytes int64 `bson:"live_bytes"`
		}

		err = cursor.All(ctx, &rows)
		if err != nil {
			return s, err
		}

		if len(rows) > 0 {
			v := rows[0]
			if spec.collection == "objects" {
				s.Objects, s.LogicalBytes = v.Count, v.Bytes
			} else {
				s.UniqueChunks, s.UniqueBytes, s.ReferencedChunks, s.OrphanChunks = v.Count, v.Bytes, v.Refs, v.Orphans
				s.LiveUniqueBytes = v.LiveBytes
				s.OrphanBytes = v.Bytes - v.LiveBytes
			}
		}
	}

	var dbStats struct {
		StorageSize int64 `bson:"storageSize"`
		IndexSize   int64 `bson:"indexSize"`
	}

	command := bson.D{{Key: "dbStats", Value: 1}, {Key: "scale", Value: 1}}
	if err := r.db.RunCommand(ctx, command).Decode(&dbStats); err != nil {
		return s, err
	}

	s.DatabaseBytes, s.IndexBytes = dbStats.StorageSize, dbStats.IndexSize
	s.TotalBytes = containerBytes + s.DatabaseBytes + s.IndexBytes
	s.MetadataBytes = s.DatabaseBytes + s.IndexBytes
	s.DataSavedBytes = s.LogicalBytes - s.LiveUniqueBytes
	if s.LogicalBytes > 0 {
		s.SavingPercent = 100 * (1 - float64(s.TotalBytes)/float64(s.LogicalBytes))
		s.DataSavingPercent = 100 * float64(s.DataSavedBytes) / float64(s.LogicalBytes)
	}

	return s, nil
}
