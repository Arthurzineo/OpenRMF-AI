package governance

import (
	"time"

	"github.com/google/uuid"
)

const timestampLayout = time.RFC3339

type CreateRequest struct {
	SeverityLimit    *int       `json:"severity_limit"`
	Type             string     `json:"type"`
	Title            string     `json:"title"`
	Description      *string    `json:"description"`
	Status           string     `json:"status"`
	MaturityLevel    *int       `json:"maturity_level"`
	OwnerUserID      *uuid.UUID `json:"owner_user_id"`
	LastReviewAt     *string    `json:"last_review_at"`
	NextReviewAt     *string    `json:"next_review_at"`
	EvidenceRequired *bool      `json:"evidence_required"`
}

type UpdateRequest struct {
	SeverityLimit    *int       `json:"severity_limit"`
	Title            *string    `json:"title"`
	Description      *string    `json:"description"`
	Status           *string    `json:"status"`
	MaturityLevel    *int       `json:"maturity_level"`
	OwnerUserID      *uuid.UUID `json:"owner_user_id"`
	LastReviewAt     *string    `json:"last_review_at"`
	NextReviewAt     *string    `json:"next_review_at"`
	EvidenceRequired *bool      `json:"evidence_required"`
	Type             *string    `json:"type"`
}

type Response struct {
	SeverityLimit    int        `json:"severity_limit,omitempty"`
	ID               uuid.UUID  `json:"id"`
	OrganizationID   uuid.UUID  `json:"organization_id"`
	Type             string     `json:"type"`
	Title            string     `json:"title"`
	Description      *string    `json:"description"`
	Status           string     `json:"status"`
	MaturityLevel    *int       `json:"maturity_level"`
	OwnerUserID      *uuid.UUID `json:"owner_user_id"`
	LastReviewAt     *string    `json:"last_review_at"`
	NextReviewAt     *string    `json:"next_review_at"`
	EvidenceRequired bool       `json:"evidence_required"`
	CreatedAt        string     `json:"created_at"`
	UpdatedAt        string     `json:"updated_at"`
}

func ToResponse(g *GovernanceItem) Response {
	if g == nil {
		return Response{}
	}

	var lastReviewAt *string
	if g.LastReviewAt != nil {
		value := g.LastReviewAt.UTC().Format(timestampLayout)
		lastReviewAt = &value
	}

	var nextReviewAt *string
	if g.NextReviewAt != nil {
		value := g.NextReviewAt.UTC().Format(timestampLayout)
		nextReviewAt = &value
	}

	return Response{
		ID:               g.ID,
		OrganizationID:   g.OrganizationID,
		Type:             string(g.Type),
		Title:            g.Title,
		Description:      g.Description,
		Status:           string(g.Status),
		SeverityLimit:    g.SeverityLimit,
		MaturityLevel:    g.MaturityLevel,
		OwnerUserID:      g.OwnerUserID,
		LastReviewAt:     lastReviewAt,
		NextReviewAt:     nextReviewAt,
		EvidenceRequired: g.EvidenceRequired,
		CreatedAt:        g.CreatedAt.UTC().Format(timestampLayout),
		UpdatedAt:        g.UpdatedAt.UTC().Format(timestampLayout),
	}
}
