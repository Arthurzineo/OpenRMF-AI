CREATE TABLE map_assessments (
  id                         UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id            UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  project_id                 UUID NOT NULL REFERENCES ai_projects(id) ON DELETE CASCADE,
  purpose                    TEXT,
  context_of_use             TEXT,
  direct_users               TEXT,
  indirectly_affected_users  TEXT,
  internal_stakeholders      TEXT,
  external_stakeholders      TEXT,
  input_data_description     TEXT,
  output_data_description    TEXT,
  personal_data              BOOLEAN NOT NULL DEFAULT false,
  sensitive_data             BOOLEAN NOT NULL DEFAULT false,
  external_dependencies      TEXT,
  vendors                    TEXT,
  integrations               TEXT,
  known_limitations          TEXT,
  misuse_scenarios           TEXT,
  potential_impacts          TEXT,
  human_oversight            TEXT,
  documentation_status       TEXT,
  status                     TEXT NOT NULL CHECK (status IN (
    'draft','in_progress','completed','under_review','approved')),
  created_at                 TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at                 TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_map_assessments_org_project_status ON map_assessments(organization_id, project_id, status);
