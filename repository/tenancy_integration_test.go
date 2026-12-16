package repository

// Tenant-isolation integration tests.
//
// They run against a throwaway database (created and dropped by the suite) so
// local dev data is never touched; set TEST_POSTGRES_URI to any database on
// the server (e.g. the compose one). The Mongo cases additionally need
// TEST_MONGO_URI. Without the env vars the suite skips, keeping plain
// `go test ./...` fast and offline.

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	// registers the "pgx" database/sql driver goose runs on
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
)

const scratchDatabaseName = "bizmate_tenancy_test"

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

func mustUuidV7(t *testing.T) uuid.UUID {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatalf("uuid v7: %v", err)
	}
	return id
}

func ts(value time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: value, Valid: true}
}

func TestTenantIsolation(t *testing.T) {
	baseURI := os.Getenv("TEST_POSTGRES_URI")
	if baseURI == "" {
		t.Skip("TEST_POSTGRES_URI not set; skipping tenancy integration tests")
	}

	ctx := context.Background()
	migrationsDir := filepath.Join("..", "db", "migrations")
	if _, err := os.Stat(migrationsDir); err != nil {
		t.Fatalf("migrations dir not found: %v", err)
	}

	adminPool, err := pgxpool.New(ctx, baseURI)
	if err != nil {
		t.Fatalf("connect admin: %v", err)
	}
	// cleanups run LIFO: pools close first, the scratch db is dropped last, by
	// an admin connection that is still open at that point
	t.Cleanup(adminPool.Close)
	if _, err := adminPool.Exec(ctx, "DROP DATABASE IF EXISTS "+scratchDatabaseName); err != nil {
		t.Fatalf("drop scratch db: %v", err)
	}
	if _, err := adminPool.Exec(ctx, "CREATE DATABASE "+scratchDatabaseName); err != nil {
		t.Fatalf("create scratch db: %v", err)
	}
	t.Cleanup(func() {
		if _, err := adminPool.Exec(ctx, "DROP DATABASE IF EXISTS "+scratchDatabaseName); err != nil {
			t.Logf("cleanup: could not drop scratch db: %v", err)
		}
	})

	scratchURI := withDatabase(baseURI, scratchDatabaseName)
	gooseDB, err := sql.Open("pgx", scratchURI)
	if err != nil {
		t.Fatalf("open sql db: %v", err)
	}
	t.Cleanup(func() { gooseDB.Close() })

	if err := goose.SetDialect("postgres"); err != nil {
		t.Fatalf("goose dialect: %v", err)
	}
	if err := goose.Up(gooseDB, migrationsDir); err != nil {
		t.Fatalf("migrate up: %v", err)
	}

	pool, err := pgxpool.New(ctx, scratchURI)
	if err != nil {
		t.Fatalf("connect scratch db: %v", err)
	}
	t.Cleanup(pool.Close)
	queries := New(pool)

	t.Run("migrations are reversible", func(t *testing.T) {
		if err := goose.DownTo(gooseDB, migrationsDir, 0); err != nil {
			t.Fatalf("migrate down to zero: %v", err)
		}
		if err := goose.Up(gooseDB, migrationsDir); err != nil {
			t.Fatalf("migrate up again: %v", err)
		}
	})

	// two users, each owning their own workspace; neither is a member of the other's
	userA := mustUuidV7(t)
	userB := mustUuidV7(t)
	if _, err := queries.CreateUser(ctx, CreateUserParams{
		ID: userA, Email: "a-tenancy@test.local", Password: "x", Name: "User A",
		Provider: "credentials", RefreshToken: "", Phone: "000", Avatar: "", EmailVerified: true,
	}); err != nil {
		t.Fatalf("seed user A: %v", err)
	}
	if _, err := queries.CreateUser(ctx, CreateUserParams{
		ID: userB, Email: "b-tenancy@test.local", Password: "x", Name: "User B",
		Provider: "credentials", RefreshToken: "", Phone: "000", Avatar: "", EmailVerified: true,
	}); err != nil {
		t.Fatalf("seed user B: %v", err)
	}

	description := "tenancy fixture"
	workspaceA, err := queries.CreateWorkspace(ctx, CreateWorkspaceParams{
		ID: mustUuidV7(t), Name: "Workspace A", Color: "#000000", Description: &description, CreatedByID: userA,
	})
	if err != nil {
		t.Fatalf("seed workspace A: %v", err)
	}
	workspaceB, err := queries.CreateWorkspace(ctx, CreateWorkspaceParams{
		ID: mustUuidV7(t), Name: "Workspace B", Color: "#000000", Description: &description, CreatedByID: userB,
	})
	if err != nil {
		t.Fatalf("seed workspace B: %v", err)
	}

	if err := queries.AddUserToWorkspace(ctx, AddUserToWorkspaceParams{UserID: userA, WorkspaceID: workspaceA.ID}); err != nil {
		t.Fatalf("membership A: %v", err)
	}
	if err := queries.AddUserToWorkspace(ctx, AddUserToWorkspaceParams{UserID: userB, WorkspaceID: workspaceB.ID}); err != nil {
		t.Fatalf("membership B: %v", err)
	}

	isMember := func(userID, workspaceID uuid.UUID) bool {
		t.Helper()
		member, err := queries.IsUserWorkspaceMember(ctx, IsUserWorkspaceMemberParams{UserID: userID, WorkspaceID: workspaceID})
		if err != nil {
			t.Fatalf("IsUserWorkspaceMember: %v", err)
		}
		return member
	}

	t.Run("membership", func(t *testing.T) {
		if !isMember(userA, workspaceA.ID) || !isMember(userB, workspaceB.ID) {
			t.Fatal("owner must be a member of their own workspace")
		}
		if isMember(userA, workspaceB.ID) || isMember(userB, workspaceA.ID) {
			t.Fatal("membership must not leak across workspaces")
		}
	})

	t.Run("device list only shows recent, unrevoked sessions", func(t *testing.T) {
		freshID, staleID, revokedID := mustUuidV7(t), mustUuidV7(t), mustUuidV7(t)
		for _, id := range []uuid.UUID{freshID, staleID, revokedID} {
			if err := queries.CreateUserSession(ctx, CreateUserSessionParams{ID: id, UserID: userA, UserAgent: "test", Ip: "127.0.0.1"}); err != nil {
				t.Fatalf("create session: %v", err)
			}
		}
		// older than the 24h JWT lifetime: still usable by nobody, so not a device
		if _, err := pool.Exec(ctx, `update user_sessions set last_seen_at = CURRENT_TIMESTAMP - interval '25 hours' where id = $1`, staleID); err != nil {
			t.Fatalf("age session: %v", err)
		}
		if _, err := pool.Exec(ctx, `update user_sessions set revoked = true where id = $1`, revokedID); err != nil {
			t.Fatalf("revoke session: %v", err)
		}

		sessions, err := queries.ListUserSessions(ctx, userA)
		if err != nil {
			t.Fatalf("list sessions: %v", err)
		}
		listed := map[uuid.UUID]bool{}
		for _, session := range sessions {
			listed[session.ID] = true
		}
		if !listed[freshID] {
			t.Fatal("an active session must be listed")
		}
		if listed[staleID] {
			t.Fatal("a session past the JWT lifetime must not be listed")
		}
		if listed[revokedID] {
			t.Fatal("a revoked session must not be listed")
		}
	})

	t.Run("role assignments are workspace-scoped", func(t *testing.T) {
		roleAID, roleBID := mustUuidV7(t), mustUuidV7(t)
		roleDescription := "tenancy role"
		for _, role := range []struct {
			id          uuid.UUID
			name        string
			workspaceID uuid.UUID
			createdBy   uuid.UUID
		}{
			{roleAID, "Role A", workspaceA.ID, userA},
			{roleBID, "Role B", workspaceB.ID, userB},
		} {
			if err := queries.CreateRole(ctx, CreateRoleParams{
				ID: role.id, Name: role.name, Description: &roleDescription,
				Permissions: RolePermissions{}, WorkspaceID: role.workspaceID, CreatedByID: role.createdBy,
			}); err != nil {
				t.Fatalf("create %s: %v", role.name, err)
			}
		}

		if rows, err := queries.AddUserToRole(ctx, AddUserToRoleParams{RoleID: roleAID, UserID: userA, WorkspaceID: workspaceA.ID}); err != nil || rows != 1 {
			t.Fatalf("valid assignment should insert one row, got %d, %v", rows, err)
		}
		if rows, err := queries.AddUserToRole(ctx, AddUserToRoleParams{RoleID: roleAID, UserID: userB, WorkspaceID: workspaceA.ID}); err != nil || rows != 0 {
			t.Fatalf("non-member assignment should insert no rows, got %d, %v", rows, err)
		}
		if rows, err := queries.AddUserToRole(ctx, AddUserToRoleParams{RoleID: roleBID, UserID: userA, WorkspaceID: workspaceA.ID}); err != nil || rows != 0 {
			t.Fatalf("foreign role assignment should insert no rows, got %d, %v", rows, err)
		}

		if _, err := pool.Exec(ctx, `insert into roles_users_relation(role_id,user_id,workspace_id) values ($1,$2,$3)`, roleBID, userA, workspaceA.ID); err == nil {
			t.Fatal("composite role foreign key should reject a cross-workspace role")
		}
		if _, err := pool.Exec(ctx, `insert into roles_users_relation(role_id,user_id,workspace_id) values ($1,$2,$3)`, roleAID, userB, workspaceA.ID); err == nil {
			t.Fatal("composite membership foreign key should reject a non-member")
		}
	})

	t.Run("invite deletion is workspace-scoped", func(t *testing.T) {
		inviteID := mustUuidV7(t)
		if err := queries.CreateWorkspaceInvite(ctx, CreateWorkspaceInviteParams{
			ID: inviteID, WorkspaceID: workspaceA.ID, Email: "invite@test.local", CreatedByID: userA,
		}); err != nil {
			t.Fatalf("create invite: %v", err)
		}
		if rows, err := queries.DeleteWorkspaceInvite(ctx, DeleteWorkspaceInviteParams{ID: inviteID, WorkspaceID: workspaceB.ID}); err != nil || rows != 0 {
			t.Fatalf("foreign workspace should not delete the invite, got %d, %v", rows, err)
		}
		if _, err := queries.GetInviteById(ctx, inviteID); err != nil {
			t.Fatalf("invite should remain after foreign delete: %v", err)
		}
		if rows, err := queries.DeleteWorkspaceInvite(ctx, DeleteWorkspaceInviteParams{ID: inviteID, WorkspaceID: workspaceA.ID}); err != nil || rows != 1 {
			t.Fatalf("owning workspace should delete the invite, got %d, %v", rows, err)
		}
	})

	t.Run("password reset is single-use", func(t *testing.T) {
		userID := mustUuidV7(t)
		if _, err := queries.CreateUser(ctx, CreateUserParams{
			ID: userID, Email: "reset-replay@test.local", Password: "old-hash", Name: "Reset Replay",
			Provider: "credentials", RefreshToken: "", Phone: "000", Avatar: "", EmailVerified: true,
		}); err != nil {
			t.Fatalf("seed user: %v", err)
		}

		// two concurrent resets verified against the same old hash must not both win
		type result struct {
			rows int64
			err  error
		}
		start := make(chan struct{})
		results := make(chan result, 2)
		for i := 0; i < 2; i++ {
			go func(newHash string) {
				<-start
				rows, err := queries.UpdateUserPassword(ctx, UpdateUserPasswordParams{
					ID: userID, Password: newHash, OldPassword: "old-hash",
				})
				results <- result{rows, err}
			}([]string{"new-hash-a", "new-hash-b"}[i])
		}
		close(start)

		var updated int64
		for i := 0; i < 2; i++ {
			if r := <-results; r.err != nil {
				t.Fatalf("password update: %v", r.err)
			} else {
				updated += r.rows
			}
		}
		if updated != 1 {
			t.Fatalf("exactly one of two concurrent resets must update the row, got %d", updated)
		}

		if version, err := queries.GetUserTokenVersion(ctx, userID); err != nil || version != 1 {
			t.Fatalf("a successful password change must bump the session version, got %d, %v", version, err)
		}
		if rows, err := queries.UpdateUserPassword(ctx, UpdateUserPasswordParams{
			ID: userID, Password: "rejected-hash", OldPassword: "old-hash",
		}); err != nil || rows != 0 {
			t.Fatalf("a stale old password must not update, got %d, %v", rows, err)
		}
		if version, err := queries.GetUserTokenVersion(ctx, userID); err != nil || version != 1 {
			t.Fatalf("a rejected password change must not bump the session version, got %d, %v", version, err)
		}
	})

	active, anonymous, multiple := true, true, false
	formID := mustUuidV7(t)
	if err := queries.CreateForm(ctx, CreateFormParams{
		ID: formID, WorkspaceID: workspaceA.ID, CreatedByID: userA,
		Title: "A private survey", Description: "cross-tenant probe",
		Active: &active, SendResponseEmail: &active,
		AllowAnonymousResponses: &anonymous, AllowMultipleResponses: &multiple,
		FormBody: FormBody{},
	}); err != nil {
		t.Fatalf("seed form: %v", err)
	}

	t.Run("forms stay workspace-scoped", func(t *testing.T) {
		if _, err := queries.GetFormById(ctx, GetFormByIdParams{ID: formID, WorkspaceID: workspaceA.ID}); err != nil {
			t.Fatalf("owning workspace must read its form: %v", err)
		}
		if _, err := queries.GetFormById(ctx, GetFormByIdParams{ID: formID, WorkspaceID: workspaceB.ID}); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("foreign workspace read must find nothing, got %v", err)
		}

		// an update addressed to the wrong workspace must be a silent no-op
		renamed := "hijacked"
		if err := queries.UpdateForm(ctx, UpdateFormParams{
			ID: formID, WorkspaceID: workspaceB.ID, Title: renamed, Description: "hijacked",
			Active: &active, SendResponseEmail: &active,
			AllowAnonymousResponses: &anonymous, AllowMultipleResponses: &multiple,
			SubmitText: nil, CancelText: nil,
		}); err != nil {
			t.Fatalf("cross-workspace update: %v", err)
		}
		form, err := queries.GetFormById(ctx, GetFormByIdParams{ID: formID, WorkspaceID: workspaceA.ID})
		if err != nil {
			t.Fatalf("re-read form: %v", err)
		}
		if form.Title != "A private survey" {
			t.Fatalf("cross-workspace update must not change the form, title is %q", form.Title)
		}

		// omitted optional switches keep their stored value instead of NULLing
		if err := queries.UpdateForm(ctx, UpdateFormParams{
			ID: formID, WorkspaceID: workspaceA.ID, Title: "A private survey", Description: "cross-tenant probe",
			NotificationRules: FormNotificationRuleList{},
		}); err != nil {
			t.Fatalf("partial update: %v", err)
		}
		if form, err := queries.GetFormById(ctx, GetFormByIdParams{ID: formID, WorkspaceID: workspaceA.ID}); err != nil {
			t.Fatalf("re-read form: %v", err)
		} else if form.Active == nil || !*form.Active {
			t.Fatalf("a partial update must keep active=true, got %v", form.Active)
		}

		// same for delete
		if err := queries.DeleteForm(ctx, DeleteFormParams{ID: formID, WorkspaceID: workspaceB.ID}); err != nil {
			t.Fatalf("cross-workspace delete: %v", err)
		}
		if _, err := queries.GetFormById(ctx, GetFormByIdParams{ID: formID, WorkspaceID: workspaceA.ID}); err != nil {
			t.Fatalf("form must survive a foreign delete: %v", err)
		}

		if forms, err := queries.PaginateForms(ctx, PaginateFormsParams{WorkspaceID: workspaceB.ID, Limit: 10, Offset: 0}); err != nil {
			t.Fatalf("paginate forms: %v", err)
		} else if len(forms) != 0 {
			t.Fatalf("workspace B must not list workspace A's forms, got %d", len(forms))
		}
	})

	eventStart := ts(time.Date(2026, 6, 1, 9, 0, 0, 0, time.UTC))
	eventEnd := ts(time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC))
	privateEvent := true
	publicEvent := false
	eventID := mustUuidV7(t)
	createEvent := func(id uuid.UUID, name string, isPrivate *bool) {
		t.Helper()
		if err := queries.CreateCalendarEvent(ctx, CreateCalendarEventParams{
			WorkspaceID: workspaceA.ID, ID: id, Name: name,
			Description: &description, StartTime: eventStart, EndTime: eventEnd,
			IsPrivate: isPrivate, CreatedByID: userA,
		}); err != nil {
			t.Fatalf("seed event %s: %v", name, err)
		}
		// mirrors createCalendarEvent: the creator is the first participant,
		// without which the range query hides private events from their owner
		if err := queries.AddCalendarEventParticipant(ctx, AddCalendarEventParticipantParams{UserID: userA, EventID: id}); err != nil {
			t.Fatalf("seed participant for %s: %v", name, err)
		}
	}
	createEvent(eventID, "A private event", &privateEvent)
	publicEventID := mustUuidV7(t)
	createEvent(publicEventID, "A public event", &publicEvent)

	eventsInRange := func(workspaceID, viewerID uuid.UUID, viewingOwn bool) int {
		t.Helper()
		events, err := queries.GetCalendarEventsInRangeByWorkspace(ctx, GetCalendarEventsInRangeByWorkspaceParams{
			WorkspaceID: workspaceID, UserID: viewerID,
			IsPrivate: viewingOwn, StartTime: ts(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)), EndTime: ts(time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)),
		})
		if err != nil {
			t.Fatalf("calendar range query: %v", err)
		}
		return len(events)
	}

	t.Run("calendar events stay workspace-scoped", func(t *testing.T) {
		if _, err := queries.GetCalendarEventById(ctx, GetCalendarEventByIdParams{ID: eventID, WorkspaceID: workspaceB.ID, UserID: userB}); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("foreign workspace must not read the event, got %v", err)
		}
		if _, err := queries.GetCalendarEventById(ctx, GetCalendarEventByIdParams{ID: eventID, WorkspaceID: workspaceA.ID, UserID: userB}); !errors.Is(err, pgx.ErrNoRows) {
			t.Fatalf("non-participant must not read a private event, got %v", err)
		}
		if _, err := queries.GetCalendarEventById(ctx, GetCalendarEventByIdParams{ID: eventID, WorkspaceID: workspaceA.ID, UserID: userA}); err != nil {
			t.Fatalf("participant should read a private event: %v", err)
		}
		if _, err := queries.GetCalendarEventById(ctx, GetCalendarEventByIdParams{ID: publicEventID, WorkspaceID: workspaceA.ID, UserID: userB}); err != nil {
			t.Fatalf("public event should pass the event visibility filter: %v", err)
		}
		if got := eventsInRange(workspaceB.ID, userB, true); got != 0 {
			t.Fatalf("workspace B must not list workspace A's events, got %d", got)
		}

		// inside workspace A: the owner sees both, a non-member viewer sees only public events
		if got := eventsInRange(workspaceA.ID, userA, true); got != 2 {
			t.Fatalf("owner should see both events, got %d", got)
		}
		if got := eventsInRange(workspaceA.ID, userB, false); got != 1 {
			t.Fatalf("non-member viewer should see only the public event, got %d", got)
		}

		// an event spanning the window edge belongs to every window it touches
		straddlingID := mustUuidV7(t)
		if err := queries.CreateCalendarEvent(ctx, CreateCalendarEventParams{
			WorkspaceID: workspaceA.ID, ID: straddlingID, Name: "Straddling event",
			Description: &description,
			StartTime:   ts(time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)),
			EndTime:     ts(time.Date(2027, 1, 5, 10, 0, 0, 0, time.UTC)),
			IsPrivate:   &publicEvent, CreatedByID: userA,
		}); err != nil {
			t.Fatalf("seed straddling event: %v", err)
		}
		for _, window := range [][2]time.Time{
			{time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 31, 23, 59, 59, 0, time.UTC)},
			{time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 31, 23, 59, 59, 0, time.UTC)},
		} {
			events, err := queries.GetCalendarEventsInRangeByWorkspace(ctx, GetCalendarEventsInRangeByWorkspaceParams{
				WorkspaceID: workspaceA.ID, UserID: userA, IsPrivate: true,
				StartTime: ts(window[0]), EndTime: ts(window[1]),
			})
			if err != nil {
				t.Fatalf("calendar range query: %v", err)
			}
			found := false
			for _, event := range events {
				if event.ID == straddlingID {
					found = true
				}
			}
			if !found {
				t.Fatalf("event straddling %v - %v must be listed", window[0], window[1])
			}
		}
	})

	t.Run("bare permissions stay workspace-scoped", func(t *testing.T) {
		if err := queries.AddBarePermissionToUser(ctx, AddBarePermissionToUserParams{
			ID: mustUuidV7(t), UserID: userB, WorkspaceID: workspaceB.ID,
			ObjectType: FormObjectType, ObjectID: uuid.Nil, Level: PermissionLevelRead,
		}); err != nil {
			t.Fatalf("grant permission: %v", err)
		}

		if grants, err := queries.GetUserBarePermissions(ctx, GetUserBarePermissionsParams{UserID: userB, WorkspaceID: workspaceB.ID}); err != nil {
			t.Fatalf("fetch grants: %v", err)
		} else if len(grants) != 1 {
			t.Fatalf("workspace B grant must be visible there, got %d", len(grants))
		}
		if grants, err := queries.GetUserBarePermissions(ctx, GetUserBarePermissionsParams{UserID: userB, WorkspaceID: workspaceA.ID}); err != nil {
			t.Fatalf("fetch grants: %v", err)
		} else if len(grants) != 0 {
			t.Fatalf("grants must not leak into workspace A, got %d", len(grants))
		}
	})

	t.Run("removing a user from one workspace leaves the other intact", func(t *testing.T) {
		if err := queries.RemoveUserFromWorkspace(ctx, RemoveUserFromWorkspaceParams{UserID: userB, WorkspaceID: workspaceB.ID}); err != nil {
			t.Fatalf("remove member: %v", err)
		}
		if isMember(userB, workspaceB.ID) {
			t.Fatal("user B must no longer be a member of workspace B")
		}
		if !isMember(userA, workspaceA.ID) {
			t.Fatal("workspace A membership must be untouched")
		}
	})

	t.Run("removed members drop out of projects", func(t *testing.T) {
		userC := mustUuidV7(t)
		if _, err := queries.CreateUser(ctx, CreateUserParams{
			ID: userC, Email: "c-tenancy@test.local", Password: "x", Name: "User C",
			Provider: "credentials", RefreshToken: "", Phone: "000", Avatar: "", EmailVerified: true,
		}); err != nil {
			t.Fatalf("seed user C: %v", err)
		}
		if err := queries.AddUserToWorkspace(ctx, AddUserToWorkspaceParams{UserID: userC, WorkspaceID: workspaceA.ID}); err != nil {
			t.Fatalf("membership C: %v", err)
		}
		project, err := queries.CreateProject(ctx, CreateProjectParams{
			ID: mustUuidV7(t), WorkspaceID: workspaceA.ID, Name: "Tenancy project",
			Description: "member probe", Status: "active", CreatedByID: userA,
		})
		if err != nil {
			t.Fatalf("seed project: %v", err)
		}

		memberParams := AddProjectMemberParams{ProjectID: project.ID, UserID: userC, WorkspaceID: workspaceA.ID}
		if err := queries.AddProjectMember(ctx, memberParams); err != nil {
			t.Fatalf("add member: %v", err)
		}
		listParams := ListProjectMembersParams{ProjectID: project.ID, WorkspaceID: workspaceA.ID}
		if members, err := queries.ListProjectMembers(ctx, listParams); err != nil || len(members) != 1 {
			t.Fatalf("active member should be listed, got %d, %v", len(members), err)
		}

		// leaving the workspace hides them, and the guard refuses to re-add them
		if err := queries.RemoveUserFromWorkspace(ctx, RemoveUserFromWorkspaceParams{UserID: userC, WorkspaceID: workspaceA.ID}); err != nil {
			t.Fatalf("remove membership: %v", err)
		}
		if err := queries.AddProjectMember(ctx, memberParams); err != nil {
			t.Fatalf("re-add member: %v", err)
		}
		if members, err := queries.ListProjectMembers(ctx, listParams); err != nil || len(members) != 0 {
			t.Fatalf("removed member must not be listed or re-added, got %d, %v", len(members), err)
		}

		// the removal path also deletes the row itself
		if err := queries.RemoveUserFromAllProjects(ctx, RemoveUserFromAllProjectsParams{UserID: userC, WorkspaceID: workspaceA.ID}); err != nil {
			t.Fatalf("clean projects: %v", err)
		}
	})

	t.Run("form responses stay workspace-scoped", func(t *testing.T) {
		formBID := mustUuidV7(t)
		if err := queries.CreateForm(ctx, CreateFormParams{
			ID: formBID, WorkspaceID: workspaceB.ID, CreatedByID: userB,
			Title: "B survey", Description: "response probe",
			Active: &active, SendResponseEmail: &active,
			AllowAnonymousResponses: &anonymous, AllowMultipleResponses: &multiple,
			FormBody: FormBody{},
		}); err != nil {
			t.Fatalf("seed form B: %v", err)
		}

		if _, err := CreateFormResponse(ctx, queries, CreateFormResponseParams{
			ID: mustUuidV7(t), FormID: formID, WorkspaceID: workspaceA.ID, CreatedByID: userA,
			Response: map[string]interface{}{"answer": "from workspace A"},
		}); err != nil {
			t.Fatalf("seed response A: %v", err)
		}
		if _, err := CreateFormResponse(ctx, queries, CreateFormResponseParams{
			ID: mustUuidV7(t), FormID: formBID, WorkspaceID: workspaceB.ID, CreatedByID: userB,
			Response: map[string]interface{}{"answer": "from workspace B"},
		}); err != nil {
			t.Fatalf("seed response B: %v", err)
		}

		if count, err := GetFormResponsesCount(ctx, queries, GetFormResponsesCountParams{FormID: formID, WorkspaceID: workspaceB.ID}); err != nil {
			t.Fatalf("count responses: %v", err)
		} else if count != 0 {
			t.Fatalf("workspace B must not count workspace A's responses, got %d", count)
		}
		if count, err := GetUserFormResponsesCount(ctx, queries, GetAllFormResponsesParams{FormID: formID, WorkspaceID: workspaceA.ID}, userB); err != nil {
			t.Fatalf("count user responses: %v", err)
		} else if count != 0 {
			t.Fatalf("user B must have no responses in workspace A, got %d", count)
		}
		if count, err := GetUserFormResponsesCount(ctx, queries, GetAllFormResponsesParams{FormID: formID, WorkspaceID: workspaceA.ID}, userA); err != nil {
			t.Fatalf("count own responses: %v", err)
		} else if count != 1 {
			t.Fatalf("user A should see exactly their one response, got %d", count)
		}
		iterated := 0
		if err := ForEachFormResponse(ctx, queries, GetAllFormResponsesParams{FormID: formID, WorkspaceID: workspaceA.ID}, func(FormResponseView) error {
			iterated++
			return nil
		}); err != nil || iterated != 1 {
			t.Fatalf("iteration should visit one active response, got %d, %v", iterated, err)
		}

		// a whole-form walk pages with keyset: every row exactly once, even when
		// every row shares one created_at (the id breaks the tie)
		pagingFormID := mustUuidV7(t)
		if err := queries.CreateForm(ctx, CreateFormParams{
			ID: pagingFormID, WorkspaceID: workspaceA.ID, CreatedByID: userA,
			Title: "paging probe", Description: "keyset probe", FormBody: FormBody{},
		}); err != nil {
			t.Fatalf("seed paging form: %v", err)
		}
		seeded := formResponsePageSize + 2
		if _, err := pool.Exec(ctx, `insert into form_responses (id, form_id, workspace_id, created_by_id, answers)
			select gen_random_uuid(), $1, $2, $3, '{}'::jsonb from generate_series(1, $4)`,
			pagingFormID, workspaceA.ID, userA, seeded); err != nil {
			t.Fatalf("seed paging responses: %v", err)
		}
		visited := map[uuid.UUID]bool{}
		if err := ForEachFormResponse(ctx, queries, GetAllFormResponsesParams{FormID: pagingFormID, WorkspaceID: workspaceA.ID}, func(response FormResponseView) error {
			if visited[response.ID] {
				return errors.New("response visited twice")
			}
			visited[response.ID] = true
			return nil
		}); err != nil {
			t.Fatalf("paged iteration: %v", err)
		}
		if len(visited) != seeded {
			t.Fatalf("paged iteration visited %d of %d responses", len(visited), seeded)
		}

		if responses, err := GetAllFormResponses(ctx, queries, GetAllFormResponsesParams{FormID: formBID, WorkspaceID: workspaceA.ID}); err != nil {
			t.Fatalf("fetch responses: %v", err)
		} else if len(responses) != 0 {
			t.Fatalf("workspace A must not read workspace B's responses, got %d", len(responses))
		}

		t.Run("one-response uniqueness is atomic", func(t *testing.T) {
			singleResponseUserID := userA.String()
			start := make(chan struct{})
			results := make(chan error, 2)
			for i := 0; i < 2; i++ {
				id := mustUuidV7(t)
				go func() {
					<-start
					_, err := CreateFormResponse(ctx, queries, CreateFormResponseParams{
						ID: id, FormID: formID, WorkspaceID: workspaceA.ID, CreatedByID: userA,
						SingleResponseUserID: &singleResponseUserID,
						Response:             map[string]interface{}{"answer": "concurrent"},
					})
					results <- err
				}()
			}
			close(start)

			created, duplicates := 0, 0
			for i := 0; i < 2; i++ {
				err := <-results
				switch {
				case err == nil:
					created++
				case isUniqueViolationErr(err):
					duplicates++
				default:
					t.Fatalf("unexpected insert error: %v", err)
				}
			}
			if created != 1 || duplicates != 1 {
				t.Fatalf("expected one insert and one duplicate rejection; got %d and %d", created, duplicates)
			}
		})

		t.Run("form response purge is scoped and retry-safe", func(t *testing.T) {
			params := GetAllFormResponsesParams{FormID: formID, WorkspaceID: workspaceA.ID}

			// deleteFormById marks the form deleted before purging, which is what
			// stops new submissions: GetFormById must stop seeing it immediately
			if err := queries.DeleteForm(ctx, DeleteFormParams{ID: formID, WorkspaceID: workspaceA.ID}); err != nil {
				t.Fatalf("soft delete form: %v", err)
			}
			if _, err := queries.GetFormById(ctx, GetFormByIdParams{ID: formID, WorkspaceID: workspaceA.ID}); !errors.Is(err, pgx.ErrNoRows) {
				t.Fatalf("a soft-deleted form must be invisible to submissions, got %v", err)
			}

			if err := DeleteFormResponsesByFormId(ctx, queries, params); err != nil {
				t.Fatalf("purge responses: %v", err)
			}

			// a submission already in flight can insert after the purge; the
			// handler re-checks the form and re-runs the purge as cleanup
			if _, err := CreateFormResponse(ctx, queries, CreateFormResponseParams{
				ID: mustUuidV7(t), FormID: formID, WorkspaceID: workspaceA.ID, CreatedByID: userA,
				Response: map[string]interface{}{"answer": "raced the delete"},
			}); err != nil {
				t.Fatalf("seed in-flight response: %v", err)
			}
			if err := DeleteFormResponsesByFormId(ctx, queries, params); err != nil {
				t.Fatalf("cleanup purge responses: %v", err)
			}

			// a failed delete request may be retried: both steps are idempotent
			if err := queries.DeleteForm(ctx, DeleteFormParams{ID: formID, WorkspaceID: workspaceA.ID}); err != nil {
				t.Fatalf("retry soft delete form: %v", err)
			}
			if err := DeleteFormResponsesByFormId(ctx, queries, params); err != nil {
				t.Fatalf("retry purge responses: %v", err)
			}
			if count, err := GetFormResponsesCount(ctx, queries, GetFormResponsesCountParams{FormID: formID, WorkspaceID: workspaceA.ID}); err != nil || count != 0 {
				t.Fatalf("target form responses should be gone, got %d, %v", count, err)
			}
			if count, err := GetFormResponsesCount(ctx, queries, GetFormResponsesCountParams{FormID: formBID, WorkspaceID: workspaceB.ID}); err != nil || count != 1 {
				t.Fatalf("other workspace responses must survive, got %d, %v", count, err)
			}
		})
	})
}

// isUniqueViolationErr reports a Postgres unique-violation (23505).
func isUniqueViolationErr(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
