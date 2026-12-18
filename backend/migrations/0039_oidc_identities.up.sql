-- Provision out of band. An email match never grants an account.
CREATE TABLE oidc_identities (
 issuer text NOT NULL CHECK(length(issuer) BETWEEN 1 AND 512),
 subject text NOT NULL CHECK(length(subject) BETWEEN 1 AND 255),
 user_id uuid NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
 PRIMARY KEY(issuer,subject)
);
CREATE FUNCTION revoke_identity_sessions() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
 IF TG_OP<>'INSERT' THEN
  UPDATE users SET session_version=session_version+1 WHERE id=OLD.user_id;
 END IF;
 IF TG_OP<>'DELETE' THEN
  UPDATE users SET session_version=session_version+1 WHERE id=NEW.user_id;
 END IF;
 RETURN NULL;
END $$;
CREATE TRIGGER invalidate_oidc_sessions AFTER INSERT OR UPDATE OR DELETE ON oidc_identities
 FOR EACH ROW EXECUTE FUNCTION revoke_identity_sessions();
