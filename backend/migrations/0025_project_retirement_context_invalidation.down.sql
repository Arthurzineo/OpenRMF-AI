CREATE OR REPLACE FUNCTION invalidate_project_retirement_approval() RETURNS trigger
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

DROP TRIGGER trg_invalidate_project_retirement_approval ON ai_projects;
CREATE TRIGGER trg_invalidate_project_retirement_approval
BEFORE UPDATE OF status, retirement_communication_plan, retirement_rollback_plan, retirement_retention_plan ON ai_projects
FOR EACH ROW EXECUTE FUNCTION invalidate_project_retirement_approval();

DROP TRIGGER trg_audit_project_retirement_decision ON ai_projects;
CREATE TRIGGER trg_audit_project_retirement_decision
AFTER UPDATE OF retirement_approved_at, retirement_executed_at, retirement_communication_plan, retirement_rollback_plan, retirement_retention_plan ON ai_projects
FOR EACH ROW EXECUTE FUNCTION audit_project_retirement_decision();
