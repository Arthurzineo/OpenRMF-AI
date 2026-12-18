UPDATE users SET session_version=session_version+1 WHERE id IN (SELECT user_id FROM oidc_identities);
DROP TRIGGER invalidate_oidc_sessions ON oidc_identities;
DROP FUNCTION revoke_identity_sessions();
DROP TABLE oidc_identities;
