# 0004. A localização do utilizador vai no corpo de um POST, nunca no URL

- Estado: Aceite
- Data: 2026-12-11
- Decisor: aprovado por David Correia, 12 dez 2026

## Contexto

O `POST /places/search` (issue #25) é o primeiro endpoint que recebe uma localização que
pode ser a do utilizador (onde está, ou a "casa"). O `CLAUDE.md` diz que a localização e
os dados pessoais nunca vão para logs nem para URLs. A forma REST habitual de uma leitura é
`GET /places?lat=…&lon=…`, mas tudo o que está no URL acaba em sítios que não controlamos
bem: os logs de acesso do Caddy e de qualquer proxy, o histórico do browser, o cabeçalho
`Referer` e as caches. A API já regista só a rota (`r.Pattern`) e nunca o URL, mas isso só
protege o nosso processo, não o caminho todo. A mesma questão vai aparecer na geração de
planos, nas isócronas e em tudo o que parta de "onde estás". Plano completo:
`docs/plans/25-places-search.md` (secções 1 e 2).

## Decisão

- Qualquer endpoint que receba a localização do utilizador recebe-a **no corpo JSON de um
  `POST`**, com o nome `…/search` (ou outro verbo explícito) quando a operação é uma leitura.
- O URL (caminho e query string) nunca leva coordenadas, moradas, códigos postais nem
  nada que as substitua (geohash, célula, ID de "casa" previsível).
- O corpo é validado de forma estrita (tamanho máximo, `Content-Type: application/json`,
  campos desconhecidos rejeitados) e a resposta não repete a localização recebida.
- A resposta leva `Cache-Control: no-store` (já é global na API).
- Um `GET` com coordenadas só é aceitável quando o ponto não é do utilizador, por exemplo
  "sítios perto do sítio com ID 42", em que o URL leva só o ID público.

## Alternativas consideradas

- `GET` com `lat`/`lon` na query string: o normal em REST e com cache HTTP grátis, mas põe
  a localização em logs e históricos fora do nosso controlo.
- `GET` com as coordenadas num cabeçalho próprio: fora do normal, os proxies também
  registam cabeçalhos e os clientes gerados do OpenAPI ficam estranhos.
- `GET` com corpo: o HTTP não lhe dá significado e muitos proxies e clientes deitam-no fora.
- Cifrar ou arredondar as coordenadas no URL: continua a ser localização aproximada num
  sítio que se regista, e complica o cliente.

## Consequências

- Estes endpoints não têm cache HTTP (os `POST` não são guardados em cache). Se um dia for
  preciso, faz-se do lado do servidor, com uma chave que não seja a localização exata.
- O `POST` não é "seguro" no sentido do HTTP, por isso os browsers e as ferramentas não o
  repetem sozinhos; para uma pesquisa isso não faz diferença.
- Exige `Content-Type: application/json`, o que também obriga a um *preflight* CORS a
  pedidos de outras origens. É uma defesa extra contra pedidos forjados a partir de outros
  sites.
- O code-reviewer e o security-reviewer passam a verificar que nenhum endpoint novo põe a
  localização no URL.
- Rever se aparecer uma necessidade real de cache HTTP partilhada para estas leituras.
