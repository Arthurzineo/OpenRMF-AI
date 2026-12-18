CREATE TABLE governance_items (
  id                UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id   UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  type              TEXT NOT NULL CHECK (type IN (
    'ai_policy','roles_responsibilities','risk_appetite','approval_criteria',
    'review_frequency','documentation_requirement','incident_response_criteria','other'
  )),
  title             TEXT NOT NULL,
  description       TEXT,
  status            TEXT NOT NULL CHECK (status IN ('draft','active','under_review','deprecated')),
  maturity_level    INT CHECK (maturity_level BETWEEN 0 AND 5),
  owner_user_id     UUID REFERENCES users(id),
  last_review_at    TIMESTAMPTZ,
  next_review_at    TIMESTAMPTZ,
  evidence_required BOOLEAN NOT NULL DEFAULT false,
  created_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_governance_org_type ON governance_items(organization_id, type);
