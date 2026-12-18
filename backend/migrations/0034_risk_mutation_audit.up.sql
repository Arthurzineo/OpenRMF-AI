-- Risk mutations are integrity-critical and must never depend on a best-effort
-- application recorder. Retain status and changed field names, not private text.
CREATE FUNCTION audit_risk_mutation() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE
  actor_id UUID;
  changed_fields TEXT[];
  audit_action TEXT;
BEGIN
  IF TG_OP = 'DELETE' AND NOT EXISTS (SELECT 1 FROM organizations WHERE id = OLD.organization_id) THEN
    -- Organization hard-delete requires a separate platform tombstone because
    -- audit_logs has an organization FK. Do not write an impossible child row.
    RETURN OLD;
  END IF;
  actor_id := NULLIF(current_setting('openrmf.actor_user_id', true), '')::UUID;
  IF TG_OP = 'INSERT' THEN
    INSERT INTO audit_logs (organization_id,user_id,action,entity_type,entity_id,new_value,metadata)
    VALUES (NEW.organization_id,actor_id,'created','risk',NEW.id,
      jsonb_build_object('status',NEW.status),jsonb_build_object('source','risk_mutation_trigger'));
    RETURN NEW;
  ELSIF TG_OP = 'DELETE' THEN
    INSERT INTO audit_logs (organization_id,user_id,action,entity_type,entity_id,old_value,metadata)
    VALUES (OLD.organization_id,actor_id,'deleted','risk',OLD.id,
      jsonb_build_object('status',OLD.status),jsonb_build_object('source','risk_mutation_trigger'));
    RETURN OLD;
  END IF;

  changed_fields := array_remove(ARRAY[
    CASE WHEN OLD.project_id IS DISTINCT FROM NEW.project_id THEN 'project_id' END,
    CASE WHEN OLD.map_assessment_id IS DISTINCT FROM NEW.map_assessment_id THEN 'map_assessment_id' END,
    CASE WHEN OLD.title IS DISTINCT FROM NEW.title THEN 'title' END,
    CASE WHEN OLD.description IS DISTINCT FROM NEW.description THEN 'description' END,
    CASE WHEN OLD.source IS DISTINCT FROM NEW.source THEN 'source' END,
    CASE WHEN OLD.category IS DISTINCT FROM NEW.category THEN 'category' END,
    CASE WHEN OLD.cause IS DISTINCT FROM NEW.cause THEN 'cause' END,
    CASE WHEN OLD.consequence IS DISTINCT FROM NEW.consequence THEN 'consequence' END,
    CASE WHEN OLD.impact IS DISTINCT FROM NEW.impact THEN 'impact' END,
    CASE WHEN OLD.probability IS DISTINCT FROM NEW.probability THEN 'probability' END,
    CASE WHEN OLD.severity IS DISTINCT FROM NEW.severity THEN 'severity' END,
    CASE WHEN OLD.owner_user_id IS DISTINCT FROM NEW.owner_user_id THEN 'owner_user_id' END,
    CASE WHEN OLD.status IS DISTINCT FROM NEW.status THEN 'status' END,
    CASE WHEN OLD.treatment_decision IS DISTINCT FROM NEW.treatment_decision THEN 'treatment_decision' END
  ]::TEXT[], NULL);
  IF cardinality(changed_fields) = 0 THEN RETURN NEW; END IF;

  audit_action := CASE
    WHEN OLD.status IS DISTINCT FROM NEW.status AND NEW.status = 'closed' THEN 'closed'
    WHEN OLD.status IS DISTINCT FROM NEW.status THEN 'status_changed'
    WHEN OLD.impact IS DISTINCT FROM NEW.impact OR OLD.probability IS DISTINCT FROM NEW.probability THEN 'impact_probability_changed'
    ELSE 'updated' END;
  INSERT INTO audit_logs (organization_id,user_id,action,entity_type,entity_id,old_value,new_value,metadata)
  VALUES (NEW.organization_id,actor_id,audit_action,'risk',NEW.id,
    CASE WHEN OLD.status IS DISTINCT FROM NEW.status THEN jsonb_build_object('status',OLD.status) END,
    CASE WHEN OLD.status IS DISTINCT FROM NEW.status THEN jsonb_build_object('status',NEW.status) END,
    jsonb_build_object('source','risk_mutation_trigger','changed_fields',changed_fields));
  RETURN NEW;
END;
$$;

CREATE TRIGGER trg_risk_mutation_audit
AFTER INSERT OR UPDATE OR DELETE ON risks
FOR EACH ROW EXECUTE FUNCTION audit_risk_mutation();
