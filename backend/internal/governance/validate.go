package governance

import (
	"strings"
	"time"

	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

var (
	allowedGovernanceTypes  = []string{string(TypeAIPolicy), string(TypeRolesResponsibilities), string(TypeRiskAppetite), string(TypeApprovalCriteria), string(TypeReviewFrequency), string(TypeDocumentationRequirement), string(TypeIncidentResponseCriteria), string(TypeOther)}
	allowedGovernanceStatus = []string{string(StatusDraft), string(StatusActive), string(StatusUnderReview), string(StatusDeprecated)}
)

func (r CreateRequest) Validate() (map[string][]string, error) {
	errs := make(map[string][]string)

	if strings.TrimSpace(r.Type) == "" {
		addValidationError(errs, "type", "type is required")
	} else if validate.Enum(r.Type, allowedGovernanceTypes) != nil {
		addValidationError(errs, "type", "type is invalid")
	}

	if strings.TrimSpace(r.Title) == "" {
		addValidationError(errs, "title", "title is required")
	}

	if strings.TrimSpace(r.Status) == "" {
		addValidationError(errs, "status", "status is required")
	} else if validate.Enum(r.Status, allowedGovernanceStatus) != nil {
		addValidationError(errs, "status", "status is invalid")
	}

	validateLimit(errs, &r.Type, r.SeverityLimit)
	validateOptionalMaturityLevel(errs, r.MaturityLevel)
	validateOptionalTimestamp(errs, "last_review_at", r.LastReviewAt)
	validateOptionalTimestamp(errs, "next_review_at", r.NextReviewAt)

	return validationResult(errs)
}

func (r UpdateRequest) Validate() (map[string][]string, error) {
	errs := make(map[string][]string)

	validateLimit(errs, r.Type, r.SeverityLimit)
	if r.Type != nil && validate.Enum(*r.Type, allowedGovernanceTypes) != nil {
		addValidationError(errs, "type", "type is invalid")
	}

	if r.Title != nil && strings.TrimSpace(*r.Title) == "" {
		addValidationError(errs, "title", "title is required")
	}

	if r.Status != nil && validate.Enum(*r.Status, allowedGovernanceStatus) != nil {
		addValidationError(errs, "status", "status is invalid")
	}

	validateOptionalMaturityLevel(errs, r.MaturityLevel)
	validateOptionalTimestamp(errs, "last_review_at", r.LastReviewAt)
	validateOptionalTimestamp(errs, "next_review_at", r.NextReviewAt)

	return validationResult(errs)
}

func validateOptionalMaturityLevel(errs map[string][]string, value *int) {
	if value != nil {
		if err := validate.MaturityLevel(*value); err != nil {
			addValidationError(errs, "maturity_level", "maturity_level "+err.Error())
		}
	}
}

func validateOptionalTimestamp(errs map[string][]string, field string, value *string) {
	if value == nil {
		return
	}
	if _, err := time.Parse(timestampLayout, *value); err != nil {
		addValidationError(errs, field, field+" must use RFC3339")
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

func validateLimit(errs map[string][]string, kind *string, limit *int) {
	if limit != nil && (*limit < 0 || *limit > 25 || (*limit > 0 && (kind == nil || *kind != string(TypeRiskAppetite)))) {
		addValidationError(errs, "severity_limit", "use 1–25 with type risk_appetite, or 0 to disable")
	}
}
