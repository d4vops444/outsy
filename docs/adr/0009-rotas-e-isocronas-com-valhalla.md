# 0009. Rotas e isócronas: Valhalla self-hosted, com estradas do OpenStreetMap, só para calcular

- Estado: Aceite
- Data: 2026-12-29
- Decisor: David Correia

## Contexto

O produto parte do tempo livre ("até onde vais"), e isso pede a área que se alcança em 15, 30
e 60 minutos, de carro ou a pé, a partir de um ponto escolhido no mapa (issues #78 e #79). O
`produto.md` (secção 11) já aponta o Valhalla em Docker. Há três restrições:

- O ponto de partida é localização do utilizador. O ADR 0004 manda-a para o corpo de um
  `POST`, e o `CLAUDE.md` proíbe-a em logs e URLs.
- O #6 decidiu que os **sítios** não vêm do OSM. Isso não se aplica às estradas: não há outra
  fonte aberta de estradas que o Valhalla leia, e o mapa já usa dados do OSM com atribuição
  (#43, #44). Este ADR não reabre o #6.
- 60 min de carro a partir de Braga saem da caixa dos sítios atual (#75).

## Decisão

**Dados.** O extrato de Portugal inteiro do OSM (`.osm.pbf`), descarregado à mão, uma vez, para
`data/routing/` (fora do git). O URL e o SHA-256 esperado (`PBF_SHA256`) ficam em
`infra/routing/sources.local` (ignorado pelo git). O hash é fixado por uma pessoa, depois de
comparar o ficheiro com o que o site publica, e **o build não corre com ele vazio nem com um
ficheiro que não o cumpra** (um hash calculado pelo próprio script a partir do ficheiro não
provaria nada). O ficheiro de 28 dez 2026 pesa **432 192 094 bytes** (412 MiB), com MD5 igual ao
publicado pelo site e SHA-256 `b5d3e2f7d0f6dbce565383e2075ebfa44220968731f6a7eef31ac9b2d48ccf42`.
Portugal inteiro e não só o Norte: o recorte não é grátis, e uma isócrona de 60 min a partir do
Norte passa a caixa. O "Norte" aplica-se ao **ponto de partida** (validado na API), não aos dados.
A Galiza fica fora: perto da fronteira o polígono é cortado nela, e isso fica escrito no contrato.

**Imagem.** `ghcr.io/valhalla/valhalla:3.9.3@sha256:cf618ccafdead96829282acc81a70aa00947c2f28ddcf118f0194acf2fbc7e9d`
(amd64, Ubuntu 24.04, 961 MB). **O `docker-compose.yml` é o único sítio onde a imagem está
escrita**: o script de build e o teste dos logs leem-na de lá (e recusam qualquer outra que não
seja `ghcr.io/valhalla/valhalla` com tag e digest), e o Dependabot atualiza-a só ali. Verificado:
corre com `--user 65534:65534 --read-only --cap-drop ALL --security-opt no-new-privileges --tmpfs
/tmp`, traz `curl` e arranca o `valhalla_service`.
**Não é distroless** (é C++ com bibliotecas dinâmicas): é uma exceção ao ADR 0006, aceite aqui.
**Não usamos a imagem `valhalla-scripted`:** corre como root, e os seus scripts descarregam
fusos horários e velocidades da rede durante o build.

**Configuração.** A imagem não traz `valhalla.json`: gera-se com `valhalla_build_config`, a
partir da própria imagem fixada, e guarda-se em `infra/routing/`. Diferenças face ao ficheiro por
omissão: `loki.actions` só `isochrone`, `locate` e `status`; limites do isócrona explícitos
(`max_contours` 3, `max_time_contour` 60); sem base de fusos horários nem tiles de trânsito.
O `max_distance` do isócrona (25 000 por omissão) **não bloqueia** os 60 min de carro: medido com
tiles reais a partir de Braga, Porto, Bragança e Valença, todos deram 200 (é só a distância entre
localizações). O build gera também uma base de administrações (`admin.sqlite`, 8 MiB) a partir do
próprio extrato, sem rede.

**Compose.** Serviço `valhalla` com `profiles: ["routing"]`, para o `up -d --build --wait`
de hoje não depender de tiles. **Sem porta publicada e numa rede própria, `routing`, com
`internal: true`**: só os serviços ligados a essa rede o alcançam (a API, desde o #79), o
Valhalla não tem saída para a internet, e a `db` e o container de desenvolvimento do web, que só
estão em `default`, não lhe chegam. `read_only`, `cap_drop: ALL`, `no-new-privileges`, `tmpfs` em
`/tmp` (64 MB), `init: true`, `pids_limit` 256 (medido: 21 processos), **`cpus: 4`** (igual às 4
threads e à barreira de 4 pedidos da API no #79; medido com 4 isócronas de 60 min de carro ao
mesmo tempo: 4,8 s cada com 1 CPU, 2,1 s com 2 e 1,1 s com 4, e um pedido sozinho demora 0,75 a
0,81 s com qualquer limite; mais de 4 não ganha nada) e `mem_limit` de **1536m**, com `memswap_limit`
igual, para o limite não ser contornado com swap
(medido: com 1 GB e 4 pedidos de 60 min de carro em paralelo não houve OOM, mas o RSS chegou a
1125 MiB, em boa parte páginas dos tiles que o kernel pode reclamar; fica folga). O healthcheck
pede o `/locate` de um ponto de Braga e procura uma estrada na resposta: **`healthy` quer dizer
que os tiles carregaram**, porque sem tiles o `/status` responde 200 na mesma. Os tiles ficam num
**volume nomeado, montado só de leitura** (`external`: quem o cria é o script de build): o Valhalla
lê-os com `mmap`, e um bind mount de `C:\` é lento ou falha. O build dos tiles é um
passo à parte (script em `infra/routing/`), com `--network none` e o `.pbf` montado só de
leitura. O `/readyz` **não** depende do Valhalla, para a API continuar a servir sítios se ele
cair (mesma lógica do ADR 0006).

**Privacidade.** O Valhalla não tem opção para desligar o log, e `logging.type` não pode ser
vazio (o serviço aborta). **Também não há nível de log para fixar:** na versão 3.9.3 uma chave
`logging.level` é ignorada em silêncio (com `WARN`, `ERROR` e até um valor inventado o log sai
igual), por isso não se pôs. O que fica é um teste repetível, `infra/routing/check-logs.ps1`,
que se corre **depois de cada subida da imagem**: manda pedidos com coordenadas inconfundíveis e
falha se alguma aparecer no log. Medido **com tiles reais**: depois de isócronas, `locate` e quatro
pedidos inválidos com coordenadas inconfundíveis, o log (357 linhas) tem **0 ocorrências**.
Regista a linha do pedido (`POST /isochrone HTTP/1.1`), o estado e o tamanho, e as mensagens de
erro são fixas (por exemplo `Exceeded max time: 60`), sem valores do pedido. Por isso o pedido ao
Valhalla é sempre um `POST` com o corpo montado por nós, nunca texto do cliente: a linha do pedido
é o que fica no log, e num `GET` com query levaria as coordenadas (inferência, não testada). A
nossa API só regista rota, modo, duração e código de erro.

**Arredondamento.** O ponto de partida é arredondado **uma só vez, na API, a 4 casas decimais**
(~11 m), logo depois da validação. O valor arredondado é o que se usa em tudo o que vem a seguir
(Valhalla, query, logs de erro): nenhum passo posterior volta a ver o original.

**Contrato (resumo; o detalhe é do #79).** `POST /reachable` com `{lat, lon, mode}`, `mode` em
`car` ou `walk`. Os minutos são sempre 15, 30 e 60: o cliente não os escolhe. Resposta com
`areas` (um `MultiPolygon` GeoJSON por contorno, já convertido por nós), sem repetir a
localização. Erros no formato do ADR 0005, com **três** códigos novos: `invalid_mode` (422),
`no_road_nearby` (422) e `routing_unavailable` (503, com `Retry-After`: Valhalla desligado ou não
configurado, ocupado com 4 pedidos, timeout, resposta grande demais ou estranha). O ponto tem de
estar na caixa do Norte (`-8.95..-6.10`, `40.75..42.20`; **valor por omissão, a confirmar no #75**),
verificada **depois** de arredondar.
**Ponto sem estrada por perto: o critério é a distância do `/locate`.** O Valhalla **liga o
ponto à estrada mais próxima até 35 km** e devolve 200 com uma área normal calculada a partir
daí: um ponto a 1 km ou a 5 km da costa deu uma área de 16 × 28 km (15 min de carro), igual à de
um ponto numa estrada. Por isso o tamanho do contorno **não** serve: o mesmo contorno minúsculo
aparece com um ponto sem estrada (mar a 50 km: 0,6 × 0,8 km) e com um legítimo (cume do Marão,
15 min de carro: 1,9 × 2,9 km). Pôr um `search_cutoff` no pedido também não ajuda: a resposta
continua a ser 200, com o quadrado, e sem erro. O `/locate` devolve a **distância** do ponto à
estrada a que se liga, que é um número que se compara:

| Ponto | Distância à estrada |
|---|---|
| Braga (centro), Guimarães, aldeia no Gerês, cume do Marão, Peneda | 20 m, 2 m, 55 m, 41 m, 10 m |
| Planalto do Gerês (A e B), mar a 1 km, mar a 5 km, colinas da Galiza | 900 m, 1821 m, 1078 m, 6578 m, 3010 m |
| Mar a 50 km | sem estradas |

Regra: a API pergunta ao Valhalla (`/locate`, modo `auto` ou `pedestrian`) e responde
`no_road_nearby` (422) se não houver estrada ou se a distância passar de um limiar. Custa uma
chamada a mais, mas o `/locate` é quase instantâneo.

**Calibração feita no #79** (26 pontos reais com tiles reais, `/locate` com `auto` e com
`pedestrian`; distância em metros, carro / a pé): pontos legítimos (cidades, aldeias, rio,
albufeira, floresta, parques, Montesinho) ficam entre **0 e 78 m**, e o pior legítimo (Alvão) a
**283 m** nos dois modos; o mar fica a **869 m ou mais** (ou sem estrada); o planalto do Gerês
dá 900 e 1821 m de carro, mas **227 e 136 m a pé**; a Peneda dá 1126 m de carro e 351 m a pé.
Por isso o limiar é **um por modo: 500 m de carro e 200 m a pé**. A pé 500 m deixariam passar o
planalto do Gerês e deformariam a área de 15 minutos em cerca de 40% (500 m são quase 7 minutos a
pé). Limites conhecidos: são pontos escolhidos à mão, e um ponto legítimo a pé entre 200 e 283 m
de um caminho (tipo Alvão) recebe `no_road_nearby`, o que é aceitável: o utilizador escolhe um
ponto no mapa e pode escolher outro.

**Pedido ao Valhalla (achado B3 do #78, fechado no #79).** Dois caminhos fixos (`/locate` e
`/isochrone`), sempre `POST` com o corpo montado pela API, sem redirects nem proxy do ambiente. A
resposta lê-se até 2 MiB e é validada à letra: exatamente os contornos 15, 30 e 60, cada um uma
vez, `Polygon` ou `MultiPolygon`, coordenadas finitas e dentro do intervalo, anéis de pelo menos 4
pontos e no máximo 100 000 pontos no total (o real, em Braga de carro, são 2294); qualquer desvio é
`routing_unavailable`. As áreas saem com 5 casas decimais e `generalize` de 100 m (74 KB em Braga
de carro). No `valhalla.json`: **`search_cutoff` de 1000 m** (por omissão são 35 km: um ponto sem
estrada passava a ser calculado a partir de uma estrada distante; 1 km é mais do que os 500 m e
200 m da API e torna a procura barata) e **`max_distance_contour` de 0** (o `/isochrone` recusa
contornos por distância, que a API nunca pede; por omissão aceitava até 200 km). O `max_distance`
das isócronas fica no valor por omissão: medido, não impede os 60 minutos de carro. Barreira de
**4 pedidos em simultâneo**, sem fila (o quinto recebe 503 já), sobre o `/reachable` inteiro, e
**timeout de 10 s** para o `/locate` e o `/isochrone` juntos (0,8 s sozinho e 2,6 s com 4 ao mesmo
tempo num dia lento: folga de 4 vezes; abaixo dos 15 s do `WriteTimeout`). O Valhalla **não cancela o cálculo**
quando quem pediu desiste, por isso a barreira não pode libertar o lugar quando a API desiste:
a chamada ao Valhalla não depende de o browser ficar ligado (`context.WithoutCancel`, só o timeout
a limita), o lugar é libertado quando o cálculo acaba (e **antes** de escrever a resposta, para um
cliente lento não o prender), e **depois de um timeout o lugar fica ocupado mais 10 s**, mais do que
o Valhalla ainda demora. Continua a haver um limite conhecido: esse tempo
é uma estimativa, não uma garantia; o `cpus: 4` é o que limita o estrago se o Valhalla ficar
mais lento do que isso.

**Lugares dentro da área (#83, feito).** O servidor calcula a área, e o cliente nunca envia um
polígono. O pedido é o `POST /places/search` com um campo opcional `within: {mode, minutes}` (e
o `lat`/`lon` de sempre como ponto de partida), validado como no `/reachable`. O servidor obtém o
polígono da mesma função que o `/reachable` (**os mesmos 4 lugares da barreira**) e **calcula-o
em cada pedido, sem cache**. Depois, a query recebe o polígono como parâmetro (SQL parametrizado).
**Sem `within` tudo funciona como antes.**

Regras do `within` (contrato em `api/openapi.yaml`):
- **Ponto:** é o início da área, por isso é arredondado **uma vez** a 4 casas, tem de estar na
  caixa do Norte e perto de uma estrada (`invalid_coordinates`, `no_road_nearby`), e as distâncias
  medem-se a partir do ponto arredondado. Sem `within` o ponto continua a usar-se como veio.
- **Raio:** `radius_m` passa a ser **opcional** com `within`. Se vier, é uma condição a mais
  (dentro da área **e** dentro do raio). Sem `within` continua obrigatório.
- **Ordem:** a mesma de sempre, **do mais perto para o mais longe em linha reta** a partir do ponto
  (e `distance_m` é essa distância). **Não é tempo de viagem:** um lugar pode estar perto em linha
  reta e longe por estrada. Ordenar por tempo pedia uma matriz de tempos ao Valhalla, e fica fora.
- **Erros novos:** `invalid_minutes` (422, os minutos não são 15, 30 ou 60), mais `invalid_mode`,
  `no_road_nearby` e `routing_unavailable` (503) que já existiam. O `/places/search` sem `within`
  nunca devolve 503 e não depende do Valhalla.

**Desvio da decisão original (geography), medido com os 8931 lugares reais de Braga.** O ADR dizia
`ST_Covers` em `geography`, para usar o índice `places_geog_gist`. O `EXPLAIN ANALYZE` mostrou que o
índice **existe e é usado** quando a área é seletiva (carro 15 min, a pé), e que o planner passa a
Seq Scan quando a área cobre quase tudo (carro 30 e 60 min: 7394 e 8928 dos 8931 lugares), o que é
correto. **O problema era outro: o custo do `ST_Covers` em `geography` por lugar contra um polígono de
2294 pontos (cerca de 1,2 ms cada): 0,66 s (carro 15), 4,9 s (carro 30) e 10,5 s (carro 60).** A
query ficou em duas fases: `geom::geography && polígono::geography` (usa o índice) e `ST_Covers` em
`geometry` (teste exato, planar). Resultado: **21 ms (carro 15) e 41 ms (carro 60)**, com o índice
(`Index Scan using places_geog_gist`, também com plano genérico), e **exatamente os mesmos lugares
que o teste em `geography` nas 6 áreas medidas (carro e a pé, 15, 30 e 60 min: 0 diferenças)**. Não
foi preciso nenhuma migração. O limite conhecido: o teste exato é planar (retas em lon/lat, não arcos
do círculo máximo). A diferença cresce com o quadrado do comprimento da aresta: estimada em cerca de
0,4 m numa aresta de 5 km e 7 m numa de 20 km (por fórmula, não medida), abaixo dos 100 m da
simplificação do contorno (`generalize` simplifica, por isso as arestas ficam mais longas e não mais
curtas). Nas 6 áreas medidas não mudou nenhum lugar; não é uma garantia para um lugar a menos de uns
metros do contorno.

**Quantos lugares há em cada área de Braga** (Sé, 8931 lugares reais; área em km², e parte que cai
fora da caixa importada `-8.79..-8.07`, `41.28..41.80`):

| Área | Lugares | km² | Fora da zona importada |
|---|---|---|---|
| Carro 15 min | 1957 | 308 | 0,0% |
| Carro 30 min | 7394 | 2014 | 1,6% |
| Carro 60 min | 8928 | 7299 | **54,2%** |
| A pé 15 / 30 / 60 min | 573 / 956 / 1307 | 3,5 / 13,3 / 53,6 | 0,0% |

Duas consequências: **a área de 60 min de carro apanha 8928 dos 8931 lugares**, por isso o `within`
só filtra de verdade a 15 e 30 min e a pé; e **mais de metade (54,2%) da área de 60 min de carro
não tem lugares porque cai fora da zona importada**, e o utilizador não tem forma de saber que o
mapa "vazio" ali é falta de dados. A web deve dizê-lo quando mostrar esta área.

**Tempo total do pedido** (20 pedidos seguidos, stack normal, Braga, `limit` 50): `within` de carro
15, 30 e 60 min demora **0,70, 0,72 e 0,73 s (mediana)**, a pé 30 min **0,035 s**; a pesquisa sem
`within` demora 0,009 s e o `/reachable` 0,71 s. Ou seja, **o Valhalla é cerca de 97% do tempo** e a
base de dados 10 a 40 ms.
**Cache: não feita, com a análise do #83 para decidir.** Números medidos (stack normal, Braga, 20
pedidos): a parte do Valhalla custa **0,70 s** (carro) e 0,03 s (a pé), a da base de dados 10 a
40 ms. A chave natural é `(modo, lat, lon)` com o ponto já arredondado a 4 casas, e **uma entrada
serve os três tempos** (a API pede sempre os contornos 15, 30 e 60), por isso o `/reachable` e o
`within` de qualquer tempo, a partir do mesmo ponto e modo, partilham a mesma. Com cache, um pedido
repetido custaria só a parte da base de dados (10 a 40 ms em vez de 0,70 a 0,73 s: menos cerca de
95%), e **não ocuparia um dos 4 lugares da barreira**. Um fluxo "desenhar a área e depois buscar os
lugares" faz dois pedidos iguais: sem cache 1,4 s e dois lugares, com cache 0,75 s e um. Custo: uma
entrada de carro são cerca de 74 KB (a pé 4 KB), por isso 128 entradas ficam abaixo de 10 MB (a API
tem `mem_limit` de 256 MB e usa cerca de 9 MB em repouso). **Recomendação:** vale a pena uma cache
pequena em memória (128 entradas, TTL curto, nada em disco, nunca registada em log) **com
`singleflight`**, para dois pedidos iguais em simultâneo (o `/reachable` e o `within` disparados
juntos) fazerem um só cálculo. A decisão é do David; o ponto a pesar é que a cache guarda uma
localização aproximada em memória durante o TTL. Medições anteriores, do Valhalla sozinho: A isócrona de 60 min de carro, medida com tiles
reais, demora 0,67 s (mediana) em Braga e 0,78 s no Porto (máximo 0,90 s), por isso o limite de
1 segundo não foi passado. Com 4 pedidos em paralelo e 4 threads, cada um demora cerca de 1,0 s:
é o caso a vigiar. **Medições do #79.** Pela API, com a stack normal e 20 pedidos seguidos
(3 contornos, Braga, carro): mediana **0,786 s**, mínimo 0,733 s, máximo **0,903 s**. Comparação
direta no Valhalla, 20 pedidos alternados com os valores antigos (`search_cutoff` 35000 e
`max_distance_contour` 200) e os novos (1000 e 0): mediana 0,795 s contra 0,775 s, máximo 0,896 s
contra 1,018 s, ou seja, **os dois limites novos não alteram a latência**. Num momento anterior, com
outras coisas a correr na máquina, o mesmo pedido chegou a 1,0 a 1,5 s (e 2,6 a 2,7 s com 4 ao mesmo
tempo, 2 s nos primeiros com a cache fria): é a variação a esperar num PC partilhado, e é o que
justifica o timeout de 10 s. O limite de 1 s da condição acima **passou-se de forma ocasional (um
máximo de 1,018 s, e nos dias lentos)**; não se pôs cache (decisão do David, a rever com o `within`,
que pede a mesma área duas vezes), mas fica à vista. Se um dia fizer
falta, será em memória, com chave de 4 casas e modo, TTL curto e
poucas entradas (a API tem `mem_limit` de 256 MB), e nunca guarda nada em disco.

## Alternativas consideradas

- **Outra fonte de estradas:** nenhuma aberta que o Valhalla leia. Os conjuntos de estradas de
  outras fontes abertas também derivam do OSM, e não vêm no formato que o Valhalla lê.
- **Serviço público de rotas:** a localização sairia para um terceiro, o que o `CLAUDE.md` não
  permite sem uma razão forte, e teria limites e termos de uso.
- **OSRM ou GraphHopper:** o OSRM não faz isócronas nativas. O GraphHopper é Java, com mais
  memória, e o `produto.md` já escolheu o Valhalla.
- **Imagem `valhalla-scripted`:** é mais cómoda (constrói e serve), mas corre como root e usa a
  rede no build.
- **Extrato só do Norte:** poupa disco e tempo de build (não medidos), mas custa um passo de
  recorte e dá polígonos cortados em estradas que saem da caixa.
- **O cliente envia o polígono da área:** é a forma mais simples de a query usar, mas deixa o
  cliente pedir qualquer área e obriga a validar geometrias arbitrárias.
- **Um identificador opaco da área:** o cliente devolvia um `area_id` em vez do polígono. Fica
  de fora porque obriga a guardar estado, com expiração e a pensar em IDOR, só para evitar
  recalcular uma isócrona.
- **Cache do polígono desde a primeira versão:** adia-se, porque não há medição que a justifique
  (ver "Lugares dentro da área").
- **Guardar as áreas na base de dados:** precisava de uma migração e deixava localizações
  aproximadas em disco. A memória perde-se no reinício, o que é o desejável.

## Consequências

- **Atribuição:** "© OpenStreetMap contributors" continua visível nos créditos do mapa. As áreas
  calculadas são, em princípio, uma "obra produzida" da ODbL (atribuição, sem share-alike); os
  tiles do Valhalla são uma base derivada e **nunca se distribuem** (nem num pacote offline).
  Não sou jurista: **a confirmar** antes do deploy público (#30).
- **Dados que envelhecem:** o extrato é de uma data. Atualizar é um novo download e um novo build,
  à mão por agora (#30 trata de o automatizar, com o URL ainda fora do git).
- **Superfície nova:** a imagem é Ubuntu, não distroless, e o Trivy do #39 vai apontar CVEs da
  base. O `.pbf` é input não confiável processado por C++: o build corre sem rede nem capabilities.
- **Custo por pedido:** o `/reachable` é caro e não tem login. A API não tem limitador de pedidos
  hoje; este endpoint leva um limite de concorrência e um timeout próprios, e o limitador por
  cliente fica para o #30.
- **O ADR 0005 ganha o status 503** e os três códigos novos (`invalid_mode`, `no_road_nearby`,
  `routing_unavailable`; registados aqui e no `openapi.yaml`).
- **Feito no #79** (revisão de segurança do #78, achados M3 e B3): a barreira de 4 pedidos e o
  timeout, o `search_cutoff` e o `max_distance_contour` revistos e medidos, os limiares calibrados
  (500 m de carro e 200 m a pé), e a API na rede `routing`, sem `depends_on` do Valhalla, com dois
  caminhos fixos, sem redirects nem proxy, e sem registar nem devolver o `correlated_lat/lon`
  do `/locate` (teste: nenhuma coordenada no log nem na resposta, em todos os caminhos).
- **Fica para o #30:** o limitador de pedidos por cliente (bloqueante antes de expor o `/reachable`); a atribuição
  ao OSM junto das áreas, os tiles nunca em artefactos públicos e os termos de uso do site do extrato.
- **Aceites sem alterar** (revisão do #78): o container de build escreve no `valhalla.json` versionado (B1: é um
  ficheiro só de caminhos e limites, que se revê no diff antes de qualquer commit) e um rebuild apaga os tiles
  bons antes de construir os novos (B4: acontece à mão, com o serviço parado, e o build é de ~3 minutos).

## Números

| Quê | Valor | Estado |
|---|---|---|
| Extrato de Portugal | 432 192 094 bytes | medido |
| Imagem do Valhalla (3.9.3) | 961 164 906 bytes | medido |
| Tiles (`tiles.tar`) + base de administrações | 560 MiB + 8 MiB | medido |
| Build: administrações / tiles / tar / total | 16 a 18 s / 119 a 159 s / 1 s / 142 a 185 s | medido em duas corridas (4 threads, 8 CPUs do PC) |
| 4 isócronas de 60 min de carro ao mesmo tempo, por limite de CPUs | 4,8 s (1), 2,1 s (2), 1,1 s (4) | medido |
| Pico de RAM no build (maior processo) | 4095 MiB (limite de 5 GB, sem OOM) | medido |
| RAM do serviço em funcionamento | 538 MiB com 1 pedido; 1125 MiB com 4 em paralelo | medido |
| Isócrona de 60 min de carro (3 contornos) | Braga 0,67 s, Porto 0,78 s, Bragança 0,17 s (medianas) | medido |
| Isócrona a pé (3 contornos) | ~0,02 s | medido |
| Resposta de Braga, 3 contornos, `generalize` 100 | 84 261 bytes, 2294 pontos no contorno de 60 min | medido |
| Pedidos nos logs (com tiles reais) | 0 ocorrências em 357 linhas | medido |
| `max_distance` do isócrona | não bloqueia os 60 min | medido |
| Pontos sem estrada (mar, serra) | ver "Ponto sem estrada por perto" | medido (26 pontos); 500 m de carro, 200 m a pé |

O PC onde se mediu tem 8 CPUs, 16 GB de RAM (8 GB para o Docker) e o build corre com 5 GB e 4
threads. Em produção os números mudam com o hardware.
