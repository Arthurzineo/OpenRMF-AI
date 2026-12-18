DO $$
BEGIN
  IF EXISTS (SELECT 1 FROM organizations WHERE status <> 'active') THEN
    RAISE EXCEPTION 'cannot roll back platform administration while pending or suspended organizations exist';
  END IF;
  IF EXISTS (SELECT 1 FROM platform_operators)
    OR EXISTS (SELECT 1 FROM platform_audit_events)
    OR EXISTS (SELECT 1 FROM organization_invitations)
    OR EXISTS (SELECT 1 FROM platform_create_requests) THEN
    RAISE EXCEPTION 'cannot roll back platform administration after platform records exist; archive and use a reviewed forward migration';
  END IF;
END;
$$;
DROP TRIGGER IF EXISTS trg_platform_admin_org ON organizations;
DROP TRIGGER IF EXISTS trg_platform_admin_user ON users;
DROP TRIGGER IF EXISTS trg_platform_admin_membership ON organization_members;
DROP FUNCTION IF EXISTS check_platform_admin_after_org();
DROP FUNCTION IF EXISTS check_platform_admin_after_user();
DROP FUNCTION IF EXISTS check_platform_admin_after_membership();
DROP FUNCTION IF EXISTS check_platform_active_admin(UUID);
DROP TABLE IF EXISTS invitation_outbox;
DROP TABLE IF EXISTS platform_create_requests;
DROP TABLE IF EXISTS organization_invitations;
DROP TABLE IF EXISTS platform_audit_events;
DROP FUNCTION IF EXISTS reject_platform_audit_rewrite();
DROP TABLE IF EXISTS platform_operators;
ALTER TABLE organizations DROP COLUMN IF EXISTS activated_at;
ALTER TABLE organizations DROP COLUMN IF EXISTS status;
