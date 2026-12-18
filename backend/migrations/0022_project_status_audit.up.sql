-- Status transitions are integrity-critical: insert the audit row inside the
-- same transaction as the project change. Keep payload minimal and never copy
-- free-text project fields (which may contain sensitive information).
CREATE FUNCTION audit_ai_project_status_change() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  actor_id UUID;
BEGIN
  actor_id := NULLIF(current_setting('openrmf.actor_user_id', true), '')::UUID;
  INSERT INTO audit_logs (
    organization_id, user_id, action, entity_type, entity_id,
    old_value, new_value, metadata
  ) VALUES (
    NEW.organization_id, actor_id, 'status_changed', 'project', NEW.id,
    jsonb_build_object('status', OLD.status),
    jsonb_build_object('status', NEW.status),
    jsonb_build_object('source', 'project_status_trigger')
  );
  RETURN NEW;
END;
$$;

CREATE TRIGGER trg_ai_project_status_audit
AFTER UPDATE OF status ON ai_projects
FOR EACH ROW
WHEN (OLD.status IS DISTINCT FROM NEW.status)
EXECUTE FUNCTION audit_ai_project_status_change();
