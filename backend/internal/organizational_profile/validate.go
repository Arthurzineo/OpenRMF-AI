package organizational_profile

import (
	"strings"
	"time"

	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

var (
	allowedProfileFunctions  = []string{string(FunctionGovern), string(FunctionMap), string(FunctionMeasure), string(FunctionManage)}
	allowedProfilePriorities = []string{string(PriorityLow), string(PriorityMedium), string(PriorityHigh), string(PriorityCritical)}
	allowedProfileStatuses   = []string{string(StatusNotStarted), string(StatusInProgress), string(StatusImplemented), string(StatusMonitoring), string(StatusClosed), string(StatusNotApplicable)}
)

func (r CreateRequest) Validate() (map[string][]string, error) {
	errs := make(map[string][]string)

	if strings.TrimSpace(r.Function) == "" {
		addValidationError(errs, "function", "function is required")
	} else if validate.Enum(r.Function, allowedProfileFunctions) != nil {
		addValidationError(errs, "function", "function is invalid")
	}

	if strings.TrimSpace(r.Title) == "" {
		addValidationError(errs, "title", "title is required")
	}

	validateOptionalLevel(errs, "current_level", r.CurrentLevel)
	validateOptionalLevel(errs, "target_level", r.TargetLevel)
	validateOptionalPriority(errs, r.Priority)
	validateOptionalStatus(errs, r.Status)
	validateOptionalDueDate(errs, r.DueDate)

	return validationResult(errs)
}

func (r UpdateRequest) Validate() (map[string][]string, error) {
	errs := make(map[string][]string)

	if r.Title != nil && strings.TrimSpace(*r.Title) == "" {
		addValidationError(errs, "title", "title is required")
	}

	validateOptionalLevel(errs, "current_level", r.CurrentLevel)
	validateOptionalLevel(errs, "target_level", r.TargetLevel)
	validateOptionalPriority(errs, r.Priority)
	validateOptionalStatus(errs, r.Status)
	validateOptionalDueDate(errs, r.DueDate)

	return validationResult(errs)
}

func (r ListRequest) Validate() (map[string][]string, error) {
	errs := make(map[string][]string)

	if r.Function != nil && validate.Enum(*r.Function, allowedProfileFunctions) != nil {
		addValidationError(errs, "function", "function is invalid")
	}
	validateOptionalPriority(errs, r.Priority)
	validateOptionalStatus(errs, r.Status)

	return validationResult(errs)
}

func validateOptionalLevel(errs map[string][]string, field string, value *int) {
	if value != nil {
		if err := validate.MaturityLevel(*value); err != nil {
			addValidationError(errs, field, field+" "+err.Error())
		}
	}
}

func validateOptionalPriority(errs map[string][]string, value *string) {
	if value != nil && validate.Enum(*value, allowedProfilePriorities) != nil {
		addValidationError(errs, "priority", "priority is invalid")
	}
}

func validateOptionalStatus(errs map[string][]string, value *string) {
	if value != nil && validate.Enum(*value, allowedProfileStatuses) != nil {
		addValidationError(errs, "status", "status is invalid")
	}
}

func validateOptionalDueDate(errs map[string][]string, value *string) {
	if value == nil {
		return
	}
	if _, err := time.Parse(dateLayout, *value); err != nil {
		addValidationError(errs, "due_date", "due_date must use YYYY-MM-DD")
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
