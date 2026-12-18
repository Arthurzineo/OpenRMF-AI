-- Polymorphic evidence references cannot use a conventional foreign key.
-- Remove only evidence for an entity that is actually deleted, including
-- descendants removed by a database cascade. The existing evidence DELETE
-- trigger queues file cleanup in this same transaction.
CREATE FUNCTION delete_evidence_for_removed_entity() RETURNS trigger
LANGUAGE plpgsql AS $$
BEGIN
  DELETE FROM evidences
  WHERE organization_id = OLD.organization_id
    AND related_entity_type = TG_ARGV[0]
    AND related_entity_id = OLD.id;
  RETURN OLD;
END;
$$;

CREATE TRIGGER trg_project_evidence_delete
BEFORE DELETE ON ai_projects
FOR EACH ROW EXECUTE FUNCTION delete_evidence_for_removed_entity('project');

CREATE TRIGGER trg_map_assessment_evidence_delete
BEFORE DELETE ON map_assessments
FOR EACH ROW EXECUTE FUNCTION delete_evidence_for_removed_entity('map_assessment');

CREATE TRIGGER trg_risk_evidence_delete
BEFORE DELETE ON risks
FOR EACH ROW EXECUTE FUNCTION delete_evidence_for_removed_entity('risk');

CREATE TRIGGER trg_risk_measurement_evidence_delete
BEFORE DELETE ON risk_measurements
FOR EACH ROW EXECUTE FUNCTION delete_evidence_for_removed_entity('risk_measurement');

CREATE TRIGGER trg_management_action_evidence_delete
BEFORE DELETE ON management_actions
FOR EACH ROW EXECUTE FUNCTION delete_evidence_for_removed_entity('management_action');

CREATE TRIGGER trg_governance_item_evidence_delete
BEFORE DELETE ON governance_items
FOR EACH ROW EXECUTE FUNCTION delete_evidence_for_removed_entity('governance_item');

CREATE TRIGGER trg_profile_item_evidence_delete
BEFORE DELETE ON profile_items
FOR EACH ROW EXECUTE FUNCTION delete_evidence_for_removed_entity('profile_item');
