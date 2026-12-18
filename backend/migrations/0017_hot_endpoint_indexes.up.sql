CREATE INDEX IF NOT EXISTS idx_ai_projects_org_status_created
  ON ai_projects (organization_id, status, created_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_risks_org_critical_created
  ON risks (organization_id, created_at DESC, id DESC)
  WHERE severity BETWEEN 17 AND 25;

CREATE INDEX IF NOT EXISTS idx_management_actions_org_created
  ON management_actions (organization_id, created_at DESC, id DESC);

CREATE INDEX IF NOT EXISTS idx_management_actions_org_open_due
  ON management_actions (organization_id, due_date)
  WHERE status <> 'closed';

CREATE INDEX IF NOT EXISTS idx_profile_items_org_summary
  ON profile_items (organization_id, function)
  INCLUDE (current_level, target_level)
  WHERE status IS DISTINCT FROM 'not_applicable';

CREATE INDEX IF NOT EXISTS idx_evidences_org_review_status
  ON evidences (organization_id, review_status);
