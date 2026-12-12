# 0006. Imagem de runtime dos binários Go: distroless `static` nonroot, com healthcheck no próprio binário

- Estado: Aceite
- Data: 2026-12-12
- Decisor: aprovado por David Correia, 12 dez 2026

## Contexto

A issue #15 põe a API Go (`backend/cmd/api`) a correr no `infra/docker-compose.yml`. É a
primeira imagem nossa, e o que se decidir aqui vale também para o `cmd/worker` (#6) e
para a imagem do `migrate` quando houver deploy. O `CLAUDE.md` exige uma imagem mínima,
um utilizador não-root e um sistema de ficheiros só de leitura; o `produto.md` (secção 11,
ponto 12) fala em distroless e em scan com Trivy. Numa imagem sem shell nem `curl`, o
healthcheck do Docker não pode ser o habitual `curl -f`. Plano completo:
`docs/plans/15-api-docker.md` (secções 1 e 2).

## Decisão

- **Build multi-stage.** O stage de build usa a imagem oficial `golang` com a mesma tag e o
  mesmo digest do CI (a tag igual à linha `go` do `go.mod`). O binário é estático
  (`CGO_ENABLED=0`, `-trimpath`, `-ldflags="-s -w"`).
- **Imagem final: `gcr.io/distroless/static-debian13:nonroot`, fixada por digest**, com a
  tag que diz a versão do Debian e não o alias `static:nonroot`. Só leva o binário; corre
  como `USER 65532:65532` (UID numérico) com `ENTRYPOINT` em forma exec.
- **Healthcheck pelo próprio binário:** `api -healthcheck` faz `GET /healthz` ao loopback,
  na porta do `API_ADDR`, com timeout curto, sem seguir redirects nem usar proxy, e sai
  com 0 (saudável) ou 1 (não saudável). O compose chama-o em forma exec
  (`["CMD", "/api", "-healthcheck"]`), sem shell.
- **O healthcheck usa a liveness (`/healthz`) e nunca a readiness (`/readyz`).**
- **Cada binário tem a sua imagem.** A imagem da API não leva o `migrate` nem as migrações.

## Alternativas consideradas

- **`scratch`:** é ainda mais pequena, mas obriga a copiar à mão os certificados CA (vão
  fazer falta para o `verify-full` do #30 e para os pedidos externos do worker), o
  `/etc/passwd` e o `/tmp`, e a mantê-los atualizados. A distroless traz isto feito, é
  mantida e o Dependabot consegue atualizar o digest.
- **Alpine ou Debian slim:** têm shell e gestor de pacotes, ou seja, mais superfície de
  ataque e mais CVEs para triar, sem nada de que a API precise.
- **Variante `:debug` da distroless:** traz um shell busybox, o que anula o propósito.
- **Um segundo binário `cmd/healthcheck`:** a API fica igual, mas são dois binários na
  imagem (cerca do dobro do tamanho), mais um passo de build, e um cliente HTTP genérico
  dentro do container. O modo `-healthcheck` não acrescenta dependências e testa-se com
  `httptest`.
- **Copiar o `wget` ou o `curl` estático para a imagem:** volta a meter ferramentas de rede
  genéricas no container, que é o que a distroless evita.
- **Sem healthcheck:** o `docker compose up --wait` e o `depends_on: service_healthy` dos
  serviços futuros (Caddy, web) deixavam de saber se a API está de pé.
- **Healthcheck contra o `/readyz`:** com a base de dados em baixo, ou com o pool cheio (S1
  da revisão `0025`), a API ficava "unhealthy" sem estar avariada. Num orquestrador que
  reinicia containers unhealthy, isso transforma um problema da base de dados (ou um
  flood) num ciclo de reinícios.
- **API e `migrate` na mesma imagem:** a API nunca migra (ADR 0003), e com os roles
  separados do #30 vão ter credenciais diferentes. Juntar os dois punha uma ferramenta de
  DDL e o esquema dentro do container exposto.

## Consequências

- O `cmd/api` ganha um modo de arranque (`-healthcheck`) e passa a ler argumentos. Um
  argumento desconhecido tem de dar erro, e nunca arrancar o servidor em silêncio.
- No container não há shell: `docker exec ... sh` falha. Para depurar usam-se os logs, o
  `docker inspect` ou um container temporário com as ferramentas, ligado à mesma rede.
- A tag da imagem `golang` passa a viver também no `backend/Dockerfile`. Um passo do build
  confirma que a versão do Go da imagem é igual à do `go.mod`, e o Dependabot (`docker`)
  propõe as atualizações do digest da distroless e da `golang`.
- A frase da consequência do ADR 0003 ("a imagem Docker do 0.3b tem de copiar
  `db/migrations/`") passa para a imagem do `migrate`, que fica para uma issue própria
  antes do deploy. O ADR 0003 não se edita.
- O binário é reprodutível (o mesmo código, `go.sum` e imagem de build dão os mesmos
  bytes), mas o digest da imagem final não: os timestamps das camadas mudam em cada build.
- Rever se a API passar a precisar de cgo (a `static` deixa de servir; passa a `base`), se
  um orquestrador exigir outro modelo de health (gRPC, por exemplo), ou se o scan de
  imagens apontar CVEs repetidos na base.

## Atualização (12 dez 2026, antes da implementação)

- A imagem final é `gcr.io/distroless/static-debian13:nonroot`, com o digest do índice `sha256:8ce6dd87e9823c5b48dcfb2c8604714ccb351ce59607327bcc4957448da279b5` (verificado com `docker buildx imagetools inspect`). A variante `nonroot` define o utilizador `65532`.
- **Decidido pelo David (P2):** a imagem do `migrate` fica adiada para uma issue própria, antes do deploy. Até lá, o `DATABASE_URL` do `infra/.env` serve só o `migrate`, que continua a correr por `go run` em Docker (ADR 0003).
- O Estado passou de "Proposto" a "Aceite" neste PR (decisão do David, 12 dez 2026).
