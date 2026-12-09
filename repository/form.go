package repository

import (
	"bizMate/i18n"
	"fmt"
	"reflect"
)

const (
	formBoolean     bool   = false
	formString      string = "string"
	formNumber      string = "number"
	formStringArray string = "options"
	formTextarea    string = "textArea"
)

type Props map[string]interface{}

var phoneNumberInputProps = Props{
	"name":            formString,
	"label":           formString,
	"required":        formBoolean,
	"labelClassName":  formString,
	"descriptionText": formString,
}

var inputProps = Props{
	"name":            formString,
	"label":           formString,
	"required":        formBoolean,
	"labelClassName":  formString,
	"descriptionText": formString,
	"minLength":       formNumber,
	"maxLength":       formNumber,
	"pattern":         formString,
}

var textareaInputProps = Props{
	"name":            formString,
	"label":           formString,
	"required":        formBoolean,
	"labelClassName":  formString,
	"descriptionText": formString,
	"minLength":       formNumber,
	"maxLength":       formNumber,
	"pattern":         formString,
}

var dateInputProps = Props{
	"name":            formString,
	"label":           formString,
	"required":        formBoolean,
	"descriptionText": formString,
	"minDate":         formString,
	"maxDate":         formString,
}

var paragraphProps = Props{
	"text":      formString,
	"className": formString,
}

var imageProps = Props{
	"src":       formString,
	"className": formString,
}

var linkProps = Props{
	"href":      formString,
	"text":      formString,
	"className": formString,
	"target":    formString,
}

var headingProps = Props{
	"text":      formString,
	"className": formString,
}

var codeProps = Props{
	"code":      formString,
	"className": formString,
}

var togglerInputProps = Props{
	"name":            formString,
	"label":           formString,
	"required":        formBoolean,
	"className":       formString,
	"descriptionText": formString,
}

var richTextInputProps = Props{
	"name":            formString,
	"label":           formString,
	"required":        formBoolean,
	"labelClassName":  formString,
	"descriptionText": formString,
}

var singleSelectInputProps = Props{
	"name":            formString,
	"label":           formString,
	"shuffle":         formBoolean,
	"required":        formBoolean,
	"descriptionText": formString,
	"options":         formStringArray,
}

var radioInputProps = Props{
	"name":            formString,
	"label":           formString,
	"shuffle":         formBoolean,
	"required":        formBoolean,
	"descriptionText": formString,
	"options":         formStringArray,
}

var multiSelectInputProps = Props{
	"name":            formString,
	"label":           formString,
	"shuffle":         formBoolean,
	"required":        formBoolean,
	"descriptionText": formString,
	"options":         formStringArray,
	"minSelections":   formNumber,
	"maxSelections":   formNumber,
}

var numberInputProps = Props{
	"name":            formString,
	"label":           formString,
	"required":        formBoolean,
	"descriptionText": formString,
	"min":             formNumber,
	"max":             formNumber,
}

var ratingInputProps = Props{
	"name":            formString,
	"label":           formString,
	"required":        formBoolean,
	"descriptionText": formString,
	"max":             formNumber,
}

var fileUploadInputProps = Props{
	"name":            formString,
	"label":           formString,
	"required":        formBoolean,
	"descriptionText": formString,
	"accept":          formString,
	"maxSizeMb":       formNumber,
}

var hiddenInputProps = Props{
	"name":  formString,
	"value": formString,
}

var sectionHeadingProps = Props{
	"text":        formString,
	"description": formString,
}

var dividerProps = Props{}

var pageBreakProps = Props{
	"title":        formString,
	"nextText":     formString,
	"previousText": formString,
	"jumpIfField":  formString,
	"jumpIfValue":  formString,
	"jumpToPage":   formNumber,
}

// conditionalProps are valid on every input element: they drive show/hide,
// required-if and the free-text "Other" choice without a per-type schema.
var conditionalProps = Props{
	"showIfField":     formString,
	"showIfValue":     formString,
	"requiredIfField": formString,
	"requiredIfValue": formString,
	"allowOther":      formBoolean,
}

func init() {
	for _, elementName := range inputElements {
		for key, value := range conditionalProps {
			ElementPropsMap[elementName][key] = value
		}
	}
}

type FormElementName string

const (
	Input             FormElementName = "input"
	TextareaInput     FormElementName = "textareaInput"
	PhoneNumberInput  FormElementName = "phoneNumberInput"
	RichTextInput     FormElementName = "richTextInput"
	Paragraph         FormElementName = "paragraph"
	Image             FormElementName = "image"
	Link              FormElementName = "link"
	Heading           FormElementName = "heading"
	Code              FormElementName = "code"
	TogglerInput      FormElementName = "togglerInput"
	SingleSelectInput FormElementName = "singleSelectInput"
	RadioInput        FormElementName = "radioInput"
	MultiSelectInput  FormElementName = "multiSelectInput"
	NumberInput       FormElementName = "numberInput"
	RatingInput       FormElementName = "ratingInput"
	FileUploadInput   FormElementName = "fileUploadInput"
	HiddenInput       FormElementName = "hiddenInput"
	SectionHeading    FormElementName = "sectionHeading"
	Divider           FormElementName = "divider"
	PageBreak         FormElementName = "pageBreak"
	DateInput         FormElementName = "dateInput"
)

var ElementPropsMap = map[FormElementName]Props{
	Input:             inputProps,
	TextareaInput:     textareaInputProps,
	PhoneNumberInput:  phoneNumberInputProps,
	RichTextInput:     richTextInputProps,
	Paragraph:         paragraphProps,
	Image:             imageProps,
	Link:              linkProps,
	Heading:           headingProps,
	Code:              codeProps,
	TogglerInput:      togglerInputProps,
	SingleSelectInput: singleSelectInputProps,
	RadioInput:        radioInputProps,
	MultiSelectInput:  multiSelectInputProps,
	NumberInput:       numberInputProps,
	RatingInput:       ratingInputProps,
	FileUploadInput:   fileUploadInputProps,
	HiddenInput:       hiddenInputProps,
	SectionHeading:    sectionHeadingProps,
	Divider:           dividerProps,
	PageBreak:         pageBreakProps,
	DateInput:         dateInputProps,
}

type FormElementType struct {
	ID       string                 `json:"id" bson:"id"`
	Name     FormElementName        `json:"name" bson:"name"`
	Props    map[string]interface{} `json:"props" bson:"props"`
	Children []FormElementType      `json:"children"`
}

var inputElements = []FormElementName{
	Input, TextareaInput, PhoneNumberInput, RichTextInput, TogglerInput, SingleSelectInput, RadioInput,
	MultiSelectInput, NumberInput, RatingInput, FileUploadInput, HiddenInput, DateInput,
}

func (elName FormElementName) IsFormInputElement() bool {
	for _, item := range inputElements {
		if item == elName {
			return true
		}
	}

	return false
}

func (elName FormElementName) GetSupportedProps() Props {
	val, ok := ElementPropsMap[elName]
	if !ok {
		return Props{}
	}
	return val
}

func isNumberProp(value interface{}) bool {
	switch value.(type) {
	case int, int32, int64, float32, float64:
		return true
	}
	return false
}

func (el FormElementType) validateFormElementInstance(lang string) []string {
	errorArr := []string{}
	elementProps := el.Props
	supportedProps := el.Name.GetSupportedProps()

	if _, ok := el.Props["name"]; el.Name.IsFormInputElement() && !ok {
		errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "name attribute not present in {{.Element}}", map[string]interface{}{"Element": el.ID + "_" + string(el.Name)}))
	}

	if len(el.Children) > 0 {
		for _, formElement := range el.Children {
			errorArr = append(errorArr, formElement.validateFormElementInstance(lang)...)
		}
	}

	for propName, propValueType := range supportedProps {
		if _, ok := elementProps[propName]; !ok {
			continue
		}

		if (propValueType == formString || propValueType == formTextarea) && reflect.TypeOf(elementProps[propName]) != reflect.TypeOf("") {
			errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "invalid data type for {{.Prop}}", map[string]interface{}{"Prop": propName}))
		} else if propValueType == formNumber && !isNumberProp(elementProps[propName]) {
			errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "invalid data type for {{.Prop}}", map[string]interface{}{"Prop": propName}))
		} else if propValueType == formBoolean && reflect.TypeOf(elementProps[propName]) != reflect.TypeOf(true) {
			errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "invalid data type for {{.Prop}}", map[string]interface{}{"Prop": propName}))
		} else if propValueType == formStringArray && reflect.TypeOf(elementProps[propName]) != reflect.TypeOf([]interface{}{}) {
			fmt.Println(propValueType, reflect.TypeOf(elementProps[propName]))
			errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "invalid data type for {{.Prop}}", map[string]interface{}{"Prop": propName}))
		}
	}

	if el.Name == SingleSelectInput || el.Name == RadioInput || el.Name == MultiSelectInput {
		options, ok := elementProps["options"].([]interface{})
		if !ok || len(options) == 0 {
			errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "options are required for {{.Element}}", map[string]interface{}{"Element": el.ID + "_" + string(el.Name)}))
		} else {
			for _, option := range options {
				if value, ok := option.(string); ok && value != "" {
					continue
				}
				if option, ok := option.(map[string]interface{}); ok {
					if value, ok := option["value"].(string); ok && value != "" {
						continue
					}
				}
				errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "invalid option for {{.Element}}", map[string]interface{}{"Element": el.ID + "_" + string(el.Name)}))
				break
			}
		}
	}

	return errorArr
}

func collectElementNames(els []FormElementType, names map[string]bool) {
	for _, el := range els {
		if name, ok := el.Props["name"].(string); ok && name != "" {
			names[name] = true
		}
		collectElementNames(el.Children, names)
	}
}

// validateLogicReferences rejects conditions that point at a field the form
// does not contain: they would silently never match.
func (el FormElementType) validateLogicReferences(lang string, names map[string]bool, pageCount int) []string {
	errorArr := []string{}
	for _, key := range []string{"showIfField", "requiredIfField", "jumpIfField"} {
		field, ok := el.Props[key].(string)
		if !ok || field == "" {
			continue
		}
		if !names[field] {
			errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "{{.Condition}} references unknown field {{.Field}}",
				map[string]interface{}{"Condition": key, "Field": field}))
		}
	}
	if target, ok := el.Props["jumpToPage"].(float64); ok {
		if target < 1 {
			errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "jumpToPage must be a page number starting at 1", nil))
		} else if int(target) > pageCount {
			errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "jumpToPage must point at an existing page", nil))
		}
	}
	for _, formElement := range el.Children {
		errorArr = append(errorArr, formElement.validateLogicReferences(lang, names, pageCount)...)
	}
	return errorArr
}

func countPages(els []FormElementType) int {
	pages := 1
	var walk func([]FormElementType)
	walk = func(items []FormElementType) {
		for _, el := range items {
			if el.Name == PageBreak {
				pages++
			}
			walk(el.Children)
		}
	}
	walk(els)
	return pages
}

func ValidateFormBodyMeta(lang string, els []FormElementType) [][]string {
	validationErrors := [][]string{}

	names := map[string]bool{}
	collectElementNames(els, names)
	pageCount := countPages(els)

	for _, elementInstance := range els {
		validErr := elementInstance.validateFormElementInstance(lang)
		validErr = append(validErr, elementInstance.validateLogicReferences(lang, names, pageCount)...)
		if len(validErr) > 0 {
			validationErrors = append(validationErrors, validErr)
		}
	}
	return validationErrors
}

type FormBody []FormElementType
