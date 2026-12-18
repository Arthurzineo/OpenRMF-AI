[Wiki](README.md) · 8 de 10

# Relatórios, impressão e auditoria

Em **Reports → Generate report**, escolha o tipo, informe um título que identifique o escopo e a data e, quando solicitado, escolha o projeto. Gere o relatório e selecione seu nome com clique ou Enter.

| Pergunta | Tipo na interface |
|---|---|
| Qual é a maturidade da organização? | Organizational maturity |
| Onde estamos em relação à meta? | Current vs target |
| Quais lacunas priorizar? | Gap analysis |
| Qual é o contexto deste sistema? | AI project |
| Quais riscos estão registrados? | Risk register |
| Quais riscos estão no fluxo de tratamento? | Risk treatment plan |
| Quais evidências exigem atenção? | Pending evidence |

![Reports com registro de riscos e prévia do conteúdo](../screenshots/relatorios.png)

Use **Download JSON** para dados estruturados, **Download Markdown** para texto ou a impressão do navegador para salvar em PDF. O relatório é uma fotografia do momento de geração. Após alterar um risco, gere outro relatório. Guarde as exportações em local restrito.

**O risco não apareceu no plano?** Verifique o estado do próprio risco. Uma ação vinculada não inclui automaticamente riscos novos, em análise ou apenas mensurados no plano.

### Conferir quem solicitou a exportação

1. Como administrador, gestor ou auditor, abra **Activity**.
2. Em **Entity type**, selecione `report`. Em **Event action**, escolha `created` para geração ou `export_requested` para solicitações de representação.
3. Expanda **Event details**. Compare o identificador da entidade com o do arquivo, o ator, a data e o formato.

![Activity com filtro de exportação e detalhes do evento](../screenshots/atividade.png)

A prévia também solicita Markdown. Por isso, abrir uma prévia e baixar o mesmo arquivo pode produzir dois eventos. O registro ocorre antes do envio e não comprova recebimento nem impressão. A trilha não é imutável nem cobre toda ação possível. [Como os fluxos foram testados](../workflow-review.md).

---

← [Revisão operacional, incidentes e retirada](07-operacao.md) · [Índice](README.md) · [Administração da plataforma e convites](09-plataforma.md) →
