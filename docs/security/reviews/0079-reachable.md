# Revisão de segurança: #79, `POST /reachable`

- **Branch:** `feat/79-reachable` (diff não commitado)
- **Âmbito:** `backend/cmd/api/reachable.go`, `valhalla.go` e `reachable_test.go` (novos); `config.go` (+ `config_test.go`), `http.go`, `main.go`, `places.go` (`decodeStrict`, + `places_test.go`); `api/openapi.yaml`; `infra/docker-compose.yml` (API na rede `routing`, `VALHALLA_URL`); `infra/routing/build-in-container.sh` e `valhalla.json` (`search_cutoff`, `max_distance_contour`); ADR 0009; README e `CLAUDE.md` (só leitura de contexto); web (`usePlacesSearch.ts`, `en.json`, teste unitário: só os três códigos novos). Contexto: `CLAUDE.md` (Segurança), ADR 0009 e o relatório `0078-valhalla-routing.md` (achados M3 e B3).
- **Revisor:** agente `security-reviewer`
- **Data:** 2026-12-30

## Veredicto

**Aprovado, com 1 achado médio, 2 baixos e 6 informativos. Não há críticos nem altos.**

O desenho é bom e a maior parte do que pedi no #78 está feita e testada: caminhos fixos, corpo montado pela API, sem redirects nem proxy, resposta validada à letra, arredondamento único e caixa verificada depois de arredondar, `correlated_lat/lon` usado e deitado fora, mensagens de erro fixas, 0 coordenadas em logs e respostas (com teste), e a API na rede `routing` sem `depends_on`.

O que fica por fechar:

- **M1** A barreira de 4 liberta o lugar quando **a API** desiste (o cliente sai, ou passam 5 s), não quando **o Valhalla** acaba. Como o Valhalla não cancela cálculos, um cliente que corte a ligação a cada pedido contorna a barreira. **O M3 do #78 só fica fechado em parte** (secção "Fecho dos achados do #78").
- **B1** O lugar da barreira fica ocupado enquanto a resposta é escrita: um cliente que não leia pode prender os 4 lugares até 15 s.
- **B2** Cada pedido recusado por "ocupado" escreve uma linha WARN (e a de acesso), sem limite, e o Compose não roda logs.

Nenhum bloqueia o merge por si só, mas **convém corrigir o M1 antes do merge** (é pequeno), e ele é **bloqueante antes de expor o endpoint (#30)**, juntamente com o limitador por cliente que já estava combinado.

## O que foi verificado e como

- **Lido:** `git status`, `git diff` de todos os ficheiros acima; `reachable.go`, `valhalla.go` e `reachable_test.go` completos; `http.go`, `docker-compose.yml`, `build-in-container.sh` e partes do `valhalla.json` (`loki`, `httpd`, `service_limits`); o ADR 0009 (diff); o relatório `0078`.
- **Nomes de fornecedores e sites (regra do pedido):** procurei nomes de sites de descarga e de fornecedores de mapas nos ficheiros versionados deste diff (backend, api, compose, `infra/routing/`, ADR 0009, web). **Sem resultados.** A pesquisa só devolveu o ficheiro local ignorado `infra/routing/sources.local` (não o abri; só obtive o nome do ficheiro). Este relatório só nomeia "OpenStreetMap".
- **Segredos:** nenhum no diff (o `VALHALLA_URL` é só `http://valhalla:8002`; o teste do `config` usa `probe-secret` de propósito para provar que o erro não repete a credencial). O `gitleaks` **não está instalado** no ambiente do revisor (exit 127): a falta de segredos é por leitura, não por scanner.
- **Não executado:** testes, `govulncheck` (exit 127, e o Go corre em Docker, que o meu scope não permite), `docker compose config`, containers, tiles. Não corri o Valhalla real.

## Threat model (STRIDE) da mudança

| Ameaça | Estado |
|---|---|
| Spoofing | `/reachable` é anónimo (por desenho, ADR 0009). O Valhalla não tem autenticação e agora a API partilha a rede com ele: ver I5 |
| Tampering | Nada do cliente chega ao Valhalla além de dois números validados e um modo de lista fechada. Resposta do Valhalla validada à letra (secção 2). Sem estado, sem cache, sem escrita em disco |
| Repudiation | A linha de acesso e a linha WARN (`route` + `kind`) chegam para diagnóstico, sem identificar quem pede (privacidade) |
| Information disclosure | Coordenadas nunca em logs, URLs, erros nem respostas; o ponto onde o Valhalla "cola" o início à estrada não sai (secção 3). Teste com coordenadas inconfundíveis em todos os caminhos |
| Denial of service | **M1**, B1, B2. Os limites do Valhalla (`search_cutoff`, `max_distance_contour`) estão apertados (B3 do #78) |
| Elevation of privilege | Sem novos privilégios: o serviço `api` mantém `read_only`, `cap_drop: ALL`, `no-new-privileges`. A rede nova só liga a API ao Valhalla (secção 5) |

## 1. SSRF e cliente HTTP para o Valhalla

| Pergunta | Resposta | Prova |
|---|---|---|
| O cliente escolhe o destino? | Não. O endereço vem só do ambiente (`VALHALLA_URL`), validado no arranque; o pedido do cliente nunca entra no URL | `valhalla.go:105` (`c.base+path`), `config.go:80-88` |
| Os caminhos são fixos? | Sim: só `/locate` e `/isochrone`, constantes no código | `valhalla.go:153,192` |
| O corpo é montado pela API? | Sim, a partir de `float64` (o ponto arredondado) e strings fixas (`auto` ou `pedestrian` por tabela fechada; contornos 15, 30, 60; `polygons`, `generalize`). O cliente não consegue acrescentar campos (`DisallowUnknownFields`; teste "the client does not choose the minutes") | `valhalla.go:74-96,172-180`, `reachable.go:101-111`, `reachable_test.go:215` |
| Redirects? | Não se seguem: devolve-se a última resposta e um estado diferente de 200 é erro (`status_302`, testado nos dois caminhos) | `valhalla.go:69,115`, `reachable_test.go:329,347` |
| Proxy do ambiente? | Não: `Proxy: nil` (o padrão do Go seria `ProxyFromEnvironment`). Teste com `HTTP_PROXY` definido | `valhalla.go:60`, `reachable_test.go:513-527` |
| Timeouts? | Ligação 2 s; `/locate` e `/isochrone` juntos 5 s com `context`. Não há `Client.Timeout`, mas o `context` está sempre presente | `valhalla.go:28,61`, `reachable.go:25,125` |
| Limite de tamanho da resposta? | `LimitReader(2 MiB + 1)` sobre o corpo **já descodificado** (o Go descomprime sozinho `gzip`, por isso o limite também cobre uma "bomba" de compressão; não testei com `gzip`); acima disso, `too_large` | `valhalla.go:118-124` |
| Tamanho do corpo do pedido? | 1 KiB (`MaxBytesReader`), `Content-Type: application/json` obrigatório (isto também impede um `<form>` de outro site de a chamar, sem CORS nem preflight) | `places.go:130-146`, `reachable.go:80-83` |
| Erros de rede deixam escapar o endereço? | Não: `post` descarta o erro original e devolve só um *kind* curto (`unreachable`, `timeout`, `read`, `status_NNN`, `bad_response`, `too_large`, `request`) | `valhalla.go:33-35,110-128` |

Sem achados críticos nem altos aqui. Notas pequenas na validação do `VALHALLA_URL` (I1).

## 2. Validação estrita da resposta do Valhalla

- **`/locate`:** exatamente 1 elemento; cada aresta com `correlated_lat` e `correlated_lon` presentes (ponteiros) e dentro do intervalo, ou é `bad_response`. `NaN` e infinitos falham (`validLatLon` com comparações positivas). Sem arestas (`null` ou `[]`) é "sem estrada" (`no_road_nearby`), não erro (`valhalla.go:156-166`).
- **`/isochrone`:** exatamente 3 *features*; `contour` presente, inteiro, sem repetidos e igual a 15, 30 e 60 (qualquer outro valor é `bad_response`); geometria só `Polygon` ou `MultiPolygon`, não vazia; anéis com pelo menos 4 pontos; cada ponto com 2 números (3 números é recusado), em intervalo; no máximo **100 000 pontos** no conjunto (o real, em Braga de carro, são 2294); coordenadas arredondadas a 5 casas; resposta reordenada (15, 30, 60) e sempre `MultiPolygon` (`valhalla.go:171-264`). O teste cobre cerca de 25 formas más (`reachable_test.go:305-379`).
- **Memória:** o `Unmarshal` corre antes de o orçamento de pontos ser aplicado, mas está limitado pelos 2 MiB de corpo (na ordem das dezenas de MB de estruturas no pior caso, com 4 pedidos em simultâneo e `mem_limit` de 256 MB). Sem problema.
- **O que não valida (I2):** fecho dos anéis, validade topológica e que 15 está dentro de 30 e este dentro de 60. É a folga de uma resposta corrompida **bem formada**, que só desenha uma forma errada. Não é um problema de segurança hoje.

## 3. Privacidade das coordenadas

| Caminho | Resultado | Prova |
|---|---|---|
| Logs da API (acesso) | Só `method`, `route` (o padrão do mux), `status`, `duration`. Nunca `r.URL`, corpo nem morada | `http.go:244-258` |
| Logs da API (falha) | Uma linha WARN com `route` e `kind`; o teste exige que a linha tenha **exatamente 4 campos** (nível, mensagem, `route`, `kind`, com a hora retirada pelo logger de teste), por isso nada mais entra por engano | `reachable.go:159-162`, `reachable_test.go:388-390`, `places_test.go:89-98` |
| Pânico | `recoverPanics` só regista o tipo do valor, não o conteúdo | `http.go:135-139` |
| URL | O ponto vai sempre no corpo de um `POST` (o do cliente e o do Valhalla) | `reachable.go:80`, `valhalla.go:105` |
| Erros | Uma frase fixa por código; nada do pedido nem de uma biblioteca | `http.go:180-202` |
| Resposta ao cliente | Só `areas`. Não repete o ponto nem o `correlated_lat/lon` | `reachable.go:57-59` |
| `correlated_lat/lon` | `NearestRoad` devolve **só a distância** e `found`; as coordenadas ficam locais à função | `valhalla.go:145-167` |
| Cache | `Cache-Control: no-store` em todas as respostas (`secureHeaders`), sem cache na API | `http.go:106-119` |
| Testes | `reachLeaks` ("41.609" e "8.317") é procurado no corpo e no log de **todos** os casos (válidos, 4xx, 422, 503, ocupado, cancelado). Os números cobrem o ponto arredondado e o `correlated_*` simulado (`41.6093...`) | `reachable_test.go:23,119-138` |

**Arredondamento único:** `lat, lon := roundTo(*req.Lat, 1e4), roundTo(*req.Lon, 1e4)` e só estes valores seguem (caixa, `/locate`, `/isochrone`). Não há outro uso de `*req.Lat` (`reachable.go:96`). O teste confirma que o Valhalla recebe `41.6092` e `-8.3178` e não o original. A caixa é verificada **depois** de arredondar, com comparações positivas dentro de `!(...)`, por isso `NaN` e `±Inf` (por exemplo `1e308*1e4`) caem em `invalid_coordinates` (`reachable.go:97`; casos "just outside the box after rounding" e `TestReachableRoundsBeforeTheBox`, `reachable_test.go:227,253`). Uma latitude de 40.74996 passa para 40.75 e é aceite: é o comportamento escolhido e está testado; o `openapi.yaml` diz `minimum: 40.75` sobre o valor **antes** de arredondar (I4).

**Valhalla:** os logs não registam o corpo (medido no #78; o `check-logs.ps1` cobre `/isochrone` e `/locate`, `check-logs.ps1:21`). Continua válido o aviso do #78: o que o Valhalla regista depende da imagem, e o script deve correr depois de cada subida.

## 4. Negação de serviço

| Pergunta | Resposta |
|---|---|
| Barreira de 4, sem fila? | Sim: `select` com `default`, o quinto recebe 503 com `Retry-After` sem esperar. Aplica-se ao `/reachable` inteiro (`/locate` incluído). Só se pede um lugar **depois** de validar o corpo e o modo: um pedido inválido ou lento a enviar o corpo não gasta lugar (`reachable.go:117-123`). Testado com 4 pedidos presos, o quinto recusado sem tocar no motor, e os lugares devolvidos em todas as saídas (`reachable_test.go:410-476`) |
| Timeout? | 5 s para `/locate` + `/isochrone`, abaixo do `WriteTimeout` de 15 s. O ADR mediu 2,6 a 2,7 s com 4 em paralelo num dia lento: a folga é de cerca de 2 vezes. A minha sugestão do #78 (3 s) ficava demasiado justa; 5 s está bem escolhido |
| O timeout cancela o pedido HTTP? | Sim (`NewRequestWithContext`). **Mas o Valhalla não cancela o cálculo** |
| A barreira limita os cálculos **no Valhalla**? | **Não, em dois casos: M1** |
| Lugar preso por clientes lentos? | **B1** |
| Linhas de log sem limite? | **B2** |
| Limite por cliente / anónimo? | Não existe (é o #30, e já era bloqueante). Ver I5 |
| `cpus: 4`, `memswap_limit`, `mem_limit`? | Do #78, medidos |

## 5. O compose e a rede `routing`

- `api` está em `default` e `routing` (`docker-compose.yml:49-51`). O comentário de que é preciso listar `default` outra vez está certo (ao nomear uma rede, a implícita deixa de existir) e sem isso a API perderia a `db`.
- `valhalla` continua **só** em `routing` e **sem** `ports` (`:93-94`); a `db` continua só em `default`; o container de dev do web usa `--network outsy_default` (`CLAUDE.md`) e portanto também não lhe chega. A afirmação "o web só chega ao Valhalla pela API" é verdadeira. Não corri `docker compose config`; li o ficheiro.
- `VALHALLA_URL: http://valhalla:8002` (`:45`), sem credenciais. **Sem `depends_on: valhalla`**, que era o meu aviso do #78, logo o `up` normal arranca sem tiles e só o `/reachable` responde 503.
- A API **mantém** a saída para a internet (está em `default`); só o Valhalla fica sem saída. A API é o único guarda do Valhalla, e o Valhalla passa a chegar a `http://api:8080` (I5, já aceite no #78).
- `docker run` da API fora do Compose (o comando do `CLAUDE.md`) **não** está na rede `routing`: sem `VALHALLA_URL` no `.env`, responde 503. Comportamento correto.

## 6. Novos códigos de erro

`invalid_mode` (422), `no_road_nearby` (422) e `routing_unavailable` (503 com `Retry-After`). Mensagens fixas, sem dados do pedido (`http.go:194-199`), e `writeError` troca qualquer código desconhecido por `internal` (`:207-209`). O `openapi.yaml` lista os três no enum do `Error`; o web só os mapeia para chaves de tradução (sem mostrar o texto do servidor; o teste do web usa `'SERVER TEXT 41.5503'` para o provar). Não há oráculo útil: `no_road_nearby` só diz ao utilizador algo sobre o ponto que ele próprio enviou, e todos os motivos de 503 (ocupado, desligado, lento, resposta estranha) são indistinguíveis para o cliente.

## 7. Autorização

`/reachable` não tem recursos de utilizador, por isso não há IDOR, e não há cookie nem sessão (CSRF não se aplica hoje; o `Content-Type: application/json` obrigatório e a falta de CORS já bloqueiam um formulário de outro site). **Anónimo e caro** é a exigência do #30 (I5).

## Fecho dos achados do #78

| Id (#78) | Pedido | Estado | Prova |
|---|---|---|---|
| M3 (1) | Barreira de 4, sem fila, sobre o `/reachable` inteiro | **Feito** | `reachable.go:22,78,117-123`; teste `TestReachableBusy` |
| M3 (2) | Timeout abaixo do máximo medido, e a barreira só liberta "quando o Valhalla responde ou o contexto expira" | **Em parte.** Timeout de 5 s: feito. A barreira liberta quando a API sai, não quando o Valhalla acaba | M1 |
| M3 (3) | `cpus` e `memswap_limit` no compose | Feito no #78 | `docker-compose.yml:113,117` |
| M3 (4) | Limitador por cliente (#30), bloqueante | Continua para o #30 | ADR 0009, Consequências |
| B3 (a) | `search_cutoff` por omissão de 35 km | **Fechado** com 1000 m, em `valhalla.json:64` e `build-in-container.sh:66`. 1000 m é mais do que 500 m (carro) e 200 m (a pé), por isso nunca corta um ponto aceite. É um **valor por omissão** do serviço, não um limite (I3) | |
| B3 (b) | `max_distance_contour` de 200 | **Fechado, a confirmar**: 0 em `valhalla.json:293` e `build-in-container.sh:68`. O passo 6 do build corre uma isócrona **por tempo** com este ficheiro, por isso prova que os contornos por tempo continuam a funcionar; **não vi prova** de que um contorno por distância é recusado (o "Como testar" do B3 do #78 ainda por fazer) | I3 |
| B3 (c) | `memswap_limit` | Feito no #78 | |

## Estado dos achados

| Id | Tema | Gravidade | Estado |
|---|---|---|---|
| M1 | A barreira liberta o lugar quando a API desiste, não quando o Valhalla acaba (o M3 do #78 só fecha em parte) | Média | Novo |
| B1 | O lugar fica ocupado durante a escrita da resposta | Baixa | Novo |
| B2 | Uma linha WARN por cada "ocupado", sem limite, e logs sem rotação | Baixa | Novo |
| I1 | `VALHALLA_URL`: `?` vazio, host qualquer, porta sem intervalo | Info | Novo |
| I2 | Resposta bem formada mas incoerente (anel aberto, 15 não está dentro de 30) | Info | Novo |
| I3 | `search_cutoff` é um valor por omissão, não um limite; `max_distance_contour: 0` por testar | Info | Novo |
| I4 | Contrato diz `minimum: 40.75` antes de arredondar; erro de digitação no ADR | Info | Novo |
| I5 | Anónimo e caro (#30 bloqueante); o Valhalla chega à API; ODbL junto das áreas | Info | Já conhecido |
| I6 | Um 400 do isócrona passa a 503 em vez de `no_road_nearby` | Info | Novo |

### M1: A barreira liberta o lugar quando a API desiste, não quando o Valhalla acaba. Média

- **Prova:** `reachable.go:117-119` (`slots <- struct{}{}` e `defer func() { <-slots }()`), `:125` (`ctx` derivado de `r.Context()`), `valhalla.go:105,110-112` (um `ctx` cancelado devolve o erro de imediato e fecha a ligação), ADR 0009 `:140-142` ("o Valhalla não cancela o cálculo quando o cliente desiste... quem o limita é a barreira de 4"). O teste `TestReachableClientGone` só olha para o log, não para quantos cálculos ficam a correr.
- **Cenário A (cliente que sai):** um script envia `POST /reachable` válidos e corta a ligação ao fim de 50 a 100 ms (`curl --max-time 0.1` em ciclo). O `net/http` cancela `r.Context()` quando a ligação cai, o `post` devolve `canceled`, o `defer` liberta o lugar, e **o Valhalla continua a calcular** o `/isochrone` (0,7 a 1,5 s com 4 threads). O lugar fica livre antes de o cálculo acabar e o atacante entra com o pedido seguinte. Resultado: o número de cálculos em curso no Valhalla deixa de estar limitado a 4, e a fila interna do Valhalla cresce. A API continua a responder, mas o **healthcheck do Valhalla** (15 s, 5 s de limite) e os pedidos legítimos ficam atrás da fila.
- **Cenário B (timeout):** com a máquina lenta (2,6 a 2,7 s com 4 em paralelo, medido num dia mau), ou com uma fila já criada pelo cenário A, o timeout de 5 s dispara; a API devolve o lugar e **aceita mais pedidos**, enquanto o Valhalla ainda tem os anteriores. É um ciclo de realimentação: quanto mais lento, mais timeouts, mais pedidos novos admitidos, mais lento.
- **Porque é Média e não Alta:** a API só escuta em `127.0.0.1` hoje e o limitador por cliente (#30) já é bloqueante antes de expor. Mas é exatamente o ponto que o M3 do #78 queria fechar, e o ADR escreve que "quem o limita é a barreira de 4", o que não é verdade nestes dois casos.
- **Correção:**
  1. **Cenário A:** o cálculo no Valhalla não deve depender de o cliente continuar ligado. Usar `context.WithTimeout(context.WithoutCancel(r.Context()), reachableTimeout)` para as duas chamadas: a API espera pela resposta do Valhalla (no máximo 5 s) mesmo que o cliente saia, e só então liberta o lugar. A resposta é descartada se ninguém a lê.
  2. **Cenário B:** quando o motivo é `timeout`, **não libertar o lugar logo**: libertá-lo mais tarde (por exemplo `time.AfterFunc(reachableTimeout, release)`, com um `sync.Once` para libertar uma só vez), para assumir que o Valhalla ainda pode estar a calcular. Alternativa mais simples: 3 lugares em vez de 4 (uma thread de folga para o healthcheck e os cálculos órfãos).
  3. Corrigir a frase do ADR e do README do backend ("the limit has to be here"): passa a ser "a barreira limita enquanto os pedidos esperam pelo Valhalla".
- **Como testar:** num teste em Go, um Valhalla falso que **ignora o cancelamento** (dorme 300 ms) e conta quantos pedidos estão em curso ao mesmo tempo (um `atomic` com o máximo). Enviar 40 pedidos, cada um com um `context` cancelado ao fim de 30 ms. Hoje o máximo observado é maior do que 4 (falha); depois da correção, é no máximo 4. Um segundo teste com o falso mais lento do que o timeout (com `reachableTimeout` mais pequeno, por exemplo através de um campo) confirma que o lugar só volta a estar livre depois do período de espera. À mão, com tiles: `docker stats` e o log do Valhalla a mostrar nunca mais de 4 pedidos `POST /isochrone` em curso durante um ciclo de `curl --max-time 0.1` com 50 pedidos em paralelo.

### B1: O lugar fica ocupado durante a escrita da resposta. Baixa

- **Prova:** `reachable.go:119` (o lugar só se devolve quando o handler termina) e `:141-147` (`json.Marshal` e `w.Write` ainda com o lugar); `main.go:98` (`WriteTimeout` de 15 s).
- **Cenário:** um cliente envia 4 pedidos válidos e **não lê** a resposta (com a janela de receção mínima). A resposta de Braga de carro é de cerca de 74 a 84 KB: se não couber nos buffers do socket, o `Write` fica bloqueado até ao `WriteTimeout` (15 s) com o lugar ocupado, e os 4 lugares ficam presos sem tocar no Valhalla. O `/reachable` fica em 503 para toda a gente enquanto o atacante mantiver 4 ligações. Não medi se o tamanho cabe nos buffers do Docker Desktop (por isso Baixa); se couber, o ataque não funciona, e se não couber é barato.
- **Correção:** libertar o lugar assim que o `Areas` devolve (antes do `Marshal` e do `Write`), em vez de `defer`. Com a correção do M1, o lugar passa a pertencer à função que fala com o Valhalla, e o handler escreve a resposta sem lugar.
- **Como testar:** um teste com um `ResponseWriter` cujo `Write` bloqueia: com 4 pedidos bloqueados na escrita, um quinto deve ser atendido com 200 (hoje 503).

### B2: Uma linha WARN por cada "ocupado", sem limite. Baixa

- **Prova:** `reachable.go:121` (`failRouting(... "busy")`), `:159-162` (WARN em todos os casos exceto cancelado), `http.go:244-258` (mais a linha de acesso). `docker-compose.yml` não tem `logging:` no serviço `api` (0 ocorrências), logo usa o `json-file` por omissão, que não roda ficheiros (I4 do #78, agora também na API). O `/readyz` limita-se a um WARN por segundo (`http.go:40-42`); aqui não.
- **Cenário:** com a barreira cheia, um cliente anónimo envia centenas de pedidos por segundo: cada um produz 2 linhas JSON de cerca de 200 bytes. Dezenas de MB por hora e, ao longo de dias, o disco da VM do Docker. A resposta é barata para a API, mas o custo passa para o disco e para quem lê o log (o sinal útil "o Valhalla está em baixo" perde-se no ruído).
- **Correção:** para `busy` (que é a API a funcionar como deve) não escrever WARN: usar DEBUG, ou um WARN com amostragem (uma por segundo, como o `/readyz`); manter o WARN para `timeout`, `status_*`, `bad_response`, `too_large`, `unreachable`. No compose, `logging: {driver: json-file, options: {max-size: 10m, max-file: "3"}}` no `api` e no `valhalla` (o resto é do #30).
- **Como testar:** com o falso preso, 100 pedidos "ocupado" produzem no máximo 1 linha WARN `busy` (e 100 de acesso). `docker inspect outsy-api-1 --format '{{.HostConfig.LogConfig}}'` mostra `max-size`.

### I1: Validação do `VALHALLA_URL`. Info

- **Prova:** `config.go:80-88`. Exige esquema `http`/`https`, host, sem credenciais, caminho vazio ou `/`, sem `?` nem `#`. O erro não repete o valor (o teste usa `probe-secret`).
- **Notas pequenas:** (a) `http://valhalla:8002/?` (query vazia forçada) passa a validação e `strings.TrimRight(base, "/")` deixa o `?`, por isso os pedidos iriam para `/` com uma query. Falha fechada (um 503 permanente, nunca um destino novo), mas é uma má configuração mal diagnosticada: reconstruir a base como `scheme://host` a partir do `url.URL` já validado, em vez de repetir o texto original. (b) O comentário diz "Valhalla on the internal network" mas qualquer host passa (por exemplo, `http://169.254.169.254`). O valor vem do ambiente do operador, que já é de confiança, por isso não é SSRF; só convém não prometer mais do que se verifica. (c) A porta não é verificada contra 0-65535 (falha ao ligar, fechado).
- **Como testar:** acrescentar `"http://valhalla:8002/?"` à lista de inválidos do `TestLoadConfigValhallaURL`, ou, se se preferir aceitar, um teste de que o pedido vai para `/locate`.

### I2: Uma resposta bem formada mas incoerente. Info

- **Prova:** `valhalla.go:224-264`. Não se verifica o fecho dos anéis (primeiro igual ao último), nem que a área de 15 minutos está dentro da de 30 e esta dentro da de 60 (o `openapi.yaml` afirma-o no `200`). O passo 6 do `build-in-container.sh` já verifica a inclusão com tiles reais, uma vez por build.
- **Impacto:** um Valhalla bugado (ou uma subida de imagem) desenharia formas erradas, sem risco de segurança: as coordenadas já estão em intervalo e o tamanho está limitado. Só passa a importar se o #75 (lugares dentro da área, que usa o polígono em PostGIS) ler esta geometria: um anel aberto pode fazer o `ST_GeomFromGeoJSON` falhar. **Validar o anel fechado antes do #75.**

### I3: `search_cutoff` é um valor por omissão; `max_distance_contour: 0` não foi provado. Info

- **`search_cutoff`:** está em `loki.service_defaults` (`valhalla.json:61-64`), que um pedido pode substituir por localização. Como a API nunca envia esse campo, só um chamador direto (outro container na rede `routing`; hoje só a própria API e o Valhalla) o poderia subir. **Não verifiquei** se a 3.9.3 tem um limite máximo para ele (não li o código). A defesa real é a API não o enviar (está no corpo montado, `valhalla.go:74-89`).
- **`max_distance_contour: 0`:** o ADR diz que "o `/isochrone` recusa contornos por distância". O diff não traz prova disso, só prova que os contornos por tempo continuam a funcionar (passo 6). Falta o teste do B3 do #78. Se o `0` for lido como "sem limite" em vez de "nenhum permitido", o limite de 200 km perde-se sem aviso: confirmar com um pedido.
- **Como testar:** `docker compose -f infra/docker-compose.yml --profile routing exec valhalla curl -s -m 5 -H 'Content-Type: application/json' -d '{"locations":[{"lat":41.5503,"lon":-8.427}],"costing":"auto","contours":[{"distance":150}]}' http://127.0.0.1:8002/isochrone` tem de dar 4xx; com `[{"time":60}]` tem de dar 200. Repetir com `"search_cutoff":35000` dentro da localização para saber se é um limite ou só um valor por omissão.

### I4: Contrato e documentação. Info

- `openapi.yaml`: `lat` com `minimum: 40.75` e `lon` com `minimum: -8.95` descrevem a caixa **antes** de arredondar, mas o servidor aceita `40.74995` (arredonda para 40.75 e só depois verifica). Um validador de contrato (ou o cliente gerado) é mais estrito do que o servidor por menos de 0,00005°. Sem impacto; só dizê-lo na descrição.
- `docs/adr/0009-rotas-e-isocronas-com-valhalla.md:98`: ficou um `5` a mais ("calculada a partir5").
- ADR `:140-142` e `backend/README.md` ("so the limit has to be here"): rever depois do M1.

### I5: Anónimo, caro, e o que o Valhalla alcança. Info (já conhecido)

- **Anónimo e caro:** nada limita o número de pedidos por cliente. A barreira só protege o Valhalla (e, depois do M1, de forma completa). O **limitador por cliente do #30 é bloqueante** antes de qualquer exposição pública do `/reachable` (já estava no ADR); a API continua em `127.0.0.1:8080`.
- **O Valhalla chega à API:** na rede `routing` o Valhalla resolve `api` e chega a `:8080` (só catálogo público, sem sessão). Não alcança a `db` (que só está em `default`). Já aceite no #78 (N2 e I1), mas **mais real agora**. O teste barato do I1 do #78 continua em falta: `docker compose --profile routing config --format json` e verificar que `valhalla` só tem a rede `routing` e nenhum `ports`, que a `db` só tem `default` e que a `api` tem `default` e `routing`.
- **ODbL (B5 do #78):** a resposta não traz atribuição, e o web tem de a mostrar **junto das áreas**. Continua no checklist do #30 e do web.

### I6: Um 400 do `/isochrone` vira 503. Info

- **Prova:** `valhalla.go:115-117` (qualquer estado diferente de 200 é `status_NNN`), `reachable.go:136-140` (503).
- **Cenário:** o `/locate` encontra uma aresta, mas o `/isochrone` pode recusá-la com 400 (por exemplo uma ilha de estradas com pouca conectividade, `minimum_reachability: 50`; não testei). O utilizador vê `routing_unavailable` com `Retry-After` e tenta outra vez sem resultado. O log tem `status_400`, por isso é diagnosticável. Não é uma vulnerabilidade, é uma falha de experiência. Se o David quiser, trata `status_400` do `/isochrone` como `no_road_nearby` (422).

## O que não verifiquei

- **Não corri nada:** nem os testes Go, nem o `go vet`, nem o `govulncheck` (sem Go no ambiente do revisor, e o Docker está fora do meu scope), nem o `gitleaks` (não instalado), nem o `trivy` ou o `osv-scanner`, nem o `docker compose config`. **Os resultados dos testes que cito (por exemplo `TestReachableBusy`) são por leitura.** A sessão principal deve correr o comando de testes e o `govulncheck` do `CLAUDE.md` e confirmar.
- **Valhalla:** não li o código-fonte nem corri o serviço. O que digo sobre o cancelamento (que o Valhalla continua a calcular), sobre o significado de `max_distance_contour: 0` e sobre o limite do `search_cutoff` por localização é conhecimento da documentação e do ADR, não testado aqui.
- **Buffers de rede do Docker Desktop (B1):** não medi se uma resposta de cerca de 80 KB fica bloqueada num cliente que não lê.
- **O cliente HTTP do Go e a descompressão:** conheço o comportamento (descomprime e o `LimitReader` aplica-se ao corpo já descomprimido), mas não o testei com um servidor que responda com `gzip`.
- **Não lido, por ordem do scope:** `infra/.env`, `infra/routing/sources.local`, `data/`.
- **Fora do âmbito:** o web (só vi as três chaves novas e o teste, sem problemas), `pt-PT.json` (não abri o ficheiro: confirmar que tem as mesmas três chaves), `schema.d.ts` (gerado) e a query de sábado (#75).

## Estado depois da revisão (sessão principal)

- **M1 corrigido:** a chamada ao Valhalla já não depende de o cliente ficar ligado (`context.WithoutCancel` com timeout), o lugar só é libertado quando o cálculo acaba, e depois de um timeout fica ocupado mais um timeout (hoje 10 s: o timeout passou de 5 s a 10 s depois desta revisão). Testes: `TestReachableClientGone`, `TestReachableSlotsStayTakenAfterATimeout`. Continua a ser uma estimativa e não uma garantia (o Valhalla não avisa quando acaba); o `cpus: 4` limita o estrago.
- **B1 corrigido:** o lugar é libertado antes de escrever a resposta. Teste: `TestReachableSlotIsFreeWhileTheAnswerIsWritten`.
- **B2 corrigido:** `busy` e `not_configured` passam a DEBUG (a linha de acesso já regista o 503) e o serviço `api` do Compose tem `logging` com `max-size` 10m e 3 ficheiros.
- **I1, I4 corrigidos:** a base do `VALHALLA_URL` é `scheme://host`; o typo do ADR foi apagado; o OpenAPI continua com os limites da caixa, que o servidor aplica depois de arredondar (anotado na descrição).
- **I2 em parte:** os anéis abertos e os `null` nas coordenadas passam a dar `routing_unavailable`. A inclusão 15 ⊂ 30 ⊂ 60 não é validada (o contrato já diz "em princípio").
- **I3:** o `max_distance_contour: 0` foi provado com os tiles reais na #79: um pedido por distância recebe HTTP 400 `Exceeded max distance: 0`. O `search_cutoff` fica em `service_defaults` (valor por omissão, não limite): um pedido pode substituí-lo, mas a API nunca o envia.
- **I5, I6 em aberto:** o limitador por cliente é o #30 (bloqueante antes de expor); o 400 do `/isochrone` continua a dar 503.
