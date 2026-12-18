//go:build integration

package organizational_profile

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"testing"

	"github.com/google/uuid"
)

func TestProfileIntegration(t *testing.T) {
	deps := newTestServer(t)
	identity := registerAndLogin(t, deps)
	headers := authHeaders(identity)

	items := []CreateRequest{
		profileCreateRequest(FunctionGovern, "govern none", 3, 3, nil),
		profileCreateRequest(FunctionGovern, "govern low", 2, 3, nil),
		profileCreateRequest(FunctionMap, "map medium", 1, 3, nil),
		profileCreateRequest(FunctionMap, "map high", 1, 4, nil),
		profileCreateRequest(FunctionMeasure, "measure none", 4, 4, nil),
		profileCreateRequest(FunctionMeasure, "measure medium", 2, 4, nil),
		profileCreateRequest(FunctionManage, "manage low", 4, 5, nil),
		profileCreateRequest(FunctionManage, "manage high", 0, 3, nil),
	}
	profileItems := make([]*ProfileItem, 0, len(items))
	for _, item := range items {
		resp, body := postJSONWithHeaders(t, deps.baseURL+"/api/v1/profile/items", headers, item)
		assertStatus(t, resp, http.StatusCreated, body)
		profileItems = append(profileItems, profileItemFromCreateRequest(item))
	}

	handExpected := SummaryResult{
		CurrentScore:       2.1,
		TargetScore:        3.6,
		ProgressPercentage: 58.3,
		ScoresByFunction: map[string]float64{
			"govern":  2.5,
			"map":     1.0,
			"measure": 3.0,
			"manage":  2.0,
		},
		Gaps: GapCounts{None: 2, Low: 2, Medium: 2, High: 2},
	}
	computedExpected := ComputeSummary(profileItems)
	if !reflect.DeepEqual(computedExpected, handExpected) {
		t.Fatalf("ComputeSummary() = %#v, want hand-computed %#v", computedExpected, handExpected)
	}

	t.Run("SummaryHandComputed", func(t *testing.T) {
		got := getSummary(t, deps, headers)
		assertSummaryResult(t, got, handExpected)
	})

	t.Run("GapsFilterByLabel", func(t *testing.T) {
		resp, body := getWithHeaders(t, deps.baseURL+"/api/v1/profile/gaps?gap_label=high", headers)
		assertStatus(t, resp, http.StatusOK, body)

		var envelope responseEnvelope[[]GapItem]
		decodeResponseJSON(t, body, &envelope)
		if len(envelope.Data) != 2 {
			t.Fatalf("expected 2 high gap items, got %d: %#v", len(envelope.Data), envelope.Data)
		}
		for _, item := range envelope.Data {
			if item.GapLabel != GapLabelHigh {
				t.Fatalf("expected only high gap items, got %#v", item)
			}
		}

		var meta struct {
			Counts GapCounts `json:"counts"`
		}
		decodeMeta(t, envelope.Meta, &meta)
		if meta.Counts != (GapCounts{High: 2}) {
			t.Fatalf("counts = %#v, want high=2 only", meta.Counts)
		}
	})

	t.Run("NotApplicableIgnored", func(t *testing.T) {
		status := string(StatusNotApplicable)
		item := profileCreateRequest(FunctionGovern, "ignored not applicable", 0, 5, &status)
		resp, body := postJSONWithHeaders(t, deps.baseURL+"/api/v1/profile/items", headers, item)
		assertStatus(t, resp, http.StatusCreated, body)

		got := getSummary(t, deps, headers)
		assertSummaryResult(t, got, handExpected)
	})

	t.Run("PlanNotesCreateUpdateAndRead", func(t *testing.T) {
		initialNotes := "Initial treatment planning note."
		updatedNotes := "Updated treatment planning note with next steps."
		req := profileCreateRequest(FunctionGovern, "plan notes item", 1, 3, nil)
		req.PlanNotes = &initialNotes

		resp, body := postJSONWithHeaders(t, deps.baseURL+"/api/v1/profile/items", headers, req)
		assertStatus(t, resp, http.StatusCreated, body)

		var created responseEnvelope[Response]
		decodeResponseJSON(t, body, &created)
		if created.Data.PlanNotes == nil || *created.Data.PlanNotes != initialNotes {
			t.Fatalf("created plan_notes = %#v, want %q", created.Data.PlanNotes, initialNotes)
		}

		resp, body = putJSONWithHeaders(t, profileItemURL(deps, created.Data.ID), headers, UpdateRequest{PlanNotes: &updatedNotes})
		assertStatus(t, resp, http.StatusOK, body)

		var updated responseEnvelope[Response]
		decodeResponseJSON(t, body, &updated)
		if updated.Data.PlanNotes == nil || *updated.Data.PlanNotes != updatedNotes {
			t.Fatalf("updated plan_notes = %#v, want %q", updated.Data.PlanNotes, updatedNotes)
		}

		resp, body = getWithHeaders(t, profileItemURL(deps, created.Data.ID), headers)
		assertStatus(t, resp, http.StatusOK, body)

		var fetched responseEnvelope[Response]
		decodeResponseJSON(t, body, &fetched)
		if fetched.Data.PlanNotes == nil || *fetched.Data.PlanNotes != updatedNotes {
			t.Fatalf("fetched plan_notes = %#v, want %q", fetched.Data.PlanNotes, updatedNotes)
		}

		emptyNotes := ""
		resp, body = putJSONWithHeaders(t, profileItemURL(deps, created.Data.ID), headers, UpdateRequest{PlanNotes: &emptyNotes})
		assertStatus(t, resp, http.StatusOK, body)

		var emptied responseEnvelope[Response]
		decodeResponseJSON(t, body, &emptied)
		if emptied.Data.PlanNotes == nil || *emptied.Data.PlanNotes != emptyNotes {
			t.Fatalf("empty plan_notes = %#v, want empty string pointer", emptied.Data.PlanNotes)
		}
	})

	t.Run("ClearPlanResetsPlanningFieldsAndIsTenantScoped", func(t *testing.T) {
		priority := string(PriorityCritical)
		notes := "Follow-up owner action before the steering review."
		dueDate := "2026-06-30"
		status := string(StatusInProgress)
		currentLevel := 2
		targetLevel := 5
		req := profileCreateRequest(FunctionManage, "clear plan item", currentLevel, targetLevel, nil)
		req.Priority = &priority
		req.PlanNotes = &notes
		req.OwnerUserID = &identity.UserID
		req.DueDate = &dueDate
		req.Status = &status

		resp, body := postJSONWithHeaders(t, deps.baseURL+"/api/v1/profile/items", headers, req)
		assertStatus(t, resp, http.StatusCreated, body)

		var created responseEnvelope[Response]
		decodeResponseJSON(t, body, &created)
		if created.Data.Priority == nil || *created.Data.Priority != priority {
			t.Fatalf("created priority = %#v, want %q", created.Data.Priority, priority)
		}
		if created.Data.PlanNotes == nil || *created.Data.PlanNotes != notes {
			t.Fatalf("created plan_notes = %#v, want %q", created.Data.PlanNotes, notes)
		}
		if created.Data.OwnerUserID == nil || *created.Data.OwnerUserID != identity.UserID {
			t.Fatalf("created owner_user_id = %#v, want %s", created.Data.OwnerUserID, identity.UserID)
		}
		if created.Data.DueDate == nil || *created.Data.DueDate != dueDate {
			t.Fatalf("created due_date = %#v, want %q", created.Data.DueDate, dueDate)
		}
		if created.Data.Status == nil || *created.Data.Status != status {
			t.Fatalf("created status = %#v, want %q", created.Data.Status, status)
		}

		otherIdentity := registerAndLogin(t, deps)
		otherHeaders := authHeaders(otherIdentity)
		resp, body = postJSONWithHeaders(t, clearPlanURL(deps, created.Data.ID), otherHeaders, map[string]any{})
		assertStatus(t, resp, http.StatusNotFound, body)

		resp, body = postJSONWithHeaders(t, clearPlanURL(deps, created.Data.ID), headers, map[string]any{})
		assertStatus(t, resp, http.StatusOK, body)

		var cleared responseEnvelope[Response]
		decodeResponseJSON(t, body, &cleared)
		if cleared.Data.Priority != nil {
			t.Fatalf("cleared priority = %#v, want nil", cleared.Data.Priority)
		}
		if cleared.Data.PlanNotes != nil {
			t.Fatalf("cleared plan_notes = %#v, want nil", cleared.Data.PlanNotes)
		}
		if cleared.Data.OwnerUserID != nil {
			t.Fatalf("cleared owner_user_id = %#v, want nil", cleared.Data.OwnerUserID)
		}
		if cleared.Data.DueDate != nil {
			t.Fatalf("cleared due_date = %#v, want nil", cleared.Data.DueDate)
		}
		if cleared.Data.Status == nil || *cleared.Data.Status != string(StatusNotStarted) {
			t.Fatalf("cleared status = %#v, want not_started", cleared.Data.Status)
		}
		if cleared.Data.Title != req.Title {
			t.Fatalf("cleared title = %q, want %q", cleared.Data.Title, req.Title)
		}
		if cleared.Data.CurrentLevel == nil || *cleared.Data.CurrentLevel != currentLevel {
			t.Fatalf("cleared current_level = %#v, want %d", cleared.Data.CurrentLevel, currentLevel)
		}
		if cleared.Data.TargetLevel == nil || *cleared.Data.TargetLevel != targetLevel {
			t.Fatalf("cleared target_level = %#v, want %d", cleared.Data.TargetLevel, targetLevel)
		}
	})
}

func profileCreateRequest(function Function, title string, currentLevel, targetLevel int, status *string) CreateRequest {
	return CreateRequest{
		Function:     string(function),
		Title:        title,
		CurrentLevel: &currentLevel,
		TargetLevel:  &targetLevel,
		Status:       status,
	}
}

func profileItemFromCreateRequest(req CreateRequest) *ProfileItem {
	item := &ProfileItem{
		Function:     Function(req.Function),
		Title:        req.Title,
		CurrentLevel: req.CurrentLevel,
		TargetLevel:  req.TargetLevel,
	}
	if req.Status != nil {
		status := Status(*req.Status)
		item.Status = &status
	}
	return item
}

func getSummary(t *testing.T, deps *testDeps, headers map[string]string) SummaryResult {
	t.Helper()

	resp, body := getWithHeaders(t, deps.baseURL+"/api/v1/profile/summary", headers)
	assertStatus(t, resp, http.StatusOK, body)

	var envelope responseEnvelope[SummaryResult]
	decodeResponseJSON(t, body, &envelope)
	return envelope.Data
}

func profileItemURL(deps *testDeps, id uuid.UUID) string {
	return fmt.Sprintf("%s/api/v1/profile/items/%s", deps.baseURL, id)
}

func clearPlanURL(deps *testDeps, id uuid.UUID) string {
	return fmt.Sprintf("%s/clear-plan", profileItemURL(deps, id))
}

func assertSummaryResult(t *testing.T, got, want SummaryResult) {
	t.Helper()

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("summary = %#v, want %#v", got, want)
	}
}

func decodeMeta(t *testing.T, meta any, dest any) {
	t.Helper()

	payload, err := json.Marshal(meta)
	if err != nil {
		t.Fatalf("marshal meta %#v: %v", meta, err)
	}
	decodeResponseJSON(t, payload, dest)
}
