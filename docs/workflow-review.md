# Revisão de fluxos · 0.1.0-beta.4

**Escopo:** versão de avaliação com 39 migrations. O mapa cobre as rotas do usuário e suas conexões. Um teste de caminho principal não comprova todas as combinações de papel, estado, tamanho de base ou instalação. “API” indica que o teste usou chamadas autenticadas, não cliques na interface.

| Jornada | O que se conecta | Evidência e limites |
| --- | --- | --- |
| Cadastro → organização → painel | Cadastro cria a organização e o primeiro administrador. O seletor troca o contexto; a árvore de telas é remontada. | Chromium: cadastro e painel. Integração: atomicidade e isolamento. Teste de componente: troca de organização. Falta testar dois perfis simultaneamente em todas as telas. |
| Conta → sessão | Logout local limpa cookies; revogação global invalida os outros contextos. Verificação de e-mail é opcional. | Chromium: revogação em segundo contexto. PostgreSQL: expiração, reenvio e uso único com entrega simulada. SMTP externo não validado. |
| Membros → responsáveis | O administrador vincula usuários e atribui papéis. A proteção do último admin evita perda de administração. | A tela é só para admins. A API também permite leitura ao gestor de governança. O seletor de responsáveis exibe nome e parte do ID, sem revelar e-mail ou papel. |
| Perfil atual → meta → lacuna → roteiro | Gap Analysis abre o item correspondente no Roadmap. É possível planejar, anexar evidência e criar uma ação vinculada ao item. | Chromium: atualização do perfil e lacunas. Testes de componente: link, edição, limpeza e vínculo da ação. Maturidade não equivale a certificação. |
| Governança → risco → painel | O cadastro de política aceita limite opcional. O registro de riscos aponta para a política; o painel conta riscos acima do limite e revisões. | Chromium + API: limite 8, risco 9, depois limite 9 sem alerta. Os três alertas abrem listas filtradas no servidor. Use Clear alert filter para voltar à lista geral. |
| Projeto → Map → risco | O usuário salva o Map e gera o risco. O título na aba Risks abre o detalhe. Também há cadastro manual. | Testes de componente e Chromium. A lista abaixo das evidências precisa de altura mínima para não colapsar em telas baixas. |
| Risco → Measure → ação | O detalhe abre New measurement; salvar retorna ao risco. New treatment action cria uma ação vinculada que aparece no Kanban. | Chromium usa a interface para mensuração e criação. A confirmação de vínculo também consulta a API. Não há decisão automática de tratamento. |
| Manage → evidência → encerramento | O quadro aplica transições. Aprovação da evidência, fechamento da ação e atualização do risco são decisões separadas. | Chromium: criação e movimento persistido. API autenticada: plano, mitigação, espera, aprovação de evidência, monitoramento, encerramento, risco ainda aberto, ação no relatório e eventos de revisão e status na atividade. Testes de transição e autorização. O envio inicial aceita somente new, under_review ou plan_defined. O sistema não exige prova aprovada em todo fechamento. |
| Evidência → revisão → validade | Arquivo ou URL, vínculo, aprovação ou rejeição, validade e substituição. | Chromium: URL, nome, validade. Teste adicional por API via Nginx: envio, download com comparação de bytes e remoção de um arquivo de 2 MiB. Integração: isolamento entre duas organizações e janela de alerta. Testes de handler: arquivos. Resta validar a restauração e a expiração agendada na infraestrutura de destino. |
| Relatórios → exportação | Sete modelos, prévia, JSON, Markdown e impressão pelo navegador. | A matriz de regressão compara os downloads JSON com o conteúdo salvo e os downloads Markdown com a prévia; no Chromium também gera PDF em modo impressão. O relatório de projeto oferece seleção por nome. O plano de tratamento depende do estado do risco, não da presença de ações. |
| Atividade → revisão | Admin, gestor de governança e auditor leem o histórico. | O painel omite a atividade recente para papéis sem audit.read. A tela filtra por tipo e ação, com identificadores completos nos detalhes. A trilha não é imutável e não abrange toda operação. |
| Ajuda | A tela Docs descreve os cinco papéis reais e as etapas explícitas. | Testes de conteúdo, navegação por âncoras e ausência de vídeos externos de exemplo. |

## Pendências para a próxima revisão

- A fila de remoção e as cascatas são descritas em [retenção](evidence-file-retention.md). Ensaiar falha de disco e restauração conjunta de arquivos e banco no destino.
- Migrations 29–34 adicionam auditoria transacional para operações específicas. Não presumir cobertura universal ou imutabilidade.
- As consultas paginadas de riscos e ações dos builders rejeitam totais divergentes, duplicatas e mais de 50.000 registros por consulta. Elas não garantem um snapshot único entre consultas. Validar carga e concorrência.
- A lista de responsáveis usa GET /organization/assignees, com a permissão risk.read, limitada a nome e ID no tenant ativo. A administração continua protegida separadamente.
- O Kanban explica a decisão independente de encerramento do risco. No modo controlado o responsável pelo envio não pode aprovar a própria evidência. Validar segregação conforme a política da instituição.
- Repetir testes em navegadores adicionais e telas estreitas. A administração da plataforma é experimental; ver [limites](platform-admin.md).

[Guia do usuário](guia.md) · [Permissões](rbac.md) · [Critérios de distribuição](releases.md)

## Operação empresarial · beta.3

Ao ativar uma política de apetite com limite positivo, a organização passa ao modo controlado de forma persistente, inclusive durante a migração. Cadastre dois revisores distintos antes de ativar. Sem limite ativo depois da ativação, novas aprovações ficam bloqueadas. No modo de inventário ainda é possível registrar sistemas já em produção.

Em **Operational review**, conclua o MAP, registre mensurações inerentes e residuais, anexe uma evidência aprovada por outra pessoa e documente testes de viés, robustez, privacidade, segurança e desempenho na mesma versão. Solicite a decisão com prazo e justifique exceções. Um revisor independente decide. A fila no painel mostra incidentes, solicitações e revisões próximas. A aplicação registra decisões; não realiza implantação, testes técnicos ou suspensão física do modelo. [Regras, permissões, prazos e SSO](operational-controls.md).

## Como conferir uma exportação

Em **Reports**, selecione o nome com Enter ou clique, confira a prévia e baixe JSON ou Markdown. O JSON representa o conteúdo salvo, não uma nova consulta aos dados atuais. Para PDF, use a impressão do navegador.

Em **Organization → Activity**, selecione **Entity type → report** e **Event action → export_requested**. Abra **Event details** para comparar o identificador da entidade com o do arquivo e verificar o ator e o formato. A criação é um evento separado (`created`). A prévia também solicita Markdown; imprimir a prévia não registra uma impressão separada. O evento registra a solicitação autorizada antes do envio, não confirma a entrega. Se o registro falhar, a API não envia o arquivo.

## Regressão de interface

Use somente uma API local descartável com migrations aplicadas, dados sintéticos e proxy configurado para esse ambiente. Na pasta frontend, depois de instalar as dependências bloqueadas e os navegadores Playwright:

~~~sh
npx playwright test accessibility.spec.ts report-matrix.spec.ts evidence-report.spec.ts platform-admin-ui.spec.ts --workers=1
~~~

O padrão é Chromium. Defina QA_BROWSER como firefox ou webkit para repetir a matriz de exportação e os cenários administrativos. O teste platform-admin-real.spec.ts exige a configuração isolada e o proprietário sintético do fluxo de CI. Não aponte esses testes para uma organização real. Um convite só pode ser reenviado após cinco minutos e enquanto a ativação estiver pendente.

O axe verifica regras automatizáveis e o teste compara a largura da página com a janela. Para homologação, valide também a leitura e ordem de foco com leitor de tela, o uso por teclado sem mouse, zoom de 200% e 400%, dispositivos móveis reais, a paginação de relatórios longos no PDF e a entrega de convites na caixa de teste.
