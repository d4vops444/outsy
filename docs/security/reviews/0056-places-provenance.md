# Revisão de segurança: #56 proveniência e categorias dos sítios

- **Branch:** `feat/56-places-schema` (diff e ficheiros novos, não commitados)
- **Âmbito:** `db/migrations/00003_places_provenance.sql`, `backend/internal/db/{query.sql,query.sql.go,models.go}`, `db/seeds/dev_places.sql`, testes de integração (`places_integration_test.go`, `seed_integration_test.go`, `dbtest_test.go`, `cmd/migrate/main_integration_test.go`), `backend/README.md`, `CLAUDE.md` (linha do seed), `docs/plans/56-places-categorias.md` e `docs/adr/0008-alojamento-de-particulares-fora-do-catalogo.md`
- **Revisor:** agente `security-reviewer`
- **Data:** 2026-12-20 (primeira passagem); atualizado no mesmo dia para refletir o código depois da ronda de correção (ver "Estado após a ronda de correção")
- **Nota de leitura:** o `sources` com as três chaves obrigatórias (`dataset`, `id`, `license`) foi decidido depois do plano. O SQL do plano para esse `CHECK` está desatualizado de propósito; esta revisão olha para a migração.

## Veredicto

**Aprovado, com os itens abertos listados abaixo.** Não há achados críticos nem altos. Não há endpoint novo, input de utilizador novo, nem IDOR possível (a tabela `places` é pública e nenhuma query nova a lê). O SQL é parametrizado. As barreiras do ADR 0008 e da forma e conteúdo do `sources` funcionam contra o que testam.

- **Fechados na ronda de correção:** M1 (conteúdo e tamanho do `sources`), M3 (guarda de antiguidade no upsert, com resíduos que passam para a issue da importação) e B5 (guarda do seed).
- **Abertos:**
  - M2: a linha recusada vai inteira para o log do servidor e para o `PgError.Detail`. Requisito da issue da importação (#58) e `log_error_verbosity = terse` antes de produção.
  - B1: a rede só vê a etiqueta principal da taxonomia.
  - B2: coordenadas sem validação na base de dados.
  - B3: `source_key` e `source_record_id` aceitam só espaços e não têm charset nem tamanho.
  - B4: verificar a BD local do David (a `00003` foi editada no sítio).
  - B6: bloqueios e `Down` (registo).
  - O1, colunas de proveniência órfãs: aceites pelo texto da issue; a correção com dois `CHECK` está descrita no plano (secção 10, pergunta A).

Nada disto bloqueia o merge. O M2 e os resíduos do M3 têm de entrar nos requisitos da issue da importação.

## O que foi verificado e como

- **Lido pelo revisor (primeira passagem):** `00003_places_provenance.sql`, `00002_create_places.sql`, `query.sql` (diff), `query.sql.go` (`UpsertPlace`), `dev_places.sql` (diff e guarda), `places_integration_test.go` (casos de restrições, único e `UpsertPlace`, por pesquisa), diff do `backend/README.md` e do `CLAUDE.md`, ADR 0008, plano `56`, e a revisão `0004` como modelo.
- **Relido na passagem de alinhamento:** a `00003` final, o `query.sql` final (diff), o diff final do seed, o teste da guarda de antiguidade (`places_integration_test.go:604-660`), por pesquisa os casos novos do M1 (limites de 128 e 129 caracteres, registo serializado no `id`), e o plano (secções 5 e 10).
- **Não lido, por regra:** `data/` e qualquer `*.local*`.
- **Não executado pelo revisor, em nenhuma das duas passagens:** os testes de integração, o `jsonpath` contra um Postgres real, o `sqlc diff`, o `govulncheck` e o `gitleaks` (o hook só deixa `git` e scanners instalados no PC; o `docker` não está na lista e o `gitleaks` não está instalado fora do Docker). Os resultados destes na secção "Estado após a ronda de correção" são os que o backend-dev comunicou, não corridas minhas.
- **Fixtures e texto versionado:** só `src_a`, `dataset_a`, `[dev]`; nenhum nome de fornecedor nem de dataset nos ficheiros revistos, à parte uma linha antiga do cabeçalho do seed que já lá estava (fora do diff, sem consequência de segurança).

## Threat model (STRIDE)

| Ameaça | Estado |
|---|---|
| Spoofing | Não se aplica (sem auth nem endpoint novo) |
| Tampering | `UpsertPlace` parametrizado (`$1` a `$9`, todos com cast). `CHECK` nas colunas novas. Guarda de antiguidade no upsert (M3, fechado). Resíduo: o `sources` é substituído e a separação entre fontes depende da convenção do `source_key` |
| Repudiation | `source_key`, `source_record_id`, `sources`, `external_updated_at`, `ingested_at` dão origem e data. Resíduo: o `ingested_at` é reescrito a cada upsert aceite |
| Information disclosure | Barreira contra moradas e telefones (`sources`, M1 fechado) e contra alojamento de particulares (`source_label`). Resíduos: M2, B1 |
| Denial of service | `sources` limitado a 1 a 8 elementos e 128 caracteres por valor (M1, fechado). Migração instantânea na tabela de hoje (B6) |
| Elevation of privilege | Nada de novo. DDL só no `migrate`; roles separados continuam como release-blocker (0004, I1/I2) |

## Estado dos achados

| Id | Severidade | Tema | Estado |
|---|---|---|---|
| M1 | Média | `sources`: forma validada, conteúdo e tamanho não | **Fechado** |
| M2 | Média | Linha recusada vai inteira para o log do Postgres e para o `PgError.Detail` | **Aberto** (requisito da importação, #58; `log_error_verbosity = terse` antes de produção) |
| M3 | Média | `ON CONFLICT DO UPDATE` sem guarda de antiguidade | **Fechado**, com resíduos que passam para a importação (#58) |
| B1 | Baixa | Limites da rede do alojamento de particulares | **Aberto**, aceite (testes e filtro do caminho inteiro na importação, #58) |
| B2 | Baixa | Coordenadas não validadas na base de dados | **Aberto** (wrapper da importação, ou `CHECK` numa migração futura) |
| B3 | Baixa | `source_key` e `source_record_id` aceitam só espaços | **Aberto** |
| B4 | Baixa | Edição no sítio de uma migração por aplicar | **Aberto** (verificar a BD local) |
| B5 | Baixa | A guarda do seed olha só para o nome | **Fechado** |
| B6 | Info | Bloqueios e `Down` | Registo |
| O1 | Baixa | Colunas de proveniência órfãs (sem `source_key`) | **Aberto**, aceite pelo texto da issue; plano, secção 10, pergunta A |

### M1 (média): o `CHECK` do `sources` valida a forma, não o conteúdo nem o tamanho. FECHADO

- **Fecho:** `db/migrations/00003_places_provenance.sql:13-24`. O `CHECK` passou a exigir:
  - um array com 1 a 8 elementos (`jsonb_array_length ... BETWEEN 1 AND 8`, `:15`), com um `CASE` para a função nunca ver um não-array (`:14` e `:22`);
  - elementos que são objetos, verificado em modo `strict` (`:17`), para um array aninhado não ser desembrulhado e os objetos de dentro testados;
  - as três chaves presentes (`:18-19`) e nenhuma outra (`:21`);
  - cada valor é texto (`:21`, `@.value.type() != "string"`) de 1 a 128 caracteres em `[A-Za-z0-9._:/+-]` (`:21`, `like_regex "^[A-Za-z0-9._:/+-]{1,128}$"`). Sem espaço, chavetas, aspas nem vírgulas, um registo serializado não cabe, e o vazio também não.
- **Testes (`places_integration_test.go`, tabela de restrições):**
  - `id` com 128 caracteres é aceite (`:374`) e com 129 recusado (`:375`); o mesmo para `dataset` (`:376`) e `license` (`:377`);
  - um registo serializado no `id` (`{"phone":"x"}` com aspas escapadas) é recusado (`:382`);
  - continuam os casos de forma (chave a mais ou a menos, valor `null`, número ou aninhado, `{}`, `"x"`, `null`, `[1]`).
- **Resíduo (aceite):** o `CHECK` valida charset e tamanho, não a verdade. Um valor deliberado feito de caracteres válidos (por exemplo um número de telefone só com dígitos, ou um `id` de uma pessoa) cabe. É uma barreira contra o registo bruto e contra erros, não contra quem escreve de propósito; a regra real é a struct de 3 campos na importação (plano, secção 11).

### M2 (média): a rede de segurança escreve a linha recusada nos logs. ABERTO

- **Ficheiros:** `00003_places_provenance.sql:33-34` (e todos os `CHECK`); `query.sql` (`UpsertPlace`).
- **Cenário:** a importação tenta gravar um registo com `source_label = 'guest_house'`. A base de dados recusa (bem), mas o Postgres escreve no seu log `DETAIL: Failing row contains (id, nome, geom, ..., sources, ...)`, e o `*pgconn.PgError` leva o mesmo texto em `Detail`. O nome e o ponto de uma casa particular, exatamente o que a barreira queria manter fora, ficam no log do Postgres (e noutro sítio qualquer onde o erro for escrito com `%+v`, `slog.Any` ou um serializador de structs). O `PgError.Error()` em si não inclui o `Detail`, por isso `slog.String("err", err.Error())` não o mostra: o risco está no log do servidor e em quem registar o erro por inteiro. Cruza com a regra do `CLAUDE.md` ("localização e dados pessoais nunca em logs") e com o I5 da revisão `0004` (logs do Postgres, adiado).
- **Onde está registado:** requisito da issue da importação (#58) e "antes de produção" (I5 da `0004`). Nada no diff atual o fecha.
- **Correção:**
  - na importação: ao falhar um `UpsertPlace`, registar só `pgErr.Code`, `pgErr.ConstraintName` e contagens por etiqueta (como pede o ADR 0008), nunca o erro por inteiro, a linha, o nome, o `Detail` ou as coordenadas;
  - na base de dados, antes de produção: `log_error_verbosity = terse` (corta o `DETAIL`) e `log_min_error_statement = panic`, ou logs do Postgres só em máquina de confiança com retenção curta;
  - no ADR 0008, uma linha a dizer que a recusa não elimina o rasto do registo no log.
- **Como testar:** teste de integração do futuro wrapper: provocar a recusa com um nome sentinela (`zz-sentinel-name`) e coordenadas sentinela, capturar o `slog` num buffer e confirmar que nem o nome nem as coordenadas aparecem. Em dev: `docker compose -f infra/docker-compose.yml logs db` depois de uma recusa e confirmar que o `DETAIL` não traz a linha (só passa com `terse`).

### M3 (média): o upsert substitui sempre. FECHADO (com resíduos para a importação)

- **Fecho:** `backend/internal/db/query.sql` (`UpsertPlace`, `DO UPDATE ... WHERE`):
  - o update só acontece quando a data guardada é NULL, a data nova é NULL, ou a nova é maior ou igual à guardada. Uma extração mais antiga nunca substitui uma mais nova;
  - quando a guarda bloqueia, o `RETURNING` não devolve linha e o `:one` dá `pgx.ErrNoRows`, que quer dizer "ignorado, a linha guardada é mais nova" e deixa a linha intacta (teste `TestUpsertPlaceKeepsNewerData`, `places_integration_test.go:604-660`, com os seis casos de datas);
  - uma data nova NULL atualiza os restantes campos mas mantém a data guardada (`COALESCE(EXCLUDED.external_updated_at, places.external_updated_at)`), por isso uma data nunca se apaga.
- **O que continua a valer, de propósito (resíduos, para os requisitos da issue da importação, #58):**
  1. **`sources` substituído e não fundido.** Se uma linha tinha duas entradas e a reimportação traz uma, perde-se a outra atribuição. A importação decide e documenta se substitui ou se funde.
  2. **`ingested_at` reescrito** a cada upsert aceite: vale como "última vez que entrou", não "primeira vez".
  3. **A linha cuja etiqueta passa a excluída fica.** A escrita falha (`places_no_private_lodging`), mas a linha antiga continua na tabela. A importação tem de apagar ou marcar esses casos e contá-los.
  4. **Separação entre fontes por convenção.** O `source_key` é o que separa duas origens; o `sources[].dataset` não entra na chave nem na comparação. Regra a escrever: um `source_key` por dataset e por versão, e uma verificação na importação de que o `sources[0].dataset` bate com o `source_key`.
- **Como testar o resto na importação:** um caso com dois elementos no `sources` seguido de uma reimportação com um, para fixar o comportamento escolhido; e uma linha existente cuja etiqueta passa a uma das três, para confirmar que a importação a trata.

### B1 (baixa, aceite): limites da rede do alojamento de particulares. ABERTO

A rede cumpre o que o ADR promete. Verificado por leitura e pelos testes (`places_integration_test.go`, casos das três etiquetas e das variantes): as três etiquetas recusadas com e sem `source_key`, `lodging` e `guest_houses` aceites (igualdade exata), maiúsculas, `|` e vazio recusados.

| Tentativa de contorno | Resultado |
|---|---|
| `Guest_House`, `GUEST_HOUSE` | Recusado pelo regex `^[a-z0-9_]+$` (`:31`), antes até do `NOT IN` |
| `guest_house ` (espaço) ou com `\n` no fim | Recusado: o `$` do regex do Postgres só casa no fim da string (sem modo de nova linha) |
| `guest-house`, `guest house` | Recusado pelo regex (falha fechada: a corrida falha, não passa) |
| `source_label` NULL com `source_key` | Recusado por `places_source_complete` (`:36-39`) |
| `source_label` NULL **sem** `source_key` | **Passa** (o `NOT IN` com NULL dá "desconhecido", que o `CHECK` aceita). Só se contorna escrevendo à mão, fora do `UpsertPlace` (que tem `source_label` não nulo, `UpsertPlaceParams.SourceLabel string`). É o desenho do plano: as `[dev]` precisam de NULL |
| Etiqueta de uma variante não listada (outras tipologias de alojamento, casas rurais, aluguer de curta duração) | **Passa**: lista de exclusão, não de inclusão (já no ADR, e pergunta 12 do plano) |
| Etiqueta principal que é filha de uma das três (a base de dados só vê a etiqueta principal) | **Passa**: limite assumido no ADR |
| A importação passa uma etiqueta "normalizada" ou mapeada em vez da da fonte | **Passa**: a base de dados confia no que a importação lhe dá |

- **Conclusão:** como "rede contra um bug do filtro", serve. Não substitui o filtro da importação, que tem de ver o caminho inteiro da taxonomia.
- **Para a issue da importação (testes obrigatórios, #58):** o filtro corre sobre o caminho inteiro com as três etiquetas, cada uma como principal e a meio, e a etiqueta guardada em `source_label` é a da fonte (minúsculas), não uma derivada. Um teste a falhar se a lista da importação divergir das três do `CHECK` (por exemplo, ler as três de uma constante partilhada e compará-la com `pg_get_constraintdef`).
- **Revisão futura:** se a etiqueta principal não chegar, a opção B do plano (`text[]` com o caminho inteiro) fecha o buraco das filhas.

### B2 (baixa): coordenadas sem validação na base de dados. ABERTO

- **Ficheiro:** `query.sql` (`UpsertPlace`) e a tabela (`00002`: `geometry(Point, 4326)`, sem `CHECK` de intervalo).
- **Cenário:** um bug na importação ou uma extração corrompida grava `lon = 500`, `NaN` ou `1e308`. O tipo aceita, e o índice sobre `geom::geography` e a query por raio ficam a lidar com pontos impossíveis (avisos, erros em linhas, resultados absurdos). O plano deixa isto para o wrapper da importação, como o `PlacesNear` faz para a pesquisa.
- **Correção:** manter o requisito no wrapper (rejeitar `NaN`, infinitos e fora de `[-180,180]` e `[-90,90]`), e, se se quiser rede, um `CHECK (ST_X(geom) BETWEEN -180 AND 180 AND ST_Y(geom) BETWEEN -90 AND 90)` numa migração futura (com o aviso de B6).
- **Como testar:** `UpsertPlace` com `lon=181`, `lat=91` e `NaN` falha no wrapper com erro sem valores (como o `places_test.go` do `PlacesNear`).

### B3 (baixa): `source_key` e `source_record_id` aceitam só espaços. ABERTO

- **Ficheiro:** `00003_places_provenance.sql:5` e `:7` (`<> ''`, inalterado). O `name` usa `btrim(name) <> ''` (`00002`).
- **Cenário:** um `source_key = ' '` passa a regra "quem tem fonte tem de ter chave" (D3). Sem tamanho nem charset, um `source_record_id` pode também ser lixo (ou o registo todo). O `sources` já está limitado (M1), estas duas colunas não.
- **Correção:** `btrim(source_key) <> ''`, e um regex curto como o do `source_label` (por exemplo `^[A-Za-z0-9._:-]{1,128}$`), para o `source_record_id` ficar um identificador e não texto livre.
- **Como testar:** `source_key = ' '` e `source_record_id` com 129 caracteres dão `23514`.

### B4 (baixa, operacional): migração editada no sítio. ABERTO

- **Facto:** `00003` está por commitar (untracked), por isso nenhum outro clone nem o CI a aplicou. O que importa é a **base de dados local do David**. A migração foi editada várias vezes durante esta issue (o `CHECK` do `sources` mudou mais do que uma vez).
- **Risco:** o goose guarda só a versão. Se alguma versão anterior do rascunho da `00003` foi aplicada à BD local, o `migrate up` diz "nada a fazer" e a BD fica com um `CHECK` mais fraco do que o do repo, sem erro nenhum. Os testes de integração (container novo) não o mostram.
- **Verificação:** `docker compose -f infra/docker-compose.yml exec db psql -U outsy -d outsy -tAc "SELECT pg_get_constraintdef(oid) FROM pg_constraint WHERE conname='places_sources_check'"` tem de mostrar `jsonb_array_length`, `strict` e o `like_regex`. Se a BD local tiver uma versão antiga: `migrate down`, `migrate up`, e o seed outra vez. Em CI e em produção não há este problema.
- **Regra:** depois de o PR ir para a `main`, a `00003` nunca mais se edita; qualquer mudança (incluindo B3, B2 e O1) vai numa `00004`, com `NOT VALID` e `VALIDATE`.

### B5 (baixa): a guarda do seed olha só para o nome. FECHADO

- **Fecho:** `db/seeds/dev_places.sql:31-33`. A guarda passou a `name NOT LIKE '[dev] %' OR source_key IS NOT NULL`, com um comentário ("uma linha com fonte nunca é `[dev]`, mesmo que o nome comece por `[dev] `"). Como corre sob o `LOCK TABLE` e antes do `DELETE`, uma linha com `source_key` faz o seed recusar em vez de a apagar. Há um teste em `seed_integration_test.go` (guarda recusa e nada muda, perto da linha 371).
- **O resto do seed está bem:** só valores sintéticos escritos à mão ou calculados (`ARRAY[...][k % 6 + 1]`, sem `random()`), nomes `[dev] `, nada de `data/`, transação única com `LOCK TABLE ... SHARE ROW EXCLUSIVE`, guarda antes do `DELETE`, ASCII, nenhuma coluna de origem preenchida (`source_key` NULL, logo `places_source_complete` passa). Nada o corre automaticamente (nem a API nem o `migrate`); só o `seedtest`, num container descartável. **Numa produção vazia o seed ainda corria**; o README e o cabeçalho dizem "nunca em produção" e nada na base de dados o impede. Aceite (igual ao S2 da `0033`).

### O1 (baixa): colunas de proveniência órfãs. ABERTO, aceite

- **Facto:** o texto da issue ("quem tem `source_key` tem ...") só se verifica num sentido. Uma linha com `source_record_id`, `sources` ou `source_label` e **sem** `source_key` é aceite.
- **Impacto:** baixo. O `UpsertPlace` preenche sempre todas as colunas de origem, e o `source_label` sem `source_key` é necessário para as `[dev]` e para os testes da rede do ADR 0008. O risco é uma linha escrita à mão com dados de origem sem chave, que a restrição de unicidade não vê.
- **Onde está registado:** plano `56`, secção 10, pergunta A. A correção (dois `CHECK`: `source_record_id IS NULL OR source_key IS NOT NULL` e `sources IS NULL OR source_key IS NOT NULL`, deixando o `source_label` de fora) está descrita lá. Se se decidir que sim: editar a `00003` antes do merge, ou uma `00004` com `NOT VALID` e `VALIDATE` depois.

### B6 (info): bloqueios e `Down`

- **Bloqueios:** `ADD COLUMN` nulo sem default só mexe em metadados. Os `CHECK` novos obrigam a um varrimento da tabela sob `ACCESS EXCLUSIVE` (um só, mesmo com vários `CHECK` no mesmo `ALTER`), e o `UNIQUE` constrói um índice na mesma janela. Com 2607 linhas é instantâneo. **O problema aparece nas migrações futuras sobre a tabela já importada** (a que alterar o `CHECK` do opt-in do ADR 0008, a das coordenadas de B2): usar `ADD CONSTRAINT ... NOT VALID` e depois `VALIDATE CONSTRAINT`, e `SET lock_timeout` no início.
- **`Down`:** apaga a proveniência, a categoria e a etiqueta de tudo o que a importação escreveu; um `up` a seguir não as recupera (só uma reimportação). A `00003` não toca em `name` nem em `geom`, por isso as `[dev]` e os sítios ficam. É a mesma situação do I3 da `0004` (`down` só à mão, fora do pipeline). A ordem dos `DROP` no `Down` está certa (`:44-55`) e é testada (`dbtest_test.go`, ida e volta com linhas).
- **Transação:** o goose corre a migração numa transação; se uma linha existente violar um `CHECK`, nada fica aplicado.

## Estado após a ronda de correção

Resultados comunicados pelo backend-dev sobre o código final. **Nenhum foi corrido por mim**: o revisor não tem `docker` nem `gitleaks` ao alcance do hook.

| Verificação | Resultado comunicado | Corrido pelo revisor? |
|---|---|---|
| Testes de integração (`-tags integration`) | 417 PASS | Não |
| `sqlc diff` | sem output (código gerado em dia) | Não |
| `govulncheck` (normal e com `-tags integration -test`) | limpos | Não |
| `gitleaks` sobre o histórico | limpo | Não |
| `gitleaks` sobre `backend/`, `db/` e `docs/` | limpo | Não |

- **O que eu confirmei por leitura:** a `00003`, o `query.sql` e o seed finais fazem o que a tabela de achados diz; os casos de teste novos do M1 e da guarda de antiguidade existem e esperam o que devem; sem mudanças em `go.mod` nem em `go.sum` neste diff.
- **Por corrida minha, nada:** não vi o `jsonpath` correr num Postgres real. Se o David quiser a certeza independente, os comandos são os do `CLAUDE.md` (integração, `sqlc diff`, `govulncheck` com e sem a tag, `gitleaks`).

## Sem problemas (por leitura)

- **SQL:** `UpsertPlace` com nove parâmetros posicionais, cada um com cast; nenhuma concatenação. A única concatenação nos testes usa constantes do teste (como na `0004`).
- **Código gerado:** `query.sql.go` bate certo com o `query.sql` (o `sqlc diff` limpo é o do backend-dev). `Sources` é `[]byte`, sem lógica à mão.
- **IDOR e autorização:** nenhuma rota nem query nova de leitura; `PlacesWithinRadius` e `PlacesNear` ficaram iguais, com colunas explícitas (as colunas novas não saem na API, `api/openapi.yaml` não muda).
- **Logs e URLs:** o diff não regista nada nem constrói URLs. O resíduo é M2.
- **Ordem lon, lat:** `ST_Point(@lon, @lat, 4326)` no `UpsertPlace`, com teste (plano, secção 5).
- **Único e NULL:** `UNIQUE (source_key, source_record_id)` normal; NULL não colidem; sem `NULLS NOT DISTINCT`. O `ON CONFLICT` apanha-o.
- **Segredos:** nenhum nos ficheiros revistos. Sem `.env` nem `*.local*` no diff.

## Por fechar

- **Antes do merge (rápido):** B4 (verificar a BD local com o `pg_get_constraintdef`), e, se quiser a certeza independente, correr o `gitleaks` pelo comando do `CLAUDE.md`.
- **Decisão do David:** O1 (dois `CHECK` nas colunas órfãs, sim ou não, plano 10-A); B3 (aperta-se já na `00003` ou numa `00004`).
- **Issue da importação (#58), checklist:** M2 (log só com código e nome da restrição), resíduos do M3 (fusão ou substituição do `sources`, `ingested_at`, linhas cuja etiqueta passa a excluída, `source_key` por dataset e versão), B1 (filtro sobre o caminho inteiro e lista comum às três etiquetas), B2 (coordenadas), contagens por etiqueta de `stay` por corrida, e tratar `pgx.ErrNoRows` do `UpsertPlace` como "ignorado".
- **Antes de produção:** logs do Postgres sem `DETAIL` (M2, I5 da `0004`), roles separados e `verify-full` (I1/I2 da `0004`), `NOT VALID` e `VALIDATE` nas migrações sobre a tabela cheia (B6).
