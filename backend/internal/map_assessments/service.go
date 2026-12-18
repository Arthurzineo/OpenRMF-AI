package map_assessments

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/projects"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/risks"
)

type projectRepository interface {
	GetByID(ctx context.Context, orgID, id uuid.UUID) (*projects.AIProject, error)
}

type Service struct {
	repo          *Repository
	projectsRepo  projectRepository
	riskGenerator RiskGenerator
}

type RiskGenerator interface {
	CreateForMap(ctx context.Context, orgID uuid.UUID, callerRole auth.Role, callerUserID uuid.UUID, in risks.CreateFromMapInput) (*risks.Risk, map[string][]string, error)
}

func NewService(repo *Repository, projectsRepo *projects.Repository, riskGenerator RiskGenerator) *Service {
	return &Service{repo: repo, projectsRepo: projectsRepo, riskGenerator: riskGenerator}
}

func (s *Service) CreateForProject(ctx context.Context, orgID, projectID uuid.UUID, callerRole auth.Role, callerUserID uuid.UUID, req CreateRequest) (*MapAssessment, map[string][]string, error) {
	if fields, err := req.Validate(); err != nil {
		return nil, fields, err
	}

	project, err := s.projectsRepo.GetByID(ctx, orgID, projectID)
	if err != nil {
		return nil, nil, translateProjectError(err)
	}
	if err := authorizeProjectOwnership(project, callerRole, callerUserID); err != nil {
		return nil, nil, err
	}
	if project.Status == projects.StatusRetired {
		return nil, nil, ErrProjectRetired
	}

	item := &MapAssessment{
		OrganizationID:          orgID,
		ProjectID:               projectID,
		Purpose:                 req.Purpose,
		ContextOfUse:            req.ContextOfUse,
		ExpectedBenefits:        req.ExpectedBenefits,
		NonAIAlternatives:       req.NonAIAlternatives,
		DirectUsers:             req.DirectUsers,
		IndirectlyAffectedUsers: req.IndirectlyAffectedUsers,
		InternalStakeholders:    req.InternalStakeholders,
		ExternalStakeholders:    req.ExternalStakeholders,
		InputDataDescription:    req.InputDataDescription,
		OutputDataDescription:   req.OutputDataDescription,
		PersonalData:            boolValue(req.PersonalData),
		SensitiveData:           boolValue(req.SensitiveData),
		ExternalDependencies:    req.ExternalDependencies,
		Vendors:                 req.Vendors,
		Integrations:            req.Integrations,
		KnownLimitations:        req.KnownLimitations,
		MisuseScenarios:         req.MisuseScenarios,
		PotentialImpacts:        req.PotentialImpacts,
		HumanOversight:          req.HumanOversight,
		DocumentationStatus:     req.DocumentationStatus,
		Status:                  Status(req.Status),
	}

	// POST returns the new active Map. Previous Maps remain available by ID, but
	// are marked replaced and no longer returned by /projects/{project_id}/map.
	created, err := s.repo.CreateReplacingActive(ctx, orgID, projectID, item)
	return created, nil, err
}

func (s *Service) GetActiveForProject(ctx context.Context, orgID, projectID uuid.UUID) (*MapAssessment, error) {
	return s.repo.GetActiveByProject(ctx, orgID, projectID)
}

func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (*MapAssessment, error) {
	return s.repo.GetByID(ctx, orgID, id)
}

func (s *Service) GenerateRisk(ctx context.Context, orgID uuid.UUID, callerRole auth.Role, callerUserID uuid.UUID, item *MapAssessment, req GenerateRiskRequest) (*risks.Risk, map[string][]string, error) {
	project, err := s.projectsRepo.GetByID(ctx, orgID, item.ProjectID)
	if err != nil {
		return nil, nil, translateProjectError(err)
	}
	if project.Status == projects.StatusRetired {
		return nil, nil, ErrProjectRetired
	}
	return s.riskGenerator.CreateForMap(ctx, orgID, callerRole, callerUserID, risks.CreateFromMapInput{
		ProjectID:       item.ProjectID,
		MapAssessmentID: item.ID,
		Title:           req.Title,
		Description:     req.Description,
		Category:        req.Category,
		Cause:           req.Cause,
		Consequence:     req.Consequence,
	})
}

func (s *Service) Update(ctx context.Context, orgID, id uuid.UUID, callerRole auth.Role, callerUserID uuid.UUID, req UpdateRequest) (*MapAssessment, map[string][]string, error) {
	if fields, err := req.Validate(); err != nil {
		return nil, fields, err
	}

	existing, err := s.repo.GetByID(ctx, orgID, id)
	if err != nil {
		return nil, nil, err
	}
	project, err := s.projectsRepo.GetByID(ctx, orgID, existing.ProjectID)
	if err != nil {
		return nil, nil, translateProjectError(err)
	}
	if err := authorizeProjectOwnership(project, callerRole, callerUserID); err != nil {
		return nil, nil, err
	}
	if project.Status == projects.StatusRetired {
		return nil, nil, ErrProjectRetired
	}

	patch := UpdatePatch{
		Purpose:                 req.Purpose,
		ContextOfUse:            req.ContextOfUse,
		ExpectedBenefits:        req.ExpectedBenefits,
		NonAIAlternatives:       req.NonAIAlternatives,
		DirectUsers:             req.DirectUsers,
		IndirectlyAffectedUsers: req.IndirectlyAffectedUsers,
		InternalStakeholders:    req.InternalStakeholders,
		ExternalStakeholders:    req.ExternalStakeholders,
		InputDataDescription:    req.InputDataDescription,
		OutputDataDescription:   req.OutputDataDescription,
		PersonalData:            req.PersonalData,
		SensitiveData:           req.SensitiveData,
		ExternalDependencies:    req.ExternalDependencies,
		Vendors:                 req.Vendors,
		Integrations:            req.Integrations,
		KnownLimitations:        req.KnownLimitations,
		MisuseScenarios:         req.MisuseScenarios,
		PotentialImpacts:        req.PotentialImpacts,
		HumanOversight:          req.HumanOversight,
		DocumentationStatus:     req.DocumentationStatus,
		Status:                  req.Status,
	}

	item, err := s.repo.Update(ctx, orgID, id, patch)
	return item, nil, err
}

func (s *Service) Delete(ctx context.Context, orgID, id uuid.UUID, callerRole auth.Role, callerUserID uuid.UUID) error {
	existing, err := s.repo.GetByID(ctx, orgID, id)
	if err != nil {
		return err
	}
	project, err := s.projectsRepo.GetByID(ctx, orgID, existing.ProjectID)
	if err != nil {
		return translateProjectError(err)
	}
	if err := authorizeProjectOwnership(project, callerRole, callerUserID); err != nil {
		return err
	}
	if project.Status == projects.StatusRetired {
		return ErrProjectRetired
	}
	return s.repo.Delete(ctx, orgID, id)
}

func authorizeProjectOwnership(project *projects.AIProject, callerRole auth.Role, callerUserID uuid.UUID) error {
	if callerRole == auth.RoleAdmin || callerRole == auth.RoleAIGovernanceManager {
		return nil
	}
	if callerRole == auth.RoleProjectOwner && project.OwnerUserID != nil && *project.OwnerUserID == callerUserID {
		return nil
	}
	return ErrForbiddenOwnership
}

func translateProjectError(err error) error {
	if errors.Is(err, projects.ErrNotFound) {
		return ErrNotFound
	}
	return err
}

func boolValue(value *bool) bool {
	return value != nil && *value
}
