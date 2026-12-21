// Package calendar is the event persistence shared by HTTP handlers, agent tools and workflow actions.
// Validation and side effects stay at the edges; this package owns rows, participants and invites.
package calendar

import (
	"context"

	"bizMate/internal/data/repository"
	"bizMate/internal/platform/shared"

	"github.com/google/uuid"
)

// ParticipantIDs is the creator plus every distinct attendee.
func ParticipantIDs(creatorID uuid.UUID, attendeeIDs []uuid.UUID) []uuid.UUID {
	ids := []uuid.UUID{creatorID}
	seen := map[uuid.UUID]struct{}{creatorID: {}}
	for _, id := range attendeeIDs {
		if id == uuid.Nil {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	return ids
}

// WorkspaceMemberIDs drops non-member ids so an attendee list cannot leak a private event to an outside user.
func WorkspaceMemberIDs(ctx context.Context, queries *repository.Queries, workspaceID uuid.UUID, ids []uuid.UUID) ([]uuid.UUID, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	return queries.FilterUsersInWorkspace(ctx, repository.FilterUsersInWorkspaceParams{WorkspaceID: workspaceID, UserIds: ids})
}

// ResolveAttendeeIDs expands role selections to their current members, then keeps only active workspace members.
func ResolveAttendeeIDs(ctx context.Context, queries *repository.Queries, workspaceID uuid.UUID, attendeeIDs, roleIDs []uuid.UUID) ([]uuid.UUID, error) {
	ids := append([]uuid.UUID{}, attendeeIDs...)
	if len(roleIDs) > 0 {
		roleUserIDs, err := queries.GetUserIdsByRoleIds(ctx, repository.GetUserIdsByRoleIdsParams{
			WorkspaceID: workspaceID,
			RoleIds:     roleIDs,
		})
		if err != nil {
			return nil, err
		}
		ids = append(ids, roleUserIDs...)
	}
	return WorkspaceMemberIDs(ctx, queries, workspaceID, ids)
}

// SaveParticipants adds creator and attendees to an event; the caller clears old rows first when replacing.
func SaveParticipants(ctx context.Context, queries *repository.Queries, eventID, creatorID uuid.UUID, attendeeIDs []uuid.UUID) error {
	for _, userID := range ParticipantIDs(creatorID, attendeeIDs) {
		if err := queries.AddCalendarEventParticipant(ctx, repository.AddCalendarEventParticipantParams{UserID: userID, EventID: eventID}); err != nil {
			return err
		}
	}
	return nil
}

// SaveInvites keeps one invite per attendee; existing rows keep accepted/declined status rather than resetting.
func SaveInvites(ctx context.Context, queries *repository.Queries, eventID, organizerID uuid.UUID, attendeeIDs []uuid.UUID) error {
	for _, userID := range attendeeIDs {
		if userID == organizerID || userID == uuid.Nil {
			continue
		}
		id, err := shared.GenerateUuidV7()
		if err != nil {
			return err
		}
		if err := queries.EnsureCalendarEventInvite(ctx, repository.EnsureCalendarEventInviteParams{
			ID:          id,
			EventID:     eventID,
			UserID:      userID,
			CreatedByID: organizerID,
		}); err != nil {
			return err
		}
	}
	return nil
}

// CreateEvent inserts an event with its participants and invites.
func CreateEvent(ctx context.Context, queries *repository.Queries, event repository.CreateCalendarEventParams, attendeeIDs []uuid.UUID) error {
	if err := queries.CreateCalendarEvent(ctx, event); err != nil {
		return err
	}
	if err := SaveParticipants(ctx, queries, event.ID, event.CreatedByID, attendeeIDs); err != nil {
		return err
	}
	return SaveInvites(ctx, queries, event.ID, event.CreatedByID, attendeeIDs)
}
