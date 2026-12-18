DROP TRIGGER IF EXISTS trg_management_delete_audit ON management_actions;
DROP TRIGGER IF EXISTS trg_management_update_audit ON management_actions;
DROP TRIGGER IF EXISTS trg_management_create_audit ON management_actions;
DROP FUNCTION IF EXISTS audit_management_mutation();
DROP TRIGGER IF EXISTS trg_management_status_audit ON management_actions;
DROP FUNCTION IF EXISTS audit_management_status_change();
