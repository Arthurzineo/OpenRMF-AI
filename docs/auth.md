# Auth And API Security

OpenRMF AI uses JWT authentication with browser sessions stored in an `httpOnly` cookie plus organization-scoped authorization. Authentication identifies a user; `X-Organization-ID` selects the tenant context; RBAC checks whether the member role can perform a specific action. The API still accepts `Authorization: Bearer` as a compatibility fallback for non-browser clients and tests.

## Auth Flow

```mermaid
sequenceDiagram
  participant Client
  participant API
  participant Users
  participant Orgs
  participant JWT

  Client->>API: GET /api/v1/auth/csrf
  API-->>Client: openrmf_csrf cookie
  Client->>API: POST /api/v1/auth/register or /auth/login + X-CSRF-Token
  API->>Users: validate email/password and user state
  API->>Orgs: load organization memberships
  API->>JWT: sign user id as JWT subject
  API-->>Client: openrmf_session httpOnly cookie, refreshed openrmf_csrf cookie, user, organizations

  Client->>API: Protected request
  Client->>API: Cookie: openrmf_session
  Client->>API: X-Organization-ID: <org uuid>
  Client->>API: X-CSRF-Token for POST/PUT/PATCH/DELETE
  API->>JWT: parse and validate token
  API->>Orgs: verify user membership in organization
  API->>API: check role action permission
  API-->>Client: resource or standard error envelope
```

## JWT

Protected requests verify the active account and session version in the database. Logout clears cookies; logout-all invalidates old sessions across instances. Optional verification checks ownership of an email address without restricting registration. See [account endpoints](api.md).

- Issuer is `internal/auth.Issuer`.
- Signing method is HS256.
- Subject is the user UUID.
- Expiration comes from `JWT_EXPIRES_IN` in seconds.
- `JWT_SECRET` is required at startup; production rejects the development placeholder and values under 32 bytes.

Browser clients send the JWT automatically in the `openrmf_session` cookie. Non-browser clients may still send:

```http
Authorization: Bearer <token>
```

Token failures return:

| Failure | Status | Code |
| --- | ---: | --- |
| Missing malformed cookie/header | 401 | `UNAUTHORIZED` |
| Invalid signature/token | 401 | `UNAUTHORIZED` |
| Expired token | 401 | `TOKEN_EXPIRED` |

## Multi-Tenancy

Organization-scoped routes require:

```http
X-Organization-ID: <organization uuid>
```

The organization middleware:

1. Requires a valid JWT user id.
2. Requires a valid UUID in `X-Organization-ID`.
3. Loads membership for `(organization_id, user_id)`.
4. Stores organization id and role in request context.
5. Rejects cross-tenant access with `403 FORBIDDEN`.

Most repository methods also include `organization_id` in SQL filters, so authorization and storage scoping both enforce tenant boundaries.

## RBAC

RBAC actions live in `internal/auth/rbac.go`; middleware calls `auth.CanDo(role, action)`.

Roles:

- `admin`
- `ai_governance_manager`
- `risk_analyst`
- `project_owner`
- `auditor`

See [rbac.md](./rbac.md) for the complete matrix.

## Rate Limiting

Rate limits are in-memory per API process.

| Scope | Key function | Limit |
| --- | --- | --- |
| `POST /api/v1/auth/login` | Peer IP; forwarding headers only for trusted proxies | 5 requests per minute |
| `POST /api/v1/auth/register` | Peer IP; forwarding headers only for trusted proxies | 3 requests per hour |
| Authenticated protected routes | JWT user id, falling back to client IP | 60 requests per minute |

Exceeded limits return:

```http
429 Too Many Requests
Retry-After: <seconds>
```

```json
{
  "error": {
    "code": "RATE_LIMITED",
    "message": "rate limit exceeded"
  }
}
```

## CORS

Allowed browser origins are configured through `CORS_ALLOWED_ORIGINS` as a comma-separated list.

Development defaults are enabled only when `APP_ENV=development` and `CORS_ALLOWED_ORIGINS` is empty:

- `http://localhost:3000`
- `http://localhost:5173`
- `http://127.0.0.1:5173`

Credentialed CORS requires explicit origins. `CORS_ALLOWED_ORIGINS=*` is rejected in every environment.

Browser clients use cookie-backed auth. Before the first mutating request, the frontend obtains a double-submit CSRF cookie from `GET /auth/csrf`; mutating requests then send the same value in `X-CSRF-Token`.

## Security Headers

Every response includes:

- `X-Content-Type-Options: nosniff`
- `Referrer-Policy: strict-origin-when-cross-origin`
- `Content-Security-Policy: default-src 'none'; frame-ancestors 'none'; base-uri 'none'`

Production responses also include:

- `Strict-Transport-Security: max-age=31536000; includeSubDomains`

## Sensitive Logging

- Request logs include method, path, status, bytes, duration, request id, user id, organization id, and role.
- Request logs do not include request bodies or authorization headers.
- Panic logs record the panic type, not the panic value.
- Audit log JSON payloads remove keys containing `password`, `token`, `jwt`, or `authorization` recursively before persistence.

## Enterprise workflow

[Operational controls, activation, TEVV, incident response, review deadlines and OIDC](operational-controls.md). Check activation rules before upgrading an existing database.
