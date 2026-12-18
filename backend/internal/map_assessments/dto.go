package map_assessments

import (
	"time"

	"github.com/google/uuid"
)

const timestampLayout = time.RFC3339

type CreateRequest struct {
	Purpose                 *string `json:"purpose"`
	ContextOfUse            *string `json:"context_of_use"`
	ExpectedBenefits        *string `json:"expected_benefits"`
	NonAIAlternatives       *string `json:"non_ai_alternatives"`
	DirectUsers             *string `json:"direct_users"`
	IndirectlyAffectedUsers *string `json:"indirectly_affected_users"`
	InternalStakeholders    *string `json:"internal_stakeholders"`
	ExternalStakeholders    *string `json:"external_stakeholders"`
	InputDataDescription    *string `json:"input_data_description"`
	OutputDataDescription   *string `json:"output_data_description"`
	PersonalData            *bool   `json:"personal_data"`
	SensitiveData           *bool   `json:"sensitive_data"`
	ExternalDependencies    *string `json:"external_dependencies"`
	Vendors                 *string `json:"vendors"`
	Integrations            *string `json:"integrations"`
	KnownLimitations        *string `json:"known_limitations"`
	MisuseScenarios         *string `json:"misuse_scenarios"`
	PotentialImpacts        *string `json:"potential_impacts"`
	HumanOversight          *string `json:"human_oversight"`
	DocumentationStatus     *string `json:"documentation_status"`
	Status                  string  `json:"status"`
}

type UpdateRequest struct {
	Purpose                 *string `json:"purpose"`
	ContextOfUse            *string `json:"context_of_use"`
	ExpectedBenefits        *string `json:"expected_benefits"`
	NonAIAlternatives       *string `json:"non_ai_alternatives"`
	DirectUsers             *string `json:"direct_users"`
	IndirectlyAffectedUsers *string `json:"indirectly_affected_users"`
	InternalStakeholders    *string `json:"internal_stakeholders"`
	ExternalStakeholders    *string `json:"external_stakeholders"`
	InputDataDescription    *string `json:"input_data_description"`
	OutputDataDescription   *string `json:"output_data_description"`
	PersonalData            *bool   `json:"personal_data"`
	SensitiveData           *bool   `json:"sensitive_data"`
	ExternalDependencies    *string `json:"external_dependencies"`
	Vendors                 *string `json:"vendors"`
	Integrations            *string `json:"integrations"`
	KnownLimitations        *string `json:"known_limitations"`
	MisuseScenarios         *string `json:"misuse_scenarios"`
	PotentialImpacts        *string `json:"potential_impacts"`
	HumanOversight          *string `json:"human_oversight"`
	DocumentationStatus     *string `json:"documentation_status"`
	Status                  *string `json:"status"`
}

type Response struct {
	ID                      uuid.UUID `json:"id"`
	OrganizationID          uuid.UUID `json:"organization_id"`
	ProjectID               uuid.UUID `json:"project_id"`
	Purpose                 *string   `json:"purpose"`
	ContextOfUse            *string   `json:"context_of_use"`
	ExpectedBenefits        *string   `json:"expected_benefits"`
	NonAIAlternatives       *string   `json:"non_ai_alternatives"`
	DirectUsers             *string   `json:"direct_users"`
	IndirectlyAffectedUsers *string   `json:"indirectly_affected_users"`
	InternalStakeholders    *string   `json:"internal_stakeholders"`
	ExternalStakeholders    *string   `json:"external_stakeholders"`
	InputDataDescription    *string   `json:"input_data_description"`
	OutputDataDescription   *string   `json:"output_data_description"`
	PersonalData            bool      `json:"personal_data"`
	SensitiveData           bool      `json:"sensitive_data"`
	ExternalDependencies    *string   `json:"external_dependencies"`
	Vendors                 *string   `json:"vendors"`
	Integrations            *string   `json:"integrations"`
	KnownLimitations        *string   `json:"known_limitations"`
	MisuseScenarios         *string   `json:"misuse_scenarios"`
	PotentialImpacts        *string   `json:"potential_impacts"`
	HumanOversight          *string   `json:"human_oversight"`
	DocumentationStatus     *string   `json:"documentation_status"`
	Status                  string    `json:"status"`
	CreatedAt               string    `json:"created_at"`
	UpdatedAt               string    `json:"updated_at"`
}

func ToResponse(m *MapAssessment) Response {
	if m == nil {
		return Response{}
	}

	return Response{
		ID:                      m.ID,
		OrganizationID:          m.OrganizationID,
		ProjectID:               m.ProjectID,
		Purpose:                 m.Purpose,
		ContextOfUse:            m.ContextOfUse,
		ExpectedBenefits:        m.ExpectedBenefits,
		NonAIAlternatives:       m.NonAIAlternatives,
		DirectUsers:             m.DirectUsers,
		IndirectlyAffectedUsers: m.IndirectlyAffectedUsers,
		InternalStakeholders:    m.InternalStakeholders,
		ExternalStakeholders:    m.ExternalStakeholders,
		InputDataDescription:    m.InputDataDescription,
		OutputDataDescription:   m.OutputDataDescription,
		PersonalData:            m.PersonalData,
		SensitiveData:           m.SensitiveData,
		ExternalDependencies:    m.ExternalDependencies,
		Vendors:                 m.Vendors,
		Integrations:            m.Integrations,
		KnownLimitations:        m.KnownLimitations,
		MisuseScenarios:         m.MisuseScenarios,
		PotentialImpacts:        m.PotentialImpacts,
		HumanOversight:          m.HumanOversight,
		DocumentationStatus:     m.DocumentationStatus,
		Status:                  string(m.Status),
		CreatedAt:               m.CreatedAt.Format(timestampLayout),
		UpdatedAt:               m.UpdatedAt.Format(timestampLayout),
	}
}
