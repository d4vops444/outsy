# Revisão de segurança: #58 importador idempotente dos sítios

- **Branch:** `feat/58-places-importer` (diff e ficheiros novos, não commitados)
- **Âmbito:** `backend/cmd/places-import/` (`main.go` e testes), `backend/internal/places/importer/` (`input.go`, `record.go`, `importer.go`, `report.go`, `store.go` e testes), `backend/internal/db/` (`query.sql`, `query.sql.go`, `places_batch.go`), `backend/internal/places/` (`category_map.txt`, `mapping.go`, `validate.go`, `category.go`), `backend/README.md` (secção "Importing places"). Referências: `docs/plans/56-places-categorias.md` (secções 10 a 12), ADR 0008, revisões `0056` e `0057`.
- **Revisor:** agente `security-reviewer`
- **Data:** 2026-12-20
- **Já conhecido e pendente (não é achado):** a regra do código de saída (0 só com rejeições de validação, 3 só quando a BD recusa linhas) e o comentário a explicar que o `xmax = 0` serve só para as contagens do relatório mudam na ronda de correções.

## Veredicto

**Não bloqueia o merge.** Não há achados críticos nem altos. O importador cumpre o essencial dos requisitos 1, 3, 4, 5 e 7 da secção 11 do plano: o relatório e os erros só levam contagens, nomes de motivos, números de linha, SQLSTATE e nome de restrição; o filtro do alojamento de particulares corre sobre o caminho inteiro; um registo hostil não consegue parar a corrida, pô-la em ciclo nem esconder um erro real. Os achados abaixo são endurecimentos, mais um requisito do plano (o 6) que o importador não cumpre e que a README já regista como limite.

| Id | Severidade | Tema | Estado |
|---|---|---|---|
| I1 | Média | Linhas antigas com etiqueta agora excluída ficam na tabela e o importador nem as conta (requisito 6, M3 da `0056`) | Aberto |
| I2 | Baixa | O teste de "dentro de um repositório git" não vê nada no comando Docker documentado, e o exemplo da README usa uma pasta dentro do repositório | Aberto (limite documentado) |
| I3 | Baixa | `os.Open` antes do `Stat`: um FIFO bloqueia para sempre e o Ctrl+C não o desbloqueia | Aberto |
| I4 | Baixa | Os contadores por etiqueta (`unlisted_stay`) imprimem texto escolhido pelo ficheiro (até 200 valores de `[a-z0-9_]{1,64}`) | Aberto |
| I5 | Baixa | Os comandos Docker dão o `infra/.env` inteiro, correm como root e montam `backend/` com escrita, no mesmo contentor que compila e corre | Aberto |
| I6 | Baixa | Qualquer ficheiro pode reclamar o `source_key` de outro dataset; sem `external_updated_at` a guarda de antiguidade não vale | Aberto |
| I7 | Baixa | `categoryOf` herda o `stay` de um antepassado da lista de inclusão: uma etiqueta não listada por baixo de `hotel`, `hostel`, `motel`, `resort` ou `campground` passa | Aberto (depende da taxonomia) |
| I8 | Info | TLS e papel da BD: `sslmode` por omissão do pgx é `prefer`, e o importador usa o dono da base de dados | Registo (antes de produção) |
| I9 | Info | O erro de `Open` leva o caminho do ficheiro; TOCTOU entre a verificação do git e a abertura; limites sem teto | Registo |
| I10 | Info | JSON: UTF-8 inválido vira U+FFFD, chaves sem distinção de maiúsculas, chave duplicada vale a última | Registo |
| I11 | Info | Reimportar reescreve todas as linhas (sem `IS DISTINCT FROM`); duas corridas em paralelo não são impedidas | Registo |

## O que foi verificado e como

- **Lido pelo revisor:** `main.go`, `input.go`, `record.go`, `importer.go`, `report.go`, `store.go`, `places_batch.go`, `query.sql` e o `query.sql.go` (a constante `upsertPlace`, o `Scan`), o diff de `category_map.txt`, `validate.go`, `mapping.go`, `category.go`, a secção "Importing places" e a de Windows da README, a secção 11 do plano, o ADR 0008, a revisão `0057` (formato). Testes lidos só nas partes que provam as garantias de privacidade (`TestNoRecordValueReachesTheOutput`, `TestClassifySanitisesTheKind`, `TestOpen`, `main_test.go`).
- **Não lido, por regra:** `data/` e qualquer `*.local*`.
- **Não executado, e porquê:**
  - testes unitários, de integração e fuzz (`FuzzRun`): o hook não deixa correr Go nem `docker`. **Os resultados que a README ou o backend-dev comuniquem não são corridas minhas.** O comportamento descrito abaixo vem de leitura do código e da stdlib. Em particular, a afirmação de que um lote enviado no pool é uma transação implícita (`places_batch.go:26-29`) e o `xmax = 0` não foram provados por mim, só lidos;
  - `gitleaks version` e `govulncheck -version`: os dois dão "command not found" neste ambiente (só existem no Docker). **Nenhum scanner correu.** O CI corre o `govulncheck` (com e sem `-tags integration`) e o `gitleaks`;
  - `osv-scanner`, `trivy`: não aplicável (sem lockfile novo).
- **Dependências:** `git status` não mostra `go.mod` nem `go.sum` alterados, e o importador só importa a stdlib, `pgx/v5` (já direta), `pgxpool`, `pgconn`, `pgtype`. Nada novo na árvore.
- **Nomes de fornecedor ou dataset:** nenhum no código, nos testes nem na secção nova da README (os fixtures usam `dataset_a`, `rec_1`, `CC0-1.0`). Duas menções antigas a um mapa aberto na secção do seed (`README.md:210` e `:212`) já lá estavam e ficam fora do diff.

## Threat model (STRIDE)

| Ameaça | Estado |
|---|---|
| Spoofing | O ficheiro é de confiança do operador, não de um utilizador. Sem autenticação nova. I6: o ficheiro pode reclamar qualquer `source_key` |
| Tampering | Só `UpsertPlace` (SQL parametrizado, sqlc); o `sources` sai de uma struct de 3 campos; chaves desconhecidas recusadas; `source_key == sources[0].dataset`. Resíduos: I6, I7 |
| Repudiation | `ingested_at` e `source_*` mantidos. Sem log de execução (o comando só imprime o relatório) |
| Information disclosure | Relatório e erros só com contagens, motivos, SQLSTATE, restrição, números de linha. Resíduos: I4 (etiquetas), I9 (caminho do ficheiro), I2 (dados fora do git) |
| Denial of service | Linha de 16 KiB, 500 000 registos, 256 MiB, 100 recusas da BD, 500 por lote, 30 s por lote, 30 min no total, pool de 2, `statement_timeout`. Resíduo: I3 |
| Elevation of privilege | `AllowPrivateLodging` não está ligado a nenhuma flag nem variável (`grep` só encontra o pacote `places`, os testes e a README). Resíduos: I5, I8 |

## Achados

### I1 (média): linhas antigas com etiqueta agora excluída ficam, e ninguém as conta. ABERTO

- **Ficheiros:** `importer.go` (nenhuma consulta nem contador para isto), `backend/README.md:327`, `category_map.txt:76-81`, plano 56 secção 11 requisito 6, ADR 0008 (consequência "a base de dados recusa o registo novo, mas não retira o antigo").
- **Cenário:** esta mudança restringe o `stay` a uma lista de inclusão. Qualquer linha importada antes sob a regra `lodging stay` (por exemplo uma de uma tipologia que a pergunta 12 deixa de fora) continua na tabela, com nome e ponto, e a API serve-a. O mesmo se uma etiqueta passar a ser uma das três do ADR 0008 numa versão nova da fonte: o registo novo é rejeitado e o velho fica. A README diz-o ("Known limit"), mas o requisito do plano era apagar **e contar**, e o importador não faz nenhum dos dois: não há sequer um número que diga ao operador que o problema existe.
- **Correção (sem `DELETE` no importador, como pediu o David):** no fim de uma corrida real, uma consulta só de leitura que conte as linhas com `source_key IS NOT NULL` cuja `source_label` ou categoria já não passaria (por exemplo `category_slug = 'stay'` com `source_label` fora da lista de inclusão, ou `source_label` nas três etiquetas), e que imprima só o número. A limpeza fica num passo à parte e deliberado (um comando documentado ou uma migração de dados revista).
- **Como testar:** integração: gravar uma linha com `source_label = 'cottage'` e `category_slug = 'stay'` (com `source_key`), correr o importador com um ficheiro vazio ou só com registos bons, e esperar a contagem 1 no relatório e a linha intacta.

### I2 (baixa): o teste do git não vê o repositório no comando documentado. ABERTO (limite documentado)

- **Ficheiros:** `input.go:23-25` (o comentário `shortcut`), `input.go:59-70`, `backend/README.md:263`, `:293` e `:296-299`.
- **Facto:** `insideWorkTree` procura um `.git` na pasta do ficheiro e em todos os pais. No comando da README o ficheiro é montado em `/in`, sem `.git` acima, por isso o teste **nunca dispara no caminho documentado**. O exemplo `$DATA = "${PWD}\data\places"` fica dentro do repositório; a proteção real é o `/data/` do `.gitignore` (`.gitignore:32`). Um `git add -f`, uma pasta de dados fora de `data/` ou um `$DATA` mal escolhido põe um ficheiro de dados da fonte (licença, atribuição, volume) num commit, e o `gitleaks` não o apanha.
- **Cenário concreto:** `$DATA = "${PWD}\docs"` ou `${PWD}\tmp` corre sem erro nem aviso e o `git status` mostra o ficheiro como novo.
- **Correção:** um passo 0 na README que corre no anfitrião antes do `docker run`, por exemplo `git -C $DATA rev-parse --is-inside-work-tree` (se imprimir `true`, exigir `git check-ignore -q "$DATA\places.ndjson"` a dar 0); ou montar só o ficheiro (`-v "${FILE}:/in/places.ndjson:ro"`) e deixar a verificação ao PowerShell. Dizer na README que, em Docker, o teste do Go é decorativo.
- **Como testar:** `$DATA` dentro do repositório e fora de `data/`: o passo 0 tem de falhar antes do `docker run`.

### I3 (baixa): `os.Open` bloqueia num FIFO, e o Ctrl+C não ajuda. ABERTO

- **Ficheiros:** `input.go:37-52` (abre antes de testar o tipo), `main.go:35-38` (`signal.NotifyContext` sem `stop()` depois do primeiro sinal).
- **Cenário (por leitura, não executado):** `-file` aponta para um FIFO sem escritor (ou um link simbólico para um): o `open(2)` em modo de leitura fica bloqueado antes do `Stat`, nenhum `context` o cancela (o `WithTimeout` só nasce em `main.go:83`, depois do `Open`), e o `SIGINT`/`SIGTERM` são apanhados pelo `NotifyContext` mas ninguém olha para o `ctx`: só `kill -9` resolve. O `/dev/zero` e afins ficam bem (abre, vê que não é regular, recusa).
- **Correção:** `os.Stat(abs)` (já sem links) e recusar se não for regular **antes** do `os.Open`, e depois comparar com o `f.Stat()` por `os.SameFile` (fecha também o I9, TOCTOU). Chamar `stop()` na primeira interrupção, para o segundo Ctrl+C matar o processo.
- **Como testar:** `TestOpen` com um FIFO (`syscall.Mkfifo`, só Unix) dá `ErrNotRegular` em milissegundos, com um `timeout` no teste.

### I4 (baixa): os contadores por etiqueta imprimem texto escolhido pelo ficheiro. ABERTO

- **Ficheiros:** `importer.go:131` (`bump(r.UnlistedStayLabels, c.PrimaryLabel)`), `importer.go:141-146`, `report.go:35`, README `:317`.
- **Cenário:** a etiqueta principal só tem de passar `^[a-z0-9_]{1,64}$` (`validate.go:51`), e o `unlisted_stay_label` dispara com **qualquer** principal não mapeada que tenha `lodging` mais acima. Um ficheiro com etiquetas sujas (um nome com `_`, um número só com dígitos, um telefone) vê até 200 valores diferentes impressos no relatório, que o operador cola em issues e logs de CI. A decisão do plano ("etiquetas são vocabulário, não dados") só vale se a etiqueta pertencer a um vocabulário fechado, e o código não verifica isso. O teto de 200 e o charset impedem memória e injeção de linhas; não impedem dados pessoais.
- **Correção:** só contar a etiqueta se estiver no vocabulário conhecido (as chaves do `category_map.txt`) ou numa lista de etiquetas da taxonomia embebida; qualquer outra vai para `_other_labels`. Em alternativa, contar a etiqueta do mapa que causou a rejeição (`lodging`) e não a principal. O mesmo para o `rejectValidated` se um dia contar mais motivos por etiqueta.
- **Como testar:** registo com principal `p_351912345678` e hierarquia `["lodging"]`: o relatório não pode conter essa cadeia (`TestNoRecordValueReachesTheOutput` passa a incluí-lo).

### I5 (baixa): comandos Docker com demasiado acesso. ABERTO

- **Ficheiros:** `backend/README.md:296` (dry run) e `:299` (corrida real); `$M` em `:64-65`.
- **Facto:** a corrida real usa `--env-file infra/.env` (a `POSTGRES_PASSWORD` e tudo o resto, mas o importador só precisa do `DATABASE_URL`), corre como root, monta `backend/` **com escrita**, está na rede `outsy_default` e compila e executa no mesmo contentor, por isso o código compilado e as dependências (a cache `outsy-gomod`) veem as credenciais e a rede. É o mesmo padrão do `cmd/migrate`, mas aqui o processo lê um ficheiro de dados externo. O dry run está melhor (sem credenciais, sem rede de projeto, ficheiro `:ro`) mas também corre como root com `backend/` gravável.
- **Correção:** `-e DATABASE_URL` em vez do `--env-file` (o valor vem do ambiente do PowerShell), `--read-only --tmpfs /tmp`, `--cap-drop ALL --security-opt no-new-privileges`, `backend/` com `:ro` (como o comando de integração, que só escreve nas caches). Opcional: compilar num `docker run` sem credenciais e correr o binário noutro.
- **Como testar:** o comando corrige e continua a importar; `docker run ... sh -c 'touch /src/backend/x'` falha com "read-only".

### I6 (baixa): qualquer ficheiro pode reclamar o `source_key` de outro dataset, e sem data não há guarda. ABERTO

- **Ficheiros:** `validate.go:242` (`Sources[0].Dataset != SourceKey`), `query.sql:36-47`, `importer.go:235`.
- **Cenário:** a regra T5 garante que o ficheiro é coerente consigo próprio, não que `source_key` seja o dataset do ficheiro. Um ficheiro de outra extração (ou de um erro de cópia) com o mesmo `source_key` e `source_record_id` substitui nome, ponto, categoria, etiqueta e `sources` das linhas existentes. A guarda de antiguidade (`WHERE ... EXCLUDED.external_updated_at IS NULL OR ...`) deixa passar tudo o que vier **sem** `external_updated_at`, por isso omitir o campo é a forma de a contornar. Sem isto uma linha de outro dataset (outro `source_key`) nunca é substituída: confirmado pela chave do `ON CONFLICT`.
- **Correção:** uma flag obrigatória `-source-key X` que todos os registos têm de igualar (um ficheiro, um dataset), e contar no relatório os registos sem data. Opcional: recusar `external_updated_at` ausente quando a linha guardada já tem data (a decisão do David foi mantê-la; a contagem chega).
- **Como testar:** dois ficheiros com chaves diferentes: o segundo, com `-source-key` do primeiro, falha com `source_key_mismatch` por linha.

### I7 (baixa): a lista de inclusão do `stay` herda de antepassados. ABERTO

- **Ficheiros:** `mapping.go:67-76` (`categoryOf` devolve o primeiro rótulo mapeado do mais específico para o mais geral), `category_map.txt:76-81`, `validate.go:185-194`.
- **Cenário (depende da taxonomia da fonte, não verificado):** o registo tem principal `X` (não mapeada, por exemplo uma tipologia de casa de turismo rural) e a hierarquia `["lodging", "hotel", "X"]`, ou seja, uma etiqueta filha de uma das cinco permitidas. A caminhada para cima encontra `hotel` antes de `lodging`, devolve `stay`, e o registo entra. A README (`:276`) descreve esta herança de propósito para as outras categorias; para o `stay`, anula a lista de inclusão sempre que a taxonomia tiver uma etiqueta não permitida por baixo de uma permitida. O B1 (as três etiquetas) continua fechado, porque esse filtro corre sobre o caminho inteiro antes (`validate.go:181`).
- **Correção:** para `stay`, exigir que a **etiqueta principal** esteja na lista (`hotel`, `hostel`, `motel`, `resort`, `campground`) ou que esteja mapeada diretamente; uma principal não mapeada com `stay` ou `unlisted_stay` no caminho vai para `unlisted_stay_label`. Ou verificar na taxonomia real que as cinco não têm filhas (com os dados que o David tem, sem os pôr no repositório).
- **Como testar:** `TestValidate` com principal `unlisted_child`, hierarquia `["lodging","hotel","unlisted_child"]`, a esperar `ReasonUnlistedStayLabel`.

### I8 (info): TLS e papel da base de dados. Registo, antes de produção

- **Ficheiros:** `main.go:102-131`.
- **Facto:** o `DATABASE_URL` vem só do ambiente, nunca se imprime (as mensagens de `ParseConfig`, `NewWithConfig` e `Ping` são texto fixo, e o teste de integração confirma o URL e a palavra-passe fora da saída). O `pgx` assume `sslmode=prefer` quando o URL não diz: com um servidor remoto, um atacante na rede obriga a cair para texto simples. O comando não avisa nem recusa. Em local (rede do Compose) é aceitável. O importador usa o mesmo papel da BD que as migrações (dono das tabelas): um erro ou uma dependência comprometida pode fazer `DROP`. O `CLAUDE.md` já tem "roles separados antes de produção" como risco aceite.
- **Correção:** antes de produção, um papel `importer` com `INSERT, UPDATE, SELECT` em `places` e `sslmode=verify-full` no URL; o comando pode recusar `sslmode` diferente de `verify-full` quando o anfitrião não é `localhost` nem o nome do serviço do Compose.
- **Parâmetros do pool:** 2 ligações, ciclo de vida de 1 h, `ConnectTimeout` 10 s, `statement_timeout` igual ao `-batch-timeout` (milissegundos), `application_name` fixo. Um valor no URL ganha ao do código (`main.go:116`), por isso um URL com `statement_timeout=0` desliga o limite do servidor; o `context` de 30 s por lote continua a valer.

### I9 (info): caminho no erro, TOCTOU e limites

- **Caminho no erro:** `input.go:32`, `:39` e `:44` devolvem `fmt.Errorf("input file: %w", err)`, onde o `*PathError` leva o caminho que o operador passou (`open /in/places.ndjson`, ou `C:\Users\...` fora do Docker). É a entrada do próprio operador, não dado do registo, mas aparece em logs de CI. Trocar por texto fixo por tipo (`os.IsNotExist`, `os.IsPermission`) se se quiser a regra "nunca caminhos".
- **TOCTOU:** `Open` resolve os links, testa o `.git` sobre o caminho resolvido e depois abre esse caminho; a verificação de tipo e de tamanho usa o descritor (`f.Stat()`, bom) e a leitura tem o teto `capReader` (cobre um ficheiro que cresce). Entre o teste do git e a abertura, quem tiver escrita na pasta pode trocar o ficheiro ou um link. O modelo é o operador acidental, não um atacante local; fica como está, e o `os.SameFile` do I3 fecha o resto.
- **Links simbólicos:** um link dentro da pasta de dados para fora é seguido (aceite); um link fora que aponta para dentro do repositório é recusado (`EvalSymlinks` primeiro). No contentor, um link pode apontar para ficheiros do próprio contentor (por exemplo `/proc/self/environ`): é lido como NDJSON e rejeita-se por `malformed_json`, sem imprimir conteúdo.
- **Limites:** `-max-records`, `-max-file-mib`, `-timeout` e `-batch-timeout` só recusam valores não positivos. `int64(*maxFileMiB)<<20` pode dar a volta com valores absurdos (`main.go:67`); é flag do operador, sem consequência de segurança.

### I10 (info): decoder JSON

- **Chaves:** `DisallowUnknownFields` também vale dentro de `sources` (`SourceEntry` é uma struct). O `encoding/json` casa nomes **sem distinguir maiúsculas** (`"NAME"` entra em `name`) e, com chaves duplicadas, vale a última. Como o `Validate` corre sobre a struct final, não há bypass; só pode haver desencontro com o script do filtro (#59), se for em Python (que também deixa a última, mas distingue maiúsculas).
- **UTF-8:** o decoder substitui bytes inválidos por U+FFFD em silêncio, por isso `ReasonInvalidName` (`validate.go:220`) quase nunca dispara para bytes malformados; um nome com `\xff` entra com o carácter de substituição se houver uma letra ao lado.
- **Resto do que foi pedido (por leitura):** dados depois do valor (`dec.Token()` tem de dar `io.EOF`, um segundo objeto, `}`, `,` ou texto dão `malformed_json`); `NaN`, `Infinity` e aspas em falta são erros de sintaxe; `1e999` dá `UnmarshalTypeError`; coordenadas em falta viram `NaN` (`record.go:34-43`) e `ReasonInvalidCoordinates`; um `null` solto dá um registo vazio que o `Validate` recusa; aninhamento até ao limite de 10 000 do `encoding/json` cabe numa linha de 16 KiB sem custo relevante; o `unknown field` por prefixo da mensagem (`record.go:68`) só afeta o nome do motivo, nunca o conteúdo.
- **Linhas:** `lineReader` usa `ReadSlice` com um buffer de 16 KiB e salta o resto de uma linha longa sem a guardar (memória constante); `\r\n` aceite; uma linha longa conta como um registo (`line_too_long`) e entra no limite de registos.

### I11 (info): efeitos de reimportar

- `ingested_at = EXCLUDED.ingested_at` e a `SET` não têm `WHERE ... IS DISTINCT FROM`: cada reimportação reescreve todas as linhas (500 000 versões mortas do Postgres por corrida). Não é um problema de segurança; pesa no `autovacuum`.
- Duas corridas em paralelo no mesmo ficheiro não são impedidas (sem `pg_advisory_lock`): podem dar `40P01` (impasse), que o importador trata como erro fatal fixo (`importer.go:282-284`, exit 1). Sem corrupção.

## O que foi confirmado (por leitura)

### (1) Recusa do ficheiro de entrada

Dentro de uma árvore git (pasta ou ficheiro `.git`, também de um worktree, subir até à raiz, links resolvidos primeiro), não regular (diretório, `/dev/zero`, tipo verificado no descritor), maior do que o teto (`fi.Size()` e `capReader` com um byte de margem, `TestCapReader` cobre 10/10, 11/10, 0/0, 1/0). Em falta: FIFO (I3), links (sem teste), o caso Docker (I2).

### (2) Classificação dos erros

- `classify` só olha para o `*pgconn.PgError` (`errors.As`) e nunca para `Message`, `Detail`, `Where` ou `Hint`; o SQLSTATE tem de casar `^[0-9A-Z]{5}$` e a restrição `^[a-z0-9_]{1,63}$`; tudo o resto é `timeout`, `canceled` ou `other`.
- Classes 22 e 23 são "da linha": o lote é reenviado linha a linha, cada recusa conta em `DBErrorKinds` e as boas escrevem-se. Qualquer outra (08 ligação, 40 serialização e impasse, 42 esquema, 53 recursos, 57014 `statement_timeout`) é fatal (`importer.go:282-284`, `:295-298`), com o `ctx` a ter prioridade (`fatal`).
- **Registo hostil que pare, entre em ciclo ou esconda um erro:** a validação à entrada deixa passar só valores que a BD aceita (caixa de Braga, nome sem controlo, `sources` do charset), por isso um registo não produz 22 nem 23 sem uma regressão do validador ou da BD. Se produzir, o custo é 500 instruções por lote, no máximo `DefaultMaxDBErrors` (100) recusas antes de parar com `ErrTooManyDBErrors` (exit 1), 30 s por instrução e 30 min no total. Uma recusa sistemática (um `CHECK` novo) aparece como `23514 <restrição>` na contagem e pára às 101. Um 23 que seja bug do validador (por exemplo `places_no_private_lodging`) **aparece**, não se esconde. Resíduo: uma recusa isolada dá o mesmo código de saída (3) que uma rejeição de validação, que é o ponto já pendente.
- Um lote que falha deixa de ser escrito por inteiro e só se reenvia por linhas; as linhas anteriores da mesma ronda que já escreveram ficam escritas quando a corrida pára por `ErrTooManyDBErrors` (relatório parcial, dito na README).

### (3) O que o relatório e os erros nunca imprimem

- **Relatório:** inteiros, nomes de motivos (conjunto fixo), números de linha (3 por motivo), categorias (os 6 slugs), as três etiquetas do ADR 0008 (lista fixa), `<SQLSTATE> <restrição>`, e as etiquetas do `UnlistedStayLabels` (I4).
- **Erros do comando:** `ErrInsideRepo`, `ErrNotRegular`, `ErrInputTooLarge`, `ErrTooManyRecords`, `ErrRead`, `ErrCanceled`, `ErrRunTimeout` e `ErrDatabase` com o `kind` são texto fixo; o `ParseConfig`, o `NewWithConfig` e o `Ping` do `main.go` trocam o erro por frases fixas (o URL e o anfitrião não aparecem). Exceção: o caminho em I9.
- **Logging:** o pacote e o comando não importam `log` nem `slog`; só há `Fprint*` do relatório e dos erros. O requisito 1 da secção 11 (log só com código e restrição, teste com nome e coordenadas sentinela) cumpre-se em `TestNoRecordValueReachesTheOutput` e `main_test.go:68-69`. O `DETAIL` com a linha continua no log do Postgres (M2 da `0056`: `log_error_verbosity = terse` antes de produção).
- **Contadores por etiqueta:** limitados a 200 chaves mais `_other_labels` (`TestCountedLabelsAreCapped`); o charset vem do `Validate`; o conteúdo, em I4.

### (4) `UpsertPlace` com `RETURNING id, (xmax = 0) AS inserted`

- **Correção e fuga:** devolve um booleano calculado pelo servidor; não expõe nada além do que o cliente já enviou. Sem efeito lateral: é só uma expressão em `RETURNING`; a regra de ignorar (`pgx.ErrNoRows`) mantém-se igual, porque o `ON CONFLICT ... WHERE` que falha não devolve linha. `places_batch.go:42-50` converte `ErrNoRows` em `Ignored`, qualquer outro erro sai com a primeira falha intacta (`*pgconn.PgError`).
- **Guarda de antiguidade:** `WHERE places.external_updated_at IS NULL OR EXCLUDED... IS NULL OR EXCLUDED... >= places.external_updated_at`. Data nova nula atualiza os outros campos e mantém a guardada (`COALESCE`). `ingested_at` é a hora da última escrita, e **não** se mexe quando a guarda bloqueia. O `sources` é substituído, não fundido (README `:328`, decisão registada).
- **Outra fonte não é substituída:** a chave do conflito é `(source_key, source_record_id)`; um registo de outro `source_key` insere uma linha nova. Só o mesmo par é sobrescrito (I6). As linhas `[dev]` não têm `source_key`, e como os `NULL` não conflitam no único, o `ON CONFLICT` nunca as atinge; um nome começado por `[dev] ` é rejeitado no importador (`importer.go:235`, depois da normalização, por isso `[dev]  x` também), para que o `DELETE ... LIKE '[dev] %'` do seed não apague linhas reais. O importador não tem nenhum `DELETE`.
- **`source_key == sources[0].dataset`** (`validate.go:242`): o acesso a `Sources[0]` é seguro porque `marshalSources` exige 1 a 8 entradas antes. Mantém a coerência interna do ficheiro (I6 para o que falta).

### (5) B1 em qualquer posição da hierarquia

`validate.go:181` (`slices.ContainsFunc(path, isPrivateLodging)`) corre sobre a principal e todos os níveis, antes do mapeamento, com igualdade exata; `labelPath` falha fechada em qualquer etiqueta fora do padrão e em hierarquias com mais de 16 níveis. `rejectValidated` conta as três por etiqueta (`importer.go:132-137`) com a lista fixa, nunca com texto do ficheiro. `AllowPrivateLodging` não está ligado a flag nem a variável (`main.go` não lê nada além do `DATABASE_URL`). A lista de inclusão do `stay` (`category_map.txt:76-81`): `lodging` vai para `unlisted_stay`, cinco permitidas; o risco que sobra é o da herança (I7) e o da pergunta 12 do plano.

### (6) Ausência de dados pessoais

`Record` é o esquema: telefone, morada, site ou qualquer outra chave dão `unknown_field` e o registo não entra; `Candidate.Website` nunca é preenchido pelo importador (`record.go:44-49`). Resíduos já aceites na `0057` (T8): um nome com texto pessoal passa, um número só com dígitos cabe no `sources`.

### (7) DoS

Memória constante por linha (16 KiB), lote de 500 parâmetros, mapas do relatório limitados (motivos, linhas de amostra, etiquetas a 200), `statement_timeout` e `context` por lote, `-timeout` global, `-max-records`, pool de 2. Resíduo: I3 (FIFO).

## Por fechar

- **Antes do merge (barato):** I3 (`Stat` antes de `Open`, `stop()` no primeiro sinal), I4 (só contar etiquetas do vocabulário), I5 (`-e DATABASE_URL`, `--read-only`, `backend:ro`), I2 (um passo 0 na README).
- **Decisão do David:** I1 (contagem de linhas antigas excluídas, e onde fica a limpeza), I6 (`-source-key` obrigatório), I7 (principal na lista de inclusão, ou confirmar a taxonomia real).
- **Antes de produção:** I8 (papel `importer`, `sslmode=verify-full`, `log_error_verbosity = terse`).
- **A correr por quem tem Docker:** `go test ./...`, o comando de integração e o `FuzzRun`, `govulncheck` (normal e com `-tags integration -test`) e `gitleaks`, pelos comandos do `CLAUDE.md`. **Nenhum scanner correu na minha revisão.**
