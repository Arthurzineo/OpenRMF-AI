package projects

import (
	"time"

	"github.com/google/uuid"
)

const timestampLayout = time.RFC3339

type CreateRequest struct {
	Name                        string  `json:"name"`
	Description                 *string `json:"description"`
	OwnerUserID                 *string `json:"owner_user_id"`
	Department                  *string `json:"department"`
	AIType                      string  `json:"ai_type"`
	ModelName                   *string `json:"model_name"`
	Provider                    *string `json:"provider"`
	Purpose                     *string `json:"purpose"`
	InputData                   *string `json:"input_data"`
	OutputData                  *string `json:"output_data"`
	AffectedUsers               *string `json:"affected_users"`
	Environment                 *string `json:"environment"`
	Status                      string  `json:"status"`
	Criticality                 *string `json:"criticality"`
	RetirementCommunicationPlan *string `json:"retirement_communication_plan"`
	RetirementRollbackPlan      *string `json:"retirement_rollback_plan"`
	RetirementRetentionPlan     *string `json:"retirement_retention_plan"`
}

type UpdateRequest struct {
	Name                        *string `json:"name"`
	Description                 *string `json:"description"`
	OwnerUserID                 *string `json:"owner_user_id"`
	Department                  *string `json:"department"`
	AIType                      *string `json:"ai_type"`
	ModelName                   *string `json:"model_name"`
	Provider                    *string `json:"provider"`
	Purpose                     *string `json:"purpose"`
	InputData                   *string `json:"input_data"`
	OutputData                  *string `json:"output_data"`
	AffectedUsers               *string `json:"affected_users"`
	Environment                 *string `json:"environment"`
	Status                      *string `json:"status"`
	Criticality                 *string `json:"criticality"`
	RetirementCommunicationPlan *string `json:"retirement_communication_plan"`
	RetirementRollbackPlan      *string `json:"retirement_rollback_plan"`
	RetirementRetentionPlan     *string `json:"retirement_retention_plan"`
}

type Response struct {
	ID                          uuid.UUID  `json:"id"`
	OrganizationID              uuid.UUID  `json:"organization_id"`
	Name                        string     `json:"name"`
	Description                 *string    `json:"description"`
	OwnerUserID                 *uuid.UUID `json:"owner_user_id"`
	Department                  *string    `json:"department"`
	AIType                      string     `json:"ai_type"`
	ModelName                   *string    `json:"model_name"`
	Provider                    *string    `json:"provider"`
	Purpose                     *string    `json:"purpose"`
	InputData                   *string    `json:"input_data"`
	OutputData                  *string    `json:"output_data"`
	AffectedUsers               *string    `json:"affected_users"`
	Environment                 *string    `json:"environment"`
	Status                      string     `json:"status"`
	Criticality                 *string    `json:"criticality"`
	RetirementCommunicationPlan *string    `json:"retirement_communication_plan"`
	RetirementRollbackPlan      *string    `json:"retirement_rollback_plan"`
	RetirementRetentionPlan     *string    `json:"retirement_retention_plan"`
	RetirementApprovedBy        *uuid.UUID `json:"retirement_approved_by"`
	RetirementApprovedAt        *string    `json:"retirement_approved_at"`
	RetirementExecutedBy        *uuid.UUID `json:"retirement_executed_by"`
	RetirementExecutedAt        *string    `json:"retirement_executed_at"`
	CreatedAt                   string     `json:"created_at"`
	UpdatedAt                   string     `json:"updated_at"`
}

type SummaryResponse struct {
	Project          Response       `json:"project"`
	RisksCount       int            `json:"risks_count"`
	RisksBySeverity  map[string]int `json:"risks_by_severity"`
	OpenActions      int            `json:"open_actions"`
	HasMapAssessment bool           `json:"has_map_assessment"`
	LastUpdated      string         `json:"last_updated"`
}

func ToResponse(p *AIProject) Response {
	if p == nil {
		return Response{}
	}

	return Response{
		ID:                          p.ID,
		OrganizationID:              p.OrganizationID,
		Name:                        p.Name,
		Description:                 p.Description,
		OwnerUserID:                 p.OwnerUserID,
		Department:                  p.Department,
		AIType:                      string(p.AIType),
		ModelName:                   p.ModelName,
		Provider:                    p.Provider,
		Purpose:                     p.Purpose,
		InputData:                   p.InputData,
		OutputData:                  p.OutputData,
		AffectedUsers:               p.AffectedUsers,
		Environment:                 environmentString(p.Environment),
		Status:                      string(p.Status),
		Criticality:                 criticalityString(p.Criticality),
		RetirementCommunicationPlan: p.RetirementCommunicationPlan,
		RetirementRollbackPlan:      p.RetirementRollbackPlan,
		RetirementRetentionPlan:     p.RetirementRetentionPlan,
		RetirementApprovedBy:        p.RetirementApprovedBy,
		RetirementApprovedAt:        formatOptionalProjectTime(p.RetirementApprovedAt),
		RetirementExecutedBy:        p.RetirementExecutedBy,
		RetirementExecutedAt:        formatOptionalProjectTime(p.RetirementExecutedAt),
		CreatedAt:                   p.CreatedAt.Format(timestampLayout),
		UpdatedAt:                   p.UpdatedAt.Format(timestampLayout),
	}
}

func formatOptionalProjectTime(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := value.UTC().Format(timestampLayout)
	return &formatted
}

func ToSummaryResponse(result SummaryResult) SummaryResponse {
	project := ToResponse(result.Project)
	return SummaryResponse{
		Project:          project,
		RisksCount:       result.RisksCount,
		RisksBySeverity:  normalizeSeverityCounts(result.RisksBySeverity),
		OpenActions:      result.OpenActions,
		HasMapAssessment: result.HasMapAssessment,
		LastUpdated:      project.UpdatedAt,
	}
}

func normalizeSeverityCounts(value map[string]int) map[string]int {
	result := emptySeverityCounts()
	for key, count := range value {
		result[key] = count
	}
	return result
}

func environmentString(value *Environment) *string {
	if value == nil {
		return nil
	}
	result := string(*value)
	return &result
}

func criticalityString(value *Criticality) *string {
	if value == nil {
		return nil
	}
	result := string(*value)
	return &result
}
