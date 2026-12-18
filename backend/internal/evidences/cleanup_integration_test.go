//go:build integration

package evidences

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/database"
)

func TestEvidenceFileDeleteQueuesOnlyAfterCommit(t *testing.T) {
	ctx := context.Background()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://openrmf:openrmf@localhost:5433/openrmf_ai?sslmode=disable"
	}
	if err := database.Up(ctx, url, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatalf("migrations: %v", err)
	}
	pool, err := database.New(ctx, url, database.WithMaxConns(4))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)

	orgID, evidenceID := uuid.New(), uuid.New()
	_, err = pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'cleanup integration')`, orgID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID)
		_, _ = pool.Exec(ctx, `DELETE FROM evidence_file_cleanup_jobs WHERE organization_id = $1`, orgID)
	})
	storage := NewStorage(t.TempDir())
	path, err := storage.Save(orgID, evidenceID, "txt", strings.NewReader("private"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `INSERT INTO evidences (id, organization_id, related_entity_type, related_entity_id, evidence_type, file_path, review_status)
		VALUES ($1, $2, 'project', $3, 'document', $4, 'pending')`, evidenceID, orgID, uuid.New(), path)
	if err != nil {
		t.Fatal(err)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `DELETE FROM evidences WHERE id = $1 AND organization_id = $2`, evidenceID, orgID); err != nil {
		t.Fatal(err)
	}
	var pending int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM evidence_file_cleanup_jobs WHERE evidence_id = $1`, evidenceID).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if pending != 1 {
		t.Fatalf("pending inside transaction = %d, want 1", pending)
	}
	if err := tx.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM evidence_file_cleanup_jobs WHERE evidence_id = $1`, evidenceID).Scan(&pending); err != nil {
		t.Fatal(err)
	}
	if pending != 0 {
		t.Fatalf("pending after rollback = %d, want 0", pending)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("rollback removed file: %v", err)
	}

	if _, err := pool.Exec(ctx, `DELETE FROM evidences WHERE id = $1 AND organization_id = $2`, evidenceID, orgID); err != nil {
		t.Fatal(err)
	}
	var queuedPath string
	if err := pool.QueryRow(ctx, `SELECT file_path FROM evidence_file_cleanup_jobs WHERE evidence_id = $1 AND organization_id = $2 AND processed_at IS NULL`, evidenceID, orgID).Scan(&queuedPath); err != nil {
		t.Fatal(err)
	}
	if queuedPath != path {
		t.Fatalf("queued path = %q, want original path", queuedPath)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("file removed before cleanup worker: %v", err)
	}
	cleanup := NewFileCleanup(pool, storage)
	processed, failed, err := cleanup.ProcessPending(ctx, 100)
	if err != nil || processed != 1 || failed != 0 {
		t.Fatalf("ProcessPending() = (%d, %d, %v), want (1, 0, nil)", processed, failed, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("file still exists after cleanup: %v", err)
	}
	var completed bool
	if err := pool.QueryRow(ctx, `SELECT processed_at IS NOT NULL FROM evidence_file_cleanup_jobs WHERE evidence_id = $1`, evidenceID).Scan(&completed); err != nil || !completed {
		t.Fatalf("cleanup job completion = %v, err = %v", completed, err)
	}
	processed, failed, err = cleanup.ProcessPending(ctx, 100)
	if err != nil || processed != 0 || failed != 0 {
		t.Fatalf("idempotent ProcessPending() = (%d, %d, %v)", processed, failed, err)
	}
	outside := filepath.Join(t.TempDir(), "unrelated.txt")
	if err := os.WriteFile(outside, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE evidence_file_cleanup_jobs
		SET processed_at = NULL, file_path = $2, next_attempt_at = now()
		WHERE evidence_id = $1`, evidenceID, outside); err != nil {
		t.Fatal(err)
	}
	processed, failed, err = cleanup.ProcessPending(ctx, 100)
	if err != nil || processed != 0 || failed != 1 {
		t.Fatalf("tampered path ProcessPending() = (%d, %d, %v), want (0, 1, nil)", processed, failed, err)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("tampered path removed unrelated file: %v", err)
	}
	var failureCode string
	if err := pool.QueryRow(ctx, `SELECT last_failure_code FROM evidence_file_cleanup_jobs WHERE evidence_id = $1`, evidenceID).Scan(&failureCode); err != nil || failureCode != "invalid_path" {
		t.Fatalf("failure code = %q, err = %v", failureCode, err)
	}
}

func TestOrganizationCascadeQueuesEvidenceFileCleanup(t *testing.T) {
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
	orgID, evidenceID := uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'cascade cleanup integration')`, orgID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID)
		_, _ = pool.Exec(ctx, `DELETE FROM evidence_file_cleanup_jobs WHERE organization_id = $1`, orgID)
	})
	storage := NewStorage(t.TempDir())
	path, err := storage.Save(orgID, evidenceID, "txt", strings.NewReader("private"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO evidences (id, organization_id, related_entity_type, related_entity_id, evidence_type, file_path, review_status)
		VALUES ($1, $2, 'project', $3, 'document', $4, 'pending')`, evidenceID, orgID, uuid.New(), path); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID); err != nil {
		t.Fatal(err)
	}
	var queued int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM evidence_file_cleanup_jobs WHERE evidence_id = $1 AND processed_at IS NULL`, evidenceID).Scan(&queued); err != nil || queued != 1 {
		t.Fatalf("cascade queued jobs = %d, err = %v", queued, err)
	}
	processed, failed, err := NewFileCleanup(pool, storage).ProcessPending(ctx, 100)
	if err != nil || processed != 1 || failed != 0 {
		t.Fatalf("cascade cleanup = (%d, %d, %v)", processed, failed, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("cascade file remains: %v", err)
	}
}
