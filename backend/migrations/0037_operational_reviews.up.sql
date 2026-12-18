-- First activation is sticky: deleting or editing a policy cannot bypass review.
CREATE TABLE release_controls (
 organization_id uuid PRIMARY KEY REFERENCES organizations(id) ON DELETE CASCADE,
 enabled_at timestamptz NOT NULL DEFAULT now()
);
INSERT INTO release_controls(organization_id)
 SELECT DISTINCT organization_id FROM governance_items
 WHERE type='risk_appetite' AND status='active' AND severity_limit>0;

CREATE FUNCTION enable_release_controls() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NEW.type='risk_appetite' AND NEW.status='active' AND NEW.severity_limit>0 THEN
  INSERT INTO release_controls(organization_id) VALUES(NEW.organization_id) ON CONFLICT DO NOTHING;
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER activate_release_controls AFTER INSERT OR UPDATE ON governance_items
 FOR EACH ROW EXECUTE FUNCTION enable_release_controls();

CREATE TABLE project_reviews (
 id uuid PRIMARY KEY DEFAULT gen_random_uuid(),
 seq bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
 organization_id uuid NOT NULL,
 project_id uuid NOT NULL,
 actor_id uuid NOT NULL REFERENCES users(id),
 kind text NOT NULL CHECK(kind IN ('test','submit','approve','reject','incident','investigate','resolve','suspend','monitor')),
 details jsonb NOT NULL,
 snapshot text NOT NULL,
 due_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 FOREIGN KEY(organization_id,project_id) REFERENCES ai_projects(organization_id,id) ON DELETE RESTRICT
);
CREATE INDEX project_review_history ON project_reviews(organization_id,project_id,seq DESC);
CREATE INDEX project_review_due ON project_reviews(organization_id,due_at) WHERE due_at IS NOT NULL;
CREATE FUNCTION protect_review_record() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 RAISE EXCEPTION 'operational review records are append only';
END $$;
CREATE TRIGGER immutable_project_review BEFORE UPDATE OR DELETE ON project_reviews
 FOR EACH ROW EXECUTE FUNCTION protect_review_record();

CREATE FUNCTION guard_operational_transition() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF NOT EXISTS(SELECT FROM release_controls WHERE organization_id=NEW.organization_id) THEN RETURN NEW; END IF;
 IF TG_TABLE_NAME='evidences' THEN
  IF NEW.review_status='approved' AND (NEW.reviewed_by IS NULL OR NEW.uploaded_by IS NULL OR NEW.reviewed_by=NEW.uploaded_by) THEN
   RAISE EXCEPTION USING ERRCODE='P5802', MESSAGE='Independent evidence review required';
  END IF;
 ELSIF ((NEW.status IN ('in_production','approved') AND (TG_OP='INSERT' OR OLD.status IS DISTINCT FROM NEW.status))
     OR (NEW.environment='production' AND (TG_OP='INSERT' OR OLD.environment IS DISTINCT FROM NEW.environment)))
     AND current_setting('openrmf.release_project',true) IS DISTINCT FROM NEW.id::text THEN
  RAISE EXCEPTION USING ERRCODE='P5801', MESSAGE='Operational approval required';
 END IF;
 RETURN NEW;
END $$;
CREATE TRIGGER guard_project_release BEFORE INSERT OR UPDATE ON ai_projects
 FOR EACH ROW EXECUTE FUNCTION guard_operational_transition();
CREATE TRIGGER guard_evidence_approval BEFORE INSERT OR UPDATE OF review_status,reviewed_by ON evidences
 FOR EACH ROW EXECUTE FUNCTION guard_operational_transition();
