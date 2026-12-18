# Prontidão para produção

**Somente avaliação com dados sintéticos.** Esta prévia não autoriza a operação com instituições reais. Os testes locais não substituem a avaliação independente da infraestrutura, dos controles de acesso e das políticas de cada organização. A administração da plataforma fica desativada em produção.

## Controles para promoção

- Valide a cadeia de migrations até 0039 e a recuperação de banco e uploads. Nunca inicie a aplicação em um esquema divergente.
- Teste limites de relatórios, falhas de gravação de auditoria e remoção de arquivos no volume real. Restrinja UPLOAD_DIR ao diretório da aplicação. Repita a triagem de análise estática na versão distribuída.
- Os workflows de qualidade e segurança não substituem proteção de branch, revisão independente ou monitoramento. Não use resultados de commits anteriores como aceite do código local.
- A administração da plataforma é experimental. Uma jornada de provisionamento bem-sucedida não comprova entrega de e-mail, aceite de convite nem suspensão em produção.

## Bloqueadores P0 antes de tráfego real

1. **Admin P050:** `APP_ENV=production` recusa `PLATFORM_ADMIN_ENABLED=true`.
   Exigir reautenticação forte em operações privilegiadas, sessão privilegiada curta, revogação
   e golden real completo de convite/aceite/suspensão; revisar segurança de
   forma independente. Não remover a trava só para liberar o painel.
2. **Auditoria e retenção:** ainda há mutações tenant/job best-effort; hard-delete
   organizacional pode levar sua auditoria por cascata. Definir eventos
   obrigatórios, sink/proteção e alerta de falha, reconciliação, retenção e
   legal hold. Não purgar evidências/audit sem política formal.
3. **Cenários NIST de decisão:** a beta.3 registra resultados, decisão, exceções e incidentes. Validar os critérios de TEVV, a autoridade dos revisores, os testes técnicos reais e a conexão com operação e monitoramento antes de aceitar o fluxo. A matriz de rastreabilidade não comprova eficácia.
4. **Operação e dados:** deployment de produção separado do Compose local,
   TLS/proxy/segredos, backup **e restauração testada** de PostgreSQL e arquivos,
   plano de rollback/migration, observabilidade e alertas, SLO/capacidade e
   ensaio de recuperação. O [ensaio sintético](recovery.md) cobre banco e arquivos no mesmo contêiner, não comprova recuperação no ambiente da instituição.
5. **Segurança e aceite:** encerrar T048-02/03/04, revisar IDOR por papel/recurso,
   uploads/download/export/Markdown e limites de recursos; executar revisão
   independente/pentest de staging, CI verde no host de destino e critérios de
   release assinados. O fluxo de login foi excluído de revisão anterior a
   pedido do usuário, mas **não pode ser excluído de um gate de produção**.

## P1/limites importantes

- Relatórios ainda podem responder 409 acima do teto de fonte; não há
  exportação ilimitada. O relatório de tratamento com 10.001
  riscos e 10.001 ações alocou ~63 MiB/op no benchmark local; validar
  concorrência, timeouts e memória no alvo antes de ampliar os limites.
- T048-09 ainda precisa de inventário dry-run de arquivos órfãos históricos e
  política legal de retenção. T048-05/08 requerem matriz papel×tenant×recurso,
  teclado/leitor de tela e golden real P050 opt-in.
- A migration 0032 cria índice de forma não concorrente; planejar janela de
  manutenção/estratégia online para bancos já grandes. Não aplicá-la em
  produção sem medição de lock, backup e rollback.

## Sequência de aceite

1. Fechar invariantes P0 no código e testes RED→GREEN, preservando tenant e
   rollback. Atualizar cenários/traceabilidade por comportamento observável.
2. Rodar migrations em staging com cópia sintética/anonimizada representativa,
   medir locks, carga e limites; testar backup→restore e falhas.
3. Rodar CI + E2E real por persona/tenant, SCA/SAST triado, DAST/pentest e
   revisão independente; resolver/aceitar formalmente cada finding.
4. Configurar TLS, segredos, observabilidade/alertas, runbooks, rollback e
   política de retenção/legal hold. Só então decisão explícita GO/NO-GO.

Referências de verificação externa: [NIST SSDF SP 800-218](https://csrc.nist.gov/pubs/sp/800/218/final),
[OWASP ASVS](https://owasp.org/projects/asvs),
[OWASP Logging Cheat Sheet](https://cheatsheetseries.owasp.org/cheatsheets/Logging_Cheat_Sheet.html).

## Como verificar a versão atual

Use a [política de release](releases.md) e a [matriz de fluxos](workflow-review.md). Execute os checks no commit exato que será distribuído, teste restauração de banco e arquivos, configure o canal privado de segurança e valide a entrega de e-mails em staging. Aprovações de outras revisões não se transferem para esta versão.

[PostgreSQL and upload recovery rehearsal](recovery.md) · Run the read-only recoverycheck tool on both sides of a restore.
