package i18n

const (
	CLIHelpACP                Key = "cli.help.acp"
	CLIHelpAgentEval          Key = "cli.help.agentEval"
	CLIHelpAuth               Key = "cli.help.auth"
	CLIHelpBackends           Key = "cli.help.backends"
	CLIHelpBackendsDoctor     Key = "cli.help.backendsDoctor"
	CLIHelpBalance            Key = "cli.help.balance"
	CLIHelpChanges            Key = "cli.help.changes"
	CLIHelpCompletions        Key = "cli.help.completions"
	CLIHelpConfig             Key = "cli.help.config"
	CLIHelpContext            Key = "cli.help.context"
	CLIHelpCron               Key = "cli.help.cron"
	CLIHelpDaemon             Key = "cli.help.daemon"
	CLIHelpDoctor             Key = "cli.help.doctor"
	CLIHelpExec               Key = "cli.help.exec"
	CLIHelpFFmpeg             Key = "cli.help.ffmpeg"
	CLIHelpHooks              Key = "cli.help.hooks"
	CLIHelpHooksAdd           Key = "cli.help.hooksAdd"
	CLIHelpHooksList          Key = "cli.help.hooksList"
	CLIHelpHooksTarget        Key = "cli.help.hooksTarget"
	CLIHelpInit               Key = "cli.help.init"
	CLIHelpKey                Key = "cli.help.key"
	CLIHelpLogin              Key = "cli.help.login"
	CLIHelpLogout             Key = "cli.help.logout"
	CLIHelpMCP                Key = "cli.help.mcp"
	CLIHelpMCPAdd             Key = "cli.help.mcpAdd"
	CLIHelpMCPApprove         Key = "cli.help.mcpApprove"
	CLIHelpMCPCheck           Key = "cli.help.mcpCheck"
	CLIHelpMCPList            Key = "cli.help.mcpList"
	CLIHelpMCPOAuth           Key = "cli.help.mcpOAuth"
	CLIHelpMCPPermissions     Key = "cli.help.mcpPermissions"
	CLIHelpMCPRemove          Key = "cli.help.mcpRemove"
	CLIHelpMCPToggle          Key = "cli.help.mcpToggle"
	CLIHelpMCPTools           Key = "cli.help.mcpTools"
	CLIHelpMemory             Key = "cli.help.memory"
	CLIHelpModels             Key = "cli.help.models"
	CLIHelpPluginAdd          Key = "cli.help.pluginAdd"
	CLIHelpPluginInfo         Key = "cli.help.pluginInfo"
	CLIHelpPluginRemove       Key = "cli.help.pluginRemove"
	CLIHelpPlugins            Key = "cli.help.plugins"
	CLIHelpPluginsList        Key = "cli.help.pluginsList"
	CLIHelpProviders          Key = "cli.help.providers"
	CLIHelpProvidersAccounts  Key = "cli.help.providersAccounts"
	CLIHelpRepoInfo           Key = "cli.help.repoInfo"
	CLIHelpRepoMap            Key = "cli.help.repoMap"
	CLIHelpRoles              Key = "cli.help.roles"
	CLIHelpRoot               Key = "cli.help.root"
	CLIHelpSandbox            Key = "cli.help.sandbox"
	CLIHelpSandboxCheck       Key = "cli.help.sandboxCheck"
	CLIHelpSandboxGrantClear  Key = "cli.help.sandboxGrantClear"
	CLIHelpSandboxGrantRevoke Key = "cli.help.sandboxGrantRevoke"
	CLIHelpSandboxGrantSet    Key = "cli.help.sandboxGrantSet"
	CLIHelpSandboxGrants      Key = "cli.help.sandboxGrants"
	CLIHelpSandboxPolicy      Key = "cli.help.sandboxPolicy"
	CLIHelpSandboxSetup       Key = "cli.help.sandboxSetup"
	CLIHelpSearch             Key = "cli.help.search"
	CLIHelpServe              Key = "cli.help.serve"
	CLIHelpSessions           Key = "cli.help.sessions"
	CLIHelpSetup              Key = "cli.help.setup"
	CLIHelpSkillAdd           Key = "cli.help.skillAdd"
	CLIHelpSkillInfo          Key = "cli.help.skillInfo"
	CLIHelpSkillRemove        Key = "cli.help.skillRemove"
	CLIHelpSkills             Key = "cli.help.skills"
	CLIHelpSkillsList         Key = "cli.help.skillsList"
	CLIHelpSpec               Key = "cli.help.spec"
	CLIHelpSpecialist         Key = "cli.help.specialist"
	CLIHelpTools              Key = "cli.help.tools"
	CLIHelpToolsList          Key = "cli.help.toolsList"
	CLIHelpToolsMake          Key = "cli.help.toolsMake"
	CLIHelpTrust              Key = "cli.help.trust"
	CLIHelpUpdate             Key = "cli.help.update"
	CLIHelpUsage              Key = "cli.help.usage"
	CLIHelpVerify             Key = "cli.help.verify"
	CLIHelpVersion            Key = "cli.help.version"
	CLIHelpWorktrees          Key = "cli.help.worktrees"
)

func init() {
	for key, text := range map[Key]string{
		CLIHelpACP: `qg acp — serve o Agent Client Protocol (ACP) via stdio

Editores que falam ACP (Zed, JetBrains, Neovim, ...) criam este comando e usam
o QG como backend via JSON-RPC 2.0 em stdin/stdout. O QG guarda seu provedor,
modelo e chaves de API (BYOK); o editor só hospeda o fio da conversa.

Uso:
  qg acp

Não é para rodar interativamente — aponte o ajuste de ACP / agente externo do
seu editor para "qg acp".`,
		CLIHelpAgentEval: `Uso:
  qg eval --suite <path> [flags]
  qg eval run --suite <path> [flags]
  qg eval bench --suite <path> [flags] [--model <id>]
      [--agent-command <argv...>]

Valida suítes offline de eval, pontua uma pasta de trabalho existente ou
compara um comando de agente com pastas de trabalho de referência.

Opções:
      --suite <path>          Arquivo JSON da suíte de eval
      --task <id>             Executa uma tarefa (eval run ou eval bench)
      --workspace <path>      Pasta de trabalho para pontuação local (só eval
                              run, obrigatório)
      --work-root <path>      Raiz para pastas de benchmark materializadas
                              (só eval bench)
      --model <id>            Modelo para matriz do eval bench; repetível
      --models <ids>          Modelos separados por vírgula (bench)
      --timeout <duration>    Timeout por tarefa (ex. 90s, 5m)
      --keep-workspaces       Mantém pastas do benchmark (só bench)
      --report-dir <path>     Grava agent-eval-report.json (eval run
                              ou eval bench)
      --agent-command <argv>  Comando do agente para bench; aceita {prompt},
                              {workspace}, {task_id} e {model}; último, pois
                              consome o resto dos argumentos
      --json                  Imprime a saída em JSON
  -h, --help                  Mostra esta ajuda
`,
		CLIHelpAuth: "Uso:\n  qg auth <command>\n\nComandos:\n  logout <provider>                               Apaga o login de um provedor\n  status [provider]                               Mostra login e expiração\n                                                  (nunca o token)\n  refresh <provider> [--watch]                    Força a atualização do token\n                                                  (--watch mantém atualizado)\n  reset --confirm [--json]                        Limpa todos os logins OAuth\n                                                  e tokens MCP compartilhados\n                                                  (repara stores corrompidos)\n\nO login do Quebra Galho usa chave de API: rode `qg login` para salvá-la —\nQG_API_KEY (ou QUEBRAGALHO_API_KEY) do ambiente também funciona; veja\n`qg setup --help`. Para um endpoint próprio,\n`qg login --oauth <perfil> --base-url <url>` faz login OAuth. Estes comandos\ngerenciam esses logins e os tokens gravados por versões anteriores.\n\nNota: `qg auth status` cobre só os stores de tokens OAuth. Não inclui\na chave de API do provedor Quebra Galho (cofre de credenciais / QG_API_KEY); use\n`qg key` para isso.\n\nArmazenamento: tokens ficam em $XDG_CONFIG_HOME/qg (troque com\nQG_OAUTH_TOKENS_PATH), criptografados em repouso por padrão com AES-256-GCM\n(um segredo por usuário ao lado do arquivo). QG_OAUTH_STORAGE=file grava em\ntexto puro (0600) e QG_OAUTH_STORAGE=keyring usa o keyring do SO (macOS\nKeychain / Linux secret-tool). Um arquivo antigo em texto puro continua sendo\nlido e é criptografado na próxima gravação; versões anteriores do qg só leem o\narquivo criptografado com QG_OAUTH_STORAGE=encrypted-file. Tokens de servidores\nMCP usam o mesmo store.\n\nOpções:\n      --watch    Mantém o token atualizado em primeiro plano (só refresh)\n      --json     Imprime o resultado em JSON (status/logout/reset)\n  -h, --help     Mostra esta ajuda\n",
		CLIHelpBackends: `Uso:
  qg backends [flags]
  qg backends doctor [flags]

Inspeciona o ciclo de vida dos backends de MCP, hook e plugin sem conectar a
servidores MCP externos.

Comandos:
  doctor    Diagnostica a configuração dos backends de MCP, hook e plugin

Opções:
      --json    Imprime os dados do ciclo de vida dos backends em JSON
  -h, --help    Mostra esta ajuda
`,
		CLIHelpBackendsDoctor: `Uso:
  qg backends doctor [flags]

Diagnostica a configuração dos backends de MCP, hook e plugin sem
conectar a servidores MCP externos nem executar hooks/plugins.

Opções:
      --json    Imprime o diagnóstico dos backends em JSON
  -h, --help    Mostra esta ajuda
`,
		CLIHelpBalance: `Uso: qg balance [--json]

Mostra o saldo atual da carteira do Quebra Galho (sempre consulta a API).

Opções:
      --json   Saída legível por máquina (decimais em texto, sem arredondar)
`,
		CLIHelpChanges: "Uso:\n  qg changes inspect [flags]\n  qg changes commit [flags]\n  qg changes push [flags]\n  qg changes pr [flags]\n\nInspeciona mudanças git locais, faz commit e push, e cria pull requests.\n\nOpções:\n  -C, --cwd <path>        Pasta de trabalho\n      --base <ref>        Compara com <ref>...HEAD em vez da árvore de trabalho\n      --diff-bytes <n>    Máximo de bytes de diff incluídos\n  -m, --message <text>    Mensagem de commit para `qg changes commit`\n      --dry-run           Prévia do commit/push sem alterar o git\n      --remote <name>     Remoto do push (padrão: upstream ou origin)\n      --force             Usa force-with-lease no push\n      --title <text>      Título do PR\n      --body <text>       Corpo do PR\n      --fill              Preenche título e corpo do PR pelos commits\n      --draft             Cria o PR como rascunho\n      --yes               Confirma o push para uma branch padrão/protegida\n  -a, --auto              Usa o LLM: commit gera a mensagem, push/pr nomeiam\n                          a branch autocriada (envia o diff ao provedor)\n      --json              Imprime a saída em JSON\n  -h, --help              Mostra esta ajuda\n",
		CLIHelpCompletions: `Gera scripts de completion para o shell.

Uso:
  qg completions <shell>

Argumentos:
  <shell>  Shell de destino: bash, zsh, fish, powershell ou elvish

Exemplos:
  source <(qg completions bash)
  source <(qg completions zsh)
  qg completions fish > ~/.config/fish/completions/qg.fish
  qg completions powershell >> $PROFILE
  eval (qg completions elvish | slurp)

Opções:
  -h, --help  Mostra esta ajuda
`,
		CLIHelpConfig: `Uso:
  qg config [flags]

Inspeciona a configuração Go resolvida sem imprimir segredos.

Opções:
      --json      Imprime o resumo em JSON
  -h, --help      Mostra esta ajuda
`,
		CLIHelpContext: `Uso:
  qg context [flags]

Relata o orçamento de contexto da pasta de trabalho atual.

Opções:
      --json      Imprime o relatório em JSON
  -h, --help      Mostra esta ajuda
`,
		CLIHelpCron: `qg cron — agenda tarefas do agente (primeiro plano, em arquivo)

Uso:
  qg cron add <cron-expr> [--prompt P|--recipe R] [--cwd D]
      [--model M] [--run-now]
  qg cron list [--json]
  qg cron pause <id> | resume <id> | rm <id>
  qg cron run [--once] [--catch-up] [id...]

Expressão cron: 5 campos padrão "minute hour day-of-month month day-of-week".
`,
		CLIHelpDaemon: `Uso: qg daemon <command>

Comandos:
  start [--foreground]      Inicia o daemon (em segundo plano por padrão).
  stop                      Para o daemon em execução com cuidado.
  status                    Mostra o estado do daemon / pool / sessão.
  run --session <id> [--cwd <dir>] [--prompt <text>] [exec flags...]
                            Cria/encaminha uma sessão e transmite a saída.
  attach <session>          Anexa ao stream de uma sessão em execução.
  serve-remote --addr <host:port> --tls-cert <f> --tls-key <f>
      [--bundle-dir <d>]
                            Serve uma ponte de rede opt-in, só TLS, para
                            este daemon. Exige bearer token em
                            $QG_DAEMON_REMOTE_TOKEN (ou
                            $QG_DAEMON_REMOTE_TOKEN_FILE). --bundle-dir
                            ativa uploads de git-bundle, extraídos
                            em worktrees por link.
  link --remote <host:port> --repo <dir> --id <name> [--out <file>]
                            Envia o histórico git do repo para o remoto
                            como bundle e imprime o caminho remoto
                            extraído. --out salva um arquivo de link
                            de sessão (0600). Aceita
                            --token/--ca-cert/--server-name.
  link --show <file>        Imprime um link de sessão salvo.

run e attach aceitam --remote <host:port> [--token <t>] [--ca-cert <f>]
[--server-name <name>] para usar um daemon remoto pela ponte em vez do
socket local. Use o caminho remoto do link como --cwd para rodar
contra um repo linkado.
`,
		CLIHelpDoctor: `Uso:
  qg doctor [flags]

Executa verificações de saúde do backend Go de configuração e provedor.

Opções:
      --json            Imprime o relatório em JSON
      --connectivity    Sonda a conectividade do endpoint
                        do provedor, se disponível
  -h, --help            Mostra esta ajuda
`,
		CLIHelpExec: `Uso:
  qg exec [flags] [prompt]

Executa uma mensagem única no runtime do agente em Go.

Opções:
  -f, --file <path>                  Lê o texto da mensagem de um arquivo
      --image <path>                 Anexa imagem local (repetível; só modelos
                                     de visão)
      --add-dir <path>               Permite escrita em pasta extra (repetível)
      --mode <name>                  Aplica um preset (smart ou mega-brain
                                     experimental). Flags explícitas vencem
  -m, --model <model>                Seleciona o modelo do provedor
      --api-key-stdin                Lê a chave desta execução da primeira
                                     linha da entrada padrão, sem eco (vale
                                     mais que QG_API_KEY,
                                     QUEBRAGALHO_API_KEY e a credencial salva)
      --api-key <key>                Obsoleto: expõe a chave no histórico do
                                     shell e na lista de processos; prefira
                                     QG_API_KEY ou --api-key-stdin
      --use-spec                     Rascunha uma spec e pausa para revisão
      --spec-model <model>           Modelo do rascunho com --use-spec
      --spec-reasoning-effort <effort>
                                     Nível de raciocínio do rascunho
                                     com --use-spec
      --plan                         Modo só leitura: escrita e shell ocultas
      --permission-mode <mode>       Permissão direta (plan, spec-draft, auto,
                                     member, ask, unsafe). Vale mais que --auto;
                                     prefira --plan / --auto no uso interativo.
                                     Para filhos de especialista/swarm.
      --max-turns <number>           Troca o máximo de turnos do loop do agente
      --timeout <duration>           Limita o tempo total (ex.: 30s, 5m, 1d)
      --max-budget-usd <amount>      Para a execução ao atingir o limite em USD
      --max-budget-brl <amount>      Para a execução ao atingir o limite em BRL
      --auto <low|medium|high>       Autonomia (high roda sem isolamento, sem
                                     confirmar e com acesso total ao computador)
      --enabled-tools <tools>        Expõe só estas ferramentas, por vírgula
                                     ou espaço
      --disabled-tools <tools>       Oculta estas ferramentas, por vírgula
                                     ou espaço
      --list-tools                   Lista ferramentas visíveis ao modelo e sai
      --mcp-config <json|arquivo>    Soma servidores MCP só nesta execução
                                     ({"mcpServers": {...}}; repetível). Nada
                                     é gravado. Cabeçalhos aceitam ${VAR};
                                     sem auth/oauth. Em auto e member não
                                     conecta. Também lê QG_MCP_SERVERS
      --profile <profile>            Aceita seleção legada de perfil de modelo
  -r, --reasoning-effort <effort>    Nível de raciocínio (auto omite o campo)
  -C, --cwd <path>                   Define a pasta de trabalho
  -w, --worktree [name]              Roda em worktree git isolada
      --worktree-dir <path>          Pasta base das worktrees criadas
  -i, --input-format text|stream-json
                                     Seleciona o formato de entrada da mensagem
  -o, --output-format text|json|stream-json
                                     Saída em texto, JSON ou JSONL com versão
                                     de schema; "debug" é alias de stream-json
      --json-schema <json>           Valida a resposta final contra um JSON
                                     Schema inline
      --json-schema-file <path>      Valida a resposta final contra um JSON
                                     Schema lido de arquivo
      --prompt <prompt>              Passa o texto da mensagem como flag
      --system-prompt <text>         Substitui o prompt de sistema base
      --system-prompt-file <path>    Substitui o prompt de sistema por arquivo
      --append-system-prompt <text>  Acrescenta instruções ao prompt de sistema
                                     (repetível)
      --append-system-prompt-file <path>
                                     Acrescenta instruções de um arquivo ao
                                     prompt de sistema (repetível)
      --resume [id]                  Retoma sessão; sem id usa a mais recente
      --fork <id>                    Faz fork de sessão para sessão nova
      --calling-session-id <id>      Id da sessão pai do especialista
      --calling-tool-use-id <id>     Id da chamada pai do especialista
      --tag <tag>                    Anexa a tag do runtime à execução
      --depth <number>               Profundidade do aninhamento do especialista
      --session-title <text>         Define o título da sessão criada
      --init-session-id <id>         Cria sessão de execução com este id
      --dangerously-skip-permissions
                                     Libera ferramentas sem confirmação;
                                     comandos rodam sem isolamento e com
                                     acesso total ao computador
      --skip-permissions-unsafe      Alias de --dangerously-skip-permissions
      --yolo                         Alias de --dangerously-skip-permissions
      --allow-escalation             Permite escalar para um modelo
                                     mais forte (escalate_model)
      --self-correct                 Executa o loop de verificar e corrigir
                                     após editar (autocorreção exige
                                     --auto medium ou high)
      --notify <off|bell|notify|both>
                                     Troca o modo de notificação desta execução
      --no-notify                    Desativa notificações desta execução
      --no-completion-gate           Aceita resposta sem ferramenta como final
                                     sem rebaixamento INCOMPLETE (chamadores
                                     conversacionais com operador presente)
      --permission-judge             Liga o juiz de permissões nesta execução
                                     headless (exige sandbox.decisionModel na
                                     configuração; sem a flag o juiz não roda
                                     no exec)
`,
		CLIHelpFFmpeg: `Uso:
  qg ffmpeg [status|baixar] [--root DIR] [--base-url URL]

Comandos:
  status   Mostra o ffmpeg usado para extrair quadros de vídeo
           (do sistema ou o build gerenciado) e sua versão
  baixar   Baixa o build estático fixado (~115–170 MB, uma vez só),
           com SHA-256 conferido: %s do BtbN (variante LGPL)

Opções:
      --root DIR     Pasta de instalação gerenciada (padrão: <config do qg>/tools/ffmpeg)
      --base-url URL Espelho alternativo do release do upstream (padrão: github.com/BtbN)
`,
		CLIHelpHooks: `Uso:
  qg hooks <command>

Comandos:
  list      Lista hooks configurados do QG
  add       Adiciona ou atualiza um hook
  remove    Remove um hook por id
  enable    Ativa um hook por id
  disable   Desativa um hook por id
`,
		CLIHelpHooksAdd: "Uso:\n  qg hooks add <id> --event <event> --command <cmd> [flags]\n\nEventos:\n  beforeTool, afterTool, sessionStart, sessionEnd,\n  specialistStart, specialistStop, permissionRequest, askUser\n\nOpções:\n      --event <event>        Evento do hook (obrigatório)\n      --command <cmd>        Comando a executar (obrigatório)\n      --name <name>          Nome legível do hook\n      --description <text>   Descrição do hook\n      --matcher <pattern>    Matcher de ferramenta (só beforeTool/afterTool)\n      --arg <value>          Argumento do comando (repetível)\n      --user                 Grava na config do usuário em vez da do projeto\n      --json                 Imprime o resultado do comando em JSON\n  -h, --help                 Mostra esta ajuda\n\nHooks novos já nascem ativos; use `qg hooks disable <id>` para desativar.\n",
		CLIHelpHooksList: `Uso:
  qg hooks list [flags]

Opções:
      --json    Imprime a config de hooks em JSON
  -h, --help    Mostra esta ajuda
`,
		CLIHelpHooksTarget: `Uso:
  qg hooks %s <id> [flags]

Opções:
      --user    Usa a config do usuário em vez da do projeto
      --json    Imprime o resultado do comando em JSON
  -h, --help    Mostra esta ajuda
`,
		CLIHelpInit: `qg init — investiga o repositório e gera um AGENTS.md.

Roda um turno do agente com uma varredura local do repo (linguagens, ferramentas
de build/teste, CI, layout da pasta de trabalho), investiga as lacunas e escreve
um AGENTS.md conciso na raiz do repo para as próximas execuções começarem
com contexto.

Uso:
  qg init [exec flags]

Aceita as mesmas flags de 'qg exec' (ex.: --model, -w/--worktree, --add-dir).
`,
		CLIHelpKey:   "Uso: qg key [--json]\n\nMostra o perfil da chave de API do Quebra Galho ativa (apelido: qg whoami).\nA chave em si nunca é impressa.\n\nO perfil reflete a chave que esta execução resolve, nesta ordem: uma chave\ndireta no perfil, depois QG_API_KEY (ou QUEBRAGALHO_API_KEY) do ambiente,\ndepois a chave salva. Uma chave passada só ao `qg exec`, por exemplo com\n`qg exec --api-key-stdin`, vale para aquela execução acima de tudo.\n\nOpções:\n      --json   Saída legível por máquina\n",
		CLIHelpLogin: "Uso:\n  qg login [--api-key-stdin]\n  qg login --device [--no-browser]\n  qg login --base-url <url> --name <perfil> [--model <modelo>] [--api-key-stdin]\n  qg login --oauth <perfil> --base-url <url> [--model <modelo>] [--no-browser]\n\nValida uma chave de API do Quebra Galho em GET /v1/models e a salva no\ncofre de credenciais (provedor qg, ativado). Quando nenhuma chave é passada,\nela é pedida no terminal, oculta em um TTY. --api-key-stdin lê a primeira\nlinha da entrada padrão sem eco, útil quando ela vem de um cofre ou gerente\nde senhas.\nSe o cofre de credenciais estiver indisponível, a chave é gravada em\nconfig.json em texto puro e um aviso é mostrado.\n\nNão passe o valor da chave em --api-key: a flag continua aceita por\ncompatibilidade, mas deixa a chave no histórico do shell e na lista de\nprocessos. Para execuções avulsas, prefira QG_API_KEY (ou\nQUEBRAGALHO_API_KEY) no ambiente; para login e setup, prefira a entrada\npadrão com --api-key-stdin.\n\n--device inicia o fluxo device no navegador: aprove o código mostrado no\nlink impresso e a chave de API da conta é buscada e salva automaticamente.\nO link abre no seu navegador; --no-browser só o imprime (SSH, headless).\n\n--base-url usa outro endpoint compatível com OpenAI (gateway, proxy,\nOpenRouter, LiteLLM, Ollama…): a chave é validada em GET <url>/models e\nsalva no cofre como o perfil --name, que passa a ficar ativo; o perfil qg\nnão é alterado. A URL precisa ser https (http só para localhost e redes\nprivadas) e não pode conter usuário:senha. --model define o modelo padrão\ndo perfil, já que o modelo padrão do catálogo qg não existe em outro\nendpoint. Endpoints locais sem autenticação aceitam qualquer chave.\n\n--oauth faz login OAuth (PKCE, callback em 127.0.0.1) em vez de colar uma\nchave: o provedor OAuth <perfil> vem das variáveis QG_OAUTH_<PERFIL>_CLIENT_ID,\n_AUTHORIZE_URL e _TOKEN_URL (ou _ISSUER_URL), e opcionalmente _CLIENT_SECRET\ne _SCOPES; \"-\" e \".\" no nome viram \"_\". O token é validado em GET\n<url>/models, guardado criptografado junto com o client_id e a URL do token, e\nrenovado quando vence, a cada pedido, sem precisar das variáveis QG_OAUTH_*. O\ntoken só é usado na URL passada em --base-url (mude a URL e faça login de novo);\n`qg auth logout <perfil>` remove o login. Só o fluxo loopback é suportado;\n--no-browser só imprime o link de autorização. Para conectar outros provedores\ncom chave de API, use `qg providers connect` (veja `qg providers --help`).\n\nPrecedência da chave em runtime: uma chave inline no perfil (ou uma chave\npassada só ao qg exec com --api-key-stdin) vale mais que QG_API_KEY (ou\nQUEBRAGALHO_API_KEY) do ambiente. A chave salva vem por último.\n",
		CLIHelpLogout: `Uso: qg logout [--json]

Remove a chave de API salva do Quebra Galho do cofre de credenciais, o
marcador apiKeyStored, qualquer apiKey inline em config.json e tokens
OAuth legados.
O perfil continua em config.json; a próxima abertura interativa mostra o login.

QG_API_KEY / QUEBRAGALHO_API_KEY no seu ambiente não são tocadas: remova-as
você para sair por completo.

Opções:
      --json   Imprime o resultado em JSON
  -h, --help   Mostra esta ajuda
`,
		CLIHelpMCP: `Uso:
  qg mcp <command>

Comandos:
  add <server>      Adiciona ou atualiza um servidor MCP na config do usuário
  remove <server>   Remove um servidor MCP da config do usuário
  enable <server>   Ativa um servidor MCP da config do usuário
  disable <server>  Desativa um servidor MCP da config do usuário
  check <server>    Conecta a um servidor MCP e lista suas ferramentas
  approve <server>  Aprova um servidor MCP de projeto para este projeto
  list              Lista servidores MCP configurados ou ferramentas (--tools)
  oauth             Gerencia credenciais OAuth de servidores MCP remotos
  permissions       Gerencia permissões persistentes de ferramentas MCP
  tools             Inspeciona ferramentas MCP configuradas
`,
		CLIHelpMCPAdd: `Uso:
  qg mcp add <server> [flags] -- <command> [args...]
  qg mcp add <server> --url <url> [flags]

Opções:
      --auth <auth>        Modo de auth de servidores remotos (ex. oauth)
      --disabled           Salva o servidor como desativado
      --env KEY=VALUE      Adiciona variável de ambiente stdio (repetível)
      --header KEY=VALUE   Adiciona cabeçalho HTTP/SSE (repetível)
      --json               Imprime o resultado do comando em JSON
      --type <type>        Transporte MCP: stdio, http ou sse
      --url <url>          URL do endpoint MCP remoto
  -h, --help               Mostra esta ajuda
`,
		CLIHelpMCPApprove: `Uso:
  qg mcp approve [--yes] <server>

Aprova um servidor MCP da camada de projeto para o projeto atual. A
aprovação é lembrada por projeto e vale para o alvo exato aprovado:
trocar command, args, url ou credencial exige aprovar de novo.
Sem --yes, pede confirmação no terminal.
`,
		CLIHelpMCPCheck: `Uso:
  qg mcp check <server> [flags]

Opções:
      --json    Imprime o resultado do comando em JSON
  -h, --help    Mostra esta ajuda
`,
		CLIHelpMCPList: `Uso:
  qg mcp list [flags]

Opções:
      --json     Imprime servidores ou ferramentas MCP em JSON
      --tools    Conecta aos servidores ativos e lista ferramentas MCP
  -h, --help     Mostra esta ajuda
`,
		CLIHelpMCPOAuth: `Uso:
  qg mcp oauth <command>

Comandos:
  login <server>     Executa o fluxo OAuth e salva as credenciais do servidor
  logout <server>    Apaga as credenciais OAuth salvas do servidor
  status [server]    Mostra presença e expiração da credencial (nunca o token)

Opções:
      --json    Imprime o resultado do comando em JSON
  -h, --help    Mostra esta ajuda
`,
		CLIHelpMCPPermissions: `Uso:
  qg mcp permissions <command>

Comandos:
  list                  Lista todas as permissões MCP persistentes
  revoke <server> [<tool>] Revoga a permissão de um servidor ou ferramenta MCP
  clear --confirm       Limpa todas as permissões MCP persistentes

Opções:
      --json       Imprime o resultado do comando em JSON
      --confirm    Confirma a limpeza destrutiva
  -h, --help       Mostra esta ajuda
`,
		CLIHelpMCPRemove: `Uso:
  qg mcp remove <server> [flags]

Opções:
      --json    Imprime o resultado do comando em JSON
  -h, --help    Mostra esta ajuda
`,
		CLIHelpMCPToggle: `Uso:
  qg mcp %s <server> [flags]

Opções:
      --json    Imprime o resultado do comando em JSON
  -h, --help    Mostra esta ajuda
`,
		CLIHelpMCPTools: `Uso:
  qg mcp tools <command>

Comandos:
  list    Lista ferramentas MCP configuradas

Opções:
      --json    Imprime ferramentas MCP em JSON
  -h, --help    Mostra esta ajuda
`,
		CLIHelpMemory: `Uso:
  qg memory [list|add|rm|clear|path] [flags]

Comandos:
  list    Lista entradas de memória do usuário e do projeto (padrão)
  add     Salva uma nova nota na memória do projeto (ou --user)
  rm      Remove uma entrada pelo número (1-based)
  clear   Limpa a memória do projeto (ou --user)
  path    Mostra os caminhos dos arquivos de memória

Opções:
  --user      Usa o escopo global do usuário
  --project   Usa o escopo do projeto atual (padrão)
  --json      Imprime a saída em JSON
  -h, --help  Mostra esta ajuda`,
		CLIHelpModels: `Uso:
  qg models list [flags]

Lista as entradas do registro de modelos do QG.

Opções:
      --json                  Imprime a lista de modelos em JSON
      --provider <provider>   Filtra por openai, anthropic, google ou
                              openai-compatible
      --include-deprecated    Inclui modelos descontinuados
  -h, --help                  Mostra esta ajuda
`,
		CLIHelpPluginAdd: `Uso:
  qg plugin add <git-url|path> [flags]

Instala um plugin de uma URL git ou caminho local. O manifesto é validado e um
hash do conteúdo é registrado em plugins.lock. Nenhum script de
instalação é executado; o plugin continua ativando pelo fluxo normal de
permissão.

Opções:
  -f, --force    Sobrescreve um plugin instalado de outra origem
      --json     Imprime o resultado da instalação em JSON
  -h, --help     Mostra esta ajuda
`,
		CLIHelpPluginInfo: `Uso:
  qg plugins info <id> [flags]

Opções:
      --user    Só plugins do usuário (ignora ./.qg/plugins)
      --json    Imprime os dados do plugin em JSON
  -h, --help    Mostra esta ajuda
`,
		CLIHelpPluginRemove: `Uso:
  qg plugin remove <id>

Remove a pasta de um plugin instalado e sua entrada em plugins.lock.
`,
		CLIHelpPlugins: `Uso:
  qg plugins <command>

Comandos:
  list                 Lista plugins locais do QG
  info <id>            Mostra detalhes do plugin e metadados do lockfile
  add <git-url|path>   Instala plugin (manifesto validado, fixado
                       em plugins.lock)
  remove <id>          Remove um plugin instalado e sua entrada do lockfile
`,
		CLIHelpPluginsList: `Uso:
  qg plugins list [flags]

Opções:
      --json    Imprime os dados de plugins locais em JSON
  -h, --help    Mostra esta ajuda
`,
		CLIHelpProviders: `Uso:
  qg providers current [flags]
  qg providers list [flags]
  qg providers catalog [flags]
  qg providers connect <catalog-id> [flags]
  qg providers disconnect <name> [--json]
  qg providers add <catalog-id> [flags]
  qg providers check [name] [flags]
  qg providers use <name> [flags]
  qg providers remove <name> [flags]
  qg providers rename <old> <new> [flags]
  qg providers setup <catalog-id> [flags]
  qg providers detect [flags]
  qg providers models [name] [flags]
  qg providers accounts list [<catalog-id>] [--json]
  qg providers accounts add <catalog-id> <nome> [--no-login]
  qg providers accounts login <catalog-id> <conta>
  qg providers accounts use <catalog-id> <conta|sistema>
  qg providers accounts rename <catalog-id> <conta> <novo-nome>
  qg providers accounts remove <catalog-id> <conta> [--yes]

Inspeciona perfis de provedor e descritores do catálogo sem imprimir
segredos. List mostra, para cada perfil, o login (conta ou chave de API) e o
estado (conectado, expirado, desconectado ou erro de vínculo).

Connect conecta um provedor do catálogo por chave de API e o deixa ativo;
vários provedores ficam conectados ao mesmo tempo e você troca de modelo
com /model. A chave é validada no provedor, nunca aparece na tela e só é
guardada no cofre de credenciais: se o cofre não estiver disponível, nada é
salvo. Provedores com URL própria também exigem --base-url.
Para entrar com a conta (assinatura), o qg usa o cliente oficial que você
instalou, sem se passar por ele: claude-agent, codex-agent, grok-agent,
antigravity-agent e devin-agent
rodam o cliente em modo ACP, que faz o login e as chamadas por conta própria.
O qg não guarda credencial desse login; ele só confere que o cliente está
instalado e com sessão aberta. O cliente roda as próprias ferramentas na pasta
do projeto, fora do isolamento do qg. O que ele pede para aprovar segue o seu
modo de permissão: no modo aprovação, o pedido aparece para você; no modo
plano, é recusado; no modo inseguro, é aceito sem perguntar. O qg também
oferece a ele a ferramenta de subagentes.
Disconnect apaga o login e a chave guardados do perfil; o perfil continua
salvo e pode ser conectado de novo. Num cliente oficial ele remove o perfil
e não mexe no login do cliente.

Detect sonda runtimes locais em execução (Ollama, LM Studio) e mostra
comandos de adoção mais os próximos passos por provedor.
Models sonda o endpoint de listagem de modelos do provedor (ex.
/v1/models compatível com OpenAI) e lista os modelos servidos —
incluindo endpoints personalizados compatíveis com OpenAI/Anthropic —
então um provedor próprio não precisa de config por modelo.

Opções:
      --json                    Imprime o resumo em JSON
      --connectivity            Sonda o endpoint do provedor no providers check
      --transport <transport>   Filtra descritores do catálogo por transporte

Opções do connect:
      --api-key-stdin           Lê a chave de API da entrada padrão
      --base-url <url>          URL do endpoint (provedor custom)
      --name <name>             Nome do perfil (padrão: o id do catálogo)
      --model <model>           Modelo padrão do perfil
      --auth-method <id>        Método de login do cliente oficial, quando ele
                                oferece mais de um

Opções do add:
      --name <name>             Nome do perfil de provedor salvo
      --model <model>           Troca o modelo padrão do catálogo
      --base-url <url>          Troca a URL base padrão do catálogo
      --api-key-env <name>      Variável de ambiente com a chave de API
      --auth-header <header>    Nome personalizado do cabeçalho da chave de API
      --auth-scheme <scheme>    Prefixo do auth (ex. Bearer ou Token)
      --auth-header-value <v>   Cabeçalho de auth exato; salvo na config
      --header <key=value>      Cabeçalho personalizado do provedor; repetível
      --set-active              Ativa o provedor adicionado

Opções do setup:
      --name <name>             Nome planejado do perfil de provedor
      --model <model>           Modelo planejado (troca o padrão)
      --base-url <url>          URL base planejada (troca o padrão)
      --api-key-env <name>      Variável de ambiente planejada da chave de API
      --set-active              Inclui --set-active no comando add
  -h, --help                    Mostra esta ajuda
`,
		CLIHelpProvidersAccounts: `Uso:
  qg providers accounts list [<catalog-id>] [--json]
  qg providers accounts add <catalog-id> <nome> [--no-login]
  qg providers accounts login <catalog-id> <conta>
  qg providers accounts use <catalog-id> <conta|sistema>
  qg providers accounts rename <catalog-id> <conta> <novo-nome>
  qg providers accounts remove <catalog-id> <conta> [--yes]

Contas nomeadas por cliente oficial (claude-agent, codex-agent e
antigravity-agent): cada conta é uma pasta com o login daquele cliente, e o
perfil conectado passa a usar essa conta. A conta sistema é o login padrão,
sem pasta própria do qg. Contas múltiplas ainda não são suportadas para o
Devin.

List mostra a conta sistema e as contas salvas de cada cliente, com o estado
(conectada ou desconectada), o e-mail quando conhecido e a conta em uso.
Add cria a pasta da conta e entra com o cliente oficial apontado para ela;
--no-login só cria a pasta. Login entra de novo numa conta existente. Use
define qual conta o perfil do cliente usa (sistema volta ao padrão). Rename
muda só o nome exibido da conta, sem mudar a pasta dela. Remove
apaga a pasta da conta (exige --yes) e volta os perfis que a usavam para a
conta sistema.

Opções:
      --json                    Imprime a lista em JSON (list)
      --no-login                Só cria a pasta da conta (add)
      --yes                     Confirma a remoção da pasta da conta (remove)
  -h, --help                    Mostra esta ajuda
`,
		CLIHelpRepoInfo: `qg repo-info — caracteriza o repositório atual (só git local)

Uso:
  qg repo-info [--json] [--cwd <dir>]

Opções:
  --json        Emite a caracterização completa em JSON.
  -C, --cwd     Executa em uma pasta diferente.
`,
		CLIHelpRepoMap: `Uso:
  qg repo-map [flags]

Monta um mapa determinístico do repositório para o contexto do agente e
inspeção local.

Opções:
      --json                Imprime o relatório em JSON
      --query <text>        Mostra arquivos correspondentes ranqueados
                            para a consulta
      --max-files <number>  Limita arquivos ou ocorrências mostradas
      --scan-max-files <n>  Limita arquivos varridos antes de truncar
      --max-depth <number>  Limita a profundidade da varredura
  -h, --help                Mostra esta ajuda
`,
		CLIHelpRoles: `Usage:
  qg roles [list] [--json]
  qg roles set <role> <model|provider/model> [--json]
  qg roles unset <role> [--json]

Roles disponíveis:
  task       Modelo dedicado para delegação de tasks e subagentes (Task e swarm).
  plan       Modelo dedicado para planejamento (qg exec --plan / /plan).
  compaction Modelo dedicado para sumários de compactação de contexto.
  spec       Modelo dedicado para rascunho de specs (qg exec --use-spec / /spec).
  btw        Modelo dedicado para conversas paralelas /btw.
  fast       Modelo leve para tarefas auxiliares (ex.: título automático da sessão).

Exemplos:
  qg roles
  qg roles set task gpt-4o-mini
  qg roles set task openrouter/openai/gpt-5.6-sol
  qg roles unset task`,
		CLIHelpRoot: `Agente de codificação QG no terminal

Uso:
  qg [command]

Comandos:
  exec        Executa uma mensagem única no runtime do agente em Go
  completions Gera scripts de completion para o shell
  daemon      Gerencia o worker em segundo plano (start/stop/status/run/attach)
  setup       Guia a configuração inicial do provedor
  login       Salva e valida sua chave de API do Quebra Galho
  logout      Remove as credenciais salvas do Quebra Galho
  config      Inspeciona a configuração Go resolvida sem expor segredos
  models      Lista as entradas do registro de modelos do QG
  balance     Mostra o saldo atual da carteira do Quebra Galho
  key         Mostra o perfil ativo da chave de API (alias: whoami)
  whoami      Alias de key
  providers   Conecta provedores (conta ou chave de API) e inspeciona os perfis
  doctor      Verifica a saúde do backend de configuração e do provedor
  context     Relata o uso do orçamento de contexto da pasta de trabalho
  repo-map    Monta um mapa determinístico do repositório para o agente
  search      Pesquisa eventos de sessão locais do QG
  find        Alias de search
  sessions    Inspeciona a linhagem das sessões locais do QG
  spec        Revisa e aprova rascunhos salvos do modo spec
  init        Investiga o repositório e gera um AGENTS.md
  specialist  Gerencia perfis de especialista locais do QG
  plugins     Inspeciona, instala e remove plugins locais do QG
  backends    Inspeciona o ciclo de vida dos backends de MCP, hook e plugin
  skills      Inspeciona, instala e remove skills locais do QG
  tools       Gera a estrutura inicial e lista plugin-tools locais do QG
  hooks       Inspeciona a configuração de hooks do QG
  mcp         Gerencia as configurações do backend MCP
  memory      Gerencia a memória persistente do usuário e do projeto
  auth        Gerencia logins OAuth antigos (status, logout, refresh, reset)
  sandbox     Inspeciona a política do ambiente isolado e permissões salvas
  update      Verifica ou aplica atualizações do QG (exige --check ou --apply)
  upgrade     Baixa, verifica e instala atualizações disponíveis da CLI QG
  worktrees   Prepara worktrees git isoladas
  verify      Detecta e executa verificações locais
  trust       Confia na pasta de trabalho para hooks e MCP do projeto
  eval        Valida suítes offline de eval de agentes
  changes     Inspeciona mudanças git locais e faz commit
  usage       Consulta tokens do gateway (relatório de uso = resumo local)
  cron        Agenda tarefas do agente (primeiro plano, em arquivo)
  repo-info   Caracteriza o repositório atual (só git local)
  serve       Executa servidores de protocolo do QG
  acp         Serve o Agent Client Protocol via stdio (backend de editor)
  help        Mostra esta ajuda
  version     Mostra a versão

Opções:
  -h, --help                     Mostra esta ajuda
  -v, --version                  Mostra a versão
  -p, --prompt                   Executa uma mensagem única
  -c, --continue [id]            Abre o qg na conversa (sem id: mais
                                 recente desta pasta; com id: aquela sessão)
      --resume [id]              Retoma sessão (sem id: lista para escolher;
                                 com id: aquela sessão)
  -m, --model <model>            Abre o TUI neste modelo, só nesta sessão
                                 (não muda o padrão do config)
      --reasoning-effort <nível> Abre o TUI com este nível de raciocínio
                                 (auto omite reasoning_effort)
      --add-dir <path>           Permite escrita em pasta extra (repetível)
  -w, --worktree [name]          Abre o TUI em uma worktree git isolada
      --worktree-dir <path>      Pasta base das worktrees criadas
      --allow-escalation         Permite escalar para um modelo
                                 mais forte (escalate_model)
      --no-browser               Mostra o link de login inicial sem abrir
                                 o navegador (ou defina QG_NO_BROWSER=1)
      --dangerously-skip-permissions
                                 Abre o shell interativo sem confirmação;
                                 os comandos rodam sem isolamento e com
                                 acesso total ao computador (ativa !)
      --skip-permissions-unsafe  Alias de --dangerously-skip-permissions
      --yolo                     Alias de --dangerously-skip-permissions
`,
		CLIHelpSandbox: `Uso:
  qg sandbox <command>

Comandos:
  policy      Mostra a política ativa e o backend da plataforma
  setup       Executa a configuração nativa do ambiente isolado da plataforma
  check       Avalia o ambiente isolado para uma ação hipotética de ferramenta
  grants      Gerencia permissões persistentes do ambiente isolado

`,
		CLIHelpSandboxCheck: `Uso:
  qg sandbox check <tool> [flags]

Avalia a decisão do ambiente isolado para uma ação hipotética de ferramenta
com a política resolvida, e mostra o plano, a decisão
(allow/prompt/deny com risco e bloqueio, se houver) e qualquer permissão
persistente da ferramenta. Segredos nos motivos são ocultados.

Opções:
      --side-effect <kind>   read | write | shell | network | none (padrão read)
      --path <path>          Caminho alvo da ação (verificações read/write)
      --reason <text>        Motivo registrado com o pedido
      --json                 Imprime o snapshot legível por máquina
  -h, --help                 Mostra esta ajuda
`,
		CLIHelpSandboxGrantClear: `Uso:
  qg sandbox grants clear --confirm [flags]

Opções:
      --confirm           Confirma remover todas as permissões
                          do ambiente isolado
      --json              Imprime a saída em JSON
  -h, --help              Mostra esta ajuda
`,
		CLIHelpSandboxGrantRevoke: `Uso:
  qg sandbox grants revoke <tool> [flags]

Opções:
      --path <path>       Revoga só a permissão deste arquivo/pasta exato
                          (padrão: revoga todas as permissões da ferramenta)
      --json              Imprime a saída em JSON
  -h, --help              Mostra esta ajuda
`,
		CLIHelpSandboxGrantSet: `Uso:
  qg sandbox grants allow <tool> [flags]
  qg sandbox grants deny <tool> [flags]

Opções:
      --reason <text>     Motivo legível da permissão
      --path <path>       Limita a permissão a um arquivo exato
                          (padrão: a ferramenta toda)
      --json              Imprime a saída em JSON
  -h, --help              Mostra esta ajuda
`,
		CLIHelpSandboxGrants: `Uso:
  qg sandbox grants <command>

Comandos:
  list        Lista permissões persistentes do ambiente isolado
  allow       Permite uma ferramenta de forma persistente
  deny        Nega uma ferramenta de forma persistente
  revoke      Revoga a permissão de uma ferramenta
  clear       Limpa todas as permissões do ambiente isolado
`,
		CLIHelpSandboxPolicy: `Uso:
  qg sandbox policy [flags]

Opções:
      --effective         Mostra a política efetiva (config + guards)
      --json              Imprime a saída em JSON
  -h, --help              Mostra esta ajuda
`,
		CLIHelpSandboxSetup: `Uso:
  qg sandbox setup [flags]

Executa a configuração nativa do ambiente isolado quando o backend
selecionado exige.

Opções:
      --json              Imprime a saída em JSON
  -h, --help              Mostra esta ajuda
`,
		CLIHelpSearch: `Uso:
  qg search [flags] <query>

Pesquisa eventos de sessão locais persistidos do QG.

Opções:
      --json                 Imprime os resultados em JSON
      --limit <number>       Máximo de resultados a retornar
      --context-chars <n>    Caracteres de contexto ao redor de cada ocorrência
      --session-id <id>      Pesquisa uma sessão
      --type <event-type>    Filtra por tipo de evento de sessão
      --reindex              Reconstrói os índices de pesquisa em cache
  -h, --help                 Mostra esta ajuda
`,
		CLIHelpServe: `Uso:
  qg serve --mcp [flags]

Inicia o QG como servidor MCP stdio.

Opções:
      --mcp                   Executa o servidor MCP stdio
  -C, --cwd <path>            Define a pasta de trabalho
                               (recursos + ferramentas)
      --add-dir <path>        Raiz extra de recursos/ferramentas (repetível)
      --allow-unsafe-tools    Expõe ferramentas de escrita e shell ao host MCP
      --subagents             Expõe só as ferramentas subagent e
                               subagent_wait (subagente em outro
                               provedor/modelo configurado)
      --permission-mode <m>   Modo de permissão do subagente (com --subagents):
                               plan/spec-draft/auto/member-auto/ask/unsafe
      --depth <n>             Profundidade atual (com --subagents)
      --calling-session-id <id>
                              Sessão do qg que chamou (com --subagents)
  -h, --help                  Mostra esta ajuda
`,
		CLIHelpSessions: `Uso:
  qg sessions <command> [flags]

Comandos:
  list                  Lista sessões locais do QG
  children <id>         Lista sessões filhas diretas de uma sessão pai
  lineage <id>          Mostra o caminho da linhagem da raiz até a sessão
  tree <id>             Mostra a árvore de sessões filhas
  rewind-plan <id>      Pré-visualiza eventos mantidos e descartados
                        (voltar a um ponto anterior)
  rewind <id>           Restaura arquivos da pasta de trabalho
                        e trunca o log até o ponto de restauração
  compact-plan <id>     Pré-visualiza eventos compactados e preservados
  rm <id>...            Exclui uma ou mais sessões pelo id
  prune                 Remove sessões antigas ou excedentes

Opções:
      --json            Imprime a saída em JSON
      --kind <kind>     Filtra lista/prune por fork, child, side,
                        spec-draft, spec-impl
      --sequence <n>    Sequência alvo (rewind-plan, rewind)
      --event <id>      Evento alvo por id (rewind-plan, rewind)
      --exclude-target  Descarta o evento alvo (rewind-plan, rewind)
      --preserve-last <n> Mantém eventos recentes no compact-plan
      --max-prompt-chars <n> Limite de caracteres da mensagem
                             de resumo do compact-plan
      --older-than <d>  Remove sessões mais antigas que a duração
                        (ex.: 7d, 2w, 24h) — só para prune
      --keep <n>        Mantém as n sessões mais recentes — só para prune
      --dry-run         Mostra o que prune removeria, sem excluir
  -h, --help            Mostra esta ajuda
`,
		CLIHelpSetup: `Uso:
  qg setup <provider> [flags]

Configura <provider> como o provedor ativo. A interface interativa de
configuração foi removida, então o provedor é obrigatório.

Exemplos:
  qg setup qg
  qg setup qg --api-key-env QG_API_KEY
  qg setup qg --api-key-stdin
  qg setup qg --model muse-ember-1.1

Opções:
      --name <name>             Nome do perfil de provedor
      --model <model>           Troca o modelo padrão
      --base-url <url>          Troca a URL base do provedor
      --api-key-stdin           Lê a primeira linha da entrada padrão, sem
                                eco, e salva a chave no cofre de credenciais
      --api-key-env <name>      Salva o nome da variável de ambiente
                                da chave de API; para o provedor qg prefira
                                QG_API_KEY ou QUEBRAGALHO_API_KEY
      --api-key <key>           Obsoleto: ainda salva a chave, mas ela fica
                                no histórico do shell e na lista de processos;
                                prefira --api-key-stdin ou uma
                                variável de ambiente
      --verify                  Sonda o provedor após salvar e relata um erro
                                corrigível se falhar
      --json                    Resultado da configuração em JSON
  -h, --help                    Mostra esta ajuda
`,
		CLIHelpSkillAdd: `Uso:
  qg skill add <git-url|path> [flags]

Instala uma skill de uma URL git ou caminho local na pasta de skills e
registra um hash do conteúdo em skills.lock. O conteúdo baixado nunca é
executado.

Opções:
  -f, --force    Sobrescreve uma skill instalada de outra origem
      --json     Imprime o resultado da instalação em JSON
  -h, --help     Mostra esta ajuda
`,
		CLIHelpSkillInfo: `Uso:
  qg skill info <name> [--json]

Mostra o frontmatter da skill mais a origem registrada e o hash fixado.
`,
		CLIHelpSkillRemove: `Uso:
  qg skill remove <name>

Remove a pasta de uma skill instalada e sua entrada em skills.lock.
`,
		CLIHelpSkills: `Uso:
  qg skills <command>

Comandos:
  list                 Lista as skills encontradas (pasta QG + ~/.agents/skills)
  add <git-url|path>   Instala skill na pasta do QG (fixada
                       por checksum em skills.lock)
  info <name>          Mostra frontmatter, origem e hash fixado da skill
  remove <name>        Remove skill e sua entrada do lockfile do QG

list e info também pesquisam ~/.agents/skills quando existe (somente leitura).
add e remove sempre usam a pasta de skills específica do QG.
`,
		CLIHelpSkillsList: `Uso:
  qg skills list [flags]

Opções:
      --json    Imprime as skills encontradas em JSON
  -h, --help    Mostra esta ajuda
`,
		CLIHelpSpec: `Uso:
  qg spec show <spec-id|draft-session-id> [--json]
  qg spec approve <spec-id|draft-session-id> [--comment <text>] [--json]
  qg spec reject <spec-id|draft-session-id> [--reason <text>] [--json]

Comandos:
  show      Mostra o rascunho salvo da spec
  approve   Aprova o rascunho e cria a sessão de implementação
  reject    Marca um rascunho como rejeitado

Opções:
      --json            Imprime a saída em JSON
      --comment <text>  Nota de aprovação para a mensagem de implementação
      --reason <text>   Motivo da rejeição
  -h, --help            Mostra esta ajuda
`,
		CLIHelpSpecialist: `Uso:
  qg specialist [command] [flags]

Comandos:
  list       Lista especialistas embutidos, do usuário e do projeto
  show NAME  Mostra um perfil de especialista
  create NAME
             Cria um perfil de especialista do usuário
  delete NAME
             Apaga um perfil de especialista do usuário
  edit NAME  Abre um perfil de especialista do usuário em $VISUAL ou $EDITOR
  path       Mostra as pastas de especialistas
  help       Mostra esta ajuda

Opções:
  --json                      Imprime a saída em JSON
  --user                      Usa a pasta de especialistas do usuário (padrão)
  --project                   Usa a pasta .qg/specialists do projeto
  --description <text>        Descrição ao criar
  --prompt <text>             Mensagem de sistema ao criar
  --tools <list>              Ferramentas ao criar (ids/categorias)
  --extends <name>            Especialista base ao criar
  --model <model>             Modelo ao criar
  --reasoning-effort <value>  Nível de raciocínio ao criar
  --force                     Substitui o especialista existente ao criar
`,
		CLIHelpTools: `Uso:
  qg tools <command>

Comandos:
  make <name>    Gera a estrutura inicial de plugin-tool na pasta toolbox
  list           Lista plugin-tools na pasta toolbox
`,
		CLIHelpToolsList: `Uso:
  qg tools list [flags]

Opções:
      --json    Imprime plugin-tools em JSON
  -h, --help    Mostra esta ajuda
`,
		CLIHelpToolsMake: `Uso:
  qg tools make <name> [flags]

Gera a estrutura inicial de plugin-tool (manifesto e stub de entrada) na
pasta toolbox. Após ativar o plugin, a ferramenta fica carregável.

Opções:
      --runtime <shell|node|python>   Linguagem do stub (padrão shell)
      --description <text>            Descrição da ferramenta
      --json                          Imprime o resultado da criação em JSON
  -h, --help                          Mostra esta ajuda
`,
		CLIHelpTrust: `Uso:
  qg trust                Confia na pasta de trabalho atual
  qg trust list [--json]  Lista as raízes de pasta confiáveis
  qg trust remove [--json] [path]
                          Desconfia da pasta atual, ou de um caminho dado

Confiar deixa o QG rodar hooks, plugins e servidores MCP do projeto da pasta
(./.qg/hooks.json, ./.qg/plugins/, config MCP do projeto) e iniciar
language servers para ela (rodam fora do ambiente isolado e podem
executar código do projeto ao indexar). A confiança é exata por pasta.
`,
		CLIHelpUpdate: `Uso:
  qg update --check [flags]
  qg update --apply [flags]
  qg upgrade [flags]

Opções:
      --check                 Verifica a release mais recente do GitHub
                              sem instalar
      --apply                 Baixa, verifica e instala a release mais recente
      --json                  Imprime o resultado da atualização em JSON
      --repo <owner/repo>     Repositório a usar sem endpoint informado
                              (--check e --apply; ignorado como fonte de
                              instalação por apply gerenciado pelo npm)
      --endpoint <url|repo>   URL da API de releases ou slug owner/repo
                              a usar (--check e --apply; ignorado como fonte
                              de instalação por apply gerenciado pelo npm)
      --timeout <duration>    Timeout da verificação de release (padrão 5s)
      --target <platform>     Alvo de release a verificar com --check
                              (ex. windows-x64); inválido com --apply
  -h, --help                  Mostra esta ajuda
`,
		CLIHelpUsage: "Uso:\n  qg usage [--from <when> --to <when> --scope user|key] [--json]\n  qg usage report [flags]\n\n`qg usage` puro consulta o gateway (GET /v1/usage) das últimas 24 horas.\ninput_tokens já inclui tokens de cache; total = input + output.\n\nOpções remotas:\n      --from <YYYY-MM-DD|RFC3339>  Início da janela (padrão: 24h do gateway)\n      --to <YYYY-MM-DD|RFC3339>    Fim da janela (intervalo máximo: 31 dias)\n      --scope <user|key>           Conta o uso da conta toda ou desta chave\n      --json                       Relatório legível por máquina\n  -h, --help                       Mostra esta ajuda\n\n`qg usage report` resume o uso de tokens e o custo reconstruído (estimado)\na partir de eventos de uso de sessões locais persistidas do QG, mais uma\nestimativa de eficiência de LOC líquido da worktree.\n\nOpções do relatório:\n      --json                 Imprime o relatório em JSON\n      --days <number>        Inclui só os N dias mais recentes\n      --since <YYYY-MM-DD>    Inclui só eventos nesta data ou depois\n      --session <id>         Limita o relatório a uma sessão\n  -h, --help                 Mostra esta ajuda\n\nO custo é reconstruído dos metadados de modelo da sessão e é uma estimativa;\no LOC líquido é um proxy de diff da worktree e vem marcado como estimativa.\n",
		CLIHelpVerify: `Uso:
  qg verify [flags]

Detecta e executa verificações locais da pasta de trabalho.

Opções:
  -C, --cwd <path>        Pasta de trabalho
      --only <ids>        Executa só verificações com ids correspondentes
      --timeout-ms <n>    Timeout por verificação em milissegundos
      --attempts <n>      Executa um loop limitado de autoverificação
      --json              Imprime a saída em JSON
  -h, --help              Mostra esta ajuda
`,
		CLIHelpVersion: `Uso: qg version

Mostra a versão da CLI do QG. Não aceita flags.`,
		CLIHelpWorktrees: `Uso:
  qg worktrees prepare [flags] [name]
  qg worktrees release [flags] <path>

Prepara uma worktree git isolada para uma tarefa do QG.

prepare trava a worktree que cria para a limpeza automática do QG nunca
removê-la durante o uso. release destrava uma worktree criada pelo prepare,
quando você termina, para a limpeza poder recuperá-la se ficar obsoleta.
Se a pasta da worktree foi apagada à mão, rode release com -C apontando
para o repositório de origem para limpar o lock órfão.

Opções do prepare:
      --name <name>       Nome da worktree (padrão: tarefa com timestamp)
      --dir <path>        Pasta base das worktrees do QG
  -C, --cwd <path>        Pasta do repositório de origem
      --json              Imprime a saída em JSON
  -h, --help              Mostra esta ajuda

Opções do release:
  -C, --cwd <path>        Pasta do repositório de origem; necessária quando a
                          pasta da worktree já foi apagada e você
                          não está dentro do repositório de origem
  -h, --help              Mostra esta ajuda
`,
	} {
		catalogs[PTBR][key] = text
	}
	for key, text := range map[Key]string{
		CLIHelpACP: `qg acp — serve the Agent Client Protocol (ACP) over stdio

Editors that speak ACP (Zed, JetBrains, Neovim, ...) launch this command and use
QG as the backend over JSON-RPC 2.0 on stdin/stdout. QG keeps your provider,
model, and API keys (BYOK); the editor only hosts the conversation wire.

Usage:
  qg acp

Not meant to run interactively — point your editor's ACP / external agent
setting at "qg acp".`,
		CLIHelpAgentEval: `Usage:
  qg eval --suite <path> [flags]
  qg eval run --suite <path> [flags]
  qg eval bench --suite <path> [flags] [--model <id>]
      [--agent-command <argv...>]

Validate offline eval suites, score an existing working folder, or
compare an agent command against reference working folders.

Options:
      --suite <path>          Eval suite JSON file
      --task <id>             Run one task (eval run or eval bench)
      --workspace <path>      Working folder for local scoring (eval run
                              only, required)
      --work-root <path>      Root for materialized benchmark folders
                              (eval bench only)
      --model <id>            Model for the eval bench matrix; repeatable
      --models <ids>          Comma-separated models (bench)
      --timeout <duration>    Timeout per task (e.g. 90s, 5m)
      --keep-workspaces       Keep benchmark folders (bench only)
      --report-dir <path>     Write agent-eval-report.json (eval run
                              or eval bench)
      --agent-command <argv>  Agent command for bench; accepts {prompt},
                              {workspace}, {task_id}, and {model}; last,
                              since it consumes the remaining arguments
      --json                  Print the output as JSON
  -h, --help                  Show this help
`,
		CLIHelpAuth: "Usage:\n  qg auth <command>\n\nCommands:\n  logout <provider>                               Delete a provider login\n  status [provider]                               Show login and expiry\n                                                  (never the token)\n  refresh <provider> [--watch]                    Force a token refresh\n                                                  (--watch keeps it fresh)\n  reset --confirm [--json]                        Clear all OAuth logins\n                                                  and shared MCP tokens\n                                                  (repairs corrupted stores)\n\nQuebra Galho login uses an API key: run `qg login` to save it —\nQG_API_KEY (or QUEBRAGALHO_API_KEY) from the environment also works; see\n`qg setup --help`. For your own endpoint,\n`qg login --oauth <profile> --base-url <url>` does an OAuth login. These\ncommands manage those logins and the tokens saved by older versions.\n\nNote: `qg auth status` covers only the OAuth token stores. It does not\ninclude the Quebra Galho provider API key (credential vault / QG_API_KEY); use\n`qg key` for that.\n\nStorage: tokens live in $XDG_CONFIG_HOME/qg (change with\nQG_OAUTH_TOKENS_PATH), encrypted at rest by default with AES-256-GCM\n(one secret per user next to the file). QG_OAUTH_STORAGE=file writes in\nplaintext (0600) and QG_OAUTH_STORAGE=keyring uses the OS keyring (macOS\nKeychain / Linux secret-tool). An old plaintext file keeps being\nread and is encrypted on the next write; older qg versions only read the\nencrypted file with QG_OAUTH_STORAGE=encrypted-file. MCP server tokens\nuse the same store.\n\nOptions:\n      --watch    Keep the token fresh in the foreground (refresh only)\n      --json     Print the result as JSON (status/logout/reset)\n  -h, --help     Show this help\n",
		CLIHelpBackends: `Usage:
  qg backends [flags]
  qg backends doctor [flags]

Inspect the MCP, hook, and plugin backend lifecycle without connecting to
external MCP servers.

Commands:
  doctor    Diagnose the MCP, hook, and plugin backend config

Options:
      --json    Print backend lifecycle data as JSON
  -h, --help    Show this help
`,
		CLIHelpBackendsDoctor: `Usage:
  qg backends doctor [flags]

Diagnose the MCP, hook, and plugin backend config without
connecting to external MCP servers or running hooks/plugins.

Options:
      --json    Print the backend diagnosis as JSON
  -h, --help    Show this help
`,
		CLIHelpBalance: `Usage: qg balance [--json]

Show the current Quebra Galho wallet balance (always queries the API).

Options:
      --json   Machine-readable output (text decimals, no rounding)
`,
		CLIHelpChanges: "Usage:\n  qg changes inspect [flags]\n  qg changes commit [flags]\n  qg changes push [flags]\n  qg changes pr [flags]\n\nInspect local git changes, commit and push, and create pull requests.\n\nOptions:\n  -C, --cwd <path>        Working folder\n      --base <ref>        Compare against <ref>...HEAD instead of the\n                          working tree\n      --diff-bytes <n>    Maximum diff bytes included\n  -m, --message <text>    Commit message for `qg changes commit`\n      --dry-run           Preview the commit/push without changing git\n      --remote <name>     Push remote (default: upstream or origin)\n      --force             Use force-with-lease on push\n      --title <text>      PR title\n      --body <text>       PR body\n      --fill              Fill the PR title and body from the commits\n      --draft             Create the PR as a draft\n      --yes               Confirm pushing to a default/protected branch\n  -a, --auto              Use the LLM: commit writes the message, push/pr name\n                          the auto-created branch (sends the diff to the\n                          provider)\n      --json              Print the output as JSON\n  -h, --help              Show this help\n",
		CLIHelpCompletions: `Generate shell completion scripts.

Usage:
  qg completions <shell>

Arguments:
  <shell>  Target shell: bash, zsh, fish, powershell, or elvish

Examples:
  source <(qg completions bash)
  source <(qg completions zsh)
  qg completions fish > ~/.config/fish/completions/qg.fish
  qg completions powershell >> $PROFILE
  eval (qg completions elvish | slurp)

Options:
  -h, --help  Show this help
`,
		CLIHelpConfig: `Usage:
  qg config [flags]

Inspect the resolved Go config without printing secrets.

Options:
      --json      Print the summary as JSON
  -h, --help      Show this help
`,
		CLIHelpContext: `Usage:
  qg context [flags]

Report the current working folder's context budget.

Options:
      --json      Print the report as JSON
  -h, --help      Show this help
`,
		CLIHelpCron: `qg cron — schedule agent tasks (foreground, file-based)

Usage:
  qg cron add <cron-expr> [--prompt P|--recipe R] [--cwd D]
      [--model M] [--run-now]
  qg cron list [--json]
  qg cron pause <id> | resume <id> | rm <id>
  qg cron run [--once] [--catch-up] [id...]

Cron expression: 5 standard fields "minute hour day-of-month month day-of-week".
`,
		CLIHelpDaemon: `Usage: qg daemon <command>

Commands:
  start [--foreground]      Start the daemon (in the background by default).
  stop                      Stop the running daemon carefully.
  status                    Show daemon / pool / session state.
  run --session <id> [--cwd <dir>] [--prompt <text>] [exec flags...]
                            Create/forward a session and stream its output.
  attach <session>          Attach to a running session's stream.
  serve-remote --addr <host:port> --tls-cert <f> --tls-key <f>
      [--bundle-dir <d>]
                            Serve an opt-in network bridge, TLS only, for
                            this daemon. Requires a bearer token in
                            $QG_DAEMON_REMOTE_TOKEN (or
                            $QG_DAEMON_REMOTE_TOKEN_FILE). --bundle-dir
                            enables git-bundle uploads, extracted
                            into worktrees by link.
  link --remote <host:port> --repo <dir> --id <name> [--out <file>]
                            Send the repo's git history to the remote
                            as a bundle and print the extracted remote
                            path. --out saves a session link
                            file (0600). Accepts
                            --token/--ca-cert/--server-name.
  link --show <file>        Print a saved session link.

run and attach accept --remote <host:port> [--token <t>] [--ca-cert <f>]
[--server-name <name>] to use a remote daemon over the bridge instead of the
local socket. Use the link's remote path as --cwd to run
against a linked repo.
`,
		CLIHelpDoctor: `Usage:
  qg doctor [flags]

Run health checks on the Go config backend and provider.

Options:
      --json            Print the report as JSON
      --connectivity    Probe the provider endpoint's connectivity,
                        if available
  -h, --help            Show this help
`,
		CLIHelpExec: `Usage:
  qg exec [flags] [prompt]

Run a single message in the Go agent runtime.

Options:
  -f, --file <path>                  Read the message text from a file
      --image <path>                 Attach a local image (repeatable; vision
                                     models only)
      --add-dir <path>               Allow writes to an extra folder (repeatable)
      --mode <name>                  Apply a preset (smart or experimental
                                     mega-brain). Explicit flags win
  -m, --model <model>                Pick the provider model
      --api-key-stdin                Read this run's key from the first line
                                     of standard input, no echo (beats
                                     QG_API_KEY,
                                     QUEBRAGALHO_API_KEY, and the saved
                                     credential)
      --api-key <key>                Deprecated: exposes the key in shell
                                     history and the process list; prefer
                                     QG_API_KEY or --api-key-stdin
      --use-spec                     Draft a spec and pause for review
      --spec-model <model>           Draft model with --use-spec
      --spec-reasoning-effort <effort>
                                     Reasoning level for the draft
                                     with --use-spec
      --plan                         Read-only mode: writes and shell hidden
      --permission-mode <mode>       Direct permission (plan, spec-draft, auto,
                                     member, ask, unsafe). Beats --auto;
                                     prefer --plan / --auto interactively.
                                     For specialist/swarm children.
      --max-turns <number>           Change the agent loop turn cap
      --timeout <duration>           Stop after a time limit (e.g. 30s, 5m, 1d)
      --max-budget-usd <amount>      Stop when estimated cost reaches USD limit
      --max-budget-brl <amount>      Stop when estimated cost reaches BRL limit
      --auto <low|medium|high>       Autonomy (high runs unsandboxed, without
                                     confirming, with full computer access)
      --enabled-tools <tools>        Expose only these tools, comma- or
                                     space-separated
      --disabled-tools <tools>       Hide these tools, comma- or
                                     space-separated
      --list-tools                   List tools visible to the model and exit
      --mcp-config <json|file>       Add MCP servers for this run only
                                     ({"mcpServers": {...}}; repeatable).
                                     Nothing is written. Headers accept
                                     ${VAR}; no auth/oauth. Does not connect
                                     in auto and member. Also reads
                                     QG_MCP_SERVERS
      --profile <profile>            Accept a legacy model profile selection
  -r, --reasoning-effort <effort>    Reasoning level (auto omits the field)
  -C, --cwd <path>                   Set the working folder
  -w, --worktree [name]              Run in an isolated git worktree
      --worktree-dir <path>          Base folder for created worktrees
  -i, --input-format text|stream-json
                                     Pick the message input format
  -o, --output-format text|json|stream-json
                                     Text, JSON, or versioned JSONL output;
                                     "debug" is an alias for stream-json
      --json-schema <json>           Validate the final reply against an
                                     inline JSON Schema
      --json-schema-file <path>      Validate the final reply against a JSON
                                     Schema loaded from a file
      --prompt <prompt>              Pass the message text as a flag
      --system-prompt <text>         Replace the core system prompt
      --system-prompt-file <path>    Replace the core system prompt from a file
      --append-system-prompt <text>  Append instructions to the system prompt
                                     (repeatable)
      --append-system-prompt-file <path>
                                     Append instructions from a file to the
                                     system prompt (repeatable)
      --resume [id]                  Resume a session; no id uses the most
                                     recent one
      --fork <id>                    Fork a session into a new session
      --calling-session-id <id>      Parent specialist session id
      --calling-tool-use-id <id>     Parent tool call id
      --tag <tag>                    Attach the runtime tag to the run
      --depth <number>               Specialist nesting depth
      --session-title <text>         Set the created session's title
      --init-session-id <id>         Create the run session with this id
      --dangerously-skip-permissions
                                     Run tools unconfirmed; commands run
                                     unsandboxed with full computer access
      --skip-permissions-unsafe      Alias for --dangerously-skip-permissions
      --yolo                         Alias for --dangerously-skip-permissions
      --allow-escalation             Allow escalation to a stronger model
                                     (escalate_model)
      --self-correct                 Run the verify-and-fix loop after
                                     editing (self-correction requires
                                     --auto medium or high)
      --notify <off|bell|notify|both>
                                     Set this run's notification mode
      --no-notify                    Turn off notifications for this run
      --no-completion-gate           Accept a tool-free reply as final with
                                     no INCOMPLETE downgrade (conversational
                                     callers with an operator present)
      --permission-judge             Turn on the permission judge for this
                                     headless run (requires
                                     sandbox.decisionModel in the config;
                                     without the flag the judge does not run
                                     in exec)
`,
		CLIHelpFFmpeg: `Usage:
  qg ffmpeg [status|download] [--root DIR] [--base-url URL]

Commands:
  status   Show the ffmpeg used to extract video frames
           (system or managed build) and its version
  download Download the pinned static build (~115–170 MB, once),
           with SHA-256 checked: %s from BtbN (LGPL variant)

Options:
      --root DIR     Managed install folder (default: <qg config>/tools/ffmpeg)
      --base-url URL Alternate upstream release mirror (default: github.com/BtbN)
`,
		CLIHelpHooks: `Usage:
  qg hooks <command>

Commands:
  list      List configured QG hooks
  add       Add or update a hook
  remove    Remove a hook by id
  enable    Enable a hook by id
  disable   Disable a hook by id
`,
		CLIHelpHooksAdd: "Usage:\n  qg hooks add <id> --event <event> --command <cmd> [flags]\n\nEvents:\n  beforeTool, afterTool, sessionStart, sessionEnd,\n  specialistStart, specialistStop, permissionRequest, askUser\n\nOptions:\n      --event <event>        Hook event (required)\n      --command <cmd>        Command to run (required)\n      --name <name>          Human-readable hook name\n      --description <text>   Hook description\n      --matcher <pattern>    Tool matcher (beforeTool/afterTool only)\n      --arg <value>          Command argument (repeatable)\n      --user                 Write to the user config instead of the project's\n      --json                 Print the command result as JSON\n  -h, --help                 Show this help\n\nNew hooks start out enabled; use `qg hooks disable <id>` to disable one.\n",
		CLIHelpHooksList: `Usage:
  qg hooks list [flags]

Options:
      --json    Print the hooks config as JSON
  -h, --help    Show this help
`,
		CLIHelpHooksTarget: `Usage:
  qg hooks %s <id> [flags]

Options:
      --user    Use the user config instead of the project's
      --json    Print the command result as JSON
  -h, --help    Show this help
`,
		CLIHelpInit: `qg init — investigate the repo and generate an AGENTS.md.

Runs one agent turn with a local repo scan (languages, build/test tools,
CI, working folder layout), investigates the gaps, and writes
a concise AGENTS.md at the repo root so later runs start
with context.

Usage:
  qg init [exec flags]

Accepts the same flags as 'qg exec' (e.g. --model, -w/--worktree, --add-dir).
`,
		CLIHelpKey:   "Usage: qg key [--json]\n\nShow the active Quebra Galho API key profile (alias: qg whoami).\nThe key itself is never printed.\n\nThe profile reflects the key this run resolves, in this order: a direct\nkey in the profile, then QG_API_KEY (or QUEBRAGALHO_API_KEY) from the\nenvironment, then the saved key. A key passed only to `qg exec`, for\nexample with `qg exec --api-key-stdin`, applies to that run above all.\n\nOptions:\n      --json   Machine-readable output\n",
		CLIHelpLogin: "Usage:\n  qg login [--api-key-stdin]\n  qg login --device [--no-browser]\n  qg login --base-url <url> --name <profile> [--model <model>] [--api-key-stdin]\n  qg login --oauth <profile> --base-url <url> [--model <model>] [--no-browser]\n\nValidate a Quebra Galho API key at GET /v1/models and save it in the\ncredential vault (qg provider, activated). When no key is passed,\nit is asked for in the terminal, hidden on a TTY. --api-key-stdin reads the\nfirst line of standard input without echo, handy when it comes from a vault\nor password manager.\nIf the credential vault is unavailable, the key is written to\nconfig.json in plaintext and a warning is shown.\n\nNever pass the key value in --api-key: the flag stays accepted for\ncompatibility, but it leaves the key in shell history and the process\nlist. For one-off runs, prefer QG_API_KEY (or\nQUEBRAGALHO_API_KEY) in the environment; for login and setup, prefer\nstandard input with --api-key-stdin.\n\n--device starts the browser device flow: approve the code shown at the\nprinted link and the account API key is fetched and saved automatically.\nThe link opens in your browser; --no-browser only prints it (SSH, headless).\n\n--base-url uses another OpenAI-compatible endpoint (gateway, proxy,\nOpenRouter, LiteLLM, Ollama…): the key is validated at GET <url>/models and\nsaved in the vault as the --name profile, which becomes active; the qg\nprofile is not changed. The URL must be https (http only for localhost and\nprivate networks) and cannot contain user:password. --model sets the\nprofile's default model, since the qg catalog default does not exist on another\nendpoint. Local endpoints without auth accept any key.\n\n--oauth does an OAuth login (PKCE, callback at 127.0.0.1) instead of pasting\na key: the OAuth provider <profile> comes from the QG_OAUTH_<PROFILE>_CLIENT_ID,\n_AUTHORIZE_URL, and _TOKEN_URL variables (or _ISSUER_URL), and optionally\n_CLIENT_SECRET and _SCOPES; \"-\" and \".\" in the name become \"_\". The token is\nvalidated at GET <url>/models, stored encrypted alongside the client_id and\ntoken URL, and renewed when it expires, on every request, with no need for the\nQG_OAUTH_* variables. The token is only used at the --base-url URL (change the\nURL and log in again); `qg auth logout <profile>` removes the login. Only the\nloopback flow is supported; --no-browser only prints the authorization link.\nTo connect other providers with an API key, use `qg providers connect`\n(see `qg providers --help`).\n\nRuntime key precedence: a key inline in the profile (or a key passed only\nto qg exec with --api-key-stdin) beats QG_API_KEY (or\nQUEBRAGALHO_API_KEY) from the environment. The saved key comes last.\n",
		CLIHelpLogout: `Usage: qg logout [--json]

Remove the saved Quebra Galho API key from the credential vault, the
apiKeyStored marker, any inline apiKey in config.json, and legacy
OAuth tokens.
The profile stays in config.json; the next interactive open shows the login.

QG_API_KEY / QUEBRAGALHO_API_KEY in your environment are not touched:
remove them yourself to sign out completely.

Options:
      --json   Print the result as JSON
  -h, --help   Show this help
`,
		CLIHelpMCP: `Usage:
  qg mcp <command>

Commands:
  add <server>      Add or update an MCP server in the user config
  remove <server>   Remove an MCP server from the user config
  enable <server>   Enable an MCP server in the user config
  disable <server>  Disable an MCP server in the user config
  check <server>    Connect to an MCP server and list its tools
  approve <server>  Approve a project MCP server for this project
  list              List configured MCP servers or tools (--tools)
  oauth             Manage OAuth credentials for remote MCP servers
  permissions       Manage persistent MCP tool permissions
  tools             Inspect configured MCP tools
`,
		CLIHelpMCPAdd: `Usage:
  qg mcp add <server> [flags] -- <command> [args...]
  qg mcp add <server> --url <url> [flags]

Options:
      --auth <auth>        Remote server auth mode (e.g. oauth)
      --disabled           Save the server as disabled
      --env KEY=VALUE      Add a stdio environment variable (repeatable)
      --header KEY=VALUE   Add an HTTP/SSE header (repeatable)
      --json               Print the command result as JSON
      --type <type>        MCP transport: stdio, http, or sse
      --url <url>          Remote MCP endpoint URL
  -h, --help               Show this help
`,
		CLIHelpMCPApprove: `Usage:
  qg mcp approve [--yes] <server>

Approve a project-layer MCP server for the current project. Approval
is remembered per project and applies to the exact approved target:
changing command, args, url, or credential requires approving again.
Without --yes, it asks for confirmation in the terminal.
`,
		CLIHelpMCPCheck: `Usage:
  qg mcp check <server> [flags]

Options:
      --json    Print the command result as JSON
  -h, --help    Show this help
`,
		CLIHelpMCPList: `Usage:
  qg mcp list [flags]

Options:
      --json     Print MCP servers or tools as JSON
      --tools    Connect to the active servers and list MCP tools
  -h, --help     Show this help
`,
		CLIHelpMCPOAuth: `Usage:
  qg mcp oauth <command>

Commands:
  login <server>     Run the OAuth flow and save the server credentials
  logout <server>    Delete the server's saved OAuth credentials
  status [server]    Show credential presence and expiry (never the token)

Options:
      --json    Print the command result as JSON
  -h, --help    Show this help
`,
		CLIHelpMCPPermissions: `Usage:
  qg mcp permissions <command>

Commands:
  list                  List all persistent MCP permissions
  revoke <server> [<tool>] Revoke an MCP server or tool permission
  clear --confirm       Clear all persistent MCP permissions

Options:
      --json       Print the command result as JSON
      --confirm    Confirm the destructive clear
  -h, --help       Show this help
`,
		CLIHelpMCPRemove: `Usage:
  qg mcp remove <server> [flags]

Options:
      --json    Print the command result as JSON
  -h, --help    Show this help
`,
		CLIHelpMCPToggle: `Usage:
  qg mcp %s <server> [flags]

Options:
      --json    Print the command result as JSON
  -h, --help    Show this help
`,
		CLIHelpMCPTools: `Usage:
  qg mcp tools <command>

Commands:
  list    List configured MCP tools

Options:
      --json    Print MCP tools as JSON
  -h, --help    Show this help
`,
		CLIHelpMemory: `Usage:
  qg memory [list|add|rm|clear|path] [flags]

Commands:
  list    List user and project memory entries (default)
  add     Save a new note to project memory (or --user)
  rm      Remove an entry by 1-based index
  clear   Clear project memory (or --user)
  path    Show memory file paths

Options:
  --user      Target global user memory
  --project   Target current project memory (default)
  --json      Print output as JSON
  -h, --help  Show this help`,
		CLIHelpModels: `Usage:
  qg models list [flags]

List entries in the QG model registry.

Options:
      --json                  Print the model list as JSON
      --provider <provider>   Filter by openai, anthropic, google, or
                              openai-compatible
      --include-deprecated    Include deprecated models
  -h, --help                  Show this help
`,
		CLIHelpPluginAdd: `Usage:
  qg plugin add <git-url|path> [flags]

Install a plugin from a git URL or local path. The manifest is validated and a
content hash is recorded in plugins.lock. No install script is
run; the plugin still activates through the normal
permission flow.

Options:
  -f, --force    Overwrite a plugin installed from another origin
      --json     Print the install result as JSON
  -h, --help     Show this help
`,
		CLIHelpPluginInfo: `Usage:
  qg plugins info <id> [flags]

Options:
      --user    User plugins only (ignores ./.qg/plugins)
      --json    Print the plugin data as JSON
  -h, --help    Show this help
`,
		CLIHelpPluginRemove: `Usage:
  qg plugin remove <id>

Remove an installed plugin's folder and its plugins.lock entry.
`,
		CLIHelpPlugins: `Usage:
  qg plugins <command>

Commands:
  list                 List local QG plugins
  info <id>            Show plugin details and lockfile metadata
  add <git-url|path>   Install a plugin (manifest validated, pinned
                       in plugins.lock)
  remove <id>          Remove an installed plugin and its lockfile entry
`,
		CLIHelpPluginsList: `Usage:
  qg plugins list [flags]

Options:
      --json    Print local plugin data as JSON
  -h, --help    Show this help
`,
		CLIHelpProviders: `Usage:
  qg providers current [flags]
  qg providers list [flags]
  qg providers catalog [flags]
  qg providers connect <catalog-id> [flags]
  qg providers disconnect <name> [--json]
  qg providers add <catalog-id> [flags]
  qg providers check [name] [flags]
  qg providers use <name> [flags]
  qg providers remove <name> [flags]
  qg providers rename <old> <new> [flags]
  qg providers setup <catalog-id> [flags]
  qg providers detect [flags]
  qg providers models [name] [flags]
  qg providers accounts list [<catalog-id>] [--json]
  qg providers accounts add <catalog-id> <name> [--no-login]
  qg providers accounts login <catalog-id> <account>
  qg providers accounts use <catalog-id> <account|sistema>
  qg providers accounts rename <catalog-id> <account> <new-name>
  qg providers accounts remove <catalog-id> <account> [--yes]

Inspect provider profiles and catalog descriptors without printing
secrets. List shows, for each profile, the login (account or API key) and the
state (connected, expired, disconnected, or binding error).

Connect connects a catalog provider by API key and makes it active;
several providers stay connected at once and you switch models
with /model. The key is validated at the provider, never shown on screen, and
only stored in the credential vault: if the vault is unavailable, nothing is
saved. Providers with their own URL also require --base-url.
To sign in with an account (subscription), qg uses the official client you
installed, without impersonating it: claude-agent, codex-agent, grok-agent,
antigravity-agent, and devin-agent
run the client in ACP mode, which handles the login and the calls itself.
qg does not store any credential from that login; it only checks that the
client is installed and signed in. The client runs its own tools in the
project folder, outside qg's sandbox. What it asks to approve follows your
permission mode: in ask mode, the request is shown to you; in plan mode, it
is refused; in unsafe mode, it is accepted without asking. qg also offers it
the subagent tool.
Disconnect deletes the profile's saved login and key; the profile stays
saved and can be connected again. On an official client it removes the profile
and does not touch the client's login.

Detect probes running local runtimes (Ollama, LM Studio) and shows
adoption commands plus the next steps per provider.
Models probes the provider's model listing endpoint (e.g.
/v1/models, OpenAI-compatible) and lists the served models —
including custom OpenAI/Anthropic-compatible endpoints —
so a custom provider needs no per-model config.

Options:
      --json                    Print the summary as JSON
      --connectivity            Probe the provider endpoint in providers check
      --transport <transport>   Filter catalog descriptors by transport

Connect options:
      --api-key-stdin           Read the API key from standard input
      --base-url <url>          Endpoint URL (custom provider)
      --name <name>             Profile name (default: the catalog id)
      --model <model>           Profile default model
      --auth-method <id>        Official client login method, when it
                                offers more than one

Add options:
      --name <name>             Name of the saved provider profile
      --model <model>           Change the catalog default model
      --base-url <url>          Change the catalog default base URL
      --api-key-env <name>      Environment variable holding the API key
      --auth-header <header>    Custom API key header name
      --auth-scheme <scheme>    Auth prefix (e.g. Bearer or Token)
      --auth-header-value <v>   Exact auth header; saved in the config
      --header <key=value>      Custom provider header; repeatable
      --set-active              Activate the added provider

Setup options:
      --name <name>             Planned provider profile name
      --model <model>           Planned model (overrides the default)
      --base-url <url>          Planned base URL (overrides the default)
      --api-key-env <name>      Planned API key environment variable
      --set-active              Include --set-active in the add command
  -h, --help                    Show this help
`,
		CLIHelpProvidersAccounts: `Usage:
  qg providers accounts list [<catalog-id>] [--json]
  qg providers accounts add <catalog-id> <name> [--no-login]
  qg providers accounts login <catalog-id> <account>
  qg providers accounts use <catalog-id> <account|sistema>
  qg providers accounts rename <catalog-id> <account> <new-name>
  qg providers accounts remove <catalog-id> <account> [--yes]

Named accounts per official client (claude-agent, codex-agent, and
antigravity-agent): each account is a folder holding that client's login, and
the connected profile starts using that account. The system account is the
default login, with no qg-owned folder. Multiple accounts are not yet
supported for Devin.

List shows each client's system account and saved accounts, with the state
(connected or disconnected), the email when known, and the account in use.
Add creates the account folder and signs in with the official client pointed
at it; --no-login only creates the folder. Login signs in again on an
existing account. Use picks which account the client profile uses (sistema
returns to the default). Rename only changes the account's display name, not
its folder. Remove deletes the account folder (requires --yes) and returns the
profiles that used it to the system account.

Options:
      --json                    Print the list as JSON (list)
      --no-login                Only create the account folder (add)
      --yes                     Confirm deleting the account folder (remove)
  -h, --help                    Show this help
`,
		CLIHelpRepoInfo: `qg repo-info — characterize the current repo (local git only)

Usage:
  qg repo-info [--json] [--cwd <dir>]

Options:
  --json        Emit the full characterization as JSON.
  -C, --cwd     Run in a different folder.
`,
		CLIHelpRepoMap: `Usage:
  qg repo-map [flags]

Build a deterministic map of the repo for the agent's context and
local inspection.

Options:
      --json                Print the report as JSON
      --query <text>        Show ranked matching files
                            for the query
      --max-files <number>  Limit files or matches shown
      --scan-max-files <n>  Limit files scanned before truncating
      --max-depth <number>  Limit scan depth
  -h, --help                Show this help
`,
		CLIHelpRoles: `Usage:
  qg roles [list] [--json]
  qg roles set <role> <model|provider/model> [--json]
  qg roles unset <role> [--json]

Available roles:
  task       Dedicated model for task and subagent delegation (Task and swarm).
  plan       Dedicated model for planning (qg exec --plan / /plan).
  compaction Dedicated model for context compaction summaries.
  spec       Dedicated model for spec drafting (qg exec --use-spec / /spec).
  btw        Dedicated model for /btw side conversations.
  fast       Lightweight model for auxiliary tasks (e.g. automatic session titles).

Examples:
  qg roles
  qg roles set task gpt-4o-mini
  qg roles set task openrouter/openai/gpt-5.6-sol
  qg roles unset task`,
		CLIHelpRoot: `QG coding agent in the terminal

Usage:
  qg [command]

Commands:
  exec        Run a single message in the Go agent runtime
  completions Generate shell completion scripts
  daemon      Manage the background worker (start/stop/status/run/attach)
  setup       Guide the initial provider setup
  login       Save and validate your Quebra Galho API key
  logout      Remove your saved Quebra Galho credentials
  config      Inspect the resolved Go config without exposing secrets
  models      List entries in the QG model registry
  balance     Show your current Quebra Galho wallet balance
  key         Show the active API key profile (alias: whoami)
  whoami      Alias for key
  providers   Connect providers (account or API key) and inspect profiles
  doctor      Check the health of the config backend and provider
  context     Report context budget usage for the working folder
  repo-map    Build a deterministic map of the repo for the agent
  search      Search local QG session events
  find        Alias for search
  sessions    Inspect local QG session lineage
  spec        Review and approve saved spec-mode drafts
  init        Investigate the repo and generate an AGENTS.md
  specialist  Manage local QG specialist profiles
  plugins     Inspect, install, and remove local QG plugins
  backends    Inspect the MCP, hook, and plugin backend lifecycle
  skills      Inspect, install, and remove local QG skills
  tools       Scaffold and list local QG plugin-tools
  hooks       Inspect the QG hooks configuration
  mcp         Manage MCP backend settings
  memory      Manage persistent user and project memory
  auth        Manage legacy OAuth logins (status, logout, refresh, reset)
  sandbox     Inspect the sandbox policy and saved permissions
  update      Check or apply QG updates (requires --check or --apply)
  upgrade     Download, verify, and install available QG CLI updates
  worktrees   Prepare isolated git worktrees
  verify      Detect and run local checks
  trust       Trust the working folder for project hooks and MCP
  eval        Validate offline agent eval suites
  changes     Inspect local git changes and commit
  usage       Query gateway tokens (usage report = local summary)
  cron        Schedule agent tasks (foreground, file-based)
  repo-info   Characterize the current repo (local git only)
  serve       Run QG protocol servers
  acp         Serve the Agent Client Protocol over stdio (editor backend)
  help        Show this help
  version     Show the version

Options:
  -h, --help                     Show this help
  -v, --version                  Show the version
  -p, --prompt                   Run a single message
  -c, --continue [id]            Open qg on the conversation (no id: most
                                 recent in this folder; with id: that session)
      --resume [id]              Resume a session (no id: pick from a list;
                                 with id: that session)
  -m, --model <model>            Open the TUI on this model, this session only
                                 (does not change the config default)
      --reasoning-effort <level> Open the TUI at this reasoning level
                                 (auto omits reasoning_effort)
      --add-dir <path>           Allow writes to an extra folder (repeatable)
  -w, --worktree [name]          Open the TUI in an isolated git worktree
      --worktree-dir <path>      Base folder for created worktrees
      --allow-escalation         Allow escalation to a stronger model
                                 (escalate_model)
      --no-browser               Show the initial login link without opening
                                 the browser (or set QG_NO_BROWSER=1)
      --dangerously-skip-permissions
                                 Open the interactive shell unconfirmed;
                                 commands run unsandboxed with full access
                                 to the computer (enables !)
      --skip-permissions-unsafe  Alias for --dangerously-skip-permissions
      --yolo                     Alias for --dangerously-skip-permissions
`,
		CLIHelpSandbox: `Usage:
  qg sandbox <command>

Commands:
  policy      Show the active policy and the platform backend
  setup       Run the platform sandbox's native setup
  check       Evaluate the sandbox for a hypothetical tool action
  grants      Manage persistent sandbox permissions

`,
		CLIHelpSandboxCheck: `Usage:
  qg sandbox check <tool> [flags]

Evaluate the sandbox decision for a hypothetical tool action
against the resolved policy, and show the plan, the decision
(allow/prompt/deny with risk and blocking, if any), and any persistent
tool permission. Secrets in reasons are redacted.

Options:
      --side-effect <kind>   read | write | shell | network | none (default read)
      --path <path>          Target path of the action (read/write checks)
      --reason <text>        Reason recorded with the request
      --json                 Print the machine-readable snapshot
  -h, --help                 Show this help
`,
		CLIHelpSandboxGrantClear: `Usage:
  qg sandbox grants clear --confirm [flags]

Options:
      --confirm           Confirm removing all sandbox
                          permissions
      --json              Print the output as JSON
  -h, --help              Show this help
`,
		CLIHelpSandboxGrantRevoke: `Usage:
  qg sandbox grants revoke <tool> [flags]

Options:
      --path <path>       Revoke only this exact file/folder permission
                          (default: revoke all of the tool's permissions)
      --json              Print the output as JSON
  -h, --help              Show this help
`,
		CLIHelpSandboxGrantSet: `Usage:
  qg sandbox grants allow <tool> [flags]
  qg sandbox grants deny <tool> [flags]

Options:
      --reason <text>     Human-readable permission reason
      --path <path>       Limit the permission to one exact file
                          (default: the whole tool)
      --json              Print the output as JSON
  -h, --help              Show this help
`,
		CLIHelpSandboxGrants: `Usage:
  qg sandbox grants <command>

Commands:
  list        List persistent sandbox permissions
  allow       Allow a tool persistently
  deny        Deny a tool persistently
  revoke      Revoke a tool's permission
  clear       Clear all sandbox permissions
`,
		CLIHelpSandboxPolicy: `Usage:
  qg sandbox policy [flags]

Options:
      --effective         Show the effective policy (config + guards)
      --json              Print the output as JSON
  -h, --help              Show this help
`,
		CLIHelpSandboxSetup: `Usage:
  qg sandbox setup [flags]

Run the native sandbox setup when the selected backend
requires it.

Options:
      --json              Print the output as JSON
  -h, --help              Show this help
`,
		CLIHelpSearch: `Usage:
  qg search [flags] <query>

Search persisted local QG session events.

Options:
      --json                 Print the results as JSON
      --limit <number>       Maximum results to return
      --context-chars <n>    Context characters around each match
      --session-id <id>      Search one session
      --type <event-type>    Filter by session event type
      --reindex              Rebuild the cached search indexes
  -h, --help                 Show this help
`,
		CLIHelpServe: `Usage:
  qg serve --mcp [flags]

Run QG as a stdio MCP server.

Options:
      --mcp                   Run the MCP stdio server
  -C, --cwd <path>            Set the working folder
                               (resources + tools)
      --add-dir <path>        Extra resources/tools root (repeatable)
      --allow-unsafe-tools    Expose write and shell tools to the MCP host
      --subagents             Expose only the subagent and
                               subagent_wait tools (subagent on
                               another configured provider/model)
      --permission-mode <m>   Subagent permission mode (with --subagents):
                               plan/spec-draft/auto/member-auto/ask/unsafe
      --depth <n>             Current depth (with --subagents)
      --calling-session-id <id>
                              qg session that called (with --subagents)
  -h, --help                  Show this help
`,
		CLIHelpSessions: `Usage:
  qg sessions <command> [flags]

Commands:
  list                  List local QG sessions
  children <id>         List a parent session's direct child sessions
  lineage <id>          Show the lineage path from the root to the session
  tree <id>             Show the child session tree
  rewind-plan <id>      Preview kept and dropped events
                        (rewind to an earlier point)
  rewind <id>           Restore working-folder files
                        and truncate the log at the restore point
  compact-plan <id>     Preview compacted and preserved events
  rm <id>...            Delete one or more sessions by id
  prune                 Remove old or excess sessions

Options:
      --json            Print the output as JSON
      --kind <kind>     Filter list/prune by fork, child, side,
                        spec-draft, spec-impl
      --sequence <n>    Target sequence (rewind-plan, rewind)
      --event <id>      Target event by id (rewind-plan, rewind)
      --exclude-target  Drop the target event (rewind-plan, rewind)
      --preserve-last <n> Keep recent events in compact-plan
      --max-prompt-chars <n> Character limit for the compact-plan
                             summary message
      --older-than <d>  Remove sessions older than the duration
                        (e.g. 7d, 2w, 24h) — prune only
      --keep <n>        Keep the n newest sessions — prune only
      --dry-run         Show what prune would remove, without deleting
  -h, --help            Show this help
`,
		CLIHelpSetup: `Usage:
  qg setup <provider> [flags]

Set <provider> as the active provider. The interactive setup UI
was removed, so the provider is required.

Examples:
  qg setup qg
  qg setup qg --api-key-env QG_API_KEY
  qg setup qg --api-key-stdin
  qg setup qg --model muse-ember-1.1

Options:
      --name <name>             Provider profile name
      --model <model>           Change the default model
      --base-url <url>          Change the provider's base URL
      --api-key-stdin           Read the first line of standard input, with
                                no echo, and save the key in the credential
                                vault
      --api-key-env <name>      Save the API key environment variable name;
                                for the qg provider prefer
                                QG_API_KEY or QUEBRAGALHO_API_KEY
      --api-key <key>           Deprecated: still saves the key, but it ends
                                up in shell history and the process list;
                                prefer --api-key-stdin or an
                                environment variable
      --verify                  Probe the provider after saving and report
                                a fixable error on failure
      --json                    Setup result as JSON
  -h, --help                    Show this help
`,
		CLIHelpSkillAdd: `Usage:
  qg skill add <git-url|path> [flags]

Install a skill from a git URL or local path into the skills folder and
record a content hash in skills.lock. Downloaded content is never
executed.

Options:
  -f, --force    Overwrite a skill installed from another origin
      --json     Print the install result as JSON
  -h, --help     Show this help
`,
		CLIHelpSkillInfo: `Usage:
  qg skill info <name> [--json]

Show the skill's frontmatter plus its recorded origin and pinned hash.
`,
		CLIHelpSkillRemove: `Usage:
  qg skill remove <name>

Remove an installed skill's folder and its skills.lock entry.
`,
		CLIHelpSkills: `Usage:
  qg skills <command>

Commands:
  list                 List found skills (QG folder + ~/.agents/skills)
  add <git-url|path>   Install a skill in the QG folder (pinned
                       by checksum in skills.lock)
  info <name>          Show a skill's frontmatter, origin, and pinned hash
  remove <name>        Remove a skill and its QG lockfile entry

list and info also search ~/.agents/skills when it exists (read-only).
add and remove always use the QG-specific skills folder.
`,
		CLIHelpSkillsList: `Usage:
  qg skills list [flags]

Options:
      --json    Print found skills as JSON
  -h, --help    Show this help
`,
		CLIHelpSpec: `Usage:
  qg spec show <spec-id|draft-session-id> [--json]
  qg spec approve <spec-id|draft-session-id> [--comment <text>] [--json]
  qg spec reject <spec-id|draft-session-id> [--reason <text>] [--json]

Commands:
  show      Show the saved spec draft
  approve   Approve the draft and create the implementation session
  reject    Mark a draft as rejected

Options:
      --json            Print the output as JSON
      --comment <text>  Approval note for the implementation message
      --reason <text>   Rejection reason
  -h, --help            Show this help
`,
		CLIHelpSpecialist: `Usage:
  qg specialist [command] [flags]

Commands:
  list       List built-in, user, and project specialists
  show NAME  Show a specialist profile
  create NAME
             Create a user specialist profile
  delete NAME
             Delete a user specialist profile
  edit NAME  Open a user specialist profile in $VISUAL or $EDITOR
  path       Show the specialist folders
  help       Show this help

Options:
  --json                      Print the output as JSON
  --user                      Use the user specialists folder (default)
  --project                   Use the project's .qg/specialists folder
  --description <text>        Description on create
  --prompt <text>             System message on create
  --tools <list>              Tools on create (ids/categories)
  --extends <name>            Base specialist on create
  --model <model>             Model on create
  --reasoning-effort <value>  Reasoning level on create
  --force                     Replace the existing specialist on create
`,
		CLIHelpTools: `Usage:
  qg tools <command>

Commands:
  make <name>    Scaffold an initial plugin-tool in the toolbox folder
  list           List plugin-tools in the toolbox folder
`,
		CLIHelpToolsList: `Usage:
  qg tools list [flags]

Options:
      --json    Print plugin-tools as JSON
  -h, --help    Show this help
`,
		CLIHelpToolsMake: `Usage:
  qg tools make <name> [flags]

Scaffold an initial plugin-tool (manifest and entry stub) in the
toolbox folder. Once the plugin is activated, the tool becomes loadable.

Options:
      --runtime <shell|node|python>   Stub language (default: shell)
      --description <text>            Tool description
      --json                          Print the creation result as JSON
  -h, --help                          Show this help
`,
		CLIHelpTrust: `Usage:
  qg trust                Trust the current working folder
  qg trust list [--json]  List trusted folder roots
  qg trust remove [--json] [path]
                          Distrust the current folder, or a given path

Trusting lets QG run the folder's project hooks, plugins, and MCP servers
(./.qg/hooks.json, ./.qg/plugins/, project MCP config) and start
language servers for it (they run outside the sandbox and can
run project code while indexing). Trust is exact per folder.
`,
		CLIHelpUpdate: `Usage:
  qg update --check [flags]
  qg update --apply [flags]
  qg upgrade [flags]

Options:
      --check                 Check the latest GitHub release
                              without installing
      --apply                 Download, verify, and install the latest release
      --json                  Print the update result as JSON
      --repo <owner/repo>     Repo to use with no endpoint given
                              (--check and --apply; ignored as an install
                              source by npm-managed apply)
      --endpoint <url|repo>   Releases API URL or owner/repo slug
                              to use (--check and --apply; ignored as an
                              install source by npm-managed apply)
      --timeout <duration>    Release check timeout (default 5s)
      --target <platform>     Release target to check with --check
                              (e.g. windows-x64); invalid with --apply
  -h, --help                  Show this help
`,
		CLIHelpUsage: "Usage:\n  qg usage [--from <when> --to <when> --scope user|key] [--json]\n  qg usage report [flags]\n\nPlain `qg usage` queries the gateway (GET /v1/usage) for the last 24 hours.\ninput_tokens already includes cache tokens; total = input + output.\n\nRemote options:\n      --from <YYYY-MM-DD|RFC3339>  Window start (default: gateway's 24h)\n      --to <YYYY-MM-DD|RFC3339>    Window end (maximum span: 31 days)\n      --scope <user|key>           Count the whole account's use or this key's\n      --json                       Machine-readable report\n  -h, --help                       Show this help\n\n`qg usage report` summarizes token use and rebuilt (estimated) cost\nfrom usage events in persisted local QG sessions, plus an\nestimated net-LOC worktree efficiency figure.\n\nReport options:\n      --json                 Print the report as JSON\n      --days <number>        Include only the most recent N days\n      --since <YYYY-MM-DD>   Include only events on or after this date\n      --session <id>         Limit the report to one session\n  -h, --help                 Show this help\n\nCost is rebuilt from session model metadata and is an estimate;\nnet LOC is a worktree diff proxy and is marked as an estimate.\n",
		CLIHelpVerify: `Usage:
  qg verify [flags]

Detect and run the working folder's local checks.

Options:
  -C, --cwd <path>        Working folder
      --only <ids>        Run only checks with matching ids
      --timeout-ms <n>    Per-check timeout in milliseconds
      --attempts <n>      Run a bounded self-verify loop
      --json              Print the output as JSON
  -h, --help              Show this help
`,
		CLIHelpVersion: `Usage: qg version

Show the QG CLI version. Takes no flags.`,
		CLIHelpWorktrees: `Usage:
  qg worktrees prepare [flags] [name]
  qg worktrees release [flags] <path>

Prepare an isolated git worktree for a QG task.

prepare locks the worktree it creates so QG's automatic cleanup never
removes it while in use. release unlocks a worktree created by prepare,
when you are done, so cleanup can reclaim it if it goes stale.
If the worktree folder was deleted by hand, run release with -C pointing
at the source repo to clear the orphan lock.

Prepare options:
      --name <name>       Worktree name (default: task with timestamp)
      --dir <path>        Base folder for QG worktrees
  -C, --cwd <path>        Source repo folder
      --json              Print the output as JSON
  -h, --help              Show this help

Release options:
  -C, --cwd <path>        Source repo folder; required when the
                          worktree folder is already gone and you
                          are not inside the source repo
  -h, --help              Show this help
`,
	} {
		catalogs[EN][key] = text
	}
}
