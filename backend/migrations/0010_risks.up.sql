CREATE TABLE risks (
  id                 UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id    UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  project_id         UUID REFERENCES ai_projects(id) ON DELETE SET NULL,
  map_assessment_id  UUID REFERENCES map_assessments(id) ON DELETE SET NULL,
  title              TEXT NOT NULL,
  description        TEXT,
  source             TEXT NOT NULL CHECK (source IN (
    'map','manual','gap_analysis','incident','imported'
  )),
  category           TEXT NOT NULL CHECK (category IN (
    'privacy','security','bias','robustness','hallucination',
    'transparency','human_oversight','vendor_dependency','misuse',
    'data_quality','monitoring_failure','compliance','reputation',
    'operational','other'
  )),
  cause              TEXT,
  consequence        TEXT,
  impact             INT CHECK (impact IS NULL OR (impact >= 1 AND impact <= 5)),
  probability        INT CHECK (probability IS NULL OR (probability >= 1 AND probability <= 5)),
  severity           INT CHECK (severity IS NULL OR (severity >= 1 AND severity <= 25)),
  owner_user_id      UUID REFERENCES users(id) ON DELETE SET NULL,
  status             TEXT NOT NULL CHECK (status IN (
    'new','under_review','measured','treatment_planned','in_treatment',
    'accepted','mitigated','monitoring','closed'
  )),
  treatment_decision TEXT CHECK (
    treatment_decision IS NULL OR treatment_decision IN (
      'mitigate','accept','transfer','avoid','monitor'
    )
  ),
  created_at         TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_risks_org_status ON risks(organization_id, status);
CREATE INDEX idx_risks_org_severity ON risks(organization_id, severity DESC);
CREATE INDEX idx_risks_project ON risks(project_id);
