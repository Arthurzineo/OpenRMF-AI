-- First, demote any 'replaced' rows so the tighter CHECK can be re-added
UPDATE map_assessments SET status='draft' WHERE status='replaced';
ALTER TABLE map_assessments DROP CONSTRAINT map_assessments_status_check;
ALTER TABLE map_assessments ADD CONSTRAINT map_assessments_status_check CHECK (status IN ('draft','in_progress','completed','under_review','approved'));
