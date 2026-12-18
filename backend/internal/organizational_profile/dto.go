package organizational_profile

import "github.com/google/uuid"

const dateLayout = "2006-01-02"

type CreateRequest struct {
	Function         string     `json:"function"`
	Category         *string    `json:"category"`
	Code             *string    `json:"code"`
	Description      *string    `json:"description"`
	Title            string     `json:"title"`
	CurrentLevel     *int       `json:"current_level"`
	TargetLevel      *int       `json:"target_level"`
	Priority         *string    `json:"priority"`
	PlanNotes        *string    `json:"plan_notes"`
	OwnerUserID      *uuid.UUID `json:"owner_user_id"`
	DueDate          *string    `json:"due_date"`
	Status           *string    `json:"status"`
	EvidenceRequired *bool      `json:"evidence_required"`
}

type UpdateRequest struct {
	Title            *string    `json:"title"`
	Category         *string    `json:"category"`
	Code             *string    `json:"code"`
	Description      *string    `json:"description"`
	CurrentLevel     *int       `json:"current_level"`
	TargetLevel      *int       `json:"target_level"`
	Priority         *string    `json:"priority"`
	PlanNotes        *string    `json:"plan_notes"`
	OwnerUserID      *uuid.UUID `json:"owner_user_id"`
	DueDate          *string    `json:"due_date"`
	Status           *string    `json:"status"`
	EvidenceRequired *bool      `json:"evidence_required"`
}

type ClearPlanRequest struct {
	DeleteEvidences bool `json:"delete_evidences"`
}

type ListRequest struct {
	Function *string
	Status   *string
	Priority *string
}

type Response struct {
	ID               uuid.UUID  `json:"id"`
	OrganizationID   uuid.UUID  `json:"organization_id"`
	Function         string     `json:"function"`
	Category         *string    `json:"category"`
	Code             *string    `json:"code"`
	Title            string     `json:"title"`
	Description      *string    `json:"description"`
	CurrentLevel     *int       `json:"current_level"`
	TargetLevel      *int       `json:"target_level"`
	Priority         *string    `json:"priority"`
	PlanNotes        *string    `json:"plan_notes"`
	OwnerUserID      *uuid.UUID `json:"owner_user_id"`
	DueDate          *string    `json:"due_date"`
	Status           *string    `json:"status"`
	EvidenceRequired bool       `json:"evidence_required"`
	CreatedAt        string     `json:"created_at"`
	UpdatedAt        string     `json:"updated_at"`
}

func ToResponse(p *ProfileItem) Response {
	if p == nil {
		return Response{}
	}

	var priority *string
	if p.Priority != nil {
		value := string(*p.Priority)
		priority = &value
	}

	var dueDate *string
	if p.DueDate != nil {
		value := p.DueDate.Format(dateLayout)
		dueDate = &value
	}

	var status *string
	if p.Status != nil {
		value := string(*p.Status)
		status = &value
	}

	return Response{
		ID:               p.ID,
		OrganizationID:   p.OrganizationID,
		Function:         string(p.Function),
		Category:         p.Category,
		Code:             p.Code,
		Title:            p.Title,
		Description:      p.Description,
		CurrentLevel:     p.CurrentLevel,
		TargetLevel:      p.TargetLevel,
		Priority:         priority,
		PlanNotes:        p.PlanNotes,
		OwnerUserID:      p.OwnerUserID,
		DueDate:          dueDate,
		Status:           status,
		EvidenceRequired: p.EvidenceRequired,
		CreatedAt:        p.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
		UpdatedAt:        p.UpdatedAt.Format("2006-01-02T15:04:05Z07:00"),
	}
}
