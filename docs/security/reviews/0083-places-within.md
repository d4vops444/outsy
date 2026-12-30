# Revisão de segurança: #83, `within` no `POST /places/search`

- **Branch:** `feat/83-lugares-na-area` (diff não commitado)
- **Âmbito:** `backend/cmd/api/places.go` (`searchWithin`, `decodeSearchRequest`, `searchError`), `reachable.go` (o serviço `reachability`, `startPoint`, `maxRoadM`), `http.go` (`invalid_minutes`, uma só `reachability` para os dois endpoints), `backend/internal/db/query.sql`, `query.sql.go` (`PlacesWithinArea`) e `places.go` (`PlacesInArea`, `ValidateRadius`); testes novos e alterados (`places_within_test.go`, `places_test.go`, `reachable_test.go`, `places_integration_test.go`); `api/openapi.yaml`; `backend/README.md`; ADR 0009 (secção "Lugares dentro da área"); web (`usePlacesSearch.ts`, `en.json`, `pt-PT.json`, teste unitário: só o código novo). Contexto: o relatório `0079-reachable.md` e o ADR 0009.
- **Revisor:** agente `security-reviewer`
- **Data:** 2026-12-30

## Veredicto

**Aprovado, com 3 achados baixos e 5 informativos. Não há críticos, altos nem médios.**

O desenho responde bem ao que interessa: o cliente só consegue fazer chegar à query dois `float64` arredondados (o ponto), um `radius_m` validado e um `limit` validado. O polígono vem só do Valhalla, passa pela validação estrita do `valhalla.go`, é re-serializado pela API a partir de `float64` e entra como **parâmetro `$5`**, nunca como texto de SQL. O `within` não aceita nenhum campo a mais (`DisallowUnknownFields` também dentro do objeto aninhado). A ordem das validações é boa, com **uma exceção** (B1: o limite máximo de resultados). A barreira partilhada não dá a um atacante nada que o `/reachable` já não desse. O `/places/search` sem `within` continua independente do Valhalla (há teste).

O que fica por corrigir ou decidir:

- **B1** `limit` acima de 50 só é recusado **depois** de se pedir a área ao Valhalla (gasta um dos 4 lugares e cerca de 0,7 s para devolver um 422).
- **B2** O custo da query é proporcional aos lugares dentro da caixa do polígono, não ao `LIMIT`. Hoje (8931 lugares) são 10 a 40 ms; com a importação nacional ou maior (#75) tem de se medir outra vez. O que protege é o `searchTimeout` de 2 s, e um timeout dá 500 (não 503) e convida a repetir, o que volta a pedir o Valhalla.
- **B3** Os testes de privacidade do `within` provam menos do que parece em dois caminhos (o ERROR da base de dados e o "ocupado").

Nenhum bloqueia o merge. **Convém corrigir o B1 antes do merge** (é pequeno, e fecha o ponto 3 do pedido sem exceções). O limitador por cliente do #30 continua bloqueante antes de expor (I1).

## O que foi verificado e como

- **Lido:** `git status` e `git diff` de todos os ficheiros acima, `places_within_test.go` (novo) completo, e, para contexto, `places.go`, `reachable.go` e `valhalla.go` (`Areas` e `toMultiPolygon`), `config.go`, `main.go`, o `docker-compose.yml` (portas, memória, `cpus`), a migração `00002` (índice `places_geog_gist`) e o relatório `0079`.
- **Nomes de fornecedores e sites (regra do pedido):** procurei nomes de sites de descarga e de fornecedores de mapas ou de dados de sítios nos ficheiros versionados deste diff (backend, api, ADR, README, web). **Sem resultados.** Este relatório só nomeia "OpenStreetMap". Não abri `infra/.env`, ficheiros `*.local*` nem `sources.local`.
- **Segredos:** nenhum no diff (não há URLs, tokens nem credenciais; o `go.mod` e o `go.sum` não mudaram, por isso **não entram dependências novas**). O `gitleaks` e o `govulncheck` **não estão instalados** no ambiente do revisor (exit 127): a falta de segredos e de vulnerabilidades é por leitura, não por scanner.
- **Não executado:** testes Go, `go vet`, migrações, `EXPLAIN`, Valhalla, tiles. Os números do ADR (21 e 41 ms, 250 vezes, 0 diferenças em 6 áreas) são **citados**, não reproduzidos por mim.

## Threat model (STRIDE) da mudança

| Ameaça | Estado |
|---|---|
| Spoofing | `/places/search` é anónimo, como antes. Sem sessões nem recursos de utilizador: não há IDOR |
| Tampering | O cliente não envia polígono (campo inexistente, testado). O JSON do polígono é construído pela API a partir de `[][][][2]float64`; só leva `type` e `coordinates`. SQL estático com 5 parâmetros |
| Repudiation | Uma linha de acesso e, nos erros, uma linha com `route` + `kind`. Sem identificar quem pede |
| Information disclosure | Ponto, ponto arredondado e polígono nunca em logs, URLs, erros nem respostas (secção 5). Nada novo que o `/reachable` já não desse (secção 8) |
| Denial of service | B1, B2, I1. A barreira de 4 é partilhada; o custo de base de dados cresce com os dados |
| Elevation of privilege | Sem novos privilégios: nem redes, nem portas, nem ficheiros. A `api` continua em `127.0.0.1:8080` (`docker-compose.yml:47`) |

## 1. O que chega à query

| Parâmetro | Origem | Limite | Prova |
|---|---|---|---|
| `$1` lon, `$2` lat | `startPoint`: o ponto do cliente **arredondado a 4 casas** e verificado **depois** de arredondar contra a caixa do Norte (`NaN` e infinitos caem fora) | caixa `-8.95..-6.10`, `40.75..42.20` | `reachable.go:93-98`, `places.go:136` |
| `$3` radius | `*int32` do JSON, validado por `db.ValidateRadius` (`> 0` e `<= 100000`, comparação positiva) antes do Valhalla, e outra vez dentro de `PlacesInArea` | 1 a 100000 m | `places.go:152-160`, `db/places.go:68-72, 83-88` |
| `$4` limit | `*int32`; `< 1` recusado no handler, `> 50` recusado em `validateNear` (**depois** do Valhalla: B1) | 1 a 50 | `places.go:86-93`, `db/places.go:90` |
| `$5` area | `json.Marshal(multiPolygon)`: tipo `multiPolygon{Type, Coordinates [][][][2]float64}`, `Type` sempre `"MultiPolygon"` posto pelo código. Vem do Valhalla, validado e arredondado a 5 casas, anéis fechados, no máximo 100 000 pontos | 2,5 MB no pior caso, cerca de 80 KB real | `places.go:176`, `valhalla.go:224-268`, `reachable.go:48-51` |

- **Sem concatenação de SQL.** `PlacesWithinArea` é uma `const` gerada pelo sqlc (`query.sql.go:14-28`) com `$1..$5`; `q.db.Query(ctx, placesWithinArea, args...)` (`:57-66`). O único `"EXPLAIN ... "+placesWithinArea` está num teste e junta uma constante (`places_integration_test.go`, `TestPlacesWithinAreaUsesIndex`). `PlacesInArea` só tem **um** chamador: `searchWithin` (`places.go:184`).
- **O cliente não escolhe o polígono, o modo de contorno nem os minutos.** `within` só aceita `mode` e `minutes`; `minutes` é `*int` (uma fração, uma string ou `1e1` dão `invalid_body`), e a lista é fechada (`slices.Contains(reachableMinutes, minutes)`, `places.go:147`). O teste `the client does not send a polygon` confirma que um `polygon` dentro de `within` dá 400.
- **O `Marshal` não pode acrescentar nada** (por exemplo um `crs` ou propriedades do Valhalla): a estrutura só tem `type` e `coordinates`, e os floats são validados em `validLatLon` (`NaN` e infinitos falhariam já o `Unmarshal`/validação).
- **`ST_GeomFromGeoJSON(@area::text)`:** o `::text` escolhe a sobrecarga `text` (há `json` e `jsonb`). Em PostGIS 3.6 (`docker-compose.yml:5`) o SRID por omissão é 4326, o mesmo da coluna; o teste de integração com `ST_Covers(geometry, geometry)` passa, por isso não há "mixed SRID".
- **O `ST_GeomFromGeoJSON` num CTE `MATERIALIZED`** faz o parse **uma vez** (e não por lugar). Está certo e é a defesa certa contra um custo de parse proporcional a 8931 (ou a milhões) de linhas.
- **O `OR` com `radius_m` nulo:** `$3::float8 IS NULL OR ST_DWithin(..., $3::float8)`. Com `NULL`, o planner de planos personalizados elimina o `OR`; com um valor, a primeira metade é falsa e fica só o `ST_DWithin`. É um padrão seguro (parametrizado, sem texto). A única nota é de desempenho (B2): num plano **genérico** o `ST_DWithin` não consegue usar índice por causa do `OR`.

## 2. Custo e negação de serviço da query

- **Forma do custo:** `WHERE p.geom::geography && a.g::geography` (índice `places_geog_gist`, `00002_create_places.sql:9`) devolve os candidatos da **caixa** do polígono; `ST_Covers` planar corre em cada um; `ORDER BY distance_m, p.id LIMIT n` obriga a calcular e ordenar **todos** os que passam. O `LIMIT` (máx. 50) não reduz o trabalho, só a resposta. Custo: O(candidatos na caixa), com um ponto em polígono de cerca de 2300 pontos e um `ST_Distance` esferoidal por candidato.
- **Hoje:** 41 ms no pior caso medido (60 min de carro, 8928 dos 8931 lugares). **Com milhões de lugares** a 60 min de carro seriam, por extrapolação linear, segundos a dezenas de segundos (a ordem de grandeza: 4,6 µs por lugar nos números do ADR). **Quem limita é o tempo, não o volume:** `searchTimeout` de 2 s (`places.go:24`, o `context` cancela a query no servidor) e `statement_timeout` de 5 s por omissão (`config.go:14`). Está bem como rede de segurança.
- **O que fica por responder (B2):** (a) o resultado de um timeout é 500 `internal`, e o cliente tenta outra vez e volta a pagar o Valhalla (0,7 s e um lugar da barreira); (b) com o raio dado e um plano genérico não há atalho por índice no raio; (c) as 4 chamadas ao Valhalla estão limitadas, mas **a query não está** (não há barreira nela): até ~6 pedidos por segundo × 2 s de base de dados dão ~12 ligações a competir com `/readyz` e com a pesquisa sem `within` num pool com o tamanho por omissão do pgx (`max(4, CPUs)`; não li a configuração do pool). Hoje (10 a 40 ms) não é um problema.
- **Polígono grande vs poucos lugares:** o custo é o do polígono (o ponto em polígono por candidato), não o da área em km². Uma área enorme com poucos lugares custa pouco (poucos candidatos); uma área pequena com muitos lugares (centro de uma cidade densa) custa mais por km². Os dois cenários extremos estão cobertos pelo timeout de 2 s.
- **Memória:** 1 `string` de cerca de 80 KB por pedido em curso (no máximo 2,5 MB se o Valhalla devolvesse o limite dos 100 000 pontos). Sem problema com o `mem_limit` de 256 MB.

## 3. Ordem das validações

Sequência real: `Content-Type` e corpo (1 KiB, `DisallowUnknownFields`) → campos obrigatórios → `limit < 1` → **coordenadas (arredondadas, na caixa)** → **modo** → **minutos** → **raio** → [só aqui] `re.areas` (barreira, `/locate`, `/isochrone`) → query (`places.go:79-184`).

- **Nenhuma chamada ao Valhalla antes de validar coordenadas, modo, minutos e raio.** Prova: `TestSearchWithinRejects` confirma 0 chamadas ao motor e 0 à base de dados em 19 casos, incluindo a ordem (coordenadas antes do modo, modo antes dos minutos). Um pedido inválido também não gasta lugar (a barreira é pedida em `reachable.go:117-121`, depois de tudo isto).
- **A exceção:** `limit` entre 51 e `int32` máximo passa o handler (`places.go:86-93` só rejeita `< 1`) e só é recusado dentro de `PlacesInArea` → `validateNear` (`db/places.go:90`), **depois** do Valhalla. Ver B1. O teste `limit 0` não apanha isto (esse caso é o que o handler já trata).

## 4. A barreira partilhada de 4 lugares

- **Mecânica certa:** os dois endpoints usam **a mesma** `*reachability` (`http.go:32`), e o código da barreira foi movido sem mudar de comportamento: `select` com `default` (sem fila), `WithoutCancel` + timeout, libertação **antes** de escrever a resposta, e quando há timeout o lugar fica ocupado mais um timeout (`reachable.go:117-134`). A ordem dos `defer` mantém-se (a libertação corre antes do `cancel`, por isso `ctx.Err()` só mostra o prazo), e o lugar nunca é libertado duas vezes. Os testes do #79 (`TestReachableBusy`, `ClientGone`, `SlotsStayTakenAfterATimeout`, `SlotIsFreeWhileTheAnswerIsWritten`) passam a usar `newReachability`.
- **Um atacante pode esgotar os 4 lugares com `within` e deixar o `/reachable` em 503, e vice-versa.** Sim. Custo para o atacante: ~6 pedidos por segundo de carro (4 lugares ÷ 0,7 s), e menos a pé. **Não é uma capacidade nova**: já podia fazer o mesmo só com o `/reachable`, e isso ficou aceite no #79 (I5) com o limitador por cliente (#30) como condição para expor. O que muda é que **o conjunto de funcionalidades que cai junto aumenta**: o `/reachable` e a pesquisa com `within`. A pesquisa **sem** `within` não é afetada (teste `TestSearchWithinSharesTheSlotsWithReachable` e `a search without within works with the engine down`).
- **Impacto real para utilizadores legítimos (não só atacantes):** o fluxo "desenhar a área e buscar os lugares" gasta 2 lugares e 1,4 s por utilizador, por isso a capacidade do serviço cai a metade (cerca de 3 fluxos por segundo). A cache (decisão do David) é a resposta de capacidade, não de segurança.
- **Aceitável sem o limitador do #30?** Sim **enquanto a API só escutar em `127.0.0.1`** (`docker-compose.yml:47`). Não é aceitável com a API exposta (já era assim no #79): ver I1. Sugestão para o #30: o limitador deve contar o `within` como o `/reachable` (custo alto), não como uma pesquisa normal.
- **Sinal lateral (Info):** o "ocupado" (503) diz a um terceiro que alguém está a calcular uma área nesse instante. Não revela de onde nem quem; não se corrige.

## 5. Privacidade: coordenadas, polígono e ponto arredondado

| Caminho | Resultado | Prova |
|---|---|---|
| Logs de acesso | Só método, `route` (o padrão do mux), estado, duração. Nunca `r.URL` nem corpo | `http.go:244-258` (do #79) |
| Falha de routing | WARN com `route` e `kind` (e DEBUG para `busy` e `not_configured`) | `reachable.go:195-211` |
| Falha da base de dados | ERROR com `route` e `kind`: o SQLSTATE, `timeout` ou `other`. **Nunca** `err.Error()`, nem `Message`, `Detail` ou `Where` do `*pgconn.PgError` (que, num erro de geometria do PostGIS, **pode trazer coordenadas do polígono**) | `places.go:254-276` |
| `pgx` | Sem `QueryTracer` (o comentário de `main.go:70` avisa-o) | `main.go:70-72` |
| URL | Tudo em corpo de `POST` | contrato |
| Resposta | Só `places` (`id`, `name`, `category`, `lat`, `lon`, `distance_m` dos lugares). Não repete o ponto, o raio, o polígono nem o `within` | `places.go:53-65, 113-117` |
| Cache | `no-store` em todas as respostas | `http.go:106-119` |
| Postgres (servidor) | Os parâmetros de uma query só vão para o log do servidor com `log_statement`/`log_min_duration_statement`, que o Compose não define (`log_parameter_max_length_on_error` é 0 por omissão); não vi nenhum `command:` com `log_` no serviço `db` | `docker-compose.yml` (0 resultados para `log_`) |

**Os testes provam isto?** Em parte.

- `checkWithin` procura em **todos os casos** (válidos, 4xx, 422, 500, 503) `"MultiPolygon"`, `"coordinates"`, `"41.609"` e `"8.317"` no log e (os dois últimos) no corpo, e confirma uma só linha de acesso para `POST /places/search`. Apanha o ponto (original e arredondado) e o polígono serializado. Bom.
- `TestSearchWithinDatabaseError` injeta um erro com **o ponto e um anel** no texto (`boom at 41.60917 -8.31777 [[-8.5,41.5],...`) e exige uma só linha ERROR com `kind=other`. Como o texto do erro contém `41.609`, **prova que `err.Error()` não vai para o log**. Não prova o mesmo para o anel (os números `-8.5,41.5` não estão na lista de fugas), mas basta, porque se o texto do erro fosse registado já falharia pelo ponto.
- **O que não provam (B3):** (a) o ERROR da base de dados **não** exige que a linha tenha exatamente os campos esperados (o teste do `/reachable` exige 4); um atributo novo com outro valor passaria; (b) o caminho "ocupado" de `TestSearchWithinSharesTheSlotsWithReachable` só confere estados, não passa por `checkWithin`; (c) não há teste com um `*pgconn.PgError` real (`Message`/`Detail` com coordenadas) para o `within`, só com um erro genérico. O código está certo; falta a rede de segurança.

## 6. `invalid_minutes` e o 503 novo

- **Contrato e mensagem:** `invalid_minutes` (422, "The minutes must be 15, 30 or 60.") tem texto fixo e entra no enum do `Error` (`openapi.yaml`). Não repete nada do pedido. `writeError` continua a trocar um código desconhecido por `internal`.
- **O `/places/search` passa a poder devolver 503** (`routing_unavailable`, com `Retry-After`), mas **só com `within`**; o `openapi.yaml` diz-o na descrição do 503 e o teste `a search without within works with the engine down` prova que a pesquisa normal nunca o devolve.
- **Web:** `KNOWN_CODES` é `Record<ErrorCode, true>`, por isso a falta de `invalid_minutes` rebentaria o `typecheck`, e o teste dos locales falha se faltar a tradução. Estão as duas (`en.json` e `pt-PT.json`) e o teste unitário passou a cobrir o código. Só se lê o `code`; o `message` nunca se mostra. O `routing_unavailable` já existia no `KNOWN_CODES` e nas traduções (do #79), por isso o 503 novo já tem texto. **Nota de processo:** `apps/web/app/api/schema.d.ts` **não** está alterado neste diff, por isso, até se correr `npm run gen:api`, o `KNOWN_CODES` não compila contra o tipo antigo e o `check:api` falha (o pedido já prevê gerá-lo no fim; confirmar que o schema regenerado entra no mesmo commit).
- **O `usePlacesSearch.ts` ainda não envia `within`:** nenhuma ação do web usa o campo. O impacto no web é só de tipos e de texto.
- **Sem oráculo útil:** `invalid_minutes`, `invalid_mode` e `invalid_coordinates` são todos sobre valores que o próprio cliente enviou. Os motivos de 503 (ocupado, desligado, lento, resposta estranha) são indistinguíveis para o cliente.

## 7. O desvio da decisão do ADR (teste planar com pré-filtro em `geography`)

**Veredicto: não vejo risco de segurança, e o risco de correção é real mas minúsculo (uma faixa de alguns metros na fronteira da área, abaixo do ruído do próprio contorno). O comentário da query está certo; o ADR tem uma frase errada.**

- **Pré-filtro `&&` em `geography`:** compara caixas. A caixa de um polígono em `geography` é uma caixa 3D que cobre os arcos geodésicos, por isso é, para todos os efeitos, um **superconjunto** do polígono planar: o pré-filtro não deixa de fora um lugar que o teste exato aceitaria (a não ser, em teoria, nos pontos extremos da caixa e a menos de 1 m; o PostGIS arredonda a caixa para fora). Por isso o pré-filtro **não** introduz falsos negativos que importem.
- **Teste exato planar (`ST_Covers(geometry, geometry)`):** o contorno do Valhalla está em lon/lat; o teste trata cada aresta como uma reta no plano lon/lat. A diferença para a geodésica de uma aresta de comprimento L à latitude φ é, no máximo, cerca de `L²·tan φ / (8R)`: 0,4 m para L = 5 km; 7 m para L = 20 km (φ = 41,6°). Só os lugares dentro dessa faixa de metros podem estar do "lado errado" em relação ao teste em `geography`. Como o contorno já é simplificado a **100 m** (`generalizeM`) e arredondado a 5 casas (≈ 1 m), esta diferença é muito menor do que o erro do próprio contorno. **Nenhum lugar "que devia estar dentro" fica fora (ou o contrário) de forma que se perceba.**
- **Evidência do ADR:** 0 diferenças em 6 áreas (carro e a pé, 15/30/60 min) com 8931 lugares reais, e a mesma lista que o teste em `geography`. Cito, não reproduzi.
- **O que o texto diz mal (I3):** o ADR escreve que "os contornos do Valhalla têm segmentos curtos (generalizados a 100 m)". `generalize` é uma **tolerância de simplificação** (Douglas-Peucker), que faz as arestas **mais longas**, não mais curtas (é o que o próprio `valhalla.go:25` diz: "simplifies the outlines to this many metres"). A conclusão do ADR ("não é uma garantia para polígonos de segmentos longos") está certa, a justificação não. Corrigir a frase e pôr o número da faixa (0,4 m a 7 m).
- **Polígonos inválidos:** o Valhalla pode devolver contornos com auto-toques ou buracos a tocar o exterior. O `ST_Covers(polígono, ponto)` do PostGIS não usa GEOS para ponto em polígono (usa um caminho rápido com árvore de segmentos) e é robusto a isto; **não o testei** e **não há teste de integração com um polígono inválido**. Se falhasse, daria 500 com `kind` SQLSTATE no log (diagnosticável), sem fuga de dados. Ver I4.
- **Borda:** `ST_Covers` inclui a fronteira (um lugar exatamente na aresta está dentro), e há teste (`a place on the edge is inside`).

## 8. Enumeração: dá para inferir algo que o `/reachable` não desse?

**Não.** Análise:

- **Forma da área:** a pesquisa com `within` devolve só os lugares dentro do polígono de 15, 30 ou 60 min. O `/reachable` já devolve **o próprio polígono** (arredondado a 5 casas), com mais informação do que a pertença de até 50 lugares. Reconstruir a fronteira por pertença de lugares não dá mais resolução do que ler o polígono.
- **Localização do utilizador:** a resposta não repete o ponto nem o ponto "colado" à estrada (o `correlated_lat/lon` fica local a `NearestRoad`). `distance_m` mede-se do ponto **arredondado** (11 m), que o cliente já conhece (é o que ele enviou). Não há leak do ponto exato.
- **Rede de estradas:** os contornos são generalizados a 100 m e só existem 3 tempos; o `radius_m` e o `limit` não aumentam a resolução (só filtram lugares). O erro `no_road_nearby` é igual ao do `/reachable`.
- **Dados de lugares:** `id`, `name`, `category`, `lat`, `lon` já saem hoje de `POST /places/search` com raio até 100 km e `limit` 50. Nada de novo.
- **Sem `within` o ponto não é arredondado** (comportamento anterior, documentado em README, ADR e `openapi.yaml`); não é uma fuga porque o ponto não é repetido.

## Estado dos achados

| Id | Tema | Gravidade | Estado |
|---|---|---|---|
| B1 | `limit` acima de 50 só é recusado depois de pedir a área ao Valhalla | Baixa | Novo |
| B2 | Custo da query proporcional à caixa do polígono; timeout dá 500, repetir volta a pagar o Valhalla; a query não tem barreira | Baixa | Novo |
| B3 | Os testes de privacidade do `within` não cobrem o ERROR exato, o "ocupado" nem um `PgError` real | Baixa | Novo |
| I1 | Barreira partilhada: o conjunto que cai junto aumenta; o limitador do #30 continua bloqueante antes de expor | Info | Já conhecido (#79 I5) |
| I2 | O orçamento de tempo do `within` (10 s + 2 s) tem 3 s de folga para o `WriteTimeout` de 15 s e nada o garante | Info | Novo |
| I3 | Frase do ADR sobre "segmentos curtos" está errada | Info | Novo |
| I4 | Um erro do PostGIS por causa da área dá 500 sem distinção; sem teste com polígono inválido ou degenerado | Info | Novo |
| I5 | A 60 min de carro a área apanha 8928 dos 8931 lugares: o `within` já não filtra e a query é, na prática, uma varrimento | Info | Novo |

### B1: `limit` acima de 50 só é recusado depois do Valhalla. Baixa

- **Prova:** `places.go:86-93` (só rejeita `limit < 1`), `places.go:162` (`re.areas`), `db/places.go:90` (`validateNear` é onde se rejeita `> 50`). `TestSearchWithinRejects` só tem `limit 0`; o `fakeSearcher` nunca valida o `limit`, por isso o teste não apanharia a diferença.
- **Cenário:** `POST /places/search` com `{"lat":41.5503,"lon":-8.427,"limit":51,"within":{"mode":"car","minutes":60}}`. A API ocupa um dos 4 lugares, faz `/locate` + `/isochrone` (cerca de 0,7 s por carro), faz o `Marshal`, e só então a base de dados devolve `ErrInvalidLimit` e a resposta é 422 `invalid_limit`. Um cliente com um bug (ou um atacante) gasta o custo de uma área completa por um pedido que se podia recusar em microssegundos. **Não amplifica** em relação a um pedido válido (um atacante poderia enviar pedidos válidos com o mesmo custo), mas viola a regra "nada caro antes de validar" que o resto do código cumpre, e o limite de 50 é contrato (`maximum: 50`).
- **Correção:** exportar a validação do `limit` como já se fez com o raio (`db.ValidateLimit`, que `validateNear` também usa) e chamá-la em `searchWithin` **antes** de `re.areas`, ao lado de `ValidateRadius`. Mapear para `invalid_limit`. Em alternativa mais simples: validar o `limit` no handler para os dois caminhos (`places.go:86-93`).
- **Como testar:** acrescentar a `TestSearchWithinRejects` os casos `limit 51` e `limit 2147483647` (422 `invalid_limit`, 0 chamadas ao motor); o `fakeSearcher` deixa de ser o que decide, porque a recusa passa a ser do handler. Hoje o `f.locateN` seria 1 (falha); depois da correção, 0.

### B2: O custo da query cresce com os dados e a query não está limitada por barreira. Baixa

- **Prova:** `query.sql:31-45` (pré-filtro por caixa, `ORDER BY distance_m` sem índice de ordenação), `places.go:24` (`searchTimeout` 2 s), `config.go:14` (`statement_timeout` 5 s), `reachable.go:18-22` (a barreira só cobre o Valhalla).
- **Cenário:** quando o #75 trouxer uma importação muito maior (ou várias regiões), a área de 60 min de carro continua a ter a caixa sobre a maior parte do Norte, e o custo passa de 41 ms para segundos. A query estoira o `searchTimeout`, a API devolve 500 `internal` (o `kind` no log é `timeout` ou `57014`), e o cliente (ou o atacante) repete: cada repetição paga o Valhalla (0,7 s e um lugar) e a base de dados (até 2 s e uma ligação do pool). Como a query não está sob a barreira, o número de ligações ocupadas é o do ritmo de pedidos × 2 s, limitado só pela taxa a que o Valhalla deixa passar (~6 por segundo).
- **Porque é Baixa:** hoje é 41 ms; o timeout existe; só importa quando os dados crescerem, e o #30 vai limitar a taxa. É o que o pedido mandava pensar ("pensa em milhões").
- **Correção (quando for relevante):** (a) repetir o `EXPLAIN ANALYZE` com os dados novos nas 6 áreas, antes de importar; (b) se passar de 200 ms, simplificar o polígono antes de o enviar (`ST_Simplify` do lado da base de dados ou reduzir a precisão no `Marshal`), ou limitar a caixa; (c) considerar devolver 503 com `Retry-After` quando a query estoira o `searchTimeout` **com `within`** (e não 500), para o cliente perceber que é carga; (d) a cache pequena com `singleflight` (já recomendada no ADR) também ajuda aqui, porque uma entrada serve os três tempos; (e) se o ritmo do `within` crescer, pôr a query sob um segundo semáforo (por exemplo 4 queries pesadas em simultâneo).
- **Como testar:** um teste de integração com o seed grande (por exemplo 200 000 lugares sintéticos numa só caixa) e um polígono de 2300 pontos, com `SET LOCAL statement_timeout`, para medir onde se estoira o 1 s e o 2 s. Hoje não há medição acima de 8931 lugares.

### B3: Os testes de privacidade do `within` não cobrem três caminhos. Baixa

- **Prova:** `places_within_test.go:258-269` (`TestSearchWithinDatabaseError`: não confere o número de campos da linha, como `reachable_test.go` faz para o WARN), `:273-306` (o "ocupado" só confere o estado), `places_test.go` (o `fakeSearcher.err` é um `fmt.Errorf`, não um `*pgconn.PgError`).
- **Cenário:** uma refatoração futura acrescenta `slog.String("detail", ...)` ao `failSearch`, ou passa a registar `pgErr.Detail`, e as coordenadas do polígono vão para o log sem nenhum teste vermelho (o texto de um erro de geometria do PostGIS leva coordenadas).
- **Correção:** (1) em `TestSearchWithinDatabaseError`, exigir **exatamente** os campos esperados (nível, mensagem, `route`, `kind`), como no `/reachable`; (2) acrescentar um caso com `&pgconn.PgError{Code: "XX000", Message: "... 41.60917 -8.31777", Detail: ringOf(30)}` e esperar `kind = XX000`, sem `41.609`; (3) passar o "ocupado" por `checkWithin` (só o log e o `Retry-After`).
- **Como testar:** acrescentar a fuga de propósito no `failSearch` (por exemplo `slog.String("detail", pgErr.Detail)`) e ver o teste a falhar.

### I1: Barreira partilhada e o limitador do #30. Info (já conhecido)

- Ver a secção 4. Nada de novo em capacidade de ataque. O que muda: a pesquisa com `within` e o `/reachable` caem juntos. Mantém-se o aviso do #79: **o limitador por cliente é bloqueante antes de expor a API**. Acrescentar ao checklist do #30: contar `within` como pedido caro.

### I2: Orçamento de tempo do `within` sem guarda. Info

- **Prova:** `reachable.go:24-27` (10 s, com o comentário "WriteTimeout de 15 s, que deixa 5 s para escrever a resposta"), `places.go:24` (2 s para a query), `main.go:98` (15 s). O pior caso do `within` é 10 s + 2 s = 12 s, e sobram 3 s e não 5 s. O comentário do `searchTimeout` ("bounds one search, query included") deixou de descrever o `within`.
- **Impacto:** nenhum hoje (12 < 15). Se alguém subir o `reachableTimeout` para mais de 13 s, a resposta perde-se em silêncio (o servidor corta a escrita).
- **Correção:** um teste `reachableTimeout + searchTimeout < WriteTimeout`, e atualizar os dois comentários.

### I3: A frase do ADR sobre segmentos curtos. Info

- Ver a secção 7. Trocar "têm segmentos curtos (generalizados a 100 m)" por "são simplificados a 100 m (as arestas podem ser longas); a diferença entre o teste planar e o geodésico é no máximo cerca de 0,4 m numa aresta de 5 km e 7 m numa de 20 km, abaixo do erro do próprio contorno".

### I4: Erros do PostGIS por causa da área, e polígonos inválidos. Info

- **Prova:** `db/places.go:61-63` (`ErrInvalidArea` só trata a string vazia), `places_integration_test.go` (`a malformed area is an error` cobre só `"coordinates":"x"`), `valhalla.go:262` (só confere o fecho do anel).
- **Cenário:** o arredondamento a 5 casas pode fundir pontos e deixar um anel degenerado (por exemplo um buraco pequeno), ou o Valhalla pode devolver um anel que se toca. O `ST_GeomFromGeoJSON` ou o `ST_Covers` pode recusar → 500 `internal` com o SQLSTATE no log; o utilizador vê "algo correu mal" para um ponto que "devia" funcionar, e não para o `/reachable` desse mesmo ponto (que só devolve o polígono). Não é fuga nem ataque (o cliente não controla o polígono), é diagnóstico.
- **Correção (opcional):** um teste de integração com um polígono com auto-toque e outro com um buraco degenerado, para saber o que o PostGIS faz; e, se falhar, validar/limpar na API (descartar anéis degenerados) ou mapear para `routing_unavailable`.

### I5: A 60 min de carro o `within` quase não filtra. Info

- **Prova:** ADR (8928 de 8931 lugares a 60 min de carro; 54,2% da área fora da zona importada). Não é um achado de segurança, mas influencia os de custo: a query de 60 min de carro é praticamente um varrimento completo + o `ST_Covers` por lugar, e o pior caso de B2 é aqui. O ADR já avisa o web de que "mapa vazio" pode ser falta de dados.

## Fecho do pedido (pontos 1 a 8)

| # | Pergunta | Resposta |
|---|---|---|
| 1 | O cliente só chega à query com lat/lon arredondados, mode/minutes validados e radius_m validado? Sem concatenação? | Sim. `$1..$5` fixos, o polígono só do Valhalla, validado e re-serializado de `float64`; um só chamador de `PlacesInArea`. `limit` é validado, mas tarde (B1) |
| 2 | Query, CTE, `OR`, custo | Certos. O custo é O(candidatos na caixa) e o limite real é o `searchTimeout` (B2) |
| 3 | Ordem das validações | Certa, com a exceção do limite máximo (B1) |
| 4 | Barreira partilhada | Sem capacidade nova; aceitável com a API em `127.0.0.1`; o #30 continua bloqueante (I1). A pesquisa sem `within` é independente (testada) |
| 5 | Privacidade | O código está certo; os testes cobrem o essencial e deixam 3 buracos (B3) |
| 6 | `invalid_minutes` e o 503 novo | Texto fixo, contrato e traduções feitos; falta regenerar o `schema.d.ts` |
| 7 | Desvio planar com `&&` em `geography` | Sem risco de segurança; erro de correção de 0,4 a 7 m na fronteira, abaixo do ruído; o ADR tem uma frase errada (I3) |
| 8 | Enumeração | Nada que o `/reachable` não dê já |

## O que não verifiquei

- **Não corri nada:** nem os testes Go (unitários e de integração), nem `go vet`, nem `govulncheck` e `gitleaks` (não instalados; o Docker está fora do meu scope), nem `trivy`, `osv-scanner` ou `npm audit`. **Os resultados de testes que cito são por leitura.** A sessão principal deve correr os comandos do `CLAUDE.md` e confirmar. `go.mod` e `go.sum` não mudam, mas não corri um scanner de dependências.
- **Números do ADR:** os 41 ms, os 250×, as 0 diferenças nas 6 áreas, os 8928 lugares e o 54,2% fora da zona **não os reproduzi**. Cito-os.
- **`EXPLAIN` e planos:** não vi o plano real nem o genérico. A afirmação de que num plano genérico o `ST_DWithin` perde o índice por causa do `OR` é de raciocínio sobre o planner, não medida.
- **PostGIS:** não testei o comportamento com polígonos inválidos nem degenerados, nem a caixa geodésica nos extremos (a minha estimativa da faixa de 0,4 a 7 m é uma fórmula, não uma medição).
- **Pool de ligações:** não li o tamanho do pool do `pgx` em produção nem o `max_connections` da base de dados; a análise de ligações ocupadas (B2) é aproximada.
- **Configuração do Postgres:** vi que o Compose não define `log_*` no serviço `db`, mas não li a configuração por omissão da imagem nem corri `SHOW log_statement`.
- **Valhalla:** não corri o serviço; o comportamento do polígono (arestas longas, auto-toques) é pelo que se sabe de Douglas-Peucker, não observado.
- **Web:** só vi as 4 linhas do diff. Não corri o `typecheck` nem o `check:api` (o `schema.d.ts` não está no diff). Não abri a UI.
- **Fora do âmbito:** o #30 (limitador por cliente, exposição pública), a atribuição de dados junto das áreas (continua no checklist do web) e o rate limit.

## Estado depois da revisão (sessão principal)

- **B1 corrigido:** `db.ValidateLimit` e chamada em `searchWithin` antes de qualquer pedido ao Valhalla. Testes: `limit 51` e `limit 2147483647` em `TestSearchWithinRejects`, com 0 chamadas ao motor e à base de dados. À mão, na stack real: `limit: 51` responde 422 de imediato (antes gastava cerca de 0,7 s e um lugar).
- **B3 corrigido:** o ERROR exige exatamente `level`, `msg`, `route` e `kind`; há um caso com um `*pgconn.PgError` real cujo `Message`, `Detail` e `Where` têm o ponto e o polígono (`kind` 08006); e o 503 de "ocupado" passa por `checkWithinError`/`checkWithin`.
- **I2 corrigido:** `serverWriteTimeout` é uma constante nomeada e `TestTimeoutBudget` exige `reachableTimeout + searchTimeout < serverWriteTimeout` (12 s contra 15 s); o comentário do `searchTimeout` foi atualizado.
- **I3 corrigido:** a frase do ADR passou a dizer que `generalize` simplifica (arestas mais longas) e que a diferença planar vs geodésica é estimada por fórmula.
- **Em aberto, para o #75:** B2 (o custo da query cresce com os dados e um timeout dá 500 e não 503; repetir o `EXPLAIN ANALYZE` com a importação nova) e I4 (testes com polígonos degenerados). **Para o #30:** o limitador por cliente tem de contar o `within` como pedido caro.
