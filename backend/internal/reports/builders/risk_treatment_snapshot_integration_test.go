//go:build integration

package builders

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/database"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/management"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/reports"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/risks"
)

func TestRiskTreatmentPlanIncludesMoreThanTenThousandRisksAndTenantScopedActions(t *testing.T) {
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
	for _, org := range []struct {
		id   uuid.UUID
		name string
	}{{orgID, "treatment bulk"}, {foreignOrgID, "treatment foreign"}} {
		if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, $2)`, org.id, org.name); err != nil {
			t.Fatal(err)
		}
		defer func(id uuid.UUID) { _, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, id) }(org.id)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO risks (organization_id, title, source, category, status)
		SELECT $1, 'treatment-' || n::text, 'manual', 'security', 'treatment_planned'
		FROM generate_series(1, 10001) n`, orgID); err != nil {
		t.Fatal(err)
	}
	var targetID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM risks WHERE organization_id=$1 AND title='treatment-1'`, orgID).Scan(&targetID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO management_actions (organization_id, risk_id, title, status)
		VALUES ($1, $2, 'tenant-action', 'plan_defined'), ($3, $2, 'foreign-action', 'plan_defined')`,
		orgID, targetID, foreignOrgID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO risks (organization_id, title, source, category, status)
		VALUES ($1, 'foreign-risk', 'manual', 'security', 'treatment_planned')`, foreignOrgID); err != nil {
		t.Fatal(err)
	}

	builder := RiskTreatmentPlanBuilder{
		Risks: risks.NewRepository(pool), Management: management.NewRepository(pool),
		Snapshot: reports.NewRiskTreatmentSnapshotRepository(pool),
	}
	content, err := builder.Build(ctx, orgID, nil)
	if err != nil {
		t.Fatalf("Build() = %v; want complete treatment plan", err)
	}
	rows, ok := content["risks"].([]map[string]any)
	if !ok || len(rows) != 10001 || content["total"] != 10001 {
		t.Fatalf("Build() rows=%T/%d total=%v; want 10001", content["risks"], len(rows), content["total"])
	}
	var foundTarget, foundEmpty bool
	for _, row := range rows {
		if row["title"] == "foreign-risk" {
			t.Fatal("foreign risk leaked into treatment plan")
		}
		if fmt.Sprint(row["id"]) == targetID.String() {
			actions, ok := row["management_actions"].([]map[string]any)
			if !ok || len(actions) != 1 || actions[0]["title"] != "tenant-action" {
				t.Fatalf("target actions=%#v; want only tenant action", row["management_actions"])
			}
			foundTarget = true
		}
		if row["title"] == "treatment-2" {
			actions, ok := row["management_actions"].([]map[string]any)
			if !ok || len(actions) != 0 {
				t.Fatalf("unmanaged row actions=%#v; want empty", row["management_actions"])
			}
			foundEmpty = true
		}
	}
	if !foundTarget || !foundEmpty {
		t.Fatalf("expected rows missing: target=%v empty=%v", foundTarget, foundEmpty)
	}

	actorID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, name, email, password_hash)
		VALUES ($1, 'Treatment report actor', $2, 'test-hash')`, actorID, actorID.String()+"@example.invalid"); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, actorID) }()
	service := reports.NewService(reports.Dependencies{
		Repo: reports.NewRepository(pool),
		Dispatcher: reports.NewDispatcher(map[reports.ReportType]reports.Builder{
			reports.ReportTypeRiskTreatmentPlan: builder,
		}),
	})
	created, _, err := service.Generate(ctx, orgID, actorID, reports.GenerateRequest{
		Type: string(reports.ReportTypeRiskTreatmentPlan), Title: "Complete treatment plan",
	})
	if err != nil {
		t.Fatal(err)
	}
	var persisted struct {
		Total int               `json:"total"`
		Risks []json.RawMessage `json:"risks"`
	}
	if err := json.Unmarshal(created.Content, &persisted); err != nil {
		t.Fatal(err)
	}
	if persisted.Total != 10001 || len(persisted.Risks) != 10001 {
		t.Fatalf("persisted total=%d rows=%d; want 10001", persisted.Total, len(persisted.Risks))
	}
}

func TestRiskTreatmentPlanRejectsOversizedActionWithoutPartialContent(t *testing.T) {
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
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'oversized treatment')`, orgID); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID) }()
	var riskID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO risks (organization_id, title, source, category, status)
		VALUES ($1, 'large action', 'manual', 'security', 'treatment_planned') RETURNING id`, orgID).Scan(&riskID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO management_actions (organization_id, risk_id, title, description, status)
		VALUES ($1, $2, 'oversized', repeat('x', $3), 'plan_defined')`, orgID, riskID, 17<<20); err != nil {
		t.Fatal(err)
	}
	builder := RiskTreatmentPlanBuilder{Snapshot: reports.NewRiskTreatmentSnapshotRepository(pool)}
	content, err := builder.Build(ctx, orgID, nil)
	if content != nil || !errors.Is(err, reports.ErrIncompleteReport) {
		t.Fatalf("oversized Build()=%#v, %v; want no partial content and ErrIncompleteReport", content, err)
	}
}

func BenchmarkRiskTreatmentSnapshotTenThousandRows(b *testing.B) {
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
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'treatment benchmark')`, orgID); err != nil {
		b.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID) }()
	if _, err := pool.Exec(ctx, `INSERT INTO risks (organization_id, title, source, category, status)
		SELECT $1, 'benchmark-' || n::text, 'manual', 'security', 'treatment_planned'
		FROM generate_series(1, 10001) n`, orgID); err != nil {
		b.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO management_actions (organization_id, risk_id, title, status)
		SELECT $1, id, 'benchmark-action', 'plan_defined'
		FROM risks WHERE organization_id=$1`, orgID); err != nil {
		b.Fatal(err)
	}
	source := reports.NewRiskTreatmentSnapshotRepository(pool)
	statuses := []string{string(risks.StatusTreatmentPlanned)}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rows, err := source.Read(ctx, orgID, statuses)
		if err != nil || len(rows) != 10001 {
			b.Fatalf("Read() rows=%d err=%v", len(rows), err)
		}
	}
	b.StopTimer()
}
