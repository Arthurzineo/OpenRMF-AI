package reports

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

const timestampLayout = time.RFC3339

type GenerateRequest struct {
	Type    string         `json:"type"`
	Title   string         `json:"title"`
	Filters map[string]any `json:"filters"`
}

type GenerateResponse struct {
	ID        uuid.UUID `json:"id"`
	Type      string    `json:"type"`
	Title     string    `json:"title"`
	CreatedAt string    `json:"created_at"`
}

type SummaryResponse struct {
	ID          uuid.UUID  `json:"id"`
	Type        string     `json:"type"`
	Name        string     `json:"name"`
	GeneratedBy *uuid.UUID `json:"generated_by,omitempty"`
	GeneratedAt string     `json:"generated_at"`
}

type DetailResponse struct {
	ID             uuid.UUID       `json:"id"`
	OrganizationID uuid.UUID       `json:"organization_id"`
	Type           string          `json:"type"`
	Name           string          `json:"name"`
	Description    *string         `json:"description,omitempty"`
	Parameters     json.RawMessage `json:"parameters"`
	Content        json.RawMessage `json:"content"`
	GeneratedBy    *uuid.UUID      `json:"generated_by,omitempty"`
	GeneratedAt    string          `json:"generated_at"`
	CreatedAt      string          `json:"created_at"`
	UpdatedAt      string          `json:"updated_at"`
}

func (r GenerateRequest) Validate() (map[string][]string, error) {
	errs := make(map[string][]string)
	if validate.Enum(r.Type, allowedReportTypes) != nil {
		addValidationError(errs, "type", "type must be one of the supported report types")
	}
	if strings.TrimSpace(r.Title) == "" {
		addValidationError(errs, "title", "title is required")
	}
	return validationResult(errs)
}

func ToGenerateResponse(report *Report) GenerateResponse {
	return GenerateResponse{
		ID:        report.ID,
		Type:      string(report.Type),
		Title:     report.Name,
		CreatedAt: report.CreatedAt.Format(timestampLayout),
	}
}

func ToSummaryResponse(report *Report) SummaryResponse {
	return SummaryResponse{
		ID:          report.ID,
		Type:        string(report.Type),
		Name:        report.Name,
		GeneratedBy: report.GeneratedBy,
		GeneratedAt: report.GeneratedAt.Format(timestampLayout),
	}
}

func ToDetailResponse(report *Report) DetailResponse {
	return DetailResponse{
		ID:             report.ID,
		OrganizationID: report.OrganizationID,
		Type:           string(report.Type),
		Name:           report.Name,
		Description:    report.Description,
		Parameters:     report.Parameters,
		Content:        report.Content,
		GeneratedBy:    report.GeneratedBy,
		GeneratedAt:    report.GeneratedAt.Format(timestampLayout),
		CreatedAt:      report.CreatedAt.Format(timestampLayout),
		UpdatedAt:      report.UpdatedAt.Format(timestampLayout),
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
