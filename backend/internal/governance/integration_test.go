//go:build integration

package governance

import (
	"math"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
)

func TestGovernanceIntegration(t *testing.T) {
	deps := newTestServer(t)

	t.Run("CRUD/HappyPath", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		headers := authHeaders(identity)

		created := createGovernanceItem(t, deps, headers, governanceCreateRequest("crud item", string(StatusDraft)))
		if created.ID == uuid.Nil {
			t.Fatalf("expected created id, got nil UUID")
		}

		list := listGovernanceItems(t, deps, headers)
		if len(list) != 1 {
			t.Fatalf("expected list length 1, got %d: %#v", len(list), list)
		}

		got := getGovernanceItem(t, deps, headers, created.ID, http.StatusOK)
		if got.ID != created.ID {
			t.Fatalf("get id = %s, want %s", got.ID, created.ID)
		}

		updatedTitle := "crud item updated"
		resp, body := putJSONWithHeaders(t, itemURL(deps, created.ID), headers, UpdateRequest{Title: &updatedTitle})
		assertStatus(t, resp, http.StatusOK, body)
		var updated responseEnvelope[Response]
		decodeResponseJSON(t, body, &updated)
		if updated.Data.Title != updatedTitle {
			t.Fatalf("updated title = %q, want %q", updated.Data.Title, updatedTitle)
		}

		resp, body = deleteWithHeaders(t, itemURL(deps, created.ID), headers)
		assertStatus(t, resp, http.StatusNoContent, body)

		resp, body = getWithHeaders(t, itemURL(deps, created.ID), headers)
		assertStatus(t, resp, http.StatusNotFound, body)
		assertError(t, body, "NOT_FOUND", "governance item not found")
	})

	t.Run("RBAC/AdminCanEverything", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		headers := authHeaders(identity)

		created := createGovernanceItem(t, deps, headers, governanceCreateRequest("admin item", string(StatusDraft)))
		listGovernanceItems(t, deps, headers)
		getGovernanceItem(t, deps, headers, created.ID, http.StatusOK)

		title := "admin item updated"
		resp, body := putJSONWithHeaders(t, itemURL(deps, created.ID), headers, UpdateRequest{Title: &title})
		assertStatus(t, resp, http.StatusOK, body)

		resp, body = deleteWithHeaders(t, itemURL(deps, created.ID), headers)
		assertStatus(t, resp, http.StatusNoContent, body)
	})

	t.Run("RBAC/AnalystReadOnly", func(t *testing.T) {
		assertReadOnlyRole(t, deps, auth.RoleRiskAnalyst)
	})

	t.Run("RBAC/AuditorReadOnly", func(t *testing.T) {
		assertReadOnlyRole(t, deps, auth.RoleAuditor)
	})

	t.Run("ReviewDates/ActiveAutoFillsTimestamps", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		headers := authHeaders(identity)

		created := createGovernanceItem(t, deps, headers, governanceCreateRequest("active dates", string(StatusActive)))
		if created.LastReviewAt == nil || created.NextReviewAt == nil {
			t.Fatalf("expected review dates to be populated, got last=%v next=%v", created.LastReviewAt, created.NextReviewAt)
		}
		assertNextReviewSixMonthsAfterLast(t, *created.LastReviewAt, *created.NextReviewAt)
	})

	t.Run("ReviewDates/DraftDoesNotAutoFill", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		headers := authHeaders(identity)

		created := createGovernanceItem(t, deps, headers, governanceCreateRequest("draft dates", string(StatusDraft)))
		if created.LastReviewAt != nil || created.NextReviewAt != nil {
			t.Fatalf("expected review dates to be null, got last=%v next=%v", created.LastReviewAt, created.NextReviewAt)
		}
	})

	t.Run("ReviewDates/UpdateTransitionAutoFills", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		headers := authHeaders(identity)

		created := createGovernanceItem(t, deps, headers, governanceCreateRequest("transition dates", string(StatusDraft)))
		status := string(StatusActive)
		resp, body := putJSONWithHeaders(t, itemURL(deps, created.ID), headers, UpdateRequest{Status: &status})
		assertStatus(t, resp, http.StatusOK, body)

		var envelope responseEnvelope[Response]
		decodeResponseJSON(t, body, &envelope)
		if envelope.Data.LastReviewAt == nil || envelope.Data.NextReviewAt == nil {
			t.Fatalf("expected review dates to be populated, got last=%v next=%v", envelope.Data.LastReviewAt, envelope.Data.NextReviewAt)
		}
		assertNextReviewSixMonthsAfterLast(t, *envelope.Data.LastReviewAt, *envelope.Data.NextReviewAt)
	})

	t.Run("CrossTenant/Get404", func(t *testing.T) {
		orgA := registerAndLogin(t, deps)
		orgB := registerSecondOrg(t, deps)

		created := createGovernanceItem(t, deps, authHeaders(orgA), governanceCreateRequest("tenant a item", string(StatusDraft)))
		resp, body := getWithHeaders(t, itemURL(deps, created.ID), authHeaders(orgB))
		assertStatus(t, resp, http.StatusNotFound, body)
		assertError(t, body, "NOT_FOUND", "governance item not found")
	})
}

func assertReadOnlyRole(t *testing.T, deps *testDeps, role auth.Role) {
	t.Helper()

	identity := registerAndLogin(t, deps)
	headers := authHeaders(identity)
	created := createGovernanceItem(t, deps, headers, governanceCreateRequest(string(role)+" item", string(StatusDraft)))
	demoteUserToRole(t, deps, identity, role)

	listGovernanceItems(t, deps, headers)
	getGovernanceItem(t, deps, headers, created.ID, http.StatusOK)

	resp, body := postJSONWithHeaders(t, deps.baseURL+"/api/v1/governance/items", headers, governanceCreateRequest(string(role)+" forbidden create", string(StatusDraft)))
	assertStatus(t, resp, http.StatusForbidden, body)
	assertError(t, body, "FORBIDDEN", "action forbidden")

	title := string(role) + " forbidden update"
	resp, body = putJSONWithHeaders(t, itemURL(deps, created.ID), headers, UpdateRequest{Title: &title})
	assertStatus(t, resp, http.StatusForbidden, body)
	assertError(t, body, "FORBIDDEN", "action forbidden")

	resp, body = deleteWithHeaders(t, itemURL(deps, created.ID), headers)
	assertStatus(t, resp, http.StatusForbidden, body)
	assertError(t, body, "FORBIDDEN", "action forbidden")
}

func createGovernanceItem(t *testing.T, deps *testDeps, headers map[string]string, req CreateRequest) Response {
	t.Helper()

	resp, body := postJSONWithHeaders(t, deps.baseURL+"/api/v1/governance/items", headers, req)
	assertStatus(t, resp, http.StatusCreated, body)

	var envelope responseEnvelope[Response]
	decodeResponseJSON(t, body, &envelope)
	return envelope.Data
}

func listGovernanceItems(t *testing.T, deps *testDeps, headers map[string]string) []Response {
	t.Helper()

	resp, body := getWithHeaders(t, deps.baseURL+"/api/v1/governance/items", headers)
	assertStatus(t, resp, http.StatusOK, body)

	var envelope responseEnvelope[[]Response]
	decodeResponseJSON(t, body, &envelope)
	return envelope.Data
}

func getGovernanceItem(t *testing.T, deps *testDeps, headers map[string]string, id uuid.UUID, wantStatus int) Response {
	t.Helper()

	resp, body := getWithHeaders(t, itemURL(deps, id), headers)
	assertStatus(t, resp, wantStatus, body)
	if wantStatus != http.StatusOK {
		return Response{}
	}

	var envelope responseEnvelope[Response]
	decodeResponseJSON(t, body, &envelope)
	return envelope.Data
}

func governanceCreateRequest(title, status string) CreateRequest {
	maturity := 2
	evidenceRequired := true
	return CreateRequest{
		Type:             string(TypeAIPolicy),
		Title:            title,
		Status:           status,
		MaturityLevel:    &maturity,
		EvidenceRequired: &evidenceRequired,
	}
}

func assertNextReviewSixMonthsAfterLast(t *testing.T, lastReviewAt, nextReviewAt string) {
	t.Helper()

	last, err := time.Parse(timestampLayout, lastReviewAt)
	if err != nil {
		t.Fatalf("parse last_review_at %q: %v", lastReviewAt, err)
	}
	next, err := time.Parse(timestampLayout, nextReviewAt)
	if err != nil {
		t.Fatalf("parse next_review_at %q: %v", nextReviewAt, err)
	}

	wantNext := last.AddDate(0, defaultNextReviewMonths, 0)
	if math.Abs(next.Sub(wantNext).Seconds()) > 1 {
		t.Fatalf("next_review_at = %s, want within 1s of %s", next.Format(timestampLayout), wantNext.Format(timestampLayout))
	}
}

func itemURL(deps *testDeps, id uuid.UUID) string {
	return deps.baseURL + "/api/v1/governance/items/" + id.String()
}
