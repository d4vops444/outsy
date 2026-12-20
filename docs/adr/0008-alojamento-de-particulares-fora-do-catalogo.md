# 0008. Alojamento de particulares fica fora do catálogo de sítios

- Estado: Aceite
- Data: 2026-12-20
- Decisor: David Correia

## Contexto

O spike #55 mediu o tema `places` da Overture na caixa de Braga. Dentro da categoria
`stay` há casas de férias e alojamento de pessoas singulares (etiquetas da taxonomia
`holiday_rental_home` e `private_lodging`: 332 registos na caixa, excluídos da medição).
Nestes registos, o nome, o telefone, o site e a morada são os da própria pessoa: são
dados pessoais (RGPD), mesmo vindos de uma fonte pública. A revisão de segurança
`docs/security/reviews/0055-places-spike.md` (M1) pediu que a regra fosse decidida antes
da importação real, e não por omissão no mapeamento de categorias. O `CLAUDE.md` proíbe
guardar dados pessoais sem necessidade.

A issue #56 acrescentou à tabela `places` as colunas de proveniência (`source_key`,
`source_record_id`, `sources`, `category_slug`...), todas nulas, mas nenhuma guardava a
etiqueta da fonte: só com a categoria (`stay`) não se distingue um hotel de uma casa
particular. Plano: `docs/plans/56-places-categorias.md` (secções 2.2 e 11). Revisão:
`docs/security/reviews/0056-places-provenance.md` (B1 e M2).

## Decisão

- **Regra:** um registo cuja taxonomia tenha `guest_house`, `holiday_rental_home` ou
  `private_lodging` (igualdade exata, na etiqueta principal ou em qualquer nível do
  caminho) não entra na tabela `places`. Fica **fora por defeito**.
- **Duas camadas:**
  1. **Importação (regra principal, issue #58):** o filtro corre sobre o **caminho inteiro**
     da taxonomia, antes de qualquer escrita, e conta os excluídos por etiqueta (só
     contagens, nunca nomes). A etiqueta guardada é a da fonte. Os testes de tabela
     cobrem cada etiqueta como principal e a meio do caminho, e falham se a lista da
     importação divergir da da base de dados.
  2. **Base de dados (rede de segurança, migração `00003`):** a coluna nula `source_label`
     (a etiqueta principal da taxonomia; um desvio aprovado à issue #56, decisão D5 do
     plano) com o `CHECK places_no_private_lodging`, que recusa as três etiquetas. A coluna
     é obrigatória quando a linha tem `source_key` (`places_source_complete`), por isso
     uma importação não contorna a regra deixando-a vazia. Uma importação com um bug falha
     em vez de guardar estes registos.
- **Opt-in:** só com (a) uma migração nova que altere o `CHECK` (sobre a tabela cheia,
  `NOT VALID` seguido de `VALIDATE`), (b) uma opção explícita na importação, desligada por
  defeito, e (c) uma atualização deste ADR com a base legal e o que se guarda desses
  registos. Uma opção de linha de comandos sozinha não chega, porque a base de dados
  recusa.

## Alternativas consideradas

- Incluir tudo e mostrar só nome e ponto: o nome e o ponto de uma casa particular já são
  dados pessoais (identificam a casa de alguém).
- Incluir sem telefone, site nem morada: reduz, mas não elimina, o problema acima.
- Só o filtro na importação (as colunas da issue, à letra): um bug, ou uma segunda forma
  de escrever na tabela, deixa passar os registos sem ninguém dar por isso.
- Guardar o caminho inteiro da taxonomia (`text[]`) e recusar qualquer das três em
  qualquer nível: a base de dados vê o mesmo que a importação, mas guarda mais e não
  valida o formato de cada elemento num `CHECK`. É o passo seguinte, se a etiqueta
  principal não chegar.
- Pôr a etiqueta dentro do `sources` ou usar um trigger: mistura dados por registo com
  dados por fonte, ou acrescenta código, e continua a precisar da etiqueta guardada.
- Uma lista de etiquetas permitidas em `stay`, em vez de proibidas: mais segura contra
  etiquetas novas, mas decide já quais os alojamentos que entram, uma decisão de produto
  que ainda não está tomada (pergunta 12 do plano).

## Consequências

- O catálogo tem menos alojamento (na caixa de Braga, pelo menos 332 registos a menos).
- A tabela `places` tem uma coluna que a issue #56 não pedia (`source_label`), que também
  serve para rever o mapeamento de categorias.
- **A rede de segurança só vê a etiqueta principal.** Uma etiqueta principal que seja filha
  de uma das três, uma variante não listada ou uma linha escrita à mão sem `source_key`
  passam. O filtro da importação sobre o caminho inteiro é obrigatório.
- **A recusa não apaga o rasto:** quando o `CHECK` recusa uma linha, o Postgres escreve a
  linha inteira (nome e ponto incluídos) no `DETAIL` do log e no erro devolvido ao cliente.
  A importação regista só o código, o nome da restrição e as contagens, e antes de produção
  o Postgres fica com `log_error_verbosity = terse`.
- **A base de dados recusa o registo novo, mas não retira o antigo:** se a etiqueta de um
  sítio já guardado passar a ser uma das três, a importação tem de apagar e contar esse
  sítio.
- A lista é uma lista de exclusão: uma etiqueta nova para casas particulares numa versão
  futura da taxonomia passa. A importação regista as contagens por etiqueta de `stay` em
  cada corrida, para se rever a lista quando a taxonomia mudar.
- `guest_house` não apareceu na tabela de etiquetas de `stay` do `infra/places/REPORT.md`;
  fica na lista na mesma, por decisão do David.
- O spike (`infra/places/places_spike.py`) é só uma medição e a lista dele não tem
  `guest_house`: a importação não pode copiar essa lista sem a acrescentar.
- Pela mesma razão, a morada e o site (`address_text`, `website_url`) ficam fora da tabela
  até uma decisão explícita (decisão D6 do plano).
- Rever se aparecer uma base legal e uma necessidade de produto para mostrar alojamento
  local de particulares (por exemplo, afiliados de alojamento).
