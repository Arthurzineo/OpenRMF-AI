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
	"github.com/openrmf-ai/openrmf-ai-backend/internal/reports"
)

func TestRiskRegisterSnapshotIncludesMoreThanTenThousandRowsWithLatestMeasurement(t *testing.T) {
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
	for _, item := range []struct {
		id   uuid.UUID
		name string
	}{{orgID, "bulk report test"}, {foreignOrgID, "foreign bulk report test"}} {
		if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, $2)`, item.id, item.name); err != nil {
			t.Fatal(err)
		}
		defer func(id uuid.UUID) { _, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, id) }(item.id)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO risks (organization_id, title, source, category, status)
		SELECT $1, 'bulk-' || n::text, 'manual', 'security', 'measured'
		FROM generate_series(1, 10001) AS n`, orgID); err != nil {
		t.Fatal(err)
	}
	foreignRiskID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO risks
		(id, organization_id, title, source, category, status)
		VALUES ($1, $2, 'foreign-private', 'manual', 'privacy', 'new')`, foreignRiskID, foreignOrgID); err != nil {
		t.Fatal(err)
	}
	var measuredRiskID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM risks WHERE organization_id = $1 AND title = 'bulk-1'`, orgID).Scan(&measuredRiskID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE risks SET severity = 12 WHERE organization_id = $1 AND id = $2`, orgID, measuredRiskID); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		score int
		age   string
	}{{3, "2 days"}, {5, "1 day"}} {
		if _, err := pool.Exec(ctx, `INSERT INTO risk_measurements
			(organization_id, risk_id, residual_score, created_at)
			VALUES ($1, $2, $3, now() - $4::interval)`, orgID, measuredRiskID, item.score, item.age); err != nil {
			t.Fatal(err)
		}
	}
	// The schema permits a malformed cross-tenant polymorphic reference.
	// A newer measurement from the foreign tenant must never win the join.
	if _, err := pool.Exec(ctx, `INSERT INTO risk_measurements
		(organization_id, risk_id, residual_score, created_at)
		VALUES ($1, $2, 25, now())`, foreignOrgID, measuredRiskID); err != nil {
		t.Fatal(err)
	}

	builder := RiskRegisterBuilder{Snapshot: reports.NewRiskRegisterSnapshotRepository(pool)}
	content, err := builder.Build(ctx, orgID, nil)
	if err != nil {
		t.Fatalf("Build() error = %v; want complete risk register", err)
	}
	rows, ok := content["risks"].([]map[string]any)
	if !ok || len(rows) != 10001 || content["total"] != 10001 {
		t.Fatalf("Build() type/size = %T/%v; want 10001", content["risks"], content["total"])
	}
	var found bool
	var foundUnmeasured bool
	for _, row := range rows {
		if fmt.Sprint(row["id"]) == foreignRiskID.String() || row["title"] == "foreign-private" {
			t.Fatal("risk register leaked another organization")
		}
		if fmt.Sprint(row["id"]) == measuredRiskID.String() {
			measurement, ok := row["latest_measurement"].(map[string]any)
			if !ok || measurement["residual_score"] != float64(5) || row["severity_label"] != "high" {
				t.Fatalf("latest measurement = %#v; want score 5", row["latest_measurement"])
			}
			found = true
		}
		if row["title"] == "bulk-2" {
			if row["latest_measurement"] != nil {
				t.Fatalf("unmeasured risk has measurement %#v", row["latest_measurement"])
			}
			foundUnmeasured = true
		}
	}
	if !found || !foundUnmeasured {
		t.Fatalf("expected risks missing from snapshot: measured=%v unmeasured=%v", found, foundUnmeasured)
	}

	actorID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, name, email, password_hash)
		VALUES ($1, 'Report actor', $2, 'test-hash')`, actorID, actorID.String()+"@example.invalid"); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, actorID) }()
	dispatcher := reports.NewDispatcher(map[reports.ReportType]reports.Builder{
		reports.ReportTypeRiskRegister: builder,
	})
	service := reports.NewService(reports.Dependencies{Repo: reports.NewRepository(pool), Dispatcher: dispatcher})
	created, _, err := service.Generate(ctx, orgID, actorID, reports.GenerateRequest{
		Type: string(reports.ReportTypeRiskRegister), Title: "Complete risk register",
	})
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}
	var persisted struct {
		Total int               `json:"total"`
		Risks []json.RawMessage `json:"risks"`
	}
	if err := json.Unmarshal(created.Content, &persisted); err != nil {
		t.Fatal(err)
	}
	if persisted.Total != 10001 || len(persisted.Risks) != 10001 {
		t.Fatalf("persisted report has total=%d rows=%d, want 10001", persisted.Total, len(persisted.Risks))
	}
	var auditCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE organization_id=$1
		AND entity_type='report' AND entity_id=$2 AND action='created'`, orgID, created.ID).Scan(&auditCount); err != nil || auditCount != 1 {
		t.Fatalf("report audit count=%d err=%v, want one", auditCount, err)
	}
}

func TestRiskRegisterSnapshotRejectsOversizedContentWithoutPartialReport(t *testing.T) {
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
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'oversized risk register test')`, orgID); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID) }()
	if _, err := pool.Exec(ctx, `INSERT INTO risks
		(organization_id, title, description, source, category, status)
		VALUES ($1, 'oversized', repeat('x', $2), 'manual', 'security', 'new')`, orgID, 17<<20); err != nil {
		t.Fatal(err)
	}
	builder := RiskRegisterBuilder{Snapshot: reports.NewRiskRegisterSnapshotRepository(pool)}
	content, err := builder.Build(ctx, orgID, nil)
	if content != nil || !errors.Is(err, reports.ErrIncompleteReport) {
		t.Fatalf("oversized Build() = %#v, %v; want no partial content and ErrIncompleteReport", content, err)
	}
}

func BenchmarkRiskRegisterSnapshotTenThousandRows(b *testing.B) {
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
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'risk snapshot benchmark')`, orgID); err != nil {
		b.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID) }()
	if _, err := pool.Exec(ctx, `INSERT INTO risks (organization_id, title, source, category, status)
		SELECT $1, 'benchmark-' || n::text, 'manual', 'security', 'new'
		FROM generate_series(1, 10001) AS n`, orgID); err != nil {
		b.Fatal(err)
	}
	source := reports.NewRiskRegisterSnapshotRepository(pool)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rows, err := source.Read(ctx, orgID)
		if err != nil || len(rows) != 10001 {
			b.Fatalf("Read() rows=%d err=%v", len(rows), err)
		}
	}
	b.StopTimer()
}
