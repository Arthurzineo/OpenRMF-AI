package evidences

import (
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

var (
	allowedRelatedEntityTypes = []string{string(RelatedEntityTypeProfileItem), string(RelatedEntityTypeGovernanceItem), string(RelatedEntityTypeProject), string(RelatedEntityTypeMapAssessment), string(RelatedEntityTypeRisk), string(RelatedEntityTypeRiskMeasurement), string(RelatedEntityTypeManagementAction), string(RelatedEntityTypeReport)}
	allowedEvidenceTypes      = []string{string(EvidenceTypeDocument), string(EvidenceTypeLink), string(EvidenceTypeScreenshot), string(EvidenceTypeLog), string(EvidenceTypeReport), string(EvidenceTypePolicy), string(EvidenceTypeTestRecord), string(EvidenceTypeApprovalRecord), string(EvidenceTypeMeetingNote), string(EvidenceTypeOther)}
	allowedReviewStatuses     = []string{string(ReviewStatusPending), string(ReviewStatusApproved), string(ReviewStatusRejected), string(ReviewStatusExpired)}
)

func (r *CreateRequest) Validate() (map[string][]string, error) {
	if r.ReviewStatus == nil || strings.TrimSpace(*r.ReviewStatus) == "" {
		value := string(ReviewStatusPending)
		r.ReviewStatus = &value
	}

	errs := make(map[string][]string)
	if validate.Enum(r.RelatedEntityType, allowedRelatedEntityTypes) != nil {
		addValidationError(errs, "related_entity_type", "related_entity_type is invalid")
	}
	if r.RelatedEntityID == uuid.Nil {
		addValidationError(errs, "related_entity_id", "related_entity_id is required")
	}
	if validate.Enum(r.EvidenceType, allowedEvidenceTypes) != nil {
		addValidationError(errs, "evidence_type", "evidence_type is invalid")
	}
	if isBlankString(r.FileName) {
		addValidationError(errs, "name", "name is required")
	}
	validateFileOrURL(errs, r.FilePath, r.URL)
	if validate.Enum(*r.ReviewStatus, allowedReviewStatuses) != nil {
		addValidationError(errs, "review_status", "review_status is invalid")
	}

	return validationResult(errs)
}

func (r UpdateRequest) Validate() (map[string][]string, error) {
	errs := make(map[string][]string)

	if r.EvidenceType != nil && validate.Enum(*r.EvidenceType, allowedEvidenceTypes) != nil {
		addValidationError(errs, "evidence_type", "evidence_type is invalid")
	}
	if r.FilePath != nil || r.URL != nil {
		validateFileOrURL(errs, r.FilePath, r.URL)
	}
	if r.ReviewStatus != nil && validate.Enum(*r.ReviewStatus, allowedReviewStatuses) != nil {
		addValidationError(errs, "review_status", "review_status is invalid")
	}
	if r.ReviewedAt != nil {
		if _, err := time.Parse(timestampLayout, *r.ReviewedAt); err != nil {
			addValidationError(errs, "reviewed_at", "reviewed_at must use RFC3339")
		}
	}

	return validationResult(errs)
}

func validateFileOrURL(errs map[string][]string, filePath, url *string) {
	if isBlankString(filePath) && isBlankString(url) {
		addValidationError(errs, "file_path", "file_path or url is required")
		addValidationError(errs, "url", "file_path or url is required")
	}
}

func validateEvidenceURL(value *string) (*string, map[string][]string, error) {
	if isBlankString(value) {
		return nil, map[string][]string{"url": {"url is required"}}, ErrFileOrURLRequired
	}

	trimmed := strings.TrimSpace(*value)
	parsed, err := url.Parse(trimmed)
	if err != nil || !parsed.IsAbs() {
		return nil, map[string][]string{"url": {"url is invalid"}}, ErrInvalidURL
	}
	if !strings.EqualFold(parsed.Scheme, "http") && !strings.EqualFold(parsed.Scheme, "https") {
		return nil, map[string][]string{"url": {"url scheme must be http or https"}}, ErrInvalidURLScheme
	}
	if parsed.Host == "" {
		return nil, map[string][]string{"url": {"url is invalid"}}, ErrInvalidURL
	}

	return &trimmed, nil, nil
}

func isBlankString(value *string) bool {
	return value == nil || strings.TrimSpace(*value) == ""
}

func addValidationError(errs map[string][]string, field, message string) {
	errs[field] = append(errs[field], message)
}

func validationResult(errs map[string][]string) (map[string][]string, error) {
	if len(errs) == 0 {
		return nil, nil
	}
	if hasOnlyFileOrURLRequired(errs) {
		return errs, ErrFileOrURLRequired
	}
	return errs, ErrInvalid
}

func hasOnlyFileOrURLRequired(errs map[string][]string) bool {
	if len(errs) != 2 {
		return false
	}
	for _, field := range []string{"file_path", "url"} {
		messages, ok := errs[field]
		if !ok || len(messages) != 1 || messages[0] != "file_path or url is required" {
			return false
		}
	}
	return true
}

func IsValidationError(err error) bool {
	return errors.Is(err, ErrInvalid) || errors.Is(err, ErrFileOrURLRequired)
}
