# Contributing

Start with the [developer setup](docs/local-development.md) and [architecture](docs/architecture.md). For a new feature, open an issue with the actor, expected workflow and acceptance criteria. For a suspected vulnerability, **do not open a public issue**; follow [SECURITY.md](SECURITY.md).

1. Branch from the current default branch (`master`), for example `fix/report-preview`. Keep changes small. Use descriptive commits such as `fix(reports): keep the selected preview in sync`.
2. Reproduce a defect with a regression test. Keep tenant filtering in repositories, role checks on the server, cookie/CSRF handling in the shared client and translations consistent with the UI. Test a denied role and a second organization where applicable.
3. Use paired sequential migrations. Check pending work for duplicate numbers. Never rewrite an applied migration. Explain compatibility, data loss and rollback. Do not commit local environments, traces, exports, generated builds or private data.
4. Run the checks below. Include exact results, limitations and sanitized screenshots for UI changes. Update the relevant public guide and the Unreleased section of the changelog.
5. Open a pull request describing scope, risks and validation. Request review before merging. Contributions must be yours to contribute under the [project license](LICENSE).

~~~sh
cd backend
go build ./... && go vet ./... && go test ./...
cd ../frontend
npm ci
npx tsc --noEmit && npm run lint && npm test && npm run build
cd ..
node scripts/check-release.mjs
~~~

For integration and browser work, follow [isolated testing](docs/local-development.md). Never point cleanup helpers at shared data. See [conduct](CODE_OF_CONDUCT.md) and the [release policy](docs/releases.md).
