# Architecture

OpenRMF AI is a monorepo with a Go API, PostgreSQL database, and Vite frontend served by NGINX in Docker Compose.

## Runtime Blocks

```mermaid
flowchart LR
  Browser[Browser] -->|http://localhost:5173| Frontend[frontend container\nNGINX + static Vite dist]
  Frontend -->|/api/* reverse proxy| Backend[backend container\nGo HTTP API]
  Browser -->|direct API during dev| Backend
  Backend -->|pgx pool| Postgres[(PostgreSQL 16)]
  Backend -->|local files| Uploads[UPLOAD_DIR]
```

## Backend Request Flow

```mermaid
flowchart TD
  R[HTTP request] --> Chi[chi router]
  Chi --> RequestID[request id]
  RequestID --> Logger[request logger]
  Logger --> Recoverer[panic recoverer]
  Recoverer --> Security[security headers + CORS + timeout]
  Security --> JWT[JWT middleware]
  JWT --> Org[organization membership middleware]
  Org --> RBAC[RequireAction middleware]
  RBAC --> Handler[handler]
  Handler --> Service[service]
  Service --> Repository[repository]
  Repository --> DB[(PostgreSQL)]
  Service --> Audit[audit recorder]
```

## Package Responsibilities

| Package | Responsibility |
| --- | --- |
| `cmd/api` | Composition root: config, logger, database pool, repositories, services, handlers, route mounting, rate limiters, graceful shutdown. |
| `cmd/migrate` | Applies, rolls back, and reports database migration version. |
| `cmd/seed` | Seeds initial profile data for an organization. |
| `internal/config` | Environment loading and validation. |
| `internal/database` | PostgreSQL pool and migration runner. |
| `internal/server` | HTTP server construction, response envelopes, error codes, pagination helpers, health, CORS, security headers, request logging, recoverer. |
| `internal/middleware` | JWT middleware, organization middleware, RBAC middleware, rate limiting. |
| `internal/auth` | Login/register service, JWT issuer/parser, RBAC role/action definitions, auth handlers/responses. |
| `internal/users` | User repository/service, email/password normalization, password hashing/checking. |
| `internal/organizations` | Organization and membership repository/service/handlers. |
| `internal/organizational_profile` | NIST profile items, current/target/gap/summary logic, default profile seed data. |
| `internal/governance` | Governance item CRUD and review-date logic. |
| `internal/projects` | AI project inventory, filters, ownership rules, project summary. |
| `internal/map_assessments` | MAP assessments per project and generate-risk flow. |
| `internal/risks` | Risk register, severity calculation, filters, status/treatment fields. |
| `internal/measurements` | Risk measurement CRUD and inherent/residual score recomputation. |
| `internal/management` | Treatment actions, kanban board, status transitions, risk/profile action views. |
| `internal/evidences` | Evidence upload/URL records, storage safety, related-entity checks, review flow. |
| `internal/audit` | Audit model, repository, recorder, recent activity, log scrubbing. |
| `internal/reports` | Report generation service, persistence, export handlers. |
| `internal/reports/builders` | Report content builders for profile, project, risks, treatment, evidence. |
| `internal/dashboard` | Dashboard summary aggregation across projects, risks, profile, evidences, audit. |
| `internal/validate` | Shared input validators for email, password, UUID, enums, maturity, impact/probability. |

## Design Decisions

- Monolith API with package-per-domain boundaries: handlers decode HTTP, services enforce business rules, repositories own SQL.
- All tenant-owned data is scoped by `organization_id`.
- RBAC is action based and centralized in `internal/auth/rbac.go`.
- HTTP responses use a stable success envelope and error envelope.
- Pagination is standardized with `page`, `page_size`, `sort`, and `order`.
- CORS allowed origins are explicit outside development.
- Rate limiting is process-local and suitable for single-process/dev deployments; distributed deployments need shared rate-limit state.
- Audit is best-effort: recorder failures are logged to stderr and do not fail the primary operation.
- Audit old/new JSON values are scrubbed for password/token/JWT/authorization keys before persistence.
- Frontend Docker image is static NGINX; `/api/` is reverse-proxied to the backend container.

## Frontend Shape

```mermaid
flowchart TD
  App[Vite React app] --> Router[React Router]
  Router --> Pages[Feature pages]
  Pages --> API[API client]
  API --> Proxy[/api/v1 via Vite dev proxy or NGINX]
  App --> AuthContext[Auth context]
  App --> OrgContext[Organization context]
  Pages --> DesignSystem[CSS/design system components]
```

The live application is in `frontend/src`. Archived wireframes are not runtime dependencies or part of the source archive.
