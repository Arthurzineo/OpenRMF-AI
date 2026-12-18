# API

The Go backend exposes HTTP routes under `/api/v1`. Responses are normally JSON. Downloads, Markdown and no-content responses are exceptions. Browser sessions use an `httpOnly` JWT cookie; most routes also require an organization context header. Bearer JWT remains accepted as an API compatibility fallback.

## Base URLs

- Docker frontend proxy: `/api/v1`
- Local backend: `http://localhost:8080/api/v1`
- Health checks:
  - `GET /health`
  - `GET /api/v1/health`

## Authentication

Browser clients authenticate through cookies set by `POST /auth/login` or `POST /auth/register`:

```http
Cookie: openrmf_session=<jwt>
```

Before mutating requests, browser clients obtain a double-submit CSRF cookie from `GET /auth/csrf` and send:

```http
X-CSRF-Token: <openrmf_csrf cookie value>
```

Non-browser clients may use the compatibility header:

```http
Authorization: Bearer <jwt>
```

Organization-scoped routes also require:

```http
X-Organization-ID: <organization uuid>
```

## Success Envelope

Most API responses use:

```json
{
  "data": {},
  "meta": {}
}
```

List endpoints include pagination metadata when applicable:

```json
{
  "data": [],
  "meta": {
    "page": 1,
    "page_size": 20,
    "total": 42,
    "total_pages": 3
  }
}
```

`GET /dashboard/summary` intentionally returns a root object without the `{data}` envelope.

## Error Envelope

Errors use:

```json
{
  "error": {
    "code": "VALIDATION_ERROR",
    "message": "invalid request body",
    "details": {
      "field": ["message"]
    }
  }
}
```

Standard codes from `internal/server/errors.go`:

| Code | HTTP status | Meaning |
| --- | ---: | --- |
| `VALIDATION_ERROR` | 400 or 422 | Bad JSON, invalid query parameters, invalid request semantics. Bad JSON uses 400; semantic validation usually uses 422. |
| `UNAUTHORIZED` | 401 | Missing or invalid credentials/token. |
| `TOKEN_EXPIRED` | 401 | JWT is expired. |
| `FORBIDDEN` | 403 | Valid identity but missing organization membership or action permission. |
| `NOT_FOUND` | 404 | Resource or route not found. |
| `METHOD_NOT_ALLOWED` | 405 | Route exists but method is not allowed. |
| `CONFLICT` | 409 | Unique constraint or business conflict. |
| `RATE_LIMITED` | 429 | Rate limit exceeded. |
| `NOT_IMPLEMENTED` | 501 | Reserved for future capabilities. |
| `INTERNAL_ERROR` | 500 | Unexpected server error or degraded health. |

Some domain handlers also emit specific validation-like codes such as `invalid_status_transition`, `invalid_review_status_transition`, `BAD_REQUEST`, `UNSUPPORTED_MEDIA_TYPE`, and `FILE_TOO_LARGE`.

## Pagination And Sorting

List endpoints accept:

| Query | Default | Rule |
| --- | --- | --- |
| `page` | `1` | Integer `>= 1`. |
| `page_size` | `20` | Integer `>= 1`, capped at `100`. |
| `sort` | endpoint-specific | Must be in the endpoint allowlist. |
| `order` | `desc` | `asc` or `desc`. |

Implemented list endpoints using this pattern include profile items, governance items, projects, risks, management actions, evidences, reports, and audit logs.

## Public Auth

| Method | Path | Description | Rate limit |
| --- | --- | --- | --- |
| `POST` | `/auth/register` | Create user, organization, admin membership, default profile and session cookies. | 3/hour per client IP |
| `POST` | `/auth/login` | Authenticate user and return JWT plus organizations. | 5/minute per client IP |
| `GET` | `/auth/csrf` | Set the CSRF cookie. | — |
| `POST` | `/auth/logout` | Clear browser session cookies; send CSRF when signed in. | — |

## Authenticated account

| Method | Path | Action | Description |
| --- | --- | --- | --- |
| `GET` | `/auth/me` | Authenticated | Current user and organization memberships. |
| `POST` | `/auth/logout-all` | Authenticated | Revoke all sessions for this user and clear cookies. |
| `POST` | `/auth/verification/send` | Authenticated | Optional SMTP; at most once per minute. |
| `POST` | `/auth/verification/confirm` | Authenticated | Submit a JSON object with the single-use code field within 15 minutes. |

Authenticated API routes also have an in-memory per-user rate limit of 60 requests/minute.

## Organization Members

Mounted at `/organization`; requires JWT and valid `X-Organization-ID`.

| Method | Path | Description |
| --- | --- | --- |
| `GET` | `/organization/assignees` | Active organization only; risk.read. Returns user_id and name, never email or role. |
| `GET` | `/organization/members` | List organization members. |
| `POST` | `/organization/members` | Add existing account or provision a new member; no invitation email. |
| `PATCH` | `/organization/members/{user_id}` | Update a member role. |
| `DELETE` | `/organization/members/{user_id}` | Remove a member. |

## Dashboard

Dashboard links apply alert=reviews_due on /governance/items, alert=above_limit on /risks or alert=expiring_evidence on /evidences. These filters run before pagination. Recent activity is empty without audit.read.

The summary includes alerts: expiring_evidence, reviews_due, severity_limit and above_limit. A zero limit disables comparison. Counts are scoped to the active organization.

| Method | Path | Action | Description |
| --- | --- | --- | --- |
| `GET` | `/dashboard/summary` | `dashboard.read` | Aggregate projects, risks, profile, evidences, and recent activity. |

## Organizational Profile

| Method | Path | Action | Description |
| --- | --- | --- | --- |
| `GET` | `/profile/current` | `profile.read` | Profile items grouped by function for current state. |
| `GET` | `/profile/target` | `profile.read` | Profile items grouped by function for target state. |
| `GET` | `/profile/gaps?function=&gap_label=` | `profile.read` | Gap analysis and counts. |
| `GET` | `/profile/summary` | `profile.read` | Maturity averages and gap counts. |
| `GET` | `/profile/items` | `profile.read` | Paginated profile items. Filters: `function`, `status`, `priority`. Sorts: `created_at`, `updated_at`, `function`, `title`, `priority`, `status`. |
| `GET` | `/profile/items/{id}` | `profile.read` | Get profile item. |
| `POST` | `/profile/items` | `profile.edit` | Create profile item. |
| `PUT` | `/profile/items/{id}` | `profile.edit` | Update profile item. |
| `POST` | `/profile/items/{id}/clear-plan` | `profile.edit` | Clear owner, due date, priority, notes, and reset status. |
| `DELETE` | `/profile/items/{id}` | `profile.edit` | Delete profile item. |

## Governance

Set type=risk_appetite and integer severity_limit 1–25 to configure an optional limit. Zero clears the limit. Changing the item type clears it too.

| Method | Path | Action | Description |
| --- | --- | --- | --- |
| `GET` | `/governance/items?type=&status=` | `governance.read` | Paginated governance items. |
| `GET` | `/governance/items/{id}` | `governance.read` | Get governance item. |
| `POST` | `/governance/items` | `governance.edit` | Create governance item. |
| `PUT` | `/governance/items/{id}` | `governance.edit` | Update governance item. |
| `DELETE` | `/governance/items/{id}` | `governance.edit` | Delete governance item. |

## Projects

| Method | Path | Action | Description |
| --- | --- | --- | --- |
| `GET` | `/projects?ai_type=&status=&criticality=&owner_user_id=&environment=&provider=` | `project.read` | Paginated AI projects. Provider is a case-insensitive literal substring. Sorts: `created_at`, `name`, `criticality`. |
| `GET` | `/projects/{id}/summary` | `project.read` | Project risk/action/map summary. |
| `GET` | `/projects/{id}` | `project.read` | Get project. |
| `POST` | `/projects` | `project.create` | Create project. |
| `PUT` | `/projects/{id}` | `project.edit-own` | Update project and draft retirement plan; direct transition to `retired` is rejected. Project owners are constrained to their own project. |
| `POST` | `/projects/{id}/retirement/approve` | `governance.edit` | Admin/GG formally approves a complete retirement plan for a production/suspended project. Returns project. |
| `POST` | `/projects/{id}/retirement/execute` | `governance.edit` | Admin/GG attests execution and atomically changes status to `retired` after approval. Returns project. |
| `DELETE` | `/projects/{id}` | `project.edit-own` | Delete a non-active, non-retired project; production, suspended, and retired records return `409` to prevent bypass of retirement/retention. Owners are constrained to their own project. |
| `GET` | `/projects/{id}/suppliers?page=&page_size=` | `project.read` | Paginated, tenant-scoped inventory of active and ended external suppliers. |
| `POST` | `/projects/{id}/suppliers` | `project.edit-own` | Add supplier to a non-retired project; owner/admin/GG only. |
| `PUT` | `/projects/{id}/suppliers/{supplierID}` | `project.edit-own` | Edit active supplier or end it with an exit plan; ended records are immutable. |

Retirement response fields include `retirement_approved_by/at` and
`retirement_executed_by/at`. Editing the plan or material project context
(including supplier, purpose, owner, environment, or status) invalidates
approval; an
executed plan cannot be edited. Approval and execution produce transactionally
committed audit events. Incomplete, repeated, or out-of-order transitions return
`409`; forbidden roles return `403`; foreign organization IDs return `404`.
Active suppliers block retirement execution with `409` until their relationships
are ended. Supplier writes invalidate an existing retirement approval, so the
plan must be reapproved afterward. Supplier payloads require `name`, `component`,
`purpose`, `data_access` (`none`, `metadata`, `personal`, `sensitive`) and
`criticality` (`low`, `medium`, `high`, `critical`). High/critical suppliers
require a nonblank `contingency_plan`; ending one requires a nonblank `exit_plan`.
Supplier records are not hard-deleted through the API, and their create/update
audit entries commit in the same transaction as the mutation. A project deleted
while still eligible for deletion cascades its supplier records; production,
suspended, and retired projects cannot be deleted through this endpoint.
Historical `retired` rows without these attestations remain legacy-unverified
until explicitly reconciled; the migration does not fabricate approval.

## Map Assessments

| Method | Path | Action | Description |
| --- | --- | --- | --- |
| `GET` | `/projects/{projectID}/map` | `project.read` | Get active map assessment for project. |
| `POST` | `/projects/{projectID}/map` | `project.edit-own` | Create map assessment for project. |
| `GET` | `/map-assessments/{id}` | `project.read` | Get map assessment. |
| `PUT` | `/map-assessments/{id}` | `project.edit-own` | Update map assessment. |
| `DELETE` | `/map-assessments/{id}` | `project.edit-own` | Delete map assessment. |
| `POST` | `/map-assessments/{id}/generate-risk` | `risk.create` | Create risk from map assessment. |

The Map payload and response include optional `expected_benefits` (a proposed
benefit, not a verified result) and `non_ai_alternatives` (alternatives
considered). Both are stored per organization/project, shown in the project Map
form, and included in the AI project report. They do not by themselves approve
deployment or establish NIST conformity.

## Risks

| Method | Path | Action | Description |
| --- | --- | --- | --- |
| `GET` | `/risks?severity=&status=&category=&project_id=&owner_user_id=` | `risk.read` | Paginated risks. `severity` can repeat. Sorts: `created_at`, `updated_at`, `severity`, `title`. |
| `POST` | `/risks` | `risk.create` | Create risk. |
| `GET` | `/risks/{id}` | `risk.read` | Get risk. |
| `PUT` | `/risks/{id}` | `risk.edit` | Update risk. |
| `DELETE` | `/risks/{id}` | `risk.edit` | Delete risk; project owners are constrained by ownership rules. |
| `GET` | `/projects/{project_id}/risks` | `risk.read` | Paginated risks scoped to a project. |

## Measurements

| Method | Path | Action | Description |
| --- | --- | --- | --- |
| `GET` | `/risks/{risk_id}/measurements` | `risk.read` | List measurements for a risk. |
| `POST` | `/risks/{risk_id}/measurements` | `measurement.create` | Create measurement and update risk scores. |
| `GET` | `/measurements/{id}` | `risk.read` | Get measurement. |
| `PUT` | `/measurements/{id}` | `risk.edit` | Update measurement. |
| `DELETE` | `/measurements/{id}` | `risk.edit` | Delete measurement and recompute risk scores. |

## Management

Create actions with one target (risk_id or profile_item_id) and initial status new, under_review or plan_defined. Other states require a valid transition. Closing also requires admin or action ownership with management.edit.

| Method | Path | Action | Description |
| --- | --- | --- | --- |
| `GET` | `/management/kanban?owner_user_id=&risk_id=&priority=` | `management.read` | Actions grouped into kanban status buckets. |
| `GET` | `/management/actions?status=&owner_user_id=&priority=&risk_id=&profile_item_id=` | `management.read` | Paginated actions. Sorts: `created_at`, `updated_at`, `due_date`, `priority`, `status`, `title`. |
| `POST` | `/management/actions` | `management.edit` | Create action. |
| `GET` | `/management/actions/{id}` | `management.read` | Get action. |
| `PUT` | `/management/actions/{id}` | `management.edit` | Update action and enforce status transitions. |
| `DELETE` | `/management/actions/{id}` | `management.edit` | Delete action. |
| `GET` | `/risks/{risk_id}/actions` | `management.read` | Paginated actions for a risk. |
| `GET` | `/profile/items/{profile_item_id}/actions` | `management.read` | Paginated actions for a profile item. |

## Evidences

Optional valid_until controls expiry of approved items. POST /evidences/expire runs expiry for the active organization (admin or AI governance manager). Only those roles approve or reject evidence. related_entity_name is optional.

| Method | Path | Action | Description |
| --- | --- | --- | --- |
| `GET` | `/evidences?evidence_type=&review_status=&related_entity_type=` | `evidence.read` | Paginated evidences. |
| `GET` | `/evidences/related/{entity_type}/{entity_id}` | `evidence.read` | Evidences linked to one entity. |
| `GET` | `/evidences/{id}` | `evidence.read` | Get evidence metadata. |
| `GET` | `/evidences/{id}/download` | `evidence.read` | Download local file evidence. |
| `POST` | `/evidences` | `evidence.upload` | Create multipart file evidence or JSON URL evidence. |
| `PUT` | `/evidences/{id}` | `evidence.review` | Update review status. |
| `DELETE` | `/evidences/{id}` | `evidence.delete` | Delete evidence. |

The default maximum file size is 10 MiB. Send the multipart field file plus related_entity_type, related_entity_id, evidence_type and name. Use a date in YYYY-MM-DD for valid_until. For a URL use JSON with the same metadata and url instead of file. A newly submitted item starts pending; review it with PUT and the review_status field. The file download returns binary content, not a JSON envelope.

## Reports

A risk_treatment_plan snapshot selects treatment_planned, in_treatment, accepted, mitigated, monitoring and closed risks. Action state alone does not determine inclusion. Generate again after updates. PDF is a browser print operation, not a server endpoint.

| Method | Path | Action | Description |
| --- | --- | --- | --- |
| `GET` | `/reports?type=` | `report.read` | Paginated reports. |
| `POST` | `/reports/generate` | `report.generate` | Generate and persist a report. |
| `GET` | `/reports/{id}` | `report.read` | Report detail. |
| `GET` | `/reports/{id}/export/json` | `report.read` | Export report JSON. |
| `GET` | `/reports/{id}/export/markdown` | `report.read` | Export report Markdown. |

`POST /reports/generate` returns `409 CONFLICT` when source completeness cannot
be guaranteed. Risk Register, Risk Treatment Plan, AI Project and Pending
Evidence use tenant-scoped, bounded PostgreSQL snapshots. They limit each
source collection to 50,000 rows and source JSON to 16 MiB; AI Project limits
risks, actions and evidence separately, and Pending Evidence limits profile
items and evidence. Larger reports are not partially saved; a 409 is not an
export job. Other builders may still have different limits.

## Audit

| Method | Path | Action | Description |
| --- | --- | --- | --- |
| `GET` | `/audit/logs?entity_type=&entity_id=&user_id=&action=&from=&to=` | `audit.read` | Paginated audit logs. Sorts: `created_at`, `action`, `entity_type`. |

## Enterprise workflow

[Operational controls, activation, TEVV, incident response, review deadlines and OIDC](operational-controls.md). Check activation rules before upgrading an existing database.
