package governance

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/audit"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/owners"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

const (
	defaultPage             = 1
	defaultPageSize         = 20
	maxPageSize             = 100
	defaultNextReviewMonths = 6
	defaultGovernanceSort   = "created_at"
	defaultListOrder        = "desc"
)

var governanceSortColumns = map[string]string{
	"created_at":     "created_at",
	"updated_at":     "updated_at",
	"type":           "type",
	"title":          "title",
	"status":         "status",
	"maturity_level": "maturity_level",
}

var listOrders = map[string]string{
	"asc":  "ASC",
	"desc": "DESC",
}

type governanceRepository interface {
	Create(ctx context.Context, orgID uuid.UUID, item *GovernanceItem) (*GovernanceItem, error)
	GetByID(ctx context.Context, orgID, id uuid.UUID) (*GovernanceItem, error)
	List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*GovernanceItem, int, error)
	Update(ctx context.Context, orgID, id uuid.UUID, patch UpdatePatch) (*GovernanceItem, error)
	Delete(ctx context.Context, orgID, id uuid.UUID) error
}

type Service struct {
	repo    governanceRepository
	members owners.MemberLookup
	audit   auditRecorder
	Now     func() time.Time
}

type Dependencies struct {
	Repo    governanceRepository
	Members owners.MemberLookup
	Audit   auditRecorder
}

type auditRecorder interface {
	Record(ctx context.Context, action string, entityType string, entityID *uuid.UUID, oldValue any, newValue any) error
}

type ListRequest struct {
	DashboardAlert bool
	Type           *string
	Status         *string
}

func NewService(deps Dependencies) *Service {
	return &Service{repo: deps.Repo, members: deps.Members, audit: deps.Audit, Now: func() time.Time { return time.Now().UTC() }}
}

func (s *Service) Create(ctx context.Context, orgID uuid.UUID, req CreateRequest) (*GovernanceItem, map[string][]string, error) {
	if fields, err := req.Validate(); err != nil {
		return nil, fields, err
	}
	if fields, err := owners.ValidateOwnerUserID(ctx, s.members, orgID, req.OwnerUserID); err != nil {
		return nil, fields, translateOwnerValidationError(err)
	}

	item := &GovernanceItem{
		OrganizationID:   orgID,
		Type:             Type(req.Type),
		Title:            req.Title,
		Description:      req.Description,
		Status:           Status(req.Status),
		MaturityLevel:    req.MaturityLevel,
		OwnerUserID:      req.OwnerUserID,
		EvidenceRequired: boolValue(req.EvidenceRequired),
	}
	if req.LastReviewAt != nil {
		value, _ := time.Parse(timestampLayout, *req.LastReviewAt)
		item.LastReviewAt = &value
	}
	if req.Status == string(StatusActive) && req.LastReviewAt == nil {
		value := s.now()
		item.LastReviewAt = &value
	}
	if req.NextReviewAt != nil {
		value, _ := time.Parse(timestampLayout, *req.NextReviewAt)
		item.NextReviewAt = &value
	}
	if req.Status == string(StatusActive) && req.LastReviewAt == nil && req.NextReviewAt == nil {
		value := item.LastReviewAt.AddDate(0, defaultNextReviewMonths, 0)
		item.NextReviewAt = &value
	}

	if req.SeverityLimit != nil {
		item.SeverityLimit = *req.SeverityLimit
	}
	created, err := s.repo.Create(ctx, orgID, item)
	if err != nil {
		return nil, nil, err
	}
	s.recordAudit(ctx, audit.ActionCreated, &created.ID, nil, created)
	return created, nil, nil
}

func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (*GovernanceItem, error) {
	return s.repo.GetByID(ctx, orgID, id)
}

func (s *Service) List(ctx context.Context, orgID uuid.UUID, filters ListRequest, page, pageSize int, sort, order string) ([]*GovernanceItem, int, error) {
	if _, err := filters.Validate(); err != nil {
		return nil, 0, err
	}

	repoFilters := ListFilters{
		DashboardAlert: filters.DashboardAlert,
		Type:           filters.Type,
		Status:         filters.Status,
		Sort:           normalizeGovernanceSort(sort),
		Order:          normalizeListOrder(order),
		Page:           normalizePage(page),
		PageSize:       normalizePageSize(pageSize),
	}
	return s.repo.List(ctx, orgID, repoFilters)
}

func (s *Service) Update(ctx context.Context, orgID, id uuid.UUID, req UpdateRequest) (*GovernanceItem, map[string][]string, error) {
	if fields, err := req.Validate(); err != nil {
		return nil, fields, err
	}
	if fields, err := owners.ValidateOwnerUserID(ctx, s.members, orgID, req.OwnerUserID); err != nil {
		return nil, fields, translateOwnerValidationError(err)
	}

	patch := UpdatePatch{
		SeverityLimit:    req.SeverityLimit,
		Type:             req.Type,
		Title:            req.Title,
		Description:      req.Description,
		Status:           req.Status,
		MaturityLevel:    req.MaturityLevel,
		OwnerUserID:      req.OwnerUserID,
		EvidenceRequired: req.EvidenceRequired,
	}
	if req.LastReviewAt != nil {
		value, _ := time.Parse(timestampLayout, *req.LastReviewAt)
		patch.LastReviewAt = &value
	}
	if req.NextReviewAt != nil {
		value, _ := time.Parse(timestampLayout, *req.NextReviewAt)
		patch.NextReviewAt = &value
	}
	var existing *GovernanceItem
	if req.Status != nil || req.SeverityLimit != nil || req.Type != nil {
		var err error
		existing, err = s.repo.GetByID(ctx, orgID, id)
		if err != nil {
			return nil, nil, err
		}
	}
	if req.Status != nil && *req.Status == string(StatusActive) && req.LastReviewAt == nil {
		if existing.Status != StatusActive {
			value := s.now()
			patch.LastReviewAt = &value
			if req.NextReviewAt == nil {
				next := value.AddDate(0, defaultNextReviewMonths, 0)
				patch.NextReviewAt = &next
			}
		}
	}

	item, err := s.repo.Update(ctx, orgID, id, patch)
	if err != nil {
		return nil, nil, err
	}
	if existing != nil && existing.Status != item.Status {
		s.recordAudit(ctx, audit.ActionStatusChanged, &item.ID, existing, item)
	} else if existing != nil && existing.SeverityLimit != item.SeverityLimit {
		s.recordAudit(ctx, audit.ActionUpdated, &item.ID, existing, item)
	}
	return item, nil, nil
}

func (s *Service) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	return s.repo.Delete(ctx, orgID, id)
}

func (r ListRequest) Validate() (map[string][]string, error) {
	errs := make(map[string][]string)

	if r.Type != nil {
		value := strings.TrimSpace(*r.Type)
		if value == "" {
			addValidationError(errs, "type", "type is invalid")
		} else if validate.Enum(value, allowedGovernanceTypes) != nil {
			addValidationError(errs, "type", "type is invalid")
		}
	}
	if r.Status != nil {
		value := strings.TrimSpace(*r.Status)
		if value == "" {
			addValidationError(errs, "status", "status is invalid")
		} else if validate.Enum(value, allowedGovernanceStatus) != nil {
			addValidationError(errs, "status", "status is invalid")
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

func normalizeGovernanceSort(sort string) string {
	if strings.TrimSpace(sort) == "" {
		return defaultGovernanceSort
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

func (s *Service) now() time.Time {
	if s.Now == nil {
		return time.Now().UTC()
	}
	return s.Now().UTC()
}

func (s *Service) recordAudit(ctx context.Context, action string, entityID *uuid.UUID, oldValue any, newValue any) {
	if s.audit == nil {
		return
	}
	_ = s.audit.Record(ctx, action, audit.EntityGovernanceItem, entityID, oldValue, newValue)
}

func translateOwnerValidationError(err error) error {
	if errors.Is(err, owners.ErrOwnerNotMember) {
		return ErrInvalid
	}
	return err
}
