package audit

import (
	"context"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

var ErrInvalid = errors.New("invalid audit filters")

type auditRepository interface {
	List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]AuditLog, int, error)
}

type Service struct {
	repo auditRepository
}

func NewService(repo auditRepository) *Service {
	return &Service{repo: repo}
}

func (s *Service) List(ctx context.Context, orgID uuid.UUID, query url.Values) ([]AuditLog, int, ListFilters, map[string][]string, error) {
	filters, fields := listFiltersFromQuery(query)
	if fields != nil {
		return nil, 0, filters, fields, ErrInvalid
	}

	items, total, err := s.repo.List(ctx, orgID, filters)
	return items, total, filters, nil, err
}

func listFiltersFromQuery(query url.Values) (ListFilters, map[string][]string) {
	errs := make(map[string][]string)

	filters := ListFilters{
		EntityType: optionalStringQuery(query.Get("entity_type")),
		EntityID:   optionalUUIDQuery(errs, "entity_id", query.Get("entity_id")),
		UserID:     optionalUUIDQuery(errs, "user_id", query.Get("user_id")),
		Action:     optionalStringQuery(query.Get("action")),
		From:       optionalDateQuery(errs, "from", query.Get("from")),
		To:         optionalDateQuery(errs, "to", query.Get("to")),
	}
	if filters.EntityType != nil && !knownEntityType(*filters.EntityType) {
		addValidationError(errs, "entity_type", "entity_type must be a known audit entity type")
	}

	pagination, paginationFields := server.ParsePagination(query, server.PaginationOptions{
		AllowedSorts: []string{"created_at", "action", "entity_type"},
		DefaultSort:  defaultAuditSort,
	})
	for field, messages := range paginationFields {
		errs[field] = append(errs[field], messages...)
	}
	filters.Page = pagination.Page
	filters.PageSize = pagination.PageSize
	filters.Sort = pagination.Sort
	filters.Order = pagination.Order

	if len(errs) > 0 {
		return filters, errs
	}
	return filters, nil
}

func optionalStringQuery(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func optionalUUIDQuery(errs map[string][]string, field, value string) *uuid.UUID {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	if err := validate.UUID(trimmed); err != nil {
		addValidationError(errs, field, field+" must be a valid uuid")
		return nil
	}
	parsed, _ := uuid.Parse(trimmed)
	return &parsed
}

func optionalDateQuery(errs map[string][]string, field, value string) *time.Time {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	parsed, err := time.Parse(dateLayout, trimmed)
	if err != nil {
		addValidationError(errs, field, field+" must use YYYY-MM-DD format")
		return nil
	}
	if field == "to" {
		parsed = parsed.Add(23*time.Hour + 59*time.Minute + 59*time.Second)
	}
	return &parsed
}

func addValidationError(errs map[string][]string, field, message string) {
	errs[field] = append(errs[field], message)
}

func knownEntityType(value string) bool {
	switch value {
	case EntityProject, EntityRisk, EntityMeasurement, EntityManagementAction, EntityEvidence, EntityProfileItem, EntityGovernanceItem, EntityReport:
		return true
	default:
		return false
	}
}

func totalPages(total, pageSize int) int {
	if total == 0 || pageSize == 0 {
		return 0
	}
	return (total + pageSize - 1) / pageSize
}
