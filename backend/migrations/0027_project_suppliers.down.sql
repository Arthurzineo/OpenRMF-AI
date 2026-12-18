DROP TABLE IF EXISTS project_suppliers;
DROP FUNCTION IF EXISTS guard_project_supplier_lifecycle();
DROP FUNCTION IF EXISTS invalidate_retirement_on_supplier_change();
ALTER TABLE ai_projects DROP CONSTRAINT IF EXISTS ai_projects_org_id_unique;
