//go:build integration

package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/database"
)

func TestBootstrapGrantsOnlyOneAuditedOwner(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://openrmf:openrmf@localhost:5433/openrmf_ai?sslmode=disable"
	}
	ctx := context.Background()
	if err := database.Up(ctx, url, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	pool, err := database.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	var existing int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM platform_operators`).Scan(&existing); err != nil {
		t.Fatal(err)
	}
	if existing != 0 {
		t.Skip("bootstrap test requires an isolated database with no platform operators")
	}
	userID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO users(id,name,email,password_hash) VALUES($1,'bootstrap-test',$2,'test-only')`, userID, userID.String()+"@example.test"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		pool.Exec(ctx, `DELETE FROM platform_operators WHERE user_id=$1`, userID)
		pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	})
	if err := bootstrap(ctx, pool, userID, "TEST-CHANGE-1"); err != nil {
		t.Fatal(err)
	}
	if err := bootstrap(ctx, pool, userID, "TEST-CHANGE-2"); err == nil {
		t.Fatal("second bootstrap unexpectedly granted")
	}
	var role string
	if err := pool.QueryRow(ctx, `SELECT role FROM platform_operators WHERE user_id=$1`, userID).Scan(&role); err != nil || role != "owner" {
		t.Fatalf("role=%q err=%v", role, err)
	}
	var audited int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM platform_audit_events WHERE action='bootstrap_granted' AND entity_id=$1`, userID).Scan(&audited); err != nil || audited != 1 {
		t.Fatalf("audit count=%d err=%v", audited, err)
	}
}
