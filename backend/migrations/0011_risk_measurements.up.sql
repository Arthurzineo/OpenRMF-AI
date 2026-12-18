CREATE TABLE risk_measurements (
  id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id      UUID NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
  risk_id              UUID NOT NULL REFERENCES risks(id) ON DELETE CASCADE,
  inherent_impact      INT CHECK (inherent_impact IS NULL OR (inherent_impact >= 1 AND inherent_impact <= 5)),
  inherent_probability INT CHECK (inherent_probability IS NULL OR (inherent_probability >= 1 AND inherent_probability <= 5)),
  inherent_score       INT CHECK (inherent_score IS NULL OR (inherent_score >= 1 AND inherent_score <= 25)),
  residual_impact      INT CHECK (residual_impact IS NULL OR (residual_impact >= 1 AND residual_impact <= 5)),
  residual_probability INT CHECK (residual_probability IS NULL OR (residual_probability >= 1 AND residual_probability <= 5)),
  residual_score       INT CHECK (residual_score IS NULL OR (residual_score >= 1 AND residual_score <= 25)),
  confidence_level     TEXT CHECK (
    confidence_level IS NULL OR confidence_level IN ('low','medium','high')
  ),
  detectability        TEXT CHECK (
    detectability IS NULL OR detectability IN ('low','medium','high')
  ),
  existing_controls    TEXT,
  notes                TEXT,
  measured_by          UUID REFERENCES users(id) ON DELETE SET NULL,
  created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_risk_measurements_risk_created ON risk_measurements(risk_id, created_at DESC);
