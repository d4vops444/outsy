# Revisão de segurança: issue #42 (lista de sítios no web)

Branch `feat/42-places-list`, trabalho por commitar. Plano `docs/plans/7-web-mapa-3d.md` (secções 4, 7, D3/D4/D6/D8/D10).
Revisão estática (git diff + ficheiros novos), `npm audit` sobre o lockfile. Não corri o gitleaks (não está instalado no ambiente do revisor) nem o e2e.

## Resumo

Sem findings críticos nem altos. 1 médio (documentação que parte o comando), 3 baixos, 4 informativos.

## Findings

### M1 (médio, funcional/higiene): README com o comando do Docker sem as barras invertidas
`apps/web/README.md:47` e `:55`: `-v "${PWD}appsweb:/src"` e `-v "${PWD}api:/api:ro"`. As barras perderam-se (`\apps\web`, `\api`).
Cenário: o David copia o comando do README, o Docker monta `C:\code\outsyappsweb` (cria uma pasta vazia fora do repo), o `npm ci` falha. Não é exploração, mas é a "fonte única" do comando e está errada.
O `CLAUDE.md` (linha do dev server) tem as barras certas. Correção: repor `\apps\web` e `\api` no README (ou usar `/` que o PowerShell/Docker aceitam).
Teste: copiar o comando do README para o PowerShell e abrir http://127.0.0.1:3000/en.

### L1 (baixo): contentor de dev corre como root, com bind mount de escrita em `apps/web` e rede `outsy_default`
`CLAUDE.md` (linha "Web: servidor de desenvolvimento em Docker") e `apps/web/README.md:47`.
Pontos bons: porta só em `127.0.0.1`, sem `--env-file`, sem socket do Docker, `api/` só de leitura, imagem com digest, `node_modules` num volume, `ignore-scripts=true` no `.npmrc` (que entra pelo bind mount).
Risco residual: uma dependência comprometida que corra no `nuxt dev` (plugins do Vite) escreve na árvore de código do host (persiste no git) e alcança `db:5432`/`api:8080` na rede (sem credenciais, porque nenhum segredo é passado). Aceitável em dev.
Mitigação barata: `--security-opt no-new-privileges --cap-drop ALL` e rever `git diff` antes de cada commit. `--user node` não é prático com bind mounts no Windows. Não é regra de produção (a regra "não-root, FS só de leitura" é para as imagens que correm em produção).

### L2 (baixo): `roundCoord` "só num sítio" é convenção, não garantia
`apps/web/app/composables/usePlacesSearch.ts:55` é o único ponto de saída hoje; `BRAGA_CENTER` (`:10`) já tem 3 decimais, por isso o arredondamento ainda não é exercitado em produção.
Cenário: na PR do mapa ("pesquisar nesta zona", `map.getCenter()`) ou na geolocalização (D5), alguém cria um segundo caminho de pedido sem passar pelo `roundCoord` e a localização exata sai do browser.
Correção: um teste unitário/regra ESLint (`no-restricted-imports` para `openapi-fetch` fora de `app/composables/`) ou fazer `search()` ser o único sítio que cria o cliente (já é). Testar: o teste tem de falhar se se importar `openapi-fetch` noutro ficheiro.

### L3 (baixo): resposta da API só validada ao nível do array
`usePlacesSearch.ts:67` valida `Array.isArray(data?.places)`; elementos mal formados (por exemplo `null`) rebentam no render (`PlacesList.vue:33`), e `distance_m` não numérico passaria para `formatDistance`.
Não é XSS (tudo vai por `{{ }}`), é só disponibilidade, e a API é a nossa, na mesma origem. Aceitável agora; reavaliar quando houver conteúdo de terceiros (eventos). Dois pedidos sobrepostos também não são tratados (`search` sem cancelamento): a resposta antiga pode sobrepor a nova. Só fiabilidade.

### I1 (info): proxy `/api` só em dev, sem open proxy
`apps/web/nuxt.config.ts:74-78`: `nitro.devProxy` com alvo fixo (`API_ORIGIN`), só existe em `nuxt dev` (o build de produção não o tem; o e2e mocka com `page.route`). O pedido não escolhe o host (o alvo é fixo e só se acrescenta o caminho), logo não há SSRF nem proxy aberto. `API_ORIGIN` não é segredo e não tem prefixo `NUXT_PUBLIC_`. Cuidado futuro: quando houver sessões, o dev server (`--host 0.0.0.0`, publicado só em 127.0.0.1) fica exposto a DNS rebinding; hoje a API não tem auth nem dados privados atrás do proxy. Não verifiquei se o Nitro dev valida o `Host`.

### I2 (info): CSP e headers intactos
`nuxt.config.ts:45-71` não mudou (só entrou o `watch`). `connect-src 'self'` mantém-se, o `/api` é same-origin; `tests/e2e/shell.spec.ts:115-133` verifica CSP, sem `unsafe-inline`/`unsafe-eval`, e `fixtures.ts:38-40` falha em qualquer pedido fora da origem. Para a PR de geolocalização: `permissionsPolicy: { geolocation: [] }` (`nuxt.config.ts:65`) bloqueia a API do browser e terá de mudar para `['self']`, com decisão explícita.

### I3 (info): erros, XSS e localização no cliente, tudo conforme
- `usePlacesSearch.ts:26-30`: só lê `code`; `Object.hasOwn(KNOWN_CODES, code)` bloqueia `constructor`/`__proto__`; o resto é `errors.generic`. O `message` nunca é guardado nem mostrado. A chave passada ao `t()` vem de uma lista fixa. Testes em `usePlacesSearch.test.ts:79-109` e `places.spec.ts:98-132`.
- `PlacesList.vue:34`: `{{ place.name }}` como texto; sem `v-html` em todo o `apps/web` (`vue/no-v-html: error` no ESLint); o e2e confirma que `<b>` não vira elemento (`places.spec.ts:46-50`).
- Localização: POST com corpo JSON, URL sem coordenadas (`places.spec.ts:22-34`), sem cookies/localStorage/sessionStorage (`:52-60`), sem `console.*` no código da app (só em `scripts/check-bundle.mjs`, build), sem terceiros, pesquisa só em `onMounted` (nunca em SSR). `roundCoord` (`utils/roundCoord.ts:13-16`) rejeita NaN/Infinity e normaliza `-0`. Sem geolocalização (usa a Sé de Braga, ponto público).

### I4 (info): dependências
- Novas, exatas e no lockfile com `integrity` e `resolved` em registry.npmjs.org: `openapi-fetch 0.17.0` (runtime, MIT, com `openapi-typescript-helpers`, só tipos) e `openapi-typescript 7.13.0` (dev; traz `@redocly/openapi-core`, `yaml-ast-parser`, `parse-json`, etc.). `.npmrc` mantém `ignore-scripts=true`. O `openapi-typescript` só lê o `api/openapi.yaml` local (confiável); não verifiquei se o ficheiro tem `$ref` remotos.
- O lockfile também moveu `tailwindcss` e `@tailwindcss/vite` para dev (já estavam em devDependencies no `package.json`; era o lockfile que estava desalinhado). Sem impacto.
- `npm audit`: 9 moderate, todos a mesma cadeia: `minimatch 7.0.0-11.0.7` (ReDoS em globparts, `escape()` incorreto) via `readdir-glob` -> `archiver` -> `nitropack` -> Nuxt. É ferramenta de build do Nitro, com padrões glob do programador, sem input de utilizador; irrelevante em runtime e não vem desta PR (as dependências novas usam `minimatch 5.1.9`, fora do intervalo vulnerável). A correção sugerida (`audit fix --force` para `nuxt@4.6.3`) é um downgrade: não aplicar. Aceitar e reavaliar em cada bump de Nuxt/Nitro (Dependabot).

## Não verificado
gitleaks e osv-scanner (não disponíveis), o e2e e o dev server real em Docker, `$ref` remotos no `openapi.yaml`, validação do `Host` pelo dev server.

## Atualização de 13 dez 2026 (decisões do David, sessão principal)

| Achado | Estado | Notas |
|---|---|---|
| M1 (README sem barras invertidas) | **Corrigido** | `apps/web/README.md` e `CLAUDE.md` com `\apps\web` e `\api`. Confirmado por `grep` |
| L1 (contentor de dev como root) | **Mitigado** | O comando passou a levar `--cap-drop ALL --security-opt no-new-privileges`. Testado: `npm ci`, `prepare:nuxt` e o dev server arrancam sem nenhuma capability (`CapEff` a zeros), `GET /en` e `POST /api/places/search` dão 200 e o live reload com `WEB_DEV_POLLING=1` funciona. Continua a correr como root e com bind mount de escrita: rever o `git diff` antes de cada commit |
| L2 (`roundCoord` só por convenção) | **Corrigido** | Regra ESLint `no-restricted-imports`: `openapi-fetch` só em `app/composables/`. Provada com um import proibido temporário (o lint falhou com a mensagem), já removido |
| L3 (resposta validada só ao nível do array) | **Aceite** | Só disponibilidade; a API não devolve elementos `null`. Reavaliar com pesquisas sobrepostas no PR 4 |
| 9 `moderate` do `npm audit` | **Aceites** | Cadeia `minimatch` (Nuxt/nitropack), ferramenta de build, não vem das dependências novas. O `audit fix --force` faz downgrade do Nuxt: não aplicar. Reavaliar a cada bump de Nuxt/Nitro |
| DNS rebinding no dev server | **Em aberto** | Passa a importar quando houver sessões |
