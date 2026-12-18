package measurements

import "github.com/openrmf-ai/openrmf-ai-backend/internal/validate"

var (
	allowedConfidenceLevels = []string{string(ConfidenceLevelLow), string(ConfidenceLevelMedium), string(ConfidenceLevelHigh)}
	allowedDetectability    = []string{string(DetectabilityLow), string(DetectabilityMedium), string(DetectabilityHigh)}
)

func (r CreateRequest) Validate() (map[string][]string, error) {
	errs := make(map[string][]string)

	validateMeasurementScoreInput(errs, "inherent_impact", r.InherentImpact)
	validateMeasurementScoreInput(errs, "inherent_probability", r.InherentProbability)
	validateMeasurementScoreInput(errs, "residual_impact", r.ResidualImpact)
	validateMeasurementScoreInput(errs, "residual_probability", r.ResidualProbability)
	if r.ConfidenceLevel != nil && validate.Enum(*r.ConfidenceLevel, allowedConfidenceLevels) != nil {
		addValidationError(errs, "confidence_level", "confidence_level is invalid")
	}
	if r.Detectability != nil && validate.Enum(*r.Detectability, allowedDetectability) != nil {
		addValidationError(errs, "detectability", "detectability is invalid")
	}

	return validationResult(errs)
}

func (r UpdateRequest) Validate() (map[string][]string, error) {
	errs := make(map[string][]string)

	validateMeasurementScoreInput(errs, "inherent_impact", r.InherentImpact)
	validateMeasurementScoreInput(errs, "inherent_probability", r.InherentProbability)
	validateMeasurementScoreInput(errs, "residual_impact", r.ResidualImpact)
	validateMeasurementScoreInput(errs, "residual_probability", r.ResidualProbability)
	if r.ConfidenceLevel != nil && validate.Enum(*r.ConfidenceLevel, allowedConfidenceLevels) != nil {
		addValidationError(errs, "confidence_level", "confidence_level is invalid")
	}
	if r.Detectability != nil && validate.Enum(*r.Detectability, allowedDetectability) != nil {
		addValidationError(errs, "detectability", "detectability is invalid")
	}

	return validationResult(errs)
}

func validateMeasurementScoreInput(errs map[string][]string, field string, value *int) {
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
