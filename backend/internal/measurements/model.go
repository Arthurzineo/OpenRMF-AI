package measurements

import (
	"time"

	"github.com/google/uuid"
)

type ConfidenceLevel string

const (
	ConfidenceLevelLow    ConfidenceLevel = "low"
	ConfidenceLevelMedium ConfidenceLevel = "medium"
	ConfidenceLevelHigh   ConfidenceLevel = "high"
)

func (c ConfidenceLevel) Valid() bool {
	switch c {
	case ConfidenceLevelLow, ConfidenceLevelMedium, ConfidenceLevelHigh:
		return true
	default:
		return false
	}
}

type Detectability string

const (
	DetectabilityLow    Detectability = "low"
	DetectabilityMedium Detectability = "medium"
	DetectabilityHigh   Detectability = "high"
)

func (d Detectability) Valid() bool {
	switch d {
	case DetectabilityLow, DetectabilityMedium, DetectabilityHigh:
		return true
	default:
		return false
	}
}

type Measurement struct {
	ID                  uuid.UUID
	OrganizationID      uuid.UUID
	RiskID              uuid.UUID
	InherentImpact      *int
	InherentProbability *int
	InherentScore       *int
	ResidualImpact      *int
	ResidualProbability *int
	ResidualScore       *int
	ConfidenceLevel     *ConfidenceLevel
	Detectability       *Detectability
	ExistingControls    *string
	Notes               *string
	MeasuredBy          *uuid.UUID
	CreatedAt           time.Time
	UpdatedAt           time.Time
}
