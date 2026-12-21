package main

import (
	"context"
	"math/rand"
	"strconv"
	"time"

	"bizMate/internal/data/repository"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func stableUUID(kind string, n int) uuid.UUID {
	return uuid.NewSHA1(uuid.NameSpaceOID, []byte(kind+":"+strconv.Itoa(n)))
}

// seedActivityLogs bulk-loads the activity feed, formerly the MongoDB logs collection.
func seedActivityLogs(ctx context.Context, pool *pgxpool.Pool, ds *dataset, rnd *rand.Rand, faker *gofakeit.Faker) error {
	// each event must carry the object type it is actually about, or the activity log links every row to the forms page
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

	rows := make([][]any, 0, baseActivityLogs*ds.Scale)
	for i := 0; i < baseActivityLogs*ds.Scale; i++ {
		workspace := ds.Workspaces[i%len(ds.Workspaces)]
		members := ds.MembersByWorkspace[workspace.ID]
		user := ds.UsersByID[members[rnd.Intn(len(members))]]
		event := events[i%len(events)]

		rows = append(rows, []any{
			stableUUID("activity-log", i),
			ds.Now.Add(-time.Duration(rnd.Intn(30*24)) * time.Hour),
			user.Email,
			int16(0),
			workspace.ID,
			string(event.objectType),
			event.code,
			mustJSON(map[string]string{"message": faker.Sentence()}),
		})
	}
	return copyRows(ctx, pool, "activity_logs",
		[]string{"id", "time", "user_email", "log_level", "workspace_id", "object_type", "code", "data"}, rows)
}
