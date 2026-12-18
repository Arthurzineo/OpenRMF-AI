//go:build integration

package measurements

import (
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/risks"
)

func TestMeasurementsIntegration(t *testing.T) {
	deps := newTestServer(t)

	t.Run("Repository/LatestByRiskIDsBatchAndTenant", func(t *testing.T) {
		orgA := registerAndLogin(t, deps)
		orgB := registerAndLogin(t, deps)
		riskA := createRisk(t, deps, orgA, "batch measured risk")
		unmeasured := createRisk(t, deps, orgA, "batch unmeasured risk")
		foreignRisk := createRisk(t, deps, orgB, "batch foreign risk")
		createMeasurement(t, deps, orgA, riskA.ID, measurementPayload(1, 2, nil, nil))
		latest := createMeasurement(t, deps, orgA, riskA.ID, measurementPayload(3, 4, nil, nil))
		createMeasurement(t, deps, orgB, foreignRisk.ID, measurementPayload(5, 5, nil, nil))

		repo := NewRepository(deps.pool)
		got, err := repo.LatestByRiskIDs(context.Background(), orgA.OrgID, []uuid.UUID{riskA.ID, unmeasured.ID, foreignRisk.ID})
		if err != nil {
			t.Fatalf("LatestByRiskIDs: %v", err)
		}
		if len(got) != 1 || got[riskA.ID] == nil || got[riskA.ID].ID != latest.ID {
			t.Fatalf("batch result = %#v, want only latest tenant A measurement", got)
		}
		empty, err := repo.LatestByRiskIDs(context.Background(), orgA.OrgID, nil)
		if err != nil || len(empty) != 0 {
			t.Fatalf("empty batch = %#v, %v", empty, err)
		}
	})

	t.Run("CRUD/HappyPath", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		risk := createRisk(t, deps, identity, "measurement crud risk")

		created := createMeasurement(t, deps, identity, risk.ID, measurementPayload(3, 4, nil, nil))
		if created.RiskID != risk.ID {
			t.Fatalf("risk_id = %s, want %s", created.RiskID, risk.ID)
		}

		items := listMeasurements(t, deps, identity, risk.ID, http.StatusOK)
		if len(items) != 1 || items[0].ID != created.ID {
			t.Fatalf("measurements = %#v, want created item", items)
		}

		got := getMeasurement(t, deps, identity, created.ID, http.StatusOK)
		if got.ID != created.ID {
			t.Fatalf("get id = %s, want %s", got.ID, created.ID)
		}

		updated := updateMeasurement(t, deps, identity, created.ID, map[string]any{"notes": "updated", "confidence_level": "high"}, http.StatusOK)
		if updated.Notes == nil || *updated.Notes != "updated" || updated.ConfidenceLevel == nil || *updated.ConfidenceLevel != "high" {
			t.Fatalf("updated measurement = %#v", updated)
		}

		resp, body := requestJSON(t, http.MethodDelete, measurementURL(deps, created.ID), authHeaders(identity), nil)
		assertStatus(t, resp, http.StatusNoContent, body)

		resp, body = requestJSON(t, http.MethodGet, measurementURL(deps, created.ID), authHeaders(identity), nil)
		assertStatus(t, resp, http.StatusNotFound, body)
		assertError(t, body, "NOT_FOUND", "measurement not found")
		for _, action := range []string{"created", "updated", "deleted"} {
			var count int
			if err := deps.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs
				WHERE organization_id = $1 AND entity_type = 'measurement' AND entity_id = $2
				AND action = $3 AND old_value IS NULL AND new_value IS NULL`, identity.OrgID, created.ID, action).Scan(&count); err != nil {
				t.Fatalf("query measurement audit: %v", err)
			}
			if count != 1 {
				t.Fatalf("minimal %s audit events = %d, want 1", action, count)
			}
		}
	})

	t.Run("Propagation/InherentOnly", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		risk := createRisk(t, deps, identity, "inherent propagation")

		createMeasurement(t, deps, identity, risk.ID, measurementPayload(4, 3, nil, nil))
		got := getRisk(t, deps, identity, risk.ID)
		assertRiskScores(t, got, 4, 3, 12)
	})

	t.Run("Propagation/ResidualOverridesInherent", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		risk := createRisk(t, deps, identity, "residual propagation")

		createMeasurement(t, deps, identity, risk.ID, measurementPayload(5, 5, ptrInt(2), ptrInt(3)))
		got := getRisk(t, deps, identity, risk.ID)
		assertRiskScores(t, got, 2, 3, 6)
	})

	t.Run("Propagation/UpdateAddsResidual", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		risk := createRisk(t, deps, identity, "update residual propagation")

		measurement := createMeasurement(t, deps, identity, risk.ID, measurementPayload(4, 4, nil, nil))
		assertRiskScores(t, getRisk(t, deps, identity, risk.ID), 4, 4, 16)
		updateMeasurement(t, deps, identity, measurement.ID, map[string]any{"residual_impact": 2, "residual_probability": 5}, http.StatusOK)
		assertRiskScores(t, getRisk(t, deps, identity, risk.ID), 2, 5, 10)
	})

	t.Run("Propagation/DeleteLatestRestoresPreviousScore", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		risk := createRisk(t, deps, identity, "delete restores prior measurement")

		createMeasurement(t, deps, identity, risk.ID, measurementPayload(2, 2, nil, nil))
		latest := createMeasurement(t, deps, identity, risk.ID, measurementPayload(3, 5, nil, nil))
		assertRiskScores(t, getRisk(t, deps, identity, risk.ID), 3, 5, 15)
		resp, body := requestJSON(t, http.MethodDelete, measurementURL(deps, latest.ID), authHeaders(identity), nil)
		assertStatus(t, resp, http.StatusNoContent, body)
		assertRiskScores(t, getRisk(t, deps, identity, risk.ID), 2, 2, 4)
	})

	t.Run("Propagation/DeleteLastScoreClearsUnsupportedRiskScore", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		risk := createRisk(t, deps, identity, "delete clears unsupported score")
		measurement := createMeasurement(t, deps, identity, risk.ID, measurementPayload(3, 5, nil, nil))
		resp, body := requestJSON(t, http.MethodDelete, measurementURL(deps, measurement.ID), authHeaders(identity), nil)
		assertStatus(t, resp, http.StatusNoContent, body)
		got := getRisk(t, deps, identity, risk.ID)
		if got.Impact != nil || got.Probability != nil || got.Severity != nil {
			t.Fatalf("risk score remains after last scored measurement delete: %#v", got)
		}
	})

	t.Run("Propagation/EditingOlderMeasurementDoesNotReplaceLatestScore", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		risk := createRisk(t, deps, identity, "older measurement update")
		older := createMeasurement(t, deps, identity, risk.ID, measurementPayload(2, 2, nil, nil))
		createMeasurement(t, deps, identity, risk.ID, measurementPayload(4, 4, nil, nil))
		updateMeasurement(t, deps, identity, older.ID, map[string]any{"inherent_impact": 5, "inherent_probability": 5}, http.StatusOK)
		assertRiskScores(t, getRisk(t, deps, identity, risk.ID), 4, 4, 16)
	})

	t.Run("ScoresIgnoredFromPayload", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		risk := createRisk(t, deps, identity, "unknown score field")
		payload := measurementPayload(3, 4, nil, nil)
		payload["inherent_score"] = 999

		resp, body := requestJSON(t, http.MethodPost, riskMeasurementsURL(deps, risk.ID), authHeaders(identity), payload)
		assertStatus(t, resp, http.StatusBadRequest, body)
		assertValidationDetails(t, body, "body")
	})

	t.Run("CrossTenant/ListForeignRisk404", func(t *testing.T) {
		orgA := registerAndLogin(t, deps)
		orgB := registerAndLogin(t, deps)
		risk := createRisk(t, deps, orgA, "foreign list risk")

		listMeasurements(t, deps, orgB, risk.ID, http.StatusNotFound)
	})

	t.Run("CrossTenant/PostUnderForeignRisk404", func(t *testing.T) {
		orgA := registerAndLogin(t, deps)
		orgB := registerAndLogin(t, deps)
		risk := createRisk(t, deps, orgA, "foreign post risk")

		resp, body := requestJSON(t, http.MethodPost, riskMeasurementsURL(deps, risk.ID), authHeaders(orgB), measurementPayload(2, 3, nil, nil))
		assertStatus(t, resp, http.StatusNotFound, body)
		assertError(t, body, "NOT_FOUND", "risk not found")
	})

	t.Run("CrossTenant/GetForeignMeasurement404", func(t *testing.T) {
		orgA := registerAndLogin(t, deps)
		orgB := registerAndLogin(t, deps)
		risk := createRisk(t, deps, orgA, "foreign measurement risk")
		measurement := createMeasurement(t, deps, orgA, risk.ID, measurementPayload(2, 3, nil, nil))

		resp, body := requestJSON(t, http.MethodGet, measurementURL(deps, measurement.ID), authHeaders(orgB), nil)
		assertStatus(t, resp, http.StatusNotFound, body)
		assertError(t, body, "NOT_FOUND", "measurement not found")
	})

	t.Run("CrossTenant/DeleteForeignMeasurement404AndPreservesScore", func(t *testing.T) {
		orgA := registerAndLogin(t, deps)
		orgB := registerAndLogin(t, deps)
		risk := createRisk(t, deps, orgA, "foreign delete risk")
		measurement := createMeasurement(t, deps, orgA, risk.ID, measurementPayload(4, 5, nil, nil))
		resp, body := requestJSON(t, http.MethodDelete, measurementURL(deps, measurement.ID), authHeaders(orgB), nil)
		assertStatus(t, resp, http.StatusNotFound, body)
		getMeasurement(t, deps, orgA, measurement.ID, http.StatusOK)
		assertRiskScores(t, getRisk(t, deps, orgA, risk.ID), 4, 5, 20)
	})

	t.Run("RBAC/AuditorReadOnly", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		risk := createRisk(t, deps, identity, "auditor measurement risk")
		measurement := createMeasurement(t, deps, identity, risk.ID, measurementPayload(2, 3, nil, nil))
		setMemberRole(t, deps, identity.OrgID, identity.UserID, auth.RoleAuditor)

		resp, body := requestJSON(t, http.MethodGet, measurementURL(deps, measurement.ID), authHeaders(identity), nil)
		assertStatus(t, resp, http.StatusOK, body)
		resp, body = requestJSON(t, http.MethodPost, riskMeasurementsURL(deps, risk.ID), authHeaders(identity), measurementPayload(3, 3, nil, nil))
		assertStatus(t, resp, http.StatusForbidden, body)
		resp, body = requestJSON(t, http.MethodPut, measurementURL(deps, measurement.ID), authHeaders(identity), map[string]any{"notes": "blocked"})
		assertStatus(t, resp, http.StatusForbidden, body)
		resp, body = requestJSON(t, http.MethodDelete, measurementURL(deps, measurement.ID), authHeaders(identity), nil)
		assertStatus(t, resp, http.StatusForbidden, body)
	})

	t.Run("Validation/RequestAndRouteErrors", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		risk := createRisk(t, deps, identity, "measurement validation risk")
		measurement := createMeasurement(t, deps, identity, risk.ID, measurementPayload(2, 3, nil, nil))

		resp, body := requestJSON(t, http.MethodPost, riskMeasurementsURL(deps, risk.ID), authHeaders(identity), map[string]any{
			"inherent_impact":      0,
			"inherent_probability": 6,
			"confidence_level":     "certain",
			"detectability":        "invisible",
		})
		assertStatus(t, resp, http.StatusUnprocessableEntity, body)

		resp, body = requestJSON(t, http.MethodPut, measurementURL(deps, measurement.ID), authHeaders(identity), map[string]any{
			"residual_impact":      0,
			"residual_probability": 6,
			"confidence_level":     "certain",
			"detectability":        "invisible",
		})
		assertStatus(t, resp, http.StatusUnprocessableEntity, body)

		resp, body = requestJSON(t, http.MethodGet, deps.baseURL+"/api/v1/risks/not-a-uuid/measurements/", authHeaders(identity), nil)
		assertStatus(t, resp, http.StatusNotFound, body)
		resp, body = requestJSON(t, http.MethodGet, deps.baseURL+"/api/v1/measurements/not-a-uuid", authHeaders(identity), nil)
		assertStatus(t, resp, http.StatusNotFound, body)
		resp, body = requestJSON(t, http.MethodDelete, measurementURL(deps, uuid.New()), authHeaders(identity), nil)
		assertStatus(t, resp, http.StatusNotFound, body)
	})

	t.Run("Propagation/NoScoresLeavesRiskUnchanged", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		risk := createRisk(t, deps, identity, "no-score measurement risk")

		measurement := createMeasurement(t, deps, identity, risk.ID, map[string]any{"notes": "observation only"})
		if measurement.InherentScore != nil || measurement.ResidualScore != nil {
			t.Fatalf("scores = %#v/%#v, want nil", measurement.InherentScore, measurement.ResidualScore)
		}
		got := getRisk(t, deps, identity, risk.ID)
		assertRiskScores(t, got, 1, 1, 1)
	})
}

func createRisk(t *testing.T, deps *testDeps, identity registeredIdentity, title string) risks.Response {
	t.Helper()

	resp, body := requestJSON(t, http.MethodPost, deps.baseURL+"/api/v1/risks/", authHeaders(identity), map[string]any{
		"title":       title,
		"source":      "manual",
		"category":    "privacy",
		"status":      "new",
		"impact":      1,
		"probability": 1,
	})
	assertStatus(t, resp, http.StatusCreated, body)

	var got responseEnvelope[risks.Response]
	decodeResponseJSON(t, body, &got)
	return got.Data
}

func getRisk(t *testing.T, deps *testDeps, identity registeredIdentity, id uuid.UUID) risks.Response {
	t.Helper()

	resp, body := requestJSON(t, http.MethodGet, deps.baseURL+"/api/v1/risks/"+id.String(), authHeaders(identity), nil)
	assertStatus(t, resp, http.StatusOK, body)

	var got responseEnvelope[risks.Response]
	decodeResponseJSON(t, body, &got)
	return got.Data
}

func createMeasurement(t *testing.T, deps *testDeps, identity registeredIdentity, riskID uuid.UUID, payload map[string]any) Response {
	t.Helper()

	resp, body := requestJSON(t, http.MethodPost, riskMeasurementsURL(deps, riskID), authHeaders(identity), payload)
	assertStatus(t, resp, http.StatusCreated, body)

	var got responseEnvelope[Response]
	decodeResponseJSON(t, body, &got)
	return got.Data
}

func listMeasurements(t *testing.T, deps *testDeps, identity registeredIdentity, riskID uuid.UUID, want int) []Response {
	t.Helper()

	resp, body := requestJSON(t, http.MethodGet, riskMeasurementsURL(deps, riskID), authHeaders(identity), nil)
	assertStatus(t, resp, want, body)
	if want != http.StatusOK {
		return nil
	}
	var got responseEnvelope[[]Response]
	decodeResponseJSON(t, body, &got)
	return got.Data
}

func getMeasurement(t *testing.T, deps *testDeps, identity registeredIdentity, id uuid.UUID, want int) Response {
	t.Helper()

	resp, body := requestJSON(t, http.MethodGet, measurementURL(deps, id), authHeaders(identity), nil)
	assertStatus(t, resp, want, body)
	if want != http.StatusOK {
		return Response{}
	}
	var got responseEnvelope[Response]
	decodeResponseJSON(t, body, &got)
	return got.Data
}

func updateMeasurement(t *testing.T, deps *testDeps, identity registeredIdentity, id uuid.UUID, payload map[string]any, want int) Response {
	t.Helper()

	resp, body := requestJSON(t, http.MethodPut, measurementURL(deps, id), authHeaders(identity), payload)
	assertStatus(t, resp, want, body)
	if want != http.StatusOK {
		return Response{}
	}
	var got responseEnvelope[Response]
	decodeResponseJSON(t, body, &got)
	return got.Data
}

func measurementPayload(inherentImpact, inherentProbability int, residualImpact, residualProbability *int) map[string]any {
	payload := map[string]any{
		"inherent_impact":      inherentImpact,
		"inherent_probability": inherentProbability,
		"confidence_level":     "medium",
		"detectability":        "low",
		"existing_controls":    "manual review",
		"notes":                "initial measurement",
	}
	if residualImpact != nil {
		payload["residual_impact"] = *residualImpact
	}
	if residualProbability != nil {
		payload["residual_probability"] = *residualProbability
	}
	return payload
}

func riskMeasurementsURL(deps *testDeps, riskID uuid.UUID) string {
	return deps.baseURL + "/api/v1/risks/" + riskID.String() + "/measurements/"
}

func measurementURL(deps *testDeps, id uuid.UUID) string {
	return deps.baseURL + "/api/v1/measurements/" + id.String()
}

func ptrInt(value int) *int {
	return &value
}

func assertRiskScores(t *testing.T, got risks.Response, impact, probability, severity int) {
	t.Helper()
	if got.Impact == nil || *got.Impact != impact {
		t.Fatalf("impact = %#v, want %d", got.Impact, impact)
	}
	if got.Probability == nil || *got.Probability != probability {
		t.Fatalf("probability = %#v, want %d", got.Probability, probability)
	}
	if got.Severity == nil || *got.Severity != severity {
		t.Fatalf("severity = %#v, want %d", got.Severity, severity)
	}
}
