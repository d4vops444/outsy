# Revisão de segurança: #78, Valhalla no Docker Compose e build dos tiles

- **Branch:** `feat/78-valhalla` (diff não commitado)
- **Âmbito:** `infra/docker-compose.yml` (serviço `valhalla`, rede `routing`, volume externo), `infra/routing/` (`build-tiles.ps1`, `build-in-container.sh`, `valhalla.json`, `README.md`, `sources.local.example`), `docs/adr/0009-rotas-e-isocronas-com-valhalla.md`, e o diff de `.gitignore`, `CLAUDE.md` e `infra/README.md`. Contexto: `CLAUDE.md` (Segurança), ADR 0004, 0006, `.github/dependabot.yml`, `.gitattributes` e o relatório `0015-api-docker.md` (N2).
- **Revisor:** agente `security-reviewer`
- **Data:** 2026-12-29

## Veredicto

**Aprovado, com 4 achados médios e 5 baixos a tratar. Não há críticos nem altos.**

O desenho de base é bom: sem porta publicada, rede `internal`, `loki.actions` reduzido a `isochrone`, `locate` e `status`, imagem por digest, build sem rede e sem capabilities, tiles só de leitura no serviço, e a localização só em corpo de `POST`. Nenhuma das conclusões abaixo contradiz os factos medidos que me deste (utilizador 65534, `read_only`, `cap_drop`, 0 coordenadas nos logs com o nível por omissão, isolamento das redes, 137 no `stop`).

O que merece atenção:

- **M1** `-Volume` não é validado, e o build apaga tudo o que estiver no volume (e faz `chown` ao topo). Um erro de digitação com `outsy_pgdata` apaga a base de dados.
- **M2** A imagem que lê o `.pbf` não confiável está escrita à mão em 3 sítios e o Dependabot só atualiza um (o do compose, que é o que corre sem dados hostis).
- **M3** O custo do endpoint futuro: o Valhalla continua a calcular depois de a API desistir, não tem timeout próprio e o serviço não tem limite de CPU. O #79 tem de limitar a concorrência *antes* de chamar o Valhalla.
- **M4** O checksum do extrato é um circuito fechado: quem o grava é quem descarregou. Só prova que o ficheiro não mudou desde então. O ADR guarda um SHA-256, mas o script nunca o compara.

Nenhum bloqueia o merge do #78 por si só. M1 e M2 são correções pequenas e convém fazê-las antes do commit. M3 é para o #79 (e para o #30, no limitador por cliente).

## O que foi verificado e como

- **Lido:** `git status`, `git diff` de `.gitignore`, `CLAUDE.md`, `infra/README.md` e `infra/docker-compose.yml`; `build-tiles.ps1`, `build-in-container.sh`, `valhalla.json`, `README.md` e `sources.local.example` completos; o ADR 0009 completo; os ADR 0004 e 0006; `.github/dependabot.yml`, `.gitattributes`; relatórios `0015` e `0059` (formato).
- **Nomes de fornecedores e do site (ponto 8):** procurei os nomes dos sites de descarga de extratos do OSM e os padrões de URL de extratos no repositório todo (menos `data/`, `node_modules/`, `.git/`, `.claude/`). **Sem resultados** em ficheiros versionados ou novos. O ADR diz só "o site" e o README "the download site". O único URL (`https://example.invalid/region/latest.osm.pbf`) é um exemplo inválido. `git status --ignored infra/routing` mostra `!! infra/routing/sources.local` (ignorado) e `sources.local.example` como novo e versionável (a regra `!infra/routing/sources.local.example` funciona). **Não li o `sources.local`** (por ordem do scope e do hook).
- **Segredos:** nenhum nos ficheiros novos (o `valhalla.json` tem só caminhos e limites, o compose não tem variáveis de ambiente no serviço). O `gitleaks` não está instalado no ambiente do revisor (exit 127), por isso a falta de segredos é por leitura, não por scanner.
- **Não executado:** nenhum container, nenhum build, nenhum scanner (ver "O que não verifiquei").

## Threat model (STRIDE) da mudança

| Ameaça | Estado |
|---|---|
| Spoofing | O Valhalla não tem autenticação, e não precisa: só quem estiver na rede `routing` lhe chega. Hoje ninguém. No #79 a API junta-se, e passa a ser o único guarda (secção 5) |
| Tampering | Imagem por digest, tiles `:ro` no serviço, config `:ro`. Mas o build (que processa dados hostis) escreve num ficheiro versionado (B1), usa um digest escrito à mão (M2) e o checksum não prova origem (M4) |
| Repudiation | Os logs só têm a linha do pedido. Sem identificação de quem pede, por desenho (privacidade). O limitador por cliente é do #30 |
| Information disclosure | 0 coordenadas nos logs com o nível por omissão (medido). Não há teste que o impeça de regredir numa subida de imagem (B2) |
| Denial of service | M3 (concorrência, timeout, CPU) e B3 (limites do `service_limits`) |
| Elevation of privilege | Serviço: 65534, sem capabilities, sem novos privilégios, `read_only`. Build: igual, mas com o `.pbf` hostil e dois montes de escrita (volume e `valhalla.json`). Um volume mal escolhido destrói dados (M1) |

## 1. Código C++ a processar um `.pbf` não confiável (ponto 1)

| Pergunta | Resposta | Prova |
|---|---|---|
| O parser corre isolado? | Sim: `--network none`, `--cap-drop ALL`, `no-new-privileges`, `--read-only`, utilizador 65534, `--memory` e `--memory-swap` iguais (sem swap), `--cpus`, `--pids-limit 512`, `/tmp` em tmpfs de 256 MB | `build-tiles.ps1:29-31` |
| O `.pbf` pode ser alterado pelo container? | Não: `/in` é `:ro` | `build-tiles.ps1:31` |
| Onde pode o container escrever? | No volume (`/tiles`), no `/tmp` e **num ficheiro do repositório** (`/export/valhalla.json`) | `build-tiles.ps1:31-32` (B1) |
| O que um bug de memória no parser conseguiria? | Escrever tiles e `valhalla.json` à vontade, sem rede e sem privilégios. O dano de maior alcance é o serviço depois carregar tiles adulterados (mmap) e o `valhalla.json` do repositório | |
| Quem é o atacante realista? | Não é um ficheiro qualquer: o `.pbf` vem por HTTPS de um site, e o OSM é editável por qualquer pessoa. Vandalismo no OSM dá **rotas erradas**, não código. Um `.pbf` malformado só chega se o site ou o canal forem comprometidos | |
| Downloads com limite? | Não: `Invoke-WebRequest -OutFile` sem limite de tamanho e sem forçar `https`. Quem põe `http://` no `sources.local` perde a integridade em trânsito (o hash é calculado depois, ver M4) | `infra/routing/README.md:22-23` |
| Disco e memória do build? | Memória: contida pelos 5 GB e sem swap (um `.pbf` que rebente a memória dá 137, e o script avisa). Disco do volume: sem limite, mas o tamanho dos tiles acompanha o `.pbf`, e o script nunca corre um `.pbf` que tenha falhado o hash | `build-in-container.sh:32-35` |
| A superfície do serviço é a mínima? | Sim: `loki.actions` só com 3 acções (as outras, como `route`, `matrix`, `trace_attributes`, `tile`, ficam desligadas), `status.allow_verbose` falso | `valhalla.json:54-59,266-268` |

Sem achados críticos aqui. Os pontos fracos são o volume (M1), o ficheiro que o build escreve (B1) e a origem do ficheiro (M4).

Sugestão de baixo custo (não é achado): o script podia recusar um `.pbf` com mais de 1 GiB antes de o montar (o de Portugal tem 412 MiB), para um ficheiro enorme não gastar o disco da VM do Docker.

## 2. Cadeia de fornecimento (ponto 2)

| Pergunta | Resposta |
|---|---|
| A imagem está fixada por digest? | Sim, no compose, no script e no README. Não confirmei no registo (sem Docker) se o digest é o índice multi-arquitetura ou o manifesto `amd64` (o ADR diz `amd64`) |
| O Dependabot (docker) cobre esta imagem? | **Em parte.** O ecossistema `docker-compose` em `/infra` (`dependabot.yml:60-71`) lê o `image:` do `docker-compose.yml`, por isso uma subida de versão do Valhalla chega como PR (com `cooldown` de 7 dias). **Não cobre** `build-tiles.ps1:14` (o digest da imagem que processa o `.pbf`), `infra/routing/README.md:58` nem o ADR. Não verifiquei que o Dependabot atualiza uma referência `tag@digest` num `ghcr.io` (conheço o comportamento, não o vi neste repositório). O ecossistema `docker` continua por configurar (S1 da `0015`) e agora não é preciso para esta imagem |
| O checksum prova origem? | Não. Quem o grava é quem descarregou (README:29-30), e o próprio README o diz (linha 33). O ADR tem o SHA-256 de 28 dez 2026 e o MD5 publicado pelo site, mas o script não os compara com nada |
| Há assinatura ou atestados da imagem? | Não verifiquei (`cosign`, SLSA). Sem Docker nem rede |
| O CI vê esta imagem? | Não: não há nenhuma referência a `valhalla` em `.github/`. O Trivy do #39 vai apontar CVEs da base Ubuntu 24.04 (ADR, "Consequências") |

## 3. Parâmetros do script (ponto 3)

| Parâmetro | Onde entra | Resultado |
|---|---|---|
| `-PbfName` | `Test-Path`, `Join-Path` (`build-tiles.ps1:19-20`), argumento do `bash` (`:33`), `"$IN/$PBF_NAME"` e `"$IN/$PBF_NAME.sha256"` entre aspas (`build-in-container.sh:32-33,59-60`) | **Sem injeção.** Está sempre entre aspas e nunca chega a um `eval`, `sh -c` ou `subprocess(shell=True)`: o `stage` passa uma lista. Um nome com `..` lê, no máximo, um ficheiro que o próprio David indicou (`/in` é `:ro`). Info |
| `-Threads` | `[int]`, `--cpus` e `--mjolnir-concurrency "$THREADS"` | Sem problema |
| `-Memory` | `--memory` e `--memory-swap` | Texto livre, mas só vai para o Docker, que o recusa se for inválido |
| `-Volume` | `docker volume create`, `chown` como root, `-v "${Volume}:/tiles"` | **M1** |
| `$PBF_NAME` com espaços | Entre aspas em todo o lado | Sem problema |
| `.sha256` com CRLF ou sem hash | Só se usa o primeiro campo, e o vazio falha (`build-in-container.sh:32,34`) | Falha fechado |
| `find "$OUT" -mindepth 1 -delete` | `OUT=/tiles` é constante no script (`:11`), não vem de um argumento. O perigo está no que o `-v` monta em `/tiles` (M1). O `find -delete` não segue links simbólicos | Ver M1 |

## 4. Os dois bind mounts (pontos 4)

- **`build-in-container.sh:/build.sh:ro`** (`build-tiles.ps1:31`): só de leitura, vem do repositório. Sem problema. Na prática é código que corre no container, por isso o `git diff` do ficheiro conta como revisão de código.
- **`valhalla.json:/export/valhalla.json` com escrita** (`build-tiles.ps1:32`, `build-in-container.sh:66`): o container que processa o `.pbf` hostil tem escrita num ficheiro que (a) está no repositório e (b) o serviço lê depois por `./routing/valhalla.json:/config/valhalla.json:ro` (compose). Ver B1.
- **Linha 21 do script:** cria um ficheiro vazio se `valhalla.json` não existir, para o Docker não o criar como pasta. Correto. Em Linux/macOS o `chown` ao `65534` não chega ao ficheiro do host, por isso a escrita falharia (o script é só PowerShell, por isso é só um aviso de portabilidade).

## 5. A rede interna e o que muda no #79 (ponto 5)

- **Hoje:** o serviço só está em `routing` (`internal: true`, `docker-compose.yml:86,124-126`), sem `ports`. Provado por ti: sem resolução de nome a partir de `default`, sem acesso do Windows, sem internet. A `db` e o container de desenvolvimento do web (`outsy_default`) não lhe chegam. **Isto resolve o N2 da `0015` para o Valhalla**: ele não consegue chamar a `api:8080` nem a `db`.
- **No #79:** a API passa a estar em `default` (porta 8080, base de dados) **e** em `routing`. Consequências:
  - O Valhalla passa a poder chamar a `api:8080` (sem autenticação, mas só serve o catálogo público: o N2 mantém-se igual). Não alcança a `db`: a API não encaminha tráfego.
  - A API é o único guarda: toda a defesa do Valhalla (limites, forma do pedido, tamanho da resposta) vive no código do #79.
  - **Não pôr `depends_on: valhalla` na API** sem `required: false`: com o profile desligado, o Compose recusava arrancar a API, e perdia-se a garantia "arranca sem tiles".
  - A API só deve chamar dois caminhos fixos (`/isochrone`, `/locate`) num endereço vindo do ambiente (`VALHALLA_URL`), com o corpo montado por nós a partir de campos validados (o cliente nunca o envia), sem seguir redirects, sem proxy, com timeout e `io.LimitReader` na resposta (o mesmo padrão do `healthcheck.go`, ver `0015`, secção 3). Sem URL vindo do cliente não há SSRF.
- **Guarda contra regressões (Info, I1):** a rede só é "sem saída" enquanto o Valhalla não estiver também em `default`. Uma linha a mais num futuro PR ("para depurar") desfaz-o sem erro nenhum. Um teste barato: `docker compose --profile routing config --format json` e verificar que `valhalla` só tem a rede `routing` e nenhum `ports`.

## 6. DoS: o que o serviço faz com 4 threads e pedidos grandes (ponto 6)

O Valhalla nunca é chamado pelo cliente (a API monta o corpo), por isso os limites do `service_limits` são a rede de segurança de um chamador direto (uma API comprometida, ou outro container na rede `routing`). O que decide o custo real é o #79.

- **`httpd.service.timeout_seconds: -1`** (`valhalla.json:212`): o serviço não tem timeout de pedido. E o Valhalla **não cancela** um cálculo quando o cliente desiste. Cenário: um atacante envia 20 `POST /reachable` por segundo a partir de pontos diferentes (a localização é um `float` livre, não há cache); a API devolve 503 ao fim de 2 s, mas o Valhalla continua a calcular os pedidos antigos (cada um cerca de 0,7 a 1 s com 4 threads, medido), e a fila cresce. O tempo de resposta sobe para toda a gente, incluindo o healthcheck. Ver M3.
- **Sem limite de CPU no serviço:** o `mem_limit` e o `pids_limit` estão no compose, mas não há `cpus`. Quatro threads a 100 % durante um flood deixam o PC sem folga (a API, a `db` e o browser do David partilham as mesmas 8 CPUs). O script de build já tem `--cpus`, o serviço não.
- **Sem `memswap_limit`:** com `mem_limit: 1536m` e sem `memswap_limit`, o Docker deixa o container usar mais 1536 MB de swap (quando a VM tem swap): o OOM deixa de ser a falha rápida que se mediu. Efeito de disponibilidade, não de confidencialidade. O build já o evita (`--memory-swap`).
- **Limites do `valhalla.json` (B3):** `isochrone` com `max_contours: 3`, `max_time_contour: 60` e `max_locations: 1` estão bem. Falta apertar `max_distance_contour: 200` (km, por omissão; só interessa a quem pedir contornos por distância, que a API nunca pede) e `search_cutoff: 35000` (35 km, por omissão): é a distância máxima a que o `/locate` e a isócrona procuram uma estrada. Um ponto no mar a 50 km (o teste do ADR) obriga o Valhalla a varrer 35 km de tiles antes de dizer "sem estradas". O ADR escolhe o critério 500 m: o `/locate` pode levar um `search_cutoff` por localização (já perto de 500 a 1000 m) e fica mais barato e com uma resposta vazia, em vez de calcular 35 km. Isto só se confirma com tiles; para o #79.
- **O `/locate` por pedido (custo extra):** cada `POST /reachable` faz duas chamadas (`/locate` e `/isochrone`). O `/locate` é quase instantâneo, mas conta para a concorrência: o limite do #79 tem de ser pelo `/reachable` inteiro, não só pelo `/isochrone`.
- **O que está certo:** `loki.actions` sem `route`/`matrix`/`trace_*` (o grosso dos pedidos caros, como matrizes e `trace_route`, nem é aceite); `pids_limit` 256 (medido: 21); `mem_limit` com folga medida; `init: true`.

## 7. Privacidade das coordenadas (ponto 7)

| Caminho | Resultado | Prova |
|---|---|---|
| Logs do Valhalla | Só a linha do pedido (`POST /isochrone`), estado e tamanho, 0 coordenadas (medido por ti, com o nível por omissão) | ADR, "Privacidade" |
| URL | Sempre `POST`, corpo montado pela API. Uma query com coordenadas no URL levaria-as ao log (o ADR di-lo, como inferência) | ADR 0004 e `infra/routing/README.md:65` |
| Ponto do healthcheck | Constante (centro de Braga, 4 casas): não é dado pessoal. O corpo vai em `docker inspect` e no `State.Health.Log`, nada que identifique alguém. O healthcheck também escreve uma linha de pedido de 15 em 15 s no log, só ruído | `docker-compose.yml:109-118`, `build-in-container.sh:14-15` |
| Erros do `/locate` e do `/isochrone` | Mensagens fixas (por exemplo `Exceeded max time: 60`). Medido com 4 pedidos inválidos. Não medido: erros de JSON malformado, `date_time` inválido, coordenadas fora das tiles | ADR |
| Nível de log | Não está definido no `valhalla.json` (`logging` só tem `type`, `color`, `file_name`). Fica o da imagem. Se uma versão nova passar o nível por omissão para `DEBUG`, ou se alguém o subir "para depurar", o serviço pode registar mais do que a linha do pedido | `valhalla.json:2-6` (B2) |
| Resposta do `/locate` | Inclui `correlated_lat/lon` (o ponto ligado à estrada). A API não pode registá-lo nem devolvê-lo ao cliente (é localização aproximada do pedido) | para o #79 |
| Arredondamento | 4 casas, uma só vez na API: ~11 m, ainda é "localização de uma rua". O `CLAUDE.md` manda arredondar a "casa"; aqui serve para o cálculo, não para guardar, por isso é aceitável **desde que nunca se guarde nem registe** (o ADR diz-o) | ADR, "Arredondamento" |
| Cache e persistência | Nenhuma, por decisão do David. `tmpfs` só com os sockets IPC | ADR |

## 8. Nomes de fornecedores, `.gitignore` e segredos (ponto 8)

- **Sem fornecedores em ficheiros versionados** (ver "O que foi verificado"): o ADR, o README, o script e os comentários do compose usam "o site" e "the download site".
- **`.gitignore`:** `infra/routing/*.local*` seguido de `!infra/routing/sources.local.example` está correto (verificado com `git status --ignored`). O extrato fica em `/data/` e `*.osm.pbf`; o `.sha256` fica em `/data/routing/`. O `valhalla.json` está **de propósito** fora do ignore (versionado).
- **Info (I2): o nome do ficheiro** `portugal-261228.osm.pbf` (região mais data) e o `latest.osm.pbf` do exemplo seguem uma convenção que alguns sítios conhecem. Não é o nome do fornecedor, por isso não conta como achado. Se o David quiser o nome só local, pode usar `-PbfName` e um nome neutro (o default está em `build-tiles.ps1:6` e na CLAUDE.md/README).
- **Info (I3): `*.osm.pbf`** só apanha esse nome. Um `.pbf` com outro nome posto em `infra/routing/` entra no `git status` como novo (o `.gitattributes` trata `*.pbf` como binário, mas não o ignora). Acrescentar `*.pbf` ao `.gitignore` é uma linha.

## 9. Licença ODbL e atribuição (ponto 9)

Não sou jurista (o ADR diz o mesmo). O que o diff faz e o que falta:

- **Está bem:** "© OpenStreetMap contributors" fica visível; os tiles nunca se distribuem; as áreas calculadas são resultados ("obra produzida"), não uma extração do OSM; a base de lugares não vem do OSM (#6), por isso a combinação com o polígono não cria uma base derivada do OSM.
- **Risco (B5):** (a) a atribuição tem de estar **junto** de onde se mostram as áreas, e não só nos créditos do mapa (o #44 usa créditos do terreno que talvez não sejam os do OSM); (b) o `.pbf` e os tiles nunca podem ir parar a um artefacto público (cópia de segurança do volume, imagem Docker com os tiles, artefacto do CI, pacote offline); (c) uma cache futura de polígonos em disco ou numa base de dados seria uma base derivada e entra na discussão da licença (o ADR já a proíbe); (d) os termos de uso do site de onde vem o extrato (limites de descarga, frequência) não estão registados em lado nenhum, e o #30 vai automatizar descargas.
- **Correção:** acrescentar ao checklist do #30 uma linha "atribuição ODbL junto das áreas no web; sem tiles em artefactos públicos; termos do site das descargas".

## Estado dos achados

| Id | Tema | Gravidade | Estado |
|---|---|---|---|
| M1 | `-Volume` sem validação: `chown` e `find -delete` num volume (ou caminho) qualquer | Média | Novo |
| M2 | A imagem do build escrita à mão em 3 sítios, só uma coberta pelo Dependabot | Média | Novo |
| M3 | DoS: o Valhalla não cancela, sem timeout, sem `cpus`; limite de concorrência do #79 | Média | Novo (para o #79) |
| M4 | O checksum só prova "não mudou depois do download", e o script não compara com o ADR | Média | Novo (limitação já escrita no README) |
| B1 | O container de build escreve em `valhalla.json`, versionado e lido depois pelo serviço | Baixa | Novo |
| B2 | Nível de log do Valhalla não fixado e sem teste de regressão das coordenadas | Baixa | Novo |
| B3 | `search_cutoff` e `max_distance_contour` ao valor por omissão (35 km e 200 km); sem `memswap_limit` | Baixa | Novo |
| B4 | O rebuild destrói os tiles bons antes de construir os novos e não vê se o serviço está a correr | Baixa | Novo |
| B5 | ODbL: atribuição junto das áreas, artefactos públicos, termos do site | Baixa | Novo |
| I1 | A rede `internal` só protege enquanto o Valhalla não entrar em `default` | Info | Novo |
| I2 | O nome do ficheiro do extrato segue uma convenção conhecida | Info | Novo |
| I3 | `.gitignore` só apanha `*.osm.pbf` | Info | Novo |
| I4 | O passo do `chown` (root com `CHOWN`) não tem `--read-only` nem `--memory`; o `json-file` do Docker não roda | Info | Novo |

### M1: `-Volume` sem validação: `chown` e `find -delete` num volume qualquer. Média

- **Prova:** `build-tiles.ps1:7` (parâmetro livre), `:23` (`docker volume create $Volume`), `:25` (`--user 0 ... chown 65534:65534 /tiles`), `:32` (`-v "${Volume}:/tiles"`) e `build-in-container.sh:38` (`find "$OUT" -mindepth 1 -delete`, que corre **depois** do checksum e **sem** olhar para o que lá está). O compose também aceita `VALHALLA_TILES_VOLUME` (`docker-compose.yml:134`) para testes, o que torna o nome alterável por hábito.
- **Cenário:** o David quer repetir o teste noutro volume e escreve `.\build-tiles.ps1 -Volume outsy_pgdata` (o nome que ele conhece do `docker volume ls`), ou cola um caminho `C:\...` (o `-v` aceita caminhos absolutos do Windows, e passa a ser um bind mount). O script faz `chown` ao topo do volume (o Postgres deixa de arrancar por causa do dono) e o build apaga tudo. É perda de dados sem confirmação. Num `-Volume C:\code\outsy` apagava o repositório.
- **Correção:** (1) no PowerShell, validar o nome antes de qualquer `docker`: `if ($Volume -notmatch '^valhalla-tiles[a-z0-9._-]{0,40}$') { throw ... }` (um prefixo fixo e sem `:`, `\` nem `/`); (2) dentro do container, antes do `find`, recusar um volume que já tenha conteúdo e não tenha vindo deste script, por exemplo `[ -z "$(ls -A "$OUT")" ] || [ -f "$OUT/tiles.tar" ] || [ -f "$OUT/valhalla.json" ] || { echo "not a tiles volume"; exit 1; }`. A segunda camada protege também quem chamar o `.sh` à mão.
- **Como testar:** `.\infra\routing\build-tiles.ps1 -Volume outsy_pgdata` e `-Volume C:\tmp\x` têm de falhar com uma mensagem, sem correr nenhum `docker`. Com `-Volume valhalla-tiles-test`, um volume vazio novo, o build corre. Com um volume que tenha só um ficheiro `x`, o container sai com 1 e o `x` continua lá.

### M2: A imagem do build está escrita à mão em 3 sítios. Média

- **Prova:** `build-tiles.ps1:14`, `infra/routing/README.md:58`, ADR `0009:30` (os três com o digest `sha256:cf618cca...`) e o compose `docker-compose.yml:79` (o único que o Dependabot, `dependabot.yml:60-71`, lê).
- **Cenário:** o Dependabot propõe o Valhalla 3.9.4 (por exemplo com correção do parser) e o David aceita o PR do compose. O serviço sobe de versão, mas o `build-tiles.ps1` continua a correr a 3.9.3 sobre o `.pbf` hostil: ou o build corre com a versão **vulnerável** (a que processa os dados da internet), ou os tiles da versão antiga não carregam na nova (o healthcheck falha, falha fechado, mas ninguém percebe porquê). O ficheiro `valhalla.json` gerado também difere de versão para versão.
- **Correção:** uma só fonte. O script lê a imagem do compose, por exemplo `docker compose -f infra/docker-compose.yml --profile routing config --images` (filtrando a linha do `valhalla`), ou grep da linha `image:`; e o README remete para o compose em vez de repetir o digest. O ADR é um registo (pode manter o digest que decidiu).
- **Como testar:** mudar o digest só no compose e correr o script: tem de usar o novo (e falhar o `pull` se não existir). Um teste: `Select-String` no `docker-compose.yml`, `build-tiles.ps1` e `README.md` para `valhalla:\d+\.\d+\.\d+@sha256:[0-9a-f]{64}` devolve um único valor distinto.

### M3: O endpoint futuro é caro, sem login, e o Valhalla não cancela. Média (para o #79)

- **Prova:** `valhalla.json:212` (`timeout_seconds: -1`), `docker-compose.yml:104-105` (há `mem_limit` e `pids_limit`, mas não `cpus` nem `memswap_limit`), `docker-compose.yml:84` (4 threads). O ADR diz "limite de concorrência e timeout próprios" e deixa o limitador por cliente para o #30; mas não diz o que acontece à fila do Valhalla quando a API desiste.
- **Cenário:** ver secção 6. Um cliente anónimo envia pontos aleatórios a alguns pedidos por segundo. Cada `/reachable` custa 0,7 a 1 s de 4 threads (60 min de carro, medido), por isso 5 a 10 pedidos por segundo chegam para saturar o serviço. A API responde 503 por timeout, mas o trabalho continua, e os pedidos legítimos (e o healthcheck de 15 s) ficam atrás da fila. O PC fica lento (sem `cpus`).
- **Correção:** (1) no #79, uma barreira de concorrência na API com o **mesmo número que as threads (4)** e **sem fila** (um quinto pedido recebe `routing_unavailable` 503 de imediato, não espera), aplicada ao `/reachable` inteiro (`/locate` incluído); (2) o timeout da API (sugestão 3 s) abaixo do tempo máximo medido com folga, e a barreira só liberta quando o Valhalla responde ou o contexto expira (não no início do timeout), para o número de cálculos a correr nunca passar de 4; (3) no compose: `cpus: "4"` e `memswap_limit: 1536m` (o `mem_limit` sozinho deixa a mesma quantidade de swap); (4) o limite por cliente continua no #30 e é **bloqueante** antes de expor o endpoint (já está nas "Consequências" do ADR).
- **Como testar:** com a stack e o profile, 50 pedidos em paralelo ao `/reachable` (quando existir): no máximo 4 em cálculo (ver `docker stats` e o log do Valhalla), os outros 503 imediatos, e um `/healthz` da API continua abaixo de 200 ms. `docker inspect outsy-valhalla-1 --format '{{.HostConfig.NanoCpus}} {{.HostConfig.MemorySwap}}'` dá `4000000000 1610612736`.

### M4: O checksum só prova "não mudou depois do download", e o script não compara com o ADR. Média

- **Prova:** `infra/routing/README.md:29-33` (o `.sha256` é gerado a partir do ficheiro descarregado), `build-in-container.sh:32-35` (compara o ficheiro com o `.sha256` que está ao lado dele), ADR `0009:24-25` (SHA-256 e MD5 de 28 dez 2026, só no documento).
- **Cenário:** um download truncado ou trocado (proxy, site comprometido, `http://` no `sources.local`) gera o seu próprio `.sha256` e o build aceita-o. O README avisa para comparar com o que o site publica, mas é um passo manual que se esquece. A gravidade é média e não baixa porque o ficheiro vai para um parser em C++ (secção 1).
- **Correção:** guardar o hash esperado fora do `.sha256` gerado localmente: por exemplo `PBF_SHA256=...` em `sources.local` (copiado do site ou do ADR), e o script falhar se o ficheiro local não der esse valor. Para um extrato novo, o David atualiza esse valor depois de o comparar com o site. Forçar `https://` no README (`$url -like 'https://*'`). O MD5 do site (se for o único publicado) só serve contra corrupção, não contra adulteração.
- **Como testar:** alterar um byte do `.pbf` com o `.sha256` regenerado: o build tem de falhar por não coincidir com o valor de `sources.local`; com `PBF_SHA256` em falta, o script falha (não aceita o vazio).

### B1: O container que processa o `.pbf` escreve num ficheiro versionado que o serviço depois lê. Baixa

- **Prova:** `build-tiles.ps1:32` (bind mount com escrita), `build-in-container.sh:66` (`cp "$CFG" /export/valhalla.json`, **depois** de `valhalla_build_tiles`), compose `docker-compose.yml:91` (o mesmo ficheiro, `:ro`, no serviço).
- **Cenário:** um bug de memória no `valhalla_build_tiles` com um `.pbf` hostil reescreve `valhalla.json` (por exemplo, `loki.actions` com mais acções, limites mais altos, `logging.level` a `TRACE`). O `git diff` mostraria a alteração, mas o David vê-o depois de o ter corrido. Pré-condição alta (RCE no parser, no container endurecido e sem rede), e quem controla o parser já controla os tiles (o dano maior); por isso Baixa.
- **Correção:** gerar o `valhalla.json` num passo próprio, **antes** e **sem** o `.pbf` (um segundo `docker run` curto, só com `valhalla_build_config`, que é determinístico e escreve só o ficheiro), e tirar o bind mount do container que lê o `.pbf`. Depois um `git diff --exit-code infra/routing/valhalla.json` no fim do script (ou um aviso a pedir o diff antes de usar o serviço).
- **Como testar:** `docker inspect` (ou ler o `docker run` do script) não mostra nenhum `-v` com escrita para um caminho do repositório; o build deixa o `valhalla.json` sem alterações (`git status`) se a imagem não mudou.

### B2: Nível de log não fixado e sem teste de regressão das coordenadas. Baixa

- **Prova:** `valhalla.json:2-6` (só `type`, `color`, `file_name`; sem `level`); o ADR mede 0 ocorrências em 357 linhas, com o nível por omissão desta versão (o `README`, linha 65, repete "Checked with real tiles").
- **Cenário:** uma subida da imagem (PR do Dependabot, ver M2) muda o nível por omissão ou acrescenta um log de análise com a localização, e nada o apanha: a regra "localização nunca em logs" do `CLAUDE.md` depende de uma medição de uma versão.
- **Correção:** fixar `logging.level` no `valhalla.json` gerado (o menos verboso que ainda dê a linha do pedido, a confirmar com tiles), e acrescentar ao fim do `build-in-container.sh` (ou a um passo manual de cada subida de imagem) um teste: enviar um pedido com uma coordenada inconfundível (por exemplo, 41.987654, -8.123456) e `grep` no log do serviço; falha se aparecer qualquer parte. Documentar no README que cada PR de subida de imagem corre esse teste.
- **Como testar:** com a coordenada de teste e o profile, `docker compose --profile routing logs valhalla | Select-String '987654|123456'` tem de vir vazio.

### B3: Limites por omissão que ficam largos, e sem `memswap_limit`. Baixa

- **Prova:** `valhalla.json:64` (`search_cutoff: 35000`), `:293` (`max_distance_contour: 200`), e M3 para o `memswap_limit`.
- **Cenário:** a API é a única quem fala com o Valhalla, por isso o impacto é só para um chamador direto ou um erro de código no #79 (por exemplo, um campo que passe `distance` em vez de `time`). Sem esses limites, um só pedido pode pedir contornos de 200 km (ou 35 km de procura para um ponto no mar). O ADR já decide que o critério é o `/locate` a 500 m.
- **Correção:** no #79, `/locate` com `search_cutoff` por localização no valor que o critério usa (em vez de deixar o do serviço), e baixar `max_distance_contour` para o mínimo que o Valhalla aceite (confirmar que 0 ou um valor pequeno não impede os contornos por tempo); acrescentar ao `valhalla.json` as duas linhas só se a medição com tiles o confirmar (os 500 m são provisórios). `memswap_limit: 1536m` no compose.
- **Como testar:** um `POST /isochrone` à mão (de um container na rede `routing`) com `"contours":[{"distance":150}]` devolve erro 4xx; com `"contours":[{"time":60}]` continua a dar 200.

### B4: O rebuild apaga os tiles bons antes de construir os novos. Baixa

- **Prova:** `build-in-container.sh:37-38` (`find ... -delete` antes do passo 4), README `:43` ("Stop the service first"). O script não verifica se o serviço está a correr.
- **Cenário:** o David reconstrói com o serviço de pé: o serviço continua a servir o ficheiro apagado (mmap) até reiniciar; se o build falhar a meio (137, ou um `.pbf` mau), fica o volume vazio e o serviço, ao reiniciar, não arranca. Disponibilidade, sem confidencialidade, e em dev é aceitável; mas torna-se real em produção (#30).
- **Correção:** construir para `$OUT/next` e só no fim trocar (`mv`) e apagar o antigo, ou, mais barato, recusar quando houver um container a usar o volume (`docker ps --filter volume=$Volume -q` não vazio) com uma mensagem a mandar parar o serviço.
- **Como testar:** com o serviço a correr, o script falha antes de apagar; com um `.pbf` com o hash errado, o volume antigo continua intacto (já é verdade hoje: a verificação do hash vem antes do `find`).

### B5: ODbL, atribuição e termos do site. Baixa

Ver secção 9. **Prova:** ADR `0009:142-145` ("a confirmar antes do deploy público"). **Correção:** a linha para o checklist do #30. **Como testar:** `Select-String` da palavra "ODbL" no checklist do #30, e no web, as áreas só aparecem com a atribuição do OSM visível junto delas (teste e2e do #79 ou do web).

### Info

- **I1:** ver secção 5, "Guarda contra regressões".
- **I2 e I3:** ver secção 8.
- **I4:** (a) `build-tiles.ps1:25` corre como root com `CHOWN`, sem `--read-only` nem `--memory`: não processa dados hostis (só um `chown`), por isso é aceitável, mas custa uma flag a mais para ficar igual aos outros. (b) O driver de logs por omissão (`json-file`) não roda ficheiros: um `POST /locate` de 15 em 15 s dá cerca de 1 MB por dia. Sem problema hoje. (c) O container do serviço traz `curl`, `bash` e `python3`: com uma execução de código no Valhalla, um atacante ficava com ferramentas, mas sem rede de saída (rede `internal`) e sem capabilities. A mitigação é a rede, por isso o I1 tem importância.

## O que não verifiquei

- **Docker e rede:** não corri nenhum container, build, `docker inspect`, nem `docker compose config`. Os factos que dás como provados (utilizador, `read_only`, rede `internal`, logs sem coordenadas, 137, healthy em 7 s) não os repeti: aceitei-os e só verifiquei que o código não os contradiz.
- **Scanners:** `gitleaks` não está instalado no ambiente do revisor (exit 127). `trivy`, `osv-scanner`, `govulncheck` e `npm audit` não correm sobre este diff (sem código Go nem npm). **O Trivy sobre a imagem do Valhalla é do #39 e não foi feito.** Não corri o `trivy config` sobre o compose.
- **Registo e imagem:** não confirmei que o digest `sha256:cf618cca...` existe, se é o índice ou o manifesto `amd64`, nem que é a 3.9.3; não verifiquei assinaturas da imagem; não sei se a 3.9.3 tem CVEs conhecidos ou se há uma 3.9.x mais recente.
- **Valhalla:** não li o código-fonte. O que digo sobre o `search_cutoff` por localização no `/locate`, sobre `max_distance_contour` (o que acontece com um valor baixo), sobre o `locate` e o limite de `max_locations`, sobre o que o Valhalla faz com a fila quando um cliente desiste e sobre o nível de log por omissão é conhecimento da documentação e não foi testado aqui.
- **Dependabot:** não confirmei que o `docker-compose` do Dependabot atualiza uma referência `tag@digest` em `ghcr.io`.
- **Docker Desktop:** que os `tmpfs` do compose levam `noexec,nosuid` por omissão (o serviço arranca, por isso o `tmpfs` serve os sockets IPC, mas não vi as opções), e o comportamento do bind mount de um único ficheiro com escrita (o `cp` do script sobre um ficheiro montado).
- **Não lido, por ordem do scope:** `infra/routing/sources.local`, `data/routing/*` (o `.pbf` e o `.sha256`), `infra/.env`.
- **Fora do âmbito:** o código do #79, os endpoints futuros e a query de sábado. Só deixei lá as exigências (secções 5 e 6, M3).

## Estado das correções (sessão principal, 29 dez 2026)

Sem achados críticos nem altos. O David aprovou a revisão e a rede interna `routing`. Estado de cada achado:

| Id | Estado | O que se fez / onde fica | Prova |
|---|---|---|---|
| M1 | Corrigido | `build-tiles.ps1` só aceita `-Volume` que comece por `valhalla-tiles`; o container recusa esvaziar um volume que tenha ficheiros mas não tenha `tiles.tar` nem `valhalla.json` | `-Volume pgdata-fake-test` recusado sem criar nada; volume de teste com um ficheiro estranho: o build parou no passo 2 e o ficheiro ficou |
| M2 | Corrigido | o `docker-compose.yml` é o único sítio da imagem: `build-tiles.ps1` e `check-logs.ps1` leem-na de lá (`docker compose config --images valhalla`) e recusam qualquer imagem que não seja `ghcr.io/valhalla/valhalla:<versão>@sha256:<64 hex>` | build completo com a imagem lida do compose; o digest já não está no script nem no README |
| M3 | Em parte | feito no compose: `memswap_limit: 1536m` e `cpus: 4` (medido: 4 pedidos de 60 min em paralelo, 4,8 s com 1 CPU, 2,1 s com 2, 1,1 s com 4). A barreira de 4 pedidos e o timeout ficam escritos para o #79, e o limitador por cliente para o #30 (ADR 0009, Consequências) | `docker inspect`: 4 000 000 000 nano-CPUs, `Memory` = `MemorySwap` |
| M4 | Corrigido | `PBF_SHA256` em `sources.local` (vazio no `.example`, com explicação); o script recusa se estiver vazio, mal formado ou se o ficheiro não o cumprir, e a comparação é feita dentro do container, sobre o ficheiro que ele vai ler | hash vazio, ficheiro de fontes em falta e hash errado: todos recusados (o último no passo 1, em 3 s); hash certo: build completo, `CHECK OK` |
| B1 | Aceite | o container de build escreve no `valhalla.json` versionado: é um ficheiro só de caminhos e limites, revisto no diff antes de qualquer commit | — |
| B2 | Alternativa | **não há nível de log para fixar**: em 3.9.3 a chave `logging.level` é ignorada em silêncio (com `WARN`, `ERROR` e `bogus` o log sai igual). Em vez disso, `infra/routing/check-logs.ps1`, para correr depois de cada subida da imagem: pedidos com coordenadas inconfundíveis e falha se alguma aparecer, ou se vir menos de 5 linhas de pedidos | 46 linhas de log, 6 de pedidos, 0 com coordenadas; controlo positivo: o mesmo padrão apanha uma coordenada de teste |
| B3 | Para o #79 | `search_cutoff` e `max_distance_contour` ficam nos valores por omissão até se medir | — |
| B4 | Aceite | um rebuild apaga os tiles bons antes de construir os novos: faz-se à mão, com o serviço parado, e o build demora ~3 minutos | — |
| B5 | Para o #30 | atribuição ao OSM junto das áreas, tiles nunca em artefactos públicos, termos de uso do site do extrato | — |
| I1 a I4 | Sem ação | — | — |
