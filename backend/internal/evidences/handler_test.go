package evidences

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
)

func TestCreateMultipartRejectsExeRenamedPDF(t *testing.T) {
	rec := performEvidenceUpload(t, 1, "malware.pdf", []byte("MZ\x90\x00\x03\x00\x00\x00"))

	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusUnsupportedMediaType, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "UNSUPPORTED_MEDIA_TYPE") {
		t.Fatalf("body = %s, want UNSUPPORTED_MEDIA_TYPE", rec.Body.String())
	}
}

func TestCreateMultipartRejectsFileAboveLimit(t *testing.T) {
	rec := performEvidenceUpload(t, 1, "large.txt", bytes.Repeat([]byte("a"), (1<<20)+1))

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusRequestEntityTooLarge, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "FILE_TOO_LARGE") {
		t.Fatalf("body = %s, want FILE_TOO_LARGE", rec.Body.String())
	}
}

func TestCreateMultipartAcceptsSmallAndLargePDFWithinLimit(t *testing.T) {
	tests := []struct {
		name        string
		maxSizeMB   int
		payloadSize int
	}{
		{name: "small_pdf", maxSizeMB: 1, payloadSize: 128},
		{name: "large_pdf_inside_limit", maxSizeMB: 2, payloadSize: (1 << 20) + 512},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := append([]byte("%PDF-1.7\n"), bytes.Repeat([]byte("a"), tt.payloadSize)...)
			rec := performEvidenceUpload(t, tt.maxSizeMB, "evidence.pdf", body)

			if rec.Code != http.StatusCreated {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusCreated, rec.Body.String())
			}
		})
	}
}

func TestCreateMultipartAcceptsValidWhitelistedFiles(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		body     []byte
	}{
		{name: "pdf", filename: "evidence.pdf", body: []byte("%PDF-1.7\n")},
		{name: "png", filename: "image.png", body: []byte("\x89PNG\r\n\x1a\n")},
		{name: "docx", filename: "document.docx", body: []byte("PK\x03\x04\x14\x00\x06\x00")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := performEvidenceUpload(t, 1, tt.filename, tt.body)

			if rec.Code != http.StatusCreated {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusCreated, rec.Body.String())
			}
		})
	}
}

func TestCreateJSONURLOnlyValidationAndSuccess(t *testing.T) {
	tests := []struct {
		name string
		body map[string]any
		want int
	}{
		{
			name: "valid_url",
			body: map[string]any{
				"related_entity_type": string(RelatedEntityTypeProject),
				"related_entity_id":   uuid.NewString(),
				"evidence_type":       string(EvidenceTypeLink),
				"name":                "external evidence",
				"url":                 "https://example.com/evidence.pdf",
			},
			want: http.StatusCreated,
		},
		{
			name: "file_scheme_rejected",
			body: map[string]any{
				"related_entity_type": string(RelatedEntityTypeProject),
				"related_entity_id":   uuid.NewString(),
				"evidence_type":       string(EvidenceTypeLink),
				"name":                "local file",
				"url":                 "file:///etc/passwd",
			},
			want: http.StatusUnprocessableEntity,
		},
		{
			name: "invalid_scheme_rejected",
			body: map[string]any{
				"related_entity_type": string(RelatedEntityTypeProject),
				"related_entity_id":   uuid.NewString(),
				"evidence_type":       string(EvidenceTypeLink),
				"name":                "ftp file",
				"url":                 "ftp://example.com/evidence.pdf",
			},
			want: http.StatusUnprocessableEntity,
		},
		{
			name: "missing_url_rejected",
			body: map[string]any{
				"related_entity_type": string(RelatedEntityTypeProject),
				"related_entity_id":   uuid.NewString(),
				"evidence_type":       string(EvidenceTypeLink),
				"name":                "missing url",
			},
			want: http.StatusUnprocessableEntity,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := performEvidenceJSONCreate(t, tt.body)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, tt.want, rec.Body.String())
			}
		})
	}
}

func TestHandlerGetDownloadAndListCrossTenantReturnNotFoundOrEmpty(t *testing.T) {
	orgA := uuid.New()
	orgB := uuid.New()
	evidenceID := uuid.New()
	relatedID := uuid.New()
	uploadDir := t.TempDir()
	filePath := filepath.Join(uploadDir, orgA.String(), evidenceID.String()+".pdf")
	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	if err := os.WriteFile(filePath, []byte("%PDF-1.7\n"), 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	fileName := "tenant-a.pdf"
	mimeType := "application/pdf"
	now := time.Now().UTC()
	repo := &testEvidenceRepository{items: map[uuid.UUID]*Evidence{
		evidenceID: {
			ID:                evidenceID,
			OrganizationID:    orgA,
			RelatedEntityType: RelatedEntityTypeProject,
			RelatedEntityID:   relatedID,
			EvidenceType:      EvidenceTypeDocument,
			FilePath:          &filePath,
			FileName:          &fileName,
			MimeType:          &mimeType,
			ReviewStatus:      ReviewStatusPending,
			CreatedAt:         now,
			UpdatedAt:         now,
		},
	}}
	service := &Service{
		repo:    repo,
		storage: NewStorage(uploadDir),
	}
	handler := NewHandler(service, 10)
	router := chi.NewRouter()
	router.Get("/", handler.List)
	router.Get("/{id}", handler.Get)
	router.Get("/{id}/download", handler.Download)

	req := httptest.NewRequest(http.MethodGet, "/"+evidenceID.String(), nil)
	req = req.WithContext(auth.WithOrganizationID(req.Context(), orgB))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("GET status = %d, want %d; body = %s", rec.Code, http.StatusNotFound, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/"+evidenceID.String()+"/download", nil)
	req = req.WithContext(auth.WithOrganizationID(req.Context(), orgB))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("download status = %d, want %d; body = %s", rec.Code, http.StatusNotFound, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(auth.WithOrganizationID(req.Context(), orgB))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var listed responseEnvelope[[]Response]
	decodeEvidenceJSON(t, rec.Body.Bytes(), &listed)
	if len(listed.Data) != 0 {
		t.Fatalf("List(orgB) length = %d, want 0", len(listed.Data))
	}
}

func TestHandlerListByRelatedAndDownloadSuccess(t *testing.T) {
	orgID := uuid.New()
	evidenceID := uuid.New()
	relatedID := uuid.New()
	uploadDir := t.TempDir()
	filePath := filepath.Join(uploadDir, orgID.String(), evidenceID.String()+".pdf")
	if err := os.MkdirAll(filepath.Dir(filePath), 0o755); err != nil {
		t.Fatalf("MkdirAll() error = %v", err)
	}
	body := []byte("%PDF-1.7\n")
	if err := os.WriteFile(filePath, body, 0o644); err != nil {
		t.Fatalf("WriteFile() error = %v", err)
	}

	fileName := "report\r\n.pdf"
	mimeType := "application/pdf"
	size := int64(len(body))
	now := time.Now().UTC()
	repo := &testEvidenceRepository{items: map[uuid.UUID]*Evidence{
		evidenceID: {
			ID:                evidenceID,
			OrganizationID:    orgID,
			RelatedEntityType: RelatedEntityTypeProject,
			RelatedEntityID:   relatedID,
			EvidenceType:      EvidenceTypeDocument,
			FilePath:          &filePath,
			FileName:          &fileName,
			MimeType:          &mimeType,
			FileSizeBytes:     &size,
			ReviewStatus:      ReviewStatusPending,
			CreatedAt:         now,
			UpdatedAt:         now,
		},
	}}
	handler := NewHandler(&Service{repo: repo, storage: NewStorage(uploadDir)}, 10)
	router := chi.NewRouter()
	router.Get("/related/{entity_type}/{entity_id}", handler.ListByRelated)
	router.Get("/{id}/download", handler.Download)

	req := httptest.NewRequest(http.MethodGet, "/related/project/"+relatedID.String(), nil)
	req = req.WithContext(auth.WithOrganizationID(req.Context(), orgID))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("ListByRelated status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var listed responseEnvelope[[]Response]
	decodeEvidenceJSON(t, rec.Body.Bytes(), &listed)
	if len(listed.Data) != 1 || listed.Data[0].ID != evidenceID {
		t.Fatalf("ListByRelated data = %#v, want evidence %s", listed.Data, evidenceID)
	}

	req = httptest.NewRequest(http.MethodGet, "/"+evidenceID.String()+"/download", nil)
	req = req.WithContext(auth.WithOrganizationID(req.Context(), orgID))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("Download status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if rec.Header().Get("Content-Type") != mimeType {
		t.Fatalf("Content-Type = %q, want %q", rec.Header().Get("Content-Type"), mimeType)
	}
	if !strings.Contains(rec.Header().Get("Content-Disposition"), "report.pdf") {
		t.Fatalf("Content-Disposition = %q, want sanitized filename", rec.Header().Get("Content-Disposition"))
	}
	if rec.Body.String() != string(body) {
		t.Fatalf("download body = %q, want %q", rec.Body.String(), string(body))
	}
}

func TestDownloadRejectsSymlinkOutsideTenantRoot(t *testing.T) {
	orgID, evidenceID := uuid.New(), uuid.New()
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.txt")
	if err := os.WriteFile(outside, []byte("outside-secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	orgDir := filepath.Join(root, orgID.String())
	if err := os.Mkdir(orgDir, 0o700); err != nil {
		t.Fatal(err)
	}
	filePath := filepath.Join(orgDir, evidenceID.String()+".txt")
	if err := os.Symlink(outside, filePath); err != nil {
		t.Skipf("symlinks unavailable in this environment: %v", err)
	}
	repo := &testEvidenceRepository{items: map[uuid.UUID]*Evidence{
		evidenceID: {ID: evidenceID, OrganizationID: orgID, FilePath: &filePath},
	}}
	handler := NewHandler(&Service{repo: repo, storage: NewStorage(root)}, 10)
	router := chi.NewRouter()
	router.Get("/{id}/download", handler.Download)
	req := httptest.NewRequest(http.MethodGet, "/"+evidenceID.String()+"/download", nil)
	req = req.WithContext(auth.WithOrganizationID(req.Context(), orgID))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound || strings.Contains(rec.Body.String(), "outside-secret") {
		t.Fatalf("symlink download status=%d body=%q, want 404 without secret", rec.Code, rec.Body.String())
	}
}

func TestMountRegistersEvidenceRoutes(t *testing.T) {
	orgID := uuid.New()
	evidenceID := uuid.New()
	now := time.Now().UTC()
	repo := &testEvidenceRepository{items: map[uuid.UUID]*Evidence{
		evidenceID: {
			ID:                evidenceID,
			OrganizationID:    orgID,
			RelatedEntityType: RelatedEntityTypeProject,
			RelatedEntityID:   uuid.New(),
			EvidenceType:      EvidenceTypeDocument,
			ReviewStatus:      ReviewStatusPending,
			CreatedAt:         now,
			UpdatedAt:         now,
		},
	}}
	handler := NewHandler(NewService(nil, RelatedEntityLookups{}, NewStorage(t.TempDir())), 10)
	handler.service.repo = repo
	router := chi.NewRouter()
	identity := func(next http.Handler) http.Handler { return next }
	requireAction := func(action auth.Action) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler { return next }
	}
	Mount(router, handler, identity, identity, requireAction)

	req := httptest.NewRequest(http.MethodGet, "/evidences/"+evidenceID.String(), nil)
	req = req.WithContext(auth.WithOrganizationID(req.Context(), orgID))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("mounted GET status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
}

func TestRunExpiryRequiresReviewerRole(t *testing.T) {
	orgID := uuid.New()
	evidenceID := uuid.New()
	otherOrgID := uuid.New()
	otherEvidenceID := uuid.New()
	repo := newTestEvidenceRepositoryWithItem(orgID, evidenceID, ReviewStatusApproved)
	repo.items[otherEvidenceID] = &Evidence{ID: otherEvidenceID, OrganizationID: otherOrgID, ReviewStatus: ReviewStatusApproved}
	handler := NewHandler(&Service{repo: repo}, 10)
	router := chi.NewRouter()
	identity := func(next http.Handler) http.Handler { return next }
	requireAction := func(action auth.Action) func(http.Handler) http.Handler {
		return func(next http.Handler) http.Handler { return next }
	}
	Mount(router, handler, identity, identity, requireAction)

	for _, test := range []struct {
		name string
		role auth.Role
		want int
	}{
		{name: "risk analyst forbidden", role: auth.RoleRiskAnalyst, want: http.StatusForbidden},
		{name: "admin allowed", role: auth.RoleAdmin, want: http.StatusOK},
	} {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/evidences/expire", nil)
			ctx := auth.WithOrganizationID(req.Context(), orgID)
			ctx = auth.WithRole(ctx, string(test.role))
			req = req.WithContext(ctx)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != test.want {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, test.want, rec.Body.String())
			}
			if test.want == http.StatusOK && !strings.Contains(rec.Body.String(), `"expired":1`) {
				t.Fatalf("body = %s, want expired count", rec.Body.String())
			}
			if test.want == http.StatusOK {
				if repo.items[evidenceID].ReviewStatus != ReviewStatusExpired {
					t.Fatalf("caller organization evidence status = %q, want expired", repo.items[evidenceID].ReviewStatus)
				}
				if repo.items[otherEvidenceID].ReviewStatus != ReviewStatusApproved {
					t.Fatalf("other organization evidence status = %q, want approved", repo.items[otherEvidenceID].ReviewStatus)
				}
			}
		})
	}
}

func TestToResponseIncludesValidUntil(t *testing.T) {
	validUntil := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	response := ToResponse(&Evidence{ValidUntil: &validUntil})
	if response.ValidUntil == nil || *response.ValidUntil != "2026-12-31" {
		t.Fatalf("valid_until = %#v, want 2026-12-31", response.ValidUntil)
	}
}

func TestHandlerHelpers(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "org", "evidence.pdf")
	outside := filepath.Join(root, "..", "escape.pdf")
	if !pathWithinRoot(root, inside) {
		t.Fatalf("pathWithinRoot(%q, %q) = false, want true", root, inside)
	}
	if pathWithinRoot(root, root) || pathWithinRoot(root, outside) {
		t.Fatalf("pathWithinRoot should reject root itself and escaped path")
	}
	if sanitizeDownloadFilename("\r\n") != "evidence" {
		t.Fatal("sanitizeDownloadFilename(control-only) should return evidence")
	}
	if sanitizeDownloadFilename("../report.pdf") != "report.pdf" {
		t.Fatal("sanitizeDownloadFilename(path) should use basename")
	}
	if NewHandler(newTestEvidenceService(t), 0).maxUploadSizeBytes() != 10<<20 {
		t.Fatal("default max upload size should be 10 MiB")
	}
	if !isRequestTooLarge(&http.MaxBytesError{Limit: 1}) {
		t.Fatal("isRequestTooLarge should detect MaxBytesError")
	}
}

func TestUpdateAuditorCannotApprove(t *testing.T) {
	orgID := uuid.New()
	evidenceID := uuid.New()
	userID := uuid.New()
	repo := newTestEvidenceRepositoryWithItem(orgID, evidenceID, ReviewStatusPending)

	rec := performEvidenceUpdate(t, repo, orgID, userID, auth.RoleAuditor, evidenceID, ReviewStatusApproved)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusForbidden, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "FORBIDDEN") {
		t.Fatalf("body = %s, want FORBIDDEN", rec.Body.String())
	}
	if got := repo.items[evidenceID].ReviewStatus; got != ReviewStatusPending {
		t.Fatalf("review status = %q, want %q", got, ReviewStatusPending)
	}
}

func TestUpdateReviewStatusAllowsValidTransitions(t *testing.T) {
	orgID := uuid.New()
	evidenceID := uuid.New()
	userID := uuid.New()
	repo := newTestEvidenceRepositoryWithItem(orgID, evidenceID, ReviewStatusPending)

	rec := performEvidenceUpdate(t, repo, orgID, userID, auth.RoleAdmin, evidenceID, ReviewStatusApproved)
	if rec.Code != http.StatusOK {
		t.Fatalf("approve status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	item := repo.items[evidenceID]
	if item.ReviewStatus != ReviewStatusApproved {
		t.Fatalf("review status = %q, want %q", item.ReviewStatus, ReviewStatusApproved)
	}
	if item.ReviewedBy == nil || *item.ReviewedBy != userID {
		t.Fatalf("reviewed_by = %v, want %s", item.ReviewedBy, userID)
	}
	if item.ReviewedAt == nil {
		t.Fatalf("reviewed_at is nil, want timestamp")
	}

	rec = performEvidenceUpdate(t, repo, orgID, uuid.New(), auth.RoleRiskAnalyst, evidenceID, ReviewStatusExpired)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("non-reviewer expire status = %d, want %d; body = %s", rec.Code, http.StatusForbidden, rec.Body.String())
	}
	if got := repo.items[evidenceID].ReviewStatus; got != ReviewStatusApproved {
		t.Fatalf("review status after forbidden expire = %q, want %q", got, ReviewStatusApproved)
	}

	rec = performEvidenceUpdate(t, repo, orgID, uuid.New(), auth.RoleAdmin, evidenceID, ReviewStatusExpired)
	if rec.Code != http.StatusOK {
		t.Fatalf("reviewer expire status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if got := repo.items[evidenceID].ReviewStatus; got != ReviewStatusExpired {
		t.Fatalf("review status = %q, want %q", got, ReviewStatusExpired)
	}
}

func TestUpdateReviewStatusRejectsInvalidTransition(t *testing.T) {
	orgID := uuid.New()
	evidenceID := uuid.New()
	repo := newTestEvidenceRepositoryWithItem(orgID, evidenceID, ReviewStatusApproved)

	rec := performEvidenceUpdate(t, repo, orgID, uuid.New(), auth.RoleAdmin, evidenceID, ReviewStatusPending)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusUnprocessableEntity, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "invalid_review_status_transition") {
		t.Fatalf("body = %s, want invalid_review_status_transition", rec.Body.String())
	}
}

func performEvidenceUpload(t *testing.T, maxUploadSizeMB int, filename string, fileBody []byte) *httptest.ResponseRecorder {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	writeFormField(t, writer, "related_entity_type", string(RelatedEntityTypeProject))
	writeFormField(t, writer, "related_entity_id", uuid.NewString())
	writeFormField(t, writer, "evidence_type", string(EvidenceTypeDocument))

	partHeader := make(textproto.MIMEHeader)
	partHeader.Set("Content-Disposition", `form-data; name="file"; filename="`+filename+`"`)
	partHeader.Set("Content-Type", "application/octet-stream")
	part, err := writer.CreatePart(partHeader)
	if err != nil {
		t.Fatalf("CreatePart() error = %v", err)
	}
	if _, err := part.Write(fileBody); err != nil {
		t.Fatalf("part.Write() error = %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("writer.Close() error = %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/evidences", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req = req.WithContext(auth.WithUserID(auth.WithOrganizationID(req.Context(), uuid.New()), uuid.New()))

	handler := NewHandler(newTestEvidenceService(t), maxUploadSizeMB)
	rec := httptest.NewRecorder()
	handler.Create(rec, req)
	return rec
}

func performEvidenceJSONCreate(t *testing.T, body any) *httptest.ResponseRecorder {
	t.Helper()

	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/evidences", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(auth.WithUserID(auth.WithOrganizationID(req.Context(), uuid.New()), uuid.New()))

	handler := NewHandler(newTestEvidenceService(t), 10)
	rec := httptest.NewRecorder()
	handler.Create(rec, req)
	return rec
}

func performEvidenceUpdate(t *testing.T, repo *testEvidenceRepository, orgID, userID uuid.UUID, role auth.Role, evidenceID uuid.UUID, status ReviewStatus) *httptest.ResponseRecorder {
	t.Helper()

	body, err := json.Marshal(UpdateRequest{ReviewStatus: stringPointer(string(status))})
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}

	service := &Service{repo: repo, storage: NewStorage(t.TempDir())}
	handler := NewHandler(service, 10)
	router := chi.NewRouter()
	router.Put("/{id}", handler.Update)

	req := httptest.NewRequest(http.MethodPut, "/"+evidenceID.String(), bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	ctx := auth.WithRole(auth.WithUserID(auth.WithOrganizationID(req.Context(), orgID), userID), string(role))
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)
	return rec
}

type responseEnvelope[T any] struct {
	Data T   `json:"data"`
	Meta any `json:"meta,omitempty"`
}

func decodeEvidenceJSON(t *testing.T, body []byte, dest any) {
	t.Helper()
	if err := json.Unmarshal(body, dest); err != nil {
		t.Fatalf("Unmarshal(%s) error = %v", body, err)
	}
}

func writeFormField(t *testing.T, writer *multipart.Writer, key, value string) {
	t.Helper()

	if err := writer.WriteField(key, value); err != nil {
		t.Fatalf("WriteField(%q) error = %v", key, err)
	}
}

func newTestEvidenceService(t *testing.T) *Service {
	t.Helper()

	return &Service{
		repo: &testEvidenceRepository{},
		lookups: RelatedEntityLookups{
			Projects: RelatedEntityLookupFunc(func(ctx context.Context, orgID, id uuid.UUID) (string, error) {
				return "", nil
			}),
		},
		storage: NewStorage(t.TempDir()),
	}
}

func newTestEvidenceRepositoryWithItem(orgID, evidenceID uuid.UUID, status ReviewStatus) *testEvidenceRepository {
	now := time.Now().UTC()
	return &testEvidenceRepository{items: map[uuid.UUID]*Evidence{
		evidenceID: {
			ID:                evidenceID,
			OrganizationID:    orgID,
			RelatedEntityType: RelatedEntityTypeProject,
			RelatedEntityID:   uuid.New(),
			EvidenceType:      EvidenceTypeDocument,
			ReviewStatus:      status,
			CreatedAt:         now,
			UpdatedAt:         now,
		},
	}}
}

type testEvidenceRepository struct {
	items       map[uuid.UUID]*Evidence
	listFilters ListFilters
	statsOrgID  uuid.UUID
}

func (r *testEvidenceRepository) Create(ctx context.Context, item *Evidence) (*Evidence, error) {
	now := time.Now().UTC()
	item.CreatedAt = now
	item.UpdatedAt = now
	if r.items == nil {
		r.items = map[uuid.UUID]*Evidence{}
	}
	clone := *item
	r.items[item.ID] = &clone
	return item, nil
}

func (r *testEvidenceRepository) List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*Evidence, int, error) {
	r.listFilters = filters
	items := []*Evidence{}
	for _, item := range r.items {
		if item.OrganizationID == orgID {
			items = append(items, item)
		}
	}
	return items, len(items), nil
}

func (r *testEvidenceRepository) ListByRelated(ctx context.Context, orgID uuid.UUID, entityType RelatedEntityType, entityID uuid.UUID) ([]*Evidence, error) {
	items := []*Evidence{}
	for _, item := range r.items {
		if item.OrganizationID == orgID && item.RelatedEntityType == entityType && item.RelatedEntityID == entityID {
			items = append(items, item)
		}
	}
	return items, nil
}

func (r *testEvidenceRepository) GetByID(ctx context.Context, orgID, id uuid.UUID) (*Evidence, error) {
	item, ok := r.items[id]
	if !ok || item.OrganizationID != orgID {
		return nil, ErrNotFound
	}
	return item, nil
}

func (r *testEvidenceRepository) UpdateReviewStatus(ctx context.Context, orgID, id uuid.UUID, reviewStatus ReviewStatus, reviewedBy *uuid.UUID) (*Evidence, error) {
	item, ok := r.items[id]
	if !ok || item.OrganizationID != orgID {
		return nil, ErrNotFound
	}
	now := time.Now().UTC()
	item.ReviewStatus = reviewStatus
	item.UpdatedAt = now
	if reviewedBy != nil {
		item.ReviewedBy = reviewedBy
		item.ReviewedAt = &now
	}
	return item, nil
}

func (r *testEvidenceRepository) MarkExpired(ctx context.Context) (int64, error) {
	var count int64
	now := time.Now().UTC()
	for _, item := range r.items {
		if item.ReviewStatus == ReviewStatusApproved {
			item.ReviewStatus = ReviewStatusExpired
			item.UpdatedAt = now
			count++
		}
	}
	return count, nil
}

func (r *testEvidenceRepository) MarkExpiredForOrg(ctx context.Context, orgID uuid.UUID) (int64, error) {
	var count int64
	now := time.Now().UTC()
	for _, item := range r.items {
		if item.OrganizationID == orgID && item.ReviewStatus == ReviewStatusApproved {
			item.ReviewStatus = ReviewStatusExpired
			item.UpdatedAt = now
			count++
		}
	}
	return count, nil
}

func (r *testEvidenceRepository) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	item, ok := r.items[id]
	if !ok || item.OrganizationID != orgID {
		return ErrNotFound
	}
	delete(r.items, id)
	return nil
}

func (r *testEvidenceRepository) DeleteByRelatedEntity(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, relatedType RelatedEntityType, relatedID uuid.UUID) (int64, error) {
	var count int64
	for id, item := range r.items {
		if item.OrganizationID == orgID && item.RelatedEntityType == relatedType && item.RelatedEntityID == relatedID {
			delete(r.items, id)
			count++
		}
	}
	return count, nil
}

func (r *testEvidenceRepository) Stats(ctx context.Context, orgID uuid.UUID) (StatsResult, error) {
	r.statsOrgID = orgID
	var stats StatsResult
	for _, item := range r.items {
		if item.OrganizationID != orgID {
			continue
		}
		stats.Total++
		if item.ReviewStatus == ReviewStatusPending {
			stats.Pending++
		}
		if item.ReviewStatus == ReviewStatusExpired {
			stats.Expired++
		}
	}
	return stats, nil
}
