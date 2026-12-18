package evidences

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/server"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

const dateLayout = "2006-01-02"
const multipartUploadSlackBytes = 1 << 20

type Handler struct {
	service         *Service
	maxUploadSizeMB int
}

func NewHandler(service *Service, maxUploadSizeMB int) *Handler {
	return &Handler{service: service, maxUploadSizeMB: maxUploadSizeMB}
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgContext(w, r)
	if !ok {
		return
	}

	filters, fields, ok := listFiltersFromQuery(r)
	if !ok {
		server.WriteValidationError(w, "invalid query parameters", fields)
		return
	}
	if fields, err := ValidateListFilters(&filters); err != nil {
		server.WriteValidationError(w, "invalid query parameters", fields)
		return
	}

	items, total, err := h.service.List(r.Context(), orgID, filters)
	if err != nil {
		if errors.Is(err, ErrInvalid) {
			fields, _ := ValidateListFilters(&filters)
			server.WriteValidationError(w, "invalid query parameters", fields)
			return
		}
		server.WriteInternal(w)
		return
	}

	response := make([]Response, 0, len(items))
	for _, item := range items {
		response = append(response, ToResponse(item))
	}

	meta := server.NewPaginationMeta(filters.Page, filters.PageSize, total)
	server.WriteJSON(w, http.StatusOK, response, meta)
}

func (h *Handler) ListByRelated(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgContext(w, r)
	if !ok {
		return
	}

	entityType := RelatedEntityType(strings.TrimSpace(chi.URLParam(r, "entity_type")))
	if !entityType.Valid() {
		server.WriteNotFound(w, "related entity not found")
		return
	}
	entityID, err := uuid.Parse(chi.URLParam(r, "entity_id"))
	if err != nil {
		server.WriteNotFound(w, "related entity not found")
		return
	}

	items, err := h.service.ListByRelated(r.Context(), orgID, entityType, entityID)
	if err != nil {
		if errors.Is(err, ErrInvalid) {
			server.WriteNotFound(w, "related entity not found")
			return
		}
		server.WriteInternal(w)
		return
	}

	response := make([]Response, 0, len(items))
	for _, item := range items {
		response = append(response, ToResponse(item))
	}
	server.WriteJSON(w, http.StatusOK, response, nil)
}

func (h *Handler) Get(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := evidenceRouteContext(w, r)
	if !ok {
		return
	}

	item, err := h.service.Get(r.Context(), orgID, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			server.WriteNotFound(w, "evidence not found")
			return
		}
		server.WriteInternal(w)
		return
	}

	server.WriteJSON(w, http.StatusOK, ToResponse(item), nil)
}

func (h *Handler) Download(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := evidenceRouteContext(w, r)
	if !ok {
		return
	}

	item, err := h.service.Download(r.Context(), orgID, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			server.WriteNotFound(w, "evidence not found")
			return
		}
		server.WriteInternal(w)
		return
	}
	if item.FilePath == nil || !pathWithinRoot(h.service.DownloadRoot(orgID), *item.FilePath) {
		server.WriteNotFound(w, "evidence not found")
		return
	}
	rootPath, err := filepath.Abs(h.service.DownloadRoot(orgID))
	if err != nil {
		server.WriteInternal(w)
		return
	}
	filePath, err := filepath.Abs(*item.FilePath)
	if err != nil {
		server.WriteInternal(w)
		return
	}
	relPath, err := filepath.Rel(rootPath, filePath)
	if err != nil {
		server.WriteInternal(w)
		return
	}
	root, err := os.OpenRoot(rootPath)
	if err != nil {
		server.WriteNotFound(w, "evidence not found")
		return
	}
	defer root.Close()
	file, err := root.Open(relPath)
	if err != nil {
		server.WriteNotFound(w, "evidence not found")
		return
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		server.WriteNotFound(w, "evidence not found")
		return
	}

	w.Header().Set("Content-Disposition", contentDisposition(item))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	if item.MimeType != nil && strings.TrimSpace(*item.MimeType) != "" {
		w.Header().Set("Content-Type", strings.TrimSpace(*item.MimeType))
	}
	http.ServeContent(w, r, filepath.Base(*item.FilePath), info.ModTime(), file)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := evidenceRouteContext(w, r)
	if !ok {
		return
	}
	role, userID, ok := callerContext(w, r)
	if !ok {
		return
	}

	var payload UpdateRequest
	if err := decodeJSON(r, &payload); err != nil {
		server.WriteBadRequestValidationError(w, "invalid request body", []string{"body"})
		return
	}

	item, fields, err := h.service.Update(r.Context(), orgID, id, role, userID, payload)
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalid):
			server.WriteValidationError(w, "invalid request body", fields)
		case errors.Is(err, ErrInvalidReviewStatusTransition):
			server.WriteError(w, http.StatusUnprocessableEntity, server.CodeInvalidReviewStatusTransition, "invalid review status transition", nil)
		case errors.Is(err, ErrForbiddenReviewDecision):
			server.WriteError(w, http.StatusForbidden, server.CodeForbidden, "changing evidence review status requires admin or ai_governance_manager role", nil)
		case errors.Is(err, ErrNotFound):
			server.WriteNotFound(w, "evidence not found")
		default:
			server.WriteInternal(w)
		}
		return
	}

	server.WriteJSON(w, http.StatusOK, ToResponse(item), nil)
}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	orgID, id, ok := evidenceRouteContext(w, r)
	if !ok {
		return
	}
	role, ok := auth.RoleFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "role is required")
		return
	}

	if err := h.service.Delete(r.Context(), orgID, id, auth.Role(role)); err != nil {
		if errors.Is(err, ErrForbiddenDelete) {
			server.WriteForbidden(w, "deleting evidence requires admin or ai_governance_manager role")
			return
		}
		if errors.Is(err, ErrNotFound) {
			server.WriteNotFound(w, "evidence not found")
			return
		}
		server.WriteInternal(w)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) RunExpiry(w http.ResponseWriter, r *http.Request) {
	orgID, ok := auth.OrgIDFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "organization is required")
		return
	}
	role, ok := auth.RoleFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "role is required")
		return
	}

	expired, err := h.service.RunExpiry(r.Context(), orgID, auth.Role(role))
	if errors.Is(err, ErrForbiddenReviewDecision) {
		server.WriteError(w, http.StatusForbidden, server.CodeForbidden, "expiring evidence requires admin or ai_governance_manager role", nil)
		return
	}
	if err != nil {
		server.WriteInternal(w)
		return
	}
	server.WriteJSON(w, http.StatusOK, map[string]int64{"expired": expired}, nil)
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgContext(w, r)
	if !ok {
		return
	}
	userID, ok := userContext(w, r)
	if !ok {
		return
	}

	contentType := strings.ToLower(r.Header.Get("Content-Type"))
	switch {
	case strings.HasPrefix(contentType, "multipart/form-data"):
		h.createMultipart(w, r, orgID, userID)
	case strings.HasPrefix(contentType, "application/json"):
		h.createJSON(w, r, orgID, userID)
	default:
		server.WriteError(w, http.StatusUnsupportedMediaType, server.CodeUnsupportedMedia, "multipart/form-data or application/json is required", nil)
	}
}

func (h *Handler) createMultipart(w http.ResponseWriter, r *http.Request, orgID, userID uuid.UUID) {
	limit := h.maxUploadSizeBytes()
	r.Body = http.MaxBytesReader(w, r.Body, limit+multipartUploadSlackBytes)
	if err := r.ParseMultipartForm(limit); err != nil {
		if isRequestTooLarge(err) {
			writeFileTooLarge(w)
			return
		}
		server.WriteError(w, http.StatusBadRequest, server.CodeBadRequest, "invalid multipart form", nil)
		return
	}

	req, fieldsOK := createRequestFromForm(r.MultipartForm)
	file, header, fileOK := uploadFileFromForm(r.MultipartForm)
	if !fieldsOK || !fileOK {
		fields := map[string][]string{}
		if !fieldsOK {
			fields = map[string][]string{"valid_until": {"valid_until must use YYYY-MM-DD"}}
		}
		if !fileOK {
			fields["file"] = []string{"file is required"}
		}
		server.WriteValidationError(w, "invalid multipart form", fields)
		return
	}
	defer file.Close()
	if header.Size > limit {
		writeFileTooLarge(w)
		return
	}

	item, fields, err := h.service.Create(r.Context(), orgID, userID, req, UploadFile{
		Filename: header.Filename,
		Size:     header.Size,
		File:     file,
	})
	if err != nil {
		switch {
		case errors.Is(err, ErrFileTooLarge):
			writeFileTooLarge(w)
		case errors.Is(err, ErrUnsupportedMediaType):
			server.WriteError(w, http.StatusUnsupportedMediaType, server.CodeUnsupportedMedia, "unsupported evidence media type", nil)
		case errors.Is(err, ErrInvalid), errors.Is(err, ErrFileOrURLRequired), errors.Is(err, ErrInvalidFilename), errors.Is(err, ErrUnknownRelatedEntity), errors.Is(err, ErrRelatedEntityTypeUnsupported):
			server.WriteValidationError(w, "invalid multipart form", fields)
		case errors.Is(err, ErrNotFound):
			server.WriteNotFound(w, "related entity not found")
		default:
			server.WriteInternal(w)
		}
		return
	}

	server.WriteJSON(w, http.StatusCreated, ToResponse(item), nil)
}

func (h *Handler) maxUploadSizeBytes() int64 {
	if h.maxUploadSizeMB <= 0 {
		return 10 << 20
	}
	return int64(h.maxUploadSizeMB) << 20
}

func isRequestTooLarge(err error) bool {
	var maxBytesErr *http.MaxBytesError
	return errors.As(err, &maxBytesErr)
}

func writeFileTooLarge(w http.ResponseWriter) {
	server.WriteError(w, http.StatusRequestEntityTooLarge, server.CodeFileTooLarge, "evidence file exceeds upload size limit", nil)
}

func (h *Handler) createJSON(w http.ResponseWriter, r *http.Request, orgID, userID uuid.UUID) {
	var payload CreateJSONRequest
	if err := decodeJSON(r, &payload); err != nil {
		server.WriteBadRequestValidationError(w, "invalid request body", []string{"body"})
		return
	}
	if strings.TrimSpace(payload.ValidUntil) != "" {
		if _, err := time.Parse(dateLayout, payload.ValidUntil); err != nil {
			server.WriteValidationError(w, "invalid request body", map[string][]string{
				"valid_until": {"valid_until must use YYYY-MM-DD"},
			})
			return
		}
	}

	item, fields, err := h.service.CreateURL(r.Context(), orgID, userID, payload.ToCreateRequest())
	if err != nil {
		switch {
		case errors.Is(err, ErrInvalid), errors.Is(err, ErrFileOrURLRequired), errors.Is(err, ErrInvalidURL), errors.Is(err, ErrInvalidURLScheme), errors.Is(err, ErrUnknownRelatedEntity), errors.Is(err, ErrRelatedEntityTypeUnsupported):
			server.WriteValidationError(w, "invalid request body", fields)
		case errors.Is(err, ErrNotFound):
			server.WriteNotFound(w, "related entity not found")
		default:
			server.WriteInternal(w)
		}
		return
	}

	server.WriteJSON(w, http.StatusCreated, ToResponse(item), nil)
}

func decodeJSON(r *http.Request, dest any) error {
	decoder := json.NewDecoder(r.Body)
	if err := decoder.Decode(dest); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		if err != nil {
			return err
		}
		return errors.New("multiple JSON values")
	}
	return nil
}

func createRequestFromForm(form *multipart.Form) (CreateRequest, bool) {
	req := CreateRequest{
		RelatedEntityType: formValue(form, "related_entity_type"),
		EvidenceType:      formValue(form, "evidence_type"),
	}

	if relatedID := strings.TrimSpace(formValue(form, "related_entity_id")); relatedID != "" {
		if validate.UUID(relatedID) == nil {
			parsed, _ := uuid.Parse(relatedID)
			req.RelatedEntityID = parsed
		}
	}
	if name := strings.TrimSpace(formValue(form, "name")); name != "" {
		req.FileName = &name
	}
	if description := strings.TrimSpace(formValue(form, "description")); description != "" {
		req.Description = &description
	}
	if validUntil := strings.TrimSpace(formValue(form, "valid_until")); validUntil != "" {
		parsed, err := time.Parse(dateLayout, validUntil)
		if err != nil {
			return req, false
		}
		req.ValidUntil = &parsed
	}

	return req, true
}

func uploadFileFromForm(form *multipart.Form) (multipart.File, *multipart.FileHeader, bool) {
	if form == nil || form.File == nil {
		return nil, nil, false
	}
	files := form.File["file"]
	if len(files) == 0 || files[0] == nil {
		return nil, nil, false
	}
	file, err := files[0].Open()
	if err != nil {
		return nil, nil, false
	}
	return file, files[0], true
}

func formValue(form *multipart.Form, key string) string {
	if form == nil || form.Value == nil {
		return ""
	}
	values := form.Value[key]
	if len(values) == 0 {
		return ""
	}
	return values[0]
}

func evidenceRouteContext(w http.ResponseWriter, r *http.Request) (uuid.UUID, uuid.UUID, bool) {
	orgID, ok := orgContext(w, r)
	if !ok {
		return uuid.Nil, uuid.Nil, false
	}

	idValue := chi.URLParam(r, "id")
	if err := validate.UUID(idValue); err != nil {
		server.WriteNotFound(w, "evidence not found")
		return uuid.Nil, uuid.Nil, false
	}
	id, _ := uuid.Parse(idValue)

	return orgID, id, true
}

func listFiltersFromQuery(r *http.Request) (ListFilters, map[string][]string, bool) {
	query := r.URL.Query()
	errs := make(map[string][]string)

	filters := ListFilters{
		DashboardAlert:    query.Get("alert") == "expiring_evidence",
		EvidenceType:      optionalQuery(query.Get("evidence_type")),
		ReviewStatus:      optionalQuery(query.Get("review_status")),
		RelatedEntityType: optionalQuery(query.Get("related_entity_type")),
	}

	pagination, paginationFields := server.ParsePagination(query, server.PaginationOptions{
		AllowedSorts: []string{"created_at", "updated_at", "review_status", "evidence_type"},
		DefaultSort:  "created_at",
	})
	for field, messages := range paginationFields {
		errs[field] = append(errs[field], messages...)
	}
	filters.Page = pagination.Page
	filters.PageSize = pagination.PageSize
	filters.Sort = pagination.Sort
	filters.Order = pagination.Order

	if len(errs) > 0 {
		return filters, errs, false
	}
	return filters, nil, true
}

func optionalQuery(value string) *string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func pathWithinRoot(root, path string) bool {
	rootAbs, err := filepath.Abs(filepath.Clean(root))
	if err != nil {
		return false
	}
	pathAbs, err := filepath.Abs(filepath.Clean(path))
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(rootAbs, pathAbs)
	if err != nil {
		return false
	}
	return rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

func contentDisposition(item *Evidence) string {
	filename := item.ID.String()
	if item.FileName != nil {
		filename = sanitizeDownloadFilename(*item.FileName)
	}
	return mime.FormatMediaType("attachment", map[string]string{"filename": filename})
}

func sanitizeDownloadFilename(filename string) string {
	var builder strings.Builder
	for _, r := range strings.TrimSpace(filename) {
		if r == 0 || r == '\r' || r == '\n' || r < 32 || r == 127 {
			continue
		}
		builder.WriteRune(r)
	}
	cleaned := filepath.Base(builder.String())
	if cleaned == "." || cleaned == string(os.PathSeparator) || strings.TrimSpace(cleaned) == "" {
		return "evidence"
	}
	return cleaned
}

func orgContext(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	orgID, ok := auth.OrgIDFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "organization is required")
		return uuid.Nil, false
	}
	return orgID, true
}

func userContext(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	userID, ok := auth.UserIDFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "user is required")
		return uuid.Nil, false
	}
	return userID, true
}

func callerContext(w http.ResponseWriter, r *http.Request) (auth.Role, uuid.UUID, bool) {
	role, ok := auth.RoleFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "role is required")
		return "", uuid.Nil, false
	}

	userID, ok := auth.UserIDFrom(r.Context())
	if !ok {
		server.WriteUnauthorized(w, "user is required")
		return "", uuid.Nil, false
	}

	return auth.Role(role), userID, true
}
