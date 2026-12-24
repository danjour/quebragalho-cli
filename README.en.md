<p align="center">
  <img src="docs/assets/quebragalho-git.png" alt="Quebra-Galho" width="900">
</p>

<p align="center">
  <a href="README.md">Português</a> · <strong>English</strong> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <a href="README.zh-CN.md">简体中文</a>
</p>

# Quebra-Galho

**Democratizing access to AI.**

QG is a coding assistant that runs right in your terminal. Tell it what you
need, and it reads your project, proposes changes, edits files, and runs
commands. You pick the model and follow along with everything it does.

You can start with a simple question:

```text
Explain how this project works.
```

Or ask for a concrete task:

```text
Find out why the test failed and fix the issue.
```

## Installation

Via npm (Linux, macOS, and Windows with Node 18+):

```bash
npm install -g @quebragalho/cli
qg
```

On Linux or macOS, you can also use the install script:

```bash
curl -fsSL https://raw.githubusercontent.com/quebragalho-dev/quebragalho-cli/main/scripts/install.sh | bash
qg
```

On Windows, use PowerShell:

```powershell
irm https://raw.githubusercontent.com/quebragalho-dev/quebragalho-cli/main/scripts/install.ps1 | iex
qg
```

If PowerShell says `qg.ps1` "cannot be loaded because running scripts is
disabled on this system", run `qg.cmd` instead of `qg` (or run it from `cmd`),
or allow local scripts with
`Set-ExecutionPolicy -Scope CurrentUser RemoteSigned`.

Native ARM64 binaries are available, including for Windows. To install a
specific version on Linux or macOS, replace `vX.Y.Z` with the version you want:

```bash
curl -fsSL https://raw.githubusercontent.com/quebragalho-dev/quebragalho-cli/main/scripts/install.sh | bash -s -- --version vX.Y.Z
```

See more options in the [installation guide](docs/INSTALL.en.md).

## Updating

qg notifies you on startup when a new version is out. You can install it right
away, skip it, read the changelog, or exit.

```bash
qg upgrade
```

`qg update --check` only checks for updates without installing. To disable the
automatic notice, set `QG_NO_UPDATE_CHECK=1`. Details are in the
[update guide](docs/UPDATE.md).

## Getting started

1. Open a terminal in your project folder and run `qg`.
2. On first launch, sign in with your browser or paste your Quebra Galho API key, then pick a model.
3. Type your request and press Enter.

qg follows your system language: Portuguese, English, Japanese, Korean, or
Simplified Chinese. To pick another one, use "Language" in `/config` or set
`QG_LANG` (for example, `QG_LANG=en`). If both are set, `/config` takes
precedence.

To change or register your key later, run `qg login` (or `qg login --device`
to approve access in the browser instead of pasting a key). If something isn't
working, `qg doctor` helps you check your configuration and connection.

### Login and API key

If no key is saved or set in the environment and no other provider is connected,
`qg` (or `quebragalho`) opens a browser-based login screen: the CLI opens the
approval page, shows the link and a short code, and once approved takes you
straight to model selection and chat. To paste an API key instead, press Tab on
that screen. Next time, `qg` opens directly in chat.

- `/logout` (inside the TUI) or `qg logout` removes the saved key, any inline
  key, and old OAuth tokens. The profile is kept. If `QG_API_KEY` or
  `QUEBRAGALHO_API_KEY` is set in your environment, unset it yourself for the
  logout to take effect.
- `--no-browser` (on `qg`, `qg login --device`, and `qg login --oauth`) disables
  automatic browser opening, useful over SSH or without a GUI. The link and code
  are still printed. On interactive startup, `QG_NO_BROWSER=1` has the same
  effect.
- For automation, do not pass the key as an argument (`--api-key`): it would end
  up in your shell history and process list. For a single run, set `QG_API_KEY`
  or `QUEBRAGALHO_API_KEY` in the environment. To validate and save the key,
  pipe it via standard input, for example
  `printenv QG_API_KEY | qg login --api-key-stdin` on Linux/macOS or
  `$env:QG_API_KEY | qg login --api-key-stdin` in PowerShell (or pipe from your
  password manager). `--api-key` still works for compatibility, with a warning.
- Key precedence: inline profile key (and a key passed just to that `qg exec`
  run, e.g. via `--api-key-stdin`) > `QG_API_KEY` / `QUEBRAGALHO_API_KEY` >
  saved key.
- Another OpenAI-compatible endpoint (proxy, OpenRouter, LiteLLM, Ollama):
  `qg login --base-url <url> --name <profile> [--model <model>]`. Pass `--model`,
  because Quebra Galho's default model does not exist at another endpoint. The
  key is verified against that endpoint and stored in the credential vault (not
  in `config.json`) under the profile name. The URL must use https (http is only
  allowed for localhost and private networks) and cannot include user:password.
  That profile's key is never sent to the Quebra Galho gateway, and `qg logout`
  does not remove it.
- OAuth login on your own endpoint:
  `qg login --oauth <profile> --base-url <url> [--model <model>] [--no-browser]`
  (PKCE, callback on 127.0.0.1). Client settings come from
  `QG_OAUTH_<PROFILE>_CLIENT_ID`, `_AUTHORIZE_URL`, and `_TOKEN_URL` (or
  `_ISSUER_URL`), used only during login. The token is verified at
  `<url>/models`, stored encrypted by default, and bound to that URL: if the
  profile later points to another address (for example via a project
  `.qg/config.json`), qg refuses to use it and asks for a new login. It refreshes
  automatically on expiry, on every request (including mid-way through a long
  session), without needing environment variables; if the provider rejects the
  token, qg refreshes it once and retries the request.
  `qg logout` only affects the Quebra Galho profile; `qg auth logout <profile>`
  removes the OAuth login. `qg providers remove <profile>` also deletes the
  login, and `qg providers rename <old> <new>` moves it to the new name (if a
  login with that name already exists, it is kept and qg warns you).

### Connecting other providers

Besides Quebra Galho, qg can connect to several providers at once via API keys.
They all appear together in `/model`, and you can switch models and providers
whenever you like. In the TUI, use `/connect`; in the terminal, run
`qg providers connect <catalog>` (IDs are listed in `qg providers catalog`).
The newly connected provider becomes active.

- API key: `qg providers connect openai` (or `anthropic`, `google`,
  `openrouter`, `xai`, `groq`, `deepseek`, `mistral`) prompts for the key
  without echoing it; in scripts, use `--api-key-stdin`. The key is validated
  with the provider and stored only in the credential vault, never in
  `config.json`: if the vault is unavailable (or set to plaintext,
  `QG_CRED_STORAGE=file`), nothing is saved. For another OpenAI-compatible
  endpoint:
  `qg providers connect custom --base-url <url> --name <profile> [--model <model>]`
  (https, or http only for localhost and private networks).
- Sign in with your account (subscription): qg does not log in on your behalf or
  impersonate another company's app. It talks to the **official client you
  installed**, which handles login and requests on its own over ACP (Agent
  Client Protocol). The easiest way is `/connect`: it lists Codex, Claude, Grok,
  Antigravity, and Devin with the status of each. If a client is missing, qg
  shows the official install command and only runs it with your confirmation,
  then opens the client's own login flow. From the terminal, install the client,
  sign in to your account, and run `qg providers connect <id>`:

  | Client | Install | Sign in | ID |
  | --- | --- | --- | --- |
  | Claude | `npm i -g @agentclientprotocol/claude-agent-acp` | `claude-agent-acp --cli auth login` | `claude-agent` |
  | Codex | `npm i -g @agentclientprotocol/codex-acp` | via `/connect`, which opens the browser | `codex-agent` |
  | Grok | Grok CLI | `grok login` | `grok-agent` |
  | Antigravity | Antigravity CLI | `agy login` | `antigravity-agent` |
  | Devin | Devin CLI | `devin auth login` | `devin-agent` |

  The client command is fixed in the catalog and resolved from your `PATH`; a
  project `.qg/config.json` cannot define this kind of provider. qg stores no
  credentials from that login—it only checks that the client launches and has an
  active session. Once connected, `/model` lists the models the client offers
  and `/effort` lists its reasoning levels.

  The client runs its own tools in your project folder, outside qg's sandbox. qg
  does not control what the client does without asking, such as reading or
  searching files. Actions the client asks to approve follow your permission
  mode: in ask mode, the prompt is shown to you; in plan mode, it is refused; in
  unsafe mode, it is allowed without asking. The exception is the subagent tool
  that qg provides to the client: outside ask mode, it is allowed without
  asking, and the subagent follows the same permission mode (in plan mode, it is
  read-only). Each company sets its own terms for subscription usage; check your
  plan's rules.
- Multiple accounts per official client (`claude-agent`, `codex-agent`, and
  `antigravity-agent`):
  `qg providers accounts add claude-agent Work` creates a named account and
  signs in using the official client pointed at that account's folder
  (`--no-login` only creates the folder);
  `qg providers accounts list` shows the `sistema` account (the default login)
  and saved accounts, with their status and email when known;
  `qg providers accounts use claude-agent work` switches the profile to that
  account (`use ... sistema` returns to the default);
  `qg providers accounts login claude-agent work` signs in to the account again;
  `qg providers accounts rename claude-agent work Personal` changes only the
  account's display name; and
  `qg providers accounts remove claude-agent work --yes` deletes the account
  folder (without `--yes`, it shows what would be removed). The user preference
  `accountAutoSwitch` (in your `config.json`, never in project config; choose it
  in `/config` → "Automatic account switch": Off, At 98%, or At 100%) makes qg
  automatically switch to the next connected account on the same client when the
  current account's quota reaches the chosen threshold, without leaving the
  session. On macOS, Claude's login also leaves a Keychain entry that removal
  does not delete. Multiple accounts are not yet supported for Devin.
- `qg providers list` (or just `qg providers`) shows each profile with its status:
  connected, expired, disconnected, or binding error.
  `qg providers disconnect <profile>` deletes saved credentials; the profile
  stays saved and can be connected again (for an official client, it removes the
  profile and does not touch the client's login). In the TUI, `/providers` shows
  the same panel.

## Day-to-day usage

| Command | Purpose |
| --- | --- |
| `/model` | Pick another model. |
| `/connect` | Connect another provider, using your account or an API key. |
| `/conta` | Switch the official client account (Claude, Codex, Antigravity) without leaving the session. |
| `/mega-brain` | Enable the experimental mode that runs the project's test suite after each edit; the result is extra evidence and the final check still runs. Use `/mega-brain off` to turn it off. |
| `/effort` | Adjust the model's reasoning level. |
| `/roles` | Pick a model for each role, such as subagents, planning, and summarization. |
| `/usage` | View session tokens, cache, context, and cost, account details, and connected provider limits. |
| `/memory` | Save notes that the agent receives in every new conversation. |
| `/plan` | Plan a change before executing it. |
| `/resume` | Continue a saved conversation. |
| `/new` | Start another conversation while keeping the previous one saved. |
| `/fork` | Continue in a copy of the conversation without touching the original. |
| `/voice` | Dictate by voice, with speech recognition running locally on your computer. |
| `/imagem` and `/video` | Generate images and videos. Before spending anything, qg shows the price and asks for your approval. |
| `/permissions` | Check the session's permissions. |
| `/config` | Adjust language, permissions, voice, and other preferences. |
| `/help` | See all other commands. |

You can also attach images, videos, and documents with `/image <file>`, by
dragging the file into the terminal, or by pasting with `Ctrl+V`. PDF, DOCX, and
XLSX files have their text extracted and appear as `[Doc #N]` in your next
message. Videos and animated GIFs are extracted as frames and require ffmpeg:
`qg ffmpeg` checks whether it is installed, and `qg ffmpeg download` downloads a
copy if it's missing.

While the agent is working, you can already send your next message: it enters
the queue and is read right after the current action finishes. `Ctrl+Enter` or
`/agora` sends it immediately. `Ctrl+R` searches prompts you have previously
sent in this folder. When the agent finishes, qg suggests a follow-up message in
dimmed text, and `Tab` or `→` accepts the suggestion.

To return to a conversation after closing the terminal, note the ID printed on
exit (`To continue: qg --continue <id>`):

```bash
qg --continue            # most recent session in this folder
qg --continue <id>       # that specific session (-c is the shortcut)
qg --resume              # pick from a list (same as /resume without an id)
qg --resume <id>         # that specific session
```

Resuming brings you back to the exact spot where you left off: the conversation,
model, and effort are restored, and the next turn continues from the real
history without summarization.

To resume with a different model, combine it with `-m`
(`qg -m <model> --continue <id>`): the requested model overrides the one saved
in the session, and qg notifies you of the switch on startup.

In the model and reasoning-level panels, Enter applies your choice for this
session only, `Ctrl+D` saves it as the default, and Esc closes the panel. Use
Shift+Tab to toggle the permission mode and Shift+↑/Shift+↓ to step the
session's reasoning level up or down without losing what you're typing.

In ask mode, qg can also open pages in the browser (`/browser-use`) and operate
other application windows (`/computer-use`), always with your approval. Both are
enabled by default; use `/config` to turn them off. To work without touching the
current directory, `qg --worktree [name]` (or `-w`) opens qg in a separate git
worktree.

You can also run a single request without opening the interactive interface:

```bash
qg exec "Explain this project's tests"
```

For scripts, `qg exec` accepts time and spending limits (`--timeout`,
`--max-budget-brl`) and can return the response as JSON matching a schema you
define (`--json-schema`). See `qg exec --help`.

`qg models` lists the available models. `qg --help` shows all terminal commands,
including options for using QG in scripts.

## Subagents on other providers

The main model can delegate a task to a subagent running on another provider or
model configured in qg. Just ask—for example: "use a subagent from the Codex
account to review this" or "use qg subagents with model `glm-5.2`".

Under the hood, the `Task` tool accepts an optional `model` parameter in
`<provider>/<model>` format (e.g. `codex-agent/gpt-6.3-astra`, `qg/glm-5.2`,
`claude-agent/haiku`). Without `model`, qg uses the specialist manifest's model,
then the `task` role in config, then the main session's model. Outside qg, the
same subagent is available to official clients through the MCP server
`qg serve --mcp --subagents`, which exposes only the `subagent` and
`subagent_wait` tools. The server's `--permission-mode` controls what the
subagent can do: `plan` and `spec-draft` are read-only; `ask`, `auto`, and
`member-auto` run as in auto mode—the subagent edits files in the folder and
runs commands under the sandbox rules, and approval happens when the client
approves the `subagent` tool call; `unsafe` runs in bypass mode, with the same
access as the parent.

Recommendation: keep the sandbox enabled (`sandbox.enabled` in config) when
using subagents. When it is enabled and a backend is available (check with
`qg doctor`), subagent writes and commands stay confined to the working
directory; without a backend, commands run without native isolation. With the
sandbox disabled, an automatic approver allows writes inside the folder and
common commands, and denies `sudo`/`su`/`doas`, nested shells (`bash -c`,
`eval`), writing or copying outside the folder, network access, and destructive
commands; however, an arbitrary program (such as `python3 -c ...`) can still
reach files outside the folder because nothing isolates the process.

## See it in action

Screenshots of qg 0.0.33 on macOS (interface shown in Portuguese). Prices,
tokens, and costs vary by model and prompt.

**Start screen**

Launching qg in a project folder.

![Quebra-Galho start screen](docs/assets/demo-inicio.png)

**An end-to-end fix**

qg finds the bug, edits the file, runs the tests, and explains what changed.

![Fixing a test, showing the changed snippet, passing tests, and explanation](docs/assets/demo-sessao.png)

**Permission request**

In ask mode, qg asks before accessing the network.

![Permission request to access the network](docs/assets/demo-permissao.png)

**Model picker**

Models from each provider, with the input price per million tokens.

![QG model picker panel with prices](docs/assets/demo-model.png)

**Reasoning level**

How much the model thinks before answering.

![QG reasoning level panel](docs/assets/demo-effort.png)

**Session usage**

Cache, tokens, context, and cost for the session.

![Usage panel showing cache, tokens, and cost](docs/assets/demo-usage.png)

**Connect providers**

Official clients and API-key providers, with the status of each.

![Panel to connect providers](docs/assets/demo-conectar.png)

Each call receipt shows the model, speed in `tok/s` when a real measurement is
available, and cost. Official clients do not show per-call cost. Token totals
are in `/usage`. See the [TUI telemetry guide](docs/TUI_TELEMETRY.md) for
details.

## Security

QG can modify files and run commands. Review permission requests and inspect
changes before incorporating them into your project.

- In ask mode, which is the default, qg edits files in the project folder
  without asking, except inside `.git`, `.qg`, and `.agents`. With the OS
  sandbox active, it also runs commands without asking, because the OS only
  lets them write to that folder and temporary directories and blocks network
  access. It asks before accessing the network, touching files outside the
  folder, or running destructive commands. Without the sandbox, it asks before
  every command.
- Each OS isolates agent commands: Seatbelt on macOS, bwrap on Linux, and the
  Windows sandbox environment. `qg doctor` checks whether the sandbox is
  active.
- Use `/permissions` to see what the current session is allowed to do.
- To allow writing to another folder, use `--add-dir <folder>` or
  `/add-dir <folder>`.
- `--yolo` is a shortcut for `--dangerously-skip-permissions` in both the TUI
  and `qg exec`. Unsafe mode skips approvals and may disable environment
  protections. The older name, `--skip-permissions-unsafe`, still works.
- Do not include API keys in messages, screenshots, or project files.

Conversations are stored locally. The content needed to answer your request is
sent to the model you chose. To report a security vulnerability, follow
[SECURITY.md](SECURITY.md).

## Want to go further?

- [Install and update](docs/INSTALL.en.md)
- [What changed in each version](CHANGELOG.md)
- [Change the theme](docs/THEMES.md)
- [Add skills, tools, and integrations](docs/EXTENDING.md)
- [Use QG from your code (TypeScript and Python SDKs)](sdk/README.md)
- [Get help](SUPPORT.md)
- [Contribute to the project](CONTRIBUTING.md)

<p align="center">
  <img src="docs/assets/mascote_qg.png" alt="Quebra-Galho mascot" width="130">
</p>

Distributed under the [MIT license](LICENSE).
