# Plano: issue #3, "0.3 API Go com /healthz"

> Autor: architect · 29 nov 2026 · Estado: **aprovado pelo David** (29 nov 2026: BD no #4, Docker no 0.3b, `127.0.0.1:8080` + `text`, `LOG_FORMAT` fica, `loadConfig` escrito pelo David)
> Branch: `feat/0.3-go-api-healthz` (já existe e parte da `main`, que já tem o #2 integrado: d8bf7c1, PR #14)

## Objetivo

Um binário `cmd/api` em Go que arranca com **configuração lida do ambiente**, escreve **logs estruturados com `log/slog`**, responde a `GET /healthz` e **desliga de forma limpa** (graceful shutdown) com Ctrl+C ou SIGTERM. É o corpo do issue e mais nada.

**Scope:** `backend/go.mod`, `backend/cmd/api/`, o primeiro `api/openapi.yaml` e a documentação de como correr.

**Fica de fora, de propósito:** `cmd/worker` e River (#6), pgx, `DATABASE_URL` e `/readyz` (#4, ver 1.3), sqlc e migrações (#4), CI e golangci-lint (#5), Dockerfile e serviço no compose (issue novo, ver 1.8), auth, CORS, request id, endpoints de negócio, Caddy.

**Dependências externas:** **zero**. Só a biblioteca padrão (por isso também não há `go.sum`).

**ADR:** não é preciso. A stack já fixa Go e o `produto.md` (secção 10) já admite "routing da stdlib ou chi". Tudo o resto é convenção fácil de reverter e fica explicado aqui.

---

## 1. Decisões

### 1.1 Módulo e estrutura: tudo em `package main`, sem `internal/` ainda

- **O quê:**
  ```
  backend/
  ├── go.mod                 module github.com/d4vops444/outsy/backend
  └── cmd/api/
      ├── main.go            main() de 3 linhas + run(): arranque e shutdown
      ├── config.go          loadConfig(getenv)  ← o teu TODO(human)
      ├── http.go            routes(), handler do /healthz, middleware de logs
      ├── config_test.go
      ├── http_test.go
      └── main_test.go
  ```
- **Porquê:**
  - **Module path = URL do repo + `/backend`:** é o que o `go get` e o `go doc` esperam, e o `go.mod` vive em `backend/` porque o monorepo tem outras linguagens. A linha `go` fica a que o `go mod init` escrever com o teu go1.27.4 (não se mexe à mão). O CI do #5 lê a versão daqui (`go-version-file`).
  - **Sem `internal/` por agora:** hoje há um só consumidor (`cmd/api`) e ~150 linhas. Um pacote `internal/config` com um único utilizador é uma abstração sem razão. O gatilho concreto para o criar é o **#6**: quando o `cmd/worker` precisar do mesmo config e logger, move-se para `internal/` (é mover ficheiros e pôr nomes com maiúscula, 10 minutos). O domínio (`internal/places`) nasce no #4.
  - **`main()` mínimo e `run(ctx, getenv, stdout) error`:** o `main` só chama `run` e transforma o erro em código de saída. Tudo o que interessa testar recebe as dependências por parâmetro (contexto, uma função para ler variáveis, onde escrever logs), por isso os testes não mexem no ambiente real do processo. É o padrão do Mat Ryer ("How I write HTTP services in Go after 13 years"), e é o equivalente Go de injetar dependências pelo construtor em Java, sem framework.
- **Descartado:**
  - **`internal/config`, `internal/httpapi`, `internal/server` já:** estrutura "à Java" antes de haver código para a justificar.
  - **`go.work`:** só faz falta com vários módulos Go. Temos um.
  - **`go.mod` na raiz do repo:** misturava o Go com o Nuxt e o Python e obrigava o CI a filtrar.

### 1.2 Router: `http.ServeMux` da biblioteca padrão

- **O quê:** `mux.HandleFunc("GET /healthz", handleHealthz)`. Desde o Go 1.22, o `ServeMux` aceita o método no padrão e wildcards (`GET /plans/{id}`).
- **Porquê:**
  - Zero dependências e é o que qualquer dev Go reconhece.
  - O `GET` dá de graça: `HEAD /healthz` também responde, `POST /healthz` devolve **405 com o cabeçalho `Allow: GET, HEAD`**, e um caminho desconhecido devolve 404.
  - Desde o Go 1.23, `r.Pattern` diz qual padrão apanhou o pedido (`"GET /healthz"`). É isto que se regista nos logs (1.5).
- **Descartado:** **chi**. É pequeno e bom (grupos de rotas, middlewares prontos), mas hoje só traria coisas de que não precisamos. Se no #4 ou na Fase 1 os grupos de rotas com middleware diferente (auth vs público) ficarem feios com a stdlib, reavalia-se, com ADR. **Gin/Echo/Fiber:** frameworks com o seu próprio `Context`, mais longe da stdlib e do que se aprende.

### 1.3 `/healthz` é só *liveness*; sem pgx nem `/readyz` neste issue

- **O quê:** `GET /healthz` → `200`, `Content-Type: application/json`, corpo `{"status":"ok"}`. Não toca na base de dados, não mostra versão, commit nem nada interno. **Não se cria o pool do pgx neste issue.**
- **Porquê:**
  - **Liveness vs readiness** (a convenção do Kubernetes, que o Docker e qualquer load balancer seguem):
    - *liveness* (`/healthz`): "o processo está vivo e a responder?" Se falhar, o orquestrador **reinicia** o container.
    - *readiness* (`/readyz`): "consigo servir pedidos agora?" (inclui a base de dados). Se falhar, o tráfego deixa de vir, mas **não há reinício**.
  - **Pôr o ping à BD no liveness é um erro clássico:** se o Postgres cair 30 s, todas as APIs falham o liveness, são reiniciadas em ciclo e voltam todas ao mesmo tempo contra uma BD que está a recuperar. Reiniciar a API não conserta a base de dados.
  - **Porque não o `/readyz` já:** neste issue a API não usa a base de dados para nada. Criar um pool só para o fazer "ping" é ligar uma dependência sem uso, e arrasta o `pgx` e o `DATABASE_URL` para um PR que não precisa deles.
  - **Para onde vai a promessa do plano 2 (secção 8):** o `DATABASE_URL` no `.env.example` e o `/readyz` com `pool.Ping` entram no **#4**, que é onde a API faz a primeira query. O `depends_on: db: condition: service_healthy` entra quando a API for para o compose (1.8). Pergunta 1.
- **Descartado:** corpo vazio ou `text/plain "ok"`. Funcionava, mas JSON é o formato do resto da API e fica descrito no contrato (1.7).

### 1.4 Configuração: `getenv` da stdlib, validação toda de uma vez, falha logo

- **O quê:** três variáveis, todas opcionais, com defaults pensados para correr **no teu PC com `go run`**:

  | Variável | Default | Valores válidos |
  |---|---|---|
  | `API_ADDR` | `127.0.0.1:8080` | `host:porta`, porta 0–65535 (`:8080` = todas as interfaces) |
  | `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, `error` (maiúsculas ou minúsculas) |
  | `LOG_FORMAT` | `text` | `text`, `json` |

  `loadConfig(getenv func(string) string) (config, error)` lê, aplica os defaults, valida **todas** as variáveis e devolve **todos** os erros juntos (`errors.Join`). Com erro, a API nem tenta abrir a porta: escreve o erro e sai com código 1.
- **Porquê:**
  - **12-factor (config no ambiente):** o mesmo binário corre no PC, no container e na VPS; só mudam as variáveis.
  - **Fail-fast:** um `LOG_LEVEL=loud` mal escrito tem de rebentar no arranque, não ser ignorado em silêncio. Juntar os erros poupa-te a corrigir um, arrancar, e descobrir o seguinte.
  - **`API_ADDR` (host+porta) e não `PORT`:** o que interessa aqui é **o IP**. Os defaults são para o PC, e no PC o certo é `127.0.0.1`, que só o teu computador alcança. Num container é preciso `0.0.0.0:8080` (ou `:8080`), senão o Docker não consegue encaminhar a porta para dentro. Isso é o compose que define, explicitamente, quando lá chegarmos.
  - **Windows:** com `127.0.0.1`, a Firewall do Windows não pergunta nada. Com `:8080` pergunta, e com `go run` **pergunta de cada vez**, porque o executável é compilado para uma pasta temporária nova.
  - **String vazia = não definida:** no PowerShell, `$env:X = ""` apaga a variável, por isso não há maneira prática de distinguir "vazia" de "ausente". Fica simples: vazia é default.
  - **`getenv` por parâmetro:** nos testes passa-se um `map` em vez de mexer em `os.Setenv`. Os testes ficam isolados e podem correr em paralelo.
  - **Logs de arranque:** regista-se o endereço, o nível e o formato (nada secreto). **Regra para o #4:** o `DATABASE_URL` tem a password, por isso **nunca** vai para os logs nem para as mensagens de erro (nem o valor, nem a parte "segura").
- **Descartado:**
  - **`envconfig`, `caarlos0/env`:** tags nas structs, bonito, mas é uma dependência para 3 variáveis. Reavalia-se se passarmos de ~10.
  - **`viper`:** lê ficheiros, flags, env, remotos... É enorme e faz muito mais do que precisamos.
  - **`godotenv` (ler um `.env` no arranque):** o `go run` não lê `.env`, e não é preciso: os defaults chegam para o dia a dia. Para mudar algo, defines a variável no PowerShell (secção 6). Assim **este issue não precisa de nenhum `.env` nem de mexer no `.env.example`**.
  - **Flags (`-addr`):** são outra fonte de config para manter em sincronia com o env. Num container, o env é o normal.
- **Limite conhecido:** uma variável com o nome mal escrito (`LOG_LEVL`) é ignorada sem aviso. É o preço do env; não se resolve agora.

### 1.5 Logs com `log/slog`

- **O quê:**
  - `LOG_FORMAT=text` → `slog.NewTextHandler`; `json` → `slog.NewJSONHandler`. Nível com `LOG_LEVEL`. Escreve para **stdout** (12-factor: o processo não gere ficheiros de log; o Docker apanha o stdout).
  - O `http.Server` recebe `ErrorLog: slog.NewLogLogger(handler, slog.LevelError)`, para os erros internos do servidor (pânicos num handler, ligações estragadas) saírem também estruturados.
  - **Middleware de pedidos:** uma linha por pedido, no fim, com `method`, `route` (o `r.Pattern`), `status` e `duration`. O wrapper do `ResponseWriter` guarda o status (200 se o handler nunca chamar `WriteHeader`) e tem um método `Unwrap()`, para o `http.ResponseController` continuar a chegar ao `Flush` quando houver streaming (planos "a aparecer à medida").
- **Porquê:**
  - **Text no PC, JSON no container:** o texto lê-se bem no terminal; o JSON é o que as ferramentas de logs leem. O default é `text` porque o default é para o PC (1.4); o compose e a produção põem `json` explicitamente.
  - **`route` e não o caminho (`r.URL.Path`) nem a query:** a query pode trazer coordenadas (`?lat=41.15&lon=-8.61`) e o caminho pode um dia trazer IDs ou tokens de partilha. O padrão (`GET /plans/{id}`) nunca tem dados pessoais e agrupa bem. Um 404 fica com `route=""`: perde-se o caminho pedido, de propósito. Há um teste que garante que a query não aparece no log (secção 5).
  - **slog e não outra coisa:** está na stdlib desde o Go 1.21 e é o que o `produto.md` (secção 11) pede.
- **Descartado:**
  - **zap / zerolog:** mais rápidos, mas o slog chega com folga para este volume e evita uma dependência.
  - **Request id agora:** ainda não há a quem o passar (um só serviço, sem traces). Quando a API chamar o serviço de IA (#8), entra o trace id do OpenTelemetry, que faz o mesmo papel. **Nunca se aceita um `X-Request-ID` do cliente sem validar**, porque qualquer um o pode falsificar.
  - **Middleware de recuperação de pânicos:** o `net/http` já recupera um pânico por pedido e regista-o no `ErrorLog`.
- **Para mais tarde:** quando o compose fizer healthcheck a cada 5 s, os logs do `/healthz` vão encher o terminal. Nessa altura passam a `debug`.

### 1.6 Graceful shutdown e timeouts do servidor

- **Sequência do `run`:**
  1. `loadConfig`; com erro, devolve-o.
  2. Cria o logger.
  3. `signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)`.
  4. `net.Listen("tcp", cfg.Addr)` **antes** de servir: um "porta ocupada" falha logo e com erro claro, e com `API_ADDR=127.0.0.1:0` os testes recebem uma porta livre qualquer. Regista `api listening addr=...` com o endereço real.
  5. `srv.Serve(ln)` numa goroutine, que manda o resultado para um canal.
  6. `select`: ou o servidor falha (devolve o erro), ou chega o sinal.
  7. Com o sinal: chama o `stop()` do `NotifyContext` (assim **um segundo Ctrl+C mata logo o processo**), regista `shutting down`, e chama `srv.Shutdown` com um contexto de **5 s**. O `Shutdown` deixa de aceitar ligações novas e espera que os pedidos a meio acabem.
  8. Se o prazo esgotar, chama `srv.Close()` e devolve o erro. Senão regista `stopped` e devolve `nil`. O `http.ErrServerClosed` que o `Serve` devolve depois do `Shutdown` **não** é um erro.
- **Códigos de saída:** `0` quando desliga limpo, `1` para qualquer erro (config, porta, shutdown fora de prazo).
- **Timeouts do `http.Server`** (constantes no código, não variáveis de ambiente):

  | Campo | Valor | Para quê |
  |---|---|---|
  | `ReadHeaderTimeout` | 5 s | **Slowloris:** sem isto, um cliente pode abrir milhares de ligações e mandar os cabeçalhos a um byte por minuto, até esgotar o servidor. O gosec (linter do #5) acusa a falta dele (G112) |
  | `ReadTimeout` | 10 s | Pedido inteiro, incluindo o corpo |
  | `WriteTimeout` | 15 s | Resposta inteira. **Atenção:** quando houver streaming, esse handler alarga o prazo com `http.ResponseController.SetWriteDeadline` |
  | `IdleTimeout` | 60 s | Ligações keep-alive paradas |

- **Porquê 5 s para o shutdown:** o `docker stop` manda SIGTERM e, 10 s depois, SIGKILL. O shutdown tem de acabar antes disso, com folga.
- **Windows:**
  - O Ctrl+C na consola chega como `os.Interrupt`. Fechar a janela, terminar a sessão ou desligar o PC chegam como `syscall.SIGTERM` (o Go faz essa tradução). O código compila igual em Windows e Linux.
  - **Com o `go run`:** o Ctrl+C chega aos dois processos (o `go` e a API). **Não confirmei** se o `go run` espera pelos logs do shutdown no Windows; se não os vires, testa com o binário compilado (secção 6).
  - **Sem `-race` no Windows:** precisa de cgo (um compilador C). Corre no CI Linux (#5).
- **Descartado:**
  - **`signal.Notify` com um canal à mão:** faz o mesmo com mais código. O `NotifyContext` dá um `context`, que é o que o resto do código já usa.
  - **Shutdown timeout por variável de ambiente:** ninguém o pediu. Muda-se a constante se for preciso.
  - **Bibliotecas de "graceful":** a stdlib já tem tudo desde o Go 1.8.

### 1.7 Contrato: o `api/openapi.yaml` nasce agora, mínimo

- **O quê:** OpenAPI **3.1** (`openapi: 3.1.1`) com `info` (título "Outsy API", versão `0.1.0`, licença FSL-1.1-ALv2), um `servers` local (`http://127.0.0.1:8080`) e `GET /healthz` com uma resposta `200` e o schema `HealthStatus` (`status`, `enum: [ok]`, obrigatório, `additionalProperties: false`). Dono: backend-dev.
- **Porquê:**
  - **Contrato primeiro** é regra do projeto, e o `api/README.md` já promete que o ficheiro nasce com o primeiro endpoint, que é este.
  - O `/healthz` é operacional (a web não o chama), mas pôr o ficheiro de pé agora fixa a versão do OpenAPI, o `info` e a forma, e o #4 e o #7 só acrescentam.
  - **3.1 e não 3.0:** o 3.1 usa JSON Schema a sério (o mesmo que vamos usar para validar o output da IA). **3.1 e não 3.2:** o gerador de cliente TypeScript do #7 suporta bem o 3.1; o 3.2 é recente demais para arriscar. Se alguma ferramenta recusar `3.1.1`, usa-se `3.1.0`.
- **Limite conhecido:** nada verifica que o código e o contrato batem certo. O lint do contrato chega no #5 ou no #7 (com a ferramenta do cliente gerado).
- **Descartado:** adiar o contrato para o #4. Funcionava, mas contraria a regra e a promessa do README.

### 1.8 Docker: **não** neste issue (proposta de issue novo)

- **O quê:** sem Dockerfile e sem serviço `api` no compose. Proponho um issue próprio, **"0.3b API Go no Docker Compose"**, a fazer depois do #4 e antes do #7.
- **Porquê:**
  - O issue não o pede, e "começar simples" diz um passo de cada vez. Este PR já ensina módulos, `net/http`, `context` e sinais.
  - **Tem decisões próprias que merecem plano:** a imagem base (`gcr.io/distroless/static:nonroot` fixada por digest, ou `scratch`), o build multi-stage, e principalmente **o healthcheck num container sem shell nem `curl`** (o próprio binário ganha um modo `-healthcheck`? ou um segundo binário mínimo?).
  - **O `depends_on: service_healthy` só faz sentido quando a API usar a BD**, ou seja, depois do #4. Agora seria esperar por algo que não se usa.
  - **Donos:** Dockerfile em `backend/` (backend-dev) e compose em `infra/` (infra-ci) são dois agentes. Fica mais limpo num PR à parte.
- **Descartado:** fazer tudo já. Cumpria mais cedo a saída da Fase 0 ("`docker compose up` levanta tudo"), mas dobrava o tamanho do PR e misturava duas aprendizagens. Pergunta 2.

---

## 2. O teu `TODO(human)`: `loadConfig` em `backend/cmd/api/config.go`

O backend-dev deixa escrito: o tipo `config`, a assinatura da função com um corpo provisório (devolve só os defaults, com `// TODO(human)`), e o `config_test.go` **completo**. Os testes são a especificação: o teu trabalho é pô-los verdes (`go -C backend test ./cmd/api -run Config`).

**Requisitos:**

1. Assinatura: `func loadConfig(getenv func(string) string) (config, error)`.
2. Defaults da tabela em 1.4. Uma variável vazia conta como não definida.
3. `API_ADDR`: tem de ser `host:porta` (`net.SplitHostPort`) com uma porta numérica de 0 a 65535. O host pode ficar vazio (`:8080`). **A porta 0 tem de ser aceite**: é como os testes pedem uma porta livre ao sistema.
4. `LOG_LEVEL`: usa o que o `slog` já tem (`slog.Level` tem um método `UnmarshalText`). Não escrevas um `switch` à mão.
5. `LOG_FORMAT`: só `text` ou `json`.
6. Junta **todos** os erros com `errors.Join`; cada mensagem diz o nome da variável e o que se esperava. Pode mostrar o valor recebido (nenhuma destas é secreta), mas pensa porque é que isso **não** vai poder ser assim com o `DATABASE_URL` no #4.

<details><summary>Solução de referência (para a revisão; não espreites antes de tentar)</summary>

```go
type config struct {
	Addr      string
	LogLevel  slog.Level
	LogFormat string // "text" or "json"
}

func loadConfig(getenv func(string) string) (config, error) {
	cfg := config{Addr: "127.0.0.1:8080", LogLevel: slog.LevelInfo, LogFormat: "text"}
	var errs []error

	if v := getenv("API_ADDR"); v != "" {
		cfg.Addr = v
	}
	if _, port, err := net.SplitHostPort(cfg.Addr); err != nil {
		errs = append(errs, fmt.Errorf("API_ADDR %q: want host:port: %w", cfg.Addr, err))
	} else if n, err := strconv.Atoi(port); err != nil || n < 0 || n > 65535 {
		errs = append(errs, fmt.Errorf("API_ADDR %q: port must be a number from 0 to 65535", cfg.Addr))
	}

	if v := getenv("LOG_LEVEL"); v != "" {
		if err := cfg.LogLevel.UnmarshalText([]byte(v)); err != nil {
			errs = append(errs, fmt.Errorf("LOG_LEVEL: %w", err))
		}
	}

	if v := getenv("LOG_FORMAT"); v != "" {
		cfg.LogFormat = v
	}
	if cfg.LogFormat != "text" && cfg.LogFormat != "json" {
		errs = append(errs, fmt.Errorf("LOG_FORMAT %q: must be text or json", cfg.LogFormat))
	}

	return cfg, errors.Join(errs...) // nil when errs is empty
}
```

Resposta à pergunta do ponto 6: o `DATABASE_URL` leva a password lá dentro (`postgres://outsy:SEGREDO@...`). Uma mensagem de erro com `%q` do valor ia parar ao terminal, aos logs do container e, um dia, a um agregador de logs.
</details>

---

## 3. Ficheiros e donos

| # | Ficheiro | Dono | Nota |
|---|---|---|---|
| 1 | `docs/plans/3-api-go-healthz.md` | architect | Este plano |
| 2 | `backend/go.mod` | backend-dev | `go mod init github.com/d4vops444/outsy/backend` |
| 3 | `backend/cmd/api/main.go`, `http.go`, `main_test.go`, `http_test.go`, `config_test.go` | backend-dev | Secções 1.2, 1.3, 1.5, 1.6 e 5 |
| 4 | `backend/cmd/api/config.go` | backend-dev, **depois tu** | O backend-dev deixa o esqueleto e acaba; só depois tu escreves o corpo. Nunca há dois donos ao mesmo tempo |
| 5 | `backend/README.md` | backend-dev | Troca o placeholder por: o que existe, as 3 variáveis e os comandos (`go -C backend run/test/vet`) |
| 6 | `api/openapi.yaml` | backend-dev | Secção 1.7 |
| 7 | `api/README.md` | backend-dev | Tira a frase "Placeholder" |
| 8 | `CLAUDE.md`, secção "Comandos" | sessão principal | Acrescentar `go -C backend run ./cmd/api`, `go -C backend test ./...`, `go -C backend vet ./...`, `gofmt -l backend` |
| 9 | `README.md`, "Getting started" | sessão principal | Uma linha: "Run the API: `go -C backend run ./cmd/api`" e link para `backend/README.md` |

- **Não se mexe em:** `infra/`, `.env.example`, `.gitignore` (o `backend/bin/` já está ignorado), `.gitattributes`, `scopes.json`. Não há pedidos de acesso.
- **O plano 2 não se edita:** fica como registo. A promessa da secção 8 passa para o #4 e para o issue 0.3b (secção 1.3 e 1.8 deste plano).
- **Depois da implementação:** code-reviewer (diff, testes, `go vet`). **security-reviewer: sim, passagem curta**, porque é o primeiro endpoint HTTP: timeouts (1.6), bind (1.4) e o que vai para os logs (1.5).

---

## 4. Riscos de segurança (STRIDE rápido)

| Ameaça | Risco | Mitigação |
|---|---|---|
| **S**poofing | Não há auth; o `/healthz` é público de propósito | — |
| **T**ampering | Supply chain | Zero dependências; nada a fixar além da versão do Go |
| **R**epudiation | Pouco (sem utilizadores) | Uma linha de log por pedido (método, rota, status, duração) |
| **I**nformation disclosure | Coordenadas ou IDs nos logs; segredos em erros; detalhes internos no `/healthz` | Log só do `r.Pattern`, nunca da query nem do caminho (com teste); sem segredos na config de hoje e regra escrita para o `DATABASE_URL`; `/healthz` sem versão, commit nem estado da BD; bind a `127.0.0.1` por defeito |
| **D**enial of service | Slowloris, ligações penduradas | `ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`; `MaxHeaderBytes` fica no default (1 MB). Rate limit e limite de corpo (`http.MaxBytesReader`) chegam com o primeiro endpoint que lê corpo |
| **E**levation of privilege | Não se aplica (processo local, sem container) | Hardening do container no 0.3b |

---

## 5. Testes

Tudo com a stdlib (`testing`, `net/http/httptest`), table tests, sem dependências.

- **`config_test.go`:** sem variáveis → defaults; cada variável válida (incluindo `:8080`, `127.0.0.1:0`, `DEBUG`); `API_ADDR` sem porta, com porta `99999` ou `abc`; `LOG_LEVEL=loud`; `LOG_FORMAT=xml`; **dois erros ao mesmo tempo aparecem os dois** na mensagem.
- **`http_test.go`** (contra `routes()` com `httptest.NewRecorder`):
  - `GET /healthz` → 200, `Content-Type: application/json`, corpo `{"status":"ok"}`; `HEAD /healthz` → 200; `POST /healthz` → 405 com `Allow`; `GET /nope` → 404.
  - **Teste de privacidade:** logger JSON para um `bytes.Buffer`, pedido a `/healthz?lat=41.15&lon=-8.61`; o log tem `route="GET /healthz"` e `status=200` e **não contém** `41.15` nem `lat`. Também confirma que o `r.Pattern` chega ao middleware (o `ServeMux` preenche-o no mesmo pedido; **não confirmei**, por isso o teste fica).
- **`main_test.go`:**
  - `run` com `LOG_LEVEL=loud` devolve erro sem abrir porta.
  - `run` com `API_ADDR=127.0.0.1:0` numa goroutine; cancelar o contexto faz o `run` devolver `nil` em menos de 2 s (o caminho do shutdown não pendura).
  - Porta ocupada (abrir um `net.Listen` antes e passar esse endereço) → `run` devolve erro.
- **Formato e análise:** `gofmt -l backend` (não pode imprimir nada), `go -C backend vet ./...`, e o `govulncheck`, como manda o backend-dev (com zero dependências, só verifica a versão da stdlib).
- **golangci-lint:** fica para o #5, junto com o CI, para se configurar uma vez e correr igual no PC e no GitHub.

---

## 6. Como testar à mão (PowerShell, na raiz do repo)

O `go -C backend` corre o comando como se estivesses em `backend/`, e assim tudo fica a partir da raiz, como no compose. No PowerShell usa **`curl.exe`** e não `curl`: no Windows PowerShell 5.1, `curl` é um atalho para o `Invoke-WebRequest`.

```powershell
# 1. Qualidade
gofmt -l backend                       # não pode imprimir nada
go -C backend vet ./...
go -C backend test ./...
go -C backend run golang.org/x/vuln/cmd/govulncheck@latest ./...

# 2. Arrancar (terminal 1)
go -C backend run ./cmd/api            # log: api listening addr=127.0.0.1:8080 ...

# 3. Pedidos (terminal 2)
curl.exe -i http://127.0.0.1:8080/healthz                # 200 {"status":"ok"}
curl.exe -i -X POST http://127.0.0.1:8080/healthz        # 405, Allow: GET, HEAD
curl.exe -i http://127.0.0.1:8080/nope                   # 404
curl.exe -s "http://127.0.0.1:8080/healthz?lat=41.15&lon=-8.61"   # no terminal 1, a linha NÃO tem 41.15
Invoke-WebRequest http://127.0.0.1:8080/healthz | Select-Object StatusCode, Content   # alternativa

# 4. Shutdown: Ctrl+C no terminal 1 -> "shutting down" e depois "stopped"

# 5. Config por env (as variáveis ficam nesta janela do PowerShell até as apagares)
$env:LOG_FORMAT = "json"; $env:LOG_LEVEL = "debug"
go -C backend run ./cmd/api            # logs em JSON; Ctrl+C
Remove-Item Env:LOG_FORMAT, Env:LOG_LEVEL

$env:LOG_LEVEL = "loud"; $env:LOG_FORMAT = "xml"
go -C backend run ./cmd/api            # falha logo com OS DOIS erros; "exit status 1"
Remove-Item Env:LOG_LEVEL, Env:LOG_FORMAT

# 6. Binário compilado (códigos de saída sem o ruído do go run)
go -C backend build -o bin/api.exe ./cmd/api
.\backend\bin\api.exe                  # Ctrl+C
$LASTEXITCODE                          # 0
# Porta ocupada: com uma API já a correr noutro terminal, corre outra -> erro de bind e $LASTEXITCODE = 1
```

---

## 7. Critérios de aceitação

- [ ] `go -C backend test ./...`, `go vet` e `gofmt -l` limpos; `govulncheck` sem vulnerabilidades.
- [ ] `backend/go.mod` sem `require` (zero dependências).
- [ ] `GET /healthz` → 200 JSON; `HEAD` → 200; `POST` → 405; desconhecido → 404.
- [ ] A query e o caminho nunca aparecem nos logs (teste e teste manual).
- [ ] Config inválida falha antes de abrir a porta, com todos os erros e código 1.
- [ ] Ctrl+C regista o shutdown e sai com código 0; um segundo Ctrl+C mata logo.
- [ ] Por defeito ouve só em `127.0.0.1` (a Firewall do Windows não pergunta nada).
- [ ] `api/openapi.yaml` 3.1 com `/healthz`; READMEs e "Comandos" do `CLAUDE.md` atualizados.

---

## 8. Commits e PR

Branch: **`feat/0.3-go-api-healthz`**, já criado a partir da `main`. O #2 já foi integrado (PR #14), por isso **não há nada para empilhar**.

1. `docs: add plan for go api with healthz`
2. `feat: add go api with healthz and graceful shutdown` (backend-dev: `go.mod`, `main.go`, `http.go`, testes, esqueleto do `config.go`)
3. `feat: load api config from environment` (o teu `loadConfig`)
4. `docs: add openapi contract with healthz` (`api/openapi.yaml` e `api/README.md`)
5. `docs: document api commands` (`backend/README.md`, `CLAUDE.md`, `README.md`)

**PR:** título `feat: add go api with healthz`, corpo `Closes #3`.

---

## 9. Para issues seguintes (não fazer agora)

- **#4:** pool do `pgx` criado no `run` (e fechado no shutdown, **depois** do `srv.Shutdown`), `GET /readyz` com `pool.Ping` e timeout curto, `DATABASE_URL` no `infra/.env.example` (escrito pela sessão principal, pelo achado do plano 2) e nunca nos logs.
- **0.3b (novo):** Dockerfile multi-stage + distroless `nonroot`, `API_ADDR=0.0.0.0:8080`, `LOG_FORMAT=json`, `127.0.0.1:8080:8080`, `read_only`, `cap_drop: ALL`, healthcheck sem shell, `depends_on: db: condition: service_healthy`.
- **#5:** golangci-lint (com gosec), `go test -race` no Linux, `govulncheck` no CI com versão fixada (não `@latest`).
- **#6:** mover config e logger para `internal/` quando o `cmd/worker` precisar deles.

---

## Perguntas em aberto para o David

1. **Base de dados:** aceitas que o `pgx`, o `/readyz` e o `DATABASE_URL` passem para o #4, onde a API faz a primeira query (proposta)? Isto adia a promessa da secção 8 do plano 2. A alternativa é criar já o pool só para o `/readyz` (mais um `require`, mais o `.env.example`).
2. **Docker:** crio-se o issue "0.3b API Go no Docker Compose" para depois do #4 (proposta), ou preferes Dockerfile e compose já neste PR?
3. **Defaults:** `127.0.0.1:8080` e logs `text` no PC servem? Tens alguma coisa na porta 8080?
4. **`TODO(human)`:** queres escrever o `loadConfig` com os testes do backend-dev como especificação (proposta), ou preferes outra parte, por exemplo a sequência de shutdown do `run`?
5. **Nota sobre o briefing:** foi-me dito que o #2 ainda não estava integrado, mas o `git log` mostra-o na `main` (d8bf7c1). Planeei a partir da `main`; confirma que o branch remoto está igual.
