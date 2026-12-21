package main

import (
	"context"
	"math/rand"
	"time"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/jackc/pgx/v5/pgxpool"
)

func seedFormResponses(ctx context.Context, pool *pgxpool.Pool, ds *dataset, rnd *rand.Rand, faker *gofakeit.Faker) error {
	rows := make([][]any, 0, baseFormResponses*ds.Scale)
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

		rows = append(rows, []any{
			stableUUID("form-response", i),
			form.ID,
			form.WorkspaceID,
			members[rnd.Intn(len(members))],
			ds.Now.Add(-time.Duration(rnd.Intn(60*24)) * time.Hour),
			mustJSON(response),
		})
	}
	return copyRows(ctx, pool, "form_responses", []string{"id", "form_id", "workspace_id", "created_by_id", "created_at", "answers"}, rows)
}
