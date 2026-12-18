package projects

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/audit"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/evidences"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/owners"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

const (
	defaultPage     = 1
	defaultPageSize = 20
	maxPageSize     = 100

	defaultProjectSort  = "created_at"
	defaultProjectOrder = "desc"
)

var acceptedProjectSortColumns = map[string]string{
	"created_at":  "created_at",
	"name":        "name",
	"criticality": "criticality",
}

var acceptedProjectOrders = map[string]string{
	"asc":  "ASC",
	"desc": "DESC",
}

type projectRepository interface {
	Create(ctx context.Context, orgID uuid.UUID, item *AIProject) (*AIProject, error)
	GetByID(ctx context.Context, orgID, id uuid.UUID) (*AIProject, error)
	List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*AIProject, int, error)
	Update(ctx context.Context, orgID, id uuid.UUID, patch UpdatePatch) (*AIProject, error)
	ApproveRetirement(ctx context.Context, orgID, id, actorID uuid.UUID) (*AIProject, error)
	ExecuteRetirement(ctx context.Context, orgID, id, actorID uuid.UUID) (*AIProject, error)
	Delete(ctx context.Context, orgID, id uuid.UUID) error
	ProjectSummary(ctx context.Context, orgID, projectID uuid.UUID) (SummaryRow, error)
	Stats(ctx context.Context, orgID uuid.UUID) (StatsResult, error)
}

type transactionalProjectRepository interface {
	DeleteInTx(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) error
}

type evidenceRepository interface {
	DeleteByRelatedEntity(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, relatedType evidences.RelatedEntityType, relatedID uuid.UUID) (int64, error)
}

type txBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

type Service struct {
	repo      projectRepository
	members   owners.MemberLookup
	pool      txBeginner
	evidences evidenceRepository
	audit     auditRecorder
}

type Dependencies struct {
	Repo      projectRepository
	Members   owners.MemberLookup
	Pool      txBeginner
	Evidences evidenceRepository
	Audit     auditRecorder
}

type auditRecorder interface {
	Record(ctx context.Context, action string, entityType string, entityID *uuid.UUID, oldValue any, newValue any) error
}

var errTransactionalDeleteUnavailable = errors.New("transactional delete dependencies unavailable")

type ListRequest struct {
	AIType      *string
	Status      *string
	Criticality *string
	OwnerUserID *string
	Environment *string
	Provider    *string
	Sort        *string
	Order       *string
}

type SummaryResult struct {
	Project          *AIProject
	RisksCount       int
	RisksBySeverity  map[string]int
	OpenActions      int
	HasMapAssessment bool
}

type StatsResult struct {
	Total           int
	InProduction    int
	UnderAssessment int
	HighCriticality int
}

func NewService(deps Dependencies) *Service {
	return &Service{repo: deps.Repo, members: deps.Members, pool: deps.Pool, evidences: deps.Evidences, audit: deps.Audit}
}

func (s *Service) Create(ctx context.Context, orgID uuid.UUID, req CreateRequest) (*AIProject, map[string][]string, error) {
	if fields, err := req.Validate(); err != nil {
		return nil, fields, err
	}

	ownerUserID := parseUUIDPointer(req.OwnerUserID)
	if fields, err := owners.ValidateOwnerUserID(ctx, s.members, orgID, ownerUserID); err != nil {
		return nil, fields, translateOwnerValidationError(err)
	}

	item := &AIProject{
		OrganizationID:              orgID,
		Name:                        req.Name,
		Description:                 req.Description,
		OwnerUserID:                 ownerUserID,
		Department:                  req.Department,
		AIType:                      AIType(req.AIType),
		ModelName:                   req.ModelName,
		Provider:                    req.Provider,
		Purpose:                     req.Purpose,
		InputData:                   req.InputData,
		OutputData:                  req.OutputData,
		AffectedUsers:               req.AffectedUsers,
		Environment:                 environmentPointer(req.Environment),
		Status:                      Status(req.Status),
		Criticality:                 criticalityPointer(req.Criticality),
		RetirementCommunicationPlan: req.RetirementCommunicationPlan,
		RetirementRollbackPlan:      req.RetirementRollbackPlan,
		RetirementRetentionPlan:     req.RetirementRetentionPlan,
	}

	created, err := s.repo.Create(ctx, orgID, item)
	var sqlErr interface{ SQLState() string }
	if errors.As(err, &sqlErr) && sqlErr.SQLState() == "P5801" {
		return nil, map[string][]string{"status": {"Use Operational review for production approval."}}, ErrInvalid
	}
	if err != nil {
		return nil, nil, err
	}
	s.recordAudit(ctx, audit.ActionCreated, &created.ID, nil, created)
	return created, nil, nil
}

func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (*AIProject, error) {
	return s.repo.GetByID(ctx, orgID, id)
}

func (s *Service) List(ctx context.Context, orgID uuid.UUID, filters ListRequest, page, pageSize int) ([]*AIProject, int, error) {
	if _, err := filters.Validate(); err != nil {
		return nil, 0, err
	}

	repoFilters := ListFilters{
		AIType:      filters.AIType,
		Status:      filters.Status,
		Criticality: filters.Criticality,
		OwnerUserID: filters.OwnerUserID,
		Environment: filters.Environment,
		Provider:    filters.Provider,
		Sort:        normalizeProjectSort(filters.Sort),
		Order:       normalizeProjectOrder(filters.Order),
		Page:        normalizePage(page),
		PageSize:    normalizePageSize(pageSize),
	}
	return s.repo.List(ctx, orgID, repoFilters)
}

func (s *Service) Update(ctx context.Context, orgID, id uuid.UUID, req UpdateRequest, callerRole auth.Role, callerUserID uuid.UUID) (*AIProject, map[string][]string, error) {
	if fields, err := req.Validate(); err != nil {
		return nil, fields, err
	}

	existing, err := s.repo.GetByID(ctx, orgID, id)
	if err != nil {
		return nil, nil, err
	}
	if err := authorizeProjectOwnership(existing, callerRole, callerUserID); err != nil {
		return nil, nil, err
	}
	if req.OwnerUserID != nil && !canManageProjectOwnership(callerRole) &&
		(existing.OwnerUserID == nil || *req.OwnerUserID != existing.OwnerUserID.String()) {
		return nil, nil, forbiddenOwnershipError{message: "only admin or ai_governance_manager can reassign ownership"}
	}
	if req.Status != nil && Status(*req.Status) != existing.Status &&
		(existing.Status == StatusRetired || Status(*req.Status) == StatusRetired) &&
		!canManageProjectOwnership(callerRole) {
		return nil, nil, forbiddenOwnershipError{message: "only admin or ai_governance_manager can change retirement status"}
	}
	if existing.Status == StatusRetired {
		fields := make(map[string][]string)
		for _, plan := range []struct {
			field string
			old   *string
			new   *string
		}{
			{"retirement_communication_plan", existing.RetirementCommunicationPlan, req.RetirementCommunicationPlan},
			{"retirement_rollback_plan", existing.RetirementRollbackPlan, req.RetirementRollbackPlan},
			{"retirement_retention_plan", existing.RetirementRetentionPlan, req.RetirementRetentionPlan},
		} {
			if plan.new != nil && (plan.old == nil || *plan.new != *plan.old) {
				fields[plan.field] = []string{"executed retirement plan is immutable"}
			}
		}
		if len(fields) > 0 {
			return nil, fields, ErrInvalid
		}
	}
	resultingStatus := existing.Status
	if req.Status != nil {
		resultingStatus = Status(*req.Status)
	}
	if resultingStatus == StatusRetired {
		fields := make(map[string][]string)
		communication := effectiveText(existing.RetirementCommunicationPlan, req.RetirementCommunicationPlan)
		rollback := effectiveText(existing.RetirementRollbackPlan, req.RetirementRollbackPlan)
		retention := effectiveText(existing.RetirementRetentionPlan, req.RetirementRetentionPlan)
		validateRetirementPlan(fields, communication, rollback, retention)
		if len(fields) > 0 {
			return nil, fields, ErrInvalid
		}
	}
	if req.Status != nil && Status(*req.Status) == StatusRetired && existing.Status != StatusRetired {
		return nil, map[string][]string{"status": {"retirement requires approval and explicit execution"}}, ErrInvalid
	}

	ownerUserID := parseUUIDPointer(req.OwnerUserID)
	if fields, err := owners.ValidateOwnerUserID(ctx, s.members, orgID, ownerUserID); err != nil {
		return nil, fields, translateOwnerValidationError(err)
	}

	patch := UpdatePatch{
		Name:                        req.Name,
		Description:                 req.Description,
		OwnerUserID:                 ownerUserID,
		Department:                  req.Department,
		AIType:                      req.AIType,
		ModelName:                   req.ModelName,
		Provider:                    req.Provider,
		Purpose:                     req.Purpose,
		InputData:                   req.InputData,
		OutputData:                  req.OutputData,
		AffectedUsers:               req.AffectedUsers,
		Environment:                 req.Environment,
		Status:                      req.Status,
		Criticality:                 req.Criticality,
		RetirementCommunicationPlan: req.RetirementCommunicationPlan,
		RetirementRollbackPlan:      req.RetirementRollbackPlan,
		RetirementRetentionPlan:     req.RetirementRetentionPlan,
	}

	item, err := s.repo.Update(ctx, orgID, id, patch)
	var sqlErr interface{ SQLState() string }
	if errors.As(err, &sqlErr) && sqlErr.SQLState() == "P5801" {
		return nil, map[string][]string{"status": {"Use Operational review for production approval."}}, ErrInvalid
	}
	if err != nil {
		return nil, nil, err
	}
	// Status transitions are audited by the database trigger in the same
	// transaction as the update. Do not emit a duplicate best-effort event.
	if existing.Status == item.Status {
		s.recordAudit(ctx, audit.ActionUpdated, &item.ID, existing, item)
	}
	return item, nil, nil
}

func effectiveText(existing, patch *string) *string {
	if patch != nil {
		return patch
	}
	return existing
}

func (s *Service) ApproveRetirement(ctx context.Context, orgID, id uuid.UUID, callerRole auth.Role, actorID uuid.UUID) (*AIProject, error) {
	if !canManageProjectOwnership(callerRole) || actorID == uuid.Nil {
		return nil, forbiddenOwnershipError{message: "only admin or ai_governance_manager can approve retirement"}
	}
	existing, err := s.repo.GetByID(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	if existing.Status != StatusInProduction && existing.Status != StatusSuspended {
		return nil, ErrRetirementNotReady
	}
	fields := make(map[string][]string)
	validateRetirementPlan(fields, existing.RetirementCommunicationPlan, existing.RetirementRollbackPlan, existing.RetirementRetentionPlan)
	if len(fields) > 0 {
		return nil, ErrRetirementNotReady
	}
	return s.repo.ApproveRetirement(ctx, orgID, id, actorID)
}

func (s *Service) ExecuteRetirement(ctx context.Context, orgID, id uuid.UUID, callerRole auth.Role, actorID uuid.UUID) (*AIProject, error) {
	if !canManageProjectOwnership(callerRole) || actorID == uuid.Nil {
		return nil, forbiddenOwnershipError{message: "only admin or ai_governance_manager can execute retirement"}
	}
	existing, err := s.repo.GetByID(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	if (existing.Status != StatusInProduction && existing.Status != StatusSuspended) || existing.RetirementApprovedAt == nil {
		return nil, ErrRetirementNotReady
	}
	return s.repo.ExecuteRetirement(ctx, orgID, id, actorID)
}

func (s *Service) Delete(ctx context.Context, orgID, id uuid.UUID, callerRole auth.Role, callerUserID uuid.UUID) error {
	existing, err := s.repo.GetByID(ctx, orgID, id)
	if err != nil {
		return err
	}
	if err := authorizeProjectOwnership(existing, callerRole, callerUserID); err != nil {
		return err
	}
	if deletionBlockedStatus(existing.Status) {
		return ErrProjectDeletionBlocked
	}
	if err := s.deleteProjectAndRelatedEvidences(ctx, orgID, id); err != nil {
		return err
	}
	s.recordAudit(ctx, audit.ActionDeleted, &id, existing, nil)
	return nil
}

func deletionBlockedStatus(status Status) bool {
	return status == StatusInProduction || status == StatusSuspended || status == StatusRetired
}

func (s *Service) deleteProjectAndRelatedEvidences(ctx context.Context, orgID, id uuid.UUID) error {
	txRepo, ok := s.repo.(transactionalProjectRepository)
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

	if _, err := s.evidences.DeleteByRelatedEntity(ctx, tx, orgID, evidences.RelatedEntityTypeProject, id); err != nil {
		return err
	}
	if err := txRepo.DeleteInTx(ctx, tx, orgID, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Service) Summary(ctx context.Context, orgID, id uuid.UUID) (SummaryResult, error) {
	project, err := s.repo.GetByID(ctx, orgID, id)
	if err != nil {
		return SummaryResult{}, err
	}

	row, err := s.repo.ProjectSummary(ctx, orgID, id)
	if err != nil {
		return SummaryResult{}, err
	}

	return SummaryResult{
		Project:          project,
		RisksCount:       row.RisksCount,
		RisksBySeverity:  row.RisksBySeverity,
		OpenActions:      row.OpenActions,
		HasMapAssessment: row.HasMapAssessment,
	}, nil
}

func (s *Service) Stats(ctx context.Context, orgID uuid.UUID) (StatsResult, error) {
	return s.repo.Stats(ctx, orgID)
}

func (r ListRequest) Validate() (map[string][]string, error) {
	errs := make(map[string][]string)

	if r.AIType != nil {
		value := strings.TrimSpace(*r.AIType)
		if value == "" {
			addValidationError(errs, "ai_type", "ai_type is invalid")
		} else if validate.Enum(value, allowedAITypes) != nil {
			addValidationError(errs, "ai_type", "ai_type is invalid")
		}
	}
	if r.Status != nil {
		value := strings.TrimSpace(*r.Status)
		if value == "" {
			addValidationError(errs, "status", "status is invalid")
		} else if validate.Enum(value, allowedProjectStatus) != nil {
			addValidationError(errs, "status", "status is invalid")
		}
	}
	if r.Criticality != nil {
		value := strings.TrimSpace(*r.Criticality)
		if value == "" {
			addValidationError(errs, "criticality", "criticality is invalid")
		} else if validate.Enum(value, allowedCriticalities) != nil {
			addValidationError(errs, "criticality", "criticality is invalid")
		}
	}
	validateOptionalOwnerUserID(errs, r.OwnerUserID)
	if r.Environment != nil && validate.Enum(*r.Environment, allowedEnvironments) != nil {
		addValidationError(errs, "environment", "environment is invalid")
	}
	if r.Provider != nil && (strings.TrimSpace(*r.Provider) == "" || utf8.RuneCountInString(*r.Provider) > 200) {
		addValidationError(errs, "provider", "provider must be 1 to 200 characters")
	}
	if r.Sort != nil {
		value := strings.TrimSpace(*r.Sort)
		if _, ok := acceptedProjectSortColumns[value]; !ok {
			addValidationError(errs, "sort", "accepted: created_at, name, criticality")
		}
	}
	if r.Order != nil {
		value := strings.TrimSpace(*r.Order)
		if _, ok := acceptedProjectOrders[value]; !ok {
			addValidationError(errs, "order", "accepted: asc, desc")
		}
	}

	return validationResult(errs)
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

func normalizeProjectSort(sort *string) string {
	if sort == nil {
		return defaultProjectSort
	}
	return strings.TrimSpace(*sort)
}

func normalizeProjectOrder(order *string) string {
	if order == nil {
		return defaultProjectOrder
	}
	return strings.TrimSpace(*order)
}

func totalPages(total, pageSize int) int {
	if total == 0 {
		return 0
	}
	return (total + pageSize - 1) / pageSize
}

type forbiddenOwnershipError struct {
	message string
}

func (e forbiddenOwnershipError) Error() string {
	return e.message
}

func (e forbiddenOwnershipError) Is(target error) bool {
	return target == ErrForbiddenOwnership
}

func forbiddenOwnershipMessage(err error) string {
	var ownershipErr forbiddenOwnershipError
	if errors.As(err, &ownershipErr) {
		return ownershipErr.message
	}
	return "only owner / admin / manager can edit"
}

func authorizeProjectOwnership(project *AIProject, callerRole auth.Role, callerUserID uuid.UUID) error {
	if canManageProjectOwnership(callerRole) {
		return nil
	}
	if project.OwnerUserID == nil || *project.OwnerUserID != callerUserID {
		return forbiddenOwnershipError{message: "only owner / admin / manager can edit"}
	}
	return nil
}

func canManageProjectOwnership(role auth.Role) bool {
	return role == auth.RoleAdmin || role == auth.RoleAIGovernanceManager
}

func translateOwnerValidationError(err error) error {
	if errors.Is(err, owners.ErrOwnerNotMember) {
		return ErrInvalid
	}
	return err
}

func (s *Service) recordAudit(ctx context.Context, action string, entityID *uuid.UUID, oldValue any, newValue any) {
	if s.audit == nil {
		return
	}
	_ = s.audit.Record(ctx, action, audit.EntityProject, entityID, oldValue, newValue)
}

func parseUUIDPointer(value *string) *uuid.UUID {
	if value == nil {
		return nil
	}
	parsed, _ := uuid.Parse(*value)
	return &parsed
}

func environmentPointer(value *string) *Environment {
	if value == nil {
		return nil
	}
	result := Environment(*value)
	return &result
}

func criticalityPointer(value *string) *Criticality {
	if value == nil {
		return nil
	}
	result := Criticality(*value)
	return &result
}
