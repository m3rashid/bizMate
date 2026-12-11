package main

import (
	"strings"
	"testing"
	"time"

	"bizMate/utils"
)

func testDataset(scale int) *dataset {
	now := time.Date(2026, 12, 8, 12, 0, 0, 0, time.UTC)
	return buildDataset(scale, 42, now, "password123", "hash")
}

func TestBuildDatasetCounts(t *testing.T) {
	ds := testDataset(2)

	if got, want := len(ds.Users), baseUsers*2; got != want {
		t.Errorf("users = %d, want %d", got, want)
	}
	if got, want := len(ds.Workspaces), baseWorkspaces*2; got != want {
		t.Errorf("workspaces = %d, want %d", got, want)
	}
	if got, want := len(ds.Forms), baseForms*2; got != want {
		t.Errorf("forms = %d, want %d", got, want)
	}
	if got, want := len(ds.CalendarEvents), baseCalendarEvents*2; got != want {
		t.Errorf("calendar events = %d, want %d", got, want)
	}
	if ds.Workspaces[0].CreatedBy != ds.Actors["owner"].ID {
		t.Error("workspace #1 is not owned by the owner actor")
	}

	// every role assignment must point at a real workspace membership
	members := map[[2]string]bool{}
	for _, member := range ds.Members {
		members[[2]string{member.UserID.String(), member.WorkspaceID.String()}] = true
	}
	for _, assignment := range ds.RoleAssignments {
		if !members[[2]string{assignment.UserID.String(), assignment.WorkspaceID.String()}] {
			t.Fatalf("role assigned to a non-member user %s in workspace %s", assignment.UserID, assignment.WorkspaceID)
		}
	}
}

func TestBuildDatasetDeterministic(t *testing.T) {
	a := testDataset(3)
	b := testDataset(3)

	if len(a.Users) != len(b.Users) || a.Users[17] != b.Users[17] {
		t.Error("users differ between runs")
	}
	if a.Forms[7].ID != b.Forms[7].ID || a.Forms[7].Title != b.Forms[7].Title {
		t.Error("forms differ between runs")
	}
	if a.CalendarEvents[9].ID != b.CalendarEvents[9].ID {
		t.Error("calendar events differ between runs")
	}
	if len(a.RoleAssignments) != len(b.RoleAssignments) {
		t.Error("role assignments differ between runs")
	}
}

func TestStableIDsAcrossScales(t *testing.T) {
	small := testDataset(1)
	large := testDataset(5)

	if small.Users[12].ID != large.Users[12].ID {
		t.Error("user IDs changed with scale")
	}
	if small.Workspaces[3].ID != large.Workspaces[3].ID {
		t.Error("workspace IDs changed with scale")
	}
	if small.Forms[4].ID != large.Forms[4].ID {
		t.Error("form IDs changed with scale")
	}
}

func TestBuildFixturesSignsTokens(t *testing.T) {
	utils.Env.SessionSecret = strings.Repeat("s", 32)
	ds := testDataset(1)

	values, err := buildFixtures(ds)
	if err != nil {
		t.Fatalf("buildFixtures: %v", err)
	}
	if len(values.Invites) != 2 {
		t.Fatalf("invites = %d, want 2", len(values.Invites))
	}
	for _, invite := range values.Invites {
		if strings.Count(invite.Token, ".") != 2 {
			t.Errorf("invite token for %s is not a JWT", invite.Email)
		}
		if invite.AcceptPath == "" {
			t.Errorf("invite for %s has no accept path", invite.Email)
		}
	}
	if strings.Count(values.PasswordReset.Token, ".") != 2 {
		t.Error("password reset token is not a JWT")
	}
	if values.Counts.FormResponses != baseFormResponses || values.Counts.ActivityLogs != baseActivityLogs {
		t.Errorf("mongo counts = %+v", values.Counts)
	}
}
