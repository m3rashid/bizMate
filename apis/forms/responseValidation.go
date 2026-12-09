package forms

import (
	"bizMate/i18n"
	"bizMate/repository"
	"math"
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

// validateFormResponses checks a submission against the form definition:
// unknown fields are rejected, required fields must be present and non-empty,
// and values must match their element type (booleans for togglers, a valid
// option for single-select and radio, strings for the text inputs).
func validateFormResponses(lang string, formBody repository.FormBody, responses map[string]interface{}) []string {
	elements := map[string]repository.FormElementType{}
	collectFormElements(formBody, elements)

	validationErrors := []string{}

	for name, value := range responses {
		element, known := elements[name]
		if !known {
			validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "unknown field: {{.Name}}", map[string]interface{}{"Name": name}))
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
			if !optionValues(element.Props["options"])[option] {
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
				if !isString || !options[option] {
					validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\": \"{{.Option}}\" is not one of its options", map[string]interface{}{"Name": name, "Option": item}))
					break
				}
			}
		case repository.NumberInput:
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
			if _, isString := value.(string); !isString {
				validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "field \"{{.Name}}\" must be a string", map[string]interface{}{"Name": name}))
				continue
			}
			if err := validateScalarValue(lang, name, value); err != "" {
				validationErrors = append(validationErrors, err)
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
		// any element can be marked required by the designer, including widgets
		// outside the backend element model
		if required, isRequired := element.Props["required"].(bool); isRequired && required {
			if value, responded := responses[name]; !responded || isEmptyResponse(value) {
				validationErrors = append(validationErrors, i18n.ToLocalStringInLang(lang, "missing required field: {{.Name}}", map[string]interface{}{"Name": name}))
			}
		}
	}

	return validationErrors
}
