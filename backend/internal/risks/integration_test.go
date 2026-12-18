//go:build integration

package risks

import (
	"net/http"
	"reflect"
	"testing"

	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
)

func TestRisksIntegration(t *testing.T) {
	deps := newTestServer(t)

	t.Run("CRUD/HappyPath", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		created := createRisk(t, deps, identity, riskPayload("crud risk", "privacy", "new", 2, 3))
		if created.ID.String() == "" {
			t.Fatal("expected created id")
		}

		items, _ := listRisks(t, deps, identity, "")
		if len(items) != 1 {
			t.Fatalf("list length = %d, want 1", len(items))
		}

		got := getRisk(t, deps, identity, created.ID.String(), http.StatusOK)
		if got.ID != created.ID {
			t.Fatalf("get id = %s, want %s", got.ID, created.ID)
		}

		update := map[string]any{"title": "crud risk updated", "status": "under_review", "category": "security"}
		updated := updateRisk(t, deps, identity, created.ID.String(), update, http.StatusOK)
		if updated.Title != "crud risk updated" || updated.Status != "under_review" || updated.Category != "security" {
			t.Fatalf("updated risk = %#v", updated)
		}

		resp, body := requestJSON(t, http.MethodDelete, riskURL(deps, created.ID.String()), authHeaders(identity), nil)
		assertStatus(t, resp, http.StatusNoContent, body)

		resp, body = requestJSON(t, http.MethodGet, riskURL(deps, created.ID.String()), authHeaders(identity), nil)
		assertStatus(t, resp, http.StatusNotFound, body)
		assertError(t, body, "NOT_FOUND", "risk not found")
	})

	t.Run("Severity/AutoComputed", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		created := createRisk(t, deps, identity, riskPayload("severity high", "privacy", "new", 4, 4))
		assertRiskSeverity(t, created, 16, "high")

		updated := updateRisk(t, deps, identity, created.ID.String(), map[string]any{"impact": 5}, http.StatusOK)
		assertRiskSeverity(t, updated, 20, "critical")
	})

	t.Run("Filters/SeverityHighAndCritical", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		createRisk(t, deps, identity, riskPayload("medium risk", "privacy", "new", 2, 3))
		createRisk(t, deps, identity, riskPayload("high risk", "privacy", "new", 3, 4))
		createRisk(t, deps, identity, riskPayload("critical risk", "privacy", "new", 4, 5))

		items, _ := listRisks(t, deps, identity, "?severity=high&severity=critical&sort=severity&order=asc")
		assertRiskTitles(t, items, []string{"high risk", "critical risk"})
	})

	t.Run("Filters/StatusAndCategory", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		createRisk(t, deps, identity, riskPayload("new privacy", "privacy", "new", 2, 3))
		createRisk(t, deps, identity, riskPayload("review privacy", "privacy", "under_review", 2, 3))
		createRisk(t, deps, identity, riskPayload("new security", "security", "new", 2, 3))

		items, _ := listRisks(t, deps, identity, "?status=new&category=privacy")
		assertRiskTitles(t, items, []string{"new privacy"})
	})

	t.Run("Filters/PaginationSortAsc", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		createRisk(t, deps, identity, riskPayload("oldest", "privacy", "new", 1, 5))
		createRisk(t, deps, identity, riskPayload("middle", "security", "new", 2, 5))
		createRisk(t, deps, identity, riskPayload("newest", "bias", "new", 3, 5))

		items, meta := listRisks(t, deps, identity, "?page=1&page_size=2&sort=created_at&order=asc")
		assertRiskTitles(t, items, []string{"oldest", "middle"})
		assertMeta(t, meta, 1, 2, 3, 2)
	})

	t.Run("CrossTenant/ListIsolation", func(t *testing.T) {
		orgA := registerAndLogin(t, deps)
		orgB := registerAndLogin(t, deps)
		createRisk(t, deps, orgA, riskPayload("org a risk", "privacy", "new", 2, 3))
		createRisk(t, deps, orgB, riskPayload("org b risk", "privacy", "new", 2, 3))

		items, _ := listRisks(t, deps, orgA, "")
		assertRiskTitles(t, items, []string{"org a risk"})
	})

	t.Run("CrossTenant/Get404", func(t *testing.T) {
		orgA := registerAndLogin(t, deps)
		orgB := registerAndLogin(t, deps)
		risk := createRisk(t, deps, orgA, riskPayload("foreign get", "privacy", "new", 2, 3))

		resp, body := requestJSON(t, http.MethodGet, riskURL(deps, risk.ID.String()), authHeaders(orgB), nil)
		assertStatus(t, resp, http.StatusNotFound, body)
		assertError(t, body, "NOT_FOUND", "risk not found")
	})

	t.Run("CrossTenant/Update404", func(t *testing.T) {
		orgA := registerAndLogin(t, deps)
		orgB := registerAndLogin(t, deps)
		risk := createRisk(t, deps, orgA, riskPayload("foreign update", "privacy", "new", 2, 3))

		updateRisk(t, deps, orgB, risk.ID.String(), map[string]any{"title": "blocked"}, http.StatusNotFound)
	})

	t.Run("CrossTenant/Delete404", func(t *testing.T) {
		orgA := registerAndLogin(t, deps)
		orgB := registerAndLogin(t, deps)
		risk := createRisk(t, deps, orgA, riskPayload("foreign delete", "privacy", "new", 2, 3))

		resp, body := requestJSON(t, http.MethodDelete, riskURL(deps, risk.ID.String()), authHeaders(orgB), nil)
		assertStatus(t, resp, http.StatusNotFound, body)
		assertError(t, body, "NOT_FOUND", "risk not found")
	})

	t.Run("ProjectScopedList/HappyPath", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		projectA := createProject(t, deps, identity, "project a")
		projectB := createProject(t, deps, identity, "project b")
		payloadA1 := riskPayload("project risk one", "privacy", "new", 2, 3)
		payloadA1["project_id"] = projectA.ID.String()
		payloadA2 := riskPayload("project risk two", "security", "new", 2, 4)
		payloadA2["project_id"] = projectA.ID.String()
		payloadB := riskPayload("other project risk", "bias", "new", 3, 3)
		payloadB["project_id"] = projectB.ID.String()
		createRisk(t, deps, identity, payloadA1)
		createRisk(t, deps, identity, payloadA2)
		createRisk(t, deps, identity, payloadB)

		items, _ := listProjectRisks(t, deps, identity, projectA.ID.String(), "")
		assertRiskTitles(t, items, []string{"project risk two", "project risk one"})
	})

	t.Run("ProjectScopedList/ForeignProject404", func(t *testing.T) {
		orgA := registerAndLogin(t, deps)
		orgB := registerAndLogin(t, deps)
		project := createProject(t, deps, orgA, "org a project")

		resp, body := requestJSON(t, http.MethodGet, deps.baseURL+"/api/v1/projects/"+project.ID.String()+"/risks/", authHeaders(orgB), nil)
		assertStatus(t, resp, http.StatusNotFound, body)
		assertError(t, body, "NOT_FOUND", "project not found")
	})

	t.Run("RBAC/AuditorReadOnly", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		risk := createRisk(t, deps, identity, riskPayload("auditor visible", "privacy", "new", 2, 3))
		setMemberRole(t, deps, identity.OrgID, identity.UserID, auth.RoleAuditor)

		resp, body := requestJSON(t, http.MethodGet, riskURL(deps, risk.ID.String()), authHeaders(identity), nil)
		assertStatus(t, resp, http.StatusOK, body)
		resp, body = requestJSON(t, http.MethodPost, deps.baseURL+"/api/v1/risks/", authHeaders(identity), riskPayload("blocked create", "privacy", "new", 2, 3))
		assertStatus(t, resp, http.StatusForbidden, body)
		resp, body = requestJSON(t, http.MethodPut, riskURL(deps, risk.ID.String()), authHeaders(identity), map[string]any{"title": "blocked"})
		assertStatus(t, resp, http.StatusForbidden, body)
		resp, body = requestJSON(t, http.MethodDelete, riskURL(deps, risk.ID.String()), authHeaders(identity), nil)
		assertStatus(t, resp, http.StatusForbidden, body)
	})

	t.Run("Validation/RequestAndQueryErrors", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		project := createProject(t, deps, identity, "validation project")

		resp, body := requestJSON(t, http.MethodPost, deps.baseURL+"/api/v1/risks/", authHeaders(identity), map[string]any{
			"title":          "bad risk",
			"source":         "manual",
			"category":       "privacy",
			"unknown_field":  true,
			"impact":         2,
			"probability":    3,
			"treatment_plan": "bad",
		})
		assertStatus(t, resp, http.StatusBadRequest, body)

		resp, body = requestJSON(t, http.MethodPost, deps.baseURL+"/api/v1/risks/", authHeaders(identity), map[string]any{
			"title":              "",
			"source":             "bogus",
			"category":           "privacy",
			"impact":             7,
			"probability":        0,
			"treatment_decision": "bogus",
		})
		assertStatus(t, resp, http.StatusUnprocessableEntity, body)

		resp, body = requestJSON(t, http.MethodGet, deps.baseURL+"/api/v1/risks/?owner_user_id=bad&sort=bogus", authHeaders(identity), nil)
		assertStatus(t, resp, http.StatusUnprocessableEntity, body)

		resp, body = requestJSON(t, http.MethodGet, deps.baseURL+"/api/v1/projects/"+project.ID.String()+"/risks/?project_id="+project.ID.String(), authHeaders(identity), nil)
		assertStatus(t, resp, http.StatusUnprocessableEntity, body)
	})

	t.Run("Fields/TreatmentDecisionAndUnscored", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		payload := map[string]any{
			"title":              "accepted unscored risk",
			"source":             "manual",
			"category":           "operational",
			"status":             "accepted",
			"treatment_decision": "accept",
		}
		created := createRisk(t, deps, identity, payload)
		if created.Severity != nil || created.SeverityLabel != "" {
			t.Fatalf("severity = %#v %q, want nil/empty", created.Severity, created.SeverityLabel)
		}
		if created.TreatmentDecision == nil || *created.TreatmentDecision != "accept" {
			t.Fatalf("treatment_decision = %#v, want accept", created.TreatmentDecision)
		}

		updated := updateRisk(t, deps, identity, created.ID.String(), map[string]any{"treatment_decision": "monitor"}, http.StatusOK)
		if updated.TreatmentDecision == nil || *updated.TreatmentDecision != "monitor" {
			t.Fatalf("treatment_decision = %#v, want monitor", updated.TreatmentDecision)
		}
	})
}

func riskPayload(title, category, status string, impact, probability int) map[string]any {
	return map[string]any{
		"title":       title,
		"source":      "manual",
		"category":    category,
		"status":      status,
		"impact":      impact,
		"probability": probability,
	}
}

func createRisk(t *testing.T, deps *testDeps, identity registeredIdentity, payload map[string]any) Response {
	t.Helper()

	resp, body := requestJSON(t, http.MethodPost, deps.baseURL+"/api/v1/risks/", authHeaders(identity), payload)
	assertStatus(t, resp, http.StatusCreated, body)

	var got responseEnvelope[Response]
	decodeResponseJSON(t, body, &got)
	return got.Data
}

func listRisks(t *testing.T, deps *testDeps, identity registeredIdentity, query string) ([]Response, paginationMeta) {
	t.Helper()

	resp, body := requestJSON(t, http.MethodGet, deps.baseURL+"/api/v1/risks/"+query, authHeaders(identity), nil)
	assertStatus(t, resp, http.StatusOK, body)

	var got responseEnvelope[[]Response]
	decodeResponseJSON(t, body, &got)
	var meta paginationMeta
	decodeMeta(t, got.Meta, &meta)
	return got.Data, meta
}

func listProjectRisks(t *testing.T, deps *testDeps, identity registeredIdentity, projectID, query string) ([]Response, paginationMeta) {
	t.Helper()

	resp, body := requestJSON(t, http.MethodGet, deps.baseURL+"/api/v1/projects/"+projectID+"/risks/"+query, authHeaders(identity), nil)
	assertStatus(t, resp, http.StatusOK, body)

	var got responseEnvelope[[]Response]
	decodeResponseJSON(t, body, &got)
	var meta paginationMeta
	decodeMeta(t, got.Meta, &meta)
	return got.Data, meta
}

func getRisk(t *testing.T, deps *testDeps, identity registeredIdentity, id string, want int) Response {
	t.Helper()

	resp, body := requestJSON(t, http.MethodGet, riskURL(deps, id), authHeaders(identity), nil)
	assertStatus(t, resp, want, body)
	if want != http.StatusOK {
		return Response{}
	}
	var got responseEnvelope[Response]
	decodeResponseJSON(t, body, &got)
	return got.Data
}

func updateRisk(t *testing.T, deps *testDeps, identity registeredIdentity, id string, payload map[string]any, want int) Response {
	t.Helper()

	resp, body := requestJSON(t, http.MethodPut, riskURL(deps, id), authHeaders(identity), payload)
	assertStatus(t, resp, want, body)
	if want != http.StatusOK {
		return Response{}
	}
	var got responseEnvelope[Response]
	decodeResponseJSON(t, body, &got)
	return got.Data
}

func riskURL(deps *testDeps, id string) string {
	return deps.baseURL + "/api/v1/risks/" + id
}

func assertRiskSeverity(t *testing.T, got Response, severity int, label string) {
	t.Helper()
	if got.Severity == nil || *got.Severity != severity || got.SeverityLabel != label {
		t.Fatalf("severity = %v %q, want %d %q", got.Severity, got.SeverityLabel, severity, label)
	}
}

func assertRiskTitles(t *testing.T, got []Response, want []string) {
	t.Helper()

	titles := make([]string, 0, len(got))
	for _, item := range got {
		titles = append(titles, item.Title)
	}
	if !reflect.DeepEqual(titles, want) {
		t.Fatalf("titles = %#v, want %#v", titles, want)
	}
}

func assertMeta(t *testing.T, got paginationMeta, page, pageSize, total, totalPages int) {
	t.Helper()
	want := paginationMeta{Page: page, PageSize: pageSize, Total: total, TotalPages: totalPages}
	if got != want {
		t.Fatalf("meta = %#v, want %#v", got, want)
	}
}
