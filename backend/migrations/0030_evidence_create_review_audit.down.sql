DROP TRIGGER IF EXISTS trg_evidence_review_audit ON evidences;
DROP TRIGGER IF EXISTS trg_evidence_create_audit ON evidences;
DROP FUNCTION IF EXISTS audit_evidence_create_review();
