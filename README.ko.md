<p align="center">
  <img src="docs/assets/quebragalho-git.png" alt="Quebra-Galho" width="900">
</p>

<p align="center">
  <a href="README.md">Português</a> · <a href="README.en.md">English</a> · <a href="README.ja.md">日本語</a> · <strong>한국어</strong> · <a href="README.zh-CN.md">简体中文</a>
</p>

# Quebra-Galho

**AI 접근의 민주화.**

QG는 터미널에서 바로 코딩을 도와주는 도구입니다. 필요한 것을 요청하면
프로젝트를 읽고, 변경 사항을 제안하고, 파일을 편집하고, 명령을 실행합니다.
모델은 여러분이 선택하고 진행 상황을 지켜볼 수 있습니다.

간단한 질문으로 시작할 수 있습니다:

```text
이 프로젝트가 어떻게 동작하는지 설명해 줘.
```

또는 구체적인 작업을 요청할 수도 있습니다:

```text
실패한 테스트의 원인을 찾아서 문제를 고쳐 줘.
```

## 설치

npm 사용 (Linux, macOS 및 Node 18+가 있는 Windows):

```bash
npm install -g @quebragalho/cli
qg
```

Linux 또는 macOS에서는 스크립트로도 설치할 수 있습니다:

```bash
curl -fsSL https://raw.githubusercontent.com/quebragalho-dev/quebragalho-cli/main/scripts/install.sh | bash
qg
```

Windows에서는 PowerShell을 사용하세요:

```powershell
irm https://raw.githubusercontent.com/quebragalho-dev/quebragalho-cli/main/scripts/install.ps1 | iex
qg
```

PowerShell에서 `qg.ps1`이 "스크립트 실행이 비활성화되어 있어 로드할 수 없다"고
나오면 `qg` 대신 `qg.cmd`를 사용하거나(또는 `cmd`로 실행), 로컬 스크립트를
`Set-ExecutionPolicy -Scope CurrentUser RemoteSigned`로 허용하세요.

Windows를 포함한 ARM64용 네이티브 바이너리도 있습니다. Linux 또는 macOS에서
특정 버전을 선택하려면 `vX.Y.Z`를 원하는 버전으로 바꾸세요:

```bash
curl -fsSL https://raw.githubusercontent.com/quebragalho-dev/quebragalho-cli/main/scripts/install.sh | bash -s -- --version vX.Y.Z
```

더 많은 옵션은 [설치 가이드](docs/INSTALL.ko.md)를 참조하세요.

## 업데이트

qg는 새 버전이 나오면 시작할 때 알려줍니다. 바로 설치하거나, 건너뛰거나,
변경 로그를 읽거나, 종료할 수 있습니다.

```bash
qg upgrade
```

`qg update --check`는 설치하지 않고 확인만 합니다. 자동 알림을 끄려면
`QG_NO_UPDATE_CHECK=1`을 사용하세요. 자세한 내용은
[업데이트 가이드](docs/UPDATE.md)를 참조하세요.

## 시작하기

1. 프로젝트 폴더에서 터미널을 열고 `qg`를 실행하세요.
2. 처음 실행하면 브라우저로 로그인하거나 Quebra Galho 키를 붙여넣고 모델을 선택하세요.
3. 요청을 입력하고 Enter를 누르세요.

qg는 컴퓨터의 언어를 따릅니다(포르투갈어, 영어, 일본어, 한국어, 중국어 간체).
다른 언어를 선택하려면 `/config`에서 "언어"를 사용하거나 `QG_LANG`을
설정하세요(예: `QG_LANG=ko`). 둘 다 설정되어 있으면 `/config`의 설정이
적용됩니다.

나중에 키를 변경하거나 등록하려면 `qg login`을 사용하세요(또는 키를 붙여넣는 대신
브라우저에서 접근을 승인하려면 `qg login --device`). 문제가 발생하면
`qg doctor`가 설정과 연결을 확인하는 데 도움이 됩니다.

### 로그인과 키

저장된 키나 환경 변수의 키가 없고 다른 연결된 제공자도 없으면 `qg`(또는
`quebragalho`)가 브라우저를 사용하는 입력 화면을 엽니다: CLI가 승인 페이지를 열고,
링크와 짧은 코드를 보여주며, 승인 후 바로 모델 선택과 채팅으로 이동합니다. API 키를
붙여넣으려면 그 화면에서 Tab을 사용하세요. 다음부터는 `qg`가 바로 채팅으로 열립니다.

- `/logout`(TUI 내부) 또는 `qg logout`은 저장된 키, 인라인 키 및 오래된 OAuth
  토큰을 제거합니다. 프로필은 유지됩니다. `QG_API_KEY` 또는 `QUEBRAGALHO_API_KEY`가
  설정되어 있다면 로그아웃이 유효하려면 직접 제거하세요.
- `--no-browser`(`qg`, `qg login --device`, `qg login --oauth`에서)는 브라우저
  자동 열기를 비활성화하며, SSH나 그래픽 인터페이스가 없는 환경에서 유용합니다.
  링크와 코드는 계속 표시됩니다. 대화형 시작에서 `QG_NO_BROWSER=1`도 같은 효과입니다.
- 자동화에서는 키를 인수(`--api-key`)로 전달하지 마세요: 셸 기록과 프로세스 목록에
  남게 됩니다. 한 번의 실행에는 환경 변수 `QG_API_KEY` 또는 `QUEBRAGALHO_API_KEY`를
  사용하세요. 키를 검증하고 저장하려면 표준 입력을 사용하세요. 예를 들어 Linux/macOS에서는
  `printenv QG_API_KEY | qg login --api-key-stdin`, PowerShell에서는
  `$env:QG_API_KEY | qg login --api-key-stdin`(또는 비밀번호 관리자에서 파이프).
  `--api-key`는 호환성을 위해 여전히 작동하지만 경고를 표시합니다.
- 키 우선순위: 프로필의 인라인 키(및 해당 `qg exec` 실행에만 전달된 키, 예:
  `--api-key-stdin` 사용) > `QG_API_KEY` / `QUEBRAGALHO_API_KEY` > 저장된 키.
- OpenAI 호환 다른 엔드포인트(프록시, OpenRouter, LiteLLM, Ollama):
  `qg login --base-url <url> --name <프로필> [--model <모델>]`. Quebra Galho의 기본
  모델은 다른 주소에 존재하지 않으므로 `--model`을 지정하세요. 키는 해당 주소에서
  확인되며 프로필 이름과 함께 자격 증명 저장소에 저장됩니다(`config.json`이 아님).
  URL은 https여야 하며(http는 localhost와 사설 네트워크만 허용) 사용자:비밀번호를
  포함할 수 없습니다. 이 프로필의 키는 Quebra Galho 게이트웨이로 절대 전송되지 않으며,
  `qg logout`도 이를 제거하지 않습니다.
- 자체 엔드포인트에서 OAuth 로그인:
  `qg login --oauth <프로필> --base-url <url> [--model <모델>] [--no-browser]`(PKCE,
  127.0.0.1 콜백). 클라이언트는 `QG_OAUTH_<PERFIL>_CLIENT_ID`, `_AUTHORIZE_URL`,
  `_TOKEN_URL`(또는 `_ISSUER_URL`)에서 오며, 로그인 시에만 사용됩니다. 토큰은
  `<url>/models`에서 확인되고 기본적으로 암호화되어 저장되며 해당 URL에만 유효합니다:
  프로필이 다른 주소를 가리키게 되면(예: 프로젝트의 `.qg/config.json` 때문에) qg는
  사용을 거부하고 새 로그인을 요청합니다. 만료 시 환경 변수 없이 매 요청마다(긴 세션
  중간에도) 자동으로 갱신되며, 제공자가 토큰을 거부하면 qg는 한 번 갱신하고 요청을
  재시도합니다.
  `qg logout`은 Quebra Galho 프로필만 건드리고, `qg auth logout <프로필>`은 OAuth
  로그인을 제거합니다. `qg providers remove <프로필>`도 로그인을 삭제하며,
  `qg providers rename <이전> <새로운>`은 로그인을 새 이름으로 옮깁니다(해당 이름의
  로그인이 이미 있으면 유지되고 qg가 알립니다).

### 다른 제공자 연결

Quebra Galho 외에도 qg는 API 키로 여러 제공자를 동시에 연결합니다.
모두 `/model`에 함께 나타나며, 원할 때 모델과 제공자를 전환할 수 있습니다.
TUI에서는 `/connect`를, 터미널에서는 `qg providers connect <카탈로그>`를 사용하세요
(id는 `qg providers catalog`에 있습니다). 연결된 제공자가 활성화됩니다.

- API 키: `qg providers connect openai`(또는 `anthropic`, `google`, `openrouter`,
  `xai`, `groq`, `deepseek`, `mistral`)는 키를 표시하지 않고 요청합니다; 스크립트에서는
  `--api-key-stdin`을 사용하세요. 키는 제공자에서 검증되고 자격 증명 저장소에만 저장되며,
  `config.json`에는 절대 저장되지 않습니다: 저장소를 사용할 수 없거나(또는 일반 텍스트인
  경우, `QG_CRED_STORAGE=file`) 아무것도 저장되지 않습니다. 다른 OpenAI 호환
  엔드포인트의 경우: `qg providers connect custom --base-url <url> --name <프로필>
  [--model <모델>]`(https, 또는 http는 localhost와 사설 네트워크만).
- 계정으로 로그인(구독): qg는 대신 로그인해 주지 않으며 다른 회사의 앱인 척하지도
  않습니다. 대신 **여러분이 설치한 공식 클라이언트**와 통신하며, 이 클라이언트가 ACP
  (Agent Client Protocol) 프로토콜로 스스로 로그인과 호출을 수행합니다. 가장 간단한
  방법은 `/connect`입니다. Codex, Claude, Grok, Antigravity, Devin과 각각의 상태를
  보여줍니다. 클라이언트가 없으면 qg가 공식 설치 명령을 표시하고 여러분의 확인을
  받은 뒤에만 실행하며, 그다음 클라이언트 자체의 로그인을 엽니다. 터미널에서는
  클라이언트를 설치하고 계정에 로그인한 뒤 `qg providers connect <id>`를 실행하세요:

  | 클라이언트 | 설치 | 계정 로그인 | Id |
  | --- | --- | --- | --- |
  | Claude | `npm i -g @agentclientprotocol/claude-agent-acp` | `claude-agent-acp --cli auth login` | `claude-agent` |
  | Codex | `npm i -g @agentclientprotocol/codex-acp` | `/connect`에서(브라우저가 열립니다) | `codex-agent` |
  | Grok | Grok CLI | `grok login` | `grok-agent` |
  | Antigravity | Antigravity CLI | `agy login` | `antigravity-agent` |
  | Devin | Devin CLI | `devin auth login` | `devin-agent` |

  클라이언트 명령은 카탈로그에 고정되어 있으며 여러분의 `PATH`에서 옵니다.
  프로젝트의 `.qg/config.json`은 이런 유형의 제공자를 정의할 수 없습니다. qg는 이
  로그인의 어떤 자격 증명도 저장하지 않고, 클라이언트가 열리고 세션이 열려 있는지만
  확인합니다. 클라이언트가 연결되면 `/model`은 클라이언트가 제공하는 모델을,
  `/effort`는 해당 추론 수준을 나열합니다.

  클라이언트는 프로젝트 폴더에서 qg의 격리 밖에서 자체 도구를 실행합니다. 파일
  읽기나 검색처럼 승인 요청 없이 클라이언트가 수행하는 작업은 qg가 제어하지
  않습니다. 클라이언트가 승인을 요청하는 작업은 여러분의 권한 모드를 따릅니다.
  확인 모드에서는 요청이 여러분에게 표시되고, 계획 모드에서는 거부되며, 안전하지
  않은 모드에서는 묻지 않고 허용됩니다. 예외는 qg가 클라이언트에게 제공하는
  서브에이전트 도구입니다. 확인 모드가 아닐 때는 묻지 않고 허용되며, 서브에이전트도
  같은 권한 모드를 따릅니다(계획 모드에서는 읽기만 합니다). 각 회사는 자체 구독의
  사용 규칙을 정합니다. 여러분의 플랜 규칙을 확인하세요.
- 공식 클라이언트당 여러 계정(`claude-agent`, `codex-agent`, `antigravity-agent`):
  `qg providers accounts add claude-agent Trabalho`는 이름이 지정된 계정을 만들고
  해당 폴더를 가리키는 공식 클라이언트로 로그인합니다(`--no-login`은 폴더만 생성);
  `qg providers accounts list`는 `sistema` 계정(기본 로그인)과 저장된 계정을
  상태와 알려진 경우 이메일과 함께 보여줍니다; `qg providers accounts use claude-agent
  trabalho`는 프로필이 해당 계정을 사용하게 합니다(`use ... sistema`는 기본으로 복귀);
  `qg providers accounts login claude-agent trabalho`는 계정에 다시 로그인하고,
  `qg providers accounts rename claude-agent trabalho Pessoal`은 계정의 표시
  이름만 변경하며, `qg providers accounts remove claude-agent trabalho --yes`는
  계정 폴더를 삭제합니다(`--yes` 없이는 무엇이 제거될지 보여줌). 사용자 기본 설정
  `accountAutoSwitch`(여러분의 `config.json`에만, 프로젝트 config에는 절대 없음;
  `/config` → "계정 자동 전환"에서 선택: 꺼짐, 98% 도달 시 또는 100% 도달 시)는
  사용 중인 계정의 할당량이 선택한 한도에 도달하면 qg가 세션을 떠나지 않고 같은
  클라이언트의 다음 연결된 계정으로 자동 전환하게 합니다. macOS에서는 Claude 로그인이
  Keychain에도 항목을 남기며, 제거 시 삭제되지 않습니다. 다중 계정은 아직 Devin에서
  지원되지 않습니다.
- `qg providers list`(또는 그냥 `qg providers`)는 각 프로필의 상태를 보여줍니다:
  연결됨, 만료됨, 연결 해제됨 또는 연결 오류. `qg providers disconnect <프로필>`은
  저장된 자격 증명을 삭제합니다; 프로필은 저장된 상태로 유지되며 다시 연결할 수
  있습니다(공식 클라이언트에서는 프로필을 제거하고 클라이언트 로그인은 건드리지 않음).
  TUI에서 `/providers`는 같은 패널을 보여줍니다.

## 일상에서

| 명령 | 용도 |
| --- | --- |
| `/model` | 다른 모델 선택. |
| `/connect` | 본인 계정 또는 API 키로 다른 제공자 연결. |
| `/conta` | 세션을 떠나지 않고 공식 클라이언트 계정(Claude, Codex, Antigravity) 전환. |
| `/mega-brain` | 각 편집 후 프로젝트 스위트를 실행하는 실험 모드 활성화; 결과는 추가 증거이며 최종 검증은 계속됩니다. `/mega-brain off`로 비활성화. |
| `/effort` | 모델의 추론 수준 조정. |
| `/roles` | 서브에이전트, 계획, 요약 등 역할별로 모델 선택. |
| `/usage` | 세션의 토큰, 캐시, 컨텍스트, 비용, 계정 데이터 및 연결된 제공자의 한도 보기. |
| `/memory` | 새 대화마다 에이전트가 전달받는 메모 저장. |
| `/plan` | 실행 전에 변경 사항 계획. |
| `/resume` | 저장된 대화 계속하기. |
| `/new` | 이전 대화를 저장한 채 새 대화 시작. |
| `/fork` | 원본 대화를 건드리지 않고 복사본에서 계속하기. |
| `/voice` | 내 컴퓨터에서 음성 인식을 처리하여 음성으로 입력. |
| `/imagem` 및 `/video` | 이미지와 동영상 생성. 비용이 발생하기 전에 qg가 가격을 보여주고 승인을 요청합니다. |
| `/permissions` | 세션의 권한 확인. |
| `/config` | 언어, 권한, 음성 등 기본 설정 조정. |
| `/help` | 다른 명령 보기. |

`/image <파일>`로 이미지, 동영상 및 문서를 첨부하거나, 파일을 터미널로 드래그하거나,
`Ctrl+V`로 붙여넣을 수도 있습니다. PDF, DOCX, XLSX는 텍스트가 추출되어 다음 메시지에
`[Doc #N]`으로 들어갑니다. 동영상과 애니메이션 GIF는 프레임으로 들어가며 ffmpeg가
필요합니다. `qg ffmpeg`로 설치 여부를 확인하고, 없으면 `qg ffmpeg download`로
다운로드할 수 있습니다.

에이전트가 작업하는 동안에도 다음 메시지를 보낼 수 있습니다. 메시지는 대기열에
들어가 현재 작업이 끝난 직후 읽힙니다. `Ctrl+Enter` 또는 `/agora`는 즉시 보냅니다.
`Ctrl+R`은 이 폴더에서 이전에 했던 요청을 검색합니다. 에이전트가 작업을 마치면
qg가 다음 메시지를 흐린 글씨로 제안하며, `Tab` 또는 `→`로 수락할 수 있습니다.

터미널을 닫은 후 대화로 돌아가려면 출력에 표시된 id를 기록해 두세요
(`계속하려면: qg --continue <id>`):

```bash
qg --continue            # 이 폴더의 가장 최근 세션
qg --continue <id>       # 해당 세션 (-c가 단축키)
qg --resume              # 목록에서 선택 (id 없는 /resume과 동일)
qg --resume <id>         # 해당 세션
```

복귀는 정확히 있던 곳으로 돌아갑니다: 대화, 모델, 노력 수준이 복원되고
다음 턴은 요약 없이 실제 기록에서 계속됩니다.

다른 모델로 재개하려면 `-m`을 함께 사용하세요(`qg -m <모델> --continue <id>`):
요청한 모델이 세션에 기록된 것보다 우선하며, qg가 열 때 전환을 알립니다.

모델과 수준 패널에서 Enter는 이번 세션에만 선택을 적용하고, `Ctrl+D`는 기본값으로
저장하며, Esc는 닫습니다. Shift+Tab으로 권한 모드를 전환하고, Shift+↑/Shift+↓로
입력 중인 내용을 잃지 않고 세션의 추론 수준을 한 단계 올리거나 내릴 수 있습니다.

확인 모드에서는 qg가 브라우저에서 페이지를 열거나(`/browser-use`) 다른 프로그램의
창을 조작할 수도 있으며(`/computer-use`), 항상 여러분의 승인을 받아 실행합니다.
두 기능 모두 기본적으로 켜져 있으며 `/config`에서 끌 수 있습니다. 현재 폴더를
건드리지 않고 작업하려면 `qg --worktree [이름]`(또는 `-w`)으로 별도의 git
worktree에서 qg를 여세요.

인터페이스를 열지 않고 요청할 수도 있습니다:

```bash
qg exec "이 프로젝트의 테스트를 설명해 줘"
```

스크립트용으로 `qg exec`는 시간 및 비용 제한(`--timeout`, `--max-budget-brl`)을
지원하며, 사용자가 지정한 형식의 JSON으로 응답을 반환할 수 있습니다(`--json-schema`).
자세한 내용은 `qg exec --help`를 확인하세요.

`qg models`는 사용 가능한 모델을 나열합니다. `qg --help`는 스크립트에서
QG를 사용하는 옵션을 포함한 터미널 명령을 보여줍니다.

## 다른 제공자의 서브에이전트

기본 모델은 qg에 구성된 다른 제공자나 모델에서 실행되는 서브에이전트에
작업을 위임할 수 있습니다. 그냥 요청하면 됩니다. 예: "Codex 계정의
서브에이전트를 사용해서 이것을 검토해 줘" 또는 "`glm-5.2` 모델의 qg
서브에이전트를 사용해 줘".

내부적으로 `Task` 도구는 `<제공자>/<모델>` 형식의 선택적 `model` 매개변수를
받습니다(예: `codex-agent/gpt-6.3-astra`, `qg/glm-5.2`, `claude-agent/haiku`).
`model`이 없으면 전문가 매니페스트의 모델, 그 다음 구성의 `task` 역할,
그 다음 기본 세션의 모델이 적용됩니다. qg 외부에서도 같은 서브에이전트를
MCP 서버 `qg serve --mcp --subagents`를 통해 공식 클라이언트가 사용할 수
있으며, `subagent`와 `subagent_wait` 도구만 노출합니다. 이 서버의
`--permission-mode`가 서브에이전트의 권한을 정의합니다: `plan`과 `spec-draft`는
읽기 전용이고; `ask`, `auto`, `member-auto`는 자동 모드처럼 실행됩니다 — 서브에이전트는
폴더에서 파일을 편집하고 샌드박스 규칙하에 명령을 실행하며, 클라이언트가 `subagent`
도구 호출을 승인할 때 승인이 이루어집니다; `unsafe`는 부모와 같은 권한으로
우회 실행합니다.

권장 사항: 서브에이전트를 사용할 때는 샌드박스를 켜 두세요(구성의
`sandbox.enabled`). 켜져 있고 백엔드를 사용할 수 있으면(`qg doctor`로
확인) 서브에이전트의 쓰기와 명령이 작업 폴더에 제한됩니다. 백엔드가
없으면 명령은 네이티브 격리 없이 실행됩니다. 샌드박스가 꺼져 있으면 자동 승인자가 폴더 내 쓰기와 일반 명령을
허용하고 `sudo`/`su`/`doas`, 중첩 셸(`bash -c`, `eval`), 폴더 밖으로의 쓰기나
복사, 네트워크 및 파괴적 명령을 거부하지만; 임의의 프로그램(예: `python3 -c ...`)은
프로세스를 격리하는 것이 없어 여전히 폴더 밖의 파일에 도달할 수 있습니다.

## 동작 보기

macOS에서의 qg 0.0.33 캡처입니다(화면은 포르투갈어로 표시되어 있습니다). 가격,
토큰 및 비용은 모델과 요청에 따라 다릅니다.

**시작 화면**

프로젝트 폴더에서의 qg 진입 화면.

![Quebra-Galho 시작 화면](docs/assets/demo-inicio.png)

**처음부터 끝까지 수정하기**

qg가 오류를 찾고, 파일을 수정하고, 테스트를 실행한 뒤 변경 사항을 설명합니다.

![변경된 부분, 통과한 테스트 및 설명이 포함된 테스트 수정](docs/assets/demo-sessao.png)

**권한 요청**

확인 모드에서는 qg가 네트워크에 접근하기 전에 묻습니다.

![네트워크 접근 권한 요청](docs/assets/demo-permissao.png)

**모델 선택**

각 제공자의 모델과 백만 입력 토큰당 가격.

![가격이 표시된 QG 모델 패널](docs/assets/demo-model.png)

**추론 수준**

응답하기 전에 모델이 얼마나 생각할지 설정합니다.

![QG 추론 수준 패널](docs/assets/demo-effort.png)

**세션 사용량**

세션의 캐시, 토큰, 컨텍스트 및 비용.

![캐시, 토큰 및 비용이 표시된 사용량 패널](docs/assets/demo-usage.png)

**제공자 연결**

공식 클라이언트와 API 키 기반 제공자, 그리고 각각의 상태.

![제공자 연결 패널](docs/assets/demo-conectar.png)

각 호출 영수증에는 모델, 실제 측정이 있을 때의 `tok/s` 속도 및 비용이 표시됩니다.
공식 클라이언트는 호출당 비용을 표시하지 않습니다. 총 토큰은 `/usage`에서 볼 수
있습니다. 자세한 내용은 [인터페이스 텔레메트리 가이드](docs/TUI_TELEMETRY.md)를 참조하세요.

## 보안

QG는 파일을 변경하고 명령을 실행할 수 있습니다. 권한 요청을 검토하고
변경 사항을 프로젝트에 통합하기 전에 확인하세요.

- 기본값인 확인 모드에서는 qg가 `.git`, `.qg`, `.agents`를 제외하고 묻지 않고
  프로젝트 폴더의 파일을 편집합니다. 시스템 격리가 활성화되어 있으면 시스템이
  명령의 쓰기를 해당 폴더와 임시 폴더로만 제한하고 네트워크를 차단하므로 명령도
  묻지 않고 실행합니다. 네트워크에 접근하거나, 폴더 밖을 건드리거나, 파괴적인
  명령을 실행하기 전에는 묻습니다. 격리가 없으면 매 명령 전에 묻습니다.
- 각 시스템은 에이전트의 명령을 격리합니다: macOS의 Seatbelt, Linux의 bwrap,
  Windows의 격리된 환경. `qg doctor`가 격리가 활성 상태인지 확인합니다.
- `/permissions`로 세션이 무엇을 할 수 있는지 파악하세요.
- 다른 폴더에 쓰기를 허용하려면 `--add-dir <폴더>` 또는 `/add-dir <폴더>`를 사용하세요.
- `--yolo`는 TUI와 `qg exec`에서 `--dangerously-skip-permissions`의 단축키입니다.
  안전하지 않은 모드는 승인을 생략하고 환경 보호를 비활성화할 수 있습니다.
  이전 이름 `--skip-permissions-unsafe`는 계속 작동합니다.
- API 키를 메시지, 스크린샷 또는 프로젝트 파일에 포함하지 마세요.

대화는 로컬에 저장됩니다. 요청에 응답하는 데 필요한 콘텐츠가 여러분이 선택한
모델로 전송됩니다. 보안 취약점을 보고하려면 [SECURITY.md](SECURITY.md)를 따르세요.

## 더 알아보기

- [설치 및 업데이트](docs/INSTALL.ko.md)
- [각 버전의 변경 사항](CHANGELOG.md)
- [테마 변경](docs/THEMES.md)
- [스킬, 도구 및 통합 추가](docs/EXTENDING.md)
- [코드에서 QG 사용 (TypeScript 및 Python SDK)](sdk/README.md)
- [도움 요청](SUPPORT.md)
- [프로젝트에 기여](CONTRIBUTING.md)

<p align="center">
  <img src="docs/assets/mascote_qg.png" alt="Quebra-Galho 마스코트" width="130">
</p>

[MIT 라이선스](LICENSE)로 배포됩니다.
