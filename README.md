# OpenRMF AI

[Illustrated Wiki · Português](docs/wiki/README.md) · [Português](README.pt-BR.md) · [User guide](docs/user-guide.md) · [API](docs/api.md) · [Security](SECURITY.md) · [Changelog](CHANGELOG.md)

OpenRMF AI is a self-hosted workspace for teams managing AI risk. Record a system’s intended use, turn a concern into a risk, measure it, assign a treatment and keep the evidence behind a decision.

**Status: pre-release.** This independent implementation supports the NIST AI Risk Management Framework. It is not affiliated with NIST and does not certify compliance. Use synthetic data for evaluation. Original code is licensed under [Apache-2.0](LICENSE). See [third-party notices](NOTICE.md).

![Executive overview in a demonstration workspace](docs/screenshots/dashboard.png)

| Project assessment | Treatment board | Reports and audit |
|---|---|---|
| [![Project assessment](docs/screenshots/map.png)](docs/wiki/04-projeto-map.md) | [![Treatment board](docs/screenshots/acoes.png)](docs/wiki/06-tratamento.md) | [![Reports and audit](docs/screenshots/relatorios.png)](docs/wiki/08-relatorios.md) |

## Run locally

From the repository root, with Docker Engine and Compose v2:

~~~sh
docker compose build
docker compose up -d --wait postgres
docker compose run --rm --no-deps --entrypoint /migrate backend up
docker compose up -d backend frontend
docker compose exec backend /migrate version
~~~

Open [the app](http://localhost:5173/register) and create a workspace. Check [API health](http://localhost:5173/api/v1/health) for `db: ok`. Stop with `docker compose down`; named volumes retain the database and uploads. Do not use development defaults on a public network. For an existing database, read [upgrade notes](docs/releases.md) first.

## Try one decision

1. **Govern:** choose the active organization, compare current and target maturity, and record a policy or risk limit.
2. **Map:** create an AI project, complete its Map and generate a risk. Saving the assessment alone does not create risks.
3. **Measure:** open the risk, record impact and probability, and describe the controls and remaining uncertainty.
4. **Manage:** assign a linked action, track it on the board and attach evidence. Review it before closing the action. Generate a new report to capture the updated state.

See the [worked example and handoffs](docs/user-guide.md) and [coverage limits](docs/nist-coverage.md).

## Documentation

| Need | Start here |
| --- | --- |
| Run or troubleshoot | [Local development](docs/local-development.md) · [Operations](docs/operations.md) |
| Manage access | [Sessions and API security](docs/auth.md) · [Permissions](docs/rbac.md) |
| Integrate | [REST API](docs/api.md) · [Architecture](docs/architecture.md) · [Database](docs/database.md) |
| Review a release | [Version policy](docs/releases.md) · [Workflow review](docs/workflow-review.md) · [Roadmap](ROADMAP.md) |
| Participate | [Contributing](CONTRIBUTING.md) · [Code of conduct](CODE_OF_CONDUCT.md) · [Private security reporting](SECURITY.md) |

The API uses Go and PostgreSQL 16. The browser application uses React, TypeScript and Vite, served by Nginx. The repository does not ship a hosted service, a model inference engine or a compliance certificate.

## Enterprise workflow

[Operational controls, activation, TEVV, incident response, review deadlines and OIDC](docs/operational-controls.md). Check activation rules before upgrading an existing database.
