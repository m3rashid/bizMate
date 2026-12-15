package forms

import (
	"bizMate/i18n"
	"bizMate/repository"
	"bizMate/workflow"
	"fmt"
	"math"
	"regexp"
	"time"
)

// collectFormElements flattens the form body (including children) into a map
// keyed by each input element's props.name — the key responses are submitted under.
func collectFormElements(formBody repository.FormBody, elements map[string]repository.FormElementType) {
	for _, element := range formBody {
		if name, ok := element.Props["name"].(string); ok && name != "" {
			elements[name] = element
		}
		if len(element.Children) > 0 {
			collectFormElements(element.Children, elements)
		}
	}
}

func isEmptyResponse(value interface{}) bool {
	switch typedValue := value.(type) {
	case nil:
		return true
	case string:
		return typedValue == ""
	case []interface{}:
		return len(typedValue) == 0
	default:
		return false
	}
}

func elementIsVisible(element repository.FormElementType, responses map[string]interface{}) bool {
	logic := repository.ParseFormLogic(element)
	if logic.Show == nil {
		return true
	}
	return workflow.EvaluateConditions(*logic.Show, responses)
}

func elementIsRequired(element repository.FormElementType, responses map[string]interface{}) bool {
	if !elementIsVisible(element, responses) {
		return false
	}
	if required, ok := element.Props["required"].(bool); ok && required {
		return true
	}
	logic := repository.ParseFormLogic(element)
	if logic.Require == nil {
		return false
	}
	return workflow.EvaluateConditions(*logic.Require, responses)
}

func elementAllowsOther(element repository.FormElementType) bool {
	allowOther, ok := element.Props["allowOther"].(bool)
	return ok && allowOther
}

// optionValues normalizes an options prop: entries are either plain strings
// or {name, value, label} objects — the submitted value is the string/value either way.
func optionValues(rawOptions interface{}) map[string]bool {
	options := map[string]bool{}
	optionList, ok := rawOptions.([]interface{})
	if !ok {
		return options
	}
	for _, option := range optionList {
		if optionString, isString := option.(string); isString {
			options[optionString] = true
		} else if optionMap, isMap := option.(map[string]interface{}); isMap {
			if optionValue, isString := optionMap["value"].(string); isString {
				options[optionValue] = true
			}
		}
	}
	return options
}

// per-value caps: a response field is at most 100k chars — generous for
// essays, yet one anonymous field cannot carry megabytes into storage
const (
	maxResponseValueLength = 100000
	maxResponseListLength  = 1000
)

func numberProp(value interface{}) (float64, bool) {
	number, ok := value.(float64)
	return number, ok
}

// validateScalarValue accepts the scalar shapes a response value may take and
// caps string sizes. Empty string means valid, matching the file's style.
func validateScalarValue(lang, name string, value interface{}) string {
	switch typedValue := value.(type) {
	case string:
		if len(typedValue) > maxResponseValueLength {
			return i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" exceeds the maximum length of {{.Max}} characters", map[string]interface{}{"Name": name, "Max": maxResponseValueLength})
		}
	case float64, bool, nil:
	default:
		return i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" has an unsupported value type", map[string]interface{}{"Name": name})
	}
	return ""
}

// validateWidgetValue checks widgets outside the backend element model
// (dateInput, selectListInput): scalars or flat lists of scalars, capped —
// arbitrary nested JSON would let anonymous submitters store junk in Mongo.
func validateWidgetValue(lang, name string, value interface{}) string {
	if list, isList := value.([]interface{}); isList {
		if len(list) > maxResponseListLength {
			return i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" exceeds the maximum of {{.Max}} list items", map[string]interface{}{"Name": name, "Max": maxResponseListLength})
		}
		for _, item := range list {
			if err := validateScalarValue(lang, name, item); err != "" {
				return err
			}
		}
		return ""
	}
	return validateScalarValue(lang, name, value)
}

// validateTextConstraints enforces the designer's length and pattern rules.
func validateTextConstraints(lang, name string, element repository.FormElementType, text string) []string {
	errorArr := []string{}
	length := float64(len([]rune(text)))
	if minLength, ok := numberProp(element.Props["minLength"]); ok && length < minLength {
		errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" must be at least {{.Min}} characters", map[string]interface{}{"Name": name, "Min": minLength}))
	}
	if maxLength, ok := numberProp(element.Props["maxLength"]); ok && length > maxLength {
		errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" must be at most {{.Max}} characters", map[string]interface{}{"Name": name, "Max": maxLength}))
	}
	if pattern, ok := element.Props["pattern"].(string); ok && pattern != "" {
		// Go's regexp is RE2: a hostile pattern cannot backtrack forever
		if compiled, err := regexp.Compile(pattern); err == nil && !compiled.MatchString(text) {
			errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" does not match the expected format", map[string]interface{}{"Name": name}))
		}
	}
	return errorArr
}

// submittedDayBefore reports whether date's calendar day is before bound's,
// compared in date's own zone: the offset the respondent actually submitted.
func submittedDayBefore(date, bound time.Time) bool {
	zone := date.Location()
	return time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, zone).Before(
		time.Date(bound.Year(), bound.Month(), bound.Day(), 0, 0, 0, 0, zone))
}

// submittedDayAfter is submittedDayBefore in the other direction.
func submittedDayAfter(date, bound time.Time) bool {
	zone := date.Location()
	return time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, zone).After(
		time.Date(bound.Year(), bound.Month(), bound.Day(), 0, 0, 0, 0, zone))
}

func parseFormDate(value string) (time.Time, error) {
	for _, layout := range []string{time.RFC3339, "2006-01-02", "2006-01-02T15:04"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid date %q", value)
}

type logicPage struct {
	elements  []repository.FormElementType
	pageBreak *repository.FormElementType
}

// visibleElementCount matches the browser's page grouping, which drops
// elements hidden by their conditions before deciding a page is empty.
func visibleElementCount(elements []repository.FormElementType, responses map[string]interface{}) int {
	count := 0
	var walk func(items []repository.FormElementType)
	walk = func(items []repository.FormElementType) {
		for _, element := range items {
			if elementIsVisible(element, responses) {
				count++
			}
			walk(element.Children)
		}
	}
	walk(elements)
	return count
}

// nextPageIndex mirrors the browser: the first matching jump on the page
// break wins, may move forward or backward, and returns -1 to end the form.
// Pages hidden by their own condition are skipped.
func nextPageIndex(pages []logicPage, current int, responses map[string]interface{}) int {
	target := current + 1
	jumped := false
	if pageBreak := pages[current].pageBreak; pageBreak != nil {
		for _, jump := range repository.ParseFormLogic(*pageBreak).Jumps {
			if !workflow.EvaluateConditions(jump.Condition, responses) {
				continue
			}
			if jump.EndForm() {
				return -1
			}
			target = jump.TargetPage() - 1
			jumped = true
			break
		}
	}
	if jumped && target == current {
		target = current + 1
	}
	if target < 0 {
		target = 0
	}
	if target > len(pages)-1 {
		target = len(pages) - 1
	}
	// mirror the browser's page selection: skip empty or hidden pages,
	// preferring the first one at or after the target
	for index := target; index < len(pages); index++ {
		if pageIsDisplayable(pages[index], responses) {
			return index
		}
	}
	for index := target - 1; index >= 0; index-- {
		if pageIsDisplayable(pages[index], responses) {
			return index
		}
	}
	return current
}

func formPages(formBody repository.FormBody) []logicPage {
	pages := []logicPage{{}}
	for index := range formBody {
		element := formBody[index]
		if element.Name == repository.PageBreak {
			pages[len(pages)-1].pageBreak = &formBody[index]
			pages = append(pages, logicPage{})
			continue
		}
		pages[len(pages)-1].elements = append(pages[len(pages)-1].elements, element)
	}
	return pages
}

// pageIsDisplayable: a page shows when its own page break is not hidden and
// at least one of its elements is visible.
func pageIsDisplayable(page logicPage, responses map[string]interface{}) bool {
	if page.pageBreak != nil {
		logic := repository.ParseFormLogic(*page.pageBreak)
		if logic.Show != nil && !workflow.EvaluateConditions(*logic.Show, responses) {
			return false
		}
	}
	return visibleElementCount(page.elements, responses) > 0
}

func firstPageIndex(pages []logicPage, responses map[string]interface{}) int {
	for index := 0; index < len(pages); index++ {
		if pageIsDisplayable(pages[index], responses) {
			return index
		}
	}
	return 0
}

// reachableFieldNames follows the page flow, including jumps and early ends,
// from the submitted answers and returns the fields on the pages that were
// visited. It returns nil for a form without page breaks, where everything is asked.
// shortcut: a backward jump revisits a page with the same final answers, so the
// walk stops there; answers from a later pass are pruned. Upgrade if respondents
// need to change answers between passes.
func reachableFieldNames(formBody repository.FormBody, responses map[string]interface{}) map[string]bool {
	pages := formPages(formBody)
	if len(pages) == 1 {
		return nil
	}

	reachable := map[string]bool{}
	var collect func(elements []repository.FormElementType)
	collect = func(elements []repository.FormElementType) {
		for _, element := range elements {
			if name, ok := element.Props["name"].(string); ok && name != "" {
				reachable[name] = true
			}
			collect(element.Children)
		}
	}

	visited := map[int]bool{}
	for page := firstPageIndex(pages, responses); page >= 0 && !visited[page]; page = nextPageIndex(pages, page, responses) {
		visited[page] = true
		collect(pages[page].elements)
	}
	return reachable
}

// pruneUnreachableResponses drops answers to pages the branch skipped, so
// values that never passed validation are not stored.
func pruneUnreachableResponses(formBody repository.FormBody, responses map[string]interface{}) {
	reachable := reachableFieldNames(formBody, responses)
	if reachable == nil {
		return
	}
	for name := range responses {
		if !reachable[name] {
			delete(responses, name)
		}
	}
}

// hiddenByAncestor marks elements inside a hidden parent: hiding a section
// hides everything it contains.
func hiddenByAncestor(formBody repository.FormBody, responses map[string]interface{}) map[string]bool {
	hidden := map[string]bool{}
	var walk func(items []repository.FormElementType, ancestorHidden bool)
	walk = func(items []repository.FormElementType, ancestorHidden bool) {
		for _, element := range items {
			if ancestorHidden {
				if name, ok := element.Props["name"].(string); ok && name != "" {
					hidden[name] = true
				}
			}
			walk(element.Children, ancestorHidden || !elementIsVisible(element, responses))
		}
	}
	walk(formBody, false)
	return hidden
}

// validateFormResponses checks a submission against the form definition:
// unknown fields are rejected, required fields must be present and non-empty,
// and values must match their element type (booleans for togglers, a valid
// option for single-select and radio, strings for the text inputs).
func validateFormResponses(lang string, formBody repository.FormBody, responses map[string]interface{}) []string {
	elements := map[string]repository.FormElementType{}
	collectFormElements(formBody, elements)

	validationErrors := []string{}
	// fields on a page the branch skipped are never asked
	reachable := reachableFieldNames(formBody, responses)

	for name, value := range responses {
		element, known := elements[name]
		if !known {
			validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "unknown field: {{.Name}}", map[string]interface{}{"Name": name}))
			continue
		}
		if reachable != nil && !reachable[name] {
			continue
		}
		// hidden fields are not asked for, but an answer given before the field
		// hid is kept: validate it like any other answer, and never require it
		if !elementIsVisible(element, responses) && isEmptyResponse(value) {
			continue
		}

		switch element.Name {
		case repository.TogglerInput:
			if _, isBool := value.(bool); !isBool {
				validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" must be a boolean", map[string]interface{}{"Name": name}))
			}
		case repository.SingleSelectInput, repository.RadioInput:
			option, isString := value.(string)
			if !isString || option == "" {
				validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" must be a non-empty string", map[string]interface{}{"Name": name}))
				continue
			}
			if !optionValues(element.Props["options"])[option] && !elementAllowsOther(element) {
				validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\": \"{{.Option}}\" is not one of its options", map[string]interface{}{"Name": name, "Option": option}))
			}
		case repository.MultiSelectInput:
			selected, isList := value.([]interface{})
			if !isList {
				validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" must be a list", map[string]interface{}{"Name": name}))
				continue
			}
			if len(selected) > maxResponseListLength {
				validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" exceeds the maximum of {{.Max}} list items", map[string]interface{}{"Name": name, "Max": maxResponseListLength}))
				continue
			}
			options := optionValues(element.Props["options"])
			for _, item := range selected {
				option, isString := item.(string)
				if !isString || (!options[option] && !elementAllowsOther(element)) {
					validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\": \"{{.Option}}\" is not one of its options", map[string]interface{}{"Name": name, "Option": item}))
					break
				}
			}
			if minSelections, ok := numberProp(element.Props["minSelections"]); ok && float64(len(selected)) < minSelections {
				validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" needs at least {{.Min}} selections", map[string]interface{}{"Name": name, "Min": minSelections}))
			}
			if maxSelections, ok := numberProp(element.Props["maxSelections"]); ok && float64(len(selected)) > maxSelections {
				validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" allows at most {{.Max}} selections", map[string]interface{}{"Name": name, "Max": maxSelections}))
			}
		case repository.NumberInput:
			if text, ok := value.(string); ok && text == "" {
				continue
			}
			number, isNumber := value.(float64)
			if !isNumber {
				validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" must be a number", map[string]interface{}{"Name": name}))
				continue
			}
			if min, ok := numberProp(element.Props["min"]); ok && number < min {
				validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" must be at least {{.Min}}", map[string]interface{}{"Name": name, "Min": min}))
			}
			if max, ok := numberProp(element.Props["max"]); ok && number > max {
				validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" must be at most {{.Max}}", map[string]interface{}{"Name": name, "Max": max}))
			}
		case repository.RatingInput:
			if text, ok := value.(string); ok && text == "" {
				continue
			}
			number, isNumber := value.(float64)
			max := 5.0
			if configured, ok := numberProp(element.Props["max"]); ok && configured >= 1 {
				max = configured
			}
			if !isNumber || number != math.Trunc(number) || number < 1 || number > max {
				validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" must be a rating from 1 to {{.Max}}", map[string]interface{}{"Name": name, "Max": max}))
			}
		case repository.FileUploadInput:
			fileId, isString := value.(string)
			if !isString {
				validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" must be a string", map[string]interface{}{"Name": name}))
			} else if len(fileId) > maxResponseValueLength {
				validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" exceeds the maximum length of {{.Max}} characters", map[string]interface{}{"Name": name, "Max": maxResponseValueLength}))
			}
		case repository.HiddenInput:
			if _, isString := value.(string); !isString {
				validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" must be a string", map[string]interface{}{"Name": name}))
			}
		case repository.Input, repository.TextareaInput, repository.PhoneNumberInput, repository.RichTextInput:
			text, isString := value.(string)
			if !isString {
				validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" must be a string", map[string]interface{}{"Name": name}))
				continue
			}
			if err := validateScalarValue(lang, name, value); err != "" {
				validationErrors = append(validationErrors, err)
			}
			if element.Name == repository.Input || element.Name == repository.TextareaInput {
				validationErrors = append(validationErrors, validateTextConstraints(lang, name, element, text)...)
			}
		case repository.DateInput:
			dateText, isString := value.(string)
			if !isString {
				validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" must be a string", map[string]interface{}{"Name": name}))
				continue
			}
			if dateText == "" {
				break
			}
			date, err := parseFormDate(dateText)
			if err != nil {
				validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" must be a valid date", map[string]interface{}{"Name": name}))
				continue
			}
			if minText, ok := element.Props["minDate"].(string); ok && minText != "" {
				if min, err := parseFormDate(minText); err == nil {
					// compare calendar days in the respondent's own zone: a
					// UTC-midnight bound rejects a valid local pick east or west of UTC
					if len(minText) == 10 && submittedDayBefore(date, min) {
						validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" must be on or after {{.Min}}", map[string]interface{}{"Name": name, "Min": minText}))
					} else if len(minText) != 10 && date.Before(min) {
						validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" must be on or after {{.Min}}", map[string]interface{}{"Name": name, "Min": minText}))
					}
				}
			}
			if maxText, ok := element.Props["maxDate"].(string); ok && maxText != "" {
				if max, err := parseFormDate(maxText); err == nil {
					// a date-only bound means the whole day, and the picker submits a timestamp
					if len(maxText) == 10 {
						if submittedDayAfter(date, max) {
							validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" must be on or before {{.Max}}", map[string]interface{}{"Name": name, "Max": maxText}))
						}
					} else if date.After(max) {
						validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" must be on or before {{.Max}}", map[string]interface{}{"Name": name, "Max": maxText}))
					}
				}
			}
		default:
			// widgets outside the backend element model (dateInput, selectListInput):
			// accept scalars and flat scalar lists so their submissions still work,
			// but nothing nested or oversized
			if err := validateWidgetValue(lang, name, value); err != "" {
				validationErrors = append(validationErrors, err)
			}
		}
	}

	hiddenParents := hiddenByAncestor(formBody, responses)
	for name, element := range elements {
		if reachable != nil && !reachable[name] {
			continue
		}
		if hiddenParents[name] {
			continue
		}
		// any element can be marked required by the designer, including widgets
		// outside the backend element model; a condition can make it required
		// only when another answer matches, and hidden fields are never required
		if elementIsRequired(element, responses) {
			if value, responded := responses[name]; !responded || isEmptyResponse(value) {
				validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "missing required field: {{.Name}}", map[string]interface{}{"Name": name}))
			}
		}
	}

	return validationErrors
}
