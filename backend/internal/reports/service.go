package reports

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

const (
	defaultPage     = 1
	defaultPageSize = 20
	maxPageSize     = 100

	defaultReportSort = "generated_at"
	defaultListOrder  = "desc"
)

var reportSortColumns = map[string]string{
	"generated_at": "generated_at",
	"created_at":   "created_at",
	"name":         "name",
	"type":         "type",
}

var allowedReportTypes = []string{
	string(ReportTypeOrganizationalMaturity),
	string(ReportTypeCurrentVsTarget),
	string(ReportTypeGapAnalysis),
	string(ReportTypeAIProject),
	string(ReportTypeRiskRegister),
	string(ReportTypeRiskTreatmentPlan),
	string(ReportTypePendingEvidence),
}

var listOrders = map[string]string{
	"asc":  "ASC",
	"desc": "DESC",
}

type Service struct {
	repo       reportRepository
	dispatcher BuilderDispatcher
}

type Dependencies struct {
	Repo       reportRepository
	Dispatcher BuilderDispatcher
}

type reportRepository interface {
	RecordExport(context.Context, uuid.UUID, uuid.UUID, uuid.UUID, string) error
	Create(ctx context.Context, report *Report) (*Report, error)
	List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*Report, int, error)
	GetByID(ctx context.Context, orgID, id uuid.UUID) (*Report, error)
}

type Builder interface {
	Build(ctx context.Context, orgID uuid.UUID, filters map[string]any) (map[string]any, error)
}

type BuilderFunc func(ctx context.Context, orgID uuid.UUID, filters map[string]any) (map[string]any, error)

func (f BuilderFunc) Build(ctx context.Context, orgID uuid.UUID, filters map[string]any) (map[string]any, error) {
	return f(ctx, orgID, filters)
}

type BuilderDispatcher interface {
	Build(ctx context.Context, reportType ReportType, orgID uuid.UUID, filters map[string]any) (map[string]any, error)
}

type Dispatcher struct {
	builders map[ReportType]Builder
}

func NewDispatcher(builders map[ReportType]Builder) *Dispatcher {
	registered := make(map[ReportType]Builder, len(builders))
	for reportType, builder := range builders {
		if reportType.Valid() && builder != nil {
			registered[reportType] = builder
		}
	}
	return &Dispatcher{builders: registered}
}

func CanonicalReportTypes() []ReportType {
	return []ReportType{
		ReportTypeOrganizationalMaturity,
		ReportTypeCurrentVsTarget,
		ReportTypeGapAnalysis,
		ReportTypeAIProject,
		ReportTypeRiskRegister,
		ReportTypeRiskTreatmentPlan,
		ReportTypePendingEvidence,
	}
}

func (d *Dispatcher) Build(ctx context.Context, reportType ReportType, orgID uuid.UUID, filters map[string]any) (map[string]any, error) {
	if d == nil {
		return nil, ErrInvalid
	}
	builder, ok := d.builders[reportType]
	if !ok {
		return nil, ErrInvalid
	}
	return builder.Build(ctx, orgID, filters)
}

func NewService(deps Dependencies) *Service {
	return &Service{repo: deps.Repo, dispatcher: deps.Dispatcher}
}

func (s *Service) Generate(ctx context.Context, orgID, userID uuid.UUID, req GenerateRequest) (*Report, map[string][]string, error) {
	if fields, err := req.Validate(); err != nil {
		return nil, fields, err
	}
	if s.dispatcher == nil {
		return nil, map[string][]string{"type": {"report generation unavailable"}}, ErrInvalid
	}

	reportType := ReportType(strings.TrimSpace(req.Type))
	filters := req.Filters
	if filters == nil {
		filters = map[string]any{}
	}

	content, err := s.dispatcher.Build(ctx, reportType, orgID, filters)
	if err != nil {
		return nil, fieldsFromError(err), err
	}

	parametersJSON, err := json.Marshal(filters)
	if err != nil {
		return nil, map[string][]string{"filters": []string{"filters must be a JSON object"}}, ErrInvalid
	}
	contentJSON, err := json.Marshal(content)
	if err != nil {
		return nil, nil, err
	}

	report := &Report{
		OrganizationID: orgID,
		Type:           reportType,
		Name:           strings.TrimSpace(req.Title),
		Parameters:     parametersJSON,
		Content:        contentJSON,
		GeneratedBy:    &userID,
	}

	created, err := s.repo.Create(ctx, report)
	if err != nil {
		return nil, nil, err
	}
	return created, nil, nil
}

func (s *Service) List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*Report, int, error) {
	filters = normalizeListFilterValues(filters)
	if fields, err := validateListFilters(filters); err != nil {
		return nil, 0, errWithFields(fields, err)
	}
	filters.Page = normalizePage(filters.Page)
	filters.PageSize = normalizePageSize(filters.PageSize)
	filters.Sort = normalizeReportSort(filters.Sort)
	filters.Order = normalizeListOrder(filters.Order)
	return s.repo.List(ctx, orgID, filters)
}

func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (*Report, error) {
	return s.repo.GetByID(ctx, orgID, id)
}

type validationError struct {
	fields map[string][]string
	err    error
}

func (e validationError) Error() string {
	return e.err.Error()
}

func (e validationError) Unwrap() error {
	return e.err
}

func errWithFields(fields map[string][]string, err error) error {
	return validationError{fields: fields, err: err}
}

func NewValidationError(fields map[string][]string) error {
	return errWithFields(fields, ErrInvalid)
}

func fieldsFromError(err error) map[string][]string {
	if value, ok := err.(validationError); ok {
		return value.fields
	}
	return nil
}

func validateListFilters(filters ListFilters) (map[string][]string, error) {
	errs := make(map[string][]string)
	if filters.Type != nil && validate.Enum(*filters.Type, allowedReportTypes) != nil {
		addValidationError(errs, "type", "type must be one of the supported report types")
	}
	if strings.TrimSpace(filters.Sort) != "" {
		if _, ok := reportSortColumns[strings.TrimSpace(filters.Sort)]; !ok {
			addValidationError(errs, "sort", "sort must be one of generated_at, created_at, name, type")
		}
	}
	if strings.TrimSpace(filters.Order) != "" {
		if _, ok := listOrders[strings.TrimSpace(filters.Order)]; !ok {
			addValidationError(errs, "order", "order must be one of asc, desc")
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

func totalPages(total, pageSize int) int {
	if total == 0 || pageSize == 0 {
		return 0
	}
	return (total + pageSize - 1) / pageSize
}

func normalizeListFilterValues(filters ListFilters) ListFilters {
	filters.Type = trimStringPointer(filters.Type)
	filters.Sort = strings.TrimSpace(filters.Sort)
	filters.Order = strings.TrimSpace(filters.Order)
	return filters
}

func normalizeReportSort(sort string) string {
	if strings.TrimSpace(sort) == "" {
		return defaultReportSort
	}
	return strings.TrimSpace(sort)
}

func normalizeListOrder(order string) string {
	if strings.TrimSpace(order) == "" {
		return defaultListOrder
	}
	return strings.TrimSpace(order)
}

func trimStringPointer(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func (s *Service) RecordExport(ctx context.Context, org, id, actor uuid.UUID, format string) error {
	if actor == uuid.Nil || org == uuid.Nil || id == uuid.Nil || (format != "json" && format != "markdown") {
		return ErrInvalid
	}
	return s.repo.RecordExport(ctx, org, id, actor, format)
}
