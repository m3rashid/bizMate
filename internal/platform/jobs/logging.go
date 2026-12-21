package jobs

import (
	"context"
	"fmt"
	"time"

	"bizMate/internal/data/dbx"
	"bizMate/internal/data/repository"
	"bizMate/internal/platform/env"
	"bizMate/internal/platform/shared"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// LogLevel mirrors the activity_logs.log_level values shared with the activity API.
const (
	LogLevelInfo int16 = iota
	LogLevelWarning
	LogLevelError
)

type logPubSub struct {
	logs chan repository.InsertActivityLogParams
}

var logsPs *logPubSub

// logFlushTimeout bounds one database write: a slow or unreachable database must never hold the API.
const logFlushTimeout = 10 * time.Second

func InitLogsLocalPubSub() {
	max_logs_cache_size := shared.Ternary(env.Env.IsProduction, 10, 1)

	if _, err := dbx.GetPostgresDB(); err != nil {
		fmt.Println("Failed to initialize log-pubsub, database connection error", err)
		return
	}

	logsPs = &logPubSub{
		logs: make(chan repository.InsertActivityLogParams, max_logs_cache_size),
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

// pushLog never blocks: when the buffer is full (slow database) the oldest entry is dropped instead of stalling the request.
func pushLog(log repository.InsertActivityLogParams) {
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
	entries := []repository.InsertActivityLogParams{}
	for len(logsPs.logs) > 0 {
		entries = append(entries, <-logsPs.logs)
	}

	if len(entries) == 0 {
		return
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), logFlushTimeout)
	defer cancel()
	queries := repository.New(pgConn)
	for _, entry := range entries {
		if err := queries.InsertActivityLog(ctx, entry); err != nil {
			fmt.Println("Failed to insert activity logs:", err)
			return
		}
	}
}

func createLog(
	level int16,
	userEmail string,
	workspaceId uuid.UUID,
	objectType repository.ObjectType,
	code string,
	data ...repository.LogData,
) repository.InsertActivityLogParams {
	id, err := shared.GenerateUuidV7()
	if err != nil {
		id = uuid.New()
	}
	log := repository.InsertActivityLogParams{
		ID:          id,
		Time:        pgtype.Timestamptz{Time: time.Now(), Valid: true},
		LogLevel:    level,
		WorkspaceID: workspaceId,
		ObjectType:  string(objectType),
		Code:        code,
		UserEmail:   userEmail,
		Data:        repository.LogData{},
	}

	if len(data) > 0 && data[0] != nil {
		log.Data = data[0]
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
	log := createLog(LogLevelInfo, userEmail, workspaceId, objectType, code, data...)
	pushLog(log)
}

func LogWarning(
	code string,
	userEmail string,
	workspaceId uuid.UUID,
	objectType repository.ObjectType,
	data ...repository.LogData,
) {
	log := createLog(LogLevelWarning, userEmail, workspaceId, objectType, code, data...)
	pushLog(log)
}

func LogError(
	code string,
	userEmail string,
	workspaceId uuid.UUID,
	objectType repository.ObjectType,
	data ...repository.LogData,
) {
	log := createLog(LogLevelError, userEmail, workspaceId, objectType, code, data...)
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
