# OpenRMF AI

[Wiki ilustrada · 16 capturas](docs/wiki/README.md) · [English](README.md) · [Guia de uso](docs/guia.md) · [API](docs/api.md) · [Segurança](SECURITY.md)

Plataforma auto-hospedada para gerenciar riscos de IA. Registre o contexto de um sistema, avalie riscos, atribua ações de tratamento e guarde evidências das decisões.

**Pré-lançamento para avaliação com dados fictícios.** Projeto independente, sem vínculo com o NIST. Os indicadores não certificam conformidade. Consulte os [termos de distribuição](NOTICE.md).

![Painel de uma organização fictícia](docs/screenshots/dashboard.png)

| Cadastro e avaliação | Tratamento | Relatórios e auditoria |
|---|---|---|
| [![Cadastro e avaliação](docs/screenshots/map.png)](docs/wiki/04-projeto-map.md) | [![Tratamento](docs/screenshots/acoes.png)](docs/wiki/06-tratamento.md) | [![Relatórios e auditoria](docs/screenshots/relatorios.png)](docs/wiki/08-relatorios.md) |

## Instalação local

Na raiz do projeto, com Docker e Compose v2:

~~~sh
docker compose build
docker compose up -d --wait postgres
docker compose run --rm --no-deps --entrypoint /migrate backend up
docker compose up -d backend frontend
docker compose exec backend /migrate version
~~~

Abra [o cadastro](http://localhost:5173/register) e crie uma organização. Confira [a saúde da API](http://localhost:5173/api/v1/health). Para parar, execute `docker compose down`. Não apague os volumes. Não exponha a configuração de desenvolvimento na internet. Antes de atualizar uma instalação existente, veja a [política de versões](docs/releases.md).

## Por onde começar

- [Primeiro ciclo de risco](docs/guia.md): perfil, governança, projetos, avaliações, tratamento e evidências.
- [Cobertura NIST](docs/nist-coverage.md) e [análise dos fluxos](docs/workflow-review.md).
- [Operação e backup](docs/operations.md), [perfis de acesso](docs/rbac.md) e [autenticação](docs/auth.md).
- [Contribuição](CONTRIBUTING.md), [conduta](CODE_OF_CONDUCT.md), [histórico](CHANGELOG.md) e [próximas entregas](ROADMAP.md).

## Operação empresarial · beta.3

Ao ativar uma política de apetite com limite positivo, a organização passa ao modo controlado de forma persistente, inclusive durante a migração. Cadastre dois revisores distintos antes de ativar. Sem limite ativo depois da ativação, novas aprovações ficam bloqueadas. No modo de inventário ainda é possível registrar sistemas já em produção.

Em **Operational review**, conclua o MAP, registre mensurações inerentes e residuais, anexe uma evidência aprovada por outra pessoa e documente testes de viés, robustez, privacidade, segurança e desempenho na mesma versão. Solicite a decisão com prazo e justifique exceções. Um revisor independente decide. A fila no painel mostra incidentes, solicitações e revisões próximas. A aplicação registra decisões; não realiza implantação, testes técnicos ou suspensão física do modelo. [Regras, permissões, prazos e SSO](docs/operational-controls.md).

A beta.4 aceita uma observação JSON por vez em **Operational review**. A importação preenche um rascunho; revise o resultado, defina o critério de aceitação e salve. A origem não é autenticada. Veja o [formato de importação](docs/operational-controls.md#importing-an-evaluation-or-monitoring-observation) e o [ensaio de restauração](docs/recovery.md).
