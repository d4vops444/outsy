# Guia de arranque: como desenvolvemos o Outsy

> **Outsy** (mascote: lobo-ibérico). Nome escolhido a 29 nov 2026; falta confirmar marca e domínio.
> Este guia leva-te do zero ao primeiro PR, e depois é a referência do dia a dia.
> v0.3 · 29 nov 2026 · Windows nativo

---

## 0. O que vem no kit

```
CLAUDE.md                        regras do projeto para o Claude (lido em todas as sessões)
.gitignore
.claude/
  settings.json                  modo Mentor ligado, segredos bloqueados, sem git push
  output-styles/mentor.md        o modo de aprendizagem
  agents/                        os 7 agentes, cada um com o seu scope
    architect.md  backend-dev.md  web-dev.md  ai-dev.md
    infra-ci.md   code-reviewer.md  security-reviewer.md
  hooks/
    scope_guard.mjs               o "porteiro": bloqueia o que um agente não pode ver ou mexer
    scopes.json                  o que cada agente pode ler, escrever e correr
docs/
  produto.md                     o quê e porquê (documento de produto)
  GUIA-ARRANQUE.md               este guia
  plans/                         planos do architect, um por tarefa
  security/                      threat model e relatórios
  design/mockups/                mockups (Gemini, Claude...) para criticar
  aprendizagem/diario.md         o teu diário de aprendizagem
```

---

## 1. Como isto funciona

| Tu (David) | Claude Code (sessão principal) | Subagentes |
|---|---|---|
| Dono do produto: decides o quê e porquê | Orquestrador: fala contigo, divide o trabalho, explica (modo Mentor) | Especialistas com acesso limitado à sua área |
| Aprovas planos, revês diffs, fazes push | Delega no agente certo e junta os resultados | Planeiam, implementam ou revêem, e reportam |

```mermaid
flowchart LR
    I["Issue"] --> A["architect<br/>escreve o plano"]
    A --> D{"Tu aprovas?"}
    D -->|não| A
    D -->|sim| B["backend-dev / web-dev / ai-dev / infra-ci<br/>implementam, cada um na sua pasta"]
    B --> R["code-reviewer<br/>revê"]
    R --> S["security-reviewer<br/>quando toca em auth, dados ou IA"]
    S --> T["Tu testas"]
    T --> P["Commit, push, PR"]
    P --> C["CI"]
    C --> M["Merge e fecho"]
```

---

## 2. Dia 1, passo a passo (Windows nativo)

> Tudo no **PowerShell** normal, sem modo administrador, salvo indicação em contrário. Conta com 2 a 3 horas e faz as verificações.
> **Limites do Windows nativo:** o Docker Desktop usa o WSL2 por baixo como motor, mas tu não trabalhas lá dentro. A sandbox do Claude Code (`/sandbox`) só existe em macOS, Linux e WSL2, por isso a skill security-audit corre na mesma, mas os findings que precisariam de executar código ficam `needs_validation`.

### A. Instalar
1. **Pasta do projeto fora do OneDrive:** `mkdir C:\code`. A sincronização do OneDrive com `node_modules` e com o Git dá problemas.
2. **Ferramentas:**
   ```powershell
   winget install -e --id Git.Git
   winget install -e --id GitHub.cli
   winget install -e --id OpenJS.NodeJS.LTS        # salta se já tens Node 22 ou mais recente (node -v)
   winget install -e --id GoLang.Go
   winget install -e --id astral-sh.uv
   winget install -e --id Docker.DockerDesktop
   winget install -e --id Microsoft.VisualStudioCode
   ```
3. **Claude Code CLI:** `irm https://claude.ai/install.ps1 | iex`
4. **Fecha e volta a abrir o PowerShell** para o PATH novo entrar. O porteiro dos agentes corre em Node, por isso não precisas de Python instalado. O Python do serviço de IA é gerido pelo `uv` quando lá chegarmos (passo 0.8).
5. **Docker Desktop:** abre-o e aceita os termos. Se pedir, corre `wsl --update` e reinicia. Testa com `docker run --rm hello-world`.
6. **Verificação:**
   ```powershell
   git --version; gh --version; node -v; go version; uv --version; docker --version; claude --version
   ```
7. **VS Code:** instala a extensão **Claude Code** (Anthropic). Opcionais: Go, Vue (Official), Python.

### B. Git e contas
8. **Git:**
   ```powershell
   git config --global user.name "David Correia"
   git config --global user.email "ID+d4vops444@users.noreply.github.com"   # GitHub → Settings → Emails
   git config --global init.defaultBranch main
   git config --global core.autocrlf false    # o .gitattributes do repo força LF
   git config --global core.longpaths true    # caminhos longos do node_modules
   ```
9. **GitHub:** `gh auth login` (GitHub.com → HTTPS → browser) e depois `gh auth status`.
10. **Claude:** corre `claude`, faz o login no browser e sai com `/exit`.

### C. Repositório
11. **Criar o repo:**
    ```powershell
    cd C:\code; gh repo create outsy --public --clone --description "Plan your free time: weekends, bridges and trips"; cd outsy
    ```
12. **Pôr o kit lá dentro:**
    ```powershell
    Expand-Archive -Path "$env:USERPROFILE\Downloads\kit-arranque.zip" -DestinationPath . -Force
    Get-ChildItem -Force
    ```
    Tens de ver `.claude`, `docs`, `CLAUDE.md`, `.gitignore` e `.gitattributes`.
13. **Primeiro commit:**
    ```powershell
    git add .; git status
    git commit -m "docs: add product doc, Claude Code setup, scoped agents and learning mode"
    git push -u origin main
    ```
14. **No GitHub, em Settings do repo:**
    - Code security: Dependabot alerts, Secret scanning e Push protection.
    - Rules → Ruleset para a `main`: exigir PR e bloquear force push.
    - General: só "Squash merging".
15. **Labels e issues:**
    ```powershell
    $labels = [ordered]@{ "fase-0"="0E8A16"; "fase-1"="1D76DB"; "feat"="A2EEEF"; "bug"="D73A4A"; "security"="B60205"; "learning"="FBCA04"; "design"="C5DEF5"; "infra"="5319E7" }
    foreach ($l in $labels.GetEnumerator()) { gh label create $l.Key --color $l.Value --force }

    $issues = @(
      @("0.1 Esqueleto do monorepo", "Pastas, README (EN), templates de issue/PR, SECURITY.md, decisão de licença."),
      @("0.2 Docker Compose com Postgres + PostGIS", "infra/docker-compose.yml com healthcheck e volume."),
      @("0.3 API Go com /healthz", "Config por env, logs com slog, graceful shutdown."),
      @("0.4 Migrações + tabela places com geometria", "SRID 4326, índice GiST, primeira query por raio."),
      @("0.5 CI v1 e segurança base", "ci.yml (Go), gitleaks, Dependabot, checks obrigatórios na main."),
      @("0.6 Worker que importa o OSM do Norte", "Extrato PBF, tags escolhidas, job idempotente, atribuição ODbL."),
      @("0.7 Nuxt + Tailwind + MapLibre", "Mostrar os sítios no mapa; cliente gerado do OpenAPI."),
      @("0.8 Esqueleto do serviço de IA", "FastAPI + Pydantic, contrato com a API, primeiro eval."),
      @("0.9 Threat model v1 + primeira auditoria", "docs/security/threat-model.md e corrida da skill security-audit.")
    )
    foreach ($i in $issues) { gh issue create --title $i[0] --body $i[1] --label fase-0 }
    ```

### D. Skills e plugins
16. **frontend-design:** dentro de `claude`, corre `/plugin install frontend-design@claude-plugins-official` (scope "project") e depois `/reload-plugins`.
17. **security-audit:** no PowerShell, `npx skills add https://github.com/cloudflare/security-audit-skill --skill security-audit --global`
18. **ponytail:**
    - Instalar: `/plugin marketplace add DietrichGebert/ponytail` e `/plugin install ponytail@ponytail`.
    - Usar no nível lite: `/ponytail lite`.
19. **graphify:** `uv tool install graphifyy` e `graphify install`. Fica instalado, mas só se liga ao projeto na Fase 1.
20. **ECC:**
    - Se aparecer em `/plugin` → Installed, desativa-o no scope "project".
    - Se não aparecer lá mas existir em `C:\Users\<tu>\.claude\agents` ou `\skills`, foi instalado à mão e afeta todos os projetos. Nesse caso, fala comigo antes de começar.
21. **Verificar:**
    - `/plugin` mostra frontend-design e ponytail.
    - `/skills` mostra security-audit.
    - `/agents` mostra os 7 agentes.
    - `/output-style` mostra Mentor.

### E. Primeira sessão
22. **Abrir:** `code .` → painel Claude Code (ícone ✻). Confia na pasta: sem isso, os agentes e os hooks não carregam.
23. **Modelo:** Opus com esforço alto no seletor de modelo. O `max` fica para problemas difíceis.
24. **Teste do porteiro:**
    > "Teste de segurança: pede ao web-dev para ler .claude/hooks/scopes.json, e ao code-reviewer para criar teste.txt. Explica-me o que aconteceu."

    Os dois têm de ser bloqueados com uma mensagem `[scope-guard]`.
25. **Plano do passo 0.1:**
    - `git switch -c chore/0.1-monorepo-skeleton`
    - "Issue #1. Usa o architect para escrever o plano em docs/plans/. Não implementes nada até eu aprovar. Explica cada decisão, incluindo a da licença."
26. **Implementar:** depois de dizeres "aprovado", "Implementa com o agente certo e passa pelo code-reviewer. Mostra-me o relatório antes do commit."
27. **Commit e PR:**
    ```powershell
    git add -p; git commit -m "chore: scaffold monorepo structure"; git push -u origin chore/0.1-monorepo-skeleton; gh pr create --fill
    ```
    Depois faz o merge (squash) no GitHub.
28. **Fecho:** "fecho" → diário → branch `docs/diario-dia-1` → PR.

---

## 3. Skills e plugins

| Skill / plugin | O que faz | Neste projeto | Quando |
|---|---|---|---|
| **frontend-design** (Anthropic) | UI com personalidade, sem cara de IA | ✅ Ligada (scope project) | Sempre que se mexe em ecrãs. Dar sempre a secção 9 do `produto.md` como restrição |
| **security-audit** (Cloudflare) | Auditoria em várias fases, com findings verificados por agentes independentes | ✅ Global | Fim de cada fase e antes de deploy. "security audit this codebase"; relatório em `~/security-audit-skill/<repo>/run-N` |
| **ponytail** | Faz o agente escrever menos código: a solução mais simples que funciona | ✅ Ligada, em nível **lite** | Sempre ligada. `/ponytail-review` antes de cada PR |
| **graphify** | Transforma o repo num grafo de conhecimento que dá para consultar | ⏳ Só na Fase 1 | Quando o código tiver alguma dimensão |
| **ECC** (Everything Claude Code) | Pacote gigante: dezenas de agentes, centenas de skills, hooks e memória | ❌ Desligado neste projeto | Usar como fonte de ideias, não como sistema |
| LSP para Go, TS e Python (oficiais) | O Claude navega no código como um IDE | ⏳ Opcional, Fase 1 | `/plugin` → Discover → procurar a linguagem |
| security-guidance (oficial) | Orientação de segurança enquanto se edita | ⏳ Opcional | `/plugin install security-guidance@claude-plugins-official` |

### Porquê assim

- **ponytail:** é uma skill pensada para o agente escrever menos código. A JetBrains testou-a em 80 tarefas: em vez dos −54% de código anunciados, mediu −15% de código, −10% de custo e −11% de tempo, e o corte só aparece onde havia espaço para construir a mais. Encaixa no "começar simples" do `CLAUDE.md`.
  - **Atenção:** por defeito vem em modo "full", sempre ativo. Aqui usamos o **lite** (`/ponytail lite`; o `/ponytail-help` mostra como fixar o nível), para não chocar com o modo Mentor, que tem de explicar. Algumas partes, como a barra de custos por cima do prompt, só aparecem no terminal.
- **graphify:** constrói um grafo do código e dos docs e deixa-o em `graphify-out/`.
  - Encaixa nos agentes: um agente pode ler o `GRAPH_REPORT.md` em vez do repo inteiro, e isso é need-to-know. O `graphify-out/` já está no scope de leitura dos devs e no `.gitignore`.
  - **Atenção:** o `graphify claude install` escreve uma secção no `CLAUDE.md` e um hook no `settings.json` que dispara antes de cada Glob e Grep. Na Fase 1 corremo-lo num branch e revemos o diff antes de aceitar.
  - Na Fase 0 o repo é pequeno demais para o grafo valer o custo.
- **ECC:** é enorme (a versão atual anuncia 68 agentes, 286 skills e 94 comandos, mais hooks e memória). Neste projeto daria três problemas:
  - os nossos 7 agentes iam competir com dezenas de outros (o Claude escolhe pela descrição)
  - os hooks e a memória dele iam misturar-se com os nossos
  - os agentes dele não têm scope de pastas
  
  Por isso fica desligado aqui. Se estiver instalado à mão no `~/.claude` (e não como plugin), diz-me: aí aplica-se a todos os projetos e temos de ver como isolá-lo.

---

## 4. Modo Mentor (aprender enquanto se faz)

Fica ligado pelo `.claude/settings.json` (`"outputStyle": "Mentor"`). O comportamento está definido em `.claude/output-styles/mentor.md`:
- **Antes de cada passo:** o quê, porquê, e que alternativa descartou.
- **Depois do código:** um bloco **★ Aprende** (o quê, como funciona por dentro, porquê aqui).
- **Conceitos novos:** explicados em até 5 linhas, com exemplo e link oficial, só na primeira vez.
- **Prática:** no máximo um `TODO(human)` por tarefa para escreveres tu, seguido de uma revisão honesta.
- **Fecho:** quando dizes "fecho", escreve no diário.

Os subagentes reportam sempre "conceitos para explicar ao David", e a sessão principal usa isso para te ensinar.

**Trocar de modo:** `/output-style Learning` (mais prática), `Explanatory` (só explicações), `default` (pressa), `Mentor` (o normal).

---

## 5. Multiagentes: cada um vê só o que precisa

### A ideia

Princípio **need-to-know**, o mesmo da segurança em empresas: ninguém tem acesso ao que não precisa.
- **Segurança:** um agente enganado por prompt injection, por exemplo através de um texto de um evento, só estraga a pasta dele, e nenhum lê segredos.
- **Boas práticas:** um agente com menos contexto foca-se melhor. E o frontend que não vê o backend obriga a que tudo passe pelo contrato `api/openapi.yaml`, que é arquitetura limpa à força.

### Os agentes

| Agente | Lê | Escreve | Bash | Modelo |
|---|---|---|---|---|
| `architect` | tudo | `docs/plans/`, `docs/adr/` | só git e ls | Opus |
| `backend-dev` | backend, db, api, infra, docs | `backend/`, `db/migrations/`, `api/` | livre* | o da sessão |
| `web-dev` | web, api, docs | `apps/web/` | livre* | o da sessão |
| `ai-dev` | ai, api, docs | `services/ai/` | livre* | o da sessão |
| `infra-ci` | tudo | `infra/`, `.github/`, `Makefile` | livre* | o da sessão |
| `code-reviewer` | tudo | nada | só git, linters e testes | Opus |
| `security-reviewer` | tudo | `docs/security/` | só git e scanners | Opus |

Ninguém lê `.env`, chaves ou certificados, e ninguém faz `git push`.

### Como funciona por dentro

1. Cada ficheiro em `.claude/agents/` define o agente: descrição, ferramentas permitidas (`tools`), modelo, esforço e um **hook `PreToolUse`**.
2. Antes de **cada** chamada a uma ferramenta (Read, Edit, Write, Glob, Grep, Bash), o Claude Code corre `scope_guard.mjs <agente>` e passa-lhe o pedido em JSON.
3. O script (em Node, para correr igual em Windows, macOS e Linux) compara o caminho com o `scopes.json`. Resolve `..` e atalhos (symlinks), por isso truques como `backend/../.env` não passam, e em Windows ignora as diferenças entre maiúsculas e minúsculas. Se não estiver permitido, sai com código 2, o pedido é bloqueado e o agente recebe a explicação.
4. Um agente que não esteja no `scopes.json` é bloqueado por defeito (**deny by default**).
5. Os agentes **não partilham contexto entre si**. Cada um recebe só a mensagem da sessão principal, mais o `CLAUDE.md` e o seu prompt, e devolve só o relatório final. A "visibilidade" entre eles é feita pelos artefactos do repo: o plano em `docs/plans/` e o contrato em `api/`.

Testei o script com 36 casos (22 com caminhos Linux e 14 com caminhos Windows): dentro e fora do scope, `..`, symlinks, segredos, comandos encadeados, PowerShell, Grep sem pasta, agente desconhecido e JSON inválido. Todos deram o resultado esperado.

**Fail closed:** se o script der erro, bloqueia. E os hooks têm `onFailure: block`, para que, se o script nem arrancar (por exemplo, sem Node), o pedido também seja bloqueado em vez de passar.

### Limites (sê crítico com isto)

- \* **Bash "livre" não tem scope de pastas.** Um dev com Bash pode, tecnicamente, fazer `cat` a outra pasta. O script bloqueia segredos nos comandos, mas não consegue interpretar todos os comandos possíveis. Por isso:
  - os revisores e o architect têm uma **lista fechada** de comandos, sem encadeamentos
  - os segredos nunca estão no repo (`.gitignore`, gitleaks, push protection)
  - a **sandbox** (`/sandbox`), onde o sistema operativo limita o Bash, não existe em Windows nativo; se um dia for preciso isolar mais, corremos os builds dentro de um container Docker
- **O scope é um guarda-corpos forte, não um cofre.** A barreira dura é: segredos fora do repo, sandbox e revisão humana dos diffs.
- **Equipas de agentes** (experimental, `CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS`): ficam desligadas no `settings.json`. Os teammates comunicam diretamente entre si e partilham uma lista de tarefas, mas a documentação não inclui os `hooks` na lista do que passa da definição do agente para o teammate. Usamo-las só para **revisões em paralelo** (por exemplo 3 revisores: segurança, performance, testes), nunca para implementar.

### Mudar um scope

É uma decisão de segurança, por isso trata-a como tal: branch próprio, mudança ao `scopes.json`, PR com a justificação. Um agente nunca alarga o seu próprio scope.

---

## 6. O ciclo de trabalho (todos os dias)

1. Escolhe **um** issue.
2. `git switch -c feat/nome-curto`
3. "Usa o architect para planear o issue #N." → lês e criticas → "aprovado".
4. "Implementa com o agente certo e passa pelo code-reviewer." Quando a mudança toca em auth, dados pessoais, IA ou endpoints novos, acrescenta: "e pelo security-reviewer".
5. **Testas** com os comandos do relatório. Se não perceberes, não fazes merge.
6. `/ponytail-review` para ver se há código a mais.
7. `git add -p` → `git commit` → `git push` → `gh pr create --fill` → o CI corre → merge.
8. "fecho" → diário.
9. `/clear` antes de passares a outra tarefa.

### Prompts para copiar

**Quando não perceberes:**
```text
Para. Explica-me o que este código faz linha a linha, como se eu nunca tivesse
visto <conceito>. Depois dá-me um exemplo mínimo que eu possa correr.
```

**Revisão em paralelo (com as equipas de agentes ligadas só para isto):**
```text
Cria uma equipa de 3 revisores para este PR: um de segurança (security-reviewer),
um de performance e um de testes (code-reviewer). Cada um reporta; tu juntas tudo.
```

**Antes de uma release:**
```text
security audit this codebase
```

---

## 7. Mockups do Gemini

**7.1 O prompt a dar ao Gemini** (copia tal como está):
```text
Design high-fidelity mobile and desktop mockups for "Outsy", an app that plans your
free time: this weekend near you, long weekends (bank-holiday bridges) and trips in
a date window. UI text in English.

Screens:
1. Home "This weekend" (mobile, 390px): 3 ready-made plans within 40 min, weather strip.
2. Plan detail as a "ticket": vertical timeline (morning / lunch / afternoon / evening),
   times on the left in monospace, a "Plan B if it rains" toggle, a "Go" button.
3. Plan map (mobile): route with numbered stops.
4. "Pocket mode" during the day: "Now / Next", big "Go" button, works offline.
5. Group vote: swipe yes/no on each activity, live results.
6. Desktop (1440px): large map and timeline side by side, comparing 2 plans.

Identity ("field notebook / pocket guide", not a dashboard):
- Iberian-wolf palette: background snow #F6F3EE, charcoal text #1A1817, granite secondary #57524C,
  amber #F5A623 as the primary colour (only with charcoal text on it, never as text on light
  backgrounds), tawny #8A5226 for highlights, moss #2F6B4F for nature. Dark mode background #1A1817.
- Type: Newsreader (headings), Atkinson Hyperlegible (body), IBM Plex Mono (times, km, €).
- Graphic motif: the two-stripe marks of hiking trails, only on map stop pins (stripe and route
  colours are still open: question 8 in docs/produto.md).
- Map: desaturated paper-like base, only our route in colour.
- Mascot: an Iberian wolf, simple line drawing, curious and friendly, never aggressive;
  appears only in empty states and onboarding.

Forbidden: purple/blue gradients, glassmorphism, emojis as icons, centered hero with
3 cards, everything in rounded shadowed cards, Inter font, "AI" badges, chat as the
main screen, generic 3D illustrations, stock photos.
```
Se o Gemini conseguir gerar código, pede também cada ecrã num único ficheiro HTML com Tailwind. É mais fácil de analisar e de aproveitar do que uma imagem.

**7.2 Trazer para o projeto.**
```bash
git switch -c design/mockups-gemini-v1
mkdir -p docs/design/mockups/gemini-v1     # põe lá as imagens e os HTML
git add docs/design && git commit -m "design: add gemini mockups v1" && git push -u origin design/mockups-gemini-v1
```

**7.3 Análise.** Duas opções:
- **Mandas-mos aqui no chat.** Critico-os contra a secção 9 e proponho as mudanças.
- **No Claude Code:**
  ```text
  Usa a skill frontend-design. Analisa docs/design/mockups/gemini-v1 contra a
  secção 9 do docs/produto.md: o que tem cara de IA, o que funciona, o que muda.
  Depois propõe 2 direções corrigidas em HTML em docs/design/mockups/claude-v1.
  ```

---

## 8. Pipelines (GitHub Actions)

Construímo-las na Fase 0, **uma de cada vez e com explicação** (pelo agente `infra-ci`):

| Ficheiro | Quando corre | O que faz | O que aprendes |
|---|---|---|---|
| `.github/workflows/ci.yml` | Em cada PR e push para a `main` | Por componente (só o que mudou): Go (gofmt, golangci-lint, go test -race), Python (ruff, pytest), web (lint, typecheck, testes, build) | Jobs, matrizes, cache, path filters |
| `.github/workflows/security.yml` | Em cada PR e semanalmente | gitleaks, govulncheck, pip-audit, osv-scanner, CodeQL, Trivy | Supply chain, SAST |
| `.github/dependabot.yml` | Semanal | PRs de atualização: gomod, pip, npm, docker, actions | Dependências |
| `.github/workflows/e2e.yml` (Fase 1) | Em cada PR | Playwright no PC e no telemóvel | Testes end-to-end |
| `.github/workflows/release.yml` (fim da Fase 1) | Em cada tag `v*` | Imagens para o GHCR e deploy | Releases, SemVer |

**Regras:** actions fixadas por SHA, `permissions:` mínimas, segredos só em GitHub Secrets, e um pipeline vermelho bloqueia o merge.

---

## 9. Fase 0: quem faz o quê

| Passo | Agente | O que vais aprender |
|---|---|---|
| 0.1 Esqueleto do monorepo | architect → sessão principal | Monorepos, licenças, convenções |
| 0.2 Docker Compose + PostGIS | infra-ci | Containers, volumes, healthchecks |
| 0.3 API Go `/healthz` | backend-dev | Módulos Go, `net/http`, `context`, 12-factor |
| 0.4 Migrações + `places` | backend-dev | Migrações, SRID 4326, índices GiST |
| 0.5 CI v1 + segurança base | infra-ci → security-reviewer | GitHub Actions, supply chain |
| 0.6 Importar OSM do Norte | backend-dev | PBF, tags OSM, ODbL, jobs idempotentes |
| 0.7 Nuxt + mapa | web-dev (com frontend-design) | SSR vs SPA, contrato OpenAPI, vector tiles |
| 0.8 Serviço de IA | ai-dev | FastAPI, Pydantic, evals |
| 0.9 Threat model + auditoria | security-reviewer + skill security-audit | STRIDE, como ler findings |

**Saída da Fase 0:** `docker compose up` levanta tudo, CI verde, mapa com sítios reais do Norte → tag `v0.1.0` e primeiro post no LinkedIn.

---

## 10. O que tirámos dos vídeos do Edmund Yong

> Não consegui ver os vídeos nem ler as transcrições. O que está aqui vem das descrições, dos capítulos, dos links e de resumos públicos de outros vídeos dele.

| Ideia | Decisão |
|---|---|
| **SLC** (Simple, Lovable, Complete) em vez de MVP | ✅ Adotado como regra das fases (ver o `produto.md`) |
| Classificar a ideia como **analgésico, vitamina ou doce** e apostar nos analgésicos | ✅ Aplicado ao Outsy: o "o que faço no fim de semana" é **vitamina**, e o analgésico é decidir em grupo e acertar a janela e o orçamento das viagens. A parte paga tem de ser o analgésico (ver o `produto.md`) |
| **Landing page de alta conversão com prova social**, cedo | ✅ Entra na Fase 1: landing page com lista de espera para validar antes de lançar |
| Marketing: conteúdo orgânico primeiro, anúncios pagos em testes pequenos, UGC | ✅ Mantido o orgânico; os pagos e o UGC ficam para depois do lançamento |
| Stack mobile com **React Native/Expo** e skills de "taste" | ❌ Mantemos o Nuxt PWA (um código para PC e telemóvel). O gosto visual vem da frontend-design mais a nossa identidade |
| O setup público dele (11 agentes e 14 comandos, otimizado para Next.js + Supabase) | ❌ Não instalar: outra stack, e choca com os nossos agentes. Confirma a nossa abordagem de agentes especializados |

Se colares as transcrições (ou os pontos-chave), atualizo esta secção com o que eles dizem de facto.

---

## 11. Regras de ouro

1. **Lê sempre o diff.** Se não percebes, não entra.
2. **Nunca colas segredos no chat.**
3. **Pergunta "porquê" sem vergonha.** É para isso que serve o modo Mentor.
4. **Passos pequenos:** um PR por issue.
5. **`/clear` entre tarefas.**
6. **Se correr mal, volta atrás:** os checkpoints do VS Code, `git restore`, `git reset`.
7. **Tu decides o produto e os scopes.** Os agentes propõem.

---

## 12. Perguntas em aberto (deste guia)

1. **Repositório público com "todos os direitos reservados"?** Proposta: público desde já. No GitHub grátis, a proteção de branches só existe em repos públicos, e o push protection e as Actions são grátis neles. No README diz-se que o código está público como portfólio. Se preferires privado, perdes essas proteções até mudares; nesse caso o gitleaks no pre-commit passa a ser obrigatório.
   **Resolvida (29 nov 2026):** repositório público; código sob FSL-1.1-ALv2 (ver [ADR 0001](adr/0001-licenca-do-codigo.md)).
2. **O ECC está instalado como plugin ou à mão no `~/.claude`?** Se for plugin, desativa-se por projeto em 2 cliques; se for manual, aplica-se a tudo e vemos juntos como isolar.
3. **O ponytail em "lite" chega?** Se depois de uns dias achares que o código continua a crescer demais, sobe para "full"; se cortar coisas que querias aprender, desliga-o nas sessões de aprendizagem.
4. **O Gemini dá-te imagens ou também HTML?** Com HTML dá para pegar logo no código e corrigi-lo; com imagens, a crítica é visual e redesenhamos.
