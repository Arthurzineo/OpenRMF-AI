package management

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/evidences"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizational_profile"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/owners"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/risks"
)

const (
	defaultPage     = 1
	defaultPageSize = 20
	maxPageSize     = 100

	defaultManagementSort = "created_at"
	defaultListOrder      = "desc"
)

var managementSortColumns = map[string]string{
	"created_at": "created_at",
	"updated_at": "updated_at",
	"due_date":   "due_date",
	"priority":   "priority",
	"status":     "status",
	"title":      "title",
}

var listOrders = map[string]string{
	"asc":  "ASC",
	"desc": "DESC",
}

type Service struct {
	repo        managementRepository
	risksRepo   riskRepository
	profileRepo profileRepository
	members     owners.MemberLookup
	pool        txBeginner
	evidences   evidenceRepository
}

type Dependencies struct {
	Repo        managementRepository
	RisksRepo   riskRepository
	ProfileRepo profileRepository
	Members     owners.MemberLookup
	Pool        txBeginner
	Evidences   evidenceRepository
}

type managementRepository interface {
	Create(ctx context.Context, item *ManagementAction) (*ManagementAction, error)
	List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*ManagementAction, int, error)
	Kanban(ctx context.Context, orgID uuid.UUID, filters KanbanFilters) ([]*ManagementAction, error)
	GetByID(ctx context.Context, orgID, id uuid.UUID) (*ManagementAction, error)
	Update(ctx context.Context, orgID, id uuid.UUID, patch UpdatePatch) (*ManagementAction, error)
	Delete(ctx context.Context, orgID, id uuid.UUID) error
}

type transactionalManagementRepository interface {
	DeleteInTx(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) error
}

type evidenceRepository interface {
	DeleteByRelatedEntity(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, relatedType evidences.RelatedEntityType, relatedID uuid.UUID) (int64, error)
}

type txBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

type riskRepository interface {
	GetByID(ctx context.Context, orgID, id uuid.UUID) (*risks.Risk, error)
}

type profileRepository interface {
	GetByID(ctx context.Context, orgID, id uuid.UUID) (*organizational_profile.ProfileItem, error)
}

var errTransactionalDeleteUnavailable = errors.New("transactional delete dependencies unavailable")

func NewService(deps Dependencies) *Service {
	return &Service{
		repo:        deps.Repo,
		risksRepo:   deps.RisksRepo,
		profileRepo: deps.ProfileRepo,
		members:     deps.Members,
		pool:        deps.Pool,
		evidences:   deps.Evidences,
	}
}

func (s *Service) Create(ctx context.Context, orgID uuid.UUID, _ auth.Role, callerUserID uuid.UUID, req CreateRequest) (*ManagementAction, map[string][]string, error) {
	if fields, err := req.Validate(); err != nil {
		return nil, fields, err
	}
	if err := s.validateTargetExists(ctx, orgID, req.RiskID, req.ProfileItemID); err != nil {
		return nil, nil, err
	}
	if fields, err := owners.ValidateOwnerUserID(ctx, s.members, orgID, req.OwnerUserID); err != nil {
		return nil, fields, translateOwnerValidationError(err)
	}

	item := &ManagementAction{
		OrganizationID:    orgID,
		RiskID:            req.RiskID,
		ProfileItemID:     req.ProfileItemID,
		Title:             strings.TrimSpace(req.Title),
		Description:       req.Description,
		TreatmentDecision: treatmentDecisionPointer(req.TreatmentDecision),
		OwnerUserID:       req.OwnerUserID,
		DueDate:           datePointer(req.DueDate),
		Priority:          priorityPointer(req.Priority),
		Status:            Status(strings.TrimSpace(*req.Status)),
		ExpectedEvidence:  req.ExpectedEvidence,
		ResidualRiskNotes: req.ResidualRiskNotes,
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

func (s *Service) List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*ManagementAction, int, error) {
	filters = normalizeListFilterValues(filters)
	if _, err := ValidateListFilters(&filters); err != nil {
		return nil, 0, err
	}

	filters.Page = normalizePage(filters.Page)
	filters.PageSize = normalizePageSize(filters.PageSize)
	filters.Sort = normalizeManagementSort(filters.Sort)
	filters.Order = normalizeListOrder(filters.Order)
	return s.repo.List(ctx, orgID, filters)
}

func (s *Service) Kanban(ctx context.Context, orgID uuid.UUID, filters KanbanFilters) (KanbanBoard, error) {
	filters = normalizeKanbanFilterValues(filters)
	if _, err := ValidateKanbanFilters(&filters); err != nil {
		return KanbanBoard{}, err
	}

	items, err := s.repo.Kanban(ctx, orgID, filters)
	if err != nil {
		return KanbanBoard{}, err
	}

	board := NewKanbanBoard()
	for _, item := range items {
		kanbanItem := ToKanbanItem(item)
		switch item.Status {
		case StatusNew:
			board.New = append(board.New, kanbanItem)
		case StatusUnderReview:
			board.UnderReview = append(board.UnderReview, kanbanItem)
		case StatusPlanDefined:
			board.PlanDefined = append(board.PlanDefined, kanbanItem)
		case StatusInMitigation:
			board.InMitigation = append(board.InMitigation, kanbanItem)
		case StatusWaitingEvidence:
			board.WaitingEvidence = append(board.WaitingEvidence, kanbanItem)
		case StatusAccepted:
			board.Accepted = append(board.Accepted, kanbanItem)
		case StatusMitigated:
			board.Mitigated = append(board.Mitigated, kanbanItem)
		case StatusMonitoring:
			board.Monitoring = append(board.Monitoring, kanbanItem)
		case StatusClosed:
			board.Closed = append(board.Closed, kanbanItem)
		}
	}

	return board, nil
}

func (s *Service) ListForRisk(ctx context.Context, orgID, riskID uuid.UUID, filters ListFilters) ([]*ManagementAction, int, error) {
	filters = normalizeListFilterValues(filters)
	if filters.RiskID != nil || filters.ProfileItemID != nil {
		return nil, 0, ErrInvalid
	}
	if _, err := ValidateListFilters(&filters); err != nil {
		return nil, 0, err
	}

	if _, err := s.risksRepo.GetByID(ctx, orgID, riskID); err != nil {
		return nil, 0, translateTargetError(err)
	}

	filters.Page = normalizePage(filters.Page)
	filters.PageSize = normalizePageSize(filters.PageSize)
	filters.Sort = normalizeManagementSort(filters.Sort)
	filters.Order = normalizeListOrder(filters.Order)
	filters.RiskID = &riskID
	return s.repo.List(ctx, orgID, filters)
}

func (s *Service) ListForProfileItem(ctx context.Context, orgID, profileItemID uuid.UUID, filters ListFilters) ([]*ManagementAction, int, error) {
	filters = normalizeListFilterValues(filters)
	if filters.RiskID != nil || filters.ProfileItemID != nil {
		return nil, 0, ErrInvalid
	}
	if _, err := ValidateListFilters(&filters); err != nil {
		return nil, 0, err
	}

	if _, err := s.profileRepo.GetByID(ctx, orgID, profileItemID); err != nil {
		return nil, 0, translateTargetError(err)
	}

	filters.Page = normalizePage(filters.Page)
	filters.PageSize = normalizePageSize(filters.PageSize)
	filters.Sort = normalizeManagementSort(filters.Sort)
	filters.Order = normalizeListOrder(filters.Order)
	filters.ProfileItemID = &profileItemID
	return s.repo.List(ctx, orgID, filters)
}

func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (*ManagementAction, error) {
	return s.repo.GetByID(ctx, orgID, id)
}

func (s *Service) Update(ctx context.Context, orgID, id uuid.UUID, callerRole auth.Role, callerUserID uuid.UUID, req UpdateRequest) (*ManagementAction, map[string][]string, error) {
	if fields, err := req.Validate(); err != nil {
		return nil, fields, err
	}

	targetSet := req.RiskID != nil || req.ProfileItemID != nil
	if targetSet {
		if err := s.validateTargetExists(ctx, orgID, req.RiskID, req.ProfileItemID); err != nil {
			return nil, nil, err
		}
	}
	if fields, err := owners.ValidateOwnerUserID(ctx, s.members, orgID, req.OwnerUserID); err != nil {
		return nil, fields, translateOwnerValidationError(err)
	}

	var existing *ManagementAction
	if req.Status != nil {
		var err error
		existing, err = s.repo.GetByID(ctx, orgID, id)
		if err != nil {
			return nil, nil, err
		}

		nextStatus := Status(strings.TrimSpace(*req.Status))
		if !isAllowedStatusTransition(existing.Status, nextStatus) {
			return nil, nil, ErrInvalidStatusTransition
		}
		if nextStatus == StatusClosed && existing.Status != StatusClosed && !canCloseAction(callerRole, callerUserID, existing.OwnerUserID) {
			return nil, nil, ErrForbiddenCloseAction
		}
	}

	patch := UpdatePatch{
		RiskID:            req.RiskID,
		ProfileItemID:     req.ProfileItemID,
		TargetSet:         targetSet,
		Title:             trimStringPointer(req.Title),
		Description:       req.Description,
		TreatmentDecision: trimStringPointer(req.TreatmentDecision),
		OwnerUserID:       req.OwnerUserID,
		DueDate:           req.DueDate,
		Priority:          trimStringPointer(req.Priority),
		Status:            trimStringPointer(req.Status),
		ExpectedEvidence:  req.ExpectedEvidence,
		ResidualRiskNotes: req.ResidualRiskNotes,
	}

	if callerUserID != uuid.Nil {
		ctx = auth.WithUserID(ctx, callerUserID)
	}
	item, err := s.repo.Update(ctx, orgID, id, patch)
	if err != nil {
		return nil, nil, err
	}
	// All meaningful changes are audited transactionally by database triggers.
	return item, nil, nil
}

func (s *Service) Delete(ctx context.Context, orgID, id uuid.UUID, _ auth.Role, callerUserID uuid.UUID) error {
	if _, err := s.repo.GetByID(ctx, orgID, id); err != nil {
		return err
	}
	return s.deleteActionAndRelatedEvidences(ctx, orgID, id, callerUserID)
}

func (s *Service) deleteActionAndRelatedEvidences(ctx context.Context, orgID, id, callerUserID uuid.UUID) error {
	txRepo, ok := s.repo.(transactionalManagementRepository)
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
		if err := tx.QueryRow(ctx, `SELECT set_config('openrmf.actor_user_id', $1, true)`, callerUserID.String()).Scan(&setting); err != nil {
			return err
		}
	}

	if _, err := s.evidences.DeleteByRelatedEntity(ctx, tx, orgID, evidences.RelatedEntityTypeManagementAction, id); err != nil {
		return err
	}
	if err := txRepo.DeleteInTx(ctx, tx, orgID, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func ValidateTargetXOR(riskID, profileItemID *uuid.UUID) (map[string][]string, error) {
	errs := make(map[string][]string)
	validateTargetXOR(errs, riskID, profileItemID)
	return validationResult(errs)
}

func (s *Service) ValidateTargetXOR(riskID, profileItemID *uuid.UUID) (map[string][]string, error) {
	return ValidateTargetXOR(riskID, profileItemID)
}

func validateTargetXOR(errs map[string][]string, riskID, profileItemID *uuid.UUID) {
	if (riskID == nil) == (profileItemID == nil) {
		addValidationError(errs, "risk_id", "exactly one of risk_id or profile_item_id is required")
		addValidationError(errs, "profile_item_id", "exactly one of risk_id or profile_item_id is required")
	}
}

func (s *Service) validateTargetExists(ctx context.Context, orgID uuid.UUID, riskID, profileItemID *uuid.UUID) error {
	if riskID != nil {
		_, err := s.risksRepo.GetByID(ctx, orgID, *riskID)
		return translateTargetError(err)
	}
	if profileItemID != nil {
		_, err := s.profileRepo.GetByID(ctx, orgID, *profileItemID)
		return translateTargetError(err)
	}
	return nil
}

func treatmentDecisionPointer(value *string) *TreatmentDecision {
	if value == nil {
		return nil
	}
	result := TreatmentDecision(strings.TrimSpace(*value))
	return &result
}

func priorityPointer(value *string) *Priority {
	if value == nil {
		return nil
	}
	result := Priority(strings.TrimSpace(*value))
	return &result
}

func datePointer(value *string) *time.Time {
	if value == nil {
		return nil
	}
	parsed, err := time.Parse(dateLayout, strings.TrimSpace(*value))
	if err != nil {
		return nil
	}
	return &parsed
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

func totalPages(total, pageSize int) int {
	if total == 0 || pageSize == 0 {
		return 0
	}
	return (total + pageSize - 1) / pageSize
}

func normalizeListFilterValues(filters ListFilters) ListFilters {
	filters.Status = trimStringPointer(filters.Status)
	filters.Priority = trimStringPointer(filters.Priority)
	filters.Sort = strings.TrimSpace(filters.Sort)
	filters.Order = strings.TrimSpace(filters.Order)
	return filters
}

func normalizeManagementSort(sort string) string {
	if strings.TrimSpace(sort) == "" {
		return defaultManagementSort
	}
	return strings.TrimSpace(sort)
}

func normalizeListOrder(order string) string {
	if strings.TrimSpace(order) == "" {
		return defaultListOrder
	}
	return strings.TrimSpace(order)
}

func normalizeKanbanFilterValues(filters KanbanFilters) KanbanFilters {
	filters.Priority = trimStringPointer(filters.Priority)
	return filters
}

func trimStringPointer(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	return &trimmed
}

func canCloseAction(callerRole auth.Role, callerUserID uuid.UUID, ownerUserID *uuid.UUID) bool {
	if callerRole == auth.RoleAdmin {
		return true
	}
	return ownerUserID != nil && *ownerUserID == callerUserID
}

func translateTargetError(err error) error {
	switch {
	case errors.Is(err, risks.ErrNotFound):
		return ErrNotFound
	case errors.Is(err, organizational_profile.ErrNotFound):
		return ErrNotFound
	default:
		return err
	}
}

func translateOwnerValidationError(err error) error {
	if errors.Is(err, owners.ErrOwnerNotMember) {
		return ErrInvalid
	}
	return err
}
