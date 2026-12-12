# Revisão de segurança: #15 API Go no Docker Compose

- **Branch:** `feat/15-api-docker` (diff não commitado)
- **Âmbito:** `backend/Dockerfile` e `backend/.dockerignore` (novos, foco), `backend/cmd/api/healthcheck.go` e `healthcheck_test.go` (novos), `main.go`, `http.go`, `http_test.go`, `infra/docker-compose.yml`, `infra/.env.example` (só o diff), `infra/README.md`, `backend/README.md`, `CLAUDE.md` (diff), plano `docs/plans/15-api-docker.md` e ADR 0006. Contexto: `config.go`, `.github/dependabot.yml`, `.github/workflows/ci.yml` (digests), `.gitignore`.
- **Revisor:** agente `security-reviewer`
- **Data:** 2026-12-12

## Veredicto

**Aprovado.** Não há achados críticos, altos nem médios.

- **Segredos:** nada na imagem, nas camadas, em `ENV`/`ARG` nem em `COPY`. A imagem final só recebe `/out/api` do stage de build. O `infra/.env` está fora do contexto (contexto = `backend/`) e, mesmo que estivesse dentro, a allowlist deixava-o de fora. A API no compose recebe só o `DATABASE_URL`, sem `POSTGRES_PASSWORD` e sem `env_file`.
- **Hardening:** UID 65532 numérico, `read_only`, `cap_drop: ALL`, `no-new-privileges`, `init`, `pids_limit`, `mem_limit`, sem socket do Docker, sem `privileged`, porta só em `127.0.0.1`, imagens por digest.
- **Modo `-healthcheck`:** não serve para SSRF nem aceita nada que um atacante controle (secção própria). Os erros nunca repetem o `DATABASE_URL` (`loadConfig` só devolve mensagens fixas, e o teste `TestHealthcheckErrorHasNoPassword` cobre o caso do URL inválido com password).
- **O que fica por tratar** é de cadeia de fornecimento e de documentação: os digests fixados ninguém os atualiza ainda (S1, baixa hoje, **release-blocker do #30**), o `docker run --env-file` do README dá o `.env` inteiro à API (S2), e o `docker inspect` mostra a password mas só o plano o diz (S3).

Não bloqueia o merge. S1 deve entrar no checklist do #30 e na issue do CI; S2 e S3 são uma frase cada.

## O que foi verificado e como

- **Lido pelo revisor:** `git status` e `git diff` completos, `Dockerfile`, `.dockerignore`, `healthcheck.go`, `healthcheck_test.go`, `main.go` (completo), `config.go`, `http.go` (`logAccess` e chamadores), `docker-compose.yml`, `.github/dependabot.yml`, `.gitignore` (padrões de `.env`, `bin`), plano `15-api-docker.md` inteiro, ADR 0006, relatórios `0025` e `0033` (formato). Listagem de `backend/` e procura de `go:embed`, `os.Getenv`, `os.ReadFile`, `os.Open`, `Debug`, `dbtest|seedtest|testcontainers` em `backend/`.
- **Digests da `golang`:** a mesma linha `golang:1.27.5@sha256:69a66737...` em `ci.yml` (2 jobs), `CLAUDE.md`, `backend/README.md` e `backend/Dockerfile`: sincronizados hoje (procura por regex, equivalente ao C18 do plano).
- **Não executado (ver "O que não verifiquei"):** nenhum build, nenhum teste, nenhum scanner. `govulncheck`, `gitleaks`, `trivy` e `osv-scanner` dão `command not found` no ambiente do revisor, e o Bash do revisor não corre Docker nem Go.

## Threat model (STRIDE) da mudança

| Ameaça | Estado |
|---|---|
| Spoofing | Sem auth, por desenho (catálogo público). Só `127.0.0.1`. Dentro da rede `outsy_default` a porta 8080 é alcançável por qualquer container futuro (N2) |
| Tampering | Imagens por digest, `go.sum` verificado no build, binário do root com FS só de leitura, argumentos desconhecidos nunca arrancam o servidor. Os digests não se atualizam sozinhos (S1) |
| Repudiation | Só o `GET /healthz` com 200 e sem `extra` desce para `debug`. Nada que identifique alguém se perde (N3) |
| Information disclosure | Sem fuga nova encontrada. Resíduo aceite: `DATABASE_URL` em `docker inspect` e `docker compose config` (S3) |
| Denial of service | Healthcheck só toca no `/healthz` (sem pool). `mem_limit` sem `GOMEMLIMIT` e sem `restart` (N4). Rate limit continua para o #30 (S1 da `0025`) |
| Elevation of privilege | UID 65532, sem capabilities, sem novos privilégios, sem shell. A API continua a ligar como superuser (I1 da `0004`, fora deste PR) |

## 1. Segredos

| Ponto | Resultado | Prova |
|---|---|---|
| `ENV`/`ARG` no Dockerfile | Nenhum. O stage final só tem `USER` e `ENTRYPOINT` | `Dockerfile:24-27` |
| Camadas da imagem final | Uma só `COPY --from=build /out/api /api`. O stage de build (com todo o `COPY internal`) é descartado e nunca é a imagem final | `Dockerfile:25` |
| Cache mounts | `--mount=type=cache` vive no builder, não é camada | `Dockerfile:11-12` |
| Contexto de build | `backend/`. O `infra/.env` (e `.git`, `docs/`) ficam fisicamente fora | `docker-compose.yml:34` |
| Allowlist do `.dockerignore` | `*` exclui tudo; reabre `go.mod`, `go.sum`, `cmd/api/`, `internal/`; volta a excluir testes, `testdata/`, `dbtest/`, `seedtest/` | `.dockerignore:3-14` |
| Algo sensível numa pasta permitida | Hoje **não há**: `cmd/api/` só tem `.go`; `internal/` só tem `.go`, `query.sql` e `query.sql.go`; nenhum `go:embed` fora do `cmd/migrate` (que não entra). A prova de que a allowlist trabalha: `backend/bin/api.exe` existe no disco (ignorado pelo git) e fica fora do contexto. Cenário futuro em N1 | Listagem de `backend/`, `Grep go:embed` |
| `.env` na imagem | Impossível: o único ficheiro que chega ao stage final é `/out/api` | `Dockerfile:25` |
| Password no compose | Só por interpolação (`${POSTGRES_PASSWORD:?...}`), na mensagem do `:?` não vai o valor | `docker-compose.yml:42` |
| `POSTGRES_PASSWORD` no ambiente da API | Não: o serviço não tem `env_file` e só define 3 variáveis | `docker-compose.yml:39-42` |
| Visível em `docker inspect` e `docker compose config` | **Sim**, dentro do `DATABASE_URL`. Igual a hoje com o `db` e com o `--env-file` (I6 da `0004`). Aceite e documentado no plano (3.2) e, em parte, no `infra/README.md` (só o `compose config`: ver S3) | `infra/README.md` (secção "API logs") |
| `sslmode=disable` | Explícito e comentado como só local. Com `prefer` (default do pgx) cairia para texto simples sem aviso | `docker-compose.yml:38` |

## 2. Hardening do container e cadeia de fornecimento

| Ponto | Resultado |
|---|---|
| `USER 65532:65532` | Numérico no Dockerfile; o compose não o repete (fonte única). Binário `root:root` 0755, o processo não o reescreve |
| `read_only: true` sem `tmpfs` | Coerente: a API não escreve em disco (nenhum `os.Open`/`ReadFile` em código de produção do `cmd/api`; o `net/http` só usa `/tmp` em multipart, que não lê) |
| `cap_drop: ALL`, `no-new-privileges:true`, `init: true` | Presentes. A 8080 não precisa de `NET_BIND_SERVICE` |
| `pids_limit: 256`, `mem_limit: 256m` | Presentes (decisão P5). Ver N4 |
| Socket do Docker, `privileged`, `network_mode: host`, `volumes` | Nenhum no serviço `api` |
| Porta | `127.0.0.1:8080:8080`. Sem o IP o Docker publicava em todas as interfaces |
| Imagem base | `gcr.io/distroless/static-debian13:nonroot@sha256:8ce6dd87...` e `golang:1.27.5@sha256:69a66737...`, ambas por digest do índice multi-arquitetura. Não verifiquei contra o registo (sem Docker) |
| Sem `# syntax` | Certo: evitava buscar o frontend por tag |
| Verificação de versão do Go no build | `go list -m` contra `go env GOVERSION`: apanha uma `golang` mais nova do que o `go.mod` |
| Compilação | `CGO_ENABLED=0`, `-trimpath`, `-ldflags="-s -w"`. Nada a apontar |
| DNS rebinding (I2 da `0003`) | **Não piorou em tipo, piorou em tempo.** A API não valida `Host` e continua a só servir o catálogo público. Antes só estava de pé quando o David corria o `docker run` à mão; agora está de pé sempre que a stack corre (`up` sem `profile`, decisão P4). A superfície e o dano possível (ler catálogo para coordenadas que o próprio atacante envia) são os mesmos que a N4 da `0025`. O gatilho de reavaliação mantém-se: dados privados sem sessão |

**Risco de cadeia de fornecimento:** ver S1. O digest da `golang` vive em quatro ficheiros (`ci.yml` nos dois jobs, `CLAUDE.md`, `backend/README.md`, `backend/Dockerfile`) e hoje coincidem. O Dependabot `docker` ainda **não** está configurado (`dependabot.yml` só tem `gomod`, `github-actions` e `docker-compose`), por isso nem a distroless nem a `golang` do Dockerfile são atualizadas sozinhas; e mesmo depois de configurado só cobre o Dockerfile (o `ci.yml` usa `container:` e os `.md` não os lê).

## 3. O modo `-healthcheck` como superfície de ataque

| Pergunta | Resposta | Prova |
|---|---|---|
| O que lê? | Só o ambiente (`API_ADDR`, mais o que o `loadConfig` valida), nenhum ficheiro, nenhum argumento além de `-healthcheck` (booleana) | `healthcheck.go:21-26`, `main.go:31-34` |
| Com quem fala? | `http://<host>:<porta>/healthz`, com o host do `API_ADDR` (wildcard vira `127.0.0.1`). Caminho fixo, sem query, método `GET` | `healthcheck.go:30-37`, teste `TestHealthcheckSendsGetHealthz` |
| Pode ser SSRF? | **Não.** Nenhum valor controlado por um atacante entra no URL. O host e a porta vêm do ambiente do container: quem os muda (`docker exec -e` ou editar o compose) já tem o Docker, que é root na prática. Um host nomeado (`localhost:...`) é aceite (teste "named host as is"), mas sem nenhuma entrada externa que o alcance. Mesmo assim o pedido seria sempre `GET /healthz` e a resposta nunca é lida nem impressa (só o código) | `healthcheck.go:37,46-48` |
| Segue redirects? | Não (`ErrUseLastResponse`), testado com um destino que conta pedidos | `healthcheck.go:56`, `TestHealthcheckDoesNotFollowRedirects` |
| Usa proxy? | Não: `Proxy: nil` no `Transport` (zero value não lê `HTTP_PROXY`), testado | `healthcheck.go:55`, `TestHealthClientIgnoresProxyEnvironment` |
| Timeout? | 2 s no contexto, abaixo dos 3 s do compose, testado sem `sleep` do lado do teste | `healthcheck.go:13,35`, `TestHealthcheckHasItsOwnTimeout` |
| Aceita argumentos que o atacante controle? | Só `-healthcheck`. Qualquer outro argumento (flag desconhecida, posicional, `-h`) sai com 2 sem arrancar o servidor | `main.go:31-38`, `TestExecuteUsageErrors` |
| O corpo da resposta? | Nunca lido (só `Body.Close()`), por isso não há consumo de memória por resposta grande | `healthcheck.go:45` |
| Abre o pool? | Não. Só chama `loadConfig` (que analisa o URL, sem ligar) | `healthcheck.go:22` |
| Exit codes | 0 ou 1 (nunca 2, que o Docker reserva); 2 só em erro de uso, que não acontece no compose | `main.go:38-52` |

Observação menor: `-healthcheck=false` arranca o servidor (a flag fica a falso). Inofensivo, não é um argumento controlado por atacante.

## 4. Nível de log do `/healthz` (debug)

- **Condição:** `r.Pattern == "GET /healthz" && status == 200 && len(extra) == 0` (`http.go:233`). Pânico e abort passam `extra`, por isso nunca descem; um 405, 500 ou 503 continua em `INFO`; `HEAD` também desce (mesmo padrão). Cobertura em `TestHealthzLogLevel` e `TestHealthzProblemsStayInfo` (inclui "pânico depois do corpo", que dá 200 no fio).
- **O que se perde:** só a prova positiva de que o healthcheck correu e de que alguém (o próprio PC) bateu no `/healthz`. O log não tem IP de origem nem corpo nem URL, por isso um flood de `/healthz` com 200 não era atribuível a ninguém em `INFO` também. Resposta à pergunta: **não se perde nada de segurança** que existisse antes.
- **Privacidade:** nenhum campo novo (teste `len(line) != 6`). Com `LOG_LEVEL=debug` só aparece essa linha de debug (não há mais nenhum `Debug` no código de produção do `cmd/api`).
- **`TestLogRequestsPrivacy`:** o caso do `/healthz` passou a usar um logger em `debug` e acrescentou o `/readyz` em `info`, por isso continua a ver uma linha e a provar a privacidade em vez de passar com o buffer vazio. Correto.

## 5. Privacidade: localização e `DATABASE_URL`

| Caminho | Resultado | Prova |
|---|---|---|
| Erros do `loadConfig` | Mensagens fixas; o erro do `pgxpool.ParseConfig` (que podia incluir o URL) é descartado | `config.go:61-66` |
| Saída do healthcheck (stderr, vai para `State.Health.Log`) | `api: unhealthy: <erro>`, onde o erro é: status (`healthz answered 503`), erro de rede do `net/http` (só `127.0.0.1:8080` e `/healthz`) ou o erro fixo do `loadConfig`. O erro de `net.SplitHostPort` repete `API_ADDR`, que não é segredo | `healthcheck.go:26-28,47`, `main.go:45` |
| Um erro de parse do `DATABASE_URL` vaza a password para o stderr ou para o `docker inspect`? | **Não.** Verificado em código (mensagem fixa) e em teste (`TestHealthcheckErrorHasNoPassword`, caso `sslmode=bogus`) | acima |
| Erro de uso do `flag` | Repete a flag errada que veio dos argumentos, nunca do ambiente | `main.go:31-34` |
| `run` (arranque normal) | Sem alteração: `database pool: %w` e `listen: %w` não incluem o URL (o `NewWithConfig` não liga), e continua o aviso do `main.go` contra um `QueryTracer` que registe argumentos | `main.go:68-85` |
| Linha de acesso | Só `method`, `route` (padrão), `status`, `duration`. Nunca `r.URL`. Sem alteração | `http.go:229-243` |
| Código novo que escreva localização | Nenhum: o `healthcheck.go` não conhece coordenadas | |
| Logs do compose | Sem localização: o corpo de `POST /places/search` nunca é registado (relatório `0025`) | |

## Estado dos achados

| Id | Tema | Gravidade | Estado |
|---|---|---|---|
| S1 | Digests fixados sem atualização automática, em quatro sítios | Baixa hoje; release-blocker do #30 | Novo (já previsto no plano, secção 10) |
| S2 | O `docker run --env-file infra/.env` do README dá o `.env` inteiro à API | Baixa | Novo |
| S3 | O `docker inspect` mostra a password, e só o plano o diz | Baixa | Novo |
| N1 | A allowlist reabre pastas inteiras, não só `.go` | Info | Novo |
| N2 | A 8080 do container é alcançável por toda a rede `outsy_default` | Info | Novo |
| N3 | O `/healthz` a `debug`: sem perda de segurança | Info | Resposta à pergunta (4) |
| N4 | `mem_limit` sem `GOMEMLIMIT` e sem `restart` | Info | Novo |
| N5 | O healthcheck depende do `DATABASE_URL` por via do `loadConfig` | Info | Novo, para o #30 |

### S1: digests da `golang` e da distroless sem atualização automática. Baixa hoje

- **Prova:** `.github/dependabot.yml` não tem `package-ecosystem: docker` (só `gomod`, `github-actions`, `docker-compose` em `/infra`). O digest da `golang` está em `backend/Dockerfile:3`, `ci.yml:22,66`, `CLAUDE.md` e `backend/README.md`; o da distroless só em `backend/Dockerfile:24`. O plano (6.1, secção 10) adia o Dependabot e o check do CI para uma issue nova.
- **Cenário de ataque:** não é um ataque ativo, é envelhecimento. Passado um mês, a `distroless/static` fixada deixa de receber correções de `ca-certificates` ou `tzdata`, e a toolchain do Go da imagem fica atrás do `govulncheck` do CI quando sair um Go com correções de stdlib (como o #32, GO-2026-7052). Quem atualizar o `ci.yml` e esquecer o Dockerfile (ou o contrário) publica um binário compilado com um Go diferente do que o CI testou. A verificação de versão dentro do build apanha só o caso "Go diferente do `go.mod`", não o "digest diferente do CI com a mesma tag".
- **Impacto hoje:** nulo na prática: imagem local, só em `127.0.0.1`, digests do próprio dia. Torna-se real no primeiro deploy.
- **Correção:** (1) a issue do CI com `package-ecosystem: docker` em `/backend` e `cooldown` de 7 dias; (2) nessa mesma issue, o check que compara o digest `golang` dos quatro ficheiros (o C18 do plano, como step); (3) acrescentar ao checklist do #30: "scan da imagem (Trivy por digest, sem a Action, ver incidente de 2026 no plano) e digests da última semana". Até lá, a lista "Updating Go" do `backend/README.md` já inclui o Dockerfile.
- **Como testar que ficou corrigido:** o Dependabot abre um PR a alterar o `FROM` do Dockerfile (e o PR de uma subida do Go falha se `ci.yml` e Dockerfile divergirem); e o C18 do plano devolve uma só linha:
  ```powershell
  Select-String -Path .github\workflows\ci.yml, backend\README.md, CLAUDE.md, backend\Dockerfile -Pattern 'golang:\d+\.\d+\.\d+@sha256:[0-9a-f]{64}' -AllMatches | ForEach-Object { $_.Matches.Value } | Sort-Object -Unique
  ```

### S2: o `docker run --env-file infra/.env` do README dá o `.env` inteiro à API. Baixa

- **Prova:** `backend/README.md` (secção "Container image") manda correr a imagem com `--env-file infra/.env`. Esse ficheiro tem `POSTGRES_PASSWORD`, `POSTGRES_USER`, `POSTGRES_DB`, `POSTGRES_HOST_PORT` e `DATABASE_URL`. A garantia "a API não recebe o `POSTGRES_PASSWORD`" (D6) só vale no compose.
- **Cenário:** quem corre o comando manual repete o I6 da `0004`: a password do superuser aparece duas vezes no `docker inspect`. Sem consequência extra (é a mesma password, e quem tem o Docker já é root), mas o texto do plano pode levar a pensar que o problema ficou resolvido em todo o lado.
- **Correção:** uma frase no README a dizer que o comando manual é a exceção (e que a forma normal é o compose), ou, mais tarde, deixar de a documentar quando houver a imagem do `migrate` e a linha `DATABASE_URL` sair do `.env` (P2). Não vale a pena um segundo ficheiro de ambiente só para isto.
- **Como testar:** `docker inspect outsy-api --format '{{range .Config.Env}}{{println .}}{{end}}' | Select-String -Pattern '^(DATABASE_URL|POSTGRES_PASSWORD)=' | ForEach-Object { $_.Line.Split('=')[0] }` no contentor do compose deve dar só `DATABASE_URL` (o C11 do plano); no do `docker run` dá os dois, e a frase deve dizê-lo.

### S3: o `docker inspect` mostra a password, e só o plano o diz. Baixa

- **Prova:** `infra/README.md` (secção "API logs") avisa para nunca colar o output de `docker compose config`, mas não diz que `docker inspect <api>` e `State.Health.Log`/`Config.Env` mostram o `DATABASE_URL` com a password. O aviso completo está só no plano (3.2) e na secção 10.
- **Cenário:** o David cola um `docker inspect` num issue ou num chat para pedir ajuda. A password é descartável e a base só tem dados sintéticos, por isso o dano é pequeno; mas é o hábito que interessa quando houver um segredo real.
- **Correção:** acrescentar `docker inspect` à frase do `infra/README.md` ("nunca cole o output de `docker compose config` nem de `docker inspect`"). É texto, do dono do ficheiro (infra-ci).
- **Como testar:** `Select-String -Path infra\README.md -SimpleMatch 'docker inspect'` encontra o aviso.

### N1: a allowlist reabre pastas inteiras, não só `.go`. Info

- **Prova:** `!cmd/api/` e `!internal/` reabrem tudo o que está dentro (incluindo `.env`, dumps, binários), e só depois se tiram os testes. Hoje não há nada sensível lá dentro (secção 1).
- **Cenário futuro:** alguém deixa um `internal/db/dump.sql` ou um `cmd/api/.env.local` (o `.gitignore` só protege o git, não o contexto de build). O ficheiro chega ao builder e ao `COPY internal internal` do stage de build, mas **não** à imagem final (o stage final só copia `/out/api`). O resultado é uma camada com dados na cache local do builder, não uma fuga para uma imagem que se distribua. Por isso Info e não Baixa.
- **Sugestão (opcional):** a allowlist poderia nomear só o que o build usa (`!cmd/api/*.go`, `!internal/**/*.go`), à custa de que o `query.sql` e outros ficheiros deixem de entrar (só o `query.sql.go` faz falta). Se o David quiser, verificar com o C16 do plano antes de mexer, porque a semântica de re-inclusão aninhada do BuildKit tem arestas; não a consegui testar.

### N2: a 8080 do container é alcançável por toda a rede `outsy_default`. Info

- **Prova:** `API_ADDR: 0.0.0.0:8080` e nenhuma rede separada. A porta publicada só está em `127.0.0.1`, mas qualquer container da mesma rede (hoje só o `db`; amanhã Valhalla, o web, o Caddy) pode chamar a API sem auth.
- **Impacto:** nulo hoje (só há `db`). Relevante quando houver mais serviços, em especial se um deles processar texto externo (serviço de IA, #8): um SSRF nesse serviço alcançava `api:8080`. Já está previsto no plano ("redes separadas com o Caddy", #30); aqui só o registo.

### N3: o `/healthz` a `debug`. Info (resposta à pergunta 4 do pedido)

Ver secção 4: sem perda de segurança. Só a prova de que o healthcheck correu desce de nível, e continua visível com `LOG_LEVEL=debug`.

### N4: `mem_limit: 256m` sem `GOMEMLIMIT` e sem `restart`. Info

- **Prova:** `docker-compose.yml:57-58` e a ausência de `restart`. O Go só ajusta o `GOMAXPROCS` ao cgroup (desde o 1.25); o `GOMEMLIMIT` não é automático.
- **Cenário:** um flood de pesquisas (S1 da `0025`) dá picos de memória acima dos 256 MB, o kernel mata o processo (OOM) e o container fica parado até alguém o levantar. Em dev é o comportamento desejado (vê-se). Em produção seria uma indisponibilidade silenciosa.
- **Correção:** nenhuma agora. Para o #30: `restart: unless-stopped` (ou orquestrador), `GOMEMLIMIT` a ~80% do limite, e limites medidos com `docker stats` (o plano já os adia para aí). Manter o healthcheck no `/healthz` (a absência de `restart` não faz do `unhealthy` um reinício, e o `/readyz` nunca deve reiniciar a API).

### N5: o healthcheck depende do `DATABASE_URL` por via do `loadConfig`. Info (para o #30)

- **Prova:** `healthcheck.go:22` chama o `loadConfig`, que falha se o `DATABASE_URL` não existir ou não for válido. Foi escolha deliberada do plano (uma só fonte dos defaults e da validação do `API_ADDR`).
- **Cenário:** no #30 os segredos passam para ficheiro (`passfile` ou `DATABASE_URL_FILE`). O healthcheck passa a precisar do mesmo ficheiro montado para descobrir a porta, e a ler e analisar a password de 5 em 5 s só para isso. Se o `loadConfig` evoluir para ler o ficheiro, o healthcheck herda a dependência (e qualquer erro dessa leitura fica em `State.Health.Log`: rever que as mensagens continuam fixas).
- **Sugestão:** quando mexer em segredos, separar uma função `addrFromEnv(getenv)` que só valida o `API_ADDR`. Não é preciso agora.

## O que não verifiquei

- **Scanners:** `govulncheck` (com e sem `-tags integration`), `gitleaks`, `trivy` e `osv-scanner` não correram (não estão instalados no ambiente do revisor e o Bash do revisor não corre Docker nem Go). `go.mod` e `go.sum` **não aparecem** no `git status`, por isso não há dependências Go novas neste diff; os resultados devem ser os do branch anterior, mas faltam confirmar com os comandos do `CLAUDE.md`. O plano (C20) e o `backend/README.md` dizem que o `govulncheck -mode=binary` foi corrido sobre o binário, sem achados: não confirmei.
- **Execução:** não construí a imagem, nem corri os testes unitários, nem os de integração, nem levantei a stack. Não vi nenhum log nem `docker inspect` reais. Não corri os critérios C1 a C20 do plano; o `README` regista medições (22,8 MB, binário reprodutível, utilizador e entrypoint) feitas pelo autor, que não repeti.
- **Registos:** não confirmei que os digests da `golang` e da distroless existem e correspondem ao índice multi-arquitetura (sem `docker buildx imagetools inspect`).
- **BuildKit:** a semântica exata da allowlist com re-inclusão aninhada (`*` seguido de `!cmd/api/`) e o que o C16 lista no contexto. O build bem-sucedido relatado no README sugere que funciona, mas o que fica **fora** do contexto não o confirmei.
- **Docker Desktop (WSL2):** que `127.0.0.1:8080:8080` não escuta em mais nenhuma interface, e o comportamento do `read_only` com o `docker-init` montado a partir do host.
- **`State.Health.Log`:** que o Docker o limita a 4096 bytes por entrada e o que mostra exatamente para um exit 1 (conheço o comportamento, não o vi neste projeto).
- **Não lido:** `infra/.env` e, por ordem do hook, o `infra/.env.example` completo (vi só o diff, com o placeholder `CHANGE_ME`); `query.sql.go`; `docs/produto.md`.
