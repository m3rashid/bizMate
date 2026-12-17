package tasks

import (
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"
	"time"

	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	taskservice "bizMate/services/tasks"
	"bizMate/authn"
	"bizMate/dbx"
	"bizMate/httpx"
	"bizMate/shared"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const maxImportRows = 1000

var taskCsvColumns = []string{"title", "description", "status", "priority", "due_date", "project", "assignees", "labels"}

// exportTasks writes every workspace task as CSV; emails and labels join with ";" so import can round-trip the file.
func exportTasks(w http.ResponseWriter, r *http.Request) error {
	_, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	// page until a short page: one capped query silently truncated the export
	allTasks := []repository.Task{}
	for offset := int32(0); ; offset += 1000 {
		batch, err := queries.ListTasks(r.Context(), repository.ListTasksParams{WorkspaceID: workspaceId, PageLimit: 1000, PageOffset: offset})
		if err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
		allTasks = append(allTasks, batch...)
		if len(batch) < 1000 {
			break
		}
	}
	tasks := allTasks

	projectNames := map[uuid.UUID]string{}
	projects, err := queries.ListProjects(r.Context(), repository.ListProjectsParams{WorkspaceID: workspaceId, PageLimit: 10000, PageOffset: 0})
	if err == nil {
		for _, project := range projects {
			projectNames[project.ID] = project.Name
		}
	}

	taskIds := make([]uuid.UUID, 0, len(tasks))
	for _, task := range tasks {
		taskIds = append(taskIds, task.ID)
	}
	assigneesByTask := map[uuid.UUID][]string{}
	if len(taskIds) > 0 {
		assignees, err := queries.ListTaskAssigneesForTasks(r.Context(), repository.ListTaskAssigneesForTasksParams{TaskIds: taskIds, WorkspaceID: workspaceId})
		if err == nil {
			for _, assignee := range assignees {
				assigneesByTask[assignee.TaskID] = append(assigneesByTask[assignee.TaskID], assignee.Email)
			}
		}
	}
	labelsByTask := map[uuid.UUID][]string{}
	labels, err := queries.ListTaskLabelRelationsForWorkspace(r.Context(), workspaceId)
	if err == nil {
		for _, label := range labels {
			labelsByTask[label.TaskID] = append(labelsByTask[label.TaskID], label.Name)
		}
	}

	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", `attachment; filename="tasks.csv"`)

	writer := csv.NewWriter(w)
	if err := writer.Write(taskCsvColumns); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	for _, task := range tasks {
		dueDate := ""
		if task.DueDate.Valid {
			dueDate = task.DueDate.Time.UTC().Format(time.RFC3339)
		}
		project := ""
		if task.ProjectID.Valid {
			project = projectNames[uuid.UUID(task.ProjectID.Bytes)]
		}
		row := []string{
			task.Title,
			task.Description,
			task.Status,
			strconv.Itoa(int(task.Priority)),
			dueDate,
			project,
			strings.Join(assigneesByTask[task.ID], ";"),
			strings.Join(labelsByTask[task.ID], ";"),
		}
		safeRow := make([]string, len(row))
		for i, cell := range row {
			safeRow[i] = httpx.SafeCsvCell(cell)
		}
		if err := writer.Write(safeRow); err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	return nil
}

type importTasksResult struct {
	Imported int `json:"imported"`
	Skipped  int `json:"skipped"`
}

// importTasks reads the CSV export format; unknown project or assignee values are dropped instead of failing the file.
func importTasks(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "User or Workspace not present"))
	}

	reqBody := contracts.ImportTasksReqBody{}
	if err := httpx.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return httpx.NewError(http.StatusBadRequest, err.Error())
	}

	records, err := csv.NewReader(strings.NewReader(reqBody.CSV)).ReadAll()
	if err != nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid CSV file"))
	}
	if len(records) < 2 {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "The CSV file has no rows"))
	}
	if len(records)-1 > maxImportRows {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Too many rows to import"))
	}

	header := map[string]int{}
	for i, column := range records[0] {
		header[strings.ToLower(strings.TrimSpace(column))] = i
	}
	if _, ok := header["title"]; !ok {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "The CSV needs a title column"))
	}

	pgConn, err := dbx.GetPostgresDB()
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	projectIds := map[string]uuid.UUID{}
	projects, err := queries.ListProjects(r.Context(), repository.ListProjectsParams{WorkspaceID: workspaceId, PageLimit: 10000, PageOffset: 0})
	if err == nil {
		for _, project := range projects {
			projectIds[strings.ToLower(project.Name)] = project.ID
		}
	}
	labelIds := map[string]uuid.UUID{}
	labels, err := queries.ListTaskLabels(r.Context(), workspaceId)
	if err == nil {
		for _, label := range labels {
			labelIds[strings.ToLower(label.Name)] = label.ID
		}
	}

	result := importTasksResult{}
	for _, record := range records[1:] {
		cell := func(column string) string {
			index, ok := header[column]
			if !ok || index >= len(record) {
				return ""
			}
			return strings.TrimSpace(record[index])
		}

		title, ok := taskservice.NormalizeTaskTitle(cell("title"))
		if !ok {
			result.Skipped++
			continue
		}
		status, ok := taskservice.NormalizeTaskStatus(cell("status"))
		if !ok {
			status = "todo"
		}
		priority := int16(0)
		if raw := cell("priority"); raw != "" {
			if parsed, err := strconv.Atoi(raw); err == nil {
				if normalized, ok := taskservice.NormalizeTaskPriority(int16(parsed)); ok {
					priority = normalized
				}
			}
		}
		dueDate := pgtype.Timestamptz{}
		if raw := cell("due_date"); raw != "" {
			if parsed, err := time.Parse(time.RFC3339, raw); err == nil {
				dueDate = pgtype.Timestamptz{Time: parsed, Valid: true}
			}
		}
		projectId := pgtype.UUID{}
		if id, ok := projectIds[strings.ToLower(cell("project"))]; ok {
			projectId = pgtype.UUID{Bytes: id, Valid: true}
		}

		id, err := shared.GenerateUuidV7()
		if err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}
		task, err := queries.CreateTask(r.Context(), repository.CreateTaskParams{
			ID:          id,
			WorkspaceID: workspaceId,
			ProjectID:   projectId,
			Title:       title,
			Description: cell("description"),
			Status:      status,
			Priority:    priority,
			DueDate:     dueDate,
			SourceType:  "import",
			CreatedByID: userId,
		})
		if err != nil {
			result.Skipped++
			continue
		}

		for _, email := range splitCsvList(cell("assignees")) {
			member, err := queries.GetWorkspaceMemberByEmail(r.Context(), repository.GetWorkspaceMemberByEmailParams{
				Lower:       email,
				WorkspaceID: workspaceId,
			})
			if err != nil {
				continue
			}
			_, _ = queries.AddTaskAssignee(r.Context(), repository.AddTaskAssigneeParams{TaskID: task.ID, UserID: member, WorkspaceID: workspaceId})
		}
		for _, name := range splitCsvList(cell("labels")) {
			labelId, ok := labelIds[strings.ToLower(name)]
			if !ok {
				newId, err := shared.GenerateUuidV7()
				if err != nil {
					continue
				}
				label, err := queries.CreateTaskLabel(r.Context(), repository.CreateTaskLabelParams{ID: newId, WorkspaceID: workspaceId, Name: name})
				if err != nil {
					continue
				}
				labelId = label.ID
				labelIds[strings.ToLower(name)] = labelId
			}
			_ = queries.AddTaskLabel(r.Context(), repository.AddTaskLabelParams{TaskID: task.ID, LabelID: labelId, WorkspaceID: workspaceId})
		}
		result.Imported++
	}

	httpx.SendJSON(w, http.StatusOK,
		httpx.SendResponse(result, i18n.ToLocalStringCtxWithParams(r.Context(), "Imported {{.Imported}} tasks, skipped {{.Skipped}}", map[string]interface{}{"Imported": result.Imported, "Skipped": result.Skipped})),
	)
	return nil
}

func splitCsvList(raw string) []string {
	values := []string{}
	for _, value := range strings.Split(raw, ";") {
		value = strings.TrimSpace(value)
		if value != "" {
			values = append(values, value)
		}
	}
	return values
}
