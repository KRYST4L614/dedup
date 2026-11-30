// Подключение к MongoDB replica set и обёртка транзакций. Создаёт индексы и проверяет связь базы
// с выбранным каталогом блоков.
package mongodb

import (
	"context"
	"fmt"
	"path/filepath"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readconcern"
	"go.mongodb.org/mongo-driver/v2/mongo/writeconcern"
)

type Repository struct {
	client *mongo.Client
	db     *mongo.Database
}

// Open подключается к MongoDB, проверяет replica set и каталог хранения, затем подготавливает
// индексы.
func Open(ctx context.Context, uri, database, dataDir string) (*Repository, error) {
	client, err := mongo.Connect(options.Client().ApplyURI(uri).SetServerSelectionTimeout(8 * time.Second))
	if err != nil {
		return nil, err
	}

	r := &Repository{client: client, db: client.Database(database)}
	if err = client.Ping(ctx, nil); err == nil {
		var hello struct {
			SetName string `bson:"setName"`
		}

		err = client.Database("admin").RunCommand(ctx, bson.D{{Key: "hello", Value: 1}}).Decode(&hello)
		if err == nil && hello.SetName == "" {
			err = fmt.Errorf("MongoDB replica set is required; start the provided compose.yaml")
		}
	}

	if err == nil {
		err = r.ensureIndexes(ctx)
	}

	if err == nil {
		_, err = r.db.Collection("settings").UpdateOne(ctx, bson.M{"_id": "storage"},
			bson.M{"$setOnInsert": bson.M{"data_dir": filepath.Clean(dataDir)}}, options.UpdateOne().SetUpsert(true))
		if err == nil {
			var setting struct {
				DataDir string `bson:"data_dir"`
			}

			err = r.db.Collection("settings").FindOne(ctx, bson.M{"_id": "storage"}).Decode(&setting)
			if err == nil && setting.DataDir != filepath.Clean(dataDir) {
				err = fmt.Errorf(
					"database is bound to data directory %q; use a separate database for %q",
					setting.DataDir,
					dataDir,
				)
			}
		}
	}

	if err != nil {
		_ = client.Disconnect(context.Background())
		return nil, err
	}

	return r, nil
}

// Close закрывает клиент MongoDB и освобождает его соединения.
func (r *Repository) Close(ctx context.Context) error { return r.client.Disconnect(ctx) }

// transaction запускает обработчик в транзакции со snapshot-чтением и majority-подтверждением
// для согласованного изменения ссылок и счётчиков.
func (r *Repository) transaction(ctx context.Context, fn func(context.Context) error) error {
	session, err := r.client.StartSession()
	if err != nil {
		return err
	}

	defer session.EndSession(ctx)

	// Передаёт транзакционный контекст обработчику и возвращает его ошибку драйверу.
	_, err = session.WithTransaction(ctx, func(tx context.Context) (any, error) {
		return nil, fn(tx)
	}, options.Transaction().SetReadConcern(readconcern.Snapshot()).SetWriteConcern(
		writeconcern.Majority(),
	))
	return err
}
