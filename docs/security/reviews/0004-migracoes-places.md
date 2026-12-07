# Revisão de segurança: #4 migrações e tabela `places`

- **Branch:** `feat/0.4-places-migrations` (diff não commitado)
- **Âmbito:** `.github/{workflows/ci.yml,dependabot.yml}`, `backend/cmd/{api,migrate}`, `backend/internal/{db,dbtest}`, `backend/{go.mod,go.sum,README.md}`, `api/openapi.yaml`, `db/migrations/0000{1,2}_*.sql`, `infra/.env.example`, `docs/plans/4-migracoes-places.md` (secção 11)
- **Revisor:** agente `security-reviewer` (texto gravado pela sessão principal, que acrescentou I6 a I9 da primeira passagem e as verificações em Docker)
- **Data:** 2026-12-07 (segunda passagem, sobre o código depois das correções aprovadas)

## Veredicto

**Aprovado com condições.** Não há achados críticos nem altos. Antes do merge:

1. O CI no GitHub fica verde, incluindo o `--- PASS: TestPlacesWithinRadius` no log (a rede entre o container do job e o do Postgres de teste ainda não foi vista).
2. O David decide a aprovação de PRs de contribuidores externos (S2, parte aberta). É uma definição do GitHub, fora do repo.
3. Abrir o issue de release-blocker I1/I2 (roles separados e `verify-full`), se ainda não existir.

O achado novo X1 (`x/crypto`) não bloqueia: vai num PR à parte.

## O que foi verificado e como

- **Lido pelo revisor:** `ci.yml`, `dependabot.yml`, `http.go`, `readyz_test.go`, `dbtest.go`, `places.go`, `places_test.go`, `places_integration_test.go`, `migrate/main.go`, `migrate/main_integration_test.go`, `main.go`, `config.go`, `go.mod`, `openapi.yaml`, `backend/README.md`, `00002_create_places.sql`, `query.sql`, `infra/docker-compose.yml`, plano secções 5 e 11. Procura por passwords literais em `backend/`: só aparecem as passwords falsas `probe-secret` dos testes e o `user:password` do exemplo do README.
- **Não lido pelo revisor:** `infra/.env.example` (o hook trata-o como ficheiro de segredos), `config_test.go`, `http_test.go`, `main_test.go`, `dbtest_test.go`, `query.sql.go`, `db.go`, `models.go`, `sqlc.yaml`, `00001_enable_postgis.sql`, o ADR 0003.
- **Executado pela sessão principal em Docker (7 dez 2026), sobre o código final:**
  - `gofmt -l` vazio;
  - `go vet` com e sem `-tags integration`;
  - `go test -race -count=1 ./...` verde;
  - integração com `-race -timeout 5m -tags integration`, `backend` montado `:ro`, verde nos 4 pacotes;
  - `sqlc diff` limpo;
  - `govulncheck ./...`: sem vulnerabilidades;
  - `govulncheck -tags integration -test ./...`: 0 vulnerabilidades afetam o código, 1 em módulo requerido mas não chamado (X1);
  - nenhum container de teste deixado (`docker ps -a --filter label=org.testcontainers=true` vazio);
  - C10: o digest completo do compose não aparece em `backend/`.
- **Não executado por ninguém:** `gitleaks` sobre o histórico, o CI no GitHub, e o comportamento do GitHub Actions (que o revisor assume do seu conhecimento). Também não foi consultado o advisory GO-2026-5932.

## Threat model (STRIDE)

| Ameaça | Estado |
|---|---|
| Spoofing | Base de dados só em `127.0.0.1` com `scram-sha-256` (compose). Testes com password aleatória por corrida (`dbtest.go:70`). Sem auth na API ainda |
| Tampering | SQL só via sqlc, parametrizado (`query.sql`). Imagens por digest. O CI lê a imagem do PostGIS do compose (`dbtest.go:33-42`), por isso uma alteração à linha `image:` do compose passa a afetar o CI: entra na revisão manual de `.github/` (N2) |
| Repudiation | `goose_db_version` e migrações por PR |
| Information disclosure | Erros do `PlacesNear` sem valores (`places.go:17-23`, com teste em `places_test.go:55`). `/readyz` com corpo fixo (`http.go:79,82`). Mensagens de config sem o URL (`config.go:58-62`, `migrate/main.go:39-47`). Coordenadas fora dos logs e dos URLs |
| Denial of service | S3 (cache do `/readyz`). Raio e resultados limitados (`places.go:11-15`). I4 adiado |
| Elevation of privilege | Socket do Docker no comando de integração e no job `go` (S2). A API liga-se como superuser (I1/I2 adiado) |

## Estado dos achados

| Id | Tema | Estado |
|---|---|---|
| S1 | `govulncheck` com `-tags integration -test` | Corrigido |
| S2 | Socket do Docker e PRs externos | Parcial |
| S3 | Cache do `/readyz` | Corrigido |
| S4 | `ctr.Terminate` | Corrigido |
| I1/I2 | Roles separados, `verify-full` | Aceite (release-blocker) |
| I3 | `migrate down` destrutivo e lock de sessão | Aceite (adiado) |
| I4 | `statement_timeout` e contexto no handler | Aceite (adiado) |
| I5 | Logs de queries do Postgres | Aceite (adiado) |
| I6 a I9 | Resíduos de password, contentores de dev, Dependabot `go-all`, digests manuais | Aceite (informativo) |
| N1 (0005) | Dependabot `allow` | Corrigido (por provar) |
| X1 | GO-2026-5932 em `x/crypto@v0.58.0` | Novo, baixo, aberto |

### S1: o `govulncheck` não via o código só compilado com `-tags integration`. Corrigido

- **Prova:** `.github/workflows/ci.yml:79-80`, passo `go tool govulncheck -tags integration -test ./...`. O comentário em `:77-78` explica que é análise estática, sem Docker nem socket. A ferramenta está fixada em `go.mod:5`.
- **Resíduo:** só vale depois de o passo correr verde no CI. Se um dia sair um achado só deste passo, o primeiro passo continua verde, que é o comportamento pretendido.
- **Como testar:** `go -C backend tool govulncheck -tags integration -test ./...` termina com código 0 e sem "Vulnerability #" de código chamado. Corrido em Docker pela sessão principal: 0 afetam o código.

### S2: socket do Docker (root no host) no código dos testes. Parcial

- **Corrigido, comentário:** `ci.yml:31-32` ("Never move this job to a self-hosted runner"), repetido em `README.md:43`.
- **Corrigido, `backend` só de leitura:** `README.md:69` e `:72`. Só são montados `backend/` (`:ro`), `db/migrations` (`:ro`) e o ficheiro do compose (`:ro`). Não há `--env-file` nem o repo inteiro (`README.md:82`).
- **Corrigido, `-timeout 5m`:** `README.md:72` e `:81`. No CI o `go test` (`ci.yml:60`) não tem `-timeout`; fica coberto pelo `timeout-minutes: 10` do job (`ci.yml:20`) (N3).
- **Aberto: aprovação de PRs de contribuidores externos.** Esta definição vive no GitHub (Settings, Actions, General, "Approval for running fork pull request workflows"), não no repo.
  - **Cenário:** o job `go` corre o código do PR com o socket montado dentro de um runner efémero. Um fork pode usar os minutos do runner (mineração, abuso de rede) sem ninguém rever.
  - **Correção:** exigir aprovação para todos os contribuidores externos e rever o diff antes de aprovar a corrida.
- **Por provar:** que o runner monta mesmo o socket no container do job e que o testcontainers alcança o PostGIS irmão. O plano B (`services:`) está no comentário `ci.yml:29-30`.

### S3: `/readyz` fazia um ping à base de dados por pedido. Corrigido

- **Prova:**
  - `http.go:32-34`: TTL de 1 s.
  - `http.go:47-73`: `readiness`, com mutex e `context.WithoutCancel` para a saída de um cliente não contaminar o resultado partilhado. Timeout de 2 s em `:17` e `:65`.
  - `http.go:69-71`: uma só linha WARN por verificação.
  - `readyz_test.go:28-69`: casos dentro e fora do TTL, com relógio injetado.
  - `readyz_test.go:72-96`: 50 pedidos concorrentes dão um ping e um WARN (corre com `-race`).
  - `openapi.yaml:35-37` documenta os 2 s, o reuso de cerca de 1 s e que o endpoint não é público.
- **Resíduos aceites:** depois de a base cair, o `/readyz` pode dizer `ok` até 1 s (documentado em `http.go:46`); os pedidos em espera no mutex (até 2 s) não reagem ao cancelamento do cliente, limitados pelos timeouts do servidor (`main.go:58-61`).
- **Por fechar:** o `/readyz` não pode ficar público. Fica em "Antes de produção" no plano (`:659`), para o Caddy.

### S4: container esquecido quando o arranque falha. Corrigido

- **Prova:** `dbtest.go:82-86`. Se `postgres.Run` devolve container e erro, faz `Terminate` com `context.Background()`. As falhas seguintes passam por `d.Close()`, que faz `Terminate`. Os `TestMain` usam `defer d.Close()` numa função à parte, para os defers correrem antes do `os.Exit`.
- **Resíduo aceite:** um teste morto a meio (Ctrl+C, timeout do `go test`, SIGKILL) não corre defers, e com o Ryuk desligado o container fica. Está documentado com o comando de limpeza (`README.md:74-86`; plano D6).
- **Como testar:** `docker ps -a --filter label=org.testcontainers=true` vazio depois de cada corrida. Confirmado vazio em Docker.

### I1/I2: roles separados e `sslmode=verify-full`. Aceite, com release-blocker

- **Estado:** não implementado, por decisão do David (7 dez). O plano `:661` diz que nenhum deploy de produção acontece sem este issue fechado. A API e o `migrate` usam o mesmo `DATABASE_URL`, como superuser (`compose:8-10`), e o README marca `sslmode=disable` como "só desenvolvimento" (`README.md:18`). Sem `sslmode` explícito, o pgx usa `prefer` e cai para texto simples sem aviso.
- **A confirmar:** que o issue com bloqueio de release existe no GitHub.

### I3: `migrate down` destrutivo e sem lock de sessão. Aceite (adiado)

- **Estado:** `migrate/main.go:72-81` aplica o `down` sem confirmação. O Down do `00002` faz `DROP TABLE places` (`00002_create_places.sql:12`). `goose.NewProvider` é criado sem `WithSessionLocker` (`:55`), por isso dois `migrate up` em paralelo podem aplicar a mesma migração.
- **Mitigação atual:** as migrações correm só à mão, nunca no arranque da API (D3). O plano `:663` regista: `down` fora do pipeline, e lock ativo quando houver deploy.

### I4: sem `statement_timeout` nem contexto com timeout. Aceite (adiado)

- **Estado:** o `PlacesNear` usa o contexto do chamador (`places.go:28`), sem prazo próprio. Os limites de 100 km, 50 resultados e `LIMIT` sempre presente (`places.go:11-15`, `query.sql:18`) e o índice GiST (testado em `places_integration_test.go:238-254`) reduzem o custo. O plano `:662` entrega isto ao issue do endpoint de sítios.

### I5: logs do Postgres com os parâmetros da query. Aceite (adiado)

- **Estado:** o compose não define nenhum `log_*`, por isso valem os defaults da imagem. Os parâmetros da query por raio podem ser a localização do utilizador. O plano `:664` pede os logs de queries desligados, ou sem valores, antes de produção.

### I6 a I9: informativos (da primeira passagem)

- **I6, resíduos de password:** `docker inspect` mostra o env do container (só local, aceite no plano). O `--env-file infra/.env` também passa `POSTGRES_PASSWORD` ao container da API e do migrate, embora só precisem do `DATABASE_URL`: inofensivo. `pgx.ConnConfig.ConnString()` devolve o URL original com a password: não o registar. Um `spew` ou `testify` que imprima a config desreferencia o ponteiro `pool` e mostra a password; o teste atual cobre `json`, `slog` e `%v`/`%+v`, mas não esses.
- **I7, containers de dev:** os `docker run` do README correm como root, sem `--read-only`. É ferramenta de dev; a regra "não-root, fs só de leitura" do `CLAUDE.md` aplica-se à imagem do 0.3b.
- **I8, Dependabot `go-all`:** junta todas as atualizações de versão num PR semanal, incluindo `x/crypto`, `pgx` e o `govulncheck`, o que esconde mudanças de segurança num diff grande. O PR semanal precisa de revisão a sério. As atualizações de segurança continuam individuais.
- **I9, digests manuais:** o digest do `sqlc` e o do gitleaks atualizam-se à mão (registado no README). Não há aviso automático se envelhecerem.

### N1 (da 0005): `allow` do Dependabot filtrava PRs de segurança de módulos indiretos. Corrigido (por provar)

- **Prova:** `.github/dependabot.yml:6-13` (`allow: dependency-type: all`, com justificação e fonte da documentação). Os grupos `testcontainers` e `go-all` estão em `:17-23`. Os grupos só afetam atualizações de versão; os PRs de segurança continuam um por dependência.
- **Por provar:** um PR real do Dependabot para um módulo indireto. Em Insights, Dependency graph, Dependabot, o `gomod` deve correr sem erros.

### X1 (baixa, nova): GO-2026-5932 em `golang.org/x/crypto@v0.58.0`

- **Versão confirmada:** `backend/go.mod:67` tem `golang.org/x/crypto v0.58.0 // indirect`, com os dois hashes em `backend/go.sum:150-151`. Sem `replace`.
- **O que o `govulncheck` diz (corrido em Docker):** `-tags integration -test` dá "0 vulnerabilities" afetam o código, 0 em pacotes importados e 1 em módulos requeridos mas não chamados. O `govulncheck` normal não encontra nenhuma.
- **Gravidade: baixa enquanto não houver código chamado.** O que preocupa é a deriva: um módulo vulnerável no `go.mod` que alguém passa a chamar sem notar. O advisory não foi consultado, por isso não se sabe que pacote afeta nem a versão corrigida.
- **Correção recomendada (PR separado, `chore(deps)`):**
  1. Ver a versão corrigida: `go tool govulncheck -show verbose ./...` mostra "Fixed in".
  2. `go get golang.org/x/crypto@<corrigida>` e `go mod tidy`, em Docker.
  3. Repetir os dois passos do `govulncheck`, `go vet -tags integration` e os testes.
  4. Não suprimir o aviso.
- **Porquê à parte:** o diff do #4 já é grande, e misturar uma subida de versão tapa o que veio com o pgx e o testcontainers. O grupo `go-all` do Dependabot também a vai propor. Confirmar que os alertas de segurança estão ligados.

## Notas informativas

- **N2:** a linha `image:` do `infra/docker-compose.yml` agora também decide a imagem do CI (`dbtest.go:33-42`). Acrescentar o compose à regra de revisão manual de `.github/` e do `go.mod`.
- **N3:** o `go test` do CI (`ci.yml:60`) não tem `-timeout`; vale o limite do job (`:20`).
- **N4:** o Postgres de teste publica uma porta numa interface não restrita durante segundos, com password aleatória de 128 bits. Já aceite no plano (STRIDE, secção 5).

## Sem problemas (por leitura)

- SQL parametrizado (`query.sql`); a única concatenação está nos testes de constraints (`places_integration_test.go:276`) e usa constantes do teste, não input.
- `validateNear` rejeita NaN e infinitos (`places.go:44-47`), com tabela de testes.
- `config` e `migrate` não repetem o URL nem o erro do pgx.
- Sem `pull_request_target`; `permissions: contents: read` (`ci.yml:14-15`); `actions/checkout` por SHA com `persist-credentials: false`; `gitleaks` com `--redact` e `--network none`.
- Nenhum segredo no diff, por leitura (os `probe-secret` são fixtures falsas).

## Por fechar

- **CI real:** os três jobs verdes e `--- PASS: TestPlacesWithinRadius` no log do `go test`.
- **`gitleaks`** sobre o histórico (comando do `CLAUDE.md`): não corrido.
- **David:** aprovação de PRs externos (S2), alertas do Dependabot, issue release-blocker I1/I2.
- **`infra/.env.example`:** o revisor não o leu; revisão manual do aviso sobre aspas e passwords.
