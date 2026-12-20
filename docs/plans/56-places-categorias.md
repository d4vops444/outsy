# Plano: issue #56 (6.1), migração e sqlc de proveniência

> Autor: architect · 20 dez 2026 · Estado: **aprovado pelo David (D1 a D10) e implementado** (por commitar em `feat/56-places-schema`), com uma ronda de correções depois da revisão de segurança `docs/security/reviews/0056-places-provenance.md`. Fica **uma pergunta em aberto** (secção 10).
> Branch: `feat/56-places-schema` (o #55 já está na `main`, em `d95be79`)

> **A fonte da verdade é o código.** Este plano resume as decisões e o porquê. O SQL final está em:
> - `db/migrations/00003_places_provenance.sql`
> - `backend/internal/db/query.sql` (`UpsertPlace`)
> - `db/seeds/dev_places.sql`
>
> Se alguma coisa aqui divergir desses ficheiros, prevalecem os ficheiros.

> **Texto da issue** (recebido da sessão principal; o scope do architect bloqueia o `gh`):
>
> > **feat(places): 6.1 migracao e sqlc de proveniencia.** Tabela atual: id, name, geom geometry(Point,4326), indice GiST sobre geom::geography. Colunas novas TODAS nullable (o seed [dev] so insere name e geom): source_key, source_record_id, sources jsonb (dataset, id, licenca SPDX), category_slug (CHECK nas 6 categorias), address_text, website_url, external_updated_at, ingested_at. CHECK: quem tem source_key tem source_record_id e sources. Unico (source_key, source_record_id) (NULLs nao colidem). Atribuir categorias ao seed [dev] para variar os marcadores do mapa. Ordem lon, lat ao gravar geom.

> **Dados locais:** nem o architect nem o backend-dev abrem `data/` ou ficheiros `*.local*`. Os números vêm do `infra/places/REPORT.md` público.

---

## Decisões aprovadas (D1 a D10)

| # | Decisão | Desvio à issue? |
|---|---|---|
| D1 | O contrato não muda; `category` na API e no web fica para a #60 | não |
| D2 | As colunas da issue, todas nulas e sem default; as linhas existentes ficam válidas; o Down tira tudo o que a `00003` acrescenta | não |
| D3 | `CHECK` da issue (`category_slug` nas 6; `places_source_complete`) e único `(source_key, source_record_id)` com os NULL a não colidir. "Tem `sources`" quer dizer array não vazio; `source_key` e `source_record_id` não podem ser `''` | interpretação |
| D4 | `CHECK` na forma do `sources` (apertado depois da revisão, secção 2.1) | **sim** |
| D5 | Coluna `source_label` nula, com o `CHECK` contra o alojamento de particulares (ADR 0008) | **sim** |
| D6 | `address_text` e `website_url` **não** entram | **sim** |
| D7 | Query `UpsertPlace` já nesta issue, sem wrapper Go, com a guarda de antiguidade e a data guardada nunca apagada (secção 2.4) | leve |
| D8 | Nenhum índice além do único | não |
| D9 | Seed com `category_slug` sintética; 2607 linhas; a ordem passa a ser `migrate up` → seed; a guarda também recusa linhas com `source_key` | não |
| D10 | Um PR, só com o backend-dev (mais a sessão principal no `CLAUDE.md`), code-reviewer e security-reviewer; sem `TODO(human)` | não |

ADR 0008 (alojamento de particulares fora do catálogo): **Aceite**.

---

## Objetivo

1. **Migração `00003`** com as colunas da issue (todas nulas), os `CHECK` e o único. As linhas existentes ficam válidas.
2. **sqlc:** `UpsertPlace`, com `geom` gravado como `ST_Point(lon, lat)`, mais o código regenerado e o `sqlc diff` limpo.
3. **Seed `[dev]` com categorias sintéticas**, para variar os marcadores do mapa.
4. **Rede de segurança na base de dados** contra o alojamento de particulares (ADR 0008).

**Fica de fora:**
- a importação (#58);
- `category` na API e no web (#60);
- `address_text` e `website_url` (D6);
- confiança e estado aberto/fechado (perguntas 10 e 13);
- índices novos.

**Contrato:** não muda.

---

## 1. Ponto de partida

- `places` (`00002`): `id`, `name`, `geom geometry(Point, 4326)` e o índice `places_geog_gist` sobre `(geom::geography)`.
- Os testes antigos inseriam só `(name, geom)`. Como as colunas novas são nulas, continuam válidos.
- O `cmd/migrate/main_integration_test.go` assumia 2 migrações e passou a esperar 3.
- O web tem as categorias `food`, `nature`, `lodging` e `other`, que não são as 6 da base de dados (secção 2.7).

---

## 2. Decisões e o que foi implementado

### 2.1 Migração `00003_places_provenance.sql` (D2 a D5)

| Coluna | Tipo | Regra |
|---|---|---|
| `source_key` | `text`, nula | `<> ''` |
| `source_record_id` | `text`, nula | `<> ''` |
| `sources` | `jsonb`, nula | forma da atribuição (abaixo) |
| `category_slug` | `text`, nula | `IN ('eat','cafe','nature','culture','stay','do')` |
| `external_updated_at` | `timestamptz`, nula | |
| `ingested_at` | `timestamptz`, nula | preenchida pelo `UpsertPlace` (`now()`) |
| `source_label` (D5) | `text`, nula | `~ '^[a-z0-9_]+$'`, mais o `places_no_private_lodging` |

Restrições de tabela:
- **`places_no_private_lodging`:** `source_label NOT IN ('guest_house', 'holiday_rental_home', 'private_lodging')`.
- **`places_source_complete`:** `source_key IS NULL OR (source_record_id IS NOT NULL AND sources IS NOT NULL AND sources <> '[]' AND source_label IS NOT NULL)`.
- **`places_source_unique`:** `UNIQUE (source_key, source_record_id)`, normal e não parcial, para o `ON CONFLICT` o encontrar. Os NULL não colidem.

**`places_sources_check` (D4), na versão final:**
- **o que aceita:**
  - um array de **1 a 8** elementos;
  - cada elemento é **exatamente** `{dataset, id, license}`: as três chaves presentes e nenhuma outra;
  - cada valor é texto de **1 a 128 caracteres** de `[A-Za-z0-9._:/+-]`. Sem espaço, chaveta, aspas nem vírgula, por isso um registo serializado não cabe;
- **como está escrito:**
  - a verificação do tipo de cada elemento usa **`strict`**, porque o modo `lax` desembrulhava um array dentro do array e testava os objetos lá dentro;
  - o `CASE` (em vez de `AND`) garante que o `jsonb_array_length` nunca vê um valor que não seja array;
  - o SQL `NULL` passa este `CHECK`, e é o `places_source_complete` que o exige quando há `source_key`.

Excerto (o SQL completo está em `db/migrations/00003_places_provenance.sql`):

```sql
CASE WHEN jsonb_typeof(sources) = 'array' THEN
    jsonb_array_length(sources) BETWEEN 1 AND 8
    AND NOT jsonb_path_exists(sources, 'strict $[*] ? (@.type() != "object")')
    AND NOT jsonb_path_exists(sources, '$[*] ? (!exists(@.dataset) || !exists(@.id) || !exists(@.license))')
    AND NOT jsonb_path_exists(sources, '$[*] ? (@.type() == "object").keyvalue() ? (... || !(@.value like_regex "^[A-Za-z0-9._:/+-]{1,128}$"))')
ELSE sources IS NULL
END
```

**O que mudou em relação à primeira versão do plano:**
- `id` em vez de `record_id`, de acordo com a issue;
- as três chaves passaram a ser **obrigatórias**;
- tamanho do array (1 a 8), tamanho e charset dos valores (M1 da revisão);
- `strict` no tipo dos elementos;
- `CASE` em vez de `AND`.

**Down:** tira explicitamente `places_source_unique`, `places_source_complete` e `places_no_private_lodging`, e depois as 7 colunas. `name` e `geom` ficam, e um `up` a seguir funciona sem apagar nada. É destrutivo para o que a importação escrever, por isso só se faz à mão (I3 da `0004`).

**Linhas existentes:** colunas nulas sem default só mudam metadados. Os `CHECK` obrigam a um varrimento e o único constrói um índice, mas com 2607 linhas é instantâneo (B6 da revisão).

### 2.2 Alojamento de particulares na base de dados (D5, ADR 0008)

- As colunas da issue não tinham a etiqueta da fonte, por isso acrescentou-se a `source_label` nula (opção A).
- É obrigatória quando há `source_key` (`places_source_complete`), por isso uma importação não contorna a regra deixando-a vazia.

**Nota do D5:** a base de dados só vê a **etiqueta principal**, não o caminho inteiro. Fica por apanhar uma etiqueta principal que seja "filha" de uma das três, e uma variante que não esteja na lista (B1 da revisão). Por isso **a importação tem de filtrar o caminho inteiro da taxonomia** (#58). Se a etiqueta principal não chegar, o passo seguinte é a opção B (`text[]` com o caminho inteiro), numa migração nova.

**Opt-in:** só com uma migração nova (`NOT VALID` + `VALIDATE` sobre a tabela cheia), mais uma opção desligada por defeito na importação, mais a atualização do ADR 0008.

**O que a recusa não apaga:** quando o `CHECK` recusa uma linha, o Postgres escreve a linha inteira no `DETAIL` do log e no `PgError.Detail` (M2). Por isso há requisitos de log na #58 e o `log_error_verbosity = terse` antes de produção (secção 11).

### 2.3 `address_text` e `website_url` continuam de fora (D6)

- **Porquê:** no alojamento de particulares, a morada e o site são da própria pessoa, e o #55 guardou-os só como "tem / não tem".
- **Para as issues seguintes:**
  - a importação não os lê nem os guarda;
  - um ecrã de detalhe com "ver o site" precisa de uma decisão do David (pergunta 15) e de uma migração nova (duas colunas nulas, instantânea; `website_url` com `CHECK (website_url ~ '^https://')`).

### 2.4 `UpsertPlace` (D7)

- **Escrita:** `ST_Point(@lon, @lat, 4326)` e `ON CONFLICT (source_key, source_record_id) DO UPDATE`, que reescreve `name`, `geom`, `category_slug`, `source_label`, `sources` e `ingested_at`. O `external_updated_at` passa a ser `COALESCE(EXCLUDED.external_updated_at, places.external_updated_at)`. A query devolve `RETURNING id`.
- **Tipos dos parâmetros:** os casts dão parâmetros Go não nulos. Só o `external_updated_at` é opcional (`sqlc.narg`).
- **Guarda de antiguidade (M3, acrescentada depois da revisão):** o `DO UPDATE` só corre se `places.external_updated_at IS NULL OR EXCLUDED.external_updated_at IS NULL OR EXCLUDED.external_updated_at >= places.external_updated_at`.
  - Uma extração **mais antiga nunca substitui** dados mais novos.
  - Quando a guarda bloqueia, o `RETURNING` não devolve linha e o `:one` dá **`pgx.ErrNoRows`**, que quer dizer "**ignorado, a linha guardada é mais nova**". A linha fica intacta. A importação trata-o assim e conta-o, não como erro.
- **Uma extração nova sem data (decisão explícita do David):** atualiza os outros campos, mas **mantém a data guardada** (o `COALESCE`). Uma data guardada nunca é apagada, por isso a guarda continua a ter com que comparar na extração seguinte.
- **Sem wrapper Go:** a validação de entrada (coordenadas, charset e tamanho das chaves) é da #58.
- **A `PlacesWithinRadius` não mudou.**

### 2.5 Seed (D9)

- **Só valores sintéticos.**
  - Os 6 sítios com nome têm uma categoria escrita à mão: `eat`, `cafe`, `nature`, `culture`, `stay`, `do`, por esta ordem.
  - A grelha usa `(ARRAY[...])[k % 6 + 1]`. Como 51 % 6 = 3, as colunas vizinhas ficam desfasadas.
  - As outras colunas novas ficam NULL.
- **2607 linhas:** `eat` 435, `cafe` 435, `nature` 435, `culture` 434, `stay` 434, `do` 434.
- **Guarda:** recusa se houver uma linha cujo nome não comece por `[dev] ` **ou que tenha `source_key`** (uma linha com fonte nunca é `[dev]`; B5 da revisão). Continuam a transação, o `LOCK TABLE`, a idempotência e o ficheiro só ASCII.
- **Ordem:** `migrate up` e depois o seed. Não é preciso apagar antes de migrar. Num esquema antigo, o seed falha com "column category_slug does not exist" e não muda nada.

### 2.6 Confiança, estado e Natureza

Fora desta issue. As propostas do #55, provisórias, são 0,7 em geral e 0,5 para Natureza. Se o limiar se aplicar na query, uma migração futura acrescenta `confidence` (perguntas 10, 11 e 13).

### 2.7 Contrato (D1) e nota para a #60

O `Place` não ganhou `category`. A #60 tem de tratar do desencontro de categorias: o web tem `food`, `nature`, `lodging` e `other`; a base de dados tem `eat`, `cafe`, `nature`, `culture`, `stay` e `do`. Ao contrário do que diz o `apps/web/README.md`, não muda só o `categoryOf`.

- **backend-dev:**
  - o nome do campo no contrato (por exemplo `category`, a partir de `category_slug`), o `enum` com as 6, e se é obrigatório ou nulo (as linhas sem categoria são possíveis, porque a coluna é nula);
  - a query `PlacesWithinRadius` e o `placeResponse`.
- **web-dev:**
  - `gen:api`;
  - `CATEGORIES` e `CATEGORY_LOOK` (cores e glifos com contraste de 3:1, skill `frontend-design`);
  - `categoryOf`, `i18n` (en e pt-PT);
  - o teste-lembrete, que passa a comparar o `enum` com `CATEGORIES`;
  - os testes de estilo, os e2e e o README.
- **Mapeamento:** juntar ou separar `eat` e `cafe`, e o que fazer com o `other` (pergunta 14).

### 2.8 Índices (D8)

Só o btree do `places_source_unique`.

---

## 3. Ficheiros e donos (como ficou)

| Ficheiro | Dono |
|---|---|
| `docs/plans/56-places-categorias.md`, `docs/adr/0008-alojamento-de-particulares-fora-do-catalogo.md` | architect |
| `db/migrations/00003_places_provenance.sql` | backend-dev |
| `backend/internal/db/query.sql` e os gerados (`models.go`, `query.sql.go`) | backend-dev |
| `backend/internal/db/places_integration_test.go`, `backend/internal/dbtest/dbtest_test.go`, `backend/cmd/migrate/main_integration_test.go`, `backend/internal/seedtest/seed_integration_test.go` | backend-dev |
| `db/seeds/dev_places.sql`, `backend/README.md` | backend-dev |
| `CLAUDE.md` (linha do seed) | sessão principal |
| `docs/security/reviews/0056-places-provenance.md` | security-reviewer |

- **Não mudou:** `api/openapi.yaml`, `apps/web/`, `backend/cmd/api/`, `places.go`, `dbtest.go`, `infra/places/`, `docs/produto.md`.
- **Instrução que se mantém para quem tocar nisto:** não abrir `*.local*` nem `data/`.

---

## 4. Passos

1. Aprovação de D1 a D10 e do ADR 0008: **feito**.
2. backend-dev (testes, migração, sqlc, seed, README) e as correções (M1, M3, B5, e a data guardada mantida no `UpsertPlace`): **feito**.
3. Sessão principal: `CLAUDE.md`.
4. code-reviewer e security-reviewer: **feito**. A revisão `0056` fica com M2, B1, B2, B3 e B6 para a #58 e para antes de produção.
5. David: a pergunta A da secção 10, o "como testar", o push e o PR (`Closes #56`).

---

## 5. Testes (como ficaram)

**Unitários:** nenhum novo (não há lógica Go escrita à mão).

**Integração:**

| Teste | O que prova |
|---|---|
| `TestPlacesTableConstraints` (casos antigos) | Nome vazio, SRID 3857 e linestring continuam recusados |
| Tabela de restrições da proveniência (`places_integration_test.go`) | SQLSTATE e **nome da restrição** de cada caso (detalhe abaixo) |
| Único | Duas linhas sem fonte: aceites. `(NULL, 'r1')` duas vezes: aceites. `('src_a', 'r1')` duas vezes: 23505 em `places_source_unique`. O mesmo registo em duas fontes, ou dois registos na mesma fonte: aceites |
| `UpsertPlace` | Insere e, com a mesma chave, atualiza a mesma linha (mesmo `id`). Outro registo ou outra fonte dá outra linha. `external_updated_at` guardado. Ordem lon/lat certa (encontrado pelo `PlacesNear`; trocado, não aparece). As 3 etiquetas de particulares dão 23514 e nada fica guardado |
| Guarda de antiguidade | Mais antiga: bloqueia, `pgx.ErrNoRows`, linha intacta. Igual ou mais nova: atualiza. Guardada NULL e nova com data: atualiza. **Guardada com data e nova NULL: atualiza os outros campos e mantém a data guardada.** As duas NULL: atualiza |
| `TestMigrationsRoundTrip`, `TestProvenanceColumnsAndConstraints` (`dbtest_test.go`) | Ida e volta; as colunas são nulas; os `CHECK` e o único existem |
| `TestMigration00003KeepsExistingRows` | Uma linha `(name, geom)` sobrevive ao `up` (colunas novas a NULL) e ao `down` |
| `cmd/migrate` | 3 migrações: `up`, `status`, `down` e "nothing to roll back" |
| Seed (`seedtest`) | Contagens (2607 e por categoria), os 6 sítios com nome, o ciclo `k % 6`, as `[dev]` sem fonte, idempotência, guarda (`TestSeedRefusesARowWithASource` incluído), comando de apagar, `PlacesNear` sobre o seed, ASCII |

Detalhe da tabela de restrições da proveniência:
- `category_slug`: as 6 e NULL aceites; `other`, `EAT` e `''` recusados.
- Linha completa de uma fonte: aceite. Sem `source_record_id`, sem `sources`, com `[]` ou sem `source_label`: recusada em `places_source_complete`. `''` na chave ou no id: recusado.
- As 3 etiquetas de particulares, com e sem `source_key`: recusadas em `places_no_private_lodging`. `lodging` e `guest_houses`: aceites. Maiúsculas, `|` e vazio: recusados.
- `sources` aceites: 1 e 2 entradas, 8 entradas, ids "reais" (`node/123:v2`, `GPL-2.0+`), 128 caracteres.
- `sources` recusados em `places_sources_check`:
  - a forma errada: objeto vazio, chave em falta, chave a mais, valor null, número ou aninhado, array dentro de array, `[null]`, `{}`, `"x"`, JSON `null`, `[]`, 9 entradas;
  - o conteúdo errado: 129 caracteres em qualquer chave, valores vazios, um registo serializado no `id`, chaveta, aspas, vírgula, espaço, fim de linha.

**Web:** `git diff --stat main -- api apps/web` vazio.

---

## 6. Como testar à mão (PowerShell, na raiz do repo)

```powershell
# 0. Stack em cima
docker compose -f infra/docker-compose.yml up -d --build --wait

# 1. Testes rápidos
docker run --rm -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb sh -c '! gofmt -l . | grep . && go vet ./... && go test ./... -v'

# 2. Integração (só este comando monta o socket)
docker run --rm -v /var/run/docker.sock:/var/run/docker.sock -e TESTCONTAINERS_RYUK_DISABLED=true -v "${PWD}\backend:/src/backend:ro" -v "${PWD}\db\migrations:/src/db/migrations:ro" -v "${PWD}\db\seeds:/src/db/seeds:ro" -v "${PWD}\api:/src/api:ro" -v "${PWD}\infra\docker-compose.yml:/src/infra/docker-compose.yml:ro" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src/backend golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb sh -c 'go vet -tags integration ./... && go test -count=1 -timeout 5m -tags integration ./... -v'
docker ps -a --filter label=org.testcontainers=true      # vazio

# 3. sqlc em dia: sem output
docker run --rm -v "${PWD}\backend:/src/backend" -v "${PWD}\db\migrations:/src/db/migrations:ro" -w /src/backend sqlc/sqlc:1.31.1@sha256:70f53171d27b2424e9358869975455a6e955a5aa8e58a998a270a6e34e525537 diff

# 4. Migrar (funciona com o seed antigo carregado)
docker run --rm --network outsy_default --env-file infra/.env -v "${PWD}\backend:/src/backend" -v "${PWD}\db\migrations:/src/db/migrations:ro" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src/backend golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb go run ./cmd/migrate up
docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -c "\d places"

# 5. B4 da revisao: a BD local tem o CHECK final? Tem de mostrar exists(@.dataset), exists(@.id), exists(@.license), 1 AND 8 e o like_regex
docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -tAc "SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname='places_sources_check'"
#    Se for uma versao antiga do rascunho: migrate down, migrate up e o seed outra vez

# 6. Seed e contagens
Get-Content -Raw db/seeds/dev_places.sql | docker compose -f infra/docker-compose.yml exec -T db psql -U outsy -d outsy -v ON_ERROR_STOP=1
docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -tAc "SELECT count(*) FROM places WHERE name LIKE '[dev] %'"
#    2607
docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -c "SELECT category_slug, count(*) FROM places WHERE name LIKE '[dev] %' GROUP BY category_slug ORDER BY category_slug"
#    cafe 435, culture 434, do 434, eat 435, nature 435, stay 434

# 7. Regras na base de dados: os tres falham
docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -c "INSERT INTO places (name, geom, source_label) VALUES ('x', ST_Point(-8.4, 41.5, 4326), 'guest_house')"
#    places_no_private_lodging
docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -c "INSERT INTO places (name, geom, category_slug) VALUES ('x', ST_Point(-8.4, 41.5, 4326), 'other')"
#    places_category_slug_check
docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -c "INSERT INTO places (name, geom, source_key) VALUES ('x', ST_Point(-8.4, 41.5, 4326), 'src_a')"
#    places_source_complete

# 8. Seed idempotente: outra vez, as mesmas 2607
Get-Content -Raw db/seeds/dev_places.sql | docker compose -f infra/docker-compose.yml exec -T db psql -U outsy -d outsy -v ON_ERROR_STOP=1

# 9. API igual (sem category na resposta)
$U = "http://127.0.0.1:8080/places/search"
'{"lat":41.5503,"lon":-8.4270,"radius_m":5000}' | curl.exe -s -i -X POST -H "Content-Type: application/json" --data-binary '@-' $U

# 10. Down e volta, sem apagar nada
docker run --rm --network outsy_default --env-file infra/.env -v "${PWD}\backend:/src/backend" -v "${PWD}\db\migrations:/src/db/migrations:ro" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src/backend golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb go run ./cmd/migrate down
docker run --rm --network outsy_default --env-file infra/.env -v "${PWD}\backend:/src/backend" -v "${PWD}\db\migrations:/src/db/migrations:ro" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src/backend golang:1.27.5@sha256:69a66737734b5ce5a8fd0d5f4a6f2cfa052d4c5771d9617947b0603680551deb go run ./cmd/migrate up
Get-Content -Raw db/seeds/dev_places.sql | docker compose -f infra/docker-compose.yml exec -T db psql -U outsy -d outsy -v ON_ERROR_STOP=1

# 11. Contrato e web intocados: sem output
git diff --stat main -- api apps/web

# 12. Segredos
docker run --rm --network none -v "${PWD}:/repo:ro" ghcr.io/gitleaks/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f git /repo --redact --no-banner
```

O único, o `UpsertPlace`, a guarda de antiguidade e a forma do `sources` testam-se nos testes de integração. Pelo `psql` no PowerShell, o JSON obriga a escapar as aspas.

---

## 7. Segurança

**Input novo:** nenhum endpoint nem campo de pedido.

**Dados pessoais:**
- não se guardam morada, site nem telefone (D6);
- o `sources` só aceita 1 a 8 entradas `{dataset, id, license}` com valores curtos de um charset fechado. O registo bruto, estruturado ou serializado numa string, não cabe. Isto não impede um número só com dígitos num `id`: é uma barreira contra erros, e a regra real é a importação (struct de 3 campos);
- alojamento de particulares bloqueado em duas camadas (ADR 0008).

**Resíduos:** o `DETAIL` das linhas recusadas no log do Postgres (M2); as coordenadas não são validadas na base de dados (B2); `source_key` e `source_record_id` só recusam `''`, não espaços nem lixo (B3). Os três vão para a #58 e para antes de produção.

| Ameaça | Mitigação |
|---|---|
| Tampering | `CHECK` nas colunas novas; único + `ON CONFLICT` com a guarda de antiguidade; SQL só pelo sqlc; seed sintético com a guarda |
| Repudiation | `source_key`, `source_record_id`, `sources`, `external_updated_at` (nunca apagada por uma extração sem data) e `ingested_at` (que guarda a **última** ingestão, não a primeira) |
| Information disclosure | D4, D5, D6; fixtures inventados; requisitos de log para a #58 |
| Denial of service | `sources` limitado a 8 entradas de 128 caracteres |
| Elevation of privilege | Nada de novo; roles separados antes de produção |

---

## 8. Riscos que ficam

| Risco | Mitigação |
|---|---|
| A rede do D5 só vê a etiqueta principal | Filtro do caminho inteiro na #58; opção B se for preciso |
| A linha recusada aparece no log do Postgres | Requisitos de log da #58; `log_error_verbosity = terse` antes de produção |
| A BD local tem uma versão antiga do rascunho da `00003` (o goose só guarda a versão) | Passo 5 do "como testar" (B4) |
| Colunas de proveniência órfãs (pergunta A, secção 10) | Por decidir |
| A `00003` editada depois do merge | Proibido: mudanças numa `00004` |
| Uma linha que passa a ter etiqueta excluída fica na tabela (a escrita nova falha e a antiga continua) | A #58 apaga ou conta esses casos |
| O `sources` é substituído, não fundido | A #58 decide e documenta |

---

## 9. Alternativas descartadas

As da versão aprovada, que continuam válidas:
- colunas `NOT NULL` com a migração a falhar com linhas;
- `confidence` e `operating_status` já;
- `ENUM`;
- único parcial e `NULLS NOT DISTINCT`;
- `ingested_at DEFAULT now()`;
- as opções B a E para o alojamento de particulares;
- morada e site já;
- o registo bruto em jsonb;
- `category` no contrato já;
- categorias do seed a partir de dados reais;
- `random()` no seed.

Depois da revisão:
- **o `jsonpath` em modo `lax` para o tipo dos elementos:** desembrulhava arrays aninhados, por isso ficou `strict`;
- **`AND` em vez de `CASE`:** o Postgres não garante a ordem de avaliação, e o `jsonb_array_length` sobre um não-array dava erro em vez de violação do `CHECK`;
- **uma extração sem data a apagar a data guardada:** substituído pelo `COALESCE` (decisão do David), para a guarda de antiguidade nunca perder a referência.

---

## 10. Em aberto (o David ainda não decidiu)

**A. Colunas de proveniência órfãs.** Pelo texto da issue ("quem tem `source_key` tem..."), só se verifica num sentido. Uma linha com `source_record_id`, `sources` ou `source_label` e **sem** `source_key` é aceite (há um teste que o confirma para o `source_record_id`).
- **Correção possível:** dois `CHECK`, `places_record_needs_key CHECK (source_record_id IS NULL OR source_key IS NOT NULL)` e `places_sources_need_key CHECK (sources IS NULL OR source_key IS NOT NULL)`.
- O `source_label` fica de fora de propósito: os testes e a rede do ADR 0008 usam etiquetas sem fonte.
- Se se decidir que sim:
  - antes do merge, edita-se a `00003` (ainda não foi aplicada fora da BD local do David, que faz `down`, `up` e o seed outra vez);
  - depois do merge, numa `00004` com `NOT VALID` + `VALIDATE`.
- Em ambos os casos, os casos de teste correspondentes passam a esperar 23514.

**Fechado: âmbito do critério C7.** O David decidiu que o C7 (nenhum nome de fornecedor ou dataset em ficheiros versionados) vale **só para código e testes**. A documentação (planos, ADR) e a `infra/` podem nomear a fonte.

**Perguntas de produto** (texto proposto para o `docs/produto.md` §18; não editei o ficheiro):
> 10. **Limiar de confiança dos sítios: qual, e onde se aplica?** Proposta do #55: 0,7 em geral e 0,5 para Natureza (provisórios). Na importação não precisa de coluna; na query precisa de uma coluna `confidence`.
> 11. **A camada de Natureza entra na tabela de sítios?** Polígonos e linhas de outros temas, com licença ODbL (share-alike).
> 12. **Que alojamentos entram?** As três etiquetas do ADR 0008 já estão fora. B&B, cottage, cabin e lodge também podem ser de particulares.
> 13. **Sítios fechados:** importam-se marcados ou não se importam?
> 14. **Categorias no web:** as 6 com cor própria, ou agrupadas (`eat` + `cafe`)? E o `other`?
> 15. **Morada e site dos sítios:** guardamos? Só de negócios?

---

## 11. Requisitos para a issue #58 (importador)

Da revisão `0056` e deste plano:

1. **Logs:** se o `UpsertPlace` falhar, registar só `pgErr.Code`, `pgErr.ConstraintName` e contagens (por exemplo, por etiqueta). **Nunca a linha que falhou**: nem o erro inteiro, nem o `Detail`, nem o nome, nem as coordenadas. Ter um teste com um nome e coordenadas sentinela que não podem aparecer no log (M2).
2. **Antes de produção:** `log_error_verbosity = terse` no Postgres, para o `DETAIL` com a linha não ir para o log (M2, I5 da `0004`).
3. **Validar à entrada** (num wrapper do `UpsertPlace`, como o `PlacesNear`):
   - coordenadas: sem `NaN` nem infinitos, dentro de [-180, 180] e [-90, 90] (B2);
   - `source_key` e `source_record_id` com charset e tamanho fechados (por exemplo `^[A-Za-z0-9._:-]{1,128}$`), porque a base de dados só recusa `''` (B3).
   Os erros não podem levar os valores recebidos.
4. **Alojamento de particulares:** filtrar o **caminho inteiro** da taxonomia com as três etiquetas (como principal e a meio), antes de escrever. Contar os excluídos por etiqueta. Guardar em `source_label` a etiqueta da fonte, não uma derivada. Ter um teste que falha se a lista da importação divergir do `CHECK` (B1).
5. **`pgx.ErrNoRows` do `UpsertPlace` = "ignorado, a linha guardada é mais nova"**: conta-se, não é erro. Uma extração sem data atualiza os campos e mantém a data guardada.
6. **Registos antigos que passaram a ter uma etiqueta excluída:** apagar (e contar), porque a base de dados recusa o novo mas não retira o velho (M3).
7. **`sources`:** construído a partir de uma struct de 3 campos. Decidir se se substitui ou se funde, e documentar. Um `source_key` por dataset (M3).
8. **Migrações:** nunca editar uma migração já aplicada; qualquer mudança vai numa `00004`. Sobre a tabela cheia, usar `ADD CONSTRAINT ... NOT VALID` seguido de `VALIDATE CONSTRAINT`, e `SET lock_timeout` (B6).
9. **ADR da fonte dos sítios** (licença e atribuição; o `produto.md` §12 ainda fala de OSM).

**Nota para a #60 (contrato e categorias):** a secção 2.7. Há um mapeamento a decidir entre `category_slug` (6 valores, nula) e as categorias do web (`food`, `nature`, `lodging`, `other`), mais o nome e a nulidade do campo no contrato.

---

## 12. Critérios de aceitação

- [ ] **C1.** O comando rápido fica verde.
- [ ] **C2.** O comando de integração fica verde (restrições, único, `UpsertPlace` com a guarda de antiguidade e a data mantida, migração com linhas, ida e volta, `cmd/migrate` com 3 migrações, seed).
- [ ] **C3.** `sqlc diff` sem output.
- [ ] **C4.** O seed dá 2607 `[dev]` com as contagens por categoria; idempotente; a guarda recusa nomes que não sejam `[dev]` e linhas com `source_key`.
- [ ] **C5.** `\d places` mostra as colunas novas nulas, os `CHECK` e o único; a BD local tem o `places_sources_check` final (passo 5).
- [ ] **C6.** `git diff --stat main -- api apps/web` vazio.
- [ ] **C7.** Nenhum nome de fornecedor ou dataset no **código nem nos testes** (fixtures só com nomes inventados, como `src_a` e `dataset_a`). A documentação e a `infra/` podem nomear a fonte. Nada de `data/` nem `*.local*` no `git status`.
- [ ] **C8.** `backend/README.md` e `CLAUDE.md` atualizados; gitleaks limpo.
- [ ] **C9.** No PR, o job `go` verde.
