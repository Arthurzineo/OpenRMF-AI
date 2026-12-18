# Changelog

## Unreleased

No public release has been published. The identifiers below describe the local candidate, not a signed or tagged build.

## 0.1.0-beta.4 — local candidate

- Import individual external JSON observations as editable drafts; never import target values or release decisions.
- Retry confirmed PostgreSQL serialization failures and deadlocks during operational reviews, re-evaluating the current decision on every attempt. Ambiguous failures are not replayed.
- Add a disposable database and attachment restore rehearsal in CI, an opt-in two-tenant read workload and loopback SMTP TLS tests. No new database migration.

## 0.1.0-beta.3 — superseded candidate

- Added controlled production decisions, residual risk exceptions, independent evidence approval, TEVV records and incident handling. See [operational controls](docs/operational-controls.md) before activating a risk appetite limit.
- Migrations 0037 and 0038 add protected project reviews, governance revisions and opt-in SMTP notices.

## 0.1.0-beta.2 — superseded candidate

- Integrated supplier inventory, retirement review, evidence cleanup, audit triggers and optional platform administration (not enabled for production).
- Reconciled the schema through 0036. Read [upgrade instructions](docs/releases.md) before upgrading preview databases.
- Limited dashboard activity by role; added a minimal tenant assignee list, project picker, filtered dashboard links and consistency checks on paged report inputs.

## 0.1.0-beta.1 — superseded preview

### Included

- Organization-scoped profiles, governance, AI projects, Map assessments, risk measurements and treatment board.
- Evidence files and links, review status, expiry and upcoming review alerts; saved reports with JSON, Markdown and browser PDF printing.
- Activity history, role-based access, optional email ownership verification and global session revocation.
- English and Portuguese guides, contribution and disclosure policies, version checks and an isolated browser test procedure.

### Security and compatibility

- The project risk table links to risk details and stays usable below the evidence form on short screens.
- The bundled proxy now accepts multipart requests up to 12 MiB so the API can enforce the default 10 MiB file limit.
- Action creation now accepts only new, under_review or plan_defined. Integrations must advance through valid transitions rather than creating closed actions.

### Upgrading

This candidate expects migrations 0001–0020 from this exact source. Check [upgrade requirements](docs/releases.md) before using an existing database. Local Compose ports are bound to loopback. Review [known limits](docs/workflow-review.md) before evaluating with a team.
