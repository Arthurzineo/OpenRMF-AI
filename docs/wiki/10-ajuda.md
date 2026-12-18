[Wiki](README.md) · 10 de 10

# Solução de problemas e rotina de operação

| Sintoma | O que verificar primeiro |
|---|---|
| Cadastro ou login não mantém sessão | Use sempre o mesmo host. Não alterne entre localhost e 127.0.0.1. Confirme a saúde da API e os cookies. |
| Projeto ou risco desapareceu | Confira a organização ativa e limpe filtros e paginação. |
| Botão ausente ou resposta 403 | Consulte [permissões](../rbac.md). Não conceda administração apenas para contornar um bloqueio. |
| Erro 409 ao salvar | Recarregue, compare o estado atual e refaça a alteração. Em convites, confira o prazo de reenvio. |
| Erro 422 na aprovação | Confira MAP, testes, versão, evidência, independência do revisor e apetite na [revisão operacional](07-operacao.md). |
| Erro 429 | Aguarde antes de tentar novamente. Não repita a operação em sequência. |
| Relatório antigo | Gere um novo registro após salvar as alterações. |
| API indisponível após atualização | Verifique a saúde do banco e a versão das migrations. Não force uma migration inconsistente nem apague volumes. |

### Rotina sugerida

- **Diariamente:** revise incidentes, decisões pendentes e atividades com prazo próximo.
- **A cada mudança de versão:** revise MAP, medidas, fornecedores, testes e evidências; submeta outra decisão quando necessário.
- **Periodicamente:** revise permissões e políticas, substitua evidências vencidas e ensaie a restauração do banco e dos anexos em ambiente separado.

### Atalhos técnicos

[Desenvolvimento local](../local-development.md) · [Operação](../operations.md) · [Backup e restauração](../recovery.md) · [API](../api.md) · [Autenticação](../auth.md) · [Preparação para produção](../production-readiness.md) · [Segurança](../../SECURITY.md)

Ao reportar um defeito, informe versão, navegador, papel, tela, passos e resultado esperado com dados fictícios. Para falhas de segurança, use o canal privado previsto na política de segurança.

---

← [Administração da plataforma e convites](09-plataforma.md) · [Índice](README.md)
