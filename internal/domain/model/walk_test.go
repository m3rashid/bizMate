package model

import (
	"reflect"
	"testing"
)

func TestFormBodyWalk(t *testing.T) {
	body := FormBody{
		{ID: "1", Children: []FormElementType{{ID: "1a"}, {ID: "1b"}}},
		{ID: "2"},
	}

	visited := []string{}
	body.Walk(func(element FormElementType) bool {
		visited = append(visited, element.ID)
		return true
	})
	if want := []string{"1", "1a", "1b", "2"}; !reflect.DeepEqual(visited, want) {
		t.Fatalf("visited = %v, want %v", visited, want)
	}

	stopped := []string{}
	body.Walk(func(element FormElementType) bool {
		stopped = append(stopped, element.ID)
		return element.ID != "1a"
	})
	if want := []string{"1", "1a"}; !reflect.DeepEqual(stopped, want) {
		t.Fatalf("stopped = %v, want %v", stopped, want)
	}
}
