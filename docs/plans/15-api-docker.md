# Plano: issue #15, "0.3b API Go no Docker Compose"

> Autor: architect · 12 dez 2026 · Estado: **aprovado pelo David (D1 a D13 e P1 a P5, 12 dez 2026)**, com as respostas e os factos verificados no bloco "Decisões do David" no fim, que **prevalece** sobre o texto anterior (por exemplo, os limites de recursos da secção 2.2 passaram a `pids_limit: 256` e `mem_limit: 256m`, e a distroless é a `static-debian13`)
> Branch: `feat/15-api-docker`, a partir da `main` (883363a)

> **Nota sobre as fontes:** o `gh` está bloqueado no scope do architect. Usei o texto da issue #15 que a sessão principal me passou, as secções 1.8 e 9 do plano 3 e a secção 12 do plano 4 (onde ficaram promessas para o 0.3b). **Não li o `infra/.env.example`** (o hook trata-o como segredo): o que digo sobre ele vem do plano 4 (1.5) e do `backend/README.md`, e está marcado como **por verificar**. Não sei o que é o **#35**, porque nenhum ficheiro do repositório o refere (ver "Dúvidas por confirmar", no fim). Não existe `graphify-out/`.

## Objetivo

1. Uma **imagem Docker da API** (`backend/Dockerfile`, multi-stage), mínima, não-root, sem shell e sem segredos.
2. Um **serviço `api` no `infra/docker-compose.yml`**, ao lado do `db`, endurecido como o `db` já está, que só arranca depois de o `db` estar `healthy` e que só se vê em `127.0.0.1:8080`.
3. Um **healthcheck sem shell nem `curl`**, pelo próprio binário (`api -healthcheck`).
4. **Logs do `/healthz` a `debug`**, para o healthcheck de 5 em 5 s não encher o terminal.
5. Um **`DATABASE_URL` sem password duplicada** no compose, e a API deixa de receber o `POSTGRES_PASSWORD`.

Com isto cumpre-se o "`docker compose up` levanta tudo" da saída da Fase 0 (`produto.md` §15), para a API.

**Fica de fora, de propósito:**
- **CI** (build da imagem no CI, `docker compose config`, Dependabot `docker`): vai para uma issue e um PR do infra-ci, logo a seguir (D12, P3). Secção 6.
- **Scan de imagens, SBOM e assinatura:** issue própria, depois do build no CI (P1).
- **Imagem do `migrate`** e as migrações dentro de uma imagem: issue própria antes do deploy (D5, P2).
- **Produção:** segredos em ficheiro, roles separados, `verify-full`, limites de recursos, rede de saída. É tudo do #30 (secção 3.4).
- **Caddy, web no compose, `cmd/worker`:** #7 e #6.

**Contrato (`api/openapi.yaml`):** **sem mudanças.** O `/healthz` continua igual; o modo `-healthcheck` é um modo de arranque do binário, não um endpoint.

**ADR:** sim, um rascunho, [`docs/adr/0006-imagem-e-healthcheck-dos-servicos-go.md`](../adr/0006-imagem-e-healthcheck-dos-servicos-go.md), no estado **Proposto**. Fixa a imagem base e o modelo de healthcheck para todos os binários Go (a API agora, o worker no #6). A gestão de segredos **não** leva ADR: para dev não muda nada de estrutural, e a decisão de produção é do #30.

---

## 1. Dockerfile (`backend/Dockerfile`, backend-dev)

### 1.1 Contexto de build: `backend/`, não a raiz

- **O quê:** o compose faz `build: context: ../backend` (o caminho é relativo ao `infra/`), e à mão é `docker build backend`.
- **Porquê:**
  - **O `infra/.env` fica fisicamente fora do contexto.** O Docker só envia para o builder o que está dentro da pasta de contexto, por isso o `.env` não tem como entrar na imagem, nem por um `COPY . .` descuidado. É uma garantia estrutural, não depende de uma regra no `.dockerignore`.
  - O `go.mod` vive em `backend/`, e a API não precisa de mais nada do repositório.
  - O contexto é pequeno (sem `.git`, `docs/`, `apps/`), por isso o build arranca mais depressa.
- **Para o futuro (imagem do `migrate`):** quando for precisa a pasta `db/migrations/`, usa-se um **contexto com nome** do BuildKit (`additional_contexts: migrations: ../db/migrations` no compose, `--build-context migrations=db/migrations` à mão) e um `COPY --from=migrations`. O contexto principal continua a ser `backend/`. **Por verificar** a versão mínima do Compose que suporta `additional_contexts`.
- **Descartado:** **a raiz como contexto.** Obrigava o `.dockerignore` a ser a única barreira entre o `infra/.env` (e o `.git`, com o histórico todo) e o builder. Um padrão mal escrito bastava para enviar o segredo.

### 1.2 Stage de build

- **Imagem:** `golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb`, **a mesma tag e o mesmo digest** do `.github/workflows/ci.yml` (jobs `go` e `govulncheck`), do `backend/README.md` e do `CLAUDE.md` (confirmado nos três ficheiros a 12 dez; a tag é igual à linha `go 1.27.5` do `backend/go.mod`).
- **Verificação de versão dentro do build:** um passo que falha se `go env GOVERSION` for diferente de `go` + `go list -m -f '{{.GoVersion}}'`. É **a mesma verificação do step "Go version matches go.mod" do CI**. A imagem oficial já traz `GOTOOLCHAIN=local`, por isso uma imagem **mais antiga** do que o `go.mod` já falha sozinha; esta linha apanha também a imagem **mais nova** (por exemplo, um PR do Dependabot que só sobe o `FROM`).
- **Compilação:** `CGO_ENABLED=0`, `go build -trimpath -ldflags="-s -w" -o <saída> ./cmd/api`.
  - `CGO_ENABLED=0`: binário estático, sem a libc, que é o que a distroless `static` exige.
  - `-trimpath`: tira os caminhos da máquina de build (`/src/...`) do binário. Faz falta para o binário ser reprodutível e para não revelar a estrutura de pastas.
  - `-ldflags="-s -w"`: tira a tabela de símbolos e a informação DWARF (o binário fica mais pequeno; **por verificar** quanto). **Os stack traces dos pânicos continuam a funcionar**, porque usam a `pclntab`, que não é tirada. O `BuildInfo` (módulos e versões) também fica, e é isso que os scanners de imagens leem. Custo: o `govulncheck -mode=binary` sobre a imagem pode perder precisão ao nível dos símbolos (**por verificar**). Não faz mal: o `govulncheck` do CI corre sobre o código-fonte (D10).
  - **Sem `go mod download` numa camada à parte:** o `go build ./cmd/api` só descarrega os módulos de que a API precisa. Um `go mod download` puxava também o testcontainers e o cliente Docker, que só servem para os testes.
- **Cache do BuildKit:** `RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build`. A cache vive no builder, **não é uma camada**, por isso não vai para nenhuma imagem (nem para o stage de build). Os rebuilds depois de uma mudança pequena demoram segundos.
- **Sem linha `# syntax=docker/dockerfile:...`:** essa linha faz o Docker ir buscar o frontend do Dockerfile ao Docker Hub, **por tag**, sem digest. As `--mount=type=cache` já são suportadas pelo frontend que vem com o Docker Desktop atual (**por verificar** na versão do David; se não forem, a linha entra com digest). Se um dia for precisa uma funcionalidade nova, a linha leva o digest.
- **`COPY`:** `go.mod`, `go.sum`, `cmd/` e `internal/`, filtrados pelo `.dockerignore` da secção 4. O builder corre como root, mas é descartado.
- **Nada de `ARG` nem `ENV` com segredos.** A imagem não precisa de nenhum valor de configuração no build: tudo chega em runtime, por variáveis de ambiente.

### 1.3 Imagem final: distroless `static` nonroot (D1, ADR 0006)

- **O quê:** `gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5`.
  - **Tag com a versão do Debian** (`static-debian13`, que existe e coincide com o Debian da imagem `golang`) e não o alias `static:nonroot`, que muda de Debian sem aviso. **O backend-dev confirma qual existe** e obtém o digest com `docker buildx imagetools inspect gcr.io/distroless/static-debian13:nonroot` (a linha `Digest:` do topo, que é o índice multi-arquitetura). **Não inventar nem copiar o digest de outro sítio.**
  - Só leva **o binário**, copiado do stage de build para a raiz (`/api`). O dono é o root e o modo é 0755: o processo, que corre como 65532, não consegue reescrever o próprio binário, mesmo sem o `read_only`.
  - **`USER 65532:65532`, numérico.** A variante `nonroot` já define um utilizador nonroot (**por verificar** se é numérico); a linha explícita tira a dúvida e deixa ver pelo `docker inspect` que não é root sem ter de ler o `/etc/passwd` da imagem.
  - `ENTRYPOINT` em forma exec (`["/api"]`), sem shell (a imagem não tem nenhum).
  - Sem `HEALTHCHECK` no Dockerfile: o healthcheck fica no compose (secção 2.4), que é onde se afinam os tempos, e o Kubernetes ignora-o de qualquer forma.
- **O que a distroless `static` traz e faz falta:** certificados CA (o `verify-full` do #30 e os pedidos externos do worker vão precisar), `/etc/passwd` com o `nonroot`, `tzdata`. Não traz shell, gestor de pacotes, `curl` nem libc.
- **Descartado:** `scratch` (é preciso copiar e manter à mão os certificados CA, o `/etc/passwd` e o `/tmp`); Alpine e Debian slim (shell e gestor de pacotes); a variante `:debug` (traz busybox). Detalhes no ADR 0006.

### 1.4 Só o `cmd/api` (D5)

- **O quê:** a imagem leva **só** o binário da API. O `cmd/migrate` e a pasta `db/migrations/` **ficam fora**.
- **Porquê:**
  - **A API nunca migra** (ADR 0003). Uma ferramenta de DDL e o esquema completo dentro do container exposto à rede são superfície de ataque sem uso.
  - **O #30 separa os roles:** o `migrate` vai ser o dono do esquema e a API só vai ter DML. Credenciais diferentes, imagens diferentes.
  - **Em dev, o `go run` atual é melhor para escrever migrações:** a pasta `db/migrations/` está montada ao vivo e não é preciso reconstruir uma imagem por cada migração nova.
  - **A imagem do `migrate` só faz falta para o deploy.** Fica para uma issue própria (P2), com o contexto com nome da secção 1.1.
- **Contradição a registar:** o ADR 0003 (consequências) e o plano 4 (secção 12) diziam que o 0.3b ia copiar `db/migrations/` para "a imagem do migrate". Este plano **adia** essa imagem, e o ADR 0006 regista o adiamento. O ADR 0003 não se edita.
- **Descartado:**
  - **Os dois binários na mesma imagem** (`ENTRYPOINT` diferente por serviço): um só build, mas a API levava o `migrate` e as migrações, e quem entrasse no container tinha uma ferramenta de DDL à mão.
  - **Um target `migrate` no mesmo Dockerfile já neste PR:** é pouco código, mas arrasta um serviço `migrate` no compose, o contexto com nome e a saída do `DATABASE_URL` do `.env` (secção 3). Dobrava o PR.

### 1.5 Build reprodutível: o que é garantido e o que não é

| Garantia | Real? | Porquê |
|---|---|---|
| O mesmo código, o mesmo `go.sum` e a mesma imagem de build dão **o mesmo binário, byte a byte** | **Sim, a verificar uma vez** (C17) | Toolchain fixada por digest, `-trimpath`, `CGO_ENABLED=0`, sem stamping do VCS (não há `.git` no contexto) e o build do Go não grava datas |
| Os módulos são os do `go.sum` | Sim | O `go build` confirma cada módulo contra o `go.sum` e o sumdb, e falha se não bater |
| A imagem base é sempre a mesma | Sim | `golang` e distroless fixadas por digest |
| **O digest da imagem final** é igual em dois builds | **Não** | As camadas guardam datas de ficheiros. Para isso era preciso `SOURCE_DATE_EPOCH` e a opção `rewrite-timestamp` do exportador do BuildKit. Só faz falta quando houver registo e assinatura (P1) |
| A imagem construída num PC Windows é igual à do CI | **Não garantido** | Arquiteturas diferentes (amd64 ou arm64) dão binários diferentes, e com isso imagens diferentes. Não é preciso agora |

---

## 2. Serviço `api` no compose (`infra/docker-compose.yml`, infra-ci)

### 2.1 Configuração (D8)

| Chave | Valor | Porquê |
|---|---|---|
| `build` | `context: ../backend` | Secção 1.1. **Sem `image:`**: o Compose dá à imagem o nome `outsy-api` (projeto + serviço) e nunca tenta ir buscá-la a um registo. Com `image:` e um nome que não existe localmente, o `pull_policy` por defeito pode tentar um pull antes de construir (**por verificar**); sem `image:` a dúvida não existe |
| `environment` | `API_ADDR: 0.0.0.0:8080`, `LOG_FORMAT: json`, `DATABASE_URL` montado (secção 3) | Dentro do container, `127.0.0.1` é o loopback do próprio container: o Docker não conseguia encaminhar a porta. JSON é o formato para ferramentas (plano 3, 1.5) |
| **Sem `env_file`** | — | O `env_file: .env` passava o ficheiro inteiro, incluindo o `POSTGRES_PASSWORD` de que a API não precisa (I6 da revisão `0004`). Secção 3 |
| `ports` | `"127.0.0.1:8080:8080"` | Só o PC do David chega à API. Sem o IP, o Docker publica em todas as interfaces |
| `depends_on` | `db: condition: service_healthy` | A API só arranca depois de o `pg_isready` passar. A API não precisa disto para funcionar (o pool liga quando é preciso e o `/readyz` diz 503), mas evita os WARN do `/readyz` no arranque e deixa a ordem clara |
| `read_only` | `true`, **sem `tmpfs`** | A API não escreve em disco: o `net/http` só usa o `/tmp` para formulários multipart, que a API não lê, e o pgx não escreve nada. Se um dia algo precisar do `/tmp`, acrescenta-se `tmpfs: /tmp` com limite de tamanho. O critério C8 prova que a API fica `healthy` assim |
| `cap_drop` | `ALL` | A porta 8080 é maior que 1024, por isso nem o `NET_BIND_SERVICE` é preciso |
| `security_opt` | `no-new-privileges:true` | Igual ao `db` |
| `init` | `true` | Ver 2.3 |
| `restart` | **nenhum** (o default é `"no"`) | Igual ao `db` (plano 2). Em dev, se a API cair, queres ver que caiu. O Docker não reinicia containers `unhealthy` de qualquer forma |
| `healthcheck` | Secções 2.4 e 2.5 | |
| Limites (`mem_limit`, `cpus`, `pids_limit`) | **nenhum, por agora** | Ver 2.2 |
| Rede | a `outsy_default`, sem configuração | A API chega ao `db` pelo nome `db`. Redes separadas (o Caddy sem acesso ao `db`) chegam com o Caddy (#7 ou deploy) |
| `stop_signal`, `stop_grace_period` | **os defaults** (SIGTERM, 10 s), com um comentário | Ver 2.3 |
| `user` | **não se repete** | O `USER 65532:65532` do Dockerfile é a fonte única. O C7 confirma pelo `docker inspect` |

### 2.2 Limites de recursos: não agora (parte de D8)

- **Porquê não:** o `CLAUDE.md` pede "uma razão medida" antes de acrescentar coisas, e não há números da API para escolher limites. Um limite mal escolhido (por exemplo, um `pids_limit` que conta as threads do Go) dá falhas estranhas que custam a perceber. O `db` também não os tem. A API só escuta em `127.0.0.1`.
- **Para produção:** os limites (memória com `GOMEMLIMIT` alinhado, CPU, pids) medem-se e decidem-se no deploy, ao mesmo tempo que o rate limit (#30, S1 da `0025`). O Go 1.25 e seguintes já ajustam o `GOMAXPROCS` ao limite de CPU do cgroup; o `GOMEMLIMIT` não é automático.
- **Alternativa (se o David preferir já, P5):** `pids_limit: 256` e `mem_limit: 256m`. São valores razoáveis para uma API Go pequena, mas não estão medidos.

### 2.3 Sinais, `init` e shutdown gracioso

- **O que já existe** (`backend/cmd/api/main.go`): `signal.NotifyContext` com SIGINT e SIGTERM; com o sinal, `stop()` repõe o comportamento por defeito (para um segundo sinal matar logo), e `srv.Shutdown` com `shutdownTimeout = 5 * time.Second`. O comentário da linha 21 já diz que tem de acabar antes do SIGKILL do `docker stop`, que chega 10 s depois do SIGTERM.
- **`init: true`:** sem init, a API é o PID 1 do container. O kernel não aplica as ações por defeito dos sinais ao PID 1: o primeiro SIGTERM funciona (o Go tem um handler), mas depois do `stop()` um segundo SIGTERM é **ignorado**, e o `docker stop` fica à espera do SIGKILL. Com `init: true`, o Docker põe um init mínimo (o `docker-init`, que é o tini, montado a partir do host, sem mudar a imagem) como PID 1, que reencaminha os sinais. É a mesma razão do `--init` no comando do `backend/README.md`.
- **Sem `stop_signal` nem `stop_grace_period`:** os defaults (SIGTERM, 10 s) são exatamente o que o `main.go` espera. Escrevê-los era duplicar um default; em vez disso, um comentário no serviço liga os dois números: "the 5 s shutdownTimeout in backend/cmd/api/main.go must stay below the 10 s default grace period". O C12 mede o `stop`.

### 2.4 Healthcheck: modo `-healthcheck` no próprio binário (D2, ADR 0006)

**Comparação:**

| Opção | Superfície de ataque | Tamanho | Testabilidade | Veredito |
|---|---|---|---|---|
| **A. `api -healthcheck`** (o binário da API num modo de cliente) | Nenhuma ferramenta nova na imagem. O cliente só fala com o loopback e com o `/healthz`, ambos fixos | Pouco: o pacote `net/http` já está no binário por causa do servidor, e o cliente acrescenta algum código (**por verificar** quanto, comparando o tamanho da imagem antes e depois) | Table tests com `httptest`, como o resto do `cmd/api` | **Escolhida** |
| B. Segundo binário `cmd/healthcheck` | Um cliente HTTP genérico na imagem | Mais um binário Go de vários MB | Igual | Descartada |
| C. `wget`/`curl` estático copiado para a imagem | Ferramenta de rede genérica, mais uma origem para fixar e atualizar | Mais um binário de alguns MB | Nenhuma nossa | Descartada |
| D. Variante `:debug` da distroless + `wget` do busybox | Shell completo no container | Mais o busybox | Nenhuma nossa | Descartada |
| E. Sem healthcheck (só `service_started`) | — | — | — | Descartada: o `up --wait` e o `depends_on: service_healthy` futuros (Caddy, web) deixavam de ter significado |

**Especificação do modo (o backend-dev implementa):**

1. **Argumentos:** `api` sem argumentos arranca o servidor, como hoje. `api -healthcheck` faz o check e sai. **Qualquer outro argumento é um erro de uso e sai com código 2, sem arrancar o servidor.** Pode usar o pacote `flag` da stdlib, que já trata as flags desconhecidas assim; os argumentos posicionais também têm de dar erro.
2. **Morada:** lê a configuração com o `loadConfig(getenv)` que já existe (uma só fonte para os defaults e a validação do `API_ADDR`; no container, o processo do healthcheck recebe o mesmo ambiente da API). Se o host do `API_ADDR` for vazio, `0.0.0.0` ou `::`, liga a `127.0.0.1`; senão, ao host que lá está. A porta é a do `API_ADDR`.
3. **Pedido:** `GET http://<host>:<porta>/healthz`, com um contexto de **2 s** (tem de ficar abaixo do `timeout` do healthcheck do compose, 2.5). O caminho é fixo: não aceita um URL por argumento, para o binário não servir de cliente HTTP genérico a quem entrar no container.
4. **Cliente:** **não segue redirects** (só um `200` direto conta) e **não usa proxy** (`Proxy: nil` explícito; o Go já não usa proxy para o loopback, mas assim não há dúvida).
5. **Resultado:** `200` → sai com **0**. Qualquer outra coisa (outro status, ligação recusada, timeout, config inválida) → escreve **uma linha curta** no stderr e sai com **1**. **Nunca 2:** o Docker reserva o 2. A linha vai parar ao `docker inspect` (`State.Health.Log`), por isso só pode ter o status ou o erro de rede (que só tem `127.0.0.1:8080`) e **nunca** o `DATABASE_URL`; as mensagens do `loadConfig` já são fixas.
6. **Não abre o pool** nem toca na base de dados.
7. **Assinatura sugerida**, no estilo do `run`: `healthcheck(ctx context.Context, getenv func(string) string) error`, num ficheiro novo `backend/cmd/api/healthcheck.go`. O `main` só decide o modo e converte o erro em código de saída.

**No compose:** `test: ["CMD", "/api", "-healthcheck"]` (forma `CMD`, **nunca** `CMD-SHELL`, porque não há shell).

### 2.5 Tempos do healthcheck

`interval: 5s` (o da issue), `timeout: 3s`, `retries: 3`, `start_period: 10s`. A regra que importa: **o timeout do cliente (2 s) é menor do que o `timeout` do compose (3 s)**, para o processo sair por si e escrever o motivo, em vez de ser morto pelo Docker sem dizer porquê. O infra-ci pode ajustar os outros valores, desde que mantenha esta regra.

### 2.6 `/healthz` e não `/readyz` (D3)

- **O healthcheck usa o `/healthz` (liveness).** É o que o plano 3 (1.3) e o plano 4 (secção 12) já previam.
- **Porquê não o `/readyz`:**
  - Com o Postgres em baixo ou o pool cheio, a API ficava `unhealthy` sem estar avariada. O S1 da revisão `0025` descreve exatamente o caso: com o pool cheio, o `Ping` do `/readyz` falha, "e qualquer healthcheck que reinicie a API por isso transforma um flood num ciclo de reinícios". O Docker Compose não reinicia, mas o mesmo healthcheck vai ser copiado para produção.
  - O `/readyz` faz um ping à base de dados de 5 em 5 s e, com a base em baixo, escreve um WARN por cada check.
- **Preço:** o `up --wait` passa a dizer "a API está viva", não "a API chega à base de dados". Por isso os critérios de aceitação chamam o `/readyz` à mão (C10).
- **O `depends_on` do `db` já garante a ordem** no arranque, que era o principal motivo para querer a readiness.

---

## 3. `DATABASE_URL` e as duas passwords (D6, D7)

### 3.1 Hoje

- O `infra/.env` tem o `POSTGRES_PASSWORD` (que o `db` usa) e um `DATABASE_URL` com **a mesma password** dentro do URL, com o host `db` (plano 4, 1.5; `backend/README.md`, "Configuration"). **Por verificar:** o conteúdo exato do `infra/.env.example`, que eu não posso ler.
- A duplicação existe porque o `docker run --env-file` **não interpola** `${...}` (plano 4, 1.5). O plano 4 prometeu: "quando a API for para o compose, o compose monta o URL a partir das variáveis e a linha sai do `.env`".

### 3.2 Recomendado: o compose monta o URL; a API não recebe o `POSTGRES_PASSWORD`

- **No serviço `api`:**
  ```
  DATABASE_URL: postgres://${POSTGRES_USER:-outsy}:${POSTGRES_PASSWORD:?...}@db:5432/${POSTGRES_DB:-outsy}?sslmode=disable
  ```
  (é a forma, não o YAML final; a mensagem do `:?` é a mesma do `db`.) O Compose lê o `infra/.env` para interpolar, como já faz para o `db`.
- **Efeitos:**
  - **No compose há uma só password**: o `db` e a `api` leem o mesmo `POSTGRES_PASSWORD`, e não há forma de ficarem dessincronizados.
  - **A API recebe só o `DATABASE_URL`**, e não o `POSTGRES_PASSWORD` (fecha a parte do I6 da `0004` para a API no compose). O C11 prova-o sem mostrar o valor.
  - **Host `db` e porta 5432**, pela rede do compose. A porta `15432` é a do anfitrião (para o DBeaver e para o `psql` no Windows) e a API não a usa.
  - **`sslmode=disable` explícito, só local:** sem `sslmode`, o pgx usa `prefer` e cai para texto simples sem avisar. Aqui a ligação não sai da rede interna do Docker.
  - **Sem `statement_timeout` no URL:** vale o default de 5 s do `loadConfig` (plano 25, secção 4).
- **A password continua a ter de ser só letras e dígitos:** a interpolação não faz *URL-encoding*, por isso um `@`, `:` ou `/` partia o URL (já é a regra do `backend/README.md`). Um `$` também seria interpretado pelo Compose.

**Onde a password aparece (e se isto piora alguma coisa):**

| Sítio | Com a interpolação | Comparado com hoje / com `env_file` |
|---|---|---|
| `docker inspect <api>` (`Config.Env`) | Sim, dentro do `DATABASE_URL` | **Igual:** o `env_file` e o `--env-file` também lá a põem. Aceite em dev (I6 da `0004`) |
| `docker compose config` | Sim | **Igual:** já mostra o `POSTGRES_PASSWORD` do `db`. Regra: nunca colar o output deste comando em issues, PRs ou chats |
| Logs da API | Não | O `loadConfig` nunca repete o URL (testado em `TestConfigDoesNotLeakPassword`) |
| Saída do healthcheck (`State.Health.Log`) | Não | 2.4, ponto 5 |
| `ps` / argumentos do processo | Não | O ambiente não aparece nos argumentos; o `/proc/<pid>/environ` só é legível pelo mesmo utilizador ou pelo root |
| Imagem (`docker history`, camadas) | Não | Só existe em runtime (C14, C15) |
| Histórico do PowerShell | Não | Nenhum comando deste plano escreve a password; o `-e DATABASE_URL=...` continua proibido |

### 3.3 A linha `DATABASE_URL` do `.env` fica, por agora

- **Ainda faz falta** aos comandos `docker run --env-file infra/.env ... go run ./cmd/migrate` e ao comando "API with the database" do `backend/README.md`, que não passam pelo Compose e por isso não interpolam.
- **Fica, com um comentário** no `.env.example` (sessão principal; o hook bloqueia o ficheiro a todos os agentes): "used only by the docker run commands (migrate); the compose api builds its own URL from POSTGRES_*". O risco de dessincronização passa a afetar **só o `migrate`**, que falha logo com um erro de autenticação.
- **Sai do `.env` quando houver a imagem do `migrate`** (P2): aí o `migrate` também passa a correr pelo compose (um serviço com `profiles`), e a duplicação desaparece de vez.
- **Desvio em relação ao plano 4 (secção 12):** a promessa "a linha sai do `.env`" fica **cumprida para a API e adiada para o `migrate`**. P2 pede a aprovação.

### 3.4 Docker secrets ou ficheiros vs variáveis de ambiente (D7)

- **Dev (agora): variáveis de ambiente**, montadas pelo compose como em 3.2. O que se ganharia com secrets em ficheiro (não aparecer no `docker inspect`) não compensa o código novo nem a fricção: a password é descartável, a base só tem dados sintéticos e só se chega a ela pelo `127.0.0.1`.
- **Produção (#30): segredos em ficheiro.** Duas opções a decidir no #30, ambas sem a password no ambiente nem no `docker inspect`:
  1. **`passfile` do libpq:** o `DATABASE_URL` vai **sem password** e com `passfile=/run/secrets/<nome>`; o pgx lê o ficheiro (o `pgpassfile` já está no `go.mod` como dependência indireta do pgx). **Zero código.** **Por verificar:** que o pgx aceita o parâmetro `passfile` no URL e se verifica as permissões do ficheiro.
  2. **`DATABASE_URL_FILE`:** o `loadConfig` lê o URL de um ficheiro. É pouco código, mas é código de segredos, que precisa de testes.
  - Em qualquer dos casos, a origem do ficheiro é o `secrets:` do Compose (no modo sem swarm é um *bind mount* de um ficheiro do host; **por verificar** as permissões no Docker Desktop e no servidor).
- **Proposta:** acrescentar ao checklist do #30: "segredos da API e do `migrate` em ficheiro (passfile ou `*_FILE`), nunca em variáveis de ambiente".
- **Não contradiz o #30:** este plano não mexe em roles (a API continua a ligar como `outsy`, superuser, que é o I1/I2 da `0004`), deixa o `sslmode=disable` marcado como só local, e não toca em configuração de produção.

---

## 4. `.dockerignore` (`backend/.dockerignore`, backend-dev)

- **Fica em `backend/`**, porque o `.dockerignore` que conta é o da raiz do contexto.
- **Lista do que entra (allowlist), não do que sai:** a primeira linha é `*` (exclui tudo) e depois só se reabre o que o build precisa: `go.mod`, `go.sum`, `cmd/` e `internal/`. Por fim volta-se a excluir o que não faz falta dentro dessas pastas: `**/*_test.go`, `**/testdata/` e os pacotes só de testes (`internal/dbtest/`, `internal/seedtest/`).
  - **Porquê allowlist:** um ficheiro novo em `backend/` (um `.env` esquecido, um `bin/` com binários, um dump) **fica fora por defeito**. Numa lista de exclusões, ficava dentro até alguém se lembrar de o acrescentar.
  - **Preço:** um pacote novo fora de `cmd/` e `internal/` não entra até se mexer no `.dockerignore`. O build falha logo e com um erro claro. Se um pacote de produção importar o `dbtest` por engano, o build da imagem também falha: é um aviso útil.
- **O `infra/.env`, o `.git`, o `docs/` e os outros** já ficam fora pelo contexto (1.1). O `.dockerignore` é a segunda barreira, para o que estiver **dentro** de `backend/`.
- **Como testar o que entra no contexto:** C16 (um build descartável que lista os ficheiros recebidos). **Como testar que o `.env` não está na imagem:** C14 e C15.

---

## 5. Logs do `/healthz` a `debug` (D9, backend-dev)

### 5.1 Onde mexe

- **`logAccess`** (`backend/cmd/api/http.go`), que escreve a linha `request` de cada pedido. Hoje usa sempre `slog.LevelInfo`.
- **Regra:** o nível passa a `slog.LevelDebug` **só quando** `r.Pattern == "GET /healthz"` **e** `status == 200`. Em tudo o resto fica `Info`.
  - O `HEAD /healthz` também tem o padrão `GET /healthz`, por isso também desce. Está certo: é o mesmo check.
  - **Um `/healthz` que não dê 200 continua em `Info`** (um 500 de um pânico, por exemplo). Não se perde nenhum sinal de problema.
  - **O `/readyz` fica em `Info`:** nenhum healthcheck o chama de 5 em 5 s, e cada chamada à mão interessa. Se um dia um orquestrador o chamar em ciclo, revê-se.
  - **A linha do `recoverPanics`** passa pelo mesmo `logAccess` com status 500 (ou com `aborted`), por isso nunca desce para `debug`.
  - **Nenhum campo novo** na linha.
- **Com `LOG_LEVEL=debug`**, as linhas do `/healthz` voltam a aparecer, que é o que se quer quando se está a depurar o healthcheck.

### 5.2 Testes primeiro (`http_test.go`)

| Caso | Esperado |
|---|---|
| Logger em `Info`, `GET /healthz` e `HEAD /healthz` | **Nenhuma** linha `request` |
| Logger em `Debug`, `GET /healthz` | Uma linha com `level=DEBUG`, `route="GET /healthz"`, `status=200` e os mesmos campos de sempre |
| Logger em `Info`: `GET /readyz` (200 e 503 com o fake), `POST /healthz` (405), `GET /nope` (404), `POST /places/search` | Uma linha `request` em `INFO` cada |
| Pânico num handler | Os testes atuais dos pânicos continuam verdes (linha em `INFO` com `panic=true`) |

- **Dois testes atuais têm de ser revistos:**
  - **`TestLogRequestsPrivacy`**, caso "matched route", usa `GET /healthz?lat=...` com um logger em `Info`. Com a mudança, não haveria linha nenhuma, e o teste falhava no `json.Unmarshal` de um buffer vazio. **Pior seria uma versão que passasse por não haver log**, porque deixava de provar a privacidade. O backend-dev põe o logger desse teste em `Debug` (ou usa outra rota com padrão), para o teste continuar a ver uma linha e a confirmar que a query não aparece.
  - **`TestLogRequestsMethod`** usa `POST`, `PURGE` e um método enorme sobre o `/healthz`: todos dão 405 (não são `GET /healthz` com 200), por isso continuam em `Info`. O backend-dev confirma que continua verde sem mudanças.
- **Privacidade:** nada muda nas regras de localização. A linha continua a ter só `method`, `route`, `status` e `duration`; o que muda é só o nível.

---

## 6. CI e scan de imagens (D11, D12, P1)

### 6.1 O que entra no CI, e quando

**Neste PR: nada em `.github/`.** Proposta: uma issue nova do infra-ci, **"CI: build da imagem da API"**, logo a seguir ao #15, com:

1. **Um job novo `image`** em `ubuntu-latest`, **sem** `container:` (o job `go` corre dentro da imagem `golang`, que não traz o cliente Docker):
   - `actions/checkout` pelo mesmo SHA de hoje, com `persist-credentials: false`;
   - `docker build backend` **sem push** e sem login em nenhum registo. Isto corre a verificação de versão do Go (1.2), e por isso apanha os PRs do Dependabot que só mexem no `FROM`;
   - **um teste de fumo sem base de dados:** arrancar a imagem com `--read-only --cap-drop ALL --security-opt no-new-privileges --init`, um `DATABASE_URL` falso sem password (o pool só liga quando é preciso) e `API_ADDR=0.0.0.0:8080`, e confirmar que `docker exec <c> /api -healthcheck` sai com 0 e que o `User` da imagem é `65532:65532`;
   - `docker compose -f infra/docker-compose.yml config -q`, com um `POSTGRES_PASSWORD` falso só nesse step (o `:?` falha sem ele). Valida o compose, incluindo os PRs do Dependabot `docker-compose`, que hoje se testam à mão.
   - **Com `docker build` num `run:` e não com a `docker/build-push-action`:** as definições do repo só permitem Actions da GitHub (`verified_allowed: false`, plano 5), por isso as Actions da Docker nem correm.
   - `permissions: contents: read`, como o resto do workflow.
2. **`package-ecosystem: docker` com `directory: /backend`** no `.github/dependabot.yml` (prometido no plano 5, secção 9), com o mesmo `cooldown` de 7 dias. Atualiza o digest da distroless e propõe as subidas da `golang` no `FROM`. **Por verificar:** que o Dependabot atualiza uma referência `tag@sha256` do `gcr.io`.
3. **Se o job `image` passa a check obrigatório** é decisão do David nessa issue (acrescentar ou renomear um job obriga a mexer no ruleset, plano 5).

**Porque não neste PR:** o `.github/` é do infra-ci, e um job novo obriga a decidir sobre o ruleset. Misturar isso com o primeiro Dockerfile e o compose dava um PR maior e mais difícil de rever. Enquanto o job `image` não existir, a verificação de versão corre em cada build local, e a sincronia dos digests confirma-se com o C18.

### 6.2 O que fica para depois

| O quê | Quando | Notas |
|---|---|---|
| **Scan de imagens** | Issue própria, depois do job `image` (P1) | O `produto.md` (§11, ponto 12) já escolhe o **Trivy**, e o scope do `security-reviewer` já inclui `trivy`. Hoje o ganho é pequeno: a distroless `static` quase não tem pacotes do sistema, e o `govulncheck` já cobre o Go (a stdlib e os módulos). O ganho cresce com a imagem Python (#8). **Antes de o ligar, verificar o histórico de segurança da ferramenta e das Actions dela** (por verificar: um incidente de supply chain com as Actions do Trivy reportado em 2026). Correr por imagem com digest num `docker run`, como o gitleaks, nunca por uma Action de terceiros. O Grype (com o Syft) é a alternativa |
| **SBOM** | Com o registo (deploy) | O `docker buildx build --sbom=true` só anexa o SBOM quando há push para um registo ou um exportador OCI |
| **Assinatura** (cosign) | Com o registo (deploy) | Sem registo não há o que assinar nem quem verifique |
| **hadolint** | Quando houver 3 ou mais Dockerfiles (Python, web) | Para um Dockerfile curto, revisto à mão, é mais uma imagem para fixar e atualizar sem ganho real |
| **Arranque do compose completo no CI** (`up --wait` + `curl`) | Opcional, com o job `image` ou mais tarde | Precisa da imagem PostGIS (é grande) e de migrações; o teste de fumo sem base de dados já prova o binário, a imagem e o healthcheck |

---

## 7. Ficheiros, donos e PR

### 7.1 PR do #15 (`feat/15-api-docker`)

Nenhum ficheiro tem dois donos.

| # | Ficheiro | Dono | Mudança |
|---|---|---|---|
| 1 | `docs/plans/15-api-docker.md` | architect | Este plano |
| 2 | `docs/adr/0006-imagem-e-healthcheck-dos-servicos-go.md` | architect | Estado "Aceite" neste PR (decidido pelo David, 12 dez 2026) |
| 3 | `backend/cmd/api/healthcheck.go` (novo) | backend-dev | Secção 2.4 |
| 4 | `backend/cmd/api/healthcheck_test.go` (novo) | backend-dev | Secção 8.1 |
| 5 | `backend/cmd/api/main.go` | backend-dev | Escolha do modo pelos argumentos (2.4, ponto 1) |
| 6 | `backend/cmd/api/http.go` | backend-dev | Nível do `logAccess` (5.1) |
| 7 | `backend/cmd/api/http_test.go` | backend-dev | Secção 5.2 |
| 8 | `backend/Dockerfile` (novo) | backend-dev | Secção 1 |
| 9 | `backend/.dockerignore` (novo) | backend-dev | Secção 4 |
| 10 | `backend/README.md` | backend-dev | Secção nova "Container image" (como construir e o que a imagem garante); o modo `-healthcheck`; a linha do Dockerfile na lista "Updating Go" (o digest da `golang` passa a viver também lá; o da distroless passa a ser atualizado pelo Dependabot depois da issue do CI); no "API with the database", dizer que o compose passa a ser a forma normal e que este `docker run` ocupa a mesma porta (`docker compose ... stop api` antes) |
| 11 | `infra/docker-compose.yml` | infra-ci | Secções 2 e 3.2 |
| 12 | `infra/README.md` | infra-ci | O serviço `api`: porta, `--build`, healthcheck, como ver os logs, como ver as linhas de debug (`LOG_LEVEL`), a ordem stack → migrações |
| 13 | `infra/.env.example` | **sessão principal** | Só o comentário da 3.3 na linha `DATABASE_URL`. O hook bloqueia o ficheiro a todos os agentes (achado do plano 2) |
| 14 | `CLAUDE.md` ("Comandos") | sessão principal | `up -d --build --wait` (a stack passa a construir a API); `logs api`; nota de que o `docker run` da API ocupa a mesma porta do serviço `api` |
| 15 | `docs/security/reviews/0015-api-docker.md` (novo) | security-reviewer | Aplica-se: containers, segredos, rede |

- **Sem mudanças:** `api/openapi.yaml`, `db/`, `backend/internal/`, `backend/go.mod` e `go.sum` (zero dependências novas: `flag` e `net/http` são da stdlib), `.github/`, `apps/web/`, `services/ai/`.
- **Pedidos de acesso a scopes: nenhum.** O backend-dev escreve em `backend/` e lê `infra/`; o infra-ci escreve em `infra/`; o `.env.example` e o `CLAUDE.md` são da sessão principal, como nos planos 2, 4 e 25 (confirmado no `.claude/hooks/scopes.json`).
- **web-dev e ai-dev:** não entram.

### 7.2 Ordem dentro do PR (testes primeiro), um commit por passo

1. **backend-dev: testes vermelhos** (`healthcheck_test.go`, casos novos e revistos do `http_test.go`) e o mínimo para compilar (um `healthcheck` que devolve sempre erro). Commit `test(api): add healthcheck mode and healthz log level tests`.
2. **backend-dev: implementação** até ficar verde (`healthcheck.go`, `main.go`, `http.go`). Commits `feat(api): add -healthcheck mode` e `feat(api): log healthz requests at debug level`.
3. **backend-dev: Dockerfile e `.dockerignore`.** Antes de passar ao infra-ci, confirma a imagem sozinha (C2, C3 e C14 a C17, com `docker build -t outsy-api backend`). Commit `feat(api): add container image`.
4. **infra-ci: serviço `api` no compose.** Commit `feat(infra): add api service to compose`.
5. **Documentação:** backend-dev (`backend/README.md`), infra-ci (`infra/README.md`), sessão principal (`CLAUDE.md`, `.env.example`). Um commit por dono, `docs: ...`.
6. **Verificação final:** os critérios C1 a C20 e o teste de privacidade da secção 9.
7. **code-reviewer** → **security-reviewer** → a sessão principal resume e explica → o David faz push e abre o PR (`Closes #15`).

**Um PR ou dois?** Proposta: **um**, com commits por dono (P3). O código Go novo é pequeno, e o Dockerfile e o compose só se testam a sério juntos. Partir em dois obrigava, pela regra "uma issue, um PR", a abrir mais uma issue (como no #33). O CI fica numa issue à parte (6.1).

---

## 8. Testes

### 8.1 Unitários (`healthcheck_test.go`, stdlib, table tests)

Servidores com `httptest.NewServer` (escutam em `127.0.0.1`); o `API_ADDR` aponta para a porta deles. Os prazos vêm de um contexto do teste, sem `time.Sleep`.

| Caso | Esperado |
|---|---|
| Servidor responde `200` | `nil` |
| Servidor responde `503` | erro |
| Servidor responde `301` para outro servidor que dá `200` | erro (não segue redirects) |
| Nada a escutar na porta (listener fechado) | erro |
| Servidor que nunca responde, contexto do teste com 100 ms | erro em menos de ~1 s |
| `API_ADDR=0.0.0.0:<porta>` e `API_ADDR=:<porta>` | liga a `127.0.0.1:<porta>` e devolve `nil` |
| O pedido que chega ao servidor | `GET /healthz`, sem query |
| Config inválida (`LOG_LEVEL=loud`) | erro, e o servidor não recebe nenhum pedido |
| `DATABASE_URL` com a password `probe-secret` e servidor a dar `503` | a mensagem de erro não contém `probe-secret` |

Sem testes novos: a escolha do modo no `main` (o `flag` da stdlib, verificada à mão no C9), e a imagem e o compose, que se testam com os critérios da secção 9.

### 8.2 Unitários (`http_test.go`)

Secção 5.2.

### 8.3 Integração

**Sem mudanças.** O `/healthz` e o `/readyz` não mudam de comportamento; o comando de integração do `CLAUDE.md` tem de continuar verde.

### 8.4 À mão

Secção 9. Os pontos que só se veem à mão: o `healthy` real, o `stop` gracioso dentro do container, a ausência de shell, o tamanho da imagem e os logs sem linhas do `/healthz`.

---

## 9. Critérios de aceitação (PowerShell, na raiz do repo)

Antes de começar: a stack em baixo (`docker compose -f infra/docker-compose.yml down`) e nenhum `docker run` da API a ocupar a porta 8080. A imagem chama-se `outsy-api`, o nome que o Compose v2 lhe dá (projeto `outsy` + serviço `api`); **por verificar** com `docker image ls` depois do C1, e se o nome for outro, troca-se nos comandos abaixo.

```powershell
$C   = @("-f", "infra/docker-compose.yml")
$GO  = "golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb"
```

**Imagem**
- [ ] **C1. Build.** `docker compose @C build api` termina sem erros (a verificação de versão do Go corre e passa).
- [ ] **C2. Tamanho.** `docker image ls outsy-api --format '{{.Size}}'`: anotar o valor no PR. Espera-se na ordem dos 10 a 25 MB (**por verificar**); **mais de 50 MB quer dizer que a imagem final não é a distroless** e falha o critério.
- [ ] **C3. Utilizador e entrypoint da imagem.** `docker image inspect outsy-api --format '{{.Config.User}} {{json .Config.Entrypoint}}'` → `65532:65532 ["/api"]`.

**Arranque**
- [ ] **C4.** `docker compose @C up -d --build --wait` termina com código 0 (`$LASTEXITCODE`), e `docker compose @C ps` mostra o `db` e a `api` como `healthy`.
- [ ] **C5. Porta só no loopback.** `docker compose @C port api 8080` → `127.0.0.1:8080`.
- [ ] **C6. Pedidos.** `curl.exe -i http://127.0.0.1:8080/healthz` → `200 {"status":"ok"}`, com `Cache-Control: no-store`.

**Endurecimento** (com `$API = docker compose @C ps -q api`)
- [ ] **C7.** `docker inspect $API --format '{{.Config.User}} ro={{.HostConfig.ReadonlyRootfs}} cap={{.HostConfig.CapDrop}} sec={{.HostConfig.SecurityOpt}} init={{.HostConfig.Init}}'` → `65532:65532 ro=true cap=[ALL] sec=[no-new-privileges:true] init=true`. E `docker compose @C top api` mostra o processo da API com o UID `65532`.
- [ ] **C8. Sem shell e saudável com o FS só de leitura.** `docker compose @C exec api sh` falha com "executable file not found" (ou parecido); `docker compose @C exec api /api -healthcheck; $LASTEXITCODE` → `0`; `docker inspect $API --format '{{.State.Health.Status}}'` → `healthy`.
- [ ] **C9. Argumento desconhecido não arranca o servidor.** `docker run --rm outsy-api -nope; $LASTEXITCODE` → `2`, e não aparece "api listening".

**Base de dados**
- [ ] **C10. Readiness.** `curl.exe -i http://127.0.0.1:8080/readyz` → `200`. Depois `docker compose @C stop db`; o `/readyz` dá `503` em ~2 s **e** a `api` continua `healthy` passados 20 s (prova de que o healthcheck usa a liveness). `docker compose @C up -d --wait` volta a pôr tudo verde.
- [ ] **C11. A API só recebe o `DATABASE_URL`, e não o `POSTGRES_PASSWORD`** (mostra só os nomes, nunca os valores):
  ```powershell
  docker inspect $API --format '{{range .Config.Env}}{{println .}}{{end}}' | Select-String -Pattern '^(DATABASE_URL|POSTGRES_PASSWORD)=' | ForEach-Object { $_.Line.Split('=')[0] }
  ```
  → só `DATABASE_URL`.

**Shutdown e logs**
- [ ] **C12. Paragem graciosa.** `(Measure-Command { docker compose @C stop api }).TotalSeconds` → bem menos de 10; `docker inspect $API --format '{{.State.ExitCode}}'` → `0`; `docker compose @C logs api | Select-String -SimpleMatch '"shutting down"', '"stopped"'` encontra as duas linhas. Depois `docker compose @C up -d --wait`.
- [ ] **C13. Logs em JSON e sem o `/healthz`.** Esperar 30 s depois do arranque (6 healthchecks). `docker compose @C logs --no-log-prefix api` só tem linhas que começam por `{`; `docker compose @C logs api | Select-String -SimpleMatch 'GET /healthz'` não devolve nada; depois de um `curl.exe -s http://127.0.0.1:8080/readyz`, `docker compose @C logs api | Select-String -SimpleMatch 'GET /readyz'` devolve uma linha `INFO`.

**Segredos e contexto**
- [ ] **C14. Nada de segredos na imagem.** `docker history --no-trunc outsy-api | Select-String -Pattern 'PASSWORD|DATABASE_URL|\.env'` não devolve nada; `docker image inspect outsy-api --format '{{json .Config.Env}}'` não tem `DATABASE_URL` nem `POSTGRES_*`.
- [ ] **C15. Ficheiros da imagem.** Lista o sistema de ficheiros da imagem (o ficheiro vai para o disco e não por um pipe, que no Windows PowerShell 5.1 estraga dados binários):
  ```powershell
  $id = docker create outsy-api
  docker export -o "$env:TEMP\outsy-api.tar" $id
  docker rm $id
  tar -tf "$env:TEMP\outsy-api.tar" | Select-String -Pattern '\.env|\.go$|go\.mod|migrations'   # nada
  tar -tf "$env:TEMP\outsy-api.tar" | Select-String -Pattern '^api$'                            # a linha "api"
  Remove-Item "$env:TEMP\outsy-api.tar"
  ```
- [ ] **C16. O que entra no contexto de build.** Um build descartável que só lista o contexto (nada fica guardado com nome):
  ```powershell
  "FROM $GO`nCOPY . /ctx`nRUN find /ctx -type f | sort" | docker build --no-cache --progress=plain -f - backend
  ```
  Só aparecem `go.mod`, `go.sum` e ficheiros `.go` de `cmd/` e `internal/`, nenhum `_test.go`, nenhum `.env`, nada de `dbtest`/`seedtest`. Depois, `docker image prune -f` para limpar a imagem sem nome.
- [ ] **C17. Binário reprodutível (uma vez).** Dois builds sem cache dão o mesmo binário:
  ```powershell
  foreach ($n in 1, 2) {
    docker build --no-cache -q -t "outsy-api:repro$n" backend
    $id = docker create "outsy-api:repro$n"; docker cp "${id}:/api" "$env:TEMP\api$n"; docker rm $id
  }
  (Get-FileHash "$env:TEMP\api1").Hash -eq (Get-FileHash "$env:TEMP\api2").Hash   # True
  Remove-Item "$env:TEMP\api1", "$env:TEMP\api2"; docker rmi outsy-api:repro1 outsy-api:repro2
  ```
  Se der `False`, não bloqueia o merge: anota-se no PR e corrige-se a premissa da secção 1.5.

**Ficheiros**
- [ ] **C18. Um só digest da `golang`.**
  ```powershell
  Select-String -Path .github\workflows\ci.yml, backend\README.md, CLAUDE.md, backend\Dockerfile -Pattern 'golang:\d+\.\d+\.\d+@sha256:[0-9a-f]{64}' -AllMatches | ForEach-Object { $_.Matches.Value } | Sort-Object -Unique
  ```
  → uma só linha.
- [ ] **C19. Sem segredos nem atalhos no Dockerfile e no compose.** `Select-String -Path backend\Dockerfile -Pattern '(?i)^\s*(ARG|ENV)\b.*(pass|secret|token|url)|\.env|^# syntax'` não devolve nada; `Select-String -Path infra\docker-compose.yml -Pattern 'env_file|args:|docker\.sock|CMD-SHELL.*api'` não devolve nada; o digest da distroless no `Dockerfile` foi obtido com `docker buildx imagetools inspect` (o backend-dev diz no relatório o comando e o output).

**Qualidade (comandos do `CLAUDE.md`)**
- [ ] **C20.** Testes rápidos, testes de integração, os dois `govulncheck` e o gitleaks, todos verdes; `docker ps -a --filter label=org.testcontainers=true` vazio no fim.

**Privacidade (passo 7 do plano 25, agora com o compose):** com as migrações aplicadas, uma pesquisa (`POST /places/search` com `41.5503`, `-8.4270`) e depois `docker compose @C logs api 2>&1 | Select-String -SimpleMatch "41.5503", "-8.427"` não devolve nada.

---

## 10. Riscos

| Risco | Efeito | Mitigação |
|---|---|---|
| `docker compose up -d --wait` sem `--build` usa uma imagem antiga | A API corre código velho sem aviso | `--build` nos comandos do `CLAUDE.md` e do `infra/README.md`; com a cache do BuildKit custa segundos |
| O primeiro `up` passa a compilar a API | 1 a 2 minutos e precisa de internet (módulos) | Uma vez; depois a cache. Fica escrito no `infra/README.md` |
| Porta 8080 ocupada pelo `docker run` da API do README | O `up` falha com "port is already allocated" | Nota no `backend/README.md` e no `CLAUDE.md` (7.1, linhas 10 e 14) |
| A API arranca sem as migrações aplicadas | `/places/search` dá 500 (a tabela não existe), mas o `/healthz` e o `/readyz` dão 200 | Igual ao `docker run` de hoje; as migrações são um passo à parte (ADR 0003). O `infra/README.md` lembra a ordem |
| Dependabot sobe a `golang` no `FROM` sem mexer no `go.mod` | Imagem e CI com versões diferentes | A verificação de versão dentro do build falha (1.2); com o job `image` (6.1) falha no PR |
| Digests da `golang` diferentes no Dockerfile e no CI (a mesma tag) | Diferenças de pacotes Debian entre o build da imagem e o CI | O mesmo Go, por isso inofensivo; o C18 confirma a sincronia neste PR; a lista "Updating Go" inclui o Dockerfile |
| **O digest da `golang` fica fixado em quatro sítios** (`ci.yml` nos dois jobs, `backend/README.md`, `CLAUDE.md`, e agora o `backend/Dockerfile`) | Uma subida do Go atualizada só em alguns deles deixa o CI, a imagem e os comandos locais com versões ou digests diferentes. O Dependabot `docker` **só cobre o Dockerfile**: o `ci.yml` usa `container:`, que ele não lê, e os `.md` não os lê de todo | Mitigação parcial: a verificação de versão dentro do build (1.2) falha se o Dockerfile divergir do `go.mod`, e o C18 confirma a sincronia dos quatro neste PR. **A lista "Updating Go" (procedimento de subida do Go) passa a ter o Dockerfile como quarto item**, e a issue do CI acrescenta um check que compara o digest `golang` dos quatro ficheiros. Sem esse check, o risco fica aceite e documentado |
| O healthcheck usa a liveness | O `up --wait` não prova a ligação à base de dados | C10 verifica o `/readyz` à mão; decisão consciente (2.6) |
| Password no `docker inspect` e no `docker compose config` | Quem tem acesso ao Docker do David vê-a | Aceite em dev (I6 da `0004`): quem tem o Docker já é root na prática. Produção com ficheiros (3.4, #30) |
| A API fica sempre de pé enquanto a stack corre | Mais tempo exposta ao DNS rebinding (I2 da `0003`, N4 da `0025`) | Só serve o catálogo público e o que o atacante envia; o gatilho continua a ser "haver dados privados sem sessão" |
| O container tem saída para a internet | Um RCE podia exfiltrar | A API não faz pedidos externos; restringir a saída é do deploy (#30). Sem shell nem ferramentas, um RCE fica mais difícil de explorar |
| Kernel partilhado (fuga do container) | O host fica exposto | Não-root, `cap_drop: ALL`, `no-new-privileges`, FS só de leitura, sem socket do Docker. O resto é o Docker Desktop (WSL2) |

### STRIDE rápido

| Ameaça | Cenário | Mitigação |
|---|---|---|
| **S**poofing | Sem autenticação: qualquer processo do PC (ou um site por DNS rebinding) chama a API | Só em `127.0.0.1`; endpoints de catálogo público, `/healthz` e `/readyz` sem detalhes. O I2 continua aberto, com o mesmo gatilho |
| **T**ampering | Imagem base ou toolchain trocadas; módulos adulterados; o processo reescreve o binário | `golang` e distroless por digest; `go.sum` verificado no build; nenhuma linha `# syntax` sem digest; binário do root com FS só de leitura |
| **R**epudiation | Menos linhas de log | Só o `/healthz` com 200 desce para `debug`; tudo o resto, incluindo um `/healthz` falhado, fica em `INFO` |
| **I**nformation disclosure | Segredos na imagem, no contexto de build, no `docker inspect`, nos logs ou na saída do healthcheck; coordenadas nos logs | Contexto `backend/` + allowlist (C14 a C16); a API já não recebe o `POSTGRES_PASSWORD` (C11); saída do healthcheck fixa; regras de privacidade sem mudanças (teste revisto em 5.2). **Resíduo aceite:** o `DATABASE_URL` no `docker inspect` e no `docker compose config` |
| **D**enial of service | Flood à API; pool cheio | O healthcheck não toca no pool (2.6); sem limites de recursos em dev (2.2); rate limit e limites no #30 |
| **E**levation of privilege | Código da API comprometido ganha root no container ou no host | UID 65532, `cap_drop: ALL`, `no-new-privileges`, FS só de leitura, sem shell, **o socket do Docker nunca é montado na API** (o C19 confirma no compose), `init` do próprio Docker |

---

## 11. Alternativas descartadas

| Alternativa | Porque não |
|---|---|
| Contexto de build na raiz | O `.dockerignore` passava a ser a única barreira entre o `infra/.env` (e o `.git`) e o builder (1.1) |
| `.dockerignore` com lista de exclusões | Um ficheiro novo entra por defeito; com allowlist fica fora (4) |
| `scratch`, Alpine, Debian slim, distroless `:debug` | ADR 0006 e 1.3 |
| Alias `static:nonroot` sem a versão do Debian | Muda de Debian sem aviso, por baixo de um digest que o Dependabot atualiza |
| Segundo binário, `wget`/`curl` estático, sem healthcheck | 2.4 e ADR 0006 |
| Healthcheck contra o `/readyz` | 2.6 e S1 da `0025` |
| Healthcheck com o URL por argumento (`api -healthcheck http://...`) | A porta ficava repetida no compose, e o binário passava a ser um cliente HTTP genérico dentro do container |
| `HEALTHCHECK` no Dockerfile | Os tempos afinam-se por ambiente; o compose já é onde está o do `db` |
| `cmd/migrate` na imagem da API, ou um target `migrate` já | 1.4 |
| `env_file: .env` no serviço `api` | Passava o `POSTGRES_PASSWORD`, que a API não usa; e mantinha a password duplicada |
| `DATABASE_URL: ${DATABASE_URL}` (reaproveitar a linha do `.env`) | Passava só uma variável, mas a password continuava em dois sítios e podia ficar diferente da do `db` |
| `PGPASSWORD` separado do URL | O pgx lê-o do ambiente do processo, por fora do `getenv` injetado (os testes deixavam de o controlar), e continuava no `docker inspect` |
| Docker secrets em dev | Código novo (ou passfile) sem ganho real numa base local de dados sintéticos (3.4) |
| `tmpfs: /tmp` por precaução | A API não escreve em disco; sem `tmpfs` o FS fica totalmente só de leitura (2.1) |
| `restart: unless-stopped` | Esconde quedas em dev; o `db` também não tem (plano 2) |
| Limites de recursos já | Sem medições (2.2) |
| `stop_grace_period` e `stop_signal` explícitos | Repetiam os defaults; o comentário liga o `shutdownTimeout` ao default (2.3) |
| `user:` também no compose | Duas fontes para o mesmo valor; o Dockerfile é a fonte |
| `image: outsy-api:dev` no compose | Pode tentar um pull antes de construir (por verificar); sem `image:` o Compose dá o nome sozinho |
| `go mod download` numa camada | Descarregava também os módulos só dos testes (testcontainers); a cache do BuildKit já faz o trabalho |
| CI e scan neste PR | 6.1 e P1 |
| `docker/build-push-action` | Só são permitidas Actions da GitHub (plano 5) |
| hadolint já | 6.2 |
| `API_HOST_PORT` (porta configurável, como a do `db`) | Ninguém pediu; o plano 3 perguntou e a 8080 está livre. É uma linha, quando fizer falta |

---

## Decisões para o David aprovar

1. **D1.** Imagem final **distroless `static-debian13:nonroot`**, por digest, com `USER 65532:65532` (ADR 0006).
2. **D2.** Healthcheck pelo **próprio binário** (`api -healthcheck`), loopback e `/healthz` fixos, saída 0/1; argumentos desconhecidos saem com 2 sem arrancar o servidor (ADR 0006).
3. **D3.** O healthcheck usa o **`/healthz`**, não o `/readyz`.
4. **D4.** Contexto de build **`backend/`** e `.dockerignore` em **allowlist**.
5. **D5.** A imagem leva **só o `cmd/api`**; o `migrate` e as migrações ficam para uma issue própria (P2).
6. **D6.** O compose **monta o `DATABASE_URL`** a partir de `POSTGRES_*`; o serviço `api` **não usa `env_file`** e não recebe o `POSTGRES_PASSWORD`; a linha `DATABASE_URL` do `.env` fica só para os comandos `docker run`, com um comentário.
7. **D7.** Segredos por variáveis de ambiente **em dev**; **em ficheiro em produção** (passfile ou `*_FILE`), a acrescentar ao checklist do #30.
8. **D8.** Serviço `api` com `read_only` sem `tmpfs`, `cap_drop: ALL`, `no-new-privileges`, `init: true`, porta em `127.0.0.1`, `depends_on: service_healthy`, sem `restart`, **sem limites de recursos** (P5), sinais e prazo por defeito.
9. **D9.** O `/healthz` com 200 passa a `debug`; tudo o resto fica em `info`.
10. **D10.** `-trimpath`, `-ldflags="-s -w"`, `CGO_ENABLED=0`; o binário é reprodutível, o digest da imagem não (1.5).
11. **D11.** A sincronia da `golang`: verificação de versão dentro do build, a linha do Dockerfile na lista "Updating Go" e o Dependabot `docker` na issue do CI.
12. **D12.** **Um PR** para o #15 (backend-dev, infra-ci e sessão principal, com commits por dono); o CI (job `image`, `compose config`, Dependabot `docker`) numa **issue nova do infra-ci**, logo a seguir.
13. **D13.** O ADR 0006 passa a "Aceite" neste PR (revisto pelo David a 12 dez 2026, em vez de esperar pelo commit de merge).

## Perguntas ao David

1. **P1. Scan de imagens:** abro uma issue própria "scan da imagem da API (Trivy)", para depois da issue do CI? O `produto.md` já diz Trivy; a proposta é correr por imagem com digest (sem Action), verificar primeiro o histórico de segurança da ferramenta, e deixar o SBOM e a assinatura para quando houver registo.
2. **P2. Imagem do `migrate`:** aceitas adiá-la para uma issue antes do deploy (proposta)? Consequência: a linha `DATABASE_URL` fica no `infra/.env` (só para o `migrate`), e a promessa do plano 4 ("a linha sai do `.env`") fica cumprida só para a API. A alternativa é fazê-la já, com um serviço `migrate` no compose, o que dobra este PR.
3. **P3. PRs:** um PR para o #15 e uma issue nova para o CI (proposta)? E o job `image` deve passar a check obrigatório quando existir?
4. **P4. A API arranca com o `docker compose up`** (proposta, é o que a issue e a saída da Fase 0 pedem), ou preferes que fique atrás de um `profile` e só arranque quando pedires? Com a proposta, o primeiro `up` demora 1 a 2 minutos a compilar e precisa de internet.
5. **P5. Limites de recursos em dev:** nenhum por agora (proposta) ou `pids_limit: 256` e `mem_limit: 256m` já?

## Decisões do David (12 dez 2026)

D1 a D13 aprovadas, com estas respostas e acrescentos:

- **P1:** sim, issue própria para o scan da imagem (Trivy), depois da issue do CI. **Antes de a escrever, verificar o incidente de 2026** (ver "Factos verificados" abaixo).
- **P2:** sim, a imagem do `migrate` fica adiada. O `DATABASE_URL` do `.env` fica só para o `migrate`. Registado no ADR 0006.
- **P3:** um PR para o #15 e uma **issue nova para o CI**; o job `image` só passa a check obrigatório **depois de ter corrido verde uma vez**.
- **P4:** a API arranca com o `docker compose up`, **sem `profile`**.
- **P5:** **sim, limites em dev: `pids_limit: 256` e `mem_limit: 256m`**. Isto substitui a decisão "sem limites" de D8 e a secção 2.2. Medir o uso real (`docker stats`) e ajustar se a API reiniciar por falta de memória; os números definitivos ficam para o #30.
- **Branch e PR:** `feat/15-api-docker`, levando este plano e o ADR 0006. O ADR 0006 fica "Aceite" **neste PR** (D13, revista pelo David a 12 dez 2026).
- **Risco novo** (secção 10): o digest da `golang` fixado em quatro sítios.

### Factos verificados (12 dez 2026)

- **Imagem final:** `gcr.io/distroless/static-debian13:nonroot` e o alias `static:nonroot` têm hoje o **mesmo** digest do índice, `sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5`; `static-debian12:nonroot` tem outro (`sha256:afa5c872…57f7ab`). A imagem `golang:1.27.5` é Debian trixie (13), por isso usa-se **`static-debian13`**, com o digest acima.
- **UID:** a variante `nonroot` define `User=65532` (numérico). `Entrypoint` e `Cmd` vazios; `SSL_CERT_FILE` aponta para o bundle de CAs; tamanho 6,6 MB.
- **#35** é a issue sobre o `scopes.json` e o `bash: "any"`, não os logs do Postgres. Os `log_parameter_*` (S2 da `0025`) estão no checklist da #30, e podem mexer no mesmo `docker-compose.yml` que este PR: um PR depois do outro, nunca em paralelo.
- **Incidente do Trivy (março de 2026, CVE-2026-33634, GHSA-69fq-xp46-6x23):** o atacante reescreveu 76 das 77 tags do `aquasecurity/trivy-action` e todas as do `setup-trivy`, publicou um Trivy v0.69.4 malicioso e imagens v0.69.5 e v0.69.6 no Docker Hub. Versões seguras: Trivy até v0.69.3, `trivy-action` v0.35.0, `setup-trivy` v0.2.6. **Quem fixou a Action por SHA ainda foi apanhado**, porque ela chamava o `setup-trivy` por tag móvel. Consequência para a issue do scan: **não usar a Action**; correr o Trivy por imagem com digest, numa versão fixada, e rever o advisory antes. Fonte: https://github.com/aquasecurity/trivy/security/advisories/GHSA-69fq-xp46-6x23
- **`infra/.env.example`** (lido pela sessão principal): tem `POSTGRES_USER`, `POSTGRES_DB`, `POSTGRES_PASSWORD`, `POSTGRES_HOST_PORT` e o `DATABASE_URL` com o comentário "Used by the Go API and cmd/migrate". Esse comentário passa a dizer só `cmd/migrate` (3.3).

## Dúvidas por confirmar (implementação)

- Os restantes "por verificar" do plano (tamanho da imagem, `additional_contexts`, `pull_policy`, Dependabot com `gcr.io`, `passfile` no pgx, efeito do `-s -w` no `govulncheck -mode=binary`, frontend do BuildKit sem `# syntax`) são verificados na implementação e o resultado regista-se no PR.

## Para issues seguintes (não fazer agora)

- **Issue do CI (infra-ci):** secção 6.1.
- **Scan, SBOM e assinatura:** secção 6.2 (P1).
- **Imagem do `migrate`:** target no mesmo Dockerfile com `COPY --from=migrations` (contexto com nome), serviço `migrate` no compose com `profiles`, e a linha `DATABASE_URL` sai do `.env` (P2). Ligar ao #30 (role próprio do `migrate`).
- **#30 (release-blocker):** acrescentar ao checklist: segredos em ficheiro (3.4), limites de recursos medidos (2.2), saída de rede restrita, redes separadas com o Caddy, e o `sslmode=verify-full` com os certificados CA que a distroless já traz.
- **#6 (`cmd/worker`):** usa o mesmo modelo de imagem e de healthcheck (ADR 0006). Se o worker não tiver servidor HTTP, o healthcheck dele decide-se no plano do #6.
- **#7 (web):** em dev o Nuxt faz proxy para `127.0.0.1:8080`, que agora é o serviço `api`. Se o web entrar no compose, usa `http://api:8080` pela rede interna.
