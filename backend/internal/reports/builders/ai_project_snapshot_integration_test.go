//go:build integration

package builders

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/database"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/evidences"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/management"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/map_assessments"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/projects"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/reports"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/risks"
)

func TestAIProjectSnapshotIncludesMoreThanTenThousandRisksWithoutTenantLeakage(t *testing.T) {
	ctx := context.Background()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://openrmf:openrmf@localhost:5433/openrmf_ai?sslmode=disable"
	}
	if err := database.Up(ctx, url, filepath.Join("..", "..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	pool, err := database.New(ctx, url, database.WithMaxConns(4))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	orgID, foreignOrgID := uuid.New(), uuid.New()
	for _, orgID := range []uuid.UUID{orgID, foreignOrgID} {
		if _, err := pool.Exec(ctx, `INSERT INTO organizations (id,name) VALUES ($1,'project snapshot integration')`, orgID); err != nil {
			t.Fatal(err)
		}
		defer func(id uuid.UUID) { _, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, id) }(orgID)
	}
	var projectID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO ai_projects (organization_id,name,ai_type,status) VALUES ($1,'Large project','other','draft') RETURNING id`, orgID).Scan(&projectID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO risks (organization_id,project_id,title,source,category,status)
		SELECT $1,$2,'risk-' || n::text,'manual','security','new' FROM generate_series(1,10001) n`, orgID, projectID); err != nil {
		t.Fatal(err)
	}
	var riskID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM risks WHERE organization_id=$1 AND title='risk-1'`, orgID).Scan(&riskID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO management_actions (organization_id,risk_id,title,status) VALUES
		($1,$2,'own-action','new'),($3,$2,'foreign-action','new')`, orgID, riskID, foreignOrgID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO evidences (organization_id,related_entity_type,related_entity_id,evidence_type,url,review_status)
		VALUES ($1,'risk',$2,'link','https://example.invalid/own','approved'),
		($3,'risk',$2,'link','https://example.invalid/foreign','approved')`, orgID, riskID, foreignOrgID); err != nil {
		t.Fatal(err)
	}
	builder := AIProjectBuilder{Snapshot: reports.NewAIProjectSnapshotRepository(pool)}
	content, err := builder.Build(ctx, orgID, map[string]any{"project_id": projectID.String()})
	if err != nil {
		t.Fatal(err)
	}
	risks := content["risks"].([]map[string]any)
	if len(risks) != 10001 {
		t.Fatalf("risks=%d; want 10001", len(risks))
	}
	var found bool
	for _, risk := range risks {
		if risk["id"] != riskID.String() {
			continue
		}
		found = true
		actions := risk["management_actions"].([]map[string]any)
		if len(actions) != 1 || actions[0]["title"] != "own-action" {
			t.Fatalf("actions=%#v", actions)
		}
	}
	if !found {
		t.Fatal("target risk absent")
	}
	for _, group := range content["evidences"].([]map[string]any) {
		if group["related_entity_id"] != riskID.String() {
			continue
		}
		items := group["items"].([]map[string]any)
		if len(items) != 1 || items[0]["url"] != "https://example.invalid/own" {
			t.Fatalf("evidence=%#v", items)
		}
	}
	_, err = builder.Build(ctx, foreignOrgID, map[string]any{"project_id": projectID.String()})
	if !errors.Is(err, reports.ErrNotFound) {
		t.Fatalf("foreign project error=%v", err)
	}
}

func TestAIProjectSnapshotMatchesExistingReportContract(t *testing.T) {
	ctx := context.Background()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://openrmf:openrmf@localhost:5433/openrmf_ai?sslmode=disable"
	}
	if err := database.Up(ctx, url, filepath.Join("..", "..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	pool, err := database.New(ctx, url, database.WithMaxConns(4))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	orgID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id,name) VALUES ($1,'project contract')`, orgID); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID) }()
	var projectID, assessmentID, riskID, actionID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO ai_projects (organization_id,name,ai_type,status) VALUES ($1,'Contract project','other','draft') RETURNING id`, orgID).Scan(&projectID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO map_assessments (organization_id,project_id,status,expected_benefits,non_ai_alternatives)
		VALUES ($1,$2,'draft','Faster triage','Manual triage') RETURNING id`, orgID, projectID).Scan(&assessmentID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO risks (organization_id,project_id,map_assessment_id,title,source,category,status,impact,probability,severity)
		VALUES ($1,$2,$3,'Risk','manual','security','new',4,4,16) RETURNING id`, orgID, projectID, assessmentID).Scan(&riskID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO management_actions (organization_id,risk_id,title,status,due_date) VALUES ($1,$2,'Action','new','2026-10-31') RETURNING id`, orgID, riskID).Scan(&actionID); err != nil {
		t.Fatal(err)
	}
	for _, target := range []struct {
		kind string
		id   uuid.UUID
	}{{"project", projectID}, {"map_assessment", assessmentID}, {"risk", riskID}, {"management_action", actionID}} {
		if _, err := pool.Exec(ctx, `INSERT INTO evidences (organization_id,related_entity_type,related_entity_id,evidence_type,url,review_status)
			VALUES ($1,$2,$3,'link','https://example.invalid/evidence','approved')`, orgID, target.kind, target.id); err != nil {
			t.Fatal(err)
		}
	}
	deps := AIProjectBuilder{Projects: projects.NewRepository(pool), MapAssessments: map_assessments.NewRepository(pool),
		Risks: risks.NewRepository(pool), Management: management.NewRepository(pool), Evidences: evidences.NewRepository(pool)}
	filter := map[string]any{"project_id": projectID.String()}
	legacy, err := deps.Build(ctx, orgID, filter)
	if err != nil {
		t.Fatal(err)
	}
	deps.Snapshot = reports.NewAIProjectSnapshotRepository(pool)
	actual, err := deps.Build(ctx, orgID, filter)
	if err != nil {
		t.Fatal(err)
	}
	oldJSON, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	newJSON, err := json.Marshal(actual)
	if err != nil {
		t.Fatal(err)
	}
	var oldValue, newValue any
	if err := json.Unmarshal(oldJSON, &oldValue); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(newJSON, &newValue); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(normalizeReportTimestamps(oldValue), normalizeReportTimestamps(newValue)) {
		t.Fatalf("snapshot content differs from existing contract\nold=%s\nnew=%s", oldJSON, newJSON)
	}
}

func normalizeReportTimestamps(value any) any {
	switch value := value.(type) {
	case map[string]any:
		for key, item := range value {
			value[key] = normalizeReportTimestamps(item)
		}
	case []any:
		for i, item := range value {
			value[i] = normalizeReportTimestamps(item)
		}
	case string:
		if stamp, err := time.Parse(time.RFC3339Nano, value); err == nil {
			return stamp.UTC().Format(time.RFC3339Nano)
		}
	}
	return value
}

func TestAIProjectSnapshotRejectsOversizedEvidenceWithoutPartialContent(t *testing.T) {
	ctx := context.Background()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://openrmf:openrmf@localhost:5433/openrmf_ai?sslmode=disable"
	}
	if err := database.Up(ctx, url, filepath.Join("..", "..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	pool, err := database.New(ctx, url, database.WithMaxConns(4))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	orgID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id,name) VALUES ($1,'oversized project')`, orgID); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID) }()
	var projectID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO ai_projects (organization_id,name,ai_type,status) VALUES ($1,'Large evidence','other','draft') RETURNING id`, orgID).Scan(&projectID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO evidences (organization_id,related_entity_type,related_entity_id,evidence_type,url,description,review_status)
		VALUES ($1,'project',$2,'link','https://example.invalid',repeat('x',17<<20),'approved')`, orgID, projectID); err != nil {
		t.Fatal(err)
	}
	content, err := (AIProjectBuilder{Snapshot: reports.NewAIProjectSnapshotRepository(pool)}).Build(ctx, orgID, map[string]any{"project_id": projectID.String()})
	if content != nil || !errors.Is(err, reports.ErrIncompleteReport) {
		t.Fatalf("Build()=%#v,%v; want no partial content and ErrIncompleteReport", content, err)
	}
}

func BenchmarkAIProjectSnapshotDenseTenThousandRisks(b *testing.B) {
	ctx := context.Background()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://openrmf:openrmf@localhost:5433/openrmf_ai?sslmode=disable"
	}
	if err := database.Up(ctx, url, filepath.Join("..", "..", "..", "migrations")); err != nil {
		b.Fatal(err)
	}
	pool, err := database.New(ctx, url, database.WithMaxConns(4))
	if err != nil {
		b.Fatal(err)
	}
	defer pool.Close()
	orgID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id,name) VALUES ($1,'dense project benchmark')`, orgID); err != nil {
		b.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID) }()
	var projectID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO ai_projects (organization_id,name,ai_type,status) VALUES ($1,'Benchmark','other','draft') RETURNING id`, orgID).Scan(&projectID); err != nil {
		b.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO risks (organization_id,project_id,title,source,category,status)
		SELECT $1,$2,'risk-'||n::text,'manual','security','new' FROM generate_series(1,10001) n`, orgID, projectID); err != nil {
		b.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO management_actions (organization_id,risk_id,title,status)
		SELECT $1,id,'action','new' FROM risks WHERE organization_id=$1 AND project_id=$2`, orgID, projectID); err != nil {
		b.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO evidences (organization_id,related_entity_type,related_entity_id,evidence_type,url,review_status)
		SELECT $1,'risk',id,'link','https://example.invalid','approved' FROM risks WHERE organization_id=$1 AND project_id=$2`, orgID, projectID); err != nil {
		b.Fatal(err)
	}
	reader := reports.NewAIProjectSnapshotRepository(pool)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		content, err := reader.Read(ctx, orgID, projectID)
		if err != nil {
			b.Fatal(err)
		}
		if got := len(content["risks"].([]map[string]any)); got != 10001 {
			b.Fatalf("risks=%d", got)
		}
	}
	b.StopTimer()
}
