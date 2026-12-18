package evidences

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

const (
	defaultPage     = 1
	defaultPageSize = 20
	maxPageSize     = 100

	defaultEvidenceSort = "created_at"
	defaultListOrder    = "desc"
)

var evidenceSortColumns = map[string]string{
	"created_at":    "created_at",
	"updated_at":    "updated_at",
	"review_status": "review_status",
	"evidence_type": "evidence_type",
}

var listOrders = map[string]string{
	"asc":  "ASC",
	"desc": "DESC",
}

type Service struct {
	repo    evidenceRepository
	lookups RelatedEntityLookups
	storage evidenceStorage
}

type evidenceRepository interface {
	Create(ctx context.Context, item *Evidence) (*Evidence, error)
	List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*Evidence, int, error)
	ListByRelated(ctx context.Context, orgID uuid.UUID, entityType RelatedEntityType, entityID uuid.UUID) ([]*Evidence, error)
	GetByID(ctx context.Context, orgID, id uuid.UUID) (*Evidence, error)
	UpdateReviewStatus(ctx context.Context, orgID, id uuid.UUID, reviewStatus ReviewStatus, reviewedBy *uuid.UUID) (*Evidence, error)
	MarkExpired(ctx context.Context) (int64, error)
	MarkExpiredForOrg(ctx context.Context, orgID uuid.UUID) (int64, error)
	Delete(ctx context.Context, orgID, id uuid.UUID) error
	DeleteByRelatedEntity(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, relatedType RelatedEntityType, relatedID uuid.UUID) (int64, error)
	Stats(ctx context.Context, orgID uuid.UUID) (StatsResult, error)
}

type evidenceStorage interface {
	BaseDir() string
	Path(orgID, evidenceID uuid.UUID, ext string) (string, error)
	Save(orgID, evidenceID uuid.UUID, ext string, src io.Reader) (string, error)
	RemoveFile(orgID, evidenceID uuid.UUID, storedPath string) error
}

type UploadFile struct {
	Filename string
	Size     int64
	File     io.ReadSeeker
}

func NewService(repo *Repository, lookups RelatedEntityLookups, storage *Storage) *Service {
	return &Service{repo: repo, lookups: lookups, storage: storage}
}

func (s *Service) Create(ctx context.Context, orgID, userID uuid.UUID, req CreateRequest, upload UploadFile) (*Evidence, map[string][]string, error) {
	if upload.File == nil || strings.TrimSpace(upload.Filename) == "" {
		return nil, map[string][]string{"file": {"file is required"}}, ErrInvalid
	}

	originalFilename, storageExt, err := sanitizeUploadFilename(upload.Filename)
	if err != nil {
		return nil, map[string][]string{"file": {"filename is invalid"}}, err
	}

	media, err := DetectAllowedMedia(originalFilename, upload.File)
	if err != nil {
		return nil, nil, err
	}

	evidenceID := uuid.New()
	filePath, err := s.storage.Path(orgID, evidenceID, storageExt)
	if err != nil {
		return nil, map[string][]string{"file": {"filename is invalid"}}, err
	}
	req.FilePath = &filePath
	req.FileName = &originalFilename
	req.MimeType = &media.MimeType
	req.FileSizeBytes = &upload.Size
	if req.UploadedBy == nil {
		req.UploadedBy = &userID
	}

	if fields, err := req.Validate(); err != nil {
		return nil, fields, err
	}

	relatedType := RelatedEntityType(strings.TrimSpace(req.RelatedEntityType))
	if err := ValidateRelatedEntityExists(ctx, s.lookups, orgID, relatedType, req.RelatedEntityID); err != nil {
		return nil, nil, translateRelatedEntityError(err)
	}

	if _, err := upload.File.Seek(0, io.SeekStart); err != nil {
		return nil, nil, err
	}
	savedPath, err := s.storage.Save(orgID, evidenceID, storageExt, upload.File)
	if err != nil {
		if errors.Is(err, ErrInvalidFilename) {
			return nil, map[string][]string{"file": {"filename is invalid"}}, err
		}
		return nil, nil, err
	}

	item := &Evidence{
		ID:                evidenceID,
		OrganizationID:    orgID,
		RelatedEntityType: relatedType,
		RelatedEntityID:   req.RelatedEntityID,
		EvidenceType:      EvidenceType(strings.TrimSpace(req.EvidenceType)),
		FilePath:          &savedPath,
		FileName:          trimStringPointer(req.FileName),
		MimeType:          &media.MimeType,
		FileSizeBytes:     &upload.Size,
		URL:               req.URL,
		Description:       trimStringPointer(req.Description),
		ValidUntil:        req.ValidUntil,
		ReviewStatus:      ReviewStatus(strings.TrimSpace(*req.ReviewStatus)),
		UploadedBy:        &userID,
	}

	created, err := s.repo.Create(ctx, item)
	if err != nil {
		_ = s.storage.RemoveFile(orgID, evidenceID, savedPath)
		return nil, nil, err
	}
	return created, nil, nil
}

func (s *Service) CreateURL(ctx context.Context, orgID, userID uuid.UUID, req CreateRequest) (*Evidence, map[string][]string, error) {
	validatedURL, fields, err := validateEvidenceURL(req.URL)
	if err != nil {
		return nil, fields, err
	}
	req.URL = validatedURL
	if req.UploadedBy == nil {
		req.UploadedBy = &userID
	}

	if fields, err := req.Validate(); err != nil {
		return nil, fields, err
	}

	relatedType := RelatedEntityType(strings.TrimSpace(req.RelatedEntityType))
	if err := ValidateRelatedEntityExists(ctx, s.lookups, orgID, relatedType, req.RelatedEntityID); err != nil {
		return nil, nil, translateRelatedEntityError(err)
	}

	item := &Evidence{
		ID:                uuid.New(),
		OrganizationID:    orgID,
		RelatedEntityType: relatedType,
		RelatedEntityID:   req.RelatedEntityID,
		EvidenceType:      EvidenceType(strings.TrimSpace(req.EvidenceType)),
		FileName:          trimStringPointer(req.FileName),
		URL:               req.URL,
		Description:       trimStringPointer(req.Description),
		ValidUntil:        req.ValidUntil,
		ReviewStatus:      ReviewStatus(strings.TrimSpace(*req.ReviewStatus)),
		UploadedBy:        &userID,
	}

	created, err := s.repo.Create(ctx, item)
	if err != nil {
		return nil, nil, err
	}
	return created, nil, nil
}

func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (*Evidence, error) {
	item, err := s.repo.GetByID(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	s.enrichRelatedEntityName(ctx, orgID, item)
	return item, nil
}

func (s *Service) List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*Evidence, int, error) {
	filters = normalizeListFilterValues(filters)
	if _, err := ValidateListFilters(&filters); err != nil {
		return nil, 0, err
	}

	filters.Page = normalizePage(filters.Page)
	filters.PageSize = normalizePageSize(filters.PageSize)
	filters.Sort = normalizeEvidenceSort(filters.Sort)
	filters.Order = normalizeListOrder(filters.Order)
	items, total, err := s.repo.List(ctx, orgID, filters)
	if err != nil {
		return nil, 0, err
	}
	if resolver, ok := s.repo.(pageNameResolver); ok && len(items) > 0 {
		ids := make([]uuid.UUID, 0, len(items))
		for _, item := range items {
			if item != nil {
				ids = append(ids, item.ID)
			}
		}
		// A missing or unavailable name must not prevent evidence review.
		names, _ := resolver.PageNames(ctx, orgID, ids)
		for _, item := range items {
			if item != nil {
				if name := names[item.ID]; name != "" {
					item.RelatedEntityName = &name
				}
			}
		}
	} else {
		s.enrichRelatedEntityNames(ctx, orgID, items)
	}
	return items, total, nil
}

func (s *Service) ListByRelated(ctx context.Context, orgID uuid.UUID, entityType RelatedEntityType, entityID uuid.UUID) ([]*Evidence, error) {
	if !entityType.Valid() || entityID == uuid.Nil {
		return nil, ErrInvalid
	}
	items, err := s.repo.ListByRelated(ctx, orgID, entityType, entityID)
	if err != nil {
		return nil, err
	}
	s.enrichRelatedEntityNames(ctx, orgID, items)
	return items, nil
}

func (s *Service) enrichRelatedEntityNames(ctx context.Context, orgID uuid.UUID, items []*Evidence) {
	type key struct {
		kind RelatedEntityType
		id   uuid.UUID
	}
	names := make(map[key]*string, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		k := key{item.RelatedEntityType, item.RelatedEntityID}
		if name, ok := names[k]; ok {
			item.RelatedEntityName = name
			continue
		}
		s.enrichRelatedEntityName(ctx, orgID, item)
		names[k] = item.RelatedEntityName
	}
}

func (s *Service) enrichRelatedEntityName(ctx context.Context, orgID uuid.UUID, item *Evidence) {
	if item == nil {
		return
	}
	name, _ := ResolveRelatedEntityName(ctx, s.lookups, orgID, item.RelatedEntityType, item.RelatedEntityID)
	name = strings.TrimSpace(name)
	if name != "" {
		item.RelatedEntityName = &name
	}
}

func (s *Service) Download(ctx context.Context, orgID, id uuid.UUID) (*Evidence, error) {
	item, err := s.repo.GetByID(ctx, orgID, id)
	if err != nil {
		return nil, err
	}
	if isBlankString(item.FilePath) {
		return nil, ErrNotFound
	}
	return item, nil
}

func (s *Service) Update(ctx context.Context, orgID, id uuid.UUID, callerRole auth.Role, callerUserID uuid.UUID, req UpdateRequest) (*Evidence, map[string][]string, error) {
	if !canReviewEvidence(callerRole) {
		return nil, nil, ErrForbiddenReviewDecision
	}
	if fields, err := req.Validate(); err != nil {
		return nil, fields, err
	}
	if req.ReviewStatus == nil {
		return nil, map[string][]string{"review_status": {"review_status is required"}}, ErrInvalid
	}

	existing, err := s.repo.GetByID(ctx, orgID, id)
	if err != nil {
		return nil, nil, err
	}

	nextStatus := ReviewStatus(strings.TrimSpace(*req.ReviewStatus))
	if existing.ReviewStatus == nextStatus {
		return existing, nil, nil
	}

	var reviewedBy *uuid.UUID
	if nextStatus == ReviewStatusApproved || nextStatus == ReviewStatusRejected {
		reviewedBy = &callerUserID
	}
	if !isAllowedReviewStatusTransition(existing.ReviewStatus, nextStatus) {
		return nil, nil, ErrInvalidReviewStatusTransition
	}

	item, err := s.repo.UpdateReviewStatus(ctx, orgID, id, nextStatus, reviewedBy)
	var sqlErr interface{ SQLState() string }
	if errors.As(err, &sqlErr) && sqlErr.SQLState() == "P5802" {
		return nil, map[string][]string{"review_status": {"A different reviewer must approve this evidence."}}, ErrInvalid
	}
	if err != nil {
		return nil, nil, err
	}
	return item, nil, nil
}

func (s *Service) MarkExpired(ctx context.Context) (int64, error) {
	return s.repo.MarkExpired(ctx)
}

func (s *Service) RunExpiry(ctx context.Context, orgID uuid.UUID, role auth.Role) (int64, error) {
	if !canReviewEvidence(role) {
		return 0, ErrForbiddenReviewDecision
	}
	return s.repo.MarkExpiredForOrg(ctx, orgID)
}

func (s *Service) Delete(ctx context.Context, orgID, id uuid.UUID, callerRole auth.Role) error {
	if !canReviewEvidence(callerRole) {
		return ErrForbiddenDelete
	}
	existing, err := s.repo.GetByID(ctx, orgID, id)
	if err != nil {
		return err
	}
	if err := s.repo.Delete(ctx, orgID, id); err != nil {
		return err
	}
	if existing.FilePath != nil {
		// The committed outbox job retries a failed removal. Never trust a
		// database path as an unrestricted filesystem target.
		_ = s.storage.RemoveFile(orgID, id, *existing.FilePath)
	}
	// The DELETE trigger writes a minimal audit event in the same transaction.
	// A second best-effort record would duplicate the event and copy sensitive
	// fields (including URLs, descriptions and file paths) into audit_logs.
	return nil
}

func (s *Service) DeleteByRelatedEntity(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, relatedType RelatedEntityType, relatedID uuid.UUID) (int64, error) {
	if !relatedType.Valid() || relatedID == uuid.Nil {
		return 0, ErrInvalid
	}
	return s.repo.DeleteByRelatedEntity(ctx, tx, orgID, relatedType, relatedID)
}

type StatsResult struct {
	Total   int
	Pending int
	Expired int
}

func (s *Service) Stats(ctx context.Context, orgID uuid.UUID) (StatsResult, error) {
	return s.repo.Stats(ctx, orgID)
}

func (s *Service) DownloadRoot(orgID uuid.UUID) string {
	return filepath.Clean(filepath.Join(s.storage.BaseDir(), orgID.String()))
}

func ValidateListFilters(filters *ListFilters) (map[string][]string, error) {
	errs := make(map[string][]string)
	if filters == nil {
		return nil, nil
	}
	if filters.EvidenceType != nil && validate.Enum(*filters.EvidenceType, allowedEvidenceTypes) != nil {
		addValidationError(errs, "evidence_type", "evidence_type is invalid")
	}
	if filters.ReviewStatus != nil && validate.Enum(*filters.ReviewStatus, allowedReviewStatuses) != nil {
		addValidationError(errs, "review_status", "review_status is invalid")
	}
	if filters.RelatedEntityType != nil && validate.Enum(*filters.RelatedEntityType, allowedRelatedEntityTypes) != nil {
		addValidationError(errs, "related_entity_type", "related_entity_type is invalid")
	}
	if strings.TrimSpace(filters.Sort) != "" {
		if _, ok := evidenceSortColumns[strings.TrimSpace(filters.Sort)]; !ok {
			addValidationError(errs, "sort", "sort must be one of created_at, updated_at, review_status, evidence_type")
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
	filters.EvidenceType = trimStringPointer(filters.EvidenceType)
	filters.ReviewStatus = trimStringPointer(filters.ReviewStatus)
	filters.RelatedEntityType = trimStringPointer(filters.RelatedEntityType)
	filters.Sort = strings.TrimSpace(filters.Sort)
	filters.Order = strings.TrimSpace(filters.Order)
	return filters
}

func normalizeEvidenceSort(sort string) string {
	if strings.TrimSpace(sort) == "" {
		return defaultEvidenceSort
	}
	return strings.TrimSpace(sort)
}

func normalizeListOrder(order string) string {
	if strings.TrimSpace(order) == "" {
		return defaultListOrder
	}
	return strings.TrimSpace(order)
}

func translateRelatedEntityError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, ErrNotFound) {
		return ErrNotFound
	}
	if errors.Is(err, ErrUnknownRelatedEntity) || errors.Is(err, ErrRelatedEntityTypeUnsupported) {
		return err
	}
	return err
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

func canReviewEvidence(role auth.Role) bool {
	return role == auth.RoleAdmin || role == auth.RoleAIGovernanceManager
}
