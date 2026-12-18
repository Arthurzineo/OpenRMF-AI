//go:build integration

package management

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/database"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/evidences"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/risks"
)

func TestManagementMutationAuditIsAtomicAndMinimal(t *testing.T) {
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
	orgID, actorID := uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id,name) VALUES ($1,'management audit')`, orgID); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID) }()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id,name,email,password_hash) VALUES ($1,'Management auditor',$2,'test-hash')`, actorID, actorID.String()+"@example.invalid"); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, actorID) }()
	var riskID, actionID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO risks (organization_id,title,source,category,status)
		VALUES ($1,'Audit risk','manual','security','new') RETURNING id`, orgID).Scan(&riskID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO management_actions (organization_id,risk_id,title,description,status)
		VALUES ($1,$2,'Action','private action description','new') RETURNING id`, orgID, riskID).Scan(&actionID); err != nil {
		t.Fatal(err)
	}
	var createdCount int
	var createdPayload []byte
	if err := pool.QueryRow(ctx, `SELECT count(*) OVER (),new_value FROM audit_logs
		WHERE organization_id=$1 AND entity_type='management_action' AND entity_id=$2 AND action='created'`, orgID, actionID).Scan(&createdCount, &createdPayload); err != nil {
		t.Fatalf("create audit missing: %v", err)
	}
	if createdCount != 1 || strings.Contains(string(createdPayload), "private action description") {
		t.Fatalf("create audit count=%d payload=%s", createdCount, createdPayload)
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var setting string
	if err := tx.QueryRow(ctx, `SELECT set_config('openrmf.actor_user_id',$1,true)`, actorID.String()).Scan(&setting); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `UPDATE management_actions SET status='under_review',updated_at=now() WHERE organization_id=$1 AND id=$2`, orgID, actionID); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var auditCount int
	var loggedActor *uuid.UUID
	var oldJSON, newJSON, metadata []byte
	if err := pool.QueryRow(ctx, `SELECT count(*) OVER (),user_id,old_value,new_value,metadata FROM audit_logs
		WHERE organization_id=$1 AND entity_type='management_action' AND entity_id=$2 AND action='status_changed'`, orgID, actionID).
		Scan(&auditCount, &loggedActor, &oldJSON, &newJSON, &metadata); err != nil {
		t.Fatalf("status audit missing: %v", err)
	}
	if auditCount != 1 || loggedActor == nil || *loggedActor != actorID {
		t.Fatalf("audit count=%d actor=%v", auditCount, loggedActor)
	}
	var oldValue, newValue, meta map[string]any
	for _, entry := range []struct {
		data   []byte
		target *map[string]any
	}{{oldJSON, &oldValue}, {newJSON, &newValue}, {metadata, &meta}} {
		if err := json.Unmarshal(entry.data, entry.target); err != nil {
			t.Fatal(err)
		}
	}
	if len(oldValue) != 1 || oldValue["status"] != "new" || len(newValue) != 1 || newValue["status"] != "under_review" {
		t.Fatalf("audit payload old=%v new=%v", oldValue, newValue)
	}
	if meta["source"] != "management_status_trigger" {
		t.Fatalf("metadata=%v", meta)
	}

	suffix := strings.ReplaceAll(actionID.String(), "-", "")
	functionName, triggerName := "test_block_management_audit_"+suffix, "trg_block_management_audit_"+suffix
	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE FUNCTION %s() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
		IF NEW.entity_type='management_action' AND NEW.entity_id='%s'::uuid THEN RAISE EXCEPTION 'audit blocked'; END IF;
		RETURN NEW; END $$`, functionName, actionID)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DROP FUNCTION IF EXISTS "+functionName+"() CASCADE") })
	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TRIGGER %s BEFORE INSERT ON audit_logs FOR EACH ROW EXECUTE FUNCTION %s()`, triggerName, functionName)); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE management_actions SET status='plan_defined' WHERE organization_id=$1 AND id=$2`, orgID, actionID); err == nil {
		t.Fatal("status update succeeded despite failed audit")
	}
	var status string
	if err := pool.QueryRow(ctx, `SELECT status FROM management_actions WHERE organization_id=$1 AND id=$2`, orgID, actionID).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "under_review" {
		t.Fatalf("status=%q after failed audit", status)
	}
	if _, err := pool.Exec(ctx, "DROP TRIGGER "+triggerName+" ON audit_logs"); err != nil {
		t.Fatal(err)
	}
	nextStatus := string(StatusPlanDefined)
	combinedTitle := "private title changed with status"
	service := NewService(Dependencies{Repo: NewRepository(pool), RisksRepo: risks.NewRepository(pool), Pool: pool, Evidences: evidences.NewRepository(pool)})
	item, fields, err := service.Update(ctx, orgID, actionID, auth.RoleAdmin, actorID, UpdateRequest{Status: &nextStatus, Title: &combinedTitle})
	if err != nil || len(fields) != 0 || item == nil || item.Status != StatusPlanDefined {
		t.Fatalf("service Update() item=%#v fields=%v err=%v", item, fields, err)
	}
	var total int
	var latestActor *uuid.UUID
	var latestMetadata []byte
	if err := pool.QueryRow(ctx, `SELECT count(*) OVER (),user_id,metadata FROM audit_logs
		WHERE organization_id=$1 AND entity_type='management_action' AND entity_id=$2 AND action='status_changed'
		ORDER BY created_at DESC,id DESC LIMIT 1`, orgID, actionID).Scan(&total, &latestActor, &latestMetadata); err != nil {
		t.Fatal(err)
	}
	if total != 2 || latestActor == nil || *latestActor != actorID {
		t.Fatalf("service status audit count=%d actor=%v", total, latestActor)
	}
	var latestMeta struct {
		ChangedFields []string `json:"changed_fields"`
	}
	if err := json.Unmarshal(latestMetadata, &latestMeta); err != nil {
		t.Fatal(err)
	}
	if len(latestMeta.ChangedFields) != 2 || latestMeta.ChangedFields[0] != "status" || latestMeta.ChangedFields[1] != "title" || strings.Contains(string(latestMetadata), combinedTitle) {
		t.Fatalf("combined status audit metadata=%s", latestMetadata)
	}
	newTitle := "new private action title"
	if _, _, err := service.Update(ctx, orgID, actionID, auth.RoleAdmin, actorID, UpdateRequest{Title: &newTitle}); err != nil {
		t.Fatal(err)
	}
	var changedFields []string
	var updateActor *uuid.UUID
	var updateCount int
	var updateMeta []byte
	if err := pool.QueryRow(ctx, `SELECT count(*) OVER (),user_id,metadata FROM audit_logs
		WHERE organization_id=$1 AND entity_type='management_action' AND entity_id=$2 AND action='updated'`, orgID, actionID).
		Scan(&updateCount, &updateActor, &updateMeta); err != nil {
		t.Fatal(err)
	}
	var updateMetadata struct {
		ChangedFields []string `json:"changed_fields"`
	}
	if err := json.Unmarshal(updateMeta, &updateMetadata); err != nil {
		t.Fatal(err)
	}
	changedFields = updateMetadata.ChangedFields
	if updateCount != 1 || updateActor == nil || *updateActor != actorID || len(changedFields) != 1 || changedFields[0] != "title" || strings.Contains(string(updateMeta), newTitle) {
		t.Fatalf("update audit count=%d actor=%v metadata=%s", updateCount, updateActor, updateMeta)
	}
	newStatus := string(StatusNew)
	created, fields, err := service.Create(ctx, orgID, auth.RoleAdmin, actorID, CreateRequest{RiskID: &riskID, Title: "secret new action", Status: &newStatus})
	if err != nil || len(fields) != 0 || created == nil {
		t.Fatalf("service Create() item=%#v fields=%v err=%v", created, fields, err)
	}
	var createActor *uuid.UUID
	var createCount int
	var serviceCreatePayload []byte
	if err := pool.QueryRow(ctx, `SELECT count(*) OVER (),user_id,new_value FROM audit_logs
		WHERE organization_id=$1 AND entity_type='management_action' AND entity_id=$2 AND action='created'`, orgID, created.ID).
		Scan(&createCount, &createActor, &serviceCreatePayload); err != nil {
		t.Fatal(err)
	}
	if createCount != 1 || createActor == nil || *createActor != actorID || strings.Contains(string(serviceCreatePayload), "secret new action") {
		t.Fatalf("service create audit count=%d actor=%v payload=%s", createCount, createActor, serviceCreatePayload)
	}
	createBlockFn := "test_block_management_create_" + strings.ReplaceAll(orgID.String(), "-", "")
	createBlockTrigger := "trg_block_management_create_" + strings.ReplaceAll(orgID.String(), "-", "")
	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE FUNCTION %s() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
		IF NEW.entity_type='management_action' AND NEW.organization_id='%s'::uuid AND NEW.action='created' THEN RAISE EXCEPTION 'audit creation blocked'; END IF;
		RETURN NEW; END $$`, createBlockFn, orgID)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DROP FUNCTION IF EXISTS "+createBlockFn+"() CASCADE") })
	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TRIGGER %s BEFORE INSERT ON audit_logs FOR EACH ROW EXECUTE FUNCTION %s()`, createBlockTrigger, createBlockFn)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := service.Create(ctx, orgID, auth.RoleAdmin, actorID, CreateRequest{RiskID: &riskID, Title: "blocked create", Status: &newStatus}); err == nil {
		t.Fatal("create succeeded despite audit write failure")
	}
	var blockedCreateCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM management_actions WHERE organization_id=$1 AND title='blocked create'`, orgID).Scan(&blockedCreateCount); err != nil {
		t.Fatal(err)
	}
	if blockedCreateCount != 0 {
		t.Fatalf("created %d actions despite audit failure", blockedCreateCount)
	}
	if _, err := pool.Exec(ctx, "DROP TRIGGER "+createBlockTrigger+" ON audit_logs"); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, fmt.Sprintf(`CREATE TRIGGER %s BEFORE INSERT ON audit_logs FOR EACH ROW EXECUTE FUNCTION %s()`, triggerName, functionName)); err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(ctx, orgID, actionID, auth.RoleAdmin, actorID); err == nil {
		t.Fatal("delete succeeded despite audit write failure")
	}
	if err := pool.QueryRow(ctx, `SELECT status FROM management_actions WHERE organization_id=$1 AND id=$2`, orgID, actionID).Scan(&status); err != nil {
		t.Fatalf("delete did not roll back: %v", err)
	}
	if _, err := pool.Exec(ctx, "DROP TRIGGER "+triggerName+" ON audit_logs"); err != nil {
		t.Fatal(err)
	}
	if err := service.Delete(ctx, orgID, actionID, auth.RoleAdmin, actorID); err != nil {
		t.Fatal(err)
	}
	var deleteActor *uuid.UUID
	var deleteCount int
	var deletePayload []byte
	if err := pool.QueryRow(ctx, `SELECT count(*) OVER (),user_id,old_value FROM audit_logs
		WHERE organization_id=$1 AND entity_type='management_action' AND entity_id=$2 AND action='deleted'`, orgID, actionID).
		Scan(&deleteCount, &deleteActor, &deletePayload); err != nil {
		t.Fatal(err)
	}
	if deleteCount != 1 || deleteActor == nil || *deleteActor != actorID || strings.Contains(string(deletePayload), newTitle) {
		t.Fatalf("delete audit count=%d actor=%v payload=%s", deleteCount, deleteActor, deletePayload)
	}
}
