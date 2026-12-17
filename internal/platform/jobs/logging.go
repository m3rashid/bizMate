package jobs

import (
	"bizMate/internal/data/dbx"
	"bizMate/internal/data/mongostore"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/shared"
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/bson/primitive"
)

type logPubSub struct {
	logs chan mongostore.Log
}

var logsPs *logPubSub

// logFlushTimeout bounds one Mongo write: a slow or unreachable database must never hold the API.
const logFlushTimeout = 10 * time.Second

func InitLogsLocalPubSub() {
	max_logs_cache_size := shared.Ternary(env.Env.IsProduction, 10, 1)

	if _, err := dbx.GetMongoDB(); err != nil {
		fmt.Println("Failed to initialize log-pubsub, mongo connection error", err)
		return
	}

	logsPs = &logPubSub{
		logs: make(chan mongostore.Log, max_logs_cache_size),
	}

	go func() {
		for {
			time.Sleep(1 * time.Second)
			// flush every pending log: waiting for a half-full buffer can strand the last entries indefinitely on a quiet instance
			if len(logsPs.logs) > 0 {
				insertLogsToDatabase()
			}
		}
	}()
}

// pushLog never blocks: when the buffer is full (slow Mongo) the oldest entry is dropped instead of stalling the request.
func pushLog(log mongostore.Log) {
	if logsPs == nil {
		return
	}
	select {
	case logsPs.logs <- log:
		return
	default:
	}
	// buffer full: make room by dropping the oldest entry, then keep this one
	select {
	case <-logsPs.logs:
	default:
	}
	select {
	case logsPs.logs <- log:
	default:
	}
}

func insertLogsToDatabase() {
	logs := []interface{}{}
	for len(logsPs.logs) > 0 {
		logs = append(logs, <-logsPs.logs)
	}

	if len(logs) == 0 {
		return
	}

	mongoConn, err := dbx.GetMongoDB()
	if err != nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), logFlushTimeout)
	defer cancel()
	if err := mongostore.InsertLogs(ctx, mongoConn, logs); err != nil {
		fmt.Println("Failed to insert activity logs:", err)
	}
}

func createLog(
	level mongostore.LogLevel,
	userEmail string,
	workspaceId uuid.UUID,
	objectType repository.ObjectType,
	code string,
	data ...repository.LogData,
) mongostore.Log {
	log := mongostore.Log{
		Code:       code,
		LogLevel:   level,
		Time:       time.Now(),
		ObjectType: string(objectType),
		ID:         primitive.NewObjectID(),
	}

	if len(data) > 0 {
		log.Data = data[0]
	}

	if userEmail != "" {
		log.UserEmail = userEmail
	}

	if workspaceId != uuid.Nil && workspaceId.String() != "" {
		log.WorkspaceID = workspaceId.String()
	}

	return log
}

func LogInfo(
	code string,
	userEmail string,
	workspaceId uuid.UUID,
	objectType repository.ObjectType,
	data ...repository.LogData,
) {
	log := createLog(mongostore.LogLevelInfo, userEmail, workspaceId, objectType, code, data...)
	pushLog(log)
}

func LogWarning(
	code string,
	userEmail string,
	workspaceId uuid.UUID,
	objectType repository.ObjectType,
	data ...repository.LogData,
) {
	log := createLog(mongostore.LogLevelWarning, userEmail, workspaceId, objectType, code, data...)
	pushLog(log)
}

func LogError(
	code string,
	userEmail string,
	workspaceId uuid.UUID,
	objectType repository.ObjectType,
	data ...repository.LogData,
) {
	log := createLog(mongostore.LogLevelError, userEmail, workspaceId, objectType, code, data...)
	pushLog(log)
}

// LogErrorFor records an error with an explicit identity: background work, public routes, or a workspace other than the request's.
func LogErrorFor(
	code string,
	userEmail string,
	workspaceId uuid.UUID,
	objectType repository.ObjectType,
	err error,
	data ...repository.LogData,
) {
	payload := repository.LogData{}
	for _, entry := range data {
		for key, value := range entry {
			payload[key] = value
		}
	}
	// callers may reach the log with a nil err (e.g. a missing form id): never panic a background goroutine
	if err != nil {
		payload["error"] = err.Error()
	}
	LogError(code, userEmail, workspaceId, objectType, payload)
}
