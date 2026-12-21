package calendar

import (
	"testing"

	"github.com/google/uuid"
)

func TestParticipantIDs(t *testing.T) {
	creator := uuid.New()
	attendee := uuid.New()

	ids := ParticipantIDs(creator, []uuid.UUID{attendee, creator, uuid.Nil, attendee})
	if len(ids) != 2 || ids[0] != creator || ids[1] != attendee {
		t.Fatalf("participants = %v, want [%s %s]", ids, creator, attendee)
	}

	if ids := ParticipantIDs(creator, nil); len(ids) != 1 || ids[0] != creator {
		t.Fatalf("participants without attendees = %v, want only the creator", ids)
	}
}
