# Administração da plataforma (P050 — pré-release)

**Estado:** implementação local/staging em avaliação. O backend recusa `PLATFORM_ADMIN_ENABLED=true` com `APP_ENV=production`; não remova esse bloqueio antes dos gates da P050. Admin de organização **não** é operador da plataforma.

## Sequência local segura

1. Aplicar a migration `0028_platform_administration` antes de iniciar uma API com P050 habilitada. Ela mantém organizações antigas em `active` com `activated_at=NULL`; não inventa uma data de ativação. Rollback é recusado se houver organização pendente/suspensa **ou qualquer registro de operador, convite, idempotência ou auditoria P050**; após uso real, faça migração corretiva para frente, não apague a trilha.
2. Criar uma conta de teste por fluxo normal e validar sua identidade fora da CLI. Em banco **isolado**, `go run ./cmd/platform_bootstrap -user-id <UUID> -ticket <referência> -confirm` concede o primeiro `owner` apenas uma vez, dentro de uma transação auditada. Nunca passe senha ou token como `ticket`.
3. Fornecer `PLATFORM_ADMIN_ENABLED=true` e `PLATFORM_INVITE_KEY` (32 bytes base64) por mecanismo de segredos, não pelo repositório. Sem chave válida, a API não inicia no modo P050. Rotas ficam em `/api/v1/platform/*`, fora de `RequireOrganization`; a interface fica em `/platform`.
4. Para entregar convites, execute `go run ./cmd/invitation_worker` (ou o perfil Compose `platform-mail`) com a mesma chave, `PLATFORM_PUBLIC_BASE_URL=https://...`, `PLATFORM_SMTP_HOST`, `PLATFORM_SMTP_PORT`, `PLATFORM_SMTP_USERNAME`, `PLATFORM_SMTP_PASSWORD` e `PLATFORM_SMTP_FROM`. O worker **exige STARTTLS com validação de certificado**; não oferece fallback plaintext. O perfil Compose é apenas local: variáveis de ambiente ficam visíveis ao operador do Docker; produção exige um gerenciador de segredos e deployment próprio.
5. Acompanhe `delivery_pending`/`delivery_failed` no sumário. O outbox usa retries com backoff; o token nunca sai na API e é apagado do payload após o envio/aceite. O link usa fragmento `#token=`, que não é enviado no request HTTP. Reenvio revoga o convite anterior e tem cooldown de cinco minutos.

O Playwright `e2e/platform-admin-real.spec.ts` cria registros. Ele só executa com `P050_REAL_E2E_ISOLATED=1`, `VITE_API_BASE_URL=http://localhost:18080/api/v1` e credenciais **sintéticas** por `P050_REAL_E2E_EMAIL/P050_REAL_E2E_PASSWORD`. Não apontar esse teste a dados reais/produção.

## Controles existentes

- Operadores `owner`, `operator` e `auditor` são autorizados no banco por request. Header `X-Organization-ID` é rejeitado em rotas de plataforma. `operator` não lê auditoria; `auditor` não altera estado. Nenhum papel concede membership tenant.
- Instituição nova nasce `pending_activation`. Aceite do convite associa o primeiro admin e ativa em uma única transação. Suspensão nega novo acesso tenant; retomada não apaga dados. Para organizações ativadas pela P050, triggers impedem perder o último admin ativo por remoção, downgrade, desativação de usuário ou reativação sem admin.
- Métricas usam somente metadados aprovados, total global, faixas fixas de membros/projetos e saúde do envio. Não há filtros livres, nem títulos de projetos/riscos/evidências, emails de membros ou payload tenant. Respostas de plataforma têm `Cache-Control: no-store`.
- Mutações de plataforma gravam `platform_audit_events` na mesma transação; erro na gravação desfaz a mutação. Eventos são append-only para o papel normal, mas DBA/superuser ainda pode alterar triggers. Logs HTTP usam template de rota, não path com IDs, query, payload, cookie ou headers.

## Gates ainda abertos (não liberar produção)

1. **MFA é opcional** por decisão do produto em 2026-10-26. Antes de produção, implementar step-up administrativo robusto sem dependência universal de MFA (por exemplo, reautenticação recente), sessão privilegiada curta vinculada à sessão normal, limitação de tentativas, CSRF e revogação testada. O bloqueio de produção existe porque esse caminho alternativo ainda não foi implementado; não é uma exigência de MFA.
2. Auditoria transacional **de todas** as mutações tenant/jobs. O `audit.Recorder.Record` agora propaga falha ao chamador, e a alteração de membros grava evento mínimo na mesma transação; porém os demais serviços ainda ignoram erros ou auditam após commit. O ledger P050 não corrige automaticamente os eventos antigos.
3. Sink externo resistente a adulteração, política de retenção/backup/restauração, reconciliação e alertas operacionais de backlog/falha. A tabela append-only sozinha não oferece imutabilidade contra DBA.
4. Testes de SMTP real/falhas de transporte, rotação versionada da chave de convite, configuração de produção e revisão de privacidade/segurança independente. Até lá, não rotacione a chave com convites pendentes: eles se tornam indecifráveis.
5. Golden scenarios reais completos com API/PostgreSQL/Playwright, carga de métricas e revisão de acessibilidade. O cenário real automatizado atual cobre criação pendente no painel, não toda a jornada de entrega e aceite.

Para validar a interface, veja os testes em frontend/e2e/platform-admin-real.spec.ts e platform-admin-ui.spec.ts.

Uma varredura estática Codex Security **limitada a `backend/internal/platform`**, concluída em 2026-10-26, não produziu achados reportáveis nesse escopo. Isso não cobre autenticação, middleware, frontend, deployment nem valida o gate de produção. O relatório local do scanner fica fora do repositório no estado do plugin; a conclusão não substitui pentest de staging.

## Checkpoint posterior em 2026-10-06

- Suspender/retomar no painel agora exige escolha explícita de `reason_code` (`request`, `policy`, `operational`) em vez de registrar sempre `request`; o backend já validava a allowlist.
- O worker coloca payload indecifrável em `failed` com backoff, sem enviar email nem revelar token. Corrigir a chave permite retry; **isso não substitui** keyring/versionamento e alerta externo.
- A regressão de rollback da auditoria de membros e a de chave incorreta foram acrescentadas como testes `integration`; nesta execução elas **não puderam ser rodadas** porque não havia PostgreSQL escutando em `localhost:5433` e não foram iniciados containers, conforme a instrução de operação recebida. Compilação dos testes com tag passou; não contar compilação como prova de atomicidade no banco.
