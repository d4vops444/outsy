# Revisão de segurança: #57 taxonomia e validador dos sítios

- **Branch:** `feat/57-places-taxonomy` (diff e ficheiros novos, não commitados)
- **Âmbito:** `backend/internal/places/` (`category.go`, `mapping.go`, `normalize.go`, `validate.go`, `category_map.txt`, os testes unitários, `drift_integration_test.go`), `backend/go.mod`, `backend/README.md`. Referências: `docs/plans/56-places-categorias.md` (secção 11), ADR 0008, `db/migrations/00003_places_provenance.sql`, revisão `0056`.
- **Revisor:** agente `security-reviewer`
- **Data:** 2026-12-20
- **Nota de leitura:** o pacote ainda não é importado por nenhum código (`grep` por `internal/places"` sem resultados). Tudo o que segue é risco para a issue da importação (#58), não para o que corre hoje.

## Veredicto

**Não bloqueia o merge.** Não há achados críticos nem altos, nem endpoint, SQL, rede ou logging novos. O B1 fica fechado **no validador** para o caminho inteiro da taxonomia, com falha fechada em qualquer etiqueta fora do formato. O que sobra são limites já aceites (T1) e endurecimentos baratos (T2 a T7).

| Id | Severidade | Tema | Estado |
|---|---|---|---|
| T1 | Média | `lodging stay` é um saco-cheio: só as três etiquetas ficam de fora | Aberto, aceite no ADR (pergunta 12 do plano por decidir) |
| T2 | Baixa | `NormalizeURL` aceita `0x7f.0.0.0x1`, contra o que o comentário diz | Aberto |
| T3 | Baixa | O teste de deriva lê só a `00003`, e nada prova que o que o `Validate` aceita a BD aceita | Aberto |
| T4 | Baixa | Nome só com invisíveis que não são `Cf` passa; sem teto em bytes antes de normalizar | Aberto |
| T5 | Baixa | B3 (0056) fechado só no Go; a BD continua a aceitar `' '` | Aberto (parte do B3) |
| T6 | Baixa | O texto do `AllowPrivateLodging` exagera a rede da BD, e o site passa com o opt-in | Aberto |
| T7 | Baixa | Tolerância de +24 h congela a linha até 24 h | Aberto |
| T8 | Info | `BragaBox` mutável; `sources` não cruzado com a chave; contagens; nomes; fornecedor | Registo |

## O que foi verificado e como

- **Lido pelo revisor:** todos os ficheiros de `backend/internal/places/` (código, testes, `category_map.txt`, teste de deriva), o diff de `go.mod` e do `README.md`, a `00003`, a secção 11 do plano, a revisão `0056` (formato e itens B1 a B3, M2) e `go.sum` (linhas do `x/text`).
- **Não lido, por regra:** `data/` e qualquer `*.local*`.
- **Não executado, e porquê:**
  - testes unitários, de integração e fuzz: o hook não deixa correr Go nem `docker`. **Os resultados de teste que o README ou o backend-dev comuniquem não são corridas minhas.** As conclusões abaixo sobre o comportamento (por exemplo T2) vêm de leitura do código e da stdlib, não de execução;
  - `govulncheck`, `gitleaks`, `osv-scanner`: tentei `govulncheck -version`, `gitleaks version` e `osv-scanner --version`; os três devolvem "command not found" (só existem dentro do Docker). **Nenhum scanner correu.** O CI corre o `govulncheck` com e sem a tag `integration`.
- **Nomes de fornecedor ou dataset:** nenhum no diff nem nos ficheiros do pacote (pesquisa por nomes de fornecedores e de licenças de dados). Os fixtures usam `dataset_a`, `rec_1`, `Cafe Central`, `CC0-1.0`, `GPL-2.0+`. Duas menções a um mapa aberto no `README.md` (secção do seed) já lá estavam e ficam fora do diff; o critério C7 do plano vale só para código e testes. O vocabulário do `category_map.txt` é, ele próprio, característico de uma fonte, mas sem a nomear.

## Threat model (STRIDE)

| Ameaça | Estado |
|---|---|
| Spoofing | Não se aplica (função pura, sem auth) |
| Tampering | O `sources` sai de uma struct de 3 campos, com o mesmo charset e tamanho do `CHECK`. Resíduo: nada cruza `sources[].dataset` com o `source_key` (T8) |
| Repudiation | `Reason` é um enum estável, serve de contador. Sem valores |
| Information disclosure | Filtro do alojamento de particulares sobre o caminho inteiro (B1). `Reason`, erros do `mapping.go` e o `panic` do arranque só levam enum, número de linha ou texto fixo. Resíduos: T1, T4 (nome), T6 |
| Denial of service | Limites verificados antes de qualquer ciclo: 16 níveis de hierarquia, 64 bytes por etiqueta, 8 `sources`, 2048 bytes de URL. Regex do Go (RE2, tempo linear). Resíduo: o nome não tem teto em bytes (T4) |
| Elevation of privilege | Nada de novo. `AllowPrivateLodging` é um campo de `Options`, desligado por omissão (T6) |

## Achados

### T1 (média, aceite): `lodging stay` não é uma lista de inclusão. ABERTO

- **Ficheiro:** `backend/internal/places/category_map.txt:72` (`lodging stay`), `mapping.go:13-15`.
- **Cenário:** o validador exclui exatamente três etiquetas. Qualquer outra variante de alojamento de particulares que a fonte traga como filha de `lodging` (as que a pergunta 12 do plano lista: B&B, cottage, cabin, lodge) herda `stay` e é importada, com nome e coordenadas da casa de uma pessoa. A BD também não a apanha: o `CHECK` só olha para a etiqueta principal. É o B1 da `0056` e está escrito no ADR 0008 (lista de exclusão, não de inclusão), mas o validador era o sítio onde se podia fechar de graça.
- **Correção:** trocar o `lodging stay` por uma lista explícita das tipologias de `stay` que se aceitam (inclusão), deixando o resto em `other`; ou, no mínimo, decidir a pergunta 12 antes de a #58 correr em dados reais. O parser já suporta `other` explícito (para parar o percurso).
- **Como testar:** teste do `Validate` com cada tipologia da pergunta 12, como principal e debaixo de `lodging`, a esperar `ReasonUnmappedCategory`; e o teste existente de que `hotel` continua `stay`.

### T2 (baixa): `NormalizeURL` aceita `https://0x7f.0.0.0x1/`. ABERTO

- **Ficheiro:** `normalize.go:73-77` (e o comentário em `:50-51`: "IP addresses (dotted, shortened or hex) are refused").
- **Cenário (por leitura, não executado):** o último rótulo, `0x1`, contém a letra `x`, por isso passa o teste `strings.ContainsAny(last, "abc...z")`. O `hostRE` aceita `0x7f`, `0`, `0`, `0x1`. Num navegador (parser WHATWG) um último rótulo `0x1` torna o anfitrião um IPv4 (127.0.0.1). O teste só cobre `0x7f.0.0.1` (último rótulo `1`, recusado por outra razão). Hoje o URL não é guardado nem pedido por ninguém (D6 do plano), por isso o impacto é nulo; fica a armadilha para quando existir `website_url`.
- **Não substitui um filtro de SSRF:** nomes que resolvem para o interior (`*.localhost`, DNS de caracteres universais para 127.0.0.1, `.local`) também passam. O comentário devia dizê-lo; um worker que faça pedidos tem de validar o IP resolvido (regra "lista de domínios permitidos" do `CLAUDE.md`).
- **Correção:** exigir que o último rótulo **comece** por letra (um TLD nunca começa por dígito; `xn--` começa por letra): por exemplo `last[0]` entre `a` e `z`. Acrescentar o comentário sobre SSRF.
- **Como testar:** casos `https://0x7f.0.0.0x1/`, `https://1.2.3.0xa/` e `https://127.0.0.1.0xff/` recusados em `TestNormalizeURL`; o fuzz já existente a correr 20 s.

### T3 (baixa): o teste de deriva é cego a migrações futuras e ao sentido contrário. ABERTO

- **Ficheiro:** `drift_integration_test.go:19-28` (lê só `00003_places_provenance.sql`) e `:45-73`.
- **Cenário:** a regra da `0056` (B4, B6) é que, depois do merge, qualquer mudança aos `CHECK` vai numa `00004`. Se a `00004` mudar a lista das três etiquetas, os limites do `sources` ou os slugs, e o Go não acompanhar, o teste continua verde porque compara com um ficheiro que já não é a verdade. Também não compara as chaves do `sources` (`dataset`, `id`, `license`, as tags JSON de `SourceEntry`), e um `CHECK` posto em comentário SQL continuaria a dar correspondência.
- **O que o teste apanha bem:** a lista das três etiquetas e as categorias em ambos os sentidos, o padrão da etiqueta, o do valor do `sources` e o intervalo 1 a 8, lidos da `00003`.
- **Correção:** comparar com a BD migrada (`pg_get_constraintdef` dos `CHECK`, num container como o dos outros testes de integração), e um teste de ida e volta: passar cada `Place` aceite por `db.UpsertPlace` (incluindo 128 caracteres, `/` e `+` no `sources`, 8 entradas) e confirmar que a BD aceita. O `TestPlaceFitsUpsertPlaceParams` só prova que os tipos encaixam.
- **Como testar:** acrescentar uma `00004` de teste que mude uma das três etiquetas e confirmar que o teste fica vermelho.

### T4 (baixa): nomes só com invisíveis e sem teto em bytes. ABERTO

- **Ficheiro:** `normalize.go:26-43`, `validate.go:186-195`.
- **Cenário 1:** só se removem `Cc`, `Cf` e espaços. Um nome feito só de U+3164 (Hangul Filler), U+2800 (braille em branco), U+115F, U+1160 ou U+FFA0 não é espaço nem `Cf`: passa o `ReasonEmptyName` e aparece como um sítio sem nome visível. Combinantes (`Mn`) também não têm teto além das 200 runas. (Por leitura, não executado.)
- **Cenário 2:** `utf8.ValidString` e o `normalizeName` percorrem a string inteira, e o `norm.NFC.String` copia-a, antes de o teto de 200 runas ser aplicado. Um campo de megabytes custa memória e tempo por registo. A fonte é um ficheiro de dados, não um utilizador, por isso é baixo.
- **Correção:** recusar `len(c.Name) > 1024` (ou `8*MaxNameRunes`) antes de normalizar; exigir, depois, pelo menos uma runa que seja letra ou número (`unicode.IsLetter` ou `IsNumber`).
- **Como testar:** nomes `"ㅤ"`, `"⠀⠀"` e `strings.Repeat("a", 5_000_000)` dão `ReasonEmptyName`, `ReasonEmptyName` e `ReasonNameTooLong`.

### T5 (baixa): B3 só fechado no validador. ABERTO (parte do B3 da `0056`)

- **Ficheiro:** `validate.go:23` (`keyPattern`) e a `00003` (`:5` e `:7`, inalteradas, `<> ''`).
- **Estado:** o Go já impõe `^[A-Za-z0-9._:-]{1,128}$` a `source_key` e a `source_record_id`, e os testes cobrem vazio, espaços, espaço interno, `\n` final, `|`, não-ASCII, 128 e 129 e um registo serializado. A BD continua a aceitar `' '` e texto livre: quem escrever sem passar pelo `Validate` (um script, outro importador, uma linha à mão) não tem rede. O comentário diz "B3 of review 0056" como se estivesse fechado.
- **Correção:** mover o B3 para uma `00004` com `NOT VALID` e `VALIDATE`, com o mesmo regex (e acrescentá-lo ao teste de deriva, T3). Até lá, dizer no README que a rede está só no Go.
- **Como testar:** `source_key = ' '` e `source_record_id` com 129 caracteres dão `23514` num `INSERT` direto.

### T6 (baixa): o que o `AllowPrivateLodging` faz de verdade. ABERTO

- **Ficheiros:** `validate.go:88-95` (comentário), `backend/README.md` (linha "Private lodging is off by default"), ADR 0008.
- **Facto:** o opt-in só tira o teste do Go (`validate.go:157`). Desligado por omissão (valor zero de `Options`), e nada o liga hoje. A afirmação "the database still refuses the three labels" **só vale para a etiqueta principal**: o `places_no_private_lodging` olha para `source_label`, e a hierarquia não é guardada. Com o opt-in, um registo cuja principal seja `hotel` e cuja hierarquia tenha `guest_house` passa o Go e a BD, sem rede nenhuma. Além disso, o `Place.WebsiteURL` de uma casa particular sai normalizado (a D6 diz que o site é dado pessoal nesse caso).
- **Correção:** acertar os três textos ("recusa a etiqueta principal"); com o opt-in ligado, não devolver `WebsiteURL`; na #58, não ligar o campo a variável de ambiente nem a flag de linha de comandos sem o ADR com a base legal.
- **Como testar:** teste do `Validate` com opt-in, principal `hotel` e hierarquia com `guest_house`, a documentar o comportamento escolhido; e `grep -rn AllowPrivateLodging backend/` a mostrar só o pacote e os testes.

### T7 (baixa): a tolerância de +24 h congela a linha. ABERTO

- **Ficheiro:** `validate.go:27` e `:270-284`.
- **Cenário:** uma data de fonte 23 h no futuro passa. O `UpsertPlace` só deixa uma data nova substituir a guardada se for maior ou igual (M3 da `0056`), por isso essa linha fica sem atualizações legítimas até o relógio chegar lá, até 24 h. Uma data do passado muito antigo não faz mal (nunca bloqueia). Um relógio da máquina do importador atrasado mais de 24 h rejeita tudo em massa (`invalid_updated_at`, falha fechada).
- **Correção:** tolerância de minutos (por exemplo 5), ou "cortar a `now`" em vez de aceitar. Dar o aviso nos contadores se `invalid_updated_at` for muitos.
- **Como testar:** teste de integração: gravar com `now+23h`, depois com `now-1h` na mesma chave, e confirmar o que se escolheu (ignorado ou atualizado).

### T8 (info): registos

- **`BragaBox` é uma variável exportada e mutável** (`validate.go:16`). Qualquer pacote a pode alterar e mudar a caixa por omissão do `Validate` para todos. Passar a função ou a campo não exportado.
- **`Validate` não cruza `Sources` com a chave:** nada exige `Sources[0].Dataset` coerente com `SourceKey`, nem `Sources[0].ID` com `SourceRecordID`. É o resíduo 4 do M3 da `0056` e o ponto 7 da secção 11; fica para a #58, ou uma verificação de duas linhas aqui.
- **`invalid_label` esconde variantes:** `Guest_House`, `guest-house` ou `guest_house ` são recusados como `invalid_label` e não como `private_lodging` (falha fechada, bem). As contagens por etiqueta do ADR 0008 ficam por baixo; a #58 deve contar o `invalid_label` à parte e olhar para ele.
- **Nomes:** o validador não olha para o conteúdo do nome. Um nome com telefone, e-mail ou morada passa, e o nome de uma pessoa também (a barreira é a etiqueta, não o nome). Aceite: é o nome de um negócio público; só se fecha com revisão dos dados.
- **`sources` com dígitos:** continua a caber um telefone só com dígitos, `+` e `:` (por exemplo `tel:+...`). Resíduo já aceite no M1 da `0056`.
- **URL com `?` e `\`:** o `NormalizeURL` conserva a query tal como veio (caracteres ASCII imprimíveis, incluindo `"`, `<`, `\`). Não faz mal enquanto não for guardado; se vier a ser, ou se corta a query ou se escapa na saída (o Vue já escapa). Anfitriões em `xn--` aceitam-se (risco de homógrafos, sem uso hoje).
- **Pacote sem consumidores:** como nada o importa, a #58 tem de lhe ligar o M2 da `0056` (log só com código e nome da restrição); este pacote não regista nada.

## O que foi confirmado (por leitura)

### (1) B1: alojamento de particulares

- **Caminho inteiro:** `labelPath` (`validate.go:225-237`) junta a principal e todos os níveis da hierarquia, e `slices.ContainsFunc(path, isPrivateLodging)` (`:157`) corre antes de qualquer mapeamento. Cobre principal, meio e topo; os testes `:156-170` fixam-no.
- **Truques:** cada etiqueta tem de casar `^[a-z0-9_]+$` e ter no máximo 64 bytes **antes** da comparação exata, por isso maiúsculas, espaços, `\n` final (o `$` do Go só casa no fim do texto), hífen, `|`, vazio, Unicode (cirílico, largura total, `Cf`) e NUL são `ReasonInvalidLabel`: falham fechadas e nunca chegam a ser aceites. Uma hierarquia com mais de 16 níveis é **recusada**, não truncada, por isso nenhuma etiqueta escapa por estar no 17.º lugar. Hierarquia vazia ou nula funciona.
- **Mapeamento:** `parseMapping` recusa as três etiquetas (com qualquer categoria, incluindo `other`), duplicados, categorias desconhecidas e etiquetas fora do formato; `category_map.txt` não as tem (verificado a ler o ficheiro); `TestParseMapping` e `TestCategoryMapData` cobrem-no. O `mustParseMapping` só faz `panic` com dados da compilação, e a mensagem só tem número de linha e texto fixo.
- **Opt-in:** desligado por omissão; o que faz de verdade, em T6.
- **Fora de alcance, em T1:** variantes não listadas.

### (2) B3

Charset `[A-Za-z0-9._:-]`, 1 a 128, em `source_key` e `source_record_id`; só espaços, espaço interno, `\n`, `|` e não-ASCII recusados, e o erro (`ReasonInvalidSourceKey`, `ReasonInvalidSourceRecordID`) não leva o valor. Falta a BD (T5).

### (3) Ausência de dados pessoais

- `Reason` é um `int` com nome fixo em `reasonNames`; `Validate` devolve `Place{}` quando rejeita (testado, `validate_test.go:231`); o pacote não importa `log`, `slog` nem `fmt` fora do `mapping.go`, onde as mensagens são fixas.
- `Candidate` não tem campo de registo bruto e `Place` só tem o que o `UpsertPlace` recebe, mais o site (não guardado, D6).
- O `sources` é `json.Marshal` de uma struct de 3 campos com valores validados por `^[A-Za-z0-9._:/+-]{1,128}$`: sem espaço, chaveta, aspa nem vírgula, um registo serializado não cabe.
- Resíduos: T4, T6, T8.

### (4) Tratamento de input

- **Nome:** UTF-8 inválido recusado; `Cc` (incluindo NUL, escape, DEL, C1), `Cf` (largura zero, bidi, BOM, etiquetas) e espaços tratados; NFC no fim; limite de 200 runas depois de normalizar, sem truncar. Resíduos em T4.
- **URL:** só `https`, tudo em minúsculas, sem userinfo, porta (incluindo `:` vazio), forma opaca (`https:x`), IPv6 (`Host != Hostname()`), `javascript:` e `data:` (esquema), `\` no anfitrião (`hostRE`), espaços e bytes fora de `0x21-0x7e`, ponto final, rótulo com 64, IDN fora de punycode e controlo depois de descodificar o caminho e a query. O limite de 2048 bytes vem antes do `url.Parse`. Resíduo: T2.
- **ReDoS:** os três regex do `validate.go` e o `hostRE` são do `regexp` do Go (RE2, tempo linear); o `like_regex` da BD é um padrão de uma classe com contador, sem aninhamento ambíguo.
- **Pânicos:** sem indexação fora do limite (`host[LastIndexByte+1:]` com `-1` dá `0`; `https://` e `https:///x` dão `host == ""`, que falha o `hostRE` e é recusado); `Reason` fora do intervalo devolve `"unknown"`; `now == nil` usa `time.Now`.
- **`go:embed`:** ficheiro dentro do pacote, lido em tempo de compilação; ordem de inicialização do `categoryMap` resolvida pela análise de dependências do Go (`privateLodgingLabels` e `labelRE` inicializam antes). Um BOM ou uma linha mal formada fazem o arranque falhar, em vez de aceitar de mais.
- **Tempo:** `normalizeUpdated` devolve UTC, recusa zero e mais de 24 h à frente; T7.

### (5) Cadeia de fornecimento

`golang.org/x/text v0.45.0` passou de indireto a direto no `go.mod` (a mesma versão, sem alterações ao `go.sum`: as duas linhas `h1:` e `/go.mod` já estavam, linhas 165-166). Só se usa o `norm`. Nada novo na árvore de dependências. Vulnerabilidades: **`govulncheck` não corrido**, por isso não posso afirmar que a 0.45.0 esteja limpa; o CI corre-o a cada PR.

### (6) Coerência com os `CHECK`

Slugs das categorias, as três etiquetas, o padrão da etiqueta `^[a-z0-9_]+$`, o padrão dos valores do `sources` e o intervalo 1 a 8 estão iguais ao SQL e comparados pelo `TestSQLConstraintsMatchGo`. Diferenças de propósito (o Go mais estrito): teto de 64 bytes na etiqueta e padrão das chaves, que a BD não tem (T5). O teste só corre com `-tags integration` e a pasta `db/migrations` montada (o CI faz checkout completo, por isso corre; o comando unitário do README não). Limites do teste em T3.

## Por fechar

- **Antes do merge (barato):** T2 (um teste e uma linha), T4 (teto em bytes e "tem de ter letra ou número"), T6 (três textos).
- **Decisão do David:** T1 (lista de inclusão para `stay`, ligada à pergunta 12); T5 (`00004` com o regex, junto com o B2 e o O1 da `0056`).
- **Na #58:** T3 (BD migrada e ida e volta), T7, o cruzamento do `sources` com a chave (T8) e os requisitos 1 a 9 da secção 11 do plano que este pacote não cobre (M2, `pgx.ErrNoRows`, apagar linhas cuja etiqueta passa a excluída, migrações com `NOT VALID`, ADR da fonte).
- **A correr por quem tem Docker:** os testes (`go test ./internal/places`, e a integração), `govulncheck` (normal e com `-tags integration -test`) e `gitleaks`, pelos comandos do `CLAUDE.md`.
