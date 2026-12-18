# Version and release policy

[VERSION](../VERSION) is the source of truth, without the leading v. The initial development candidate is 0.1.0-beta.4. A published Git tag would be v0.1.0-beta.4. A file, a Docker image label and a GitHub release are different things.

- Increment beta.N for further trials of this feature set. Use rc.N for a frozen candidate and 0.1.0 for the approved release. Record incompatible changes explicitly before 1.0. Never move or reuse a published tag.
- Update VERSION, frontend package and lockfile root versions, the API Dockerfile VERSION default and CHANGELOG together. Run `node scripts/check-release.mjs`. The Docs screen reads the package version. The API health endpoint reports the build value. Native builds default to dev; from backend use `go build -ldflags "-X main.version=$(cat ../VERSION)" -o api ./cmd/api` in a POSIX shell.
- API path /api/v1 and sequential database migration IDs are separate compatibility contracts. A package bump does not automatically change them.

## Database compatibility

The canonical chain uses 0019_evidence_file_cleanup_jobs through 0034_risk_mutation_audit, followed by 0035_risk_appetite, 0036_account_security, 0037_operational_reviews, 0038_policy_history_and_notices and 0039_oidc_identities. Read the [operational controls](operational-controls.md) before upgrading: an existing positive active risk limit activates independent release and evidence approval. For new installations or verified canonical databases, run the normal migrate up command. Stop if the database is dirty, newer than the application or has unknown migration contents. Never force a version.

**Only for the unpublished beta.1 with 0019_risk_appetite or 0020_account_security:** stop writes and background workers. Back up PostgreSQL and uploads together. Restore to an isolated environment first, compare the old SQL files and record counts. With the new image and the restored database selected:

~~~sh
docker compose run --rm --no-deps --entrypoint /migrate backend bridge-preview
docker compose run --rm --no-deps --entrypoint /migrate backend up
docker compose run --rm --no-deps --entrypoint /migrate backend version
~~~

The bridge checks schema markers and adds missing canonical DDL transactionally without moving the version. It is not a general repair tool. Expect version=39 dirty=false after up. Verify tenant counts, policy thresholds, authentication and file downloads before allowing traffic. On failure restore both backups with the previous application; down is destructive and does not reconstruct beta.1.

## Release checklist

1. Select one reviewed branch and commit. Resolve outstanding diffs and schema conflicts. Run a fresh install and a restore/upgrade rehearsal. Validate denied roles, two tenants and all browser scenarios.
2. Check license provenance, third-party notices, dependency scans, credentials and personal data in all refs, LFS, CI logs and artifacts. Rotate any exposed secret. Verify private reporting, maintainer access and required checks on the default branch.
3. Run the version checker and quality/security jobs at the exact commit. Inspect the source archive and compare its file list against the approved public contents. Export exclusions do **not** remove material from Git history, branches or a public clone.
4. Build immutable images from that revision; record digests, dependency inventories, checksums and migration requirements. Test the distributed artifact, not just the working directory.
5. With maintainer authorization, sign the version tag, publish a **pre-release** with release notes, rollback steps and known limitations, and check the clean installation again. No workflow here publishes automatically.

[PostgreSQL and upload recovery rehearsal](recovery.md) · Run the read-only recoverycheck tool on both sides of a restore.
