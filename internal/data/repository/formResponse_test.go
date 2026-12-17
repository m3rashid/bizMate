package repository

import (
	"testing"
	"time"
)

func TestFormResponseFilterArgsAreTenantScoped(t *testing.T) {
	args := newFormResponseFilterArgs(FormResponsesFilter{FormID: mustUuidV7(t), WorkspaceID: mustUuidV7(t)})
	if args.formID == [16]byte{} || args.workspaceID == [16]byte{} {
		t.Fatal("form and workspace are always part of the filter")
	}
	if args.search != nil || args.status != nil || args.assigneeID.Valid || args.onlyUnassigned {
		t.Fatalf("unset filters must stay empty: %+v", args)
	}
}

func TestFormResponseFilterArgsSearchAndDates(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 9, 23, 59, 59, 0, time.UTC)
	args := newFormResponseFilterArgs(FormResponsesFilter{
		FormID:       mustUuidV7(t),
		WorkspaceID:  mustUuidV7(t),
		Search:       "a.b(c)",
		SearchFields: []string{"name", "email"},
		From:         &from,
		To:           &to,
	})

	if args.search == nil || *args.search != "a.b(c)" {
		t.Fatalf("search = %v, want the raw term (Postgres matches it literally)", args.search)
	}
	if len(args.searchFields) != 2 {
		t.Fatalf("search fields = %v, want both fields", args.searchFields)
	}
	if !args.createdFrom.Valid || !args.createdFrom.Time.Equal(from) || !args.createdTo.Valid || !args.createdTo.Time.Equal(to) {
		t.Fatalf("date bounds = %v - %v, want %v - %v", args.createdFrom, args.createdTo, from, to)
	}
}

func TestFormResponseFilterArgsStatusAndAssignee(t *testing.T) {
	newStatus := "new"
	unassigned := ""
	args := newFormResponseFilterArgs(FormResponsesFilter{
		FormID:      mustUuidV7(t),
		WorkspaceID: mustUuidV7(t),
		Status:      &newStatus,
		AssigneeID:  &unassigned,
	})
	if args.status == nil || *args.status != "new" {
		t.Fatalf("status = %v, want new", args.status)
	}
	if !args.onlyUnassigned || args.assigneeID.Valid {
		t.Fatalf("unassigned filter = onlyUnassigned %v, assignee %v; want a nil-assignee match", args.onlyUnassigned, args.assigneeID)
	}

	assigned := mustUuidV7(t).String()
	args = newFormResponseFilterArgs(FormResponsesFilter{FormID: mustUuidV7(t), WorkspaceID: mustUuidV7(t), AssigneeID: &assigned})
	if args.onlyUnassigned || !args.assigneeID.Valid {
		t.Fatalf("assignee filter = %+v, want the parsed uuid", args)
	}
}
