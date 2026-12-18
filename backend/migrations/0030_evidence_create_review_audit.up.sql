-- Upload and review decisions are durable modifications, not best-effort
-- telemetry. Keep only operational identifiers and status; never persist the
-- file path, URL, description, filename, or evidence body in audit_logs.
CREATE FUNCTION audit_evidence_create_review() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF TG_OP = 'INSERT' THEN
    INSERT INTO audit_logs (
      organization_id, user_id, action, entity_type, entity_id,
      new_value, metadata
    ) VALUES (
      NEW.organization_id, NEW.uploaded_by, 'uploaded', 'evidence', NEW.id,
      jsonb_build_object('review_status', NEW.review_status),
      jsonb_build_object(
        'related_entity_type', NEW.related_entity_type,
        'related_entity_id', NEW.related_entity_id,
        'had_file', NEW.file_path IS NOT NULL,
        'source', 'evidence_change_trigger'
      )
    );
  ELSE
    INSERT INTO audit_logs (
      organization_id, user_id, action, entity_type, entity_id,
      old_value, new_value, metadata
    ) VALUES (
      NEW.organization_id,
      CASE WHEN NEW.review_status IN ('approved', 'rejected') THEN NEW.reviewed_by ELSE NULL END,
      'review_status_changed', 'evidence', NEW.id,
      jsonb_build_object('review_status', OLD.review_status),
      jsonb_build_object('review_status', NEW.review_status),
      jsonb_build_object(
        'related_entity_type', NEW.related_entity_type,
        'related_entity_id', NEW.related_entity_id,
        'source', 'evidence_change_trigger'
      )
    );
  END IF;
  RETURN NEW;
END;
$$;

CREATE TRIGGER trg_evidence_create_audit
AFTER INSERT ON evidences
FOR EACH ROW EXECUTE FUNCTION audit_evidence_create_review();

CREATE TRIGGER trg_evidence_review_audit
AFTER UPDATE OF review_status ON evidences
FOR EACH ROW
WHEN (OLD.review_status IS DISTINCT FROM NEW.review_status)
EXECUTE FUNCTION audit_evidence_create_review();
