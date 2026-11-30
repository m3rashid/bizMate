package forms

import (
	"bizMate/repository"
	"fmt"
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

// validateScalarValue accepts the scalar shapes a response value may take and
// caps string sizes. Empty string means valid, matching the file's style.
func validateScalarValue(name string, value interface{}) string {
	switch typedValue := value.(type) {
	case string:
		if len(typedValue) > maxResponseValueLength {
			return fmt.Sprintf("field %q exceeds the maximum length of %d characters", name, maxResponseValueLength)
		}
	case float64, bool, nil:
	default:
		return fmt.Sprintf("field %q has an unsupported value type", name)
	}
	return ""
}

// validateWidgetValue checks widgets outside the backend element model
// (dateInput, selectListInput): scalars or flat lists of scalars, capped —
// arbitrary nested JSON would let anonymous submitters store junk in Mongo.
func validateWidgetValue(name string, value interface{}) string {
	if list, isList := value.([]interface{}); isList {
		if len(list) > maxResponseListLength {
			return fmt.Sprintf("field %q exceeds the maximum of %d list items", name, maxResponseListLength)
		}
		for _, item := range list {
			if err := validateScalarValue(name, item); err != "" {
				return err
			}
		}
		return ""
	}
	return validateScalarValue(name, value)
}

// validateFormResponses checks a submission against the form definition:
// unknown fields are rejected, required fields must be present and non-empty,
// and values must match their element type (booleans for togglers, a valid
// option for single-select and radio, strings for the text inputs).
func validateFormResponses(formBody repository.FormBody, responses map[string]interface{}) []string {
	elements := map[string]repository.FormElementType{}
	collectFormElements(formBody, elements)

	validationErrors := []string{}

	for name, value := range responses {
		element, known := elements[name]
		if !known {
			validationErrors = append(validationErrors, "unknown field: "+name)
			continue
		}

		switch element.Name {
		case repository.TogglerInput:
			if _, isBool := value.(bool); !isBool {
				validationErrors = append(validationErrors, "field \""+name+"\" must be a boolean")
			}
		case repository.SingleSelectInput, repository.RadioInput:
			option, isString := value.(string)
			if !isString || option == "" {
				validationErrors = append(validationErrors, "field \""+name+"\" must be a non-empty string")
				continue
			}
			if !optionValues(element.Props["options"])[option] {
				validationErrors = append(validationErrors, "field \""+name+"\": \""+option+"\" is not one of its options")
			}
		case repository.Input, repository.TextareaInput, repository.PhoneNumberInput, repository.RichTextInput:
			if _, isString := value.(string); !isString {
				validationErrors = append(validationErrors, "field \""+name+"\" must be a string")
				continue
			}
			if err := validateScalarValue(name, value); err != "" {
				validationErrors = append(validationErrors, err)
			}
		default:
			// widgets outside the backend element model (dateInput, selectListInput):
			// accept scalars and flat scalar lists so their submissions still work,
			// but nothing nested or oversized
			if err := validateWidgetValue(name, value); err != "" {
				validationErrors = append(validationErrors, err)
			}
		}
	}

	for name, element := range elements {
		// any element can be marked required by the designer, including widgets
		// outside the backend element model
		if required, isRequired := element.Props["required"].(bool); isRequired && required {
			if value, responded := responses[name]; !responded || isEmptyResponse(value) {
				validationErrors = append(validationErrors, "missing required field: "+name)
			}
		}
	}

	return validationErrors
}
