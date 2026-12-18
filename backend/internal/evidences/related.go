package evidences

import (
	"context"

	"github.com/google/uuid"
)

type RelatedEntityLookup interface {
	Find(ctx context.Context, orgID, id uuid.UUID) (string, error)
}

type RelatedEntityLookupFunc func(ctx context.Context, orgID, id uuid.UUID) (string, error)

func (f RelatedEntityLookupFunc) Find(ctx context.Context, orgID, id uuid.UUID) (string, error) {
	return f(ctx, orgID, id)
}

type RelatedEntityLookups struct {
	ProfileItems      RelatedEntityLookup
	GovernanceItems   RelatedEntityLookup
	Projects          RelatedEntityLookup
	MapAssessments    RelatedEntityLookup
	Risks             RelatedEntityLookup
	RiskMeasurements  RelatedEntityLookup
	ManagementActions RelatedEntityLookup
}

func ValidateRelatedEntityExists(ctx context.Context, lookups RelatedEntityLookups, orgID uuid.UUID, relatedType RelatedEntityType, relatedID uuid.UUID) error {
	lookup, err := relatedEntityLookup(lookups, relatedType)
	if err != nil {
		return err
	}
	if lookup == nil {
		return ErrRelatedEntityTypeUnsupported
	}
	_, err = lookup.Find(ctx, orgID, relatedID)
	return err
}

func ResolveRelatedEntityName(ctx context.Context, lookups RelatedEntityLookups, orgID uuid.UUID, relatedType RelatedEntityType, relatedID uuid.UUID) (string, error) {
	lookup, err := relatedEntityLookup(lookups, relatedType)
	if err != nil || lookup == nil {
		return "", nil
	}

	name, err := lookup.Find(ctx, orgID, relatedID)
	if err != nil {
		return "", nil
	}
	return name, nil
}

func relatedEntityLookup(lookups RelatedEntityLookups, relatedType RelatedEntityType) (RelatedEntityLookup, error) {
	switch relatedType {
	case RelatedEntityTypeProfileItem:
		return lookups.ProfileItems, nil
	case RelatedEntityTypeGovernanceItem:
		return lookups.GovernanceItems, nil
	case RelatedEntityTypeProject:
		return lookups.Projects, nil
	case RelatedEntityTypeMapAssessment:
		return lookups.MapAssessments, nil
	case RelatedEntityTypeRisk:
		return lookups.Risks, nil
	case RelatedEntityTypeRiskMeasurement:
		return lookups.RiskMeasurements, nil
	case RelatedEntityTypeManagementAction:
		return lookups.ManagementActions, nil
	case RelatedEntityTypeReport:
		return nil, ErrRelatedEntityTypeUnsupported
	default:
		return nil, ErrUnknownRelatedEntity
	}
}
