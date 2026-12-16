package agents

import "testing"

func TestTextDeltaBufferCoalescesUntilThreshold(t *testing.T) {
	buffer := textDeltaBuffer{threshold: 8}

	if text, ready := buffer.add("abc"); ready || text != "" {
		t.Fatalf("below the threshold nothing is flushed, got %q ready=%v", text, ready)
	}
	if text, ready := buffer.add("defgh"); !ready || text != "abcdefgh" {
		t.Fatalf("crossing the threshold flushes everything, got %q ready=%v", text, ready)
	}
	if text, ready := buffer.add("ij"); ready || text != "" {
		t.Fatalf("the buffer restarts empty, got %q ready=%v", text, ready)
	}
	if text := buffer.take(); text != "ij" {
		t.Fatalf("take returns the remainder, got %q", text)
	}
	if text := buffer.take(); text != "" {
		t.Fatalf("take clears the buffer, got %q", text)
	}
}
