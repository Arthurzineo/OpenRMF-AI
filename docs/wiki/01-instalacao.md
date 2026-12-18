[Wiki](README.md) · 1 de 10

# Instalação e primeiro acesso

Para testar em uma máquina local, use Docker com Compose v2 e Git. Reserve as portas 5173 (interface), 8080 (API) e 5433 (banco). Se a equipe já disponibilizou uma instância, pule para **Primeira entrada**.

### Iniciar uma instalação nova

~~~sh
git clone https://github.com/Arthurzineo/OpenRMF-AI.git
cd OpenRMF-AI
docker compose build
docker compose up -d --wait postgres
docker compose run --rm --no-deps --entrypoint /migrate backend up
docker compose up -d backend frontend
docker compose exec backend /migrate version
docker compose ps
~~~

Confira se o banco está saudável e se [a API responde](http://localhost:5173/api/v1/health). Não exponha esta configuração de desenvolvimento à internet.

### Primeira entrada

1. Abra [Register](http://localhost:5173/register). Informe nome, e-mail, senha e nome da organização de teste. A primeira conta administra essa organização.
2. Se a equipe já tem uma organização, peça ao administrador que adicione sua conta. Não crie outra para acessar dados da primeira.
3. Em **Dashboard**, confira o nome da organização no topo. Um painel vazio é esperado antes do cadastro dos projetos. As imagens deste manual usam a organização fictícia Acme AI.

![Dashboard com projetos, riscos e maturidade por função](../screenshots/dashboard.png)

**Para parar**, use `docker compose down` sem remover volumes. Para voltar, use `docker compose up -d` na mesma pasta. Antes de atualizar uma base existente, consulte [versões](../releases.md) e [recuperação](../recovery.md).

---

[Índice](README.md) · [Organização, usuários e permissões](02-equipe.md) →
