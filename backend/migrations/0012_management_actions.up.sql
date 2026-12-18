CREATE TABLE management_actions (
  id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id      UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  risk_id              UUID REFERENCES risks(id) ON DELETE CASCADE,
  profile_item_id      UUID REFERENCES profile_items(id) ON DELETE CASCADE,
  title                TEXT NOT NULL,
  description          TEXT,
  treatment_decision   TEXT CHECK (
    treatment_decision IS NULL OR treatment_decision IN (
      'mitigate','accept','transfer','avoid','monitor'
    )
  ),
  owner_user_id        UUID REFERENCES users(id) ON DELETE SET NULL,
  due_date             DATE,
  priority             TEXT CHECK (
    priority IS NULL OR priority IN ('low','medium','high','critical')
  ),
  status               TEXT NOT NULL CHECK (status IN (
    'new','under_review','plan_defined','in_mitigation','waiting_evidence',
    'accepted','mitigated','monitoring','closed'
  )),
  expected_evidence    TEXT,
  residual_risk_notes  TEXT,
  created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT management_actions_target_xor_check CHECK (
    (risk_id IS NOT NULL) <> (profile_item_id IS NOT NULL)
  )
);
CREATE INDEX idx_management_actions_org_status ON management_actions(organization_id, status);
