<p align="center">
  <img src="docs/assets/quebragalho-git.png" alt="Quebra-Galho" width="900">
</p>

<p align="center">
  <a href="README.md">Português</a> · <a href="README.en.md">English</a> · <strong>日本語</strong> · <a href="README.ko.md">한국어</a> · <a href="README.zh-CN.md">简体中文</a>
</p>

# Quebra-Galho

**AI へのアクセスを民主化する。**

QG はターミナルで直接コーディングを助けてくれるツールです。必要なことを伝えると、
プロジェクトを読み、変更を提案し、ファイルを編集し、コマンドを実行します。
モデルはあなたが選び、何が起きているかを追跡できます。

簡単な質問から始められます：

```text
このプロジェクトがどう動くか説明して。
```

または具体的なタスクを頼むこともできます：

```text
失敗したテストの原因を見つけて問題を修正して。
```

## インストール

npm 経由（Linux、macOS、Node 18+ の Windows）：

```bash
npm install -g @quebragalho/cli
qg
```

Linux や macOS では、スクリプトでもインストールできます：

```bash
curl -fsSL https://raw.githubusercontent.com/quebragalho-dev/quebragalho-cli/main/scripts/install.sh | bash
qg
```

Windows では PowerShell を使います：

```powershell
irm https://raw.githubusercontent.com/quebragalho-dev/quebragalho-cli/main/scripts/install.ps1 | iex
qg
```

PowerShell が `qg.ps1` は「スクリプトの実行が無効になっているため読み込めません」
と言う場合は、`qg` の代わりに `qg.cmd` を使う（または `cmd` 経由で実行する）か、
`Set-ExecutionPolicy -Scope CurrentUser RemoteSigned` でローカルスクリプトを許可してください。

Windows を含む ARM64 向けのネイティブバイナリもあります。Linux や macOS で
バージョンを指定するには、`vX.Y.Z` を希望のバージョンに置き換えてください：

```bash
curl -fsSL https://raw.githubusercontent.com/quebragalho-dev/quebragalho-cli/main/scripts/install.sh | bash -s -- --version vX.Y.Z
```

その他のオプションは[インストールガイド](docs/INSTALL.ja.md)をご覧ください。

## アップデート

新しいバージョンが出ると、qg は起動時にお知らせします。その場でインストール、
スキップ、changelog の確認、終了が選べます。

```bash
qg upgrade
```

`qg update --check` はインストールせずに確認だけ行います。自動通知を無効にするには
`QG_NO_UPDATE_CHECK=1` を使います。詳細は
[アップデートガイド](docs/UPDATE.md)をご覧ください。

## はじめに

1. プロジェクトのフォルダでターミナルを開き、`qg` を実行します。
2. 初回起動時は、ブラウザでログインするか Quebra Galho のキーを貼り付け、モデルを選びます。
3. リクエストを入力して Enter を押します。

qg はコンピュータの言語設定に従います（ポルトガル語、英語、日本語、韓国語、
簡体字中国語）。別の言語を選ぶには、`/config` の「言語」を使うか、`QG_LANG`
を設定します（例：`QG_LANG=ja`）。両方が設定されている場合は、`/config` の
設定が優先されます。

後でキーを変更・登録するには `qg login`（またはブラウザでアクセスを承認する場合は
`qg login --device`）を使います。うまく動かない場合は、
`qg doctor` が設定と接続の確認に役立ちます。

### ログインとキー

保存されたキーも環境変数のキーもなく、他のプロバイダーも接続されていない場合、
`qg`（または `quebragalho`）はブラウザを使うログイン画面を開きます：CLI が承認ページを開き、リンクと短いコードを表示し、
承認後はそのままモデル選択とチャットに進みます。API キーを貼り付けるには、
その画面で Tab を使います。次回以降、`qg` は直接チャットで開きます。

- `/logout`（TUI 内）または `qg logout` は、保存されたキー、インラインキー、
  古い OAuth トークンを削除します。プロファイルは保持されます。`QG_API_KEY` や
  `QUEBRAGALHO_API_KEY` が設定されている場合は、ログアウトを有効にするために
  自分で削除してください。
- `--no-browser`（`qg`、`qg login --device`、`qg login --oauth` で）はブラウザの
  自動起動を無効にします。SSH や GUI のない環境で便利です。リンクとコードは
  引き続き表示されます。インタラクティブな起動では、`QG_NO_BROWSER=1` も同じ効果があります。
- 自動化では、キーを引数（`--api-key`）として渡さないでください：シェルの履歴や
  プロセスリストに残ってしまいます。一回の実行には環境変数の `QG_API_KEY` または
  `QUEBRAGALHO_API_KEY` を使います。キーを検証して保存するには標準入力を使います。
  例えば Linux/macOS では `printenv QG_API_KEY | qg login --api-key-stdin`、
  PowerShell では `$env:QG_API_KEY | qg login --api-key-stdin`（またはパスワード
  マネージャーからのパイプ）です。`--api-key` は互換性のため引き続き動作しますが、
  警告が表示されます。
- キーの優先順位：プロファイルのインラインキー（および `--api-key-stdin` などで
  `qg exec` のその実行だけに渡されたキー）> `QG_API_KEY` /
  `QUEBRAGALHO_API_KEY` > 保存されたキー。
- OpenAI 互換の別エンドポイント（プロキシ、OpenRouter、LiteLLM、Ollama）：
  `qg login --base-url <url> --name <プロファイル> [--model <モデル>]`。
  Quebra Galho のデフォルトモデルは別のアドレスには存在しないため、`--model` を
  指定してください。キーはそのアドレスで検証され、プロファイル名でクレデンシャル
  vault に保存されます（`config.json` ではなく）。URL は https である必要があり
  （http は localhost とプライベートネットワークのみ）、user:password を含めることは
  できません。このプロファイルのキーが Quebra Galho のゲートウェイに送信されることは
  なく、`qg logout` でも削除されません。
- 独自エンドポイントでの OAuth ログイン：
  `qg login --oauth <プロファイル> --base-url <url> [--model <モデル>] [--no-browser]`（PKCE、
  コールバックは 127.0.0.1）。クライアントは `QG_OAUTH_<PERFIL>_CLIENT_ID`、
  `_AUTHORIZE_URL`、`_TOKEN_URL`（または `_ISSUER_URL`）から取得され、ログイン時のみ使用されます。
  トークンは `<url>/models` で検証され、デフォルトで暗号化して保存され、その URL のみで有効です：
  プロファイルが別のアドレスを指すようになった場合（例えばプロジェクトの `.qg/config.json` により）、
  qg はその使用を拒否し、再ログインを求めます。期限切れになると自動的に更新され、
  リクエストごとに（長いセッションの途中でも）環境変数なしで更新されます。プロバイダーが
  トークンを拒否した場合、qg は一度更新してリクエストを再試行します。
  `qg logout` は Quebra Galho のプロファイルのみに影響します。`qg auth logout <プロファイル>` は
  OAuth ログインを削除します。`qg providers remove <プロファイル>` もログインを削除し、
  `qg providers rename <旧> <新>` はログインを新しい名前に移します（その名前のログインが
  すでに存在する場合は保持され、qg が通知します）。

### 他のプロバイダーを接続する

Quebra Galho に加えて、qg は API キーで複数のプロバイダーに同時に接続できます。
すべて `/model` に一緒に表示され、いつでもモデルとプロバイダーを切り替えられます。
TUI では `/connect`、ターミナルでは `qg providers connect <カタログ>` を使います
（id は `qg providers catalog` にあります）。接続されたプロバイダーがアクティブになります。

- API キー：`qg providers connect openai`（または `anthropic`、`google`、`openrouter`、
  `xai`、`groq`、`deepseek`、`mistral`）はキーを表示せずに尋ねます。スクリプトでは
  `--api-key-stdin` を使います。キーはプロバイダーで検証され、クレデンシャル vault にのみ
  保存され、`config.json` には決して保存されません：vault が利用できない（または
  平文、`QG_CRED_STORAGE=file` の）場合、何も保存されません。OpenAI 互換の別エンドポイントの場合：
  `qg providers connect custom --base-url <url> --name <プロファイル> [--model <モデル>]`
  （https、または http は localhost とプライベートネットワークのみ）。
- アカウントでログイン（サブスクリプション）：qg はあなたの代わりにログインしたり、
  他社のアプリを装ったりしません。**あなたがインストールした公式クライアント**と通信し、
  そのクライアントが ACP（Agent Client Protocol）プロトコルで独自にログインと
  呼び出しを行います。最も簡単な方法は `/connect` です。Codex、Claude、Grok、
  Antigravity、Devin とそれぞれの状態が表示されます。クライアントが入っていない場合、
  qg は公式のインストールコマンドを表示し、あなたの確認を得てから実行します。
  その後、クライアント自身のログインを開きます。ターミナルからは、クライアントを
  インストールしてアカウントにログインし、`qg providers connect <id>` を実行します：

  | クライアント | インストール | アカウントにログイン | Id |
  | --- | --- | --- | --- |
  | Claude | `npm i -g @agentclientprotocol/claude-agent-acp` | `claude-agent-acp --cli auth login` | `claude-agent` |
  | Codex | `npm i -g @agentclientprotocol/codex-acp` | `/connect` から（ブラウザが開きます） | `codex-agent` |
  | Grok | Grok CLI | `grok login` | `grok-agent` |
  | Antigravity | Antigravity CLI | `agy login` | `antigravity-agent` |
  | Devin | Devin CLI | `devin auth login` | `devin-agent` |

  クライアントのコマンドはカタログに固定されており、`PATH` から取得されます。
  プロジェクトの `.qg/config.json` ではこの種のプロバイダーを定義できません。
  qg はこのログインのクレデンシャルを一切保存せず、クライアントが起動し
  セッションが開いていることだけを確認します。クライアントが接続されると、
  `/model` はクライアントが提供するモデルを、`/effort` はその推論レベルを一覧表示します。

  クライアントはプロジェクトフォルダで独自のツールを実行し、qg のサンドボックスの
  外で動作します。ファイルの読み取りや検索など、クライアントが承認を求めずに
  行う操作は qg では制御できません。クライアントが承認を求めてきた操作は、
  あなたの権限モードに従います。確認モードでは確認プロンプトが表示され、
  プランモードでは拒否され、unsafe モードでは確認なしで許可されます。例外は、
  qg がクライアントに提供するサブエージェントツールです。確認モード以外では
  確認なしで許可され、サブエージェントも同じ権限モードに従います（プランモードでは
  読み取り専用です）。各社が自社のサブスクリプションの利用規則を定めています。
  ご自身のプランの規則をご確認ください。
- 公式クライアントごとの複数アカウント（`claude-agent`、`codex-agent`、`antigravity-agent`）：
  `qg providers accounts add claude-agent Trabalho` は名前付きアカウントを作成し、
  そのアカウントのフォルダを指す公式クライアントでログインします（`--no-login` はフォルダのみ作成）。
  `qg providers accounts list` は `sistema` アカウント（デフォルトのログイン）と保存されたアカウントを、
  状態と分かっている場合はメールアドレスとともに表示します。
  `qg providers accounts use claude-agent trabalho` はプロファイルがそのアカウントを
  使うように切り替えます（`use ... sistema` でデフォルトに戻ります）。
  `qg providers accounts login claude-agent trabalho` はアカウントに再ログインし、
  `qg providers accounts rename claude-agent trabalho Pessoal` はアカウントの表示名のみを変更し、
  `qg providers accounts remove claude-agent trabalho --yes` はアカウントのフォルダを削除します
  （`--yes` なしでは、削除される内容を表示します）。ユーザー設定の
  `accountAutoSwitch`（あなたの `config.json` にあり、プロジェクトの config には決して置けません。
  `/config` → 「アカウントの自動切り替え」で選択：オフ、98% に達した時、100% に達した時）により、
  使用中のアカウントのクォータが選択した上限に達した時、qg はセッションを離れずに
  同じクライアントの次の接続済みアカウントへ自動的に切り替わります。macOS では、Claude のログインは
  Keychain にもエントリを残し、これは削除されません。複数アカウントは Devin ではまだ
  サポートされていません。
- `qg providers list`（または `qg providers` のみ）は各プロファイルを状態とともに表示します：
  接続済み、期限切れ、未接続、またはリンクエラー。`qg providers disconnect <プロファイル>` は
  保存されたクレデンシャルを削除します。プロファイルは保存されたままで、再び接続できます
  （公式クライアントの場合はプロファイルを削除し、クライアントのログインには触れません）。
  TUI では `/providers` が同じパネルを表示します。

## 日常の使い方

| コマンド | 用途 |
| --- | --- |
| `/model` | 別のモデルを選ぶ。 |
| `/connect` | 自分のアカウントまたは API キーで別のプロバイダーを接続する。 |
| `/conta` | セッションを離れずに公式クライアント（Claude、Codex、Antigravity）のアカウントを切り替える。 |
| `/mega-brain` | 各編集後にプロジェクトのテストスイートを実行する実験モードを有効化。結果は追加の証拠となり、最終チェックは継続されます。無効化は `/mega-brain off`。 |
| `/effort` | モデルの推論レベルを調整する。 |
| `/roles` | サブエージェント、計画、要約など役割ごとにモデルを選ぶ。 |
| `/usage` | セッションのトークン、キャッシュ、コンテキスト、コスト、アカウント情報、接続済みプロバイダーの上限を見る。 |
| `/memory` | 新しい会話ごとにエージェントへ渡されるメモを保存する。 |
| `/plan` | 実行前に変更を計画する。 |
| `/resume` | 保存された会話を再開する。 |
| `/new` | 前の会話を保存したまま新しい会話を始める。 |
| `/fork` | 元の会話には触れず、コピーで会話を続ける。 |
| `/voice` | 自分のコンピュータ上で音声認識を行い、音声で入力する。 |
| `/imagem` と `/video` | 画像や動画を生成する。課金前に qg が料金を表示し、承認を求めます。 |
| `/permissions` | セッションの権限を確認する。 |
| `/config` | 言語、権限、音声などの設定を調整する。 |
| `/help` | その他のコマンドを見る。 |

`/image <ファイル>` で画像・動画・ドキュメントを添付したり、ファイルをターミナルに
ドラッグしたり、`Ctrl+V` で貼り付けたりもできます。PDF、DOCX、XLSX はテキストが
抽出され、次のメッセージに `[Doc #N]` として入ります。動画とアニメーション GIF は
フレームとして取り込まれ、ffmpeg が必要です：`qg ffmpeg` でインストール済みかを
確認でき、なければ `qg ffmpeg download` でダウンロードできます。

エージェントの作業中でも、次のメッセージを送信できます。メッセージはキューに
入り、現在の処理が終わった直後に読み込まれます。`Ctrl+Enter` または `/agora` で
即座に送信できます。`Ctrl+R` でこのフォルダで過去に行ったリクエストを検索できます。
エージェントの応答が終わると、qg が次のメッセージの候補を薄い文字で提案し、
`Tab` または `→` で受け入れられます。

ターミナルを閉じた後で会話に戻るには、出力に表示される id をメモしてください
（`続けるには: qg --continue <id>`）：

```bash
qg --continue            # このフォルダの最新セッション
qg --continue <id>       # そのセッション（-c がショートカット）
qg --resume              # リストから選択（id なしの /resume と同じ）
qg --resume <id>         # そのセッション
```

復帰は中断した場所に正確に戻ります：会話、モデル、effort が復元され、
次のターンは要約なしで実際の履歴から続きます。

別のモデルで再開するには `-m` を組み合わせます（`qg -m <モデル> --continue <id>`）：
指定されたモデルがセッションに記録されたものに優先し、qg は起動時に切り替えを通知します。

モデルとレベルのパネルでは、Enter はこのセッションのみに選択を適用し、`Ctrl+D`
でデフォルトとして保存、Esc で閉じます。Shift+Tab で権限モードを切り替え、
Shift+↑/Shift+↓ で入力中の内容を失わずにセッションの推論レベルを上下できます。

確認モードでは、qg はブラウザでページを開いたり（`/browser-use`）、他のアプリの
ウィンドウを操作したり（`/computer-use`）することもでき、いずれも常にあなたの
承認を得て実行します。どちらも初期状態で有効になっており、無効にするには `/config`
を使います。現在のフォルダを変更せずに作業するには、`qg --worktree [名前]`
（または `-w`）で別の git worktree に qg を開きます。

インターフェースを開かずにリクエストすることもできます：

```bash
qg exec "このプロジェクトのテストを説明して"
```

スクリプト向けには、`qg exec` で時間や費用の制限（`--timeout`、`--max-budget-brl`）を
指定でき、自分で定義した形式の JSON で応答を受け取ることもできます（`--json-schema`）。
詳しくは `qg exec --help` をご覧ください。

`qg models` は利用可能なモデルを一覧表示します。`qg --help` はターミナルのコマンドを表示します。
スクリプトで QG を使うためのオプションも含まれています。

## 他のプロバイダーでのサブエージェント

メインモデルは、qg に設定された別のプロバイダーやモデルで動作するサブエージェントに
タスクを委任できます。例えば「Codex アカウントのサブエージェントでこれをレビューして」や
「qg のサブエージェントをモデル `glm-5.2` で使って」と頼むだけです。

内部では、`Task` ツールは `<プロバイダー>/<モデル>` 形式のオプションの `model` パラメータを
受け付けます（例：`codex-agent/gpt-6.3-astra`、`qg/glm-5.2`、`claude-agent/haiku`）。
`model` がない場合は、エキスパートのマニフェストのモデル、次に設定の `task` ロール、
次にメインセッションのモデルが使われます。qg の外では、MCP サーバー
`qg serve --mcp --subagents` を通じて公式クライアントからも同じサブエージェントを利用できます。
これは `subagent` と `subagent_wait` ツールのみを公開します。そのサーバーの `--permission-mode` が
サブエージェントの権限を決めます：`plan` と `spec-draft` は読み取り専用。
`ask`、`auto`、`member-auto` は自動モードと同様に動作し、サブエージェントはサンドボックスの
ルールの下でフォルダ内のファイルを編集しコマンドを実行し、承認はクライアントが `subagent`
ツールの呼び出しを承認した時点で行われます。`unsafe` はバイパスで、親と同じ権限で動作します。

推奨：サブエージェントを使う際はサンドボックスを有効にしてください（設定の `sandbox.enabled`）。
有効でバックエンドが利用可能な場合（`qg doctor` で確認）、サブエージェントの書き込みと
コマンドは作業フォルダに閉じ込められます。バックエンドがない場合、コマンドは
ネイティブの分離なしで実行されます。
サンドボックスが無効の場合、自動承認機能はフォルダ内への書き込みと一般的なコマンドを許可し、
`sudo`/`su`/`doas`、ネストしたシェル（`bash -c`、`eval`）、フォルダ外への書き込みやコピー、
ネットワーク、破壊的コマンドを拒否します。しかし任意のプログラム（例えば `python3 -c ...`）は
プロセスを分離するものがないため、フォルダ外のファイルにアクセスできる可能性があります。

## 動作を見る

macOS での qg 0.0.33 のキャプチャ（ポルトガル語表示の画面です）。価格、トークン、
コストはモデルとリクエストによって異なります。

**初期画面**

プロジェクトフォルダでの qg の起動画面。

![Quebra-Galho の初期画面](docs/assets/demo-inicio.png)

**最初から最後までの修正**

qg がエラーを見つけ、ファイルを修正し、テストを実行して変更内容を説明します。

![変更箇所、通過したテスト、説明を含むテスト修正の画面](docs/assets/demo-sessao.png)

**権限リクエスト**

確認モードでは、qg はネットワークにアクセスする前に確認します。

![ネットワークアクセスに対する権限リクエスト](docs/assets/demo-permissao.png)

**モデル選択**

各プロバイダーのモデルと、100 万入力トークンあたりの価格。

![価格付きの QG モデルパネル](docs/assets/demo-model.png)

**推論レベル**

応答前にモデルがどれだけ考えるかを設定します。

![QG の推論レベルパネル](docs/assets/demo-effort.png)

**セッションの使用状況**

セッションのキャッシュ、トークン、コンテキスト、コスト。

![キャッシュ、トークン、コストを表示する使用量パネル](docs/assets/demo-usage.png)

**プロバイダーを接続する**

公式クライアントと API キーによるプロバイダー、およびそれぞれの状態。

![プロバイダー接続パネル](docs/assets/demo-conectar.png)

各呼び出しのレシートには、モデル、実際の測定がある場合の `tok/s` による速度、
コストが表示されます。公式クライアントでは呼び出しごとのコストは表示されません。
トークンの合計は `/usage` で確認できます。詳細は
[インターフェースのテレメトリガイド](docs/TUI_TELEMETRY.md)をご覧ください。

## セキュリティ

QG はファイルを変更し、コマンドを実行できます。権限リクエストを確認し、
変更をプロジェクトに取り込む前にチェックしてください。

- デフォルトの確認モードでは、qg は `.git`、`.qg`、`.agents` を除き、確認なしで
  プロジェクトフォルダ内のファイルを編集します。システムの分離機能が有効な場合、
  システムはコマンドによる書き込みをそのフォルダと一時フォルダのみに制限し、
  ネットワークも遮断するため、コマンドも確認なしで実行します。ネットワークへの
  アクセス、フォルダ外への操作、破壊的なコマンドを実行する前には確認します。
  分離機能が無効な場合は、コマンドを実行するたびに確認します。
- 各システムはエージェントのコマンドを分離します：macOS では Seatbelt、Linux では bwrap、
  Windows では分離環境。`qg doctor` で分離が有効か確認できます。
- `/permissions` でセッションが何をできるかを理解してください。
- 別のフォルダへの書き込みを許可するには `--add-dir <フォルダ>` または `/add-dir <フォルダ>` を使います。
- `--yolo` は TUI と `qg exec` での `--dangerously-skip-permissions` のショートカットです。
   unsafe モードは承認を省略し、環境の保護を無効にする場合があります。
  古い名前 `--skip-permissions-unsafe` も引き続き機能します。
- API キーをメッセージ、スクリーンショット、プロジェクトファイルに含めないでください。

会話はローカルに保存されます。リクエストに応答するために必要なコンテンツは
選択したモデルに送信されます。セキュリティの問題を報告するには
[SECURITY.md](SECURITY.md) に従ってください。

## さらに深く知りたい？

- [インストールとアップデート](docs/INSTALL.ja.md)
- [各バージョンの変更点](CHANGELOG.md)
- [テーマを変更する](docs/THEMES.md)
- [スキル、ツール、インテグレーションを追加する](docs/EXTENDING.md)
- [コードから QG を使う（TypeScript および Python SDK）](sdk/README.md)
- [ヘルプを求める](SUPPORT.md)
- [プロジェクトに貢献する](CONTRIBUTING.md)

<p align="center">
  <img src="docs/assets/mascote_qg.png" alt="Quebra-Galho のマスコット" width="130">
</p>

[MIT ライセンス](LICENSE)の下で配布されています。
