package model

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
}

// conditionalProps apply to every input element: the free-text "Other" choice; logic lives in the shared "logic" prop.
var conditionalProps = Props{
	"allowOther": formBoolean,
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

// FormValidationError is a validation failure as a message key plus template params; the API localizes it.
type FormValidationError struct {
	Key    string                 `json:"key"`
	Params map[string]interface{} `json:"params,omitempty"`
}

type FormBody []FormElementType

// Walk visits every element depth-first, parents before children; fn returns false to stop the whole walk.
func (body FormBody) Walk(fn func(FormElementType) bool) bool {
	for _, element := range body {
		if !fn(element) {
			return false
		}
		if !FormBody(element.Children).Walk(fn) {
			return false
		}
	}
	return true
}
