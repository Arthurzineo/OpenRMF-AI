-- Keeps the treatment-report LATERAL lookup bounded even before PostgreSQL
-- has analyzed newly inserted tenant rows. Schedule this DDL outside a busy
-- production write window; CREATE INDEX takes a table lock.
CREATE INDEX idx_management_actions_org_risk_latest
    ON management_actions(organization_id, risk_id, created_at DESC, id DESC);
