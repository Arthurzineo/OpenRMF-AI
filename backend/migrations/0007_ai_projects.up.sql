CREATE TABLE ai_projects (
  id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  name            TEXT NOT NULL,
  description     TEXT,
  owner_user_id   UUID REFERENCES users(id),
  department      TEXT,
  ai_type         TEXT NOT NULL CHECK (ai_type IN (
    'llm_chatbot','rag','classical_ml','computer_vision',
    'recommendation_system','autonomous_agent','third_party_ai',
    'security_ai','other'
  )),
  model_name      TEXT,
  provider        TEXT,
  purpose         TEXT,
  input_data      TEXT,
  output_data     TEXT,
  affected_users  TEXT,
  environment     TEXT CHECK (environment IN (
    'ideation','development','homologation','production','suspended','retired'
  )),
  status          TEXT NOT NULL CHECK (status IN (
    'draft','under_assessment','approved','in_production','suspended','retired'
  )),
  criticality     TEXT CHECK (criticality IN ('low','medium','high','critical')),
  created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_ai_projects_org_status ON ai_projects(organization_id, status);
CREATE INDEX idx_ai_projects_org_criticality ON ai_projects(organization_id, criticality);
