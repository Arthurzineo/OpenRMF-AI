package evidences

import (
	"strings"
	"time"

	"github.com/google/uuid"
)

const timestampLayout = time.RFC3339

type CreateRequest struct {
	RelatedEntityType string     `json:"related_entity_type"`
	RelatedEntityID   uuid.UUID  `json:"related_entity_id"`
	EvidenceType      string     `json:"evidence_type"`
	FilePath          *string    `json:"file_path"`
	FileName          *string    `json:"file_name"`
	MimeType          *string    `json:"mime_type"`
	FileSizeBytes     *int64     `json:"file_size_bytes"`
	URL               *string    `json:"url"`
	Description       *string    `json:"description"`
	ValidUntil        *time.Time `json:"valid_until"`
	ReviewStatus      *string    `json:"review_status"`
	UploadedBy        *uuid.UUID `json:"uploaded_by"`
}

type CreateJSONRequest struct {
	RelatedEntityType string    `json:"related_entity_type"`
	RelatedEntityID   uuid.UUID `json:"related_entity_id"`
	Name              string    `json:"name"`
	Description       *string   `json:"description"`
	EvidenceType      string    `json:"evidence_type"`
	URL               string    `json:"url"`
	ValidUntil        string    `json:"valid_until"`
}

func (r CreateJSONRequest) ToCreateRequest() CreateRequest {
	req := CreateRequest{
		RelatedEntityType: r.RelatedEntityType,
		RelatedEntityID:   r.RelatedEntityID,
		EvidenceType:      r.EvidenceType,
		URL:               stringPointer(r.URL),
		Description:       r.Description,
	}
	if strings.TrimSpace(r.ValidUntil) != "" {
		if validUntil, err := time.Parse(dateLayout, r.ValidUntil); err == nil {
			req.ValidUntil = &validUntil
		}
	}
	if r.Name != "" {
		req.FileName = stringPointer(r.Name)
	}
	return req
}

type UpdateRequest struct {
	EvidenceType  *string    `json:"evidence_type"`
	FilePath      *string    `json:"file_path"`
	FileName      *string    `json:"file_name"`
	MimeType      *string    `json:"mime_type"`
	FileSizeBytes *int64     `json:"file_size_bytes"`
	URL           *string    `json:"url"`
	Description   *string    `json:"description"`
	ReviewStatus  *string    `json:"review_status"`
	ReviewedBy    *uuid.UUID `json:"reviewed_by"`
	ReviewedAt    *string    `json:"reviewed_at"`
}

type Response struct {
	ID                uuid.UUID  `json:"id"`
	OrganizationID    uuid.UUID  `json:"organization_id"`
	RelatedEntityType string     `json:"related_entity_type"`
	RelatedEntityID   uuid.UUID  `json:"related_entity_id"`
	RelatedEntityName *string    `json:"related_entity_name,omitempty"`
	EvidenceType      string     `json:"evidence_type"`
	FileName          *string    `json:"file_name"`
	MimeType          *string    `json:"mime_type"`
	FileSizeBytes     *int64     `json:"file_size_bytes"`
	URL               *string    `json:"url"`
	Description       *string    `json:"description"`
	ValidUntil        *string    `json:"valid_until"`
	ReviewStatus      string     `json:"review_status"`
	UploadedBy        *uuid.UUID `json:"uploaded_by"`
	ReviewedBy        *uuid.UUID `json:"reviewed_by"`
	ReviewedAt        *string    `json:"reviewed_at"`
	CreatedAt         string     `json:"created_at"`
	UpdatedAt         string     `json:"updated_at"`
}

func ToResponse(e *Evidence) Response {
	if e == nil {
		return Response{}
	}

	response := Response{
		ID:                e.ID,
		OrganizationID:    e.OrganizationID,
		RelatedEntityType: string(e.RelatedEntityType),
		RelatedEntityID:   e.RelatedEntityID,
		RelatedEntityName: e.RelatedEntityName,
		EvidenceType:      string(e.EvidenceType),
		FileName:          e.FileName,
		MimeType:          e.MimeType,
		FileSizeBytes:     e.FileSizeBytes,
		URL:               e.URL,
		Description:       e.Description,
		ReviewStatus:      string(e.ReviewStatus),
		UploadedBy:        e.UploadedBy,
		ReviewedBy:        e.ReviewedBy,
		ReviewedAt:        timestampString(e.ReviewedAt),
		CreatedAt:         e.CreatedAt.Format(timestampLayout),
		UpdatedAt:         e.UpdatedAt.Format(timestampLayout),
	}
	if e.ValidUntil != nil {
		validUntil := e.ValidUntil.Format(dateLayout)
		response.ValidUntil = &validUntil
	}
	return response
}

func timestampString(value *time.Time) *string {
	if value == nil {
		return nil
	}
	result := value.Format(timestampLayout)
	return &result
}

func stringPointer(value string) *string {
	return &value
}
