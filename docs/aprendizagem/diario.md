# Diário de aprendizagem

> Uma entrada por sessão, escrita quando dizes "fecho" ao Claude. Serve para rever o que aprendeste e dá material para posts no LinkedIn.

## Modelo

### AAAA-MM-DD: título curto

- **O que fizemos:**
- **Conceitos novos:**
  - conceito: explicação numa linha
- **Ficou por fazer:**
- **Ideia de post:**

---

### 2026-11-29: teste ao scope guard e esqueleto do monorepo (#1)

- **O que fizemos:**
  - Testámos o scope guard: o web-dev foi bloqueado ao ler o `scopes.json`, e o code-reviewer nem tem a ferramenta Write.
  - Ao ler o código do hook, encontrámos duas falhas no Bash e abrimos o issue #10, ligado ao #9: com `bash: "any"` lê-se fora do scope, e o `git diff --output` dos revisores escreve ficheiros.
  - Fizemos o issue #1 com plano → aprovação → implementação → revisão:
    - pastas com placeholders
    - README em inglês
    - `SECURITY.md` com reporte privado
    - issue forms e template de PR
    - licença FSL-1.1-ALv2 (ADR 0001)
  - Mudámos a paleta para a do lobo-ibérico, com o contraste medido.
  - Aplicámos as correções do code-reviewer.
- **Conceitos novos:**
  - Hook `PreToolUse`: script que corre antes de cada ferramenta; `exit 2` bloqueia, e o stderr volta para o agente.
  - Defesa em profundidade: ferramentas, instruções, hook e permissões; cada camada apanha o que as outras deixam passar.
  - Um hook não consegue filtrar shell arbitrário com segurança: a defesa a sério é um sandbox ao nível do SO.
  - Licenças: as permissivas (MIT, Apache) deixam fazer quase tudo; a copyleft (AGPL) obriga a publicar alterações; as source-available (FSL, BSL) têm código visível mas proíbem certos usos.
  - Assimetria das licenças: abrir mais tarde é fácil, fechar o que já foi publicado não é possível.
  - Contraste WCAG: `(L1+0,05)/(L2+0,05)` com luminância relativa; AA pede 4,5:1 para texto e 3:1 para ícones e estados (1.4.11).
  - WCAG 1.4.1: a cor nunca pode ser o único sinal; seleção e foco precisam de contorno, ícone ou texto.
  - Issue forms: YAML em `.github/ISSUE_TEMPLATE/`, com campos obrigatórios e avisos que não se podem apagar.
  - O Git não guarda pastas vazias, só ficheiros.
  - O autolink de `#N` só funciona em issues, PRs e comentários, não em ficheiros `.md` do repositório.
  - Squash merge: só o título do PR fica na `main`.
- **Ficou por fazer:**
  - Push do branch `chore/0.1-monorepo-skeleton` e abertura do PR (com nota sobre a paleta).
  - Ver no GitHub os forms e o mermaid; depois do merge, confirmar `licenseInfo` = "other".
  - Pergunta 8 do `produto.md`: variantes da paleta para o modo escuro, cor de erro, hex das riscas do pin e cor do percurso.
  - Corrigir o `--output`/`-o` dos revisores no #9; registar o risco aceite do Bash em Windows (#10).
- **Ideia de post:** "Pus 7 agentes de IA a trabalhar no meu projeto, cada um fechado na sua pasta. Depois tentei fugir da jaula e encontrei duas falhas: um `cat` e um `git diff --output`." Lição: um guarda-corpos é diferente de um cofre, e as limitações de segurança devem ser documentadas em público.

---
