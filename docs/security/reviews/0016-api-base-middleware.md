# Revisão de segurança: #16 middleware base da API

- **Branch:** `fix/0.3c-api-base-middleware` (diff não commitado)
- **Âmbito:** `backend/cmd/api/{http.go,main.go,http_test.go,main_test.go}`; plano `docs/plans/16-middleware-base-api.md`
- **Revisor:** agente `security-reviewer`
- **Data:** 2026-12-02

## Veredicto

**Aprovado com condições.** Corrigir S1 antes do merge. S2 e S3 são pequenos e devem ir no mesmo PR. Nenhum achado crítico nem alto.

## O que foi verificado e como

- **Corrido:** `git diff` e `git status`. `gitleaks` e `govulncheck` foram tentados e não estão instalados. Nenhum código nem teste foi executado (o scope só permite git e scanners; o Smart App Control bloqueia o `go test`).
- **Por leitura:** todo o resto. O comportamento da stdlib (traceback, `http.Error`, `net/http`) vem do meu conhecimento do Go; o código-fonte da stdlib está fora do meu scope.

## Threat model (STRIDE)

| Ameaça | Estado |
|---|---|
| Spoofing, Elevation of privilege | Sem auth nem recursos nesta mudança |
| Tampering | Sem dependências novas |
| Repudiation | Pedidos com pânico passam a ter linha de acesso. OK |
| Information disclosure | S1 (argumentos no stack), S2 (cabeçalhos no 500) |
| Denial of service | S3, sem impacto prático |

## Achados

### S1 (média): o `debug.Stack()` regista valores de argumentos

- **Ficheiro:** `backend/cmd/api/http.go:62`
- **Cenário:** um handler futuro chama `search(ctx, lat, lon float64, userID int64)` e entra em pânico lá dentro. O traceback imprime as palavras dos argumentos em hexadecimal. Um `float64` são os bits IEEE-754, que se descodificam diretamente para a coordenada; um ID inteiro lê-se tal e qual; um token `[16]byte` aparece byte a byte, em parte (o traceback trunca ao fim de cerca de 10 elementos). De uma `string` sai só o ponteiro e o comprimento. Nem sempre os valores são fiáveis (inlining, `?` em valores possivelmente obsoletos), mas podem ser. Quem lê os logs recupera localização ou IDs, contra a regra do `CLAUDE.md`.
- **Correção:** a proposta do code-reviewer (`runtime.CallersFrames`) chega. Também deixa de fora o cabeçalho da goroutine, que no Go recente pode incluir labels do `pprof`.

```go
// stackOf lists function, file and line only: debug.Stack also prints argument values.
func stackOf() string {
	pcs := make([]uintptr, 64)
	frames := runtime.CallersFrames(pcs[:runtime.Callers(2, pcs)])
	var b strings.Builder
	for {
		f, more := frames.Next()
		fmt.Fprintf(&b, "%s %s:%d\n", f.Function, f.File, f.Line)
		if !more {
			return b.String()
		}
	}
}
```

- **Como testar:** handler que chama uma função `//go:noinline` com `(41.15, 12345)` e que faz pânico. O `stack` tem o nome dessa função e **não** contém `0x`. Tem de falhar com o `debug.Stack()` atual.
- **Nota sobre o teste atual:** `TestPanicPrivacy` (`http_test.go:317-336`) procura `41.15` em texto, por isso não apanha o valor em hexadecimal.

### S2 (baixa): cabeçalhos definidos antes do pânico seguem no 500

- **Ficheiro:** `backend/cmd/api/http.go:64-65`
- **Cenário:** o `http.Error` troca o `Content-Type`, o `Content-Length` e o `nosniff`, e mantém o resto. (a) Um handler de login põe o `Set-Cookie` da sessão e entra em pânico a seguir: o cliente recebe um 500 com uma sessão válida. (b) Um handler põe `Cache-Control: public, max-age=3600`: o 500 fica guardável em caches e o `no-store` perde-se. (c) `Content-Encoding: gzip` com corpo em texto simples parte a resposta. `Location`, `ETag` e `Content-Disposition` também passam.
- **Correção:** melhor do que a lista de cabeçalhos a apagar, que deixa passar os que ninguém se lembrou. Guardar os cabeçalhos antes do handler e repô-los:

```go
before := w.Header().Clone() // before next.ServeHTTP
// ...inside the !rec.wroteHeader branch, before http.Error:
h := rec.Header()
clear(h)
maps.Copy(h, before)
```

- **Como testar:** handler que põe `Set-Cookie`, `Cache-Control: public`, `Content-Encoding: gzip` e `Location`, e faz pânico. Em `rr.Result().Header` os três primeiros e o `Location` não têm os valores do handler, e os três cabeçalhos de segurança estão certos.

### S3 (info): `WriteHeader` com código inválido marca a resposta como começada

- **Ficheiro:** `backend/cmd/api/http.go:123-131`
- **Cenário:** `w.WriteHeader(42)` marca os dois `statusRecorder` e só depois o `net/http` entra em pânico. O `recoverPanics` julga que a resposta começou e corta a ligação em vez de responder 500; o log fica com `status=42 aborted=true`.
- **Impacto de segurança:** nenhum relevante. Falha fechado: nada é enviado, nem cabeçalhos. Só um código derivado de input permitiria a um cliente provocar isto, e apenas na própria ligação. É um problema de correção (500 perdido, status falso no log).
- **Correção:** chamar `s.ResponseWriter.WriteHeader(code)` primeiro e registar depois.
- **Como testar:** handler com `w.WriteHeader(42)`: resposta 500, linha `request` com `status=500` e sem `aborted`.

## Informativo

- **Pânico numa goroutine ou erro fatal do runtime:** além de terminar o processo (limite já no plano), o runtime escreve no stderr o valor do pânico e os argumentos. O middleware não cobre isto; o limite conhecido do plano devia dizê-lo.
- **`Flush` via `ResponseController`** (`http.go:115-116`): o limite está documentado. Tem de ser resolvido antes do primeiro handler em streaming, senão um pânico depois do `Flush` acrescenta o texto do 500 a uma resposta 200.
- **Respostas geradas pelo próprio `net/http`** (`OPTIONS *`, 400 e 431) não passam pelos middlewares: não levam os cabeçalhos nem linha de acesso. Sem dados, sem ação.
- **Fora de segurança, não verificado:** o comentário de `secureHeaders` (`http.go:32-35`) não tem a linha `//` vazia antes do bloco indentado; o `gofmt` deve assinalar o ficheiro.

## Sem problemas (por leitura)

- O valor do pânico não é registado, só o tipo (`%T`); o `RemoteAddr` e o `r.URL` não aparecem em nenhuma linha.
- `ErrAbortHandler` é relançado e o `net/http` não o regista.
- Os três cabeçalhos são postos antes do handler, no middleware mais exterior.
- `main.go:47` usa o `newHandler`.
- Nenhum segredo no diff (leitura manual). `go.mod` sem dependências.

## Por fechar

- `gofmt`, `go vet`, `go test` (comando Docker do `CLAUDE.md`).
- `govulncheck` e `gitleaks` via Docker (comandos na revisão `0003-go-api-healthz.md`).

## Resolução

Corrigido no mesmo branch, depois desta revisão (os números de linha acima referem-se ao código anterior). Testes em `backend/cmd/api/http_test.go`; `gofmt`, `go vet` e `go test` verdes em Docker.

| Achado | Correção | Teste |
|---|---|---|
| S1 | `stackOf()` regista só função, ficheiro e linha | `TestPanicStackHasNoArguments` |
| S2 | os cabeçalhos anteriores ao handler são repostos antes do 500 | `TestPanicDropsHandlerHeaders` |
| S3 | o `statusRecorder.WriteHeader` delega primeiro e regista depois | `TestNewHandlerPanics/invalid_status_code` |
