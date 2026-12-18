-- Approval applies to the entire decision context, not merely the three plan
-- paragraphs. Any meaningful project change requires a fresh approval.
CREATE OR REPLACE FUNCTION invalidate_project_retirement_approval() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF OLD.retirement_communication_plan IS DISTINCT FROM NEW.retirement_communication_plan OR
     OLD.retirement_rollback_plan IS DISTINCT FROM NEW.retirement_rollback_plan OR
     OLD.retirement_retention_plan IS DISTINCT FROM NEW.retirement_retention_plan THEN
    IF OLD.status = 'retired' THEN
      RAISE EXCEPTION 'executed retirement plan is immutable';
    END IF;
  END IF;

  IF OLD.status = 'retired' AND NEW.status <> 'retired' THEN
    NEW.retirement_approved_by := NULL;
    NEW.retirement_approved_at := NULL;
    NEW.retirement_executed_by := NULL;
    NEW.retirement_executed_at := NULL;
  ELSIF NEW.status <> 'retired' AND (
    OLD.status IS DISTINCT FROM NEW.status OR
    OLD.name IS DISTINCT FROM NEW.name OR
    OLD.description IS DISTINCT FROM NEW.description OR
    OLD.owner_user_id IS DISTINCT FROM NEW.owner_user_id OR
    OLD.department IS DISTINCT FROM NEW.department OR
    OLD.ai_type IS DISTINCT FROM NEW.ai_type OR
    OLD.model_name IS DISTINCT FROM NEW.model_name OR
    OLD.provider IS DISTINCT FROM NEW.provider OR
    OLD.purpose IS DISTINCT FROM NEW.purpose OR
    OLD.input_data IS DISTINCT FROM NEW.input_data OR
    OLD.output_data IS DISTINCT FROM NEW.output_data OR
    OLD.affected_users IS DISTINCT FROM NEW.affected_users OR
    OLD.environment IS DISTINCT FROM NEW.environment OR
    OLD.criticality IS DISTINCT FROM NEW.criticality OR
    OLD.retirement_communication_plan IS DISTINCT FROM NEW.retirement_communication_plan OR
    OLD.retirement_rollback_plan IS DISTINCT FROM NEW.retirement_rollback_plan OR
    OLD.retirement_retention_plan IS DISTINCT FROM NEW.retirement_retention_plan
  ) THEN
    NEW.retirement_approved_by := NULL;
    NEW.retirement_approved_at := NULL;
  END IF;
  RETURN NEW;
END;
$$;

DROP TRIGGER trg_invalidate_project_retirement_approval ON ai_projects;
CREATE TRIGGER trg_invalidate_project_retirement_approval
BEFORE UPDATE ON ai_projects FOR EACH ROW
EXECUTE FUNCTION invalidate_project_retirement_approval();

DROP TRIGGER trg_audit_project_retirement_decision ON ai_projects;
CREATE TRIGGER trg_audit_project_retirement_decision
AFTER UPDATE ON ai_projects FOR EACH ROW
EXECUTE FUNCTION audit_project_retirement_decision();
