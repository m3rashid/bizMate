package main

import (
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"bizMate/apis/auth"
)

// fixtures.json is the contract between the seeder and Playwright specs.
// Schema (also documented in infra/seed/README.md):
//
//	{
//	  "version": 1, "scale": 100, "seed": 20261208,
//	  "password": "password123",
//	  "fillerEmailPattern": "e2e-user-%04d@bizmate.test", "fillerUsers": 1995,
//	  "workspace": {"id": "...", "name": "E2E Workspace 0001"},
//	  "users": {"owner": {"id","name","email","password","role"}, ...,
//	            "admin", "member", "viewer", "invitee"},
//	  "invites": [{"target","id","workspaceId","email","token","acceptPath"}],
//	  "passwordReset": {"userId","email","token","resetPath"},
//	  "sampleFormId": "...", "sampleCalendarEventId": "...",
//	  "counts": {"users","workspaces","projects","tasks","workflows","forms","formResponses","calendarEvents","activityLogs"}
//	}
type fixtures struct {
	Version            int                    `json:"version"`
	Scale              int                    `json:"scale"`
	Seed               int64                  `json:"seed"`
	Password           string                 `json:"password"`
	FillerEmailPattern string                 `json:"fillerEmailPattern"`
	FillerUsers        int                    `json:"fillerUsers"`
	Workspace          fixtureRef             `json:"workspace"`
	Users              map[string]fixtureUser `json:"users"`
	Invites            []fixtureInvite        `json:"invites"`
	PasswordReset      fixturePasswordReset   `json:"passwordReset"`
	SampleFormID       string                 `json:"sampleFormId"`
	SampleCalendarID   string                 `json:"sampleCalendarEventId"`
	Counts             fixtureCounts          `json:"counts"`
}

type fixtureRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type fixtureUser struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

type fixtureInvite struct {
	Target      string `json:"target"`
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId"`
	Email       string `json:"email"`
	Token       string `json:"token"`
	AcceptPath  string `json:"acceptPath"`
}

type fixturePasswordReset struct {
	UserID    string `json:"userId"`
	Email     string `json:"email"`
	Token     string `json:"token"`
	ResetPath string `json:"resetPath"`
}

type fixtureCounts struct {
	Users          int `json:"users"`
	Workspaces     int `json:"workspaces"`
	Projects       int `json:"projects"`
	Tasks          int `json:"tasks"`
	Workflows      int `json:"workflows"`
	Forms          int `json:"forms"`
	FormResponses  int `json:"formResponses"`
	CalendarEvents int `json:"calendarEvents"`
	ActivityLogs   int `json:"activityLogs"`
}

func buildFixtures(ds *dataset) (fixtures, error) {
	workspace := ds.Workspaces[0]
	result := fixtures{
		Version:            1,
		Scale:              ds.Scale,
		Seed:               ds.Seed,
		Password:           ds.Password,
		FillerEmailPattern: "e2e-user-%04d@bizmate.test",
		FillerUsers:        len(ds.FillerUsers),
		Workspace:          fixtureRef{ID: workspace.ID.String(), Name: workspace.Name},
		Users:              map[string]fixtureUser{},
		SampleFormID:       ds.Forms[0].ID.String(),
		SampleCalendarID:   ds.CalendarEvents[0].ID.String(),
		Counts: fixtureCounts{
			Users:          len(ds.Users),
			Workspaces:     len(ds.Workspaces),
			Projects:       len(ds.Projects),
			Tasks:          len(ds.Tasks),
			Workflows:      len(ds.Workflows),
			Forms:          len(ds.Forms),
			FormResponses:  baseFormResponses * ds.Scale,
			CalendarEvents: len(ds.CalendarEvents),
			ActivityLogs:   baseActivityLogs * ds.Scale,
		},
	}

	roles := map[string]string{
		"owner": "owner", "admin": "admin", "member": "member",
		"viewer": "viewer", "invitee": "none",
	}
	for _, key := range []string{"owner", "admin", "member", "viewer", "invitee"} {
		user := ds.Actors[key]
		result.Users[key] = fixtureUser{
			ID:       user.ID.String(),
			Name:     user.Name,
			Email:    user.Email,
			Password: ds.Password,
			Role:     roles[key],
		}
	}

	for _, invite := range ds.Invites {
		token, err := auth.SignWorkspaceInviteToken(invite.ID, invite.WorkspaceID, invite.Email, ds.Now.Add(7*24*time.Hour))
		if err != nil {
			return fixtures{}, err
		}
		result.Invites = append(result.Invites, fixtureInvite{
			Target:      invite.Target,
			ID:          invite.ID.String(),
			WorkspaceID: invite.WorkspaceID.String(),
			Email:       invite.Email,
			Token:       token,
			AcceptPath:  "/app?inviteToken=" + url.QueryEscape(token),
		})
	}

	member := ds.Actors["member"]
	resetToken, err := auth.SignPasswordResetToken(member.ID, member.Email, ds.PasswordHash, ds.Now.Add(30*time.Minute))
	if err != nil {
		return fixtures{}, err
	}
	result.PasswordReset = fixturePasswordReset{
		UserID:    member.ID.String(),
		Email:     member.Email,
		Token:     resetToken,
		ResetPath: "/auth/reset-password?token=" + url.QueryEscape(resetToken),
	}

	return result, nil
}

func writeFixtures(path string, value fixtures) error {
	encoded, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	encoded = append(encoded, '\n')
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	return os.WriteFile(path, encoded, 0o644)
}
