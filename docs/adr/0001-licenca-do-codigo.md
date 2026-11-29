# 0001. Licença do código

- Estado: Aceite
- Data: 2026-11-29
- Decisor: David Correia

## Contexto

O Outsy é, ao mesmo tempo, o projeto-montra do David (código público, avaliado por
recrutadores) e um possível produto freemium (docs/produto.md, secção 13). O repositório
é público desde o primeiro commit e, sem LICENSE, está em "todos os direitos reservados".
A marca "Outsy" ainda não foi verificada. Os dados do OSM têm a sua própria licença (ODbL),
independente da do código. Passar de uma licença restritiva para uma permissiva é fácil;
o contrário não funciona para versões já publicadas.

## Decisão

O código é licenciado sob FSL-1.1-ALv2 (Functional Source License), com licenciante
"David Correia". Cada versão passa a Apache-2.0 dois anos depois de publicada.

## Alternativas consideradas

- MIT: a mais simples, mas permite clones comerciais e é irreversível.
- Apache-2.0: open source, com concessão de patentes e cláusula de marca; mesmo risco de clone.
- AGPL-3.0: protege pouco os dados e a marca e complica as contribuições (CLA).
- BSL 1.1 / PolyForm: mesma ideia da FSL, mas com mais parâmetros ou mais restritivas.
- Sem licença: protege ao máximo, mas ninguém pode correr o código e as contribuições ficam
  juridicamente confusas.

## Consequências

- README e posts: "source-available", não "open source". No GitHub, a licença deve aparecer
  como "Other"; confirma-se depois do merge com `gh repo view --json licenseInfo`.
- O texto do LICENSE é o oficial da FSL-1.1-ALv2, copiado palavra por palavra de
  `getsentry/fsl.software`, ficheiro `FSL-1.1-ALv2.template.md` @ commit `dba73c4`; só se
  preenchem o ano e o licenciante.
- Contribuições externas: por agora não se aceitam; se um dia se aceitarem, decidir DCO ou CLA.
- Rever esta decisão antes da beta fechada, ou se o projeto passar a aceitar contribuições.
