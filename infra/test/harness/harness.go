// Package harness runs handler tests against a real Postgres and Mongo.
//
// A TestMain calls Main, which creates a throwaway database pair, runs the
// goose migrations, points the app's global connections at it, and seeds one
// admin user, workspace and session. Without TEST_POSTGRES_URI and
// TEST_MONGO_URI the environment is skipped, so plain `go test ./...` stays
// fast and offline.
package harness

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	// registers the "pgx" database/sql driver goose runs on
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"go.mongodb.org/mongo-driver/mongo"
	"golang.org/x/crypto/bcrypt"
)

// Password is the fixture user's password.
const Password = "harness-password"

// Env is the shared fixture of one handler test package.
type Env struct {
	Pool      *pgxpool.Pool
	Queries   *repository.Queries
	Mongo     *mongo.Database
	App       *fiber.App
	User      repository.User
	Workspace repository.Workspace
	SessionID uuid.UUID
	Token     string

	postgresURI string
	mongoURI    string
}

var current *Env

// Main is the whole body of a package's TestMain. The optional setup runs once
// the fixture exists, so it can register the package's handlers on env.App.
func Main(m *testing.M, setup ...func(*Env)) int {
	baseURI := os.Getenv("TEST_POSTGRES_URI")
	mongoURI := os.Getenv("TEST_MONGO_URI")
	if baseURI == "" || mongoURI == "" {
		fmt.Println("TEST_POSTGRES_URI and TEST_MONGO_URI not set; skipping DB-backed handler tests")
		return m.Run()
	}

	env, cleanup, err := newEnv(baseURI, mongoURI)
	if err != nil {
		fmt.Println("handler harness:", err)
		return 1
	}
	defer cleanup()

	current = env
	for _, register := range setup {
		register(env)
	}
	return m.Run()
}

// RequireS3 skips the test unless a local S3 (localstack) is configured.
func RequireS3(t *testing.T) {
	t.Helper()
	if os.Getenv("TEST_S3_ENDPOINT") == "" || os.Getenv("TEST_S3_BUCKET") == "" || os.Getenv("AWS_ACCESS_KEY_ID") == "" {
		t.Skip("TEST_S3_ENDPOINT, TEST_S3_BUCKET and AWS credentials not set; skipping S3-backed handler test")
	}
}

// Require returns the package fixture, or skips the test when the database
// environment variables were not set.
func Require(t *testing.T) *Env {
	t.Helper()
	if current == nil {
		t.Skip("TEST_POSTGRES_URI and TEST_MONGO_URI not set; skipping DB-backed handler test")
	}
	// plain unit tests in the same package swap utils.Env: point it back at
	// the fixture and re-mint the token under the restored secret
	utils.Env.PostgresUrl = current.postgresURI
	utils.Env.MongoUrl = current.mongoURI
	utils.Env.MongoDatabaseName = current.Mongo.Name()
	token, err := utils.GenerateJWT(current.User.ID, current.User.Email, current.User.Avatar, 0, current.SessionID)
	if err != nil {
		t.Fatalf("mint token: %v", err)
	}
	current.Token = token
	return current
}

func newEnv(baseURI, mongoURI string) (*Env, func(), error) {
	ctx := context.Background()
	scratch := scratchName()
	cleanups := []func(){}
	cleanup := func() {
		// LIFO: pools close before the databases are dropped
		for i := len(cleanups) - 1; i >= 0; i-- {
			cleanups[i]()
		}
	}

	adminPool, err := pgxpool.New(ctx, baseURI)
	if err != nil {
		return nil, cleanup, fmt.Errorf("connect admin: %w", err)
	}
	if _, err := adminPool.Exec(ctx, "DROP DATABASE IF EXISTS "+scratch); err != nil {
		adminPool.Close()
		return nil, cleanup, fmt.Errorf("drop scratch db: %w", err)
	}
	if _, err := adminPool.Exec(ctx, "CREATE DATABASE "+scratch); err != nil {
		adminPool.Close()
		return nil, cleanup, fmt.Errorf("create scratch db: %w", err)
	}
	cleanups = append(cleanups, func() {
		if _, err := adminPool.Exec(ctx, "DROP DATABASE IF EXISTS "+scratch); err != nil {
			fmt.Println("handler harness: could not drop scratch db:", err)
		}
		adminPool.Close()
	})

	scratchURI := withDatabase(baseURI, scratch)
	gooseDB, err := sql.Open("pgx", scratchURI)
	if err != nil {
		return nil, cleanup, fmt.Errorf("open sql db: %w", err)
	}
	cleanups = append(cleanups, func() { gooseDB.Close() })
	if err := goose.SetDialect("postgres"); err != nil {
		return nil, cleanup, fmt.Errorf("goose dialect: %w", err)
	}
	goose.SetLogger(goose.NopLogger())
	if err := goose.Up(gooseDB, migrationsDir()); err != nil {
		return nil, cleanup, fmt.Errorf("migrate up: %w", err)
	}

	// point the app globals at the scratch databases before anything connects
	isProduction := false
	utils.Env = utils.Environment{
		AppName:                "bizMate-test",
		ServerMode:             "test",
		IsProduction:           &isProduction,
		PostgresUrl:            scratchURI,
		MongoUrl:               mongoURI,
		MongoDatabaseName:      scratch,
		SessionSecret:          strings.Repeat("handler-test-secret-", 3),
		TwoFactorEncryptionKey: strings.Repeat("handler-test-2fa-key-", 3),
		FrontendUrl:            "http://localhost:3000",
		FrontendOrigin:         "http://localhost:3000",
		PasskeysEnabled:        true,
		WebauthnRpID:           "localhost",
		WebauthnOrigins:        []string{"http://localhost:3000"},
		// file-upload tests need a real bucket; they skip when these are empty
		AwsRegion:           os.Getenv("AWS_REGION"),
		AwsBucketName:       os.Getenv("TEST_S3_BUCKET"),
		AwsS3Endpoint:       os.Getenv("TEST_S3_ENDPOINT"),
		AwsS3PublicEndpoint: os.Getenv("TEST_S3_ENDPOINT"),
	}

	pool, err := utils.GetPostgresDB()
	if err != nil {
		return nil, cleanup, fmt.Errorf("connect scratch db: %w", err)
	}
	cleanups = append(cleanups, pool.Close)

	mongoDB, err := utils.GetMongoDB()
	if err != nil {
		return nil, cleanup, fmt.Errorf("connect mongo: %w", err)
	}
	cleanups = append(cleanups, func() {
		_ = mongoDB.Client().Disconnect(ctx)
		_ = mongoDB.Drop(ctx)
	})
	if err := repository.CreateMongoCollectionIndices(ctx, mongoDB); err != nil {
		return nil, cleanup, fmt.Errorf("mongo indices: %w", err)
	}
	// handlers log through the local pubsub; without it a log send panics
	utils.InitLogsLocalPubSub()

	env := &Env{Pool: pool, Queries: repository.New(pool), Mongo: mongoDB, App: fiber.New(), postgresURI: scratchURI, mongoURI: mongoURI}
	if err := seed(ctx, env); err != nil {
		return nil, cleanup, err
	}
	return env, cleanup, nil
}

func seed(ctx context.Context, env *Env) error {
	newID := func() uuid.UUID {
		id, err := uuid.NewV7()
		if err != nil {
			panic(err)
		}
		return id
	}
	userID, workspaceID, sessionID := newID(), newID(), newID()
	// the credential handlers compare bcrypt hashes, so the fixture carries one
	passwordHash, err := bcrypt.GenerateFromPassword([]byte(Password), bcrypt.MinCost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	user, err := env.Queries.CreateUser(ctx, repository.CreateUserParams{
		ID: userID, Email: fmt.Sprintf("harness-%s@t.io", userID), Password: string(passwordHash),
		Name: "Harness User", Provider: "credentials", EmailVerified: true,
	})
	if err != nil {
		return fmt.Errorf("seed user: %w", err)
	}
	description := "handler harness"
	workspace, err := env.Queries.CreateWorkspace(ctx, repository.CreateWorkspaceParams{
		ID: workspaceID, Name: "Harness Workspace", Color: "#000000", Description: &description, CreatedByID: userID,
	})
	if err != nil {
		return fmt.Errorf("seed workspace: %w", err)
	}
	if err := env.Queries.AddUserToWorkspace(ctx, repository.AddUserToWorkspaceParams{UserID: userID, WorkspaceID: workspaceID}); err != nil {
		return fmt.Errorf("seed membership: %w", err)
	}
	// workspace-admin is the permission level every middleware accepts
	if err := env.Queries.AddBarePermissionToUser(ctx, repository.AddBarePermissionToUserParams{
		ID: newID(), UserID: userID, WorkspaceID: workspaceID,
		ObjectType: repository.WorkspaceObjectType, ObjectID: uuid.Nil, Level: repository.PermissionLevelAdmin,
	}); err != nil {
		return fmt.Errorf("seed permission: %w", err)
	}
	if err := env.Queries.CreateUserSession(ctx, repository.CreateUserSessionParams{ID: sessionID, UserID: userID, UserAgent: "harness", Ip: "127.0.0.1"}); err != nil {
		return fmt.Errorf("seed session: %w", err)
	}
	token, err := utils.GenerateJWT(userID, user.Email, user.Avatar, 0, sessionID)
	if err != nil {
		return fmt.Errorf("mint token: %w", err)
	}

	env.User, env.Workspace, env.SessionID, env.Token = user, workspace, sessionID, token
	return nil
}

// Response is the decoded result of one request.
type Response struct {
	Status  int
	Headers http.Header
	Body    map[string]any
	Raw     []byte
}

// Member is an additional user in the fixture workspace, with its own session.
type Member struct {
	User      repository.User
	SessionID uuid.UUID
	Token     string
}

// AddMember creates a second workspace member with a session and token.
func (e *Env) AddMember(t *testing.T, name string) Member {
	t.Helper()
	return e.AddMemberTo(t, e.Workspace.ID, name)
}

// AddMemberTo is AddMember for another workspace.
func (e *Env) AddMemberTo(t *testing.T, workspaceID uuid.UUID, name string) Member {
	t.Helper()
	userID := newID(t)
	sessionID := newID(t)
	user, err := e.Queries.CreateUser(context.Background(), repository.CreateUserParams{
		ID: userID, Email: fmt.Sprintf("member-%s@t.io", userID), Password: "x",
		Name: name, Provider: "credentials", EmailVerified: true,
	})
	if err != nil {
		t.Fatalf("create member user: %v", err)
	}
	if err := e.Queries.AddUserToWorkspace(context.Background(), repository.AddUserToWorkspaceParams{UserID: userID, WorkspaceID: workspaceID}); err != nil {
		t.Fatalf("add member: %v", err)
	}
	if err := e.Queries.CreateUserSession(context.Background(), repository.CreateUserSessionParams{ID: sessionID, UserID: userID, UserAgent: "harness", Ip: "127.0.0.1"}); err != nil {
		t.Fatalf("create member session: %v", err)
	}
	token, err := utils.GenerateJWT(userID, user.Email, user.Avatar, 0, sessionID)
	if err != nil {
		t.Fatalf("mint member token: %v", err)
	}
	return Member{User: user, SessionID: sessionID, Token: token}
}

// Grant gives a member a workspace-wide bare permission.
func (e *Env) Grant(t *testing.T, member Member, objectType repository.ObjectType, level repository.PermissionLevel) {
	t.Helper()
	if err := e.Queries.AddBarePermissionToUser(context.Background(), repository.AddBarePermissionToUserParams{
		ID: newID(t), UserID: member.User.ID, WorkspaceID: e.Workspace.ID,
		ObjectType: objectType, ObjectID: uuid.Nil, Level: level,
	}); err != nil {
		t.Fatalf("grant %s: %v", objectType, err)
	}
}

// DoAs sends a JSON request authenticated as the given member.
func (e *Env) DoAs(t *testing.T, member Member, method, path string, body any) Response {
	t.Helper()
	return e.do(t, member.Token, method, path, body)
}

// Do sends a JSON request authenticated as the fixture user.
func (e *Env) Do(t *testing.T, method, path string, body any) Response {
	t.Helper()
	return e.do(t, e.Token, method, path, body)
}

func (e *Env) do(t *testing.T, token, method, path string, body any) Response {
	t.Helper()
	var reader io.Reader
	if body != nil {
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(payload)
	}
	req := httptest.NewRequest(method, path, reader)
	req.Header.Set("Authorization", "Bearer "+token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := e.App.Test(req, 30_000)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read response: %v", err)
	}
	var parsed map[string]any
	_ = json.Unmarshal(raw, &parsed)
	return Response{Status: res.StatusCode, Headers: res.Header, Body: parsed, Raw: raw}
}

// Get and Post are the two verbs the handler tests use.
func (e *Env) Get(t *testing.T, path string) Response { return e.Do(t, http.MethodGet, path, nil) }

func (e *Env) Post(t *testing.T, path string, body any) Response {
	return e.Do(t, http.MethodPost, path, body)
}

// Data returns the "data" member of a success envelope.
func (r Response) Data() any { return r.Body["data"] }

func newID(t *testing.T) uuid.UUID {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("uuid: %v", err)
	}
	return id
}

func scratchName() string {
	name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".test")
	var cleaned strings.Builder
	for _, char := range name {
		if char >= 'a' && char <= 'z' || char >= '0' && char <= '9' || char == '_' {
			cleaned.WriteRune(char)
		} else if char >= 'A' && char <= 'Z' {
			cleaned.WriteRune(char + 32)
		} else {
			cleaned.WriteByte('_')
		}
	}
	scratch := fmt.Sprintf("bizmate_handler_%s_%d", cleaned.String(), os.Getpid())
	if len(scratch) > 60 {
		scratch = scratch[:60]
	}
	return scratch
}

// migrationsDir finds db/migrations from the calling package's directory.
func migrationsDir() string {
	dir, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	for range 8 {
		candidate := filepath.Join(dir, "db", "migrations")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
		dir = filepath.Dir(dir)
	}
	panic("db/migrations not found above " + dir)
}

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
