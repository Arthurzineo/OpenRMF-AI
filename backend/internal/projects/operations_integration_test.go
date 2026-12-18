//go:build integration

package projects

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
)

func TestOperationalLifecycle(t *testing.T) {
	ctx := context.Background()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("requires isolated PostgreSQL")
	}
	db, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal("test database unavailable")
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
	org, project, author, reviewer, risk := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	exec("INSERT INTO organizations(id,name) VALUES($1,'Operational test')", org)
	for _, u := range []uuid.UUID{author, reviewer} {
		exec("INSERT INTO users(id,name,email,password_hash) VALUES($1,'Test',$2,'disabled')", u, u.String()+"@example.test")
		exec("INSERT INTO organization_members(organization_id,user_id,role) VALUES($1,$2,'admin')", org, u)
	}
	exec("INSERT INTO governance_items(organization_id,type,title,status,severity_limit) VALUES($1,'risk_appetite','Test','active',8)", org)
	exec("INSERT INTO ai_projects(id,organization_id,name,status,ai_type) VALUES($1,$2,'Test','draft','rag')", project, org)
	load := func() reviewState {
		t.Helper()
		var s reviewState
		if err := tx.QueryRow(ctx, reviewSQL, org, project).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	var other reviewState
	if err := tx.QueryRow(ctx, reviewSQL, uuid.New(), project).Scan(&other); err != pgx.ErrNoRows {
		t.Fatal("cross-tenant read")
	}
	if s := load(); !s.Controlled || len(s.blockers("")) == 0 {
		t.Fatal("missing controls")
	}
	exec("INSERT INTO map_assessments(organization_id,project_id,status,purpose,context_of_use,potential_impacts,human_oversight,known_limitations,expected_benefits,non_ai_alternatives,indirectly_affected_users) VALUES($1,$2,'completed','test','evaluation','privacy','review','limitations','speed','manual','staff')", org, project)
	exec("INSERT INTO risks(id,organization_id,project_id,title,source,category,status) VALUES($1,$2,$3,'Test','manual','privacy','measured')", risk, org, project)
	exec("INSERT INTO risk_measurements(organization_id,risk_id,inherent_score,residual_score) VALUES($1,$2,16,9)", org, risk)
	exec("SAVEPOINT independent")
	if _, err := tx.Exec(ctx, "INSERT INTO evidences(organization_id,related_entity_type,related_entity_id,evidence_type,url,uploaded_by,reviewed_by,review_status) VALUES($1,'project',$2,'link','https://example.test',$3,$3,'approved')", org, project, author); err == nil {
		t.Fatal("self approval accepted")
	}
	exec("ROLLBACK TO independent")
	exec("INSERT INTO evidences(organization_id,related_entity_type,related_entity_id,evidence_type,url,uploaded_by,reviewed_by,review_status) VALUES($1,'project',$2,'link','https://example.test',$3,$4,'approved')", org, project, author, reviewer)
	record := func(actor uuid.UUID, in reviewInput, allow bool) {
		t.Helper()
		s := load()
		in.Note = "Synthetic evaluation"
		msg := s.validate(&in, actor, auth.RoleAdmin)
		if (msg == "") != allow {
			t.Fatalf("event %s expected allow=%v: %s", in.Kind, allow, msg)
		}
		if allow {
			if err := recordReview(ctx, tx, org, project, actor, in, s); err != nil {
				t.Fatal(err)
			}
		}
	}
	value := 1.0
	for _, d := range dimensions {
		record(author, reviewInput{Kind: "test", Version: "v1", Dimension: d, Target: &value, Result: &value, Metric: "score", Comparator: "min"}, true)
	}
	submit := reviewInput{Kind: "submit", Version: "v1", Days: 30}
	record(author, submit, false)
	submit.Exception = true
	record(author, submit, true)
	approve := reviewInput{Kind: "approve", Exception: true, Reference: load().Decision.ID}
	record(author, approve, false)
	exec("UPDATE ai_projects SET purpose='new context' WHERE id=$1 AND organization_id=$2", project, org)
	record(reviewer, approve, false)
	record(author, submit, true)
	approve.Reference = load().Decision.ID
	record(reviewer, approve, true)
	if s := load(); s.Status != "in_production" || !s.Decision.Current {
		t.Fatal("missing effective approval")
	}
	record(author, reviewInput{Kind: "incident", Severity: "critical"}, true)
	record(reviewer, reviewInput{Kind: "suspend"}, true)
	record(author, submit, false)
	ref := load().Incidents[0].ID
	record(reviewer, reviewInput{Kind: "resolve", Reference: ref}, false)
	record(author, reviewInput{Kind: "investigate", Reference: ref}, true)
	record(reviewer, reviewInput{Kind: "resolve", Reference: ref}, true)
	record(author, submit, true)
	approve.Reference = load().Decision.ID
	record(reviewer, approve, true)
	record(author, reviewInput{Kind: "monitor"}, true)
	var count int
	if err := tx.QueryRow(ctx, "SELECT count(*) FROM audit_logs WHERE organization_id=$1 AND action='operational_approve'", org).Scan(&count); err != nil || count != 2 {
		t.Fatal("expected two audit records")
	}
}
