//go:build integration

package evidences

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/database"
)

// A project deletion retains its risks but cascades its Map assessments. A
// subsequent risk deletion cascades its measurements and management actions.
// Evidences must follow the entity actually removed, including DB cascades.
func TestEntityDeletionCascadesOnlyMatchingEvidences(t *testing.T) {
	ctx := context.Background()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://openrmf:openrmf@localhost:5433/openrmf_ai?sslmode=disable"
	}
	if err := database.Up(ctx, url, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	pool, err := database.New(ctx, url, database.WithMaxConns(4))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	orgID, foreignOrgID, projectID, mapID, riskID, measurementID, actionID := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'entity cascade test')`, orgID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID)
		_, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, foreignOrgID)
		_, _ = pool.Exec(ctx, `DELETE FROM evidence_file_cleanup_jobs WHERE organization_id = $1`, orgID)
	})
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'foreign evidence test')`, foreignOrgID); err != nil {
		t.Fatal(err)
	}
	statements := []struct {
		query string
		args  []any
	}{
		{`INSERT INTO ai_projects (id, organization_id, name, ai_type, status) VALUES ($1, $2, 'AI', 'rag', 'draft')`, []any{projectID, orgID}},
		{`INSERT INTO map_assessments (id, organization_id, project_id, status) VALUES ($1, $2, $3, 'draft')`, []any{mapID, orgID, projectID}},
		{`INSERT INTO risks (id, organization_id, project_id, map_assessment_id, title, source, category, status) VALUES ($1, $2, $3, $4, 'Risk', 'map', 'security', 'new')`, []any{riskID, orgID, projectID, mapID}},
		{`INSERT INTO risk_measurements (id, organization_id, risk_id) VALUES ($1, $2, $3)`, []any{measurementID, orgID, riskID}},
		{`INSERT INTO management_actions (id, organization_id, risk_id, title, status) VALUES ($1, $2, $3, 'Action', 'new')`, []any{actionID, orgID, riskID}},
	}
	for _, statement := range statements {
		if _, err := pool.Exec(ctx, statement.query, statement.args...); err != nil {
			t.Fatal(err)
		}
	}
	evidenceIDs := map[string]uuid.UUID{}
	for typ, entityID := range map[string]uuid.UUID{"project": projectID, "map_assessment": mapID, "risk": riskID, "risk_measurement": measurementID, "management_action": actionID} {
		id := uuid.New()
		evidenceIDs[typ] = id
		if _, err := pool.Exec(ctx, `INSERT INTO evidences (id, organization_id, related_entity_type, related_entity_id, evidence_type, url, review_status) VALUES ($1, $2, $3, $4, 'link', 'https://example.invalid/evidence', 'approved')`, id, orgID, typ, entityID); err != nil {
			t.Fatal(err)
		}
	}
	fileEvidenceID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO evidences (id, organization_id, related_entity_type, related_entity_id, evidence_type, file_path, review_status) VALUES ($1, $2, 'map_assessment', $3, 'document', 'test-map-evidence.pdf', 'approved')`, fileEvidenceID, orgID, mapID); err != nil {
		t.Fatal(err)
	}
	// The schema permits a malformed cross-tenant polymorphic reference. The
	// delete trigger must never touch another organization's evidence anyway.
	foreignEvidenceID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO evidences (id, organization_id, related_entity_type, related_entity_id, evidence_type, url, review_status) VALUES ($1, $2, 'map_assessment', $3, 'link', 'https://example.invalid/foreign', 'pending')`, foreignEvidenceID, foreignOrgID, mapID); err != nil {
		t.Fatal(err)
	}
	assertEvidence := func(typ string, want int) {
		t.Helper()
		var count int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM evidences WHERE organization_id = $1 AND id = $2`, orgID, evidenceIDs[typ]).Scan(&count); err != nil || count != want {
			t.Fatalf("%s evidence count = %d, err = %v; want %d", typ, count, err, want)
		}
	}
	assertDeleteAudit := func(typ string, want int) {
		t.Helper()
		var count int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE organization_id = $1
			AND entity_type = 'evidence' AND entity_id = $2 AND action = 'deleted'`, orgID, evidenceIDs[typ]).Scan(&count); err != nil || count != want {
			t.Fatalf("%s evidence delete audit count = %d, err = %v; want %d", typ, count, err, want)
		}
	}
	if _, err := pool.Exec(ctx, `DELETE FROM ai_projects WHERE id = $1 AND organization_id = $2`, projectID, orgID); err != nil {
		t.Fatal(err)
	}
	assertEvidence("project", 0)
	assertEvidence("map_assessment", 0)
	assertDeleteAudit("project", 1)
	assertDeleteAudit("map_assessment", 1)
	var foreignCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM evidences WHERE organization_id = $1 AND id = $2`, foreignOrgID, foreignEvidenceID).Scan(&foreignCount); err != nil || foreignCount != 1 {
		t.Fatalf("foreign evidence count = %d, err = %v; want 1", foreignCount, err)
	}
	var queued int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM evidence_file_cleanup_jobs WHERE evidence_id = $1 AND organization_id = $2`, fileEvidenceID, orgID).Scan(&queued); err != nil || queued != 1 {
		t.Fatalf("Map file cleanup jobs = %d, err = %v; want 1", queued, err)
	}
	for _, typ := range []string{"risk", "risk_measurement", "management_action"} {
		assertEvidence(typ, 1)
		assertDeleteAudit(typ, 0)
	}
	var unlinked bool
	if err := pool.QueryRow(ctx, `SELECT project_id IS NULL AND map_assessment_id IS NULL FROM risks WHERE id = $1 AND organization_id = $2`, riskID, orgID).Scan(&unlinked); err != nil || !unlinked {
		t.Fatalf("risk not retained and unlinked: %v, %v", unlinked, err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM risks WHERE id = $1 AND organization_id = $2`, riskID, orgID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	for _, typ := range []string{"risk", "risk_measurement", "management_action"} {
		assertEvidence(typ, 1)
		assertDeleteAudit(typ, 0)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM risks WHERE id = $1 AND organization_id = $2`, riskID, orgID); err != nil {
		t.Fatal(err)
	}
	for _, typ := range []string{"risk", "risk_measurement", "management_action"} {
		assertEvidence(typ, 0)
		assertDeleteAudit(typ, 1)
	}
}

func TestProfileAndGovernanceDeletionRemovesDescendantEvidence(t *testing.T) {
	ctx := context.Background()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://openrmf:openrmf@localhost:5433/openrmf_ai?sslmode=disable"
	}
	if err := database.Up(ctx, url, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	pool, err := database.New(ctx, url, database.WithMaxConns(4))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	orgID, profileID, governanceID, actionID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'profile cascade test')`, orgID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID) })
	for _, statement := range []struct {
		query string
		args  []any
	}{
		{`INSERT INTO profile_items (id, organization_id, function, title) VALUES ($1, $2, 'govern', 'Policy gap')`, []any{profileID, orgID}},
		{`INSERT INTO governance_items (id, organization_id, type, title, status) VALUES ($1, $2, 'ai_policy', 'Policy', 'draft')`, []any{governanceID, orgID}},
		{`INSERT INTO management_actions (id, organization_id, profile_item_id, title, status) VALUES ($1, $2, $3, 'Close gap', 'new')`, []any{actionID, orgID, profileID}},
	} {
		if _, err := pool.Exec(ctx, statement.query, statement.args...); err != nil {
			t.Fatal(err)
		}
	}
	for typ, entityID := range map[string]uuid.UUID{"profile_item": profileID, "governance_item": governanceID, "management_action": actionID} {
		if _, err := pool.Exec(ctx, `INSERT INTO evidences (organization_id, related_entity_type, related_entity_id, evidence_type, url, review_status) VALUES ($1, $2, $3, 'link', 'https://example.invalid/evidence', 'approved')`, orgID, typ, entityID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `DELETE FROM profile_items WHERE id = $1 AND organization_id = $2`, profileID, orgID); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM evidences WHERE organization_id = $1 AND related_entity_type IN ('profile_item', 'management_action')`, orgID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("profile/action evidence count = %d, err = %v; want 0", count, err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM evidences WHERE organization_id = $1 AND related_entity_type = 'governance_item'`, orgID).Scan(&count); err != nil || count != 1 {
		t.Fatalf("unrelated governance evidence count = %d, err = %v; want 1", count, err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM governance_items WHERE id = $1 AND organization_id = $2`, governanceID, orgID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM evidences WHERE organization_id = $1`, orgID).Scan(&count); err != nil || count != 0 {
		t.Fatalf("remaining evidence count = %d, err = %v; want 0", count, err)
	}
}
