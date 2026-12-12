# Revisão de segurança: #33 seed de desenvolvimento e scope `db/seeds/`

- **Branch:** `chore/33-dev-seed` (diff não commitado)
- **Âmbito:** `.claude/hooks/scopes.json` (foco), `db/seeds/dev_places.sql` (novo), `backend/internal/seedtest/seed_integration_test.go` (novo), `CLAUDE.md`, `backend/README.md`, `docs/plans/25-places-search.md` (1 linha)
- **Revisor:** agente `security-reviewer`
- **Data:** 2026-12-11

## Veredicto

**Aprovado.** Não há achados críticos nem altos.

- A mudança ao `scopes.json` é **exatamente** `"db/seeds/"` no `write` do `backend-dev`, e mais nada (secção abaixo, linha a linha).
- Nada executa `db/seeds/` automaticamente, exceto o teste `seedtest`, que o corre num container descartável (inclui o CI). Não há caminho automático para a base de dados do David nem para produção.
- O risco de alargar o scope é desprezável **em termos de capacidade**: o `backend-dev` já escreve em `backend/` (testes Go que correm com o socket do Docker) e tem `bash: "any"`. O que merece atenção é um problema anterior a este PR (S1): para agentes com `bash: "any"`, o `scopes.json` não é uma fronteira.

Não bloqueia o merge, mas recomendo corrigir S3 (uma frase errada na documentação) antes de fechar o PR.

## O que foi verificado e como

- **Lido pelo revisor:** `git diff` e `git status` completos, `scopes.json` inteiro, `scope_guard.mjs` inteiro, `.claude/settings.json`, `.claude/agents/backend-dev.md`, `db/seeds/dev_places.sql`, `seed_integration_test.go`, `dbtest.go`, `00002_create_places.sql`, `sqlc.yaml`, `.github/workflows/ci.yml`, `infra/docker-compose.yml`, plano `25-places-search.md` (secções do seed). Procura de `seed` em todo o repo (fora de `docs/plans`, `docs/adr`, `.git`).
- **Executado:** `git diff --stat`, `git diff --check` (vazio: sem erros de espaços nem de fim de linha), `git diff --word-diff` sobre `CLAUDE.md` e `backend/README.md`.
- **Não executado:**
  - `gitleaks`: não está instalado no ambiente do revisor (`command not found`) e o Bash do revisor não corre Docker. O CI corre-o sobre o histórico; falta correr o comando do `CLAUDE.md` localmente.
  - Os testes de integração (precisam de Docker): o revisor não confirmou que passam, nem correu o seed.
  - `govulncheck`, `osv-scanner`: `go.mod` e `go.sum` não mudam neste diff, por isso não há dependências novas.
- **Não lido:** `infra/.env.example` (ficheiro de segredos para o hook).

## Confirmação linha a linha do `scopes.json`

| Verificação | Resultado |
|---|---|
| Ficheiros alterados em `.claude/` | Só `scopes.json` (`git status`). `scope_guard.mjs`, `settings.json` e `agents/` intactos |
| Tamanho da mudança | 1 inserção e 1 remoção (`git diff --stat`), um só hunk `@@ -6,7 +6,7 @@` |
| Linha antiga (`:9`) | `"write": ["backend/", "db/migrations/", "api/"],` |
| Linha nova (`:9`) | `"write": ["backend/", "db/migrations/", "db/seeds/", "api/"],` |
| Diferença | Só o elemento `"db/seeds/"`, com barra final (a forma que o `inScope` trata como pasta, `scope_guard.mjs:77`) |
| Outros campos do `backend-dev` | `read` (`:8`) e `bash: "any"` (`:10`) sem alteração |
| Outros 6 agentes | Sem hunk: iguais ao `HEAD` |
| Modo do ficheiro, fins de linha, espaços | `index 2a95dc7..1b95d1d 100644` (modo igual); `git diff --check` limpo; sem reescrita do ficheiro todo (seria visível como hunk grande) |
| JSON válido | Lido por inteiro: vírgulas e parênteses certos |

**Conclusão:** a mudança é a prevista em D9 e A1 do plano (`25-places-search.md:218`, `:497`).

### O que o `backend-dev` passa a poder escrever

- **Com as ferramentas Edit/Write:** qualquer ficheiro, de qualquer tipo, em qualquer profundidade, sob `db/seeds/`. Não só `.sql`.
- **Não passa a poder:** nada fora dessa pasta. O `inScope` compara por prefixo com a barra final: `db/seeds-evil/x` não coincide (`scope_guard.mjs:77`). Os caminhos são resolvidos com `realpath` (`:40-54`), por isso um link simbólico para fora do scope é avaliado pelo destino.
- **O `read` não muda:** `db/` já estava lá.

### Alguma coisa executa `db/seeds/` sozinha?

| Candidato | Resultado | Prova |
|---|---|---|
| goose / `cmd/migrate` | Não | `MIGRATIONS_DIR` por defeito `../db/migrations` (`migrate/main.go:50`); `dbtest` usa `os.DirFS(.../db/migrations)` (`dbtest.go:144`) |
| sqlc | Não | `sqlc.yaml:4` `schema: ../db/migrations` |
| API | Não | Nenhuma referência a `seeds` em código não-teste de `backend/` |
| Docker Compose | Não | O serviço `db` só monta o volume `pgdata` (`docker-compose.yml:13-14`); sem `docker-entrypoint-initdb.d` |
| CI (workflow) | Não diretamente | `ci.yml` não referencia `db/`; mas corre `go test -tags integration ./...` (`:60`), que inclui o `seedtest` (ver S3) |
| Testes | **Sim, só o `seedtest`** | Lê `db/seeds/dev_places.sql` por um caminho fixo (`seed_integration_test.go:71`) e corre-o num PostGIS descartável com password aleatória |

### Caminho para dados maliciosos chegarem a produção

- **Automático:** não existe. O seed só toca na base de dados do container `db` local quando o David corre à mão o comando documentado (`docker compose -f infra/docker-compose.yml exec -T db ...` está fixo no serviço local).
- **Manual, por erro ou engano:** existe, ver S4 (o seed corrido contra uma base de produção vazia) e S2 (um seed adulterado que o David corre sem reparar).
- **Pelo CI:** o SQL do seed corre num Postgres descartável do job. Quem controla um PR já controla o código Go dos testes, que tem o socket do Docker (S2 do 0004), logo o SQL não acrescenta poder.

## Threat model (STRIDE) da mudança

| Ameaça | Estado |
|---|---|
| Spoofing | Sem auth envolvida. O teste usa o container com password aleatória (`dbtest.go:70`) |
| Tampering | Um seed adulterado é SQL executado como superuser na base local (S2). A guarda está dentro do próprio ficheiro, por isso não protege contra quem o edita |
| Repudiation | O seed vai por PR, com o diff visível. O scope do `backend-dev` foi alargado por decisão registada (D9) |
| Information disclosure | Sem dados pessoais: nomes `[dev] ...` e coordenadas de centros de cidades (Braga, Guimarães, Porto, Lisboa) e uma grelha. Nada de casas nem de utilizadores. Nenhuma coordenada vai para logs ou URLs |
| Denial of service | `LOCK TABLE` sem `lock_timeout` (N1). Só ferramenta de dev |
| Elevation of privilege | O `scopes.json` não limita um agente com `bash: "any"` (S1). Esta mudança não altera isso |

## Estado dos achados

| Id | Tema | Gravidade | Estado |
|---|---|---|---|
| S1 | `scopes.json` não é fronteira para agentes com `bash: "any"` (anterior a este PR) | Média | Novo, aceitar com decisão do David |
| S2 | Um seed adulterado corre como superuser; os testes não detetam efeitos fora das linhas | Baixa | Novo |
| S3 | Afirmação falsa: "nada corre o seed, nem o CI" | Baixa | Novo, corrigir antes do merge |
| S4 | Proteção contra produção depende de convenção; `[dev]` é só um prefixo de nome | Baixa | Novo |
| N1 | `LOCK TABLE` sem `lock_timeout` | Info | Novo |
| N2 | `backend-dev.md:22` ainda lista o scope antigo | Info | Novo |
| N3 | "Mesmo sem ON_ERROR_STOP a guarda aguenta" não está testado | Info | Novo |

### S1: o `scopes.json` não limita a escrita de agentes com `bash: "any"`. Média, anterior a este PR

- **Prova:** `scope_guard.mjs:82-86`: com `scope.bash === "any"`, o `checkBash` só bloqueia comandos que mencionam ficheiros de segredos e deixa passar o resto. As listas `write` só valem para as ferramentas Edit, Write, MultiEdit e NotebookEdit (`:21`, `:125-129`). O `backend-dev` tem `"bash": "any"` (`scopes.json:10`); o mesmo vale para `web-dev`, `ai-dev` e `infra-ci`.
- **Cenário de ataque:** um texto malicioso num ficheiro que o agente lê (por exemplo um comentário num issue ou numa dependência) faz o `backend-dev` correr `printf '...' > .claude/hooks/scopes.json` ou escrever em `.github/workflows/ci.yml`. Nenhum hook o impede. Depois do alargamento do scope, o resultado prático é o mesmo que antes: o `"db/seeds/"` não dá nada que o Bash já não desse.
- **Consequência para esta revisão:** o plano chama ao `scopes.json` "a fronteira de segurança dos agentes" (`25-places-search.md:223`). Para os agentes com Bash livre é uma barreira contra erros, não contra um agente comprometido. O risco real de `db/seeds/` é por isso igual ao do resto do repo: o que protege é a revisão do diff pelo David.
- **Correção (decisão do David, fora deste PR):**
  1. Registar isto como limitação conhecida no `docs/security/README.md`, para ninguém contar com o scope como garantia.
  2. Se quiserem uma fronteira a sério: tirar o `bash: "any"` aos agentes e dar-lhes uma lista (como o `code-reviewer`), ou correr o `backend-dev` em container sem montar `.claude/` nem `.github/`.
  3. Rever sempre à mão os diffs de `.claude/`, `.github/`, `infra/` e `db/` (a regra N2 do 0004).
- **Como testar:** com a sessão do `backend-dev`, pedir `echo teste > .claude/hooks/ficheiro-de-teste` (e apagar depois): se não for bloqueado, S1 mantém-se.

### S2: um seed adulterado corre como superuser e os testes só vigiam as linhas. Baixa

- **Prova:** o utilizador `outsy` é o dono do container `db` e superuser (`docker-compose.yml:8-10`). O comando documentado corre o ficheiro inteiro (`dev_places.sql`, via `psql`). O teste `TestSeedInsertsTheExpectedRows` (`seed_integration_test.go:145-169`) falha se aparecerem linhas a mais ou com outro nome, o que é um bom detetor de dados adulterados, mas não vê DDL, `GRANT`, funções, gatilhos nem `COPY ... PROGRAM`.
- **Cenário de ataque:** alguém (um agente comprometido, um PR de fora) acrescenta ao seed, dentro da transação, `COPY (SELECT '') TO PROGRAM 'curl ...'`. O David corre o comando documentado e o `postgres` do container executa o comando, com saída para a rede e a `POSTGRES_PASSWORD` do container no ambiente. Impacto limitado à base local (dados sintéticos, password de dev, `cap_drop: ALL`, FS só de leitura, utilizador `postgres`), por isso Baixa.
- **Correção:** (a) rever cada diff de `db/seeds/` como se fosse uma migração (acrescentar `db/seeds/` à regra de revisão manual, ao lado de `.github/`, `go.mod` e compose); (b) opcional, um teste barato que compara, antes e depois de correr o seed, `pg_roles`, `pg_proc` (não-sistema), `pg_trigger` e `pg_class`, e falha se mudarem; ou uma verificação no CI que rejeita `COPY`, `PROGRAM`, `CREATE`, `ALTER`, `DROP`, `GRANT` e `TRUNCATE` em `db/seeds/*.sql` (uma lista negra, portanto contornável: a revisão do diff continua a ser o controlo principal).
- **Como testar:** acrescentar ao seed `CREATE ROLE x;` num branch de teste e ver o teste ou a verificação falharem.

### S3: a documentação diz que nem o CI corre o seed, e corre. Baixa

- **Prova:** `dev_places.sql:5-6` ("nothing runs it automatically (not the API, not `migrate`, not the tests' databases, not CI)") e `backend/README.md:138` ("nothing runs it by itself (not the API, not `migrate`, not CI)"). O `seedtest` corre o ficheiro (`seed_integration_test.go:148`) e o CI corre `go test -tags integration ./...` (`ci.yml:60`).
- **Cenário:** quem avaliar o risco com esta frase conclui que o CI não toca no SQL. Toca, num Postgres descartável. A frase errada leva a decisões erradas (por exemplo, a dispensar a revisão de um PR que só mexe no seed).
- **Correção:** reescrever as duas frases: "Só o `internal/seedtest` o corre, num container descartável, também no CI. Nada o corre contra a base de dados de desenvolvimento."
- **Como testar:** `Select-String -Path db\seeds\dev_places.sql, backend\README.md -Pattern 'not CI'` não devolve nada.

### S4: a proteção contra produção é uma convenção. Baixa

- **Prova:** a guarda (`dev_places.sql:24-30`) só recusa quando existe uma linha real. Numa base vazia, o seed insere 2607 sítios falsos, visíveis a utilizadores. O marcador é só o prefixo `[dev] `, e os nomes do OSM (issue #6) são editáveis por qualquer pessoa, por isso um sítio real pode também chamar-se `[dev] ...`, e o comando de apagar da `README.md:151` e do `CLAUDE.md` apagá-lo.
- **Cenário:** primeiro deploy, base ainda sem o import do #6; alguém copia o comando do README para o ambiente errado. Ou a base de dev com seed é usada como ponto de partida de uma cópia.
- **Correção:** (a) acrescentar ao "Antes de produção" do plano uma verificação: `SELECT count(*) FROM places WHERE name LIKE '[dev] %'` tem de ser 0; (b) quando o #6 acrescentar colunas, marcar os sítios por uma coluna `source` e passar a guarda e o `DELETE` para ela; (c) opcional: o seed exige um sinal que só o compose de dev define (por exemplo `current_setting('outsy.env', true) = 'dev'`).
- **Como testar:** arrancar uma base nova sem o sinal de dev (se (c) for adotado) e confirmar que o seed recusa.

### N1: `LOCK TABLE` sem `lock_timeout`. Informativo

- **Prova:** `dev_places.sql:22`. Se outra transação (a API, o worker) tiver um bloqueio em conflito, o `psql` espera sem limite. Só afeta o desenvolvimento.
- **Sugestão:** `SET LOCAL lock_timeout = '5s';` antes do `LOCK`.

### N2: o prompt do agente ainda lista o scope antigo. Informativo

- **Prova:** `.claude/agents/backend-dev.md:22` diz "Escreves: `backend/`, `db/migrations/` e `api/`". O hook usa o `scopes.json` e deixa escrever em `db/seeds/`, mas o agente acha que não pode. Atualizar o texto (decisão da sessão principal, não é um ficheiro do revisor).

### N3: "a guarda aguenta sem ON_ERROR_STOP" não está testado. Informativo

- **Prova:** `dev_places.sql:13-15` afirma-o e, pela semântica do Postgres, está certo (transação abortada, `COMMIT` vira `ROLLBACK`). O teste (`seed_integration_test.go:82-92`) envia o ficheiro numa só consulta, que pára no primeiro erro, e não reproduz o comportamento do `psql`, que continua instrução a instrução. O resultado é o mesmo, o caminho é diferente. Para provar: correr uma vez à mão o seed contra uma tabela com uma linha real, sem `-v ON_ERROR_STOP=1`, e confirmar que a contagem não mudou.

## Segredos, ficheiros e containers do teste (secundário)

- **Segredos:** nenhum. A password é gerada por corrida (`dbtest.go:70`); `dbURL` é uma variável de pacote e nunca é impresso. Os erros de ligação do `pgx` não repetem a password.
- **Leitura de ficheiros:** um só, com caminho fixo e relativo ao ficheiro de código (`runtime.Caller`): `db/seeds/dev_places.sql`. Se faltar, o teste **falha** com mensagem que diz como montar a pasta (`:74`), não faz skip.
- **Containers:** um PostGIS por execução, criado e removido por `dbtest.Start` e `d.Close()` (`run()` à parte, para os `defer` correrem antes do `os.Exit`). Sem container novo nem imagem nova.
- **Isolamento:** `emptyPlaces` faz `DELETE FROM places` sem `WHERE`, mas só sobre o container descartável: o `dbtest` nunca lê uma variável de ambiente nem um `DATABASE_URL`, por isso não há como apontá-lo à base do David.
- **SQL:** as concatenações de `count` e `ids` (`:109`, `:117`) usam constantes do próprio teste, não input.
- **Etiqueta:** `//go:build integration`, por isso o `go test ./...` normal não o corre.
- **Mount do Docker:** `db/seeds` entra no comando de integração com `:ro` (`CLAUDE.md`, `backend/README.md:72`); o socket continua só nesse comando e sem `--env-file`. Nenhum dos outros comandos de Docker mudou (`--word-diff`: só `-v "...\db\seeds:/src/db/seeds:ro"` foi acrescentado).

## Seed `db/seeds/dev_places.sql`

- **Guarda e `LOCK`:** o `LOCK TABLE ... SHARE ROW EXCLUSIVE` (`:22`) vem antes da guarda (`:24-30`) e dura até ao `COMMIT`, por isso não há janela entre a verificação e o `DELETE`/`INSERT`. Os leitores (`SELECT`) não ficam bloqueados.
- **`name` nunca é `NULL`:** `00002_create_places.sql:4` (`NOT NULL`), por isso `NOT LIKE` não tem o buraco do `NULL` (que passaria a guarda).
- **Padrão `[dev] %`:** em `LIKE` do Postgres o `[` não é especial, só `%` e `_`; o prefixo é literal. Distingue maiúsculas: `[DEV] x` conta como linha real e a guarda recusa (falha para o lado seguro).
- **`DELETE` do seed:** só corre depois da guarda, que garante que só há linhas `[dev]`.
- **Sem dados pessoais nem `random()`:** nomes sintéticos, coordenadas públicas, grelha determinística em `numeric` (`:49-54`). 6 + 51 x 51 = 2607, como o comentário e o teste dizem.
- **ASCII:** o teste `TestSeedIsASCII` protege o pipe do PowerShell.
- **Sem `GRANT`, `CREATE`, `COPY` nem funções:** o ficheiro tem só `BEGIN`, `LOCK`, `DO`, `DELETE`, `INSERT` e `COMMIT`.

## `CLAUDE.md`, `backend/README.md` e plano

- **`CLAUDE.md`:** a linha de integração só ganha o mount `:ro`; a linha nova do seed usa `docker compose exec` no serviço local `db`, e o `DELETE` só toca em `[dev] %`. Nenhum segredo, nenhum `--env-file`, nenhum push.
- **`backend/README.md`:** a secção "Development data" é coerente com o ficheiro e os testes, exceto a frase de S3. O `-v ... db\seeds` fica explicado, com `:ro`.
- **`docs/plans/25-places-search.md`:** só liga a issue #33 e o nome do branch à D10. Sem relevância de segurança.

## Notas informativas

- **N4:** o item C13 do plano (`:430`) pesquisa `seeds` em `sqlc.yaml`, `cmd/migrate` e `dbtest`: continua a não devolver nada. O `seedtest` é um pacote à parte, fora dessa pesquisa.
- **N5:** o comando de seed e o de apagar assumem `-U outsy -d outsy`, enquanto o compose deixa mudar `POSTGRES_USER` e `POSTGRES_DB`. É igual aos outros comandos do `CLAUDE.md`, por isso é consistente.

## Por fechar

- **`gitleaks`** sobre o histórico (comando do `CLAUDE.md`): não corrido pelo revisor.
- **Testes de integração do `seedtest`** em Docker, e correr o seed à mão (contagem 2607, segunda corrida, guarda com uma linha real): não corridos pelo revisor.
- **David:** decidir S1 (limite do `scopes.json` com `bash: "any"`), aprovar a correção de S3 e atualizar `backend-dev.md:22` (N2).
