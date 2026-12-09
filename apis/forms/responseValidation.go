package forms

import (
	"bizMate/i18n"
	"bizMate/repository"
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

// matchesExpected compares one answer with the value a condition expects.
// Lists match when they contain the expected value; an empty expectation only
// asks that the field was answered.
func matchesExpected(value interface{}, expected string) bool {
	switch typed := value.(type) {
	case []interface{}:
		if expected == "" {
			return len(typed) > 0
		}
		for _, item := range typed {
			if fmt.Sprint(item) == expected {
				return true
			}
		}
		return false
	default:
		return expected == "" || fmt.Sprint(typed) == expected
	}
}

func elementIsVisible(element repository.FormElementType, responses map[string]interface{}) bool {
	field, _ := element.Props["showIfField"].(string)
	if field == "" {
		return true
	}
	value, answered := responses[field]
	if !answered || isEmptyResponse(value) {
		return false
	}
	expected, _ := element.Props["showIfValue"].(string)
	return matchesExpected(value, expected)
}

func elementIsRequired(element repository.FormElementType, responses map[string]interface{}) bool {
	if !elementIsVisible(element, responses) {
		return false
	}
	if required, ok := element.Props["required"].(bool); ok && required {
		return true
	}
	field, _ := element.Props["requiredIfField"].(string)
	if field == "" {
		return false
	}
	value, answered := responses[field]
	if !answered || isEmptyResponse(value) {
		return false
	}
	expected, _ := element.Props["requiredIfValue"].(string)
	return matchesExpected(value, expected)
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

// reachableFieldNames follows the page flow, including jumps, from the
// submitted answers and returns the fields on the pages that were visited.
// It returns nil for a form without page breaks, where everything is asked.
func reachableFieldNames(formBody repository.FormBody, responses map[string]interface{}) map[string]bool {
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
	for page := 0; page >= 0 && page < len(pages) && !visited[page]; {
		visited[page] = true
		collect(pages[page].elements)

		target := page + 1
		if pageBreak := pages[page].pageBreak; pageBreak != nil {
			if field, ok := pageBreak.Props["jumpIfField"].(string); ok && field != "" {
				expected, _ := pageBreak.Props["jumpIfValue"].(string)
				if value, answered := responses[field]; answered && !isEmptyResponse(value) && matchesExpected(value, expected) {
					if jump, ok := numberProp(pageBreak.Props["jumpToPage"]); ok && int(jump) > page+1 {
						target = int(jump) - 1
					}
				}
			}
		}

		// mirror the browser's page selection: clamp to a real page and skip
		// pages without visible elements, so an outdated jump cannot hide the
		// last page from validation
		clamped := target
		if clamped < page+1 {
			clamped = page + 1
		}
		if clamped > len(pages)-1 {
			clamped = len(pages) - 1
		}
		next := page
		for index := clamped; index < len(pages); index++ {
			if visibleElementCount(pages[index].elements, responses) > 0 {
				next = index
				break
			}
		}
		if next == page {
			for index := clamped - 1; index > page; index-- {
				if visibleElementCount(pages[index].elements, responses) > 0 {
					next = index
					break
				}
			}
		}
		page = next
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
		// hidden fields are not asked for: a stale answer must not fail the form
		if !elementIsVisible(element, responses) {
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
				if min, err := parseFormDate(minText); err == nil && date.Before(min) {
					validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" must be on or after {{.Min}}", map[string]interface{}{"Name": name, "Min": minText}))
				}
			}
			if maxText, ok := element.Props["maxDate"].(string); ok && maxText != "" {
				if max, err := parseFormDate(maxText); err == nil {
					// a date-only bound means the whole day, and the picker submits a timestamp
					if len(maxText) == 10 {
						max = max.Add(24*time.Hour - time.Nanosecond)
					}
					if date.After(max) {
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

	for name, element := range elements {
		if reachable != nil && !reachable[name] {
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
