# Revisão de segurança: #25 `POST /places/search`

- **Branch:** `feat/25-places-search` (diff não commitado)
- **Âmbito:** `backend/cmd/api/places.go` (novo, foco), `places_test.go` e `places_integration_test.go` (novos), `http.go`, `main.go`, `config.go` e os testes que mudaram, `backend/internal/dbtest/dbtest.go`, `api/openapi.yaml`, `backend/README.md`, ADRs 0004 e 0005. Contexto: `docs/plans/25-places-search.md`, `backend/internal/db/places.go`, `query.sql`, `db/migrations/00002_create_places.sql`.
- **Revisor:** agente `security-reviewer`
- **Data:** 2026-12-12

## Veredicto

**Aprovado.** Não há achados críticos nem altos.

- **Privacidade da localização:** não encontrei nenhuma fuga, e procurei ativamente em todos os caminhos pedidos (tabela abaixo). A regra "nunca `err.Error()`, só o tipo/código" está aplicada num único sítio (`failSearch` + `errorKind`), por isso é verificável de relance. Um erro de encode do pgx (que repete o valor com `%#v`) ou um erro do `encoding/json` nunca chega a um log nem a uma resposta.
- **Limites do corpo e validação:** corretos e testados, incluindo `1e400`, `NaN`, chaves repetidas, segundo valor e corpo grande dentro e fora do objeto.
- **O que fica por tratar** é de capacidade e de operação, não de privacidade: o endpoint não tem rate limit (D8, #30) e partilha o pool com o `/readyz` (S1, média); e a privacidade nos logs do Postgres em produção depende de uma configuração que ninguém fixou (S2, baixa).

Não bloqueia o merge. S1 e S2 devem entrar no checklist do #30 (release-blocker); S3 é um teste manual de um minuto.

## O que foi verificado e como

- **Lido pelo revisor:** `git status` e `git diff` (api, backend, ADRs, README), `places.go`, `places_test.go`, `places_integration_test.go`, `http.go`, `main.go`, `config.go`, `main_test.go`, `internal/db/places.go`, `query.sql`, `00002_create_places.sql`, `dbtest.go` (diff), `api/openapi.yaml` (diff), plano `25-places-search.md` inteiro, relatório `0033` (formato).
- **SQL:** a query é a do sqlc, com `@lon`, `@lat`, `@radius_m`, `@max_results` (parâmetros, `$1..$4`). Nenhuma concatenação em `cmd/api` nem em `internal/db/places.go`.
- **IDOR:** não se aplica, confirmado. A query só lê `places`, que não tem dono nem coluna de utilizador, e o endpoint não tem sessão. O que o handler devolve é o catálogo, o mesmo para toda a gente.
- **Não executado (ver "Por fechar"):** `govulncheck`, `gitleaks` e `osv-scanner` não estão instalados no ambiente do revisor (`command not found`; o Go e o Docker do David são o caminho para os correr). Também não corri os testes, nem a API, nem os passos 6 a 9 da secção 7 do plano.

## Threat model (STRIDE) da mudança

| Ameaça | Estado |
|---|---|
| Spoofing | Sem auth, por desenho (catálogo público). Fica por decidir com a P2 do plano |
| Tampering | Decoder estrito (`DisallowUnknownFields`, segundo `Decode` até `io.EOF`), ponteiros para campos obrigatórios, SQL parametrizado |
| Repudiation | De propósito sem identidade nem localização nos logs |
| Information disclosure | Sem fuga encontrada (tabela seguinte). Resposta sem o centro, `no-store`, `no-referrer`, `nosniff` |
| Denial of service | Limites por pedido bons (1 KiB, 50 linhas, 100 km, 2 s, `statement_timeout` 5 s). Falta limite por cliente e de concorrência (S1) |
| Elevation of privilege | Só uma query de leitura. A API continua a ligar como superuser (I1/I2 da `0004`, fora deste PR) |

## Privacidade: todos os caminhos seguidos

| Caminho | Resultado | Prova |
|---|---|---|
| Linha de acesso (`logAccess`) | Só `method` (normalizado), `route` (= `r.Pattern`, a rota registada), `status`, `duration`. Nunca `r.URL`, corpo, cabeçalhos nem `RemoteAddr` | `http.go:229-237` |
| `recoverPanics` | Só o tipo do valor (`%T`) e uma stack sem argumentos. O 500 usa o `writeError` fixo | `http.go:127-141`, `stackOf` |
| Erros do `encoding/json` (`1e400`, tipo errado, sintaxe) | Nunca usados: só decidem entre 413 e 400 | `places.go:139-145` |
| Erro do pgx (incluindo `failed to encode args`, que repete o valor) | Nunca registado: o log tem `route` e `kind` | `places.go:150-172` |
| `kind` | SQLSTATE (5 caracteres), `"timeout"` ou `"other"`. Nenhum campo livre | `places.go:163-172` |
| 500 por timeout dos 2 s | Corpo fixo; log com `kind=timeout` (ou `57014` se o servidor cancelar primeiro) | `places.go:84-98`, `config.go:67-71` |
| Cliente que desiste | `r.Context().Err() != nil` suprime a linha ERROR. A resposta vai para o vazio | `places.go:152-154` |
| Campo `route` do log de erro | `r.Pattern`, não o URL: não pode conter coordenadas mesmo que o cliente as ponha no URL | `places.go:156` |
| `ErrorLog` do `http.Server` | Vai para o slog. O `net/http` só escreve aí `Accept error`, `superfluous WriteHeader` (ficheiro:linha) e semelhantes, nunca o URL nem o corpo. Pedidos malformados dão 400 sem log | `main.go:66` |
| `/readyz` | Regista `rd.err.Error()`, mas é um ping sem relação com nenhum pedido de pesquisa | `http.go:72` |
| Redirecionamento do `ServeMux` (`//places/search?lat=...`) | O `Location` repete o URL que o próprio cliente enviou; nada é registado. Não há localização em URLs por desenho (ADR 0004) | n/a |
| Resposta de sucesso | Não repete `lat`, `lon`, `radius_m` nem `limit`; só os sítios | `places.go:44-54`, teste `TestSearchPlacesResponse` |
| Cabeçalhos | `no-store`, `no-referrer`, `nosniff` em todas as respostas (também 404/405 do mux, por serem aplicados fora) | `http.go:105-113` |
| Postgres em dev | Defaults sem parâmetros (`log_min_duration_statement=-1`, `log_parameter_max_length_on_error=0`). **Não verificado em execução** | ver S2 |
| Testes de privacidade | Cobrem todos os casos de erro e o `kind`; `len(entry) != 4` fixa as chaves exatas da linha ERROR; o teste de integração usa uma password errada real e confirma `28P01` sem `password`/`outsy` no log | `places_test.go:377-416`, `places_integration_test.go:137-163` |

## Limites do corpo e validação

| Ponto | Resultado |
|---|---|
| `Content-Type` | `mime.ParseMediaType`, só `application/json` (com `charset`); erro de parse também dá 415. Verificado **antes** de ler o corpo (teste `failOnRead`). Sem `Expect: 100-continue` a abrir a porta ao corpo. `r.Header.Get` lê só o primeiro valor se houver dois cabeçalhos: sem consequência |
| `MaxBytesReader` 1024 | Aplicado antes do `Decode`. 413 apanha o limite dentro do objeto, depois do objeto (o segundo `Decode` lê o resto) e em chunked. 1024 exatos passam, 1025 falham (testes) |
| Campos desconhecidos | `DisallowUnknownFields` |
| Segundo valor ou lixo | O segundo `Decode` tem de dar `io.EOF`; espaços e `\n` finais aceites |
| `NaN`, `Infinity` | Não são JSON: 400 |
| `1e400`, `3000000000`, `4321.5`, `"41.5"` | `UnmarshalTypeError`: 400. Para `radius_m` (`int32`) e `limit` (`int32`) o infinito nem é representável |
| Chaves repetidas | Ganha a última; `null` na última volta a `nil` e dá 400. A validação corre sobre o valor final, por isso não há como ultrapassar os limites |
| Maiúsculas | O v1 compara sem distinguir maiúsculas e com dobra Unicode (`radiuſ_m` entra como `radius_m`). Só aceita grafias alternativas: não passa valores nem fura limites (ver N2) |
| `limit: 0` | 422 no handler (`places.go:75-82`); `limit` ausente passa 0, que o `PlacesNear` transforma em 20 |
| Limites de `lat`/`lon`/`radius_m`/`limit` | Só em `validateNear`, escritos de forma que NaN falha (`!(x >= a && x <= b)`). Nenhum literal repetido no handler |
| Corpo lento (slowloris) | `ReadHeaderTimeout` 5 s e `ReadTimeout` 10 s no servidor real (`main.go:62-63`), que cobrem cabeçalhos **e** corpo. A ligação à base de dados só é pedida depois do `Decode`, por isso um corpo a conta-gotas ocupa uma goroutine, nunca uma ligação do pool. Sem teste automático (S3) |
| CORS | Não há. `OPTIONS` dá 405 sem `Access-Control-Allow-*`, o *preflight* falha e o browser bloqueia. Um formulário de outro site não pode enviar `application/json` (415). Pedidos `no-cors` só podem usar tipos simples, também 415. Sendo leitura de catálogo, não há CSRF relevante |

## Estado dos achados

| Id | Tema | Gravidade | Estado |
|---|---|---|---|
| S1 | Sem rate limit nem limite de concorrência, e o pool é partilhado com o `/readyz` | Média | Novo; aceitar até ao #30 e acrescentar ao checklist |
| S2 | Privacidade nos logs do Postgres em produção depende de defaults, não de configuração | Baixa | Novo (liga ao I5 da `0004`) |
| S3 | A proteção contra corpo lento é configuração sem teste | Baixa | Novo |
| N1 | ADRs 0004 e 0005 já em "Aceite" no diff, contra o plano | Info | Novo |
| N2 | Quirks do `encoding/json` v1; `json/v2` por verificar | Info | Novo |
| N3 | `name` vem do OSM (editável por qualquer pessoa) | Info | Novo, para o #7 e a IA |
| N4 | DNS rebinding, `statement_timeout` e pooler | Info | Novo |

### S1: sem limite por cliente nem de concorrência, e o pool é partilhado com `/readyz`. Média (hoje só em `127.0.0.1`)

- **Prova:** `places.go:84-86` (cada pedido válido pede uma ligação ao pool); `main.go:44` (pool com os defaults do pgx, `MaxConns` = max(4, CPUs); nenhum `pool_max_conns` em `config.go`); `main.go:61` (`pool` é também o `pinger` do `/readyz`); `query.sql:16-17` (`ST_DWithin` pelo índice, mas depois `ST_Distance` esferoidal em todos os candidatos e `ORDER BY distance_m` sobre o conjunto inteiro antes do `LIMIT`).
- **Cenário de ataque:** depois do #6 (milhões de sítios), um cliente envia 20 pedidos em paralelo com `radius_m: 100000` e `limit: 1` sobre uma zona densa. Cada um ocupa uma ligação até 2 s (o limite do handler, que inclui a espera pelo pool). Com 4 ligações, o `Ping` do `/readyz` espera 2 s e falha: `503` em loop, e qualquer healthcheck que reinicie a API por isso transforma um flood num ciclo de reinícios. Os pedidos que expiram devolvem 500 e escrevem uma linha ERROR cada (`kind=timeout`), por isso o flood também enche os logs. Um `limit` baixo não ajuda o atacante a ser mais barato do que o raio, ao contrário do que parece: o custo está em ordenar o raio todo.
- **Impacto hoje:** nulo na prática (127.0.0.1, 2607 linhas de seed, queries de milissegundos). É por isso média e não alta.
- **Correção (por ordem de custo):** (1) rate limit por IP no Caddy, já decidido em D8/P2 e a entrar no #30; (2) fixar `pool_max_conns` e deixar o `/readyz` fora da disputa (ligação reservada, ou um semáforo na pesquisa com falha rápida `503` em vez de esperar 2 s); (3) quando houver dados reais, `EXPLAIN (ANALYZE, BUFFERS)` com o raio máximo numa zona densa e, se passar de 200 ms, o plano B do plano 4 (ordenação KNN `<->`).
- **Como testar que ficou corrigido:** com a API e dados reais, 50 pedidos em paralelo (`radius_m: 100000`) enquanto outro terminal chama `/readyz` em ciclo: o `/readyz` tem de continuar a 200 e os excedentes devem receber um erro rápido, não esperar 2 s.

### S2: privacidade nos logs do Postgres em produção depende de defaults. Baixa

- **Prova:** o pgx usa o protocolo estendido: os valores de `lon`, `lat` e `radius_m` viajam como parâmetros de `Bind`. O Postgres só os escreve nos logs (como `DETAIL: parameters: $1 = '-8.427', ...`) se alguém ligar `log_statement`, `log_min_duration_statement` >= 0 ou `log_parameter_max_length_on_error`/`log_parameter_max_length`. Nenhum ficheiro do repositório fixa estes valores (procurei `log_statement`, `log_min_duration`, `log_parameter`): hoje estão desligados só porque é o default. É o I5 da `0004`, ainda aberto, e este endpoint é o primeiro a pôr a localização do utilizador nesses parâmetros.
- **Cenário:** em produção alguém liga `log_min_duration_statement=500` para diagnosticar lentidão (precisamente o que S1 vai pedir). Cada pesquisa lenta passa a escrever as coordenadas do utilizador no log da base de dados, com retenção e acesso diferentes dos da API.
- **Correção:** fixar no compose e na configuração de produção `-c log_parameter_max_length=0 -c log_parameter_max_length_on_error=0` (e `log_statement=none`), e para lentidão usar `pg_stat_statements` (normaliza, sem valores) ou `auto_explain` sem `log_parameter`. Não é código deste PR: é do `infra-ci` e do #30.
- **Como testar:** `docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -tAc "SHOW log_parameter_max_length_on_error"` dá `0` por **configuração** (e não só por default); depois do passo 6 do plano, `docker compose -f infra/docker-compose.yml logs db 2>&1 | Select-String -SimpleMatch "41.5503", "-8.427"` não devolve nada.

### S3: a proteção contra corpo lento é configuração sem teste. Baixa

- **Prova:** o corpo só está protegido pelo `ReadTimeout` de 10 s (`main.go:63`). Os testes usam `httptest`, que não tem timeouts; `TestRunServesAndShutsDownOnCancel` não envia um corpo lento. Se alguém tirar ou aumentar o `ReadTimeout` ou o `ReadHeaderTimeout`, nada falha. O servidor também não limita ligações simultâneas nem `MaxHeaderBytes` (1 MiB por defeito): aceitável atrás do Caddy, mas só se o Caddy os limitar (fica para o #30).
- **Cenário:** sem o timeout, 1000 ligações a enviar 1 byte por segundo seguram 1000 goroutines e descritores de ficheiro, sem nunca chegar ao pool.
- **Correção:** não é urgente. Teste manual (abaixo) agora, e um teste automático com `net.Dial` no `main_test.go` se o David quiser que fique para sempre.
- **Como testar à mão** (com a API a correr; deve terminar em cerca de 10 s, com `400 invalid_body` ou a ligação fechada, e **nunca** esperar os 23 s do upload):
  ```powershell
  $t = Measure-Command { '{"lat":41.5503,"lon":-8.4270,"radius_m":5000}' | curl.exe -s -i -X POST -H "Content-Type: application/json" --limit-rate 2 --data-binary '@-' http://127.0.0.1:8080/places/search }
  $t.TotalSeconds   # esperado: ~10 ou menos
  ```

### N1: os ADRs já estão "Aceite" no diff. Informativo

- **Prova:** `docs/adr/0004-...md:3` e `0005-...md:3` passaram a `Estado: Aceite`, mas a linha seguinte continua `Decisor: David Correia (por aprovar)`, e o plano (`25-places-search.md`, B14 e "Decisões do David") diz que só passam a "Aceite" no commit de merge do PR B.
- **Sugestão:** deixar como está se o commit for o do merge; senão repor "Proposto" até lá, e alinhar a linha do decisor. Não é um risco de segurança, é rigor de documentação.

### N2: quirks do `encoding/json` v1 e `json/v2`. Informativo

- **Prova:** `places.go:5` usa `encoding/json` (v1). O plano pedia verificar se o `json/v2` estava disponível sem `GOEXPERIMENT` no Go 1.27; não encontrei registo dessa verificação no código nem no README, e não consigo correr o Go aqui.
- **Impacto:** nulo para a segurança, porque a validação corre sobre o valor final e o decoder rejeita campos desconhecidos. Só vale a pena trocar se o v2 estiver estável: distingue maiúsculas e rejeita chaves repetidas por defeito.
- **Sugestão:** o backend-dev anota o resultado da verificação (uma linha no plano ou no README).

### N3: `name` vem do OSM e não é de confiança. Informativo (para o #7 e a IA)

- **Prova:** `Place.name` é texto livre da base de dados (`00002_create_places.sql:4`, só tem `btrim(name) <> ''`), que no #6 virá do OSM, editável por qualquer pessoa. O `json.Marshal` escapa `<`, `>` e `&`, e há `nosniff`, por isso a API não é vetor de XSS.
- **Risco futuro:** o web (#7) tem de apresentar `name` sempre como texto (nunca `v-html`), e o serviço de IA tem de o tratar como dado e nunca como instrução (regra do `CLAUDE.md`). Nada a corrigir neste PR; vale uma linha no plano do #7 e uma no do `services/ai`.

### N4: DNS rebinding e o `statement_timeout`. Informativo

- **DNS rebinding (I2 da `0003`):** continua aberto e a API não valida o `Host`. Com este endpoint o atacante só consegue ler o catálogo público para coordenadas que ele próprio envia: nada do David passa. Sem alteração ao risco; reavaliar quando houver dados privados.
- **`statement_timeout` por parâmetro de arranque (`config.go:67-71`):** funciona com ligação direta ao Postgres. Atrás de um pooler em modo transação (PgBouncer) o servidor pode recusar parâmetros de arranque; nesse caso passar a `SET` por ligação (`AfterConnect`). Um `statement_timeout=0` no `DATABASE_URL` desliga a rede de segurança (decisão de configuração, como está documentado no README).

## O que não verifiquei

- **Scanners:** `govulncheck` (com e sem a tag `integration`), `gitleaks` e `osv-scanner` não correram (não estão no ambiente do revisor). `go.mod` e `go.sum` **não aparecem** no `git status`, por isso não há dependências novas neste diff; o resultado do `govulncheck` deve ser o do branch anterior, mas falta confirmar com os comandos do `CLAUDE.md`.
- **Execução:** não corri os testes unitários nem os de integração, nem a API, nem os passos 6 a 9 (pedidos reais, logs da API e do Postgres, base em baixo). Não vi nenhum log real; a análise de privacidade é de leitura de código e de testes.
- **Postgres:** não confirmei `log_min_duration_statement` nem `log_parameter_max_length_on_error` (S2).
- **Desempenho:** a query com dados reais e o raio máximo (S1) está por medir; só há 2607 linhas de seed.
- **Não lido:** `infra/.env` e `.env.example` (segredos para o hook), `query.sql.go` (código gerado; confirmado só que o `.sql` usa parâmetros), `docs/produto.md`.
