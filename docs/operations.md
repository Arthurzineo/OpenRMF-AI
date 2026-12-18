# Operator guide

The Compose file is for **local evaluation**. Keep the API and database off public interfaces. Production requires an environment-specific deployment, secrets, a TLS boundary and a tested recovery plan.

## Configuration

| Variable | Behavior |
| --- | --- |
| APP_ENV / APP_PORT | development, staging or production; port 8080 by default. Use production behind HTTPS for secure cookies. |
| DATABASE_URL | Required PostgreSQL connection. Restrict network access; use authenticated TLS outside an isolated local environment. |
| JWT_SECRET / JWT_EXPIRES_IN | Required secret; use at least 32 random bytes. Lifetime in seconds (default 3600). Rotate across all instances together; sessions must sign in again. |
| BCRYPT_COST | 10–15, default 12. Benchmark before changing. |
| CORS_ALLOWED_ORIGINS | Exact comma-separated browser origins. No wildcard. Prefer a single origin behind the proxy. |
| TRUSTED_PROXIES | Only actual forwarding peers. Have the edge overwrite client-supplied forwarding headers. Do not trust a broad shared network. |
| UPLOAD_DIR / MAX_UPLOAD_SIZE_MB | Persistent, writable only by the application. Default file limit 10 MB. The bundled Nginx API location permits 12 MiB including multipart overhead. Adjust it alongside the application setting (file limit + 2 MiB). |
| SMTP_ADDRESS / SMTP_FROM / SMTP_USER / SMTP_PASSWORD | Optional as a set. Use host:port with implicit TLS, plain sender address and credentials injected at runtime. Partial settings fail startup. Test delivery privately. |
| VITE_API_BASE_URL | Browser build-time API base; use /api/v1 with the bundled proxy. Never put secrets in VITE variables. |

## Launch and monitoring

1. Back up before upgrades. Verify the exact release, migration sequence and image provenance. Run migrations once before starting the new application. Confirm `/migrate version` is clean.
2. Run unprivileged services. Use persistent private storage, HTTPS, secure cookies, exact origins and minimal database privileges. Restrict registration at the perimeter if public sign-up is not intended. Do not reuse sample secrets.
3. Probe /health internally and /api/v1/health through the reverse proxy. Require HTTP 200 and db=ok. Correlate X-Request-ID with server logs. HTTP 5xx produces error logs; 429 or requests taking at least two seconds generate warnings. Rate limits are per API instance.
4. Route failures to a monitored destination. Start with three consecutive failed probes; tune for traffic and response time. Avoid storing request bodies, URLs with secrets, auth headers, verification codes and uploaded files in logs. Restrict access and retention.
5. Test two organizations, role removal, logout everywhere, email delivery, evidence upload/download, review and export. Validate on the actual proxy. Never infer deployment readiness from a unit-test result.

## Backup and restore drill

Quiesce writes. Take a PostgreSQL custom-format dump and an encrypted snapshot of UPLOAD_DIR at the same point. Record the application build, schema version, ownership and checksums; keep secrets separate. Store backups off-host with restricted access and retention. Resume writes only after checking the copies.

Restore into a fresh isolated database and volume, not over the source. Use pg_restore with exit-on-error, restore the matching files and permissions, run the matching API and verify health, membership, report counts and sample downloads. Disable outbound mail in the drill. Record elapsed recovery time and missing data before promoting. A Docker volume is not a backup.

If an upgrade fails, stop writes, preserve diagnostic evidence and recover the last matching application, database and files. Do not blindly run down migrations: they can remove controls and data. Rotate signing material if rolling back session state. For suspected disclosure follow [SECURITY.md](../SECURITY.md).

## Enterprise workflow

[Operational controls, activation, TEVV, incident response, review deadlines and OIDC](operational-controls.md). Check activation rules before upgrading an existing database.

[PostgreSQL and upload recovery rehearsal](recovery.md) · Run the read-only recoverycheck tool on both sides of a restore.
