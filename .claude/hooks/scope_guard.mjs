#!/usr/bin/env node
// Scope guard: limita o que cada subagente pode ler, escrever e correr.
//
// Chamado por um hook PreToolUse no ficheiro de cada agente (.claude/agents/),
// com o nome do agente como argumento. Lê o pedido da ferramenta em JSON (stdin)
// e compara-o com .claude/hooks/scopes.json.
//
//   exit 0 -> o pedido segue
//   exit 2 -> o pedido é bloqueado; a mensagem no stderr volta para o agente
//
// Princípio: need-to-know e deny by default. Qualquer erro inesperado também
// bloqueia (fail closed), e os hooks têm "onFailure": "block" para o caso de o
// script nem sequer arrancar.
//
// Em Node para correr igual em Windows, macOS e Linux, sem depender de Python.

import fs from "node:fs";
import path from "node:path";

const READ_TOOLS = new Set(["Read", "Glob", "Grep"]);
const WRITE_TOOLS = new Set(["Edit", "Write", "MultiEdit", "NotebookEdit"]);
const SECRET_PATTERNS = [/^\.env$/i, /^\.env\..+$/i, /\.pem$/i, /\.key$/i, /\.p12$/i, /^id_rsa/i, /^id_ed25519/i];
const SECRET_IN_COMMAND = /(^|[\s/\\'"=])(\.env(\.[\w-]+)?|[\w.-]+\.(pem|key|p12))($|[\s'"])/i;
const SHELL_CHAINING = /[;&|`<>\n]|\$\(/;

class Blocked extends Error {}
const block = (msg) => { throw new Blocked(msg); };

// Converte "/c/Users/..." (estilo Git Bash) em "C:\Users\..." quando estamos em Windows.
export function normalizeRaw(raw, p = path) {
  if (p === path.win32 || p.sep === "\\") {
    const m = /^\/([a-zA-Z])\/(.*)$/.exec(raw);
    if (m) return `${m[1].toUpperCase()}:\\${m[2].replace(/\//g, "\\")}`;
  }
  return raw;
}

// realpath do caminho, mesmo que o ficheiro ainda não exista (ex.: Write de um ficheiro novo):
// resolve o pai mais próximo que existe e junta o resto.
function realpathLoose(full, p = path) {
  let current = full;
  const rest = [];
  while (true) {
    try {
      const real = fs.realpathSync.native(current);
      return rest.length ? p.join(real, ...rest.reverse()) : real;
    } catch {
      const parent = p.dirname(current);
      if (parent === current) return full;
      rest.push(p.basename(current));
      current = parent;
    }
  }
}

export function toRelative(raw, root, cwd, p = path, resolveReal = true) {
  const input = normalizeRaw(raw, p);
  let full = p.isAbsolute(input) ? input : p.join(cwd || root, input);
  full = p.resolve(full);
  if (resolveReal) full = realpathLoose(full, p);
  const rel = p.relative(root, full); // em win32 a comparação ignora maiúsculas/minúsculas
  if (rel === "") return ".";
  if (rel.startsWith("..") || p.isAbsolute(rel)) return null;
  return rel.split(p.sep).join("/");
}

export function isSecret(rel) {
  const name = rel.split("/").pop();
  return SECRET_PATTERNS.some((re) => re.test(name));
}

export function inScope(rel, allowed) {
  if (allowed.includes("*")) return true;
  const r = rel.toLowerCase();
  return allowed.some((entry) => {
    const e = entry.toLowerCase();
    if (e.endsWith("/")) return r === e.slice(0, -1) || (r + "/").startsWith(e);
    return r === e;
  });
}

export function checkBash(agent, scope, command) {
  const cmd = (command || "").trim();
  if (SECRET_IN_COMMAND.test(cmd)) block("o comando mexe num ficheiro de segredos (.env, chaves). Bloqueado para todos os agentes.");
  const rule = scope.bash;
  if (rule === "any") return;
  if (!rule || rule.length === 0) block(`${agent} não tem acesso a Bash.`);
  if (SHELL_CHAINING.test(cmd)) block(`${agent} só pode correr um comando simples da lista, sem ; && | > nem $().`);
  if (!rule.some((pre) => cmd === pre || cmd.startsWith(pre + " "))) block(`${agent} não pode correr '${cmd}'. Permitidos: ${JSON.stringify(rule)}`);
}

export function evaluate({ agent, data, root, scopes, p = path, resolveReal = true }) {
  const scope = scopes[agent];
  if (!scope) block(`o agente '${agent}' não tem scope em .claude/hooks/scopes.json. Bloqueado por defeito.`);
  if (data.agent_type && data.agent_type !== agent) {
    block(`incoerência: o hook diz '${agent}' mas o Claude Code diz '${data.agent_type}'. Bloqueado por segurança.`);
  }

  const tool = data.tool_name || "";
  const input = data.tool_input || {};
  const cwd = data.cwd || root;

  if (tool === "Bash" || tool === "PowerShell") return checkBash(agent, scope, input.command);
  if (!READ_TOOLS.has(tool) && !WRITE_TOOLS.has(tool)) return; // o resto: permissões normais

  if (tool === "Glob" || tool === "Grep") {
    for (const key of ["pattern", "glob"]) {
      const v = input[key] || "";
      if (v.startsWith("/") || v.startsWith("\\") || /^[a-zA-Z]:/.test(v) || v.includes("..") || v.startsWith("~")) {
        block(`o padrão '${v}' tem de ser relativo e sem '..'. Usa o campo path para escolher a pasta.`);
      }
    }
  }

  const raw = input.file_path || input.notebook_path || input.path;
  if (!raw) {
    if (tool === "Glob" || tool === "Grep") block(`${tool} sem 'path'. Indica uma pasta dentro do teu scope: ${JSON.stringify(scope.read)}`);
    block("pedido sem caminho.");
  }

  const rel = toRelative(raw, root, cwd, p, resolveReal);
  if (rel === null) block(`'${raw}' está fora do repositório.`);
  if (isSecret(rel)) block(`'${rel}' é um ficheiro de segredos. Ninguém lê nem escreve.`);

  const writing = WRITE_TOOLS.has(tool);
  const allowed = (writing ? scope.write : scope.read) || [];
  if (!inScope(rel, allowed)) {
    block(`${agent} não pode ${writing ? "escrever em" : "ler"} '${rel}'. Scope de ${writing ? "escrita" : "leitura"}: ${JSON.stringify(allowed)}. Se precisas disto, explica no teu relatório e o agente principal decide.`);
  }
}

function main() {
  try {
    const agent = process.argv[2] || "";
    const data = JSON.parse(fs.readFileSync(0, "utf8"));
    const rootRaw = process.env.CLAUDE_PROJECT_DIR || data.cwd || process.cwd();
    const root = realpathLoose(path.resolve(normalizeRaw(rootRaw)));
    const scopes = JSON.parse(fs.readFileSync(path.join(root, ".claude", "hooks", "scopes.json"), "utf8"));
    evaluate({ agent, data, root, scopes });
    process.exit(0);
  } catch (err) {
    const msg = err instanceof Blocked ? err.message : `erro interno do scope guard (${err.message}). Bloqueado por segurança.`;
    process.stderr.write(`[scope-guard] ${msg}\n`);
    process.exit(2);
  }
}

// Corre sempre, exceto quando os testes importam o módulo. Uma condição mais
// "esperta" (comparar caminhos) podia falhar em Windows e deixar tudo passar.
if (!process.env.SCOPE_GUARD_TEST) main();
