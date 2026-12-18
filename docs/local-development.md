# Local development

Start with the [Compose quick start](../README.md). Requirements: Docker Compose with health-check waiting, free ports 5173 (web), 8080 (API) and 5433 (PostgreSQL). Use localhost consistently so cookies match. Compose provisions development settings and named volumes; no production secrets are required for the demo.

## Native builds

- API: Go as specified in [go.mod](../backend/go.mod), PostgreSQL 16 and a writable upload directory. Start the database with `docker compose up -d --wait postgres`. Set DATABASE_URL for that database and JWT_SECRET in your shell using a local secret manager. The Go process reads environment variables, not an implicit dotenv file. From backend run `go run ./cmd/migrate up`, then `go run ./cmd/api`.
- Browser: Node 24 and npm. From frontend run `npm ci` and `npm run dev`. Stop the Compose frontend first if it owns port 5173. For the same-origin Vite proxy use VITE_API_BASE_URL=/api/v1. Keep the runner config loader.
- Checks: see [Contributing](../CONTRIBUTING.md). Run tests without an externally overridden VITE_API_BASE_URL. For a native versioned API build use the linker flag described in [releases](releases.md).

## Integration and browser checks

Only use a throwaway database. Auth integration tests delete fixtures by reserved names. Set DATABASE_URL explicitly, migrate the isolated database and run `go test -tags integration ./internal/auth ./internal/evidences` from backend. Never use customer data.

The supplied override isolates volumes, images and network. It needs Compose with !override support. Verify ports 8080 and 5173 and the configured subnet are free. From the repository root in PowerShell:

~~~powershell
function dc { docker compose -p rmfpreview -f docker-compose.yml -f compose.check.yml @args }
dc up -d --wait postgres
dc build
dc run --rm --no-deps --entrypoint /migrate backend up
dc up -d backend frontend
dc exec -T frontend nginx -t
Push-Location frontend
npm ci
npx playwright install chromium
Pop-Location
~~~

Browser tests create a workspace per case. Registration has a burst of three per IP. Run the following batches only on your isolated instance, waiting for health after restart; never relax production limits. Avoid raw traces, logs and saved browser state in public artifacts.

~~~powershell
foreach ($pattern in 'evidence center|dashboard flags','revoking sessions|manage flow|onboarding completes','project lifecycle') {
  dc restart backend
  Start-Sleep 3
  dc exec -T frontend nginx -s reload
  Invoke-RestMethod http://localhost:5173/api/v1/health -ErrorAction Stop
  Push-Location frontend
  try {
    npx playwright test -g $pattern --workers=1
    if ($LASTEXITCODE) { throw "Browser checks failed" }
  } finally { Pop-Location }
}
dc down
~~~

## Troubleshooting

| Symptom | First check |
| --- | --- |
| API 503 or missing relation | Check database health, migration version and selected database. Do not force a dirty migration. |
| 401 after signing in | Check cookie origin, clock, HTTPS settings and whether sessions were revoked. |
| 403 on writes | Check active membership, role, CSRF header and cookie. Do not disable CSRF. |
| 429 during setup | Wait for the indicated retry interval; ensure the proxy is reporting the actual client address. |
| 413 on upload | Check both the proxy body limit and the application limit, allowing multipart overhead. |
| Nginx 502 after container recreation | Check backend health and reload the isolated proxy so it resolves the current backend. |
| Empty owner dropdown | Check member-directory permission; not all roles can list members. |
