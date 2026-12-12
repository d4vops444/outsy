# Plano: issue #25, `POST /places/search`

> Autor: architect · 11 dez 2026 · Estado: **aprovado pelo David (D1 a D11, 11 dez 2026), com os acrescentos da secção "Decisões do David" no fim**
> Branches propostos: `chore/25-dev-seed` (PR A) e `feat/25-places-search` (PR B), ambos a partir da `main` depois do merge do `chore/go-1.27.5`

> **Nota sobre as fontes:** o scope do architect não deixa correr o `gh`, por isso **não li o issue #25 diretamente**. Usei o pedido da sessão principal (contrato, privacidade, validação, camadas, seed), a secção 11 do plano 4 (a "lacuna" que deu origem a esta issue, incluindo o achado I4 da revisão `0004`) e o código atual. Se o issue disser outra coisa, prevalece o issue. Não existe `graphify-out/`.

## Objetivo

1. Um endpoint **`POST /places/search`** que devolve os sítios a até `radius_m` metros de um ponto, do mais perto para o mais longe, usando o `db.PlacesNear` que já existe (limites de 100 km, 50 resultados e 20 por defeito, decididos no plano 4, P2).
2. **A localização nunca sai do corpo do pedido:** não vai para o URL, para os logs, para as métricas, para as mensagens de erro, nem volta na resposta.
3. **Primeiro formato JSON de erro da API**, que passa a ser o de todos os endpoints (o plano 16 deixou-o para "o #4", e o #4 passou-o para aqui).
4. **Timeouts da query** (achado I4 da revisão `0004`, entregue a esta issue): contexto com prazo no handler e `statement_timeout` no pool da API.
5. **Dados de desenvolvimento** (seed), separados de produção, para testar à mão enquanto o #6 (ingestão OSM) não existe.

**Fica de fora, de propósito:**
- **Rate limit:** ver D8 e a pergunta P2.
- **Autenticação e sessões:** ainda não existem. Os sítios são catálogo público, sem dono, por isso não há IDOR.
- **CORS:** o web (#7) fala com a API pela mesma origem (proxy do Nuxt em dev, Caddy em produção). Ver secção 9.
- **Filtros por categoria ou texto, paginação e caixa do mapa:** chegam com o #6 e o #7, quando houver dados e quem os use.
- **Cliente gerado do OpenAPI no web:** é do #7.

**ADR:** **sim, dois rascunhos**, porque as duas decisões valem para todos os endpoints futuros:
- [`docs/adr/0004-localizacao-no-corpo-do-pedido.md`](../adr/0004-localizacao-no-corpo-do-pedido.md): a localização do utilizador vai sempre no corpo de um `POST`, nunca no URL.
- [`docs/adr/0005-formato-de-erros-da-api.md`](../adr/0005-formato-de-erros-da-api.md): `{"code", "message"}`, com mensagens fixas e sem eco do input.

Os dois ficam no estado **Proposto** até o David aprovar este plano. (Não existe ADR 0002; não é deste plano preencher esse número.)

---

## 1. Contrato (`api/openapi.yaml`, backend-dev)

### 1.1 Pedido

`POST /places/search`, `Content-Type: application/json`, tag nova `places`, `operationId: searchPlaces`.

```json
{ "lat": 41.5503, "lon": -8.4270, "radius_m": 5000, "limit": 20 }
```

| Campo | Tipo | Obrigatório | Limites | Notas |
|---|---|---|---|---|
| `lat` | `number` (`double`) | sim | -90 a 90 | |
| `lon` | `number` (`double`) | sim | -180 a 180 | |
| `radius_m` | `integer` (`int32`) | sim | 1 a 100 000 | **Metros**. O produto fala em km; o web converte (D3) |
| `limit` | `integer` (`int32`) | não | 1 a 50 | `default: 20`. Um `0` explícito é erro (D5) |

- Schema `PlacesSearchRequest`: `type: object`, `required: [lat, lon, radius_m]`, **`additionalProperties: false`**.
- **Campos com nome e não um par `[lon, lat]`:** o GeoJSON usa `[lon, lat]` e é aí que nasce o erro clássico da ordem trocada. Com nomes não há ordem.
- **`radius_m` inteiro:** um metro é a precisão que interessa, e assim `NaN` e `Inf` nem são representáveis no raio.
- **Os números 100 000, 50 e 20 aparecem no contrato e no `places.go`.** São a mesma regra em dois sítios, e não há como gerar um do outro sem ferramentas novas. O critério C9 confirma que o handler Go não os repete como literais.

### 1.2 Resposta 200

```json
{ "places": [ { "id": 12, "name": "Miradouro", "lat": 41.5593, "lon": -8.427, "distance_m": 1000 } ] }
```

- Schema `PlacesSearchResponse`: `places` obrigatório, `type: array`, `maxItems: 50`, itens `Place`.
- Schema `Place`: `id` (`integer`, `int64`), `name` (`string`), `lat`, `lon` (`number`), `distance_m` (`integer`, `minimum: 0`, arredondado ao metro). Todos obrigatórios, `additionalProperties: false`.
- **Lista vazia é `[]`, nunca `null`:** o sqlc devolve um slice `nil` quando não há linhas, e o `encoding/json` escreve-o como `null`. O handler converte (há um teste).
- **A resposta não repete o centro, o raio nem o limite.** Quem pediu já os tem, e assim nada de localização volta no corpo.
- **`id` como `int64`:** o `bigint` identity nunca passa de 2^53 na prática, por isso o JavaScript lê-o sem perder precisão.
- O `Cache-Control: no-store` já é global (`secureHeaders`): a resposta deixa adivinhar a zona do utilizador e não pode ficar em caches.

### 1.3 Erros

Schema `Error` (ADR 0005): `{"code": "...", "message": "..."}`, os dois obrigatórios, `additionalProperties: false`, `code` com `enum`. **A `message` é uma frase fixa em inglês, por código, e nunca contém nada do pedido.** O web traduz pelo `code`.

| Situação | Status | `code` |
|---|---|---|
| `Content-Type` ausente ou que não seja `application/json` (aceita `; charset=utf-8`) | 415 | `unsupported_media_type` |
| Corpo com mais de 1 KiB | 413 | `body_too_large` |
| JSON inválido, corpo vazio, dados depois do objeto, campo desconhecido, tipo errado (incluindo `"41.5"` em texto, `5000.5` no raio, número fora do `float64`/`int32`), campo obrigatório em falta ou `null` | 400 | `invalid_body` |
| `lat`/`lon` fora dos limites | 422 | `invalid_coordinates` |
| `radius_m` fora de 1 a 100 000 | 422 | `invalid_radius` |
| `limit` fora de 1 a 50 | 422 | `invalid_limit` |
| Erro da base de dados, timeout, pânico | 500 | `internal` |

- **Regra simples:** 400 = o pedido não tem a forma certa; 422 = tem a forma certa mas um valor está fora dos limites.
- **413 e 415 em vez de tudo 400:** são os códigos que o HTTP tem para estes casos, custam dois ramos e ajudam quem depura o cliente (D4).
- **O 405** (`GET /places/search`, com `Allow: POST`) vem do `ServeMux`, como no `/healthz`, e não se documenta no contrato.
- **O 500 de um pânico passa a ser este JSON** (`recoverPanics`, em `http.go`), em vez do `text/plain` atual. O plano 16 tinha deixado isto para quando houvesse formato de erro. Assim o cliente gerado no #7 vê sempre o mesmo formato.
- **`description` do endpoint no contrato:** dizer que o centro pode ser a localização do utilizador, que por isso vai no corpo e nunca no URL, e que nenhum erro repete valores do pedido.

---

## 2. Privacidade: o que se regista e onde a localização pode aparecer

### 2.1 O que já existe (verificado no código)

- **Linha de acesso** (`logAccess`, `backend/cmd/api/http.go:178`): `method` (normalizado), `route` (= `r.Pattern`, aqui `"POST /places/search"`), `status` e `duration`. **Não regista `r.URL`, o corpo, os cabeçalhos nem o `RemoteAddr`.** Já há um teste com `?lat=…&lon=…` (`TestLogRequestsPrivacy`).
- **Pânicos** (`recoverPanics`): só o tipo do valor e uma stack sem argumentos (`TestPanicPrivacy`, `TestPanicStackHasNoArguments`).
- **pgx:** não tem logger nem tracer configurado, por isso não regista queries nem argumentos.
- **Postgres em dev:** os defaults não registam parâmetros (`log_min_duration_statement = -1`, `log_parameter_max_length_on_error = 0`), e as mensagens de erro do servidor mostram a query com `$1`, `$2`, não com os valores. Verifica-se à mão no passo 8 da secção 7. Em produção é o achado I5 da revisão `0004`, ainda aberto.

### 2.2 O que este endpoint pode registar (exatamente isto)

| Linha | Nível | Campos | Quando |
|---|---|---|---|
| `request` (já existe) | INFO | `method`, `route`, `status`, `duration` | Sempre |
| `places search failed` (nova) | ERROR | `route`, `kind` | Só nos 500 da base de dados |

- **`kind`** é um destes valores, e mais nada: o SQLSTATE quando o erro é um `*pgconn.PgError` (por exemplo `57014`, query cancelada), `timeout` (`context.DeadlineExceeded`) ou `other`.
- **Nunca** `err.Error()`, `pgErr.Message`, `pgErr.Detail` nem `pgErr.Where`. Hoje nenhum deles devia ter os parâmetros, mas a regra "só o código" verifica-se de relance numa revisão, e "nenhuma mensagem tem parâmetros" não se verifica de todo. Os problemas de ligação já ficam no log do `/readyz`, com o motivo.
- **Se o cliente desistiu** (`r.Context()` cancelado): não é um erro do servidor, por isso não escreve a linha ERROR.
- **4xx:** só a linha de acesso. O `status` chega para distinguir; não se regista qual campo falhou.
- **Não se regista:** `lat`, `lon`, `radius_m`, `limit`, número de resultados, IDs ou nomes devolvidos. O número de resultados e os IDs dizem a zona onde a pessoa está.

### 2.3 Armadilha a evitar: as mensagens do `encoding/json` repetem o input

`json.Unmarshal` de `{"lat": 1e400}` devolve `json: cannot unmarshal number 1e400 into Go struct field ...`, e um `SyntaxError` repete o carácter inválido. **Por isso nenhum erro do decoder chega à resposta ou ao log:** o handler só decide o `code` (com `errors.As` para `*http.MaxBytesError`; tudo o resto é `invalid_body`) e escreve a mensagem fixa. Há um teste com `1e400` e com uma coordenada em texto.

### 2.4 Métricas

Ainda não há métricas. Fica a regra para quando houver: só `route`, `status` e `duration`. **Nunca coordenadas, geohash, célula, cidade ou distância como etiqueta ou valor.**

### 2.5 Arredondar as coordenadas?

O `CLAUDE.md` pede coordenadas da "casa" arredondadas, mas isso é para o que se **guarda**. Este endpoint não guarda nem regista nada, por isso o servidor não arredonda (D11). Se o web deve arredondar antes de enviar é uma pergunta de produto (P1).

---

## 3. Validação e limites do corpo

Por esta ordem, no handler:

1. **`Content-Type`:** `mime.ParseMediaType`; só `application/json` (com qualquer `charset`). Senão 415, **sem ler o corpo**. Também fecha a porta a formulários HTML de outros sites, que não podem enviar `application/json` sem *preflight* CORS.
2. **Tamanho:** `http.MaxBytesReader(w, r.Body, 1024)`. Um pedido válido tem cerca de 70 bytes; 1 KiB deixa folga para espaços. Ao passar o limite → 413 (`errors.As` com `*http.MaxBytesError`). O `ReadTimeout` de 10 s do servidor já trata os corpos lentos.
3. **Decoder estrito:** `json.NewDecoder` + `DisallowUnknownFields()`, depois um segundo `Decode` que tem de dar `io.EOF` (rejeita `{…}{…}` e lixo no fim; espaços no fim são aceites).
4. **Campos obrigatórios:** o struct do pedido usa **ponteiros** (`*float64`, `*int32`). Sem eles, um `lat` em falta virava `0`, que é uma coordenada válida (golfo da Guiné). `nil` → 400. `null` também dá `nil` → 400.
5. **`limit` explícito menor que 1** → 422 `invalid_limit`. É a única regra de limites no handler, porque o `PlacesNear` trata o `0` como "por defeito" e o contrato não (D5). Ausente → passa `0` ao `PlacesNear`, que usa 20.
6. **Limites dos valores:** **só no `PlacesNear`** (`validateNear`). O handler mapeia `ErrInvalidCoordinates`, `ErrInvalidRadius` e `ErrInvalidLimit` com `errors.Is` para os 422. Uma regra, um sítio. Se uma mensagem fixa precisar de um número, usa as constantes do `db` (`db.MaxRadiusM`, `db.MaxResults`), nunca um literal.
7. **`NaN` e `±Inf`:** o JSON não os consegue representar (`NaN` é JSON inválido e `1e400` falha no decoder com 400). O `validateNear` volta a rejeitá-los se alguma vez chegarem por outro caminho (já testado no plano 4).

**Limites conhecidos do `encoding/json` (aceites):** os nomes dos campos são comparados sem distinguir maiúsculas (`"LAT"` é aceite) e uma chave repetida fica com o último valor. Nenhum dos dois expõe dados nem fura limites. **Por verificar pelo backend-dev:** se o `encoding/json/v2` já está na biblioteca padrão do Go 1.27 **sem** `GOEXPERIMENT`. Se estiver, usa-o (distingue maiúsculas e rejeita chaves repetidas por defeito); se precisar de `GOEXPERIMENT`, fica o v1.

---

## 4. Camadas

```
POST /places/search
  → newHandler (secureHeaders, recoverPanics, logRequests)   já existe
  → handleSearchPlaces (cmd/api/places.go)                  novo: Content-Type, corpo, decode, mapeamento
      → placesSearcher.PlacesNear (internal/db/places.go)   já existe: limites
          → PlacesWithinRadius (sqlc)                        já existe
```

- **Ficheiro novo `backend/cmd/api/places.go`**, no `package main`, ao lado do `http.go`. Um pacote `internal/httpapi` só por um handler seria estrutura a mais; o `cmd/api` já é onde estão os handlers.
- **Interface do lado de quem usa**, como o `pinger` do `/readyz`:
  ```go
  // placesSearcher is what /places/search needs; *db.Queries satisfies it.
  type placesSearcher interface {
      PlacesNear(ctx context.Context, lon, lat, radiusM float64, limit int32) ([]db.PlacesWithinRadiusRow, error)
  }
  ```
- **`routes(logger, ready pinger, places placesSearcher)`** regista `POST /places/search`. O `main.go` passa `db.New(pool)`. Os chamadores atuais de `routes` (`http_test.go`, `readyz_integration_test.go`, `main.go`) mudam de assinatura no mesmo commit.
- **Ordem dos argumentos:** o pedido traz `lat` e depois `lon`; o `PlacesNear` recebe `(lon, lat)`. O teste unitário com o fake confirma a ordem, e o de integração confirma com o sentinela `swapped`.
- **Timeouts (I4):**
  - **No handler:** `context.WithTimeout(r.Context(), searchTimeout)` com `searchTimeout = 2 * time.Second`. O objetivo de leituras é p95 < 200 ms; 2 s é a margem para um pico, e quando o contexto acaba o pgx cancela a query no Postgres.
  - **No pool da API:** `statement_timeout` de `5s` em `ConnConfig.RuntimeParams`, no `loadConfig`, **só se o `DATABASE_URL` não trouxer um**. É a rede de segurança para qualquer query da API, mesmo as que um dia se esqueçam do contexto. É maior do que o do handler, de propósito: o do handler dispara primeiro e dá uma resposta limpa. O `cmd/migrate` não muda (uma migração pode demorar). **Confirmado no código:** o `cmd/migrate` lê o `DATABASE_URL` no seu próprio `main.go` e nunca chama o `loadConfig` (é outro `package main`), por isso o `statement_timeout` por defeito só chega ao pool da API. A garantia é estrutural (não há teste); o `code-reviewer` confirma que o default fica no `loadConfig` e não num pacote partilhado.
- **Resposta:** `distance_m` com `math.Round`, slice vazio em vez de `nil`, `Content-Type: application/json`.
- **Escrita de erros:** uma função pequena `writeError(w, status, code)` com as mensagens fixas num `switch`. O `recoverPanics` usa-a para o 500.
- **Comentário obrigatório no `main.go`, ao lado do pool:** não ligar um `QueryTracer` do pgx que registe argumentos (o `tracelog` regista-os por defeito), porque os argumentos podem ser a localização do utilizador.

---

## 5. Dados de desenvolvimento (seed)

### 5.1 Forma: um ficheiro SQL corrido à mão com `psql`, fora das migrações

- **Ficheiro:** `db/seeds/dev_places.sql`. **Não vai para `db/migrations/`:** o goose aplicava-o em todos os ambientes (produção incluída) e o sqlc lia-o como esquema.
- **Nada o corre sozinho:** nem a API, nem o `migrate`, nem os testes, nem o CI. Só o comando da secção 7, à mão. Os testes de integração continuam com os seus próprios dados, dentro de transações.
- **Só ASCII** (nomes sem acentos), porque o ficheiro passa por um pipe do PowerShell e assim o encoding não importa.

### 5.2 Conteúdo (o backend-dev escreve o SQL)

1. **Cabeçalho** a dizer, em inglês, que são dados só de desenvolvimento, nunca para produção, e como se corre.
2. **Tudo numa transação** (`BEGIN` … `COMMIT` dentro do ficheiro): corra como correr, ou entra tudo ou nada.
3. **Guarda:** um bloco `DO` que faz `RAISE EXCEPTION` se a tabela tiver **alguma linha cujo nome não comece por `[dev] `**. Numa base com dados reais (os do #6, ou produção), o seed recusa-se e não muda nada.
4. **Idempotente:** apaga as linhas `[dev] %` e volta a inserir. Corre-se as vezes que se quiser e dá sempre o mesmo conjunto (os `id` mudam, o que em dev não importa).
5. **Sítios com nome**, nos mesmos pontos dos testes de integração, para os resultados à mão serem previsíveis:

   | Nome | (lon, lat) |
   |---|---|
   | `[dev] Braga 1 km N` | (-8.4270, 41.5593) |
   | `[dev] Braga 4.5 km E` | (-8.3730, 41.5503) |
   | `[dev] Braga 6 km N` | (-8.4270, 41.6043) |
   | `[dev] Guimaraes` | (-8.2960, 41.4425) |
   | `[dev] Porto` | (-8.6110, 41.1496) |
   | `[dev] Lisboa` | (-9.1393, 38.7223) |

6. **Volume:** uma grelha determinística (sem `random()`) com `generate_series(0, 50)` duas vezes: lon de -8.90 a -7.90 e lat de 41.00 a 42.00, de 0,02 em 0,02 graus. São 2601 pontos `[dev] grid NNNN`. Chega para o mapa do #7 ter o que mostrar e para o `EXPLAIN ANALYZE` usar o índice. Parte da grelha cai no mar e em Espanha: são dados de teste. O ponto da grelha mais perto da Sé de Braga fica a cerca de 1,2 km, por isso o `[dev] Braga 1 km N` continua a ser o primeiro resultado à volta da Sé.
7. **Total esperado: 2607 linhas `[dev] %`.**
8. **Sem nomes nem coordenadas copiados do OSM:** evita a questão da licença ODbL (atribuição e share-alike) antes de o #6 a tratar.

### 5.3 Quem escreve o ficheiro (D9, decidido: opção a)

O backend-dev só escreve em `backend/`, `db/migrations/` e `api/`. A pasta `db/seeds/` está fora do scope dele. Duas opções:
- **(a) Recomendada:** acrescentar `"db/seeds/"` ao `write` do `backend-dev` no `scopes.json`. É uma mudança de uma linha, que tem de ser o David a aprovar (o `CLAUDE.md` proíbe alargar o scope sem ele). O `read` dele já inclui `db/`.
- **(b)** A sessão principal escreve o ficheiro, como faz com o `infra/.env.example`. Não mexe no scope, mas foge a "o backend-dev implementa tudo".

### 5.4 Ligação ao #6

Quando o #6 acrescentar `source`/`source_id`, as linhas `[dev]` ficam sem fonte. Se a migração do #6 puser `NOT NULL` sem default, falha numa base de dev com o seed. **Nota para o plano do #6:** antes dessa migração, apagar o seed com o comando da secção 7 (passo 4). A migração não deve saber que o seed existe.

### 5.5 Antes de produção (achado S4 da revisão `0033`)

A proteção contra o seed chegar a produção é uma convenção (o prefixo `[dev] `), não um mecanismo: numa base vazia a guarda deixa passar, e um nome do OSM pode começar por `[dev] `.
- **Verificação obrigatória antes de qualquer deploy ou importação:** `SELECT count(*) FROM places WHERE name LIKE '[dev] %'` tem de dar **0**. Entra no checklist da issue #30 (release-blocker).
- **No #6:** quando `places` ganhar a coluna `source`, a guarda do seed passa a testá-la (por exemplo, recusar se existir alguma linha com `source` diferente de `dev`) em vez de olhar para o nome, e o seed marca as suas linhas com `source = 'dev'`.

---

## 6. Ficheiros, donos e PRs

Nenhum ficheiro tem dois donos. O `backend/README.md` aparece nos dois PRs, mas com o mesmo dono e um PR de cada vez.

### PR A: seed de desenvolvimento (`chore/25-dev-seed`)

| # | Ficheiro | Dono | Mudança |
|---|---|---|---|
| A1 | `.claude/hooks/scopes.json` | **sessão principal** | Só `"db/seeds/"` no `write` do `backend-dev`, mais nada. Vai neste PR para o security-reviewer o rever |
| A2 | `db/seeds/dev_places.sql` (novo) | backend-dev | Secção 5.2 |
| A3 | `backend/README.md` | backend-dev | Secção "Development data": para que serve, comandos para correr e apagar, a guarda |
| A4 | `CLAUDE.md` ("Comandos") | sessão principal | Os dois comandos do passo 4 da secção 7 (correr e apagar o seed) |

- **Revisões:** o seed é dados de teste (sem code-reviewer), mas o PR altera o `scopes.json`, que é a fronteira de segurança dos agentes. **O security-reviewer corre neste PR** e confirma que a diferença no `scopes.json` é só `"db/seeds/"`. A sessão principal confirma a guarda e a contagem à mão (C11 e C12).

### PR B: o endpoint (`feat/25-places-search`)

| # | Ficheiro | Dono | Mudança |
|---|---|---|---|
| B1 | `api/openapi.yaml` | backend-dev | Secção 1: tag `places`, path, schemas `PlacesSearchRequest`, `PlacesSearchResponse`, `Place`, `Error` |
| B2 | `backend/cmd/api/places.go` (novo) | backend-dev | Handler, `placesSearcher`, tipos do pedido e da resposta, `writeError`, `searchTimeout` |
| B3 | `backend/cmd/api/places_test.go` (novo) | backend-dev | Secção 8.1 |
| B4 | `backend/cmd/api/places_integration_test.go` (novo, `//go:build integration`) | backend-dev | Secção 8.3. Usa o `TestMain` que já existe no `readyz_integration_test.go` (só pode haver um por pacote) |
| B5 | `backend/cmd/api/http.go` | backend-dev | Assinatura de `routes`, rota nova, 500 do `recoverPanics` em JSON |
| B6 | `backend/cmd/api/http_test.go` | backend-dev | `testRoutes` com a nova assinatura; o corpo do 500 de pânico passa a ser o JSON |
| B7 | `backend/cmd/api/main.go` | backend-dev | `routes(logger, pool, db.New(pool))`; comentário sobre o `QueryTracer` (secção 4) |
| B8 | `backend/cmd/api/main_test.go` | backend-dev | Prova da ligação no servidor real (secção 8.2) |
| B9 | `backend/cmd/api/config.go`, `config_test.go` | backend-dev | `statement_timeout` por defeito (secção 4) |
| B10 | `backend/cmd/api/readyz_integration_test.go` | backend-dev | Só a chamada a `routes` |
| B11 | `backend/internal/dbtest/dbtest.go` | backend-dev | Recebe os fixtures `seedPlaces` + `seed` (exportados, por exemplo `dbtest.SeedPlaces(t, tx)`), para os dois pacotes de teste usarem os mesmos |
| B12 | `backend/internal/db/places_integration_test.go` | backend-dev | Passa a usar os fixtures do `dbtest` (só move código) |
| B13 | `backend/README.md` | backend-dev | `POST /places/search`, exemplos com `curl.exe`, `statement_timeout` |
| B14 | `docs/adr/0004-…`, `0005-…` | architect | Rascunhos já escritos (estado "Proposto"). **Passam a "Aceite" só no commit de merge do PR B**, não antes |
| B15 | `docs/security/reviews/0025-places-search.md` (novo) | security-reviewer | Aplica-se: input externo, localização (dado pessoal) e rede |

- **Sem mudanças:** `db/migrations/`, `query.sql` e o código gerado (o `sqlc diff` tem de continuar vazio), `.github/` (o comando de integração e o CI já correm os testes do `cmd/api` com as mesmas montagens), `infra/`, `apps/web/`, `services/ai/`.
- **web-dev, ai-dev e infra-ci:** não entram nesta issue.
- **Pedidos de acesso:** só o da D9, aprovado (PR A, A1).

### Ordem dentro do PR B (testes primeiro), um commit por passo

1. **Contrato** (B1). É a especificação dos testes.
2. **Testes vermelhos** (B3, B4, B6, B8, o teste de B9, B10 a B12) e o **mínimo para compilar**: `routes` com a nova assinatura e um handler que responde sempre 501. O comando rápido compila e falha só nos testes novos.
3. **Implementação** (B2, B5, B7, B9) até ficar tudo verde.
4. **README** (B13).
5. No fim: `gofmt`, `go vet` e `go test` com e sem a tag, `govulncheck`, `sqlc diff` e gitleaks.

**Ordem dos PRs:** A antes de B. O B não depende do A nos testes automáticos, mas os testes à mão do B usam o seed.

**Fluxo:** architect (este plano) → David aprova (D1 a D11) → PR A → PR B: backend-dev → code-reviewer → security-reviewer → sessão principal resume e explica → David faz push e abre o PR (`Closes #25` no PR B).

---

## 7. Como testar à mão (PowerShell, na raiz do repo)

Usa a imagem Go do `backend/README.md` (hoje `1.27.5`; a tag tem de ser igual à linha `go` do `go.mod`).

```powershell
$GO = "golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb"
$M  = @("-v", "${PWD}\backend:/src/backend", "-v", "${PWD}\db\migrations:/src/db/migrations:ro",
        "-v", "outsy-gomod:/go/pkg/mod", "-v", "outsy-gocache:/root/.cache/go-build", "-w", "/src/backend")

# 1. Testes rápidos (sem socket, sem base de dados)
docker run --rm -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src $GO sh -c '! gofmt -l . | grep . && go vet ./... && go test ./... -v'

# 2. Testes de integração (comando do backend/README.md, sem mudanças)
docker run --rm -v /var/run/docker.sock:/var/run/docker.sock -e TESTCONTAINERS_RYUK_DISABLED=true -v "${PWD}\backend:/src/backend:ro" -v "${PWD}\db\migrations:/src/db/migrations:ro" -v "${PWD}\infra\docker-compose.yml:/src/infra/docker-compose.yml:ro" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src/backend $GO sh -c 'go vet -tags integration ./... && go test -count=1 -timeout 5m -tags integration ./... -v'
docker ps -a --filter label=org.testcontainers=true      # vazio

# 3. govulncheck (sem e com a tag) e sqlc diff (sem output)
docker run --rm -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src $GO go tool govulncheck ./...
docker run --rm -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src $GO go tool govulncheck -tags integration -test ./...
docker run --rm -v "${PWD}\backend:/src/backend" -v "${PWD}\db\migrations:/src/db/migrations:ro" -w /src/backend sqlc/sqlc:1.31.1@sha256:70f53171d27b2424e9358869975455a6e955a5aa8e58a998a270a6e34e525537 diff

# 4. Stack, migrações e seed (PR A)
docker compose -f infra/docker-compose.yml up -d --wait
docker run --rm --network outsy_default --env-file infra/.env @M $GO go run ./cmd/migrate up
Get-Content -Raw db/seeds/dev_places.sql | docker compose -f infra/docker-compose.yml exec -T db psql -U outsy -d outsy -v ON_ERROR_STOP=1
docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -tAc "SELECT count(*) FROM places WHERE name LIKE '[dev] %'"   # 2607
#   correr o seed outra vez: continua 2607
#   apagar o seed:
docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -c "DELETE FROM places WHERE name LIKE '[dev] %'"

# 5. API (terminal 1; Ctrl+C para parar)
docker run --rm -it --init --name outsy-api --network outsy_default --env-file infra/.env -p 127.0.0.1:8080:8080 -e API_ADDR=0.0.0.0:8080 @M $GO sh -c "go build -o /tmp/api ./cmd/api && exec /tmp/api"
```

```powershell
# 6. Pedidos (terminal 2). O JSON vai por pipe; '@-' tem aspas porque no PowerShell o @ sozinho é splatting.
$U = "http://127.0.0.1:8080/places/search"
'{"lat":41.5503,"lon":-8.4270,"radius_m":5000}' | curl.exe -s -i -X POST -H "Content-Type: application/json" --data-binary '@-' $U
#   200; o primeiro é "[dev] Braga 1 km N" com distance_m ~1000; distance_m sempre a crescer; no máximo 20; sem o lat/lon do pedido na resposta
'{"lat":41.5503,"lon":-8.4270,"radius_m":100000,"limit":50}' | curl.exe -s -i -X POST -H "Content-Type: application/json" --data-binary '@-' $U   # 200, 50 sítios
'{"lat":38.0,"lon":-30.0,"radius_m":100}' | curl.exe -s -i -X POST -H "Content-Type: application/json" --data-binary '@-' $U                      # 200 {"places":[]}
'{"lat":91,"lon":-8.4270,"radius_m":5000}' | curl.exe -s -i -X POST -H "Content-Type: application/json" --data-binary '@-' $U                    # 422 invalid_coordinates, sem "91" no corpo
'{"lat":41.5503,"lon":-8.4270,"radius_m":100001}' | curl.exe -s -i -X POST -H "Content-Type: application/json" --data-binary '@-' $U             # 422 invalid_radius
'{"lat":41.5503,"lon":-8.4270,"radius_m":5000,"limit":0}' | curl.exe -s -i -X POST -H "Content-Type: application/json" --data-binary '@-' $U     # 422 invalid_limit
'{"lat":41.5503,"lon":-8.4270}' | curl.exe -s -i -X POST -H "Content-Type: application/json" --data-binary '@-' $U                               # 400 invalid_body
'{"lat":1e400,"lon":-8.4270,"radius_m":5000}' | curl.exe -s -i -X POST -H "Content-Type: application/json" --data-binary '@-' $U                 # 400, sem "1e400" no corpo
'{"lat":41.5503,"lon":-8.4270,"radius_m":5000,"x":1}' | curl.exe -s -i -X POST -H "Content-Type: application/json" --data-binary '@-' $U         # 400 (campo desconhecido)
'{"lat":41.5503,"lon":-8.4270,"radius_m":5000}' | curl.exe -s -i -X POST -H "Content-Type: text/plain" --data-binary '@-' $U                     # 415
(' ' * 2048) + '{}' | curl.exe -s -i -X POST -H "Content-Type: application/json" --data-binary '@-' $U                                            # 413
curl.exe -s -i $U                                                                                                                                  # 405, Allow: POST
#   em todas: Cache-Control: no-store, X-Content-Type-Options: nosniff, Referrer-Policy: no-referrer

# 7. Nada de localização nos logs da API
#    (procura "41.5503" e "-8.427" e não "41.55" ou "8.427": um timestamp como "…:41.553" ou "…:08.427" dava um falso alarme)
docker logs outsy-api 2>&1 | Select-String -SimpleMatch "41.5503", "-8.427", "1e400"   # NADA
docker logs outsy-api 2>&1 | Select-String "places/search"                             # só linhas "request" com method, route, status, duration

# 8. Nem nos logs do Postgres (I5, em dev)
docker compose -f infra/docker-compose.yml logs db 2>&1 | Select-String -SimpleMatch "41.5503", "-8.427"   # NADA
docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -tAc "SHOW log_min_duration_statement"   # -1

# 9. Base de dados em baixo: 500 com corpo fixo, uma linha ERROR com kind e sem coordenadas
docker compose -f infra/docker-compose.yml stop db
'{"lat":41.5503,"lon":-8.4270,"radius_m":5000}' | curl.exe -s -i -X POST -H "Content-Type: application/json" --data-binary '@-' $U   # 500 {"code":"internal",...}
docker logs outsy-api 2>&1 | Select-String "places search failed"                                                                    # kind=other ou kind=timeout, sem mensagem do pgx
docker compose -f infra/docker-compose.yml up -d --wait

# 10. gitleaks
docker run --rm --network none -v "${PWD}:/repo:ro" ghcr.io/gitleaks/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f git /repo --redact --no-banner
```

O pipe do PowerShell acrescenta uma mudança de linha no fim do JSON. O decoder aceita espaços depois do objeto, por isso não muda o resultado.

---

## 8. Testes (escritos antes do código)

Table tests, stdlib, `t.Parallel()` onde já se usa. Os testes de privacidade usam o `loggerWithoutTime` que já existe (o timestamp podia conter `41.55`).

### 8.1 Unitários, `places_test.go` (sem Docker)

Dois tipos de "base de dados":
- **Fake `placesSearcher`**, que regista os argumentos recebidos e devolve linhas ou um erro. Serve para a forma do pedido, o mapeamento e a resposta.
- **`db.New(unreachablePool(t))`** (o helper que já existe no `http_test.go`): o `validateNear` real rejeita antes de ligar, por isso os 422 testam-se com a validação verdadeira, sem fake e sem Docker.

| Caso | Esperado |
|---|---|
| Pedido válido sem `limit` | 200; o fake recebeu `lon=-8.427`, `lat=41.5503` **nesta ordem**, `radiusM=5000`, `limit=0` |
| `limit: 50` | o fake recebeu `50` |
| Fake devolve `nil` | 200, corpo exatamente `{"places":[]}` |
| Fake devolve 2 linhas com `DistanceM` 999.6 e 4500.4 | `distance_m` 1000 e 4500; campos e ordem certos; corpo sem o centro do pedido |
| `Content-Type` ausente, `text/plain`, `application/x-www-form-urlencoded` | 415 `unsupported_media_type`; fake não chamado |
| `application/json; charset=utf-8` | 200 |
| Corpo de 2 KiB | 413 `body_too_large` |
| Corpo vazio; `{`; `{}{}`; `[]`; campo desconhecido; `lat` em falta; `lat: null`; `"lat":"41.5"`; `radius_m: 5000.5`; `limit: 1e10`; `lat: 1e400` | 400 `invalid_body`; fake não chamado |
| `limit: 0` e `limit: -1` | 422 `invalid_limit` |
| `lat: 91`, `lon: -180.5` (validação real) | 422 `invalid_coordinates` |
| `radius_m: 0`, `radius_m: 100001` (validação real) | 422 `invalid_radius` |
| Fake devolve `errors.New("boom 41.5503")` | 500 `internal`; uma linha `places search failed` com `kind=other`; nem `boom` nem `41.5503` no log ou no corpo |
| Fake devolve um `*pgconn.PgError{Code: "57014", Message: "…41.5503…"}` | 500; `kind=57014`; a mensagem não aparece |
| Fake espera pelo fim do contexto | o contexto recebido tem prazo, no máximo `searchTimeout` depois do início (sem `sleep`) |
| Contexto do pedido já cancelado e o fake devolve `context.Canceled` | sem linha ERROR |
| `GET /places/search` | 405, `Allow: POST` |
| **Privacidade, em todos os casos acima** | Com `lat=41.5503`, `lon=-8.4270`, `radius_m=4321`: nem o log nem o corpo da resposta contêm `41.55`, `8.427`, `4321` nem `1e400`; a linha `request` tem `route="POST /places/search"` |
| Por `newHandler` | os três cabeçalhos de segurança em 200, 400, 413, 415, 422 e 500 |

Cada erro: `Content-Type: application/json` e corpo exatamente `{"code":"…","message":"<mensagem fixa>"}`.

### 8.2 Outros unitários

- **`http_test.go`:** o 500 de um pânico passa a ser `application/json` com `code: internal`. Os testes de privacidade dos pânicos continuam iguais e verdes.
- **`config_test.go`:**
  - sem `statement_timeout` no URL → `cfg.pool.ConnConfig.RuntimeParams["statement_timeout"]` é `5s`;
  - `…?statement_timeout=1000` no URL → fica `1000`.
- **`main_test.go`** (`TestRunServesAndShutsDownOnCancel`): `POST /places/search` válido ao servidor real, com a base de dados inalcançável → 500 com `Content-Type: application/json`. Prova que o `main.go` liga o handler ao pool.

### 8.3 Integração, `places_integration_test.go` (`-tags integration`)

O handler recebe `db.New(tx)`, por isso cada caso corre numa transação com rollback, como no `internal/db`. Usa os fixtures movidos para o `dbtest` (centro na Sé de Braga).

| Caso | Esperado |
|---|---|
| 5000 m | 200, nomes `[1km-north, 4.5km-east]`; `distance_m` entre 990 e 1010 e entre 4400 e 4600 |
| 100 000 m | `[1km-north, 4.5km-east, 6km-north, porto]`; nunca `lisbon` nem `swapped` (apanha lat/lon trocadas na camada HTTP) |
| `limit: 1` | só `1km-north` |
| 100 m | `{"places":[]}` |
| `lat: 91` | 422 com o pool real (a query nunca corre) |
| `statement_timeout` ativo | com o pool criado pelo `loadConfig`, `SHOW statement_timeout` devolve `5s` |

---

## 9. Riscos

| Risco | Efeito | Mitigação |
|---|---|---|
| Alguém acrescenta um log com `err.Error()` ou com o pedido | Localização nos logs | Regra da secção 2.2; teste de privacidade em todos os casos; code-reviewer e security-reviewer |
| Alguém liga um `QueryTracer` do pgx (por exemplo o `tracelog`), que regista os argumentos por defeito | Coordenadas em todos os logs de queries | Comentário no `main.go` ao lado do pool; ponto da revisão de segurança |
| Logs do Postgres com parâmetros em produção (I5) | Coordenadas nos logs da base de dados | Verificado em dev (passo 8); continua aberto para produção |
| Sem rate limit | Um cliente faz muitas queries de 100 km | Hoje a API só escuta em `127.0.0.1`; o custo por pedido está limitado (1 KiB, 50 linhas, 2 s, `statement_timeout`). O rate limit fica como bloqueio de release (D8, P2) |
| Raio de 100 km com muitos dados (depois do #6) | Mais lento do que o p95 de 200 ms | Medir com `EXPLAIN ANALYZE` quando houver dados reais; a ordenação por KNN (`<->`) fica como plano B (plano 4, secção 9) |
| DNS rebinding em dev (I2 da revisão `0003`) | Um site malicioso consegue consultar a API local | Só devolve catálogo público e o que o próprio atacante enviou; nada do David passa. O I2 continua aberto até haver dados privados |
| O web (#7) noutra origem em dev | O browser bloqueia o pedido (sem CORS) | O #7 usa um proxy da mesma origem (Nuxt em dev, Caddy em produção); CORS só com ADR |
| O seed corre contra uma base com dados reais | Dados de teste misturados com os reais | Guarda que recusa se houver linhas sem `[dev] `; nada o corre automaticamente |
| A migração do #6 com `source NOT NULL` falha numa base com o seed | `migrate up` falha em dev | Nota na secção 5.4 para o plano do #6 |
| Limites duplicados no contrato e no Go | Divergem com o tempo | C9; o code-reviewer compara os dois |
| `encoding/json` sem distinguir maiúsculas e com chaves repetidas | `"LAT"` aceite; `{"lat":1,"lat":2}` fica 2 | Aceite (sem impacto de segurança); `json/v2` se estiver disponível sem `GOEXPERIMENT` (secção 3) |

### STRIDE rápido

| Ameaça | Cenário | Mitigação |
|---|---|---|
| **S**poofing | Sem autenticação: qualquer um chama o endpoint | Os sítios são catálogo público, sem dono. Quando houver sessões, decide-se se este endpoint as exige (P2) |
| **T**ampering | SQL injection pelos campos; corpo malformado para confundir o parser | SQL só pelo sqlc, com parâmetros tipados (`float8`, `int`); decoder estrito, campos desconhecidos rejeitados, um só objeto |
| **R**epudiation | Não se sabe quem pediu o quê | De propósito: registar quem pesquisou onde é exatamente o dado que não se pode guardar. Fica só a linha de acesso, sem identidade |
| **I**nformation disclosure | Localização no URL, nos logs, nos erros, em caches ou nas métricas; detalhes da base de dados nos 500 | `POST` com corpo (ADR 0004); linha de acesso só com a rota; erros com mensagens fixas (ADR 0005), sem mensagens do decoder nem do pgx; `no-store`; resposta sem o centro; log dos 500 só com `kind` |
| **D**enial of service | Corpos enormes ou lentos, raio máximo em ciclo, queries que não acabam | `MaxBytesReader` de 1 KiB, `ReadTimeout` de 10 s, limites do `PlacesNear`, contexto de 2 s, `statement_timeout` de 5 s, pool limitado. Falta o rate limit (D8) |
| **E**levation of privilege | O endpoint chega a outras tabelas ou escreve | Só uma query de leitura gerada pelo sqlc. A API ainda liga como superuser (I1/I2 da `0004`, bloqueio de release) |

---

## 10. Critérios de aceitação

Comandos da secção 7.

**PR A**
- [ ] **C11.** O seed corre duas vezes seguidas sem erro e a contagem dá 2607 das duas vezes (passo 4).
- [ ] **C12.** Com uma linha que não seja `[dev]` (`docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -c "INSERT INTO places (name, geom) VALUES ('real', ST_Point(-8.4, 41.5, 4326))"`), o seed falha com a mensagem da guarda, o `psql` sai com erro e a contagem `[dev]` não muda. Depois: `... -c "DELETE FROM places WHERE name = 'real'"`.
- [ ] **C13.** `db/seeds/` não é lido pelo goose, pelo sqlc nem pelos testes: `Select-String -Path backend\sqlc.yaml, backend\cmd\migrate\*.go, backend\internal\dbtest\*.go -Pattern 'seeds'` não devolve nada.

**PR B**
- [ ] **C1.** Passo 1 verde, incluindo a tabela da secção 8.1.
- [ ] **C2.** Passo 2 verde, com `--- PASS` para os testes do `places_integration_test.go` do `cmd/api`; `docker ps -a --filter label=org.testcontainers=true` vazio no fim.
- [ ] **C3.** Passo 3: os dois `govulncheck` verdes e o `sqlc diff` sem output.
- [ ] **C4.** Passo 6: todos os status e `code` como anotado, e os três cabeçalhos de segurança em todas as respostas.
- [ ] **C5.** Passos 7 e 8: nenhuma coordenada nos logs da API nem do Postgres.
- [ ] **C6.** Passo 9: 500 com o corpo fixo; a linha ERROR tem `kind` e não tem a mensagem do pgx.
- [ ] **C7.** Passo 10: gitleaks sem achados.
- [ ] **C8.** O `api/openapi.yaml` tem `POST /places/search` com 200, 400, 413, 415, 422 e 500, os schemas da secção 1 com `additionalProperties: false`, e os limites 1..100000, 1..50 e `default: 20`.
- [ ] **C9.** Os limites não são repetidos como literais no handler: `Get-ChildItem backend\cmd\api -Filter *.go | Where-Object Name -notlike '*_test.go' | Select-String -Pattern '\b100_?000\b|\b50\b'` não devolve nada. (Referências a `db.MaxRadiusM` e `db.MaxResults` são permitidas: é a fonte única.)
- [ ] **C10.** O `PlacesWithinRadius` continua a ser chamado só pelo `PlacesNear`: `Get-ChildItem backend -Recurse -Filter *.go | Select-String 'PlacesWithinRadius\('` só mostra o código gerado, o `places.go` do `internal/db` e os testes.
- [ ] **C14.** No PR, o job `go` do CI fica verde e o log mostra os testes novos a passar; os nomes dos checks não mudam.

---

## 11. Alternativas descartadas

| Alternativa | Porque não |
|---|---|
| **`GET /places?lat=…&lon=…`** | A localização ia para o URL: logs do Caddy, histórico do browser, `Referer`, caches. Contra o `CLAUDE.md` (ADR 0004) |
| **`GET` com as coordenadas num cabeçalho** | Fora do normal, os proxies registam cabeçalhos com frequência e o cliente gerado do OpenAPI fica estranho |
| **`GET` com corpo** | O HTTP não lhe dá significado; muitos proxies e clientes deitam-no fora |
| **Raio em km no contrato** | O produto fala em km, mas a base de dados e o `PlacesNear` usam metros. Metros inteiros evitam conversões duplicadas e decimais; o web mostra km |
| **Coordenadas como array `[lon, lat]`** | É a ordem do GeoJSON e é aí que se trocam lat e lon. Campos com nome não têm ordem |
| **RFC 9457 (`application/problem+json`)** | Padrão, mas com `type`, `title`, `status`, `detail` e `instance`. O `detail` convida a pôr os valores recebidos na mensagem. `{code, message}` chega e é mais difícil de usar mal (ADR 0005) |
| **Tudo 400 (sem 413, 415 e 422)** | Mais simples, mas esconde do cliente se o problema é o formato, o tamanho ou o valor. A diferença custa três ramos |
| **Validar os limites também no handler** | Duas cópias da mesma regra; o `PlacesNear` foi feito para ser o único sítio (plano 4, 1.3) |
| **Struct sem ponteiros** | Um campo em falta virava `0`, que é uma coordenada válida |
| **Pacote `internal/httpapi`** | Um handler não justifica um pacote; o `cmd/api` já tem os handlers |
| **Registar o número de resultados ou um geohash "anonimizado"** | O número de resultados e uma célula grosseira já dizem a zona da pessoa |
| **Arredondar as coordenadas no servidor** | Nada é guardado nem registado, por isso não protege nada e piora as distâncias. Se for preciso, é o web que arredonda antes de enviar (P1) |
| **Rate limit em memória na API já** | Sem deploy não há IP real (atrás do Caddy é preciso confiar no `X-Forwarded-For`) e sem sessões não há utilizador. Fica para o deploy (D8) |
| **Seed como migração goose** | Ia parar a produção, e o sqlc lia-o como esquema |
| **Seed como binário Go (`cmd/seed`)** | Mais código e mais um comando para fazer o mesmo que um `psql` |
| **Seed com dados reais do OSM** | Licença ODbL (atribuição e share-alike) antes de o #6 a tratar; o #6 traz os dados reais |
| **Seed com `random()`** | Resultados à mão diferentes em cada corrida |
| **Um só PR com o seed** | Mistura dados de teste com o primeiro endpoint com dados pessoais, e a revisão de segurança fica com mais ruído. Dois PRs pequenos revêem-se melhor (D10) |
| **CORS na API para o Nuxt em dev** | Abre a API a outras origens; o proxy da mesma origem resolve sem isso |

---

## Decisões para o David aprovar

1. **D1.** `POST /places/search`, com a localização no corpo, e o ADR 0004 a tornar isto regra para todos os endpoints com a localização do utilizador.
2. **D2.** Formato de erro `{"code", "message"}`, com mensagens fixas e sem eco do input (ADR 0005). O 500 dos pânicos passa a usá-lo.
3. **D3.** O raio vai em **metros inteiros** na API; o web converte de km.
4. **D4.** Status 400, 413, 415, 422 e 500, com a tabela da secção 1.3.
5. **D5.** `limit` é opcional (20 por defeito); um `0` explícito dá 422.
6. **D6.** O que se regista: só a linha de acesso, e nos 500 uma linha ERROR com `kind`. Nada de coordenadas, contagens ou mensagens de erro.
7. **D7.** Timeouts: 2 s no handler e `statement_timeout` de 5 s no pool da API (fecha o I4 da `0004`).
8. **D8.** **Rate limit adiado** para o issue de deploy, como bloqueio de release, junto com I1/I2. Hoje a API só escuta em `127.0.0.1`.
9. **D9.** Seed em `db/seeds/dev_places.sql`, corrido à mão com `psql`. **Quem o escreve:** (a) acrescentar `"db/seeds/"` ao `write` do `backend-dev` no `scopes.json` (recomendado), ou (b) a sessão principal escreve-o.
10. **D10.** Dois PRs: A (seed) e B (endpoint). Como a regra é "uma issue, um PR": (a) abrir uma issue pequena para o seed (recomendado), ou (b) aceitar dois PRs no #25.
11. **D11.** O servidor não arredonda as coordenadas recebidas.

## Perguntas de produto (não as decidi)

- **P1. O web deve arredondar a localização antes de a enviar?** Por exemplo, 3 casas decimais (cerca de 100 m). Protege um pouco mais se a resposta for parar a algum lado, mas as distâncias ficam com até ~100 m de erro. Decide-se no #7; aqui o contrato aceita qualquer precisão.
- **P2. Quando houver deploy, este endpoint fica aberto sem sessão?** A saída da Fase 0 é um mapa com sítios reais (`produto.md` §15), sem falar de login. Se ficar aberto, o rate limit tem de ser por IP no Caddy; se exigir sessão, pode ser por utilizador. Isto define o issue de rate limit (D8).
- **P3. Os nomes do seed ficam sintéticos (`[dev] Braga 1 km N`) ou queres nomes de sítios reais escritos à mão?** Proponho sintéticos: não há questão de licença e ninguém os confunde com dados reais. Os reais chegam com o #6.

## Decisões do David (11 dez 2026)

D1 a D11 aprovadas, com estas decisões e acrescentos:

- **D9:** acrescenta-se **só** `"db/seeds/"` ao `write` do `backend-dev`, no PR A, para o security-reviewer rever.
- **D10:** o seed tem **issue própria, a #33** (em inglês), e o PR A (`chore/33-dev-seed`) fecha-a. O PR B fecha o #25. O branch do PR A usa o número dessa issue.
- **P1:** nota para o #7 (o web decide se arredonda antes de enviar). Nada a fazer aqui.
- **P2:** **rate limit por IP por defeito** (no Caddy). **Pergunta em aberto:** se o endpoint passar a exigir sessão, o limite passa a ser por utilizador? Decide-se quando houver auth e deve constar da secção "Perguntas em aberto" do `docs/produto.md`.
- **P3:** nomes sintéticos com prefixo `[dev]`.
- **D8 (acrescento):** o rate limit adiado entra no **checklist da issue #30** (release-blocker), para não se perder.
- **ADRs 0004 e 0005:** ficam "Propostos" até ao merge do PR B; só aí passam a "Aceite".
- **`statement_timeout`:** confirmado que só se aplica ao pool da API e não ao `cmd/migrate` (secção 4).
