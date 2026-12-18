package owners

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizations"
)

const ownerUserIDField = "owner_user_id"
const ownerMustBeMemberMessage = "owner must be a member of the organization"

var ErrOwnerNotMember = errors.New(ownerMustBeMemberMessage)

type MemberLookup interface {
	GetMember(ctx context.Context, orgID, userID uuid.UUID) (*organizations.Member, error)
}

func ValidateOwnerUserID(ctx context.Context, lookup MemberLookup, orgID uuid.UUID, ownerUserID *uuid.UUID) (map[string][]string, error) {
	if ownerUserID == nil {
		return nil, nil
	}
	if lookup == nil {
		return ownerValidationFields(), ErrOwnerNotMember
	}

	if _, err := lookup.GetMember(ctx, orgID, *ownerUserID); err != nil {
		if errors.Is(err, organizations.ErrNotFound) {
			return ownerValidationFields(), ErrOwnerNotMember
		}
		return nil, err
	}
	return nil, nil
}

func ownerValidationFields() map[string][]string {
	return map[string][]string{
		ownerUserIDField: {ownerMustBeMemberMessage},
	}
}
