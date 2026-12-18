package risks

import (
	"time"

	"github.com/google/uuid"
)

type Source string

const (
	SourceMap         Source = "map"
	SourceManual      Source = "manual"
	SourceGapAnalysis Source = "gap_analysis"
	SourceIncident    Source = "incident"
	SourceImported    Source = "imported"
)

func (s Source) Valid() bool {
	switch s {
	case SourceMap,
		SourceManual,
		SourceGapAnalysis,
		SourceIncident,
		SourceImported:
		return true
	default:
		return false
	}
}

type Category string

const (
	CategoryPrivacy           Category = "privacy"
	CategorySecurity          Category = "security"
	CategoryBias              Category = "bias"
	CategoryRobustness        Category = "robustness"
	CategoryHallucination     Category = "hallucination"
	CategoryTransparency      Category = "transparency"
	CategoryHumanOversight    Category = "human_oversight"
	CategoryVendorDependency  Category = "vendor_dependency"
	CategoryMisuse            Category = "misuse"
	CategoryDataQuality       Category = "data_quality"
	CategoryMonitoringFailure Category = "monitoring_failure"
	CategoryCompliance        Category = "compliance"
	CategoryReputation        Category = "reputation"
	CategoryOperational       Category = "operational"
	CategoryOther             Category = "other"
)

func (c Category) Valid() bool {
	switch c {
	case CategoryPrivacy,
		CategorySecurity,
		CategoryBias,
		CategoryRobustness,
		CategoryHallucination,
		CategoryTransparency,
		CategoryHumanOversight,
		CategoryVendorDependency,
		CategoryMisuse,
		CategoryDataQuality,
		CategoryMonitoringFailure,
		CategoryCompliance,
		CategoryReputation,
		CategoryOperational,
		CategoryOther:
		return true
	default:
		return false
	}
}

type Status string

const (
	StatusNew              Status = "new"
	StatusUnderReview      Status = "under_review"
	StatusMeasured         Status = "measured"
	StatusTreatmentPlanned Status = "treatment_planned"
	StatusInTreatment      Status = "in_treatment"
	StatusAccepted         Status = "accepted"
	StatusMitigated        Status = "mitigated"
	StatusMonitoring       Status = "monitoring"
	StatusClosed           Status = "closed"
)

func (s Status) Valid() bool {
	switch s {
	case StatusNew,
		StatusUnderReview,
		StatusMeasured,
		StatusTreatmentPlanned,
		StatusInTreatment,
		StatusAccepted,
		StatusMitigated,
		StatusMonitoring,
		StatusClosed:
		return true
	default:
		return false
	}
}

type TreatmentDecision string

const (
	TreatmentDecisionMitigate TreatmentDecision = "mitigate"
	TreatmentDecisionAccept   TreatmentDecision = "accept"
	TreatmentDecisionTransfer TreatmentDecision = "transfer"
	TreatmentDecisionAvoid    TreatmentDecision = "avoid"
	TreatmentDecisionMonitor  TreatmentDecision = "monitor"
)

func (t TreatmentDecision) Valid() bool {
	switch t {
	case TreatmentDecisionMitigate,
		TreatmentDecisionAccept,
		TreatmentDecisionTransfer,
		TreatmentDecisionAvoid,
		TreatmentDecisionMonitor:
		return true
	default:
		return false
	}
}

type Severity int

func (s Severity) Label() string {
	switch {
	case s >= 1 && s <= 4:
		return "low"
	case s >= 5 && s <= 9:
		return "medium"
	case s >= 10 && s <= 16:
		return "high"
	case s >= 17 && s <= 25:
		return "critical"
	default:
		return ""
	}
}

func (s Severity) Valid() bool {
	return s >= 1 && s <= 25
}

type Risk struct {
	ID                uuid.UUID
	OrganizationID    uuid.UUID
	ProjectID         *uuid.UUID
	MapAssessmentID   *uuid.UUID
	Title             string
	Description       *string
	Source            Source
	Category          Category
	Cause             *string
	Consequence       *string
	Impact            *int
	Probability       *int
	Severity          *Severity
	OwnerUserID       *uuid.UUID
	Status            Status
	TreatmentDecision *TreatmentDecision
	CreatedAt         time.Time
	UpdatedAt         time.Time
}
