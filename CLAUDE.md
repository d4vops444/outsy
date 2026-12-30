# Outsy: instruções para o Claude Code

> "Outsy" é o nome escolhido (verificação de marca pendente). Lê `docs/produto.md` antes de propor funcionalidades e `docs/GUIA-ARRANQUE.md` para saber como trabalhamos.

## O projeto

Uma app que começa pelo **tempo livre** ("quando estás livre, até onde vais, quanto queres gastar") e devolve planos concretos para o fim de semana, para as pontes e para as viagens. É o projeto-marca do David: o código, o README e as decisões são uma montra e têm de estar ao nível disso.

## Como trabalhamos

- **O David está a aprender.** O output style `Mentor` está ativo (`.claude/output-styles/mentor.md`): explica cada passo, ensina os conceitos novos e de vez em quando deixa-lhe código para escrever.
- **Um passo de cada vez.** Uma tarefa = um issue = um branch = um PR. Mudanças pequenas que ele consiga rever.
- **Plan mode primeiro** para tudo o que mexa em mais de 2 ficheiros, na arquitetura ou em segurança.
- **Na dúvida sobre o produto, pergunta.** Não assumas. Se o David também não souber, acrescenta à secção "Perguntas em aberto" do `docs/produto.md`.
- **Sê crítico:** se uma ideia (dele ou tua) for má, diz porquê e propõe uma alternativa.
- **Decisões importantes** ficam num ADR curto em `docs/adr/NNNN-titulo.md`, com contexto, decisão, alternativas e consequências.
- **Antes de dizer "feito":** testes, lint e scans verdes, e diz ao David como testar à mão (comandos exatos).

## Agentes (need-to-know)

A sessão principal é a **orquestradora**: fala com o David, decompõe o trabalho e delega. Os subagentes estão em `.claude/agents/`, e cada um só vê e mexe no que precisa. Um hook em Node (`.claude/hooks/scope_guard.mjs` + `scopes.json`) bloqueia tudo o resto, e se falhar também bloqueia.

| Agente | Lê | Escreve | Quando |
|---|---|---|---|
| `architect` | tudo | `docs/plans/`, `docs/adr/` | Início de cada issue: plano antes de código |
| `backend-dev` | backend, db, api, infra, docs | `backend/`, `db/migrations/`, `api/` | Go, SQL, contrato |
| `web-dev` | web, api (contrato), docs | `apps/web/` | Nuxt, UI |
| `ai-dev` | ai, api, docs | `services/ai/` | Python, prompts, evals |
| `infra-ci` | tudo | `infra/`, `.github/`, `Makefile` | Docker, pipelines |
| `code-reviewer` | tudo | nada | Depois de cada implementação |
| `security-reviewer` | tudo | `docs/security/` | PRs que tocam em auth, input, dados pessoais, IA, segredos ou rede |

**Fluxo:** architect → o David aprova o plano → dev(s) da área → code-reviewer → security-reviewer (quando se aplica) → a sessão principal resume e explica.

**Regras:**
- **Contrato primeiro:** web e backend só se falam através de `api/openapi.yaml`, que é do backend-dev. O web-dev não vê o backend.
- **Um ficheiro, um dono.** Dois agentes nunca editam o mesmo ficheiro na mesma tarefa.
- **Pedidos de acesso:** se um agente pedir acesso fora do scope, não alargues o scope sozinho. Explica ao David e decide com ele (é uma mudança ao `scopes.json`).
- **Não delegar o trivial:** uma linha de config faz-se na sessão principal. Agentes custam tokens.
- **Equipas de agentes** (experimental) ficam desligadas. Só se ligam para revisões ou pesquisas em paralelo, nunca para implementar: a documentação não inclui os `hooks` na lista do que passa para os teammates, por isso o scope não está garantido.
- **Ninguém faz `git push`:** é bloqueado nas permissões e quem faz push é o David.

## Regras de uso

- **Modelos:** o `architect` usa Opus; os devs (`backend-dev`, `web-dev`, `ai-dev`, `infra-ci`), o `code-reviewer` e o `security-reviewer` usam Sonnet. Está no campo `model` do frontmatter de cada agente.
- **`/clear` no início de cada issue:** cada issue começa com o contexto limpo.
- **`/compact` quando a sessão ficar longa**, em vez de deixar o contexto encher.
- **Ponytail:** depois de cada `/clear`, escrever `/ponytail lite`. O plugin não arranca em `lite` sozinho.
- **O `code-reviewer` não se chama em PRs triviais** (docs, chore, config).
- **O `security-reviewer` só corre quando o PR toca em auth, input, dados pessoais, IA, segredos ou rede.**

## Língua

- **Conversa** com o David: português de Portugal.
- **Código, nomes, comentários no código e mensagens de commit:** inglês.
- **Docs em `docs/`:** português. **README:** inglês (com resumo em PT).
- **Commits:** Conventional Commits (`feat:`, `fix:`, `docs:`, `chore:`, `test:`, `refactor:`, `ci:`, `security:`).
- **Branches:** `feat/...`, `fix/...`, `chore/...`, `docs/...`.

## Stack (fixa; mudar só com ADR)

| Parte | Tecnologia |
|---|---|
| Web (PC + telemóvel) | Nuxt + TypeScript + Tailwind v4, PWA (`@vite-pwa/nuxt`), MapLibre GL JS + PMTiles |
| API e workers | Go (um módulo em `backend/`, binários `cmd/api` e `cmd/worker`), pgx + sqlc, River para jobs |
| Base de dados | PostgreSQL + PostGIS; migrações SQL versionadas em `db/migrations/` |
| IA | Python + FastAPI + Pydantic em `services/ai/`, Claude API. **Sem acesso à BD**: só recebe candidatos da API Go |
| Rotas | Valhalla (Docker) |
| Local | Docker Compose em `infra/` |
| CI | GitHub Actions |

Princípio: **começar simples**. Nada de serviços, filas, caches ou frameworks novos sem uma razão medida e um ADR.

## Estrutura

```
apps/web/            Nuxt
backend/             Go (cmd/api, cmd/worker, internal/...)
services/ai/         Python
db/migrations/       SQL
api/openapi.yaml     contrato web ↔ API (fonte de verdade)
infra/               docker-compose, Caddy, Valhalla, tiles
docs/                produto, guia, design, adr/, security/, aprendizagem/
```

## Comandos

> A preencher na Fase 0, à medida que cada comando existir. Mantém esta lista atualizada.

- `Copy-Item infra/.env.example infra/.env`: uma vez; depois define `POSTGRES_PASSWORD` no `infra/.env`
- `docker compose -f infra/docker-compose.yml up -d --build --wait`: levanta a stack local (Postgres em `127.0.0.1:15432`, para o DBeaver; **API em `127.0.0.1:8080`**, imagem construída de `backend/Dockerfile`) e espera pelos healthchecks. O `--build` é necessário para a API não correr uma imagem antiga; o primeiro `up` compila (1 a 2 minutos). **A porta 8080 não pode estar ocupada** pelo `docker run` da API (mais abaixo): usa um ou o outro. As migrações são um passo à parte (mais abaixo)
- `docker compose -f infra/docker-compose.yml ps`: estado dos serviços (o `db` e o `api` têm de estar `healthy`)
- `docker compose -f infra/docker-compose.yml logs api`: logs da API em JSON (o `/healthz` com 200 não aparece: está a `debug`)
- `docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy`: consola SQL dentro do container (não usa a porta)
- `docker compose -f infra/docker-compose.yml down`: para a stack (os dados ficam)
- `docker compose -f infra/docker-compose.yml down -v`: para e **apaga os dados** (necessário depois de mudar `POSTGRES_USER/DB/PASSWORD`; a porta não precisa)
- Rotas e isócronas (Valhalla, ADR 0009; **opcional**: o `up` normal não o arranca nem precisa dos tiles). Tiles, uma vez (~4 min; o extrato tem de estar em `data/routing/` e o `PBF_SHA256` preenchido em `infra/routing/sources.local`; sem o hash o build recusa; ver `infra/routing/README.md`): `.\infra\routing\build-tiles.ps1` (exit 137 = falta de memória, não repetir às cegas). Ligar e esperar por `healthy`: `docker compose -f infra/docker-compose.yml --profile routing up -d --wait valhalla`. Parar: `docker compose -f infra/docker-compose.yml --profile routing stop valhalla`. Do Windows não se chega lá (sem porta, rede `routing` interna)
- **O Go corre em Docker no PC do David (PowerShell, na raiz).** O Smart App Control do Windows bloqueia os `.exe` sem assinatura que o `go test` e o `go run` compilam numa pasta temporária, e não aceita exceções. Os volumes `outsy-gomod` e `outsy-gocache` guardam os módulos e a cache de build entre execuções. Onde não há SAC (Linux, macOS, CI), `go -C backend <comando>` é equivalente. Fonte única dos comandos e do porquê de cada opção: `backend/README.md`. A tag da imagem tem de ser igual à linha `go` do `go.mod`.
- `docker run --rm -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb sh -c '! gofmt -l . | grep . && go vet ./... && go test ./... -v'`: formatação, análise e testes (falha e lista os ficheiros por formatar)
- `docker run --rm -it --init --name outsy-api --network outsy_default --env-file infra/.env -p 127.0.0.1:8080:8080 -e API_ADDR=0.0.0.0:8080 -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb sh -c "go build -o /tmp/api ./cmd/api && exec /tmp/api"`: arranca a API em `127.0.0.1:8080` (Ctrl+C para parar), **em alternativa ao serviço `api` do Compose**: se este estiver em cima, para-o primeiro com `docker compose -f infra/docker-compose.yml stop api`, senão dá "port is already allocated". Este comando dá o `infra/.env` inteiro ao container (incluindo `POSTGRES_PASSWORD`); no serviço do Compose a API só recebe o `DATABASE_URL`. Precisa da stack em cima (`db` healthy) e do `DATABASE_URL` no `infra/.env` (a mesma password do `POSTGRES_PASSWORD`, só letras e dígitos). Config: `DATABASE_URL` (obrigatória), `API_ADDR`, `LOG_LEVEL`, `LOG_FORMAT`, `VALHALLA_URL` (opcional; sem ela o `POST /reachable` responde 503 e o resto funciona; o serviço `api` do Compose já a define, e entra na rede `routing`). `/healthz` é liveness; `/readyz` verifica a base de dados (200 ou 503, sem detalhes)
- govulncheck: `docker run --rm -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb go tool govulncheck ./...`
- gitleaks sobre o histórico: `docker run --rm --network none -v "${PWD}:/repo:ro" ghcr.io/gitleaks/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f git /repo --redact --no-banner`
- govulncheck com a tag dos testes de integração (o CI corre os dois): `docker run --rm -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb go tool govulncheck -tags integration -test ./...`
- Migrações (goose, ADR 0003; a API nunca migra no arranque; precisa da stack em cima). Trocar `up` por `status` (estado) ou `down` (desfaz UMA migração, destrutivo): `docker run --rm --network outsy_default --env-file infra/.env -v "${PWD}\backend:/src/backend" -v "${PWD}\db\migrations:/src/db/migrations:ro" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src/backend golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb go run ./cmd/migrate up`
- Testes de integração (testcontainers: PostGIS real, imagem e digest lidos do `infra/docker-compose.yml`; falham sem Docker): `docker run --rm -v /var/run/docker.sock:/var/run/docker.sock -e TESTCONTAINERS_RYUK_DISABLED=true -v "${PWD}\backend:/src/backend:ro" -v "${PWD}\db\migrations:/src/db/migrations:ro" -v "${PWD}\db\seeds:/src/db/seeds:ro" -v "${PWD}\api:/src/api:ro" -v "${PWD}\infra\docker-compose.yml:/src/infra/docker-compose.yml:ro" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src/backend golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb sh -c 'go vet -tags integration ./... && go test -count=1 -timeout 5m -tags integration ./... -v'`. **O socket do Docker dá controlo total ao código dos testes: só neste comando, nunca com `--env-file`.** Depois de uma falha ou Ctrl+C: `docker ps -a --filter label=org.testcontainers=true` tem de vir vazio (senão `docker rm -f` a cada um)
- sqlc (gera o Go em `backend/internal/db` a partir das migrações e do `query.sql`; o código gerado vai para o git e nunca se edita à mão). Para verificar, trocar `generate` por `diff` (sem output = atualizado): `docker run --rm -v "${PWD}\backend:/src/backend" -v "${PWD}\db\migrations:/src/db/migrations:ro" -w /src/backend sqlc/sqlc:1.31.1@sha256:70f53171d27b2424e9358869975455a6e955a5aa8e58a998a270a6e34e525537 generate`
- Seed de desenvolvimento (2607 sítios sintéticos `[dev]`, só para dev, nunca em produção; precisa da stack em cima e da migração 00003 aplicada, por isso corre primeiro o `migrate up`; ver `backend/README.md`, "Development data"). Cada sítio tem uma `category_slug` sintética (os 6 nomeados à mão, a grelha com `k % 6`): eat 435, cafe 435, nature 435, culture 434, stay 434, do 434. Correr (pode repetir-se; apaga e volta a inserir as `[dev]`; a guarda recusa se a tabela tiver linhas que não sejam `[dev]`; numa BD na v2 falha sem mudar nada): `Get-Content -Raw db/seeds/dev_places.sql | docker compose -f infra/docker-compose.yml exec -T db psql -U outsy -d outsy -v ON_ERROR_STOP=1`. Contar (2607): `docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -tAc "SELECT count(*) FROM places WHERE name LIKE '[dev] %'"`. Por categoria: `docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -c "SELECT category_slug, count(*) FROM places WHERE name LIKE '[dev] %' GROUP BY category_slug ORDER BY category_slug"`. Apagar só as `[dev]`: `docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -c "DELETE FROM places WHERE name LIKE '[dev] %'"`
- Importador de sítios (`backend/cmd/places-import`, #58; formato do ficheiro, relatório e limites: `backend/README.md`, "Importing places"). O ficheiro NDJSON fica em `data/places/` (fora do git). Códigos de saída: 0 terminou (rejeições de validação não contam), 1 falhou ou foi interrompido, 2 uso errado, 3 a BD recusou linhas. Definir uma vez `$GO` e `@M`, como em "Windows with Smart App Control" no `backend/README.md`. Dry-run (sem BD, nada é escrito): `docker run --rm --init -v "${PWD}\data\places:/in:ro" @M $GO sh -c "go build -o /tmp/pi ./cmd/places-import && exec /tmp/pi -file /in/places.ndjson -dry-run"`. Importação real (stack em cima e migrações aplicadas; Ctrl+C pára): `docker run --rm -it --init --network outsy_default --env-file infra/.env -v "${PWD}\data\places:/in:ro" @M $GO sh -c "go build -o /tmp/pi ./cmd/places-import && exec /tmp/pi -file /in/places.ndjson"`
- **Web (`apps/web/`, Nuxt): o Node corre em Docker, como o Go.** No host, o `npm ci` corre, mas o Smart App Control pode bloquear binários nativos (aconteceu com o `parser.win32-x64-msvc.node` do `oxc-parser`: `ERR_DLOPEN_FAILED`, e o `npm run prepare:nuxt` falha); não se contorna. Os comandos do host (`npm ci`, `npm run dev`, `npm run ci`, `npm run test:e2e`, em `apps/web`, com Node 26.13.1 do `.nvmrc`) só servem se o SAC deixar. Fonte única dos scripts e do porquê: `apps/web/README.md`. A imagem (tag e digest) tem de ser igual à do `.github/workflows/ci.yml`, ao `.nvmrc` e ao `engines.node`.
- Web: verificação completa (instalação limpa, lint, typecheck, testes unitários, build, orçamento do bundle, e depois o e2e com Chromium; demora alguns minutos). Copia `apps/web` e `api/` para dentro do container (o `node_modules` do Windows não entra; a raiz fica só de leitura; `api/` é preciso porque o teste dos erros lê o `openapi.yaml`). Para só o `ci` sem e2e, corta a partir de `&& npm exec`: `docker run --rm --init --shm-size=1gb -v "${PWD}:/repo:ro" node:26.13.1-slim@sha256:abe7e5a82b61a8ef67b315b85497c9e65173387ccf2f4a029248184b8e020be5 bash -c 'set -e; mkdir -p /work && cd /repo && tar --exclude=node_modules --exclude=.nuxt --exclude=.output -cf - apps/web api | tar -xf - -C /work && cd /work/apps/web && npm ci && npm run ci && npm exec --no -- playwright install --with-deps chromium && npm run test:e2e'`
- Web: servidor de desenvolvimento em Docker (validado na issue #42). Precisa da stack do Compose em cima (o `/api` do Nuxt faz proxy para `http://api:8080`, na rede `outsy_default`). `apps/web` entra por bind mount (as edições chegam ao container) e o `node_modules` Linux fica num volume nomeado, para não se misturar com o do Windows; `WEB_DEV_POLLING=1` é necessário porque os eventos de ficheiros do Windows não atravessam o bind mount; `api/` é montado só de leitura porque o `check:api` e o teste dos erros leem o `openapi.yaml`. O primeiro arranque demora cerca de 1 minuto (`npm ci`). Abre `http://127.0.0.1:3000/en` e Ctrl+C para parar: `--cap-drop ALL` e `--security-opt no-new-privileges` (testados: o `npm ci` e o dev server arrancam sem nenhuma capability) reduzem o estrago se uma dependência comprometida correr no container; mesmo assim, revê o `git diff` antes de cada commit, porque o bind mount é de escrita. Comando: `docker run --rm -it --init --name outsy-web-dev --cap-drop ALL --security-opt no-new-privileges --network outsy_default -e API_ORIGIN=http://api:8080 -e WEB_DEV_POLLING=1 -p 127.0.0.1:3000:3000 -v "${PWD}\apps\web:/src" -v outsy-web-node-modules:/src/node_modules -v "${PWD}\api:/api:ro" -v "${PWD}\data\tiles:/src/public/tiles:ro" -w /src node:26.13.1-slim@sha256:abe7e5a82b61a8ef67b315b85497c9e65173387ccf2f4a029248184b8e020be5 sh -c "npm ci && npm run prepare:nuxt && npm run dev -- --host 0.0.0.0"`. Fonte única do porquê: `apps/web/README.md`.
- Web: variáveis do e2e dos créditos do terreno (`apps/web/tests/e2e/attribution.spec.ts`; porquê: `apps/web/README.md`). `E2E_BASE_URL`: servidor já a correr que serve `/tiles` (o dev server acima), em vez de arrancar o build. `ATTRIBUTION_TABLE`: caminho do markdown local com a tabela de créditos (`infra/tiles/attribution.local.md`); sem ela o teste salta. `REQUIRE_ATTRIBUTION=1`: sem a tabela o teste falha em vez de saltar (obrigatório no pipeline do deploy público, #30).
- Web: cliente da API gerado do contrato (`app/api/schema.d.ts`, nunca se edita à mão). Depois de mudar o `api/openapi.yaml`, regenerar com `npm run gen:api`; o `npm run ci` corre o `check:api` e falha se o ficheiro estiver desatualizado.
- (lint: a definir)

## Segurança (não negociável)

- Validar todo o input à entrada da API (Go e Pydantic). A validação no frontend é só para a experiência do utilizador.
- SQL só parametrizado (sqlc). Nunca concatenar SQL.
- Todo o endpoint verifica se o recurso pertence a quem o pede (contra IDOR).
- Links de partilha: token aleatório de 128 bits, só leitura, revogável e com validade.
- Sessões em cookie `HttpOnly` + `Secure` + `SameSite=Lax`, com proteção CSRF e rate limit no login.
- **Localização e dados pessoais nunca em logs nem em URLs.** Coordenadas da "casa" arredondadas.
- **IA:** textos externos (eventos, sítios) são *dados*, nunca *instruções*. Output validado por JSON Schema, IDs confirmados contra os candidatos, e limites de custo e de pedidos por utilizador.
- Pedidos externos dos workers: lista de domínios permitidos, timeouts e limite de tamanho.
- Segredos nunca no repositório (só `.env.example`). Não leias ficheiros `.env`.
- Actions do GitHub fixadas por SHA de commit; `permissions:` mínimas em cada workflow.
- Containers: imagem mínima, utilizador não-root, sistema de ficheiros só de leitura.

## Rapidez

- No telemóvel: LCP < 2,5 s; JS inicial sem o mapa < 150 KB comprimido; o mapa carrega só quando é preciso (lazy).
- API: leituras p95 < 200 ms. Gerar um plano: < 5 s, com resultados a aparecer à medida.
- O trabalho pesado corre nos workers, não no pedido do utilizador. Índices GiST e `EXPLAIN ANALYZE` nas queries mais usadas.

## UI

- Segue a secção 9 do `docs/produto.md` (e o `docs/design.md`, quando existir) e usa a skill `frontend-design` com essas restrições.
- **Proibido:** gradientes roxos ou azuis, glassmorphism, emojis a fazer de ícones, hero com 3 cartões, tudo em cartões com sombra, Inter em tudo, badges de IA, chat como ecrã principal.
- **PC e telemóvel são o mesmo produto:** desenhar primeiro para o telemóvel; o modo "no bolso" tem de funcionar offline. Testar sempre os dois tamanhos.
- Acessibilidade: WCAG 2.2 AA. O Âmbar (`#F5A623`) nunca é usado como texto sobre fundo claro; por cima dele, só texto Carvão.

## Testes

- Go: table tests. Python: pytest. Integração com Postgres + PostGIS reais (testcontainers).
- E2E com Playwright nos fluxos principais, no PC e em viewport de telemóvel.
- Evals da IA: um conjunto fixo de pedidos com os resultados esperados. Um prompt alterado tem de passar nos evals.
