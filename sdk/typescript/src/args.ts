import type { RunOptions } from "./types.ts";

/** Translate RunOptions into `qg exec` flags. The prompt travels on stdin, never argv. */
export function buildArgs(opts: RunOptions): string[] {
  const args = ["exec", "--input-format", "stream-json", "--output-format", "stream-json"];
  const flag = (name: string, value: string | number | undefined) => {
    if (value !== undefined && value !== "") args.push(name, String(value));
  };
  flag("--model", opts.model);
  flag("--cwd", opts.cwd);
  flag("--mode", opts.mode);
  if (opts.plan) args.push("--plan");
  flag("--auto", opts.auto);
  flag("--permission-mode", opts.permissionMode);
  flag("--max-turns", opts.maxTurns);
  flag("--reasoning-effort", opts.reasoningEffort);
  if (!isInlineJSON(opts.mcpConfig)) flag("--mcp-config", opts.mcpConfig); // inline JSON: see mcpEnv
  if (opts.permissionJudge) args.push("--permission-judge");
  if (opts.selfCorrect) args.push("--self-correct");
  if (opts.allowEscalation) args.push("--allow-escalation");
  if (opts.noCompletionGate) args.push("--no-completion-gate");
  if (opts.enabledTools?.length) flag("--enabled-tools", opts.enabledTools.join(","));
  if (opts.disabledTools?.length) flag("--disabled-tools", opts.disabledTools.join(","));
  for (const dir of opts.addDirs ?? []) flag("--add-dir", dir);
  if (opts.resume === true) args.push("--resume");
  else flag("--resume", opts.resume);
  flag("--fork", opts.fork);
  flag("--session-title", opts.sessionTitle);
  if (opts.worktree === true) args.push("--worktree");
  else flag("--worktree", opts.worktree);
  if (opts.dangerouslySkipPermissions) args.push("--dangerously-skip-permissions");
  args.push(...(opts.extraArgs ?? []));
  return args;
}

export const MCP_SERVERS_ENV = "QG_MCP_SERVERS";

function isInlineJSON(value: string | undefined): value is string {
  return value !== undefined && value.trim().startsWith("{");
}

/**
 * Move an inline mcpConfig into QG_MCP_SERVERS so credentials never reach argv.
 * Returns the extra flags to add. An existing QG_MCP_SERVERS is kept: a file
 * path moves to --mcp-config, inline JSON is merged (a repeated name is refused).
 */
export function mcpEnv(mcpConfig: string | undefined, env: NodeJS.ProcessEnv): string[] {
  if (!isInlineJSON(mcpConfig)) return [];
  const existing = (env[MCP_SERVERS_ENV] ?? "").trim();
  env[MCP_SERVERS_ENV] = mcpConfig;
  if (!existing) return [];
  if (!existing.startsWith("{")) return ["--mcp-config", existing];
  const servers = JSON.parse(existing).mcpServers ?? {};
  const added = JSON.parse(mcpConfig).mcpServers ?? {};
  const repeated = Object.keys(added).filter((name) => name in servers).sort();
  if (repeated.length) {
    throw new Error(`MCP server(s) defined in both ${MCP_SERVERS_ENV} and mcpConfig: ${repeated.join(", ")}`);
  }
  env[MCP_SERVERS_ENV] = JSON.stringify({ mcpServers: { ...servers, ...added } });
  return [];
}
