# Database

The backend uses PostgreSQL 16 and migrations in `backend/migrations`. UUID primary keys are generated with `pgcrypto` (`gen_random_uuid()`).

## ER Diagram

```mermaid
erDiagram
  users ||--o{ organization_members : member
  organizations ||--o{ organization_members : has
  organizations ||--o{ profile_items : owns
  organizations ||--o{ governance_items : owns
  organizations ||--o{ ai_projects : owns
  organizations ||--o{ map_assessments : owns
  organizations ||--o{ risks : owns
  organizations ||--o{ risk_measurements : owns
  organizations ||--o{ management_actions : owns
  organizations ||--o{ evidences : owns
  organizations ||--o{ audit_logs : owns
  organizations ||--o{ reports : owns

  users ||--o{ ai_projects : owner
  users ||--o{ risks : owner
  users ||--o{ profile_items : owner
  users ||--o{ governance_items : owner
  users ||--o{ management_actions : owner
  users ||--o{ risk_measurements : measured_by
  users ||--o{ evidences : uploaded_or_reviewed_by
  users ||--o{ reports : generated_by
  users ||--o{ audit_logs : actor

  ai_projects ||--o{ map_assessments : has
  ai_projects ||--o{ risks : has
  map_assessments ||--o{ risks : generates
  risks ||--o{ risk_measurements : measured_by
  risks ||--o{ management_actions : treated_by
  profile_items ||--o{ management_actions : treated_by
```

`evidences.related_entity_type` and `evidences.related_entity_id` implement a polymorphic link to profile items, governance items, projects, map assessments, risks, measurements, management actions, or reports.

## Tables

| Table | Purpose |
| --- | --- |
| `users` | Global user identities. Stores `name`, unique `email`, `password_hash`, active flag, timestamps. |
| `organizations` | Tenant boundary. Stores organization name, optional slug/description, timestamps. |
| `organization_members` | User membership and role per organization. Enforces unique `(organization_id, user_id)`. |
| `profile_items` | NIST AI RMF profile rows by function (`govern`, `map`, `measure`, `manage`), current/target levels, plan fields, owner, due date, status, evidence requirement, plan notes. |
| `governance_items` | Governance controls such as policy, roles, risk appetite, approval criteria, review frequency, documentation requirements, incident response criteria. |
| `ai_projects` | AI system inventory: owner, type, provider/model, purpose, data descriptions, environment, status, criticality. |
| `map_assessments` | MAP context per project: purpose, context of use, affected users, stakeholders, data, dependencies, vendors, misuse scenarios, impacts, oversight, status. |
| `risks` | Risk register linked to organization, optional project/map assessment, impact/probability/severity, owner, status, treatment decision. |
| `risk_measurements` | Inherent and residual measurement records for a risk, confidence/detectability, controls, notes, measured_by. |
| `management_actions` | Treatment actions linked to either a risk or a profile item. Enforces XOR target constraint. Tracks owner, due date, priority, status, expected evidence, residual notes. |
| `evidences` | File or URL evidence linked polymorphically to domain entities. Tracks review status and uploaded/reviewed users. |
| `audit_logs` | Audit trail with action, entity type/id, old/new JSON values, metadata, actor, timestamp. The remaining recorder scrubs known secret keys; transactional triggers use explicit minimal projections. Neither mechanism replaces a retention/privacy review. |
| `reports` | Generated reports with type, name, parameters, JSON content, generator, timestamps. |

## Key Constraints

- Tenant scoping: domain tables carry `organization_id` with `ON DELETE CASCADE`.
- `organization_members.role` is constrained to `admin`, `ai_governance_manager`, `risk_analyst`, `project_owner`, `auditor`.
- Maturity levels are constrained to `0..5`.
- Impact/probability values are constrained to `1..5`; severity scores to `1..25`.
- `management_actions_target_xor_check` requires exactly one of `risk_id` or `profile_item_id`.
- `evidences_file_or_url_check` requires either `file_path` or `url`.
- Enum-like fields are enforced with CHECK constraints and mirrored in Go validation.

## Indexes

| Index | Table | Columns / predicate | Purpose |
| --- | --- | --- | --- |
| `idx_users_email_lower` | `users` | `lower(email)` | Case-insensitive email lookup support. |
| `idx_org_members_user` | `organization_members` | `user_id` | User membership lookup for auth/me and org access. |
| `idx_profile_items_org_function` | `profile_items` | `(organization_id, function)` | Profile grouping/filtering. |
| `idx_governance_org_type` | `governance_items` | `(organization_id, type)` | Governance type filtering. |
| `idx_ai_projects_org_status` | `ai_projects` | `(organization_id, status)` | Project status filtering. |
| `idx_ai_projects_org_criticality` | `ai_projects` | `(organization_id, criticality)` | Project criticality filtering. |
| `idx_map_assessments_org_project_status` | `map_assessments` | `(organization_id, project_id, status)` | Active assessment lookup per project. |
| `idx_risks_org_status` | `risks` | `(organization_id, status)` | Risk status filtering. |
| `idx_risks_org_severity` | `risks` | `(organization_id, severity DESC)` | Severity filters/sorts. |
| `idx_risks_project` | `risks` | `project_id` | Project risk lookup. |
| `idx_risk_measurements_risk_created` | `risk_measurements` | `(risk_id, created_at DESC)` | Latest/list measurements by risk. |
| `idx_management_actions_org_status` | `management_actions` | `(organization_id, status)` | Kanban/status filtering. |
| `idx_evidences_org_related` | `evidences` | `(organization_id, related_entity_type, related_entity_id)` | Evidence lookup by linked entity. |
| `idx_audit_logs_org_created` | `audit_logs` | `(organization_id, created_at DESC)` | Audit list/recent activity. |
| `idx_audit_logs_entity` | `audit_logs` | `(entity_type, entity_id)` | Entity audit lookup. |
| `idx_reports_org_generated` | `reports` | `(organization_id, generated_at DESC)` | Report list ordering. |
| `idx_ai_projects_org_status_created` | `ai_projects` | `(organization_id, status, created_at DESC, id DESC)` | Hot endpoint `GET /projects?status=in_production`. Added in migration 0017. |
| `idx_risks_org_critical_created` | `risks` | `(organization_id, created_at DESC, id DESC) WHERE severity BETWEEN 17 AND 25` | Hot endpoint `GET /risks?severity=critical`. Added in migration 0017. |
| `idx_management_actions_org_created` | `management_actions` | `(organization_id, created_at DESC, id DESC)` | Hot endpoint `GET /management/kanban`. Added in migration 0017. |
| `idx_management_actions_org_open_due` | `management_actions` | `(organization_id, due_date) WHERE status <> 'closed'` | Overdue action stats. Added in migration 0017. |
| `idx_management_actions_org_risk_latest` | `management_actions` | `(organization_id, risk_id, created_at DESC, id DESC)` | Tenant-scoped treatment-plan action lookup. Added in migration 0032. |
| `idx_profile_items_org_summary` | `profile_items` | `(organization_id, function) INCLUDE (current_level, target_level) WHERE status IS DISTINCT FROM 'not_applicable'` | Aggregated `GET /profile/summary`. Added in migration 0017. |
| `idx_evidences_org_review_status` | `evidences` | `(organization_id, review_status)` | Evidence stats and review-status filtering. Added in migration 0017. |

## Migration Notes

- Migration `0001` enables `pgcrypto`.
- Migrations `0002` through `0015` create the main domain tables.
- Migration `0016` adds `profile_items.plan_notes`.
- Migration `0017` adds hot-path performance indexes.
- Migration 0018 adds evidence validity. 0035 adds the optional severity limit for governance policies. 0036 stores session version, verification timestamp and a single-use code digest and issue time.
- Check [upgrade compatibility](releases.md) before reusing an existing database.
- Migration `0032` adds the treatment-plan action index. Its ordinary `CREATE INDEX` can lock writes on a populated table; plan the production migration window after measuring duration and rollback in staging.
- Migration `0033` adds transactional audit triggers for management-action creation, meaningful updates, status changes and deletion. Audit rows contain status and changed field **names**, not action titles/descriptions/notes. Authenticated API writes set the actor only within the database transaction. A failed audit insert rolls back the action mutation; organization hard-delete remains an exceptional case needing a platform tombstone.

## Enterprise workflow

[Operational controls, activation, TEVV, incident response, review deadlines and OIDC](operational-controls.md). Check activation rules before upgrading an existing database.
