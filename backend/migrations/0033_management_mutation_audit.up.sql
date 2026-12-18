-- A management status decision is integrity-critical. Keep the event in the
-- same transaction as the mutation and never copy free-text action content.
CREATE FUNCTION audit_management_status_change() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  actor_id UUID;
BEGIN
  actor_id := NULLIF(current_setting('openrmf.actor_user_id', true), '')::UUID;
  INSERT INTO audit_logs (
    organization_id, user_id, action, entity_type, entity_id,
    old_value, new_value, metadata
  ) VALUES (
    NEW.organization_id, actor_id, 'status_changed', 'management_action', NEW.id,
    jsonb_build_object('status', OLD.status),
    jsonb_build_object('status', NEW.status),
    jsonb_build_object('source', 'management_status_trigger', 'changed_fields', array_remove(ARRAY[
      'status',
      CASE WHEN OLD.risk_id IS DISTINCT FROM NEW.risk_id THEN 'risk_id' END,
      CASE WHEN OLD.profile_item_id IS DISTINCT FROM NEW.profile_item_id THEN 'profile_item_id' END,
      CASE WHEN OLD.title IS DISTINCT FROM NEW.title THEN 'title' END,
      CASE WHEN OLD.description IS DISTINCT FROM NEW.description THEN 'description' END,
      CASE WHEN OLD.treatment_decision IS DISTINCT FROM NEW.treatment_decision THEN 'treatment_decision' END,
      CASE WHEN OLD.owner_user_id IS DISTINCT FROM NEW.owner_user_id THEN 'owner_user_id' END,
      CASE WHEN OLD.due_date IS DISTINCT FROM NEW.due_date THEN 'due_date' END,
      CASE WHEN OLD.priority IS DISTINCT FROM NEW.priority THEN 'priority' END,
      CASE WHEN OLD.expected_evidence IS DISTINCT FROM NEW.expected_evidence THEN 'expected_evidence' END,
      CASE WHEN OLD.residual_risk_notes IS DISTINCT FROM NEW.residual_risk_notes THEN 'residual_risk_notes' END
    ]::TEXT[], NULL))
  );
  RETURN NEW;
END;
$$;

CREATE TRIGGER trg_management_status_audit
AFTER UPDATE OF status ON management_actions
FOR EACH ROW
WHEN (OLD.status IS DISTINCT FROM NEW.status)
EXECUTE FUNCTION audit_management_status_change();

-- The remaining action mutations must also fail atomically if audit storage
-- is unavailable. Only status and field names are retained, never free text.
CREATE FUNCTION audit_management_mutation() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  actor_id UUID;
  changed_fields TEXT[];
BEGIN
  IF TG_OP = 'DELETE' AND NOT EXISTS (SELECT 1 FROM organizations WHERE id = OLD.organization_id) THEN
    -- A parent organization hard-delete needs a platform tombstone. An
    -- org-scoped audit row would violate the audit_logs organization FK.
    RETURN OLD;
  END IF;
  actor_id := NULLIF(current_setting('openrmf.actor_user_id', true), '')::UUID;
  IF TG_OP = 'INSERT' THEN
    INSERT INTO audit_logs (organization_id,user_id,action,entity_type,entity_id,new_value,metadata)
    VALUES (NEW.organization_id,actor_id,'created','management_action',NEW.id,
      jsonb_build_object('status',NEW.status),jsonb_build_object('source','management_change_trigger'));
    RETURN NEW;
  ELSIF TG_OP = 'DELETE' THEN
    INSERT INTO audit_logs (organization_id,user_id,action,entity_type,entity_id,old_value,metadata)
    VALUES (OLD.organization_id,actor_id,'deleted','management_action',OLD.id,
      jsonb_build_object('status',OLD.status),jsonb_build_object('source','management_change_trigger'));
    RETURN OLD;
  END IF;

  -- The status trigger records status transitions; do not duplicate them.
  IF OLD.status IS DISTINCT FROM NEW.status THEN
    RETURN NEW;
  END IF;
  changed_fields := array_remove(ARRAY[
    CASE WHEN OLD.risk_id IS DISTINCT FROM NEW.risk_id THEN 'risk_id' END,
    CASE WHEN OLD.profile_item_id IS DISTINCT FROM NEW.profile_item_id THEN 'profile_item_id' END,
    CASE WHEN OLD.title IS DISTINCT FROM NEW.title THEN 'title' END,
    CASE WHEN OLD.description IS DISTINCT FROM NEW.description THEN 'description' END,
    CASE WHEN OLD.treatment_decision IS DISTINCT FROM NEW.treatment_decision THEN 'treatment_decision' END,
    CASE WHEN OLD.owner_user_id IS DISTINCT FROM NEW.owner_user_id THEN 'owner_user_id' END,
    CASE WHEN OLD.due_date IS DISTINCT FROM NEW.due_date THEN 'due_date' END,
    CASE WHEN OLD.priority IS DISTINCT FROM NEW.priority THEN 'priority' END,
    CASE WHEN OLD.expected_evidence IS DISTINCT FROM NEW.expected_evidence THEN 'expected_evidence' END,
    CASE WHEN OLD.residual_risk_notes IS DISTINCT FROM NEW.residual_risk_notes THEN 'residual_risk_notes' END
  ]::TEXT[], NULL);
  IF cardinality(changed_fields) = 0 THEN
    RETURN NEW;
  END IF;
  INSERT INTO audit_logs (organization_id,user_id,action,entity_type,entity_id,metadata)
  VALUES (NEW.organization_id,actor_id,'updated','management_action',NEW.id,
    jsonb_build_object('source','management_change_trigger','changed_fields',changed_fields));
  RETURN NEW;
END;
$$;

CREATE TRIGGER trg_management_create_audit
AFTER INSERT ON management_actions
FOR EACH ROW EXECUTE FUNCTION audit_management_mutation();

CREATE TRIGGER trg_management_update_audit
AFTER UPDATE ON management_actions
FOR EACH ROW EXECUTE FUNCTION audit_management_mutation();

CREATE TRIGGER trg_management_delete_audit
AFTER DELETE ON management_actions
FOR EACH ROW EXECUTE FUNCTION audit_management_mutation();
