package export

import (
	"errors"
	"net/http"
	"sync"

	"bizMate/apis/permissions"
	"bizMate/contracts"
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/utils"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const (
	excelFormat = contracts.ExportFormatExcel
	csvFormat   = contracts.ExportFormatCsv
)

// exportMetadataFields are the non-question columns a form-response export carries
var exportMetadataFields = []string{"id", "form_id", "created_at", "device_ip"}

func exportTable(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	reqBody := contracts.ExportTableReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	table, ok := exportableTables[reqBody.TableName]
	if !ok {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "table data not exportable"))
	}

	// the object type depends on the requested table, so the permission check
	// runs in the handler instead of a route middleware
	if !permissions.HasPermissionRequest(r, table.objectType, repository.PermissionLevelExport) {
		return utils.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Unauthorized"))
	}

	if reqBody.Format != csvFormat && reqBody.Format != excelFormat {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "unsupported format"))
	}

	// every export holds a generated file in memory (xlsx buffers the whole
	// workbook); cap concurrent exports globally, per user and per workspace so
	// parallel requests cannot stack RAM and one user or workspace cannot hold
	// every slot. The global slot is given back once generation is done, before
	// the response is streamed, so a slow download cannot hold the instance pool.
	slot := acquireExportSlot(userId, workspaceId)
	if slot == nil {
		return utils.NewError(http.StatusTooManyRequests, i18n.ToLocalStringCtx(r.Context(), "Too many exports are already running — try again shortly"))
	}
	defer slot.release()

	if table.stream != nil && reqBody.Format == excelFormat {
		if err := refuseOversizedExcelExport(r, reqBody, workspaceId); err != nil {
			return err
		}
	}

	if table.stream != nil {
		if reqBody.Format == csvFormat {
			return handleCsvExportRows(reqBody, func(writeRow func(map[string]interface{}) error) error {
				return table.stream(r, reqBody, workspaceId, writeRow)
			}, w, r, slot.releaseGlobal)
		}
		return handleExcelExportRows(reqBody, func(writeRow func(map[string]interface{}) error) error {
			return table.stream(r, reqBody, workspaceId, writeRow)
		}, w, r, slot.releaseGlobal)
	}

	rows, err := table.fetch(r, reqBody, workspaceId)
	if err != nil {
		return err
	}

	// reqBody.Fields are whitelisted inside fetch — they decide the column order here
	if reqBody.Format == csvFormat {
		return handleCsvExport(reqBody, rows, w, r, slot.releaseGlobal)
	} else if reqBody.Format == excelFormat {
		return handleExcelExport(reqBody, rows, w, r, slot.releaseGlobal)
	}
	return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "unsupported format"))
}

func getExportTableFields(w http.ResponseWriter, r *http.Request) error {
	userId, workspaceId := utils.UserAndWorkspaceIDsFromContext(r.Context())
	if userId == uuid.Nil || workspaceId == uuid.Nil {
		return utils.NewError(http.StatusUnauthorized)
	}

	reqBody := contracts.ExportTableFieldsReqBody{}
	if err := utils.ParseBodyAndValidateHTTP(r, &reqBody); err != nil {
		return utils.NewError(http.StatusBadRequest, err.Error())
	}

	table, ok := exportableTables[reqBody.TableName]
	if !ok {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "table data not exportable"))
	}

	if !permissions.HasPermissionRequest(r, table.objectType, repository.PermissionLevelExport) {
		return utils.NewError(http.StatusUnauthorized, i18n.ToLocalStringCtx(r.Context(), "Unauthorized"))
	}

	fields, err := table.fields(r, reqBody, workspaceId)
	if err != nil {
		return err
	}

	utils.SendJSON(w, http.StatusOK,
		utils.SendResponse(contracts.ExportTableFields{Fields: fields, FileNameWithoutExt: getFileName(reqBody.TableName, r)}, i18n.ToLocalStringCtx(r.Context(), "Export tables")),
	)
	return nil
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
	r *http.Request,
	reqBody contracts.ExportTableReqBody,
	workspaceId uuid.UUID,
	writeRow func(map[string]interface{}) error,
) error {
	formUid, err := utils.StringToUuid(reqBody.FormId)
	if err != nil || formUid == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "formId is required for this export"))
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	form, err := queries.GetFormById(r.Context(), repository.GetFormByIdParams{ID: formUid, WorkspaceID: workspaceId})
	if err != nil {
		return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "form not found"))
	}

	allowedFields := map[string]bool{}
	for _, name := range exportMetadataFields {
		allowedFields[name] = true
	}
	for _, name := range formInputElementNames(form.FormBody) {
		allowedFields[name] = true
	}
	if err := validateFields(r, reqBody.Fields, allowedFields); err != nil {
		return err
	}

	writeResponseRow := func(response repository.FormResponseView) error {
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
		responseId, err := repository.ResolveFormResponseID(r.Context(), queries, form.ID, form.WorkspaceID, reqBody.ResponseId)
		if err != nil {
			return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid response id"))
		}
		response, err := repository.GetFormResponseById(r.Context(), queries, repository.FormResponseRefParams{
			ResponseID:  responseId,
			FormID:      form.ID,
			WorkspaceID: form.WorkspaceID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return utils.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown response"))
			}
			return utils.NewError(http.StatusInternalServerError)
		}
		return writeResponseRow(response)
	}

	return repository.ForEachFormResponse(r.Context(), queries, repository.GetAllFormResponsesParams{
		FormID:      form.ID,
		WorkspaceID: form.WorkspaceID,
	}, writeResponseRow)
}

func fetchUserRows(r *http.Request, reqBody contracts.ExportTableReqBody, workspaceId uuid.UUID) ([]map[string]interface{}, error) {
	allowed := map[string]bool{}
	for key := range repository.UserJsonModel.Fields {
		allowed[key] = true
	}
	if err := validateFields(r, reqBody.Fields, allowed); err != nil {
		return nil, err
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return nil, utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	// one page, big enough for any real workspace — shortcut: paginate if a
	// workspace ever grows past this
	users, err := queries.PaginateUsersInWorkspace(r.Context(), repository.PaginateUsersInWorkspaceParams{
		WorkspaceID: workspaceId, Limit: 100000, Offset: 0,
	})
	if err != nil {
		return nil, utils.NewError(http.StatusInternalServerError)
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

func fetchFormRows(r *http.Request, reqBody contracts.ExportTableReqBody, workspaceId uuid.UUID) ([]map[string]interface{}, error) {
	allowed := map[string]bool{}
	for key := range repository.FormJsonModel.Fields {
		allowed[key] = true
	}
	if err := validateFields(r, reqBody.Fields, allowed); err != nil {
		return nil, err
	}

	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return nil, utils.NewError(http.StatusInternalServerError)
	}
	queries := repository.New(pgConn)

	forms, err := queries.PaginateForms(r.Context(), repository.PaginateFormsParams{
		WorkspaceID: workspaceId, Limit: 100000, Offset: 0,
	})
	if err != nil {
		return nil, utils.NewError(http.StatusInternalServerError)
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
func validateFields(r *http.Request, requested []string, allowed map[string]bool) error {
	for _, field := range requested {
		if !allowed[field] {
			return utils.NewError(
				http.StatusBadRequest,
				i18n.ToLocalStringCtxWithParams(r.Context(), "field is not exportable: {{.Field}}", map[string]interface{}{"Field": field}),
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

func refuseOversizedExcelExport(r *http.Request, reqBody contracts.ExportTableReqBody, workspaceId uuid.UUID) error {
	formUid, err := utils.StringToUuid(reqBody.FormId)
	if err != nil || formUid == uuid.Nil {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "formId is required for this export"))
	}
	pgConn, err := utils.GetPostgresDB()
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	count, err := repository.GetFormResponsesCount(r.Context(), repository.New(pgConn), repository.GetFormResponsesCountParams{
		FormID:      formUid,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		return utils.NewError(http.StatusInternalServerError)
	}
	if count > maxExcelExportRows {
		return utils.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "too many rows for xlsx (Excel caps sheets at 1,048,576 rows) — export as csv instead"))
	}
	return nil
}
