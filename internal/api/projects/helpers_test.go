package projects

import (
	"testing"

	"bizMate/internal/data/contracts"
	"bizMate/internal/data/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestBuildProjectProgress(t *testing.T) {
	projectId := uuid.New()
	otherId := uuid.New()
	stats := []repository.ListProjectTaskStatsRow{
		{ProjectID: pgtype.UUID{Bytes: projectId, Valid: true}, Status: "todo", Count: 2},
		{ProjectID: pgtype.UUID{Bytes: projectId, Valid: true}, Status: "done", Count: 1},
		{ProjectID: pgtype.UUID{Bytes: projectId, Valid: true}, Status: "done", Count: 1},
		{ProjectID: pgtype.UUID{Bytes: otherId, Valid: true}, Status: "todo", Count: 1},
	}

	progress := buildProjectProgress(stats)
	if got := progress[projectId]; got.Total != 4 || got.Done != 2 || got.Percent != 50 {
		t.Fatalf("progress = %+v, want 2/4 (50%%)", got)
	}
	if got := progress[otherId]; got.Total != 1 || got.Done != 0 || got.Percent != 0 {
		t.Fatalf("other progress = %+v, want 0/1 (0%%)", got)
	}
	if got := progress[uuid.New()]; got != (contracts.ProjectProgress{}) {
		t.Fatalf("missing project = %+v, want zero progress", got)
	}
}

func TestNormalizeProjectStatusAndName(t *testing.T) {
	if status, ok := normalizeProjectStatus(""); !ok || status != "active" {
		t.Fatalf("empty status = %q, %v; want active", status, ok)
	}
	if _, ok := normalizeProjectStatus("running"); ok {
		t.Fatal("unknown status must be rejected")
	}
	if name, ok := normalizeProjectName("  Website  "); !ok || name != "Website" {
		t.Fatalf("name = %q, %v", name, ok)
	}
	if _, ok := normalizeProjectName("   "); ok {
		t.Fatal("blank name must be rejected")
	}
}
