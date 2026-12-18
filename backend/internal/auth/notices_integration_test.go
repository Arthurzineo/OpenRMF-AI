//go:build integration

package auth

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func TestOperationalNoticeEligibility(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("requires isolated database")
	}
	ctx := context.Background()
	db, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal("connection failed")
	}
	defer db.Close(ctx)
	tx, err := db.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := tx.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	org, person, project := uuid.New(), uuid.New(), uuid.New()
	exec("INSERT INTO organizations(id,name) VALUES($1,'Notice test')", org)
	exec("INSERT INTO users(id,email,name,password_hash) VALUES($1,$2,'test','disabled')", person, person.String()+"@example.test")
	exec("INSERT INTO organization_members(organization_id,user_id,role) VALUES($1,$2,'admin')", org, person)
	exec("INSERT INTO ai_projects(id,organization_id,name,status,ai_type) VALUES($1,$2,'test','draft','rag')", project, org)
	exec("INSERT INTO project_reviews(organization_id,project_id,actor_id,kind,details,snapshot,due_at) VALUES($1,$2,$3,'incident','{}','sample',now()-interval '1 hour')", org, project, person)
	claim := func(want bool) {
		t.Helper()
		var event, u, p uuid.UUID
		var email, stage string
		var day time.Time
		err := tx.QueryRow(ctx, claimNotice).Scan(&event, &u, &email, &stage, &p, &day)
		if !want && err == pgx.ErrNoRows {
			return
		}
		if !want || err != nil || u != person || p != project || stage != "overdue" {
			t.Fatalf("notice eligibility mismatch: %v", err)
		}
	}
	claim(false)
	exec("UPDATE users SET email_verified_at=now() WHERE id=$1", person)
	claim(true)
	claim(false)
}
