package repository

import (
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/bson"
)

func TestFormResponsesFilterIsTenantScoped(t *testing.T) {
	filter := FormResponsesFilter{FormID: mustUuidV7(t), WorkspaceID: mustUuidV7(t)}.bsonFilter()
	if len(filter) != 3 {
		t.Fatalf("unfiltered conditions = %v, want form, workspace and deleted only", filter)
	}
	for _, key := range []string{"form_id", "workspace_id", "deleted"} {
		if filter.Map()[key] == nil {
			t.Fatalf("filter is missing %q: %v", key, filter)
		}
	}
}

func TestFormResponsesFilterSearchAndDates(t *testing.T) {
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	to := time.Date(2026, 12, 9, 23, 59, 59, 0, time.UTC)
	filter := FormResponsesFilter{
		FormID:       mustUuidV7(t),
		WorkspaceID:  mustUuidV7(t),
		Search:       "a.b(c)",
		SearchFields: []string{"name", "email"},
		From:         &from,
		To:           &to,
	}.bsonFilter()
	byKey := filter.Map()

	dates, ok := byKey["created_at"].(bson.D)
	if !ok || len(dates) != 2 {
		t.Fatalf("created_at filter = %v, want $gte and $lte", byKey["created_at"])
	}

	searches, ok := byKey["$or"].(bson.A)
	if !ok || len(searches) != 2 {
		t.Fatalf("$or filter = %v, want one clause per search field", byKey["$or"])
	}
	first := searches[0].(bson.D).Map()["response.name"].(bson.D).Map()
	if first["$regex"] != `a\.b\(c\)` || first["$options"] != "i" {
		t.Fatalf("search regex = %v, want an escaped case-insensitive match", first)
	}
}

func TestFormResponsesFilterStatusAndAssignee(t *testing.T) {
	newStatus := "new"
	unassigned := ""
	filter := FormResponsesFilter{
		FormID:      mustUuidV7(t),
		WorkspaceID: mustUuidV7(t),
		Status:      &newStatus,
		AssigneeID:  &unassigned,
	}.bsonFilter()
	byKey := filter.Map()

	// "new" must also match responses saved before the status field existed
	status := byKey["status"].(bson.D).Map()
	in, ok := status["$in"].(bson.A)
	if !ok || len(in) != 2 || in[0] != "new" || in[1] != nil {
		t.Fatalf("status filter = %v, want $in [new, nil]", status)
	}

	value, present := byKey["assignee_id"]
	if !present || value != nil {
		t.Fatalf("unassigned filter = %v (present %v), want a nil assignee match", value, present)
	}
}
