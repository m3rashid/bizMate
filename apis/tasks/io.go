package tasks

import (
	taskservice "bizMate/services/tasks"
	"encoding/csv"
	"strconv"
	"strings"
	"time"

	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

const maxImportRows = 1000

var taskCsvColumns = []string{"title", "description", "status", "priority", "due_date", "project", "assignees", "labels"}

// exportTasks writes every task of the workspace as CSV. Emails and labels are
// joined with ";" so the file round-trips through import.
func exportTasks(ctx *fiber.Ctx) error {
	_, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	tasks, err := queries.ListTasks(ctx.Context(), repository.ListTasksParams{WorkspaceID: workspaceId, PageLimit: 10000, PageOffset: 0})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	projectNames := map[uuid.UUID]string{}
	projects, err := queries.ListProjects(ctx.Context(), repository.ListProjectsParams{WorkspaceID: workspaceId, PageLimit: 10000, PageOffset: 0})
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
		assignees, err := queries.ListTaskAssigneesForTasks(ctx.Context(), repository.ListTaskAssigneesForTasksParams{TaskIds: taskIds, WorkspaceID: workspaceId})
		if err == nil {
			for _, assignee := range assignees {
				assigneesByTask[assignee.TaskID] = append(assigneesByTask[assignee.TaskID], assignee.Email)
			}
		}
	}
	labelsByTask := map[uuid.UUID][]string{}
	labels, err := queries.ListTaskLabelRelationsForWorkspace(ctx.Context(), workspaceId)
	if err == nil {
		for _, label := range labels {
			labelsByTask[label.TaskID] = append(labelsByTask[label.TaskID], label.Name)
		}
	}

	ctx.Set(fiber.HeaderContentType, "text/csv")
	ctx.Set(fiber.HeaderContentDisposition, `attachment; filename="tasks.csv"`)

	writer := csv.NewWriter(ctx.Response().BodyWriter())
	if err := writer.Write(taskCsvColumns); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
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
			safeRow[i] = utils.SafeCsvCell(cell)
		}
		if err := writer.Write(safeRow); err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	return nil
}

type importTasksReqBody struct {
	CSV string `json:"csv" validate:"required"`
}

type importTasksResult struct {
	Imported int `json:"imported"`
	Skipped  int `json:"skipped"`
}

// importTasks reads the CSV export format back in. Unknown project, assignee
// or label values are dropped instead of failing the whole file.
func importTasks(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "User or Workspace not present"))
	}

	reqBody := importTasksReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	records, err := csv.NewReader(strings.NewReader(reqBody.CSV)).ReadAll()
	if err != nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid CSV file"))
	}
	if len(records) < 2 {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "The CSV file has no rows"))
	}
	if len(records)-1 > maxImportRows {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Too many rows to import"))
	}

	header := map[string]int{}
	for i, column := range records[0] {
		header[strings.ToLower(strings.TrimSpace(column))] = i
	}
	if _, ok := header["title"]; !ok {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "The CSV needs a title column"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	projectIds := map[string]uuid.UUID{}
	projects, err := queries.ListProjects(ctx.Context(), repository.ListProjectsParams{WorkspaceID: workspaceId, PageLimit: 10000, PageOffset: 0})
	if err == nil {
		for _, project := range projects {
			projectIds[strings.ToLower(project.Name)] = project.ID
		}
	}
	labelIds := map[string]uuid.UUID{}
	labels, err := queries.ListTaskLabels(ctx.Context(), workspaceId)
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

		id, err := utils.GenerateUuidV7()
		if err != nil {
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		task, err := queries.CreateTask(ctx.Context(), repository.CreateTaskParams{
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
			member, err := queries.GetWorkspaceMemberByEmail(ctx.Context(), repository.GetWorkspaceMemberByEmailParams{
				Lower:       email,
				WorkspaceID: workspaceId,
			})
			if err != nil {
				continue
			}
			_ = queries.AddTaskAssignee(ctx.Context(), repository.AddTaskAssigneeParams{TaskID: task.ID, UserID: member, WorkspaceID: workspaceId})
		}
		for _, name := range splitCsvList(cell("labels")) {
			labelId, ok := labelIds[strings.ToLower(name)]
			if !ok {
				newId, err := utils.GenerateUuidV7()
				if err != nil {
					continue
				}
				label, err := queries.CreateTaskLabel(ctx.Context(), repository.CreateTaskLabelParams{ID: newId, WorkspaceID: workspaceId, Name: name})
				if err != nil {
					continue
				}
				labelId = label.ID
				labelIds[strings.ToLower(name)] = labelId
			}
			_ = queries.AddTaskLabel(ctx.Context(), repository.AddTaskLabelParams{TaskID: task.ID, LabelID: labelId, WorkspaceID: workspaceId})
		}
		result.Imported++
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(result, i18n.ToLocalStringWithParams(ctx, "Imported {{.Imported}} tasks, skipped {{.Skipped}}", map[string]interface{}{"Imported": result.Imported, "Skipped": result.Skipped})),
	)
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
