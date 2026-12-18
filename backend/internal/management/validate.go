package management

import (
	"strings"
	"time"

	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

var (
	allowedTreatmentDecisions = []string{string(TreatmentDecisionMitigate), string(TreatmentDecisionAccept), string(TreatmentDecisionTransfer), string(TreatmentDecisionAvoid), string(TreatmentDecisionMonitor)}
	allowedPriorities         = []string{string(PriorityLow), string(PriorityMedium), string(PriorityHigh), string(PriorityCritical)}
	allowedManagementStatuses = []string{string(StatusNew), string(StatusUnderReview), string(StatusPlanDefined), string(StatusInMitigation), string(StatusWaitingEvidence), string(StatusAccepted), string(StatusMitigated), string(StatusMonitoring), string(StatusClosed)}
)

func (r *CreateRequest) Validate() (map[string][]string, error) {
	if r.Status == nil || strings.TrimSpace(*r.Status) == "" {
		value := string(StatusNew)
		r.Status = &value
	}

	errs := make(map[string][]string)
	validateTargetXOR(errs, r.RiskID, r.ProfileItemID)
	if strings.TrimSpace(r.Title) == "" {
		addValidationError(errs, "title", "title is required")
	}
	if r.TreatmentDecision != nil && validate.Enum(*r.TreatmentDecision, allowedTreatmentDecisions) != nil {
		addValidationError(errs, "treatment_decision", "treatment_decision is invalid")
	}
	if r.Priority != nil && validate.Enum(*r.Priority, allowedPriorities) != nil {
		addValidationError(errs, "priority", "priority is invalid")
	}
	switch Status(*r.Status) {
	case StatusNew, StatusUnderReview, StatusPlanDefined:
	default:
		addValidationError(errs, "status", "initial status must be new, under_review or plan_defined")
	}
	validateOptionalDate(errs, "due_date", r.DueDate)

	return validationResult(errs)
}

func (r UpdateRequest) Validate() (map[string][]string, error) {
	errs := make(map[string][]string)

	if r.RiskID != nil || r.ProfileItemID != nil {
		validateTargetXOR(errs, r.RiskID, r.ProfileItemID)
	}
	if r.Title != nil && strings.TrimSpace(*r.Title) == "" {
		addValidationError(errs, "title", "title is required")
	}
	if r.TreatmentDecision != nil && validate.Enum(*r.TreatmentDecision, allowedTreatmentDecisions) != nil {
		addValidationError(errs, "treatment_decision", "treatment_decision is invalid")
	}
	if r.Priority != nil && validate.Enum(*r.Priority, allowedPriorities) != nil {
		addValidationError(errs, "priority", "priority is invalid")
	}
	if r.Status != nil && validate.Enum(*r.Status, allowedManagementStatuses) != nil {
		addValidationError(errs, "status", "status is invalid")
	}
	validateOptionalDate(errs, "due_date", r.DueDate)

	return validationResult(errs)
}

func ValidateListFilters(filters *ListFilters) (map[string][]string, error) {
	errs := make(map[string][]string)

	if filters == nil {
		return validationResult(errs)
	}
	if filters.Status != nil {
		value := strings.TrimSpace(*filters.Status)
		if value == "" {
			addValidationError(errs, "status", "status is invalid")
		} else if validate.Enum(value, allowedManagementStatuses) != nil {
			addValidationError(errs, "status", "status is invalid")
		}
	}
	if filters.Priority != nil {
		value := strings.TrimSpace(*filters.Priority)
		if value == "" {
			addValidationError(errs, "priority", "priority is invalid")
		} else if validate.Enum(value, allowedPriorities) != nil {
			addValidationError(errs, "priority", "priority is invalid")
		}
	}
	if strings.TrimSpace(filters.Sort) != "" {
		if _, ok := managementSortColumns[strings.TrimSpace(filters.Sort)]; !ok {
			addValidationError(errs, "sort", "sort must be one of created_at, updated_at, due_date, priority, status, title")
		}
	}
	if strings.TrimSpace(filters.Order) != "" {
		if _, ok := listOrders[strings.TrimSpace(filters.Order)]; !ok {
			addValidationError(errs, "order", "order must be one of asc, desc")
		}
	}

	return validationResult(errs)
}

func ValidateKanbanFilters(filters *KanbanFilters) (map[string][]string, error) {
	errs := make(map[string][]string)

	if filters == nil {
		return validationResult(errs)
	}
	if filters.Priority != nil {
		value := strings.TrimSpace(*filters.Priority)
		if value == "" {
			addValidationError(errs, "priority", "priority is invalid")
		} else if validate.Enum(value, allowedPriorities) != nil {
			addValidationError(errs, "priority", "priority is invalid")
		}
	}

	return validationResult(errs)
}

func validateOptionalDate(errs map[string][]string, field string, value *string) {
	if value == nil {
		return
	}
	if _, err := time.Parse(dateLayout, *value); err != nil {
		addValidationError(errs, field, field+" must use YYYY-MM-DD")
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
