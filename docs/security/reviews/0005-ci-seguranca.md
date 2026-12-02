# Revisão de segurança: #5 CI v1 e segurança base

- **Branch:** `chore/5-ci-security` (nada commitado)
- **Âmbito:** `.github/workflows/ci.yml`, `.github/dependabot.yml`, `backend/{go.mod,go.sum,README.md}`, `CLAUDE.md` ("Comandos"), `docs/plans/5-ci-seguranca.md`
- **Revisor:** agente `security-reviewer`
- **Data:** 2026-12-02

## Veredicto

**Aprovado.** Sem achados críticos nem altos. O média e os dois baixos da primeira passagem têm correção no diff. Há uma nota nova (N1), que não bloqueia.

## Threat model (STRIDE)

| Ameaça | O que existe | Estado |
|---|---|---|
| Spoofing | Checks obrigatórios presos à origem GitHub Actions | Por configurar (depois do merge) |
| Tampering | Action por SHA, imagens por digest, `go.sum` | OK; um PR pode mudar os próprios checks (A3) |
| Repudiation | Retirar um check no ruleset fica registado no PR (procedimento) | Depende de disciplina |
| Information disclosure | `--redact`, `persist-credentials: false`, sem segredos no workflow | OK |
| Denial of service | `timeout-minutes: 10`; CVE sem correção bloqueia merges | OK (A1) |
| Elevation of privilege | `pull_request`, `contents: read`, só Actions da GitHub | OK |

## Achados da primeira passagem

### A1 (média): o bypass de admin abria mais do que o preciso. Fechado no plano

- **Ficheiro:** `docs/plans/5-ci-seguranca.md:17` e `:240`
- **Cenário:** com o admin na bypass list, um merge urgente podia passar por cima de todos os checks (incluindo o gitleaks) e da exigência de PR.
- **Correção no diff:** último recurso é retirar só o check `govulncheck`, fazer o merge e repor, com motivo e ID no PR. Bypass list vazia.
- **Como testar (depois do merge):** `gh api repos/d4vops444/outsy/rules/branches/main` mostra os 3 checks; em Settings, Rules, a bypass list está vazia. Repetir o primeiro comando sempre que se usar o último recurso.
- **Nota:** o procedimento só está no plano; o "Updating Go" do `backend/README.md` não o menciona.

### A2 (baixa): o govulncheck ficava sem atualizações. Mitigado, falta prova

- **Ficheiro:** `.github/dependabot.yml:6-10`, `backend/README.md:64`
- **Cenário:** o `x/vuln` está como `// indirect`; sem PRs, a ferramenta envelhece sem aviso.
- **Correção no diff:** `allow` com as diretas e `golang.org/x/vuln` (indireta), mais o passo manual em "Updating Go".
- **Como testar:** em Insights, Dependency graph, Dependabot, o `gomod` corre sem erros; quando sair um `x/vuln` mais novo que `v1.10.0` (e passados os 7 dias de cooldown), aparece um PR. Até lá, o passo manual é a única garantia.

### A3 (baixa): um PR pode enfraquecer os próprios checks. Risco aceite, com regra manual

- **Ficheiro:** `backend/README.md:68`, `.github/workflows/ci.yml:17-77`
- **Cenário:** um PR troca o comando de um job por `true`, ou acrescenta um `.gitleaksignore`; o check fica verde com o mesmo nome.
- **Correção no diff:** revisão manual de `.github/`, `.gitleaks.toml`, `.gitleaksignore` e comentários `gitleaks:allow`. É um controlo de processo, não técnico.
- **Resolvido neste PR:** as linhas `tool` e `replace` do `go.mod` passaram a constar da regra, em `backend/README.md` ("Updating Go") e em `docs/plans/5-ci-seguranca.md` (ajuste 4). A falha descrita a seguir é a que existia.
- **Faltava na regra:** o `backend/go.mod`. Um `replace golang.org/x/vuln => ./falso` ou uma mudança na linha `tool` também esvazia o check. Correção: acrescentar à frase "as linhas `tool` e `replace` do `go.mod`".
- **Como testar:** a frase cobre estes caminhos; em cada PR, `git diff --stat main...HEAD` para ver se algum foi tocado.

### Mensagem no step da versão Go

`.github/workflows/ci.yml:30-34`: quando a imagem e o `go.mod` divergem, o step diz as duas versões e onde corrigir. Confirmado por leitura.

## Nota nova

### N1 (info): o `allow` pode também filtrar PRs de segurança de módulos indiretos

- **Ficheiro:** `.github/dependabot.yml:7-10`
- **Cenário:** no #4 entra o `pgx`, que traz módulos indiretos. Sai um CVE num deles e o Dependabot não abre o PR de segurança, porque o `allow` só deixa passar as diretas e o `x/vuln`.
- **Certeza:** vem do meu conhecimento da documentação (o `allow` aplica-se também a atualizações de segurança). **Não verificado.**
- **O que ainda protege:** os alertas do Dependabot (por confirmar que estão ligados) e o `govulncheck`, que apanha o código vulnerável alcançável.
- **Correção:** nada neste PR. No #4, confirmar na documentação e, se for assim, trocar para `dependency-type: all` (com grupos, para reduzir o ruído).
- **Como testar:** no #4, um alerta num módulo indireto gera um PR, ou o log do Dependabot diz porque não.
- **Seguimento:** a tratar na issue #4. Nota deixada na #4 em 2026-12-02.

## O B3 da revisão 0003

Fechado. Procura minha: nenhum `@latest` nos comandos de `backend/README.md`, `CLAUDE.md` e `.github/`; todas as referências a `golang:1.27.4` têm o mesmo digest; `x/vuln v1.10.0` fixado em `go.mod` e `go.sum`.

## Verificações

**Feitas por mim (leitura, `git status`, `git diff`, procura):** o descrito acima; `permissions: contents: read`; sem `pull_request_target`; `actions/checkout` por SHA; gitleaks com histórico completo, `--network none`, montagem só de leitura e `--redact`. Sem segredos no diff (leitura manual). O `gitleaks` não está instalado nesta máquina; não corri nenhum scanner.

**Feitas pela sessão principal (não corridas por mim):**

- SHA do `actions/checkout` v7.0.1 e digests de `golang:1.27.4` e gitleaks v8.30.1 conferidos na origem.
- `gofmt`, `go vet`, `go test -race` e `govulncheck` verdes em Docker.
- gitleaks no histórico: 31 commits, sem achados.
- `check-jsonschema` 0.40.0 (Dependabot e workflows) e `actionlint` 1.7.12 sem erros.
- Definições das Actions por `gh api`: `allowed_actions: selected`, `sha_pinning_required: true`, `github_owned_allowed: true`, `verified_allowed: false`, token só de leitura.

## Por provar

- CI a correr no GitHub: os 3 jobs verdes e a prova de falha (C8 a C12 do plano).
- Dependabot real: os 3 ecossistemas sem erros, o `allow` do `gomod` e a leitura da tag `18-3.6`. Validar o esquema não prova o comportamento.
- David: aprovação para contribuidores externos, secret scanning, push protection e alertas do Dependabot.
- Depois do merge: ruleset com os checks obrigatórios (C13 e C15).

## Pendente fora deste PR

Os ficheiros em `.claude/` ainda usam `govulncheck` em vez de `go tool govulncheck`. Vai num PR à parte.
