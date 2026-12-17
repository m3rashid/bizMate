package contracts

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"bizMate/internal/data/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// The web client reads this row through the contract, so it must serialize exactly like the sqlc row it replaces.
func TestWorkspaceUserFromRowKeepsJSON(t *testing.T) {
	roleID := uuid.MustParse("018f0000-0000-7000-8000-000000000001")
	deactivated := true
	roleName := "Admin"

	full := repository.PaginateUsersInWorkspaceRow{
		ID:          uuid.MustParse("018f0000-0000-7000-8000-000000000002"),
		Name:        "Ada",
		Email:       "ada@example.com",
		Phone:       "+91 99999 99999",
		Avatar:      "avatar.png",
		Deactivated: &deactivated,
		CreatedAt:   pgtype.Timestamptz{Time: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC), Valid: true},
		Provider:    "credentials",
		RoleID:      pgtype.UUID{Bytes: roleID, Valid: true},
		RoleName:    &roleName,
	}
	// a member without a role and without optional values must still match
	bare := repository.PaginateUsersInWorkspaceRow{ID: full.ID, CreatedAt: full.CreatedAt}

	for _, row := range []repository.PaginateUsersInWorkspaceRow{full, bare} {
		want := marshalToMap(t, row)
		got := marshalToMap(t, WorkspaceUserFromRow(row))
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("contract JSON drifted from the row:\n got %v\nwant %v", got, want)
		}
	}
}

func marshalToMap(t *testing.T, value any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	out := map[string]any{}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	return out
}
