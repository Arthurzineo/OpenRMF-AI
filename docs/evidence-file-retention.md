# Evidence file lifecycle

Evidence files live under `UPLOAD_DIR/<organization UUID>/<evidence UUID>.<extension>`.
The application creates organization directories with mode `0700` and files with
mode `0600` on POSIX systems. Database paths are not trusted as arbitrary
filesystem targets: deletion accepts only the canonical path for the tenant and
evidence ID under the configured upload root.

Migration `0019_evidence_file_cleanup_jobs` installs an `AFTER DELETE` trigger
on `evidences`. It enqueues file-backed records in the same PostgreSQL
transaction as direct, related-entity and organization-cascade deletions.
Apply migration 0019 **before** starting an API version that runs the cleanup
worker; otherwise its poll query will fail until migration catches up.
Rollback leaves the file and no job. The API worker polls committed jobs,
uses `FOR UPDATE SKIP LOCKED`, removes the file idempotently, and marks the job
processed. A failed removal retains the job with a five-minute retry delay and
a bounded failure code; neither path nor filesystem error is written to logs.
Direct evidence deletion also attempts immediate safe removal after commit;
the durable job covers failures and process interruption.

The queue retains processed job metadata for forensic/operational inspection;
no automated purge or fixed retention period is established yet. This is a
technical cleanup policy, **not** a legal retention policy for evidence or
audit records. Before deployment, the owner must set the applicable retention
and legal-hold requirements. A legal hold must block metadata deletion before
the trigger runs; the worker cannot infer legal holds from a queued job.

## Historical orphans

Migration 0019 does not discover files orphaned before it was applied. Do not
delete those files blindly: a filesystem name alone does not prove that a file
is unreferenced, and a newly uploaded file may briefly precede its metadata
transaction. The remaining T048-09 work is a reviewed, dry-run-first inventory
that compares canonical files against DB references in a quiesced maintenance
window, records a non-sensitive manifest and requires explicit approval before
enqueuing old orphans. Until that workflow exists, historical orphans are an
**open operational gap**; current automated cleanup covers only subsequent
deletions.

Operational check: monitor pending jobs, oldest `enqueued_at`, `attempt_count`
and `last_failure_code` by count, not by logging private paths. `invalid_path`
requires manual review rather than rewriting or deleting the path directly.
