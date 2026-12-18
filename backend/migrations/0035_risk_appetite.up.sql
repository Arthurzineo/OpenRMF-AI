ALTER TABLE governance_items ADD COLUMN IF NOT EXISTS severity_limit integer NOT NULL DEFAULT 0
  CHECK (severity_limit BETWEEN 0 AND 25 AND (severity_limit = 0 OR type = 'risk_appetite'));
