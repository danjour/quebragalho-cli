<p align="center">
  <img src="docs/assets/quebragalho-git.png" alt="Quebra-Galho" width="900">
</p>

<p align="center">
  <a href="README.md">Português</a> · <a href="README.en.md">English</a> · <a href="README.ja.md">日本語</a> · <a href="README.ko.md">한국어</a> · <strong>简体中文</strong>
</p>

# Quebra-Galho

**让 AI 触手可及。**

QG 是一个直接在终端里帮你编程的助手。你提出需求，
它会读取项目、提出修改方案、编辑文件并运行命令。由你选择
模型，并全程掌握进展情况。

可以从一个简单的问题开始：

```text
给我解释一下这个项目是怎么工作的。
```

或者交代一个具体任务：

```text
找出测试失败的原因并修复问题。
```

## 安装

通过 npm（Linux、macOS 和 Windows，需 Node 18+）：

```bash
npm install -g @quebragalho/cli
qg
```

在 Linux 或 macOS 上，也可以使用脚本：

```bash
curl -fsSL https://raw.githubusercontent.com/quebragalho-dev/quebragalho-cli/main/scripts/install.sh | bash
qg
```

在 Windows 上，使用 PowerShell：

```powershell
irm https://raw.githubusercontent.com/quebragalho-dev/quebragalho-cli/main/scripts/install.ps1 | iex
qg
```

如果 PowerShell 提示 `qg.ps1` “无法加载，因为脚本执行已被禁用”，请改用 `qg.cmd` 代替 `qg`
（或通过 `cmd` 运行），或者使用
`Set-ExecutionPolicy -Scope CurrentUser RemoteSigned` 允许本地脚本。

提供 ARM64 原生二进制文件，包括 Windows。在 Linux 或 macOS 上选择指定版本时，
将 `vX.Y.Z` 替换为所需版本：

```bash
curl -fsSL https://raw.githubusercontent.com/quebragalho-dev/quebragalho-cli/main/scripts/install.sh | bash -s -- --version vX.Y.Z
```

更多选项请参阅[安装指南](docs/INSTALL.zh-CN.md)。

## 更新

qg 在启动时会提示新版本。你可以立即安装、
跳过、查看 changelog 或退出。

```bash
qg upgrade
```

`qg update --check` 只检查不安装。要关闭自动提示，
请使用 `QG_NO_UPDATE_CHECK=1`。详情请参阅
[更新指南](docs/UPDATE.md)。

## 快速上手

1. 在项目目录中打开终端并运行 `qg`。
2. 首次打开时，通过浏览器登录或粘贴你的 Quebra Galho 密钥，然后选择一个模型。
3. 输入你的请求并按 Enter。

qg 会跟随电脑的系统语言：葡萄牙语、英语、日语、韩语或简体中文。
如需选择其他语言，请在 `/config` 中使用“语言”，或设置 `QG_LANG`
（例如 `QG_LANG=zh-CN`）。如果两者都已设置，以 `/config` 中的为准。

之后如需更换或登记密钥，使用 `qg login`（或使用 `qg login --device`
在浏览器中授权访问，而不是粘贴密钥）。如果遇到问题，
`qg doctor` 可以帮助检查配置和连接。

### 登录与密钥

如果没有已保存的密钥或环境变量中的密钥，且未连接其他提供商，`qg`（或 `quebragalho`）会打开一个使用浏览器的登录界面：
CLI 打开授权页面，显示链接和一个短代码，授权通过后直接进入模型选择和聊天界面。
如需粘贴 API 密钥，可在该界面按 Tab。之后的启动中，`qg` 会直接进入聊天。

- `/logout`（在 TUI 内）或 `qg logout` 会删除已保存的密钥、任何内联密钥
  以及旧的 OAuth 令牌。个人资料会保留。如果定义了 `QG_API_KEY` 或
  `QUEBRAGALHO_API_KEY`，需要你自己移除它们，退出登录才真正生效。
- `--no-browser`（用于 `qg`、`qg login --device` 和 `qg login --oauth`）禁用自动
  打开浏览器，适用于 SSH 或无图形界面的环境。链接和
  代码仍会显示。在交互式启动中，`QG_NO_BROWSER=1` 有同样的效果。
- 在自动化场景中，不要将密钥作为参数传递（`--api-key`）：它会出现在
  shell 历史记录和进程列表中。单次运行可使用环境变量 `QG_API_KEY`
  或 `QUEBRAGALHO_API_KEY`。要验证并保存密钥，请使用标准输入，
  例如在 Linux/macOS 上 `printenv QG_API_KEY | qg login --api-key-stdin`，
  或在 PowerShell 中 `$env:QG_API_KEY | qg login --api-key-stdin`（也可以从你的
  密码管理器管道输入）。`--api-key` 为兼容性仍可工作，但会显示警告。
- 密钥优先级：个人资料中的内联密钥（以及仅传给某次 `qg exec` 执行的密钥，
  例如通过 `--api-key-stdin`）> `QG_API_KEY` /
  `QUEBRAGALHO_API_KEY` > 已保存的密钥。
- 其他兼容 OpenAI 的端点（代理、OpenRouter、LiteLLM、Ollama）：
  `qg login --base-url <url> --name <个人资料> [--model <模型>]`。请指定 `--model`，
  因为 Quebra Galho 的默认模型在其他地址上并不存在。密钥会在
  该地址验证，并以个人资料名称保存在凭据库中（而不是 `config.json`）。
  URL 必须是 https（http 仅允许 localhost 和私有网络），且不能包含用户名:密码。
  该个人资料的密钥绝不会发送到 Quebra Galho 网关，
  `qg logout` 也不会删除它。
- 在自有端点上使用 OAuth 登录：
  `qg login --oauth <个人资料> --base-url <url> [--model <模型>] [--no-browser]`（PKCE，
  回调地址为 127.0.0.1）。客户端信息来自 `QG_OAUTH_<PERFIL>_CLIENT_ID`、
  `_AUTHORIZE_URL` 和 `_TOKEN_URL`（或 `_ISSUER_URL`），仅在登录时使用。
  令牌会在 `<url>/models` 验证，默认加密保存，且仅对该 URL 有效：如果个人资料
  指向其他地址（例如通过项目的 `.qg/config.json`），qg 会拒绝使用并要求重新登录。
  令牌到期时会在每次请求时自动续期（包括在长会话进行中），无需环境变量；
  如果提供商拒绝令牌，qg 会续期一次并重试请求。
  `qg logout` 只影响 Quebra Galho 个人资料；`qg auth logout <个人资料>` 删除 OAuth
  登录。`qg providers remove <个人资料>` 也会删除登录，而 `qg providers rename
  <旧名> <新名>` 会将登录迁移到新名称（如果该名称已有登录，
  则保留原登录并由 qg 提示）。

### 连接其他提供商

除了 Quebra Galho，qg 还可以通过 API 密钥同时连接多个提供商。
所有提供商都会一起出现在 `/model` 中，你可以随时切换模型和提供商。
在 TUI 中使用 `/connect`；在终端中使用 `qg providers connect <目录名>`（id 列表见
`qg providers catalog`）。连接成功的提供商将被激活。

- API 密钥：`qg providers connect openai`（或 `anthropic`、`google`、`openrouter`、
  `xai`、`groq`、`deepseek`、`mistral`）会以隐藏方式提示输入密钥；在脚本中使用
  `--api-key-stdin`。密钥会在提供商处验证，并只保存在凭据库中，
  绝不写入 `config.json`：如果凭据库不可用（或处于纯文本模式，
  `QG_CRED_STORAGE=file`），则不会保存任何内容。对于其他兼容
  OpenAI 的端点：`qg providers connect custom --base-url <url> --name <个人资料> [--model <模型>]`
  （https，或 http 仅限 localhost 和私有网络）。
- 使用账号登录（订阅）：qg 不会代替你登录，也不会冒充其他公司的应用。
  它与你安装的**官方客户端**通信，由客户端通过 ACP 协议（Agent Client Protocol）
  自行完成登录和调用。最简单的方式是使用 `/connect`：它会列出 Codex、Claude、
  Grok、Antigravity 和 Devin 及其各自状态。如果缺少客户端，qg 会显示官方安装命令，
  且仅在获得你的确认后才会运行；之后再打开客户端自身的登录流程。在终端中，
  请先安装客户端、登录你的账号，然后运行 `qg providers connect <id>`：

  | 客户端 | 安装 | 登录账号 | Id |
  | --- | --- | --- | --- |
  | Claude | `npm i -g @agentclientprotocol/claude-agent-acp` | `claude-agent-acp --cli auth login` | `claude-agent` |
  | Codex | `npm i -g @agentclientprotocol/codex-acp` | 通过 `/connect`（会打开浏览器） | `codex-agent` |
  | Grok | Grok CLI | `grok login` | `grok-agent` |
  | Antigravity | Antigravity CLI | `agy login` | `antigravity-agent` |
  | Devin | Devin CLI | `devin auth login` | `devin-agent` |

  客户端命令固定写在目录中并来自你的 `PATH`；项目的 `.qg/config.json`
  不能定义此类提供商。qg 不保存该登录的任何凭据，只检查客户端能正常启动且
  已有会话。客户端连接后，`/model` 会列出它提供的模型，`/effort` 会列出它的
  推理级别。

  客户端在项目目录中运行自己的工具，不受 qg 的隔离约束。它无需请求批准就能
  执行的操作（如读取和搜索文件），qg 无法控制。它请求批准的操作遵循你的权限
  模式：在询问模式下，请求会显示给你确认；在规划模式下，请求会被拒绝；在
  不安全模式下，请求会不经询问直接放行。例外是 qg 提供给它的子代理工具：
  在非询问模式下，其使用会不经询问直接放行，且子代理遵循相同的权限模式
  （在规划模式下仅读取）。每家公司对订阅的使用规则由各自定义；请查阅你的
  套餐条款。
- 每个官方客户端支持多账号（`claude-agent`、`codex-agent` 和 `antigravity-agent`）：
  `qg providers accounts add claude-agent Trabalho` 创建一个命名账号，并用
  官方客户端指向其专属目录进行登录（`--no-login` 只创建目录）；
  `qg providers accounts list` 显示 `sistema` 账号（默认登录）和已保存的账号，
  包括状态和已知的邮箱；`qg providers accounts use claude-agent trabalho`
  让个人资料改用该账号（`use ... sistema` 恢复默认）；
  `qg providers accounts login claude-agent trabalho` 重新登录该账号，
  `qg providers accounts rename claude-agent trabalho Pessoal` 仅修改账号的显示名称，
  `qg providers accounts remove claude-agent trabalho --yes` 删除账号目录
  （不带 `--yes` 时显示将要删除的内容）。用户偏好
  `accountAutoSwitch`（在你的 `config.json` 中，绝不在项目配置中；可在
  `/config` →“自动切换账号”中设置：关闭、达到 98% 时或达到
  100% 时）会在当前账号配额达到所选上限时，让 qg 自动切换到同一
  客户端的下一个已连接账号，且不退出会话。在 macOS 上，Claude 登录还会在 Keychain 中留下
  条目，删除账号不会清除它。Devin 暂不支持多账号。
- `qg providers list`（或直接 `qg providers`）显示每个个人资料的状态：已连接、
  已过期、已断开或绑定错误。`qg providers disconnect <个人资料>` 删除已保存的
  凭据；
  个人资料仍然保留，可以重新连接（对于官方客户端，会移除个人资料
  但不影响客户端的登录）。在 TUI 中，`/providers` 显示
  相同的面板。

## 日常使用

| 命令 | 用途 |
| --- | --- |
| `/model` | 选择其他模型。 |
| `/connect` | 使用你的账号或 API 密钥连接其他提供商。 |
| `/conta` | 在不退出会话的情况下切换官方客户端账号（Claude、Codex、Antigravity）。 |
| `/mega-brain` | 启用实验模式：每次编辑后运行项目测试套件；结果作为额外证据，最终检查照常进行。使用 `/mega-brain off` 关闭。 |
| `/effort` | 调整模型的推理级别。 |
| `/roles` | 为不同角色选择模型，例如子代理、规划和摘要。 |
| `/usage` | 查看会话的 token、缓存、上下文和成本，以及账号数据和已连接提供商的限额。 |
| `/memory` | 保存笔记，每次新对话时都会提供给代理。 |
| `/plan` | 在执行前先规划变更。 |
| `/resume` | 继续已保存的对话。 |
| `/new` | 开始新对话，保留之前的对话。 |
| `/fork` | 在对话的副本中继续，不影响原对话。 |
| `/voice` | 语音听写，语音识别在你的电脑本地完成。 |
| `/imagem` 和 `/video` | 生成图片和视频。在扣费前，qg 会先显示价格并请求你的批准。 |
| `/permissions` | 查看会话权限。 |
| `/config` | 调整语言、权限、语音和其他偏好设置。 |
| `/help` | 查看其他命令。 |

还可以通过 `/image <文件>` 附加图片、视频和文档，或将文件拖入终端，也可以用
`Ctrl+V` 粘贴。PDF、DOCX 和 XLSX 会被提取文本，并以 `[Doc #N]` 的形式加入
下一条消息。视频和动态 GIF 会以帧的形式传入，且需要 ffmpeg：`qg ffmpeg`
可检查其是否已安装，若缺少，`qg ffmpeg download` 会下载一个版本。

在代理工作期间，你就可以发送下一条消息：它会进入队列，并在当前操作结束后
立即被读取。`Ctrl+Enter` 或 `/agora` 会立即发送。`Ctrl+R` 可搜索你在此目录中
发送过的历史请求。代理完成后，qg 会以浅色文字建议下一条消息，按 `Tab` 或
`→` 即可接受建议。

要在关闭终端后回到之前的对话，记下输出中显示的 id
（`继续方式：qg --continue <id>`）：

```bash
qg --continue            # 此目录最近的会话
qg --continue <id>       # 指定会话（-c 为简写）
qg --resume              # 从列表中选择（等同于不带 id 的 /resume）
qg --resume <id>         # 指定会话
```

恢复后会精确回到当时的状态：对话、模型和努力程度
都会被还原，下一轮基于真实历史继续，不做摘要。

要在其他模型中恢复，加上 `-m`（`qg -m <模型> --continue <id>`）：
指定的模型优先于会话中记录的模型，qg 打开时会提示切换。

在模型和级别面板中，Enter 仅对当前会话应用选择，`Ctrl+D` 保存为默认值，
Esc 关闭。使用 Shift+Tab 切换权限模式，使用 Shift+↑/Shift+↓ 在会话中逐级
上调或下调推理级别，不会丢失你正在输入的内容。

在询问模式下，qg 还可以打开浏览器页面（`/browser-use`）以及操作其他程序的
窗口（`/computer-use`），每一步都必须经过你的同意。两项功能默认开启；
如需关闭，请使用 `/config`。如需在不改动当前目录的情况下工作，可用
`qg --worktree [名称]`（或 `-w`）在独立的 git worktree 中打开 qg。

也可以不打开界面直接提出请求：

```bash
qg exec "解释这个项目的测试"
```

用于脚本时，`qg exec` 支持设置时间和费用上限（`--timeout`、`--max-budget-brl`），
并可按你定义的格式返回 JSON 响应（`--json-schema`）。详见 `qg exec --help`。

`qg models` 列出可用模型。`qg --help` 显示终端命令，
包括在脚本中使用 QG 的选项。

## 其他提供商中的子代理

主模型可以将任务委派给运行在 qg 中配置的另一个
提供商或模型上的子代理。直接提出要求即可，例如：“用
Codex 账号的子代理审查这个”或“用 qg 的子代理在
模型 `glm-5.2` 上处理”。

底层实现中，`Task` 工具接受可选参数 `model`，格式为
`<提供商>/<模型>`（例如 `codex-agent/gpt-6.3-astra`、`qg/glm-5.2`、
`claude-agent/haiku`）。不带 `model` 时，优先使用专家清单中的模型，
其次是配置中的 `task` 角色，最后是主会话的模型。
在 qg 之外，同一个子代理可通过 MCP 服务器 `qg serve --mcp --subagents`
提供给官方客户端，该服务器仅暴露 `subagent` 和 `subagent_wait` 两个工具。
该服务器的 `--permission-mode` 决定子代理的权限：
`plan` 和 `spec-draft` 为只读；`ask`、`auto` 和 `member-auto` 按
自动模式运行——子代理可在目录中编辑文件并在
沙箱规则下运行命令，批准发生在客户端批准 `subagent`
工具调用之时；`unsafe` 以绕过模式运行，拥有与父级相同的权限。

建议：使用子代理时保持沙箱开启（配置中的 `sandbox.enabled`）。
开启且后端可用时（可用 `qg doctor` 检查），子代理的写入和命令都被限制在
工作目录内；没有后端时，命令在没有原生隔离的情况下运行。沙箱关闭时，
自动批准器会放行目录内的写入和常见命令，并拒绝
`sudo`/`su`/`doas`、嵌套 shell（`bash -c`、`eval`）、向目录外
写入或复制、网络访问和破坏性命令；但任意程序
（例如 `python3 -c ...`）仍可能访问目录外的
文件，因为没有任何机制隔离该进程。

## 实际效果

以下为 macOS 上 qg 0.0.33 的截图（界面显示为葡萄牙语）。价格、token 数和
成本因模型和请求而异。

**初始界面**

在项目目录中启动 qg。

![Quebra-Galho 初始界面](docs/assets/demo-inicio.png)

**从头到尾完成一次修复**

qg 找出错误、修改文件、运行测试并解释改了什么。

![一次测试修复，包含修改片段、测试通过和说明](docs/assets/demo-sessao.png)

**权限请求**

在询问模式下，qg 访问网络前会先征求同意。

![访问网络的权限请求](docs/assets/demo-permissao.png)

**模型选择**

各提供商的模型，附每百万输入 token 的价格。

![带价格的 QG 模型面板](docs/assets/demo-model.png)

**推理级别**

控制模型在回答前思考的程度。

![QG 推理级别面板](docs/assets/demo-effort.png)

**会话用量**

会话的缓存、token、上下文和成本。

![显示缓存、token 和成本的用量面板](docs/assets/demo-usage.png)

**连接提供商**

官方客户端和通过 API 密钥连接的提供商，以及各自的状态。

![连接提供商面板](docs/assets/demo-conectar.png)

每次调用的回执都会显示模型、有实际测量时以 `tok/s` 计的速度以及成本。
官方客户端不显示单次调用的成本。token 总数在 `/usage` 中查看。详情请参阅
[界面遥测指南](docs/TUI_TELEMETRY.md)。

## 安全

QG 可以修改文件并执行命令。请审查权限请求，
并在将更改纳入项目之前检查它们。

- 在默认的询问模式下，除了 `.git`、`.qg` 和 `.agents` 之外，qg 无需询问即可
  编辑项目目录中的文件。当系统隔离处于启用状态时，由于系统只允许命令写入该
  目录和临时目录并阻断网络，它也会无需询问直接运行命令。在访问网络、操作目录
  外的文件以及运行破坏性命令之前，它会先征求同意。未启用隔离时，每次运行
  命令前都会询问。
- 每个系统都会隔离代理的命令：macOS 上使用 Seatbelt，Linux 上使用 bwrap，
  Windows 上使用隔离环境。`qg doctor` 会检查隔离是否生效。
- 使用 `/permissions` 了解会话可以做什么。
- 要允许写入其他目录，使用 `--add-dir <目录>` 或 `/add-dir <目录>`。
- `--yolo` 是 TUI 和 `qg exec` 中 `--dangerously-skip-permissions` 的快捷方式。
  不安全模式会跳过批准并可能禁用环境保护。
  旧名称 `--skip-permissions-unsafe` 仍然有效。
- 不要在消息、截图或项目文件中包含 API 密钥。

对话保存在本地。回答请求所需的内容会发送给你选择的
模型。报告安全漏洞请遵循 [SECURITY.md](SECURITY.md)。

## 想了解更多？

- [安装与更新](docs/INSTALL.zh-CN.md)
- [每个版本的变更](CHANGELOG.md)
- [更换主题](docs/THEMES.md)
- [添加技能、工具和集成](docs/EXTENDING.md)
- [在你的代码中使用 QG（TypeScript 和 Python SDK）](sdk/README.md)
- [寻求帮助](SUPPORT.md)
- [为项目做贡献](CONTRIBUTING.md)

<p align="center">
  <img src="docs/assets/mascote_qg.png" alt="Mascote do Quebra-Galho" width="130">
</p>

基于 [MIT 许可证](LICENSE)分发。
