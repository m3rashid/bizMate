package projects

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/authn"
	"bizMate/dbx"
	"bizMate/httpx"
	"bizMate/shared"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

var projectStatuses = []string{"active", "paused", "completed", "archived"}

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

// buildProjectProgress turns per-status counts into a completion percent; empty is 0%, not division by zero.
func buildProjectProgress(stats []repository.ListProjectTaskStatsRow) map[uuid.UUID]contracts.ProjectProgress {
	progress := map[uuid.UUID]contracts.ProjectProgress{}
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

func projectStatsFor(ctx context.Context, queries *repository.Queries, workspaceId uuid.UUID, projectIds []uuid.UUID) (map[uuid.UUID]contracts.ProjectProgress, error) {
	if len(projectIds) == 0 {
		return map[uuid.UUID]contracts.ProjectProgress{}, nil
	}
	stats, err := queries.ListProjectTaskStats(ctx, repository.ListProjectTaskStatsParams{WorkspaceID: workspaceId, ProjectIds: projectIds})
	if err != nil {
		return nil, err
	}
	return buildProjectProgress(stats), nil
}

func createProject(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.CreateProjectReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}
	name, ok := normalizeProjectName(reqBody.Name)
	if !ok {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid project name"))
	}
	status, ok := normalizeProjectStatus(reqBody.Status)
	if !ok {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid project status"))
	}

	id, err := shared.GenerateUuidV7()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	tx, err := pgConn.Begin(r.Context())
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	defer tx.Rollback(r.Context())
	txQueries := queries.WithTx(tx)

	project, err := txQueries.CreateProject(r.Context(), repository.CreateProjectParams{
		ID:          id,
		WorkspaceID: workspaceId,
		Name:        name,
		Description: reqBody.Description,
		Status:      status,
		TargetDate:  toPgTimestamptz(reqBody.TargetDate),
		CreatedByID: userId,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	if err := replaceProjectMembers(r.Context(), txQueries, project.ID, workspaceId, reqBody.Members); err != nil {
		return err
	}

	if err := tx.Commit(r.Context()); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	detail, err := loadProjectDetail(r.Context(), queries, project)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusCreated, httpx.SendResponse(detail, i18n.ToLocalStringCtx(r.Context(), "Project created successfully")))
	return nil
}

func updateProject(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.UpdateProjectReqBody{}
	fields, err := httpx.ParseBodyAndValidateWithFieldsHTTP(r, &reqBody)
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}
	name, ok := normalizeProjectName(reqBody.Name)
	if !ok {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid project name"))
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	existing, err := queries.GetProjectById(r.Context(), repository.GetProjectByIdParams{ID: reqBody.ID, WorkspaceID: workspaceId})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown project"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	// a field absent from the body keeps its stored value; a field that is present (even as null) replaces it
	status := existing.Status
	if _, present := fields["status"]; present {
		normalized, valid := normalizeProjectStatus(reqBody.Status)
		if !valid {
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid project status"))
		}
		status = normalized
	}
	description := existing.Description
	if _, present := fields["description"]; present {
		description = reqBody.Description
	}
	targetDate := existing.TargetDate
	if _, present := fields["target_date"]; present {
		targetDate = toPgTimestamptz(reqBody.TargetDate)
	}

	tx, err := pgConn.Begin(r.Context())
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	defer tx.Rollback(r.Context())
	txQueries := queries.WithTx(tx)

	if err := txQueries.UpdateProject(r.Context(), repository.UpdateProjectParams{
		ID:          existing.ID,
		WorkspaceID: workspaceId,
		Name:        name,
		Description: description,
		Status:      status,
		TargetDate:  targetDate,
		UpdatedByID: pgtype.UUID{Bytes: userId, Valid: true},
	}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	// members are optional: an absent field leaves the project's members untouched
	if reqBody.Members != nil {
		if err := replaceProjectMembers(r.Context(), txQueries, existing.ID, workspaceId, reqBody.Members); err != nil {
			return err
		}
	}

	if err := tx.Commit(r.Context()); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	updated, err := queries.GetProjectById(r.Context(), repository.GetProjectByIdParams{ID: existing.ID, WorkspaceID: workspaceId})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	detail, err := loadProjectDetail(r.Context(), queries, updated)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(detail, i18n.ToLocalStringCtx(r.Context(), "Project updated successfully")))
	return nil
}

func deleteProject(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	projectId, err := shared.StringToUuid(r.PathValue("projectId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown project"))
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	if _, err := queries.GetProjectById(r.Context(), repository.GetProjectByIdParams{ID: projectId, WorkspaceID: workspaceId}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown project"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	tx, err := pgConn.Begin(r.Context())
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	defer tx.Rollback(r.Context())
	txQueries := queries.WithTx(tx)

	// tasks outlive the project: drop the reference so kept tasks don't point at a deleted row
	if err := txQueries.UnassignProjectFromTasks(r.Context(), repository.UnassignProjectFromTasksParams{ProjectID: pgtype.UUID{Bytes: projectId, Valid: true}, WorkspaceID: workspaceId}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := txQueries.DeleteProject(r.Context(), repository.DeleteProjectParams{ID: projectId, WorkspaceID: workspaceId}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	if err := tx.Commit(r.Context()); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse[any](nil, i18n.ToLocalStringCtx(r.Context(), "Project deleted successfully")))
	return nil
}

func getProject(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	projectId, err := shared.StringToUuid(r.PathValue("projectId"))
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unknown project"))
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)
	project, err := queries.GetProjectById(r.Context(), repository.GetProjectByIdParams{ID: projectId, WorkspaceID: workspaceId})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown project"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	detail, err := loadProjectDetail(r.Context(), queries, project)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(detail, i18n.ToLocalStringCtx(r.Context(), "Project fetched successfully")))
	return nil
}

func paginateProjects(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	var status *string
	if raw := strings.TrimSpace(r.URL.Query().Get("status")); raw != "" {
		if normalized, ok := normalizeProjectStatus(raw); ok {
			status = &normalized
		}
	}
	var search *string
	if raw := strings.TrimSpace(r.URL.Query().Get("search")); raw != "" {
		search = &raw
	}

	pgRes := httpx.PaginationResponse[contracts.Project]{}
	pgRes.ParseQueryHTTP(r, 100)

	total, err := queries.CountProjects(r.Context(), repository.CountProjectsParams{WorkspaceID: workspaceId, Status: status, Search: search})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	projects, err := queries.ListProjects(r.Context(), repository.ListProjectsParams{
		WorkspaceID: workspaceId,
		Status:      status,
		Search:      search,
		PageLimit:   pgRes.Limit,
		PageOffset:  (pgRes.Page - 1) * pgRes.Limit,
	})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	projectIds := make([]uuid.UUID, 0, len(projects))
	for _, project := range projects {
		projectIds = append(projectIds, project.ID)
	}
	progress, err := projectStatsFor(r.Context(), queries, workspaceId, projectIds)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}

	items := make([]contracts.Project, 0, len(projects))
	for _, project := range projects {
		items = append(items, contracts.ProjectFromModel(project, progress[project.ID]))
	}

	pgRes.Docs = items
	pgRes.TotalDocs = total
	pgRes.BuildPaginationResponse()
	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(pgRes, i18n.ToLocalStringCtx(r.Context(), "Projects fetched successfully")))
	return nil
}

func loadProjectDetail(ctx context.Context, queries *repository.Queries, project repository.Project) (contracts.ProjectDetail, error) {
	members, err := queries.ListProjectMembers(ctx, repository.ListProjectMembersParams{ProjectID: project.ID, WorkspaceID: project.WorkspaceID})
	if err != nil {
		return contracts.ProjectDetail{}, err
	}

	progress, err := projectStatsFor(ctx, queries, project.WorkspaceID, []uuid.UUID{project.ID})
	if err != nil {
		return contracts.ProjectDetail{}, err
	}
	return contracts.ProjectDetailFromModel(project, contracts.ProjectMembersFromRows(members), progress[project.ID]), nil
}

func replaceProjectMembers(ctx context.Context, queries *repository.Queries, projectId uuid.UUID, workspaceId uuid.UUID, members []uuid.UUID) error {
	if err := queries.RemoveAllProjectMembers(ctx, repository.RemoveAllProjectMembersParams{ProjectID: projectId, WorkspaceID: workspaceId}); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	for _, member := range members {
		if err := queries.AddProjectMember(ctx, repository.AddProjectMemberParams{ProjectID: projectId, UserID: member, WorkspaceID: workspaceId}); err != nil {
			return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(ctx, "Unknown assignee"))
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
