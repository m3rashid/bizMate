package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"math/rand"
	"time"

	"bizMate/repository"

	"github.com/brianvoe/gofakeit/v7"
	"go.mongodb.org/mongo-driver/bson/primitive"
	"go.mongodb.org/mongo-driver/mongo"
)

const mongoBatchSize = 5000

// stableObjectID keeps Mongo document IDs reproducible across runs.
func stableObjectID(kind string, n int) primitive.ObjectID {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s:%d", kind, n)))
	var id primitive.ObjectID
	copy(id[:], sum[:12])
	return id
}

func seedMongo(ctx context.Context, db *mongo.Database, ds *dataset) error {
	// separate from the dataset's RNG so response/log generation stays
	// deterministic even if the dataset grows more fields later
	rnd := rand.New(rand.NewSource(ds.Seed + 1))
	faker := gofakeit.New(uint64(ds.Seed + 1))

	if err := seedFormResponses(ctx, db, ds, rnd, faker); err != nil {
		return err
	}
	return seedActivityLogs(ctx, db, ds, rnd, faker)
}

func seedFormResponses(ctx context.Context, db *mongo.Database, ds *dataset, rnd *rand.Rand, faker *gofakeit.Faker) error {
	collection := db.Collection(repository.FORM_RESPONSES_COLLECTION_NAME)
	deleted := false
	batch := make([]interface{}, 0, mongoBatchSize)
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		if _, err := collection.InsertMany(ctx, batch); err != nil {
			return fmt.Errorf("insert form responses: %w", err)
		}
		batch = batch[:0]
		return nil
	}

	for i := 0; i < baseFormResponses*ds.Scale; i++ {
		form := ds.Forms[i%len(ds.Forms)]
		members := ds.MembersByWorkspace[form.WorkspaceID]

		response := make(map[string]interface{}, len(form.InputNames))
		for _, name := range form.InputNames {
			switch name {
			case "email":
				response[name] = faker.Email()
			case "fullName":
				response[name] = faker.Name()
			default:
				response[name] = faker.Sentence()
			}
		}

		batch = append(batch, repository.FormResponse{
			ID:          stableObjectID("form-response", i),
			FormID:      form.ID.String(),
			Deleted:     &deleted,
			WorkspaceID: form.WorkspaceID.String(),
			CreatedAt:   ds.Now.Add(-time.Duration(rnd.Intn(60*24)) * time.Hour),
			CreatedByID: members[rnd.Intn(len(members))].String(),
			Response:    response,
		})
		if len(batch) == cap(batch) {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	return flush()
}

func seedActivityLogs(ctx context.Context, db *mongo.Database, ds *dataset, rnd *rand.Rand, faker *gofakeit.Faker) error {
	// each event must carry the object type it is actually about, or the
	// activity log links every row to the forms page
	events := []struct {
		code       string
		objectType repository.ObjectType
	}{
		{"user_login", repository.UserObjectType},
		{"create_workspace", repository.WorkspaceObjectType},
		{"create_form", repository.FormObjectType},
		{"send_workspace_invite", repository.WorkspaceInviteObjectType},
		{"accept_workspace_invite", repository.WorkspaceInviteObjectType},
		{"update_role", repository.RoleObjectType},
		{"export_form_responses", repository.FormResponsesObjectType},
	}
	batch := make([]interface{}, 0, mongoBatchSize)
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		if err := repository.InsertLogs(ctx, db, batch); err != nil {
			return fmt.Errorf("insert activity logs: %w", err)
		}
		batch = batch[:0]
		return nil
	}

	for i := 0; i < baseActivityLogs*ds.Scale; i++ {
		workspace := ds.Workspaces[i%len(ds.Workspaces)]
		members := ds.MembersByWorkspace[workspace.ID]
		user := ds.UsersByID[members[rnd.Intn(len(members))]]
		event := events[i%len(events)]

		batch = append(batch, repository.Log{
			ID:          stableObjectID("activity-log", i),
			Time:        ds.Now.Add(-time.Duration(rnd.Intn(30*24)) * time.Hour),
			UserEmail:   user.Email,
			LogLevel:    repository.LogLevelInfo,
			WorkspaceID: workspace.ID.String(),
			ObjectType:  string(event.objectType),
			Code:        event.code,
			Data:        repository.LogData{"message": faker.Sentence()},
		})
		if len(batch) == cap(batch) {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	return flush()
}
