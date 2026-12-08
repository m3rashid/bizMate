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

	if !acquireExportSlot(userA, workspaceA) {
		t.Fatal("workspace A should get the first slot")
	}
	if acquireExportSlot(userB, workspaceA) {
		t.Fatal("workspace A must not hold two slots")
	}
	if !acquireExportSlot(userB, workspaceB) {
		t.Fatal("workspace B should get the second slot")
	}
	if acquireExportSlot(uuid.New(), uuid.New()) {
		t.Fatal("global cap should refuse a third workspace")
	}

	releaseExportSlot(userA, workspaceA)
	if !acquireExportSlot(userA, workspaceA) {
		t.Fatal("workspace A should get a slot again after release")
	}
	releaseExportSlot(userA, workspaceA)
	releaseExportSlot(userB, workspaceB)

	assertExportSlotMapsEmpty(t)
}

func TestExportSlotsCapPerUser(t *testing.T) {
	userA := uuid.New()
	userB := uuid.New()
	workspaceA := uuid.New()
	workspaceB := uuid.New()

	if !acquireExportSlot(userA, workspaceA) {
		t.Fatal("user A should get the first slot")
	}
	if acquireExportSlot(userA, workspaceB) {
		t.Fatal("user A must not hold a slot in a second workspace")
	}
	if !acquireExportSlot(userB, workspaceB) {
		t.Fatal("user B should get the remaining global slot")
	}
	if acquireExportSlot(uuid.New(), uuid.New()) {
		t.Fatal("global cap should refuse a third export")
	}

	releaseExportSlot(userA, workspaceA)
	if !acquireExportSlot(userA, workspaceA) {
		t.Fatal("user A should get a slot again after release")
	}
	releaseExportSlot(userA, workspaceA)
	releaseExportSlot(userB, workspaceB)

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
}
