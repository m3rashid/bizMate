package forms

import (
	"bizMate/repository"
)

func newFormAnalysis(form *repository.Form) []Analysis {
	fields := []Analysis{}
	var walk func(repository.FormBody)
	walk = func(elements repository.FormBody) {
		for _, element := range elements {
			name, nameOK := element.Props["name"].(string)
			label, labelOK := element.Props["label"].(string)
			if nameOK && labelOK {
				switch element.Name {
				case repository.TogglerInput:
					fields = append(fields, Analysis{
						Field:  Field{Name: name, Label: label, Type: booleanField},
						Counts: map[string]int{"True": 0, "False": 0},
					})
				case repository.RadioInput, repository.SingleSelectInput:
					counts := map[string]int{}
					if options, ok := element.Props["options"].([]interface{}); ok {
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
					}
					fields = append(fields, Analysis{
						Field:  Field{Name: name, Label: label, Type: singleSelectField},
						Counts: counts,
					})
				}
			}
			walk(element.Children)
		}
	}
	walk(form.FormBody)
	return fields
}

func addFormResponseToAnalysis(fields []Analysis, response repository.FormResponse) {
	for i := range fields {
		switch fields[i].Type {
		case booleanField:
			if response.Response[fields[i].Name] == true {
				fields[i].Counts["True"]++
			} else {
				fields[i].Counts["False"]++
			}
		case singleSelectField:
			value, ok := response.Response[fields[i].Name].(string)
			if ok {
				fields[i].Counts[value]++
			}
		}
	}
}
