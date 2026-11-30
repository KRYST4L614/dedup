package mongodb

import (
	"context"

	"dedup/internal/dedup"

	"go.mongodb.org/mongo-driver/v2/bson"
)

func (r *Repository) Stats(ctx context.Context, containerBytes int64) (dedup.Stats, error) {
	s := dedup.Stats{ContainerBytes: containerBytes}
	for _, collection := range []string{"objects", "chunks"} {
		group := bson.M{"_id": nil, "count": bson.M{"$sum": 1}}
		if collection == "objects" {
			group["bytes"] = bson.M{"$sum": "$size"}
		} else {
			group["bytes"] = bson.M{"$sum": bson.M{"$cond": bson.A{
				bson.M{"$gt": bson.A{"$ref_count", 0}}, "$size", 0,
			}}}
		}

		cursor, err := r.db.Collection(collection).Aggregate(ctx, bson.A{bson.M{"$group": group}})
		if err != nil {
			return s, err
		}

		var rows []struct {
			Count int64 `bson:"count"`
			Bytes int64 `bson:"bytes"`
		}

		if err := cursor.All(ctx, &rows); err != nil {
			return s, err
		}

		if len(rows) == 0 {
			continue
		}

		if collection == "objects" {
			s.Objects, s.LogicalBytes = rows[0].Count, rows[0].Bytes
		} else {
			s.UniqueChunks, s.LiveUniqueBytes = rows[0].Count, rows[0].Bytes
		}
	}

	if s.LogicalBytes > 0 {
		s.DataSavingPercent = 100 * (1 - float64(s.LiveUniqueBytes)/float64(s.LogicalBytes))
	}

	return s, nil
}

func (r *Repository) StorageBytes(ctx context.Context) (int64, error) {

	var stats struct {
		StorageSize int64 `bson:"storageSize"`
		IndexSize   int64 `bson:"indexSize"`
	}

	command := bson.D{{Key: "dbStats", Value: 1}, {Key: "scale", Value: 1}}
	if err := r.db.RunCommand(ctx, command).Decode(&stats); err != nil {
		return 0, err
	}

	return stats.StorageSize + stats.IndexSize, nil
}
