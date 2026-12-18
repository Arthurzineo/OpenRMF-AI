package projects

import (
	"strings"
	"unicode/utf8"

	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

var (
	allowedAITypes       = []string{string(AITypeLLMChatbot), string(AITypeRAG), string(AITypeClassicalML), string(AITypeComputerVision), string(AITypeRecommendationSystem), string(AITypeAutonomousAgent), string(AITypeThirdPartyAI), string(AITypeSecurityAI), string(AITypeOther)}
	allowedProjectStatus = []string{string(StatusDraft), string(StatusUnderAssessment), string(StatusApproved), string(StatusInProduction), string(StatusSuspended), string(StatusRetired)}
	allowedEnvironments  = []string{string(EnvironmentIdeation), string(EnvironmentDevelopment), string(EnvironmentHomologation), string(EnvironmentProduction), string(EnvironmentSuspended), string(EnvironmentRetired)}
	allowedCriticalities = []string{string(CriticalityLow), string(CriticalityMedium), string(CriticalityHigh), string(CriticalityCritical)}
)

func (r CreateRequest) Validate() (map[string][]string, error) {
	errs := make(map[string][]string)

	if strings.TrimSpace(r.Name) == "" {
		addValidationError(errs, "name", "name is required")
	}

	if strings.TrimSpace(r.AIType) == "" {
		addValidationError(errs, "ai_type", "ai_type is required")
	} else if validate.Enum(r.AIType, allowedAITypes) != nil {
		addValidationError(errs, "ai_type", "ai_type is invalid")
	}

	if strings.TrimSpace(r.Status) == "" {
		addValidationError(errs, "status", "status is required")
	} else if validate.Enum(r.Status, allowedProjectStatus) != nil {
		addValidationError(errs, "status", "status is invalid")
	} else if r.Status == string(StatusRetired) {
		addValidationError(errs, "status", "create an active project before retiring it")
	}

	validateOptionalEnvironment(errs, r.Environment)
	validateOptionalCriticality(errs, r.Criticality)
	validateOptionalOwnerUserID(errs, r.OwnerUserID)
	validateRetirementPlanLength(errs, r.RetirementCommunicationPlan, r.RetirementRollbackPlan, r.RetirementRetentionPlan)

	return validationResult(errs)
}

func (r UpdateRequest) Validate() (map[string][]string, error) {
	errs := make(map[string][]string)

	if r.Name != nil && strings.TrimSpace(*r.Name) == "" {
		addValidationError(errs, "name", "name is required")
	}

	if r.AIType != nil && validate.Enum(*r.AIType, allowedAITypes) != nil {
		addValidationError(errs, "ai_type", "ai_type is invalid")
	}

	if r.Status != nil && validate.Enum(*r.Status, allowedProjectStatus) != nil {
		addValidationError(errs, "status", "status is invalid")
	}

	validateOptionalEnvironment(errs, r.Environment)
	validateOptionalCriticality(errs, r.Criticality)
	validateOptionalOwnerUserID(errs, r.OwnerUserID)
	validateRetirementPlanLength(errs, r.RetirementCommunicationPlan, r.RetirementRollbackPlan, r.RetirementRetentionPlan)

	return validationResult(errs)
}

func validateRetirementPlanLength(errs map[string][]string, communication, rollback, retention *string) {
	for field, value := range map[string]*string{
		"retirement_communication_plan": communication,
		"retirement_rollback_plan":      rollback,
		"retirement_retention_plan":     retention,
	} {
		if value != nil && utf8.RuneCountInString(*value) > 4000 {
			addValidationError(errs, field, "must be at most 4000 characters")
		}
	}
}

func validateRetirementPlan(errs map[string][]string, communication, rollback, retention *string) {
	for field, value := range map[string]*string{
		"retirement_communication_plan": communication,
		"retirement_rollback_plan":      rollback,
		"retirement_retention_plan":     retention,
	} {
		if value == nil || strings.TrimSpace(*value) == "" {
			addValidationError(errs, field, "required before retirement")
		}
	}
}

func validateOptionalEnvironment(errs map[string][]string, value *string) {
	if value != nil && validate.Enum(*value, allowedEnvironments) != nil {
		addValidationError(errs, "environment", "environment is invalid")
	}
}

func validateOptionalCriticality(errs map[string][]string, value *string) {
	if value != nil && validate.Enum(*value, allowedCriticalities) != nil {
		addValidationError(errs, "criticality", "criticality is invalid")
	}
}

func validateOptionalOwnerUserID(errs map[string][]string, value *string) {
	if value == nil {
		return
	}
	if err := validate.UUID(*value); err != nil {
		addValidationError(errs, "owner_user_id", "owner_user_id must be a valid UUID")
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
