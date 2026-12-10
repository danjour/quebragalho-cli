# Extending QG

QG is an open-source terminal coding agent. Out of the box it does the obvious things — read, edit, run, search — but the design point of the project is that **every surface is configurable**. This document is the user-facing guide for that configuration.

If you only want to *use* QG, the [README](../README.md) is enough. This page is for the other three jobs:

1. Tell the agent about *your* project (drop an `AGENTS.md` in your repo).
2. Add new specialist sub-agents.
3. Wire QG into the rest of your toolchain (MCP, skills, hooks, plugins).

## 1. Drop a project `AGENTS.md`

When QG starts in a directory, it looks for project-level instructions and injects them into the system prompt. The lookup walks from your current working directory **up to the nearest git root** and reads the first matching file at each level — general rules at the repo root, more specific rules in sub-trees. Files are labeled with their directory in the prompt (e.g. `## Project guidelines (services/api/AGENTS.md)`).

Accepted file names, in priority order at each level:

| Path | Notes |
| --- | --- |
| `./AGENTS.md` | The classic spot — committed to your repo, shared with the team. |
| `./QG.md` | Brand-specific alias. Same format, lower priority. |
| `./.qg/AGENTS.md` | Project-local, hidden, gitignored. Personal notes that stay out of git. |

Matching is **case-insensitive** on the basename, so `AGENTS.md`, `Agents.md`, and `agents.md` resolve to the same file on Windows and macOS. The git-tracked filename in this repo is `AGENTS.md` — keep that on case-sensitive filesystems (Linux, the WSL filesystem, or a CI runner) to match what the loader looks for.

Both files use the same format. YAML frontmatter is optional; the markdown body is loaded as instructions for the agent. QG reads the file once at session start, so changes take effect on the next `qg` launch — not mid-session.

```markdown
# Project conventions for <your project>

- Build with `make`, not `go build` directly.
- Tests live next to the source file (`foo_test.go` next to `foo.go`).
- Run `make lint` before opening a PR.
```

Tips:

- Keep each file under ~8 KiB. QG caps the **total** across all matched files at 32 KiB; everything past the cap is dropped.
- Re-state rules in the imperative voice: "Run `make lint`", not "you should consider running the linter".
- Don't put secrets, model IDs, or environment-specific paths in `AGENTS.md`. Use `config.json` for those.
- In a monorepo, drop a narrower `AGENTS.md` in each sub-tree (e.g. `services/api/AGENTS.md`). QG picks those up automatically when you launch from inside the sub-tree.
- A YAML frontmatter block (`---\n...\n---`) at the top is preserved verbatim in the injected prompt but is not parsed for `globs:` or `alwaysApply:` scoping today — keep the body self-contained.

### Personal guidelines, across every project

For preferences that follow *you*, not a specific repo (tone, tooling habits, workflow), drop a `QG.md` in your user config directory: `~/.config/qg/QG.md` on Linux/macOS, `%AppData%\qg\QG.md` on Windows — the same directory as `config.json` and your personal specialists. Same format and 8 KiB cap as the project files above, and the same case-insensitive basename match.

This file is injected as its own `## User guidelines` section, before the project's `AGENTS.md`/`QG.md`, and is labeled as personal preference in the prompt: project guidelines are the later, more specific instruction and take precedence over it when the two conflict.

## 2. Custom specialists

Specialists are QG's sub-agents. Three scopes, in priority order:

| Scope | Path | Shared? |
| --- | --- | --- |
| Built-in | compiled into QG | yes — `worker`, `explorer`, `code-review` |
| User | `~/.config/qg/specialists/*.md` | no — your machine only |
| Project | `./.qg/specialists/*.md` | yes — the repo team |

Project overrides user overrides built-in when names collide.

A specialist is a markdown manifest with frontmatter and a system prompt:

```markdown
---
description: Reviews API changes for breaking-change risk and missing tests.
tools:
  - read-only
  - plan
---

You review API changes. For every changed hunk in `internal/api/` or any file
that ends in `_api.go`:

1. Confirm the public signature is backward-compatible, or note the breaking
   change explicitly with the migration path.
2. Confirm a corresponding test exists in `internal/api/*_test.go` and that
   the new behaviour is exercised.
3. Flag any new exported symbol without a doc comment.

Reply with one JSON object per finding: `{"file", "line", "severity", "message", "fix"}`.
```

CLI management (the prompt is passed inline via `--prompt`):

```bash
qg specialist list
qg specialist show api-reviewer
qg specialist create api-reviewer \
    --project \
    --description "Reviews API changes" \
    --tools read-only,plan \
    --prompt "$(cat api-reviewer.md)"
qg specialist edit api-reviewer --project
qg specialist delete api-reviewer --project
qg specialist path                       # prints the resolved specialists directory
```

The full format spec (frontmatter fields, tool scopes, prompt conventions) is in [`docs/SPECIALISTS.md`](SPECIALISTS.md).

> **Roadmap.** An in-UI specialist manager (create / edit / delete / preview) is on the backlog. Today you use the `qg specialist` CLI subcommands above.

## 3. Skills

Skills are markdown instruction packs the agent can pull in on demand. Each skill is a directory containing a `SKILL.md`. Standalone project skill directories are not supported in this version (shared project-wide skills must go in `AGENTS.md` or as a hook). However, project plugins (section 6) may bundle skills, which are merged into the active run.

Discovery roots (earlier wins on name collisions):

1. **Primary QG dir** — `$QG_SKILLS_DIR` if set, else `$XDG_DATA_HOME/qg/skills`, else `~/.local/share/qg/skills/`
2. **Shared multi-agent dir** — `~/.agents/skills/` when present (read-only discovery; never an install target)
3. **Plugin skill roots** — skills bundled by active plugins (section 6)

A missing directory is fine — QG just omits it. In the primary QG dir and `~/.agents/skills`, a skill directory or its `SKILL.md` may be a symlink/shortcut (including a Windows directory junction) to another location, even outside that skills root; the displayed path remains the shortcut path. Plugin skill roots also follow links, but only while the final `SKILL.md` stays inside the plugin root. Management commands (`qg skill add` / `qg skill remove`) always write to the primary QG dir only. Local install sources may use links, but git install sources follow them only while the final `SKILL.md` stays inside the clone. `list` / `info` search primary + `~/.agents/skills`. `skill info` reports lock source/hash when present and whether the on-disk `SKILL.md` has drifted from the recorded hash.

```text
~/.local/share/qg/skills/          # primary (install/remove target)
  run-benchmarks/
    SKILL.md
  write-changelog/
    SKILL.md

~/.agents/skills/                    # optional shared multi-agent root
  shared-review/
    SKILL.md
```

`SKILL.md` format:

```markdown
---
description: Run the project's benchmark suite and summarize the deltas.
---

# Run benchmarks

1. `make bench` — captures the wall-clock and RSS before and after.
2. `benchstat before.txt after.txt` — diffs the two.
3. Report any regression > 5% with the function name and the previous value.
```

`name`, `description`, and `environment` are recognized in the frontmatter today (`environment:` lists variable names proving the skill is ambient; see below). The `name` defaults to the directory name. Within a single skills root, duplicate names are resolved by lexicographic directory order. Across roots, QG loads the primary directory first, then `~/.agents/skills`, then plugin skill roots; earlier roots win name collisions. Plugin-declared skills (section 6) are merged into the active agent run at plugin activation time, so bundled skills appear in the available skills list and can be loaded with the `skill` tool.

The `skill` tool lets the agent load any discovered skill by name (primary, agents, or plugin).

### Ambient orchestrator skills

An orchestrator (a canvas app, a team runner, CI with sibling agents) can make QG recognize it — with no per-app code in QG — by publishing a skill that declares its marker variables:

```markdown
---
description: Talk to the other agents on the canvas.
environment: [FOO_SOCKET, FOO_CLI]
---

# Foo orchestration
...
```

Principle: whatever exists because of the terminal, the editor, the desktop, or CI is never an orchestrator signal. When a listed variable exists with a non-empty value in the run's environment, QG treats that skill as ambient: the system prompt gains a short `<environment_orchestrator>` block naming the skill and its detection signal (names only, never values), and the skill is pinned at the top of the skill list with its full description. A variable that is set but empty does not count. A declared name only counts when it belongs to the skill: it ends in `_` + session suffix (`_SOCKET`, `_SESSION`, `_SESSION_ID`, `_TERMINAL_ID`, `_WORKSPACE`, `_WORKSPACE_ID`, `_CLI`) or starts with the normalized skill name (uppercase, `-`→`_`); on Windows the comparison ignores letter case. The following are always ignored, by declaration or by heuristic — shell: `PATH`, `HOME`, `USER`, `LOGNAME`, `SHELL`, `TERM`, `TERM_PROGRAM`, `COLORTERM`, `PWD`, `OLDPWD`, `LANG`, `LC_*`, `TMPDIR`, `TZ`, `EDITOR`, `VISUAL`, `PAGER`, `DISPLAY`, `SHLVL`, `_`, `HOSTNAME`, `SSH_AUTH_SOCK`, `MAIL`, `USERPROFILE`, `APPDATA`, `LOCALAPPDATA`, `TEMP`, `TMP`, `SYSTEMROOT`, `WINDIR`, `COMSPEC`, `PATHEXT`, `OS`, `COMPUTERNAME`, `USERNAME`, `HOMEDRIVE`, `HOMEPATH`; terminal sessions: `TERM_SESSION_ID`, `ITERM_SESSION_ID`, `WT_SESSION`, `WEZTERM_UNIX_SOCKET`, `WEZTERM_PANE`, `KONSOLE_DBUS_SESSION`, `KITTY_WINDOW_ID`, `TMUX`, `TMUX_PANE`, `STY`, `VTE_VERSION`, `DBUS_SESSION_BUS_ADDRESS`, `SSH_CONNECTION`, `SSH_CLIENT`, `SSH_TTY`; desktop: `DESKTOP_SESSION`, `SESSION_MANAGER`, `GNOME_*`, `KDE_*`; CI and hosts: `CI`, `BUILD_*`, `GITHUB_*`, `GITLAB_*`, `BITBUCKET_*`, `GITPOD_*`, `CODESPACE*`, `BUILDKITE_*`, `CIRCLE*`, `TRAVIS*`, `JENKINS_*`; editors and terminals: `ALACRITTY_*`, `VSCODE_*`, `TERMINAL_EMULATOR`. A `TERM_PROGRAM` naming a common terminal or multiplexer (`tmux`, `screen`, `Apple_Terminal`, `iTerm.app`, `vscode`, `WezTerm`, `ghostty`, `alacritty`, `kitty`, `Hyper`, `Tabby`, `WarpTerminal`, `konsole`, `rio`) never elects a skill either. Workaround for an orchestrator whose natural name falls in these families: declare your own marker outside them, e.g. `environment: [ORQ_TRAVIS_HUB_SOCKET]` on skill `travis-hub`. Only the inline list form is read (`environment: [A, B]`); a block list (`environment:` followed by `- A` lines) is ignored. Without a valid declaration, QG still matches heuristically: skill `foo` with `FOO_SOCKET`, `FOO_SESSION`, `FOO_SESSION_ID`, `FOO_TERMINAL_ID`, `FOO_WORKSPACE`, `FOO_WORKSPACE_ID`, or `FOO_CLI` set — or `TERM_PROGRAM` equal to the skill name — elects it, unless the variable is ubiquitous. A bare prefix alone never matches (`GIT_EDITOR` does not elect a skill named `git`). A skill that declares `environment:` is matched only by that list, never by the heuristic — except for `TERM_PROGRAM`, which still matches the skill name as its own rule. `qg doctor` reports the detected environment and signal, covering plugin skills exactly like `exec` does. Project guidelines (`AGENTS.md`/`QG.md`) override the orchestrator block on conflict.

## 4. Hooks

Hooks fire shell commands on lifecycle events. Configure them in JSON:

- User: `~/.config/qg/hooks.json`
- Project: `./.qg/hooks.json`

```json
{
  "enabled": true,
  "hooks": [
    {
      "id": "block-rm-rf",
      "event": "beforeTool",
      "matcher": "bash",
      "command": "/usr/local/bin/qg-hook-block-rmrf.sh",
      "enabled": true
    },
    {
      "id": "log-session",
      "event": "sessionStart",
      "command": "/usr/local/bin/qg-hook-log.sh",
      "enabled": true
    }
  ]
}
```

The `args` array (when present) is passed verbatim to `exec.CommandContext`. The actual hook payload — event name, matcher, tool call id, tool name, tool input, tool output, status — is delivered to the command as **JSON on stdin**, not via `${...}` substitution. A typical handler reads stdin and decides what to do:

```bash
#!/usr/bin/env bash
# /usr/local/bin/qg-hook-block-rmrf.sh
set -euo pipefail
payload="$(cat)"
if printf '%s' "$payload" | grep -q '"input":"[^"]*rm[[:space:]]+-rf'; then
  echo "refusing rm -rf" >&2
  exit 1
fi
```

Events the agent emits (in dispatch order):

| Event | Fires when | Matcher allowed? |
| --- | --- | --- |
| `beforeTool` | A tool is about to run | yes (tool name) |
| `afterTool` | A tool just returned | yes (tool name) |
| `sessionStart` | A session begins; the payload carries the run's `prompt` | no |
| `sessionEnd` | A session ends | no |
| `specialistStart` | A sub-agent is spawned | yes (specialist name) |
| `specialistStop` | A sub-agent ends | yes (specialist name) |
| `permissionRequest` | Just before QG waits for the user to approve a tool call | no |
| `askUser` | Just before QG waits for the user to answer an `ask_user` question | no |

`permissionRequest` and `askUser` are advisory, like the lifecycle events: a non-zero exit never blocks or answers the prompt, and they are skipped in plan mode. They exist so an IDE or terminal host can tell that the agent is waiting on input. The `permissionRequest` payload carries `event`, `sessionId`, `cwd`, `toolCallId`, `tool`, `permission`, `permissionMode`, `risk`, `reason`, and `scope` (not the tool arguments; `beforeTool` already sends those). The `askUser` payload carries `event`, `sessionId`, `cwd`, `toolCallId`, `header`, and `questions` (the question text only). Plugin manifests may declare both events.

A hook's exit code decides what happens next: `0` continues, non-zero blocks the tool call (`beforeTool`) or surfaces an error (`afterTool`). Hook execution is recorded in the audit log; the audit is reachable from the agent's view of past actions, not from a dedicated `qg doctor` check.

> **Hooks CLI.** Manage hooks with `qg hooks add`, `qg hooks remove`,
> `qg hooks enable`, and `qg hooks disable` (`--user` targets the user scope
> instead of `<cwd>/.qg/hooks.json`, `--json` for scripting). Editing the JSON
> file directly remains equivalent.

### Windows: writes to the host `%TEMP%`

On Windows, sandboxed hooks and stdio MCP servers do not share your `%TEMP%`.
QG gives them a private temp directory — one per workspace, owned by QG and
recreated on every run — and points `TEMP`, `TMP`, and `TMPDIR` in the child
environment there. Tools that read those variables work normally: caches,
locks, and state stay inside the private directory.

Since #110, the sandbox grant on the host `%TEMP%` itself covers only the
directory, not what was already inside it: a sandboxed process may create new
files and folders there, but it cannot write, delete, or rename anything that
already existed. The grant is deliberately narrow — stamping it onto every
pre-existing file used to walk directories with tens of thousands of entries
and stall hooks for about 30 seconds.

What breaks: tools that ignore the environment and write to a hardcoded path
inside the host `%TEMP%` (or to absolute paths from MCP server config), such
as a cache, lock, or state folder that predates the sandbox. Point the tool at
the `TEMP` from its environment, or at a folder inside the workspace, instead.

`qg sandbox setup` as admin does not change this: the elevated setup applies
the same directory-only grant.

## 5. MCP — Model Context Protocol

QG is both an **MCP client** (it can call external MCP servers) and an **MCP server** (other agents can call its tools).

### As a client — configure MCP servers in `config.json`

```json
{
  "mcp": {
    "servers": {
      "docs": {
        "type": "stdio",
        "command": "docs-mcp",
        "args": ["--port", "7777"]
      },
      "github": {
        "type": "http",
        "url": "https://api.example.com/mcp",
        "headers": { "Authorization": "Bearer YOUR_TOKEN_HERE" },
        "timeout": 60000,
        "enabledTools": ["search", "fetch"],
        "disabledTools": ["delete"]
      }
    }
  }
}
```

Manage via CLI:

```bash
qg mcp add docs --type stdio -- docs-mcp --port 7777
qg mcp add github --type http --url https://api.example.com/mcp \
    --header "Authorization=Bearer YOUR_TOKEN_HERE"
qg mcp list
qg mcp check docs
qg mcp remove github
qg mcp oauth login github
qg mcp approve docs   # one-time approval of a project-layer server
```

Servers are merged from user and project configs (project wins on conflicts). For secrets, prefer one of:

- A wrapper script that sources the secret and execs the real command.
- A `--header` value produced by command substitution (`"Authorization=Bearer $(print-token)"`) in a private shell config that you keep out of git.
- A secret manager that injects the env var your MCP server reads on its own (the `command` and `args` then run inside that environment).

`${VAR}` and `${VAR:-default}` expand from the qg process environment in
`command`, `args`, `env` values, `url`, and header values (never from sibling
config values, never for OAuth material). Prefer passing secrets via `env`
over `args`: `args` are visible in process listings while `env` values of 8
or more characters stay redacted in `mcp list`, errors, and logs (shorter
values are left alone, so tool output is never rewritten). A `${VAR}` with no value and no
default expands to `""`; connecting with an emptied target fails and
`qg mcp check` refuses upfront naming the missing variable.

Project MCP config remains supported for shared team servers, but a project
layer that changes an existing server's target (`url`, `command`, or `args`)
does not inherit user credentials, and every project server needs a one-time
user approval before qg runs it. Approve explicitly (`qg mcp approve <server>`,
confirmed interactively, or pass `--yes` to skip the prompt); approval is
remembered per project and binds the exact approved target — changing it
asks again. OAuth tokens are bound to the resolved server identity, so
changing a server target can require `qg mcp oauth login <server>` again.
OAuth server names ending in `.<32 hex chars>` are reserved for token storage.

### Per-run servers for `qg exec`

A host that drives `qg exec` (an IDE, a chat frontend) can attach MCP servers
to one run without touching the user's config:

```bash
qg exec --mcp-config '{"mcpServers":{"ui":{"type":"http","url":"http://127.0.0.1:7801/mcp","headers":{"Authorization":"Bearer ${UI_TOKEN}"}}}}' "..."
qg exec --mcp-config ./run-mcp.json "..."          # same JSON in a file
QG_MCP_SERVERS=./run-mcp.json qg exec "..."         # or inline JSON
```

- The value is inline JSON (it starts with `{`) or a path to a JSON file. The
  only accepted top-level key is `mcpServers`; each entry has the same fields
  as a server in `config.json` (`type`, `url`, `headers`, `command`, `args`,
  `env`, `timeout`, `enabled_tools`, `disabled_tools`, ...), except `auth` and
  `oauth`: OAuth is refused, because it would use the shared token store. Pass
  the credential in a header instead (`"Authorization": "Bearer ${TOKEN}"`).
- `--mcp-config` repeats, and `QG_MCP_SERVERS` adds one more source. All are
  added to the configured servers (defaults, user, trusted project).
- They live only in that process: nothing is written to `config.json`, the
  MCP permission store, the OAuth token store or anywhere else. Once read,
  `QG_MCP_SERVERS` is removed from the process environment, so shell
  commands, hooks, stdio servers and a nested `qg exec` started by the run do
  not inherit it.
- A name that already exists in the resolved config, or repeats across
  sources, is refused before anything connects, so a per-run entry can never
  inherit another server's headers, env or OAuth while pointing elsewhere.
- Header and URL values expand `${VAR}` from the qg process environment at
  connection time, so the secret stays out of argv and out of the file. A URL
  is checked again for http/https after expansion. The expanded values are
  redacted from errors and warnings whatever their length (configured servers
  redact values of 8 characters or more).
- A stdio entry (`command`) runs that command on this machine as soon as the
  server connects. Per-run servers connect last, right before the run starts:
  after the tool filters (including a name both enabled and disabled), the
  session, the prompt, `--image`, the provider and flag combinations such as
  `--use-spec` with `--trace`. A run that fails any of them starts nothing and
  contacts nothing. `--enabled-tools` may name a per-run tool
  (`mcp_<server>_<tool>`); that name is checked once the server is connected.
  When `--enabled-tools` is set and names no tool of a per-run server, that
  server is not connected at all (stderr says so).
- A per-run server that fails to connect is reported on stderr with its name
  and the reason, and the run goes on without its tools.

Permissions are those of any configured server, never more. An MCP tool asks
for approval, and a per-run server cannot save one (approving would write to
disk). Headless `qg exec` has no one to answer a prompt, so:

| Mode | Per-run MCP tools |
| --- | --- |
| `auto` (default, low or medium autonomy) | Hidden; the per-run servers are not even connected. |
| `member` | Hidden; the per-run servers are not even connected. |
| `ask` | Offered, but each call is denied (`permission_request` followed by a denied `tool_result`), unless an approval for the same server identity and tool was already saved. |
| `unsafe`, `--auto high` | Offered and called without a prompt. |
| `--plan` | No MCP server starts, configured or per-run. |

So, today, a host that wants the model to call a per-run tool runs with
`--permission-mode unsafe` or `--auto high`, which lifts the prompt for every
tool of the run, not only the MCP ones.

ACP note: `qg acp` accepts the `mcpServers` field of `session/new` and
`session/load` for spec compliance but ignores it; QG's own configuration is
authoritative there. Use `qg exec --mcp-config` for per-run servers.

Timeouts: each tool call is bounded by the per-server `timeout` in
`config.json` (milliseconds) when set, else `MCP_TOOL_TIMEOUT` (milliseconds,
default 60000). When a call exceeds its budget, the turn continues with a
clear error naming the tool and the server. `MCP_TIMEOUT` (milliseconds)
overrides both the handshake budget (default 30s) and the per-server connect
budget (default 8s). Budgets are clamped to one hour; unparseable or
non-positive values fall back to the defaults.

Large outputs: an MCP tool result above ~10k tokens (~40 KiB) carries a
`[qg] aviso` line so the model knows how heavy the turn got; past
`MAX_MCP_OUTPUT_TOKENS` (default 25000 tokens) the output is capped head+tail
and the full text spills to a file whose path the model receives — nothing is
lost. In JSON tool listings the warning is also available as
`meta.mcp.output_warning`.

Tool allow/deny lists: `enabled_tools` (allow-list, empty means all) and
`disabled_tools` (deny-list, wins over the allow-list) are matched against the
server's real tool names. A filter that would remove every tool skips the
server with the reason instead of registering an empty server. Project layers
can only narrow: `disabled_tools` merges by union and `enabled_tools` by
intersection, so a repo cannot lift a deny the user set.

### As a server — expose QG's tools to another agent

```bash
qg serve --mcp
qg serve --mcp -C /path/to/workspace
qg serve --mcp --add-dir /path/to/extra
```

The server speaks MCP over stdio. Configure it from the receiving side as a `stdio` server whose command is `qg serve --mcp`.

`-C/--cwd` sets the workspace root exposed as MCP resources and used by core tools. `--add-dir` (repeatable) widens that resource/tool scope beyond the workspace without granting the sandbox temp roots used by interactive runs.
## 6. Plugins

A plugin is a self-contained directory that bundles tools, hooks, and skills for one capability. Plugins live at:

- User: `~/.config/qg/plugins/<id>/`
- Project: `./.qg/plugins/<id>/`

Each plugin has a `plugin.json` manifest:

```json
{
  "id": "github-pr-review",
  "name": "GitHub PR Review",
  "description": "Adds review tools for GitHub PRs.",
  "version": "1.0.0",
  "tools": [
    { "name": "list_prs", "command": "./tools/list_prs.sh" }
  ],
  "hooks": [
    { "name": "pre-merge-check", "event": "beforeTool", "command": "./hooks/pre-merge.sh" }
  ],
  "skills": [
    { "path": "./skills/review-checklist/SKILL.md" }
  ]
}
```

Install and manage:

```bash
qg plugins add ./github-pr-review      # copy into ~/.config/qg/plugins/ or ./.qg/plugins/
qg plugins list
qg plugins info github-pr-review       # show manifest path, enabled state, lock metadata
qg plugins remove github-pr-review    # alias: rm
```

A plugin is enabled by being present in the plugins directory and disabled by removing it (or by the user setting `"enabled": false` in its `plugin.json`). Plugins are not enabled or disabled by a CLI subcommand today.

Plugin commands run with the plugin directory as their working directory. Use relative paths; the loader resolves them at activation time.

> **Roadmap.** An in-UI plugins manager (browse, install, enable / disable) is on the backlog. Today you use the `qg plugins` CLI subcommands above.

## 7. Configuration locations

Five configuration sources, in precedence order (later sources override earlier ones):

| Source | Path / Key | Notes |
| --- | --- | --- |
| Built-in defaults | compiled in | Lowest priority. |
| User config | `~/.config/qg/config.json` | Your machine. Never committed. |
| Project config | `./.qg/config.json` | The repo. Committed (or not, your call). |
| Environment | `QG_*` | Provider commands, secrets, skills dir override. |
| CLI flags | `--model`, `--mode`, ... | Highest priority, per-invocation. |

The user config holds things that should follow the user across projects (default provider, default model, theme). The project config holds things the team agreed on (provider catalog, sandbox policies, model restrictions).

The sandbox `additionalWriteRoots` key is **ignored in project config** by design — a checked-out repo cannot widen its own sandbox. Set it in the user config or pass `--add-dir` per-invocation.

On Linux, each sandboxed command receives a fresh private `/tmp`: files and Unix sockets created there are visible to that command, but not to the host `/tmp` or to later commands. Use `TMPDIR` when a tool needs the persistent per-workspace temporary directory that QG prepares. Host Unix sockets outside `/tmp` can still be visible when their directories are part of the read-only system view, so network denial is not a complete local-IPC boundary.

`sandbox.blockUnixSockets` is an opt-in Linux hardening setting for projects that must not use Unix-domain IPC at all:

```json
{
  "sandbox": {
    "blockUnixSockets": true
  }
}
```

When enabled, the Linux helper rejects new `socket(AF_UNIX)` calls before starting the command. This is intentionally not the default: many legitimate development tools use Unix sockets inside their own private temporary directory, including local databases, Git fsmonitor, language servers, and test servers. Enable it only for high-risk commands or projects that you know do not need those tools; it is stricter than the private `/tmp` boundary and can break otherwise valid builds.

The optional permission judge is likewise a user-only setting:

```json
{
  "sandbox": {
    "decisionModel": "jev-1.14"
  }
}
```

`sandbox.decisionModel` accepts `""` (disabled, the default), `jev-1.14`,
`jev-1.13`, or `gpt-6-luna-decisions`. When enabled and a tool call would
otherwise ask for approval, QG may first ask the System One decision model.
In the interactive TUI the setting alone is enough; in headless `qg exec` the
judge is only active when the explicit `--permission-judge` flag is passed in
addition to the setting.

The judge is an allowlist feature, not a blocklist one: it is only consulted
for the built-in shell tools (`exec_command`/`bash`) when the command is
entirely literal. File-edit tools (`write_file`, `edit_file`, `apply_patch`)
are never eligible: workspace writes are already auto-allowed by policy, and
the edits that do prompt are exactly the unusual ones a judge cannot assess
without seeing content. Every
other tool — `write_stdin`, browser/desktop/terminal/capture tools, MCP
tools, plugin and custom tools, and any future tool — is never sent to the
judge. A shell command is literal only when every program in it belongs to a fixed
allowlist: readers (`ls`, `cat`, `head`, `tail`, `wc`, `grep`, `rg`, `find`
without execution flags), `git status/diff/log/show` (without `-c`, `-C`,
`--exec-path`, `--upload-pack` or `--output`), `go test/vet/build` (without
`-exec`/`-toolexec`/`-o`), `npm/pnpm/yarn test`, `pytest`, `cargo test/check`,
and `make test`/`make lint` as exact invocations. Anything else — including
`echo`, `go run`, interpreters, and package-manager scripts — is ineligible.
Note that test and build commands execute project code, so a poisoned
`Makefile`/test can still run with the judge's approval: the allowlist limits
blast radius, it does not make project code trusted. The judge's path
protections (workspace containment, `.git`/`.qg`/`.agents`/`.github/workflows`,
credentials, hidden segments) apply only to the paths that literally appear on
the command line. What project code does while it runs — including writing to
`.github/workflows` or, without an active sandbox, to `.git/hooks` — is the
accepted risk of "tests and builds run project code", bounded only by an active
sandbox, if any. Also note that with an active sandbox, shell commands are
already auto-approved without the judge; in practice the judge only operates
when there is no sandbox. Those commands may also
use the network at runtime (module downloads, test fixtures, registries)
through the inherited environment (`GOFLAGS`, `MAKEFLAGS`, `PYTEST_ADDOPTS`,
`GIT_*`, the user's git configuration) — that environment is trusted exactly
like the user's own terminal, and the model cannot set it because inline
assignments are rejected as non-literal. That trusted environment includes
`PATH` itself, even relative or empty entries: program resolution intentionally
matches what the user's own shell would run, except that executables inside the
workspace are never accepted. `ls -a` enumerates hidden names (it only prints
them, which is why listing tools keep broader operands than the file-only
readers). What the judge never approves is a
command whose own classification is network access. Additionally the command
must parse cleanly and contain
no expansions of any kind: no variables, command substitution, globs, `~`,
brace expansion, here-docs, comments, process substitution, or quote-joined
fragments; no interpreter or launcher invocation (`bash -c`, `python -c`,
`node -e`, `xargs`, `env`, `sudo` and similar). Output redirection is only
allowed to `/dev/null` or as file-descriptor duplication (`2>&1`, `>&2`) —
writing to any file is ineligible — while input redirection is canonicalized
with the same no-hidden, workspace-contained checks as every other path. On
Windows, shell commands are never eligible. If parsing
fails or any construct is dynamic, the judge is skipped.

When consulted, the judge receives a minimal structured summary: tool name,
the literal command words, the working directory relative to the workspace,
and the risk categories
already computed by the sandbox. File contents and conversation history are
not sent. The call uses the QG account credential only with the official QG
gateway and has a short timeout. Inputs too large to be sent in full make the
call ineligible — the judge never sees a truncated version.

The judge can only turn a prompt into a one-time approval, with probability
at least 0.85 and a clear margin. It is never consulted for critical-risk
actions, destructive commands, piped installers, outside-workspace access,
escalated sandbox execution, network access, unparseable commands, commands
or arguments that touch credential paths, `request_permissions`, plan or
spec-draft mode, media generation that spends balance, or a path that is
already denied. Network/API failure, rate limiting, timeout, malformed
output, a mismatched response model, low probability, or an unclear margin
all fall back to the normal permission behavior. Approved calls are labeled
in the transcript, stream-json output, and session log with the judge model
and probability. When the judge does not approve, the reason (for example
"judge asked for confirmation", "judge unavailable", or "outside the judge:
dynamic command") is shown in the approval prompt, stream-json, exec JSON,
and session log. The `/config` panel can cycle the user setting.

Residual risks are documented honestly: `git status` may refresh
`.git/index` (stat information only — no controlled content, no execution).
Explicit revisions in `git diff`/`show`/`log` are verified to resolve to
commits (`rev-parse --verify <rev>^{commit}`) before the judge is consulted,
so blobs, trees, and blob-tags are never presented. That verification needs
`git rev-parse --end-of-options`, which requires git 2.30 or newer: on older
git every git command is ineligible ("git < 2.30"). Validation resolves symlinks before
execution, so a concurrent symlink swap between check and use is a theoretical
TOCTOU window — it requires another malicious process already running inside
the user's own workspace, at which point the workspace is already compromised.
Recursive listing tools (`ls -R`, `find`) may enumerate hidden directories
under the working directory; they only print names, not file contents, and
hidden path arguments are themselves ineligible. `rg` and `grep` require
regular-file operands, so they never recurse at all.

This reduces friction for clearly safe commands; it is not a guarantee that
malicious input never reaches the judge. A crafted literal command can still
be presented to the model, and prompt injection inside otherwise literal
arguments remains a residual risk — the judge is a heuristic second opinion,
not a security boundary.

## 8. End-to-end example

A team that wants every contributor's QG to behave the same way commits:

- `AGENTS.md` — project conventions, build commands, do-not-edit lists.
- `.qg/config.json` — provider catalog, default model, allowed tools.
- `.qg/specialists/api-reviewer.md` — the team's PR-review specialist.
- `.qg/hooks.json` — block `rm -rf` on `beforeTool`.
- `.qg/plugins/internal-tooling/` — a plugin that adds the team's internal CLI tools to the agent's toolset.

Each contributor adds only:

- `~/.config/qg/config.json` — their personal API keys, theme, default mode.
- `~/.config/qg/QG.md` — personal preferences that follow them across every project (see section 1).
- `~/.local/share/qg/skills/` — personal skills they keep across projects.

That's it. Run `qg` from the repo root and the agent has the team's full instruction set, every contributor's personal setup, and nothing else.

## 9. Reference

- [README](../README.md) — install, quickstart, command reference.
- [docs/SPECIALISTS.md](SPECIALISTS.md) — full specialist manifest spec.
- [docs/STREAM_JSON_PROTOCOL.md](STREAM_JSON_PROTOCOL.md) — `qg exec` I/O contract.
- [docs/INSTALL.md](INSTALL.md) — install from source or release.
