# OpenRMF AI API

Go HTTP service backed by PostgreSQL. The [repository quick start](../README.md) runs the whole stack. The API entry point is cmd/api; the migration command is cmd/migrate. Feature packages under internal separate HTTP handlers, domain logic and persistence.

Use the Go toolchain declared by [go.mod](go.mod). Configure DATABASE_URL and JWT_SECRET outside the repository, then run from this directory:

~~~sh
go run ./cmd/migrate up
go run ./cmd/migrate version
go run ./cmd/api
~~~

For an existing database, confirm [schema compatibility](../docs/releases.md) before migrating. Check /health locally. Build, vet and test with `go build ./... && go vet ./... && go test ./...`. Integration tests need a disposable database; [follow the isolation procedure](../docs/local-development.md).

Read the [API guide](../docs/api.md), [role matrix](../docs/rbac.md), [security policy](../SECURITY.md) and [operations guide](../docs/operations.md). Keep new queries scoped by organization and enforce authorization on the server, not just in the UI.
