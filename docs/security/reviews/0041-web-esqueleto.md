# Revisão de segurança: #41 esqueleto do web (PR 1 do plano 7)

- **Branch:** `chore/41-web-skeleton` (diff não commitado)
- **Âmbito:** `apps/web/` inteiro (foco: `nuxt.config.ts`, `package.json`, `.npmrc`, `package-lock.json`, `eslint.config.mjs`, `playwright.config.ts`, `tests/e2e/`, `scripts/check-bundle.mjs`, `README.md`), `.github/workflows/ci.yml` (jobs `web` e `web-e2e`), `.github/dependabot.yml` (npm). Contexto: `docs/plans/7-web-mapa-3d.md` (secções 3, 4, 5.1, 7, 11, 12), ADR 0007, `CLAUDE.md` ("Segurança"), e o código do `nuxt-security` e do `@nuxtjs/i18n` em `node_modules` (para confirmar o comportamento em vez de o supor).
- **Revisor:** agente `security-reviewer`
- **Data:** 2026-12-12 (revisão original). **Atualizado em 2026-12-13** pela sessão principal, depois das correções: ver "Atualização de 13 dez 2026". O texto abaixo dessa secção é o da revisão original e descreve o estado de 12 dez; onde mudou, há uma nota "Atualizado".

## Veredicto

**Aprovado, sem bloqueantes.** Não há achados críticos nem altos.

- **CSP:** a política é a certa para o ADR 0007 (`default-src 'none'`, tudo `'self'`, nonce por pedido, sem `unsafe-inline` nem `unsafe-eval`). O merge do `defaultConfig` do módulo **substitui** arrays (`defuReplaceArray`), por isso os defaults abertos do módulo (`https:`, `'unsafe-inline'`) não vazam para a política final.
- **Privacidade:** nada no web regista, guarda ou envia localização. Não há chamadas à API, `fetch`, `console.*`, `localStorage`, `geolocation` nem `v-html` em código do projeto; o ESLint tem `no-console` e `vue/no-v-html` como erro; o e2e prova que a página não guarda nada além do cookie de língua e do scroll do router.
- **Cadeia de fornecimento:** lockfile coerente (893 pacotes, todos do registo oficial, todos com `integrity`), versões exatas, `ignore-scripts`, só 2 pacotes com script de instalação (`esbuild`, `fsevents`, ambos funcionam sem ele), `npm audit signatures` verificado por mim: 728 pacotes com assinatura válida e 324 com atestação de proveniência, incluindo `tar@8.1.7` e `nuxt-security@2.7.0`.
- **O que fica por tratar:** a CSP e a COEP só chegam aos documentos, não aos ficheiros estáticos, o que vai doer no PR 4 com o worker do mapa (S1); o override `tar` exato e o `engine-strict` podem deixar o Dependabot sem conseguir atualizar (S2); o job de e2e descarrega e instala sem fixar (S3); o cookie `outsy_lang` é escrito antes de o utilizador escolher (S4).

Nenhum bloqueia o merge. S1 é uma **decisão** que convém tomar antes de começar o PR 4; S2 verifica-se na primeira semana depois do merge.

## Atualização de 13 dez 2026: estado depois das correções

O David decidiu os pontos abertos e o `web-dev` aplicou-os (a sessão principal corrigiu o README e uma linha do CI). **O estado atual do código é este; as secções 1 a 6 mais abaixo descrevem o estado de 12 dez e ficam como histórico.**

### Decisões e o que mudou

| Tema | Estado em 12 dez (original) | Estado atual (13 dez) | Prova |
|---|---|---|---|
| **Idioma / cookie `outsy_lang` (S4)** | Estratégia `prefix_except_default`, cookie escrito a todos na primeira visita, 365 dias | **Sem cookie.** Estratégia `prefix` (`/en` e `/pt`); `/` redireciona por `Accept-Language`; `detectBrowserLanguage.useCookie: false`. Os links do seletor apontam para `/en` e `/pt`, que nunca são redirecionados | `nuxt.config.ts:20-28`; e2e "no cookies" e "choosing EN sticks without any cookie" |
| **`'strict-dynamic'` no `script-src`** | `'self' 'strict-dynamic' 'nonce-…'` | **Removido.** `script-src 'self' 'nonce-{{nonce}}'`. Mantém-se a regra do ADR 0007 (JS só da nossa origem) | `nuxt.config.ts:44`; e2e: `script-src` tem `'nonce-` e não tem `strict-dynamic`, `https:` nem `*` |
| **COEP `require-corp` (S1)** | Presente, com o risco de impedir o worker estático do mapa | **Removida** (`crossOriginEmbedderPolicy: false`); a COOP `same-origin` mantém-se | `nuxt.config.ts:60-62` (comentário e `crossOriginEmbedderPolicy: false` na linha 62); e2e: sem COEP no documento nem em `/_nuxt/*` |
| **`overrides.tar` (S2)** | `"tar": "8.1.7"` (pin exato) | **Intervalo** `>=8.1.7 <9`. `npm ls tar` mostra `tar@8.1.7` e nenhum `invalid` | `package.json` `overrides`; saída do `npm ls tar` |
| **`playwright install` (S3)** | `npx playwright install --with-deps chromium` | `npm exec --no -- playwright install --with-deps chromium`: se o binário local faltar, falha em vez de ir buscar um pacote ao registo | `ci.yml`, passo "Install Chromium" |
| **Redirect `//dominio` (por testar na 12 dez)** | Não testado | **Testado no e2e** (`pt-PT` e `en-US`): nunca devolve `Location: //…`, e qualquer `Location` fica na mesma origem | `shell.spec.ts` "no open redirect" |

### Achados: estado final

| Id | Estado atual |
|---|---|
| S1 | **Parcialmente resolvido.** A COEP já não existe, por isso deixa de poder impedir o worker de arrancar. **Fica para o PR 4:** um worker servido como ficheiro estático corre com a CSP da sua própria resposta (que o módulo não põe nos estáticos); tratar com `routeRules` ou com o worker por `blob:`, e o Caddy do #30 tem de fazer o mesmo. O e2e do PR 4 tem de provar que o worker arranca sem `securitypolicyviolation` e o `fixtures.ts` terá de aceitar o URL `blob:` do worker de forma explícita |
| S2 | **Resolvido no código** (intervalo em vez de pin). **Falta:** na primeira semana depois do merge, confirmar no separador Dependabot que o `npm` de `/apps/web` correu (risco `EBADENGINE` com `engine-strict` e `engines.node` exato; não dá para confirmar daqui o Node do updater) |
| S3 | **Parcialmente resolvido** (`npm exec --no --`). O resto (Chromium e `apt` sem pin, a correr como root) é **risco aceite** e tem issue de seguimento: "ci(web): pin Playwright browsers by digest using the official image and stop running as root" |
| S4 | **Resolvido** (não há cookie). Deixa de haver questão de ePrivacy para o idioma; quando houver cookies de sessão, serão outro caso |
| N1 | Aceite (herdado do `go`). Nunca passar estes jobs para um runner self-hosted |
| N2 | Aberto (digest do Node à mão), liga ao S1 da `0015` |
| N3 | Aceite |
| N4 | Aberto, para o #30. **Atualizado:** o redirect de `/` já não depende de cookie, só de `Accept-Language`, por isso o `Vary` necessário passa a ser só `Accept-Language`; o HTML continua a ter nonce por pedido e não pode ir para cache partilhada. Isto também afeta o pré-cache offline do HTML pelo service worker (issue do modo "no bolso") |
| N5 | **Parcialmente resolvido.** O e2e passou a verificar o `nonce-`, a ausência de `strict-dynamic`, `https:` e `*`, e a ausência de COEP no HTML e nos estáticos. Continua a faltar: provar que o nonce **muda** entre dois pedidos e a CSP numa página 404 |
| N6 | Aceite. Para o PR 2: teste de que nenhuma mensagem de `console` de qualquer tipo aparece com a lista carregada |

### Verificação feita depois das correções (13 dez)

- **Onde:** em Docker, na imagem `node:26.13.1-slim` fixada por digest (a do CI), com instalação limpa. **No host não foi possível:** o `npm ci` corre, mas o Smart App Control do Windows bloqueou o binário nativo `parser.win32-x64-msvc.node` do `oxc-parser` (`ERR_DLOPEN_FAILED`, "Uma política de Controlo de Aplicações bloqueou este ficheiro"), e o `npm run prepare:nuxt` falha. Não se tentou contornar o SAC. O Node do web corre em Docker.
- **`npm ci`:** OK. **`npm ls tar`:** `tar@8.1.7`, sem `invalid`.
- **`npm run ci`** (`prepare:nuxt`, `lint`, `typecheck`, `test`, `build`, `check:bundle`): passa. Vitest: 13 testes em 2 ficheiros. **Bundle inicial: 103,8 KB gzip** de 150 KB.
- **`npm audit --audit-level=high`:** exit 0; **9 moderadas**, todas a mesma raiz (`minimatch` via `readdir-glob`, `archiver`, `nitropack`, só no build). O "fix" do npm desce o Nuxt para a 4.6.3: não aceitar. **`npm audit signatures`:** sem problemas.
- **e2e** (Chromium, 1440x900 e 390x844): **28 passaram.** O CSP, os headers, a ausência de cookies, o redirect e o axe estão cobertos.
- **Não verificado:** o CI real no GitHub (os jobs `web` e `web-e2e` ainda não correram lá), o Dependabot, e os pontos N2, N4 e S1 (PR 4), que dependem de trabalho futuro.

## O que foi verificado e como

- **Lido pelo revisor:** `git status` e `git diff main`, `nuxt.config.ts`, `package.json`, `.npmrc`, `.nvmrc`, `.gitignore`, `app.vue`, `LanguageSwitcher.vue`, `index.vue`, `en.json`, `eslint.config.mjs`, `playwright.config.ts`, `tests/e2e/shell.spec.ts` e `fixtures.ts`, `tests/unit/locales.test.ts`, `scripts/check-bundle.mjs`, `vitest.config.ts`, `README.md` (diff), `ci.yml` e `dependabot.yml` (diff), plano 7 (secções 3 a 5.1, 7, 11, 12), ADR 0007, relatórios `0025` e `0015` (formato).
- **Código de terceiros lido em `node_modules`:** `nuxt-security/dist/defaultConfig.mjs`, `utils/merge.mjs`, `utils/headers.mjs` (`appliesToAllResources`), `module.mjs`, plugins `00-routeRules`, `40-cspSsrNonce`, `50-updateCsp`, `70-securityHeaders`; `@nuxtjs/i18n/dist/runtime/server/plugin.js`, `context.js`, `shared/detection.js`; `@mapbox/node-pre-gyp/lib` (uso do `tar`) e `@vercel/nft/out/analyze.js`.
- **Scanners que corri:** `npm audit` (completo e `--omit=dev`), `npm audit signatures`. `gitleaks` não está instalado no ambiente do revisor (`command not found`); o `gitleaks` do CI e o do David cobrem o histórico, mas confirmei por leitura que `apps/web/.gitignore` ignora `.env` e `.env.*` e que não há segredos nos ficheiros novos.
- **Procuras (Grep) em `apps/web` sem `node_modules`:** `console.`, `lat`, `lon`, `geolocation`, `navigator`, `localStorage`, `sessionStorage`, `v-html`, `innerHTML`, `setHTML`, `fetch`, `useFetch`, `$fetch`, `useRuntimeConfig`, `NUXT_PUBLIC`, `runtimeConfig`. Só apareceram os testes, o `check-bundle.mjs` (ferramenta, `console` permitido) e a documentação.
- **Não executado:** o build, o servidor, o `curl` aos headers reais e os testes (ver "O que não verifiquei").

## Threat model (STRIDE) da mudança

| Ameaça | Estado |
|---|---|
| Spoofing | Sem sessões nem auth nesta issue. A API continua sem CORS; o web só fala com a própria origem |
| Tampering | Lockfile com `integrity`, versões exatas, `ignore-scripts`, `npm audit signatures` no CI, imagem Node por digest. Dependências transitivas ficam fora do nosso controlo (aceite). Ver S2 e S3 |
| Repudiation | Não se aplica (sem contas nem ações) |
| Information disclosure | CSP `connect-src 'self'`, `no-referrer`, `telemetry: false`, nada de localização no cliente. Cookie só com a língua (S4) |
| Denial of service | Fora de âmbito (o rate limit é do #30). O CI tem `timeout-minutes` |
| Elevation of privilege | XSS: nonce por pedido, `script-src-attr 'none'`, sem `v-html`. CI: o job corre código do PR como root com o socket do Docker (herdado do job `go`, N1) |

## 1. CSP e headers (`nuxt.config.ts`)

| Ponto | Resultado | Prova |
|---|---|---|
| `default-src 'none'` e restantes diretivas | Presentes e restritas. `frame-src`, `media-src`, `object-src`, `base-uri` a `'none'`; `frame-ancestors 'none'` e `X-Frame-Options: DENY` (redundantes de propósito) | `nuxt.config.ts:47-62`, `67` |
| `script-src 'self' 'strict-dynamic' 'nonce-{{nonce}}'` | Correto. **(Atualizado 13 dez: `strict-dynamic` removido.)** O nonce é gerado por pedido (`40-cspSsrNonce`) e injetado em todos os `<script>`, `<link>` e `<style>` do HTML. Com `strict-dynamic`, o `'self'` só vale como recuo em browsers CSP2. O import dinâmico do futuro chunk do mapa e os `modulepreload` criados por script de confiança são permitidos por `strict-dynamic` (a confirmar no e2e do PR 4) | `nuxt.config.ts:49`, `plugins/40-cspSsrNonce.js:36-66` |
| Defaults do módulo a vazar para a política | **Não.** O `defuReplaceArray` substitui arrays: os `https:` e `'unsafe-inline'` do `script-src`/`style-src` default do módulo não entram, e o teste e2e confirma `not.toContain('unsafe-inline')` e `style-src 'self'` | `utils/merge.mjs`, `shell.spec.ts:90-92` |
| `style-src 'self'` | Correto e possível porque `features.inlineStyles: false`. Nota: sem `unsafe-inline`, também ficam bloqueados os atributos `style="..."` escritos no HTML do SSR (`style-src-attr` herda). O Vue só os usa via CSSOM depois da hidratação, e o MapLibre também. Se algum componente passar a ter `:style` com valor dinâmico no SSR, o e2e falha com uma violação (é o objetivo) | `nuxt.config.ts:17,51` |
| `worker-src 'self' blob:` | Aceite pelo David (plano 5.1), com a nota de remover o `blob:` se o build CSP do MapLibre o dispensar. O `blob:` só vale a quem já executa JS (o nonce impede o resto) | `nuxt.config.ts:55` |
| `img-src ... data: blob:` | Aceite. `data:` em imagens não executa código | `nuxt.config.ts:52` |
| `upgrade-insecure-requests: false` | Certo para http local. No #30 (HTTPS no Caddy) ligar, ou garantir o HSTS | `nuxt.config.ts:63` |
| `Permissions-Policy` | `geolocation=(), camera=(), microphone=()`, mais os defaults `display-capture=()` e `fullscreen=()` do módulo (o merge de objetos mantém as chaves que não se tocam). Conforme a regra do plano 4.2. Nota para o PR 4: `fullscreen=()` impede o botão de ecrã inteiro do MapLibre, e o `geolocation` abre-se na issue da geolocalização | `nuxt.config.ts:65`, `defaultConfig.mjs:33-39` |
| `Referrer-Policy: no-referrer`, `nosniff`, `COOP same-origin` | Presentes (default do módulo, testados no e2e) | `defaultConfig.mjs:20-30`, `shell.spec.ts:96-98` |
| HSTS desligado | Certo: é do proxy HTTPS (#30) | `nuxt.config.ts:69` |
| CSP desligada em dev | **Aceitável.** O HMR do Vite precisa de scripts inline e de `ws:`, o dev server escuta só em `127.0.0.1`, e a CSP que conta é a do build, que o e2e exige (`content-security-policy` tem de existir e conter as diretivas). O `$development` só desliga a CSP; os restantes headers (incluindo COEP e COOP) continuam em dev, o que ajuda a apanhar problemas cedo. Risco residual: alguém corre `NODE_ENV=development` num build; o e2e apanha-o | `nuxt.config.ts:79-83` |
| `removeLoggers: false` | Decisão certa para o e2e, que falha com `console.error`/`warning`. Fica só o `no-console` do ESLint como barreira contra `console.*` com localização (o `removeLoggers: true` tirava-os do build, mas esconde também os erros reais). Ver N5 | `nuxt.config.ts:44` |
| Outros módulos do `nuxt-security` desligados | `rateLimiter`, `xssValidator`, `corsHandler`, `allowedMethodsRestricter`, `requestSizeLimiter`, `removeLoggers` a `false`; `csrf` é `false` por defeito | `nuxt.config.ts:39-44`, `defaultConfig.mjs:77` |

### COEP `require-corp`: vai estragar o mapa e o PMTiles? (resposta à pergunta 1)

> **Atualizado (13 dez):** a COEP foi removida; o texto abaixo é o da revisão de 12 dez.

- **PMTiles em si: não.** `fetch` com `Range` a ficheiros da mesma origem passa sempre na COEP (só os subrecursos de outras origens precisam de CORP ou CORS). O ADR 0007 garante que não há nenhum.
- **O worker do MapLibre: provavelmente sim, se vier de um ficheiro estático.** Verifiquei em `nuxt-security/dist/utils/headers.mjs:99-112` que só `Referrer-Policy`, `HSTS`, `X-Content-Type-Options`, `X-Download-Options`, `X-Frame-Options`, `X-Permitted-Cross-Domain-Policies` e `X-XSS-Protection` se aplicam a **todos** os recursos. **COEP, COOP, CORP e CSP só saem nas respostas renderizadas pelo Nuxt** (`70-securityHeaders`, no hook `render:response`). Pela especificação, um documento com COEP `require-corp` só aceita criar um worker dedicado se a resposta do script do worker também trouxer COEP. O plano 5.1 manda usar o build CSP do MapLibre com `setWorkerUrl` para um ficheiro nosso (estático, sem COEP). Não o testei aqui (não há mapa neste PR), mas é o cenário que parte. O `blob:` do plano (rede de segurança) escapa disto porque herda a política de quem o cria.
- **Efeito de segurança do mesmo facto:** um worker carregado de um URL tem a **sua própria** CSP (a da sua resposta), não herda a do documento. Um ficheiro estático de worker sem CSP corre sem `connect-src 'self'`.
- **O Service Worker do PWA (`@vite-pwa/nuxt`, stack do `CLAUDE.md`)** tem a mesma dúvida e convém testá-lo no PR que o trouxer.
- **Nada disto é usado hoje:** nenhuma funcionalidade precisa de `SharedArrayBuffer`, que é o que a COEP + COOP desbloqueiam. É o preset "strict" do módulo, escolhido explicitamente.
- Ver S1 para a recomendação.

## 2. O cookie `outsy_lang` (resposta à pergunta 2)

> **Atualizado (13 dez):** o cookie deixou de existir (estratégia `prefix`, sem cookie). O texto abaixo é o da revisão de 12 dez.

| Ponto | Resultado | Prova |
|---|---|---|
| Nome e valor | `outsy_lang` com `en` ou `pt`. Nada pessoal: nem identificador, nem posição, nem data de visita | `nuxt.config.ts:30`, `shell.spec.ts:47-48` |
| Flags | `Path=/`, `Secure` (por `cookieSecure: true`), `SameSite=Lax`, **sem** `HttpOnly` (o cliente também o escreve; o README explica) e sem `Domain` (fica preso ao host, bom). Validade de 365 dias (`context.js:32`, `plugin.js:34`) | `@nuxtjs/i18n` `runtime/context.js:27-37`, `server/plugin.js:31-37` |
| Fixação (um atacante escolhe o valor) | Sem impacto: o valor só é usado se for um locale suportado (`isSupported` em `shared/detection.js:90-93`); outro valor é ignorado e cai no `Accept-Language`. O pior que um atacante consegue (por exemplo com um subdomínio ou um proxy http) é mudar a língua da vítima | `shared/detection.js:46-95` |
| Não é um identificador de sessão | Correto. Não autentica nada nem é lido pela API. Quando houver sessões (`HttpOnly`, CSRF), serão outro cookie | n/a |
| Quando é escrito | **Na primeira visita**, antes de o utilizador escolher (o e2e vê o cookie depois de um `goto('/')` simples) e no redirect de `/` para `/pt` (o servidor faz `setCookie` na resposta 302) | `shell.spec.ts:39-49`, `server/plugin.js:100` |
| `Secure` em desenvolvimento | O Chromium e o Firefox aceitam-no em `http://127.0.0.1`. O Safari não o aceita em http, e a escolha de língua não fica gravada em dev nesse browser. Sem consequência de segurança | n/a |

Ver S4 (momento em que é escrito e validade).

## 3. Cadeia de fornecimento npm (resposta à pergunta 3)

| Ponto | Resultado | Prova |
|---|---|---|
| Versões exatas | Todas as dependências diretas sem `^`/`~`; `save-exact=true` no `.npmrc` | `package.json:22-42`, `.npmrc:3` |
| Lockfile | No git (ficheiro novo), 893 entradas, **todas** `https://registry.npmjs.org/` e todas com `integrity`. Nenhum `git+`, `github:`, `http:` nem `file:` | Grep ao `package-lock.json` |
| `ignore-scripts=true` | Presente. Só há 2 pacotes com `hasInstallScript` (`esbuild`, `fsevents`); os dois funcionam pelos pacotes opcionais de plataforma. Os scripts explícitos (`npm run ci`, `npm test`) continuam a correr, por desenho do npm | `.npmrc:1`, `package-lock.json:7036,7929` |
| `engines` + `engine-strict` | `node: 26.13.1` exato, igual ao `.nvmrc` e à imagem do CI | `package.json:6-8`, `.nvmrc`, `ci.yml:92,128` |
| `package.json` `private: true` | Sim: não se publica por engano | `package.json:3` |
| Scripts do `package.json` | Nenhum `preinstall`/`postinstall`/`prepare` com código; `prepare:nuxt` é explícito (o nome não dispara o hook do npm). Nada com `curl`, `eval` nem `npx` de pacotes não fixados | `package.json:9-21` |
| Typosquatting nas diretas | Nenhuma. Todos são os pacotes oficiais conhecidos: `nuxt`, `vue`, `vue-router`, `@nuxtjs/i18n` (nuxt-modules), `nuxt-security` (o módulo da equipa Nuxt Security), `tailwindcss` e `@tailwindcss/vite`, `@playwright/test`, `@axe-core/playwright` (Deque), `eslint`, `eslint-plugin-vuejs-accessibility` (vue-a11y), `@nuxt/eslint-config`, `vitest`, `vue-tsc`, `typescript`, `yaml`, `@types/node`. Não verifiquei o histórico de mantenedores de cada um no registo (sem acesso a `npm view`) | `package.json` |
| `npm audit signatures` | **Corri.** 728 pacotes com assinatura de registo válida e 324 com atestação de proveniência. Nenhum em falta ou inválido | saída do comando |
| `npm audit` | **Corri.** 9 moderadas, todas a mesma raiz: `minimatch` (DoS por ReDoS, GHSA-g3hv-75wg-m249 e GHSA-c859-jr93-m5j4) dentro de `readdir-glob` ← `archiver` ← `nitropack`. A cascata `nuxt`/`@nuxt/*` é só "depende de nitropack". `archiver` serve o empacotamento em zip do build do Nitro; não faz parte do `.output/` que corre (preset Node). Nenhuma alta nem crítica, com e sem `--omit=dev`. O "fix" que o npm propõe é **descer** o Nuxt para a 4.6.3 (com `--force`): não aceitar | saída do comando |
| Moderadas ignoradas pelo CI (`--audit-level=high`) | Aceitável e bem comentado, desde que o Dependabot traga a `minimatch` corrigida (ver S2). Reavaliar se uma moderada passar a código que corre no servidor | `ci.yml:106-111` |

### `overrides.tar` 8.1.7: o risco de forçar uma major

- **O que se forçou:** `@mapbox/node-pre-gyp@2.0.3` declara `tar@^7.4.0` (`package-lock.json:1601`); o override obriga a `8.1.7`, uma major acima.
- **Risco de partir o build: baixo.** Verifiquei que o `node-pre-gyp` só carrega o `tar` em `lib/install.js`, `lib/package.js` e `lib/testpackage.js` (comandos de instalar, empacotar e testar um pacote nativo). O `@vercel/nft` (único consumidor, via `nitropack`) só importa `@mapbox/node-pre-gyp/lib/util/versioning.js` e `napi.js` para localizar binários (`analyze.js:24`, `binary-locators.js:11-12`). O `tar` do override nunca é chamado neste projeto.
- **O problema é outro: o pin é exato e cega o Dependabot.** `"tar": "8.1.7"` (`package.json:44`) fixa a versão para sempre; o Dependabot não edita `overrides`, por isso uma correção em `8.1.8` nunca chega. E o `npm audit` deixa de poder avisar de forma útil, porque só olha para o que lá está. Ver S2.
- **Não verifiquei** a afirmação do README de que o `tar` 7.x tem um advisory alto (não consigo reinstalar sem o override aqui). A assinatura do `tar@8.1.7` é válida.
- A remoção do override quando o Nuxt deixar de usar o intervalo vulnerável está documentada no README, mas **não há nada que o lembre** (ver S2).

### `nuxt-security` e restantes dependências

- **`nuxt-security@2.7.0`** (MIT, `engines >=24`) traz, mesmo com os módulos desligados, `nuxt-csurf`, `xss`, `basic-auth`, `unplugin-remove`, `radix3` e `lru-cache` na árvore. Não executam (os módulos estão off e `csrf` é `false`), mas contam como superfície de cadeia de fornecimento: `xss` e `basic-auth` são pacotes pequenos e pouco ativos. Aceito, porque a alternativa (nonces e hashes à mão) é mais frágil (plano 7.1). Ver N3.
- **Dependências que o plano proibia** (`@nuxt/fonts`, `@nuxt/image`, `@nuxt/scripts`, `@nuxt/devtools`): **não estão** no lockfile. `@nuxt/telemetry` está (vem com o Nuxt) e fica desligado por `telemetry: false`.

## 4. CI (resposta à pergunta 4)

| Ponto | Resultado | Prova |
|---|---|---|
| Imagem Node por digest | `node:26.13.1-slim@sha256:abe7e5a8...` nos dois jobs e igual entre eles. O comentário explica que é o digest do índice multi-arquitetura. **Não verifiquei o digest contra o registo** (sem Docker) | `ci.yml:92,128` |
| Atualização da imagem | À mão, e o Dependabot não a vê (é um `container:`): mesmo risco de envelhecimento que o S1 da `0015`. Node 26 a receber correções sem ninguém a bumpar o digest | `ci.yml:82-88` |
| Root dentro do container | Sim, nos dois jobs. O comentário justifica (workspace montado com outro uid; o e2e precisa do `apt`). Igual ao job `go`. Ver N1 | `ci.yml:87-88` |
| Socket do Docker montado | O runner monta `/var/run/docker.sock` em **todos** os containers de job (já documentado no job `go`, `ci.yml:23-28`). Os jobs `web` e `web-e2e` não precisam dele, mas não há como não o ter com `container:`. Efeito: o código do PR (dependências npm, plugins do Vite, testes) corre como root com controlo do Docker do runner. **Mitigações verificadas:** o evento é `pull_request` (PRs de forks não recebem segredos nem token de escrita), `permissions: contents: read` ao nível do workflow, nenhum `secrets.*` usado, VM descartável. Ver N1 | `ci.yml:6-15` |
| `permissions` mínimas | `contents: read` no workflow, herdado pelos novos jobs. Nenhum job pede mais | `ci.yml:14-15` |
| Actions novas | **Nenhuma.** O único `uses:` é o `actions/checkout` já fixado por SHA (`3d3c42e5...`, comentário `# v7.0.1`), com `persist-credentials: false` nos dois jobs | `ci.yml:97-99,134-136` |
| `npm ci` | Com lockfile e `ignore-scripts` (do `.npmrc`, lido porque o `working-directory` é `apps/web`). Sem cache (nada para envenenar) | `ci.yml:101-102,137-138` |
| `npm audit` e `npm audit signatures` | Presentes, com `if: ${{ !cancelled() }}` para correrem mesmo que o passo anterior falhe | `ci.yml:109-116` |
| `npx playwright install --with-deps chromium` | **Descarrega do rede e instala por `apt` como root, sem pin nem hash.** Ver S3 | `ci.yml:141-142` |
| `timeout-minutes` | 15 e 20: limitam o abuso de minutos | `ci.yml:91,120` |
| `--init --shm-size=1gb` | `--shm-size` é mais estreito do que `--ipc=host` (bom). Não dá privilégios | `ci.yml:127-129` |
| Dependabot (npm) | `/apps/web`, `allow: all`, grupo único `web-all`, semanal, `cooldown: 7`. O cooldown só atrasa as atualizações de **versão** (as de segurança passam à frente, que é o que se quer). Um grupo único mistura majors e patches: obriga a rever com cuidado. Ver S2 para o `engine-strict` | `dependabot.yml:31-47` |

## 5. Localização, `devProxy` e o que o web regista (resposta à pergunta 5)

| Caminho | Resultado | Prova |
|---|---|---|
| Código do projeto com coordenadas | **Nenhum.** Não há `lat`, `lon`, `geolocation`, `navigator.geolocation`, `fetch`, `useFetch` nem cliente da API. A única referência a "Braga" é o texto fixo de `map.label` | Grep (secção "O que foi verificado") |
| `console.*` | O ESLint tem `no-console: error` (só permitido em `tests/` e `scripts/`); o único `console` é o do `check-bundle.mjs` (mensagens de orçamento, sem dados) | `eslint.config.mjs:14,17-20` |
| `v-html`, `innerHTML`, `setHTML` | Nenhum no código; `vue/no-v-html` como erro | `eslint.config.mjs:12` |
| Armazenamento no browser | O e2e exige que só existam `cookie:outsy_lang` e `session:vue-router:scroll`. Isto cobre também futuras fugas para `localStorage`, que fariam o teste falhar | `shell.spec.ts:39-49` |
| URL da página | O e2e confirma que não há `search` nem `hash` | `shell.spec.ts:41` |
| Pedidos para fora da origem | O fixture falha qualquer pedido fora do `baseURL`, `console.error`/`warning`, erros de página, pedidos falhados e eventos `securitypolicyviolation`. Cobre todos os testes (`auto: true`) | `fixtures.ts:5-35` |
| `devProxy /api` | Só em `nuxt dev`. Destino fixo (`API_ORIGIN`, default `http://127.0.0.1:8080`); o cliente não escolhe o destino, por isso não há SSRF. Em produção (preset Node) o Nitro não faz proxy: `/api/*` dá 404 e o Caddy encarrega-se no #30. `changeOrigin: true` só reescreve o `Host`. O cookie `outsy_lang` seguirá para a API em dev (inofensivo). Os corpos dos `POST` não entram em logs do proxy; o caminho não tem coordenadas (ADR 0004) | `nuxt.config.ts:3-4,73-77` |
| Traces, vídeos e HAR do Playwright | `trace: 'off'` e só o reporter `list`. Quando entrarem pedidos com coordenadas (PR 2), um trace ou HAR guardaria os corpos: manter desligado ou não os guardar como artefacto do CI | `playwright.config.ts:14` |
| `Referrer-Policy: no-referrer` | Presente | `shell.spec.ts:97` |
| Telemetria | `telemetry: false`, `devtools.enabled: false`. Nenhum pacote de fontes, imagens, scripts ou erros de terceiros no lockfile | `nuxt.config.ts:8-9` |

## 6. i18n, XSS e segredos no cliente (resposta à pergunta 6)

- **Texto sempre como texto.** As traduções são interpoladas com `{{ t(...) }}` (escapadas pelo Vue); `useHead` recebe `t()` em `title` e `meta.content` (o Unhead escapa). Nenhum `v-html`, e o ESLint falha se aparecer. As mensagens (`en.json`, `pt-PT.json`) não têm HTML.
- **Links de língua.** `switchLocalePath` constrói caminhos a partir da rota atual, e o `NuxtLink` escapa o `href`. Não vi nenhum caminho do utilizador a chegar a um `href` sem passar pelo router.
- **Redirect de `/` para `/pt`.** Só acontece em `/` (`redirectOn: 'root'`) e o destino vem do locale detetado, não de um parâmetro. Não testei o caso `//dominio.exemplo` (ver "O que não verifiquei").
- **Segredos no cliente.** Nenhum. Não há `runtimeConfig`, `NUXT_PUBLIC_*` nem `.env`; o único valor de ambiente lido é `API_ORIGIN`, só em `nuxt.config.ts` (servidor/dev), que é o endereço da nossa API e não um segredo. O README avisa para nunca pôr segredos em `NUXT_PUBLIC_*`.
- **Testes de tradução.** O teste unitário lê o `api/openapi.yaml` e exige tradução em `en` e `pt-PT` para cada `Error.code`: a mensagem da API nunca é mostrada (plano 5.1). Bom para o PR 2.

## Estado dos achados

| Id | Tema | Gravidade | Estado |
|---|---|---|---|
| S1 | COEP, COOP e CSP só chegam aos documentos: o worker estático do mapa fica sem elas (e a COEP `require-corp` pode impedi-lo de arrancar) | Média (para o PR 4; hoje sem efeito) | Parcialmente resolvido (COEP removida); resto no PR 4 |
| S2 | `overrides.tar` exato + `engine-strict` + `allow: all`: o Dependabot pode não conseguir atualizar, e a correção do `tar` nunca chega sozinha | Baixa | Resolvido no código; confirmar o Dependabot |
| S3 | `playwright install --with-deps` descarrega sem pin nem hash e corre como root | Baixa | Parcial (`npm exec --no --`); risco aceite, issue de seguimento |
| S4 | O cookie `outsy_lang` é escrito antes de qualquer escolha e dura 365 dias | Baixa | Resolvido (sem cookie) |
| N1 | Os jobs `web` e `web-e2e` correm código do PR (árvore npm enorme) como root com o socket do Docker | Info | Aceite (herdado do `go`) |
| N2 | O digest da imagem Node não se atualiza sozinho | Info | Liga ao S1 da `0015` |
| N3 | `nuxt-security` traz dependências mortas com os módulos desligados | Info | Aceite |
| N4 | O HTML tem nonce e depende de cookie e de `Accept-Language`: não pode ser cacheado por proxies | Info | Para o #30 |
| N5 | Lacunas do e2e dos headers (nonce, COEP, ficheiros estáticos) | Info | Sugestão |
| N6 | `no-console` só olha para o código do projeto | Info | Aceite |

### S1: COEP, COOP e CSP só saem nos documentos; o worker do mapa vai ficar sem elas. Média (PR 4)

- **Prova:** `nuxt-security/dist/utils/headers.mjs:99-112` (só 7 headers se aplicam a "todos os recursos"; COEP, COOP, CORP e CSP não) e `plugins/70-securityHeaders.js` (`render:response`). `nuxt.config.ts:66` fixa `crossOriginEmbedderPolicy: 'require-corp'`. O plano 5.1 manda servir o worker do MapLibre como ficheiro nosso (`setWorkerUrl`).
- **Cenário:** no PR 4 o `new Worker('/map/...worker.js')` falha no browser porque o documento tem `require-corp` e a resposta do script do worker não traz COEP; o mapa fica em branco só no build (em dev a COEP não bloqueia nada que o dev server sirva da mesma forma, e o e2e do PR 1 não cria nenhum worker, por isso não o apanha). Se se "resolver" removendo a COEP às cegas, fica um worker que corre **sem CSP** (a política de um worker vindo de URL é a da sua própria resposta), sem `connect-src 'self'`.
- **Impacto hoje:** nenhum (não há worker nem mapa).
- **Correção (decidir já):** (1) a COEP não é precisa para nada do produto (ninguém usa `SharedArrayBuffer`): passar a `'credentialless'` ou removê-la, mantendo a COOP; **ou** (2) mantê-la e acrescentar `routeRules` para o caminho do worker (e dos `/_nuxt/**` se necessário) com `Cross-Origin-Embedder-Policy: require-corp` e uma `Content-Security-Policy: default-src 'none'; connect-src 'self'` próprios. Em qualquer caso, o Caddy (#30) tem de repetir o mesmo para tudo o que servir diretamente (`/tiles/*`, worker, glyphs). Se o build CSP deixar o `blob:` desnecessário, o worker por `blob:` herda a política do documento e o problema desaparece.
- **Como testar que ficou corrigido:** no e2e do PR 4, um teste que (a) espera que o mapa crie o worker (sem `securitypolicyviolation` nem `console.error`), (b) pede um intervalo de bytes a `/tiles/...` e recebe `206`, e (c) `request.get('/_nuxt/<ficheiro do worker>.js')` mostra os headers decididos. Já agora, para o PR 1: `curl.exe -sI http://127.0.0.1:3000/_nuxt/<qualquer .js>` (a seguir ao `npm run build` e `node .output/server/index.mjs`) para ver que o ficheiro estático **não** tem `cross-origin-embedder-policy`.

### S2: o `override` do `tar` é exato, e o Dependabot pode não conseguir trabalhar com `engine-strict`. Baixa

- **Prova:** `package.json:43-45` (`"tar": "8.1.7"`), `.npmrc:2` (`engine-strict=true`), `package.json:6-8` (`node` exato `26.13.1`), `dependabot.yml:31-47`, `README.md` (promessa de remover o override "quando o Nuxt deixar de depender do intervalo vulnerável").
- **Cenário 1:** saem o `tar@8.1.8` (com mais uma correção) e uma `minimatch` corrigida; o Dependabot propõe a atualização da `minimatch` no grupo `web-all`, mas **não mexe nos `overrides`**, por isso o `tar` fica em `8.1.7` para sempre e ninguém dá por isso, porque o `npm audit` só falha se houver uma alta **e** a versão fixada for a vulnerável.
- **Cenário 2:** o Dependabot corre o `npm` numa versão de Node diferente da 26.13.1; com `engine-strict=true` o `npm install` dele falha com `EBADENGINE` e os PRs de segurança **não aparecem**, sem erro visível no CI do repositório (só no separador "Dependabot" do GitHub). Não consigo confirmar daqui qual é o Node do updater do Dependabot.
- **Correção:** (a) trocar para um intervalo, `"tar": ">=8.1.7 <9"`, ou outra fórmula que o npm aceite, em vez do pin; (b) acrescentar à issue de manutenção do CI uma linha para remover o override quando a árvore deixar de precisar dele (um `npm ls tar` sem `invalid`); (c) na primeira semana depois do merge, abrir a lista de execuções do Dependabot (Insights, Dependency graph, Dependabot) e confirmar que o `npm` em `/apps/web` correu; se falhar por `EBADENGINE`, definir `.npmrc` sem `engine-strict` só para o Dependabot (por exemplo, `engine-strict` por variável de ambiente no CI) ou aceitar a falha e atualizar à mão.
- **Como testar que ficou corrigido:** `npm ls tar --prefix apps/web` mostra `8.1.7` e **nenhum** `invalid`; o Dependabot abre (ou diz que está tudo atualizado) para `/apps/web`.

### S3: `playwright install --with-deps` descarrega sem pin nem hash e corre como root. Baixa

- **Prova:** `ci.yml:141-142`. O Playwright instala o Chromium da revisão que o `@playwright/test@1.66.0` fixa (`browsers.json`), mas a integridade que há é só o TLS do CDN, sem hash no lockfile; o `--with-deps` corre `apt-get update && apt-get install` como root, com os pacotes e as versões que o espelho do Debian tiver nesse dia. O Chromium corre como root, por isso o Playwright desliga o sandbox (é o comportamento por defeito).
- **Cenário:** um CDN ou um espelho comprometido serve um binário diferente; o código corre como root no container do job, com o socket do Docker (N1) e no mesmo passo que corre o servidor Nuxt. O risco é o do próprio runner descartável, sem segredos, daí Baixa. O Chromium só navega para o nosso servidor (o e2e falha com qualquer pedido para fora).
- **Correção:** aceitar e documentar, ou, mais tarde, construir uma imagem própria com o Playwright e as libs fixados por digest (já referido no plano 11 como alternativa à imagem oficial, que não serve por causa do Node). Um endurecimento barato agora: `npm exec --no -- playwright install --with-deps chromium` em vez de `npx` (se o binário local faltar, falha em vez de ir buscar um pacote ao registo).
- **Como testar:** o passo continua verde com `npm exec --no --`.

### S4: o cookie `outsy_lang` é escrito antes de o utilizador escolher e dura 365 dias. Baixa

- **Prova:** `shell.spec.ts:39-49` (um `goto('/')` sem interação deixa o cookie), `@nuxtjs/i18n` `server/plugin.js:34,100` (o servidor escreve-o no redirect) e `context.js:32` (365 dias).
- **Cenário:** não é uma fuga (o valor é só `en` ou `pt`). É de conformidade: um cookie de preferência de língua é normalmente dispensado de consentimento **quando o utilizador o escolhe**; escrito automaticamente a todos os visitantes na primeira visita, fica numa zona cinzenta do ePrivacy (a Lei das Comunicações Eletrónicas em Portugal). O `produto.md` §13 promete privacidade, e esta é uma promessa barata de cumprir.
- **Correção:** (a) manter o cookie e escrevê-lo só no clique do seletor (o e2e passaria a esperar `[]` na primeira visita), ou (b) mantê-lo como está e declará-lo na política de privacidade como cookie funcional, de língua, 1 ano, sem dados pessoais. Pode decidir-se quando houver a página de privacidade; não bloqueia.
- **Como testar:** com a opção (a), o e2e "nothing is stored" espera só `session:vue-router:scroll` na primeira visita e o cookie depois do clique em EN/PT.

### N1: o código do PR corre como root com o socket do Docker. Info

- **Prova:** `ci.yml:87-88,92,128`, `ci.yml:23-32` (explicação do `go`).
- **Cenário:** um PR (de um colaborador ou uma dependência npm comprometida que passe o lockfile) executa JS arbitrário no `npm run ci` e nos testes, e esse JS é root com acesso ao Docker do runner, ou seja, root na VM. A VM é do GitHub e é descartada, e o job não tem segredos nem token de escrita, por isso o dano é o de gastar minutos e ver o `GITHUB_TOKEN` de leitura. Idêntico ao job `go`; com npm a árvore de código executado é muito maior (893 pacotes). **Nunca passar estes jobs para um runner self-hosted** (o aviso do `go` aplica-se aqui também, e vale a pena repeti-lo no comentário dos jobs `web`).
- **Sugestão:** nenhuma ação. Se algum dia o repositório aceitar PRs de forks sem aprovação manual, manter "Require approval for all outside collaborators" nas definições das Actions.

### N2: o digest da imagem Node não se atualiza. Info

- **Prova:** `ci.yml:82-88,92,128` (bump à mão, "tag AND digest together").
- **Sugestão:** juntar a imagem Node à issue do CI que já está prevista (S1 da `0015`) e ao checklist do #30: "digests da última semana", e um check que compare a tag da imagem com o `.nvmrc` e com `engines.node` (hoje só o `engine-strict` do `npm ci` apanha o desencontro).

### N3: dependências do `nuxt-security` com os módulos desligados. Info

- **Prova:** `package-lock.json:9833-9852` (`nuxt-csurf`, `xss`, `basic-auth`, `unplugin-remove`, `radix3`, `lru-cache`).
- **Impacto:** nenhum em execução. Se o David quiser a árvore mais pequena, a alternativa é escrever um plugin Nitro com nonce e CSP à mão (200 linhas, mais frágil quando o Nuxt mudar). Recomendo manter o módulo e acompanhar os avisos dele.

### N4: HTML com nonce, cookie e `Accept-Language`: nunca em cache partilhada. Info (checklist do #30)

- **Prova:** `plugins/40-cspSsrNonce.js` (o nonce é por pedido), `server/plugin.js:100` (o redirect de `/` depende do cookie e do `Accept-Language`).
- **Cenário:** o Caddy ou um CDN guarda o HTML de `/`: todos os utilizadores recebem o mesmo nonce (a CSP deixa de proteger) ou o mesmo redirect de língua. Hoje não há cache nenhuma.
- **Sugestão:** no #30, `Cache-Control: no-store` (ou `private`) nas respostas HTML e `Vary: Cookie, Accept-Language` no redirect, sem `cache` no Caddy para o HTML.

### N5: lacunas do e2e dos headers. Info

- **Prova:** `shell.spec.ts:81-106`.
- **O que falta:** (a) o `script-src` contém `'strict-dynamic'` e um `nonce-...`, e o nonce **muda** entre dois pedidos (hoje `not.toContain('unsafe-inline')` passa mesmo que o nonce desaparecesse, ficando só `'self'`, que quebraria o JS e seria apanhado pelo guard, mas por acaso); (b) o `cross-origin-embedder-policy` (o S1 pede o contrato para os estáticos); (c) uma página de erro 404 também leva a CSP (o `render:response` cobre-a, mas não há teste); (d) `style-src-attr` não é necessário: se aparecer um `style="..."` no SSR, o guard apanha-o como violação.
- **Como testar:** `request.get('/')` duas vezes e comparar o nonce.

### N6: o `no-console` só olha para o código do projeto. Info

- **Prova:** `eslint.config.mjs:14`, `nuxt.config.ts:44` (`removeLoggers: false`).
- **Impacto:** uma dependência que faça `console.log` do que recebe não é apanhada. Hoje não há nenhuma chamada à API. Para o PR 2, o teste e2e já falha com `console.error`/`warning`, mas não com `console.log`: vale a pena um teste de que **nenhuma** mensagem de `console` (de qualquer tipo) aparece com a lista de sítios carregada.

## O que não verifiquei

- **Build e execução:** não corri `npm ci`, `npm run ci`, o build nem o servidor, nem `curl` aos headers reais. Li o código do `nuxt-security` e do `@nuxtjs/i18n` para saber o que **devia** sair; o que sai de facto é o que o e2e verifica em CI. Pedido para o David: depois do `npm run build` e de `node .output/server/index.mjs`, `curl.exe -sI http://127.0.0.1:3000/` e `curl.exe -sI http://127.0.0.1:3000/_nuxt/<um .js>` e comparar com esta revisão.
- **`gitleaks`, `osv-scanner`, `trivy`:** não estão instalados no ambiente do revisor. Corri só `npm audit` e `npm audit signatures`.
- **Registo:** não confirmei o digest da imagem `node` nem a existência e o histórico de mantenedores dos pacotes (sem `npm view`). A afirmação do README sobre o advisory alto do `tar` 7.x também não (S2). Os digests dos dois jobs são iguais entre si.
- **Redirect de língua com caminhos como `//dominio.exemplo`:** não testei se o `@nuxtjs/i18n` o trata como caminho local. Teste de um minuto: `curl.exe -sI -H "Accept-Language: pt-PT" "http://127.0.0.1:3000//example.org"` não deve devolver `Location: //example.org`.
- **Comportamento do Chromium com COEP e workers** (S1): conclusão pela especificação e pelo código do módulo, não por teste. O PR 4 confirma.
- **Dependabot:** não consigo ver qual é a versão do Node do updater (S2).
- **Não lido:** `tsconfig.json`, `tests/unit/check-bundle.test.ts`, `pt-PT.json` (só a estrutura é verificada pelo teste de chaves iguais), `infra/.env` e `.env.example` (segredos para o hook), `docs/produto.md`.
