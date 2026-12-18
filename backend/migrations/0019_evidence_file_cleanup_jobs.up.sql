-- The database owns the durable record of a file that must be removed. The
-- trigger runs in the same transaction as every evidence DELETE, including
-- deletes caused by organization cascades and linked-entity workflows.
CREATE TABLE evidence_file_cleanup_jobs (
  id                BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
  evidence_id       UUID NOT NULL,
  organization_id   UUID NOT NULL,
  file_path         TEXT NOT NULL,
  enqueued_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  processed_at      TIMESTAMPTZ,
  attempt_count     INT NOT NULL DEFAULT 0 CHECK (attempt_count >= 0),
  next_attempt_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
  last_failure_code TEXT CHECK (last_failure_code IN ('invalid_path', 'filesystem_error'))
);

CREATE INDEX idx_evidence_file_cleanup_pending
  ON evidence_file_cleanup_jobs (next_attempt_at, enqueued_at)
  WHERE processed_at IS NULL;

CREATE FUNCTION enqueue_evidence_file_cleanup() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  IF OLD.file_path IS NOT NULL THEN
    INSERT INTO evidence_file_cleanup_jobs (evidence_id, organization_id, file_path)
    VALUES (OLD.id, OLD.organization_id, OLD.file_path);
  END IF;
  RETURN OLD;
END;
$$;

CREATE TRIGGER trg_evidence_file_cleanup
AFTER DELETE ON evidences
FOR EACH ROW EXECUTE FUNCTION enqueue_evidence_file_cleanup();
