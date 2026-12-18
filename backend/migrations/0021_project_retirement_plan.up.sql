ALTER TABLE ai_projects
    ADD COLUMN retirement_communication_plan TEXT,
    ADD COLUMN retirement_rollback_plan TEXT,
    ADD COLUMN retirement_retention_plan TEXT;

-- NOT VALID preserves existing retired records; all new/updated rows are checked.
-- Historical retired records need a separate, reviewed remediation before VALIDATE.
ALTER TABLE ai_projects ADD CONSTRAINT ai_projects_retirement_plan_required
    CHECK (
        status <> 'retired' OR (
            NULLIF(BTRIM(retirement_communication_plan), '') IS NOT NULL AND
            NULLIF(BTRIM(retirement_rollback_plan), '') IS NOT NULL AND
            NULLIF(BTRIM(retirement_retention_plan), '') IS NOT NULL
        )
    ) NOT VALID;
