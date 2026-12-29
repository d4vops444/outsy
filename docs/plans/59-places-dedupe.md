# Plano #59: ficheiro de lugares reais, dedupe e importação

Estado: aprovado pelo David (sem passar pelo `architect`). Depende de #55 (spike), #57 (taxonomia), #58 (importador), #60 (categoria na API).

## Objetivo

Gerar `data/places/places.real.ndjson` (fora do git) com os lugares reais da caixa de Braga, sem duplicados óbvios, importá-lo com o importador da #58 e vê-los no mapa. O resultado é determinista: a mesma entrada dá o mesmo ficheiro e os mesmos ids, por isso a segunda importação dá `inserted: 0`.

## Decisões fechadas

- **Área:** a caixa do spike (`-8.79,41.28,-8.07,41.80`), a mesma dos tiles e da validação do importador.
- **Fonte:** só o tema de lugares do agregador, release `2026-11-18.0`, com as proteções do spike (tmpfs de 200 MB, timeout, sem rede na análise). Os temas da natureza complementar ficam de fora (licença diferente).
- **Confiança mínima:** 0,7; 0,5 em Natureza. Só `operating_status = open`.
- **Alojamento de particulares fora** (ADR 0008): as três etiquetas, em qualquer nível do caminho. A lista do script é testada contra a do Go.
- **Categoria:** vem sempre de `backend/internal/places/category_map.txt` (fonte única, #57). O script lê esse ficheiro; não há segunda tabela.
- **Nomes de fornecedores:** nunca em ficheiros versionados, issues, PRs ou commits. Correr o `--check-names` do spike antes de cada commit.
- **Sem dependências novas:** `pyarrow` e `shapely` (já fixados por hash) e a biblioteca standard.

## Campos

Entram só as chaves do `importer.Record`: `source_key`, `source_record_id`, `name`, `lon`, `lat`, `label`, `hierarchy`, `confidence`, `operating_status`, `sources` (`dataset`, `id`, `license`). Não há campo para telefone, site ou morada, e o script nem os lê.

- `source_record_id` é o id do próprio lugar no agregador (estável entre corridas, formato seguro).
- `source_key` é o dataset da primeira entrada de `sources` válida do sobrevivente.
- O nome é o dado mais sensível: o alojamento privado está excluído, mas um nome de empresa pode ser um nome de pessoa e isso não se deteta. Risco aceite e anotado no README.

## Dedupe (conservador: na dúvida, não junta)

Compara só lugares da **mesma categoria**. O nome é normalizado como no spike (minúsculas, sem acentos, só letras e dígitos; menos de 2 caracteres não conta).

| Regra | Condição |
|---|---|
| Nome igual | nome normalizado igual e distância ≤ 50 m |
| Nome quase igual | similaridade ≥ 0,92 (`difflib`), distância ≤ 25 m, **mesma etiqueta principal**, pelo menos 8 caracteres e **os mesmos números** |

**Sem encadeamento:** os lugares ordenam-se por confiança (maior primeiro), depois mais fontes, depois `id`. Cada um ainda livre torna-se sobrevivente e absorve só quem cumpre a regra **em relação a ele**, nunca a um vizinho intermédio. Três lugares em linha a 40 m: se o do extremo sobrevive, só absorve o do meio; se o do meio sobrevive, absorve os dois.

Os `sources` do sobrevivente passam a ser a união das fontes do grupo (o primeiro é o do sobrevivente, o resto ordenado, no máximo 8; o que for cortado é contado).

**Exemplos que não juntam:** "Hotel X" e "Hostel X" (etiquetas diferentes), "Padaria Y 1" e "Padaria Y 2" (números), a mesma cadeia a 200 m, "Pastelaria Doce Lar" e "Pastelaria Doce Lar Lda" (similaridade 0,919, abaixo de 0,92).

**Mesmo nome a ≤ 50 m com categorias diferentes:** não junta; o relatório conta os pares e os lugares envolvidos, para o David decidir com o número.

## Valores inválidos nas fontes

Nada se omite em silêncio. Cada valor que não cumpra os padrões do importador (`dataset`, `id`, `license`, e o id do lugar) é contado por campo e por motivo (vazio, comprido demais, ou os pontos de código dos caracteres proibidos), sem nunca mostrar o valor. Uma entrada inválida deixa de ser usada, mas fica contada; um lugar sem nenhuma entrada válida não é escrito e fica contado. **Se os lugares afetados passarem de 1 % dos candidatos, o script pára sem escrever o ficheiro** e mostra os padrões.

## Relatório (só contagens)

Linhas lidas; excluídos por motivo (alojamento privado, estado, confiança, categoria não importável, fora da caixa, sem nome, etiqueta inválida); afetados por valores inválidos; duplicados juntados por regra; pares de categorias diferentes; fontes cortadas; lugares escritos por categoria; SHA-256 da entrada e da saída. Os exemplos de junções (com nomes) vão só para um ficheiro local em `data/`, nunca para o git.

## Ficheiros

- Novos: `infra/places/build_places_file.py`, `infra/places/test_build_places_file.py`, este plano.
- Alterados: `infra/places/README.md` (comandos, nota sobre nomes de empresa), `backend/README.md` (uma frase).

## Testes (só dados fictícios)

Categoria vinda do `category_map.txt`; filtros de confiança e estado; as três etiquetas privadas; cada regra de dedupe e cada exemplo da tabela; três lugares em linha a 40 m; categorias diferentes contadas e não juntadas; escolha do sobrevivente e união das fontes; valores inválidos contados e o limite de 1 %; determinismo (duas corridas, mesmos bytes); chaves de saída iguais às do `importer.Record`; nenhum campo de contacto na saída.

## Verificação

Dry-run do importador sobre o ficheiro real (só contagens). A importação real e o `DELETE` das linhas `[dev]` correm pelo David. Depois: ronda do `security-reviewer` e do `code-reviewer`.

## Descoberta durante a execução

O estado de funcionamento (`operating_status`) vem **ausente em cerca de 99 % dos registos**; só os fechados estão marcados. O importador só aceita `open`. Decisão tomada na execução: os fechados ficam de fora, um estado ausente é escrito como `open`, e o relatório conta quantos lugares escritos estão nesse caso (`written_status_absent_as_open`). Um valor desconhecido (nem `open`, nem fechado) fica de fora. Rever se o importador passar a aceitar estado ausente.
