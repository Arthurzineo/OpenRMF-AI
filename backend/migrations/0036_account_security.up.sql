ALTER TABLE users ADD COLUMN IF NOT EXISTS session_version bigint NOT NULL DEFAULT 0,
 ADD COLUMN IF NOT EXISTS email_verified_at timestamptz,
 ADD COLUMN IF NOT EXISTS verification_digest bytea,
 ADD COLUMN IF NOT EXISTS verification_sent_at timestamptz;
