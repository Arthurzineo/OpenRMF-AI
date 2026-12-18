-- Supports tenant-scoped latest-per-risk reports with deterministic tie-breaking.
CREATE INDEX idx_risk_measurements_org_risk_latest
    ON risk_measurements(organization_id, risk_id, created_at DESC, id DESC);
