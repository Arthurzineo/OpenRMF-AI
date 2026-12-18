package dashboard

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/audit"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/evidences"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizational_profile"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/projects"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/risks"
)

type fakeProjectsStats struct {
	orgID uuid.UUID
	out   projects.StatsResult
	err   error
}

func (f *fakeProjectsStats) Stats(ctx context.Context, orgID uuid.UUID) (projects.StatsResult, error) {
	f.orgID = orgID
	if f.err != nil {
		return projects.StatsResult{}, f.err
	}
	return f.out, nil
}

type fakeRisksStats struct {
	orgID uuid.UUID
	out   risks.StatsResult
	err   error
}

func (f *fakeRisksStats) Stats(ctx context.Context, orgID uuid.UUID) (risks.StatsResult, error) {
	f.orgID = orgID
	if f.err != nil {
		return risks.StatsResult{}, f.err
	}
	return f.out, nil
}

type fakeProfileSummary struct {
	orgID uuid.UUID
	out   organizational_profile.SummaryResult
	err   error
}

func (f *fakeProfileSummary) Summary(ctx context.Context, orgID uuid.UUID) (organizational_profile.SummaryResult, error) {
	f.orgID = orgID
	if f.err != nil {
		return organizational_profile.SummaryResult{}, f.err
	}
	return f.out, nil
}

type fakeEvidencesStats struct {
	orgID uuid.UUID
	out   evidences.StatsResult
	err   error
}

func (f *fakeEvidencesStats) Stats(ctx context.Context, orgID uuid.UUID) (evidences.StatsResult, error) {
	f.orgID = orgID
	if f.err != nil {
		return evidences.StatsResult{}, f.err
	}
	return f.out, nil
}

type fakeRecentActivity struct {
	orgID uuid.UUID
	limit int
	out   []audit.RecentActivityItem
	err   error
}

func (f *fakeRecentActivity) RecentActivity(ctx context.Context, orgID uuid.UUID, limit int) ([]audit.RecentActivityItem, error) {
	f.orgID = orgID
	f.limit = limit
	if f.err != nil {
		return nil, f.err
	}
	return f.out, nil
}

func TestServiceSummaryPropagatesOrgIDAndMapsExactShape(t *testing.T) {
	orgID := uuid.New()
	projectsProvider := &fakeProjectsStats{out: projects.StatsResult{
		Total:           12,
		InProduction:    5,
		UnderAssessment: 3,
		HighCriticality: 4,
	}}
	risksProvider := &fakeRisksStats{out: risks.StatsResult{
		Total:          25,
		Critical:       4,
		High:           9,
		Medium:         8,
		Low:            4,
		WithoutOwner:   3,
		OverdueActions: 2,
	}}
	profileProvider := &fakeProfileSummary{out: organizational_profile.SummaryResult{
		CurrentScore:       2.1,
		TargetScore:        4,
		ProgressPercentage: 52.5,
		ScoresByFunction: map[string]float64{
			"govern":  2.4,
			"map":     3.1,
			"measure": 1.8,
			"manage":  2,
		},
	}}
	evidencesProvider := &fakeEvidencesStats{out: evidences.StatsResult{Total: 40, Pending: 12, Expired: 2}}
	recentActivityProvider := &fakeRecentActivity{}

	svc := NewService(projectsProvider, risksProvider, profileProvider, evidencesProvider, recentActivityProvider, fakeAlerts{})
	got, err := svc.Summary(context.Background(), orgID)
	if err != nil {
		t.Fatalf("Summary() error = %v", err)
	}

	if projectsProvider.orgID != orgID || risksProvider.orgID != orgID || profileProvider.orgID != orgID || evidencesProvider.orgID != orgID || recentActivityProvider.orgID != orgID {
		t.Fatalf("org propagation = projects:%s risks:%s profile:%s evidences:%s recent_activity:%s, want %s",
			projectsProvider.orgID, risksProvider.orgID, profileProvider.orgID, evidencesProvider.orgID, recentActivityProvider.orgID, orgID)
	}
	if recentActivityProvider.limit != 10 {
		t.Fatalf("recent_activity limit = %d, want 10", recentActivityProvider.limit)
	}
	if got.Projects.Total != 12 || got.Projects.InProduction != 5 || got.Projects.UnderAssessment != 3 || got.Projects.HighCriticality != 4 {
		t.Fatalf("projects = %#v", got.Projects)
	}
	if got.Risks.Total != 25 || got.Risks.Critical != 4 || got.Risks.High != 9 || got.Risks.Medium != 8 || got.Risks.Low != 4 || got.Risks.WithoutOwner != 3 || got.Risks.OverdueActions != 2 {
		t.Fatalf("risks = %#v", got.Risks)
	}
	if got.Profile.CurrentScore != 2.1 || got.Profile.TargetScore != 4 || got.Profile.ProgressPercentage != 52.5 || got.Profile.ScoresByFunction["govern"] != 2.4 {
		t.Fatalf("profile = %#v", got.Profile)
	}
	if got.Evidences.Total != 40 || got.Evidences.Pending != 12 || got.Evidences.Expired != 2 {
		t.Fatalf("evidences = %#v", got.Evidences)
	}
	if got.RecentActivity == nil || len(got.RecentActivity) != 0 {
		t.Fatalf("recent_activity = %#v, want empty array", got.RecentActivity)
	}
}

func TestServiceSummaryMapsRecentActivityInProviderOrderAndAllowsNilUserName(t *testing.T) {
	orgID := uuid.New()
	entityID1 := uuid.New()
	entityID2 := uuid.New()
	userName1 := "Ada Lovelace"
	userName2 := "Grace Hopper"
	at1 := time.Date(2026, 5, 20, 15, 0, 0, 0, time.UTC)
	at2 := at1.Add(-1 * time.Hour)
	at3 := at1.Add(-2 * time.Hour)
	recentActivityProvider := &fakeRecentActivity{out: []audit.RecentActivityItem{
		{Action: "risk.created", EntityType: "risk", EntityID: &entityID1, UserName: &userName1, At: at1},
		{Action: "evidence.uploaded", EntityType: "evidence", EntityID: &entityID2, UserName: &userName2, At: at2},
		{Action: "project.updated", EntityType: "project", EntityID: nil, UserName: nil, At: at3},
	}}
	svc := NewService(
		&fakeProjectsStats{},
		&fakeRisksStats{},
		&fakeProfileSummary{out: organizational_profile.SummaryResult{ScoresByFunction: map[string]float64{}}},
		&fakeEvidencesStats{},
		recentActivityProvider, fakeAlerts{},
	)

	got, err := svc.Summary(context.Background(), orgID)
	if err != nil {
		t.Fatalf("Summary() error = %v", err)
	}

	if len(got.RecentActivity) != 3 {
		t.Fatalf("recent_activity length = %d, want 3", len(got.RecentActivity))
	}
	if got.RecentActivity[0].Action != "risk.created" || got.RecentActivity[1].Action != "evidence.uploaded" || got.RecentActivity[2].Action != "project.updated" {
		t.Fatalf("recent_activity order/actions = %#v", got.RecentActivity)
	}
	if got.RecentActivity[2].UserName != nil {
		t.Fatalf("recent_activity[2].user_name = %q, want nil", *got.RecentActivity[2].UserName)
	}
	if got.RecentActivity[2].EntityID != nil {
		t.Fatalf("recent_activity[2].entity_id = %s, want nil", *got.RecentActivity[2].EntityID)
	}
}

func TestHandlerSummaryReturnsSection19RootKeysWithoutEnvelope(t *testing.T) {
	orgID := uuid.New()
	svc := NewService(
		&fakeProjectsStats{out: projects.StatsResult{Total: 12, InProduction: 5, UnderAssessment: 3, HighCriticality: 4}},
		&fakeRisksStats{out: risks.StatsResult{Total: 25, Critical: 4, High: 9, Medium: 8, Low: 4, WithoutOwner: 3, OverdueActions: 2}},
		&fakeProfileSummary{out: organizational_profile.SummaryResult{
			CurrentScore:       2.1,
			TargetScore:        4,
			ProgressPercentage: 52.5,
			ScoresByFunction:   map[string]float64{"govern": 2.4, "map": 3.1, "measure": 1.8, "manage": 2},
		}},
		&fakeEvidencesStats{out: evidences.StatsResult{Total: 40, Pending: 12, Expired: 2}},
		&fakeRecentActivity{}, fakeAlerts{},
	)
	handler := NewHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/summary", nil)
	req = req.WithContext(auth.WithOrganizationID(req.Context(), orgID))
	rec := httptest.NewRecorder()
	handler.Summary(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var payload map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("response JSON error = %v; body = %s", err, rec.Body.String())
	}
	assertKeys(t, payload, []string{"projects", "risks", "profile", "alerts", "evidences", "recent_activity"})
	if _, ok := payload["data"]; ok {
		t.Fatalf("response included envelope data key: %s", rec.Body.String())
	}

	assertNestedKeys(t, payload["projects"], []string{"total", "in_production", "under_assessment", "high_criticality"})
	assertNestedKeys(t, payload["risks"], []string{"total", "critical", "high", "medium", "low", "without_owner", "overdue_actions"})
	assertNestedKeys(t, payload["profile"], []string{"current_score", "target_score", "progress_percentage", "scores_by_function"})
	assertNestedKeys(t, payload["evidences"], []string{"total", "pending", "expired"})
	assertNestedKeys(t, objectField(t, payload["profile"], "scores_by_function"), []string{"govern", "map", "measure", "manage"})

	var recent []RecentActivity
	if err := json.Unmarshal(payload["recent_activity"], &recent); err != nil {
		t.Fatalf("recent_activity JSON error = %v", err)
	}
	if len(recent) != 0 {
		t.Fatalf("recent_activity length = %d, want 0", len(recent))
	}
}

func TestServiceSummaryReturnsProviderError(t *testing.T) {
	boom := errors.New("stats unavailable")
	svc := NewService(
		&fakeProjectsStats{err: boom},
		&fakeRisksStats{},
		&fakeProfileSummary{},
		&fakeEvidencesStats{},
		&fakeRecentActivity{}, fakeAlerts{},
	)

	if _, err := svc.Summary(context.Background(), uuid.New()); !errors.Is(err, boom) {
		t.Fatalf("Summary() error = %v, want boom", err)
	}
}

func TestHandlerSummaryRequiresOrganization(t *testing.T) {
	handler := NewHandler(NewService(
		&fakeProjectsStats{},
		&fakeRisksStats{},
		&fakeProfileSummary{},
		&fakeEvidencesStats{},
		&fakeRecentActivity{}, fakeAlerts{},
	))

	req := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard/summary", nil)
	rec := httptest.NewRecorder()
	handler.Summary(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusUnauthorized, rec.Body.String())
	}
}

func TestMountRegistersSummaryRoute(t *testing.T) {
	orgID := uuid.New()
	svc := NewService(
		&fakeProjectsStats{},
		&fakeRisksStats{},
		&fakeProfileSummary{out: organizational_profile.SummaryResult{ScoresByFunction: map[string]float64{}}},
		&fakeEvidencesStats{},
		&fakeRecentActivity{}, fakeAlerts{},
	)
	router := chi.NewRouter()
	Mount(router, NewHandler(svc), passThroughMiddleware, passThroughMiddleware, allowAction)

	req := httptest.NewRequest(http.MethodGet, "/dashboard/summary", nil)
	req = req.WithContext(auth.WithOrganizationID(req.Context(), orgID))
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
}

func assertNestedKeys(t *testing.T, raw json.RawMessage, want []string) {
	t.Helper()
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("nested JSON error = %v; raw = %s", err, string(raw))
	}
	assertKeys(t, payload, want)
}

func objectField(t *testing.T, raw json.RawMessage, field string) json.RawMessage {
	t.Helper()
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("object JSON error = %v; raw = %s", err, string(raw))
	}
	return payload[field]
}

func assertKeys(t *testing.T, payload map[string]json.RawMessage, want []string) {
	t.Helper()
	got := make([]string, 0, len(payload))
	for key := range payload {
		got = append(got, key)
	}
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("keys = %v, want %v", got, want)
	}
}

func passThroughMiddleware(next http.Handler) http.Handler {
	return next
}

func allowAction(action auth.Action) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return next
	}
}

type fakeAlerts struct{}

func (fakeAlerts) Alerts(context.Context, uuid.UUID) (Alerts, error) {
	return Alerts{ReviewsDue: 2}, nil
}

func TestDashboardAuditVisibility(t *testing.T) {
	h := NewHandler(NewService(&fakeProjectsStats{}, &fakeRisksStats{}, &fakeProfileSummary{out: organizational_profile.SummaryResult{ScoresByFunction: map[string]float64{}}}, &fakeEvidencesStats{}, &fakeRecentActivity{out: []audit.RecentActivityItem{{Action: "risk.created"}}}, fakeAlerts{}))
	for role, want := range map[string]int{"admin": 1, "ai_governance_manager": 1, "auditor": 1, "project_owner": 0, "risk_analyst": 0, "": 0} {
		req := httptest.NewRequest(http.MethodGet, "/dashboard/summary", nil)
		ctx := auth.WithRole(auth.WithOrganizationID(req.Context(), uuid.New()), role)
		rec := httptest.NewRecorder()
		h.Summary(rec, req.WithContext(ctx))
		var payload struct {
			Activity []RecentActivity `json:"recent_activity"`
		}
		if rec.Code != 200 || json.Unmarshal(rec.Body.Bytes(), &payload) != nil || payload.Activity == nil || len(payload.Activity) != want {
			t.Errorf("role %q: status %d, got %d activities; want %d", role, rec.Code, len(payload.Activity), want)
		}
	}
}
