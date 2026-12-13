# Plano: issue #7, web (Nuxt + Tailwind + MapLibre) e o primeiro ecrã visível

> Autor: architect · 12 dez 2026 · Estado: **aprovado pelo David (D1 a D14 e P1 a P10), por implementar**
> Branches propostos: um por PR (secção 12), todos a partir da `main`

> **Fontes deste plano e o que não consegui ler:**
> - **Issue #7:** o scope do architect bloqueia o `gh` (`architect não pode correr 'gh issue view 7'`). **Não li a issue.** Usei o pedido da sessão principal e os requisitos do David que vieram com ele. Se a issue disser outra coisa, prevalece a issue: **cola-a aqui antes de aprovares**.
> - **Imagens de referência (1.png, 2.png, 3.png):** o hook bloqueia a leitura fora do repositório. Usei a descrição que recebi: na 1, estilo escuro, edifícios 3D extrudidos e mapa inclinado; na 2, uma vista aérea 3D realista; a 3 é o estilo plano do OpenStreetMap, que é para evitar.
> - **Factos de licenças e limites:** não tenho acesso à web neste scope. O que vem da minha memória e não confirmei numa fonte primária está marcado como **(a verificar)**. Nada marcado assim deve passar para um ADR aceite sem ser confirmado.
> - Não existe `graphify-out/`.

> **Aviso de confidencialidade (pedido do David):** o fornecedor dos tiles e do terreno ainda não está decidido e **não pode aparecer em público** (README, UI, código, commits, nomes de pacotes). **Este ficheiro está num repositório público.** Por isso o plano não usa nomes de fornecedores: descreve cada opção pelas características e usa rótulos (T1 a T7 para os tiles, E1 a E4 para o terreno). **O mapa rótulo-nome não está no repositório** (o Anexo A foi apagado); o David guarda-o fora do repo. As fontes de **dados** (OpenStreetMap, Overture, Copernicus) aparecem pelo nome no corpo: já estão no `produto.md` e vão ter de aparecer na atribuição do mapa de qualquer forma.

> **Sem `TODO(human)` nesta issue**, a pedido do David.

---

## Objetivo

Primeiro ecrã visível do Outsy, no telemóvel e no PC:

1. **App Nuxt** em `apps/web/` (TypeScript, Tailwind v4), com a app em **inglês e tradução para português** desde o primeiro commit.
2. **Mapa 3D com ar realista:** estilo escuro, edifícios extrudidos, inclinação (pitch) de cerca de 60°, relevo do terreno, horizonte com céu. **Não pode parecer o estilo plano do OpenStreetMap.** Tem de ser grátis e não pode ter chaves.
3. **Sítios reais da nossa API:** chama o `POST /places/search` com o seed de Braga (o #33, já feito) e mostra os sítios no mapa e numa lista.
4. **Segurança e privacidade desde o início:** CSP restrita, nenhum segredo no cliente, o browser só fala com a nossa origem, nenhum pedido a terceiros e a localização nunca em URLs nem em logs.
5. **Testes e CI:** testes unitários, um e2e básico em viewport de PC e de telemóvel, e jobs novos no CI sem Actions novas.

**Fica de fora, de propósito:**
- **PWA, service worker e modo "no bolso" offline** (funcionalidade 11): os dados do mapa ficam já num formato que serve para o offline (secção 2), mas o service worker é outra issue.
- **Geolocalização ("perto de mim"):** ver D5. O mapa abre centrado em Braga.
- **Importação de dados reais (#6, Overture/OSM):** vem **depois** do #7, como o David decidiu.
- **Web no Docker Compose com Caddy** (uma só origem também em produção): issue nova a seguir ao #7 (secção 9).
- **Ícones no mapa (sprites), o pin com as riscas PR/GR e o tema claro:** chegam com o `docs/design.md`.
- **Mudanças na API:** nenhuma. O contrato atual chega (secção 6).

**ADR:** sim, um rascunho: [`docs/adr/0007-o-browser-so-fala-com-a-nossa-origem.md`](../adr/0007-o-browser-so-fala-com-a-nossa-origem.md). Fixa uma regra para todo o projeto: a API, os tiles, o terreno, as fontes e o estilo do mapa são todos servidos pela nossa origem, e a CSP impõe isso (`connect-src 'self'`). Não nomeia fornecedores. Fica em **Proposto** até ao merge do PR 4.

---

## 1. Pasta: `apps/web/` e não `web/`

O pedido fala em `web/`, mas **o resto do projeto já usa `apps/web/`**: o `CLAUDE.md`, o `produto.md` (§10), o `README.md`, o `scopes.json` (o web-dev só escreve em `apps/web/`), o `.claude/agents/web-dev.md`, o plano 1 e o placeholder `apps/web/README.md`, que já existe.

**Recomendo `apps/web/`.** Não muda nada. Mudar para `web/` tocava em 6 ficheiros, incluindo o `scopes.json`, que é a fronteira de segurança dos agentes, e o ganho era só uma pasta a menos.

**Monorepo sem ferramentas:** há um único pacote JavaScript, por isso **não** há `package.json` na raiz, nem npm workspaces, nem turborepo. O `apps/web/` é um projeto npm sozinho. Quando houver um segundo pacote JS, reavalia-se.

---

## 2. Mapa: dados, 3D e estilo

### 2.1 Primeiro, o que é possível de graça (crítica honesta)

- **A imagem 1 (escuro, edifícios extrudidos, inclinado) é possível**, grátis e sem chaves, com o MapLibre e vector tiles: `fill-extrusion` para os edifícios, `raster-dem` para o terreno, `hillshade` para o sombreado do relevo e `sky` para o horizonte.
- **A imagem 2 (aérea fotorrealista) não é possível nestas condições.** Os modelos 3D fotorrealistas que existem são pagos, precisam de uma chave no cliente, os termos proíbem guardá-los em cache e usá-los offline, e o MapLibre não os desenha sozinho (seria preciso juntar outro motor 3D pesado). Os ortofotomapas grátis têm resolução de 10 m (servem para paisagem, não para cidade) ou licença não comercial **(a verificar)**. **Proposta:** o alvo é a imagem 1. O "realista" vem do relevo, do sombreado, da luz e do céu, não de fotografia. **Pergunta P9.**
- **"Derivado do OpenStreetMap" não quer dizer "parecer o OpenStreetMap".** Quase todos os vector tiles grátis vêm dos dados do OSM. A imagem 3 é o *estilo* OSM Carto (raster, claro, cheio de cor). Quem decide o aspeto é o **estilo**, e o estilo é nosso (2.4). A única coisa do OSM que fica visível é a atribuição, que é obrigatória (2.5).

### 2.2 Privacidade: quem vê os pedidos de tiles

Este é o argumento mais forte e decide a escolha. **O mapa abre onde a pessoa está ou onde mora**, e cada pedido de tile diz ao servidor que zona o browser está a ver, com zoom de rua, junto com o IP. Se os tiles vierem de um servidor de terceiros, **estamos a enviar a localização aproximada do utilizador a um terceiro**, contra o requisito do David e contra a regra "dados de localização nunca se vendem" (`produto.md` §13).

Há ainda uma diferença de formato que conta:
- **Tiles `z/x/y`:** cada pedido é um URL como `/tiles/16/31234/24567.pbf`. **A posição vai no URL** e acaba em qualquer log de acesso, incluindo o nosso Caddy.
- **PMTiles:** um único ficheiro, lido aos bocados com pedidos HTTP `Range`. O URL é sempre `/tiles/basemap.pmtiles`, e a posição só se deduz do cabeçalho `Range`. Os logs de acesso normalmente não guardam esse cabeçalho, mas o log JSON do Caddy guarda os cabeçalhos do pedido **(a verificar)**, por isso fica uma nota para o #30: tirar o `Range` do log em `/tiles/`.

### 2.3 Opções de tiles base (vector)

Todas as opções com 3D derivam dos dados do OSM. "OSM" na tabela quer dizer licença ODbL: atribuição obrigatória e share-alike se redistribuirmos uma base de dados derivada.

| # | Opção (sem nome) | Dados | Custo | Chave | Edifícios com altura | Quem vê os pedidos | Offline | Notas |
|---|---|---|---|---|---|---|---|---|
| **T1** | **Extrato (bbox) de um "planeta" diário em PMTiles, servido por nós** | OSM (+ Natural Earth nos zooms baixos) | 0 € (só o disco) | Não | Sim, se o esquema trouxer `height`/`min_height` **(a verificar no spike, 2.6)** | **Só nós** | **Sim**: o mesmo ficheiro serve o modo "no bolso" | Um comando faz o extrato por pedidos `Range`, sem descarregar o planeta. É o formato que o `produto.md` já escolheu |
| **T2** | **Gerar nós os tiles** a partir do extrato de Portugal do OSM, com um gerador open source (esquema com `render_height` garantido) | OSM | 0 € | Não | Sim (`render_height`, com altura por defeito quando falta) | **Só nós** | Sim | Precisa de um container Java e de descarregar polígonos de água e Natural Earth (cerca de 1 GB a mais). O esquema pede atribuição própria (CC BY 4.0) **(a verificar)** |
| T3 | Instância pública grátis de tiles abertos, sem chave | OSM | 0 € | Não | Sim | **O terceiro** (IP + zona) | Não | Sem SLA. Pede atribuição ao projeto **(a verificar)**. Bom para um protótipo, mau para a privacidade |
| T4 | Servidor público grátis com contentor descarregável, sem chave | OSM | 0 € | Não | Provavelmente sem altura no esquema dele **(a verificar)** | O terceiro (ou nós, se o descarregarmos) | Só se descarregado | Esquema diferente; os estilos 3D são mais fracos |
| T5 | Serviço comercial com plano grátis | OSM | Grátis com limite mensal; **só uso não comercial** **(a verificar)** | **Sim, no cliente** | Sim, e com satélite e terreno | O terceiro | Não (termos) | Quebra o "sem chaves no cliente" |
| T6 | Serviço comercial com plano grátis "localhost sem chave" | OSM | Grátis com créditos; **não comercial** **(a verificar)** | Em produção sim (ou autorização por domínio) | Sim | O terceiro | Não | Mesmo problema que o T5 |
| T7 | SDK proprietário (fork original, licença fechada desde a v2) ou tiles 3D fotorrealistas | Próprios | **Pago** a partir de um limite | Sim | Sim (fotorrealista) | O terceiro | Não (termos) | Não é compatível com o MapLibre, ou precisa de outro motor 3D. Fora |

**Recomendação: T1**, com o **T2 como plano B** se o spike (2.6) mostrar que o esquema do T1 não traz alturas.
- **Porquê o T1:** custo zero, nenhuma chave, **nenhum terceiro vê onde o utilizador está**, a CSP fica em `'self'`, já é o formato para o offline e é a escolha que o `produto.md` já tinha feito.
- **Contras que aceitamos:** um ficheiro grande que se descarrega uma vez e não vai para o git (o `.gitignore` já tem `*.pmtiles` e `data/`), um processo de atualização (fica para o #30), e alturas dos edifícios que dependem do que está no OSM (2.7).
- **O T3 fica descartado**, mesmo só para dev: a CSP e o código ficavam com um domínio de terceiros que depois tinha de sair, e o David também usa a app onde mora.

### 2.4 Terreno (relevo)

| # | Opção | Dados | Custo / chave | Quem vê os pedidos | Notas |
|---|---|---|---|---|---|
| **E1** | **Terreno global já em PMTiles (codificação `terrarium`), extraído por bbox e servido por nós** | Copernicus DEM GLO-30 e outros | 0 €, sem chave | **Só nós** | Mesma ferramenta e mesmo processo do T1. Atribuição ao Copernicus obrigatória (texto exato **a verificar**) |
| E2 | Tiles de terreno `terrarium` num bucket público de dados abertos | SRTM, GMTED, outros | 0 €, sem chave | O terceiro (se forem lidos diretamente) | Dá para descarregar só a bbox e converter para PMTiles: vira E1 com mais trabalho |
| E3 | Gerar nós o terreno a partir do Copernicus DEM | Copernicus GLO-30 | 0 € | Só nós | Mais ferramentas (GDAL e um conversor para RGB). Só se o E1 não existir ou tiver lacunas |
| E4 | Terreno de um serviço comercial | Vários | Precisa de chave | O terceiro | Fora (mesma razão que o T5) |

**Recomendação: E1.** Braga tem relevo a sério (Bom Jesus, Sameiro, a Falperra), por isso com `exaggeration` perto de 1,2 o 3D lê-se bem.

### 2.5 Licenças e atribuição (obrigatória, visível no mapa)

| Fonte | Licença | Obrigação | Deriva do OSM? |
|---|---|---|---|
| OpenStreetMap (T1, T2) | ODbL 1.0 | "© OpenStreetMap contributors", visível no mapa e com link. Share-alike só se redistribuirmos a base de dados derivada | — |
| Esquema de tiles do T2 | CC BY 4.0 **(a verificar)** | Atribuição ao projeto do esquema | Sim (os dados) |
| Natural Earth (zooms baixos) | Domínio público | Nenhuma | Não |
| Copernicus DEM (E1, E3) | Licença Copernicus, grátis com atribuição **(a verificar o texto)** | Atribuição | Não |
| Overture (depois do #6) | Edifícios e base: ODbL (incluem OSM); sítios: CDLA-Permissive-2.0 **(a verificar por tema)** | Atribuição ao OSM, ao Overture e às fontes de cada tema | **Parcialmente** (vários fontes, incluindo OSM) |
| MapLibre GL JS | BSD-3-Clause | Aviso de licença no bundle (já incluído) | Não |
| Fontes dos rótulos do mapa (Noto Sans, por exemplo) | SIL OFL 1.1 | Pode redistribuir-se; guardar o ficheiro da licença | Não |

- **Verificação em fontes primárias (12 dez 2026), resultado sem nomes:** a nota completa, com URLs e citações, está fora do repo (tem os fornecedores). Confirmado: (a) o mapa base T1 é ODbL (Produced Work), o design CC0 e o código BSD-3; a atribuição obrigatória é só a do OpenStreetMap, e a do projeto é pedida mas não obrigatória; (b) a camada de edifícios do T1 tem `height` e `min_height`; (c) o T1 desaconselha o *hotlinking* das builds e pede que se copie o ficheiro para o nosso armazenamento (já é o desenho); (d) o T2 exige creditar o projeto do esquema (CC BY 4.0) além do OSM; (e) o OSM aceita "© OpenStreetMap contributors" (ou "OpenStreetMap" com link para `openstreetmap.org/copyright`) num canto do mapa; (f) os edifícios do Overture são ODbL e pedem "© OpenStreetMap contributors, Overture Maps Foundation". **Por confirmar:** a estabilidade do terreno E1 (um só mantenedor) e as quotas de download de T1 e E1; o texto exato de atribuição do Copernicus e do instituto nacional de cartografia de Portugal (o E1 tem fontes por zona, cada uma com a sua licença: CC BY 4.0 em Portugal continental, a reconfirmar); os tamanhos reais dos extratos (`--dry-run`); e **a atribuição do E1 não é um texto único**, por isso o web tem de mostrar as fontes que vierem do `attribution.json` do terreno. **Nada disto deve ir para um ADR "Aceite" antes de fechar os "por confirmar".**
- **A atribuição do mapa base vem dos metadados; a do terreno não** (corrigido no PR 3, issue #43, depois de ver os ficheiros reais). O `attribution` do PMTiles do mapa base credita o OpenStreetMap e o `AttributionControl` do MapLibre mostra-o. Mas o **terreno juntado só credita o produtor dos tiles e não as fontes de dados** de elevação, e as licenças dessas fontes (CC BY 4.0, a licença Copernicus) exigem crédito. Por isso o web tem de mostrar os créditos das fontes de terreno por si (`customAttribution`, com uma lista mantida no código a partir da tabela completa, que fica num ficheiro local não versionado até à decisão do fornecedor, #30). Esta lista **não é opcional**: o PR 4 leva um e2e que falha se o texto visível do mapa não tiver o OpenStreetMap e cada crédito da lista (issue #44), e o checklist da #30 exige a tabela completa antes do deploy público. A tabela é um retrato da versão do manifesto do terreno usada; refaz-se ao atualizar os dados.
- **A atribuição tem de estar sempre visível ou a um toque.** O controlo compacto (botão "i") no telemóvel é aceitável segundo as orientações de atribuição da OSMF para mapas interativos **(a verificar)**. Proposta: compacto em < 640 px e aberto no PC.
- **Conflito a resolver antes de lançar:** com o mapa público, a atribuição vai ter de mostrar as fontes de dados e, se o esquema o pedir, o projeto do esquema. Em dev (localhost) só o David a vê. A decisão do fornecedor tem de estar fechada antes do primeiro deploy público (#30).
- **Aviso para a #30 (a copiar para a issue):** a atribuição obrigatória (ODbL e as licenças do esquema e do terreno) **obriga a nomear as fontes e os fornecedores no mapa público**. Por isso, **antes do deploy público, o fornecedor dos tiles e do terreno tem de estar decidido e nomeado na atribuição**. O "não nomear" só vale enquanto o projeto é local.

### 2.6 Spike de verificação (primeiro passo do PR 3, antes do estilo)

O infra-ci confirma e anota no PR (não no repositório, se o fornecedor continuar por decidir):
1. Os metadados do extrato T1 (`pmtiles show`): camadas, zooms e **se a camada de edifícios tem `height` e `min_height`**. Abrir um tile de Braga a z15 e contar quantos edifícios têm altura.
2. O tamanho dos ficheiros para a bbox escolhida (P3), tanto do mapa base como do terreno.
3. **Medir a percentagem de edifícios com altura em Braga** (P10): sobre os edifícios de um tile de Braga a z15, quantos têm `height` (ou níveis) e quantos ficam com a altura por defeito. Anotar o número no PR.
4. **Decisão:** com a camada de alturas, segue o T1; sem ela, passa ao T2. Se a **percentagem for baixa** (o David aprovou alturas por defeito só com esta condição), o infra-ci **propõe trazer só a camada de edifícios do Overture antes do #6**, como issue própria, em vez de esperar pela importação de dados. O limiar de "baixa" decide-se com o David a ver o número e uma captura do mapa (a cidade "toda da mesma altura" é o sintoma).

### 2.7 Alturas dos edifícios (risco conhecido)

No OSM, muitos edifícios de Braga não têm `height` nem `building:levels`. Sem esses dados, a extrusão usa uma altura por defeito (por exemplo `coalesce(height, 3 * levels, 8)`) e a cidade fica "toda da mesma altura". **Melhora a sério com o Overture**, que junta alturas de várias fontes: depois do #6, um PMTiles só de edifícios a partir do Overture substitui a camada do mapa base (fonte própria no estilo). Isso fica no plano do #6, não aqui. **Condição (P10):** se o spike (2.6) mostrar uma percentagem baixa de edifícios com altura em Braga, propõe-se trazer só essa camada do Overture **antes** do #6.

### 2.8 Estilo: escrito por nós, escuro e 3D

- **Um ficheiro de estilo nosso** (`apps/web/app/map/style.json` ou `.ts`, à escolha do web-dev), escrito à mão com poucas camadas: `background`, água, usos do solo e parques, estradas (3 classes), `fill-extrusion` dos edifícios, rótulos de localidades e ruas principais, `hillshade`, `terrain`, `sky`, e a camada dos nossos sítios.
- **Porquê nosso e não um pacote de estilos de um fornecedor:** (1) não põe o nome do fornecedor no `package.json` (público); (2) o aspeto é nosso e não "o estilo escuro que toda a gente usa"; (3) menos camadas pesam menos no telemóvel; (4) o `produto.md` §9 pede que só o nosso conteúdo tenha cor.
- **Paleta (com base no §9):** fundo Carvão `#1A1817`; água e parques em tons escuros dessaturados (nada de azul vivo nem gradientes); edifícios em cinzentos quentes, com o topo mais claro do que as paredes (`fill-extrusion-vertical-gradient`), que dá o volume da imagem 1; estradas discretas; **só os nossos sítios em Âmbar `#F5A623` com contorno Carvão** (8,7 : 1). O web-dev usa a skill `frontend-design` com o §9 como restrição.
- **Câmara inicial:** centro na Sé de Braga (41.5503, -8.4270, um ponto público e não a casa de ninguém), zoom de cerca de 15, `pitch: 60`, `bearing` de cerca de -20. O `maxPitch` fica no default (60) ou sobe até 70, a afinar.
- **Rótulos:** glyphs PBF servidos por nós, **só nos intervalos latinos** (0-255, 256-511 e os de pontuação), de uma fonte OFL. Ficam em `apps/web/public/map/glyphs/`, com o ficheiro da licença e a origem no README do web. São poucos ficheiros e pequenos, por isso vão para o git (reprodutível e sem download no build). Rótulos noutras escritas não aparecem, o que se aceita para Portugal.
- **Sem sprites no #7:** os sítios são uma camada `circle` (Âmbar com contorno Carvão) mais um `symbol` só com texto. O pin com as riscas PR/GR chega com o design.
- **Contradição com o `produto.md`:** o §9 diz "Mapa: fundo dessaturado, cor de papel". O David pede agora escuro. **Pergunta P2.** Proposta: escuro passa a ser o mapa por defeito e o "papel" fica para um tema claro mais tarde. A sessão principal atualiza o §9 depois da resposta.
- **Horizonte:** a propriedade `sky` do estilo (MapLibre v5), com o céu e o nevoeiro em tons de Carvão, esconde o "fim do mundo" a 60° e dá profundidade.

---

## 3. Como o browser fala com a API e com os tiles (mesma origem, sem CORS)

```
browser ── http://127.0.0.1:3000 ──► Nuxt (dev server)
   │                                   ├── /            páginas e JS
   │                                   ├── /tiles/*     PMTiles (ficheiros estáticos, pedidos Range)
   │                                   └── /api/*  ──►  proxy ──► API Go (api:8080 ou 127.0.0.1:8080)
```

- **Decidido no plano 25 e mantido aqui:** o web fala com a API **pela mesma origem**, através de um proxy: o `devProxy` do Nitro em dev e o Caddy em produção. A API **continua sem CORS** e só escuta em `127.0.0.1` (compose: `127.0.0.1:8080`). O `OPTIONS` continua a dar 405 e qualquer site de outra origem continua bloqueado pelo browser (revisão `0025`).
- **Prefixo `/api`:** `POST /api/places/search` no browser passa a `POST /places/search` na API. **A verificar pelo web-dev:** se o `devProxy` tira o prefixo sozinho ou se é preciso reescrever o caminho. Em produção, o Caddy faz `handle_path /api/*` (#30), e o `/readyz` e o `/healthz` não passam pelo proxy público (nota para o #30).
- **Destino do proxy:** `API_ORIGIN`, com o default `http://127.0.0.1:8080` (Node no host) ou `http://api:8080` (Node em Docker na rede `outsy_default`). É configuração de dev e não um segredo.
- **Tiles em dev:** os ficheiros ficam em `data/tiles/` (na raiz e ignorado pelo git), montados só de leitura em `apps/web/public/tiles/` dentro do container do web. **A verificar pelo web-dev:** que o servidor de estáticos do dev server responde a `Range` com `206`; o PMTiles não funciona sem isso. Se não responder, monta-se um servidor estático mínimo no comando de dev e documenta-se.
- **Sem os ficheiros** (CI, clone novo): o mapa mostra o fundo Carvão e os sítios por cima (a fonte GeoJSON não precisa de tiles), mais uma linha discreta "Map data not installed" com o link para o README. A app não parte.

---

## 4. Privacidade: a localização no cliente

### 4.1 Decisão sobre arredondar (P1 do plano 25): **sim, 3 casas decimais, sempre**

**D4.** O web arredonda `lat` e `lon` a **3 casas decimais** (cerca de 111 m em latitude e 83 m em longitude, a 41° N) em **qualquer** ponto que envia à API. A regra está numa única função (`roundCoord`) usada por um único sítio (o cliente de `places/search`), com testes.

- **Porquê:** (1) **defesa em profundidade a custo quase zero**: se um dia um proxy, um APM ou um log de debug passar a guardar corpos, o ponto já chega com cerca de 100 m de incerteza e não com a precisão do GPS (5 m), que distingue a porta de casa; (2) é a mesma regra do `CLAUDE.md` para a "casa", aplicada à entrada e não só ao que se guarda; (3) com uma regra única para todos os pontos, ninguém tem de decidir caso a caso se um ponto "é sensível".
- **Custo:** um erro máximo de cerca de 70 m na distância (meia célula, na diagonal). Para pesquisas em km não se nota; dois sítios a menos de 70 m um do outro podem trocar de ordem, o que se aceita.
- **O servidor continua sem arredondar** (D11 do plano 25): o contrato aceita qualquer precisão, e o web é que decide ser mais conservador.
- **No #7 o ponto nem é do utilizador** (D5: é o centro do mapa). A regra fica já em vigor para a geolocalização, que vai usar o mesmo cliente.

### 4.2 Onde a localização **não** pode aparecer (regras para o web-dev, verificadas nos testes)

| Sítio | Regra |
|---|---|
| URL da página | **`hash: false` no MapLibre** (com `hash: true` a posição do mapa ia para o URL, `#15/41.55/-8.42`). Nada de `?lat=`, `?center=` nem coordenadas nas rotas |
| URL dos pedidos | Só `POST /api/places/search` com corpo JSON (ADR 0004) |
| `localStorage`, `sessionStorage`, cookies | Nada de posição do mapa nem pesquisas no #7 |
| `console.*` | Nunca coordenadas nem corpos de pedidos. O ESLint proíbe `console.log` fora dos testes (`no-console`) |
| Terceiros | Nenhum pedido do browser sai da nossa origem (ADR 0007, CSP `connect-src 'self'`): sem fontes externas, sem CDN, sem analytics e sem serviço de erros |
| Telemetria das ferramentas | `telemetry: false` no `nuxt.config` e o devtools desligado no CI. Não usar `@nuxt/fonts` (vai buscar fontes a um serviço externo) nem `@nuxt/image` |
| Referer | `Referrer-Policy: no-referrer` no web, como na API |
| Permissões | `Permissions-Policy: geolocation=(), camera=(), microphone=()` no #7. A geolocalização abre-se (`geolocation=(self)`) na issue que a trouxer |

### 4.3 Nomes dos sítios (achado N3 da revisão `0025`)

`Place.name` vai vir do OSM/Overture e não é de confiança. **Mostrar sempre como texto:** interpolação do Vue (`{{ }}`), **nunca `v-html`**; nos popups do MapLibre, `setText` ou um nó DOM com `textContent`, **nunca `setHTML`**. A regra do ESLint `vue/no-v-html` fica como erro.

---

## 5. Estrutura do projeto Nuxt (`apps/web/`)

Indicativa: o web-dev usa a estrutura da versão estável do Nuxt no dia (hoje a pasta `app/`) e não inventa camadas.

```
apps/web/
├── nuxt.config.ts          ssr ligado para a "casca"; devProxy /api; headers e CSP; i18n; telemetry: false
├── package.json            versões EXATAS; engines.node fixo; scripts: dev, build, preview, lint, typecheck, test, test:e2e, gen:api, ci
├── package-lock.json       vai para o git
├── .npmrc                  save-exact=true, engine-strict=true, ignore-scripts=true
├── app/
│   ├── app.vue
│   ├── pages/index.vue     o primeiro ecrã
│   ├── components/
│   │   ├── PlacesList.vue
│   │   └── MapView.client.vue   carregado com import dinâmico (lazy), só no browser
│   ├── composables/usePlacesSearch.ts   chama o cliente gerado, arredonda (roundCoord) e traduz os erros pelo code
│   ├── api/schema.d.ts     GERADO do api/openapi.yaml (vai para o git, nunca se edita à mão, como o sqlc)
│   ├── map/style.(json|ts) o nosso estilo
│   └── assets/css/main.css Tailwind v4 (@import "tailwindcss"; @theme com a paleta do §9)
├── i18n/locales/en.json, pt-PT.json
├── public/map/glyphs/…     glyphs latinos (OFL) + LICENSE
├── public/tiles/           VAZIA no git (só um .gitkeep e um README); em dev monta-se aqui o data/tiles
├── scripts/check-bundle.mjs  orçamento de JS inicial (secção 8)
├── tests/unit/…            Vitest
├── tests/e2e/…             Playwright
└── README.md               comandos (EN), de onde vêm os glyphs, como pôr os tiles
```

### 5.1 Decisões de stack dentro do web

| Tema | Decisão | Porquê |
|---|---|---|
| Renderização | **SSR para a casca** (título, painel, texto) e **o mapa só no cliente, com carregamento lazy** | O LCP é um elemento de texto (o canvas não conta para o LCP), por isso o texto tem de vir no HTML; o MapLibre (cerca de 220 KB comprimido, **a medir**) fica num chunk à parte |
| Alvo de produção | Para já o preset Node do Nitro (o e2e corre contra o build real com os headers). Servidor estático vs Node decide-se na issue do Compose/Caddy | Os headers e a CSP testam-se já; a escolha de produção não bloqueia o #7 |
| i18n | `@nuxtjs/i18n`, `en` + `pt-PT`, estratégia **`prefix`** (`/en` e `/pt`), **sem cookie**; `/` redireciona pelo `Accept-Language` (`pt-*` para `/pt`, o resto para `/en`) | Uma linha agora, e URLs prontos para as páginas públicas com SEO (`produto.md` §14). **Mudou em 12 dez 2026 (revisão do PR 1):** com `prefix_except_default` o link EN ia para `/` e era reenviado para `/pt`, o que obrigava a uma cookie de língua gravada a todos na primeira visita (armazenamento novo no cliente, contra o espírito do D6). Sem cookie, o link EN fica em `/en` |
| Erros da API | Traduzidos pelo `code` (ADR 0005): `errors.invalid_body`, …, `errors.internal`, mais um genérico para códigos desconhecidos e para a rede em baixo | O `message` da API é para depurar e nunca se mostra |
| Cliente da API | `openapi-typescript` (gera os tipos; dev dependency) + `openapi-fetch` (runtime pequeno, **tamanho a medir**) | Cumpre "o cliente é gerado do contrato". O TypeScript falha a compilar se o contrato mudar |
| CSS | Tailwind v4 com o plugin do Vite; no PR 1 só tokens neutros em `@theme`, a paleta do §9 entra no PR 4 (P7) | Stack fixa |
| Fontes da UI | **PR 1: neutro** (fontes do sistema, sem paleta nem fontes do §9; P7). **PR 4:** woff2 servidos por nós (pacotes OFL instalados com npm), subset latino, `font-display: swap`, só Atkinson Hyperlegible (texto) e Newsreader (título) | Sem pedidos externos; poucas fontes para o LCP. A Plex Mono entra quando houver horas e km a alinhar |
| MapLibre | **Build CSP** do MapLibre (worker como ficheiro nosso, com `setWorkerUrl`) | Com isto o worker é um ficheiro nosso; o `blob:` fica na CSP (`worker-src 'self' blob:`) como rede de segurança, a pedido do David. **A verificar:** se, com o build CSP, o `blob:` deixa de ser preciso e pode sair |
| PMTiles no browser | Biblioteca `pmtiles` (protocolo `pmtiles://`) | É o formato (já público no README), não o fornecedor |
| Gestor de pacotes | **npm** (vem com o Node) | Sem ferramentas a mais. pnpm nas alternativas |

### 5.2 Layout do primeiro ecrã (telemóvel primeiro)

- **Telemóvel (390 px):** o mapa ocupa o ecrã; por baixo, uma folha com o título, a contagem ("12 places within 5 km") e a lista dos sítios, que se pode deslizar. O seletor de língua EN/PT fica no topo.
- **PC (1440 px):** um painel à esquerda com a lista (cerca de 360 px) e o mapa à direita.
- **Proibido (§9):** cartões com sombra em tudo, gradientes, glassmorphism, emojis a fazer de ícones e Inter. A lista é uma lista tipográfica (nome, e a distância em mono quando entrar a Plex Mono), não cartões.
- **Estado vazio** com o tom do §9: "Nothing here yet. Either it's quiet, or we haven't reached this area." / "Ainda nada por aqui. Ou é sossego, ou ainda não chegámos a esta zona."
- **Pesquisa (P5):** uma pesquisa **no arranque**, ao centro do mapa, com raio fixo de 5 km e `limit: 50`. Quando o utilizador mexe no mapa **não se pesquisa sozinho**: aparece um botão **"Search this area"** (em português, "Pesquisar esta zona") que repete a pesquisa ao novo centro, também com 5 km, e desaparece enquanto corre. Evita pedidos a cada `moveend` (e centros com a localização a cada gesto). Ao tocar num item da lista, o mapa centra-se nesse sítio (com `jumpTo` em vez de `flyTo` se houver `prefers-reduced-motion`).

---

## 6. Contrato `api/openapi.yaml`

**Sem mudanças.** O `POST /places/search` chega. O `servers` continua `http://127.0.0.1:8080` (é o da API); o web usa o `baseUrl` `/api` no código. O **backend-dev não entra nesta issue.**

Uma verificação nova no web: um teste unitário lê o `api/openapi.yaml` e confirma que **cada valor do `enum` do `Error.code` tem tradução em `en` e em `pt-PT`**. Se o backend acrescentar um código, o CI do web falha até haver tradução.

---

## 7. Segurança

### 7.1 CSP e headers (no build de produção; e2e verifica)

Proposta, a afinar pelo web-dev sem alargar:

```
Content-Security-Policy:
  default-src 'none';
  script-src 'self' <hashes ou nonce dos scripts inline do Nuxt>;
  style-src 'self';
  img-src 'self' data: blob:;
  font-src 'self';
  connect-src 'self';
  worker-src 'self' blob:;
  manifest-src 'self';
  base-uri 'none';
  form-action 'self';
  frame-ancestors 'none';
  object-src 'none'
X-Content-Type-Options: nosniff
Referrer-Policy: no-referrer
Permissions-Policy: geolocation=(), camera=(), microphone=()
Cross-Origin-Opener-Policy: same-origin
```

- **Scripts inline do Nuxt:** o Nuxt põe um `<script>` inline com a config de runtime. Precisa de hash ou de nonce. **Recomendação:** o módulo `nuxt-security` **só com os headers e a CSP ligados** (rate limiter, validador de XSS e o resto desligados), porque calcula os nonces e hashes sozinho e não estraga a CSP quando o Nuxt muda. **A verificar:** compatibilidade com a versão do Nuxt escolhida. Alternativa: hashes calculados no build por um script nosso (mais frágil).
- **`style-src 'self'` sem `'unsafe-inline'`:** desligar o CSS inline do SSR (`features.inlineStyles: false`). Perde-se um pouco de LCP, que se mede. O MapLibre e o Vue mudam estilos pelo CSSOM (`element.style`), que a CSP não bloqueia.
- **Em dev a CSP fica desligada ou em `Report-Only`:** o HMR do Vite precisa de scripts inline e de `ws:`. **A CSP que conta é a do build**, e o e2e corre contra o build (secção 10).
- **HSTS:** só com HTTPS, no Caddy (#30).

### 7.2 Segredos e chaves

Nenhum. Não há chave de mapa (T1/E1), nem tokens, nem `.env` com segredos no web. As variáveis `NUXT_PUBLIC_*` são públicas por definição, e o README do web avisa: "never put a secret in `NUXT_PUBLIC_*`".

### 7.3 Dependências (supply chain)

- **Versões exatas** no `package.json` (`save-exact=true`) e `package-lock.json` no git. **`npm ci`** no CI e nos comandos.
- **`ignore-scripts=true`** no `.npmrc`: os scripts de `postinstall` são o vetor dos worms de npm. O `nuxt prepare` corre explicitamente. Se alguma dependência precisar mesmo de um script de install, a exceção documenta-se no README.
- **`engines.node` fixo** + `engine-strict=true`: o `npm ci` falha se a versão do Node não bater (como o check do Go no CI).
- **Dependabot** para `npm` em `/apps/web`, semanal, com `cooldown` de 7 dias (como o gomod) e grupos.
- **No CI:** `npm audit --audit-level=high` e `npm audit signatures`. O `osv-scanner` fica para quando houver um job de scanners comum.
- **Poucas dependências de runtime:** nuxt, vue, @nuxtjs/i18n, tailwind (build), maplibre-gl, pmtiles, openapi-fetch, nuxt-security e as fontes. Cada dependência nova de runtime fora desta lista justifica-se no PR.

### 7.4 STRIDE rápido

| Ameaça | Cenário | Mitigação |
|---|---|---|
| **S**poofing | Uma página de outra origem chama a API como se fosse o web | A API não tem CORS e exige `application/json` (o preflight falha). Sem sessões ainda |
| **T**ampering | Pacote npm comprometido; ficheiro de tiles adulterado | Lockfile, versões exatas, `ignore-scripts`, cooldown, `npm audit signatures`; o sha256 dos ficheiros de tiles fica anotado na extração (PR 3) |
| **R**epudiation | — | Não se aplica: sem contas nem ações |
| **I**nformation disclosure | A localização vai para um terceiro (tiles, fontes, telemetria) ou para o URL ou os logs | ADR 0007 + CSP `connect-src 'self'`; `hash: false`; `roundCoord`; `no-console`; telemetria desligada; teste "o estilo não tem URLs externos"; o e2e confirma que nenhum pedido sai da origem |
| **D**enial of service | 3D pesado num telemóvel fraco (o próprio browser); um ciclo de pesquisas | `pixelRatio` limitado a 2, sem `antialias`, debounce de 500 ms, medir antes de otimizar; o rate limit da API é do #30 |
| **E**levation of privilege | XSS através do nome de um sítio (texto do OSM) | Sem `v-html` nem `setHTML` (regra do ESLint), CSP sem `unsafe-inline` nos scripts |
| *Dev server exposto* | Falhas conhecidas do dev server do Vite (leitura de ficheiros) | Publicado só em `127.0.0.1:3000` e o Vite sempre atualizado pelo Dependabot |

---

## 8. Desempenho e acessibilidade

### 8.1 Orçamentos do `CLAUDE.md`

| Métrica | Orçamento | Como se garante |
|---|---|---|
| JS inicial **sem o mapa** | < 150 KB comprimido | `scripts/check-bundle.mjs` (cerca de 30 linhas, sem dependências): lê o HTML gerado, soma o gzip dos `<script>` e dos `modulepreload` iniciais e falha acima de 150 KB. Corre no `npm run ci`. Tem um teste mínimo (um HTML de exemplo) |
| LCP no telemóvel | < 2,5 s | O texto vem no SSR, o mapa é lazy e as fontes são poucas e servidas por nós. **Medido à mão** com o Lighthouse em modo telemóvel (passo do PR 4). O Lighthouse no CI fica para depois (é mais uma ferramenta) |
| Mapa | Só carrega quando é preciso | Import dinâmico depois da hidratação; o PMTiles só pede os bocados da vista; os edifícios só a partir de z14; o terreno com `maxzoom` baixo (cerca de 12) |

- **Medir no telemóvel do David** (FPS a 60° com terreno e edifícios) antes de otimizar. Se ficar lento: primeiro tirar o `hillshade` ou baixar a `exaggeration`, depois o terreno em ecrãs pequenos. Nada disto se faz por antecipação.

### 8.2 Acessibilidade (WCAG 2.2 AA)

- **A lista é a alternativa em texto do mapa** (1.1.1): os mesmos sítios, por ordem de distância, com o nome e a distância.
- **Mapa:** região com `aria-label` ("Map of places near Braga" / "Mapa de sítios perto de Braga"); teclado do MapLibre ativo (setas, `+`/`-`, Shift+setas para rodar e inclinar) quando o canvas tem foco; os textos dos controlos do MapLibre traduzidos com a opção `locale`.
- **Foco sempre visível** (contorno Carvão sobre claro, Neve sobre escuro); seleção nunca só pela cor (§9).
- **Alvos de toque ≥ 44 px** (o §11 pede 44, mais do que os 24 do 2.5.8).
- **`<html lang>`** muda com a língua (`en` / `pt-PT`).
- **`prefers-reduced-motion`:** sem animações de câmara.
- **Contraste:** o Âmbar só como pin com contorno Carvão ou com texto Carvão por cima; a atribuição legível sobre o fundo escuro.
- **Sem WebGL:** mensagem em texto e a lista continua a funcionar.
- **axe** no e2e (secção 10): zero violações `serious` ou `critical`.

---

## 9. Docker, Compose e Node no PC do David

- **Smart App Control (SAC):** no Go, o SAC bloqueia os `.exe` sem assinatura. No Node, o `node.exe` é assinado, mas várias ferramentas do build trazem binários nativos sem assinatura (o `esbuild.exe`, por exemplo) **(a verificar se o SAC os bloqueia)**. **Primeiro passo do PR 1 (P8):** o web-dev corre `node -v` no host e depois `npm ci` + `npm run dev`. **Se correr, usa-se o host.** Se o SAC bloquear, **o Node corre em Docker**, como o Go:
  - Imagem `node:<LTS>-<debian-slim>@sha256:…` (LTS atual, **a verificar se é a 24 ou a 26**), a mesma no CI.
  - `node_modules` num volume com nome (`outsy-web-node-modules`), com os binários Linux e sem passar pelo NTFS.
  - `apps/web` em bind mount; `api/` só de leitura em `/api` (assim o `../../api/openapi.yaml` resolve dentro do container); `data/tiles` só de leitura em `/src/public/tiles`.
  - Porta `127.0.0.1:3000:3000`; dev server com `--host 0.0.0.0` dentro do container; rede `outsy_default`; `API_ORIGIN=http://api:8080`.
  - **Recarregamento automático:** as mudanças de ficheiros no Windows não chegam ao container por eventos, por isso é preciso *polling* no watcher do Vite (`server.watch.usePolling`, só quando corre em Docker).
  - **Custo para o David:** o VS Code no host não vê o `node_modules` (o autocomplete de tipos fica pior). Mitigação possível: um Dev Container. Fica como pergunta (P8), não se faz já.
- **O web entra no Compose? Não no #7.** Um dev server não cumpre as regras dos containers do projeto (sistema de ficheiros só de leitura, imagem mínima). O certo é uma **imagem de produção** do web + **Caddy** como origem única (`/` → web, `/api/*` → API, `/tiles/*` → ficheiros com `Range`), que é exatamente a arquitetura de produção e fecha o critério da Fase 0 ("`docker compose up` levanta tudo"). **Proposta: issue nova, a seguir ao #7** ("web e Caddy no Compose, uma só origem").
- **Tiles:** `data/tiles/basemap.pmtiles` e `data/tiles/terrain.pmtiles`, gerados por um comando documentado em `infra/tiles/README.md` (PR 3). Os nomes dos ficheiros são neutros. **O URL de origem dos dados** (que nomeia o fornecedor) vem de uma variável no `infra/.env` (`TILES_SOURCE_URL`, `TERRAIN_SOURCE_URL`), com placeholders no `.env.example`, até o David decidir. Depois passa a estar escrito no README.

---

## 10. Testes

### 10.1 Unitários (Vitest, sem browser)

| Alvo | Casos |
|---|---|
| `roundCoord` | Table test: `41.55034 → 41.55`, `-8.42749 → -8.427`, `-8.4275 →` o valor certo (documentar o arredondamento de .5 em negativos), `0`, limites `±90`/`±180`; `NaN`/`Infinity` dão erro e não chegam a ser enviados |
| `usePlacesSearch` (com `fetch` falso) | Faz `POST` para `/api/places/search`; **o URL não tem `lat`, `lon` nem números**; o corpo leva as coordenadas arredondadas, `radius_m: 5000` (inteiro, em metros) e `limit: 50`; 200 → lista; `[]` → estado vazio; 422/400/500 → a chave de tradução do `code`; `code` desconhecido ou falha de rede → mensagem genérica |
| Traduções | `en` e `pt-PT` com **as mesmas chaves**; **cada `Error.code` do `api/openapi.yaml` tem chave** nas duas |
| Estilo do mapa | Válido pela especificação de estilos do MapLibre (função de validação da biblioteca da especificação, dev dependency); **nenhum URL `http(s)://` externo** (só `pmtiles:///tiles/…` e caminhos `/map/…`); `fill-extrusion` presente; `terrain` e `sky` definidos |
| `check-bundle.mjs` | Um HTML de exemplo acima e abaixo do limite |
| Tipos gerados | O `npm run ci` volta a gerar o `schema.d.ts` e falha se mudar (como o `sqlc diff`) |

### 10.2 E2E (Playwright, contra o build de produção)

- **Projetos:** Chromium em **1440×900** e em **390×844** (telemóvel). O WebKit fica para depois (o WebGL em CI é lento; reavaliar com o modo "no bolso").
- **API simulada** com `page.route('**/api/places/search')`, que devolve 3 sítios fixos. **Não se sobe a API no CI do web:** o contrato fica garantido pelos tipos gerados e pelo teste de integração do backend.
- **Sem tiles no CI:** o teste confirma o fundo, os sítios e a mensagem "Map data not installed".

| Caso | Esperado |
|---|---|
| Abrir `/` | Título visível; `<html lang="en">`; a lista mostra os 3 sítios por ordem; o contentor do mapa existe |
| Pedido de pesquisa | Foi um `POST`; o URL não contém coordenadas; o corpo tem no máximo 3 casas decimais |
| Nenhum pedido sai da origem | Todos os pedidos da página vão para o `baseURL` (um listener de `request` falha em qualquer outro host) |
| CSP | O header existe com `default-src 'none'`; **zero eventos `securitypolicyviolation`** e zero erros de CSP na consola |
| Língua | Mudar para PT → `/pt`, `<html lang="pt-PT">`, textos traduzidos |
| Erro da API | O mock devolve 500 `{"code":"internal",…}` → a mensagem traduzida aparece; nunca aparece o texto do `message` |
| Acessibilidade | `@axe-core/playwright` sem violações `serious`/`critical` nos dois tamanhos |
| Teclado | Tab chega ao seletor de língua, à lista e ao mapa, com o foco visível |
| URL depois de mexer no mapa | Continua sem `#`, nem `?`, nem coordenadas |

---

## 11. CI (infra-ci)

**Princípio:** o workflow chama **um único script do web** (`npm run ci`), definido pelo web-dev no `package.json` (lint, typecheck, unitários, geração dos tipos com diff, build e orçamento). Assim, os PRs seguintes mudam o que se verifica sem voltar a mexer no `.github/` e sem dois donos.

| Job novo | Container | Passos |
|---|---|---|
| `web` | `node:<LTS>-<slim>@sha256:…` (o mesmo digest dos comandos locais) | `actions/checkout` (o SHA que já está fixado, `persist-credentials: false`); `npm ci`; `npx nuxt prepare`; `npm run ci`; `npm audit --audit-level=high`; `npm audit signatures` |
| `web-e2e` | Imagem oficial do Playwright `…:v<igual ao @playwright/test>-<distro>@sha256:…` | checkout; um passo que **confirma que a versão da imagem é igual à do `@playwright/test` no lockfile** (como o check do Go); `npm ci`; `npx nuxt prepare`; `npm run build`; `npm run test:e2e` |

- **Sem Actions novas.** Sem `setup-node` e sem cache (`npm ci` demora menos de um minuto). Sem upload dos traces do Playwright por agora: entraria o `upload-artifact`, fixado por SHA, se for preciso para depurar.
- `defaults.run.working-directory: apps/web`, `timeout-minutes: 10`, `permissions` herdadas (`contents: read`).
- **Sem filtros `paths:`**, como os jobs que já existem (o comentário no topo do `ci.yml` explica porquê). Custa 2 a 3 minutos nos PRs só de backend.
- **Passo manual do David:** acrescentar `web` e `web-e2e` aos checks obrigatórios do ruleset da `main`, depois do primeiro PR verde.
- **Dependabot:** entrada `npm` para `/apps/web` (semanal, `cooldown` 7, grupos, `allow: all`). As imagens Node e Playwright no CI atualizam-se à mão, como a do Go (comentário no workflow).

---

## 12. Ficheiros, donos e PRs (ordem sugerida)

Nenhum ficheiro tem dois donos. O web-dev é dono de todo o `apps/web/`; o infra-ci de `.github/` e `infra/`; a sessão principal do `CLAUDE.md`, do `README.md` da raiz e do `docs/produto.md`; o architect deste plano e do ADR. **O backend-dev e o ai-dev não entram.**

### PR 1: esqueleto do web, headers e CI (`chore/7-web-skeleton`)

| Ficheiro | Dono | Mudança |
|---|---|---|
| `apps/web/**` (Nuxt, Tailwind, i18n, ESLint, Vitest, Playwright, `.npmrc`, `nuxt.config.ts` com headers, CSP, `telemetry: false` e devProxy, a casca do primeiro ecrã **sem mapa e sem API**, `scripts/check-bundle.mjs`, `README.md`) | web-dev | Secções 5, 7.1, 7.3, 8, 10 (só os casos que não precisam da API nem do mapa) |
| `.github/workflows/ci.yml` (jobs `web` e `web-e2e`), `.github/dependabot.yml` (npm) | infra-ci | Secção 11 |
| `CLAUDE.md` ("Comandos": dev, ci e e2e do web, em Docker) | sessão principal | Os comandos que o web-dev validar |

**Primeiro passo:** o teste do SAC (secção 9). **Revisões:** code-reviewer e security-reviewer (CSP, supply chain, CI).

### PR 2: lista de sítios a partir da API (`feat/7-places-list`)

| Ficheiro | Dono | Mudança |
|---|---|---|
| `apps/web/**` (`app/api/schema.d.ts` gerado, script `gen:api`, `usePlacesSearch`, `roundCoord`, `PlacesList.vue`, traduções dos erros, testes da secção 10.1 e os e2e da pesquisa) | web-dev | Secções 3, 4, 6 |

**Revisões:** code-reviewer e security-reviewer (localização no cliente).

### PR 3: dados do mapa, ferramenta de extração (`chore/7-map-data`)

| Ficheiro | Dono | Mudança |
|---|---|---|
| `infra/tiles/README.md` (novo): comandos `docker run` com a ferramenta de extração fixada por digest, bbox (P3), saída em `data/tiles/`, sha256, tamanhos esperados, atualização | infra-ci | Secções 2.3, 2.4, 2.6, 9 |
| `infra/.env.example` | infra-ci | `TILES_SOURCE_URL` e `TERRAIN_SOURCE_URL` com placeholders (sem nome de fornecedor) |

**Primeiro passo:** o spike da secção 2.6, com o resultado no texto do PR. **Revisões:** só o security-reviewer (downloads de terceiros, integridade). Pode correr **em paralelo com o PR 2** (donos diferentes).

### PR 4: mapa 3D (`feat/7-map-3d`)

| Ficheiro | Dono | Mudança |
|---|---|---|
| `apps/web/**` (`MapView.client.vue` lazy, o build CSP do MapLibre, protocolo `pmtiles`, `app/map/style.*`, `public/map/glyphs/`, camada dos sítios ligada à lista, fallback sem WebGL e sem tiles, atribuição com os créditos das fontes de terreno (e2e que falha se faltar algum, ver 2.5), `locale`, movimento reduzido, `pixelRatio`, testes do estilo e e2e do mapa) | web-dev | Secções 2.8, 3, 4.2, 4.3, 8 |
| `docs/adr/0007-…` | architect | Passa a "Aceite" no merge deste PR |
| `docs/produto.md` (§9 mapa escuro, §12 fontes, §18 perguntas) e `README.md` (estado e screenshot, **sem nomear o fornecedor**) | sessão principal | Depois das respostas às perguntas P2 e P4 |

**Revisões:** code-reviewer e security-reviewer.

**Ordem:** PR 1 → (PR 2 ∥ PR 3) → PR 4. O PR 4 precisa do 2 (dados) e do 3 (tiles para testar à mão).

**Issues:** a regra é "uma issue, um PR" (P6). Proposta: o #7 fica como issue-mãe e abrem-se 4 sub-issues, uma por PR, como se fez com a #33 no plano 25.

**Fluxo de cada PR:** web-dev e/ou infra-ci → code-reviewer → security-reviewer → a sessão principal resume e explica → o David faz push e abre o PR.

---

## 13. Como testar à mão (PowerShell, na raiz)

O web-dev fixa a imagem e o digest e escreve os comandos finais no `apps/web/README.md`; a sessão principal copia-os para o `CLAUDE.md`. A forma é esta:

```powershell
$NODE = "node:<LTS>-<slim>@sha256:<digest>"
$W = @("-v", "${PWD}\apps\web:/src", "-v", "outsy-web-node-modules:/src/node_modules",
       "-v", "${PWD}\api:/api:ro", "-w", "/src")

# PR 1: instalar, verificar tudo, dev server
docker run --rm @W $NODE sh -c "npm ci && npx nuxt prepare"
docker run --rm @W $NODE npm run ci
docker run --rm -it --init @W -p 127.0.0.1:3000:3000 $NODE npm run dev -- --host 0.0.0.0
#   abrir http://127.0.0.1:3000 e http://127.0.0.1:3000/pt; DevTools em 390 px e em 1440 px
#   headers do build:  (noutro terminal, com o "npm run preview" a correr na 3000)
curl.exe -sI http://127.0.0.1:3000/   # Content-Security-Policy com default-src 'none', Permissions-Policy, nosniff

# PR 2: com a stack, as migrações e o seed (comandos do CLAUDE.md)
docker compose -f infra/docker-compose.yml up -d --build --wait
docker run --rm -it --init @W --network outsy_default -e API_ORIGIN=http://api:8080 -p 127.0.0.1:3000:3000 $NODE npm run dev -- --host 0.0.0.0
#   a lista mostra "[dev] Braga 1 km N" primeiro; DevTools > Network: POST /api/places/search,
#   corpo com 3 casas decimais e URL sem coordenadas
docker compose -f infra/docker-compose.yml logs api 2>&1 | Select-String -SimpleMatch "41.55", "-8.42"   # NADA

# PR 3: extração (comandos exatos no infra/tiles/README.md), depois
Get-ChildItem data\tiles   # basemap.pmtiles e terrain.pmtiles, com os tamanhos anotados

# PR 4: o mapa
docker run --rm -it --init @W -v "${PWD}\data\tiles:/src/public/tiles:ro" --network outsy_default -e API_ORIGIN=http://api:8080 -p 127.0.0.1:3000:3000 $NODE npm run dev -- --host 0.0.0.0
#   mapa escuro, 60°, edifícios 3D e relevo em Braga; DevTools > Network: só pedidos para 127.0.0.1:3000,
#   os .pmtiles com status 206; DevTools > Rendering > prefers-reduced-motion; navegação só com teclado;
#   Lighthouse (modo telemóvel) sobre o "npm run preview": LCP < 2,5 s
```

---

## 14. Riscos

| Risco | Efeito | Mitigação |
|---|---|---|
| O esquema do T1 não traz alturas | Edifícios "planos" | Spike 2.6 → T2; depois o Overture (#6) |
| Alturas em falta no OSM em Braga | Cidade toda da mesma altura | Altura por defeito com `coalesce`; o Overture depois do #6 |
| O 3D com terreno é lento no telemóvel | Mau uso no telemóvel | Medir primeiro; degradar por ordem (secção 8.1) |
| O SAC bloqueia as ferramentas do Node | Não dá para correr no host | Node em Docker (secção 9) |
| Polling em Docker no Windows | Recarregamento lento e CPU alta | Intervalo de polling razoável; Dev Container (P8) |
| A CSP parte com uma atualização do Nuxt | Página em branco em produção | O e2e corre contra o build e falha com qualquer `securitypolicyviolation` |
| O dev server não responde a `Range` | O PMTiles não carrega em dev | Verificação na secção 3; servidor estático mínimo como plano B |
| O fornecedor ainda não está decidido | Nomes a vazar em commits ou pacotes | Estilo nosso, URLs de origem no `.env`, nomes neutros nos ficheiros, mapa rótulo-nome fora do repo |
| A atribuição obrigatória choca com "não nomear" | Incumprimento da ODbL num deploy público | Decidir o fornecedor antes do #30; em localhost não há publicação |
| Ficheiros de tiles grandes | Disco; um clone novo sem mapa | Bbox do Norte (P3); fallback sem tiles |
| Supply chain npm | Código malicioso no build ou no CI | Secção 7.3 |
| CI mais lento em todos os PRs | Cerca de 3 minutos a mais | Aceite (os checks obrigatórios não podem ter `paths:`) |
| Os 4 PRs abrem e o #7 arrasta-se | Scope creep | Fora de scope explícito; o PWA, o Compose e o Overture são issues próprias |

---

## 15. Alternativas descartadas

| Alternativa | Porque não |
|---|---|
| **Pasta `web/`** | Seis ficheiros a mudar (incluindo o `scopes.json`) para ganhar nada (secção 1) |
| **Tiles de um servidor público grátis (T3, T4)** | O terceiro vê o IP e a zona do utilizador; sem SLA; a CSP abre a outro domínio |
| **Serviços com chave (T5, T6, E4)** | Chave no cliente, uso só não comercial e o terceiro vê a localização |
| **3D fotorrealista (imagem 2)** | Pago, com chave, termos sem cache nem offline e um motor 3D extra pesado. Não cabe no orçamento de JS nem no "grátis" |
| **Tiles raster (PNG)** | Sem 3D nem estilo nosso, e é o aspeto da imagem 3 |
| **Leaflet** | Não faz 3D. A stack fixa é o MapLibre |
| **deck.gl ou um motor 3D por cima** | Peso a mais para um mapa que o MapLibre já faz |
| **Pacote de estilos de um fornecedor** | Põe o nome no `package.json` público e dá o aspeto genérico |
| **CORS na API** | Abre a API a outras origens; o proxy da mesma origem resolve (plano 25) |
| **Arredondar só quando o ponto vem do GPS** | Duas regras e alguém tem de decidir caso a caso; uma regra para tudo custa o mesmo |
| **Não arredondar** | Sem defesa se um dia um proxy ou log guardar corpos; o custo de arredondar é quase nenhum |
| **Pedir a geolocalização no #7** | Um pedido de permissão ao abrir é má prática, e fica para a issue da partida e alcance |
| **`hash: true` no MapLibre** | Põe a posição no URL (ADR 0004) |
| **SPA pura (`ssr: false`)** | O texto só aparecia depois do JS e o LCP piorava |
| **Fontes de um serviço externo (`@nuxt/fonts`)** | Pedidos a terceiros e uma CSP mais aberta |
| **Cliente da API escrito à mão** | Proibido pelo agente web-dev; deriva do contrato |
| **npm workspaces, turborepo** | Um só pacote JS |
| **pnpm** | Tem defaults de segurança melhores (scripts bloqueados, idade mínima das versões), mas é mais uma ferramenta. O npm com `ignore-scripts`, versões exatas e o cooldown do Dependabot chega por agora |
| **Web no Compose já (dev server)** | Um dev server não cumpre as regras dos containers; o certo é uma imagem de produção + Caddy (issue própria) |
| **Lighthouse CI já** | Mais uma ferramenta; o orçamento de JS no CI e uma medição à mão chegam para a primeira versão |
| **E2E contra a API real no CI** | Precisava da stack inteira no job do web; o contrato já é garantido pelos tipos e pelos testes do backend |
| **Sprites no #7** | Os pins com círculos chegam até haver design |

---

## Decisões para o David aprovar

1. **D1.** A pasta continua a ser `apps/web/` (não `web/`), sem workspaces.
2. **D2.** O mapa base e o terreno são **extratos em PMTiles servidos pela nossa origem** (T1 + E1, com o T2 como plano B), com um **estilo escuro escrito por nós**. Nenhum pedido do browser vai a terceiros (**ADR 0007**).
3. **D3.** O browser fala com a API pela mesma origem (`/api`, com o `devProxy` em dev e o Caddy em produção). A API continua sem CORS e sem mudanças.
4. **D4.** O web **arredonda a 3 casas decimais** qualquer ponto que envia à API (responde à P1 do plano 25).
5. **D5.** **Sem geolocalização no #7**: o mapa abre na Sé de Braga e pesquisa ao centro do mapa. Fica `Permissions-Policy: geolocation=()` até à issue que a trouxer.
6. **D6.** A localização nunca vai para o URL (`hash: false`), para o storage, para a consola nem para terceiros (tabela 4.2).
7. **D7.** i18n com `@nuxtjs/i18n`: `en` + `pt-PT`, estratégia `prefix` (`/en` e `/pt`, sem cookie, ver 5.1) e erros traduzidos pelo `code`, com um teste de paridade contra o contrato.
8. **D8.** Cliente gerado do contrato (`openapi-typescript` + `openapi-fetch`), com os tipos no git e um teste de diff.
9. **D9.** CSP restrita no build (com o `nuxt-security`, só os headers e a CSP), o build CSP do MapLibre e o e2e a falhar com qualquer violação.
10. **D10.** Dependências: versões exatas, lockfile, `npm ci`, `ignore-scripts`, `engine-strict`, Dependabot npm com cooldown e `npm audit` no CI. Sem Actions novas e containers fixados por digest.
11. **D11.** Node em Docker por omissão (depende do teste do SAC). O web **não** entra no Compose no #7; abre-se uma issue nova para web + Caddy no Compose.
12. **D12.** CI: jobs `web` e `web-e2e`, os dois a chamar scripts do `package.json`. O David acrescenta-os aos checks obrigatórios.
13. **D13.** SSR para a casca e o mapa lazy só no cliente; o alvo de produção decide-se na issue do Compose.
14. **D14.** Quatro PRs (secção 12), com sub-issues (P6).

## Respostas do David (P1 a P10, aprovadas em 12 dez 2026)

| # | Resposta | Onde está refletida |
|---|---|---|
| P1 | Só o fornecedor dos tiles e do terreno fica por nomear; o `produto.md` §10/§12 deixa de o nomear (feito) | Aviso do topo, 2.5 |
| P2 | Escuro por defeito; o "papel" fica para um tema claro mais tarde | 2.8 |
| P3 | Só o Norte (lon -8.95 a -6.15, lat 40.80 a 42.20) | 2.6, 9 |
| P4 | Inglês por defeito; português automático para browsers `pt-*` | 5.1 |
| P5 | Pesquisa inicial de 5 km **mais** um botão "Search this area" (sem pesquisa a cada movimento do mapa) | 5.2, 10 |
| P6 | Quatro sub-issues, uma por PR, com o #7 como mãe | 12 |
| P7 | Neutro no PR 1 (sem paleta nem fontes do §9); paleta e fontes do §9 no PR 4 | 5.1, 12 |
| P8 | Testar `node -v` no host: se correr, usa-se o host; senão Docker | 9 |
| P9 | A imagem 1 é o alvo; sem fotorrealismo | 2.1 |
| P10 | Alturas "por defeito" aceites, **com a condição** de o spike do PR 3 medir a % de edifícios com altura em Braga; se for baixa, propor trazer só a camada de edifícios do Overture **antes** do #6 | 2.6, 2.7 |
