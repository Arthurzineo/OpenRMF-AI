//go:build integration

package risks

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/evidences"
)

func TestRiskMutationAuditAtomicMinimalAndAttributed(t *testing.T) {
	deps := newTestServer(t)
	identity := registerAndLogin(t, deps)
	ctx := context.Background()
	svc := NewService(Dependencies{Repo: NewRepository(deps.pool), Pool: deps.pool, Evidences: evidences.NewRepository(deps.pool)})
	status := string(StatusNew)
	secretTitle := "private risk title " + uuid.NewString()
	created, _, err := svc.Create(ctx, identity.OrgID, auth.RoleAdmin, identity.UserID, CreateRequest{
		Title: secretTitle, Source: string(SourceManual), Category: string(CategorySecurity), Status: &status,
	})
	if err != nil {
		t.Fatal(err)
	}
	assertRiskAudit(t, deps, identity, created.ID, "created", "", "new", secretTitle)

	newTitle := "private changed title"
	if _, _, err := svc.Update(ctx, identity.OrgID, created.ID, auth.RoleAdmin, identity.UserID, UpdateRequest{Title: &newTitle}); err != nil {
		t.Fatal(err)
	}
	assertRiskAudit(t, deps, identity, created.ID, "updated", "", "", newTitle)
	closed := string(StatusClosed)
	if _, _, err := svc.Update(ctx, identity.OrgID, created.ID, auth.RoleAdmin, identity.UserID, UpdateRequest{Status: &closed}); err != nil {
		t.Fatal(err)
	}
	assertRiskAudit(t, deps, identity, created.ID, "closed", "new", "closed", newTitle)

	createFunction := "test_block_risk_create_" + strings.ReplaceAll(identity.OrgID.String(), "-", "")
	createTrigger := "trg_block_risk_create_" + strings.ReplaceAll(identity.OrgID.String(), "-", "")
	if _, err := deps.pool.Exec(ctx, fmt.Sprintf(`CREATE FUNCTION %s() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
		IF NEW.entity_type='risk' AND NEW.organization_id='%s'::uuid AND NEW.action='created'
		THEN RAISE EXCEPTION 'risk audit blocked'; END IF;
		RETURN NEW; END $$`, createFunction, identity.OrgID)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = deps.pool.Exec(context.Background(), "DROP FUNCTION IF EXISTS "+createFunction+"() CASCADE")
	})
	if _, err := deps.pool.Exec(ctx, fmt.Sprintf(`CREATE TRIGGER %s BEFORE INSERT ON audit_logs FOR EACH ROW EXECUTE FUNCTION %s()`, createTrigger, createFunction)); err != nil {
		t.Fatal(err)
	}
	blockedCreateTitle := "blocked risk creation " + uuid.NewString()
	if _, _, err := svc.Create(ctx, identity.OrgID, auth.RoleAdmin, identity.UserID, CreateRequest{
		Title: blockedCreateTitle, Source: string(SourceManual), Category: string(CategorySecurity), Status: &status,
	}); err == nil {
		t.Fatal("create succeeded despite audit failure")
	}
	var blockedCount int
	if err := deps.pool.QueryRow(ctx, `SELECT count(*) FROM risks WHERE organization_id=$1 AND title=$2`, identity.OrgID, blockedCreateTitle).Scan(&blockedCount); err != nil || blockedCount != 0 {
		t.Fatalf("risk persisted after blocked audit: count=%d err=%v", blockedCount, err)
	}
	if _, err := deps.pool.Exec(ctx, "DROP TRIGGER "+createTrigger+" ON audit_logs"); err != nil {
		t.Fatal(err)
	}

	functionName := "test_block_risk_audit_" + strings.ReplaceAll(created.ID.String(), "-", "")
	triggerName := "trg_block_risk_audit_" + strings.ReplaceAll(created.ID.String(), "-", "")
	if _, err := deps.pool.Exec(ctx, fmt.Sprintf(`CREATE FUNCTION %s() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
		IF NEW.entity_type='risk' AND NEW.entity_id='%s'::uuid THEN RAISE EXCEPTION 'audit blocked'; END IF;
		RETURN NEW; END $$`, functionName, created.ID)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = deps.pool.Exec(context.Background(), "DROP FUNCTION IF EXISTS "+functionName+"() CASCADE")
	})
	if _, err := deps.pool.Exec(ctx, fmt.Sprintf(`CREATE TRIGGER %s BEFORE INSERT ON audit_logs FOR EACH ROW EXECUTE FUNCTION %s()`, triggerName, functionName)); err != nil {
		t.Fatal(err)
	}
	blockedTitle := "should not persist"
	if _, _, err := svc.Update(ctx, identity.OrgID, created.ID, auth.RoleAdmin, identity.UserID, UpdateRequest{Title: &blockedTitle}); err == nil {
		t.Fatal("update succeeded despite audit failure")
	}
	stored, err := svc.Get(ctx, identity.OrgID, created.ID)
	if err != nil || stored.Title != newTitle {
		t.Fatalf("risk changed after audit failure: %#v %v", stored, err)
	}
	if err := svc.Delete(ctx, identity.OrgID, created.ID, auth.RoleAdmin, identity.UserID); err == nil {
		t.Fatal("delete succeeded despite audit failure")
	}
	if _, err := svc.Get(ctx, identity.OrgID, created.ID); err != nil {
		t.Fatalf("risk deleted after audit failure: %v", err)
	}
	if _, err := deps.pool.Exec(ctx, "DROP TRIGGER "+triggerName+" ON audit_logs"); err != nil {
		t.Fatal(err)
	}
	if err := svc.Delete(ctx, identity.OrgID, created.ID, auth.RoleAdmin, identity.UserID); err != nil {
		t.Fatal(err)
	}
	assertRiskAudit(t, deps, identity, created.ID, "deleted", "closed", "", secretTitle)
}

func assertRiskAudit(t *testing.T, deps *testDeps, identity registeredIdentity, riskID uuid.UUID, action, oldStatus, newStatus, privateText string) {
	t.Helper()
	var count int
	var actor *uuid.UUID
	var oldValue, newValue, metadata []byte
	err := deps.pool.QueryRow(context.Background(), `SELECT count(*) OVER (),user_id,old_value,new_value,metadata
		FROM audit_logs WHERE organization_id=$1 AND entity_type='risk' AND entity_id=$2 AND action=$3`, identity.OrgID, riskID, action).
		Scan(&count, &actor, &oldValue, &newValue, &metadata)
	if err != nil || count != 1 || actor == nil || *actor != identity.UserID {
		t.Fatalf("audit %s count=%d actor=%v err=%v", action, count, actor, err)
	}
	combined := string(oldValue) + string(newValue) + string(metadata)
	if strings.Contains(combined, privateText) || strings.Contains(combined, "private") {
		t.Fatalf("audit leaked private text: %s", combined)
	}
	if oldStatus != "" && !strings.Contains(string(oldValue), oldStatus) {
		t.Fatalf("old status missing: %s", oldValue)
	}
	if newStatus != "" && !strings.Contains(string(newValue), newStatus) {
		t.Fatalf("new status missing: %s", newValue)
	}
}
