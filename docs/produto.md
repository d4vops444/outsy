# Outsy: documento de produto

> **Outsy** é o nome escolhido a 29 nov 2026 (falta verificar marca e domínio) (ver [Perguntas em aberto](#18-perguntas-em-aberto)).
> v0.4 · 29 nov 2026 · David + Claude · como começar a desenvolver: [`GUIA-ARRANQUE.md`](GUIA-ARRANQUE.md)
> Este projeto é a marca do David. Tudo o que está aqui pode ser criticado, por ambos.

---

## Índice

1. [Em uma frase](#1-em-uma-frase)
2. [O problema](#2-o-problema)
3. [Para quem](#3-para-quem)
4. [O que nos distingue (e o que não)](#4-o-que-nos-distingue-e-o-que-não)
5. [Como fundimos as ideias do Gemini](#5-como-fundimos-as-ideias-do-gemini)
6. [Duas caras: PC para planear, telemóvel para viver](#6-duas-caras-pc-para-planear-telemóvel-para-viver)
7. [Funcionalidades](#7-funcionalidades)
8. [Como funciona um plano por dentro](#8-como-funciona-um-plano-por-dentro)
9. [A cara: identidade visual](#9-a-cara-identidade-visual)
10. [Stack e arquitetura](#10-stack-e-arquitetura)
11. [Regras de desenvolvimento](#11-regras-de-desenvolvimento)
12. [Fontes de dados e licenças](#12-fontes-de-dados-e-licenças)
13. [Modelo de negócio e planos de preço](#13-modelo-de-negócio-e-planos-de-preço)
14. [Marketing (futuro)](#14-marketing-futuro)
15. [Roadmap](#15-roadmap)
16. [Skills e ferramentas: como usar](#16-skills-e-ferramentas-como-usar)
17. [Riscos](#17-riscos)
18. [Perguntas em aberto](#18-perguntas-em-aberto)
19. [Fontes](#19-fontes)

---

## 1. Em uma frase

As outras apps perguntam **"para onde vais?"**. A Outsy pergunta **"quando estás livre, até onde vais e quanto queres gastar?"** e devolve planos concretos, que podem ir de um sábado à tarde a 30 minutos de casa até uma semana de férias algures entre janeiro e maio.

O motor é um só, com três níveis de zoom:

| Zoom | Pergunta | Exemplo |
|---|---|---|
| **Fim de semana** (MVP) | "O que faço este sábado perto de mim?" | "3 planos a menos de 40 min de Braga, com sol de manhã e chuva à tarde" |
| **Pontes** | "Como aproveito os feriados?" | "Até maio tens 4 pontes. Com 3 dias de férias ficas com 11 dias seguidos" |
| **Viagens** | "Qual é a melhor altura e o melhor sítio para mim?" | "Entre janeiro e maio, até 600 €, com calor: a melhor janela é 14 a 18 de abril" |

---

## 2. O problema

- **O fim de semana chega e ninguém sabe o que há por perto**, por isso acaba-se por não fazer nada. A informação está espalhada por agendas de câmaras, NiT, Sábado GPS, Instagram e grupos de Facebook.
- **Toda a gente faz contas às pontes todos os anos.** Os jornais publicam "13 dias de férias = 44 de descanso" e o Público dá um calendário em Excel, mas ninguém liga isso a *o que fazer nesses dias*.
- **As apps de viagens começam pelo destino.** O Kayak diz qual é o melhor mês para ir a um sítio e o Google Flights mostra os preços num intervalo de datas. Nenhuma parte dos *teus* dias livres e do orçamento total (não só o voo), nem diz o que fazer quando lá chegas.
- **Decidir em grupo no WhatsApp nunca acaba.**
- **Uma app de viagens abre-se 2 ou 3 vezes por ano.** Um planeador de fim de semana é usado todas as semanas, e é isso que mantém a app viva até chegarem as viagens.

---

## 3. Para quem

> Hipótese a validar: o utilizador zero é o David.

- **Principal:** 20 a 35 anos, vive no Norte, tem carro ou usa transportes, sai a dois ou com amigos, tem orçamento controlado e gosta de ar livre, comida e um ou outro evento.
- **Secundário (Fase 2 em diante):** grupos de amigos a planear pontes, e casais a planear viagens.
- **Nichos que trazem comunidade:** pesca, skate, patins, trilhos e corrida. Entram como categorias de atividade, não como apps separadas.

---

## 4. O que nos distingue (e o que não)

| Diferencial | Porque é real |
|---|---|
| **Começar pelo tempo** (janela livre → planos) | Kayak e Google partem do destino ou de um voo; nós partimos do calendário da pessoa |
| **Três zooms no mesmo motor** | Uso semanal (fim de semana) que alimenta o uso raro (viagens) |
| **Local a sério** | PT-PT, feriados municipais, festas da terrinha, praias fluviais, trilhos PR/GR. As apps de "weekend ideas" com IA que existem são americanas e em inglês |
| **Planos fechados e verificados** | 2 ou 3 planos em vez de listas infinitas. A IA só escolhe entre sítios reais que estão na nossa base de dados |
| **Planear no PC, viver no telemóvel** | Secretária para planear e bolso para executar, com modo offline |

**Não é diferencial** (é o mínimo): grupos e votação, mapa, "ter IA". Há dezenas de apps de viagens em grupo (Troupe, TRIPTI, TripSquad, Travote, o Trip Huddle do Kayak), e o Mindtrip tem 11 milhões de pontos de interesse e reserva de voos no chat. Não competimos aí de frente.

**Concorrente português direto: Journeymap.** Planeia viagens em Portugal continental e ilhas com algoritmos de otimização próprios, que verificam horários e ordenam as paragens para gastar menos tempo em deslocações. Custa 4,99 €/mês ou 35,99 €/ano. Isto confirma que há procura, mas também mostra que o **itinerário de viagem dentro de Portugal, sozinho, não nos distingue**. O que nos separa: começar pelo tempo livre, uso semanal (fim de semana), eventos, pontes e grupos. Temos de experimentar a app antes da Fase 1.

**Também a seguir:** a LetPlan, que transforma janelas de tempo vazias (45 minutos ou um sábado inteiro) em itinerários e é o concorrente mais próximo da ideia de "começar pelo tempo", e a Sparetime, que mostra as tuas janelas livres mas não sugere planos. Conclusão: o conceito existe, o que nos distingue é ser local (Portugal), as pontes, os eventos e os grupos.

**Analgésico ou vitamina?** "O que faço este fim de semana" é uma **vitamina**: melhora a vida, mas ninguém paga para a resolver. Os **analgésicos** são decidir em grupo (o caos do WhatsApp) e acertar a janela e o orçamento de uma viagem (tempo e dinheiro perdidos). Por isso o fim de semana é grátis e serve para trazer pessoas e mantê-las a usar a app, e o que se paga (Pro) são os analgésicos: grupos maiores, viagens por janela e alertas.

---

## 5. Como fundimos as ideias do Gemini

O Gemini propôs três opções (A, B, C). Aproveitamos o que encaixa num só produto e cortamos o que não aguenta a realidade:

| Ideia | Fica? | Como entra, ou porque não |
|---|---|---|
| **A**: viagens por janela + fim de semana num raio | ✅ Sim | É a base do produto (os três zooms) |
| **A**: votação "estilo Tinder" para o grupo | ✅ Sim | É a forma de votar nos grupos (Fase 2), com swipe no telemóvel |
| **A**: publicar roteiros testados para outros copiarem | ⏳ Fase 3 | Precisa de moderação e de utilizadores suficientes; no início seria um feed vazio |
| **B**: radar de eventos locais | ✅ Sim | É o motor de eventos, mas **só com fontes abertas, APIs, RSS e curadoria**. Fazer scraping de Instagram e Facebook viola os termos de uso e parte a toda a hora |
| **B**: grupos abertos ("malta do Porto que vai ao concerto X") | ❌ Não, por agora | Juntar desconhecidos obriga a moderação e traz riscos de segurança (incluindo menores). Só grupos fechados, por convite |
| **B**: "restaurantes bem avaliados" | ⚠️ Parcial | Não há fonte gratuita de avaliações (o Google Places é pago e tem regras apertadas). Usamos OSM, curadoria e o feedback dos nossos utilizadores |
| **C**: alertas em linguagem natural | ✅ Sim, limitado | Entra como **Alertas** (Fase 2), mas só sobre dados que conseguimos ter: eventos, meteorologia e voos. Preços de alojamento (Airbnb, Booking) não têm API aberta e ficam de fora |
| "Resumir reviews de locais" com IA | ❌ Não | Não temos as reviews |
| WebSockets para votação ao vivo | 🔄 Trocado | SSE (Server-Sent Events) chega e é mais simples |
| Mapbox ou Leaflet | 🔄 Trocado | **MapLibre + PMTiles**: sem custo por pedido, sem dependência de fornecedor e funciona offline |

---

## 6. Duas caras: PC para planear, telemóvel para viver

|  | 🖥️ PC: "mesa de planeamento" | 📱 Telemóvel: "no bolso" |
|---|---|---|
| **Quando** | Antes: durante a semana, à noite | Durante: no sábado, na viagem |
| **Layout** | Mapa grande e linha do tempo lado a lado; comparar 2 ou 3 planos | Uma coluna, com a vista "Agora / A seguir" |
| **Interação** | Arrastar paragens, editar, atalhos de teclado | Uma mão, botões grandes, swipe para votar |
| **Rede** | Sempre online | **Offline primeiro**: plano, mapa da zona e notas guardados no telemóvel |
| **Saída** | Partilhar o link com o grupo | Botão "Ir" que abre o Google Maps, o Apple Maps ou o Waze |

**Regras:**
- Uma só base de código (Nuxt responsivo), sem nada exclusivo de um dos lados. O que muda é a disposição, não as funcionalidades.
- O que editas no PC aparece no telemóvel e vice-versa.
- O offline funciona com um service worker e um recorte do mapa (PMTiles) só da região do plano.
- Desenhar primeiro o telemóvel, que é o caso mais apertado, e depois expandir para o PC.

---

## 7. Funcionalidades

**Legenda:** MVP = Fase 1 · F2 = Fase 2 · F3 = Fase 3 · 🖥️ brilha no PC · 📱 brilha no telemóvel · ⚖️ ambos

### Fase 1: "Este fim de semana" (MVP)

| # | Funcionalidade | O que faz | Onde | Base técnica |
|---|---|---|---|---|
| 1 | Perfil de gostos | Escolhes o que curtes (natureza, comida, cultura, concertos, pesca, skate, patins, trilhos), com quem vais, carro ou transportes, e o orçamento | ⚖️ | Postgres |
| 2 | Partida e alcance | Ponto de partida e raio em km; mais tarde, tempo de viagem real ("até 45 min de carro") | ⚖️ | PostGIS; Valhalla (isócronas) na v1.1 |
| 3 | Catálogo de sítios | Trilhos, praias fluviais, miradouros, skateparks, zonas de pesca, parques, museus e restaurantes | ⚖️ | OSM (extrato de Portugal) + curadoria |
| 4 | Agenda de eventos | Concertos, feiras, festas e mercados num calendário único | ⚖️ | APIs e RSS abertos + agendas municipais + curadoria |
| 5 | Meteo do fim de semana | Previsão por sítio; marca o que é "só com sol" | ⚖️ | Open-Meteo |
| 6 | Gerador de planos | 2 ou 3 planos com linha do tempo (manhã, almoço, tarde, noite) e o **porquê** de cada escolha | 🖥️ | Go (pontuação) + Python/Claude (montagem) + validação em Go |
| 7 | Plano B se chover | Cada plano traz uma alternativa coberta | ⚖️ | Mesmo motor |
| 8 | Mapa do plano | Percurso ordenado, com os tempos entre paragens | ⚖️ | MapLibre + PMTiles + Valhalla |
| 9 | Editar o plano | Trocar, remover e reordenar paragens | 🖥️ | Nuxt |
| 10 | Guardar e partilhar | Link só de leitura, revogável e com validade | ⚖️ | Token aleatório de 128 bits |
| 11 | Modo "no bolso" | Vista Agora/A seguir, botão para abrir a navegação, plano offline | 📱 | PWA + service worker |
| 12 | Feedback | "Fui / gostei / não era isto", para afinar as sugestões | 📱 | Postgres → pontuação |
| 13 | Conta | Login sem password (link mágico + passkeys) | ⚖️ | A decidir (pergunta em aberto 4) |

### Fase 2: "Pontes e grupos"

| # | Funcionalidade | O que faz | Onde | Base técnica |
|---|---|---|---|---|
| 14 | Calendário de pontes | Junta feriados nacionais e municipais com os teus dias de férias e mostra as janelas ("com 3 dias de férias fazes 11 seguidos") | 🖥️ | Tabela de feriados + algoritmo em Go |
| 15 | Planos de 2 a 4 dias | Fins de semana prolongados mais longe, com o alojamento por link | ⚖️ | Mesmo motor + afiliados |
| 16 | Grupos fechados | Sala por convite; os amigos votam **sem criar conta** | ⚖️ | Token de convite |
| 17 | Votação com swipe | "Sim / não" em cada atividade; o plano ajusta-se aos votos | 📱 | SSE |
| 18 | Alertas | "Avisa-me quando houver um concerto de X a menos de 100 km", escrito em português normal | ⚖️ | Claude → regra estruturada; workers verificam |
| 19 | Notificações | Alertas e mudanças de meteo no dia do plano | 📱 | Web Push |
| 20 | App instalável | "Adicionar ao ecrã principal" | 📱 | PWA |

### Fase 3: "Viagens por janela"

| # | Funcionalidade | O que faz | Onde | Base técnica |
|---|---|---|---|---|
| 21 | Motor de janela | Recebe um intervalo de datas, o orçamento total e o clima que queres, e devolve um ranking de semanas e destinos | 🖥️ | Travelpayouts (preços) + normais climáticas + feriados |
| 22 | Itinerário de vários dias | Mapa por dia, onde comer e tempos de deslocação | ⚖️ | Mesmo motor, várias regiões |
| 23 | Alertas de preço de voos | Avisa quando a janela escolhida fica mais barata | 📱 | Travelpayouts |
| 24 | Modo viagem offline completo | Mapas e plano de todos os dias, sem rede | 📱 | PMTiles por destino |
| 25 | Roteiros públicos | Publicar um plano testado para outros copiarem | ⚖️ | Moderação |
| 26 | App na Play Store | Mesmo código, empacotado como app | 📱 | Capacitor |

### Fora, por agora (decidido)

- Grupos abertos com desconhecidos
- Scraping de redes sociais
- Avaliações de restaurantes de terceiros
- Preços de alojamento
- Chat como ecrã principal (a IA trabalha por trás e não é a interface)
- Dividir despesas (o Splitwise já faz isso bem)

---

## 8. Como funciona um plano por dentro

```mermaid
flowchart TD
    A["Pedido: onde, quando, raio, gostos, com quem, orçamento"] --> B["Candidatos: PostGIS por raio ou tempo de viagem, horários de abertura, meteo"]
    B --> C["Pontuação em Go: gostos, distância, meteo, novidade, variedade"]
    C --> D["Montagem em Python com Claude: escolhe e ordena só entre os candidatos e explica o porquê"]
    D --> E["Validação em Go: os IDs existem, os horários batem, os tempos de viagem são possíveis"]
    E -->|falha| D
    E --> F["2 ou 3 planos, cada um com plano B se chover"]
```

**Princípios:**
- **A IA nunca inventa sítios.** Recebe uma lista de candidatos (com IDs) e devolve JSON. Se aparecer um ID que não estava na lista, o plano é rejeitado.
- **Um plano tem de ser possível de fazer:** horários, deslocações e meteo têm de bater certo. Se a IA falhar duas vezes, usamos um plano montado só pelas regras (determinístico).
- **Pontuação simples primeiro:** pesos explícitos (gosto, proximidade, meteo, novidade, variedade, curadoria). Machine learning só quando houver feedback suficiente para isso.
- **Variedade obrigatória:** nada de 3 museus seguidos, nem do mesmo restaurante duas semanas seguidas.
- **Explicação sempre:** cada paragem tem uma linha a dizer porque está lá ("Porque gostas de trilhos e só chove depois das 16h").

---

## 9. A cara: identidade visual

> Proposta para criticar. A decisão fecha-se com moodboard + skill frontend-design + a tua crítica.

### Direção: "caderno de campo"

Um guia de bolso e um mapa de papel, não um dashboard.

- **Referência local sem cliché:** em vez do azulejo, usamos as **marcas dos trilhos pedestres** (PR em amarelo e vermelho, GR em branco e vermelho). Funciona porque cada plano é um percurso. As duas riscas aparecem **só no pin de paragem do mapa**; não servem de divisor nem de decoração.
- **O plano como bilhete:** cada plano é um cartão tipo bilhete de comboio ou folha de roteiro, com as horas à esquerda em letra mono e uma linha do tempo vertical.
- **Mapa:** fundo dessaturado, cor de papel; só o nosso percurso tem cor.

### Paleta: lobo-ibérico (proposta, contraste medido)

Inspirada no lobo: os olhos âmbar, a pelagem fulva e cinzenta, o focinho escuro, a neve e o mato do Gerês.

| Nome | Hex | Uso | Contraste (WCAG) |
|---|---|---|---|
| Neve | `#F6F3EE` | Fundo (modo claro) | — |
| Carvão | `#1A1817` | Texto principal; fundo do modo escuro | 16,0 : 1 sobre neve ✅ |
| Granito | `#57524C` | Texto secundário | 6,98 : 1 sobre neve ✅ (AA; não chega a AAA) |
| Âmbar | `#F5A623` | Cor principal (botões, seleção). **Só com texto Carvão por cima; nunca como texto sobre fundo claro. Seleção e foco nunca só pela cor: contorno Carvão** | carvão sobre âmbar: 8,7 : 1 ✅ · âmbar sobre neve: 1,8 : 1 ❌ · granito sobre âmbar: 3,8 : 1 ❌ |
| Fulvo | `#8A5226` | Destaques | 5,7 : 1 sobre neve ✅ |
| Musgo | `#2F6B4F` | Natureza no mapa, estados "ok" (sempre com ícone ou texto, nunca só pela cor) | 5,7 : 1 sobre neve ✅ |

**Modo escuro (fundo Carvão):** Neve como texto (16,0 : 1 ✅) e Âmbar como texto ou acento (8,7 : 1 ✅). Fulvo (2,8 : 1), Musgo (2,8 : 1) e Granito (2,3 : 1) **falham** sobre Carvão e precisam de variantes mais claras (ver secção 18).

### Tipografia (proposta, todas gratuitas)

- **Títulos:** Newsreader, uma serifa editorial com personalidade
- **Texto:** Atkinson Hyperlegible, desenhada para ser legível, o que conta ao sol no telemóvel
- **Dados:** IBM Plex Mono para horas, km, € e graus, sempre alinhados

### Tom de escrita

PT-PT, a tratar por tu, frases curtas e humor seco. Exemplos:
- "Sábado livre? Tens 3 planos a menos de 40 minutos."
- "Vai chover às 15h. Trocámos o miradouro pelo museu."
- Ecrã vazio: "Ainda nada por aqui. Ou é sossego, ou ainda não chegámos a esta zona."

### Proibido (anti "cara de IA")

- Gradientes roxos ou azuis e glassmorphism
- Emojis a fazer de ícones
- Hero centrado com 3 cartões por baixo
- Tudo em cartões arredondados com sombra
- Inter em tudo
- Badges do tipo "✨ IA" ou "Gerado por IA"
- Chat como ecrã principal
- Ilustrações 3D genéricas e fotos de banco de imagens

**A IA é invisível:** não há etiquetas de IA; há um "porquê" em cada escolha.

### Mascote: o lobo-ibérico (escolhido a 29 nov 2026)

- **Do Norte:** vive no Gerês e em Montesinho, por isso dá identidade ibérica a uma app em inglês.
- **Explorador:** percorre dezenas de km e conhece o território todo, que é o que a app faz por ti.
- **Anda em alcateia:** encaixa nos planos de grupo ("chama a alcateia").
- **Ícone:** a silhueta da cabeça com as orelhas lê-se bem em tamanho pequeno.
- **Tom:** curioso e simpático, nunca agressivo; nada de lobo mau.
- **Onde aparece:** estados vazios, onboarding, carregamentos e o conteúdo semanal ("o Outsy encontrou 3 planos para este sábado"). **Nunca** como um chat a falar contigo.
- **Nome da mascote:** por decidir.

### Processo

1. Moodboard (referências: guias de bolso, mapas militares e topográficos, bilhetes da CP, sinalética de trilhos)
2. Duas direções feitas com a skill frontend-design
3. Criticamos as duas e fechamos uma
4. Criamos a skill **design system da marca** (secção 16)

---

## 10. Stack e arquitetura

| Camada | Tecnologia | Porquê |
|---|---|---|
| **Frontend** | Nuxt (Vue) + TypeScript + Tailwind v4 | SSR nas páginas públicas (SEO) e SPA na app; um código para PC e telemóvel |
| **PWA** | `@vite-pwa/nuxt` + service worker | Instalável e offline |
| **Mapa** | MapLibre GL JS + PMTiles | Open source, sem custo por pedido, funciona offline. **Carrega só quando é preciso (lazy)** |
| **API** | Go (routing da stdlib ou chi) + pgx + sqlc | SQL tipado sem ORM; rápido; binário único |
| **Contrato** | OpenAPI (`api/openapi.yaml`) | Gera o cliente TypeScript para o Nuxt; o contrato é a fonte de verdade |
| **Workers** | Go + River (fila de jobs em Postgres) | Ingestão OSM, eventos e meteo e jobs agendados, **sem precisar de Redis** |
| **Base de dados** | PostgreSQL + PostGIS | Coração da app: consultas por raio, percurso e tempo de viagem (índices GiST) |
| **Migrações** | goose ou golang-migrate | SQL versionado |
| **IA** | Python + FastAPI + Pydantic + Claude API | Montar planos e interpretar alertas. Modelo pequeno para classificar eventos e modelo médio para montar planos. **Sem acesso à BD:** só recebe candidatos da API Go (privilégio mínimo) |
| **Rotas** | Valhalla em Docker, com o extrato de Portugal | Rotas e isócronas ("até 45 min"), self-hosted |
| **Local** | Docker Compose | Um comando levanta tudo |
| **CI** | GitHub Actions | Testes, lint e segurança em cada PR |
| **Produção** (mais tarde) | 1 VPS + Docker Compose + Caddy (HTTPS automático) + Cloudflare à frente | Simples, barato e chega para muito tempo. Backups diários do Postgres |
| **Mobile nativo** (F3) | Capacitor | Play Store sem reescrever |

> **Desenvolvimento com agentes:** o código é feito por 7 subagentes do Claude Code, cada um com acesso só à sua área (need-to-know), controlado por um hook. Os detalhes estão no `CLAUDE.md` e na secção 5 do `GUIA-ARRANQUE.md`.

> **Kubernetes:** não é preciso para o produto. Se quiseres aprender, fazemos um ramo de infraestrutura à parte (k3s) que não atrasa nada.

### Arquitetura

```mermaid
flowchart LR
    W["Nuxt PWA<br/>PC + telemóvel"] -->|"HTTPS + OpenAPI"| API["Go API"]
    W --> T["PMTiles<br/>mapa de Portugal"]
    API --> DB[("PostgreSQL + PostGIS")]
    API --> V["Valhalla<br/>rotas e isócronas"]
    API -->|"rede interna"| AI["Python IA<br/>FastAPI"]
    AI --> LLM["Claude API"]
    WK["Go workers<br/>River"] --> DB
    WK --> SRC["Fontes abertas<br/>OSM, Open-Meteo, agendas"]
```

### Estrutura do repositório (monorepo)

```
outsy/
├── apps/web/              # Nuxt: PC + telemóvel
├── backend/               # Go (um módulo)
│   ├── cmd/api/           #   binário da API HTTP
│   ├── cmd/worker/        #   binário dos workers
│   └── internal/          #   domínio, storage, planner, http
├── services/ai/           # Python: montagem de planos e alertas
├── db/migrations/         # SQL versionado
├── api/openapi.yaml       # contrato web ↔ API
├── infra/                 # docker-compose, Caddy, Valhalla, tiles
├── docs/
│   ├── produto.md         # este documento
│   ├── design.md          # identidade (secção 9, em detalhe)
│   ├── adr/               # decisões de arquitetura
│   └── security/          # threat model + relatórios de auditoria
└── CLAUDE.md              # regras para o Claude Code (secção 16)
```

---

## 11. Regras de desenvolvimento

### 🔒 Segurança (desde o dia 1)

**Checklists de base:** OWASP ASVS nível 2 para a API e OWASP Top 10 for LLM Applications para a IA. Um threat model curto em `docs/security/threat-model.md`, revisto a cada fase.

1. **Não confiar em nenhum input.** Validar à entrada da API (Go: structs + validação; Python: Pydantic). A validação no Nuxt é só para a experiência do utilizador, nunca a validação a sério.
2. **SQL só parametrizado** (sqlc). Zero SQL montado por concatenação.
3. **Autorização em todos os endpoints:** verificar sempre que o recurso pertence a quem o pede. O IDOR é o risco nº 1 numa app de planos partilháveis.
4. **Links de partilha:** token aleatório de 128 bits, só leitura por defeito, revogável e com validade.
5. **Sessões:** cookie `HttpOnly` + `Secure` + `SameSite=Lax`, proteção CSRF, login sem password e rate limit no login.
6. **A localização é um dado sensível:** guardar só o necessário (a "casa" com coordenadas arredondadas), **nunca em logs nem em URLs**. RGPD: exportar e apagar a conta num clique, com consentimento explícito.
7. **IA e prompt injection:** as descrições de eventos e sítios vêm de fora e não são confiáveis, por isso vão para o modelo como *dados*, nunca como *instruções*. O modelo não tem ferramentas que escrevam, o output é validado contra JSON Schema, há limites de pedidos e de custo por utilizador, e não se enviam dados pessoais desnecessários.
8. **Pedidos a URLs externas nos workers:** lista de domínios permitidos (contra SSRF), timeouts e limite de tamanho das respostas.
9. **Headers:** CSP restrita, HSTS, CORS só para o nosso domínio.
10. **Segredos:** nunca no repositório; só um `.env.example`. `gitleaks` no pre-commit e no CI.
11. **Dependências:** versões fixas, Renovate ou Dependabot, e `govulncheck`, `pip-audit` e `osv-scanner` no CI.
12. **Containers:** imagens mínimas (distroless), utilizador não-root, sistema de ficheiros só de leitura e scan com Trivy.
13. **Auditoria com a skill da Cloudflare no fim de cada fase.** Nada vai para produção com findings `confirmed` de severidade alta por resolver.

### ⚡ Rapidez (medida, não "achada")

| Métrica | Orçamento |
|---|---|
| LCP no telemóvel (4G, Android médio) | < 2,5 s |
| JS inicial **sem o mapa** | < 150 KB comprimido |
| API, leituras (p95) | < 200 ms |
| Gerar plano | < 5 s, com esqueleto e resultados a aparecer à medida (streaming) |
| Custo de IA por plano | Medido e com limite máximo definido |

- **O trabalho pesado fica fora do pedido:** a ingestão, a classificação de eventos e o enriquecimento correm nos workers. O pedido do utilizador só consulta e monta.
- **Cache:** candidatos por região e fim de semana, e respostas da IA para pedidos iguais.
- **PostGIS:** índices GiST, `EXPLAIN ANALYZE` nas queries mais usadas, nada de N+1.
- **Mapa e imagens:** vector tiles; imagens em AVIF/WebP no tamanho certo, com lazy loading.
- **IA:** modelo pequeno onde ele chega; o modelo maior fica só para a montagem.

### 🧱 Qualidade e forma de trabalhar

- **Começar simples:** 3 serviços (web, Go, Python) e o Postgres para quase tudo. Nada de microserviços, Kafka ou Kubernetes sem uma razão medida.
- **Trunk-based:** branches curtas, PRs pequenos, Conventional Commits.
- **ADR** (1 página: contexto, decisão, alternativas) para cada decisão importante.
- **Testes:**
  - Unitários em Go (table tests) e em Python
  - Integração com Postgres + PostGIS reais (testcontainers)
  - E2E com Playwright nos fluxos principais: gerar plano, partilhar, modo offline. Correm em PC **e** em viewport de telemóvel
  - **Evals da IA:** conjunto fixo de pedidos com os resultados esperados, a correr no CI. Um prompt alterado tem de passar nos evals
- **Acessibilidade:** WCAG 2.2 AA, contraste (cuidado com o âmbar), navegação por teclado no PC, alvos de toque com pelo menos 44 px no telemóvel.
- **Observabilidade:** logs estruturados (`slog`), métricas e traces com OpenTelemetry, erros com contexto mas sem dados pessoais.
- **Definição de "feito":** testes, lint e checks de segurança verdes, funciona no PC e no telemóvel, documentação e ADR atualizados.
- **Na dúvida sobre como algo deve funcionar: perguntar, não assumir.** Se ninguém souber, vai para as perguntas em aberto.

---

## 12. Fontes de dados e licenças

| Fonte | Para quê | Licença / condições | Atenção |
|---|---|---|---|
| OpenStreetMap (extrato de Portugal) | Sítios, trilhos, restaurantes, mapa | ODbL: atribuição + share-alike na base de dados derivada | Manter os dados OSM separados dos nossos (feedback, curadoria) e confirmar as obrigações antes de lançar |
| Open-Meteo | Previsão e clima histórico | Dados em CC BY 4.0; **API grátis só para uso não comercial** (< 10 000 pedidos/dia) | Ao monetizar: plano pago (o histórico exige o Professional) ou self-host (o servidor é open source) |
| Agenda Cultural de Lisboa | Eventos de Lisboa | CC BY 4.0, com API | Só cobre Lisboa |
| NoCartaz | Eventos culturais em todo o país | Open data, com RSS | Confirmar os termos com o criador |
| Agendas municipais do Norte | Eventos | Varia | Fazer o levantamento uma a uma (pergunta 5) |
| Feriados | Nacionais e municipais | Dados públicos | Os municipais variam por concelho |
| Travelpayouts (Aviasales Data API) | Preços de voos (F3) | Programa de afiliados; preços em cache das últimas 48 h e calendário por mês | A pesquisa em tempo real só é dada a projetos com 50 000+ utilizadores por mês. A Amadeus fechou o self-service em julho de 2026 |
| Valhalla | Rotas e isócronas | Open source | Self-host em Docker |
| PMTiles (extrato do mapa base) | Mapa base | Dados OSM (ODbL) | Atribuição visível no mapa |

---

## 13. Modelo de negócio e planos de preço

> Hipóteses. **Nos primeiros meses o retorno é portfólio, não dinheiro**, e não vale a pena fingir o contrário.

| Plano | O que tem | Preço (hipótese) |
|---|---|---|
| **Grátis** | Fim de semana, planos, partilha, grupos pequenos | 0 € |
| **Pro** | Alertas, viagens por janela, offline completo, grupos maiores, histórico | 2 a 4 €/mês ou cerca de 25 €/ano (referências: Journeymap 4,99 €/mês ou 35,99 €/ano, Wanderlog Pro ≈ 40 $/ano, Layla ≈ 49 $/ano) |

**Outras receitas:**
- **Afiliados:** voos (Travelpayouts), alojamento e atividades (programas a confirmar). Sempre identificados como tal.
- **Parcerias locais:** câmaras, turismo regional e eventos em destaque, **sempre marcados como "patrocinado"**. O patrocínio nunca mexe na pontuação dos planos às escondidas.

**Regra de ouro:** dados de localização nunca se vendem.

---

## 14. Marketing (futuro)

- **Build in public:** um post no LinkedIn por marco (por exemplo, "como fiz isócronas com PostGIS e Valhalla"), com o README e os ADRs públicos. O repositório é uma montra.
- **O produto gera o conteúdo:** todas as sextas, "3 planos para o fim de semana no Norte" (Instagram, TikTok ou newsletter), tirados da própria app.
- **SEO local:** páginas públicas com SSR ("o que fazer em Braga este fim de semana"), **só com conteúdo real e atualizado**. Nada de páginas vazias geradas em massa.
- **Comunidades de nicho:** clubes de trail, associações de skate e pesca, núcleos universitários. Primeiro dá-se valor (por exemplo, o mapa de spots deles) e só depois se pede alguma coisa.
- **Landing page com lista de espera durante a Fase 1:** uma página simples com o que a app faz, screenshots e um e-mail para entrar na lista. Valida o interesse antes do lançamento e dá-nos os primeiros beta testers.
- **Lançamento por fases:** amigos (beta fechada) → Braga/Norte → Portugal.
- **Métrica norte:** fins de semana em que o utilizador **fez mesmo** o plano.

---

## 15. Roadmap

Fases com critério de saída, sem datas inventadas:

| Fase | Conteúdo | Critério de saída |
|---|---|---|
| **0: Fundações** | Repo, Docker Compose, CI com segurança, threat model, moodboard e direção visual, ingestão OSM do Norte | `docker compose up` levanta tudo; CI verde; mapa com sítios reais do Norte |
| **1: MVP fim de semana** | Funcionalidades 1 a 13 | O David usa a app em 6 de 8 fins de semana; plano gerado em < 5 s; auditoria sem achados altos por resolver |
| **Beta fechada** | 10 a 20 amigos no Norte | Feedback recolhido; os 3 maiores problemas resolvidos |
| **2: Pontes e grupos** | Funcionalidades 14 a 20 | Uma ponte planeada a sério com amigos, pela app |
| **3: Viagens por janela** | Funcionalidades 21 a 26 | Uma viagem real planeada e feita com a app |

> **Contra o scope creep:** a lista "Fora, por agora" e os critérios de saída são para cumprir. Ideias novas vão para um `docs/ideias.md` e não entram no meio de uma fase.

> **SLC em vez de MVP:** cada fase tem de sair *Simple, Lovable, Complete* (o conceito de Jason Cohen): pequena, mas acabada e agradável de usar. Uma Fase 1 com 8 funcionalidades bem feitas é melhor do que uma com 13 meio partidas. Se faltar tempo, corta-se funcionalidade, não acabamento.

---

## 16. Skills e ferramentas: como usar

> O passo a passo de instalação, o modo de aprendizagem ("Mentor") e o ciclo de trabalho estão no [`GUIA-ARRANQUE.md`](GUIA-ARRANQUE.md). Esta secção é o resumo.

| Skill | Para quê | Instalar | Como usar | Quando |
|---|---|---|---|---|
| **frontend-design** (oficial da Anthropic) | Interfaces com personalidade, sem cara de IA | No Claude Code: `/plugin install frontend-design@claude-plugins-official` e depois `/reload-plugins` | Ativa-se sozinha em trabalho de UI. **Dar-lhe sempre a secção 9 (ou o `docs/design.md`) como restrição**, senão escolhe uma estética sozinha | Sempre que se mexe em ecrãs |
| **security-audit** (Cloudflare) | Auditoria de segurança em várias fases, com findings verificados por agentes independentes | `npx skills add https://github.com/cloudflare/security-audit-skill --skill security-audit --global` | Pedir "security audit this codebase": corre em modo completo e escreve o relatório em `~/security-audit-skill/<repo>/run-N`. Uma pergunta de segurança corre em modo guia, sem relatório | No fim de cada fase e antes de qualquer deploy público |
| **design system da marca** (nossa, por criar) | Guardar a paleta, a tipografia, os componentes e as proibições, para o Claude não "inventar" estilo | Criada quando fecharmos a identidade | Automática em trabalho de UI | Depois da Fase 0 |
| **ponytail** (já instalada) | O agente escreve menos código: a solução mais simples que funciona | Plugin `ponytail@ponytail` | Nível **lite**, para não chocar com o Mentor; `/ponytail-review` antes de cada PR | Sempre |
| **graphify** (já instalada) | Grafo de conhecimento do repo, que os agentes leem em vez do código todo | `uv tool install graphifyy` + `graphify install` | `/graphify .`; o `graphify claude install` só num branch, revendo o diff | A partir da Fase 1 |
| **ECC** (já instalada) | Pacote enorme de agentes, skills e hooks | — | **Desligado neste projeto**: choca com os nossos agentes e hooks. Serve como fonte de ideias | — |

**Requisitos da security-audit:**
- Node.js, para os validadores.
- Um agente com sub-agentes em paralelo (o Claude Code tem).
- **Uma sandbox do sistema** para correr o código do alvo: sem rede externa, com ambiente limpo, limites de recursos e escrita só em pastas de rascunho. Sem ela, as suspeitas ficam `needs_validation` e o código não é executado. O Claude Code tem uma sandbox de Bash (comando `/sandbox`, com isolamento de ficheiros e de rede em macOS, Linux e WSL2); confirmamos na primeira auditoria se cumpre os requisitos da skill.
- As corridas são **aditivas**: as seguintes usam o histórico para atacar o que faltou. Guardamos os resumos dos relatórios em `docs/security/`, sem segredos.

### `CLAUDE.md` e modo Mentor

As regras para o Claude Code estão no `CLAUDE.md` na raiz do repositório, e o modo de aprendizagem em `.claude/output-styles/mentor.md`. Ambos vêm no kit de arranque e são a versão oficial: se mudar uma regra, muda-se lá, não aqui.

---

## 17. Riscos

| Risco | Probabilidade | Mitigação |
|---|---|---|
| Poucos eventos em dados abertos fora de Lisboa | Alta | Curadoria manual no Norte; os sítios OSM não dependem de eventos |
| Planos genéricos ("vai ao centro histórico") | Média | Pontuação por novidade e variedade, feedback, curadoria |
| A IA errar horários ou juntar paragens impossíveis | Média | Validação em Go, horários do OSM e aviso "confirma o horário" |
| Custos de LLM a disparar | Média | Cache, modelo pequeno onde chega, limites por utilizador |
| Licenças (ODbL, Open-Meteo comercial) | Média | Tabela de licenças (secção 12), revista antes de monetizar |
| Nunca acabar (scope creep) | **Alta** | Fases com critério de saída; o "Fora, por agora" é para cumprir |
| Um grande lançar o mesmo | Média | Foco local, pontes e qualidade; e como portfólio vale de qualquer forma |

---

## 18. Perguntas em aberto

1. **O nome "Outsy" está mesmo livre?** Foi escolhido a 29 nov, com o lobo-ibérico como mascote; antes tínhamos descartado Fugida, Roamy (já existe), Spare (existe a Sparetime) e Bora (existe a TVDE). Falta verificar as lojas de apps, a marca no INPI e no EUIPO, o domínio (`outsy.app` / `outsy.pt`) e os @ nas redes. Se estiver livre, registamos o domínio e os @; se não, voltamos às alternativas (Gapday, Wildspare).
2. **Que nome damos ao lobo?** Pode ser o próprio "Outsy" ou um nome curto à parte. Se não houver ideia, fica "Outsy" e decidimos com o design.
3. **Começamos só pelo Norte (Braga–Porto)?** Os dados abertos de eventos fora de Lisboa são fracos. Se sim, fazemos curadoria manual e testas todos os fins de semana; se for o país todo, ficamos só com as fontes abertas e a qualidade varia por zona.
4. **O MVP é para ti sozinho ou já com amigos?** Se for só para ti, os grupos ficam na Fase 2 (proposta atual); se for com amigos, a votação por link sobe para o MVP e a Fase 1 fica mais longa.
5. **O login fazemo-lo nós em Go (link mágico + passkeys) ou usamos um serviço self-hosted, por exemplo o Ory Kratos?** Feito por nós mostra mais no portfólio mas tem mais risco; um serviço é mais seguro e mais rápido. A minha proposta é usar o serviço e aprender com ele.
6. **Conheces boas fontes de eventos no Norte (câmaras, associações, páginas) que já uses?** Se sim, começamos por essas; se não, faço o levantamento das agendas municipais do Norte.
7. **Quantas horas por semana contas dar a isto?** Isso define o tamanho das fases: com menos de 5 h, o MVP fica sem isócronas e sem edição; com 10 h ou mais, fica como está.
8. **Paleta no modo escuro e cor de erro.** Fulvo, Musgo e Granito não chegam a 4,5 : 1 sobre Carvão: que variantes claras usamos? E a paleta nova não tem vermelho: que cor marca erros e ações destrutivas? E falta o hex das riscas do pin e a cor do percurso, com contorno Carvão para cumprir 3:1 (WCAG 1.4.11). Proposta: decidir os dois com a skill frontend-design, no `docs/design.md`.
9. **O rate limit de `POST /places/search` passa a ser por utilizador quando houver sessões?** Por defeito é por IP, no Caddy (decidido no plano `docs/plans/25-places-search.md`, adiado para o deploy e registado na issue #30). Se este endpoint passar a exigir sessão, o limite por utilizador é mais justo (vários utilizadores atrás do mesmo IP) mas só se decide quando houver login.

---

## 19. Fontes

- Kayak, Best Time to Travel: https://www.kayak.com/best-time-to-travel
- Troupe (votação de grupo): https://apps.apple.com/us/app/troupe/id1610022190
- Travote (disponibilidade e orçamento por pessoa): https://apps.apple.com/in/app/travote/id6444080064
- Mindtrip e o estado dos planeadores com IA em 2026: https://fast.io/resources/best-ai-for-travel-planning-2026.md
- Preços de Wanderlog Pro e Layla: https://layla.ai/blog/destinations/ai-trip-planners-tier-list
- Fecho do self-service da Amadeus: https://airlabs.co/amadeus-self-service-api-shutdown
- Travelpayouts / Aviasales Data API: https://support.travelpayouts.com/hc/en-us/articles/203956163
- Travelpayouts, requisito de 50k MAU para a Search API: https://support.travelpayouts.com/hc/en-us/articles/30565016140434
- Termos do Open-Meteo: https://open-meteo.com/en/terms
- Agenda Cultural de Lisboa (dados abertos): https://dados.gov.pt/es/datasets/agenda-cultural-de-lisboa
- NoCartaz (open data): https://www.sabado.pt/gps/detalhe/nocartaz-o-novo-cartaz-cultural-portugues-em-open-data
- BindePaFesta (procura de app local em PT): https://rfm.pt/atualidade/23680/esta-app-portuguesa-mostra-te-onde-sao-as-festas-da-terrinha-e-ja-esta-entre-as-mais-descarregadas
- Pontes de 2027 (Público): https://www.publico.pt/sociedade/interactivo/calendario-feriados-2027
- Plugin frontend-design: https://dev.to/nishilbhave/how-to-use-claude-codes-frontend-design-plugin-511i
- security-audit-skill da Cloudflare: https://github.com/cloudflare/security-audit-skill
- Journeymap (Time Out): https://www.timeout.pt/lisboa/pt/noticias/esta-app-portuguesa-ajuda-a-planear-viagens-dentro-do-pais-080126
- Output styles do Claude Code: https://code.claude.com/docs/en/output-styles
- Sandbox do Claude Code: https://code.claude.com/docs/en/sandboxing
- Marketplaces de plugins da Anthropic: https://code.claude.com/docs/en/plugins/anthropic-marketplaces
