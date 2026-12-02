# Plano: issue #5, "0.5 CI v1 e segurança base"

> Autor: architect · 2 dez 2026 · Estado: **aprovado** (ver "Aprovação e ajustes")
> Branch: `chore/5-ci-security` (a partir da `main`, em `ffe0d12`)

> **Nota sobre as fontes:** o scope do architect não deixa correr o `gh`, por isso **não li o issue nem os comentários diretamente**. Usei o resumo dos 4 comentários que me deram. Também não consegui ver a visibilidade do repo, as definições de segurança nem os rulesets que já existam. Tudo o que depende disso está marcado como **por verificar** e tem o comando para o confirmar.

## Aprovação e ajustes (prevalecem sobre o resto do plano)

Aprovado em 2026-12-02 com as propostas D1 a D12. Branch: `chore/5-ci-security`.

1. **Ruleset só depois do merge.** Os checks obrigatórios entram no ruleset da `main` depois de o CI correr verde e o PR estar mergeado. Antes disso só se mexe nas definições das Actions, por `gh api`. A prova de falha confirma os checks vermelhos; o C13 (`BLOCKED`) e o C15 verificam-se depois do merge, com um PR descartável novo.
2. **Prova do gitleaks local.** O repo é público (confirmado), por isso o C12 não vai ao histórico: corre-se o gitleaks em Docker (modo `dir`) sobre um ficheiro falso, numa pasta fora do repo, nunca commitado. Só iria ao histórico se o repo fosse privado, e com um valor inventado. A leitura do histórico no CI fica coberta pelo C8.
3. **Saída se um CVE bloquear os merges:**
   1. PR que atualiza a imagem Go (versão e digest) e a linha `go`, pela lista "Updating Go" do `backend/README.md`. Esse PR passa o `govulncheck` e desbloqueia os outros.
   2. Se a vulnerabilidade vier de um módulo, o PR atualiza o módulo.
   3. **Só como último recurso** (sem versão corrigida e merge urgente): retirar só o check `govulncheck` do ruleset, fazer o merge e repor logo a seguir, registando no PR o motivo e o ID da vulnerabilidade. A bypass list fica sempre vazia.
4. **Revisão à mão.** O CI corre o workflow do próprio PR, por isso um PR pode enfraquecer os seus checks. Revê-se à mão tudo o que toque em `.github/`, `.gitleaks.toml`, `.gitleaksignore`, nas linhas `tool` e `replace` do `go.mod`, e qualquer comentário `gitleaks:allow`.

O `.github/dependabot.yml` ficou primeiro como `TODO(human)`; o David pediu depois ajuda e é o infra-ci que o escreve.

**Definições das Actions: aplicadas e confirmadas por `gh api` em 2026-12-02:** `allowed_actions: selected`, `sha_pinning_required: true`, `github_owned_allowed: true`, `verified_allowed: false`. O token por defeito é só de leitura e as Actions não aprovam PRs.

## Objetivo

Corpo do issue: "ci.yml (Go), gitleaks, Dependabot, checks obrigatórios na main", mais os 4 comentários:

1. Um **`ci.yml`** com três jobs: `go` (gofmt com `test -z`, `go vet`, `go test -race`), `govulncheck` e `gitleaks` sobre o histórico todo. Os jobs Go correm na imagem `golang:1.27.4@sha256:...`, a versão do `go.mod`.
2. O **govulncheck com versão fixada** como `tool` no `backend/go.mod`. Nenhum comando fica com `@latest`.
3. Actions fixadas por SHA e `permissions: contents: read`.
4. Um **`.github/dependabot.yml`** semanal com `gomod` (`/backend`), `github-actions` (`/`) e `docker-compose` (`/infra`).
5. **Achado B3** da revisão `0003`: a versão do govulncheck e o digest da imagem Go também no `backend/README.md` e no `CLAUDE.md`.
6. **Proteção da `main`:** `go`, `govulncheck` e `gitleaks` passam a checks obrigatórios.

**Fica de fora, de propósito:**
- golangci-lint, apesar de o plano 3 o ter prometido para o #5: proponho um issue próprio (decisão D10).
- Python, web e Trivy: ainda não há código nem imagens.
- Ecossistema `docker` no Dependabot: só quando houver Dockerfiles (#3b, #8). Antes disso dava erro por não encontrar ficheiros.
- gitleaks no pre-commit: o `produto.md` §11.10 pede-o, mas fica para um issue à parte (secção 9).
- Badge do CI no README, cache de módulos, `concurrency`, `go mod tidy -diff`: são úteis mas não foram pedidos.

**ADR:** não proponho nenhum. Não muda a stack; é configuração e fica explicada aqui. Se a política "tudo fixado, quem atualiza o quê" crescer com o Nuxt e o Python, nessa altura vale um ADR (decisão D11).

---

## 1. Decisões técnicas

### 1.1 Um workflow, três jobs, sem filtros `paths`

```yaml
# .github/workflows/ci.yml (esqueleto para o infra-ci; os <...> resolvem-se na implementação)
name: CI
on:
  pull_request:
  push:
    branches: [main]
  schedule:
    - cron: "0 6 * * 1"        # D5: segunda às 06:00 UTC, apanha CVEs novas sem haver PR
permissions:
  contents: read
jobs:
  go:
    runs-on: ubuntu-latest
    timeout-minutes: 10
    # Not updated by Dependabot: bump by hand with go.mod (see backend/README.md, "Updating Go").
    container: golang:1.27.4@sha256:<DIGEST_GO>
    defaults:
      run:
        working-directory: backend
    steps:
      - uses: actions/checkout@<SHA_CHECKOUT> # vX.Y.Z
        with:
          persist-credentials: false
      - name: Go version matches go.mod
        run: test "$(go env GOVERSION)" = "go$(go list -m -f '{{.GoVersion}}')"
      - name: gofmt
        run: |
          unformatted="$(gofmt -l .)"
          if [ -n "$unformatted" ]; then echo "Not formatted:"; echo "$unformatted"; exit 1; fi
      - name: go vet
        if: ${{ !cancelled() }}
        run: go vet ./...
      - name: go test
        if: ${{ !cancelled() }}
        run: go test -race ./...
  govulncheck:
    # same runs-on, timeout, container, defaults and checkout as "go"
    steps:
      - run: go tool govulncheck ./...
  gitleaks:
    runs-on: ubuntu-latest
    timeout-minutes: 10
    steps:
      - uses: actions/checkout@<SHA_CHECKOUT> # vX.Y.Z
        with:
          fetch-depth: 0
          persist-credentials: false
      # Not updated by Dependabot: bump version and digest by hand (also in CLAUDE.md).
      - run: docker run --rm -v "$PWD:/repo" ghcr.io/gitleaks/gitleaks:<VERSAO>@sha256:<DIGEST_GITLEAKS> git /repo --redact --no-banner --verbose
```

Porquê cada peça:

- **Nomes dos checks = ids dos jobs: `go`, `govulncheck` e `gitleaks`.** Os jobs não têm `name:`, matriz nem expressões, por isso o nome do check é estável. A UI mostra "CI / go (pull_request)", mas o *context* que o ruleset compara é só `go`. **Mudar o nome de um job obriga a mudar o ruleset no mesmo PR**, senão todos os PRs ficam presos em "Expected, waiting for status". O nome exato confirma-se depois da primeira corrida (secção 6, C9).
- **Sem `paths:`.** Com um filtro `paths: [backend/**]`, um PR só de docs não dispara o workflow. O check obrigatório `go` nunca chega e o PR fica bloqueado para sempre. As alternativas (o `dorny/paths-filter` com jobs saltados, ou um job agregador) acrescentam uma Action de terceiros ou lógica. Hoje o job Go dura cerca de 1 minuto e o repo é público (minutos grátis), por isso corre sempre. Revê-se quando houver web e Python.
- **`govulncheck` num job separado:** um CVE novo na stdlib não se confunde com um teste partido, e o David pode decidir se este job é obrigatório (D4).
- **`if: ${{ !cancelled() }}` no vet e no test:** se o gofmt falhar, o vet e os testes correm na mesma. Vês todos os problemas numa só corrida, e a prova de falha (secção 6) faz-se com um único push.
- **Verificação da versão:** com `GOTOOLCHAIN=local`, uma imagem **mais antiga** que o `go.mod` já falha sozinha. Uma imagem **mais nova** passa sem aviso. Esta linha fecha os dois lados e cumpre "imagem fixada à versão do go.mod".
- **gofmt:** `gofmt -l` sai sempre com 0 (comentário 3). O teste é feito ao output, e o step lista os ficheiros por formatar. Um ficheiro com erro de sintaxe também falha o step: em jobs em container o shell é `sh -e`, e o erro do `gofmt` na atribuição interrompe o script.
- **`-race`:** o plano 3 prometeu-o para o CI Linux. A imagem `golang` (Debian) traz o gcc, por isso funciona sem mais nada.
- **`ubuntu-latest`:** os jobs Go correm dentro do container e o gitleaks também. O SO do runner quase não conta, e uma label fixa (`ubuntu-24.04`) seria mais uma coisa para atualizar à mão.
- **`persist-credentials: false`:** sem isto, o `actions/checkout` deixa o `GITHUB_TOKEN` no `.git/config`, e os testes e as ferramentas que correm a seguir conseguem lê-lo.
- **`timeout-minutes: 10`:** um job pendurado não gasta 6 horas de runner.
- **`permissions: contents: read` no topo:** nenhum job precisa de mais. O evento é `pull_request` (**nunca** `pull_request_target`), por isso os PRs de forks e do Dependabot correm com token só de leitura e sem segredos. O workflow também não usa segredos nenhuns.
- **Uma só Action (`actions/checkout`):** quanto menos código de terceiros, menos superfície de ataque.

### 1.2 govulncheck como `tool` no `backend/go.mod`

- **O quê:** o backend-dev corre `go -C backend get -tool golang.org/x/vuln/cmd/govulncheck@vX.Y.Z` (no Docker por causa do SAC), com uma **versão explícita** obtida antes com `go list -m golang.org/x/vuln@latest`. Os comandos passam a `go tool govulncheck ./...`, sem versão escrita: a versão fica no `go.mod` e os checksums no `go.sum`.
- **Efeito no módulo** (o David tem de o aceitar, D2):
  - Aparece uma linha `tool golang.org/x/vuln/cmd/govulncheck` e um `require golang.org/x/vuln vX.Y.Z`. **Provavelmente** fica marcado como `// indirect`, porque o código da API não o importa; confirma-se no diff. O mesmo acontece com as dependências dele (outros módulos `golang.org/x/...`; a lista exata vê-se no diff).
  - **Nasce o `backend/go.sum`.** O critério "go.mod sem `require`, zero dependências" do plano 3 deixa de ser verdade, de propósito.
  - **O binário da API não muda.** As dependências de ferramentas não são ligadas ao `cmd/api`, e o `go test ./...`, o `go vet ./...` e o `govulncheck ./...` só olham para os pacotes do módulo.
  - **Acoplamento por MVS:** a seleção de versões do Go escolhe uma versão por módulo para o grafo todo. Se um dia a API usar, por exemplo, o `golang.org/x/sync`, a versão fica no mínimo a que o govulncheck pede, e atualizar uma coisa pode puxar a outra. Hoje é inofensivo; passa a contar com muitas dependências.
  - **Ruído nos alertas:** o grafo de dependências do GitHub vai mostrar esses módulos `x/...` como dependências do backend. Um CVE no `x/tools` que só afeta a ferramenta pode gerar um alerta do Dependabot.
- **Descartado:**
  - **Um módulo só para ferramentas** (`backend/tools/go.mod`, ou `-modfile=tools.mod`). Isola o grafo, mas são dois módulos para gerir. Fica como plano B se o acoplamento incomodar.
  - **O gitleaks como `tool`:** tem uma árvore de dependências grande que nada tem a ver com o código da API, e ia poluir o `go.sum` e os alertas. Corre como imagem (1.4).

### 1.3 Dependabot: o que consegue atualizar e o que fica à mão

```yaml
# .github/dependabot.yml (esqueleto)
version: 2
updates:
  - package-ecosystem: gomod
    directory: /backend
    schedule: { interval: weekly }
    commit-message: { prefix: "chore(deps)" }
  - package-ecosystem: github-actions
    directory: /
    schedule: { interval: weekly }
    commit-message: { prefix: "ci" }
  - package-ecosystem: docker-compose
    directory: /infra
    schedule: { interval: weekly }
    commit-message: { prefix: "chore(deps)" }
    ignore:
      # A Postgres major upgrade cannot reuse the data volume (needs dump/restore).
      - dependency-name: postgis/postgis
        update-types: ["version-update:semver-major"]
```

O `commit-message.prefix` deixa os títulos dos PRs do Dependabot em Conventional Commits, que com o squash merge passam a ser a mensagem do commit.

| O que está fixado | Onde | O Dependabot atualiza? | Notas |
|---|---|---|---|
| `uses: actions/checkout@<sha> # vX` | `ci.yml` | **Sim** (`github-actions`) | Muda o SHA e o comentário da versão |
| `postgis/postgis:18-3.6@sha256` | `infra/docker-compose.yml` | **Sim** (`docker-compose`) | **Por verificar:** como interpreta a tag `18-3.6`. O `ignore` de major impede uma proposta de Postgres 19. O CI não arranca o compose, por isso **estes PRs têm de ser testados à mão** (`up -d --wait`) |
| govulncheck (`tool`) | `go.mod`/`go.sum` | **Por verificar** | Se o `require` ficar `// indirect` e o Dependabot não atualizar indiretas por defeito, não há PRs. **Decidido na revisão:** `allow` estreito (diretas e `golang.org/x/vuln`) |
| Linha `go 1.27.4` | `go.mod` | **Não**, tanto quanto sei (por verificar) | À mão |
| `golang:1.27.4@sha256` em `container:` | `ci.yml` | **Não.** Tanto quanto sei, o `github-actions` só olha para o `uses:`, o `docker` só para Dockerfiles e o `docker-compose` só para ficheiros compose | À mão, com o `go.mod` |
| `golang:1.27.4@sha256` em comandos | `backend/README.md`, `CLAUDE.md` | **Não** (não lê Markdown) | À mão |
| `ghcr.io/gitleaks/gitleaks:vX@sha256` | `ci.yml` (`run:`) e `CLAUDE.md` | **Não** | À mão (uma vez por trimestre chega) |
| Imagem do testcontainers (#4, futuro) | código Go | **Não** (é uma string) | O plano do #4 tem de a ler do compose ou ter um teste que confirme que é igual |

**O que fica à mão, numa lista** (o backend-dev escreve-a como secção "Updating Go" no `backend/README.md`):
1. Linha `go` do `backend/go.mod`.
2. O digest em `ci.yml` (2 jobs), `backend/README.md` (3 comandos) e `CLAUDE.md` (2 comandos). Obtém-se com `docker buildx imagetools inspect golang:<versão>` (a linha `Digest:` do topo, que é o *index* multi-arquitetura).
3. A versão e o digest do gitleaks em `ci.yml` e `CLAUDE.md`.

O que avisa que é preciso atualizar: o job `govulncheck` fica vermelho quando sai um CVE na stdlib (é o despertador) e, quando houver o Dockerfile do #3b com `FROM golang:...`, o Dependabot `docker` abre PRs para ele.

**Descartado: Renovate.** Atualiza imagens em `container:` e, com *regex managers*, até os comandos nos READMEs, por isso eliminava quase todo o trabalho à mão. Ficou de fora porque o issue pede o Dependabot e porque é mais uma ferramenta e mais uma GitHub App com acesso de escrita. Se o trabalho à mão começar a falhar, reavalia-se com um ADR.

### 1.4 gitleaks: imagem oficial por digest, histórico completo

- **Como corre:** `docker run` da imagem `ghcr.io/gitleaks/gitleaks:<versão>@sha256:<digest>` num step, com `actions/checkout` e `fetch-depth: 0`. O comando é o mesmo que o David corre no PC.
- **Histórico completo:** sem `fetch-depth: 0`, o checkout traz só um commit e o gitleaks só vê o último estado. Com ele, um segredo que entrou num commit e saiu no seguinte **é apanhado na mesma**, que é o caso que interessa: apagar o ficheiro não "des-publica" o segredo. O repo é pequeno, por isso o custo é desprezável.
  - **Consequência:** se houver um achado no histórico, todos os PRs ficam vermelhos até se resolver. Um segredo real tem de ser **revogado**; depois a impressão digital (*fingerprint*) do achado entra num `.gitleaksignore`, com o motivo. Reescrever o histórico não chega, porque o repo é público e já pode ter sido clonado. Um falso positivo resolve-se também com o `.gitleaksignore`.
  - **Por verificar:** se o modo `git` do gitleaks inclui `--all` por defeito. Confirma-se comparando o "N commits scanned" do log com `git rev-list --count --all` no PC.
- **`--redact` é obrigatório:** o repo é público e **os logs das Actions também são**. Sem `--redact`, o próprio CI publicava o segredo que encontrou.
- **Descartado: `gitleaks/gitleaks-action`.**
  - **Licença:** a v2 exige uma `GITLEAKS_LICENSE` (chave grátis, mas com registo) para repos de **organizações**; em contas pessoais não precisa. **Por verificar:** se `d4vops444` é utilizador ou organização (`gh api users/d4vops444 --jq .type`) e qual é a licença do repo da Action. O binário do gitleaks é MIT.
  - **Permissões:** por defeito comenta nos PRs, o que pede `pull-requests: write`.
  - **Versão:** a Action descarrega o binário do gitleaks quando corre. **Por verificar** que versão usa se não se definir `GITLEAKS_VERSION`.
  - **Atualização:** a imagem também não é atualizada pelo Dependabot, por isso a Action não traz vantagem nenhuma aqui.
- **Descartado: binário da release com `sha256sum -c`.** É equivalente em segurança, mas são duas coisas para atualizar (URL e checksum) e o comando local é diferente.

### 1.5 B3 nos comandos documentados

- **`backend/README.md`** (backend-dev):
  - Linha 26: `go -C backend tool govulncheck ./...`.
  - Linhas 36, 39 e 42: `golang:1.27.4@sha256:<DIGEST_GO>`.
  - Linha 39: `go tool govulncheck ./...`.
  - Uma secção curta, "Updating Go", com a lista da 1.3.
  - Uma linha a dizer que o CI corre o mesmo que estes comandos.
- **`CLAUDE.md`, secção "Comandos"** (sessão principal): o digest nos dois `docker run` existentes, mais duas linhas novas:
  - govulncheck: `docker run --rm -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src golang:1.27.4@sha256:<DIGEST_GO> go tool govulncheck ./...`
  - gitleaks sobre o histórico: `docker run --rm -v "${PWD}:/repo" ghcr.io/gitleaks/gitleaks:<VERSAO>@sha256:<DIGEST_GITLEAKS> git /repo --redact --no-banner`
- **O gofmt no comando local fica `! gofmt -l . | grep .`** (D9). Em `sh` é equivalente ao `test -z` (falha e lista os ficheiros). A razão é o PowerShell: no Windows PowerShell 5.1, as aspas duplas dentro de um argumento passado a um `.exe` (o `docker`) **são removidas**, e o `test -z "$(gofmt -l .)"` chegava ao `sh` sem aspas. Funciona por acaso, mas é frágil. No CI (bash puro) usa-se a forma da 1.1. Se o David preferir o `test -z` em todo o lado, tem de confirmar a versão do PowerShell (`$PSVersionTable.PSVersion`, 7.3 ou mais recente).
- **Não se editam** os comandos com `@latest` e `gitleaks:latest` nas revisões `docs/security/reviews/0003` e `0016`: são registo histórico. O security-reviewer acrescenta na tabela "Seguimento" da `0003` a linha "B3 fechado no PR #N", a apontar para os comandos novos.

### 1.6 Proteção da `main`

**Por verificar (gh bloqueado):** a visibilidade do repo. O `GUIA-ARRANQUE.md` (§12, pergunta 1) diz que ficou **público** a 29 nov 2026 e explica porquê: no plano gratuito, os rulesets e a proteção de branches só funcionam em repos públicos. Num repo privado, o GitHub Free deixa criar a regra mas não a aplica. O passo 14 do guia também já mandava criar um ruleset para a `main` (exigir PR e bloquear force push), por isso **é provável que já exista** e o trabalho seja acrescentar-lhe os checks.

**Feito pelo David com `gh api`** (são definições do repo e nenhum agente as tem no scope):

```powershell
# Estado (só leitura)
gh repo view d4vops444/outsy --json visibility,isInOrganization
gh api users/d4vops444 --jq .type
gh api repos/d4vops444/outsy --jq .security_and_analysis
gh api repos/d4vops444/outsy/rulesets
gh api repos/d4vops444/outsy/rules/branches/main

# Token das Actions só de leitura por defeito, e as Actions não aprovam PRs (D8)
gh api -X PUT repos/d4vops444/outsy/actions/permissions/workflow -f default_workflow_permissions=read -F can_approve_pull_request_reviews=false

# Só Actions da GitHub (hoje só usamos o actions/checkout) (D8)
gh api -X PUT repos/d4vops444/outsy/actions/permissions -F enabled=true -f allowed_actions=selected
gh api -X PUT repos/d4vops444/outsy/actions/permissions/selected-actions -F github_owned_allowed=true -F verified_allowed=false

# Alertas e PRs de segurança do Dependabot
gh api -X PUT repos/d4vops444/outsy/vulnerability-alerts
gh api -X PUT repos/d4vops444/outsy/automated-security-fixes

# Depois da primeira corrida do CI: nomes exatos dos checks e a app que os publica
gh api repos/d4vops444/outsy/commits/<sha-do-PR>/check-runs --jq '.check_runs[] | [.name, .app.slug, .app.id, .conclusion] | @tsv'

# Depois de configurar o ruleset: confirmar
gh api repos/d4vops444/outsy/rules/branches/main --jq '.[] | select(.type=="required_status_checks") | .parameters'
```

**Feito à mão na UI** (Settings do repo):
- **Rules → Rulesets → o ruleset da `main`** (ou um novo, com *target* `main`, *enforcement* Active):
  - "Require status checks to pass": acrescentar `go`, `govulncheck` (D4) e `gitleaks`, todos com a origem **GitHub Actions**. Assim nenhuma outra app nem um `POST /statuses` com o mesmo nome conseguem satisfazer o check.
  - "Require branches to be up to date before merging": **desligado** (D6).
  - Confirmar "Require a pull request before merging" com **0 aprovações** (o David não pode aprovar os próprios PRs), "Block force pushes" e "Restrict deletions".
  - **Bypass list vazia**, para nem o admin passar por cima.
  - Os checks só aparecem na lista para escolher **depois de terem corrido pelo menos uma vez** (passo 5).
  - **Porquê pela UI e não por API:** o `PUT /rulesets/{id}` substitui a lista de regras inteira. Um JSON incompleto apagava em silêncio o "exigir PR" ou o "bloquear force push".
- **Actions → General:**
  - "Fork pull request workflows from outside collaborators": **"Require approval for all external contributors"**.
  - Se existir a opção de exigir Actions fixadas por SHA completo, ligá-la (**por verificar** se está disponível para repos pessoais).
- **Code security:** confirmar que o Secret scanning e o Push protection estão ligados (o `GUIA` passo 14 já os pedia; o `gh api ... security_and_analysis` acima mostra o estado).

---

## 2. Ficheiros e donos

Nenhum ficheiro tem dois donos.

| # | Ficheiro | Dono | Mudança |
|---|---|---|---|
| 1 | `docs/plans/5-ci-seguranca.md` | architect | Este plano |
| 2 | `backend/go.mod`, `backend/go.sum` (novo) | backend-dev | `go get -tool` do govulncheck com versão explícita (1.2) |
| 3 | `backend/README.md` | backend-dev | B3, `go tool govulncheck`, "Updating Go" (1.5) |
| 4 | `CLAUDE.md` ("Comandos") | sessão principal | Digests, govulncheck e gitleaks locais (1.5). O backend-dev e o infra-ci não têm escrita no `CLAUDE.md` |
| 5 | `.github/workflows/ci.yml` (novo) | infra-ci | 1.1 |
| 6 | `.github/dependabot.yml` (novo) | infra-ci | 1.3 |
| 7 | `.gitleaksignore` (só se o primeiro scan encontrar falsos positivos) | sessão principal | Ficheiro na raiz, fora do scope de todos os agentes. Cada linha leva o motivo num comentário |
| 8 | `docs/security/reviews/0005-ci-seguranca.md` (novo) e a linha "Seguimento" da `0003` | security-reviewer | Revisão do PR |
| — | Definições do repo (rulesets, Actions, segurança) | **David** | 1.6. Não há nenhum ficheiro |

- **O digest do Go obtém-se uma só vez** (backend-dev, passo 2). O infra-ci copia-o do `backend/README.md` e a sessão principal também, para os três ficheiros terem o mesmo valor (critério C4).
- **Sem mudanças no `api/openapi.yaml`.** Não há pedidos de alargamento de scope: o infra-ci já tem escrita em `.github/` e o `bash: any` chega para `docker`, `git ls-remote` e `docker buildx imagetools`.

---

## 3. Passos

1. **David:** decide as perguntas da secção 8 e corre os comandos de leitura da 1.6, para se saber a visibilidade, o tipo de conta, o ruleset atual e o estado da segurança. Se o repo estiver **privado**, para tudo e decide-se primeiro.
2. **backend-dev** (no Docker por causa do SAC):
   - `docker buildx imagetools inspect golang:1.27.4`: guarda o digest (`<DIGEST_GO>`).
   - `go list -m golang.org/x/vuln@latest`: guarda a versão.
   - `go get -tool golang.org/x/vuln/cmd/govulncheck@vX.Y.Z`.
   - `go tool govulncheck ./...`, `gofmt`, `go vet` e `go test` verdes.
   - Atualiza o `backend/README.md`.
   - Commit: `chore: pin govulncheck as a go tool` e `docs: pin go image digest and govulncheck in backend commands`.
3. **Sessão principal:** `CLAUDE.md` (depois de o infra-ci obter a versão e o digest do gitleaks no passo 4). Commit: `docs: pin go image and tools in commands`.
4. **infra-ci:**
   - SHA do checkout: `git ls-remote --tags https://github.com/actions/checkout` (usa a linha `^{}` da tag mais recente, que é o commit e não o objeto da tag).
   - Versão do gitleaks: `git ls-remote --tags https://github.com/gitleaks/gitleaks`.
   - Digest do gitleaks: `docker buildx imagetools inspect ghcr.io/gitleaks/gitleaks:<versão>`.
   - Escreve o `ci.yml` e o `dependabot.yml`.
   - **Corre o gitleaks no PC sobre o histórico todo** com o comando do `CLAUDE.md`. Se houver achados, para e reporta.
   - Opcional: valida o workflow com o `actionlint` em Docker (com versão fixada).
   - Commits: `ci: add go, govulncheck and gitleaks workflow` e `ci: add dependabot config`.
5. **David:** push e abre o PR (`Closes #5`). Confirma os nomes dos checks com o `check-runs` (1.6).
6. **David: prova de falha** (secção 6, C10 a C12), num branch descartável.
7. **David:** configura o ruleset na UI e corre os `gh api -X PUT` da 1.6. Confirma o `BLOCKED` no PR da prova e depois fecha-o e apaga o branch.
8. **code-reviewer** e **security-reviewer** (supply chain, segredos, rede: aplica-se).
9. Merge (squash). Na semana seguinte, confirma que o Dependabot correu sem erros: Insights → Dependency graph → Dependabot, com os 3 ecossistemas.

**Um PR ou dois?** Proponho **um** (D1). O `ci.yml` depende da linha `tool` no `go.mod` (o `go tool govulncheck` não existe sem ela), e o CI verifica exatamente o que o README documenta. São cerca de 7 ficheiros pequenos, com donos distintos e commits separados por dono. Partir em dois obrigava a criar um issue novo (pela regra "um issue = um PR") só para o `go.mod` e o README, e o primeiro PR ficava sem CI que o verificasse.

---

## 4. Riscos

| Risco | Efeito | Mitigação |
|---|---|---|
| Nome do check no ruleset diferente do que o job publica | Todos os PRs ficam presos em "Expected" | Nomes tirados do `check-runs` e não escritos de cabeça; renomear um job = mudar o ruleset no mesmo PR |
| Filtros `paths` no futuro | Igual ao anterior, nos PRs que não tocam nesses caminhos | Proibidos enquanto os jobs forem obrigatórios; quando forem precisos, usa-se o padrão "job salta com `if:`" (um job saltado conta como sucesso) |
| CVE novo na stdlib do Go | O `govulncheck` fica vermelho em **todos** os PRs até se subir o Go | É o comportamento desejado (D4). O PR que sobe o Go passa e desbloqueia. Procedimento em "Updating Go". Se sair um CVE sem versão corrigida: ajuste 3, no topo (retirar só o check `govulncheck`, merge, repor) |
| Achado do gitleaks no histórico | Todos os PRs vermelhos | Corrida local antes do PR (passo 4); revogar se for real; `.gitleaksignore` com o motivo |
| Dependabot propõe Postgres 19 | O volume de dados do 18 não arranca | `ignore` de semver-major; os PRs de compose testam-se à mão (o CI não arranca o compose) |
| A Postgis usa tags fora do padrão (`18-3.6`) | PRs estranhos ou nenhum | Ver o primeiro PR; ajustar o `ignore` se for preciso |
| Dependabot não atualiza o govulncheck (`// indirect`) | A ferramenta fica velha sem aviso | Verificar quando sair uma versão nova do `x/vuln`; `allow` estreito no `gomod` e verificação manual em "Updating Go" |
| Desvio entre os digests do CI, do README e do `CLAUDE.md` | O PC e o CI correm imagens diferentes | Lista "Updating Go"; critério C4. Uma verificação automática ficou de fora (ver "Alternativas") |
| Logs públicos | Um segredo encontrado ficava publicado | `--redact`; o workflow não usa segredos; `persist-credentials: false` |
| Rate limit do Docker Hub nos runners | Pull do `golang` falha de vez em quando | Volume baixo. Se acontecer, `mirror.gcr.io/library/golang` com o **mesmo digest** |
| Container dos jobs Go corre como root | Só no runner efémero | Aceitável; a regra "não-root" do `CLAUDE.md` é para os nossos containers de runtime |
| Workflows agendados num repo público | O GitHub desliga-os ao fim de 60 dias sem atividade | Aceitável; um commit reativa-os |
| `tool` no `go.mod` | MVS acopla as versões da ferramenta às da API; ruído nos alertas | Aceite em D2; plano B com um módulo de ferramentas separado |

### STRIDE rápido

| Ameaça | Cenário | Mitigação |
|---|---|---|
| **S**poofing | Outra app ou um `POST /statuses` publica um check `go` verde | Checks obrigatórios presos à origem GitHub Actions |
| **T**ampering | Tag de Action reescrita (como no caso tj-actions); tag de imagem republicada; versão maliciosa de uma ferramenta | SHA nas Actions, digest nas imagens, `go.sum` para o govulncheck; PRs do Dependabot revistos pelo David; política "só Actions da GitHub" (D8); *cooldown* (D7) |
| **R**epudiation | Alguém desliga um check | O log de auditoria do ruleset fica no GitHub; o David é o único admin |
| **I**nformation disclosure | Segredo nos logs públicos; token no `.git/config` lido por testes | `--redact`; `persist-credentials: false`; nenhum segredo no workflow |
| **D**enial of service | Job pendurado; PRs de forks a gastar runners | `timeout-minutes`; aprovação para todos os contribuidores externos |
| **E**levation of privilege | Código de um PR de um fork corre com token de escrita | `pull_request` e nunca `pull_request_target`; `contents: read`; o default do repo fica só de leitura (D8) |

---

## 5. Testes

Não há código de produção novo, por isso não há testes Go novos. O que se testa é o próprio CI (secção 6). Os testes atuais têm de continuar verdes com `-race`.

---

## 6. Critérios de aceitação

Comandos em bash (Git Bash) a partir da raiz, exceto onde se diz PowerShell.

**Ficheiros**
- [ ] **C1.** Nenhum `@latest` nos comandos: `grep -rn "@latest" backend/README.md CLAUDE.md .github/` não devolve nada.
- [ ] **C2.** Imagem Go sempre com digest: `grep -rn "golang:1\.27\.4" backend/README.md CLAUDE.md .github/ | grep -v "@sha256:"` não devolve nada.
- [ ] **C3.** Todas as Actions por SHA: `grep -rn "uses:" .github/workflows/ | grep -vE "@[0-9a-f]{40}"` não devolve nada.
- [ ] **C4.** Um só digest do Go: `grep -ohE "golang:1\.27\.4@sha256:[0-9a-f]{64}" backend/README.md CLAUDE.md .github/workflows/ci.yml | sort -u | wc -l` dá `1`.
- [ ] **C5.** A ferramenta está fixada: `grep -n "^tool golang.org/x/vuln/cmd/govulncheck" backend/go.mod` encontra a linha; `backend/go.sum` existe; a linha `go 1.27.4` não mudou.
- [ ] **C6.** Permissões: `grep -n "permissions:" -A1 .github/workflows/ci.yml` mostra só `contents: read`; não há `pull_request_target`.

**Comportamento**
- [ ] **C7.** No PC (PowerShell), o comando do govulncheck do `CLAUDE.md` corre sem `@latest` e sem vulnerabilidades. O comando de testes continua verde.
- [ ] **C8.** No PR, `go`, `govulncheck` e `gitleaks` ficam verdes. O log do gitleaks mostra "N commits scanned", com N igual ao `git rev-list --count --all` no PC, mais ou menos o merge commit do PR.
- [ ] **C9.** Os nomes exatos dos checks vêm do `check-runs` (1.6) e são exatamente os que estão no ruleset.

**Prova de que o CI falha quando deve.** Num branch `test/ci-must-fail`, criado a partir do branch deste issue, com um PR **não-draft** (um draft dá `mergeStateStatus=DRAFT` e não prova nada), com o título "test: CI must fail (do not merge)". Um único push com todas as sondas:
- [ ] **C10.** No job `go` falham os três steps, cada um com o seu motivo, graças ao `!cancelled()`:
  - **gofmt:** um ficheiro `backend/cmd/api/probe_fmt.go` mal formatado (por exemplo `func  probe( ) {}`). O log lista o ficheiro.
  - **vet:** `fmt.Printf("%d", "x")` num ficheiro bem formatado.
  - **test:** `func TestCIMustFail(t *testing.T) { t.Fatal("probe") }`.
- [ ] **C11.** O `govulncheck` fica vermelho: `go get golang.org/x/text@v0.3.7` e uma função exportada num pacote novo `backend/internal/probe` que chama `language.Parse`. **Por verificar:** que esta versão ainda dispara o GO-2022-1059; serve qualquer módulo com uma vulnerabilidade conhecida e o símbolo vulnerável alcançável.
- [ ] **C12.** O `gitleaks` fica vermelho **com o segredo já apagado**:
  - Commit A acrescenta `const apiKey = "<32 caracteres aleatórios>"` (em PowerShell: `-join ((48..57)+(97..122) | Get-Random -Count 32 | % {[char]$_})`); o commit B apaga-o; faz-se push dos dois.
  - Prova que o histórico é verificado.
  - O log mostra `REDACTED` e não o valor.
  - Usa um valor genérico e nunca um formato de fornecedor (`ghp_...`, `AKIA...`): o push protection bloqueava o push.
- [ ] **C13.** Com o ruleset configurado: `gh pr view <N> --json mergeStateStatus --jq .mergeStateStatus` dá `BLOCKED`. **Não corras `gh pr merge` para testar:** se o ruleset estiver mal, fazia mesmo o merge das sondas.
- [ ] **C14.** Fechar o PR de prova e apagar o branch (`git push origin --delete test/ci-must-fail`, feito pelo David). O segredo é falso e aleatório, por isso não há nada a revogar. O `refs/pull/N/head` fica no GitHub para sempre, e é por isso que tem de ser falso.

**Definições**
- [ ] **C15.** `gh api repos/d4vops444/outsy/rules/branches/main` mostra `required_status_checks` com os 3 checks (ou 2, conforme o D4), mais o `pull_request` e o `non_fast_forward`.
- [ ] **C16.** Uma semana depois do merge, o separador Dependabot em Insights → Dependency graph mostra os 3 ecossistemas sem erros.

---

## 7. Alternativas descartadas

| Alternativa | Porque não |
|---|---|
| `actions/setup-go` com `go-version-file` em vez de `container:` | Tem cache incluída e é o mais comum, mas o binário vem do manifesto do `actions/go-versions` e não de uma imagem fixada por digest, e o comentário 3 pede a mesma imagem do PC |
| `security.yml` separado (como no `GUIA` §8) | Hoje são 3 jobs; um ficheiro chega. Separa-se quando chegarem o `pip-audit`, o CodeQL e o Trivy |
| `gitleaks-action` | 1.4: licença em organizações, comentários nos PRs com permissão de escrita, binário descarregado em runtime |
| Renovate | 1.3: mais uma App com escrita; o issue pede o Dependabot |
| Módulo Go só para ferramentas | 1.2: dois módulos para gerir; fica como plano B |
| Filtros `paths` / `dorny/paths-filter` | 1.1: bloqueiam checks obrigatórios ou acrescentam uma Action de terceiros |
| Verificação automática de que o digest é igual no README, no `CLAUDE.md` e no CI | É um passo a mais que só protege comandos locais. O C4 verifica uma vez; reavalia-se se houver desvio |
| Um Dockerfile só para o Dependabot ver a imagem Go | O workflow tinha de o construir e correr os steps com `docker run`, o que é mais complexo do que atualizar à mão. O Dockerfile do #3b vai servir de "despertador" |
| Configurar o ruleset por `gh api -X PUT` | Substitui a lista de regras inteira: apagava regras em silêncio. Pela UI é mais seguro; o `gh api` serve para verificar |
| golangci-lint já | Tem configuração própria (que linters ligar, o gosec, exclusões) e merece um plano; este PR já ensina Actions, supply chain e rulesets |

---

## 8. Decisões para o David

1. **D1. Um PR ou dois?** Proposta: **um** (secção 3).
2. **D2. Aceitas o govulncheck como `tool` no `backend/go.mod`,** com o `go.sum`, os `require` indiretos e o fim do "zero dependências" (1.2)? Proposta: sim, como pediste. A alternativa é um módulo de ferramentas separado.
3. **D3. gitleaks por imagem com digest num `docker run`** (proposta), pela `gitleaks-action`, ou por binário com checksum?
4. **D4. O `govulncheck` é check obrigatório?** Proposta: **sim**. Um CVE na stdlib bloqueia os merges até subires o Go, o que te obriga a atualizar.
5. **D5. Corrida semanal agendada** (`schedule`), para apanhar CVEs e segredos sem PR? Proposta: sim (uma linha).
6. **D6. "Require branches to be up to date"?** Proposta: **não**. Sozinho e com squash, só obrigava a atualizar os PRs (os do Dependabot incluídos) sem ganho real.
7. **D7. Dependabot:**
   - Prefixos `chore(deps)` e `ci` (proposta: sim).
   - `ignore` de majors da Postgis (proposta: sim).
   - **`cooldown`** de 7 dias antes de propor uma versão acabada de sair, contra releases comprometidas. Proposta: sim, **se a opção existir**; o infra-ci confirma na documentação antes de a usar.
8. **D8. Endurecer as definições das Actions** (1.6): token só de leitura por defeito, só Actions da GitHub, aprovação para todos os contribuidores externos e SHA obrigatório (se existir). Proposta: sim a tudo.
9. **D9. O gofmt no comando do README e do `CLAUDE.md`:** manter o `! gofmt -l . | grep .` (equivalente em `sh` e seguro no PowerShell 5.1) e usar a forma `test -z`/`-n` só no CI (proposta)? Ou `test -z` em todo o lado, depois de confirmares o PowerShell ≥ 7.3?
10. **D10. golangci-lint:** o plano 3 prometeu-o para o #5. Proposta: abrir o issue "0.5b golangci-lint" e fazê-lo a seguir, com plano próprio.
11. **D11. ADR "fixação de versões e quem atualiza o quê"?** Proposta: ainda não; este plano chega até haver Nuxt e Python.
12. **gitleaks no pre-commit** (`produto.md` §11.10): abrir um issue? No Windows com o SAC, o binário do gitleaks (sem assinatura) deve ser bloqueado, e um hook com `docker run` demora segundos em cada commit. Proposta: issue para depois, a decidir com o push protection já ligado.

---

## 9. Para issues seguintes (não fazer agora)

- **#4:** a imagem do testcontainers tem de ser a mesma do compose (comentário 1): ou se lê do `infra/docker-compose.yml`, ou um teste confirma que é igual, porque o Dependabot não atualiza strings no código Go.
- **#3b / #8:** acrescentar `package-ecosystem: docker` com o diretório de cada Dockerfile.
- **0.5b:** golangci-lint (com gosec) como mais um job e mais um check obrigatório. Lembrete: mudar o ruleset no mesmo PR.
- **Web e Python:** jobs próprios. Quando houver filtros por componente, usar jobs que saltam com `if:`, nunca `paths:` no `on:`.
