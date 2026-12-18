-- History starts at upgrade. Keep prior content for governance reviewers.
CREATE TABLE governance_versions (
 revision bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 organization_id uuid NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
 item_id uuid NOT NULL,
 operation text NOT NULL,
 document jsonb NOT NULL,
 recorded_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE INDEX governance_versions_item ON governance_versions(organization_id,item_id,revision DESC);
INSERT INTO governance_versions(organization_id,item_id,operation,document)
 SELECT organization_id,id,'BASELINE',to_jsonb(g) FROM governance_items g;

CREATE FUNCTION retain_governance_version() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP='DELETE' THEN
  IF EXISTS(SELECT FROM organizations WHERE id=OLD.organization_id) THEN
   INSERT INTO governance_versions(organization_id,item_id,operation,document)
    VALUES(OLD.organization_id,OLD.id,'DELETE',to_jsonb(OLD));
  END IF;
 ELSE
  INSERT INTO governance_versions(organization_id,item_id,operation,document)
   VALUES(NEW.organization_id,NEW.id,TG_OP,to_jsonb(NEW));
 END IF;
 RETURN NULL;
END $$;
CREATE TRIGGER governance_revision AFTER INSERT OR UPDATE OR DELETE ON governance_items
 FOR EACH ROW EXECUTE FUNCTION retain_governance_version();

CREATE TABLE review_notices (
 event_id uuid NOT NULL REFERENCES project_reviews(id),
 user_id uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 notice_day date NOT NULL,
 stage text NOT NULL CHECK(stage IN ('open','due','overdue')),
 retry_at timestamptz NOT NULL DEFAULT now(),
 sent_at timestamptz,
 PRIMARY KEY(event_id,user_id,notice_day,stage)
);
CREATE INDEX outstanding_notices ON review_notices(retry_at) WHERE sent_at IS NULL;
