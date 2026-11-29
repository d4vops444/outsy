# Plano: issue #2, "0.2 Docker Compose com Postgres + PostGIS"

> Autor: architect · 29 nov 2026 · Estado: **aprovado pelo David** (29 nov 2026: PG 18 + PostGIS 3.6, porta 15432, `.env.example` pela sessão principal, healthcheck escrito pelo David)
> Branch: `chore/0.2-docker-compose` (já existe)

## Objetivo

Um comando levanta uma base de dados PostgreSQL + PostGIS local, com **healthcheck** e **volume** (o corpo do issue), pronta para a API Go do #3 e para as migrações do #4.

**Scope:** só o serviço `db` em `infra/docker-compose.yml`, o `infra/.env.example` e a documentação de como o correr.

**Fica de fora, de propósito:** Valhalla, Caddy, tiles, os serviços Go e Python, a ferramenta de migrações (#4), o CI e o Dependabot (#5), afinação do Postgres (`shm_size`, `shared_buffers`: #6, quando houver import do OSM), backups, configuração de produção, `restart:`, pgAdmin ou outra GUI, `Makefile`.

**Contrato `api/openapi.yaml`:** sem mudanças.

**ADR:** não é preciso. O Postgres + PostGIS já está fixado na stack do `CLAUDE.md` e tudo o resto aqui é configuração de desenvolvimento, fácil de reverter. As decisões ficam explicadas neste plano.

---

## 1. Decisões

### 1.1 Imagem e versão: `postgis/postgis:18-3.6`, fixada por digest

- **O quê:** `image: postgis/postgis:18-3.6@sha256:<digest>`. A variante Debian (sem `-alpine`). O infra-ci obtém o digest na implementação com `docker buildx imagetools inspect postgis/postgis:18-3.6`.
- **Porquê:**
  - É a imagem mantida pelo próprio projeto PostGIS, construída sobre a imagem oficial do Postgres. Não é uma "Docker Official Image", mas é a referência.
  - **PostgreSQL 18:** em novembro de 2026 já leva um ano de versões de correção. A versão *major* fica fixa porque mudar de major exige `pg_upgrade` ou dump/restore (em dev, `down -v`).
  - **Digest:** a tag `18-3.6` é mutável (recebe as versões 18.x novas). O digest garante que tu, o CI e o testcontainers do #4 usam exatamente os mesmos bytes. É a mesma regra das Actions fixadas por SHA. A tag fica escrita ao lado só para se perceber o que é. Quem atualiza o digest é o Dependabot (ecossistema `docker-compose`, no #5); até lá, faz-se à mão.
- **arm64:** até onde sei, o `postgis/postgis` só publica `linux/amd64` (**não confirmei**; o `imagetools inspect` mostra as plataformas). No teu PC Windows x86_64 não há problema. Num Mac M ou numa VPS ARM corria em emulação, o que conta para a escolha da VPS mais tarde.
- **Descartado:**
  - **`-alpine`:** é mais pequena, mas usa musl e as bibliotecas do PostGIS (GEOS, PROJ, GDAL) compiladas à parte. Historicamente sai mais tarde e dá menos garantias de comportamento igual ao de produção. Poupar uns MB num container de dev não compensa.
  - **Só a tag, sem digest:** é mais simples, mas um `pull` pode trazer outra imagem sem ninguém dar por isso.
  - **PostgreSQL 17:** também servia. Escolher o 18 agora evita uma migração de major daqui a pouco tempo.
  - **Construir uma imagem nossa (Dockerfile):** seria mais uma coisa para manter, sem ganho nesta fase.
- **Atenção (PG 18):** a partir do 18, a imagem guarda os dados em `/var/lib/postgresql/18/docker`, e o volume monta-se em **`/var/lib/postgresql`**, não em `/var/lib/postgresql/data` como nos tutoriais antigos.

### 1.2 Extensão PostGIS: a imagem liga-a em dev; a migração do #4 é a fonte de verdade

- **O quê:** nenhum script nosso. O script `10_postgis.sh` da imagem já corre `CREATE EXTENSION postgis` (e também `postgis_topology`, `fuzzystrmatch` e `postgis_tiger_geocoder`) na base `POSTGRES_DB`, **só na primeira vez que o volume é criado**. No #4, o backend-dev põe `CREATE EXTENSION IF NOT EXISTS postgis;` na primeira migração em `db/migrations/`.
- **Porquê:** o teste deste issue (`SELECT postgis_full_version();`) funciona logo, sem código. A migração explícita garante que o esquema não depende de um detalhe da imagem: em produção, no CI ou numa base gerida, quem cria a extensão é a migração. O `IF NOT EXISTS` torna-a inofensiva em dev.
- **Descartado:** um `infra/initdb/01-postgis.sql` nosso. Duplicaria o que a imagem já faz e poria esquema da base de dados em `infra/`, que não é do backend-dev. As extensões extra (tiger, topology) não se removem: são inofensivas em dev e removê-las exigia tapar o script da imagem.

### 1.3 Credenciais: interpolação a partir de `infra/.env`, com a password obrigatória

- **O quê:**
  - `infra/.env.example` (vai para o git) com `POSTGRES_USER=outsy`, `POSTGRES_DB=outsy`, `POSTGRES_PASSWORD=` (vazia) e `POSTGRES_HOST_PORT=15432`.
  - Tu copias o ficheiro para `infra/.env` (fica fora do git) e escolhes uma password.
  - No compose: `${POSTGRES_USER:-outsy}`, `${POSTGRES_DB:-outsy}` e `${POSTGRES_PASSWORD:?set POSTGRES_PASSWORD in infra/.env}`.
- **Porquê:**
  - **`:?` na password:** sem password definida (ou vazia), o Compose recusa-se a arrancar e diz porquê. Assim não há nenhuma password por defeito no repositório que um dia vá parar a produção.
  - **Interpolação e não `env_file:`:** o `env_file` mete todas as variáveis do ficheiro dentro do container; a interpolação mete só as que o serviço declara e permite usar a porta no `ports:`. O Compose lê o `.env` da pasta do primeiro ficheiro compose (`infra/`), mesmo com `-f infra/docker-compose.yml` corrido da raiz. **A confirmar** na implementação com `docker compose ... config`.
  - **O `.gitignore` já cobre isto:** `.env` e `.env.*` (em qualquer pasta) com a exceção `!.env.example`. Verifica-se com `git check-ignore -v infra/.env`.
  - **Autenticação:** a imagem usa `scram-sha-256` nas ligações por TCP. Nunca se usa `POSTGRES_HOST_AUTH_METHOD=trust`.
- **Descartado:** uma password fixa no compose (`:-outsy-local`). Funcionava e, presa a `127.0.0.1`, o risco real é baixo. Descartei-a porque ensina o padrão errado e o gitleaks do #5 pode acusá-la.
- **Atenção:**
  - `POSTGRES_USER`, `POSTGRES_DB` e `POSTGRES_PASSWORD` só contam **na primeira vez**, quando o volume está vazio (a `POSTGRES_HOST_PORT` é só do Compose e muda com um `up -d`). Mudar a password depois não muda nada: em dev, `down -v` e voltar a subir.
  - Uma variável com o mesmo nome definida no teu PowerShell sobrepõe-se à do `.env`.

### 1.4 Healthcheck: `pg_isready` por TCP (é o teu `TODO(human)`)

- **O quê:** um bloco `healthcheck:` que corre `pg_isready` contra `127.0.0.1`, com `interval: 5s`, `timeout: 5s`, `retries: 5` e `start_period: 30s`.
- **Porquê:**
  - O estado "running" só diz que o processo arrancou, não que o Postgres aceita ligações. Com healthcheck, o estado passa a `healthy`. É isso que vai permitir, no #3, `depends_on: db: condition: service_healthy` (a API só arranca quando a base de dados está pronta), e permite já hoje `docker compose up -d --wait`.
  - **TCP (`-h 127.0.0.1`) e não o socket:** na primeira inicialização, a imagem arranca um Postgres temporário que só ouve no socket Unix, corre os scripts (incluindo o do PostGIS) e reinicia. Pelo socket, o healthcheck podia dizer "pronto" durante essa fase. Por TCP só diz quando o servidor final está de pé.
  - **`start_period: 30s`:** a primeira inicialização (initdb + extensões) demora uns segundos, e as falhas dentro deste período não contam.
- **Descartado:**
  - **`psql -c 'SELECT 1'`:** mais pesado e precisa de password.
  - **`start_interval`:** acelera a deteção durante o arranque, mas é mais uma opção para aprender sem ganho real aqui.

### 1.5 Volume com nome (`pgdata`) e não bind mount

- **O quê:** `volumes: [pgdata:/var/lib/postgresql]` e `volumes: { pgdata: {} }` no fim.
- **Porquê:** no Windows, um bind mount de uma pasta NTFS para dentro de um container Linux atravessa a fronteira Windows/WSL2: é muito mais lento e não deixa o Postgres fazer `chown`/`chmod 0700` na pasta de dados (o initdb falha ou queixa-se). Um volume com nome vive dentro da VM do WSL2, em ext4: é rápido e as permissões funcionam. Sobrevive a `down` e só se apaga com `down -v`.
- **Descartado:** bind mount para `./data/` (o `.gitignore` até o cobria). É útil para ver os ficheiros, mas aqui não precisas disso.

### 1.6 Porta: `127.0.0.1:15432 -> 5432`

- **O quê:** `ports: ["127.0.0.1:${POSTGRES_HOST_PORT:-15432}:5432"]`.
- **Porquê:**
  - **`127.0.0.1`:** sem o IP, o Docker publica em `0.0.0.0`, ou seja, em todas as interfaces, e a base de dados fica acessível a quem estiver na mesma rede (num café, por exemplo). Com o IP, só o teu PC lhe chega.
  - **Porquê expor a porta:** a API do #3 corre no anfitrião (`go run`) e liga-se por aqui, tal como o `psql` ou o DBeaver.
  - **15432 e não 5432:** se tiveres (ou um dia instalares) um Postgres no Windows, o 5432 choca ou, pior, ligas-te à base de dados errada sem dares por isso.
  - **Nem 5433 nem 55432:** o 5433 é o que costuma ficar com uma segunda instalação local. O 55432 cai na gama dinâmica do Windows (49152–65535), onde o Hyper-V/WSL reserva blocos de portas e o bind falha com "access forbidden".
  - Se o 15432 estiver ocupado, mudas `POSTGRES_HOST_PORT` no teu `.env`.
- **Descartado:** não publicar porta nenhuma (só `docker compose exec`). É mais fechado, mas obrigava a API a correr num container já no #3.

### 1.7 Hardening: o que se aplica a uma imagem que não é nossa

As regras do `CLAUDE.md` para containers ("imagem mínima, não-root, FS só de leitura"), uma a uma:

| Regra | Aplica-se? | Como |
|---|---|---|
| Não-root | **Sim** | `user: postgres`. Sem isto, o entrypoint arranca como root, faz `chown` e depois desce para `postgres` com o `gosu`. Com um volume com nome novo, o Docker copia para o volume a pasta da imagem, que já pertence ao `postgres`, por isso o `chown` não faz falta |
| FS só de leitura | **Sim** | `read_only: true` e `tmpfs:` em `/var/run/postgresql` (socket e ficheiro de lock) e em `/tmp`. Os dados estão no volume, que continua gravável |
| Sem escalada | **Sim** | `security_opt: ["no-new-privileges:true"]` |
| Capabilities | **Sim** | `cap_drop: [ALL]`. Como não arranca como root, não precisa de `CHOWN`, `SETUID` nem `SETGID` |
| Imagem mínima | **Não, e não se finge** | A imagem do PostGIS tem centenas de MB (Debian, GEOS, PROJ, GDAL). Não há variante distroless. A regra aplica-se às imagens que **nós** construímos (Go no #3, Python no #8) |

- **Honestidade:** **não testei** esta combinação com o PG 18. O infra-ci testa com `down -v` + `up`. Se alguma linha partir o arranque, tira-se **só essa**, com um comentário `# shortcut: <o que parte>, <quando rever>`, e regista-se no relatório. Não se adia o bloco todo.
- **Descartado:** adiar o hardening para "quando houver produção". É um container de dev, mas é aqui que aprendes o padrão, e o mesmo compose vai servir de base à VPS.

### 1.8 Forma do ficheiro

- **`name: outsy` no topo:** sem isto, o nome do projeto vem da pasta (`infra`), e os recursos ficam `infra-db-1` e `infra_pgdata`, um nome genérico que pode chocar com outro projeto teu que também tenha uma pasta `infra`.
- **Sem `version:`:** está obsoleta na Compose Specification e o Compose v2 avisa ("the attribute `version` is obsolete").
- **Nome do ficheiro `docker-compose.yml`** (e não `compose.yaml`): é o que o issue e o `CLAUDE.md` já referem.
- **Serviço `db`:** é o hostname que os outros containers vão usar (`db:5432`).
- **Sem `container_name`:** os nomes automáticos chegam.

### 1.9 Windows

- **Sem scripts `.sh` neste plano**, por isso não há risco de CRLF. O `.gitattributes` já força LF (`* text=auto eol=lf`) para quando houver.
- **Cria o `.env` com `Copy-Item`** e não com `echo ... > .env`: no Windows PowerShell 5.1, o `>` escreve em UTF-16 e o Compose não o lê.
- **Docker Desktop com motor WSL2 e containers Linux** (o normal).

---

## 2. Forma esperada do compose (referência para o infra-ci e para a revisão)

```yaml
name: outsy

services:
  db:
    image: postgis/postgis:18-3.6@sha256:<digest>
    user: postgres
    environment:
      POSTGRES_USER: ${POSTGRES_USER:-outsy}
      POSTGRES_DB: ${POSTGRES_DB:-outsy}
      POSTGRES_PASSWORD: ${POSTGRES_PASSWORD:?set POSTGRES_PASSWORD in infra/.env (copy infra/.env.example)}
    ports:
      - "127.0.0.1:${POSTGRES_HOST_PORT:-15432}:5432"
    volumes:
      - pgdata:/var/lib/postgresql
    read_only: true
    tmpfs:
      - /var/run/postgresql
      - /tmp
    security_opt:
      - no-new-privileges:true
    cap_drop:
      - ALL
    # TODO(human): healthcheck, see docs/plans/2-docker-compose-postgis.md (1.4)

volumes:
  pgdata:
```

### O teu `TODO(human)`: o bloco `healthcheck:`

O infra-ci deixa o resto pronto e só este bloco para ti. Requisitos:

1. Usa `CMD-SHELL` e `pg_isready`, ligado por **TCP** a `127.0.0.1`.
2. O utilizador e a base de dados vêm das variáveis **de dentro do container**. Pista: no compose, `$VAR` é interpolado pelo Compose no teu PC; para o shell do container a ver, escreve-se `$$VAR`.
3. Os tempos da secção 1.4.
4. Feito quando `docker compose ... up -d --wait` termina sem erro e o `ps` mostra `(healthy)`.

<details><summary>Solução de referência (para a revisão; não espreites antes de tentar)</summary>

```yaml
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -h 127.0.0.1 -U $${POSTGRES_USER} -d $${POSTGRES_DB}"]
      interval: 5s
      timeout: 5s
      retries: 5
      start_period: 30s
```
</details>

---

## 3. Ficheiros e donos

| # | Ficheiro | Dono | Nota |
|---|---|---|---|
| 1 | `docs/plans/2-docker-compose-postgis.md` | architect | Este plano |
| 2 | `infra/docker-compose.yml` | infra-ci (+ tu, no `healthcheck:`) | Secção 2. Tu só editas depois de o infra-ci terminar, por isso nunca há dois donos ao mesmo tempo |
| 3 | `infra/README.md` | infra-ci | Troca o placeholder por: o que sobe, como copiar o `.env` e os comandos `up`/`ps`/`down`/`down -v` |
| 4 | `infra/.env.example` | **sessão principal** | Ver o achado abaixo |
| 5 | `CLAUDE.md`, secção "Comandos" | sessão principal | Acrescentar `up -d --wait`, `ps`, o `psql` por `exec` e `down -v` (apaga os dados) |
| 6 | `README.md`, "Getting started" | sessão principal | O plano #1 prometeu esta secção para o #2. Três linhas: pré-requisito Docker, `Copy-Item`, `up -d --wait`, e link para `infra/README.md` |

**Achado no scope guard:** o `scope_guard.mjs` trata **`.env.example` como segredo**. O padrão `/^\.env\..+$/i` apanha o nome do ficheiro, e o `SECRET_IN_COMMAND` apanha-o no Bash. Por isso **nenhum agente o pode ler nem escrever**, incluindo o infra-ci e o code-reviewer. Proposta para este issue: a sessão principal escreve o ficheiro (são 5 linhas sem segredos) e o code-reviewer vê-o pelo `git diff`, que não é bloqueado. **Não se mexe no `scopes.json` nem no hook neste PR.** Ver a pergunta 2.

**Depois da implementação:** o code-reviewer revê o diff, incluindo o teu healthcheck. O security-reviewer não é obrigatório (sem auth, dados nem endpoints), mas uma passagem rápida pelo hardening (1.7) e pela porta (1.6) vale a pena, porque é o primeiro container do projeto.

---

## 4. Riscos de segurança (STRIDE rápido)

| Ameaça | Risco | Mitigação |
|---|---|---|
| **S**poofing | Password fraca ou por defeito | Password obrigatória (`:?`), sem defeito no repo; `scram-sha-256`; porta só em `127.0.0.1` |
| **T**ampering | Imagem trocada no registry (supply chain) | Digest fixado; atualizações só por PR (Dependabot, #5) |
| **R**epudiation | Não se aplica (dev local) | — |
| **I**nformation disclosure | Base de dados exposta na rede; `.env` no git | Bind a `127.0.0.1`; `.gitignore` já cobre `.env` (verificar com `git check-ignore`). **Para mais tarde:** o Postgres não regista queries por defeito (`log_statement=none`); não ligar isso quando houver localizações na base de dados |
| **D**enial of service | Não se aplica (dev local) | — |
| **E**levation of privilege | Fuga do container | `user: postgres`, `cap_drop: ALL`, `no-new-privileges`, `read_only` |

---

## 5. Critérios de aceitação

- [ ] `docker compose -f infra/docker-compose.yml config --quiet` passa (com o `.env`) e falha com uma mensagem clara sem `POSTGRES_PASSWORD`.
- [ ] `up -d --wait` termina e o `ps` mostra `(healthy)`.
- [ ] `SELECT postgis_full_version();` devolve a versão 3.6.
- [ ] O container corre como `postgres` (uid 999) e escrever fora do volume dá "Read-only file system".
- [ ] A porta só está publicada em `127.0.0.1`.
- [ ] Os dados sobrevivem a `down` + `up` e desaparecem com `down -v`.
- [ ] `infra/.env` está ignorado pelo git; não há `version:` no compose.

---

## 6. Como testar à mão (PowerShell, na raiz do repo)

```powershell
# 0. Preparar (uma vez). Escolhe uma password só para isto, não reutilizes uma tua.
Copy-Item infra/.env.example infra/.env
notepad infra/.env
git check-ignore -v infra/.env          # tem de mostrar a regra do .gitignore

# 1. Validar e levantar
docker compose -f infra/docker-compose.yml config --quiet
docker compose -f infra/docker-compose.yml up -d --wait
docker compose -f infra/docker-compose.yml ps              # STATUS: Up ... (healthy)

# 2. PostGIS
docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -c "SELECT postgis_full_version();"

# 3. Hardening e porta
docker compose -f infra/docker-compose.yml exec db id      # uid=999(postgres)
docker compose -f infra/docker-compose.yml exec db touch /etc/x    # tem de falhar: Read-only file system
docker compose -f infra/docker-compose.yml port db 5432    # 127.0.0.1:15432

# 4. Persistência: o volume sobrevive a down, mas não a down -v
docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -c "CREATE TABLE t (id int);"
docker compose -f infra/docker-compose.yml down
docker compose -f infra/docker-compose.yml up -d --wait
docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -c "\dt"     # a tabela t ainda existe
docker compose -f infra/docker-compose.yml down -v         # apaga o volume e os dados
```

Se o `up` falhar por causa da porta: `netsh interface ipv4 show excludedportrange protocol=tcp` mostra as portas reservadas pelo Windows. Nesse caso, muda `POSTGRES_HOST_PORT` no `.env`.

---

## 7. Commits e PR

1. `docs: add plan for docker compose with postgis`
2. `chore: add postgres with postgis to local docker compose` (compose, `.env.example`, `infra/README.md` e o teu healthcheck)
3. `docs: document local database commands` (`CLAUDE.md` e `README.md`)

**PR:** título `chore: add docker compose with postgres and postgis`, corpo `Closes #2`.

---

## 8. Para issues seguintes (não fazer agora)

- **#3:** `depends_on: { db: { condition: service_healthy } }` quando a API entrar no compose; `DATABASE_URL` no `.env.example` (escrito pela sessão principal, pela mesma razão do achado).
- **#4:** `CREATE EXTENSION IF NOT EXISTS postgis;` na primeira migração; o testcontainers usa **a mesma imagem e o mesmo digest**.
- **#5:** Dependabot com `package-ecosystem: docker-compose` para `infra/`; scan da imagem com Trivy.
- **#6:** `shm_size` e afinação de memória antes do import do OSM.

---

## Perguntas em aberto para o David

1. **Versão:** PostgreSQL 18 + PostGIS 3.6 (proposta) ou 17 + 3.5? Se no Docker Hub já houver uma tag 19-3.x, mantenho o 18: uma major com poucos meses não traz nada de que precisemos.
2. **`.env.example` bloqueado pelo scope guard:** aceitas que a sessão principal o escreva neste PR? E queres abrir um issue para o hook permitir `.env.example` explicitamente (é uma mudança de segurança, num branch próprio, e talvez junto com o #10)?
3. **Porta 15432:** serve, ou já tens algo nessa porta ou preferes outra?
4. **`TODO(human)`:** queres escrever tu o healthcheck (proposta) ou preferes que fique tudo com o infra-ci?
