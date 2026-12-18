//go:build integration

package reports

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/database"
)

func TestReportCreationWritesOneMinimalAuditEvent(t *testing.T) {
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
	defer pool.Close()

	orgID, actorID, reportID := uuid.New(), uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'report audit test')`, orgID); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID) }()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, name, email, password_hash)
		VALUES ($1, 'Report actor', $2, 'test-hash')`, actorID, actorID.String()+"@example.invalid"); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, actorID) }()

	const privateText = "private-report-content-sentinel"
	if _, err := pool.Exec(ctx, `INSERT INTO reports
		(id, organization_id, type, name, parameters, content, generated_by)
		VALUES ($1, $2, 'risk_register', 'Private report name',
		 '{"filter":"private-report-content-sentinel"}'::jsonb,
		 '{"data":"private-report-content-sentinel"}'::jsonb, $3)`, reportID, orgID, actorID); err != nil {
		t.Fatal(err)
	}

	var count int
	var auditActor, auditType, source string
	var leaked bool
	if err := pool.QueryRow(ctx, `SELECT count(*), coalesce(max(user_id::text), ''),
		coalesce(max(new_value->>'type'), ''), coalesce(max(metadata->>'source'), ''),
		coalesce(bool_or(strpos(coalesce(old_value::text, '') || coalesce(new_value::text, '') ||
		coalesce(metadata::text, ''), $3) > 0 OR
		strpos(coalesce(old_value::text, '') || coalesce(new_value::text, '') ||
		coalesce(metadata::text, ''), 'Private report name') > 0), false)
		FROM audit_logs WHERE organization_id = $1 AND entity_type = 'report'
		AND entity_id = $2 AND action = 'created'`, orgID, reportID, privateText).
		Scan(&count, &auditActor, &auditType, &source, &leaked); err != nil {
		t.Fatal(err)
	}
	if count != 1 || auditActor != actorID.String() || auditType != "risk_register" || source != "report_create_trigger" || leaked {
		t.Fatalf("report audit count=%d actor=%q type=%q source=%q leaked=%v",
			count, auditActor, auditType, source, leaked)
	}
}

func TestReportCreationRollsBackWhenAuditFails(t *testing.T) {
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
	defer pool.Close()

	orgID, reportID := uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'report audit rollback test')`, orgID); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID) }()

	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")
	functionName := "test_block_report_audit_" + suffix
	triggerName := "trg_block_report_audit_" + suffix
	blocker := fmt.Sprintf(`CREATE FUNCTION %s() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN IF NEW.entity_type = 'report' AND NEW.entity_id = '%s'::uuid
		THEN RAISE EXCEPTION 'report audit blocked for regression'; END IF; RETURN NEW; END $$`, functionName, reportID)
	if _, err := pool.Exec(ctx, blocker); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DROP FUNCTION IF EXISTS "+functionName+"()") }()
	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TRIGGER %s BEFORE INSERT ON audit_logs
		FOR EACH ROW EXECUTE FUNCTION %s()`, triggerName, functionName)); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DROP TRIGGER IF EXISTS "+triggerName+" ON audit_logs") }()

	if _, err := pool.Exec(ctx, `INSERT INTO reports
		(id, organization_id, type, name, content)
		VALUES ($1, $2, 'risk_register', 'Rollback test', '{}'::jsonb)`, reportID, orgID); err == nil {
		t.Fatal("report persisted despite mandatory audit failure")
	}
	var reportCount, auditCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM reports WHERE organization_id = $1 AND id = $2`, orgID, reportID).Scan(&reportCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE organization_id = $1
		AND entity_type = 'report' AND entity_id = $2`, orgID, reportID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if reportCount != 0 || auditCount != 0 {
		t.Fatalf("failed report audit left rows: report=%d audit=%d", reportCount, auditCount)
	}
}

func TestRiskRegisterSnapshotHonorsCancelledContext(t *testing.T) {
	ctx := context.Background()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://openrmf:openrmf@localhost:5433/openrmf_ai?sslmode=disable"
	}
	pool, err := database.New(ctx, url, database.WithMaxConns(2))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	rows, err := NewRiskRegisterSnapshotRepository(pool).Read(cancelled, uuid.New())
	if rows != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled Read() = %#v, %v; want no rows and context.Canceled", rows, err)
	}
}
