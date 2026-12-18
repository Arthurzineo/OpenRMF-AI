//go:build integration

package evidences

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/database"
)

func TestEvidenceDeleteAuditIsAtomicAndMinimal(t *testing.T) {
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

	orgID, evidenceID, relatedID := uuid.New(), uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'evidence audit test')`, orgID); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID) }()
	const privateURL = "https://example.invalid/private?token=secret"
	if _, err := pool.Exec(ctx, `INSERT INTO evidences
		(id, organization_id, related_entity_type, related_entity_id, evidence_type, url, description, review_status)
		VALUES ($1, $2, 'project', $3, 'link', $4, 'private description', 'approved')`,
		evidenceID, orgID, relatedID, privateURL); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM evidences WHERE organization_id = $1 AND id = $2`, orgID, evidenceID); err != nil {
		t.Fatal(err)
	}

	var count int
	var linkedType, linkedID, reviewStatus string
	var hadFile bool
	var leaksPrivate bool
	if err := pool.QueryRow(ctx, `SELECT count(*),
		coalesce(max(metadata->>'related_entity_type'), ''),
		coalesce(max(metadata->>'related_entity_id'), ''),
		coalesce(max(old_value->>'review_status'), ''),
		coalesce(bool_or((coalesce(old_value::text, '') || coalesce(metadata::text, '')) LIKE '%private%'), false),
		coalesce(bool_or((metadata->>'had_file')::boolean), false)
		FROM audit_logs WHERE organization_id = $1 AND entity_type = 'evidence'
		AND entity_id = $2 AND action = 'deleted'`, orgID, evidenceID).
		Scan(&count, &linkedType, &linkedID, &reviewStatus, &leaksPrivate, &hadFile); err != nil {
		t.Fatal(err)
	}
	if count != 1 || linkedType != "project" || linkedID != relatedID.String() || reviewStatus != "approved" || leaksPrivate || hadFile {
		t.Fatalf("minimal delete audit = count:%d type:%q id:%q review:%q leaked:%v hadFile:%v",
			count, linkedType, linkedID, reviewStatus, leaksPrivate, hadFile)
	}

	actorID, secondEvidenceID := uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, name, email, password_hash)
		VALUES ($1, 'Audit actor', $2, 'test-hash')`, actorID, actorID.String()+"@example.invalid"); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, actorID) }()
	if _, err := pool.Exec(ctx, `INSERT INTO evidences
		(id, organization_id, related_entity_type, related_entity_id, evidence_type, url, review_status)
		VALUES ($1, $2, 'project', $3, 'link', 'https://example.invalid/second', 'pending')`,
		secondEvidenceID, orgID, relatedID); err != nil {
		t.Fatal(err)
	}
	if err := NewRepository(pool).Delete(auth.WithUserID(ctx, actorID), orgID, secondEvidenceID); err != nil {
		t.Fatal(err)
	}
	var recordedActor uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT user_id FROM audit_logs WHERE organization_id = $1
		AND entity_type = 'evidence' AND entity_id = $2 AND action = 'deleted'`,
		orgID, secondEvidenceID).Scan(&recordedActor); err != nil || recordedActor != actorID {
		t.Fatalf("evidence delete actor = %s, err=%v; want %s", recordedActor, err, actorID)
	}
}

func TestEvidenceDeleteRollsBackWhenAuditCannotBeWritten(t *testing.T) {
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

	orgID, evidenceID := uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'audit rollback test')`, orgID); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID) }()
	if _, err := pool.Exec(ctx, `INSERT INTO evidences
		(id, organization_id, related_entity_type, related_entity_id, evidence_type, url, review_status)
		VALUES ($1, $2, 'project', $3, 'link', 'https://example.invalid/evidence', 'pending')`,
		evidenceID, orgID, uuid.New()); err != nil {
		t.Fatal(err)
	}

	suffix := strings.ReplaceAll(uuid.NewString(), "-", "")
	functionName := "test_block_evidence_audit_" + suffix
	triggerName := "trg_block_evidence_audit_" + suffix
	blocker := fmt.Sprintf(`CREATE FUNCTION %s() RETURNS trigger LANGUAGE plpgsql AS $$
		BEGIN IF NEW.entity_type = 'evidence' AND NEW.entity_id = '%s'::uuid
		THEN RAISE EXCEPTION 'audit blocked for regression'; END IF; RETURN NEW; END $$`, functionName, evidenceID)
	if _, err := pool.Exec(ctx, blocker); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DROP FUNCTION IF EXISTS "+functionName+"()") }()
	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TRIGGER %s BEFORE INSERT ON audit_logs
		FOR EACH ROW EXECUTE FUNCTION %s()`, triggerName, functionName)); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, "DROP TRIGGER IF EXISTS "+triggerName+" ON audit_logs") }()

	if _, err := pool.Exec(ctx, `DELETE FROM evidences WHERE organization_id = $1 AND id = $2`, orgID, evidenceID); err == nil {
		t.Fatal("DELETE succeeded despite failed mandatory audit")
	}
	var evidenceCount, auditCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM evidences WHERE organization_id = $1 AND id = $2`, orgID, evidenceID).Scan(&evidenceCount); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_logs WHERE organization_id = $1 AND entity_type = 'evidence' AND entity_id = $2 AND action = 'deleted'`, orgID, evidenceID).Scan(&auditCount); err != nil {
		t.Fatal(err)
	}
	if evidenceCount != 1 || auditCount != 0 {
		t.Fatalf("failed audit changed state: evidence=%d audit=%d", evidenceCount, auditCount)
	}
}
