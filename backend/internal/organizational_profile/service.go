package organizational_profile

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/audit"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/evidences"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/owners"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

const (
	defaultPage     = 1
	defaultPageSize = 20
	maxPageSize     = 100

	defaultProfileSort = "created_at"
	defaultListOrder   = "desc"
)

var profileSortColumns = map[string]string{
	"created_at": "created_at",
	"updated_at": "updated_at",
	"function":   "function",
	"title":      "title",
	"priority":   "priority",
	"status":     "status",
}

var listOrders = map[string]string{
	"asc":  "ASC",
	"desc": "DESC",
}

var errTransactionalClearPlanUnavailable = errors.New("transactional clear-plan dependencies unavailable")

type profileRepository interface {
	Create(ctx context.Context, orgID uuid.UUID, item *ProfileItem) (*ProfileItem, error)
	GetByID(ctx context.Context, orgID, id uuid.UUID) (*ProfileItem, error)
	List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*ProfileItem, int, error)
	ListGroupedByFunction(ctx context.Context, orgID uuid.UUID) (map[Function][]*ProfileItem, error)
	ListEligibleForSummary(ctx context.Context, orgID uuid.UUID) ([]*ProfileItem, error)
	Update(ctx context.Context, orgID, id uuid.UUID, patch UpdatePatch) (*ProfileItem, error)
	ClearPlan(ctx context.Context, orgID, id uuid.UUID) (*ProfileItem, error)
	Delete(ctx context.Context, orgID, id uuid.UUID) error
}

type transactionalProfileRepository interface {
	ClearPlanInTx(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) (*ProfileItem, error)
}

type evidenceRepository interface {
	DeleteByRelatedEntity(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, relatedType evidences.RelatedEntityType, relatedID uuid.UUID) (int64, error)
}

type txBeginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

type profileSummaryRepository interface {
	Summary(ctx context.Context, orgID uuid.UUID) (SummaryResult, error)
}

type Service struct {
	repo      profileRepository
	members   owners.MemberLookup
	pool      txBeginner
	evidences evidenceRepository
	audit     auditRecorder
}

type Dependencies struct {
	Repo      profileRepository
	Members   owners.MemberLookup
	Pool      txBeginner
	Evidences evidenceRepository
	Audit     auditRecorder
}

type auditRecorder interface {
	Record(ctx context.Context, action string, entityType string, entityID *uuid.UUID, oldValue any, newValue any) error
}

type GapItem struct {
	ID           uuid.UUID `json:"id"`
	Function     string    `json:"function"`
	Title        string    `json:"title"`
	CurrentLevel int       `json:"current_level"`
	TargetLevel  int       `json:"target_level"`
	Gap          int       `json:"gap"`
	GapLabel     string    `json:"gap_label"`
}

type GapCounts struct {
	None   int `json:"none"`
	Low    int `json:"low"`
	Medium int `json:"medium"`
	High   int `json:"high"`
}

type GapFilters struct {
	Function *string
	GapLabel *string
}

func NewService(deps Dependencies) *Service {
	return &Service{repo: deps.Repo, members: deps.Members, pool: deps.Pool, evidences: deps.Evidences, audit: deps.Audit}
}

func (s *Service) Create(ctx context.Context, orgID uuid.UUID, req CreateRequest) (*ProfileItem, map[string][]string, error) {
	if fields, err := req.Validate(); err != nil {
		return nil, fields, err
	}
	if fields, err := owners.ValidateOwnerUserID(ctx, s.members, orgID, req.OwnerUserID); err != nil {
		return nil, fields, translateOwnerValidationError(err)
	}

	item := &ProfileItem{
		OrganizationID:   orgID,
		Function:         Function(req.Function),
		Category:         req.Category,
		Code:             req.Code,
		Title:            req.Title,
		Description:      req.Description,
		CurrentLevel:     req.CurrentLevel,
		TargetLevel:      req.TargetLevel,
		PlanNotes:        req.PlanNotes,
		OwnerUserID:      req.OwnerUserID,
		EvidenceRequired: boolValue(req.EvidenceRequired),
	}
	if req.Priority != nil {
		value := Priority(*req.Priority)
		item.Priority = &value
	}
	if req.DueDate != nil {
		value, _ := time.Parse(dateLayout, *req.DueDate)
		item.DueDate = &value
	}
	if req.Status != nil {
		value := Status(*req.Status)
		item.Status = &value
	}

	created, err := s.repo.Create(ctx, orgID, item)
	return created, nil, err
}

func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (*ProfileItem, error) {
	return s.repo.GetByID(ctx, orgID, id)
}

func (s *Service) List(ctx context.Context, orgID uuid.UUID, filters ListRequest, page, pageSize int, sort, order string) ([]*ProfileItem, int, error) {
	if _, err := filters.Validate(); err != nil {
		return nil, 0, err
	}

	repoFilters := ListFilters{
		Function: filters.Function,
		Status:   filters.Status,
		Priority: filters.Priority,
		Sort:     normalizeProfileSort(sort),
		Order:    normalizeListOrder(order),
		Page:     normalizePage(page),
		PageSize: normalizePageSize(pageSize),
	}
	return s.repo.List(ctx, orgID, repoFilters)
}

func (s *Service) ListGroupedByFunction(ctx context.Context, orgID uuid.UUID) (map[string][]Response, error) {
	grouped, err := s.repo.ListGroupedByFunction(ctx, orgID)
	if err != nil {
		return nil, err
	}

	responses := emptyResponseGroups()
	for _, function := range profileFunctions() {
		items := grouped[function]
		key := string(function)
		for _, item := range items {
			responses[key] = append(responses[key], ToResponse(item))
		}
	}

	return responses, nil
}

func (s *Service) ComputeGaps(ctx context.Context, orgID uuid.UUID, filters GapFilters) ([]GapItem, GapCounts, error) {
	grouped, err := s.repo.ListGroupedByFunction(ctx, orgID)
	if err != nil {
		return nil, GapCounts{}, err
	}

	items := []GapItem{}
	counts := GapCounts{}
	for _, function := range profileFunctions() {
		if filters.Function != nil && string(function) != *filters.Function {
			continue
		}

		for _, item := range grouped[function] {
			if item.CurrentLevel == nil || item.TargetLevel == nil {
				continue
			}

			gap := *item.TargetLevel - *item.CurrentLevel
			label := GapLabel(gap)
			if filters.GapLabel != nil && label != *filters.GapLabel {
				continue
			}

			incrementGapCounts(&counts, label)
			items = append(items, GapItem{
				ID:           item.ID,
				Function:     string(item.Function),
				Title:        item.Title,
				CurrentLevel: *item.CurrentLevel,
				TargetLevel:  *item.TargetLevel,
				Gap:          gap,
				GapLabel:     label,
			})
		}
	}

	return items, counts, nil
}

func (s *Service) Summary(ctx context.Context, orgID uuid.UUID) (SummaryResult, error) {
	if repo, ok := s.repo.(profileSummaryRepository); ok {
		return repo.Summary(ctx, orgID)
	}

	items, err := s.repo.ListEligibleForSummary(ctx, orgID)
	if err != nil {
		return SummaryResult{}, err
	}
	return ComputeSummary(items), nil
}

func (s *Service) Update(ctx context.Context, orgID, id uuid.UUID, req UpdateRequest) (*ProfileItem, map[string][]string, error) {
	if fields, err := req.Validate(); err != nil {
		return nil, fields, err
	}
	if fields, err := owners.ValidateOwnerUserID(ctx, s.members, orgID, req.OwnerUserID); err != nil {
		return nil, fields, translateOwnerValidationError(err)
	}

	patch := UpdatePatch{
		Title:            req.Title,
		Category:         req.Category,
		Code:             req.Code,
		Description:      req.Description,
		CurrentLevel:     req.CurrentLevel,
		TargetLevel:      req.TargetLevel,
		PlanNotes:        req.PlanNotes,
		OwnerUserID:      req.OwnerUserID,
		EvidenceRequired: req.EvidenceRequired,
	}
	if req.Priority != nil {
		patch.Priority = req.Priority
	}
	if req.DueDate != nil {
		value, _ := time.Parse(dateLayout, *req.DueDate)
		patch.DueDate = &value
	}
	if req.Status != nil {
		patch.Status = req.Status
	}

	existing, err := s.repo.GetByID(ctx, orgID, id)
	if err != nil {
		return nil, nil, err
	}

	item, err := s.repo.Update(ctx, orgID, id, patch)
	if err != nil {
		return nil, nil, err
	}
	if !intPointersEqual(existing.CurrentLevel, item.CurrentLevel) {
		s.recordAudit(ctx, audit.ActionCurrentLevelChanged, &item.ID, existing, item)
	}
	if !intPointersEqual(existing.TargetLevel, item.TargetLevel) {
		s.recordAudit(ctx, audit.ActionTargetLevelChanged, &item.ID, existing, item)
	}
	return item, nil, nil
}

func (s *Service) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	return s.repo.Delete(ctx, orgID, id)
}

func (s *Service) ClearPlan(ctx context.Context, orgID, id uuid.UUID, req ClearPlanRequest) (*ProfileItem, error) {
	if req.DeleteEvidences {
		return s.clearPlanAndRelatedEvidences(ctx, orgID, id)
	}
	return s.repo.ClearPlan(ctx, orgID, id)
}

func (s *Service) clearPlanAndRelatedEvidences(ctx context.Context, orgID, id uuid.UUID) (*ProfileItem, error) {
	txRepo, ok := s.repo.(transactionalProfileRepository)
	if s.pool == nil || s.evidences == nil || !ok {
		return nil, errTransactionalClearPlanUnavailable
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	if _, err := s.evidences.DeleteByRelatedEntity(ctx, tx, orgID, evidences.RelatedEntityTypeProfileItem, id); err != nil {
		return nil, err
	}
	item, err := txRepo.ClearPlanInTx(ctx, tx, orgID, id)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return item, nil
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

func normalizeProfileSort(sort string) string {
	if strings.TrimSpace(sort) == "" {
		return defaultProfileSort
	}
	return strings.TrimSpace(sort)
}

func normalizeListOrder(order string) string {
	if strings.TrimSpace(order) == "" {
		return defaultListOrder
	}
	return strings.TrimSpace(order)
}

func boolValue(value *bool) bool {
	if value == nil {
		return false
	}
	return *value
}

func emptyResponseGroups() map[string][]Response {
	return map[string][]Response{
		string(FunctionGovern):  {},
		string(FunctionMap):     {},
		string(FunctionMeasure): {},
		string(FunctionManage):  {},
	}
}

func profileFunctions() []Function {
	return []Function{FunctionGovern, FunctionMap, FunctionMeasure, FunctionManage}
}

func validateGapFilters(filters GapFilters) map[string][]string {
	errs := make(map[string][]string)
	if filters.Function != nil && validate.Enum(*filters.Function, allowedProfileFunctions) != nil {
		addValidationError(errs, "function", "function is invalid")
	}
	if filters.GapLabel != nil && !validGapLabel(*filters.GapLabel) {
		addValidationError(errs, "gap_label", "gap_label is invalid")
	}
	if len(errs) == 0 {
		return nil
	}
	return errs
}

func normalizeGapFilters(filters GapFilters) GapFilters {
	if filters.Function != nil {
		value := strings.TrimSpace(*filters.Function)
		filters.Function = &value
	}
	if filters.GapLabel != nil {
		value := strings.TrimSpace(*filters.GapLabel)
		filters.GapLabel = &value
	}
	return filters
}

func incrementGapCounts(counts *GapCounts, label string) {
	switch label {
	case GapLabelNone:
		counts.None++
	case GapLabelLow:
		counts.Low++
	case GapLabelMedium:
		counts.Medium++
	case GapLabelHigh:
		counts.High++
	}
}

func (s *Service) recordAudit(ctx context.Context, action string, entityID *uuid.UUID, oldValue any, newValue any) {
	if s.audit == nil {
		return
	}
	_ = s.audit.Record(ctx, action, audit.EntityProfileItem, entityID, oldValue, newValue)
}

func translateOwnerValidationError(err error) error {
	if errors.Is(err, owners.ErrOwnerNotMember) {
		return ErrInvalid
	}
	return err
}

func intPointersEqual(left, right *int) bool {
	if left == nil || right == nil {
		return left == right
	}
	return *left == *right
}
