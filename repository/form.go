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
}

var textareaInputProps = Props{
	"name":            formString,
	"label":           formString,
	"required":        formBoolean,
	"labelClassName":  formString,
	"descriptionText": formString,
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
}

type FormElementType struct {
	ID       string                 `json:"id" bson:"id"`
	Name     FormElementName        `json:"name" bson:"name"`
	Props    map[string]interface{} `json:"props" bson:"props"`
	Children []FormElementType      `json:"children"`
}

var inputElements = []FormElementName{
	Input, TextareaInput, PhoneNumberInput, RichTextInput, TogglerInput, SingleSelectInput, RadioInput,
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
		} else if propValueType == formNumber && reflect.TypeOf(elementProps[propName]) != reflect.TypeOf(1) {
			errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "invalid data type for {{.Prop}}", map[string]interface{}{"Prop": propName}))
		} else if propValueType == formBoolean && reflect.TypeOf(elementProps[propName]) != reflect.TypeOf(true) {
			errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "invalid data type for {{.Prop}}", map[string]interface{}{"Prop": propName}))
			// } else if propValueType == _FORM_CHILDREN {
			// this will be formElement instance
		} else if propValueType == formStringArray && reflect.TypeOf(elementProps[propName]) != reflect.TypeOf([]interface{}{}) {
			fmt.Println(propValueType, reflect.TypeOf(elementProps[propName]))
			errorArr = append(errorArr, i18n.ToLocalStringInLang(lang, "invalid data type for {{.Prop}}", map[string]interface{}{"Prop": propName}))
		}
	}

	if el.Name == SingleSelectInput || el.Name == RadioInput {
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

func ValidateFormBodyMeta(lang string, els []FormElementType) [][]string {
	validationErrors := [][]string{}
	for _, elementInstance := range els {
		validErr := elementInstance.validateFormElementInstance(lang)
		if len(validErr) > 0 {
			validationErrors = append(validationErrors, validErr)
		}
	}
	return validationErrors
}

type FormBody []FormElementType
