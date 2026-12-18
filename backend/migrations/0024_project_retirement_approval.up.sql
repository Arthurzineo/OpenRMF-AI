ALTER TABLE ai_projects
  ADD COLUMN retirement_approved_by UUID,
  ADD COLUMN retirement_approved_at TIMESTAMPTZ,
  ADD COLUMN retirement_executed_by UUID,
  ADD COLUMN retirement_executed_at TIMESTAMPTZ;

-- Existing retired rows remain queryable; a separate reconciliation must
-- decide how to attest or quarantine them before VALIDATE CONSTRAINT.
ALTER TABLE ai_projects ADD CONSTRAINT ai_projects_retirement_approval_required
  CHECK (
    (retirement_approved_by IS NULL) = (retirement_approved_at IS NULL) AND
    (retirement_executed_by IS NULL) = (retirement_executed_at IS NULL) AND
    (retirement_executed_at IS NULL OR retirement_approved_at IS NOT NULL) AND
    (status <> 'retired' OR (
      retirement_approved_at IS NOT NULL AND retirement_executed_at IS NOT NULL
    ))
  ) NOT VALID;

CREATE FUNCTION invalidate_project_retirement_approval() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF OLD.status = 'retired' AND NEW.status <> 'retired' THEN
    NEW.retirement_approved_by := NULL;
    NEW.retirement_approved_at := NULL;
    NEW.retirement_executed_by := NULL;
    NEW.retirement_executed_at := NULL;
  END IF;
  IF OLD.retirement_communication_plan IS DISTINCT FROM NEW.retirement_communication_plan OR
     OLD.retirement_rollback_plan IS DISTINCT FROM NEW.retirement_rollback_plan OR
     OLD.retirement_retention_plan IS DISTINCT FROM NEW.retirement_retention_plan THEN
    IF OLD.status = 'retired' THEN
      RAISE EXCEPTION 'executed retirement plan is immutable';
    END IF;
    NEW.retirement_approved_by := NULL;
    NEW.retirement_approved_at := NULL;
  END IF;
  RETURN NEW;
END;
$$;

CREATE TRIGGER trg_invalidate_project_retirement_approval
BEFORE UPDATE OF status, retirement_communication_plan, retirement_rollback_plan, retirement_retention_plan ON ai_projects
FOR EACH ROW EXECUTE FUNCTION invalidate_project_retirement_approval();

CREATE FUNCTION audit_project_retirement_decision() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF OLD.retirement_approved_at IS DISTINCT FROM NEW.retirement_approved_at THEN
    INSERT INTO audit_logs (organization_id, user_id, action, entity_type, entity_id, old_value, new_value, metadata)
    VALUES (NEW.organization_id, COALESCE(NEW.retirement_approved_by, OLD.retirement_approved_by),
      CASE WHEN NEW.retirement_approved_at IS NULL THEN 'retirement_approval_invalidated' ELSE 'retirement_approved' END,
      'project', NEW.id, NULL, NULL, jsonb_build_object('source', 'project_retirement_trigger'));
  END IF;
  IF OLD.retirement_executed_at IS DISTINCT FROM NEW.retirement_executed_at AND NEW.retirement_executed_at IS NOT NULL THEN
    INSERT INTO audit_logs (organization_id, user_id, action, entity_type, entity_id, old_value, new_value, metadata)
    VALUES (NEW.organization_id, NEW.retirement_executed_by, 'retirement_executed', 'project', NEW.id,
      NULL, NULL, jsonb_build_object('source', 'project_retirement_trigger'));
  END IF;
  RETURN NEW;
END;
$$;

CREATE TRIGGER trg_audit_project_retirement_decision
AFTER UPDATE OF retirement_approved_at, retirement_executed_at, retirement_communication_plan, retirement_rollback_plan, retirement_retention_plan ON ai_projects
FOR EACH ROW EXECUTE FUNCTION audit_project_retirement_decision();
