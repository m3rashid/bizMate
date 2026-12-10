package calendar

import (
	"testing"
	"time"
)

func TestFindFreeSlots(t *testing.T) {
	day := time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)
	windowEnd := time.Date(2026, 3, 2, 18, 0, 0, 0, time.UTC)
	busy := []timeRange{
		{Start: day.Add(30 * time.Minute), End: day.Add(90 * time.Minute)}, // 9:30-10:30
		{Start: day.Add(3 * time.Hour), End: day.Add(4 * time.Hour)},       // 12:00-13:00
	}

	slots := findFreeSlots(busy, day, windowEnd, time.Hour, 5)
	if len(slots) != 5 {
		t.Fatalf("expected 5 slots, got %d: %v", len(slots), slots)
	}
	if !slots[0].Equal(day.Add(90 * time.Minute)) {
		t.Fatalf("first free slot = %v, want 10:30", slots[0])
	}
	for _, slot := range slots {
		if overlapsBusy(busy, slot, slot.Add(time.Hour)) {
			t.Fatalf("slot %v overlaps a busy block", slot)
		}
	}

	// a slot starting exactly when a block ends is free
	if overlapsBusy(busy, day.Add(90*time.Minute), day.Add(150*time.Minute)) {
		t.Fatal("an event ending at the slot start must not block it")
	}

	if slots := findFreeSlots(nil, day, windowEnd, 9*time.Hour+time.Minute, 5); len(slots) != 0 {
		t.Fatalf("a duration longer than the window must yield no slots, got %v", slots)
	}
}
