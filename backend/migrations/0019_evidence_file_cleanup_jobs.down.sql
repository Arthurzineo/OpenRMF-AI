-- Drain/backup pending cleanup jobs before applying this down migration.
DROP TRIGGER IF EXISTS trg_evidence_file_cleanup ON evidences;
DROP FUNCTION IF EXISTS enqueue_evidence_file_cleanup();
DROP TABLE IF EXISTS evidence_file_cleanup_jobs;
