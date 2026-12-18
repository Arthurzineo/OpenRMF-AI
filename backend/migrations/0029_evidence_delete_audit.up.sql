-- Deletion is integrity-critical: log it in the same transaction as the row
-- removal, including cascades and direct SQL deletes. Never copy URLs, paths,
-- filenames, descriptions, or other evidence contents into the audit trail.
CREATE FUNCTION audit_evidence_delete() RETURNS trigger
LANGUAGE plpgsql AS $$
DECLARE
  actor_id UUID;
BEGIN
  -- Organization deletion cascades remove audit_logs too; the parent row is
  -- already gone, so writing a child audit row would violate its FK and block
  -- the existing hard-delete/cleanup contract. That exceptional operation
  -- needs an external/platform tombstone, not an org-scoped audit row.
  IF NOT EXISTS (SELECT 1 FROM organizations WHERE id = OLD.organization_id) THEN
    RETURN OLD;
  END IF;
  actor_id := NULLIF(current_setting('openrmf.actor_user_id', true), '')::UUID;
  INSERT INTO audit_logs (
    organization_id, user_id, action, entity_type, entity_id,
    old_value, metadata
  ) VALUES (
    OLD.organization_id, actor_id, 'deleted', 'evidence', OLD.id,
    jsonb_build_object('review_status', OLD.review_status),
    jsonb_build_object(
      'related_entity_type', OLD.related_entity_type,
      'related_entity_id', OLD.related_entity_id,
      'had_file', OLD.file_path IS NOT NULL,
      'source', 'evidence_delete_trigger'
    )
  );
  RETURN OLD;
END;
$$;

CREATE TRIGGER trg_evidence_delete_audit
AFTER DELETE ON evidences
FOR EACH ROW EXECUTE FUNCTION audit_evidence_delete();
