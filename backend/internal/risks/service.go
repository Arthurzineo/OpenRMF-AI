package risks

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/evidences"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/owners"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/projects"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

const (
	defaultPage     = 1
	defaultPageSize = 20
	maxPageSize     = 100

	defaultRiskSort  = "created_at"
	defaultRiskOrder = "desc"
)

var acceptedRiskSortColumns = map[string]string{
	"created_at": "created_at",
	"updated_at": "updated_at",
	"severity":   "severity",
	"title":      "title",
}

var acceptedRiskOrders = map[string]string{
	"asc":  "ASC",
	"desc": "DESC",
}

type Service struct {
	repo         riskRepository
	projectsRepo projectRepository
	mapRepo      MapAssessmentLookup
	members      owners.MemberLookup
	pool         txBeginner
	evidences    evidenceRepository
}

type Dependencies struct {
	Repo         riskRepository
	ProjectsRepo projectRepository
	MapRepo      MapAssessmentLookup
	Members      owners.MemberLookup
	Pool         txBeginner
	Evidences    evidenceRepository
}

type riskRepository interface {
	Create(ctx context.Context, item *Risk) (*Risk, error)
	List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*Risk, int, error)
	GetByID(ctx context.Context, orgID, id uuid.UUID) (*Risk, error)
	Update(ctx context.Context, orgID, id uuid.UUID, patch UpdatePatch) (*Risk, error)
	Delete(ctx context.Context, orgID, id uuid.UUID) error
	Stats(ctx context.Context, orgID uuid.UUID) (StatsResult, error)
}

type transactionalRiskRepository interface {
	DeleteInTx(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) error
}

type evidenceRepository interface {
	DeleteByRelatedEntity(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, relatedType evidences.RelatedEntityType, relatedID uuid.UUID) (int64, error)
}

type projectRepository interface {
	GetByID(ctx context.Context, orgID, id uuid.UUID) (*projects.AIProject, error)
}

type MapAssessmentReference struct {
	ID        uuid.UUID
	ProjectID uuid.UUID
}

type MapAssessmentLookup interface {
	GetByID(ctx context.Context, orgID, id uuid.UUID) (MapAssessmentReference, error)
}

var ErrRelatedResourceNotFound = errors.New("related resource not found")
var errTransactionalDeleteUnavailable = errors.New("transactional delete dependencies unavailable")

type txBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

func NewService(deps Dependencies) *Service {
	return &Service{
		repo:         deps.Repo,
		projectsRepo: deps.ProjectsRepo,
		mapRepo:      deps.MapRepo,
		members:      deps.Members,
		pool:         deps.Pool,
		evidences:    deps.Evidences,
	}
}

func (s *Service) Create(ctx context.Context, orgID uuid.UUID, _ auth.Role, callerUserID uuid.UUID, req CreateRequest) (*Risk, map[string][]string, error) {
	if fields, err := req.Validate(); err != nil {
		return nil, fields, err
	}
	if fields, err := s.validateRelatedEntities(ctx, orgID, req.ProjectID, req.MapAssessmentID); err != nil {
		return nil, fields, err
	}
	if fields, err := owners.ValidateOwnerUserID(ctx, s.members, orgID, req.OwnerUserID); err != nil {
		return nil, fields, translateOwnerValidationError(err)
	}

	item := &Risk{
		OrganizationID:    orgID,
		ProjectID:         req.ProjectID,
		MapAssessmentID:   req.MapAssessmentID,
		Title:             req.Title,
		Description:       req.Description,
		Source:            Source(req.Source),
		Category:          Category(req.Category),
		Cause:             req.Cause,
		Consequence:       req.Consequence,
		Impact:            req.Impact,
		Probability:       req.Probability,
		Severity:          computeSeverityPointer(req.Impact, req.Probability),
		OwnerUserID:       req.OwnerUserID,
		Status:            Status(*req.Status),
		TreatmentDecision: treatmentDecisionPointer(req.TreatmentDecision),
	}

	if callerUserID != uuid.Nil {
		ctx = auth.WithUserID(ctx, callerUserID)
	}
	created, err := s.repo.Create(ctx, item)
	if err != nil {
		return nil, nil, err
	}
	return created, nil, nil
}

func (s *Service) CreateForMap(ctx context.Context, orgID uuid.UUID, callerRole auth.Role, callerUserID uuid.UUID, in CreateFromMapInput) (*Risk, map[string][]string, error) {
	description := in.Description
	cause := in.Cause
	consequence := in.Consequence
	source := string(SourceMap)
	status := string(StatusNew)
	ownerUserID := callerUserID

	return s.Create(ctx, orgID, callerRole, callerUserID, CreateRequest{
		ProjectID:       &in.ProjectID,
		MapAssessmentID: &in.MapAssessmentID,
		Title:           in.Title,
		Description:     &description,
		Source:          source,
		Category:        in.Category,
		Cause:           &cause,
		Consequence:     &consequence,
		OwnerUserID:     &ownerUserID,
		Status:          &status,
	})
}

func (s *Service) List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*Risk, int, error) {
	filters = normalizeListFilterValues(filters)
	if _, err := ValidateListFilters(&filters); err != nil {
		return nil, 0, err
	}

	filters.Sort = normalizeRiskSort(filters.Sort)
	filters.Order = normalizeRiskOrder(filters.Order)
	filters.Page = normalizePage(filters.Page)
	filters.PageSize = normalizePageSize(filters.PageSize)
	return s.repo.List(ctx, orgID, filters)
}

func (s *Service) ListForProject(ctx context.Context, orgID, projectID uuid.UUID, filters ListFilters) ([]*Risk, int, error) {
	filters = normalizeListFilterValues(filters)
	if filters.ProjectID != nil {
		return nil, 0, ErrInvalid
	}
	if _, err := ValidateListFilters(&filters); err != nil {
		return nil, 0, err
	}

	if _, err := s.projectsRepo.GetByID(ctx, orgID, projectID); err != nil {
		return nil, 0, translateProjectError(err)
	}

	filters.Sort = normalizeRiskSort(filters.Sort)
	filters.Order = normalizeRiskOrder(filters.Order)
	filters.Page = normalizePage(filters.Page)
	filters.PageSize = normalizePageSize(filters.PageSize)
	filters.ProjectID = &projectID
	return s.repo.List(ctx, orgID, filters)
}

func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (*Risk, error) {
	return s.repo.GetByID(ctx, orgID, id)
}

func (s *Service) Update(ctx context.Context, orgID, id uuid.UUID, _ auth.Role, callerUserID uuid.UUID, req UpdateRequest) (*Risk, map[string][]string, error) {
	if fields, err := req.Validate(); err != nil {
		return nil, fields, err
	}

	existing, err := s.repo.GetByID(ctx, orgID, id)
	if err != nil {
		return nil, nil, err
	}
	if fields, err := s.validateRelatedEntities(ctx, orgID, req.ProjectID, req.MapAssessmentID); err != nil {
		return nil, fields, err
	}
	if fields, err := owners.ValidateOwnerUserID(ctx, s.members, orgID, req.OwnerUserID); err != nil {
		return nil, fields, translateOwnerValidationError(err)
	}

	patch := UpdatePatch{
		ProjectID:         req.ProjectID,
		MapAssessmentID:   req.MapAssessmentID,
		Title:             req.Title,
		Description:       req.Description,
		Source:            req.Source,
		Category:          req.Category,
		Cause:             req.Cause,
		Consequence:       req.Consequence,
		Impact:            req.Impact,
		Probability:       req.Probability,
		OwnerUserID:       req.OwnerUserID,
		Status:            req.Status,
		TreatmentDecision: req.TreatmentDecision,
	}
	patch.Severity = computeSeverityPointer(effectiveInt(req.Impact, existing.Impact), effectiveInt(req.Probability, existing.Probability))
	patch.SeveritySet = true

	if callerUserID != uuid.Nil {
		ctx = auth.WithUserID(ctx, callerUserID)
	}
	item, err := s.repo.Update(ctx, orgID, id, patch)
	if err != nil {
		return nil, nil, err
	}
	return item, nil, nil
}

func (s *Service) Delete(ctx context.Context, orgID, id uuid.UUID, _ auth.Role, callerUserID uuid.UUID) error {
	_, err := s.repo.GetByID(ctx, orgID, id)
	if err != nil {
		return err
	}
	if err := s.deleteRiskAndRelatedEvidences(ctx, orgID, id, callerUserID); err != nil {
		return err
	}
	return nil
}

func (s *Service) deleteRiskAndRelatedEvidences(ctx context.Context, orgID, id, callerUserID uuid.UUID) error {
	txRepo, ok := s.repo.(transactionalRiskRepository)
	if s.pool == nil || s.evidences == nil || !ok {
		return errTransactionalDeleteUnavailable
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()
	if callerUserID != uuid.Nil {
		var setting string
		if err := tx.QueryRow(ctx, `SELECT set_config('openrmf.actor_user_id',$1,true)`, callerUserID.String()).Scan(&setting); err != nil {
			return err
		}
	}

	if _, err := s.evidences.DeleteByRelatedEntity(ctx, tx, orgID, evidences.RelatedEntityTypeRisk, id); err != nil {
		return err
	}
	if err := txRepo.DeleteInTx(ctx, tx, orgID, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

type StatsResult struct {
	Total          int
	Critical       int
	High           int
	Medium         int
	Low            int
	WithoutOwner   int
	OverdueActions int
}

func (s *Service) Stats(ctx context.Context, orgID uuid.UUID) (StatsResult, error) {
	return s.repo.Stats(ctx, orgID)
}

func (s *Service) validateRelatedEntities(ctx context.Context, orgID uuid.UUID, projectID, mapAssessmentID *uuid.UUID) (map[string][]string, error) {
	if projectID != nil {
		if s.projectsRepo == nil {
			return relatedEntityFields("project_id", "project not found"), ErrInvalid
		}
		if _, err := s.projectsRepo.GetByID(ctx, orgID, *projectID); err != nil {
			return relatedEntityFields("project_id", "project not found"), translateRelatedResourceError(err)
		}
	}

	if mapAssessmentID != nil {
		if s.mapRepo == nil {
			return relatedEntityFields("map_assessment_id", "map assessment not found"), ErrInvalid
		}
		assessment, err := s.mapRepo.GetByID(ctx, orgID, *mapAssessmentID)
		if err != nil {
			return relatedEntityFields("map_assessment_id", "map assessment not found"), translateRelatedResourceError(err)
		}
		if projectID != nil && assessment.ProjectID != *projectID {
			return relatedEntityFields("map_assessment_id", "map assessment must belong to project"), ErrInvalid
		}
	}

	return nil, nil
}

func relatedEntityFields(field, message string) map[string][]string {
	return map[string][]string{field: {message}}
}

func treatmentDecisionPointer(value *string) *TreatmentDecision {
	if value == nil {
		return nil
	}
	result := TreatmentDecision(*value)
	return &result
}

func computeSeverity(impact, probability int) *Severity {
	if validate.ImpactProbability(impact) != nil || validate.ImpactProbability(probability) != nil {
		return nil
	}
	result := Severity(impact * probability)
	return &result
}

func computeSeverityPointer(impact, probability *int) *Severity {
	if impact == nil || probability == nil {
		return nil
	}
	return computeSeverity(*impact, *probability)
}

func effectiveInt(patch, existing *int) *int {
	if patch != nil {
		return patch
	}
	return existing
}

func normalizePage(page int) int {
	if page < 1 {
		return defaultPage
	}
	return page
}

func normalizePageSize(pageSize int) int {
	if pageSize < 1 {
		return defaultPageSize
	}
	if pageSize > maxPageSize {
		return maxPageSize
	}
	return pageSize
}

func normalizeRiskSort(sort string) string {
	if strings.TrimSpace(sort) == "" {
		return defaultRiskSort
	}
	return strings.TrimSpace(sort)
}

func normalizeRiskOrder(order string) string {
	if strings.TrimSpace(order) == "" {
		return defaultRiskOrder
	}
	return strings.TrimSpace(order)
}

func totalPages(total, pageSize int) int {
	if total == 0 || pageSize == 0 {
		return 0
	}
	return (total + pageSize - 1) / pageSize
}

func normalizeListFilterValues(filters ListFilters) ListFilters {
	for i, severity := range filters.Severities {
		filters.Severities[i] = strings.TrimSpace(severity)
	}
	filters.Status = trimStringPointer(filters.Status)
	filters.Category = trimStringPointer(filters.Category)
	filters.Sort = strings.TrimSpace(filters.Sort)
	filters.Order = strings.TrimSpace(filters.Order)
	return filters
}

func trimStringPointer(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	return &trimmed
}

func translateProjectError(err error) error {
	if errors.Is(err, projects.ErrNotFound) {
		return ErrNotFound
	}
	return err
}

func translateRelatedResourceError(err error) error {
	if errors.Is(err, projects.ErrNotFound) || errors.Is(err, ErrRelatedResourceNotFound) {
		return ErrInvalid
	}
	return err
}

func translateOwnerValidationError(err error) error {
	if errors.Is(err, owners.ErrOwnerNotMember) {
		return ErrInvalid
	}
	return err
}
