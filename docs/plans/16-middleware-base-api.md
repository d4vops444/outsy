# Plano: issue #16, "0.3c Middleware base da API"

Estado: aprovado em 2026-12-02. Cobre os achados **B1** e **I1** de `docs/security/reviews/0003-go-api-healthz.md`. Tem de estar feito antes do #4.

## Objetivo

- **B1:** um pânico num handler responde 500, fica no log de acesso, e o IP do cliente e o valor do pânico nunca são registados.
- **I1:** todas as respostas levam `X-Content-Type-Options: nosniff`, `Cache-Control: no-store` e `Referrer-Policy: no-referrer`.

## O que muda face ao plano do #3

O plano `3-api-go-healthz.md` (secção 1.5) descartou o middleware de recuperação porque "o `net/http` já recupera um pânico por pedido e regista-o no `ErrorLog`". Esse registo inclui o IP e o valor do pânico, e o pedido não fica no log de acesso. Essa decisão fica revertida aqui. O plano 3 não se edita: fica como registo. O `ErrorLog` continua a servir para os erros do servidor que não são pânicos de handlers.

## Composição

Num único sítio, `newHandler` em `http.go`:

```
secureHeaders(recoverPanics(logger, logRequests(logger, mux)))
```

Nenhum middleware entre o `recoverPanics` e o mux pode clonar o `*http.Request`, senão perde-se o `r.Pattern` (a rota nos logs).

## Quem escreve a linha `request`

- **Retorno normal:** o `logRequests`, na instrução a seguir ao `next.ServeHTTP`, **sem `defer`** de propósito.
- **Pânico:** a instrução anterior nunca corre. O `recoverPanics`, que é o único com `recover()`, decide o que fazer e escreve a linha.
- Os dois usam o mesmo helper, `logAccess`, para o formato ser igual.
- Há dois `statusRecorder`: o exterior (`recoverPanics`) e o interior (`logRequests`). As escritas do handler passam pelos dois; no caminho de pânico só se lê o exterior.

Porque não é o `logRequests` a escrever a linha num pânico: um `defer` sem `recover` não vê o valor, e por isso não distingue um `http.ErrAbortHandler` de um pânico normal.

## Casos

Campos da linha `request`: `method`, `route`, `status`, `duration`, mais os extra da tabela. A linha `panic` é `ERROR` e tem `route`, `type` (`%T` do valor) e `stack`.

| Caso | `recoverPanics`, por ordem | Linha `request` | Linha `panic` |
|---|---|---|---|
| Retorno normal | nada | `status` real, sem extras | não |
| Pânico antes de escrever | linha `panic`, `http.Error` 500, linha de acesso | `status=500 panic=true` | sim |
| Pânico depois de escrever | linha `panic`, linha de acesso, `panic(http.ErrAbortHandler)` | `status` real `panic=true aborted=true` | sim |
| `ErrAbortHandler` antes de escrever | linha de acesso, `panic(v)` | `status=0 panic=true aborted=true` | não |
| `ErrAbortHandler` depois de escrever | linha de acesso, `panic(v)` | `status` real `panic=true aborted=true` | não |

- `status=0` quer dizer que nenhum status foi definido.
- O `status` "real" é o que o handler definiu; numa ligação cortada não garante que o cliente o recebeu.
- O corpo do 500 é `text/plain`. O formato JSON de erro é do #4.
- Nenhuma linha leva o `RemoteAddr` nem o valor do pânico.

## Ficheiros

| Ficheiro | Mudança | Quem |
|---|---|---|
| `backend/cmd/api/http.go` | `recoverPanics`, `logAccess`, `newHandler`, stub de `secureHeaders` | backend-dev |
| `backend/cmd/api/http.go` | corpo de `secureHeaders` (`TODO(human)`) | David, depois |
| `backend/cmd/api/main.go` | `Handler: newHandler(logger, routes())` | backend-dev |
| `backend/cmd/api/http_test.go`, `main_test.go` | testes | backend-dev |

Sem mudanças em `api/openapi.yaml` e sem ADR.

O `TODO(human)` aberto e os testes dos cabeçalhos a falhar só podem existir no branch `fix/0.3c-api-base-middleware`. Nada disso chega à `main`.

## Testes e critérios de aceitação

- [ ] Table test sobre o `newHandler` com um mux de teste, um caso por linha da tabela: exatamente uma linha `request` com os campos certos, presença ou ausência da linha `panic`, e o valor relançado quando aplicável.
- [ ] Com `panic("leak-41.15")` e `RemoteAddr = "192.0.2.1:1234"`, o log não contém `192.0.2.1`, `41.15` nem `leak`.
- [ ] Os três cabeçalhos em 200, 404, 405 e 500.
- [ ] `main_test`: o `GET /healthz` real traz `Cache-Control: no-store`.
- [ ] Testes atuais, `gofmt`, `go vet` e `go test` verdes antes do merge.
- [ ] À mão: `curl.exe -i` a `/healthz` e a `/nope` mostra os três cabeçalhos.

## Limites conhecidos

- **`Flush`/`Hijack`:** via `http.ResponseController` passam pelo `Unwrap` sem marcar `wroteHeader`. Antes do primeiro handler em streaming, o `statusRecorder` tem de implementar `FlushError()` e marcar a resposta como começada.
- **Pânico no próprio logger:** pode duplicar a linha `request` ou, dentro do `recoverPanics`, chegar ao `net/http`, que regista o IP.
- **`runtime.Goexit` num handler:** não fica linha `request`.
- **Pânico numa goroutine própria (lançada por um handler):** não passa pelo `recoverPanics`; termina o processo e o runtime escreve o valor e os argumentos no stderr.
- **Respostas geradas pelo próprio `net/http`** (400, 431, `OPTIONS *`): não passam pelos middlewares e não levam os cabeçalhos de segurança.

## Fora de âmbito

B3 (#5), I2 (cabeçalho `Host`), I4 (`BaseContext`), formato JSON de erro (#4), request id.

## Revisões

code-reviewer e security-reviewer (dados pessoais em logs e cabeçalhos de rede).
