package projects

import (
	"errors"
	"strings"
	"time"

	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var projectStatuses = []string{"active", "paused", "completed", "archived"}

type createProjectReqBody struct {
	Name        string      `json:"name" validate:"required"`
	Description string      `json:"description"`
	Status      string      `json:"status"`
	TargetDate  *time.Time  `json:"target_date"`
	Members     []uuid.UUID `json:"members"`
}

type updateProjectReqBody struct {
	ID          uuid.UUID   `json:"id" validate:"required"`
	Name        string      `json:"name" validate:"required"`
	Description string      `json:"description"`
	Status      string      `json:"status"`
	TargetDate  *time.Time  `json:"target_date"`
	Members     []uuid.UUID `json:"members"`
}

type projectProgress struct {
	Total   int64 `json:"total"`
	Done    int64 `json:"done"`
	Percent int   `json:"percent"`
}

type projectMemberView struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Email  string    `json:"email"`
	Avatar string    `json:"avatar"`
}

type projectListItem struct {
	repository.Project
	Progress projectProgress `json:"progress"`
}

type projectDetail struct {
	repository.Project
	Members  []projectMemberView `json:"members"`
	Progress projectProgress     `json:"progress"`
}

func normalizeProjectStatus(status string) (string, bool) {
	status = strings.TrimSpace(status)
	if status == "" {
		return "active", true
	}
	for _, known := range projectStatuses {
		if known == status {
			return status, true
		}
	}
	return "", false
}

func normalizeProjectName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > 150 {
		return "", false
	}
	return name, true
}

// buildProjectProgress turns per-status task counts into a completion percent.
// An empty project is 0%, not a division by zero.
func buildProjectProgress(stats []repository.ListProjectTaskStatsRow) map[uuid.UUID]projectProgress {
	progress := map[uuid.UUID]projectProgress{}
	for _, stat := range stats {
		if !stat.ProjectID.Valid {
			continue
		}
		id := uuid.UUID(stat.ProjectID.Bytes)
		current := progress[id]
		current.Total += stat.Count
		if stat.Status == "done" {
			current.Done += stat.Count
		}
		progress[id] = current
	}
	for id, current := range progress {
		if current.Total > 0 {
			current.Percent = int(current.Done * 100 / current.Total)
		}
		progress[id] = current
	}
	return progress
}

func projectStatsFor(ctx *fiber.Ctx, queries *repository.Queries, workspaceId uuid.UUID, projectIds []uuid.UUID) (map[uuid.UUID]projectProgress, error) {
	if len(projectIds) == 0 {
		return map[uuid.UUID]projectProgress{}, nil
	}
	stats, err := queries.ListProjectTaskStats(ctx.Context(), repository.ListProjectTaskStatsParams{WorkspaceID: workspaceId, ProjectIds: projectIds})
	if err != nil {
		return nil, err
	}
	return buildProjectProgress(stats), nil
}

func createProject(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	reqBody := createProjectReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	name, ok := normalizeProjectName(reqBody.Name)
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid project name"))
	}
	status, ok := normalizeProjectStatus(reqBody.Status)
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid project status"))
	}

	id, err := utils.GenerateUuidV7()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	tx, err := pgConn.Begin(ctx.Context())
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	defer tx.Rollback(ctx.Context())
	txQueries := queries.WithTx(tx)

	project, err := txQueries.CreateProject(ctx.Context(), repository.CreateProjectParams{
		ID:          id,
		WorkspaceID: workspaceId,
		Name:        name,
		Description: reqBody.Description,
		Status:      status,
		TargetDate:  toPgTimestamptz(reqBody.TargetDate),
		CreatedByID: userId,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	if err := replaceProjectMembers(ctx, txQueries, project.ID, workspaceId, reqBody.Members); err != nil {
		return err
	}

	if err := tx.Commit(ctx.Context()); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	detail, err := loadProjectDetail(ctx, queries, project)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Status(fiber.StatusCreated).JSON(utils.SendResponse(detail, i18n.ToLocalString(ctx, "Project created successfully")))
}

func updateProject(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	reqBody := updateProjectReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	name, ok := normalizeProjectName(reqBody.Name)
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid project name"))
	}
	status, ok := normalizeProjectStatus(reqBody.Status)
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid project status"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	existing, err := queries.GetProjectById(ctx.Context(), repository.GetProjectByIdParams{ID: reqBody.ID, WorkspaceID: workspaceId})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown project"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	tx, err := pgConn.Begin(ctx.Context())
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	defer tx.Rollback(ctx.Context())
	txQueries := queries.WithTx(tx)

	if err := txQueries.UpdateProject(ctx.Context(), repository.UpdateProjectParams{
		ID:          existing.ID,
		WorkspaceID: workspaceId,
		Name:        name,
		Description: reqBody.Description,
		Status:      status,
		TargetDate:  toPgTimestamptz(reqBody.TargetDate),
		UpdatedByID: pgtype.UUID{Bytes: userId, Valid: true},
	}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	// members are optional: an absent field leaves the project's members untouched
	if reqBody.Members != nil {
		if err := replaceProjectMembers(ctx, txQueries, existing.ID, workspaceId, reqBody.Members); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx.Context()); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	updated, err := queries.GetProjectById(ctx.Context(), repository.GetProjectByIdParams{ID: existing.ID, WorkspaceID: workspaceId})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	detail, err := loadProjectDetail(ctx, queries, updated)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(detail, i18n.ToLocalString(ctx, "Project updated successfully")))
}

func deleteProject(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	projectId, err := utils.StringToUuid(ctx.Params("projectId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown project"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	if _, err := queries.GetProjectById(ctx.Context(), repository.GetProjectByIdParams{ID: projectId, WorkspaceID: workspaceId}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown project"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	tx, err := pgConn.Begin(ctx.Context())
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	defer tx.Rollback(ctx.Context())
	txQueries := queries.WithTx(tx)

	// tasks outlive the project: drop the reference so kept tasks don't point at a deleted row
	if err := txQueries.UnassignProjectFromTasks(ctx.Context(), repository.UnassignProjectFromTasksParams{ProjectID: pgtype.UUID{Bytes: projectId, Valid: true}, WorkspaceID: workspaceId}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := txQueries.DeleteProject(ctx.Context(), repository.DeleteProjectParams{ID: projectId, WorkspaceID: workspaceId}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if err := tx.Commit(ctx.Context()); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(nil, i18n.ToLocalString(ctx, "Project deleted successfully")))
}

func getProject(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	projectId, err := utils.StringToUuid(ctx.Params("projectId"))
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown project"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	project, err := queries.GetProjectById(ctx.Context(), repository.GetProjectByIdParams{ID: projectId, WorkspaceID: workspaceId})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown project"))
		}
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	detail, err := loadProjectDetail(ctx, queries, project)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(detail, i18n.ToLocalString(ctx, "Project fetched successfully")))
}

func paginateProjects(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	var status *string
	if raw := strings.TrimSpace(ctx.Query("status")); raw != "" {
		if normalized, ok := normalizeProjectStatus(raw); ok {
			status = &normalized
		}
	}
	var search *string
	if raw := strings.TrimSpace(ctx.Query("search")); raw != "" {
		search = &raw
	}

	pgRes := utils.PaginationResponse[projectListItem]{}
	if err := pgRes.ParseQuery(ctx, 100); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	total, err := queries.CountProjects(ctx.Context(), repository.CountProjectsParams{WorkspaceID: workspaceId, Status: status, Search: search})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	projects, err := queries.ListProjects(ctx.Context(), repository.ListProjectsParams{
		WorkspaceID: workspaceId,
		Status:      status,
		Search:      search,
		PageLimit:   pgRes.Limit,
		PageOffset:  (pgRes.CurrentPage - 1) * pgRes.Limit,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	projectIds := make([]uuid.UUID, 0, len(projects))
	for _, project := range projects {
		projectIds = append(projectIds, project.ID)
	}
	progress, err := projectStatsFor(ctx, queries, workspaceId, projectIds)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	items := make([]projectListItem, 0, len(projects))
	for _, project := range projects {
		items = append(items, projectListItem{Project: project, Progress: progress[project.ID]})
	}

	pgRes.Docs = items
	pgRes.TotalDocs = total
	pgRes.BuildPaginationResponse()
	return ctx.Status(fiber.StatusOK).JSON(utils.SendResponse(pgRes, i18n.ToLocalString(ctx, "Projects fetched successfully")))
}

func loadProjectDetail(ctx *fiber.Ctx, queries *repository.Queries, project repository.Project) (projectDetail, error) {
	detail := projectDetail{Project: project, Members: []projectMemberView{}}

	members, err := queries.ListProjectMembers(ctx.Context(), repository.ListProjectMembersParams{ProjectID: project.ID, WorkspaceID: project.WorkspaceID})
	if err != nil {
		return detail, err
	}
	for _, member := range members {
		detail.Members = append(detail.Members, projectMemberView{ID: member.ID, Name: member.Name, Email: member.Email, Avatar: member.Avatar})
	}

	progress, err := projectStatsFor(ctx, queries, project.WorkspaceID, []uuid.UUID{project.ID})
	if err != nil {
		return detail, err
	}
	detail.Progress = progress[project.ID]
	return detail, nil
}

func replaceProjectMembers(ctx *fiber.Ctx, queries *repository.Queries, projectId uuid.UUID, workspaceId uuid.UUID, members []uuid.UUID) error {
	if err := queries.RemoveAllProjectMembers(ctx.Context(), repository.RemoveAllProjectMembersParams{ProjectID: projectId, WorkspaceID: workspaceId}); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	for _, member := range members {
		if err := queries.AddProjectMember(ctx.Context(), repository.AddProjectMemberParams{ProjectID: projectId, UserID: member, WorkspaceID: workspaceId}); err != nil {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Unknown assignee"))
		}
	}
	return nil
}

func toPgTimestamptz(value *time.Time) pgtype.Timestamptz {
	if value == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: *value, Valid: true}
}
