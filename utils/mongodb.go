package utils

import (
	"context"

	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

var mongoDb *mongo.Database

func GetMongoDB() (*mongo.Database, error) {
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
	loggerOptions := options.Logger().SetComponentLevel(options.LogComponentCommand, options.LogLevelDebug)
	clientOptions := options.Client().ApplyURI(Env.MongoUrl).SetLoggerOptions(loggerOptions)
	// shortcut: no TLS bypass; if a self-signed Mongo needs it later, add an explicit opt-in env flag

	client, err := mongo.Connect(context.TODO(), clientOptions)
	if err != nil {
		return nil, err
	}

	return client.Database(Env.MongoDatabaseName), nil
}

func PingMongoDb() error {
	db, err := GetMongoDB()
	if err != nil {
		return err
	}

	err = db.Client().Ping(context.Background(), nil)
	if err != nil {
		return err
	}

	return nil
}
