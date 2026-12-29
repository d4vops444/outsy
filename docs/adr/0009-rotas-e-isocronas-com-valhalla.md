# 0009. Rotas e isócronas: Valhalla self-hosted, com estradas do OpenStreetMap, só para calcular

- Estado: Proposto
- Data: 2026-12-29
- Decisor: a aprovar por David Correia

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
`internal: true`**: só os serviços ligados a essa rede o alcançam (a API junta-se no #79), o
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
localização. Erros no formato do ADR 0005, com dois códigos novos: `no_road_nearby` (422) e
`routing_unavailable` (503, também para timeout, resposta grande demais ou estranha).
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
`no_road_nearby` (422) se não houver estrada ou se a distância passar de um limiar. **Os 500 m
são provisórios**: estão bem dentro da folga entre 55 m e 900 m, mas são só 11 pontos, todos
medidos com `auto`. **Calibram-se no #79, com cerca de 20 pontos escolhidos no mapa, para carro e
também a pé:** o `/locate` com `pedestrian` ainda não foi medido, e a pé 500 m são quase 7 minutos,
por isso o limiar a pé pode ter de ser mais baixo (e pode passar a ser um por modo). Custa uma
chamada a mais, mas o `/locate` é quase instantâneo.

**Lugares dentro da área (sábado).** O servidor calcula a área, e o cliente nunca envia um
polígono. O pedido leva só o ponto de partida, o modo e os minutos (15, 30 ou 60), validados
como no `/reachable`. O servidor obtém o polígono da mesma função que o `/reachable` e **calcula-o
em cada pedido, sem cache**. Depois, a query usa o polígono como parâmetro (`ST_Covers`, SQL
parametrizado). O índice atual é GiST em `(geom::geography)`, por isso a query tem de ser em
`geography` para o usar. **Se o `EXPLAIN` não mostrar o índice, para-se e pergunta-se ao David
antes de criar uma migração** (um índice GiST em `geom`).
**Cache: opção futura, e não é preciso agora.** A isócrona de 60 min de carro, medida com tiles
reais, demora 0,67 s (mediana) em Braga e 0,78 s no Porto (máximo 0,90 s), por isso o limite de
1 segundo não foi passado. Com 4 pedidos em paralelo e 4 threads, cada um demora cerca de 1,0 s:
é o caso a vigiar. Se um dia fizer falta, será em memória, com chave de 4 casas e modo, TTL curto e
poucas entradas (a API tem `mem_limit` de 256 MB), e nunca guarda nada em disco.
A forma exata do pedido (um campo novo no `/places/search`, ou um endpoint) decide-se na issue
de sábado.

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
- **O ADR 0005 ganha o status 503** e os dois códigos novos (registados aqui e no `openapi.yaml`).
- **Fica para o #79** (revisão de segurança do #78, achados M3 e B3):
  - uma barreira de 4 pedidos em simultâneo, sem fila, sobre o `/reachable` inteiro (o `/locate` incluído), e um
    timeout que cancele o pedido ao Valhalla (ele não cancela cálculos quando o cliente desiste, e o
    `timeout_seconds` dele é -1);
  - rever o `search_cutoff` (35 km por omissão) e o `max_distance_contour` (200 por omissão) depois de medir;
  - calibrar os 500 m do `no_road_nearby`, para carro e a pé;
  - a API junta-se à rede `routing`, sem `depends_on` obrigatório do Valhalla, fala só com dois caminhos fixos
    (`/isochrone` e `/locate`), sem redirects nem proxy, e nunca regista nem devolve o `correlated_lat/lon`
    do `/locate`.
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
| Pontos sem estrada (mar, serra) | ver "Ponto sem estrada por perto" | medido; limiar provisório |

O PC onde se mediu tem 8 CPUs, 16 GB de RAM (8 GB para o Docker) e o build corre com 5 GB e 4
threads. Em produção os números mudam com o hardware.
