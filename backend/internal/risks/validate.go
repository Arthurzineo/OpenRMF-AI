package risks

import (
	"strings"

	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

var (
	allowedRiskSources            = []string{string(SourceMap), string(SourceManual), string(SourceGapAnalysis), string(SourceIncident), string(SourceImported)}
	allowedRiskCategories         = []string{string(CategoryPrivacy), string(CategorySecurity), string(CategoryBias), string(CategoryRobustness), string(CategoryHallucination), string(CategoryTransparency), string(CategoryHumanOversight), string(CategoryVendorDependency), string(CategoryMisuse), string(CategoryDataQuality), string(CategoryMonitoringFailure), string(CategoryCompliance), string(CategoryReputation), string(CategoryOperational), string(CategoryOther)}
	allowedRiskStatuses           = []string{string(StatusNew), string(StatusUnderReview), string(StatusMeasured), string(StatusTreatmentPlanned), string(StatusInTreatment), string(StatusAccepted), string(StatusMitigated), string(StatusMonitoring), string(StatusClosed)}
	allowedRiskTreatmentDecisions = []string{string(TreatmentDecisionMitigate), string(TreatmentDecisionAccept), string(TreatmentDecisionTransfer), string(TreatmentDecisionAvoid), string(TreatmentDecisionMonitor)}
)

func (r *CreateRequest) Validate() (map[string][]string, error) {
	if r.Status == nil || strings.TrimSpace(*r.Status) == "" {
		value := string(StatusNew)
		r.Status = &value
	}

	errs := make(map[string][]string)
	if strings.TrimSpace(r.Title) == "" {
		addValidationError(errs, "title", "title is required")
	}
	if strings.TrimSpace(r.Source) == "" || validate.Enum(r.Source, allowedRiskSources) != nil {
		addValidationError(errs, "source", "source is invalid")
	}
	if strings.TrimSpace(r.Category) == "" || validate.Enum(r.Category, allowedRiskCategories) != nil {
		addValidationError(errs, "category", "category is invalid")
	}
	if validate.Enum(*r.Status, allowedRiskStatuses) != nil {
		addValidationError(errs, "status", "status is invalid")
	}
	validateRiskScore(errs, "impact", r.Impact)
	validateRiskScore(errs, "probability", r.Probability)
	if r.TreatmentDecision != nil && validate.Enum(*r.TreatmentDecision, allowedRiskTreatmentDecisions) != nil {
		addValidationError(errs, "treatment_decision", "treatment_decision is invalid")
	}

	return validationResult(errs)
}

func (r UpdateRequest) Validate() (map[string][]string, error) {
	errs := make(map[string][]string)

	if r.Title != nil && strings.TrimSpace(*r.Title) == "" {
		addValidationError(errs, "title", "title is required")
	}
	if r.Source != nil && (strings.TrimSpace(*r.Source) == "" || validate.Enum(*r.Source, allowedRiskSources) != nil) {
		addValidationError(errs, "source", "source is invalid")
	}
	if r.Category != nil && (strings.TrimSpace(*r.Category) == "" || validate.Enum(*r.Category, allowedRiskCategories) != nil) {
		addValidationError(errs, "category", "category is invalid")
	}
	if r.Status != nil && validate.Enum(*r.Status, allowedRiskStatuses) != nil {
		addValidationError(errs, "status", "status is invalid")
	}
	validateRiskScore(errs, "impact", r.Impact)
	validateRiskScore(errs, "probability", r.Probability)
	if r.TreatmentDecision != nil && validate.Enum(*r.TreatmentDecision, allowedRiskTreatmentDecisions) != nil {
		addValidationError(errs, "treatment_decision", "treatment_decision is invalid")
	}

	return validationResult(errs)
}

func ValidateListFilters(filters *ListFilters) (map[string][]string, error) {
	errs := make(map[string][]string)

	if filters == nil {
		return validationResult(errs)
	}
	for _, label := range filters.Severities {
		value := strings.TrimSpace(label)
		if !validSeverityLabel(value) {
			addValidationError(errs, "severity", "unknown label: "+label)
		}
	}
	if filters.Status != nil {
		value := strings.TrimSpace(*filters.Status)
		if value == "" {
			addValidationError(errs, "status", "status is invalid")
		} else if validate.Enum(value, allowedRiskStatuses) != nil {
			addValidationError(errs, "status", "status is invalid")
		}
	}
	if filters.Category != nil {
		value := strings.TrimSpace(*filters.Category)
		if value == "" {
			addValidationError(errs, "category", "category is invalid")
		} else if validate.Enum(value, allowedRiskCategories) != nil {
			addValidationError(errs, "category", "category is invalid")
		}
	}
	if strings.TrimSpace(filters.Sort) != "" {
		if _, ok := acceptedRiskSortColumns[strings.TrimSpace(filters.Sort)]; !ok {
			addValidationError(errs, "sort", "sort must be one of created_at, updated_at, severity, title")
		}
	}
	if strings.TrimSpace(filters.Order) != "" {
		if _, ok := acceptedRiskOrders[strings.TrimSpace(filters.Order)]; !ok {
			addValidationError(errs, "order", "order must be one of asc, desc")
		}
	}

	return validationResult(errs)
}

func validSeverityLabel(value string) bool {
	switch value {
	case "low", "medium", "high", "critical":
		return true
	default:
		return false
	}
}

func validateRiskScore(errs map[string][]string, field string, value *int) {
	if value != nil {
		if err := validate.ImpactProbability(*value); err != nil {
			addValidationError(errs, field, field+" "+err.Error())
		}
	}
}

func addValidationError(errs map[string][]string, field, message string) {
	errs[field] = append(errs[field], message)
}

func validationResult(errs map[string][]string) (map[string][]string, error) {
	if len(errs) > 0 {
		return errs, ErrInvalid
	}
	return nil, nil
}
