package evidences

import (
	"time"

	"github.com/google/uuid"
)

type RelatedEntityType string

const (
	RelatedEntityTypeProfileItem      RelatedEntityType = "profile_item"
	RelatedEntityTypeGovernanceItem   RelatedEntityType = "governance_item"
	RelatedEntityTypeProject          RelatedEntityType = "project"
	RelatedEntityTypeMapAssessment    RelatedEntityType = "map_assessment"
	RelatedEntityTypeRisk             RelatedEntityType = "risk"
	RelatedEntityTypeRiskMeasurement  RelatedEntityType = "risk_measurement"
	RelatedEntityTypeManagementAction RelatedEntityType = "management_action"
	RelatedEntityTypeReport           RelatedEntityType = "report"
)

func (t RelatedEntityType) Valid() bool {
	switch t {
	case RelatedEntityTypeProfileItem,
		RelatedEntityTypeGovernanceItem,
		RelatedEntityTypeProject,
		RelatedEntityTypeMapAssessment,
		RelatedEntityTypeRisk,
		RelatedEntityTypeRiskMeasurement,
		RelatedEntityTypeManagementAction,
		RelatedEntityTypeReport:
		return true
	default:
		return false
	}
}

type EvidenceType string

const (
	EvidenceTypeDocument       EvidenceType = "document"
	EvidenceTypeLink           EvidenceType = "link"
	EvidenceTypeScreenshot     EvidenceType = "screenshot"
	EvidenceTypeLog            EvidenceType = "log"
	EvidenceTypeReport         EvidenceType = "report"
	EvidenceTypePolicy         EvidenceType = "policy"
	EvidenceTypeTestRecord     EvidenceType = "test_record"
	EvidenceTypeApprovalRecord EvidenceType = "approval_record"
	EvidenceTypeMeetingNote    EvidenceType = "meeting_note"
	EvidenceTypeOther          EvidenceType = "other"
)

func (t EvidenceType) Valid() bool {
	switch t {
	case EvidenceTypeDocument,
		EvidenceTypeLink,
		EvidenceTypeScreenshot,
		EvidenceTypeLog,
		EvidenceTypeReport,
		EvidenceTypePolicy,
		EvidenceTypeTestRecord,
		EvidenceTypeApprovalRecord,
		EvidenceTypeMeetingNote,
		EvidenceTypeOther:
		return true
	default:
		return false
	}
}

type ReviewStatus string

const (
	ReviewStatusPending  ReviewStatus = "pending"
	ReviewStatusApproved ReviewStatus = "approved"
	ReviewStatusRejected ReviewStatus = "rejected"
	ReviewStatusExpired  ReviewStatus = "expired"
)

func (s ReviewStatus) Valid() bool {
	switch s {
	case ReviewStatusPending,
		ReviewStatusApproved,
		ReviewStatusRejected,
		ReviewStatusExpired:
		return true
	default:
		return false
	}
}

var allowedReviewStatusTransitions = map[ReviewStatus][]ReviewStatus{
	ReviewStatusPending:  {ReviewStatusApproved, ReviewStatusRejected},
	ReviewStatusApproved: {ReviewStatusExpired},
	ReviewStatusRejected: {ReviewStatusPending},
	ReviewStatusExpired:  {},
}

func isAllowedReviewStatusTransition(from, to ReviewStatus) bool {
	if from == to {
		return true
	}
	for _, allowed := range allowedReviewStatusTransitions[from] {
		if allowed == to {
			return true
		}
	}
	return false
}

type Evidence struct {
	ID                uuid.UUID         `json:"id" db:"id"`
	OrganizationID    uuid.UUID         `json:"organization_id" db:"organization_id"`
	RelatedEntityType RelatedEntityType `json:"related_entity_type" db:"related_entity_type"`
	RelatedEntityID   uuid.UUID         `json:"related_entity_id" db:"related_entity_id"`
	RelatedEntityName *string           `json:"-" db:"-"`
	EvidenceType      EvidenceType      `json:"evidence_type" db:"evidence_type"`
	FilePath          *string           `json:"file_path" db:"file_path"`
	FileName          *string           `json:"file_name" db:"file_name"`
	MimeType          *string           `json:"mime_type" db:"mime_type"`
	FileSizeBytes     *int64            `json:"file_size_bytes" db:"file_size_bytes"`
	URL               *string           `json:"url" db:"url"`
	Description       *string           `json:"description" db:"description"`
	ValidUntil        *time.Time        `json:"valid_until" db:"valid_until"`
	ReviewStatus      ReviewStatus      `json:"review_status" db:"review_status"`
	UploadedBy        *uuid.UUID        `json:"uploaded_by" db:"uploaded_by"`
	ReviewedBy        *uuid.UUID        `json:"reviewed_by" db:"reviewed_by"`
	ReviewedAt        *time.Time        `json:"reviewed_at" db:"reviewed_at"`
	CreatedAt         time.Time         `json:"created_at" db:"created_at"`
	UpdatedAt         time.Time         `json:"updated_at" db:"updated_at"`
}
