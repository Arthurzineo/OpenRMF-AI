//go:build integration

package projects

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
)

func TestProjectsIntegration(t *testing.T) {
	deps := newTestServer(t)

	t.Run("G02/SupplierInventoryLifecycleAndTenant", func(t *testing.T) {
		admin := registerAndLogin(t, deps)
		foreign := registerAndLogin(t, deps)
		project := createProject(t, deps, authHeaders(admin), projectCreateRequest("supplier inventory", string(StatusUnderAssessment), string(AITypeRAG), string(CriticalityHigh), admin.UserID))
		path := projectURL(deps, project.ID) + "/suppliers"
		payload := map[string]any{
			"name": "External model provider", "component": "foundation model", "purpose": "Generate draft answers",
			"data_access": "personal", "criticality": "high", "contingency_plan": "Switch to manual triage",
		}
		missingPlan := map[string]any{
			"name": "Unsafe provider", "component": "model", "purpose": "Serve predictions",
			"data_access": "personal", "criticality": "high",
		}
		resp, body := postJSONWithHeaders(t, path, authHeaders(admin), missingPlan)
		assertStatus(t, resp, http.StatusUnprocessableEntity, body)
		assertValidationDetail(t, body, "contingency_plan")
		resp, body = postJSONWithHeaders(t, path, authHeaders(admin), payload)
		assertStatus(t, resp, http.StatusCreated, body)
		var created responseEnvelope[struct {
			ID     uuid.UUID `json:"id"`
			Status string    `json:"status"`
		}]
		decodeResponseJSON(t, body, &created)
		if created.Data.ID == uuid.Nil || created.Data.Status != "active" {
			t.Fatalf("supplier response = %#v", created.Data)
		}
		resp, body = getWithHeaders(t, path, authHeaders(admin))
		assertStatus(t, resp, http.StatusOK, body)
		var listed responseEnvelope[[]struct {
			ID uuid.UUID `json:"id"`
		}]
		decodeResponseJSON(t, body, &listed)
		if len(listed.Data) != 1 || listed.Data[0].ID != created.Data.ID {
			t.Fatalf("supplier list = %#v", listed.Data)
		}
		resp, body = putJSONWithHeaders(t, path+"/"+created.Data.ID.String(), authHeaders(admin), map[string]any{"status": "ended"})
		assertStatus(t, resp, http.StatusUnprocessableEntity, body)
		resp, body = putJSONWithHeaders(t, path+"/"+created.Data.ID.String(), authHeaders(admin), map[string]any{"status": "ended", "exit_plan": "Export data and revoke access"})
		assertStatus(t, resp, http.StatusOK, body)
		resp, body = getWithHeaders(t, path, authHeaders(foreign))
		assertStatus(t, resp, http.StatusNotFound, body)
		resp, body = putJSONWithHeaders(t, path+"/"+created.Data.ID.String(), authHeaders(foreign), map[string]any{"name": "tampered"})
		assertStatus(t, resp, http.StatusNotFound, body)
		resp, body = putJSONWithHeaders(t, path+"/"+created.Data.ID.String(), authHeaders(admin), map[string]any{"name": "rewritten"})
		assertStatus(t, resp, http.StatusConflict, body)
		if _, err := deps.pool.Exec(context.Background(), `UPDATE project_suppliers SET name='out-of-band rewrite' WHERE id=$1`, created.Data.ID); err == nil {
			t.Fatal("database accepted mutation of ended supplier")
		}
		var auditCount int
		if err := deps.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs WHERE organization_id=$1 AND entity_type='project_supplier' AND entity_id=$2`, admin.OrgID, created.Data.ID).Scan(&auditCount); err != nil || auditCount != 2 {
			t.Fatalf("supplier audit count=%d err=%v, want create and end", auditCount, err)
		}

		production := createProject(t, deps, authHeaders(admin), projectCreateRequest("supplier retirement gate", string(StatusInProduction), string(AITypeRAG), string(CriticalityHigh), admin.UserID))
		productionPath := projectURL(deps, production.ID)
		resp, body = postJSONWithHeaders(t, productionPath+"/suppliers", authHeaders(admin), payload)
		assertStatus(t, resp, http.StatusCreated, body)
		var activeSupplier responseEnvelope[struct {
			ID uuid.UUID `json:"id"`
		}]
		decodeResponseJSON(t, body, &activeSupplier)
		communication, rollback, retention := "Notify stakeholders", "Restore old service", "Keep records"
		resp, body = putJSONWithHeaders(t, productionPath, authHeaders(admin), UpdateRequest{
			RetirementCommunicationPlan: &communication, RetirementRollbackPlan: &rollback, RetirementRetentionPlan: &retention,
		})
		assertStatus(t, resp, http.StatusOK, body)
		resp, body = postJSONWithHeaders(t, productionPath+"/retirement/approve", authHeaders(admin), nil)
		assertStatus(t, resp, http.StatusOK, body)
		resp, body = postJSONWithHeaders(t, productionPath+"/retirement/execute", authHeaders(admin), nil)
		assertStatus(t, resp, http.StatusConflict, body)
		assertError(t, body, "CONFLICT", "end active supplier relationships before retirement")
		resp, body = putJSONWithHeaders(t, productionPath+"/suppliers/"+activeSupplier.Data.ID.String(), authHeaders(admin), map[string]any{"status": "ended", "exit_plan": "Revoke access and export records"})
		assertStatus(t, resp, http.StatusOK, body)
		if got := getProject(t, deps, authHeaders(admin), production.ID, http.StatusOK); got.RetirementApprovedAt != nil {
			t.Fatal("supplier change did not invalidate retirement approval")
		}
		resp, body = postJSONWithHeaders(t, productionPath+"/retirement/approve", authHeaders(admin), nil)
		assertStatus(t, resp, http.StatusOK, body)
		resp, body = postJSONWithHeaders(t, productionPath+"/retirement/execute", authHeaders(admin), nil)
		assertStatus(t, resp, http.StatusOK, body)
		resp, body = postJSONWithHeaders(t, productionPath+"/suppliers", authHeaders(admin), payload)
		assertStatus(t, resp, http.StatusConflict, body)
		if _, err := deps.pool.Exec(context.Background(), `INSERT INTO project_suppliers
			(organization_id,project_id,name,component,purpose,data_access,criticality,contingency_plan)
			VALUES ($1,$2,'out-of-band','model','predict','none','low','')`, admin.OrgID, production.ID); err == nil {
			t.Fatal("database accepted supplier insert into retired project")
		}
	})

	t.Run("CRUD/HappyPath", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		headers := authHeaders(identity)

		created := createProject(t, deps, headers, projectCreateRequest("crud project", string(StatusDraft), string(AITypeRAG), string(CriticalityMedium), identity.UserID))
		if created.ID == uuid.Nil {
			t.Fatalf("expected created id, got nil UUID")
		}

		list, _ := listProjects(t, deps, headers, "")
		if len(list) != 1 {
			t.Fatalf("expected list length 1, got %d: %#v", len(list), list)
		}

		got := getProject(t, deps, headers, created.ID, http.StatusOK)
		if got.ID != created.ID {
			t.Fatalf("get id = %s, want %s", got.ID, created.ID)
		}

		updatedName := "crud project updated"
		resp, body := putJSONWithHeaders(t, projectURL(deps, created.ID), headers, UpdateRequest{Name: &updatedName})
		assertStatus(t, resp, http.StatusOK, body)
		var updated responseEnvelope[Response]
		decodeResponseJSON(t, body, &updated)
		if updated.Data.Name != updatedName {
			t.Fatalf("updated name = %q, want %q", updated.Data.Name, updatedName)
		}

		resp, body = deleteWithHeaders(t, projectURL(deps, created.ID), headers)
		assertStatus(t, resp, http.StatusNoContent, body)

		resp, body = getWithHeaders(t, projectURL(deps, created.ID), headers)
		assertStatus(t, resp, http.StatusNotFound, body)
		assertError(t, body, "NOT_FOUND", "project not found")
	})

	t.Run("Governance/RetirementPlanPersistsAndIsTenantScoped", func(t *testing.T) {
		admin := registerAndLogin(t, deps)
		headers := authHeaders(admin)
		project := createProject(t, deps, headers, projectCreateRequest("retirement workflow", string(StatusInProduction), string(AITypeRAG), string(CriticalityHigh), admin.UserID))
		retired := string(StatusRetired)
		resp, body := putJSONWithHeaders(t, projectURL(deps, project.ID), headers, UpdateRequest{Status: &retired})
		assertStatus(t, resp, http.StatusUnprocessableEntity, body)
		assertValidationDetail(t, body, "retirement_communication_plan")
		assertValidationDetail(t, body, "retirement_rollback_plan")
		assertValidationDetail(t, body, "retirement_retention_plan")
		if got := getProject(t, deps, headers, project.ID, http.StatusOK); got.Status != string(StatusInProduction) {
			t.Fatalf("status after rejected retirement = %q", got.Status)
		}

		communication, rollback, retention := "Notify users before shutdown", "Restore previous version", "Retain records for 90 days"
		setMemberRole(t, deps, admin.OrgID, admin.UserID, auth.RoleProjectOwner)
		resp, body = putJSONWithHeaders(t, projectURL(deps, project.ID), headers, UpdateRequest{
			Status:                      &retired,
			RetirementCommunicationPlan: &communication,
			RetirementRollbackPlan:      &rollback,
			RetirementRetentionPlan:     &retention,
		})
		assertStatus(t, resp, http.StatusForbidden, body)
		setMemberRole(t, deps, admin.OrgID, admin.UserID, auth.RoleAdmin)
		resp, body = putJSONWithHeaders(t, projectURL(deps, project.ID), headers, UpdateRequest{
			Status:                      &retired,
			RetirementCommunicationPlan: &communication,
			RetirementRollbackPlan:      &rollback,
			RetirementRetentionPlan:     &retention,
		})
		assertStatus(t, resp, http.StatusUnprocessableEntity, body)
		assertValidationDetail(t, body, "status")
		resp, body = putJSONWithHeaders(t, projectURL(deps, project.ID), headers, UpdateRequest{
			RetirementCommunicationPlan: &communication,
			RetirementRollbackPlan:      &rollback,
			RetirementRetentionPlan:     &retention,
		})
		assertStatus(t, resp, http.StatusOK, body)
		resp, body = postJSONWithHeaders(t, projectURL(deps, project.ID)+"/retirement/execute", headers, nil)
		assertStatus(t, resp, http.StatusConflict, body)
		setMemberRole(t, deps, admin.OrgID, admin.UserID, auth.RoleProjectOwner)
		resp, body = postJSONWithHeaders(t, projectURL(deps, project.ID)+"/retirement/approve", headers, nil)
		assertStatus(t, resp, http.StatusForbidden, body)
		setMemberRole(t, deps, admin.OrgID, admin.UserID, auth.RoleAdmin)
		resp, body = postJSONWithHeaders(t, projectURL(deps, project.ID)+"/retirement/approve", headers, nil)
		assertStatus(t, resp, http.StatusOK, body)
		approved := getProject(t, deps, headers, project.ID, http.StatusOK)
		if approved.Status != string(StatusInProduction) || approved.RetirementApprovedBy == nil || *approved.RetirementApprovedBy != admin.UserID || approved.RetirementApprovedAt == nil {
			t.Fatalf("approved retirement = %#v", approved)
		}
		resp, body = postJSONWithHeaders(t, projectURL(deps, project.ID)+"/retirement/execute", headers, nil)
		assertStatus(t, resp, http.StatusOK, body)
		got := getProject(t, deps, headers, project.ID, http.StatusOK)
		if got.Status != retired || got.RetirementCommunicationPlan == nil || *got.RetirementCommunicationPlan != communication || got.RetirementRollbackPlan == nil || *got.RetirementRollbackPlan != rollback || got.RetirementRetentionPlan == nil || *got.RetirementRetentionPlan != retention || got.RetirementExecutedBy == nil || *got.RetirementExecutedBy != admin.UserID || got.RetirementExecutedAt == nil {
			t.Fatalf("persisted retirement plan = %#v", got)
		}
		var auditActor uuid.UUID
		var oldStatus, newStatus string
		if err := deps.pool.QueryRow(context.Background(), `
			SELECT user_id, old_value->>'status', new_value->>'status'
			FROM audit_logs
			WHERE organization_id = $1 AND entity_type = 'project' AND entity_id = $2 AND action = 'status_changed'
			ORDER BY created_at DESC LIMIT 1`, admin.OrgID, project.ID).Scan(&auditActor, &oldStatus, &newStatus); err != nil {
			t.Fatalf("retirement audit missing: %v", err)
		}
		if auditActor != admin.UserID || oldStatus != string(StatusInProduction) || newStatus != retired {
			t.Fatalf("retirement audit actor/status = %s/%q/%q", auditActor, oldStatus, newStatus)
		}
		var statusAuditCount int
		if err := deps.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs WHERE organization_id = $1 AND entity_type = 'project' AND entity_id = $2 AND action = 'status_changed'`, admin.OrgID, project.ID).Scan(&statusAuditCount); err != nil || statusAuditCount != 1 {
			t.Fatalf("retirement status audit count=%d err=%v, want exactly one", statusAuditCount, err)
		}

		other := registerAndLogin(t, deps)
		resp, body = getWithHeaders(t, projectURL(deps, project.ID), authHeaders(other))
		assertStatus(t, resp, http.StatusNotFound, body)
		blank := "  "
		resp, body = putJSONWithHeaders(t, projectURL(deps, project.ID), headers, UpdateRequest{RetirementRollbackPlan: &blank})
		assertStatus(t, resp, http.StatusUnprocessableEntity, body)
		assertValidationDetail(t, body, "retirement_rollback_plan")
		rewrittenRetention := "Retain records for 180 days"
		resp, body = putJSONWithHeaders(t, projectURL(deps, project.ID), headers, UpdateRequest{RetirementRetentionPlan: &rewrittenRetention})
		assertStatus(t, resp, http.StatusUnprocessableEntity, body)
		assertValidationDetail(t, body, "retirement_retention_plan")
		if _, err := deps.pool.Exec(context.Background(), `UPDATE ai_projects SET retirement_retention_plan = '' WHERE organization_id = $1 AND id = $2`, admin.OrgID, project.ID); err == nil {
			t.Fatal("database accepted an incomplete retirement plan")
		}
	})

	t.Run("Governance/RetirementRollsBackWhenAuditWriteFails", func(t *testing.T) {
		admin := registerAndLogin(t, deps)
		project := createProject(t, deps, authHeaders(admin), projectCreateRequest("rollback audit failure", string(StatusInProduction), string(AITypeRAG), string(CriticalityHigh), admin.UserID))
		communication, rollback, retention := "Notify users", "Restore service", "Keep records"
		resp, body := putJSONWithHeaders(t, projectURL(deps, project.ID), authHeaders(admin), UpdateRequest{
			RetirementCommunicationPlan: &communication,
			RetirementRollbackPlan:      &rollback, RetirementRetentionPlan: &retention,
		})
		assertStatus(t, resp, http.StatusOK, body)
		suffix := strings.ReplaceAll(project.ID.String(), "-", "")
		functionName := "test_block_project_audit_" + suffix
		triggerName := "trg_block_project_audit_" + suffix
		createFunction := fmt.Sprintf(`CREATE FUNCTION %s() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.entity_type = 'project' AND NEW.entity_id = '%s'::uuid THEN RAISE EXCEPTION 'audit blocked for regression'; END IF; RETURN NEW; END $$`, functionName, project.ID)
		if _, err := deps.pool.Exec(context.Background(), createFunction); err != nil {
			t.Fatalf("create test audit blocker: %v", err)
		}
		t.Cleanup(func() {
			_, _ = deps.pool.Exec(context.Background(), "DROP FUNCTION IF EXISTS "+functionName+"() CASCADE")
		})
		if _, err := deps.pool.Exec(context.Background(), fmt.Sprintf(`CREATE TRIGGER %s BEFORE INSERT ON audit_logs FOR EACH ROW EXECUTE FUNCTION %s()`, triggerName, functionName)); err != nil {
			t.Fatalf("create test audit blocker trigger: %v", err)
		}
		resp, body = postJSONWithHeaders(t, projectURL(deps, project.ID)+"/retirement/approve", authHeaders(admin), nil)
		assertStatus(t, resp, http.StatusInternalServerError, body)
		if got := getProject(t, deps, authHeaders(admin), project.ID, http.StatusOK); got.RetirementApprovedAt != nil {
			t.Fatalf("approval persisted despite failed audit: %#v", got)
		}
		if _, err := deps.pool.Exec(context.Background(), "DROP TRIGGER "+triggerName+" ON audit_logs"); err != nil {
			t.Fatalf("remove test audit blocker: %v", err)
		}
		resp, body = postJSONWithHeaders(t, projectURL(deps, project.ID)+"/retirement/approve", authHeaders(admin), nil)
		assertStatus(t, resp, http.StatusOK, body)
		if _, err := deps.pool.Exec(context.Background(), fmt.Sprintf(`CREATE TRIGGER %s BEFORE INSERT ON audit_logs FOR EACH ROW EXECUTE FUNCTION %s()`, triggerName, functionName)); err != nil {
			t.Fatalf("restore test audit blocker: %v", err)
		}

		resp, body = postJSONWithHeaders(t, projectURL(deps, project.ID)+"/retirement/execute", authHeaders(admin), nil)
		assertStatus(t, resp, http.StatusInternalServerError, body)
		got := getProject(t, deps, authHeaders(admin), project.ID, http.StatusOK)
		if got.Status != string(StatusInProduction) || got.RetirementApprovedAt == nil || got.RetirementExecutedAt != nil || got.RetirementCommunicationPlan == nil {
			t.Fatalf("project changed despite audit failure: %#v", got)
		}
		var count int
		if err := deps.pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs WHERE organization_id = $1 AND entity_type = 'project' AND entity_id = $2 AND action = 'status_changed'`, admin.OrgID, project.ID).Scan(&count); err != nil || count != 0 {
			t.Fatalf("failed transition audit count=%d err=%v", count, err)
		}
	})

	t.Run("Governance/RetirementApprovalInvalidatesOnPlanChangeAndIsTenantScoped", func(t *testing.T) {
		admin := registerAndLogin(t, deps)
		other := registerAndLogin(t, deps)
		project := createProject(t, deps, authHeaders(admin), projectCreateRequest("approval invalidation", string(StatusInProduction), string(AITypeRAG), string(CriticalityHigh), admin.UserID))
		approveURL := projectURL(deps, project.ID) + "/retirement/approve"
		executeURL := projectURL(deps, project.ID) + "/retirement/execute"
		resp, body := postJSONWithHeaders(t, approveURL, authHeaders(admin), nil)
		assertStatus(t, resp, http.StatusConflict, body)
		communication, rollback, retention := "Notify users", "Restore service", "Keep records"
		resp, body = putJSONWithHeaders(t, projectURL(deps, project.ID), authHeaders(admin), UpdateRequest{
			RetirementCommunicationPlan: &communication, RetirementRollbackPlan: &rollback, RetirementRetentionPlan: &retention,
		})
		assertStatus(t, resp, http.StatusOK, body)
		resp, body = postJSONWithHeaders(t, approveURL, authHeaders(other), nil)
		assertStatus(t, resp, http.StatusNotFound, body)
		resp, body = postJSONWithHeaders(t, approveURL, authHeaders(admin), nil)
		assertStatus(t, resp, http.StatusOK, body)
		changedProvider := "New model supplier"
		resp, body = putJSONWithHeaders(t, projectURL(deps, project.ID), authHeaders(admin), UpdateRequest{Provider: &changedProvider})
		assertStatus(t, resp, http.StatusOK, body)
		if got := getProject(t, deps, authHeaders(admin), project.ID, http.StatusOK); got.RetirementApprovedAt != nil {
			t.Fatalf("changed supplier kept stale retirement approval: %#v", got)
		}
		resp, body = postJSONWithHeaders(t, approveURL, authHeaders(admin), nil)
		assertStatus(t, resp, http.StatusOK, body)
		updatedRollback := "Restore previous deployment"
		resp, body = putJSONWithHeaders(t, projectURL(deps, project.ID), authHeaders(admin), UpdateRequest{RetirementRollbackPlan: &updatedRollback})
		assertStatus(t, resp, http.StatusOK, body)
		got := getProject(t, deps, authHeaders(admin), project.ID, http.StatusOK)
		if got.RetirementApprovedAt != nil || got.RetirementApprovedBy != nil {
			t.Fatalf("changed plan kept stale approval: %#v", got)
		}
		resp, body = postJSONWithHeaders(t, executeURL, authHeaders(admin), nil)
		assertStatus(t, resp, http.StatusConflict, body)
		if _, err := deps.pool.Exec(context.Background(), `UPDATE ai_projects SET status = 'retired' WHERE organization_id = $1 AND id = $2`, admin.OrgID, project.ID); err == nil {
			t.Fatal("database accepted retirement without approval and execution")
		}
		resp, body = postJSONWithHeaders(t, approveURL, authHeaders(admin), nil)
		assertStatus(t, resp, http.StatusOK, body)
		resp, body = postJSONWithHeaders(t, executeURL, authHeaders(other), nil)
		assertStatus(t, resp, http.StatusNotFound, body)
		resp, body = postJSONWithHeaders(t, executeURL, authHeaders(admin), nil)
		assertStatus(t, resp, http.StatusOK, body)
		var approvedEvents, invalidatedEvents, executedEvents int
		if err := deps.pool.QueryRow(context.Background(), `SELECT
			count(*) FILTER (WHERE action = 'retirement_approved'),
			count(*) FILTER (WHERE action = 'retirement_approval_invalidated'),
			count(*) FILTER (WHERE action = 'retirement_executed')
			FROM audit_logs WHERE organization_id = $1 AND entity_type = 'project' AND entity_id = $2`, admin.OrgID, project.ID).Scan(&approvedEvents, &invalidatedEvents, &executedEvents); err != nil {
			t.Fatalf("retirement event query: %v", err)
		}
		if approvedEvents != 3 || invalidatedEvents != 2 || executedEvents != 1 {
			t.Fatalf("retirement events approved/invalidation/execution = %d/%d/%d", approvedEvents, invalidatedEvents, executedEvents)
		}
	})

	t.Run("Governance/ActiveAndRetiredProjectsCannotBeHardDeleted", func(t *testing.T) {
		admin := registerAndLogin(t, deps)
		project := createProject(t, deps, authHeaders(admin), projectCreateRequest("retention gate", string(StatusInProduction), string(AITypeRAG), string(CriticalityHigh), admin.UserID))
		resp, body := deleteWithHeaders(t, projectURL(deps, project.ID), authHeaders(admin))
		assertStatus(t, resp, http.StatusConflict, body)
		communication, rollback, retention := "Notify users", "Restore service", "Retain records"
		resp, body = putJSONWithHeaders(t, projectURL(deps, project.ID), authHeaders(admin), UpdateRequest{
			RetirementCommunicationPlan: &communication, RetirementRollbackPlan: &rollback, RetirementRetentionPlan: &retention,
		})
		assertStatus(t, resp, http.StatusOK, body)
		resp, body = postJSONWithHeaders(t, projectURL(deps, project.ID)+"/retirement/approve", authHeaders(admin), nil)
		assertStatus(t, resp, http.StatusOK, body)
		resp, body = postJSONWithHeaders(t, projectURL(deps, project.ID)+"/retirement/execute", authHeaders(admin), nil)
		assertStatus(t, resp, http.StatusOK, body)
		resp, body = deleteWithHeaders(t, projectURL(deps, project.ID), authHeaders(admin))
		assertStatus(t, resp, http.StatusConflict, body)
		if got := getProject(t, deps, authHeaders(admin), project.ID, http.StatusOK); got.Status != string(StatusRetired) {
			t.Fatalf("retired project disappeared or changed after blocked delete: %#v", got)
		}
	})

	t.Run("Filters/StatusAndAIType", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		headers := authHeaders(identity)

		createProject(t, deps, headers, projectCreateRequest("draft rag high", string(StatusDraft), string(AITypeRAG), string(CriticalityHigh), identity.UserID))
		createProject(t, deps, headers, projectCreateRequest("approved rag low", string(StatusApproved), string(AITypeRAG), string(CriticalityLow), identity.UserID))
		createProject(t, deps, headers, projectCreateRequest("approved vision high", string(StatusApproved), string(AITypeComputerVision), string(CriticalityHigh), identity.UserID))

		items, _ := listProjects(t, deps, headers, "?status=approved&ai_type=rag")
		assertProjectNames(t, items, []string{"approved rag low"})

		items, _ = listProjects(t, deps, headers, "?status=approved&criticality=high")
		assertProjectNames(t, items, []string{"approved vision high"})

		items, _ = listProjects(t, deps, headers, "?ai_type=rag&criticality=high")
		assertProjectNames(t, items, []string{"draft rag high"})
	})

	t.Run("Filters/EnvironmentAndProviderAreTenantScoped", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		headers := authHeaders(identity)
		production := string(EnvironmentProduction)
		development := string(EnvironmentDevelopment)
		vendor := "Acme Cloud"
		otherVendor := "Other Vendor"
		matching := projectCreateRequest("matching supplier", string(StatusApproved), string(AITypeRAG), string(CriticalityHigh), identity.UserID)
		matching.Environment, matching.Provider = &production, &vendor
		createProject(t, deps, headers, matching)
		dev := projectCreateRequest("different environment", string(StatusApproved), string(AITypeRAG), string(CriticalityHigh), identity.UserID)
		dev.Environment, dev.Provider = &development, &vendor
		createProject(t, deps, headers, dev)
		unrelated := projectCreateRequest("different supplier", string(StatusApproved), string(AITypeRAG), string(CriticalityHigh), identity.UserID)
		unrelated.Environment, unrelated.Provider = &production, &otherVendor
		createProject(t, deps, headers, unrelated)
		other := registerAndLogin(t, deps)
		foreign := projectCreateRequest("foreign supplier", string(StatusApproved), string(AITypeRAG), string(CriticalityHigh), other.UserID)
		foreign.Environment, foreign.Provider = &production, &vendor
		createProject(t, deps, authHeaders(other), foreign)

		items, _ := listProjects(t, deps, headers, "?environment=production&provider=acme")
		assertProjectNames(t, items, []string{"matching supplier"})
		resp, body := getWithHeaders(t, deps.baseURL+"/api/v1/projects?environment=invalid", headers)
		assertStatus(t, resp, http.StatusUnprocessableEntity, body)
		assertValidationDetail(t, body, "environment")
		resp, body = getWithHeaders(t, deps.baseURL+"/api/v1/projects?provider=%20%20", headers)
		assertStatus(t, resp, http.StatusUnprocessableEntity, body)
		assertValidationDetail(t, body, "provider")
	})

	t.Run("Pagination/PageOne", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		headers := authHeaders(identity)
		createThreeProjects(t, deps, headers, identity.UserID)

		data, meta := listProjects(t, deps, headers, "?page=1&page_size=2")
		if len(data) != 2 {
			t.Fatalf("data length = %d, want 2", len(data))
		}
		assertMeta(t, meta, 1, 2, 3, 2)
	})

	t.Run("Pagination/PageBeyondTotal", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		headers := authHeaders(identity)
		createThreeProjects(t, deps, headers, identity.UserID)

		data, meta := listProjects(t, deps, headers, "?page=99&page_size=2")
		if len(data) != 0 {
			t.Fatalf("data length = %d, want 0: %#v", len(data), data)
		}
		assertMeta(t, meta, 99, 2, 3, 2)
	})

	t.Run("Pagination/Clamp", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		headers := authHeaders(identity)
		createThreeProjects(t, deps, headers, identity.UserID)

		_, meta := listProjects(t, deps, headers, "?page_size=200")
		if meta.PageSize != 100 {
			t.Fatalf("meta.page_size = %d, want 100", meta.PageSize)
		}
	})

	t.Run("Pagination/InvalidSort", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		headers := authHeaders(identity)

		resp, body := getWithHeaders(t, deps.baseURL+"/api/v1/projects?sort=garbage", headers)
		assertStatus(t, resp, http.StatusUnprocessableEntity, body)
		assertValidationDetail(t, body, "sort")
	})

	t.Run("Ownership/OwnerEditsOwn", func(t *testing.T) {
		admin := registerAndLogin(t, deps)
		project := createProject(t, deps, authHeaders(admin), projectCreateRequest("owner edits own", string(StatusDraft), string(AITypeRAG), string(CriticalityMedium), admin.UserID))
		setMemberRole(t, deps, admin.OrgID, admin.UserID, auth.RoleProjectOwner)

		name := "owner edited own"
		ownerID := admin.UserID.String()
		resp, body := putJSONWithHeaders(t, projectURL(deps, project.ID), authHeaders(admin), UpdateRequest{Name: &name, OwnerUserID: &ownerID})
		assertStatus(t, resp, http.StatusOK, body)
	})

	t.Run("Ownership/OwnerCannotEditOthers", func(t *testing.T) {
		admin := registerAndLogin(t, deps)
		owner := registerAndLogin(t, deps)
		other := registerAndLogin(t, deps)
		addUserToOrg(t, deps, owner, admin.OrgID, auth.RoleProjectOwner)
		addUserToOrg(t, deps, other, admin.OrgID, auth.RoleProjectOwner)

		project := createProject(t, deps, authHeaders(admin), projectCreateRequest("owner cannot edit others", string(StatusDraft), string(AITypeRAG), string(CriticalityMedium), owner.UserID))
		name := "forbidden edit"
		resp, body := putJSONWithHeaders(t, projectURL(deps, project.ID), headersFor(other, admin.OrgID), UpdateRequest{Name: &name})
		assertStatus(t, resp, http.StatusForbidden, body)
		assertError(t, body, "FORBIDDEN", "only owner / admin / manager can edit")
	})

	t.Run("Ownership/AdminEditsAny", func(t *testing.T) {
		admin := registerAndLogin(t, deps)
		owner := registerAndLogin(t, deps)
		addUserToOrg(t, deps, owner, admin.OrgID, auth.RoleProjectOwner)

		project := createProject(t, deps, authHeaders(admin), projectCreateRequest("admin edits any", string(StatusDraft), string(AITypeRAG), string(CriticalityMedium), owner.UserID))
		name := "admin edited any"
		resp, body := putJSONWithHeaders(t, projectURL(deps, project.ID), authHeaders(admin), UpdateRequest{Name: &name})
		assertStatus(t, resp, http.StatusOK, body)
	})

	t.Run("Ownership/ManagerEditsAny", func(t *testing.T) {
		admin := registerAndLogin(t, deps)
		manager := registerAndLogin(t, deps)
		owner := registerAndLogin(t, deps)
		addUserToOrg(t, deps, manager, admin.OrgID, auth.RoleAIGovernanceManager)
		addUserToOrg(t, deps, owner, admin.OrgID, auth.RoleProjectOwner)

		project := createProject(t, deps, authHeaders(admin), projectCreateRequest("manager edits any", string(StatusDraft), string(AITypeRAG), string(CriticalityMedium), owner.UserID))
		name := "manager edited any"
		resp, body := putJSONWithHeaders(t, projectURL(deps, project.ID), headersFor(manager, admin.OrgID), UpdateRequest{Name: &name})
		assertStatus(t, resp, http.StatusOK, body)
	})

	t.Run("Ownership/ReassignmentByOwnerForbidden", func(t *testing.T) {
		admin := registerAndLogin(t, deps)
		owner := registerAndLogin(t, deps)
		other := registerAndLogin(t, deps)
		addUserToOrg(t, deps, owner, admin.OrgID, auth.RoleProjectOwner)
		addUserToOrg(t, deps, other, admin.OrgID, auth.RoleProjectOwner)

		project := createProject(t, deps, authHeaders(admin), projectCreateRequest("owner reassignment forbidden", string(StatusDraft), string(AITypeRAG), string(CriticalityMedium), owner.UserID))
		otherID := other.UserID.String()
		resp, body := putJSONWithHeaders(t, projectURL(deps, project.ID), headersFor(owner, admin.OrgID), UpdateRequest{OwnerUserID: &otherID})
		assertStatus(t, resp, http.StatusForbidden, body)
		assertError(t, body, "FORBIDDEN", "only admin or ai_governance_manager can reassign ownership")
	})

	t.Run("Summary/ZerosBeforeOtherTables", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		headers := authHeaders(identity)
		project := createProject(t, deps, headers, projectCreateRequest("summary zeros", string(StatusDraft), string(AITypeRAG), string(CriticalityMedium), identity.UserID))

		resp, body := getWithHeaders(t, projectURL(deps, project.ID)+"/summary", headers)
		assertStatus(t, resp, http.StatusOK, body)
		var envelope responseEnvelope[SummaryResponse]
		decodeResponseJSON(t, body, &envelope)
		if envelope.Data.Project.ID != project.ID || envelope.Data.Project.Name != project.Name {
			t.Fatalf("summary project = %#v, want %s %q", envelope.Data.Project, project.ID, project.Name)
		}
		if envelope.Data.RisksCount != 0 || envelope.Data.OpenActions != 0 || envelope.Data.HasMapAssessment {
			t.Fatalf("summary counts = %#v, want zeros/false", envelope.Data)
		}
		if !reflect.DeepEqual(envelope.Data.RisksBySeverity, emptySeverityCounts()) {
			t.Fatalf("risks_by_severity = %#v, want zeros", envelope.Data.RisksBySeverity)
		}
	})

	t.Run("Summary/RisksBySeverityCritical", func(t *testing.T) {
		identity := registerAndLogin(t, deps)
		headers := authHeaders(identity)
		project := createProject(t, deps, headers, projectCreateRequest("summary critical risk", string(StatusDraft), string(AITypeRAG), string(CriticalityMedium), identity.UserID))
		createProjectRisk(t, deps, identity.OrgID, project.ID, "summary critical", 5, 5, 25)

		resp, body := getWithHeaders(t, projectURL(deps, project.ID)+"/summary", headers)
		assertStatus(t, resp, http.StatusOK, body)
		var envelope responseEnvelope[SummaryResponse]
		decodeResponseJSON(t, body, &envelope)
		if envelope.Data.RisksCount != 1 {
			t.Fatalf("risks_count = %d, want 1", envelope.Data.RisksCount)
		}
		if envelope.Data.RisksBySeverity["critical"] != 1 {
			t.Fatalf("risks_by_severity[critical] = %d, want 1: %#v", envelope.Data.RisksBySeverity["critical"], envelope.Data.RisksBySeverity)
		}
		if envelope.Data.RisksBySeverity["high"] != 0 || envelope.Data.RisksBySeverity["medium"] != 0 || envelope.Data.RisksBySeverity["low"] != 0 {
			t.Fatalf("risks_by_severity = %#v, want only critical=1", envelope.Data.RisksBySeverity)
		}
	})

	t.Run("CrossTenant/Get404", func(t *testing.T) {
		orgA := registerAndLogin(t, deps)
		orgB := registerSecondOrg(t, deps)

		project := createProject(t, deps, authHeaders(orgA), projectCreateRequest("tenant a project", string(StatusDraft), string(AITypeRAG), string(CriticalityMedium), orgA.UserID))
		resp, body := getWithHeaders(t, projectURL(deps, project.ID), authHeaders(orgB))
		assertStatus(t, resp, http.StatusNotFound, body)
		assertError(t, body, "NOT_FOUND", "project not found")
	})
}

func createThreeProjects(t *testing.T, deps *testDeps, headers map[string]string, ownerID uuid.UUID) {
	t.Helper()
	createProject(t, deps, headers, projectCreateRequest("page one", string(StatusDraft), string(AITypeRAG), string(CriticalityLow), ownerID))
	createProject(t, deps, headers, projectCreateRequest("page two", string(StatusApproved), string(AITypeComputerVision), string(CriticalityMedium), ownerID))
	createProject(t, deps, headers, projectCreateRequest("page three", string(StatusInProduction), string(AITypeClassicalML), string(CriticalityHigh), ownerID))
}

func createProject(t *testing.T, deps *testDeps, headers map[string]string, req CreateRequest) Response {
	t.Helper()

	resp, body := postJSONWithHeaders(t, deps.baseURL+"/api/v1/projects", headers, req)
	assertStatus(t, resp, http.StatusCreated, body)

	var envelope responseEnvelope[Response]
	decodeResponseJSON(t, body, &envelope)
	return envelope.Data
}

func createProjectRisk(t *testing.T, deps *testDeps, orgID, projectID uuid.UUID, title string, impact, probability, severity int) {
	t.Helper()

	const query = `
		INSERT INTO risks (
			organization_id, project_id, title, source, category, impact, probability, severity, status
		)
		VALUES ($1, $2, $3, 'manual', 'privacy', $4, $5, $6, 'new')`
	if _, err := deps.pool.Exec(context.Background(), query, orgID, projectID, title, impact, probability, severity); err != nil {
		t.Fatalf("create project risk: %v", err)
	}
}

func listProjects(t *testing.T, deps *testDeps, headers map[string]string, query string) ([]Response, paginationMeta) {
	t.Helper()

	resp, body := getWithHeaders(t, deps.baseURL+"/api/v1/projects"+query, headers)
	assertStatus(t, resp, http.StatusOK, body)

	var envelope responseEnvelope[[]Response]
	decodeResponseJSON(t, body, &envelope)
	var meta paginationMeta
	decodeMeta(t, envelope.Meta, &meta)
	return envelope.Data, meta
}

func getProject(t *testing.T, deps *testDeps, headers map[string]string, id uuid.UUID, wantStatus int) Response {
	t.Helper()

	resp, body := getWithHeaders(t, projectURL(deps, id), headers)
	assertStatus(t, resp, wantStatus, body)
	if wantStatus != http.StatusOK {
		return Response{}
	}

	var envelope responseEnvelope[Response]
	decodeResponseJSON(t, body, &envelope)
	return envelope.Data
}

func projectCreateRequest(name, status, aiType, criticality string, ownerID uuid.UUID) CreateRequest {
	ownerIDString := ownerID.String()
	environment := string(EnvironmentDevelopment)
	department := "Risk"
	return CreateRequest{
		Name:        name,
		OwnerUserID: &ownerIDString,
		Department:  &department,
		AIType:      aiType,
		Environment: &environment,
		Status:      status,
		Criticality: &criticality,
	}
}

func projectURL(deps *testDeps, id uuid.UUID) string {
	return deps.baseURL + "/api/v1/projects/" + id.String()
}

type paginationMeta struct {
	Page       int `json:"page"`
	PageSize   int `json:"page_size"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
}

func assertMeta(t *testing.T, got paginationMeta, page, pageSize, total, totalPages int) {
	t.Helper()
	want := paginationMeta{Page: page, PageSize: pageSize, Total: total, TotalPages: totalPages}
	if got != want {
		t.Fatalf("meta = %#v, want %#v", got, want)
	}
}

func assertProjectNames(t *testing.T, got []Response, want []string) {
	t.Helper()

	gotNames := make([]string, 0, len(got))
	for _, item := range got {
		gotNames = append(gotNames, item.Name)
	}
	if !reflect.DeepEqual(gotNames, want) {
		t.Fatalf("project names = %#v, want %#v", gotNames, want)
	}
}

func assertValidationDetail(t *testing.T, body []byte, field string) {
	t.Helper()

	var got errorResponse
	decodeResponseJSON(t, body, &got)
	if got.Error.Code != "VALIDATION_ERROR" {
		t.Fatalf("error code = %q, want VALIDATION_ERROR in %s", got.Error.Code, body)
	}
	payload, err := json.Marshal(got.Error.Details)
	if err != nil {
		t.Fatalf("marshal details %#v: %v", got.Error.Details, err)
	}
	var details map[string][]string
	decodeResponseJSON(t, payload, &details)
	if len(details[field]) == 0 {
		t.Fatalf("details[%q] is empty; details=%#v", field, details)
	}
}

func decodeMeta(t *testing.T, meta any, dest any) {
	t.Helper()

	payload, err := json.Marshal(meta)
	if err != nil {
		t.Fatalf("marshal meta %#v: %v", meta, err)
	}
	decodeResponseJSON(t, payload, dest)
}
