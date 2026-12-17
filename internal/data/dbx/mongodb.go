package dbx

import (
	"bizMate/internal/platform/env"
	"context"
	"sync"
	"time"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var (
	mongoDb   *mongo.Database
	mongoDbMu sync.Mutex
)

func GetMongoDB() (*mongo.Database, error) {
	mongoDbMu.Lock()
	defer mongoDbMu.Unlock()

	if mongoDb == nil {
		_db, err := getMongoDbConnection()
		if err != nil {
			return nil, err
		}
		mongoDb = _db
	}

	return mongoDb, nil
}

func getMongoDbConnection() (*mongo.Database, error) {
	clientOptions := options.Client().
		ApplyURI(env.Env.MongoUrl).
		// fail fast instead of hanging requests when Mongo is unreachable
		SetServerSelectionTimeout(5 * time.Second).
		SetConnectTimeout(5 * time.Second)
	// shortcut: no TLS bypass; if a self-signed Mongo needs it later, add an explicit opt-in env flag
	// no driver logger: debug command logging floods stderr with PII; re-enable only behind an env flag with a file sink

	client, err := mongo.Connect(context.TODO(), clientOptions)
	if err != nil {
		return nil, err
	}

	return client.Database(env.Env.MongoDatabaseName), nil
}
