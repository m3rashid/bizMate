package contracts

import (
	"time"

	"bizMate/repository"

	"github.com/google/uuid"
)

// ProjectStatus is the project lifecycle state.
type ProjectStatus string

const (
	ProjectStatusActive    ProjectStatus = "active"
	ProjectStatusPaused    ProjectStatus = "paused"
	ProjectStatusCompleted ProjectStatus = "completed"
	ProjectStatusArchived  ProjectStatus = "archived"
)

// ProjectProgress is the task completion summary attached to a project.
type ProjectProgress struct {
	Total   int64 `json:"total"`
	Done    int64 `json:"done"`
	Percent int   `json:"percent"`
}

// ProjectMember is one workspace member assigned to a project.
type ProjectMember struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Email  string    `json:"email"`
	Avatar string    `json:"avatar"`
}

func ProjectMemberFromRow(row repository.ListProjectMembersRow) ProjectMember {
	return ProjectMember{ID: row.ID, Name: row.Name, Email: row.Email, Avatar: row.Avatar}
}

func ProjectMembersFromRows(rows []repository.ListProjectMembersRow) []ProjectMember {
	out := make([]ProjectMember, 0, len(rows))
	for _, row := range rows {
		out = append(out, ProjectMemberFromRow(row))
	}
	return out
}

// Project is one project row of the list endpoint, plus its progress.
type Project struct {
	ID          uuid.UUID       `json:"id"`
	WorkspaceID uuid.UUID       `json:"workspace_id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Status      string          `json:"status"`
	TargetDate  *time.Time      `json:"target_date"`
	CreatedByID uuid.UUID       `json:"created_by_id"`
	UpdatedByID *string         `json:"updated_by_id"`
	Deleted     bool            `json:"deleted"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
	Progress    ProjectProgress `json:"progress"`
}

func ProjectFromModel(project repository.Project, progress ProjectProgress) Project {
	return Project{
		ID:          project.ID,
		WorkspaceID: project.WorkspaceID,
		Name:        project.Name,
		Description: project.Description,
		Status:      project.Status,
		TargetDate:  optionalTime(project.TargetDate),
		CreatedByID: project.CreatedByID,
		UpdatedByID: optionalUUID(project.UpdatedByID),
		Deleted:     project.Deleted,
		CreatedAt:   project.CreatedAt.Time,
		UpdatedAt:   project.UpdatedAt.Time,
		Progress:    progress,
	}
}

// ProjectDetail is the project document returned by the single-project
// endpoints: the project row plus its members and progress.
type ProjectDetail struct {
	ID          uuid.UUID       `json:"id"`
	WorkspaceID uuid.UUID       `json:"workspace_id"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Status      string          `json:"status"`
	TargetDate  *time.Time      `json:"target_date"`
	CreatedByID uuid.UUID       `json:"created_by_id"`
	UpdatedByID *string         `json:"updated_by_id"`
	Deleted     bool            `json:"deleted"`
	CreatedAt   time.Time       `json:"created_at"`
	UpdatedAt   time.Time       `json:"updated_at"`
	Members     []ProjectMember `json:"members"`
	Progress    ProjectProgress `json:"progress"`
}

func ProjectDetailFromModel(project repository.Project, members []ProjectMember, progress ProjectProgress) ProjectDetail {
	base := ProjectFromModel(project, progress)
	return ProjectDetail{
		ID:          base.ID,
		WorkspaceID: base.WorkspaceID,
		Name:        base.Name,
		Description: base.Description,
		Status:      base.Status,
		TargetDate:  base.TargetDate,
		CreatedByID: base.CreatedByID,
		UpdatedByID: base.UpdatedByID,
		Deleted:     base.Deleted,
		CreatedAt:   base.CreatedAt,
		UpdatedAt:   base.UpdatedAt,
		Members:     members,
		Progress:    base.Progress,
	}
}

// CreateProjectReqBody is the request to create a project.
type CreateProjectReqBody struct {
	Name        string      `json:"name" validate:"required"`
	Description string      `json:"description"`
	Status      string      `json:"status"`
	TargetDate  *time.Time  `json:"target_date"`
	Members     []uuid.UUID `json:"members"`
}

// UpdateProjectReqBody is the request to update a project.
type UpdateProjectReqBody struct {
	ID          uuid.UUID   `json:"id" validate:"required"`
	Name        string      `json:"name" validate:"required"`
	Description string      `json:"description"`
	Status      string      `json:"status"`
	TargetDate  *time.Time  `json:"target_date"`
	Members     []uuid.UUID `json:"members"`
}
