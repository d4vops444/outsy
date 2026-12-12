# 0007. O browser só fala com a nossa origem

- Estado: Proposto
- Data: 2026-12-12
- Decisor: David Correia (por aprovar)

## Contexto

O web (#7) é o primeiro código que corre no browser do utilizador. O mapa abre onde a
pessoa está ou onde mora, e cada pedido que o browser faz para desenhar o mapa (tiles,
terreno, fontes dos rótulos, estilo) diz a quem o recebe que zona está a ser vista, com
zoom de rua, junto com o IP. Se esses pedidos forem para servidores de terceiros, a
localização aproximada do utilizador sai do nosso controlo, contra o `CLAUDE.md`
("localização e dados pessoais nunca em logs nem em URLs") e contra o `produto.md`
(§13, "dados de localização nunca se vendem"). O mesmo vale para fontes de CDNs, analytics
e serviços de erros. Do lado da API, o plano 25 já decidiu que o web fala com ela pela mesma
origem, através de um proxy, e que a API não tem CORS. Plano completo:
`docs/plans/7-web-mapa-3d.md` (secções 2.2, 3 e 4).

## Decisão

- Tudo o que o browser carrega ou pede vem **da nossa origem**: páginas e JS, a API (em
  `/api`, por proxy: o do Nuxt em dev e o Caddy em produção), os dados do mapa (ficheiros
  PMTiles servidos por nós), o terreno, as fontes da UI e dos rótulos, e o estilo do mapa.
- A **CSP impõe a regra**: `default-src 'none'` e `connect-src`, `img-src`, `font-src`,
  `script-src` só com `'self'` e `worker-src` com `'self' blob:` (e os hashes ou nonces que o framework precisa).
  Uma exceção exige uma mudança a este ADR.
- A API **não tem CORS**. Pedidos de outras origens continuam a falhar no browser.
- Sem analytics, sem serviço de erros de terceiros, sem fontes de CDN e com a telemetria das
  ferramentas de build desligada.
- O fornecedor dos dados do mapa é um detalhe de operação (de onde vêm os ficheiros que
  servimos), não uma dependência do browser. Pode mudar sem mudar o código do web.

## Alternativas consideradas

- Tiles e terreno de um servidor público grátis: zero operação, mas o terceiro vê o IP e a
  zona de cada utilizador, sem SLA, e a CSP tem de abrir a outro domínio.
- Serviços de mapas com chave: a chave fica no cliente, os planos grátis costumam ser só para
  uso não comercial, e o terceiro também vê a localização.
- CORS na API para o web noutra origem: funciona, mas abre a API a outras origens e põe
  mais uma configuração a manter certa; o proxy da mesma origem resolve sem isso.
- Fontes e bibliotecas de CDNs: cache partilhada (que os browsers já não partilham entre
  sites), à custa de pedidos a terceiros e de uma CSP mais aberta.

## Consequências

- Temos de servir os ficheiros grandes do mapa (descarregar, guardar, atualizar e servir com
  pedidos HTTP `Range`). O processo de atualização fica para o #30.
- Os mesmos ficheiros servem o modo offline ("no bolso") sem depender dos termos de terceiros.
- A CSP pode ser restrita desde o primeiro dia, e o e2e falha com qualquer violação.
- Os logs de acesso do nosso proxy não podem guardar o cabeçalho `Range` em `/tiles/` (dá a
  zona vista). Fica para o #30.
- A atribuição exigida pelas licenças dos dados (por exemplo a ODbL do OpenStreetMap)
  continua obrigatória e visível no mapa; vem dos metadados dos dados, não do código.
- **Antes de passar a "Aceite":** confirmar em fontes primárias os pontos de licença e atribuição
  que ficaram por confirmar (plano 7, secção 2.5): estabilidade e quotas de download das fontes
  de dados, texto exato das atribuições do terreno e dos dados de elevação, e tamanhos reais dos
  ficheiros. Passa a "Aceite" no merge do PR do mapa 3D (#44).
- **Antes de qualquer deploy público (#30):** a atribuição obrigatória obriga a nomear as
  fontes e os fornecedores no mapa; o fornecedor tem de estar decidido até lá.
- Issues deste trabalho: #7 (mãe), #41, #42, #43 e #44.
- Rever se aparecer uma necessidade que só um terceiro resolva (por exemplo pagamentos ou
  login federado): cada exceção entra aqui, com a justificação.
