package export

import (
	"errors"
	"sync"

	"bizMate/apis/permissions"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"go.mongodb.org/mongo-driver/mongo"
)

type ExportFormat string

const (
	excelFormat ExportFormat = "xlsx"
	csvFormat   ExportFormat = "csv"
)

// exportMetadataFields are the non-question columns a form-response export carries
var exportMetadataFields = []string{"id", "form_id", "created_at", "device_ip"}

func exportTable(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	reqBody := exportTableReqBodyType{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	table, ok := exportableTables[reqBody.TableName]
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "table data not exportable"))
	}

	// the object type depends on the requested table, so the permission check
	// runs in the handler instead of a route middleware
	if !permissions.HasPermission(ctx, table.objectType, repository.PermissionLevelExport) {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Unauthorized"))
	}

	if reqBody.Format != csvFormat && reqBody.Format != excelFormat {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "unsupported format"))
	}

	// every export holds a generated file in memory (xlsx buffers the whole
	// workbook); cap concurrent exports globally, per user and per workspace so
	// parallel requests cannot stack RAM and one user or workspace cannot hold
	// every slot. The global slot is given back once generation is done, before
	// the response is streamed, so a slow download cannot hold the instance pool.
	slot := acquireExportSlot(userId, workspaceId)
	if slot == nil {
		return fiber.NewError(fiber.StatusTooManyRequests, i18n.ToLocalString(ctx, "Too many exports are already running — try again shortly"))
	}
	defer slot.release()

	if table.stream != nil && reqBody.Format == excelFormat {
		if err := refuseOversizedExcelExport(ctx, reqBody, workspaceId); err != nil {
			return err
		}
	}

	if table.stream != nil {
		if reqBody.Format == csvFormat {
			return handleCsvExportRows(reqBody, func(writeRow func(map[string]interface{}) error) error {
				return table.stream(ctx, reqBody, workspaceId, writeRow)
			}, ctx, slot.releaseGlobal)
		}
		return handleExcelExportRows(reqBody, func(writeRow func(map[string]interface{}) error) error {
			return table.stream(ctx, reqBody, workspaceId, writeRow)
		}, ctx, slot.releaseGlobal)
	}

	rows, err := table.fetch(ctx, reqBody, workspaceId)
	if err != nil {
		return err
	}

	// reqBody.Fields are whitelisted inside fetch — they decide the column order here
	if reqBody.Format == csvFormat {
		return handleCsvExport(reqBody, rows, ctx, slot.releaseGlobal)
	} else if reqBody.Format == excelFormat {
		return handleExcelExport(reqBody, rows, ctx, slot.releaseGlobal)
	}
	return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "unsupported format"))
}

type exportTableFieldsReqBody = struct {
	TableName string `json:"tableName" validate:"required"`
	FormId    string `json:"formId"`
}

func getExportTableFields(ctx *fiber.Ctx) error {
	userId, workspaceId := utils.GetUserAndWorkspaceIdsOrZero(ctx)
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return fiber.NewError(fiber.StatusUnauthorized)
	}

	reqBody := exportTableFieldsReqBody{}
	if err := utils.ParseBodyAndValidate(ctx, &reqBody); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}

	table, ok := exportableTables[reqBody.TableName]
	if !ok {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "table data not exportable"))
	}

	if !permissions.HasPermission(ctx, table.objectType, repository.PermissionLevelExport) {
		return fiber.NewError(fiber.StatusUnauthorized, i18n.ToLocalString(ctx, "Unauthorized"))
	}

	fields, err := table.fields(ctx, reqBody, workspaceId)
	if err != nil {
		return err
	}

	return ctx.Status(fiber.StatusOK).JSON(
		utils.SendResponse(fiber.Map{"fields": fields, "fileNameWithoutExt": getFileName(reqBody.TableName, ctx)}, i18n.ToLocalString(ctx, "Export tables")),
	)
}

// formInputElementNames flattens the form body into the response field names,
// mirroring the key responses are submitted under.
func formInputElementNames(formBody repository.FormBody) []string {
	names := []string{}
	var walk func(elements repository.FormBody)
	walk = func(elements repository.FormBody) {
		for _, element := range elements {
			if name, ok := element.Props["name"].(string); ok && name != "" {
				names = append(names, name)
			}
			if len(element.Children) > 0 {
				walk(element.Children)
			}
		}
	}
	walk(formBody)
	return names
}

// streamFormResponseRows exports one form's responses; the form is looked up
// scoped to this workspace, so cross-workspace formIds resolve to nothing.
func streamFormResponseRows(
	ctx *fiber.Ctx,
	reqBody exportTableReqBodyType,
	workspaceId uuid.UUID,
	writeRow func(map[string]interface{}) error,
) error {
	formUid, err := utils.StringToUuid(reqBody.FormId)
	if err != nil || formUid == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "formId is required for this export"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	form, err := queries.GetFormById(ctx.Context(), repository.GetFormByIdParams{ID: formUid, WorkspaceID: workspaceId})
	if err != nil {
		return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "form not found"))
	}

	allowedFields := map[string]bool{}
	for _, name := range exportMetadataFields {
		allowedFields[name] = true
	}
	for _, name := range formInputElementNames(form.FormBody) {
		allowedFields[name] = true
	}
	if err := validateFields(ctx, reqBody.Fields, allowedFields); err != nil {
		return err
	}

	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}

	writeResponseRow := func(response repository.FormResponse) error {
		row := map[string]interface{}{
			"id":         response.ID,
			"form_id":    response.FormID,
			"created_at": response.CreatedAt,
			"device_ip":  utils.Ternary(response.DeviceIp != nil, *response.DeviceIp, "-"),
		}
		for key, value := range response.Response {
			row[key] = value
		}
		return writeRow(row)
	}

	// a single-response export reuses the table pipeline: same permission,
	// slot caps, column whitelist and CSV formula escaping
	if reqBody.ResponseId != "" {
		responseId, err := utils.StringToObjectID(reqBody.ResponseId)
		if err != nil {
			return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "Invalid response id"))
		}
		response, err := repository.GetFormResponseById(ctx.Context(), mongoDb, repository.FormResponseRefParams{
			ResponseID:  responseId,
			FormID:      form.ID,
			WorkspaceID: form.WorkspaceID,
		})
		if err != nil {
			if errors.Is(err, mongo.ErrNoDocuments) {
				return fiber.NewError(fiber.StatusNotFound, i18n.ToLocalString(ctx, "Unknown response"))
			}
			return fiber.NewError(fiber.StatusInternalServerError)
		}
		return writeResponseRow(response)
	}

	return repository.ForEachFormResponse(ctx.Context(), mongoDb, repository.GetAllFormResponsesParams{
		FormID:      form.ID,
		WorkspaceID: form.WorkspaceID,
	}, writeResponseRow)
}

func fetchUserRows(ctx *fiber.Ctx, reqBody exportTableReqBodyType, workspaceId uuid.UUID) ([]map[string]interface{}, error) {
	allowed := map[string]bool{}
	for key := range repository.UserJsonModel.Fields {
		allowed[key] = true
	}
	if err := validateFields(ctx, reqBody.Fields, allowed); err != nil {
		return nil, err
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return nil, fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	// one page, big enough for any real workspace — shortcut: paginate if a
	// workspace ever grows past this
	users, err := queries.PaginateUsersInWorkspace(ctx.Context(), repository.PaginateUsersInWorkspaceParams{
		WorkspaceID: workspaceId, Limit: 100000, Offset: 0,
	})
	if err != nil {
		return nil, fiber.NewError(fiber.StatusInternalServerError)
	}

	rows := []map[string]interface{}{}
	for _, user := range users {
		rows = append(rows, map[string]interface{}{
			"id":          user.ID,
			"created_at":  user.CreatedAt,
			"name":        user.Name,
			"email":       user.Email,
			"phone":       user.Phone,
			"deactivated": user.Deactivated,
			"provider":    user.Provider,
		})
	}
	return rows, nil
}

func fetchFormRows(ctx *fiber.Ctx, reqBody exportTableReqBodyType, workspaceId uuid.UUID) ([]map[string]interface{}, error) {
	allowed := map[string]bool{}
	for key := range repository.FormJsonModel.Fields {
		allowed[key] = true
	}
	if err := validateFields(ctx, reqBody.Fields, allowed); err != nil {
		return nil, err
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return nil, fiber.NewError(fiber.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	forms, err := queries.PaginateForms(ctx.Context(), repository.PaginateFormsParams{
		WorkspaceID: workspaceId, Limit: 100000, Offset: 0,
	})
	if err != nil {
		return nil, fiber.NewError(fiber.StatusInternalServerError)
	}

	rows := []map[string]interface{}{}
	for _, form := range forms {
		rows = append(rows, map[string]interface{}{
			"id":                        form.ID,
			"created_at":                form.CreatedAt,
			"workspace_id":              form.WorkspaceID,
			"created_by_id":             form.CreatedByID,
			"title":                     form.Title,
			"description":               form.Description,
			"active":                    form.Active,
			"allow_anonymous_responses": form.AllowAnonymousResponses,
			"allow_multiple_responses":  form.AllowMultipleResponses,
			"submit_text":               form.SubmitText,
			"cancel_text":               form.CancelText,
		})
	}
	return rows, nil
}

// validateFields refuses any requested column outside the table's schema —
// otherwise a hand-crafted request could exfiltrate non-exportable columns
func validateFields(ctx *fiber.Ctx, requested []string, allowed map[string]bool) error {
	for _, field := range requested {
		if !allowed[field] {
			return fiber.NewError(
				fiber.StatusBadRequest,
				i18n.ToLocalStringWithParams(ctx, "field is not exportable: {{.Field}}", map[string]interface{}{"Field": field}),
			)
		}
	}
	return nil
}

// shortcut: fixed caps, revisit if multi-tenant load needs configurable limits
const (
	maxConcurrentExports   = 2
	maxExportsPerWorkspace = 1
	maxExportsPerUser      = 1
)

var exportSlots = make(chan struct{}, maxConcurrentExports)

type exportSlotCounts struct {
	mu     sync.Mutex
	counts map[uuid.UUID]int
}

var (
	workspaceExportSlots = exportSlotCounts{counts: map[uuid.UUID]int{}}
	userExportSlots      = exportSlotCounts{counts: map[uuid.UUID]int{}}
)

func (slots *exportSlotCounts) acquire(id uuid.UUID, max int) bool {
	slots.mu.Lock()
	defer slots.mu.Unlock()
	if slots.counts[id] >= max {
		return false
	}
	slots.counts[id]++
	return true
}

// release drops the entry at zero so the map does not grow forever.
func (slots *exportSlotCounts) release(id uuid.UUID) {
	slots.mu.Lock()
	defer slots.mu.Unlock()
	if slots.counts[id] <= 1 {
		delete(slots.counts, id)
		return
	}
	slots.counts[id]--
}

// exportSlot is one export's claims on the global, per-workspace and per-user
// pools. releaseGlobal gives back only the global claim so the caller can free
// it once generation is done and before streaming to a possibly slow client;
// release frees everything and is safe to call after releaseGlobal.
type exportSlot struct {
	userId      uuid.UUID
	workspaceId uuid.UUID
	globalOnce  sync.Once
}

func (slot *exportSlot) releaseGlobal() {
	slot.globalOnce.Do(func() { <-exportSlots })
}

func (slot *exportSlot) release() {
	slot.releaseGlobal()
	workspaceExportSlots.release(slot.workspaceId)
	userExportSlots.release(slot.userId)
}

func acquireExportSlot(userId, workspaceId uuid.UUID) *exportSlot {
	if !userExportSlots.acquire(userId, maxExportsPerUser) {
		return nil
	}
	if !workspaceExportSlots.acquire(workspaceId, maxExportsPerWorkspace) {
		userExportSlots.release(userId)
		return nil
	}

	select {
	case exportSlots <- struct{}{}:
		return &exportSlot{userId: userId, workspaceId: workspaceId}
	default:
		workspaceExportSlots.release(workspaceId)
		userExportSlots.release(userId)
		return nil
	}
}

// Excel caps a sheet at 1,048,576 rows; refuse oversized xlsx exports up
// front instead of failing mid-stream — csv handles any size.
const maxExcelExportRows = 1000000

func refuseOversizedExcelExport(ctx *fiber.Ctx, reqBody exportTableReqBodyType, workspaceId uuid.UUID) error {
	formUid, err := utils.StringToUuid(reqBody.FormId)
	if err != nil || formUid == uuid.Nil {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "formId is required for this export"))
	}
	mongoDb, err := utils.GetMongoDB()
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	count, err := repository.GetFormResponsesCount(ctx.Context(), mongoDb, repository.GetFormResponsesCountParams{
		FormID:      formUid,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError)
	}
	if count > maxExcelExportRows {
		return fiber.NewError(fiber.StatusBadRequest, i18n.ToLocalString(ctx, "too many rows for xlsx (Excel caps sheets at 1,048,576 rows) — export as csv instead"))
	}
	return nil
}
