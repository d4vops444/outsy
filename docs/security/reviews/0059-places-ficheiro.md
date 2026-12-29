# Revisão de segurança: issue #59, ficheiro de lugares reais

Data: 2026-12-29. Âmbito: alterações não commitadas (`infra/places/build_places_file.py`, `infra/places/test_build_places_file.py`, `docs/plans/59-places-dedupe.md`, `infra/places/README.md`, `backend/README.md`). Não li `data/`, `.env` nem `*.local*`. Não corri o script, os testes nem comandos de rede.

## Resumo

**Não há achados críticos nem altos.** Há 3 médios (disponibilidade e integridade do processo, sem fuga de dados) e 6 baixos.

Verificado e correto:

- **Dados pessoais (RGPD).** `read_table` só pede `id, geometry, names, confidence, operating_status, taxonomy, sources` (linha 112); telefones, sites, moradas e emails nunca são lidos. As chaves de saída são as 10 do `importer.Record`, e o Go rejeita qualquer outra (`DisallowUnknownFields`, `record.go`). Um teste compara as chaves com a struct Go. O alojamento de particulares é testado contra a etiqueta principal e todo o caminho da hierarquia, antes de qualquer outro filtro (linhas 121 a 123). Uma etiqueta fora de `[a-z0-9_]` (maiúsculas, espaços) falha fechado em `invalid_label`. Um teste compara a lista com a do Go. O risco dos nomes de empresa que são nomes de pessoas está documentado em `infra/places/README.md:167` e no plano.
- **Fugas no stdout.** Todas as chaves de contador são constantes (`left_out:<2 estados fixos>`, `merged:<regra>`, `written:<categoria>`). O campo `invalid` só leva o nome do campo e o motivo (`empty`, `too_long`, ou até 5 pontos de código `U+XXXX`; nunca o valor). A `SystemExit` da linha 60 só tem o número da linha. `release` só imprime o que casa com a data. Nenhum caminho imprime nomes, ids, coordenadas ou fornecedores.
- **Nomes de fornecedores.** Nas linhas novas (README a partir da linha 125, plano, script, testes) não há nenhuma menção nova ao agregador nem a fornecedores. As menções ao agregador nas linhas 3 e 30 do README já existiam. Os datasets dos testes são fictícios (`zzds`, `agg`).
- **Injeção.** Todas as linhas saem de `json.dumps` com chaves fixas: um nome não consegue partir a linha (`\n` e `\r` ficam escapados, e o nome é normalizado com `split()`). O importador repete todas as validações (padrões, 8 fontes, `source_key == sources[0].dataset`, nome, caixa, estado).
- **Docker (README:152 e seguintes).** Rede desligada, `--read-only`, `--cap-drop ALL`, `no-new-privileges`, utilizador 65534, limites de memória e pids, `timeout 900`, código, dados e mapa montados só de leitura, e só `data/places/build` com escrita. `python -I` evita o `sys.path` do diretório do script. O `.gitignore` tem `/data/`, por isso o ficheiro de saída, o `merges.local.txt` e os `.tmp-*` ficam fora do git. O `git check-ignore` do passo 2 está bem pensado, mas não o corri (o meu scope só deixa `git status|diff|log|show`).

## Médios

### M1. O `Copy-Item` copia um ficheiro antigo quando a corrida pára ou falha
`infra/places/README.md:152-153`. O script sai com 3 (mais de 1 % de valores inválidos), 124 (timeout) ou com uma exceção sem escrever o ficheiro novo, mas o `places.real.ndjson` de uma corrida anterior continua em `data/places/build/`. O PowerShell não pára quando o `docker run` falha, e o `Copy-Item` seguinte copia o ficheiro velho para `data/places/places.real.ndjson`. Cenário: o David corre outra vez com um Parquet novo e hostil, o script pára (como deve), e o importador carrega os dados da corrida anterior sem ninguém dar por isso. O mesmo vale para o `merges.local.txt`.
**Correção:** apagar `data/places/build/places.real.ndjson` e o `merges.local.txt` antes do `docker run`, e só copiar se `$LASTEXITCODE -eq 0` (ou montar `data/places/build` direto como destino e deixar o importador ler dali).
**Teste:** forçar o exit 3 (por exemplo, com um Parquet de teste com 2 % de ids inválidos) sobre um `build/` que já tenha ficheiro, e confirmar que não sobra nada para copiar.

### M2. Nomes sem limite de comprimento e células densas: custo quadrático no dedupe
`build_places_file.py:156-157` (o nome não tem teto), `:203` (`SequenceMatcher` é quadrático no pior caso), `:225-236` (para cada sobrevivente percorre todos os lugares livres da vizinhança 3x3 da mesma categoria), `:241-262` (`cross_category` tem o mesmo padrão). Cenário: um Parquet com dezenas de milhares de lugares da mesma categoria na mesma célula de 50 m com nomes diferentes, ou nomes de centenas de KB com pares dentro de 25 m, faz o dedupe demorar horas. A defesa existente é o `timeout 900` e `--memory 2g`: falha fechado e não escreve nada, por isso o risco é só de disponibilidade. Um nome com mais de 200 runas também acaba por ser recusado pelo importador (`MaxNameRunes`), mas só depois de gastar o tempo.
**Correção:** recusar e contar antes do dedupe os nomes com mais de 200 runas (`left_out:name_too_long`, igual ao Go) e limitar o número de lugares por célula e categoria (parar com contagem acima de, por exemplo, 5000), ou indexar o dedupe por `nn`.
**Teste:** um teste com 3000 lugares fictícios na mesma célula tem de acabar em menos de alguns segundos, e um nome de 201 runas tem de ser contado.

### M3. Ids repetidos desaparecem sem contagem (e o desempate fica dependente da ordem de entrada)
`build_places_file.py:214` (a chave de ordenação acaba em `id`), `:220-222` e `:225` (`taken` guarda ids). Se duas linhas do Parquet tiverem o mesmo `id` (duplicado do agregador ou dados hostis), a segunda é tratada como já tomada e some sem entrar em nenhum contador, o que contradiz a regra "nada omitido em silêncio" do plano. Como o `id` empata, a que sobrevive depende da ordem de leitura, o que quebra o determinismo prometido ("mesma entrada, mesmo ficheiro"), pelo menos entre Parquets com linhas reordenadas.
**Correção:** em `prepare`, contar os ids repetidos (`left_out:duplicate_place_id`) e ficar com um critério estável (por exemplo, o de maior confiança e depois mais fontes, em ordem determinista), ou parar se houver algum.
**Teste:** duas linhas com o mesmo id, em ordens diferentes, dão o mesmo ficheiro e `duplicate_place_id: 1` no relatório.

## Baixos

### B1. O relatório diz que conta o que o importador recusaria, mas há recusas que não conta (e não entram no limite de 1 %)
`build_places_file.py:135-139`, `:156-161`. Fica por contar: nome com mais de 200 runas, hierarquia com mais de 16 entradas (`maxHierarchy`) e nome a começar por `[dev] ` (o importador rejeita com `dev_name`). O importador conta-os (o dry-run mostra), por isso não há perda silenciosa, mas o limite de 1 % não os vê. **Correção:** contá-los no script com os mesmos motivos do Go.

### B2. `merges.local.txt` pode levar caracteres de controlo e o caminho não é verificado
`build_places_file.py:336-342`, `:350`. O nome só passa por `split()`, por isso guarda ESC, bidi (U+202E) e outros Cc/Cf (o Go retira-os, o script não). Se o David fizer `Get-Content` no terminal, as sequências de escape são interpretadas (reescrever o ecrã, esconder texto). Além disso `--merges-out` aceita qualquer caminho: um erro de digitação (por exemplo, `infra/places/merges.txt`) deixa nomes numa pasta versionada e fora do `*.local*`. **Correção:** substituir `unicodedata.category(c)[0] == "C"` por `?` ao escrever, e recusar um `--merges-out` cujo nome não contenha `.local.` ou que esteja fora de `data/` (o README já usa `data/places/build/merges.local.txt`).

### B3. Ficheiros `.tmp-*` e durabilidade da escrita
`build_places_file.py:286-295`. O `timeout 900` envia SIGTERM e o Python morre sem correr o `except`, por isso fica um `.tmp-xxxx` com o ficheiro parcial (ou com nomes) em `data/places/build/` (ignorado pelo git, mas é lixo com dados). Também falta `f.flush(); os.fsync()` antes do `os.replace` (um corte de energia pode deixar um ficheiro vazio no lugar do bom). **Correção:** `signal.signal(SIGTERM, ...)` que lance `SystemExit`, e `fsync`; ou limpar `build/.tmp-*` antes da corrida.

### B4. Robustez perante dados hostis do Parquet (sem fuga, só falha)
`build_places_file.py:138` (um `None` na hierarquia dá `TypeError` em `LABEL_RE.fullmatch`), `:113` (uma geometria WKB inválida levanta `GEOSException`), `:328-329` (o número de chaves `chars:U+...` em `invalid` é ilimitado: um Parquet hostil pode produzir milhões de linhas no stdout), `:356` (`\d{4}-\d{2}-\d{2}\.\d+` aceita dígitos Unicode e um sufixo sem limite). Em todos os casos o script falha fechado e nada é impresso além do tipo de erro, mas uma linha má mata a corrida inteira em vez de ser contada. **Correção:** tratar o `None`/não-string e a geometria inválida como `left_out:invalid_*`, limitar o `invalid` a, por exemplo, 50 chaves (agrupando o resto em `other`) e usar `re.ASCII` com `\d{1,6}` no `release`.

### B5. O passo de testes monta o repositório inteiro (README:159)
`-v "${PWD}:/repo:ro"` leva `data/` (os dados em bruto com telefones, sites e moradas), `infra/.env` e `.git` para dentro do container. Está mitigado por `--network none`, `:ro`, `--cap-drop ALL` e por o código ser do próprio repositório, mas é mais do que os testes precisam. **Correção:** montar só `infra/places` e `backend/internal/places` (mais `backend/internal/places/importer` e o `category_map.txt`, que os testes leem) nos mesmos caminhos relativos; não afeta `ROOT = parents[2]`.

### B6. Minimização de leitura da coluna `names`
`build_places_file.py:112`. Pede o struct `names` inteiro (`common`, `rules`, `primary`), mas só usa `primary`. Não sai para o ficheiro, por isso não é uma fuga, só dados lidos a mais (e mais memória). **Correção a verificar:** `columns=["names.primary"]` (suportado em pyarrow recente; não verifiquei na versão fixada).

## Notas (sem ação)

- A exclusão do alojamento de particulares só olha para a etiqueta principal e o caminho `hierarchy` (como o ADR 0008 manda), não para etiquetas alternativas da fonte. Uma exclusão por lista continua a deixar passar uma etiqueta nova (consequência já registada no ADR).
- O importador não apaga linhas que faltem no ficheiro (não há `DELETE` em `importer/`), por isso um ficheiro vazio ou truncado não apaga o catálogo. O script devolve 0 com zero candidatos; convém ao menos que o README mande verificar `written` e o dry-run antes de importar.
- Um lugar real cujo nome comece por `[dev] ` é recusado pelo importador (`dev_name`) e o `DELETE ... LIKE '[dev] %'` do David só apagaria as linhas que o seed criou, por isso não há conflito.

## Não verificado

- O `--check-names` do spike (precisa do ficheiro local de palavras, que não posso ler, e o meu Bash não corre Python). Fiz só uma pesquisa por nomes genéricos de grandes fornecedores nos ficheiros alterados: sem resultados nas linhas novas.
- O `gitleaks` não está instalado neste ambiente (exit 127), por isso não corri o scanner de segredos; também não corri `git check-ignore` (fora da lista de comandos permitidos). O `.gitignore` tem `/data/` (linha 32) e `infra/places/*.local*` (linha 38).
- Os testes, o script e o dry-run do importador (nada executado; revisão estática).
- O comportamento real do `pyarrow` fixado com Parquets malformados (UTF-8 inválido, structs nulos).
