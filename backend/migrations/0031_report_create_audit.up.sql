-- Persist a minimal report-creation audit event in the same transaction as
-- the report. Never copy report name, filters, parameters or content into
-- audit_logs; these may contain sensitive organizational data.
CREATE FUNCTION audit_report_creation() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  INSERT INTO audit_logs (
    organization_id, user_id, action, entity_type, entity_id,
    new_value, metadata
  ) VALUES (
    NEW.organization_id, NEW.generated_by, 'created', 'report', NEW.id,
    jsonb_build_object('type', NEW.type),
    jsonb_build_object('source', 'report_create_trigger')
  );
  RETURN NEW;
END;
$$;

CREATE TRIGGER trg_report_create_audit
AFTER INSERT ON reports
FOR EACH ROW EXECUTE FUNCTION audit_report_creation();
