package export

import (
	"testing"

	"github.com/google/uuid"
)

func TestExportSlotsCapPerWorkspace(t *testing.T) {
	userA := uuid.New()
	userB := uuid.New()
	workspaceA := uuid.New()
	workspaceB := uuid.New()

	slotA := acquireExportSlot(userA, workspaceA)
	if slotA == nil {
		t.Fatal("workspace A should get the first slot")
	}
	if acquireExportSlot(userB, workspaceA) != nil {
		t.Fatal("workspace A must not hold two slots")
	}
	slotB := acquireExportSlot(userB, workspaceB)
	if slotB == nil {
		t.Fatal("workspace B should get the second slot")
	}
	if acquireExportSlot(uuid.New(), uuid.New()) != nil {
		t.Fatal("global cap should refuse a third workspace")
	}

	slotA.release()
	slotA = acquireExportSlot(userA, workspaceA)
	if slotA == nil {
		t.Fatal("workspace A should get a slot again after release")
	}
	slotA.release()
	slotB.release()

	assertExportSlotMapsEmpty(t)
}

func TestExportSlotsCapPerUser(t *testing.T) {
	userA := uuid.New()
	userB := uuid.New()
	workspaceA := uuid.New()
	workspaceB := uuid.New()

	slotA := acquireExportSlot(userA, workspaceA)
	if slotA == nil {
		t.Fatal("user A should get the first slot")
	}
	if acquireExportSlot(userA, workspaceB) != nil {
		t.Fatal("user A must not hold a slot in a second workspace")
	}
	slotB := acquireExportSlot(userB, workspaceB)
	if slotB == nil {
		t.Fatal("user B should get the remaining global slot")
	}
	if acquireExportSlot(uuid.New(), uuid.New()) != nil {
		t.Fatal("global cap should refuse a third export")
	}

	slotA.release()
	slotA = acquireExportSlot(userA, workspaceA)
	if slotA == nil {
		t.Fatal("user A should get a slot again after release")
	}
	slotA.release()
	slotB.release()

	assertExportSlotMapsEmpty(t)
}

func TestExportGlobalSlotReleasedBeforeDownload(t *testing.T) {
	userA := uuid.New()
	workspaceA := uuid.New()

	slotA := acquireExportSlot(userA, workspaceA)
	if slotA == nil {
		t.Fatal("user A should get a slot")
	}
	slotB := acquireExportSlot(uuid.New(), uuid.New())
	if slotB == nil {
		t.Fatal("second export should get the remaining global slot")
	}
	if acquireExportSlot(uuid.New(), uuid.New()) != nil {
		t.Fatal("global cap should refuse a third export")
	}

	// A is still downloading, but its generation is done
	slotA.releaseGlobal()
	slotC := acquireExportSlot(uuid.New(), uuid.New())
	if slotC == nil {
		t.Fatal("global slot should be reusable while A still streams")
	}

	// A keeps its per-user and per-workspace claims until the download ends
	if acquireExportSlot(userA, uuid.New()) != nil {
		t.Fatal("user A must still hold its per-user slot")
	}

	slotA.release()
	slotB.release()
	slotC.release()

	assertExportSlotMapsEmpty(t)
}

func assertExportSlotMapsEmpty(t *testing.T) {
	t.Helper()
	workspaceExportSlots.mu.Lock()
	defer workspaceExportSlots.mu.Unlock()
	userExportSlots.mu.Lock()
	defer userExportSlots.mu.Unlock()
	if len(workspaceExportSlots.counts) != 0 {
		t.Fatalf("workspace slot entries leaked: %d", len(workspaceExportSlots.counts))
	}
	if len(userExportSlots.counts) != 0 {
		t.Fatalf("user slot entries leaked: %d", len(userExportSlots.counts))
	}
	if len(exportSlots) != 0 {
		t.Fatalf("global slot tokens leaked: %d", len(exportSlots))
	}
}
