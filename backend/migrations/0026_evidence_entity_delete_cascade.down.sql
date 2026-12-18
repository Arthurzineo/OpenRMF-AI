DROP TRIGGER IF EXISTS trg_profile_item_evidence_delete ON profile_items;
DROP TRIGGER IF EXISTS trg_governance_item_evidence_delete ON governance_items;
DROP TRIGGER IF EXISTS trg_management_action_evidence_delete ON management_actions;
DROP TRIGGER IF EXISTS trg_risk_measurement_evidence_delete ON risk_measurements;
DROP TRIGGER IF EXISTS trg_risk_evidence_delete ON risks;
DROP TRIGGER IF EXISTS trg_map_assessment_evidence_delete ON map_assessments;
DROP TRIGGER IF EXISTS trg_project_evidence_delete ON ai_projects;
DROP FUNCTION IF EXISTS delete_evidence_for_removed_entity();
