package main

// End-to-end test of the migration tool against a throwaway Postgres database
// and a throwaway Mongo database. Skips unless both TEST_POSTGRES_URI and
// TEST_MONGO_URI are set.

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"bizMate/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

func withDatabase(uri, database string) string {
	base := uri
	query := ""
	if i := strings.IndexByte(base, '?'); i >= 0 {
		query = base[i:]
		base = base[:i]
	}
	if i := strings.LastIndexByte(base, '/'); i >= 0 {
		base = base[:i+1] + database
	}
	return base + query
}

func TestMigrationCopiesLegacyResponses(t *testing.T) {
	baseURI := os.Getenv("TEST_POSTGRES_URI")
	mongoURI := os.Getenv("TEST_MONGO_URI")
	if baseURI == "" || mongoURI == "" {
		t.Skip("TEST_POSTGRES_URI and TEST_MONGO_URI not set")
	}
	ctx := context.Background()
	scratch := "bizmate_migration_test"

	admin, err := pgxpool.New(ctx, baseURI)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+scratch); err != nil {
		t.Fatal(err)
	}
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+scratch); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = admin.Exec(ctx, "DROP DATABASE IF EXISTS "+scratch) }()

	uri := withDatabase(baseURI, scratch)
	gooseDB, err := sql.Open("pgx", uri)
	if err != nil {
		t.Fatal(err)
	}
	defer gooseDB.Close()
	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatal(err)
	}
	if err := goose.Up(gooseDB, filepath.Join("..", "..", "db", "migrations")); err != nil {
		t.Fatal(err)
	}

	pool, err := pgxpool.New(ctx, uri)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	queries := repository.New(pool)

	client, err := mongo.Connect(ctx, options.Client().ApplyURI(mongoURI))
	if err != nil {
		t.Fatal(err)
	}
	defer client.Disconnect(ctx)
	mongoDB := client.Database(scratch + "_mongo")
	defer mongoDB.Drop(ctx)
	collection := mongoDB.Collection(repository.FORM_RESPONSES_COLLECTION_NAME)

	user, err := queries.CreateUser(ctx, repository.CreateUserParams{
		ID: uuid.Must(uuid.NewV7()), Email: "migration@test.local", Password: "x", Name: "Migration",
		Provider: "credentials", EmailVerified: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	description := "migration"
	workspace, err := queries.CreateWorkspace(ctx, repository.CreateWorkspaceParams{
		ID: uuid.Must(uuid.NewV7()), Name: "Migration WS", Color: "#000000", Description: &description, CreatedByID: user.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	active, anonymous, multiple := true, true, false
	formID := uuid.Must(uuid.NewV7())
	if err := queries.CreateForm(ctx, repository.CreateFormParams{
		ID: formID, WorkspaceID: workspace.ID, CreatedByID: user.ID,
		Title: "Migrated form", Description: "d",
		Active: &active, SendResponseEmail: &active,
		AllowAnonymousResponses: &anonymous, AllowMultipleResponses: &multiple,
		FormBody: repository.FormBody{},
	}); err != nil {
		t.Fatal(err)
	}

	oldID := primitive.NewObjectID()
	createdAt := time.Now().Add(-48 * time.Hour).UTC().Truncate(time.Millisecond)
	if _, err := collection.InsertOne(ctx, bson.M{
		"_id":           oldID,
		"form_id":       formID.String(),
		"workspace_id":  workspace.ID.String(),
		"deleted":       false,
		"created_at":    createdAt,
		"created_by_id": user.ID.String(),
		"device_ip":     "127.0.0.1",
		"answers_hash":  "hash-1",
		"status":        "reviewed",
		"notes":         []repository.FormResponseNote{{ID: uuid.NewString(), Body: "note", CreatedByID: user.ID.String(), CreatedAt: time.Now()}},
		"response":      bson.M{"name": "Ada"},
	}); err != nil {
		t.Fatal(err)
	}

	migrated, skipped, failed, err := run(ctx, pool, collection, 10)
	if err != nil {
		t.Fatal(err)
	}
	if migrated != 1 || skipped != 0 || failed != 0 {
		t.Fatalf("first run = migrated %d, skipped %d, failed %d; want 1/0/0", migrated, skipped, failed)
	}

	view, err := repository.GetFormResponseById(ctx, queries, repository.FormResponseRefParams{
		ResponseID: mappedID(oldID), FormID: formID, WorkspaceID: workspace.ID,
	})
	if err != nil {
		t.Fatalf("migrated response must be readable by its mapped id: %v", err)
	}
	if view.Response["name"] != "Ada" || view.Status != "reviewed" {
		t.Fatalf("migrated payload = %+v", view)
	}
	if view.LegacyMongoID == nil || *view.LegacyMongoID != oldID.Hex() {
		t.Fatalf("legacy id = %v, want %s", view.LegacyMongoID, oldID.Hex())
	}
	if !view.CreatedAt.Equal(createdAt) {
		t.Fatalf("created_at = %v, want %v", view.CreatedAt, createdAt)
	}
	if len(view.Notes) != 1 || view.Notes[0].Body != "note" {
		t.Fatalf("notes = %+v", view.Notes)
	}

	// old response links resolve through the legacy id
	resolved, err := repository.ResolveFormResponseID(ctx, queries, formID, workspace.ID, oldID.Hex())
	if err != nil || resolved != mappedID(oldID) {
		t.Fatalf("legacy link resolved to %v, %v; want %v", resolved, err, mappedID(oldID))
	}

	// a second run must not duplicate anything
	migrated, skipped, failed, err = run(ctx, pool, collection, 10)
	if err != nil {
		t.Fatal(err)
	}
	if migrated != 0 || skipped != 1 || failed != 0 {
		t.Fatalf("second run = migrated %d, skipped %d, failed %d; want 0/1/0", migrated, skipped, failed)
	}
}
