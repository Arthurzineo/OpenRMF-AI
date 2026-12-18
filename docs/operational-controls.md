# Operational controls · beta.3

Use synthetic data. These are product rules, not requirements prescribed by NIST. The application records decisions, not deployments, runtime telemetry or certification. The API and UI do not start, stop or assess a model on your infrastructure.

## Activation and migration

Before upgrading to 0037, provision at least two distinct accounts capable of review and back up the database and attachments. **The first active risk appetite policy with a positive severity limit enables controlled mode for the whole organization.** This includes existing policies at upgrade. The lowest positive active limit wins. Activation is persistent: deleting or disabling every policy prevents new approvals instead of reverting to inventory mode. Existing projects are not automatically suspended or approved. Organizations without activation still have the original inventory workflow and can record production directly. Inventory mode is not suitable as an authorization control.

In controlled mode, creating a record directly as approved or in production, setting its environment to production or entering those states through generic edits fails with HTTP 422. Approval of any evidence requires a reviewer different from the uploader. Older self-approved evidence is not accepted for release. A project with operational history cannot be hard-deleted; use retirement and plan a retention procedure. Avoid storing personal data in notes. These records also restrict cascading tenant deletion. No automatic retention period is imposed.

## End-to-end exercise

1. An administrator adds a governance manager and an analyst. Define the active risk appetite under Governance. Edit a governance item and expand **Policy history** for its latest 50 revisions. History starts with a baseline at migration 0038.
2. Register a draft project. Complete MAP with purpose, context, indirectly affected users, expected benefits, non-AI alternatives, limitations, impacts and human oversight. Use completed or approved status.
3. Link at least one risk. Record both inherent and residual impact and probability for each risk, including closed risks. Each latest measurement must have both scores. Dashboard alerts compare the open risk's severity; release exceptions compare residual scores. These are separate controls.
4. Attach evidence to the **project**. Have a different authorized account approve it. At least one independently approved, non-expired record must remain. Document the actual evaluations and their limitations; evidence linked only to another entity does not satisfy this check.
5. Open **Operational review** on the project. An analyst or governance user records external test results for bias, robustness, privacy, security and performance. Enter the model version, metric and unit, minimum or maximum target, observed result and methodology. The latest result per dimension must pass, all for the proposed version. Inputs are attestations; software does not execute tests or verify scientific adequacy. Prior results remain in history; no automatic model registry synchronization is provided.
6. Request approval for 1–365 days from submission. Explicitly acknowledge and justify above-limit residual risk. A governance manager or admin who is not the requester, project owner or author of any current test can approve. Above-limit approval needs separate explicit acknowledgment. A reviewer can reject instead. Approval records production status and environment in one transaction. It does not close risks. Revisit individual risk decisions and controls separately.
7. Changes to the measured context, evidence set, policy, suppliers or latest tests can invalidate a pending request. Refresh and resubmit. Approved decisions can also become stale. Expiration does not shut down the deployed system. Monitor and reassess; use **Suspend project** if appropriate.
8. Report incidents, record root cause and impact, then document corrective actions and validation. Open incidents block approval and retirement execution. Governance can suspend a production project and resolve an investigated incident. To resume, submit for a fresh decision. Monitoring reviews record observations manually. Use the existing retirement plan, supplier termination, approval and execution steps for withdrawal.

## API and access

All paths below are relative to /api/v1 and require the active organization. Browser mutations also need CSRF. Use the normal project routes for MAP, risks, measurements, and attachments.

- GET /projects/{id}/operations: project.read. Returns checks, latest tests, current decision, inherent and residual scores, incidents and the latest 50 events. Read access includes the notes; do not include secrets or sensitive individual data.
- POST /projects/{id}/operations: risk.edit. Requires kind and note. test adds dimension, version, metric, comparator (min/max), target, result. submit adds version, days and optional exception. approve/reject reference the pending event ID; approve may require exception. incident takes severity (critical/high/medium/low); investigate and resolve reference the open incident ID. suspend and monitor take a note. Governance permissions are required for approve, reject, resolve and suspend. A concurrent change may return 409; reload before retrying.
- GET /operations/attention: project.read. First 100 open incidents, outstanding submissions and approvals due within seven days, ordered by deadline. Available on the dashboard. No guarantee of complete coverage beyond this list.
- GET /governance/items/{id}/versions: governance.edit, latest 50 revisions. Keep database permissions restricted. The append-only trigger protects operational events from ordinary updates and deletion, not from database administrators.

## Notices

Incident deadlines are 4, 24, 72 and 168 hours respectively. They are fixed product defaults. Set OPERATIONAL_NOTICES=true only after configuring the implicit-TLS SMTP relay described in [operations](operations.md). Pass settings to the actual API process; Compose does not automatically forward host variables. Every five minutes, the worker attempts up to 50 individual messages to active admins and governance managers with verified email. Alerts cover open incidents, pending approvals, approvals within seven days of expiry and overdue items. Messages identify the project by ID, not its contents. Day boundaries use the PostgreSQL session timezone. Claims are deduplicated per event, recipient, stage and day; retry after 15 minutes. Delivery is at least once; monitor failures and the in-app queue. No third-party pager or guaranteed delivery.

## Optional enterprise login

Use one dedicated HTTPS origin. In production only, supply OIDC_ISSUER, OIDC_CLIENT_ID, OIDC_CLIENT_SECRET, OIDC_CALLBACK (the exact public origin plus /api/v1/auth/oidc/callback), and OIDC_REQUIRED_ACR (an assurance level actually enforced by your identity provider). Configure JWT_EXPIRES_IN to at most 3600 seconds. Missing or inconsistent settings fail startup. Keep all five OIDC settings absent for the default local mode.

Before enabling, bind each existing account in oidc_identities by exact issuer, subject and user_id through an authorized provisioning process. There is no email matching, automatic account creation or role synchronization. Rehearse recovery with a separate administrator. Mapping changes revoke account sessions. Enabling OIDC disables password login and registration, but does not itself revoke all existing sessions: revoke or rotate credentials at cutover. Do not let a broken deployment silently fall back to local login. Keep issuer endpoints HTTPS, authorize only the exact callback and exclude callback query strings from all proxy, tracing and error logs. Rotate secrets through a secret manager.

Authorization Code with PKCE, short-lived browser binding, ID token signature, issuer, audience, nonce and required ACR are checked. Roles remain tenant-local. This is OIDC, not SAML. Test provider-specific discovery, key rotation, MFA enforcement, logout and deprovisioning in staging. Local logout does not sign the user out of the upstream provider. Do not treat this as per-operation step-up authentication.

See the [release procedure](releases.md) and [production blockers](production-readiness.md).

## Importing an evaluation or monitoring observation

A user with risk.edit can paste a single JSON export from an external evaluation job into **Operational review → Record TEVV result** or **Record monitoring review**. Example:

~~~json
{
  "schema": "openrmf.observation.v1",
  "source": "Internal evaluation pipeline",
  "run": "validation-024",
  "version": "assistant-2.1",
  "dimension": "robustness",
  "metric": "Accuracy on held-out noisy inputs (%)",
  "result": 93.5
}
~~~

The client accepts up to 8 KiB, exactly those seven fields, a finite numeric result and one of bias, robustness, privacy, security or performance. It does not execute the input or retrieve URLs. **Replace draft with observation** changes only the current form. For TEVV, verify the metric and version, choose the direction of comparison and set the target from your approved plan. Imported data cannot supply the target, an exception, a project identifier or approval. For monitoring, the source, run and result go in the observation note. Add context and explicitly save. An observation does not create an incident automatically. This adapter does not authenticate the source; attach the original report as evidence and verify its provenance separately.

## Local concurrency check

Only on a disposable stack at localhost:15188 or localhost:15189, with capacity for two fresh registrations, run from frontend in PowerShell:

~~~powershell
$env:E2E_BASE_URL='http://localhost:15189'
$env:RMF_LOCAL_LOAD='1'
npx playwright test operational-load.spec.ts --workers=1 --reporter=list
~~~

Two independent browser sessions each register an organization, create a project and record an incident. The check issues 20 paced batches of eight reads (project, operations, dashboard and queue), checks tenant-specific content and prints client-side latency percentiles. Do not disable rate limiting to obtain a passing result. The burst allowance is not sustained throughput. Size production workloads separately.
