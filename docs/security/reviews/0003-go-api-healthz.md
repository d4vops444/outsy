# Revisão de segurança: #3 API Go com `GET /healthz`

- **Branch:** `feat/0.3-go-api-healthz` (7 commits sobre `main`, de `ef99ff1` a `9fc037e`)
- **Âmbito:** `backend/cmd/api/*.go`, `backend/go.mod`, `api/openapi.yaml`, `backend/README.md`, alterações a `CLAUDE.md`, `README.md` e `api/README.md`
- **Revisor:** agente `security-reviewer`
- **Data:** 2026-11-30

## Resumo

Primeiro servidor HTTP do projeto, bem feito para o que é. Os timeouts estão todos definidos, o bind por defeito é `127.0.0.1`, a config falha fechada e sem valores nas mensagens de erro, o log de pedidos usa o padrão da rota (nunca o caminho nem a query) e há um teste que o garante. Não há dependências externas.

**Nenhum achado alto nem médio.** Há 3 baixos e 4 informativos. Nenhum bloqueia o merge; os baixos podem ficar como issues ou ser corrigidos antes do #4.

## Threat model (STRIDE) da mudança

| Ameaça | O que existe | Estado |
|---|---|---|
| Spoofing | `/healthz` público, sem auth (de propósito) | OK |
| Tampering | Sem dependências; imagem Docker e `govulncheck@latest` sem versão fixa (B3) | Baixo |
| Repudiation | Uma linha por pedido, **mas** um pedido que dê pânico não gera linha (B1) | Baixo |
| Information disclosure | Corpo fixo, sem versão/host; log sem URL. O log de pânicos do `net/http` traz o IP do cliente (B1) | Baixo |
| Denial of service | Timeouts OK; `MaxHeaderBytes` a 1 MB deixa um método de ~1 MB ir parar ao log (B2) | Baixo |
| Elevation of privilege | Processo local; hardening do container no 0.3b | N/A |

## Achados

### B1 (baixa): pânico num handler regista o IP do cliente e salta a linha do log de pedidos

- **Ficheiros:** `backend/cmd/api/main.go:52` (`ErrorLog`) e `backend/cmd/api/http.go:27-38` (`logRequests` sem `defer`)
- **Cenário:** um handler futuro entra em pânico (por exemplo, um nil pointer com um input inesperado). O `net/http` recupera e escreve no `ErrorLog` a linha `http: panic serving <IP>:<porta>: <valor do pânico>` mais o stack trace. O IP do cliente é dado pessoal (RGPD) e dá uma localização aproximada, o que vai contra a regra "localização e dados pessoais nunca em logs". Se o valor do pânico incluir input (`panic(fmt.Sprint(req))`), o input também vai parar ao log. Além disso, como o `logRequests` chama `next.ServeHTTP` sem `defer`, o pânico sobe por ele e esse pedido **não tem linha de acesso**: é exatamente o pedido que mais interessava ver.
- **Hoje:** o `/healthz` não pode entrar em pânico, por isso o risco é só para os próximos endpoints.
- **Correção mínima:** um middleware de recuperação por fora do `logRequests` que faz `defer func(){ if v := recover(); v != nil { if v == http.ErrAbortHandler { panic(v) }; logger.Error("panic", "route", r.Pattern, "stack", string(debug.Stack())); w.WriteHeader(500) } }()`, **sem** `r.RemoteAddr` e sem o valor do pânico (ou só o tipo). Em alternativa, pôr o log do `logRequests` num `defer` com o status 500 quando houver pânico. Revê a decisão do plano 1.5 ("o `net/http` já recupera"): recupera, mas regista o IP.
- **Como testar:** table test com uma rota que faz `panic("x")` atrás do middleware: o log tem `status=500` e `route`, e **não** contém `127.0.0.1` nem `192.0.2.1` (usa `req.RemoteAddr = "192.0.2.1:1234"` no `httptest.NewRequest`).

### B2 (baixa): o método HTTP vai para o log sem limite de tamanho

- **Ficheiros:** `backend/cmd/api/http.go:33` (`slog.String("method", r.Method)`) e `backend/cmd/api/main.go:46-53` (`MaxHeaderBytes` no default, 1 MB)
- **Cenário:** o `net/http` aceita qualquer método que seja um "token" HTTP, e a linha do pedido só está limitada por `MaxHeaderBytes + 4096` (cerca de 1 MB). Um cliente manda `AAAA...(1 MB)... /healthz HTTP/1.1`; o mux responde 405 e o `logRequests` escreve uma linha de log com 1 MB. Em ciclo, sem rate limit, enche o disco ou o agregador de logs (amplificação de log). Não há injeção de linhas: o `net/http` recusa CR/LF no método e o slog escapa os valores.
- **Hoje:** com bind a `127.0.0.1`, só o próprio PC chega lá. Passa a contar quando a API estiver atrás do Caddy.
- **Correção mínima:** registar o método só se for um dos conhecidos (`GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS`), senão `"other"`. Opcionalmente, `MaxHeaderBytes: 16 << 10` (16 KB chega para cookies de sessão e cabeçalhos normais).
- **Como testar:** `httptest.NewRequest(strings.Repeat("A", 100_000), "/healthz", nil)` através do `logRequests`; o log tem `method="other"` e menos de 1 KB.

### B3 (baixa): ferramentas e imagem sem versão fixa nos comandos documentados

- **Ficheiros:** `backend/README.md:26` e `:39` (`govulncheck@latest`), `backend/README.md:36`, `:39`, `:42` e `CLAUDE.md` (secção "Comandos") (`golang:1.27.4` sem digest)
- **Cenário:** `@latest` corre o código mais recente do `golang.org/x/vuln` que o proxy servir, dentro de um container que tem o `backend/` montado com escrita e corre como root. O sumdb garante que uma versão não muda, mas não que a versão nova é benigna. A tag `golang:1.27.4` pode ser re-publicada. Risco baixo (são ferramentas oficiais da Google), mas é o mesmo princípio que o CLAUDE.md exige para as Actions (fixar por SHA).
- **Correção mínima:** `govulncheck@vX.Y.Z` (versão explícita) e `golang:1.27.4@sha256:...`. Pode esperar pelo CI (#5), onde é obrigatório; aí o Renovate/Dependabot atualiza as duas coisas.
- **Como testar:** `grep -n "@latest" backend/README.md CLAUDE.md` não devolve nada; o comando continua a correr.

### I1 (info): sem cabeçalhos de segurança nem `Cache-Control` nas respostas da API

- **Ficheiro:** `backend/cmd/api/http.go:20`
- **Estado:** para um `{"status":"ok"}` fixo com `Content-Type: application/json` não há impacto real. Os 404/405 do `ServeMux` já levam `X-Content-Type-Options: nosniff` (o `http.Error` põe-no).
- **Recomendação para o #4 (primeiro endpoint com dados):** um middleware único que põe `X-Content-Type-Options: nosniff`, `Cache-Control: no-store` (respostas com dados pessoais não podem ficar em caches nem no disco do browser) e `Referrer-Policy: no-referrer`. O `frame-ancestors`/CSP fica no Caddy ou no Nuxt.

### I2 (info): sem verificação do cabeçalho `Host` (DNS rebinding em dev)

- **Ficheiro:** `backend/cmd/api/main.go:46`
- **Estado:** com bind a `127.0.0.1`, um site malicioso aberto no browser do David pode, por DNS rebinding, fazer pedidos a `127.0.0.1:8080` com `Host: atacante.com`. Hoje só lê `{"status":"ok"}`. Passa a importar quando a API local tiver endpoints com dados sem auth (seeds, modo dev).
- **Recomendação:** quando houver endpoints com dados, aceitar só `Host` numa lista (`127.0.0.1:8080`, `localhost:8080`, o domínio de produção), ou garantir que nada responde sem sessão.

### I3 (info): `statusRecorder` regista códigos 1xx como status final

- **Ficheiro:** `backend/cmd/api/http.go:48-54`
- **Estado:** se um handler mandar `103 Early Hints` antes do 200, o log fica com `status=103`. Sem impacto de segurança; só log errado. `Write`, a captura do 200 por defeito, o reencaminhamento de um `WriteHeader` duplicado (o `net/http` avisa no `ErrorLog`) e o `Unwrap()` para o `http.ResponseController` estão corretos.
- **Nota para o streaming:** com o wrapper, `w.(http.Flusher)` deixa de funcionar; usar sempre `http.NewResponseController(w).Flush()`.
- **Correção (se interessar):** `if !s.wroteHeader && code >= 200 { ... }`.

### I4 (info): `Shutdown` não cancela o contexto dos pedidos em curso

- **Ficheiro:** `backend/cmd/api/main.go:70-75`
- **Estado:** correto para hoje. Quando houver handlers longos (geração de plano em streaming), eles só param pelo `srv.Close()` 5 s depois. Nessa altura, ligar `BaseContext` a um contexto cancelado no shutdown, para os handlers pararem as chamadas à IA e à BD a tempo.

## Verificado e sem problemas

- **Timeouts:** `ReadHeaderTimeout` 5 s, `ReadTimeout` 10 s, `WriteTimeout` 15 s, `IdleTimeout` 60 s (`main.go:48-51`). Slowloris e ligações penduradas cobertos. Sem leitura de corpo, por isso o `MaxBytesReader` pode mesmo esperar pelo primeiro endpoint que leia corpo.
- **Bind:** default `127.0.0.1:8080` (`config.go:21`); `:8080`/`0.0.0.0` só por escolha explícita e documentada. O comando Docker publica com `-p 127.0.0.1:8080:8080` (`backend/README.md:42`), por isso a porta não fica aberta à rede.
- **Config:** valida as 3 variáveis, junta todos os erros, falha antes de abrir a porta e as mensagens não ecoam valores (`config.go:24-50`). O erro do `net.Listen` traz o endereço, que não é segredo. Bom hábito já instalado para o `DATABASE_URL` do #4.
- **Métodos:** `"GET /healthz"` serve GET e HEAD; os outros dão 405 com `Allow: GET, HEAD` (testado). Caminhos desconhecidos dão 404.
- **Divulgação de informação:** o corpo é fixo; não há versão, commit, hostname nem estado da BD. O `net/http` não manda cabeçalho `Server`. Um pânico não chega ao cliente (a ligação é fechada), só ao log (ver B1).
- **Logs:** só `method`, `route` (`r.Pattern`), `status` e `duration`; nada de `r.URL`, query, `RemoteAddr`, `User-Agent` nem cabeçalhos. O 404 fica com `route=""`. Há um teste de privacidade com coordenadas na query (`http_test.go:51-97`). Sem injeção de log: o slog escapa os valores em text e JSON, e o método não pode ter CR/LF. O log de arranque só tem endereço, nível e formato.
- **Shutdown:** `NotifyContext` com SIGINT/SIGTERM, `stop()` para o segundo Ctrl+C matar logo, `Shutdown` com 5 s e `Close` de recurso, `ErrServerClosed` tratado como fim normal.
- **Contrato:** `api/openapi.yaml` bate certo com o código (GET, 200, `application/json`, `{"status":"ok"}` com `enum: [ok]` e `additionalProperties: false`). Não documenta 404/405/HEAD, o que é aceitável para um endpoint operacional.
- **Dependências:** `go.mod` sem `require`, sem `go.sum`. Nada para auditar além da toolchain.
- **Segredos:** nenhum no diff (procura manual por `password`, `secret`, `token`, `api_key`, chaves privadas e `postgres://` em `backend/`).

## Scanners

- `gitleaks` e `govulncheck` **não estão instalados** nesta máquina (fora do Docker) e o meu scope não me deixa correr `docker run`. Fiz uma procura manual de segredos. Para fechar:
  - `docker run --rm -v "${PWD}\backend:/src" -v outsy-gomod:/go/pkg/mod -v outsy-gocache:/root/.cache/go-build -w /src golang:1.27.4 go run golang.org/x/vuln/cmd/govulncheck@latest ./...` (verifica a própria stdlib do Go 1.27.4)
  - `docker run --rm -v "${PWD}:/repo" zricethezav/gitleaks:latest git /repo --log-opts=main..HEAD --redact`

## Recomendação

Merge aceitável tal como está. Sugiro abrir um issue "middleware base da API" para o #4 com B1, B2 e I1 juntos (recuperação de pânico sem IP, método normalizado, cabeçalhos de segurança), porque os três mexem no mesmo sítio e devem existir antes do primeiro endpoint com dados pessoais. B3 entra no #5 (CI). Para a auditoria completa da Fase 0, recomendo correr a skill `security-audit` (Cloudflare) no fim da fase.

## Seguimento

Decisão do David a 2026-11-30:

| Achado | Destino |
|---|---|
| B1 | #16 (middleware base da API), antes do #4 |
| B2 | Corrigido neste PR: `logMethod` regista `"other"` para métodos desconhecidos. Teste `TestLogRequestsMethod` |
| B3 | #5 (CI v1) |
| I1 | #16 |
| I2 | Fica em aberto até haver endpoints locais com dados e sem sessão |
| I3 | Corrigido neste PR: os 1xx, exceto o 101, não contam como status final, tal como no `net/http`. Teste `TestStatusRecorder` |
| I4 | Fica em aberto até haver handlers em streaming |

**B3 fechado** (2026-12-02, issue #5, branch `chore/5-ci-security`): `govulncheck` fixado como `tool` no `backend/go.mod` e imagens por digest. Os comandos atuais estão no `backend/README.md` e no `CLAUDE.md`; ver `0005-ci-seguranca.md`.
