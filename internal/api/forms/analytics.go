package forms

import (
	"bizMate/internal/data/repository"
	"bizMate/internal/domain/model"
	"bizMate/internal/platform/authn"
	"bizMate/internal/platform/httpx"
	"bizMate/internal/platform/i18n"
	"bizMate/internal/platform/shared"
	formservice "bizMate/internal/services/forms"
	"errors"
	"math"
	"net/http"
	"sort"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func responseList(value interface{}) ([]interface{}, bool) {
	typed, ok := value.([]interface{})
	return typed, ok
}

// optionCounts seeds one counter per option so untouched choices still chart.
func optionCounts(rawOptions interface{}) map[string]int {
	counts := map[string]int{}
	options, ok := rawOptions.([]interface{})
	if !ok {
		return counts
	}
	for _, option := range options {
		switch typed := option.(type) {
		case string:
			counts[typed] = 0
		case map[string]interface{}:
			if value, ok := typed["value"].(string); ok {
				counts[value] = 0
			}
		}
	}
	return counts
}

func newFormAnalysis(form *repository.Form) []Analysis {
	fields := []Analysis{}
	form.FormBody.Walk(func(element model.FormElementType) bool {
		name, nameOK := element.Props["name"].(string)
		label, labelOK := element.Props["label"].(string)
		if nameOK && labelOK {
			field := Field{Name: name, Label: label}
			switch element.Name {
			case model.TogglerInput:
				field.Type = booleanField
				fields = append(fields, Analysis{Field: field, Counts: map[string]int{"True": 0, "False": 0}})
			case model.RadioInput, model.SingleSelectInput:
				field.Type = singleSelectField
				fields = append(fields, Analysis{Field: field, Counts: optionCounts(element.Props["options"])})
			case model.MultiSelectInput:
				field.Type = multiSelectField
				fields = append(fields, Analysis{Field: field, Counts: optionCounts(element.Props["options"])})
			case model.RatingInput:
				field.Type = singleSelectField
				max := 5
				if configured, ok := element.Props["max"].(float64); ok && configured >= 1 {
					max = int(configured)
				}
				counts := map[string]int{}
				for star := 1; star <= max; star++ {
					counts[strconv.Itoa(star)] = 0
				}
				fields = append(fields, Analysis{Field: field, Counts: counts})
			case model.NumberInput:
				field.Type = numberField
				fields = append(fields, Analysis{Field: field, Counts: map[string]int{}})
			case model.DateInput:
				field.Type = dateField
				fields = append(fields, Analysis{Field: field, Counts: map[string]int{}})
			case model.FileUploadInput:
				field.Type = fileField
				fields = append(fields, Analysis{Field: field, Counts: map[string]int{"Uploaded": 0, "Skipped": 0}})
			case model.Input, model.TextareaInput, model.PhoneNumberInput, model.RichTextInput:
				field.Type = textField
				fields = append(fields, Analysis{Field: field, Counts: map[string]int{"Answered": 0, "Skipped": 0}})
			}
		}
		return true
	})
	return fields
}

// analysisCounters collects overview numbers while responses stream once for per-question analysis.
type analysisCounters struct {
	responses int64
	answered  map[string]int
}

func newAnalysisCounters() *analysisCounters {
	return &analysisCounters{answered: map[string]int{}}
}

func responseFieldAnswered(value interface{}) bool {
	if list, ok := responseList(value); ok {
		return len(list) > 0
	}
	switch typed := value.(type) {
	case nil:
		return false
	case string:
		return typed != ""
	default:
		return true
	}
}

func (counters *analysisCounters) add(response repository.FormResponseView, fields []Analysis) {
	counters.responses++
	for _, field := range fields {
		if responseFieldAnswered(response.Response[field.Name]) {
			counters.answered[field.Name]++
		}
	}
}

// completionRate = responses/views, one decimal, capped at 100%; nil when no views, rendering N/A not 0%.
func completionRate(responses int64, views int64) *float64 {
	if views <= 0 {
		return nil
	}
	rate := math.Round(float64(responses)/float64(views)*1000) / 10
	if rate > 100 {
		rate = 100
	}
	return &rate
}

// summary turns counters into completion rate and per-question drop-off (reached but unanswered).
func (counters *analysisCounters) summary(views int64, sources, devices map[string]int, fields []Analysis) FormAnalysisSummary {
	summary := FormAnalysisSummary{
		Views:          views,
		Responses:      counters.responses,
		CompletionRate: completionRate(counters.responses, views),
		Sources:        sources,
		Devices:        devices,
		DropOff:        []FieldDropOff{},
	}

	previous := int(counters.responses)
	for _, field := range fields {
		answered := counters.answered[field.Name]
		dropped := previous - answered
		if dropped < 0 {
			dropped = 0
		}
		summary.DropOff = append(summary.DropOff, FieldDropOff{Name: field.Name, Label: field.Label, Answered: answered, Dropped: dropped})
		previous = answered
	}

	return summary
}

// addShownToAnalysis replays responses through form logic so branch analytics can compare shown vs answered per field.
func addShownToAnalysis(fields []Analysis, formBody model.FormBody, responses map[string]interface{}) {
	reachable := formservice.ReachableFieldNames(formBody, responses)
	hiddenParents := formservice.HiddenByAncestor(formBody, responses)
	elements := map[string]model.FormElementType{}
	formservice.CollectFormElements(formBody, elements)
	for i := range fields {
		if reachable != nil && !reachable[fields[i].Name] {
			continue
		}
		if hiddenParents[fields[i].Name] {
			continue
		}
		element, ok := elements[fields[i].Name]
		if !ok {
			continue
		}
		if formservice.ElementIsVisible(element, responses) {
			fields[i].Shown++
			if responseFieldAnswered(responses[fields[i].Name]) {
				fields[i].Answered++
			}
		}
	}
}

// addChoiceCount keeps Counts bounded: known options increment, anything else lands in one "Other" bucket.
func addChoiceCount(counts map[string]int, value string) {
	if _, known := counts[value]; known {
		counts[value]++
		return
	}
	counts["Other"]++
}

func addFormResponseToAnalysis(fields []Analysis, response repository.FormResponseView) {
	for i := range fields {
		value := response.Response[fields[i].Name]
		switch fields[i].Type {
		case booleanField:
			// an unanswered (hidden or skipped) toggler is not a "False"
			if typed, ok := value.(bool); ok {
				if typed {
					fields[i].Counts["True"]++
				} else {
					fields[i].Counts["False"]++
				}
			}
		case singleSelectField:
			switch typed := value.(type) {
			case string:
				addChoiceCount(fields[i].Counts, typed)
			case float64:
				// ratings submit a number but chart like a choice
				addChoiceCount(fields[i].Counts, strconv.FormatFloat(typed, 'f', -1, 64))
			}
		case multiSelectField:
			if selected, ok := responseList(value); ok {
				for _, item := range selected {
					if option, ok := item.(string); ok {
						addChoiceCount(fields[i].Counts, option)
					}
				}
			}
		case numberField:
			if number, ok := value.(float64); ok {
				fields[i].Counts[strconv.FormatFloat(number, 'f', -1, 64)]++
			}
		case dateField:
			if date, ok := value.(string); ok && date != "" {
				fields[i].Counts[date]++
			}
		case textField:
			if text, ok := value.(string); ok && text != "" {
				fields[i].Counts["Answered"]++
			} else {
				fields[i].Counts["Skipped"]++
			}
		case fileField:
			if file, ok := value.(string); ok && file != "" {
				fields[i].Counts["Uploaded"]++
			} else {
				fields[i].Counts["Skipped"]++
			}
		}
	}
}

func getFormResponseAnalysis(w http.ResponseWriter, r *http.Request) error {
	_formId := r.PathValue("formId")
	if _formId == "" {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid form id"))
	}

	userId, workspaceId := authn.UserAndWorkspaceIDsFromContext(r.Context())
	if workspaceId == uuid.Nil || userId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Unauthorized"))
	}

	formId, err := shared.StringToUuid(_formId)
	if err != nil || formId == uuid.Nil {
		return httpx.NewError(http.StatusBadRequest, i18n.ToLocalStringCtx(r.Context(), "Invalid form id"))
	}

	query := httpx.QueriesFromContext(r.Context())
	form, err := query.GetFormById(r.Context(), repository.GetFormByIdParams{
		ID:          formId,
		WorkspaceID: workspaceId,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return httpx.NewError(http.StatusNotFound, i18n.ToLocalStringCtx(r.Context(), "Unknown form"))
		}
		return httpx.NewError(http.StatusInternalServerError)
	}

	views, err := query.CountFormViews(r.Context(), repository.CountFormViewsParams{FormID: formId, WorkspaceID: workspaceId})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	sourceRows, err := query.CountFormViewsBySource(r.Context(), repository.CountFormViewsBySourceParams{FormID: formId, WorkspaceID: workspaceId})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	sources := map[string]int{}
	for _, row := range sourceRows {
		name := row.Source
		if name == "" {
			name = "direct"
		}
		sources[name] += int(row.Count)
	}
	deviceRows, err := query.CountFormViewsByDevice(r.Context(), repository.CountFormViewsByDeviceParams{FormID: formId, WorkspaceID: workspaceId})
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	devices := map[string]int{}
	for _, row := range deviceRows {
		name := row.Device
		if name == "" {
			name = "unknown"
		}
		devices[name] += int(row.Count)
	}

	// buckets depend on the viewer's timezone, so they never ride the cache
	responsesByDay, err := repository.GetFormResponsesByDay(
		r.Context(),
		query,
		repository.GetAllFormResponsesParams{FormID: formId, WorkspaceID: form.WorkspaceID},
		r.URL.Query().Get("timezone"),
	)
	if err != nil {
		return httpx.NewError(http.StatusInternalServerError)
	}
	responsesOverTime := make([]TimeBucket, 0, len(responsesByDay))
	for date, count := range responsesByDay {
		responsesOverTime = append(responsesOverTime, TimeBucket{Date: date, Count: count})
	}
	sort.Slice(responsesOverTime, func(i, j int) bool { return responsesOverTime[i].Date < responsesOverTime[j].Date })

	formAnalysisResponse, cached := getFormAnalyticsFromCache(formId)
	if !cached {
		formAnalysis := newFormAnalysis(&form)
		counters := newAnalysisCounters()
		err = repository.ForEachFormResponse(r.Context(), query, repository.GetAllFormResponsesParams{
			FormID:      formId,
			WorkspaceID: form.WorkspaceID,
		}, func(response repository.FormResponseView) error {
			addFormResponseToAnalysis(formAnalysis, response)
			addShownToAnalysis(formAnalysis, form.FormBody, response.Response)
			counters.add(response, formAnalysis)
			return nil
		})
		if err != nil {
			return httpx.NewError(http.StatusInternalServerError)
		}

		formAnalysisResponse = FormAnalysisResponse{
			Title:       form.Title,
			Description: form.Description,
			Analysis:    formAnalysis,
			Summary:     counters.summary(views, sources, devices, formAnalysis),
		}
		go addFormAnalyticsToCache(formId, formAnalysisResponse)
	}

	// views and time buckets are cheap and always fresh; the rest of the summary rides the cache
	formAnalysisResponse.Summary.Views = views
	formAnalysisResponse.Summary.Sources = sources
	formAnalysisResponse.Summary.Devices = devices
	formAnalysisResponse.Summary.CompletionRate = completionRate(formAnalysisResponse.Summary.Responses, views)
	formAnalysisResponse.Summary.ResponsesOverTime = responsesOverTime

	httpx.SendJSON(w, http.StatusOK, httpx.SendResponse(formAnalysisResponse, i18n.ToLocalStringCtx(r.Context(), "Form analysis fetched successfully")))
	return nil
}
