[Wiki](README.md) · 7 de 10

# Revisão operacional, incidentes e retirada

Abra **AI Projects → projeto → Operational review**. Confira se o modo exibido é de inventário ou controlado. No inventário, registrar produção não equivale a obter uma aprovação.

![Painel de revisão operacional dentro do projeto](../screenshots/revisao.png)

### Antes de solicitar aprovação

- [ ] MAP concluído ou aprovado, com supervisão humana e alternativas descritas.
- [ ] Pelo menos um risco e medidas inerentes e residuais completas para todos os riscos vinculados.
- [ ] Evidência vigente, aprovada de forma independente e ligada ao projeto.
- [ ] Nenhum incidente aberto e uma política ativa com limite positivo no modo controlado.
- [ ] Resultados para viés, robustez, privacidade, segurança e desempenho na **mesma versão** do modelo.

Para cada teste externo, informe a versão, métrica, unidade, direção do critério, limite, resultado e método. Exemplo: latência p95 máxima de 500 ms e resultado de 420 ms. O resultado mais recente de cada dimensão deve passar. A [importação de uma observação JSON](../operational-controls.md#importing-an-evaluation-or-monitoring-observation) preenche um rascunho; confira a origem e salve. A aplicação não executa os testes.

### Decisão e acompanhamento

1. Solicite a aprovação por 1 a 365 dias. Se houver risco residual acima do limite, reconheça e justifique a exceção.
2. Um administrador ou gestor independente revisa a versão e aprova ou rejeita. Não pode ser o solicitante, o proprietário nem autor de teste atual. Acima do limite, o aprovador também precisa reconhecer a exceção.
3. Após aprovação, confira situação e ambiente. A decisão atualiza o cadastro; **não implanta o modelo nem fecha riscos**. Mudanças no contexto podem exigir nova submissão.
4. Verifique no **Dashboard** solicitações, incidentes e revisões próximas. Registre monitoramento e reavalie antes do vencimento.

### Incidente ou fim de uso

Registre o incidente com gravidade e impacto. Investigue, documente ações corretivas e validação e peça à governança que resolva o caso. Se necessário, suspenda o projeto e acione separadamente a equipe de infraestrutura. Para retomar, solicite nova decisão.

Para retirar o sistema, prepare o plano de retirada, registre o encerramento dos fornecedores aplicáveis, obtenha aprovação e execute a retirada. Incidentes abertos bloqueiam a execução. Preserve o histórico em vez de excluir o projeto. [Regras operacionais completas](../operational-controls.md).

---

← [MANAGE · ações, evidências e encerramento](06-tratamento.md) · [Índice](README.md) · [Relatórios, impressão e auditoria](08-relatorios.md) →
