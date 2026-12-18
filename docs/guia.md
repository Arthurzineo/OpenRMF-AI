# Primeiro ciclo de risco

[Wiki ilustrada: do primeiro acesso à auditoria](wiki/README.md)

Exemplo: um assistente de atendimento pode divulgar informações pessoais. Trabalhe com dados fictícios. Os nomes em inglês correspondem à interface.

1. **Organização.** Cadastre-se, confira a organização selecionada e adicione membros em Members. O primeiro usuário é administrador. Um cadastro existente recebe o vínculo; para um novo usuário, informe os campos solicitados. Não é um convite por e-mail. O menu da conta permite sair deste navegador ou revogar todas as sessões.
2. **Perfil.** Registre maturidade real em Current Profile e a meta em Target Profile. Abra Gap Analysis e use Roadmap para planejar ações sobre lacunas. Uma ação do perfil não é automaticamente uma ação de risco.
3. **Governança.** Crie uma política de apetite de risco ativa com limite 8. Entre políticas ativas prevalece o menor limite positivo. Deixar o campo vazio mantém a política textual. As revisões próximas ou atrasadas aparecem no painel.
4. **Projeto e Map.** Cadastre o assistente com finalidade, responsável, ambiente e criticidade. Salve o contexto, os dados envolvidos, as pessoas afetadas e os possíveis usos indevidos. Gere explicitamente o risco e confira o vínculo no Risk Register.
5. **Measure.** Abra o risco e salve uma mensuração. Impacto 3 × probabilidade 3 resulta em severidade 9. O painel sinaliza que excede 8, mas não toma a decisão pela equipe. Documente controles, incerteza e risco residual.
6. **Manage.** No detalhe do risco, crie uma ação, como validar a remoção de dados pessoais. Defina responsável, prazo e evidência esperada. No Kanban, passe de New para Under review. Para mitigação, avance para Plan defined, In mitigation, Waiting evidence, Mitigated e Monitoring. Para encerrar, é preciso ter permissão de edição e ser responsável ou administrador.
7. **Evidence Center.** Anexe arquivo ou URL ao registro certo. Administradores e gestores de governança podem aprovar ou rejeitar. Evidências aprovadas com validade expiram automaticamente; substitua as vencidas. Confira o resultado antes de encerrar a ação e reavalie o risco separadamente.
8. **Reports.** Para o plano de tratamento, atualize também o estado do risco. Riscos novos, em análise ou apenas mensurados não entram no plano, mesmo com ações vinculadas. Gere o relatório e selecione a linha para visualizar. Para relatório de projeto, selecione o projeto pelo nome. Baixe JSON ou Markdown ou use Print / Save PDF. Gere outro relatório depois de alterações. Consulte Organization activity conforme seu papel.

[Guia detalhado](user-guide.md) · [Matriz de acesso](rbac.md) · [Limites da cobertura](nist-coverage.md)

## Operação empresarial · beta.3

Ao ativar uma política de apetite com limite positivo, a organização passa ao modo controlado de forma persistente, inclusive durante a migração. Cadastre dois revisores distintos antes de ativar. Sem limite ativo depois da ativação, novas aprovações ficam bloqueadas. No modo de inventário ainda é possível registrar sistemas já em produção.

Em **Operational review**, conclua o MAP, registre mensurações inerentes e residuais, anexe uma evidência aprovada por outra pessoa e documente testes de viés, robustez, privacidade, segurança e desempenho na mesma versão. Solicite a decisão com prazo e justifique exceções. Um revisor independente decide. A fila no painel mostra incidentes, solicitações e revisões próximas. A aplicação registra decisões; não realiza implantação, testes técnicos ou suspensão física do modelo. [Regras, permissões, prazos e SSO](operational-controls.md).

A beta.4 aceita uma observação JSON por vez em **Operational review**. A importação preenche um rascunho; revise o resultado, defina o critério de aceitação e salve. A origem não é autenticada. Veja o [formato de importação](operational-controls.md#importing-an-evaluation-or-monitoring-observation) e o [ensaio de restauração](recovery.md).
