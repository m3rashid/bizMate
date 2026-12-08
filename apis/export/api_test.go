package export

import (
	"testing"

	"github.com/google/uuid"
)

func TestExportSlotsCapPerWorkspace(t *testing.T) {
	workspaceA := uuid.New()
	workspaceB := uuid.New()

	if !acquireExportSlot(workspaceA) {
		t.Fatal("workspace A should get the first slot")
	}
	if acquireExportSlot(workspaceA) {
		t.Fatal("workspace A must not hold two slots")
	}
	if !acquireExportSlot(workspaceB) {
		t.Fatal("workspace B should get the second slot")
	}
	if acquireExportSlot(uuid.New()) {
		t.Fatal("global cap should refuse a third workspace")
	}

	releaseExportSlot(workspaceA)
	if !acquireExportSlot(workspaceA) {
		t.Fatal("workspace A should get a slot again after release")
	}
	releaseExportSlot(workspaceA)
	releaseExportSlot(workspaceB)

	workspaceExportSlotsMu.Lock()
	defer workspaceExportSlotsMu.Unlock()
	if len(workspaceExportSlots) != 0 {
		t.Fatalf("workspace slot entries leaked: %d", len(workspaceExportSlots))
	}
}
