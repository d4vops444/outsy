# 0003. Ferramenta de migrações SQL: goose

- Estado: Aceite
- Data: 2026-12-07
- Decisor: David Correia

## Contexto

O `produto.md` (secção 10) deixou "goose ou golang-migrate" em aberto. O issue #4 traz as
primeiras migrações (PostGIS e a tabela `places`), e a ferramenta escolhida fixa o formato
dos ficheiros. As migrações vivem em `db/migrations/`, fora do módulo Go (`backend/`), e
têm de ser lidas por três consumidores: o sqlc (esquema), os testes de integração
(testcontainers) e, no #6, coexistir com as migrações do River. O Go corre em Docker no PC
do David (Smart App Control), por isso cada ferramenta extra é mais uma imagem ou mais um
módulo no `go.mod` para fixar e manter. Plano completo: `docs/plans/4-migracoes-places.md`
(secções 1.1 e 9).

## Decisão

goose v3 (`github.com/pressly/goose/v3`), usado como **biblioteca** e não como CLI:

- Um binário `backend/cmd/migrate` com `up`, `down` (um passo) e `status`. Lê
  `DATABASE_URL` (obrigatória) e `MIGRATIONS_DIR` (por defeito `../db/migrations`) e usa
  `goose.NewProvider(goose.DialectPostgres, db, os.DirFS(dir))` com o driver
  `database/sql` do pgx (`stdlib.OpenDB`).
- Os testes de integração aplicam as mesmas migrações com o mesmo `goose.NewProvider`.
- Ficheiros `db/migrations/NNNNN_nome.sql` (5 dígitos, sequenciais), cada um com uma
  secção `-- +goose Up` e outra `-- +goose Down`.
- Cada migração corre numa transação.
- A API não migra no arranque: `migrate up` é um passo próprio, à mão em dev e no deploy.

## Alternativas consideradas

- golang-migrate: não envolve cada migração numa transação; uma falha a meio deixa a
  versão marcada como `dirty` e obriga a um `force` manual. Up e Down vivem em ficheiros
  separados, e o CLI escolhe os drivers por build tags.
- tern (do autor do pgx): nativo do pgx, mas menos conhecido e com templates que não
  fazem falta.
- Atlas: modelo declarativo, com mais conceitos e funcionalidades pagas. Demasiado para
  o tamanho atual do esquema.
- dbmate: mais um binário para gerir, sem ganho sobre o goose.
- CLI do goose como `tool` no `go.mod`: importa drivers de MySQL, SQLite, MSSQL,
  ClickHouse e outros, que encheriam o `go.sum` e os alertas do Dependabot com módulos que
  nunca usamos. A biblioteca só puxa o pacote principal; o driver é o pgx, que já entra
  por causa da API.
- Migrar no arranque da API: várias réplicas tentariam migrar ao mesmo tempo, uma
  migração lenta atrasaria o readiness, e a API precisaria de permissões de DDL.

## Consequências

- Uma dependência direta nova (`github.com/pressly/goose/v3`), coberta pelo govulncheck
  porque é alcançável a partir do `cmd/migrate`.
- Uma migração que falhe faz rollback e a base de dados fica como estava. Instruções que
  não podem correr numa transação (por exemplo, `CREATE INDEX CONCURRENTLY`) precisam da
  anotação `-- +goose NO TRANSACTION`, e essa migração perde a garantia.
- Up e Down no mesmo ficheiro revêem-se juntos no PR; um teste de ida e volta
  (`Up` → `DownTo(0)` → `Up`) impede que a secção Down apodreça.
- O sqlc lê os mesmos ficheiros e ignora a secção Down.
- As migrações do River (#6) podem ser exportadas como SQL (`river migrate-get`) para
  ficheiros goose em `db/migrations/`.
- A pasta `db/migrations/` tem de acompanhar o binário do migrate: o `go:embed` não chega
  lá, porque está fora do módulo. A imagem Docker do 0.3b tem de a copiar.
- Quem corre `migrate up` precisa de permissões de DDL (e de criar a extensão PostGIS).
  Antes de produção, o migrate e a API passam a usar roles diferentes.
- Rever se as migrações passarem a precisar de lógica em Go, de um modelo declarativo, ou
  se a numeração sequencial começar a dar conflitos entre branches.
