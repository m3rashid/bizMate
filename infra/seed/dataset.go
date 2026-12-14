package main

import (
	"fmt"
	"math/rand"
	"time"

	"bizMate/apis/auth"
	"bizMate/repository"
	"bizMate/workflow"

	"github.com/brianvoe/gofakeit/v7"
	"github.com/google/uuid"
)

// One "×" of the dataset. E2E_SEED_SCALE multiplies every count, so 500×
// yields ~10k users, ~2.5k workspaces, ~15k forms, ~250k responses,
// ~25k calendar events and ~50k activity logs.
const (
	baseUsers          = 20
	baseWorkspaces     = 5
	baseProjects       = 5
	baseTasks          = 15
	baseWorkflows      = 4
	baseForms          = 30
	baseFormResponses  = 500
	baseCalendarEvents = 50
	baseActivityLogs   = 100
)

const (
	defaultScale = 100
	defaultSeed  = int64(20261208)
)

// seedNamespace makes generated UUIDs stable across runs and scales.
var seedNamespace = uuid.MustParse("9f1c2c1e-6a0e-4c1f-8d2a-2f6b1c9e4a10")

func stableID(kind string, n int) uuid.UUID {
	return uuid.NewSHA1(seedNamespace, []byte(fmt.Sprintf("%s:%d", kind, n)))
}

type actorSpec struct {
	key   string
	email string
	name  string
}

// Fixed order: the actor users are always the first users in the dataset.
var actorSpecs = []actorSpec{
	{"owner", "e2e-owner@bizmate.test", "E2E Owner"},
	{"admin", "e2e-admin@bizmate.test", "E2E Admin"},
	{"member", "e2e-member@bizmate.test", "E2E Member"},
	{"viewer", "e2e-viewer@bizmate.test", "E2E Viewer"},
	{"invitee", "e2e-invitee@bizmate.test", "E2E Invitee"},
}

const newInviteeEmail = "e2e-new-invitee@bizmate.test"

type seedUser struct {
	ID    uuid.UUID
	Name  string
	Email string
	Phone string
	Actor string
}

type seedWorkspace struct {
	ID          uuid.UUID
	Name        string
	Description string
	Color       string
	CreatedBy   uuid.UUID
}

type seedWorkspaceMember struct {
	UserID      uuid.UUID
	WorkspaceID uuid.UUID
}

type seedRole struct {
	ID          uuid.UUID
	Name        string
	Description string
	Permissions repository.RolePermissions
	WorkspaceID uuid.UUID
	CreatedByID uuid.UUID
}

type seedRoleAssignment struct {
	RoleID      uuid.UUID
	UserID      uuid.UUID
	WorkspaceID uuid.UUID
}

type seedBarePermission struct {
	ID          uuid.UUID
	UserID      uuid.UUID
	WorkspaceID uuid.UUID
	ObjectType  repository.ObjectType
	ObjectID    uuid.UUID
	Level       repository.PermissionLevel
}

type seedForm struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	CreatedByID uuid.UUID
	Title       string
	Description string
	Body        repository.FormBody
	InputNames  []string
	Active      bool
}

type seedCalendarEvent struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	CreatedByID uuid.UUID
	Name        string
	Description string
	Start       time.Time
	End         time.Time
	IsPrivate   bool
}

type seedCalendarParticipant struct {
	UserID  uuid.UUID
	EventID uuid.UUID
}

type seedProject struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	Name        string
	Description string
	Status      string
	CreatedByID uuid.UUID
}

type seedTask struct {
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	ProjectID   *uuid.UUID
	Title       string
	Description string
	Status      string
	Priority    int16
	DueDate     *time.Time
	CreatedByID uuid.UUID
}

type seedTaskAssignee struct {
	TaskID      uuid.UUID
	UserID      uuid.UUID
	WorkspaceID uuid.UUID
}

type seedWorkflow struct {
	ID            uuid.UUID
	WorkspaceID   uuid.UUID
	Name          string
	Description   string
	Enabled       bool
	TriggerType   string
	TriggerConfig repository.WorkflowTriggerConfig
	Conditions    repository.WorkflowConditionSet
	Actions       repository.WorkflowActionList
	CreatedByID   uuid.UUID
}

type seedInvite struct {
	Target      string
	ID          uuid.UUID
	WorkspaceID uuid.UUID
	Email       string
	CreatedByID uuid.UUID
}

type dataset struct {
	Scale        int
	Seed         int64
	Now          time.Time
	Password     string
	PasswordHash string

	Actors      map[string]seedUser
	ActorUsers  []seedUser
	FillerUsers []seedUser
	Users       []seedUser
	UsersByID   map[uuid.UUID]seedUser

	Workspaces         []seedWorkspace
	MembersByWorkspace map[uuid.UUID][]uuid.UUID
	Members            []seedWorkspaceMember

	Roles           []seedRole
	RoleAssignments []seedRoleAssignment
	BarePermissions []seedBarePermission

	Forms                []seedForm
	CalendarEvents       []seedCalendarEvent
	CalendarParticipants []seedCalendarParticipant

	Projects      []seedProject
	Tasks         []seedTask
	TaskAssignees []seedTaskAssignee
	Workflows     []seedWorkflow

	Invites []seedInvite
}

// buildDataset is pure: same scale/seed/time/password in, same dataset out.
func buildDataset(scale int, seed int64, now time.Time, password, passwordHash string) *dataset {
	faker := gofakeit.New(uint64(seed))
	rnd := rand.New(rand.NewSource(seed))
	// separate RNG so the newer entities never shift the existing dataset
	faker2 := gofakeit.New(uint64(seed + 2))
	rnd2 := rand.New(rand.NewSource(seed + 2))

	ds := &dataset{
		Scale:              scale,
		Seed:               seed,
		Now:                now,
		Password:           password,
		PasswordHash:       passwordHash,
		Actors:             map[string]seedUser{},
		UsersByID:          map[uuid.UUID]seedUser{},
		MembersByWorkspace: map[uuid.UUID][]uuid.UUID{},
	}

	// users: fixed actors first, deterministic filler after them
	totalUsers := baseUsers * scale
	for i, spec := range actorSpecs {
		user := seedUser{
			ID:    stableID("user", i),
			Name:  spec.name,
			Email: spec.email,
			Phone: fmt.Sprintf("+1555%07d", i),
			Actor: spec.key,
		}
		ds.ActorUsers = append(ds.ActorUsers, user)
		ds.Actors[spec.key] = user
		ds.Users = append(ds.Users, user)
	}
	for i := len(actorSpecs); i < totalUsers; i++ {
		fillerIndex := i - len(actorSpecs)
		user := seedUser{
			ID:    stableID("user", i),
			Name:  faker.Name(),
			Email: fmt.Sprintf("e2e-user-%04d@bizmate.test", fillerIndex+1),
			Phone: fmt.Sprintf("+1555%07d", fillerIndex%10000000),
		}
		ds.FillerUsers = append(ds.FillerUsers, user)
		ds.Users = append(ds.Users, user)
	}
	for _, user := range ds.Users {
		ds.UsersByID[user.ID] = user
	}

	// workspaces: #1 belongs to the owner actor, the rest to filler users
	totalWorkspaces := baseWorkspaces * scale
	colors := []string{"#2563eb", "#16a34a", "#dc2626", "#9333ea", "#f59e0b"}
	for i := 0; i < totalWorkspaces; i++ {
		createdBy := ds.Actors["owner"].ID
		if i > 0 {
			createdBy = ds.FillerUsers[(i-1)%len(ds.FillerUsers)].ID
		}
		ds.Workspaces = append(ds.Workspaces, seedWorkspace{
			ID:          stableID("workspace", i),
			Name:        fmt.Sprintf("E2E Workspace %04d", i+1),
			Description: fmt.Sprintf("Deterministic E2E workspace %d", i+1),
			Color:       colors[i%len(colors)],
			CreatedBy:   createdBy,
		})
	}

	// memberships: every filler belongs to one workspace, each creator to
	// theirs, and the known actors all join workspace #1
	seenMember := map[[2]uuid.UUID]bool{}
	addMember := func(workspaceIndex int, userID uuid.UUID) {
		workspaceID := ds.Workspaces[workspaceIndex].ID
		key := [2]uuid.UUID{workspaceID, userID}
		if seenMember[key] {
			return
		}
		seenMember[key] = true
		ds.Members = append(ds.Members, seedWorkspaceMember{UserID: userID, WorkspaceID: workspaceID})
		ds.MembersByWorkspace[workspaceID] = append(ds.MembersByWorkspace[workspaceID], userID)
	}
	for i, user := range ds.FillerUsers {
		addMember(i%totalWorkspaces, user.ID)
	}
	for i, workspace := range ds.Workspaces {
		addMember(i, workspace.CreatedBy)
	}
	for _, key := range []string{"owner", "admin", "member", "viewer"} {
		addMember(0, ds.Actors[key].ID)
	}

	// roles: the same default Member role the invite flow creates everywhere,
	// plus Admin/Viewer roles in the known workspace
	memberPermissions := auth.DefaultMemberRolePermissions()
	adminPermissions := permissionsWithLevel(memberPermissions, repository.PermissionLevelRead|repository.PermissionLevelCreate|repository.PermissionLevelUpdate|repository.PermissionLevelDelete|repository.PermissionLevelExport)
	viewerPermissions := permissionsWithLevel(memberPermissions, repository.PermissionLevelRead)

	roleIndex := 0
	roleIDs := make([]map[string]uuid.UUID, totalWorkspaces)
	for i := range roleIDs {
		roleIDs[i] = map[string]uuid.UUID{}
	}
	addRole := func(workspaceIndex int, name, description string, permissions repository.RolePermissions) uuid.UUID {
		workspace := ds.Workspaces[workspaceIndex]
		role := seedRole{
			ID:          stableID("role", roleIndex),
			Name:        name,
			Description: description,
			Permissions: permissions,
			WorkspaceID: workspace.ID,
			CreatedByID: workspace.CreatedBy,
		}
		roleIndex++
		ds.Roles = append(ds.Roles, role)
		roleIDs[workspaceIndex][name] = role.ID
		return role.ID
	}
	for i := range ds.Workspaces {
		addRole(i, "Member", "Default role for invited workspace members", memberPermissions)
		if i == 0 {
			addRole(i, "Admin", "Workspace administrator", adminPermissions)
			addRole(i, "Viewer", "Read-only workspace access", viewerPermissions)
		}
	}

	actorRoles := map[uuid.UUID]string{
		ds.Actors["admin"].ID:  "Admin",
		ds.Actors["member"].ID: "Member",
		ds.Actors["viewer"].ID: "Viewer",
	}
	for i, workspace := range ds.Workspaces {
		memberRoleID := roleIDs[i]["Member"]
		for _, userID := range ds.MembersByWorkspace[workspace.ID] {
			if userID == workspace.CreatedBy {
				continue
			}
			roleID := memberRoleID
			if roleName, ok := actorRoles[userID]; ok && i == 0 {
				roleID = roleIDs[i][roleName]
			}
			ds.RoleAssignments = append(ds.RoleAssignments, seedRoleAssignment{
				RoleID:      roleID,
				UserID:      userID,
				WorkspaceID: workspace.ID,
			})
		}
	}

	// workspace creators hold the same bare workspace-admin grant
	// createWorkspace gives them
	for i, workspace := range ds.Workspaces {
		ds.BarePermissions = append(ds.BarePermissions, seedBarePermission{
			ID:          stableID("bare-permission", i),
			UserID:      workspace.CreatedBy,
			WorkspaceID: workspace.ID,
			ObjectType:  repository.WorkspaceObjectType,
			Level:       repository.PermissionLevelAdmin,
		})
	}

	formTitles := []string{"Customer feedback", "Bug report", "Onboarding survey", "Event RSVP", "Team offsite", "NPS survey"}
	for i := 0; i < baseForms*scale; i++ {
		workspace := ds.Workspaces[i%totalWorkspaces]
		members := ds.MembersByWorkspace[workspace.ID]
		body, inputNames := makeFormBody(i)
		ds.Forms = append(ds.Forms, seedForm{
			ID:          stableID("form", i),
			WorkspaceID: workspace.ID,
			CreatedByID: members[rnd.Intn(len(members))],
			Title:       fmt.Sprintf("%s #%04d", formTitles[i%len(formTitles)], i+1),
			Description: faker.Sentence(),
			Body:        body,
			InputNames:  inputNames,
			Active:      i%3 != 0,
		})
	}

	// calendar events spread over ±30 days so the UI has data in its default range
	eventNames := []string{"Team sync", "Design review", "Customer call", "Sprint planning", "Retro", "All hands"}
	for i := 0; i < baseCalendarEvents*scale; i++ {
		workspace := ds.Workspaces[i%totalWorkspaces]
		members := ds.MembersByWorkspace[workspace.ID]
		creator := members[rnd.Intn(len(members))]
		start := now.Add(time.Duration(i%60-30) * 24 * time.Hour).
			Add(time.Duration(i%8) * time.Hour).
			Truncate(time.Hour)
		event := seedCalendarEvent{
			ID:          stableID("calendar-event", i),
			WorkspaceID: workspace.ID,
			CreatedByID: creator,
			Name:        fmt.Sprintf("%s #%04d", eventNames[i%len(eventNames)], i+1),
			Description: faker.Sentence(),
			Start:       start,
			End:         start.Add(time.Duration(30+15*(i%4)) * time.Minute),
			IsPrivate:   i%7 == 0,
		}
		ds.CalendarEvents = append(ds.CalendarEvents, event)

		participants := []uuid.UUID{creator}
		for j := 0; j < i%3; j++ {
			candidate := members[rnd.Intn(len(members))]
			if !containsUUID(participants, candidate) {
				participants = append(participants, candidate)
			}
		}
		for _, userID := range participants {
			ds.CalendarParticipants = append(ds.CalendarParticipants, seedCalendarParticipant{UserID: userID, EventID: event.ID})
		}
	}

	// projects and tasks: one project per workspace, tasks spread like forms
	projectStatuses := []string{"active", "paused", "completed"}
	for i := 0; i < baseProjects*scale; i++ {
		workspace := ds.Workspaces[i%totalWorkspaces]
		members := ds.MembersByWorkspace[workspace.ID]
		ds.Projects = append(ds.Projects, seedProject{
			ID:          stableID("project", i),
			WorkspaceID: workspace.ID,
			Name:        fmt.Sprintf("E2E Project %04d", i+1),
			Description: faker2.Sentence(),
			Status:      projectStatuses[i%len(projectStatuses)],
			CreatedByID: members[i%len(members)],
		})
	}

	taskStatuses := []string{"todo", "in_progress", "done", "canceled"}
	for i := 0; i < baseTasks*scale; i++ {
		workspace := ds.Workspaces[i%totalWorkspaces]
		members := ds.MembersByWorkspace[workspace.ID]
		creator := members[rnd2.Intn(len(members))]
		task := seedTask{
			ID:          stableID("task", i),
			WorkspaceID: workspace.ID,
			Title:       fmt.Sprintf("E2E Task %04d", i+1),
			Description: faker2.Sentence(),
			Status:      taskStatuses[i%len(taskStatuses)],
			Priority:    int16(i % 5),
			CreatedByID: creator,
		}
		// project i belongs to the same workspace as task i
		if i%2 == 0 {
			projectID := ds.Projects[i%totalWorkspaces].ID
			task.ProjectID = &projectID
		}
		if i%3 != 0 {
			due := now.Add(time.Duration(i%21-10) * 24 * time.Hour).Truncate(time.Hour)
			task.DueDate = &due
		}
		ds.Tasks = append(ds.Tasks, task)

		assignees := []uuid.UUID{creator}
		if candidate := members[rnd2.Intn(len(members))]; !containsUUID(assignees, candidate) {
			assignees = append(assignees, candidate)
		}
		for _, userID := range assignees {
			ds.TaskAssignees = append(ds.TaskAssignees, seedTaskAssignee{TaskID: task.ID, UserID: userID, WorkspaceID: workspace.ID})
		}
	}

	// workflows attach to real forms. Workspace #1 stays disabled: E2E
	// dispatches (task, calendar, invite) fire in it constantly, and an
	// enabled workflow would run mid-suite.
	formTemplateIndexes := []int{0, 2} // templates with a form_response trigger
	for i := 0; i < baseWorkflows*scale; i++ {
		workspace := ds.Workspaces[i%totalWorkspaces]
		members := ds.MembersByWorkspace[workspace.ID]
		// form i belongs to workspace i%totalWorkspaces as well
		form := ds.Forms[i%len(ds.Forms)]
		template := workflow.Templates[formTemplateIndexes[i%len(formTemplateIndexes)]]
		ds.Workflows = append(ds.Workflows, seedWorkflow{
			ID:            stableID("workflow", i),
			WorkspaceID:   workspace.ID,
			Name:          fmt.Sprintf("%s #%04d", template.Name, i+1),
			Description:   template.Description,
			Enabled:       i%totalWorkspaces != 0,
			TriggerType:   workflow.TriggerFormResponse,
			TriggerConfig: repository.WorkflowTriggerConfig{"form_id": form.ID.String(), "event": "created"},
			Conditions:    repository.WorkflowConditionSet{Match: "all", Groups: []repository.WorkflowConditionGroup{}},
			Actions:       template.Actions,
			CreatedByID:   members[rnd2.Intn(len(members))],
		})
	}

	// pending invites for the known workspace: one existing user, one stranger
	ds.Invites = []seedInvite{
		{Target: "existingUser", ID: stableID("invite", 0), WorkspaceID: ds.Workspaces[0].ID, Email: ds.Actors["invitee"].Email, CreatedByID: ds.Actors["owner"].ID},
		{Target: "newUser", ID: stableID("invite", 1), WorkspaceID: ds.Workspaces[0].ID, Email: newInviteeEmail, CreatedByID: ds.Actors["owner"].ID},
	}

	return ds
}

func permissionsWithLevel(base repository.RolePermissions, level repository.PermissionLevel) repository.RolePermissions {
	permissions := make(repository.RolePermissions, 0, len(base))
	for _, permission := range base {
		permission.Level = level
		permissions = append(permissions, permission)
	}
	return permissions
}

func makeFormBody(n int) (repository.FormBody, []string) {
	prefix := fmt.Sprintf("f%04d", n)
	children := []repository.FormElementType{}
	body := repository.FormBody{
		{ID: prefix + "-heading", Name: repository.Heading, Props: map[string]interface{}{"text": "Share your feedback", "className": ""}, Children: children},
		{ID: prefix + "-name", Name: repository.Input, Props: map[string]interface{}{"name": "fullName", "label": "Full name", "required": true, "labelClassName": "", "descriptionText": ""}, Children: children},
		{ID: prefix + "-email", Name: repository.Input, Props: map[string]interface{}{"name": "email", "label": "Email", "required": true, "labelClassName": "", "descriptionText": ""}, Children: children},
		{ID: prefix + "-feedback", Name: repository.TextareaInput, Props: map[string]interface{}{"name": "feedback", "label": "Feedback", "required": false, "labelClassName": "", "descriptionText": ""}, Children: children},
	}
	return body, []string{"fullName", "email", "feedback"}
}

func containsUUID(values []uuid.UUID, target uuid.UUID) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}
