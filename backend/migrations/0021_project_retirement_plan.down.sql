ALTER TABLE ai_projects DROP CONSTRAINT IF EXISTS ai_projects_retirement_plan_required;
ALTER TABLE ai_projects
    DROP COLUMN IF EXISTS retirement_communication_plan,
    DROP COLUMN IF EXISTS retirement_rollback_plan,
    DROP COLUMN IF EXISTS retirement_retention_plan;
