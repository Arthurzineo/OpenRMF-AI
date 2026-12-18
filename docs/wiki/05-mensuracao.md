[Wiki](README.md) · 5 de 10

# MEASURE · risco inerente e residual

Abra **Risk Register**, filtre pelo projeto, localize o risco e abra o detalhe. Verifique a causa e a consequência antes de medir.

![Risk Register com filtros de projeto, estado e severidade](../screenshots/risks.png)

### Salvar uma mensuração

1. Abra a tela de mensuração. Preencha impacto e probabilidade **inerentes**, antes dos controles.
2. Avalie novamente **após os controles**, preenchendo impacto e probabilidade residuais. Registre o fundamento da estimativa, as limitações e o que ainda não foi testado.
3. Salve em **Save measurement**. Reabra o risco e confira a última mensuração. Repita após mudanças nos controles.

![Formulário de medida com impacto e probabilidade inerentes e residuais](../screenshots/medicao.png)

| Exemplo ilustrativo | Impacto | Probabilidade | Resultado |
|---|---:|---:|---:|
| Antes da filtragem | 3 | 3 | 9 |
| Após validação da filtragem | 3 | 2 | 6 |

Com limite 8, o valor 9 excede o limite e 6 não. **O painel e a decisão de liberação não usam necessariamente o mesmo valor:** o alerta acompanha a severidade do risco aberto, enquanto a exceção de liberação considera o risco residual. Não reduza uma nota sem justificativa.

Para revisão operacional, a última medida de **cada** risco vinculado, inclusive encerrado, precisa dos dois resultados.

---

← [MAP · cadastrar um projeto e identificar riscos](04-projeto-map.md) · [Índice](README.md) · [MANAGE · ações, evidências e encerramento](06-tratamento.md) →
