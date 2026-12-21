package tui

import (
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
)

type commandKind int

const (
	commandEmpty commandKind = iota
	commandPrompt
	commandHelp
	commandClear
	commandExit
	commandTools
	commandMCP
	commandPermissions
	commandPS
	commandStop
	commandAttach
	commandSandboxSetup
	commandProvider
	commandAccount
	commandConnect
	commandModel
	commandRoles
	commandContext
	commandUsage
	commandConfig
	commandDebug
	commandDoctor
	commandLogout
	commandPlan
	commandSearch
	commandResume
	commandRename
	commandFork
	commandSpec
	commandInit
	commandCompact
	commandRewind
	commandEffort
	commandStyle
	commandTheme
	commandStatusline
	commandTranscript
	commandBash
	commandImage
	commandImagem
	commandVideo
	commandAddDir
	commandSelfCorrect
	commandMegaBrain
	commandRetry
	commandEdit
	commandCopy
	commandExport
	commandNew
	commandBTW
	commandSkills
	commandLoop
	commandGoal
	commandMemory
	commandAgora
	commandVoice
	commandSTTModel
	commandGatos
	commandUnknown
	commandAutoCompact
	commandGitHub
)

type commandGroup string

const (
	commandGroupSession commandGroup = "session"
	commandGroupModel   commandGroup = "model"
	commandGroupRuntime commandGroup = "runtime"
	commandGroupTools   commandGroup = "tools"
	commandGroupMeta    commandGroup = "meta"
)

type commandDefinition struct {
	name           string
	aliases        []string
	usage          string
	group          commandGroup
	descriptionKey i18n.Key
	kind           commandKind
}

type parsedCommand struct {
	kind commandKind
	text string
	name string
}

var commandDefinitions = []commandDefinition{
	{
		name:           "/model",
		usage:          "/model [list|id]",
		group:          commandGroupModel,
		descriptionKey: i18n.Key("tui.commands.model.description"),
		kind:           commandModel,
	},
	{
		name:           "/roles",
		aliases:        []string{"/role"},
		usage:          "/roles",
		group:          commandGroupModel,
		descriptionKey: i18n.Key("tui.commands.roles.description"),
		kind:           commandRoles,
	},
	{
		name:           "/stt-model",
		usage:          "/stt-model",
		group:          commandGroupModel,
		descriptionKey: i18n.Key("tui.commands.sttModel.description"),
		kind:           commandSTTModel,
	},
	{
		name:           "/voice",
		usage:          "/voice",
		group:          commandGroupRuntime,
		descriptionKey: i18n.Key("tui.commands.voice.description"),
		kind:           commandVoice,
	},
	{
		name:           "/plan",
		usage:          "/plan [status|on|off]",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.plan.description"),
		kind:           commandPlan,
	},
	{
		name:           "/permissions",
		usage:          "/permissions",
		group:          commandGroupRuntime,
		descriptionKey: i18n.Key("tui.commands.permissions.description"),
		kind:           commandPermissions,
	},
	{
		name:           "/ps",
		usage:          "/ps",
		group:          commandGroupRuntime,
		descriptionKey: i18n.Key("tui.commands.ps.description"),
		kind:           commandPS,
	},
	{
		name:           "/stop",
		usage:          "/stop [session_id]",
		group:          commandGroupRuntime,
		descriptionKey: i18n.Key("tui.commands.stop.description"),
		kind:           commandStop,
	},
	{
		name:           "/attach",
		usage:          "/attach [session_id]",
		group:          commandGroupRuntime,
		descriptionKey: i18n.Key("tui.commands.attach.description"),
		kind:           commandAttach,
	},
	{
		name:           "/sandbox-setup",
		usage:          "/sandbox-setup",
		group:          commandGroupRuntime,
		descriptionKey: i18n.Key("tui.commands.sandboxSetup.description"),
		kind:           commandSandboxSetup,
	},
	{
		name:           "/tools",
		usage:          "/tools",
		group:          commandGroupTools,
		descriptionKey: i18n.Key("tui.commands.tools.description"),
		kind:           commandTools,
	},
	{
		name:           "/skills",
		usage:          "/skills",
		group:          commandGroupTools,
		descriptionKey: i18n.Key("tui.commands.skills.description"),
		kind:           commandSkills,
	},
	{name: "/usage", usage: "/usage", group: commandGroupSession, descriptionKey: i18n.Key("tui.commands.usage.description"), kind: commandUsage},
	{
		name:           "/context",
		usage:          "/context",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.context.description"),
		kind:           commandContext,
	},
	{
		name:           "/image",
		usage:          "/image <path> | clear",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.image.description"),
		kind:           commandImage,
	},
	{
		name:           "/imagem",
		usage:          "/imagem [modelo] <descrição>",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.imagem.description"),
		kind:           commandImagem,
	},
	{
		name:           "/video",
		usage:          "/video [modelo] <descrição>",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.video.description"),
		kind:           commandVideo,
	},
	{
		name:           "/add-dir",
		usage:          "/add-dir [path]",
		group:          commandGroupRuntime,
		descriptionKey: i18n.Key("tui.commands.addDir.description"),
		kind:           commandAddDir,
	},
	{
		name:           "/clear",
		usage:          "/clear",
		group:          commandGroupMeta,
		descriptionKey: i18n.Key("tui.commands.clear.description"),
		kind:           commandClear,
	},
	{
		name:           "/new",
		usage:          "/new",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.new.description"),
		kind:           commandNew,
	},
	{
		name:           "/btw",
		usage:          "/btw [question]",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.btw.description"),
		kind:           commandBTW,
	},
	{
		name:           "/agora",
		usage:          "/agora [texto]",
		group:          commandGroupRuntime,
		descriptionKey: i18n.Key("tui.commands.agora.description"),
		kind:           commandAgora,
	},
	{
		name:           "/search",
		aliases:        []string{"/find"},
		usage:          "/search <query>",
		group:          commandGroupTools,
		descriptionKey: i18n.Key("tui.commands.search.description"),
		kind:           commandSearch,
	},
	{
		name:           "/mcp",
		aliases:        []string{"/mcp-status"},
		usage:          "/mcp",
		group:          commandGroupTools,
		descriptionKey: i18n.Key("tui.commands.mcp.description"),
		kind:           commandMCP,
	},
	{
		name:           "/github",
		usage:          "/github [login|setup-git]",
		group:          commandGroupTools,
		descriptionKey: i18n.Key("tui.commands.github.description"),
		kind:           commandGitHub,
	},
	{
		name:           "/resume",
		aliases:        []string{"/sessions"},
		usage:          "/resume [id]",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.resume.description"),
		kind:           commandResume,
	},
	{
		name:           "/rename",
		usage:          "/rename [title]",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.rename.description"),
		kind:           commandRename,
	},
	{
		name:           "/fork",
		usage:          "/fork [title]",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.fork.description"),
		kind:           commandFork,
	},
	{
		name:           "/spec",
		usage:          "/spec <task>",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.spec.description"),
		kind:           commandSpec,
	},
	{
		name:           "/init",
		usage:          "/init",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.init.description"),
		kind:           commandInit,
	},
	{
		name:           "/compact",
		usage:          "/compact [status|now]",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.compact.description"),
		kind:           commandCompact,
	},
	{
		name:           "/autocompact",
		usage:          "/autocompact [n|off|auto]",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.autocompact.description"),
		kind:           commandAutoCompact,
	},
	{
		name:           "/transcript",
		usage:          "/transcript",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.transcript.description"),
		kind:           commandTranscript,
	},
	{
		name:           "/rewind",
		aliases:        []string{"/undo"},
		usage:          "/rewind [latest|<sequence>]",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.rewind.description"),
		kind:           commandRewind,
	},
	{
		name:           "/effort",
		usage:          "/effort [list|level|auto]",
		group:          commandGroupModel,
		descriptionKey: i18n.Key("tui.commands.effort.description"),
		kind:           commandEffort,
	},
	{
		name:           "/connect",
		aliases:        []string{"/login", "/conectar"},
		usage:          "/connect",
		group:          commandGroupModel,
		descriptionKey: i18n.Key("tui.commands.connect.description"),
		kind:           commandConnect,
	},
	{
		name:           "/providers",
		aliases:        []string{"/provider"},
		usage:          "/providers",
		group:          commandGroupModel,
		descriptionKey: i18n.Key("tui.commands.providers.description"),
		kind:           commandProvider,
	},
	{
		name:           "/conta",
		aliases:        []string{"/account"},
		usage:          "/conta [nome]",
		group:          commandGroupModel,
		descriptionKey: i18n.Key("tui.commands.conta.description"),
		kind:           commandAccount,
	},
	{
		name:           "/style",
		usage:          "/style [list|balanced|concise|explanatory|review]",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.style.description"),
		kind:           commandStyle,
	},
	{
		name:           "/selfcorrect",
		aliases:        []string{"/sc"},
		usage:          "/selfcorrect [status|on|off|tests|full|lsp]",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.selfcorrect.description"),
		kind:           commandSelfCorrect,
	},
	{
		name:           "/mega-brain",
		usage:          "/mega-brain [on|off|status]",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.megaBrain.description"),
		kind:           commandMegaBrain,
	},
	{
		name:           "/retry",
		usage:          "/retry",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.retry.description"),
		kind:           commandRetry,
	},
	{
		name:           "/edit",
		usage:          "/edit",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.edit.description"),
		kind:           commandEdit,
	},
	{
		name:           "/copy",
		usage:          "/copy",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.copy.description"),
		kind:           commandCopy,
	},
	{
		name:           "/export",
		usage:          "/export [path]",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.export.description"),
		kind:           commandExport,
	},
	{
		name:           "/loop",
		usage:          "/loop [interval] <prompt|/command> | /loop list | /loop stop [id|all]",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.loop.description"),
		kind:           commandLoop,
	},
	{
		name:           "/goal",
		usage:          "/goal [--tokens N] <objective> | status | pause | resume | edit | clear",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.goal.description"),
		kind:           commandGoal,
	},
	{
		name:           "/memory",
		aliases:        []string{"/mem"},
		usage:          "/memory [list|add|rm|clear|path]",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.memory.description"),
		kind:           commandMemory,
	},
	{
		name:           "/help",
		usage:          "/help",
		group:          commandGroupMeta,
		descriptionKey: i18n.Key("tui.commands.help.description"),
		kind:           commandHelp,
	},
	{
		name:           "/doctor",
		aliases:        []string{"/health"},
		usage:          "/doctor [fix|--connectivity]",
		group:          commandGroupRuntime,
		descriptionKey: i18n.Key("tui.commands.doctor.description"),
		kind:           commandDoctor,
	},
	{
		name:           "/logout",
		usage:          "/logout",
		group:          commandGroupRuntime,
		descriptionKey: i18n.Key("tui.commands.logout.description"),
		kind:           commandLogout,
	},
	{
		name:           "/config",
		usage:          "/config [recaps on|off]",
		group:          commandGroupRuntime,
		descriptionKey: i18n.Key("tui.commands.config.description"),
		kind:           commandConfig,
	},
	{
		name:           "/debug",
		aliases:        []string{"/debug-mode"},
		usage:          "/debug",
		group:          commandGroupRuntime,
		descriptionKey: i18n.Key("tui.commands.debug.description"),
		kind:           commandDebug,
	},
	{
		name:           "/theme",
		usage:          "/theme [list|auto|name]",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.theme.description"),
		kind:           commandTheme,
	},
	{
		name:           "/statusline",
		usage:          "/statusline [texto|reset]",
		group:          commandGroupSession,
		descriptionKey: i18n.Key("tui.commands.statusline.description"),
		kind:           commandStatusline,
	},
	{
		name:           "/exit",
		aliases:        []string{"/quit"},
		usage:          "/exit",
		group:          commandGroupMeta,
		descriptionKey: i18n.Key("tui.commands.exit.description"),
		kind:           commandExit,
	},
}

func parseCommand(input string) parsedCommand {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return parsedCommand{kind: commandEmpty}
	}

	if strings.HasPrefix(trimmed, "!") {
		return parsedCommand{kind: commandBash, text: strings.TrimSpace(trimmed[1:])}
	}

	if strings.HasPrefix(trimmed, "/") {
		name, args := splitCommand(trimmed)
		if name == "/gatos" {
			// Hidden easter egg: parsed here, never registered, so it stays
			// out of /help and autocomplete.
			return parsedCommand{kind: commandGatos, name: name, text: args}
		}
		command, ok := resolveCommand(name)
		if ok {
			return parsedCommand{kind: command.kind, name: command.name, text: args}
		}
		return parsedCommand{kind: commandUnknown, text: trimmed}
	}

	return parsedCommand{kind: commandPrompt, text: trimmed}
}

func splitCommand(input string) (string, string) {
	parts := strings.Fields(input)
	if len(parts) == 0 {
		return "", ""
	}

	name := parts[0]
	args := strings.TrimSpace(input[len(name):])
	return strings.ToLower(name), args
}

func resolveCommand(name string) (commandDefinition, bool) {
	normalized := strings.ToLower(strings.TrimSpace(name))
	for _, command := range commandDefinitions {
		if normalized == command.name {
			return command, true
		}
		for _, alias := range command.aliases {
			if normalized == alias {
				return command, true
			}
		}
	}
	return commandDefinition{}, false
}

func formatGroupedCommandHelp() string {
	lines := []string{i18n.T(i18n.Key("tui.help.title")), "status: info"}
	for _, group := range commandGroupOrder() {
		groupLines := commandHelpLinesForGroup(group)
		if len(groupLines) == 0 {
			continue
		}
		lines = append(lines, commandGroupTitle(group))
		lines = append(lines, groupLines...)
	}
	lines = append(lines, i18n.T(i18n.Key("tui.help.hint")))
	return strings.Join(lines, "\n")
}

func commandHelpLinesForGroup(group commandGroup) []string {
	lines := []string{}
	for _, command := range commandDefinitions {
		if command.group != group {
			continue
		}
		lines = append(lines, "  "+formatCommandHelpLine(command))
	}
	return lines
}

func commandUsageLabel(usage string) string {
	switch usage {
	case "/imagem [modelo] <descrição>":
		return i18n.T("tui.final.cmdusage.image")
	case "/video [modelo] <descrição>":
		return i18n.T("tui.final.cmdusage.video")
	case "/agora [texto]":
		return i18n.T("tui.final.cmdusage.agora")
	case "/conta [nome]":
		return i18n.T("tui.final.cmdusage.conta")
	case "/statusline [texto|reset]":
		return i18n.T("tui.final.cmdusage.statusline")
	default:
		return usage
	}
}

func formatCommandHelpLine(command commandDefinition) string {
	label := commandUsageLabel(command.usage)
	if len(command.aliases) > 0 {
		label += " (" + strings.Join(command.aliases, ", ") + ")"
	}
	return label + " - " + command.descriptionText()
}

func (command commandDefinition) descriptionText() string {
	if command.kind == commandVoice {
		return i18n.T(command.descriptionKey, voiceCaptureUsageText())
	}
	return i18n.T(command.descriptionKey)
}

func commandSelectionRequiresInput(name string) bool {
	command, ok := resolveCommand(name)
	return ok && commandUsageRequiresInput(command.usage)
}

func commandRequiredInputHint(name string) string {
	command, ok := resolveCommand(name)
	if !ok {
		return ""
	}
	placeholder := commandUsageRequiredPlaceholder(command.usage)
	if placeholder == "" {
		return ""
	}
	switch placeholder {
	case "descrição":
		placeholder = i18n.T("tui.final.cmdusage.placeholder.description")
	case "texto":
		placeholder = i18n.T("tui.final.cmdusage.placeholder.text")
	case "nome":
		placeholder = i18n.T("tui.final.cmdusage.placeholder.name")
	}
	return "[" + placeholder + "]"
}

func commandUsageRequiresInput(usage string) bool {
	return commandUsageRequiredPlaceholder(usage) != ""
}

func commandUsageRequiredPlaceholder(usage string) string {
	optionalDepth := 0
	var placeholder strings.Builder
	inPlaceholder := false
	for _, char := range usage {
		if inPlaceholder {
			if char == '>' {
				return strings.TrimSpace(placeholder.String())
			}
			placeholder.WriteRune(char)
			continue
		}
		switch char {
		case '[':
			optionalDepth++
		case ']':
			if optionalDepth > 0 {
				optionalDepth--
			}
		case '<':
			if optionalDepth == 0 {
				inPlaceholder = true
			}
		}
	}
	return ""
}

func commandGroupOrder() []commandGroup {
	return []commandGroup{
		commandGroupModel,
		commandGroupSession,
		commandGroupRuntime,
		commandGroupTools,
		commandGroupMeta,
	}
}

func commandGroupTitle(group commandGroup) string {
	switch group {
	case commandGroupModel:
		return i18n.T(i18n.Key("tui.help.group.model"))
	case commandGroupSession:
		return i18n.T(i18n.Key("tui.help.group.session"))
	case commandGroupRuntime:
		return i18n.T(i18n.Key("tui.help.group.runtime"))
	case commandGroupTools:
		return i18n.T(i18n.Key("tui.help.group.tools"))
	case commandGroupMeta:
		return i18n.T(i18n.Key("tui.help.group.meta"))
	default:
		return string(group)
	}
}
