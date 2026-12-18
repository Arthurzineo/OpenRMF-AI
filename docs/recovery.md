# PostgreSQL and attachment recovery

## Disposable rehearsal

From the source root with PowerShell 7.4+ and Docker Engine (Linux containers), run:

~~~powershell
./scripts/rehearse-recovery.ps1
~~~

This builds the migration and verification binaries from this checkout and runs PostgreSQL 16 with no external networking, no host volume mounts and temporary storage. It starts a fresh schema, inserts one synthetic tenant, project, review and file reference, then backs up the database with pg_dump and the files with tar. The restore uses another empty database and another directory in that disposable PostgreSQL container. The script fails if counts or the aggregate attachment digest differ, if a missing file is accepted or if a same-size edit leaves the digest unchanged. The container is stopped on exit. The workflow named recovery runs this check in CI.

This tests backup mechanics and referenced bytes, not restoration on another host, access control through the restored HTTP API, key recovery, recovery time or business continuity. The digest is different on every run because fixture IDs are random. Compare source and restored output from the same run.

## Real environment procedure

Only authorized operators should handle backups. Database dumps include password hashes, session metadata, user data, OIDC mappings and confidential records. Use encrypted restricted storage, managed keys, short-lived credentials and an independent retention policy. Do not commit archives or configuration. Use the same server OS, mount path and application version when restoring. Set recovery time and recovery point targets with the owner.

1. Quiesce every writer, including API instances, cleanup, mail and scheduled tasks. Record schema version and snapshot time. With read-only database credentials in DATABASE_URL and the original path in UPLOAD_DIR, run `go run ./cmd/recoverycheck` from backend on a trusted maintenance host with the volume mounted. Save the aggregate output separately in protected storage.
2. With PostgreSQL connection settings supplied securely through libpq, create a custom-format backup using `pg_dump --format=custom --file=database.dump`. Snapshot the entire upload volume while writes remain paused. Preserve permissions and names. Store the dump, volume snapshot, version, configuration inventory and signed checksums as one recovery set. Resume writers only after both snapshots succeed.
3. Restore into a new isolated network without SMTP, upstream sign-in or external integrations. Verify sources and checksums before restoration. Create a fresh empty database, select it explicitly and use `pg_restore --exit-on-error --single-transaction --no-owner --dbname=isolated_restore database.dump`. Restore the matching files into a new volume at the same logical UPLOAD_DIR. Never use an existing live target.
4. Before starting any worker, compare recoverycheck output. Failure, unequal counts or unequal hashes block promotion. The command checks the referenced files, not unreferenced orphans, full database equivalence or the authenticity of the backups. Require a nonempty attachment fixture in rehearsals.
5. Rotate session keys and review identity mappings, invitations, pending mail and cleanup jobs before enabling access. In isolation, test sign-in, a permitted attachment download, a denied cross-tenant read, active policy and project state, audit and report consistency. Record recovery time and data loss. Obtain owner approval before reconnecting services. On failure keep the source unchanged and investigate using fresh copies.
