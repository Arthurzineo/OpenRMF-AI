package reports

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
)

func TestGenerateRejectsInvalidType(t *testing.T) {
	repo := &testReportRepository{}
	handler := NewHandler(&Service{repo: repo, dispatcher: testDispatcher()})

	rec := performGenerate(t, handler, uuid.New(), uuid.New(), map[string]any{
		"type":    "invalid",
		"title":   "Invalid report",
		"filters": map[string]any{},
	})

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusUnprocessableEntity, rec.Body.String())
	}
	if repo.createCalled {
		t.Fatal("repo.Create was called for invalid type")
	}
	if !strings.Contains(rec.Body.String(), "VALIDATION_ERROR") {
		t.Fatalf("body = %s, want validation error", rec.Body.String())
	}
}

func TestGenerateRejectsIncompleteSourceWithoutPersistingReport(t *testing.T) {
	repo := &testReportRepository{}
	dispatcher := NewDispatcher(map[ReportType]Builder{
		ReportTypeRiskRegister: BuilderFunc(func(context.Context, uuid.UUID, map[string]any) (map[string]any, error) {
			return nil, ErrIncompleteReport
		}),
	})
	handler := NewHandler(&Service{repo: repo, dispatcher: dispatcher})
	rec := performGenerate(t, handler, uuid.New(), uuid.New(), map[string]any{
		"type": string(ReportTypeRiskRegister), "title": "Complete risk register",
	})
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "reduce the source dataset or retry") {
		t.Fatalf("incomplete source status=%d body=%s; want actionable 409 without unsupported filter advice", rec.Code, rec.Body.String())
	}
	if repo.createCalled {
		t.Fatal("incomplete report was persisted")
	}
}

func TestGenerateAcceptsAllValidTypesWithInjectedBuilder(t *testing.T) {
	validTypes := []ReportType{
		ReportTypeOrganizationalMaturity,
		ReportTypeCurrentVsTarget,
		ReportTypeGapAnalysis,
		ReportTypeAIProject,
		ReportTypeRiskRegister,
		ReportTypeRiskTreatmentPlan,
		ReportTypePendingEvidence,
	}

	for _, reportType := range validTypes {
		t.Run(string(reportType), func(t *testing.T) {
			repo := &testReportRepository{}
			handler := NewHandler(&Service{repo: repo, dispatcher: testDispatcher()})
			orgID := uuid.New()
			userID := uuid.New()

			rec := performGenerate(t, handler, orgID, userID, map[string]any{
				"type":    string(reportType),
				"title":   "Report " + string(reportType),
				"filters": map[string]any{"scope": "unit-test"},
			})

			if rec.Code != http.StatusCreated {
				t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusCreated, rec.Body.String())
			}
			if repo.created == nil {
				t.Fatal("repo.Create was not called")
			}
			if repo.created.OrganizationID != orgID || repo.created.GeneratedBy == nil || *repo.created.GeneratedBy != userID {
				t.Fatalf("created tenant/user = %s/%v, want %s/%s", repo.created.OrganizationID, repo.created.GeneratedBy, orgID, userID)
			}
			var content map[string]any
			if err := json.Unmarshal(repo.created.Content, &content); err != nil {
				t.Fatalf("content JSON = %s; error = %v", repo.created.Content, err)
			}
			if content["type"] != string(reportType) || content["generated"] != true {
				t.Fatalf("content = %#v, want generated content for %s", content, reportType)
			}

			var payload responseEnvelope[GenerateResponse]
			decodeReportJSON(t, rec.Body.Bytes(), &payload)
			if payload.Data.Type != string(reportType) || payload.Data.Title == "" {
				t.Fatalf("response data = %#v", payload.Data)
			}
			if strings.Contains(rec.Body.String(), "generated") {
				t.Fatalf("generate response should not include full content: %s", rec.Body.String())
			}
		})
	}
}

func TestGetAndListAreTenantScoped(t *testing.T) {
	orgA := uuid.New()
	orgB := uuid.New()
	reportID := uuid.New()
	now := time.Now().UTC()
	repo := &testReportRepository{items: map[uuid.UUID]*Report{
		reportID: {
			ID:             reportID,
			OrganizationID: orgA,
			Type:           ReportTypeRiskRegister,
			Name:           "Risk register",
			Parameters:     json.RawMessage(`{"status":"open"}`),
			Content:        json.RawMessage(`{"rows":[]}`),
			GeneratedAt:    now,
			CreatedAt:      now,
			UpdatedAt:      now,
		},
	}}
	handler := NewHandler(&Service{repo: repo, dispatcher: testDispatcher()})
	router := chi.NewRouter()
	router.Get("/", handler.List)
	router.Get("/{id}", handler.Get)

	req := httptest.NewRequest(http.MethodGet, "/"+reportID.String(), nil)
	req = req.WithContext(auth.WithOrganizationID(req.Context(), orgB))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant GET status = %d, want %d; body = %s", rec.Code, http.StatusNotFound, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req = req.WithContext(auth.WithOrganizationID(req.Context(), orgB))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("cross-tenant list status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var listed responseEnvelope[[]SummaryResponse]
	decodeReportJSON(t, rec.Body.Bytes(), &listed)
	if len(listed.Data) != 0 {
		t.Fatalf("cross-tenant list length = %d, want 0", len(listed.Data))
	}

	req = httptest.NewRequest(http.MethodGet, "/"+reportID.String(), nil)
	req = req.WithContext(auth.WithOrganizationID(req.Context(), orgA))
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("same-tenant GET status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var detail responseEnvelope[DetailResponse]
	decodeReportJSON(t, rec.Body.Bytes(), &detail)
	if !bytes.Contains(detail.Data.Content, []byte(`"rows"`)) {
		t.Fatalf("detail content = %s, want full content", detail.Data.Content)
	}
}

func TestListReturnsSummariesAndNormalizesPagination(t *testing.T) {
	orgID := uuid.New()
	userID := uuid.New()
	reportID := uuid.New()
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	repo := &testReportRepository{items: map[uuid.UUID]*Report{
		reportID: {
			ID:             reportID,
			OrganizationID: orgID,
			Type:           ReportTypeRiskRegister,
			Name:           "Risk register",
			Parameters:     json.RawMessage(`{}`),
			Content:        json.RawMessage(`{"risks":[]}`),
			GeneratedBy:    &userID,
			GeneratedAt:    now,
			CreatedAt:      now,
			UpdatedAt:      now,
		},
	}}
	handler := NewHandler(&Service{repo: repo, dispatcher: testDispatcher()})

	req := httptest.NewRequest(http.MethodGet, "/reports/?type=risk_register&page=1&page_size=500", nil)
	req = req.WithContext(auth.WithOrganizationID(req.Context(), orgID))
	rec := httptest.NewRecorder()
	handler.List(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var payload struct {
		Data []SummaryResponse `json:"data"`
		Meta map[string]int    `json:"meta"`
	}
	decodeReportJSON(t, rec.Body.Bytes(), &payload)
	if len(payload.Data) != 1 || payload.Data[0].ID != reportID || payload.Data[0].GeneratedBy == nil || *payload.Data[0].GeneratedBy != userID {
		t.Fatalf("summaries = %#v", payload.Data)
	}
	if payload.Meta["page_size"] != 100 {
		t.Fatalf("meta = %#v, want page_size capped at 100", payload.Meta)
	}
}

func TestExportJSONReturnsParseableAttachment(t *testing.T) {
	orgID := uuid.New()
	reportID := uuid.New()
	userID := uuid.New()
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	repo := &testReportRepository{items: map[uuid.UUID]*Report{
		reportID: {
			ID:             reportID,
			OrganizationID: orgID,
			Type:           ReportTypeRiskRegister,
			Name:           "Risk register",
			Parameters:     json.RawMessage(`{"status":"open"}`),
			Content:        json.RawMessage(`{"type":"risk_register","risks":[],"total":0}`),
			GeneratedBy:    &userID,
			GeneratedAt:    now,
			CreatedAt:      now,
			UpdatedAt:      now,
		},
	}}
	handler := NewHandler(&Service{repo: repo, dispatcher: testDispatcher()})

	rec := performReportGet(t, handler.ExportJSON, orgID, "/"+reportID.String()+"/export/json")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	if got := rec.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	if got, want := rec.Header().Get("Content-Disposition"), `attachment; filename="report-`+reportID.String()+`.json"`; got != want {
		t.Fatalf("Content-Disposition = %q, want %q", got, want)
	}

	var payload ExportResponse
	decodeReportJSON(t, rec.Body.Bytes(), &payload)
	if payload.ID != reportID.String() || payload.Type != string(ReportTypeRiskRegister) || payload.Name != "Risk register" {
		t.Fatalf("payload = %#v", payload)
	}
	var content map[string]any
	if err := json.Unmarshal(payload.Content, &content); err != nil {
		t.Fatalf("content is not parseable JSON: %v", err)
	}
	if content["type"] != string(ReportTypeRiskRegister) {
		t.Fatalf("content = %#v", content)
	}
}

func TestExportMarkdownReturnsReportTitleForDifferentTypes(t *testing.T) {
	orgID := uuid.New()
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	reportsByID := map[uuid.UUID]*Report{}
	for _, item := range []*Report{
		{
			ID:             uuid.New(),
			OrganizationID: orgID,
			Type:           ReportTypeRiskRegister,
			Name:           "Risk register export",
			Parameters:     json.RawMessage(`{}`),
			Content:        json.RawMessage(`{"type":"risk_register","risks":[{"title":"Model drift","category":"performance","status":"identified","severity_label":"high","latest_measurement":{"residual_score":6}}],"total":1}`),
			GeneratedAt:    now,
			CreatedAt:      now,
			UpdatedAt:      now,
		},
		{
			ID:             uuid.New(),
			OrganizationID: orgID,
			Type:           ReportTypePendingEvidence,
			Name:           "Pending evidence export",
			Parameters:     json.RawMessage(`{}`),
			Content:        json.RawMessage(`{"type":"pending_evidence","items":[{"profile_item":{"code":"GOV-1","title":"Policy","function":"govern","category":"Governance","owner_user_id":"u1","due_date":"2026-06-01T00:00:00Z"},"evidences":[]}],"total":1}`),
			GeneratedAt:    now,
			CreatedAt:      now,
			UpdatedAt:      now,
		},
	} {
		reportsByID[item.ID] = item
	}
	handler := NewHandler(&Service{repo: &testReportRepository{items: reportsByID}, dispatcher: testDispatcher()})

	for reportID, report := range reportsByID {
		rec := performReportGet(t, handler.ExportMarkdown, orgID, "/"+reportID.String()+"/export/markdown")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want %d; body = %s", report.Type, rec.Code, http.StatusOK, rec.Body.String())
		}
		if got := rec.Header().Get("Content-Type"); got != "text/markdown; charset=utf-8" {
			t.Fatalf("%s Content-Type = %q", report.Type, got)
		}
		if got, want := rec.Header().Get("Content-Disposition"), `attachment; filename="report-`+reportID.String()+`.md"`; got != want {
			t.Fatalf("%s Content-Disposition = %q, want %q", report.Type, got, want)
		}
		body := rec.Body.String()
		if strings.TrimSpace(body) == "" || !strings.Contains(body, report.Name) {
			t.Fatalf("%s markdown body = %q, want non-empty body with title %q", report.Type, body, report.Name)
		}
	}
}

func TestExportIsTenantScoped(t *testing.T) {
	orgA := uuid.New()
	orgB := uuid.New()
	reportID := uuid.New()
	now := time.Now().UTC()
	repo := &testReportRepository{items: map[uuid.UUID]*Report{
		reportID: {
			ID:             reportID,
			OrganizationID: orgA,
			Type:           ReportTypeRiskRegister,
			Name:           "Risk register",
			Parameters:     json.RawMessage(`{}`),
			Content:        json.RawMessage(`{"type":"risk_register","risks":[],"total":0}`),
			GeneratedAt:    now,
			CreatedAt:      now,
			UpdatedAt:      now,
		},
	}}
	handler := NewHandler(&Service{repo: repo, dispatcher: testDispatcher()})

	rec := performReportGet(t, handler.ExportJSON, orgB, "/"+reportID.String()+"/export/json")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant JSON export status = %d, want %d; body = %s", rec.Code, http.StatusNotFound, rec.Body.String())
	}
	rec = performReportGet(t, handler.ExportMarkdown, orgB, "/"+reportID.String()+"/export/markdown")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant markdown export status = %d, want %d; body = %s", rec.Code, http.StatusNotFound, rec.Body.String())
	}
}

func TestHandlerValidationAndRouteBranches(t *testing.T) {
	handler := NewHandler(&Service{repo: &testReportRepository{}, dispatcher: testDispatcher()})

	req := httptest.NewRequest(http.MethodPost, "/reports/generate", strings.NewReader(`{"type":"risk_register","title":"x","filters":{},"extra":true}`))
	req.Header.Set("Content-Type", "application/json")
	req = req.WithContext(auth.WithUserID(auth.WithOrganizationID(req.Context(), uuid.New()), uuid.New()))
	rec := httptest.NewRecorder()
	handler.Generate(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown field status = %d, want %d; body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/reports/?page=0&page_size=x", nil)
	req = req.WithContext(auth.WithOrganizationID(req.Context(), uuid.New()))
	rec = httptest.NewRecorder()
	handler.List(rec, req)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("bad list query status = %d, want %d; body = %s", rec.Code, http.StatusUnprocessableEntity, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/reports/not-a-uuid", nil)
	req = req.WithContext(auth.WithOrganizationID(req.Context(), uuid.New()))
	rec = httptest.NewRecorder()
	router := chi.NewRouter()
	router.Get("/{id}", handler.Get)
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("bad id status = %d, want %d; body = %s", rec.Code, http.StatusNotFound, rec.Body.String())
	}
}

func TestMountRegistersReportRoutes(t *testing.T) {
	orgID := uuid.New()
	reportID := uuid.New()
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	handler := NewHandler(&Service{
		repo: &testReportRepository{items: map[uuid.UUID]*Report{
			reportID: {
				ID:             reportID,
				OrganizationID: orgID,
				Type:           ReportTypeRiskRegister,
				Name:           "Risk register",
				Parameters:     json.RawMessage(`{}`),
				Content:        json.RawMessage(`{"risks":[]}`),
				GeneratedAt:    now,
				CreatedAt:      now,
				UpdatedAt:      now,
			},
		}},
		dispatcher: testDispatcher(),
	})
	router := chi.NewRouter()
	Mount(router, handler, passThroughMiddleware, passThroughMiddleware, allowAction)

	req := httptest.NewRequest(http.MethodGet, "/reports/"+reportID.String(), nil)
	req = req.WithContext(auth.WithOrganizationID(req.Context(), orgID))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("mounted GET status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
}

func TestServiceHelpersAndMarkdownFallbacks(t *testing.T) {
	if NewService(Dependencies{}) == nil || NewService(Dependencies{Dispatcher: testDispatcher()}) == nil {
		t.Fatal("service constructors returned nil")
	}
	if _, err := ((*Dispatcher)(nil)).Build(context.Background(), ReportTypeRiskRegister, uuid.New(), nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("nil dispatcher Build() error = %v, want ErrInvalid", err)
	}
	fields := map[string][]string{"type": {"bad"}}
	err := NewValidationError(fields)
	if fieldsFromError(err)["type"][0] != "bad" || err.Error() != ErrInvalid.Error() || !errors.Is(err, ErrInvalid) {
		t.Fatalf("validation error helpers failed: %v %#v", err, fieldsFromError(err))
	}

	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	report := &Report{
		ID:          uuid.New(),
		Type:        ReportTypeRiskRegister,
		Name:        "Fallback report",
		Parameters:  nil,
		Content:     json.RawMessage(`not-json`),
		GeneratedAt: now,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	exported := ToExportResponse(report)
	if string(exported.Parameters) != "{}" {
		t.Fatalf("export parameters = %s, want {}", exported.Parameters)
	}
	markdown, err := RenderMarkdown(report)
	if err != nil {
		t.Fatalf("RenderMarkdown() error = %v", err)
	}
	if !strings.Contains(markdown, "Fallback report") || !strings.Contains(markdown, "raw_content") {
		t.Fatalf("markdown = %q, want fallback content", markdown)
	}
}

func TestServiceGenerateWithNilDispatcherReturnsDomainError(t *testing.T) {
	svc := NewService(Dependencies{Repo: &Repository{}})

	report, fields, err := svc.Generate(context.Background(), uuid.New(), uuid.New(), GenerateRequest{
		Type:  string(ReportTypeRiskRegister),
		Title: "Risk register",
	})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("Generate() error = %v, want ErrInvalid", err)
	}
	if report != nil {
		t.Fatalf("Generate() report = %#v, want nil", report)
	}
	if len(fields["type"]) == 0 {
		t.Fatalf("Generate() fields = %#v, want type error", fields)
	}
}

func performReportGet(t *testing.T, handler http.HandlerFunc, orgID uuid.UUID, target string) *httptest.ResponseRecorder {
	t.Helper()

	router := chi.NewRouter()
	router.Get("/{id}/export/json", handler)
	router.Get("/{id}/export/markdown", handler)
	req := httptest.NewRequest(http.MethodGet, target, nil)
	req = req.WithContext(auth.WithUserID(auth.WithOrganizationID(req.Context(), orgID), uuid.New()))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func testDispatcher() *Dispatcher {
	builders := map[ReportType]Builder{}
	for _, reportType := range CanonicalReportTypes() {
		rt := reportType
		builders[rt] = BuilderFunc(func(ctx context.Context, orgID uuid.UUID, filters map[string]any) (map[string]any, error) {
			return map[string]any{
				"type":      string(rt),
				"generated": true,
			}, nil
		})
	}
	return NewDispatcher(builders)
}

func performGenerate(t *testing.T, handler *Handler, orgID, userID uuid.UUID, body any) *httptest.ResponseRecorder {
	t.Helper()

	payload, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/reports/generate", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	ctx := auth.WithUserID(auth.WithOrganizationID(req.Context(), orgID), userID)
	req = req.WithContext(ctx)
	rec := httptest.NewRecorder()
	handler.Generate(rec, req)
	return rec
}

type responseEnvelope[T any] struct {
	Data T   `json:"data"`
	Meta any `json:"meta,omitempty"`
}

func decodeReportJSON(t *testing.T, body []byte, dest any) {
	t.Helper()
	if err := json.Unmarshal(body, dest); err != nil {
		t.Fatalf("Unmarshal(%s) error = %v", body, err)
	}
}

type testReportRepository struct {
	exportErr    error
	exports      []string
	items        map[uuid.UUID]*Report
	createCalled bool
	created      *Report
}

func (r *testReportRepository) Create(ctx context.Context, report *Report) (*Report, error) {
	r.createCalled = true
	now := time.Now().UTC()
	if report.ID == uuid.Nil {
		report.ID = uuid.New()
	}
	report.GeneratedAt = now
	report.CreatedAt = now
	report.UpdatedAt = now
	clone := *report
	r.created = &clone
	if r.items == nil {
		r.items = map[uuid.UUID]*Report{}
	}
	r.items[report.ID] = &clone
	return report, nil
}

func (r *testReportRepository) List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*Report, int, error) {
	items := []*Report{}
	for _, item := range r.items {
		if item.OrganizationID != orgID {
			continue
		}
		if filters.Type != nil && string(item.Type) != *filters.Type {
			continue
		}
		items = append(items, item)
	}
	return items, len(items), nil
}

func (r *testReportRepository) GetByID(ctx context.Context, orgID, id uuid.UUID) (*Report, error) {
	item, ok := r.items[id]
	if !ok || item.OrganizationID != orgID {
		return nil, ErrNotFound
	}
	return item, nil
}

func passThroughMiddleware(next http.Handler) http.Handler {
	return next
}

func allowAction(action auth.Action) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return next
	}
}

func (r *testReportRepository) RecordExport(ctx context.Context, org, id, actor uuid.UUID, format string) error {
	r.exports = append(r.exports, format)
	return r.exportErr
}
func TestExportFailsClosedOnAuditError(t *testing.T) {
	org, id := uuid.New(), uuid.New()
	repo := &testReportRepository{items: map[uuid.UUID]*Report{id: {ID: id, OrganizationID: org, Name: "Confidential report", Type: ReportTypeRiskRegister}}, exportErr: ErrInvalid}
	h := NewHandler(&Service{repo: repo})
	for format, serve := range map[string]http.HandlerFunc{"json": h.ExportJSON, "markdown": h.ExportMarkdown} {
		rec := performReportGet(t, serve, org, "/"+id.String()+"/export/"+format)
		if rec.Code != 500 || rec.Header().Get("Content-Disposition") != "" || strings.Contains(rec.Body.String(), "Confidential report") {
			t.Fatalf("%s returned data without audit, status=%d", format, rec.Code)
		}
	}
	if len(repo.exports) != 2 {
		t.Fatal("export audit missing")
	}
}
