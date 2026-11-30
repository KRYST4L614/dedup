// Хранение объектов и страниц ссылок в MongoDB: завершение загрузок, откат и выборка для восстановления.
package mongodb

import (
	"context"
	"errors"
	"fmt"

	"dedup/internal/dedup"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

// CreateObject сохраняет метаданные нового объекта для учёта его загрузки.
func (r *Repository) CreateObject(ctx context.Context, object dedup.Object) error {
	_, err := r.db.Collection("objects").InsertOne(ctx, objectDoc(object))
	return err
}

// CompleteObject обновляет итоговые метаданные только ожидающего завершения объекта.
func (r *Repository) CompleteObject(ctx context.Context, object dedup.Object) error {
	filter := hexFilter("_id", object.ID)
	filter["state"] = "pending"
	encoded, err := bson.Marshal(objectDoc(object))
	if err != nil {
		return err
	}

	var fields bson.M

	if err := bson.Unmarshal(encoded, &fields); err != nil {
		return err
	}

	delete(fields, "_id")
	result, err := r.db.Collection("objects").UpdateOne(ctx, filter, bson.M{"$set": fields})
	if err == nil && result.MatchedCount != 1 {
		err = fmt.Errorf("pending object %s not found", object.ID)
	}

	return err
}

// Object получает метаданные файла по ID для восстановления или проверки состояния.
func (r *Repository) Object(ctx context.Context, id string) (dedup.Object, error) {
	var object objectDocument

	err := r.db.Collection("objects").FindOne(ctx, hexFilter("_id", id)).Decode(&object)
	return object.model(), err
}

// Pending возвращает незавершённые загрузки для отката после сбоя.
func (r *Repository) Pending(ctx context.Context) ([]dedup.Object, error) {
	cursor, err := r.db.Collection("objects").Find(ctx, bson.M{"state": "pending"})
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

// AddPage транзакционно сохраняет страницу и увеличивает счётчики ссылок её блоков.
func (r *Repository) AddPage(ctx context.Context, page dedup.Page) error {

	return r.transaction(ctx, func(tx context.Context) error {
		if _, err := r.db.Collection("pages").InsertOne(tx, pageDoc(page)); err != nil {
			return err
		}

		return r.changeRefs(tx, page.Chunks, 1)
	})
}

// Pages передаёт страницы обработчику по порядку и проверяет отсутствие пропусков для восстановления файла.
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

// Abort удаляет страницы незавершённого объекта, уменьшает ссылки блоков и помечает загрузку как неудачную.
func (r *Repository) Abort(ctx context.Context, id string) error {
	object, err := r.Object(ctx, id)
	if err != nil {
		return err
	}

	if object.State != "pending" {
		return nil
	}

	for {

		err := r.transaction(ctx, func(tx context.Context) error {
			var document pageDocument

			if err := r.db.Collection("pages").FindOne(tx, hexFilter("object_id", id)).Decode(&document); err != nil {
				return err
			}

			page := document.model()
			if err := r.changeRefs(tx, page.Chunks, -1); err != nil {
				return err
			}

			filter := hexFilter("object_id", id)
			filter["number"] = page.Number
			_, err := r.db.Collection("pages").DeleteOne(tx, filter)
			return err
		})
		if errors.Is(err, mongo.ErrNoDocuments) {
			break
		}

		if err != nil {
			return err
		}
	}

	filter := hexFilter("_id", id)
	filter["state"] = "pending"
	_, err = r.db.Collection("objects").UpdateOne(
		ctx,
		filter,
		bson.M{"$set": bson.M{"state": "failed"}},
	)
	return err
}

// List возвращает последние завершённые загрузки с ограничением числа записей и необязательным фильтром партии.
func (r *Repository) List(ctx context.Context, batch string, limit int64) ([]dedup.Object, error) {
	filter := bson.M{"state": "complete"}
	if batch != "" {
		filter["batch_id"] = bson.M{"$in": hexVariants(batch)}
	}

	cursor, err := r.db.Collection("objects").Find(ctx, filter,
		options.Find().SetSort(bson.D{{Key: "created_at", Value: -1}, {Key: "_id", Value: 1}}).SetLimit(
			limit,
		))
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
