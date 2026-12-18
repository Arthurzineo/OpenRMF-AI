//go:build integration

package evidences_test

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/dashboard"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/evidences"
	"os"
	"testing"
)

func TestEvidenceNamesAndAlertsStayInOrganization(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("requires migrated test database")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	a, b, project := uuid.New(), uuid.New(), uuid.New()
	exec("INSERT INTO organizations(id,name) VALUES ($1,'A'),($2,'B')", a, b)
	defer db.Exec(ctx, "DELETE FROM organizations WHERE id IN ($1,$2)", a, b)
	exec("INSERT INTO ai_projects(id,organization_id,name,ai_type,status) VALUES ($1,$2,'Scoped project','other','draft')", project, a)
	one, two := uuid.New(), uuid.New()
	exec(`INSERT INTO evidences(id,organization_id,related_entity_type,related_entity_id,evidence_type,url,review_status,valid_until)
 VALUES ($1,$2,'project',$3,'link','https://example.test','approved',now()+interval '1 day'),
 ($4,$5,'project',$3,'link','https://example.test','pending',now()+interval '1 day')`, one, a, project, two, b)
	repo := evidences.NewRepository(db)
	for _, org := range []uuid.UUID{a, b} {
		names, err := repo.PageNames(ctx, org, []uuid.UUID{one, two})
		if err != nil {
			t.Fatal(err)
		}
		if len(names) != 1 || (org == a && names[one] != "Scoped project") || (org == b && names[two] != "") {
			t.Fatal("invalid related names")
		}
		alerts, err := (dashboard.AlertRepository{Pool: db}).Alerts(ctx, org)
		if err != nil || (org == a && alerts.ExpiringEvidence != 1) || (org == b && alerts.ExpiringEvidence != 0) {
			t.Fatalf("alerts: %+v, %v", alerts, err)
		}
	}
}
