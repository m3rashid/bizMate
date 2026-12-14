// Command migrate-form-responses copies form responses from the legacy MongoDB
// collection into Postgres.
//
// It is idempotent: the new row id is derived from the old ObjectID, so a re-run
// skips rows that were already migrated. Old response links keep resolving
// through the stored legacy_mongo_id. Run it once during the upgrade window,
// after the new migrations are applied:
//
//	go run ./cmd/migrate-form-responses -batch 500
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"time"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

type legacyFormResponse struct {
	ID                   primitive.ObjectID              `bson:"_id"`
	FormID               string                          `bson:"form_id"`
	Deleted              *bool                           `bson:"deleted"`
	WorkspaceID          string                          `bson:"workspace_id"`
	CreatedAt            time.Time                       `bson:"created_at"`
	CreatedByID          string                          `bson:"created_by_id"`
	DeviceIp             *string                         `bson:"device_ip"`
	SingleResponseUserID *string                         `bson:"single_response_user_id"`
	SingleResponseEmail  *string                         `bson:"single_response_email"`
	AnswersHash          string                          `bson:"answers_hash"`
	DuplicateOf          *string                         `bson:"duplicate_of"`
	Status               string                          `bson:"status"`
	AssigneeID           *string                         `bson:"assignee_id"`
	Notes                repository.FormResponseNoteList `bson:"notes"`
	Response             map[string]interface{}          `bson:"response"`
}

// mappedID keeps the migration deterministic: the same old document always
// maps to the same new uuid.
func mappedID(old primitive.ObjectID) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(old.Hex()))
}

func parseUUID(raw string) (uuid.UUID, bool) {
	id, err := uuid.Parse(raw)
	return id, err == nil
}

func pgUUID(raw *string) pgtype.UUID {
	if raw == nil || *raw == "" {
		return pgtype.UUID{}
	}
	id, ok := parseUUID(*raw)
	if !ok {
		return pgtype.UUID{}
	}
	return pgtype.UUID{Bytes: id, Valid: true}
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func main() {
	batchSize := flag.Int("batch", 500, "documents per transaction")
	flag.Parse()

	utils.SetupEnv()
	ctx := context.Background()

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		log.Fatal("postgres: ", err)
	}
	defer pgConn.Close()

	mongoDB, err := utils.GetMongoDB()
	if err != nil {
		log.Fatal("mongo: ", err)
	}

	migrated, skipped, failed, err := run(ctx, pgConn, mongoDB.Collection(repository.FORM_RESPONSES_COLLECTION_NAME), *batchSize)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("done: %d migrated, %d skipped (already migrated or invalid), %d failed", migrated, skipped, failed)
	log.Println("the legacy collection is left untouched; drop it after verifying the migration")
}

// run copies every legacy document into Postgres in batches. One batch is one
// transaction: a failed batch leaves the rows it already inserted uncommitted,
// so re-running is safe.
func run(ctx context.Context, pool *pgxpool.Pool, collection *mongo.Collection, batchSize int) (migrated, skipped, failed int, err error) {
	queries := repository.New(pool)

	cursor, err := collection.Find(ctx, bson.D{}, options.Find().SetSort(bson.D{{Key: "_id", Value: 1}}))
	if err != nil {
		return 0, 0, 0, fmt.Errorf("read legacy responses: %w", err)
	}
	defer cursor.Close(ctx)

	batch := make([]legacyFormResponse, 0, batchSize)
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		tx, err := pool.Begin(ctx)
		if err != nil {
			return fmt.Errorf("begin: %w", err)
		}
		defer tx.Rollback(ctx)

		for _, doc := range batch {
			formID, formOK := parseUUID(doc.FormID)
			workspaceID, workspaceOK := parseUUID(doc.WorkspaceID)
			if !formOK || !workspaceOK {
				log.Printf("skipping response %s: invalid form %q or workspace %q", doc.ID.Hex(), doc.FormID, doc.WorkspaceID)
				skipped++
				continue
			}
			createdByID, _ := parseUUID(doc.CreatedByID)
			legacyID := doc.ID.Hex()
			status := doc.Status
			if status == "" {
				status = "new"
			}
			var duplicateOf pgtype.UUID
			if doc.DuplicateOf != nil {
				if oldID, err := primitive.ObjectIDFromHex(*doc.DuplicateOf); err == nil {
					mapped := mappedID(oldID)
					duplicateOf = pgtype.UUID{Bytes: mapped, Valid: true}
				}
			}

			// a savepoint keeps a duplicate from aborting the whole batch:
			// after a failed statement the outer transaction is unusable
			savepoint, err := tx.Begin(ctx)
			if err != nil {
				return fmt.Errorf("savepoint: %w", err)
			}
			_, err = queries.WithTx(savepoint).InsertFormResponse(ctx, repository.InsertFormResponseParams{
				ID:                   mappedID(doc.ID),
				LegacyMongoID:        &legacyID,
				FormID:               formID,
				WorkspaceID:          workspaceID,
				CreatedByID:          createdByID,
				CreatedAt:            pgtype.Timestamptz{Time: doc.CreatedAt, Valid: !doc.CreatedAt.IsZero()},
				Deleted:              doc.Deleted,
				DeviceIp:             doc.DeviceIp,
				SingleResponseUserID: pgUUID(doc.SingleResponseUserID),
				SingleResponseEmail:  doc.SingleResponseEmail,
				Answers:              doc.Response,
				AnswersHash:          optional(doc.AnswersHash),
				DuplicateOf:          duplicateOf,
				Status:               status,
				AssigneeID:           pgUUID(doc.AssigneeID),
				Notes:                doc.Notes,
			})
			if err != nil {
				_ = savepoint.Rollback(ctx)
				if isUniqueViolation(err) {
					skipped++
					continue
				}
				log.Printf("response %s failed: %v", legacyID, err)
				failed++
				continue
			}
			if err := savepoint.Commit(ctx); err != nil {
				return fmt.Errorf("release savepoint: %w", err)
			}
			migrated++
		}

		if err := tx.Commit(ctx); err != nil {
			return fmt.Errorf("commit: %w", err)
		}
		batch = batch[:0]
		return nil
	}

	for cursor.Next(ctx) {
		var doc legacyFormResponse
		if err := cursor.Decode(&doc); err != nil {
			log.Printf("decode failed: %v", err)
			failed++
			continue
		}
		batch = append(batch, doc)
		if len(batch) == cap(batch) {
			if err := flush(); err != nil {
				return migrated, skipped, failed, err
			}
		}
	}
	if err := cursor.Err(); err != nil {
		return migrated, skipped, failed, fmt.Errorf("iterate legacy responses: %w", err)
	}
	if err := flush(); err != nil {
		return migrated, skipped, failed, err
	}
	return migrated, skipped, failed, nil
}

func optional(value string) *string {
	if value == "" {
		return nil
	}
	return &value
}
