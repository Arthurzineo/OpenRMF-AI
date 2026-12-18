-- Platform authority is deliberately independent of organization_members.
ALTER TABLE organizations ADD COLUMN status TEXT NOT NULL DEFAULT 'active'
  CHECK (status IN ('pending_activation', 'active', 'suspended'));
ALTER TABLE organizations ADD COLUMN activated_at TIMESTAMPTZ;
-- Legacy organizations were already active; their historical activation instant
-- is unknown, so activated_at remains NULL rather than fabricated.

CREATE TABLE platform_operators (
  user_id UUID PRIMARY KEY REFERENCES users(id) ON DELETE RESTRICT,
  role TEXT NOT NULL CHECK (role IN ('owner', 'operator', 'auditor')),
  is_active BOOLEAN NOT NULL DEFAULT true,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- No cascading FK to organizations: platform decisions survive tenant closure.
CREATE TABLE platform_audit_events (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  -- Preserve actor identity after account deletion; never cascade or null it.
  actor_user_id UUID,
  organization_id UUID,
  action TEXT NOT NULL,
  entity_type TEXT NOT NULL,
  entity_id UUID,
  request_id TEXT,
  changed_fields TEXT[] NOT NULL DEFAULT '{}',
  metadata JSONB NOT NULL DEFAULT '{}',
  created_at TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX idx_platform_audit_created ON platform_audit_events (created_at DESC, id DESC);
CREATE INDEX idx_platform_audit_organization ON platform_audit_events (organization_id, created_at DESC);
CREATE FUNCTION reject_platform_audit_rewrite() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  RAISE EXCEPTION 'platform audit events are append-only';
END;
$$;
CREATE TRIGGER trg_platform_audit_no_rewrite
  BEFORE UPDATE OR DELETE ON platform_audit_events
  FOR EACH ROW EXECUTE FUNCTION reject_platform_audit_rewrite();
CREATE TRIGGER trg_platform_audit_no_truncate
  BEFORE TRUNCATE ON platform_audit_events
  FOR EACH STATEMENT EXECUTE FUNCTION reject_platform_audit_rewrite();

CREATE TABLE organization_invitations (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
  email TEXT NOT NULL CHECK (length(btrim(email)) BETWEEN 3 AND 254),
  token_hash BYTEA NOT NULL UNIQUE,
  expires_at TIMESTAMPTZ NOT NULL,
  consumed_at TIMESTAMPTZ,
  revoked_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  CHECK (consumed_at IS NULL OR revoked_at IS NULL)
);
CREATE UNIQUE INDEX idx_org_invitation_one_pending
  ON organization_invitations (organization_id)
  WHERE consumed_at IS NULL AND revoked_at IS NULL;

-- Payload is encrypted before persistence; access is limited to the sender job.
CREATE TABLE invitation_outbox (
  id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
  invitation_id UUID NOT NULL REFERENCES organization_invitations(id) ON DELETE CASCADE,
  ciphertext BYTEA,
  nonce BYTEA,
  status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','sent','failed')),
  attempts INTEGER NOT NULL DEFAULT 0,
  next_attempt_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  sent_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  CHECK ((status='sent' AND ciphertext IS NULL AND nonce IS NULL) OR
         (status IN ('pending','failed') AND ciphertext IS NOT NULL AND nonce IS NOT NULL))
);
CREATE INDEX idx_invitation_outbox_ready ON invitation_outbox (next_attempt_at)
  WHERE status IN ('pending','failed');

CREATE TABLE platform_create_requests (
  actor_user_id UUID NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
  idempotency_key TEXT NOT NULL CHECK (length(idempotency_key) BETWEEN 8 AND 128),
  payload_hash BYTEA NOT NULL,
  organization_id UUID NOT NULL REFERENCES organizations(id) ON DELETE RESTRICT,
  created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
  PRIMARY KEY (actor_user_id, idempotency_key)
);

-- Invariant for institutions activated through this lifecycle. Legacy active
-- institutions have activated_at NULL and are not retroactively certified.
CREATE FUNCTION check_platform_active_admin(p_org UUID) RETURNS void LANGUAGE plpgsql AS $$
DECLARE org_status TEXT; activation TIMESTAMPTZ;
BEGIN
  SELECT status,activated_at INTO org_status,activation FROM organizations WHERE id=p_org FOR UPDATE;
  IF org_status='active' AND activation IS NOT NULL AND NOT EXISTS (
    SELECT 1 FROM organization_members m JOIN users u ON u.id=m.user_id
    WHERE m.organization_id=p_org AND m.role='admin' AND u.is_active
  ) THEN
    RAISE EXCEPTION 'activated organization must retain an active administrator';
  END IF;
END;
$$;
CREATE FUNCTION check_platform_admin_after_membership() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF OLD.role='admin' THEN
    IF TG_OP='DELETE' THEN
      PERFORM check_platform_active_admin(OLD.organization_id);
    ELSIF NEW.role<>'admin' OR NEW.organization_id<>OLD.organization_id THEN
      PERFORM check_platform_active_admin(OLD.organization_id);
    END IF;
  END IF;
  RETURN NULL;
END;
$$;
CREATE TRIGGER trg_platform_admin_membership
  AFTER UPDATE OR DELETE ON organization_members
  FOR EACH ROW EXECUTE FUNCTION check_platform_admin_after_membership();
CREATE FUNCTION check_platform_admin_after_user() RETURNS trigger LANGUAGE plpgsql AS $$
DECLARE org UUID;
BEGIN
  IF OLD.is_active AND NOT NEW.is_active THEN
    FOR org IN SELECT organization_id FROM organization_members WHERE user_id=NEW.id AND role='admin' LOOP
      PERFORM check_platform_active_admin(org);
    END LOOP;
  END IF;
  RETURN NULL;
END;
$$;
CREATE TRIGGER trg_platform_admin_user
  AFTER UPDATE OF is_active ON users
  FOR EACH ROW EXECUTE FUNCTION check_platform_admin_after_user();
CREATE FUNCTION check_platform_admin_after_org() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
  IF NEW.status='active' AND NEW.activated_at IS NOT NULL THEN
    PERFORM check_platform_active_admin(NEW.id);
  END IF;
  RETURN NULL;
END;
$$;
CREATE TRIGGER trg_platform_admin_org
  AFTER INSERT OR UPDATE OF status,activated_at ON organizations
  FOR EACH ROW EXECUTE FUNCTION check_platform_admin_after_org();

-- A DB owner/superuser can disable triggers. Production requires a separate
-- restricted application role and external reconciliation before claiming
-- tamper resistance against privileged database operators.
