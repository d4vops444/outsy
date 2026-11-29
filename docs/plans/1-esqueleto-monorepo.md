# Plano: issue #1, "0.1 Esqueleto do monorepo"

> Autor: architect · 29 nov 2026 · Estado: **aprovado pelo David** (29 nov 2026)
> Branch: `chore/0.1-monorepo-skeleton` (já existe)

## Objetivo

Deixar o repositório com a forma final e a "cara" pública, sem ainda haver código: as pastas da secção "Estrutura" do `CLAUDE.md`, um README em inglês, templates de issue e PR, uma política de segurança (`SECURITY.md`) e a licença decidida.

**Scope (exatamente os 5 itens do issue):**

1. Pastas
2. README (EN, com resumo em PT)
3. Templates de issue e PR
4. `SECURITY.md`
5. Decisão de licença (ficheiro `LICENSE` + ADR 0001)

**Fica de fora, de propósito:** o threat model (#9), as falhas do scope guard no Bash (#10), o Docker Compose (#2), o Go (#3), as migrações (#4), o CI e o Dependabot (#5), o Nuxt (#7) e o Python (#8).

**Contrato `api/openapi.yaml`:** sem mudanças. O ficheiro ainda não existe e nasce com o primeiro endpoint (#3).

**Mudança pendente no `.claude/settings.json`:** já está feita no disco e entra neste branch num commit próprio. Volta a pôr o `outputStyle` (só mudou de sítio no ficheiro) e acrescenta `enabledPlugins` com o `frontend-design` (passo 16 do guia). Este plano não lhe mexe; só o inclui no PR.

---

## 1. Pastas

### Decisão

Criar agora só as pastas de topo de cada área. Cada uma leva um `README.md` curto em inglês (2 ou 3 linhas): o que vai ter e qual o issue que a enche.

| Pasta | Conteúdo do placeholder | Enchida em |
|---|---|---|
| `apps/web/` | Nuxt PWA (desktop + mobile) | #7 |
| `backend/` | Módulo Go: `cmd/api`, `cmd/worker`, `internal/` | #3 |
| `services/ai/` | FastAPI + Pydantic, sem acesso à BD | #8 |
| `db/migrations/` | Migrações SQL versionadas | #4 |
| `api/` | `openapi.yaml`, o contrato entre a web e a API | #3 |
| `infra/` | docker-compose, Caddy, Valhalla, tiles | #2 |

`docs/adr/` não precisa de placeholder: a pasta nasce com o ADR 0001 (secção 6). Não se cria `backend/cmd/...`, `go.mod`, `package.json`, `pyproject.toml` nem nada que seja "andaime" de uma linguagem: isso é dos issues #3, #7 e #8.

### Porquê

- **O Git não guarda pastas vazias**, só ficheiros. Para a pasta existir no repositório tem de ter lá um ficheiro.
- **Um README e não um `.gitkeep`:** o `.gitkeep` é um ficheiro vazio que não explica nada. Um README diz a quem chega (um recrutador, por exemplo) o que vai ali e quando. É também a convenção que o repo já usa (`docs/plans/README.md`, `docs/security/README.md`).
- **Só as pastas de topo:** são estas que os scopes dos agentes (`scopes.json`) referem. Criar subpastas agora seria adivinhar decisões que pertencem a outros planos.

### Alternativas descartadas

- **`.gitkeep` em cada pasta:** funciona, mas não comunica nada.
- **Não criar pastas nenhumas e deixar que cada issue crie a sua:** é a opção mais pequena (zero ficheiros) e é legítima, porque a árvore no README já mostra a estrutura. Descartei-a porque o issue pede "Pastas" explicitamente e porque a estrutura visível no GitHub faz parte da montra. **Se preferires esta, diz**: o plano fica com menos 6 ficheiros.

### Atenção para os issues seguintes

- **#7:** o `nuxi init apps/web` pode queixar-se de a pasta não estar vazia. O web-dev substitui ou apaga o placeholder.
- **#4:** confirmar que a ferramenta de migrações ignora o `README.md` dentro de `db/migrations/`. O goose só lê `.sql` e `.go`; o golang-migrate deve ignorar nomes que não seguem o padrão dele, mas isto não foi verificado.

---

## 2. README (inglês, com resumo em PT no fim)

### Decisão: índice (o texto escreve-se na implementação)

1. **`# Outsy`** + uma frase: *"Plan your free time: weekends, bridges and trips."* Sem ™ nem ®, porque a marca ainda não foi verificada.
2. **Status:** "Phase 0: foundations. Not usable yet." Sem badges de CI: ainda não há CI (chega no #5) e um badge partido ou cinzento fica pior do que nenhum.
3. **What it is:** a ideia de "começar pelo tempo" e a tabela dos três zooms (fim de semana, pontes, viagens), resumida da secção 1 do `produto.md`.
4. **Roadmap:** as fases 0 a 3 numa linha cada, com o critério de saída.
5. **Architecture:** o diagrama mermaid da secção 10 do `produto.md` (o GitHub desenha-o) e uma tabela curta da stack.
6. **Repository layout:** a árvore de pastas com uma linha por pasta.
7. **How it's built:** os agentes do Claude Code com scope por pasta e o hook `scope_guard.mjs`, com link para o `CLAUDE.md` e para `.claude/agents/`. É o ponto mais diferenciador para quem avalia o repositório. **Tem de ser honesto:** é um guarda-corpos, não um cofre (secção 5 do guia), e há falhas conhecidas no Bash (#10).
8. **Security:** uma linha com link para o `SECURITY.md`.
9. **Contributing:** "Issues welcome; not accepting code contributions yet." Uma linha basta, sem `CONTRIBUTING.md`.
10. **License:** uma linha com link para o `LICENSE` e para o ADR 0001.
11. **Resumo em português:** um parágrafo, com nota de que os documentos em `docs/` estão em PT.

### Porquê

- **Sem secção "Getting started" por agora:** ainda não existe nenhum comando que funcione. Instruções que falham são o pior que um recrutador pode encontrar. A secção entra no #2, quando o `docker compose up` existir.
- **Links relativos** (`docs/produto.md`, `SECURITY.md`): funcionam no GitHub, em qualquer fork e se o nome do repo mudar.
- **Sem screenshots nem imagens "em breve":** só quando houver UI.

### Alternativa descartada

Um README longo, que copia o `produto.md`: duplica a informação e fica desatualizado. O README resume e aponta para os documentos.

---

## 3. Templates de issue e PR

### Decisão

| Ficheiro | Formato | Para quê |
|---|---|---|
| `.github/ISSUE_TEMPLATE/bug_report.yml` | Issue form (YAML) | Bugs. Aplica a label `bug` |
| `.github/ISSUE_TEMPLATE/feature_request.yml` | Issue form (YAML) | Ideias. Aplica a label `feat` |
| `.github/ISSUE_TEMPLATE/config.yml` | Config | `blank_issues_enabled: false` + `contact_links` para o reporte privado de vulnerabilidades |
| `.github/pull_request_template.md` | Markdown | Checklist dos PRs |

Os templates ficam em **inglês**, porque são a cara pública (como o README).

**Conteúdo dos forms:**

- **No topo de cada form, um bloco `markdown`:** *"Security issue? Don't file it here, use private reporting. Never paste your location, address, tokens or personal data."* Segue a regra do `CLAUDE.md` de que a localização nunca aparece em sítios públicos.
- **`bug_report`:** o que aconteceu (obrigatório), passos para reproduzir (obrigatório), o que esperavas, dispositivo (dropdown: mobile / desktop) e browser.
- **`feature_request`:** o problema (obrigatório), a proposta e as alternativas. Nota a dizer que o scope segue as fases do `docs/produto.md`.

**Conteúdo do template de PR** (curto, porque uma checklist longa acaba ignorada):

- What / Why
- `Closes #N`
- How to test (comandos exatos)
- Checklist:
  - [ ] tests, lint and scans green
  - [ ] tested on mobile and desktop (if UI)
  - [ ] ADR added (if structural)
  - [ ] no secrets or personal data
  - [ ] security-reviewer ran (if auth, personal data, AI or new endpoints)

### Porquê issue forms e não templates em markdown

- **Campos obrigatórios e dropdowns:** obrigam a ter os dados mínimos para reproduzir um bug.
- **O aviso de segurança e privacidade fica sempre visível:** num template em markdown, quem reporta pode apagá-lo.
- **Ficam no `.github/`** e deixam a raiz limpa.
- **Para os PRs não há escolha:** o GitHub só suporta markdown.

### Alternativas descartadas

- **Templates em markdown:** funcionam no `gh issue create` interativo, mas o texto livre acaba apagado ou ignorado.
- **Um template "Task" para os teus issues de fase:** tu crias esses issues com `gh issue create --title ... --body ...`, que não usa templates. Um template "Task" seria peso morto.

---

## 4. `SECURITY.md` (na raiz, em inglês)

### Decisão: índice

1. **Supported versions:** antes da 1.0, só a `main` é suportada.
2. **Reporting a vulnerability:** pelo **GitHub private vulnerability reporting** (separador Security → "Report a vulnerability"). Nunca por issue público. **Não se põe e-mail nenhum.** Se um dia quiseres um, a decisão é tua e acrescenta-se depois.
3. **What to include:** o componente afetado, os passos para reproduzir, o impacto e, se houver, uma proposta de correção.
4. **What to expect:** projeto de uma pessoa, resposta *best effort*. O prazo para acusar a receção é decisão tua (proponho "within 7 days"). Divulgação coordenada depois da correção. Sem bug bounty.
5. **Scope:** dentro do scope está o código deste repositório. Fora do scope ficam os serviços de terceiros (Claude API, OSM, Open-Meteo), DoS volumétrico e engenharia social.
6. **Good faith:** uma frase a dizer que a investigação feita de boa-fé, dentro destas regras, é bem-vinda.

### Porquê

- **Na raiz:** é o sítio mais visível. O GitHub reconhece a raiz, `.github/` e `docs/`, e mostra o ficheiro no separador Security e na barra lateral do repo.
- **Reporte privado do GitHub e não um e-mail:** não expõe dados pessoais, fica tudo registado junto do código e permite criar logo o advisory e o CVE.

### Passo manual (obrigatório antes do merge)

Ativar o reporte privado de vulnerabilidades em Settings → Code security → Private vulnerability reporting. Também dá pelo terminal (ver os testes). **Sem isto, o `SECURITY.md` aponta para um canal que não existe** e quem quiser reportar acaba por abrir um issue público.

### Alternativa descartada

`SECURITY.md` em `.github/`: fica no scope do infra-ci, o que é cómodo, mas é menos visível. A visibilidade conta mais.

---

## 5. Licença

> **Isto é decisão tua, David.** Este plano compara as opções e faz uma recomendação, mas não decide. Também não é aconselhamento jurídico: se o Outsy virar negócio a sério, vale a pena uma conversa com um advogado.

### A tua situação

- **Montra:** o código tem de estar visível e de impressionar recrutadores. Qualquer licença serve para isso, porque eles leem o código e não o reutilizam. O que impressiona é **a decisão estar fundamentada num ADR**, não a licença em si.
- **Talvez produto:** freemium com um plano Pro (secção 13 do `produto.md`). A vantagem competitiva está nos dados curados, no conhecimento local, na marca e na operação, mais do que no código.
- **Assimetria importante:** passar de restritiva para permissiva é fácil. O contrário não funciona: o que já publicaste com MIT fica MIT para sempre (só as versões novas podem mudar). Como és o único autor, podes relicenciar as versões futuras quando quiseres.
- **O estado atual já é "todos os direitos reservados":** o repo é público e não tem `LICENSE`. Não há urgência nem se perde nada à espera, porque nada foi licenciado.
- **A licença do código não mexe nos dados:** as obrigações da ODbL do OSM (atribuição e share-alike na base de dados) aplicam-se de qualquer forma.
- **A marca "Outsy" ainda não foi verificada.** Nenhuma destas licenças dá direitos sobre a marca. Sugestão: o licenciante é **"David Correia"** e não "Outsy", para que, se o nome mudar, o `LICENSE` não mude.
- **Dependências previstas:** Nuxt (MIT), MapLibre (BSD-3), FastAPI (MIT), Valhalla (MIT), pgx (MIT); o PostGIS é GPL, mas corre como servidor à parte e não é ligado ao nosso código. Tudo indica que são compatíveis com qualquer uma das opções. A confirmar à medida que cada dependência entrar.
- **Nota honesta:** o código é escrito em grande parte com o Claude, e em algumas jurisdições ainda não é claro até onde o código gerado por IA tem proteção de direitos de autor. Isto enfraquece o argumento "proteger" das licenças restritivas, sem o anular.

### Comparação

| Opção | Prós | Contras | Para ti |
|---|---|---|---|
| **MIT** | A mais simples e conhecida; dá para dizer "open source" | Qualquer pessoa pode alojar um clone comercial; não fala de patentes nem de marcas | Ótima para a montra, fraca para o produto. Irreversível para o que já foi publicado |
| **Apache-2.0** | Open source (OSI); concessão explícita de patentes; a secção 6 diz que **não dá direitos sobre a marca** | Texto longo, ficheiro `NOTICE` opcional; mesmo risco de clone que a MIT | A melhor das permissivas para o teu caso |
| **AGPL-3.0** | Open source; quem alojar uma versão modificada como serviço tem de publicar o código (secção 13) | Muitas empresas proíbem AGPL; aceitar contribuições exige CLA para poderes manter dupla licença; não impede um clone que publique o código | Protege pouco o que importa (dados e marca) e complica tudo o resto |
| **FSL-1.1-ALv2** (Functional Source License, da Sentry) | Código visível; qualquer uso é permitido **exceto concorrer comercialmente**; cada versão passa a **Apache-2.0 ao fim de 2 anos**; tem cláusula de marca; foi feita para este caso ("Fair Source") | Não é open source (OSI): nos posts tens de dizer "source-available"; é recente e menos conhecida; o GitHub mostra-a como "Other" | Protege o produto nos anos em que isso conta, e a montra fica igual |
| **BSL 1.1** (MariaDB, HashiCorp) | A mesma ideia da FSL, com prazo configurável até 4 anos | Mais parâmetros para escolher (Additional Use Grant, Change Date); ficou com má fama depois da HashiCorp | A FSL faz o mesmo de forma mais simples |
| **PolyForm Shield / Noncommercial** | Textos curtos e claros | A Noncommercial impede qualquer uso comercial (até o teu, se tiveres sócios); nenhuma das duas passa a open source mais tarde | Restringe mais do que precisas |
| **Sem licença** ("todos os direitos reservados") | Proteção máxima; zero decisões agora; totalmente reversível | Ninguém pode legalmente correr, copiar ou modificar o código, nem para o avaliar localmente; sem licença de entrada, aceitar PRs fica juridicamente confuso; parece "por acabar" | É o estado atual. É defensável como "ainda não decidi", mas fraco como decisão final |

### Recomendação

**FSL-1.1-ALv2.** É a única opção que cumpre as duas metas ao mesmo tempo:

- **Montra:** o código fica visível e qualquer pessoa o pode correr e estudar.
- **Produto:** um concorrente não pode alojar o Outsy comercialmente durante 2 anos por versão.

Respeita também a assimetria: se mais tarde quiseres abrir, passas para Apache-2.0 nas versões novas.

**Segunda escolha:** Apache-2.0, se para ti contar mais poder dizer "open source" (por exemplo nos posts do LinkedIn) do que proteger contra clones. É um risco real mas pequeno num projeto desta fase.

**Se não quiseres decidir já:** fica sem `LICENSE` por agora, o ADR 0001 regista "todos os direitos reservados, rever antes da beta fechada" e o resto deste PR avança na mesma.

### Como se cria o ficheiro (na implementação)

- **Nunca se escreve nem se resume o texto de uma licença à mão:** copia-se o texto oficial, palavra por palavra, e só se preenchem os campos do licenciante e do ano.
- **Apache-2.0 ou MIT:** `gh api licenses/apache-2.0 --jq .body > LICENSE` (ou `licenses/mit`), e depois preencher o ano e o nome.
- **FSL:** o texto oficial está em https://fsl.software (variante "FSL-1.1-ALv2"). Ainda não confirmei o URL exato do ficheiro em bruto.

### Rascunho do ADR (não criar ainda)

Depois de decidires, o architect cria `docs/adr/0001-licenca-do-codigo.md` com este conteúdo (ajustado à tua escolha):

```markdown
# 0001. Licença do código

- Estado: Proposto  <!-- passa a "Aceite" quando o David decidir -->
- Data: 2026-11-29
- Decisor: David Correia

## Contexto

O Outsy é, ao mesmo tempo, o projeto-montra do David (código público, avaliado por
recrutadores) e um possível produto freemium (docs/produto.md, secção 13). O repositório
é público desde o primeiro commit e, sem LICENSE, está em "todos os direitos reservados".
A marca "Outsy" ainda não foi verificada. Os dados do OSM têm a sua própria licença (ODbL),
independente da do código. Passar de uma licença restritiva para uma permissiva é fácil;
o contrário não funciona para versões já publicadas.

## Decisão

O código é licenciado sob <FSL-1.1-ALv2 | Apache-2.0 | ...>, com licenciante "David Correia".
<Se FSL: cada versão passa a Apache-2.0 dois anos depois de publicada.>

## Alternativas consideradas

- MIT: a mais simples, mas permite clones comerciais e é irreversível.
- Apache-2.0: open source, com concessão de patentes e cláusula de marca; mesmo risco de clone.
- AGPL-3.0: protege pouco os dados e a marca e complica as contribuições (CLA).
- BSL 1.1 / PolyForm: mesma ideia da FSL, mas com mais parâmetros ou mais restritivas.
- Sem licença: protege ao máximo, mas ninguém pode correr o código e as contribuições ficam
  juridicamente confusas.

## Consequências

- README e posts: "source-available" (FSL) ou "open source" (Apache).
- Contribuições externas: por agora não se aceitam; se um dia se aceitarem, decidir DCO ou CLA.
- Rever esta decisão antes da beta fechada, ou se o projeto passar a aceitar contribuições.
```

---

## 6. Ficheiros, por ordem, e quem é o dono de cada um

| # | Ficheiro | Dono | Nota |
|---|---|---|---|
| 1 | `docs/plans/1-esqueleto-monorepo.md` | architect | Este plano (já escrito) |
| 2 | `.claude/settings.json` | sessão principal | Mudança pendente, só se faz commit. Nenhum agente tem (nem deve ter) scope em `.claude/` |
| 3 | `apps/web/README.md`, `backend/README.md`, `services/ai/README.md`, `db/migrations/README.md`, `api/README.md`, `infra/README.md` | sessão principal | Placeholders de 2 ou 3 linhas. A partir daí passam para o dono da área (web-dev, backend-dev, ai-dev, infra-ci) |
| 4 | `README.md` | sessão principal | Raiz: **nenhum agente tem scope de escrita na raiz** |
| 5 | `SECURITY.md` | sessão principal | Raiz, mesma razão |
| 6 | `.github/ISSUE_TEMPLATE/bug_report.yml`, `feature_request.yml`, `config.yml`, `.github/pull_request_template.md` | sessão principal (ver nota) | `.github/` é a área do infra-ci |
| 7 | `LICENSE` | sessão principal | Só depois de decidires; texto oficial |
| 8 | `docs/adr/0001-licenca-do-codigo.md` | architect | Só depois de decidires |
| 9 | `docs/GUIA-ARRANQUE.md` (secção 12, pergunta 1) | sessão principal | Marcar como resolvida, com link para o ADR 0001. A pergunta é sobre "público com todos os direitos reservados" |

**Porque é que a sessão principal faz quase tudo:**

- A secção 9 do guia já prevê para o 0.1 "architect → sessão principal".
- Os ficheiros da raiz e os placeholders não cabem no scope de nenhum agente. Os placeholders cabem, um em cada área, mas lançar 4 agentes para escrever 6 READMEs de 2 linhas é exatamente o "delegar o trivial" que o `CLAUDE.md` proíbe.
- A regra "um ficheiro, um dono" mantém-se: cada ficheiro da tabela tem um só dono nesta tarefa.

**Nota sobre o `.github/`:** pela tabela de agentes, o `.github/` é do infra-ci. Os templates são markdown e YAML sem lógica nenhuma, por isso proponho que a sessão principal os escreva. **Se preferires manter a separação por áreas à risca**, delega-se o ponto 6 no infra-ci (é uma única chamada) e a sessão principal não lhes toca.

**Depois da implementação:** code-reviewer, que revê o diff, os links e o YAML. O security-reviewer não é obrigatório, porque não há auth, dados nem endpoints. Uma leitura rápida do `SECURITY.md` por ele é opcional.

**Pedidos de acesso:** nenhum. Não é preciso mudar o `scopes.json`.

---

## 7. Riscos de segurança (STRIDE rápido)

| Ameaça | Aplica-se? | Mitigação |
|---|---|---|
| **S**poofing | Não (não há auth) | — |
| **T**ampering | Pouco | Os templates não correm código; sem Actions neste PR |
| **R**epudiation | Não | — |
| **I**nformation disclosure | **Sim** | O README, o `SECURITY.md` e os templates não têm e-mail pessoal, localização nem detalhes de infraestrutura. Os forms avisam para não colar dados pessoais nem tokens |
| **D**enial of service | Não | — |
| **E**levation of privilege | Não | — |
| *Canal de reporte inexistente* | **Sim** | Ativar o reporte privado **antes** do merge (secção 4) |

---

## 8. Como testar à mão (PowerShell)

**Antes do commit:**

```powershell
git status
git diff --stat main
Get-ChildItem -Recurse -Filter README.md -Name -Exclude node_modules   # tens de ver os 6 placeholders
code README.md        # depois Ctrl+Shift+V para pré-visualizar (o mermaid só é desenhado no GitHub)
```

**Reporte privado de vulnerabilidades** (ou pelo browser em Settings → Code security):

```powershell
gh api -X PUT repos/{owner}/{repo}/private-vulnerability-reporting
gh api repos/{owner}/{repo}/private-vulnerability-reporting          # tem de devolver {"enabled":true}
```

**Depois do push, no branch:**

```powershell
gh browse --branch chore/0.1-monorepo-skeleton
```

- Lê o README tal como o GitHub o mostra e confirma que o diagrama aparece e que os links funcionam.
- Abre cada `.yml` em `.github/ISSUE_TEMPLATE/`. Ainda não confirmei se o GitHub mostra uma pré-visualização ou os erros do form na vista do ficheiro.

**Depois do merge** (os templates de issue só ficam ativos no branch por defeito):

```powershell
gh issue create --web                        # tens de ver Bug report, Feature request e o link de segurança
gh repo view --json licenseInfo              # Apache aparece como "apache-2.0"; FSL deve aparecer como "other"
```

No separador Security → Policy tens de ver o `SECURITY.md`.

### Commits e PR

**Branch:** `chore/0.1-monorepo-skeleton`

**Commits** (pequenos, para os poderes rever um a um):

1. `chore: enable frontend-design plugin in project settings`
2. `docs: add plan for monorepo skeleton`
3. `chore: scaffold monorepo folders with placeholder READMEs`
4. `docs: add README and security policy`
5. `chore: add issue forms and pull request template`
6. `chore: license under <licença> (ADR 0001)`: o `LICENSE`, o ADR e a atualização do guia

**PR:**

- **Título:** `chore: scaffold monorepo skeleton`. Com o squash merge só o título do PR fica na `main`, por isso é ele que tem de seguir os Conventional Commits.
- **Corpo:** `Closes #1`.
- **Atenção ao `--fill`:** o `gh pr create --fill` deve preencher o corpo a partir dos commits e ignorar o template (não confirmado). Para veres o template a funcionar, usa `gh pr create --web`.

---

## 9. Opcional / fora de scope

- **`.editorconfig`:** o gofmt, o prettier e o ruff já vão impor o formato; reavaliar no #3 ou no #7.
- **`.env.example`:** ainda não há variáveis de ambiente; nasce no #2 ou no #3, com a primeira.
- **`CODEOWNERS`:** só há um revisor humano, por isso não acrescenta nada.
- **`CONTRIBUTING.md` e `CODE_OF_CONDUCT.md`:** ainda não há comunidade; chega uma linha no README.
- **`docs/adr/README.md` ou um template de ADR:** o formato já está definido no `CLAUDE.md`.
- **Atribuição ao OSM no README:** só faz sentido quando houver dados do OSM (#6).
- **Alterações ao `.gitignore` e ao `.gitattributes`:** já existem e chegam.

---

## Perguntas em aberto para o David

1. **Licença:** FSL-1.1-ALv2 (recomendada), Apache-2.0, ou adiar com "todos os direitos reservados"? É a única decisão que bloqueia os ficheiros 7 a 9.
   **Resolvida:** FSL-1.1-ALv2 (ver `docs/adr/0001-licenca-do-codigo.md`).
2. **Pastas:** placeholders com README (proposta) ou nenhuma pasta até cada issue (opção mínima)?
   **Resolvida:** placeholders com README.
3. **`.github/`:** escreve a sessão principal (proposta) ou o infra-ci, para manter as áreas à risca?
   **Resolvida:** escreve a sessão principal.
4. **Língua dos issues:** os templates ficam em inglês, mas os issues da Fase 0 estão em português. Continuas a escrever os teus em PT?
   **Resolvida:** sim, os issues do David continuam em PT; os templates ficam em EN.
5. **`SECURITY.md`:** que prazo de resposta queres prometer? Proposta: acusar a receção em 7 dias, *best effort*.
   **Resolvida:** acusar a receção em 7 dias, *best effort*. O reporte privado de vulnerabilidades já está ativo no repo.
6. **Contribuições:** confirmas "issues sim, código ainda não"?
   **Resolvida:** sim.
7. **Marca:** enquanto a verificação de "Outsy" estiver pendente, o README não usa ™ e o licenciante é o teu nome. Se o nome mudar, só o README e o nome do repo mudam.
   **Resolvida:** licenciante "David Correia" (ADR 0001); README sem ™.
