package forms

import (
	"bizMate/repository"
	"math"
	"strconv"

	"go.mongodb.org/mongo-driver/bson/primitive"
)

func responseList(value interface{}) ([]interface{}, bool) {
	switch typed := value.(type) {
	case []interface{}:
		return typed, true
	case primitive.A:
		return []interface{}(typed), true
	}
	return nil, false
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
	var walk func(repository.FormBody)
	walk = func(elements repository.FormBody) {
		for _, element := range elements {
			name, nameOK := element.Props["name"].(string)
			label, labelOK := element.Props["label"].(string)
			if nameOK && labelOK {
				field := Field{Name: name, Label: label}
				switch element.Name {
				case repository.TogglerInput:
					field.Type = booleanField
					fields = append(fields, Analysis{Field: field, Counts: map[string]int{"True": 0, "False": 0}})
				case repository.RadioInput, repository.SingleSelectInput:
					field.Type = singleSelectField
					fields = append(fields, Analysis{Field: field, Counts: optionCounts(element.Props["options"])})
				case repository.MultiSelectInput:
					field.Type = multiSelectField
					fields = append(fields, Analysis{Field: field, Counts: optionCounts(element.Props["options"])})
				case repository.RatingInput:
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
				case repository.NumberInput:
					field.Type = numberField
					fields = append(fields, Analysis{Field: field, Counts: map[string]int{}})
				case repository.DateInput:
					field.Type = dateField
					fields = append(fields, Analysis{Field: field, Counts: map[string]int{}})
				case repository.FileUploadInput:
					field.Type = fileField
					fields = append(fields, Analysis{Field: field, Counts: map[string]int{"Uploaded": 0, "Skipped": 0}})
				case repository.Input, repository.TextareaInput, repository.PhoneNumberInput, repository.RichTextInput:
					field.Type = textField
					fields = append(fields, Analysis{Field: field, Counts: map[string]int{"Answered": 0, "Skipped": 0}})
				}
			}
			walk(element.Children)
		}
	}
	walk(form.FormBody)
	return fields
}

// analysisCounters collects the overview numbers while the responses are
// streamed once for the per-question analysis.
type analysisCounters struct {
	responses int64
	answered  map[string]int
}

func newAnalysisCounters() *analysisCounters {
	return &analysisCounters{answered: map[string]int{}}
}

func responseFieldAnswered(value interface{}) bool {
	// Mongo decodes stored arrays into primitive.A, not []interface{}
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

// completionRate is responses over views, rounded to one decimal and capped at
// 100%: responses recorded before view tracking (or several per view) can
// outnumber views. Without any view there is no rate to report: nil renders as
// N/A instead of a misleading 0%.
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

// summary turns the counters into completion rate and per-question drop-off
// (people who reached a question but did not answer).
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

// addShownToAnalysis replays each response through the form logic so branch
// analytics can compare how often a field was shown with how often it was
// answered.
func addShownToAnalysis(fields []Analysis, formBody repository.FormBody, responses map[string]interface{}) {
	reachable := reachableFieldNames(formBody, responses)
	hiddenParents := hiddenByAncestor(formBody, responses)
	elements := map[string]repository.FormElementType{}
	collectFormElements(formBody, elements)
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
		if elementIsVisible(element, responses) {
			fields[i].Shown++
			if responseFieldAnswered(responses[fields[i].Name]) {
				fields[i].Answered++
			}
		}
	}
}

// addChoiceCount keeps Counts bounded: a known option increments, anything
// else (an "Other" free-text answer) lands in one bucket instead of growing
// the cached analysis map without limit.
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
			// Mongo decodes arrays into primitive.A, not []interface{}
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
