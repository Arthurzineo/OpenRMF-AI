CREATE TABLE reports (
  id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id  UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  type             TEXT NOT NULL CHECK (type IN (
    'organizational_maturity',
    'current_vs_target',
    'gap_analysis',
    'ai_project',
    'risk_register',
    'risk_treatment_plan',
    'pending_evidence'
  )),
  name             TEXT NOT NULL,
  description      TEXT,
  parameters       JSONB,
  content          JSONB NOT NULL,
  generated_by     UUID REFERENCES users(id) ON DELETE SET NULL,
  generated_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
  created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at       TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_reports_org_generated
  ON reports (organization_id, generated_at DESC);
