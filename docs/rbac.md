# RBAC

RBAC is defined in `backend/internal/auth/rbac.go`. Routes attach action checks with `middleware.RequireAction(action)`.

Legend: `Y` allowed, `-` denied.

| Action | Admin | AI governance manager | Risk analyst | Project owner | Auditor |
| --- | :---: | :---: | :---: | :---: | :---: |
| `profile.read` | Y | Y | Y | Y | Y |
| `profile.edit` | Y | Y | - | - | - |
| `governance.read` | Y | Y | Y | Y | Y |
| `governance.edit` | Y | Y | - | - | - |
| `project.create` | Y | Y | - | - | - |
| `project.edit-own` | Y | Y | - | Y | - |
| `project.read` | Y | Y | Y | Y | Y |
| `risk.create` | Y | Y | Y | - | - |
| `risk.edit` | Y | Y | Y | - | - |
| `risk.read` | Y | Y | Y | Y | Y |
| `measurement.create` | Y | Y | Y | - | - |
| `management.edit` | Y | Y | Y | - | - |
| `management.read` | Y | Y | Y | Y | Y |
| `evidence.upload` | Y | Y | Y | Y | - |
| `evidence.review` | Y | Y | - | - | - |
| `evidence.delete` | Y | Y | - | - | - |
| `evidence.read` | Y | Y | Y | Y | Y |
| `report.create` | Y | Y | - | - | - |
| `report.export` | Y | Y | Y | Y | Y |
| `report.read` | Y | Y | Y | Y | Y |
| `report.generate` | Y | Y | Y | - | - |
| `audit.read` | Y | Y | - | - | Y |
| `dashboard.read` | Y | Y | Y | Y | Y |
| `organization_members.read` | Y | Y | - | - | - |
| `organization_members.manage` | Y | - | - | - | - |

## Role Summary

| Role | Intended access from current implementation |
| --- | --- |
| `admin` | Full access to all actions, including organization member management. |
| `ai_governance_manager` | Broad governance access and read-only visibility into organization members; cannot add, update, or remove members. |
| `risk_analyst` | Read profile/governance/projects, create/edit/read risks, create measurements, edit/read management actions, upload/read evidence, read/export/generate reports, read dashboard. No profile/governance/project create/edit, no audit read. |
| `project_owner` | Read profile/governance/projects/risks/management/evidence/reports/dashboard, edit own projects, upload evidence. No risk edit/create, measurement create, management edit, audit read, report generation. |
| `auditor` | Read-only audit-oriented access: profile/governance/projects/risks/management/evidence/reports/dashboard plus audit logs. No uploads or edits. |

## Route Actions

| Module | Actions used |
| --- | --- |
| Dashboard | `dashboard.read` |
| Profile | `profile.read`, `profile.edit` |
| Governance | `governance.read`, `governance.edit` |
| Projects | `project.read`, `project.create`, `project.edit-own` |
| Map assessments | `project.read`, `project.edit-own`, `risk.create` for generate-risk |
| Risks | `risk.read`, `risk.create`, `risk.edit` |
| Measurements | `risk.read`, `measurement.create`, `risk.edit` |
| Management | `management.read`, `management.edit` |
| Evidences | `evidence.read`, `evidence.upload`, `evidence.review`, `evidence.delete` |
| Reports | `report.read`, `report.generate` |
| Audit | `audit.read` |
| Organization members | `organization_members.read`, `organization_members.manage` |

## Ownership Rules

`project.edit-own` is an action name, but service handlers still enforce project ownership for project owners. Admins and AI governance managers can operate broadly; project owners are constrained to resources they own where the service has ownership checks.

Only admins and AI governance managers approve or reject evidence or trigger manual expiry. Closing an action requires management.edit plus admin status or ownership. Membership administration is restricted to admins. The member directory requires organization_members.read; a role allowed to edit a risk does not automatically gain directory access.

The assignee picker uses risk.read for a limited list of user IDs and display names from the active organization. It never grants directory administration. Dashboard activity also requires audit.read.

## Enterprise workflow

[Operational controls, activation, TEVV, incident response, review deadlines and OIDC](operational-controls.md). Check activation rules before upgrading an existing database.
