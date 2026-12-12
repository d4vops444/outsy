# 0005. Formato dos erros da API: `{code, message}` fixos, sem eco do pedido

- Estado: Aceite
- Data: 2026-12-11
- Decisor: aprovado por David Correia, 12 dez 2026

## Contexto

Até aqui a API só tinha `/healthz` e `/readyz`, com corpos fixos, e o 500 de um pânico era
`text/plain` (plano 16, que deixou o formato JSON de erro para mais tarde). O
`POST /places/search` (issue #25) é o primeiro endpoint com input do cliente e precisa de
erros de validação. O formato escolhido aqui passa a ser o de todos os endpoints e entra no
cliente gerado do OpenAPI no web (#7). Há uma restrição forte: o input pode ser a
localização do utilizador, e as mensagens de erro do `encoding/json` e do pgx repetem
valores recebidos (por exemplo `cannot unmarshal number 1e400 into ...`). Plano completo:
`docs/plans/25-places-search.md` (secções 1.3 e 2).

## Decisão

- Todos os erros da API respondem com `Content-Type: application/json` e o corpo
  `{"code": "<código>", "message": "<frase>"}`, os dois obrigatórios e mais nada
  (`additionalProperties: false`, schema `Error` no `api/openapi.yaml`).
- `code` é um identificador estável em `snake_case` (por exemplo `invalid_body`,
  `invalid_coordinates`, `internal`), listado num `enum` no contrato. O web decide o texto
  que mostra (em português) a partir do `code`.
- `message` é uma frase **fixa** em inglês, uma por `code`, para quem depura. **Nunca leva
  valores do pedido nem texto de erros de bibliotecas** (decoder JSON, pgx, Postgres).
- Status: 400 para pedidos sem a forma certa, 413 para corpos grandes demais, 415 para o
  `Content-Type` errado, 422 para valores fora dos limites e 500 para erros internos,
  incluindo os pânicos apanhados pelo `recoverPanics`.
- Os detalhes de um erro interno ficam só no log do servidor e só na forma permitida pelo
  plano (por exemplo o SQLSTATE), nunca na resposta.

## Alternativas consideradas

- RFC 9457 (`application/problem+json`, com `type`, `title`, `status`, `detail`,
  `instance`): é o padrão e tem bibliotecas, mas tem mais campos do que precisamos, e o
  `detail` convida a pôr os valores recebidos na mensagem. Podemos migrar para ele mais
  tarde mantendo o `code` como extensão.
- Uma lista de erros por campo (`{"errors":[{"field":"lat","message":…}]}`): útil para
  formulários grandes, mas hoje os pedidos têm 4 campos e o `code` já diz qual falhou.
- Texto simples, como o `http.Error`: o cliente gerado do OpenAPI não o consegue tipar e o
  web teria de interpretar frases.
- Repetir a mensagem do decoder ou da base de dados: mais útil a depurar, mas leva o input
  (a localização) para a resposta.

## Consequências

- O web traduz e mostra os erros pelo `code`; mudar uma `message` não parte o cliente,
  mas mudar ou apagar um `code` é uma mudança de contrato.
- Depurar um 400 é menos direto, porque a resposta não diz que carácter ou que valor falhou.
  Aceita-se: os pedidos são pequenos e os testes cobrem cada caso.
- As respostas que o próprio `net/http` gera antes do handler (404 e 405 do `ServeMux`,
  400 e 431 de pedidos malformados) continuam em `text/plain`. Não passam pelos nossos
  handlers e não levam dados do pedido.
- O decoder é o `encoding/json` v1: o `encoding/json/v2` ainda está atrás de `GOEXPERIMENT=jsonv2` no Go 1.27.5 (verificado pelo backend-dev nos fontes). O v1 aceita chaves repetidas (ganha a última) e maiúsculas trocadas, sem impacto, porque a validação corre sobre o valor final.
- Rever se aparecerem formulários com muitos campos (erros por campo) ou integrações
  externas que esperem RFC 9457.
