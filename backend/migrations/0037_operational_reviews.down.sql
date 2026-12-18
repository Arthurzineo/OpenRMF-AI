DROP TRIGGER guard_evidence_approval ON evidences;
DROP TRIGGER guard_project_release ON ai_projects;
DROP FUNCTION guard_operational_transition();
DROP TRIGGER immutable_project_review ON project_reviews;
DROP FUNCTION protect_review_record();
DROP TABLE project_reviews;
DROP TRIGGER activate_release_controls ON governance_items;
DROP FUNCTION enable_release_controls();
DROP TABLE release_controls;
