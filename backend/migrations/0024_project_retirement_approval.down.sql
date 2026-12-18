DROP TRIGGER IF EXISTS trg_audit_project_retirement_decision ON ai_projects;
DROP FUNCTION IF EXISTS audit_project_retirement_decision();
DROP TRIGGER IF EXISTS trg_invalidate_project_retirement_approval ON ai_projects;
DROP FUNCTION IF EXISTS invalidate_project_retirement_approval();
ALTER TABLE ai_projects DROP CONSTRAINT IF EXISTS ai_projects_retirement_approval_required;
ALTER TABLE ai_projects
  DROP COLUMN IF EXISTS retirement_approved_by,
  DROP COLUMN IF EXISTS retirement_approved_at,
  DROP COLUMN IF EXISTS retirement_executed_by,
  DROP COLUMN IF EXISTS retirement_executed_at;
