CREATE TABLE evidences (
  id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id      UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  related_entity_type  TEXT NOT NULL CHECK (related_entity_type IN (
    'profile_item','governance_item','project','map_assessment','risk',
    'risk_measurement','management_action','report'
  )),
  related_entity_id    UUID NOT NULL,
  evidence_type        TEXT NOT NULL CHECK (evidence_type IN (
    'document','link','screenshot','log','report','policy','test_record',
    'approval_record','meeting_note','other'
  )),
  file_path            TEXT,
  file_name            TEXT,
  mime_type            TEXT,
  file_size_bytes      BIGINT,
  url                  TEXT,
  description          TEXT,
  review_status        TEXT NOT NULL CHECK (review_status IN (
    'pending','approved','rejected','expired'
  )),
  uploaded_by          UUID REFERENCES users(id) ON DELETE SET NULL,
  reviewed_by          UUID REFERENCES users(id) ON DELETE SET NULL,
  reviewed_at          TIMESTAMPTZ,
  created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
  CONSTRAINT evidences_file_or_url_check CHECK (
    file_path IS NOT NULL OR url IS NOT NULL
  )
);

CREATE INDEX idx_evidences_org_related
  ON evidences (organization_id, related_entity_type, related_entity_id);
