# Plano: issue #4, "0.4 Migrações + tabela places com geometria"

> Autor: architect · 7 dez 2026 · Estado: **aprovado pelo David** (7 dez 2026: D1 a D11, com os ajustes de "Aprovação e ajustes"); **correções das revisões de código e de segurança aprovadas** (7 dez 2026)
> Branch: `feat/0.4-places-migrations` (criado a partir da `main`, em `6580d13`)

> **Nota sobre as fontes:** o scope do architect não deixa correr o `gh`, por isso **não li o issue nem os comentários diretamente**. Usei a linha do issue no `GUIA-ARRANQUE.md` ("SRID 4326, índice GiST, primeira query por raio"), o resumo que me deram, a nota do #2 (plano 2, secção 8) e a nota N1 da revisão `0005`. Se o issue tiver mais alguma coisa, prevalece o issue.

## Aprovação e ajustes (prevalecem sobre o resto do plano)

Aprovado a 2026-12-07, com D1 a D11 como propostas e estes ajustes, já incorporados no texto:

1. **Nenhuma fonte de dados assumida.** O esquema fica mínimo. O #6 escolhe a fonte e acrescenta, numa migração, `source` e `source_id`, únicos em conjunto.
2. **Mapa 3D no #7 (terreno e relevo):** o esquema não muda. A justificação e o custo de acrescentar altitude mais tarde estão na secção 1.10.
3. **Perguntas de produto respondidas** (secção "Perguntas de produto decididas"): ponto por agora; raio máximo de 100 km; 50 resultados no máximo e 20 por defeito; raio na Fase 0; sem restrição geográfica no esquema.
4. **O raio máximo e os limites de resultados entram já no #4**, numa função `PlacesNear` que valida antes de chamar a query (secção 1.3).
5. **Falta uma issue para o endpoint de sítios**, necessária antes do #7 (secção 11). O #4 continua sem endpoint (D9).
6. **Contexto futuro, só registado:** RAG com pgvector no serviço de IA (#8), secção 11. No #4 não se prepara nada.

## Objetivo

1. **Migrações SQL versionadas** em `db/migrations/`, com uma ferramenta escolhida (ADR 0003).
2. **Tabela `places`** com geometria PostGIS (SRID 4326) e índice GiST. Sem dados pessoais.
3. **pgx (pool) + sqlc** no backend.
4. **`GET /readyz`**, que verifica a base de dados sem expor detalhes do erro.
5. **Primeira query por raio**, com testes de integração contra PostGIS real (testcontainers), com **a mesma imagem e o mesmo digest** do `infra/docker-compose.yml`.

**Fica de fora, de propósito:**
- **Endpoint HTTP de sítios.** A query por raio serve o gerador de planos (`produto.md` §8), que ainda não existe. O endpoint obriga a decidir onde vão as coordenadas (nunca no URL, se forem do utilizador) e merece uma issue própria, que ainda não existe (secção 11).
- Fonte de dados, `source`/`source_id`, categorias, horários, `created_at`/`updated_at`: chegam com a ingestão do #6, numa migração nova.
- Roles separados na base de dados (migrador vs. API só com DML): fica para antes de produção (secção 11).
- `sqlc diff` no CI, River e as migrações dele (#6), API no compose (0.3b), golangci-lint (0.5b).

**Contrato `api/openapi.yaml`:** acrescenta `GET /readyz` (secção 1.6). Nada mais.

**ADR:** **sim**, a ferramenta de migrações (o `produto.md` §10 deixou "goose ou golang-migrate" em aberto, e a escolha fixa o formato dos ficheiros, que o sqlc e o River também leem). O ADR final está em `docs/adr/0003-ferramenta-de-migracoes.md` (resumo na secção 10). O resto (geometry vs. geography, testcontainers) fica explicado aqui e reverte-se com uma migração ou um PR.

---

## 1. Decisões

### 1.1 Migrações: goose v3, usado como biblioteca num `cmd/migrate`

- **O quê:**
  - Ficheiros `db/migrations/NNNNN_nome.sql` (numeração sequencial de 5 dígitos, escrita à mão), cada um com uma secção `-- +goose Up` e outra `-- +goose Down`.
  - Um binário novo, `backend/cmd/migrate`, com três comandos: `up`, `down` (um passo) e `status`. Lê `DATABASE_URL` (obrigatória) e `MIGRATIONS_DIR` (default `../db/migrations`, relativo a `backend/`). Usa `goose.NewProvider(goose.DialectPostgres, db, os.DirFS(dir))` com o driver `database/sql` do pgx (`github.com/jackc/pgx/v5/stdlib`, `stdlib.OpenDB`).
  - Os testes de integração aplicam **as mesmas migrações** com o mesmo `goose.NewProvider`.
  - **A API não corre migrações no arranque.** Corre-se `migrate up` antes, à mão em dev e como passo próprio no deploy.
- **Porquê goose:**
  - **Cada migração corre numa transação** (no Postgres). Se uma falhar a meio, faz rollback e a base de dados fica como estava. No golang-migrate não: uma falha deixa a versão marcada como `dirty` e obriga a um `force` manual.
  - **Up e Down no mesmo ficheiro:** as duas metades revêem-se juntas no PR.
  - **O sqlc lê o formato do goose** e ignora a secção Down. O River (#6) sabe exportar as suas migrações como ficheiros SQL para o goose (`river migrate-get`), por isso podem viver todas em `db/migrations/`.
  - **Biblioteca e não o CLI:** o CLI do goose (`cmd/goose`) importa drivers de MySQL, SQLite, MSSQL, ClickHouse e outros. Como `tool` no `go.mod`, isso enchia o `go.mod`/`go.sum` e os alertas do Dependabot com módulos que nunca usamos. A biblioteca só puxa o pacote principal; o driver é o pgx, que já entra por causa da API.
- **Porquê um binário à parte e não no arranque da API:**
  - Com várias réplicas, todas tentariam migrar ao mesmo tempo.
  - Uma migração lenta atrasa o arranque e o readiness.
  - Mais tarde, a API deve ligar-se com um role sem permissões de DDL (secção 11). Quem migra é outro role.
- **O que não dá:** `go:embed` não consegue ler `db/migrations/`, porque está fora do módulo Go (`backend/`). Por isso o `cmd/migrate` lê a pasta em runtime. Quando houver imagem Docker (0.3b), a pasta tem de ir para dentro da imagem do migrate.
- **Descartado:** secção 9.

### 1.2 Esquema mínimo de `places`

Duas migrações (forma esperada; o backend-dev escreve-as):

```sql
-- db/migrations/00001_enable_postgis.sql
-- +goose Up
CREATE EXTENSION IF NOT EXISTS postgis;

-- +goose Down
-- Nothing to undo: the extension may predate this migration (the dev image
-- creates it) and other extensions (tiger, topology) depend on it.
```

```sql
-- db/migrations/00002_create_places.sql
-- +goose Up
CREATE TABLE places (
    id   bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL CHECK (btrim(name) <> ''),
    geom geometry(Point, 4326) NOT NULL
);

-- Radius queries cast to geography (metres); the index must use the same expression.
CREATE INDEX places_geog_gist ON places USING gist ((geom::geography));

-- +goose Down
DROP TABLE places;
```

- **Sem dados pessoais:** só sítios públicos (nome e ponto). A "casa" do utilizador **nunca** entra nesta tabela.
- **Sem fonte de dados:** o esquema não assume de onde vêm os sítios. O #6 escolhe a fonte e acrescenta `source` e `source_id` numa migração, com `UNIQUE (source, source_id)`, para os upserts da ingestão não duplicarem sítios. Até lá, as linhas só vêm dos testes e dos teus `INSERT` à mão.
- **`bigint` identity e não UUID:** os sítios são catálogo público, por isso IDs sequenciais não abrem IDOR (não há dono). O sqlc mapeia para `int64`. Para recursos com dono (planos, partilhas), decide-se à parte.
- **`geometry(Point, 4326)`:** o *typmod* obriga a que tudo seja um ponto 2D em WGS 84 (lon/lat, o que o GPS e o MapLibre usam). Um `INSERT` com outro SRID, com uma linha ou com Z falha.
- **Só pontos (decidido, P1):** para planear chega um ponto representativo (início do trilho, entrada da praia). Os polígonos entram mais tarde, por migração.
- **Sem restrição geográfica (decidido, P4):** nem `CHECK` nem SRID português. Os dados do #6 são só do continente, mas isso é uma regra da ingestão, não do esquema.
- **`CHECK` do nome:** custa uma linha e impede nomes vazios vindos da ingestão.
- **Por agora não há** categoria, timestamps nem `ST_IsEmpty`. Entram no #6 com a ingestão, que é quem os usa.
- **Extensão sem Down:** em dev, a imagem já criou a extensão e o `postgis_tiger_geocoder` depende dela, por isso um `DROP EXTENSION` falhava. Uma secção Down vazia é deliberada.
- **`CREATE EXTENSION` precisa de superuser.** Em dev e nos testes o utilizador é superuser (o da imagem). Numa base gerida, quem migra tem de poder criar a extensão.

### 1.3 Query por raio: metros, `geography`, índice GiST sobre a expressão, limites validados em Go

- **Unidades:** o raio vai **sempre em metros** para o SQL. O produto fala em km ("raio em km"); a conversão faz-se em Go, à entrada do endpoint, quando ele existir.
- **O problema:** com `geometry` em SRID 4326, as distâncias vêm em **graus**. Um grau de latitude são ~111 km, mas um grau de longitude em Braga (41,5° N) são só ~83 km. Um "raio de 0,045°" é uma elipse, não um círculo. E `ST_DWithin(geom, centro, 5000)` em `geometry` quer dizer 5000 **graus**: devolve o planeta inteiro.
- **A solução:** comparar em `geography`, onde as distâncias são em metros sobre o elipsoide:
  ```sql
  WHERE ST_DWithin(geom::geography, ST_Point(@lon, @lat, 4326)::geography, @radius_m)
  ```
- **O índice:** um GiST sobre `geom` **não serve** para esta condição, porque a condição é sobre `geom::geography` e não sobre `geom`. Por isso o índice é sobre a **mesma expressão**: `gist ((geom::geography))`. O `ST_DWithin` em geography tem uma *support function* que lhe acrescenta uma condição de caixa (`&&`) que o índice usa; o planner só a liga ao índice se a expressão for igual.
- **Porquê guardar `geometry` e não `geography`:** os próximos passos são `geometry`:
  - tiles vetoriais (`ST_AsMVT`, `ST_Transform` para 3857);
  - a caixa do mapa no ecrã (`geom && ST_MakeEnvelope(...)`);
  - as isócronas do Valhalla (polígonos GeoJSON, `ST_Intersects`).

  Guardar `geometry` e indexar a expressão `geography` só para os raios dá as duas coisas. Na Fase 0 só há raio (P3); o `gist (geom)` para a caixa do mapa entra quando o #7 precisar dele.
- **Limites (decidido, P2):** raio **até 100 km**; **até 50 resultados, 20 por defeito**.
  - **Onde se validam:** numa função Go escrita à mão, `PlacesNear`, em `backend/internal/db/places.go`, ao lado do código gerado (o sqlc não mexe noutros ficheiros):
    ```go
    const (
        MaxRadiusM     = 100_000
        MaxResults     = 50
        DefaultResults = 20
    )

    // PlacesNear validates the radius query and runs it. Callers (the planner, the future
    // endpoint) use this and never PlacesWithinRadius directly.
    func (q *Queries) PlacesNear(ctx context.Context, lon, lat, radiusM float64, limit int32) ([]PlacesWithinRadiusRow, error)
    ```
  - **Regras:**
    - `lon` em [-180, 180] e `lat` em [-90, 90], sem `NaN` nem `±Inf`;
    - `0 < radiusM <= MaxRadiusM`, sem `NaN` nem `±Inf`;
    - `limit == 0` → `DefaultResults`; `1..MaxResults` aceite; o resto é erro.
  - **Os erros são valores fixos** (`ErrInvalidCoordinates`, `ErrInvalidRadius`, `ErrInvalidLimit`) e **nunca levam os valores recebidos**, porque as coordenadas podem ser a localização do utilizador.
  - **Porque não silenciosamente com `LEAST(...)` no SQL:** limitar sem avisar esconde erros de quem chama, e o número ficava em dois sítios. A query mantém o `LIMIT @max_results` obrigatório e recebe sempre um valor já validado.
  - **Porquê já no #4, sem endpoint:** os limites são do produto, não do HTTP. O gerador de planos e o futuro endpoint chamam a mesma função. O endpoint só vai acrescentar a conversão de km e o formato do pedido.
- **Ordem e limite:** `ORDER BY distance_m, id` (o `id` desempata, para os testes serem deterministas) e `LIMIT @max_results`.
- **Ordem dos argumentos:** `ST_Point(x, y)` é `(longitude, latitude)`, ao contrário do que se diz em voz alta. É o erro clássico, e há um teste que o apanha (secção 6).
- **Tabelas pequenas:** com poucas linhas, o Postgres faz *seq scan* de propósito, porque é mais rápido. Para ver o índice a funcionar é preciso volume (secção 7, passo 7) ou `SET enable_seqscan = off` (o teste da secção 6).

### 1.4 sqlc: imagem Docker oficial, código gerado commitado

- **Configuração** em `backend/sqlc.yaml`:
  ```yaml
  version: "2"
  sql:
    - engine: postgresql
      schema: ../db/migrations
      queries: internal/db/query.sql
      gen:
        go:
          package: db
          out: internal/db
          sql_package: pgx/v5
  ```
- **Corre na imagem `sqlc/sqlc:<versão>@sha256:<digest>`** (o backend-dev obtém a versão e o digest), com a mesma montagem dos outros comandos (secção 1.7). O código gerado (`db.go`, `models.go`, `query.sql.go`) vai para o git.
- **PostGIS sem tipos Go:** o sqlc não conhece `geometry`. Em vez de uma biblioteca de geometria, a query recebe `float8` e devolve `float8`:
  - parâmetros `@lon::float8`, `@lat::float8`, `@radius_m::float8` e `@max_results::int`;
  - colunas `ST_Y(geom)::float8 AS lat`, `ST_X(geom)::float8 AS lon` e `distance_m`.

  Os *casts* explícitos são o que dá tipos ao Go. Sem eles, o sqlc gera `interface{}` para o resultado das funções `ST_*`, que não conhece.
- **Por verificar na implementação:** que o sqlc aceita as funções `ST_*` sem erro com o default `strict_function_checks: false`. Se não aceitar, a alternativa é a análise com base de dados real (`database:` no `sqlc.yaml`), que se discute nessa altura.
- **Pacote `internal/db`:** o código gerado, o `query.sql` e o `places.go` (1.3). O plano 3 previa um `internal/places`, mas uma função de validação não justifica um pacote.

### 1.5 pgx: pool criado no `run`, `DATABASE_URL` obrigatória

- **Config** (`backend/cmd/api/config.go`): `DATABASE_URL` passa a **obrigatória** e é validada com `pgxpool.ParseConfig` dentro do `loadConfig`, junto com os outros erros.
  - Mensagens **fixas**, sem o valor e **sem embrulhar o erro do pgx**: `DATABASE_URL is required` e `DATABASE_URL must be a valid PostgreSQL connection string`. O pgx já esconde a password nos erros de parse, mas a regra do plano 3 é "nem o valor, nem a parte segura".
  - O `*pgxpool.Config` fica num campo **não exportado** do `config`, com um comentário: o `encoding/json` (e por isso o `slog` em JSON) segue ponteiros em campos exportados e escreveria a password; os não exportados são ignorados. Há um teste para isto (secção 6).
- **Pool** (`backend/cmd/api/main.go`): `pgxpool.NewWithConfig` logo depois do logger, e `defer pool.Close()`. O `defer` corre quando o `run` termina, ou seja, **depois** do `srv.Shutdown`, como pedia o plano 3. Defaults do pool (`MaxConns` = max(4, CPUs)).
- **Não liga no arranque:** o pool só abre ligações quando são precisas. A API arranca mesmo com o Postgres em baixo, e o `/readyz` diz 503 até ele voltar. Uma API que morre porque a base de dados demorou 10 s a subir é o *crash loop* que o plano 3 (1.3) quis evitar.
- **Onde vive a password:** só no `infra/.env`. A sessão principal acrescenta ao `infra/.env.example`:
  ```
  # Same password as POSTGRES_PASSWORD, letters and digits only (it goes inside a URL).
  # Host "db" is the compose service, reachable with: docker run --network outsy_default
  DATABASE_URL=postgres://outsy:CHANGE_ME@db:5432/outsy?sslmode=disable
  ```
  - Os `docker run` usam `--env-file infra/.env`, por isso **nunca escreves a password na linha de comandos** (o PowerShell guarda o histórico em texto simples).
  - **A password fica duas vezes no mesmo ficheiro:** o `docker run --env-file` não interpola `${POSTGRES_PASSWORD}`. Quando a API for para o compose (0.3b), o compose monta o URL a partir das variáveis e a linha sai do `.env`.
  - **Sem aspas no `.env`:** o Compose tira-as e o `docker run --env-file` não, por isso `POSTGRES_PASSWORD="abc"` dava passwords diferentes nos dois lados.
  - **`sslmode=disable` só em dev** (rede interna do Docker). Em produção tem de ser `verify-full`.

### 1.6 `GET /readyz`

- **O quê:** `pool.Ping` com um contexto de **2 s** (derivado de `r.Context()`).
  - OK → `200 {"status":"ok"}`.
  - Falha → `503 {"status":"unavailable"}`.
  - O corpo é **sempre** um destes dois, fixo: nada de mensagem do pgx, SQLSTATE, host ou tempo.
- **Log do lado do servidor:** uma linha `WARN` com `slog.String("error", err.Error())`, para conseguires perceber uma password errada. O `ConnectError` do pgx só traz utilizador, base de dados, host e a mensagem do servidor ("password authentication failed for user..."), nunca a password. **Há um teste de integração que o prova** com uma password errada que não pode aparecer no log.
- **Rota:** `routes(logger, pool)` regista `GET /readyz` ao lado do `/healthz`. O `GET` também dá `HEAD` e o 405, como no `/healthz`.
- **Contrato** (backend-dev): `/readyz` com as respostas `200` e `503`, ambas com o schema `ReadyStatus` (`status`, `enum: [ok, unavailable]`, obrigatório, `additionalProperties: false`) e a tag `ops`.
- **Descartado:** verificar também a versão das migrações. Juntava ao readiness uma regra de deploy; fica para quando houver deploy.

### 1.7 Testes de integração com testcontainers, a partir de um container Go

O Go corre em Docker no teu PC (Smart App Control). Isto muda a forma como o testcontainers chega ao Docker.

- **Socket:** o comando de integração monta `-v /var/run/docker.sock:/var/run/docker.sock`. O testcontainers-go fala com a API do Docker por esse socket. Não precisa do CLI `docker` dentro da imagem `golang`.
- **Containers irmãos, não aninhados:** o Postgres de teste é criado pelo **mesmo** Docker do teu PC, ao lado do container Go, e não dentro dele.
- **Rede:** o Postgres de teste publica a 5432 numa porta aleatória. Dentro de um container, `localhost` é o próprio container. O testcontainers deteta que está num container (`/.dockerenv`) e liga-se ao **gateway** da rede do container, que é por onde chega às portas publicadas.
  - **Por verificar na implementação** no Docker Desktop (WSL2). Se falhar, `-e TESTCONTAINERS_HOST_OVERRIDE=host.docker.internal`.
- **Ryuk desligado** (`TESTCONTAINERS_RYUK_DISABLED=true`):
  - **O que é o Ryuk:** um container extra que o testcontainers arranca para apagar os containers de teste se o processo morrer a meio.
  - **Porquê desligar:** é mais uma imagem puxada por tag e não por digest, e **recebe o socket do Docker** (controlo total). Também é a parte que mais costuma falhar na rede a partir de um container.
  - **O que se perde:** um `go test` morto à força (timeout, Ctrl+C) deixa o container de teste para trás. A limpeza é com um comando (secção 7). No CI o runner é descartado no fim do job.
- **Imagem lida do compose, não copiada:** um helper (`internal/dbtest`) lê o `infra/docker-compose.yml` e tira a linha `image: postgis/postgis:...@sha256:...` com uma regex. Não traz biblioteca de YAML.
  - **Se não encontrar a linha ou o digest, o teste falha.** Assim também garante que a imagem continua fixada por digest.
  - **Porquê ler o compose:** quando o Dependabot atualizar o digest no compose, os testes passam logo a usar a imagem nova, sem uma cópia no Go para manter à mão (o problema que o plano 5, secção 1.3, deixou para aqui).
  - **Caminho:** o helper encontra a raiz do repo a partir do seu próprio ficheiro (`runtime.Caller(0)`), e não da pasta onde o `go test` corre, que muda de pacote para pacote.
- **Montagens** (iguais no comando de integração, no `migrate` e no `sqlc`), a imitar a estrutura do repo:
  - `backend` → `/src/backend` (com `-w /src/backend`);
  - `db/migrations` → `/src/db/migrations:ro`;
  - só no de integração: `infra/docker-compose.yml` → `/src/infra/docker-compose.yml:ro`.

  **Não se monta o repo inteiro:** assim o `infra/.env` (a tua password) nunca fica visível ao código dos testes nem às dependências.
- **Build tag `integration`:** os ficheiros de integração começam com `//go:build integration`.
  - O comando rápido de sempre (`go test ./...`, **sem socket**) não muda e não precisa de Docker lá dentro.
  - O socket só aparece no comando de integração (secção 5, EoP).
  - **Com a tag e sem Docker, o teste falha, não salta.** Nada de `SkipIfProviderIsNotHealthy`: um CI mal configurado não pode ficar verde sem ter corrido os testes.
- **Isolamento:**
  - **Um container por pacote de teste**, criado no `TestMain`. O helper aplica as migrações com o goose e devolve o URL de ligação, com uma **password aleatória por corrida** (não é a tua).
  - **Cada teste corre numa transação com rollback.** O sqlc aceita um `pgx.Tx` no `db.New(tx)`.
  - **Esperar pelo arranque:** usa-se o módulo `modules/postgres` do testcontainers com `BasicWaitStrategies()`, que espera pela segunda mensagem "ready to accept connections". A imagem reinicia o Postgres depois de criar as extensões (plano 2, 1.4).
  - **Proibido** fazer `t.Log` do URL.
- **Diferença assumida:** o container de teste usa os mesmos bytes da imagem, mas não o hardening do compose (`read_only`, `cap_drop`). Num teste efémero não faz falta.

### 1.8 CI: os testes de integração entram no job `go`

- **O quê** (infra-ci, `.github/workflows/ci.yml`):
  - `env: TESTCONTAINERS_RYUK_DISABLED: "true"` no job `go`;
  - `go vet -tags integration ./...` e `go test -race -tags integration ./...` em vez dos atuais.
- **Como funciona:** o runner do GitHub monta o `/var/run/docker.sock` dentro do container do job. O testcontainers cria o Postgres no Docker do runner e liga-se pelo gateway da rede do job, como no teu PC.
  - **Por verificar na primeira corrida**, com o log do passo "Initialize containers" e um `--- PASS: TestPlacesWithinRadius` no log do `go test -v`.
- **O "serviço Postgres" é o container que o testcontainers cria.** Não há bloco `services:` no workflow, porque seria uma terceira cópia do digest e que o Dependabot não atualiza. Fica como plano B (D5).
- **Mesmo job, mesmo check obrigatório:** um job `integration` novo obrigava a mudar o ruleset. O job `go` fica cerca de 1 minuto mais lento (o pull da imagem do PostGIS, que tem centenas de MB).
- **`go vet` com a tag:** sem ela, o vet não via os ficheiros de integração.

### 1.9 govulncheck e Dependabot continuam válidos

- **`go.mod`:** entram como diretas `github.com/jackc/pgx/v5`, `github.com/pressly/goose/v3`, `github.com/testcontainers/testcontainers-go` e `.../modules/postgres`, **com versões explícitas** (o backend-dev obtém-nas com `go list -m <módulo>@latest`), mais as indiretas. A linha `tool golang.org/x/vuln/cmd/govulncheck` não muda e não há `replace`.
- **govulncheck:** o `go tool govulncheck ./...` passa a analisar o pgx e o goose, que são alcançáveis a partir do `cmd/api` e do `cmd/migrate`. O testcontainers só aparece com a tag `integration`, por isso fica de fora do scan, de propósito: não vai para nenhum binário. A seleção de versões (MVS) pode subir módulos `golang.org/x/...` partilhados com o govulncheck, o que é inofensivo.
- **Dependabot, nota N1 da revisão `0005`** (infra-ci, `.github/dependabot.yml`):
  1. **Confirmar na documentação** do GitHub se o `allow` também filtra as **atualizações de segurança**. O pgx traz indiretas sensíveis (`golang.org/x/crypto`, `golang.org/x/text`).
  2. **Se filtrar:** trocar o `allow` por `dependency-type: all`, com um `groups` catch-all (`patterns: ["*"]`), para dar um só PR semanal em vez de dezenas.
  3. **Se não filtrar:** manter o `allow` e escrever na revisão porquê.
  4. **Em qualquer caso:** um grupo `testcontainers` (`github.com/testcontainers/*`), porque a biblioteca e o módulo `postgres` saem juntos e têm de subir juntos.
- **Ruído esperado:** o testcontainers puxa o cliente do Docker, que costuma ter alertas sobre o *daemon* que não se aplicam a quem só usa o cliente. Antes de fechar um alerta destes como "código vulnerável não usado", confirma-se com `go tool govulncheck -tags integration -test ./...`.

### 1.10 Mapa 3D (#7): o esquema não precisa de nada

**O palpite do David está certo:** um ponto 2D em SRID 4326 chega.

- **De onde vem a altitude:** no MapLibre GL JS, o relevo vem de uma fonte `raster-dem` (`map.setTerrain`). Os marcadores e as camadas de símbolos são colocados à altura do terreno, calculada a partir desse DEM na posição lon/lat do ponto. O frontend só precisa de lon/lat.
- **Guardar a altitude agora até seria pior:**
  - Se a altitude guardada vier de outro modelo de elevação, não bate certo com o terreno desenhado, e o pin flutua ou fica enterrado. Para desenhar, usa-se sempre o DEM do próprio mapa.
  - Um ponto com Z (`PointZ`) complicava o typmod e os `INSERT` e não traz nada às queries: o `ST_DWithin` e o `ST_Distance` em `geography` ignoram o Z.
  - Os tiles de terreno (DEM) são do #7 (frontend e `infra/`), não da base de dados.
- **Quando é que o backend precisaria da altitude:** só para **pontuar ou filtrar** pelo lado do servidor, por exemplo "miradouros acima de 800 m" ou "fresco no verão". Isso é uma funcionalidade de produto que ainda não existe. O desnível de um trilho é outra coisa: precisa da linha do trilho (polígonos e linhas mais tarde, P1).
- **Quanto custa acrescentá-la mais tarde:**
  - **Esquema: quase nada.** Uma migração `ALTER TABLE places ADD COLUMN elevation_m real;`. Uma coluna nova que aceita `NULL` e não tem default só muda metadados no Postgres 11+: é instantânea, não reescreve a tabela e não mexe no índice. Depois, um `sqlc generate`.
  - **O custo real é o dado:** escolher um DEM (e a licença dele) e um job no worker que preencha a coluna.
  - **Não se usaria `PointZ`:** um `ALTER COLUMN geom TYPE geometry(PointZ, 4326)` reescreve a tabela, reconstrói o índice e muda todos os `INSERT`, para nada que as queries usem.

---

## 2. O teu `TODO(human)`: a query por raio (cerca de 30 min)

O backend-dev deixa tudo pronto à volta:
- as migrações;
- o `sqlc.yaml`;
- o `places.go` (1.3);
- um **stub** de `backend/internal/db/query.sql` com os mesmos parâmetros e colunas, mas sem filtro (devolve tudo, com distância 0) e um `-- TODO(human)`;
- o código gerado a partir do stub;
- os testes de integração **completos**, que são a especificação e começam vermelhos.

O teu trabalho é escrever a query, regenerar o código e pôr os testes verdes.

**Requisitos** (`-- name: PlacesWithinRadius :many`):

1. Parâmetros, com estes nomes e *casts* (são eles que dão os nomes e os tipos ao Go): `@lon::float8`, `@lat::float8`, `@radius_m::float8` e `@max_results::int`.
2. Colunas, por esta ordem: `id`, `name`, `lat`, `lon` e `distance_m`, todas as numéricas como `float8`.
3. Só os sítios a `radius_m` **metros** ou menos do centro, do mais perto para o mais longe, com o `id` a desempatar, e no máximo `max_results`. Os valores chegam já validados pelo `PlacesNear` (até 100 km e até 50 resultados): a query não repete os limites.
4. Tem de usar o índice `places_geog_gist`. Pista: a expressão no `WHERE` tem de ser **exatamente** a do índice (secção 1.2).
5. Pista: no `ST_Point`, o x é a longitude.

**Feito quando:**
- o `sqlc generate` (secção 7, passo 3) corre sem erros;
- o comando de integração (passo 2) fica verde;
- no passo 7 vês o `EXPLAIN ANALYZE` a usar o índice e percebes porque é que a mesma conta em `geometry` dá `0.054` e em `geography` dá cerca de `4500`.

<details><summary>Solução de referência (para a revisão; não espreites antes de tentar)</summary>

```sql
-- name: PlacesWithinRadius :many
-- Places within radius_m metres of (lon, lat), nearest first. Call it through
-- PlacesNear (places.go), which enforces the radius and result limits.
SELECT id,
       name,
       ST_Y(geom)::float8 AS lat,
       ST_X(geom)::float8 AS lon,
       ST_Distance(geom::geography, ST_Point(@lon::float8, @lat::float8, 4326)::geography)::float8 AS distance_m
FROM places
WHERE ST_DWithin(geom::geography, ST_Point(@lon::float8, @lat::float8, 4326)::geography, @radius_m::float8)
ORDER BY distance_m, id
LIMIT @max_results::int;
```

Erros que os testes apanham:
- `ST_Point(@lat, @lon)`: a ordem trocada põe o centro na costa da Tanzânia, onde o teste tem um sítio sentinela.
- `ST_DWithin(geom, ...)` sem `::geography`: o raio passa a graus e a query devolve o Porto a 47 km.
- Converter km em graus (`/ 111000`): perde o ponto 4,5 km a leste, porque a leste um grau é mais curto.
- `ST_Distance(...) < r` no `WHERE`: não usa o índice, e o teste com `enable_seqscan = off` falha.
</details>

---

## 3. Ficheiros e donos

Nenhum ficheiro tem dois donos ao mesmo tempo.

| # | Ficheiro | Dono | Mudança |
|---|---|---|---|
| 1 | `docs/plans/4-migracoes-places.md` | architect | Este plano |
| 2 | `docs/adr/0003-ferramenta-de-migracoes.md` (novo) | architect | Escrito (estado Aceite); ver `docs/adr/0003-ferramenta-de-migracoes.md` |
| 3 | `db/migrations/00001_enable_postgis.sql`, `00002_create_places.sql` (novos) | backend-dev | 1.2 |
| 4 | `db/migrations/README.md` | backend-dev | Troca o placeholder: ferramenta, nomes dos ficheiros, Up/Down, transações, como correr |
| 5 | `backend/go.mod`, `backend/go.sum` | backend-dev | 1.9 |
| 6 | `backend/sqlc.yaml` (novo) | backend-dev | 1.4 |
| 7 | `backend/internal/db/query.sql` (novo) | backend-dev (stub), **depois tu** | Secção 2 |
| 8 | `backend/internal/db/db.go`, `models.go`, `query.sql.go` (gerados) | backend-dev, **depois tu** (`sqlc generate`) | Gerados, nunca editados à mão |
| 9 | `backend/internal/db/places.go`, `places_test.go` (novos) | backend-dev | 1.3: `PlacesNear`, constantes e erros; table test sem base de dados |
| 10 | `backend/internal/dbtest/dbtest.go` (novo, `//go:build integration`) | backend-dev | 1.7: imagem do compose, container, migrações, URL |
| 11 | `backend/internal/db/places_integration_test.go` (novo) | backend-dev | Secção 6 |
| 12 | `backend/cmd/migrate/main.go`, `main_test.go` (novos) | backend-dev | 1.1; `run(ctx, args, getenv, stdout)` como na API |
| 13 | `backend/cmd/api/config.go`, `config_test.go` | backend-dev | 1.5 |
| 14 | `backend/cmd/api/main.go`, `http.go`, `main_test.go`, `http_test.go` | backend-dev | 1.5 e 1.6 |
| 15 | `backend/cmd/api/readyz_integration_test.go` (novo) | backend-dev | Secção 6 |
| 16 | `api/openapi.yaml` | backend-dev | 1.6 |
| 17 | `backend/README.md` | backend-dev | Tirar "standard library only"; `DATABASE_URL`; comandos de integração, migrate, sqlc e API com BD (secção 7); limpeza de containers; acrescentar o digest do sqlc à lista "Updating Go" |
| 18 | `.github/workflows/ci.yml` | infra-ci | 1.8 |
| 19 | `.github/dependabot.yml` | infra-ci | 1.9 (N1 e o grupo `testcontainers`) |
| 20 | `infra/.env.example` | **sessão principal** | Linha `DATABASE_URL` (1.5). O scope guard bloqueia `.env.example` a todos os agentes (achado do plano 2) |
| 21 | `CLAUDE.md` ("Comandos") | sessão principal | Comandos completos da secção 7 (sem variáveis); substituir "(lint e migrações: a definir)" |
| 22 | `README.md` | sessão principal | Linha de estado e um passo "migrate up" em "Getting started" |
| 23 | `docs/security/reviews/0004-migracoes-places.md` (novo) e "Seguimento" da `0005` (N1) | security-reviewer | Revisão do PR |

- **Não se mexe em:** `infra/docker-compose.yml` (o helper só o lê), `scopes.json`, os hooks e os planos anteriores.
- **Pedidos de acesso:** nenhum. O backend-dev já escreve em `backend/`, `db/migrations/` e `api/`, e tem `bash: any` para o `docker`.
- **O `sqlc generate` também é teu:** quando acabares a query (linha 7), regeneras os ficheiros da linha 8. O backend-dev já terminou nessa altura.

---

## 4. Passos

1. **Feito:** aprovação do plano (7 dez 2026) e ADR 0003 escrito em `docs/adr/0003-ferramenta-de-migracoes.md`, com o estado "Aceite".
2. **Sessão principal:** a linha `DATABASE_URL` no `infra/.env.example`. Tu copias a linha para o teu `infra/.env`, com a tua password.
3. **backend-dev**, no Docker, por esta ordem e com um commit por bloco:
   1. migrações e README das migrações;
   2. `go get` com versões explícitas (pgx, goose, testcontainers e o módulo postgres) e o `sqlc.yaml`;
   3. stub do `query.sql`, `sqlc generate`, `places.go`, `dbtest` e os testes (vermelhos só nos casos que dependem da query);
   4. `cmd/migrate`;
   5. config, pool, `/readyz`, testes e contrato;
   6. `backend/README.md`.

   No fim corre `gofmt`, o `go vet` e o `go test` com e sem a tag, e o `govulncheck`. Todos verdes, exceto os testes da query.
4. **David:** o `TODO(human)` (secção 2) e o passo 7 da secção 7.
5. **infra-ci:** `ci.yml` e `dependabot.yml` (1.8 e 1.9).
6. **Sessão principal:** `CLAUDE.md` e `README.md`, com os comandos já testados.
7. **code-reviewer**, e depois o **security-reviewer**, que se aplica porque o PR toca em segredos (`DATABASE_URL`), rede (socket do Docker, portas) e dados. **Feito:** as correções pedidas pelas duas revisões foram aprovadas pelo David (7 dez 2026). Os pontos da revisão de segurança que ficam para depois (I1 a I5) estão na secção 11.
8. **David:** push, PR (`Closes #4`) e o CI verde com os testes de integração a correr (critério C3).

**Um PR (D10).** São cerca de 20 ficheiros, mas a maior parte é pequena ou gerada, e o `/readyz` não se testa a sério sem o pool e o testcontainers. Se a revisão ficar pesada, o `/readyz` (linhas 13 a 16) pode sair para um issue próprio.

---

## 5. Riscos

| Risco | Efeito | Mitigação |
|---|---|---|
| A rede do testcontainers falha dentro do container Go no Docker Desktop | Os testes de integração não ligam ao Postgres | `TESTCONTAINERS_HOST_OVERRIDE=host.docker.internal`; no limite, rede Docker partilhada e IP do container |
| O GitHub não monta o socket no container do job, ou a rede falha | Job `go` vermelho | Ver na primeira corrida; plano B com `services:` (D5) |
| Docker Hub: pull lento ou rate limit da imagem do PostGIS no CI | Job mais lento ou falhas esporádicas | Aceite; voltar a correr. Se for frequente, cache ou mirror (issue à parte) |
| O sqlc rejeita as funções `ST_*` | Não gera código | Por verificar (1.4); análise com base de dados real como alternativa |
| Alguém tira `-tags integration` do CI | CI verde sem testes de integração | Regra de revisão à mão do `.github/` (plano 5, ajuste 4); critério C3 confirma o `PASS` |
| Uma query escrita sem a expressão do índice | Seq scan em produção | Teste com `enable_seqscan = off` (secção 6) |
| Alguém chama `PlacesWithinRadius` diretamente, sem passar pelo `PlacesNear` | Sem limites de raio nem de resultados | Comentário na query e no `PlacesNear`; o code-reviewer confirma que não há outras chamadas |
| `.env` com aspas ou password com `@ : /` | O compose e a API veem passwords diferentes, ou o URL não se lê | Comentário no `.env.example`; a API falha logo com uma mensagem clara |
| Containers de teste esquecidos (Ryuk desligado) | Ocupam memória no PC | Comando de limpeza (secção 7); critério C11 |
| `go:embed` não chega a `db/migrations/` | O binário do migrate precisa da pasta ao lado | Documentado; resolver no 0.3b (copiar a pasta para a imagem) |
| MVS: o testcontainers sobe módulos partilhados | Versões das indiretas mudam sem se pedir | Ver no diff do `go.mod`; o govulncheck continua a correr |
| Ruído do Dependabot (cliente Docker, indiretas) | PRs e alertas que não se aplicam | Grupos (1.9); confirmar com o govulncheck antes de fechar um alerta |

### STRIDE rápido

| Ameaça | Cenário | Mitigação |
|---|---|---|
| **S**poofing | Alguém liga-se à base de dados | `scram-sha-256`, porta só em `127.0.0.1` (plano 2); os testes usam uma password aleatória por corrida |
| **T**ampering | Dependência ou imagem maliciosa (pgx, goose, testcontainers, sqlc, PostGIS); SQL injection | Versões explícitas e `go.sum`; imagens por digest; Ryuk desligado (é uma imagem sem digest com o socket); SQL só pelo sqlc, com parâmetros |
| **R**epudiation | Quem aplicou que migração e quando | Tabela `goose_db_version`; as migrações passam por PR |
| **I**nformation disclosure | Password nos logs, nos erros, no histórico do PowerShell ou num `slog` da config; detalhes da BD no `/readyz`; coordenadas nos erros ou no URL | Mensagens de config fixas; campo da config não exportado (com teste); erros do pgx sem password (com teste); `--env-file` e nunca `-e` com a password; corpo fixo no `/readyz`; os erros do `PlacesNear` não levam valores; nenhum endpoint com coordenadas no URL. Fica: o `docker inspect` mostra o env de um container a correr (só local). O Postgres de teste publica uma porta em todas as interfaces durante segundos, com password aleatória |
| **D**enial of service | `/readyz` em ciclo faz um ping por pedido; um raio enorme ou um pedido de milhares de resultados | Timeout de 2 s, o pool limita as ligações; em produção, o `/readyz` não fica público (Caddy); o `PlacesNear` só aceita até 100 km e até 50 resultados (20 por defeito), com o `LIMIT` sempre presente |
| **E**levation of privilege | **O socket do Docker no comando de integração** dá controlo total do Docker ao código dos testes e das dependências. Pelo Docker Desktop isso inclui ler e escrever no teu disco `C:` (o `infra/.env` incluído). A API liga-se como superuser em dev | O socket só aparece no comando de integração (build tag), nunca no comando rápido; Ryuk desligado. Num PC sem SAC, um `go test` normal já corre com as tuas permissões, por isso o risco é o de sempre: perde-se só a caixa do container. No CI o runner é efémero. Roles separados antes de produção (secção 11) |

---

## 6. Testes

Table tests, stdlib, e testcontainers só com a tag `integration`.

**Unitários (sem Docker):**
- **`config_test.go`:**
  - sem `DATABASE_URL` → erro com `DATABASE_URL`;
  - `postgres://outsy:probe-secret@db:notaport/outsy` → erro que **não** contém `probe-secret` nem `notaport`;
  - URL válido → sem erro;
  - dois erros ao mesmo tempo (`LOG_LEVEL=loud` e sem `DATABASE_URL`) → aparecem os dois;
  - `json.Marshal(cfg)` e uma linha de `slog` em JSON com `cfg` **não** contêm a password.
- **`main_test.go`:** os testes atuais passam a dar `DATABASE_URL=postgres://outsy@127.0.0.1:1/outsy?connect_timeout=1`. O pool não liga no arranque, por isso continuam iguais.
- **`http_test.go`:** `/readyz` com um pool apontado para `127.0.0.1:1` → `503`, corpo exatamente `{"status":"unavailable"}`, `Content-Type: application/json` e os três cabeçalhos de segurança. `HEAD` → 503 e `POST` → 405.
- **`cmd/migrate/main_test.go`:** comando desconhecido ou vazio → erro com o uso; sem `DATABASE_URL` → erro; URL inválido → erro sem o valor.
- **`internal/db/places_test.go`:** a validação do `PlacesNear` rejeita antes de chegar à base de dados, por isso testa-se com um `Queries` sem ligação. Cada caso inválido devolve o erro certo (`errors.Is`) e a mensagem não contém o valor recebido.

  | Caso | Resultado |
  |---|---|
  | raio 0, negativo, `NaN`, `+Inf` | `ErrInvalidRadius` |
  | raio 100 000 | aceite |
  | raio 100 001 | `ErrInvalidRadius` |
  | lat 90,0001 ou -91; lon 180,0001; lat ou lon `NaN` | `ErrInvalidCoordinates` |
  | lon -180 e 180, lat -90 e 90 | aceites (os limites contam) |
  | limit -1 ou 51 | `ErrInvalidLimit` |
  | limit 0 | usa 20 |
  | limit 1 e 50 | aceites |

  Os casos "aceites" só se confirmam na integração. Aqui verifica-se que não devolvem erro de validação, usando a constante `DefaultResults` para o caso `0`.

**Integração (`-tags integration`):**
- **`dbtest`:**
  - a regex encontra `postgis/postgis:...@sha256:<64 hex>` no compose, e falha sem digest (caso de tabela sobre uma string);
  - o helper falha (não salta) sem Docker.
- **`places_integration_test.go`**, com centro na Sé de Braga, `(lon -8.4270, lat 41.5503)`:

  | Sítio | (lon, lat) | Distância aprox. | Para quê |
  |---|---|---|---|
  | `1km-north` | (-8.4270, 41.5593) | ~1000 m | Ordem e `distance_m` (entre 990 e 1010) |
  | `4.5km-east` | (-8.3730, 41.5503) | ~4500 m | Apanha a conversão km→graus (a leste um grau é mais curto) |
  | `6km-north` | (-8.4270, 41.6043) | ~6000 m | Fica de fora com 5 km |
  | `porto` | (-8.6110, 41.1496) | ~47 km | Apanha o raio em graus; entra no raio máximo de 100 km |
  | `lisbon` | (-9.1393, 38.7223) | ~320 km | Nunca entra, nem com o raio máximo |
  | `swapped` | (41.5503, -8.4270) | outro continente | Apanha lat/lon trocadas: nunca pode aparecer |

  Casos, todos pelo `PlacesNear`:
  - 5000 m → `[1km-north, 4.5km-east]`, por esta ordem;
  - `limit=1` → só `1km-north`;
  - 100 m → lista vazia, sem erro;
  - 100 000 m (o máximo) → `[1km-north, 4.5km-east, 6km-north, porto]`, nunca `lisbon` nem `swapped`.

  Cada caso numa transação com rollback.
- **Limites de resultados:** numa transação, 60 sítios gerados a menos de 1 km do centro.
  - `limit=0` → exatamente 20;
  - `limit=50` → exatamente 50;
  - todos por ordem crescente de `distance_m`.
- **O índice é usável:** dentro de uma transação, `SET LOCAL enable_seqscan = off`, e depois `EXPLAIN (FORMAT JSON)` da query gerada (a constante do sqlc) com argumentos. O plano tem de mencionar `places_geog_gist`. **Por verificar:** que o `EXPLAIN` com parâmetros funciona pelo protocolo estendido do pgx; se não, usa-se `EXPLAIN` com os valores literais.
- **Migrações de ida e volta:** `Up` → `DownTo(0)` → `Up` sem erros, e no fim a tabela `places` existe. Assim a secção Down também é testada e não apodrece.
- **`readyz_integration_test.go`:**
  - pool para o container → `/readyz` 200;
  - o mesmo URL com a password trocada por `wrong-probe-pw` → 503, corpo fixo, e o log capturado **não** contém `wrong-probe-pw` (contém `WARN` e o motivo).
- **Sem fugas:** nenhum teste faz `t.Log` de URLs ou passwords.

---

## 7. Como testar à mão (PowerShell, na raiz do repo)

As variáveis `$GO` e `$M` só existem nesta janela do PowerShell. O `@M` passa cada elemento do array como um argumento (*splatting*). No `CLAUDE.md`, a sessão principal escreve os comandos por extenso.

```powershell
$GO = "golang:1.27.4@sha256:6c84d962396dfb090cedb41e7ec9e9f979888641bb159a317a2bcb11c4f99bd5"
$M  = @("-v", "${PWD}\backend:/src/backend", "-v", "${PWD}\db\migrations:/src/db/migrations:ro",
        "-v", "outsy-gomod:/go/pkg/mod", "-v", "outsy-gocache:/root/.cache/go-build", "-w", "/src/backend")

# 0. Preparar: copia a linha DATABASE_URL do .env.example para o teu infra/.env, com a tua password
docker compose -f infra/docker-compose.yml up -d --wait

# 1. Testes rápidos (comando de sempre do CLAUDE.md, sem socket): verdes
docker run --rm -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src $GO sh -c '! gofmt -l . | grep . && go vet ./... && go test ./... -v'

# 2. Testes de integração (com o socket do Docker; só este comando o monta)
docker run --rm -v /var/run/docker.sock:/var/run/docker.sock -e TESTCONTAINERS_RYUK_DISABLED=true -v "${PWD}\infra\docker-compose.yml:/src/infra/docker-compose.yml:ro" @M $GO sh -c 'go vet -tags integration ./... && go test -tags integration ./... -v'
docker ps -a --filter label=org.testcontainers=true      # vazio no fim
# limpeza, se um teste morreu a meio:
docker ps -aq --filter label=org.testcontainers=true | ForEach-Object { docker rm -f $_ }

# 3. sqlc (versão e digest no backend/README.md)
docker run --rm -v "${PWD}\backend:/src/backend" -v "${PWD}\db\migrations:/src/db/migrations:ro" -w /src/backend sqlc/sqlc:<VERSAO>@sha256:<DIGEST_SQLC> generate
docker run --rm -v "${PWD}\backend:/src/backend" -v "${PWD}\db\migrations:/src/db/migrations:ro" -w /src/backend sqlc/sqlc:<VERSAO>@sha256:<DIGEST_SQLC> diff   # sem output = gerado em dia

# 4. Migrações na base de dados local
docker run --rm --network outsy_default --env-file infra/.env @M $GO go run ./cmd/migrate up
docker run --rm --network outsy_default --env-file infra/.env @M $GO go run ./cmd/migrate status   # 2 aplicadas
docker run --rm --network outsy_default --env-file infra/.env @M $GO go run ./cmd/migrate up       # nada a fazer
docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -c "\d places"
#   geom | geometry(Point,4326) ; "places_geog_gist" gist (((geom)::geography))
docker run --rm --network outsy_default --env-file infra/.env @M $GO go run ./cmd/migrate down     # places desaparece
docker run --rm --network outsy_default --env-file infra/.env @M $GO go run ./cmd/migrate up

# 5. API com base de dados (terminal 1; Ctrl+C para parar)
docker run --rm -it --init --name outsy-api --network outsy_default --env-file infra/.env -p 127.0.0.1:8080:8080 -e API_ADDR=0.0.0.0:8080 @M $GO sh -c "go build -o /tmp/api ./cmd/api && exec /tmp/api"

# 6. Readiness (terminal 2; define lá o $GO e o $M outra vez)
curl.exe -i http://127.0.0.1:8080/readyz                  # 200 {"status":"ok"}
docker compose -f infra/docker-compose.yml stop db
curl.exe -i http://127.0.0.1:8080/readyz                  # 503 {"status":"unavailable"}, em 2 s no máximo
curl.exe -i http://127.0.0.1:8080/healthz                 # continua 200
$pw = (Select-String -Path infra/.env -Pattern '^POSTGRES_PASSWORD=(.+)$').Matches[0].Groups[1].Value
docker logs outsy-api 2>&1 | Select-String -SimpleMatch $pw   # NADA
Remove-Variable pw
docker compose -f infra/docker-compose.yml up -d --wait
curl.exe -i http://127.0.0.1:8080/readyz                  # 200 outra vez

# Config: falha logo e sem segredos (a "password" aqui é falsa)
docker run --rm @M $GO go run ./cmd/api                   # "DATABASE_URL is required", exit status 1
docker run --rm -e DATABASE_URL="postgres://outsy:probe-secret@db:notaport/outsy" @M $GO go run ./cmd/api 2>&1 | Select-String probe-secret   # NADA
```

```sql
-- 7. Índice e unidades (parte do teu TODO). Consola: docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy
SELECT ST_Distance(ST_Point(-8.4270, 41.5503, 4326), ST_Point(-8.3730, 41.5503, 4326));                        -- 0.054 (graus!)
SELECT ST_Distance(ST_Point(-8.4270, 41.5503, 4326)::geography, ST_Point(-8.3730, 41.5503, 4326)::geography);  -- ~4500 (metros)

INSERT INTO places (name, geom)
SELECT 'p' || g, ST_Point(-9.5 + random() * 3.3, 37.0 + random() * 5.2, 4326) FROM generate_series(1, 20000) g;
ANALYZE places;
EXPLAIN ANALYZE
SELECT id, name, ST_Distance(geom::geography, ST_Point(-8.4270, 41.5503, 4326)::geography) AS distance_m
FROM places
WHERE ST_DWithin(geom::geography, ST_Point(-8.4270, 41.5503, 4326)::geography, 5000)
ORDER BY distance_m, id LIMIT 20;
-- espera-se "Bitmap Index Scan on places_geog_gist" (ou "Index Scan") e poucos ms
-- com o raio máximo (100000) o índice continua a ser usado, mas há muito mais linhas para ordenar
TRUNCATE places;
```

---

## 8. Critérios de aceitação

- [ ] **C1.** O comando rápido (passo 1) fica verde, sem socket e sem Docker lá dentro, incluindo a tabela de validação do `PlacesNear`.
- [ ] **C2.** O comando de integração (passo 2) fica verde: raio, sentinela `swapped`, raio máximo (Porto entra e Lisboa não), 20 por defeito, 50 no máximo, índice usável, migrações de ida e volta, `/readyz` 200/503 e nenhuma password no log.
- [ ] **C3.** No PR, o job `go` fica verde e o log tem `--- PASS: TestPlacesWithinRadius`. O `govulncheck` e o `gitleaks` ficam verdes. Os nomes dos checks não mudam.
- [ ] **C4.** `sqlc diff` sem output.
- [ ] **C5.** `migrate up` / `status` / `up` (nada a fazer) / `down` / `up` como no passo 4.
- [ ] **C6.** `\d places` mostra `geometry(Point,4326)` e o índice GiST sobre `(geom)::geography`, sem colunas de fonte de dados.
- [ ] **C7.** `/readyz`: 200 com a BD, 503 com corpo fixo sem ela, e `/healthz` sempre 200.
- [ ] **C8.** A password não aparece nos logs da API (passo 6) nem nos erros de config (`probe-secret`).
- [ ] **C9.** `EXPLAIN ANALYZE` com 20 000 pontos usa o `places_geog_gist`.
- [ ] **C10.** O **digest** do PostGIS só existe no compose. O texto `postgis/postgis` pode aparecer em `backend/` (a regex e as mensagens de erro do `dbtest` precisam dele, e os fixtures dos testes usam digests inventados); o que não pode aparecer é uma cópia do digest real da linha `image:` do `infra/docker-compose.yml` (hoje `sha256:4a43e3c3…`), porque o Dependabot só atualiza o compose e a cópia ficava para trás. Os comandos leem o digest do compose (continuam válidos depois de cada atualização) e procuram-no completo, com os 64 hex, em `backend/`. Não devolvem nada:
  - PowerShell: `$d = ([regex]'sha256:[0-9a-f]{64}').Match((Get-Content infra/docker-compose.yml -Raw)).Value; Get-ChildItem backend -Recurse -File | Select-String -SimpleMatch $d`
  - bash: `grep -rnF "$(grep -oE 'sha256:[0-9a-f]{64}' infra/docker-compose.yml)" backend/`

  Se o compose deixar de ter digest, os dois falham de forma visível (o PowerShell recusa o padrão vazio; o `grep` com padrão vazio lista todas as linhas). Procura-se o digest completo e não o prefixo `@sha256:4a43` porque o caso `digest too short` do `backend/internal/dbtest/dbtest_test.go` usa `@sha256:4a43e3` de propósito (6 hex, não fixa imagem nenhuma): é a única ocorrência do prefixo e é aceite.
- [ ] **C11.** Depois dos testes, `docker ps -a --filter label=org.testcontainers=true` está vazio.
- [ ] **C12.** `backend/go.mod` tem as diretas com versões explícitas, a linha `tool` intacta e nenhum `replace`.
- [ ] **C13.** `api/openapi.yaml` tem o `/readyz` com 200 e 503.
- [ ] **C14.** N1 resolvido no `dependabot.yml`, com o motivo na revisão `0004`.
- [ ] **C15.** `backend/README.md`, `db/migrations/README.md`, `CLAUDE.md` e `infra/.env.example` atualizados; o gitleaks local (comando do `CLAUDE.md`) sem achados.
- [ ] **C16.** Limites num só sítio: `MaxRadiusM = 100_000`, `MaxResults = 50` e `DefaultResults = 20` só existem em `places.go`. Fora dos testes e do `PlacesNear`, nada chama o `PlacesWithinRadius`: `Get-ChildItem backend -Recurse -Filter *.go | Select-String 'PlacesWithinRadius\('` só mostra o código gerado, o `places.go` e os testes.

---

## 9. Alternativas descartadas

| Alternativa | Porque não |
|---|---|
| **golang-migrate** | Sem transação automática por migração: uma falha deixa o estado `dirty` e exige `force`. Up e Down em ficheiros separados. O CLI precisa de build tags para os drivers. A imagem oficial `migrate/migrate` era cómoda no Docker, mas os testes precisavam da biblioteca na mesma |
| **tern** (do autor do pgx) | Bom e nativo do pgx, mas menos conhecido e com templates que não fazem falta. O `produto.md` já apontava goose ou golang-migrate |
| **Atlas** | Declarativo, com mais conceitos e funcionalidades pagas. Demasiado para uma tabela |
| **dbmate** | Mais um binário para gerir, sem ganho sobre o goose |
| **CLI do goose como `tool`** | Puxa drivers de 8 bases de dados para o `go.mod` e para os alertas (1.1) |
| **Migrar no arranque da API** | Corridas entre réplicas, arranque lento, a API com DDL (1.1) |
| **`go:embed` das migrações** | Não chega a `db/migrations/` (fora do módulo). Mudar a pasta mexia na estrutura fixada no `CLAUDE.md` |
| **Coluna `geography(Point, 4326)`** | Também funciona e é mais simples para raios. Descartada porque tiles, caixa do mapa e isócronas trabalham em `geometry` (D2) |
| **`geometry` + `ST_DWithin` em graus** | Dá elipses e não círculos; erro de ~25 % a leste/oeste no Norte |
| **SRID projetado (PT-TM06, EPSG:3763)** | Metros e cálculo plano rápido, mas só para o continente. O esquema não tem restrição geográfica (P4) e a Fase 3 (viagens) sai de Portugal |
| **`PointZ` ou coluna de altitude já** | O terreno 3D vem do DEM do mapa (1.10); acrescentar `elevation_m` mais tarde é uma migração instantânea |
| **GiST sobre `geom` (sem expressão)** | Não serve para a condição em `geography`; seq scan. Entra quando o #7 precisar da caixa do mapa |
| **Limitar no SQL com `LEAST(...)`** | Esconde erros de quem chama e duplica os limites; validam-se em Go (1.3) |
| **Ordenar com KNN (`<->`)** | Útil para "os N mais perto" sem raio. Com raio e `LIMIT`, o `ORDER BY distance_m` sobre o resultado filtrado chega |
| **Endpoint de sítios neste issue** | Ainda não há quem o use, e a forma (onde vão as coordenadas) precisa de uma decisão própria (secção 11) |
| **sqlc como `tool` no `go.mod`** | Árvore de dependências enorme (parsers, wasm, cgo) no `go.sum` e nos alertas. A imagem oficial por digest faz o mesmo |
| **Tipos de geometria em Go** (`go-geom`, `pgx-geom`) | Mais uma dependência; os *casts* para `float8` chegam |
| **`services:` no CI** | Terceira cópia do digest, que o Dependabot não atualiza, e dois caminhos de código nos testes. Fica como plano B (D5) |
| **Ryuk ligado** | Imagem sem digest com o socket do Docker; falha muitas vezes em rede a partir de containers (1.7) |
| **Montar o repo inteiro no container** | Expunha o `infra/.env` ao código dos testes |
| **Job `integration` separado** | Novo check obrigatório e mudança no ruleset, sem ganho hoje |
| **Saltar os testes sem Docker** | Um CI mal configurado ficava verde sem os testes terem corrido |
| **`/readyz` a verificar a versão das migrações** | Mistura readiness com regras de deploy; fica para quando houver deploy |
| **Password em `PGPASSWORD` separada do URL** | Evitava duplicar a password no `.env`, mas o `docker run --env-file` não interpola e o Compose usa `POSTGRES_PASSWORD`. Resolve-se no 0.3b, com o compose a montar o URL |

---

## 10. ADR 0003

Decisão final em [`docs/adr/0003-ferramenta-de-migracoes.md`](../adr/0003-ferramenta-de-migracoes.md): **"Ferramenta de migrações SQL: goose"**, estado **Aceite** (7 dez 2026).
Em resumo: goose v3 como biblioteca num `backend/cmd/migrate`, uma transação por migração e nunca no arranque da API. O contexto, as alternativas e as consequências estão só no ADR.

---

## 11. Para issues seguintes (não fazer agora)

- **#6 (worker + ingestão):**
  - escolhe a fonte de dados (licença e atribuição incluídas);
  - acrescenta numa migração `source` e `source_id`, com `UNIQUE (source, source_id)` para os upserts;
  - acrescenta categoria e timestamps;
  - os dados são só do continente (P4), regra da ingestão e não do esquema;
  - exporta as migrações do River para o goose.
- **Lacuna: falta uma issue para o endpoint de sítios**, que é **necessário antes do #7** (o mapa da Fase 0 precisa de sítios reais). O #4 continua sem endpoint (D9). A issue nova tem de decidir:
  - **Onde vão as coordenadas.** Foi pedido como `GET /places`, mas um `GET` com `lat`/`lon` na query string põe a localização no URL (logs do Caddy, histórico do browser), contra a regra do `CLAUDE.md` se o centro for o utilizador. Opções: `POST /places/search` com as coordenadas no corpo, ou um `GET` só quando o centro não é pessoal (por exemplo, um sítio escolhido por ID). Decide-se nessa issue, não aqui.
  - **Conversão de km para metros** e chamada ao `PlacesNear` (os limites do produto já estão lá).
  - **Rate limit**, formato JSON de erro e o contrato no `api/openapi.yaml`.
- **#7 (mapa 3D):**
  - os tiles de terreno (DEM) são do frontend e da `infra/`; a base de dados não muda (1.10);
  - o `CREATE INDEX ... USING gist (geom)` e a query por caixa entram aqui, se o mapa precisar (P3).
- **Polígonos e linhas** (P1): tabela ou coluna nova, por migração, quando o produto os mostrar.
- **0.3b (API no compose):** `DATABASE_URL` montado no compose a partir das variáveis (e a linha sai do `.env`); imagem do migrate com a pasta `db/migrations/`; `depends_on: db: condition: service_healthy`; o healthcheck do container usa o `/healthz` e não o `/readyz`.
- **CI v2 / 0.5b:** `sqlc diff` como check (D8).
- **Antes de produção:** roles separados (dono do esquema para o migrate; a API só com `SELECT/INSERT/UPDATE/DELETE`), `sslmode=verify-full`, e o `/readyz` fechado ao público no Caddy.
- **Nota: pontos da revisão de segurança do #4 que ficam para depois** (aceites pelo David a 7 dez 2026):
  - **I1/I2, issue com bloqueio de release antes de produção:** roles separados (o migrate como dono do esquema, a API só com DML) e `sslmode=verify-full` no `DATABASE_URL`. Nenhum deploy de produção sem esta issue fechada.
  - **I4, na issue do endpoint de sítios:** `statement_timeout` no Postgres e um contexto com timeout no handler, para uma query lenta não prender ligações do pool.
  - **I3, quando houver deploy:** o `migrate down` é destrutivo (o Down do `00002` faz `DROP TABLE places`), por isso fica fora do pipeline e só à mão; e ativar o lock de sessão do goose, para dois `migrate up` em paralelo não aplicarem a mesma migração.
  - **I5, antes de produção:** logs de queries do Postgres desligados, ou sem os valores dos parâmetros, porque os parâmetros da query por raio podem ser a localização do utilizador.
- **Contexto futuro, só registado (#8):** o serviço de IA pode vir a usar RAG com pgvector na mesma base de dados. Hoje a imagem `postgis/postgis` está fixada por digest no compose e é a mesma que os testcontainers usam. Mudar para uma imagem com pgvector obrigaria a rever:
  - o digest;
  - a regra do Dependabot (`docker-compose`, com o `ignore` de majors);
  - a regex do `dbtest`, que hoje procura `postgis/postgis`;
  - os testes.

  **No #4 não se implementa nem se prepara nada disto.**

---

## Decisões (aprovadas a 7 dez 2026)

1. **D1.** goose como biblioteca num `cmd/migrate`, com o ADR 0003.
2. **D2.** `geometry(Point, 4326)` + índice sobre `(geom::geography)`.
3. **D3.** Migrações num passo à parte, nunca no arranque da API.
4. **D4.** `DATABASE_URL` obrigatória e pool sem ligar no arranque.
5. **D5.** CI com testcontainers no job `go`; `services:` como plano B se a rede falhar.
6. **D6.** Ryuk desligado, com a limpeza à mão no PC.
7. **D7.** Build tag `integration` e socket só nesse comando, com o risco da secção 5 (EoP) aceite.
8. **D8.** `sqlc diff` no CI fica para o CI v2.
9. **D9.** Sem endpoint HTTP de sítios neste issue (a lacuna está registada na secção 11).
10. **D10.** Um PR.
11. **D11.** `TODO(human)` = a query por raio.

## Perguntas de produto decididas (7 dez 2026)

- **P1. Um sítio é um ponto, por agora.** Os polígonos entram mais tarde, por migração.
- **P2. Raio máximo de 100 km; no máximo 50 resultados, 20 por defeito.** Validado no `PlacesNear` (1.3), com testes (secção 6) e os critérios C2 e C16.
- **P3. A Fase 0 usa raio à volta de um ponto.** A caixa do mapa entra quando o #7 precisar dela.
- **P4. Sem restrição geográfica no esquema.** Os dados do #6 são só do continente.
