package map_assessments

import (
	"strings"

	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

var allowedMapAssessmentStatuses = []string{string(StatusDraft), string(StatusInProgress), string(StatusCompleted), string(StatusUnderReview), string(StatusApproved), string(StatusReplaced)}

func (r *CreateRequest) Validate() (map[string][]string, error) {
	if strings.TrimSpace(r.Status) == "" {
		r.Status = string(StatusDraft)
	}

	errs := make(map[string][]string)
	if validate.Enum(r.Status, allowedMapAssessmentStatuses) != nil {
		addValidationError(errs, "status", "status is invalid")
	}

	return validationResult(errs)
}

func (r UpdateRequest) Validate() (map[string][]string, error) {
	errs := make(map[string][]string)

	if r.Status != nil && validate.Enum(*r.Status, allowedMapAssessmentStatuses) != nil {
		addValidationError(errs, "status", "status is invalid")
	}

	return validationResult(errs)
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
