package mongodb

import (
	"context"
	"fmt"

	"dedup/internal/dedup"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

func (r *Repository) CreateObject(ctx context.Context, object dedup.Object) error {
	_, err := r.db.Collection("objects").InsertOne(ctx, objectDoc(object))
	return err
}

func (r *Repository) Object(ctx context.Context, id string) (dedup.Object, error) {

	var object objectDocument

	err := r.db.Collection("objects").FindOne(ctx, hexFilter("_id", id)).Decode(&object)
	return object.model(), err
}

func (r *Repository) AddPage(ctx context.Context, page dedup.Page) error {

	return r.transaction(ctx, func(tx context.Context) error {
		if _, err := r.db.Collection("pages").InsertOne(tx, pageDoc(page)); err != nil {
			return err
		}

		return r.addRefs(tx, page.Chunks)
	})
}

func (r *Repository) Pages(ctx context.Context, id string, visit func(dedup.Page) error) error {
	cursor, err := r.db.Collection("pages").Find(
		ctx,
		hexFilter("object_id", id),
		options.Find().SetSort(bson.D{{Key: "number", Value: 1}}).SetBatchSize(16),
	)
	if err != nil {
		return err
	}

	defer cursor.Close(ctx)

	expected := 0
	for cursor.Next(ctx) {

		var document pageDocument

		if err := cursor.Decode(&document); err != nil {
			return err
		}

		page := document.model()
		if page.Number != expected {
			return fmt.Errorf("missing manifest page %d", expected)
		}

		if err := visit(page); err != nil {
			return err
		}

		expected++
	}

	return cursor.Err()
}

func (r *Repository) List(ctx context.Context) ([]dedup.Object, error) {
	cursor, err := r.db.Collection("objects").Find(ctx, bson.M{},
		options.Find().SetSort(bson.D{{Key: "_id", Value: 1}}))
	if err != nil {
		return nil, err
	}

	defer cursor.Close(ctx)

	var docs []objectDocument

	err = cursor.All(ctx, &docs)
	objects := make([]dedup.Object, len(docs))
	for i, doc := range docs {
		objects[i] = doc.model()
	}

	return objects, err
}
