package cli

import (
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/sessions"
	"github.com/quebragalho-dev/quebragalho-cli/internal/streamjson"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

const streamJSONToolResultOutputLimit = 10 * 1024

type execRunMetadata struct {
	Provider string
	Model    string
	APIModel string
}

type execEventWriter struct {
	stdout       io.Writer
	stderr       io.Writer
	format       execOutputFormat
	runID        string
	sessionID    string
	streamedText *strings.Builder
	// separateNextText marks that the next text block follows a tool or
	// official-client activity and must start after a blank line.
	separateNextText bool
	err              error
	model            string
	pricing          *execPricing
}

func (writer *execEventWriter) runStart(cwd string, metadata execRunMetadata, permissionMode agent.PermissionMode) {
	switch writer.format {
	case execOutputJSON:
		writer.writeJSON(map[string]any{
			"type":            "run_start",
			"cwd":             cwd,
			"provider":        metadata.Provider,
			"model":           metadata.Model,
			"api_model":       metadata.APIModel,
			"permission_mode": string(permissionMode),
		})
	case execOutputStreamJSON:
		writer.writeStreamJSON(streamjson.Event{
			Type:      streamjson.EventRunStart,
			RunID:     writer.runID,
			SessionID: writer.sessionID,
			Cwd:       cwd,
			Provider:  metadata.Provider,
			Model:     metadata.Model,
			APIModel:  metadata.APIModel,
		})
	}
}

func (writer *execEventWriter) warning(message string) {
	if writer.format == execOutputJSON {
		writer.writeJSON(map[string]any{"type": "warning", "message": message})
		return
	}
	if writer.format == execOutputStreamJSON {
		writer.writeStreamJSON(streamjson.Event{Type: streamjson.EventWarning, RunID: writer.runID, Message: message})
		return
	}
	writer.writeStderr(helpText(i18n.CLIExecWarningPrefix, humanExecMessage(message)))
}

func humanExecMessage(message string) string {
	switch message {
	case "Unsafe permissions are active for this run because --dangerously-skip-permissions was passed.":
		return helpText(i18n.CLIExecUnsafeSkip)
	case "Unsafe permissions are active for this run because --auto high was passed.":
		return helpText(i18n.CLIExecUnsafeAutoHigh)
	case "Unsafe permissions are active for this run because --permission-mode unsafe was passed.":
		return helpText(i18n.CLIExecUnsafePermissionMode)
	case "run cancelled by signal":
		return helpText(i18n.CLIExecRunCancelledSignal)
	case "run stopped with work unfinished":
		return helpText(i18n.CLIExecRunStoppedUnfinished)
	case "Response was cut off at the output token limit and may be incomplete. Raise the model's max output tokens or ask qg to continue.":
		return helpText(i18n.CLIExecResponseCutOff)
	case "Response was withheld or cut by the provider's content filter and may be incomplete.":
		return helpText(i18n.CLIExecResponseWithheld)
	case "No provider configured. Set " + providercatalog.KeyEnvHint + " in your environment or run `qg login`, then run `qg setup qg` (see `qg setup --help`), or add .qg/config.json.":
		return helpText(i18n.CLIExecNoProvider, helpText(i18n.CLIExecKeyEnvHint))
	}
	if translated, ok := humanFinalMessage(message); ok {
		return translated
	}
	if translated, ok := humanExecScratchWarning(message); ok {
		return translated
	}
	return message
}

func humanFinalMessage(message string) (string, bool) {
	switch message {
	case "--api-key-stdin requer uma entrada padrão":
		return helpText(i18n.FinalExecAPIKeyStdinNoInput), true
	case "--api-key-stdin: entrada padrão vazia; envie a chave de API":
		return helpText(i18n.FinalExecAPIKeyStdinEmpty), true
	}
	if rest, ok := strings.CutPrefix(message, "ler a chave de API da entrada padrão: "); ok {
		return helpText(i18n.FinalExecAPIKeyReadFailed, rest), true
	}
	if rest, ok := strings.CutPrefix(message, "pré-checagem de conta falhou: "); ok {
		return helpText(i18n.FinalAccountPrecheckFailed, rest), true
	}
	if label, rest, ok := strings.Cut(message, ": o servidor MCP "); ok {
		if name, tail, quoted := unquotePrefix(rest); quoted && tail == " aparece mais de uma vez nesta execução" {
			return helpText(i18n.FinalExecMCPDuplicate, label, name), true
		}
	}
	if rest, ok := strings.CutPrefix(message, "o servidor MCP "); ok {
		if name, tail, quoted := unquotePrefix(rest); quoted {
			const authMiddle = " desta execução usa \"auth\"/\"oauth\", que não é aceito em --mcp-config nem em "
			if strings.HasPrefix(tail, authMiddle) {
				rest := strings.TrimPrefix(tail, authMiddle)
				const authSuffix = "; passe a credencial num cabeçalho, por exemplo \"headers\": {\"Authorization\": \"Bearer ${TOKEN}\"}"
				if env, found := strings.CutSuffix(rest, authSuffix); found {
					return helpText(i18n.FinalExecMCPAuthNotAccepted, name, env), true
				}
			}
			const existsSuffix = " desta execução já existe na configuração; use outro nome"
			if tail == existsSuffix {
				return helpText(i18n.FinalExecMCPNameExists, name), true
			}
		}
	}
	if rest, ok := strings.CutPrefix(message, "servidores MCP desta execução: a url do servidor "); ok {
		if name, tail, quoted := unquotePrefix(rest); quoted && tail == ", depois de expandir ${VAR}, não é uma URL http ou https válida" {
			return helpText(i18n.FinalExecMCPBadURL, name), true
		}
	}
	if rest, ok := strings.CutPrefix(message, "servidores MCP desta execução: "); ok {
		return helpText(i18n.FinalExecMCPBatchPrefix, rest), true
	}
	const emptySuffix = " está vazio: passe um JSON {\"mcpServers\": {...}} ou o caminho de um arquivo com ele"
	if label, found := strings.CutSuffix(message, emptySuffix); found {
		return helpText(i18n.FinalExecMCPSourceEmpty, label), true
	}
	if label, rest, ok := strings.Cut(message, ": não foi possível ler "); ok {
		if path, tail, quoted := unquotePrefix(rest); quoted {
			if errText, found := strings.CutPrefix(tail, ": "); found {
				return helpText(i18n.FinalExecMCPReadFailed, label, path, errText), true
			}
		}
	}
	if where, rest, ok := strings.Cut(message, ": JSON inválido: "); ok {
		return helpText(i18n.FinalExecMCPInvalidJSON, where, rest), true
	}
	if where, rest, ok := strings.Cut(message, ": chave "); ok {
		if key, tail, quoted := unquotePrefix(rest); quoted && tail == " não é aceita; use só {\"mcpServers\": {\"<nome>\": {...}}}" {
			return helpText(i18n.FinalExecMCPBadKey, where, key), true
		}
	}
	if where, found := strings.CutSuffix(message, ": falta a chave \"mcpServers\""); found {
		return helpText(i18n.FinalExecMCPMissingKey, where), true
	}
	if where, rest, ok := strings.Cut(message, ": \"mcpServers\" inválido: "); ok {
		return helpText(i18n.FinalExecMCPInvalidServers, where, rest), true
	}
	if rest, ok := strings.CutPrefix(message, "conta trocada: "); ok {
		if oldName, tail, found := strings.Cut(rest, " → "); found {
			if newName, ok := strings.CutSuffix(tail, " (limite atingido)"); ok {
				return helpText(i18n.FinalAccountSwitched, oldName, newName), true
			}
		}
	}
	if rest, ok := strings.CutPrefix(message, "trocar de conta para "); ok {
		if name, found := strings.CutSuffix(rest, ": provedor não retornado"); found {
			return helpText(i18n.FinalAccountSwitchNoProvider, name), true
		}
		if name, errText, found := strings.Cut(rest, ": "); found {
			return helpText(i18n.FinalAccountSwitchFailed, name, errText), true
		}
	}
	if rest, ok := strings.CutPrefix(message, "conta "); ok {
		if disconnected, found := strings.CutSuffix(rest, "; continuando nesta conta."); found {
			if current, names, cut := strings.Cut(disconnected, " atingiu o limite preventivo e a conta "); cut {
				if other, found := strings.CutSuffix(names, " não está conectada"); found {
					return helpText(i18n.FinalAccountPreventiveOffline, current, other), true
				}
			}
			if current, found := strings.CutSuffix(disconnected, " atingiu o limite preventivo e não há outra conta para trocar"); found {
				return helpText(i18n.FinalAccountPreventiveNoSwitch, current), true
			}
		}
	}
	if rest, ok := strings.CutPrefix(message, "sem outra conta disponível: "); ok {
		const resetMarker = " atingiu o limite. Volta "
		if name, when, found := strings.Cut(rest, resetMarker); found {
			if whenText, localized := strings.CutSuffix(when, "."); localized {
				if translated, ok := humanFinalReset(whenText); ok {
					return helpText(i18n.FinalAccountNoneAvailableReset, name, translated), true
				}
			}
		}
		if name, found := strings.CutSuffix(rest, " atingiu o limite."); found {
			return helpText(i18n.FinalAccountNoneAvailable, name), true
		}
	}
	return "", false
}

func humanFinalReset(when string) (string, bool) {
	if hm, ok := strings.CutPrefix(when, "hoje às "); ok {
		return helpText(i18n.FinalLimitResetToday, hm), true
	}
	if hm, ok := strings.CutPrefix(when, "amanhã às "); ok {
		return helpText(i18n.FinalLimitResetTomorrow, hm), true
	}
	weekday, rest, found := strings.Cut(when, ", ")
	if !found {
		return "", false
	}
	date, hm, found := strings.Cut(rest, " às ")
	if !found {
		return "", false
	}
	key, ok := finalWeekdayKey(weekday)
	if !ok {
		return "", false
	}
	return helpText(i18n.FinalLimitResetWeekday, helpText(key), date, hm), true
}

func finalWeekdayKey(weekdayPT string) (i18n.Key, bool) {
	switch weekdayPT {
	case "segunda-feira":
		return i18n.FinalWeekdayMonday, true
	case "terça-feira":
		return i18n.FinalWeekdayTuesday, true
	case "quarta-feira":
		return i18n.FinalWeekdayWednesday, true
	case "quinta-feira":
		return i18n.FinalWeekdayThursday, true
	case "sexta-feira":
		return i18n.FinalWeekdayFriday, true
	case "sábado":
		return i18n.FinalWeekdaySaturday, true
	case "domingo":
		return i18n.FinalWeekdaySunday, true
	}
	return "", false
}

func unquotePrefix(text string) (string, string, bool) {
	if !strings.HasPrefix(text, "\"") {
		return "", "", false
	}
	for i := 1; i < len(text); i++ {
		if text[i] == '\\' {
			i++
			continue
		}
		if text[i] == '"' {
			value, err := strconv.Unquote(text[:i+1])
			if err != nil {
				return "", "", false
			}
			return value, text[i+1:], true
		}
	}
	return "", "", false
}

func humanExecScratchWarning(message string) (string, bool) {
	const prefix = "This run left "
	rest, ok := strings.CutPrefix(message, prefix)
	if !ok {
		return "", false
	}
	countEnd := strings.Index(rest, " new scratch/debug-like file")
	if countEnd < 0 {
		return "", false
	}
	const middle = " untracked in git: "
	middleAt := strings.Index(rest, middle)
	if middleAt < 0 {
		return "", false
	}
	const suffix = ". Review before committing/staging."
	files, ok := strings.CutSuffix(rest[middleAt+len(middle):], suffix)
	if !ok {
		return "", false
	}
	if rest[:countEnd] == "1" {
		return helpText(i18n.CLIExecScratchOne, rest[:countEnd], files), true
	}
	return helpText(i18n.CLIExecScratchOther, rest[:countEnd], files), true
}

func (writer *execEventWriter) writeTextSeparation(delta string) {
	written := writer.streamedText.String()
	if strings.TrimRight(written, "\n") == "" {
		if strings.Trim(delta, "\n") != "" {
			writer.separateNextText = false
		}
		return
	}
	trailing := len(written) - len(strings.TrimRight(written, "\n"))
	leading := len(delta) - len(strings.TrimLeft(delta, "\n"))
	if missing := 2 - trailing - leading; missing > 0 {
		separator := strings.Repeat("\n", missing)
		writer.writeStdout(separator)
		writer.streamedText.WriteString(separator)
	}
	if strings.Trim(delta, "\n") != "" {
		writer.separateNextText = false
	}
}

func (writer *execEventWriter) text(delta string) {
	if writer.format == execOutputText && writer.separateNextText && delta != "" {
		writer.writeTextSeparation(delta)
	}
	writer.streamedText.WriteString(delta)
	if writer.format == execOutputJSON {
		writer.writeJSON(map[string]any{"type": "text", "delta": delta})
		return
	}
	if writer.format == execOutputStreamJSON {
		writer.writeStreamJSON(streamjson.Event{Type: streamjson.EventText, RunID: writer.runID, Delta: delta})
		return
	}
	writer.writeStdout(delta)
}

func (writer *execEventWriter) reasoning(delta string) {
	if writer.format == execOutputJSON {
		writer.writeJSON(map[string]any{"type": "reasoning", "delta": delta})
		return
	}
	if writer.format == execOutputStreamJSON {
		writer.writeStreamJSON(streamjson.Event{Type: streamjson.EventReasoning, RunID: writer.runID, Delta: delta})
		return
	}
	if strings.HasPrefix(delta, "→") {
		writer.separateNextText = true
	}
}

func (writer *execEventWriter) toolCall(call agent.ToolCall, registry *tools.Registry) {
	if writer.format == execOutputJSON {
		writer.writeJSON(map[string]any{
			"type":      "tool_call",
			"id":        call.ID,
			"name":      call.Name,
			"arguments": call.Arguments,
		})
		return
	}
	if writer.format == execOutputStreamJSON {
		writer.writeStreamJSON(streamjson.Event{
			Type:       streamjson.EventToolCall,
			RunID:      writer.runID,
			ID:         call.ID,
			Name:       call.Name,
			Args:       parseToolCallArgs(call.Arguments),
			SideEffect: streamJSONSideEffect(call.Name, registry),
		})
		return
	}
	if writer.streamedText.Len() > 0 && !strings.HasSuffix(writer.streamedText.String(), "\n") {
		writer.writeStdout("\n")
		writer.streamedText.WriteString("\n")
	}
	writer.separateNextText = true
	writer.writeStderr("[tool] " + call.Name + "\n")
}

func (writer *execEventWriter) checkpoint(event sessions.Event) {
	var payload sessions.CheckpointPayload
	if len(event.Payload) > 0 {
		_ = json.Unmarshal(event.Payload, &payload)
	}
	files := make([]string, 0, len(payload.Files))
	for _, f := range payload.Files {
		files = append(files, f.Path)
	}
	switch writer.format {
	case execOutputStreamJSON:
		writer.writeStreamJSON(streamjson.Event{
			Type:       streamjson.EventCheckpoint,
			RunID:      writer.runID,
			Checkpoint: &streamjson.CheckpointInfo{Sequence: event.Sequence, Tool: payload.Tool, Files: files},
		})
	case execOutputJSON:
		writer.writeJSON(map[string]any{
			"type":     "checkpoint",
			"sequence": event.Sequence,
			"tool":     payload.Tool,
			"files":    files,
		})
	}
}

func (writer *execEventWriter) toolResult(result agent.ToolResult) {
	modelOutput := result.ModelOutput()
	display := result.HumanDisplay()
	if writer.format == execOutputJSON {
		payload := map[string]any{
			"type":         "tool_result",
			"tool_call_id": result.ToolCallID,
			"name":         result.Name,
			"status":       string(result.Status),
			"output":       modelOutput,
		}
		if len(result.Meta) > 0 {
			payload["meta"] = result.Meta
		}
		if result.Truncated {
			payload["truncated"] = true
		}
		if result.Redacted {
			payload["redacted"] = true
		}
		if len(result.ChangedFiles) > 0 {
			payload["changed_files"] = result.ChangedFiles
		}
		if display.Summary != "" || display.Kind != "" {
			payload["display"] = map[string]string{"summary": display.Summary, "kind": display.Kind}
		}
		writer.writeJSON(payload)
		return
	}
	if writer.format == execOutputStreamJSON {
		output, surfaceTruncated := truncateForStreamJSONOutput(modelOutput)
		truncated := result.Truncated || surfaceTruncated
		event := streamjson.Event{
			Type:         streamjson.EventToolResult,
			RunID:        writer.runID,
			ID:           result.ToolCallID,
			Name:         result.Name,
			Status:       string(result.Status),
			Output:       output,
			Truncated:    &truncated,
			ChangedFiles: result.ChangedFiles,
			Meta:         result.Meta,
		}
		if result.Redacted {
			redacted := true
			event.Redacted = &redacted
		}
		if display.Summary != "" || display.Kind != "" {
			event.Display = &streamjson.Display{Summary: display.Summary, Kind: display.Kind}
		}
		writer.writeStreamJSON(event)
		return
	}
	writer.writeStderr("[result] " + truncateForStatus(modelOutput) + "\n")
}

func (writer *execEventWriter) permission(event agent.PermissionEvent) {
	if writer.format == execOutputJSON {
		payload := map[string]any{
			"type":               "permission",
			"tool_call_id":       event.ToolCallID,
			"name":               event.ToolName,
			"action":             string(event.Action),
			"permission":         event.Permission,
			"permission_granted": event.PermissionGranted,
			"permission_mode":    string(event.PermissionMode),
			"autonomy":           event.Autonomy,
			"side_effect":        event.SideEffect,
			"reason":             event.Reason,
			"decision_reason":    event.DecisionReason,
			"risk":               event.Risk,
		}
		if event.Block != nil {
			payload["block"] = event.Block
		}
		if event.GrantMatched {
			payload["grant_matched"] = true
		}
		if event.Grant != nil {
			payload["grant"] = event.Grant
		}
		if event.JudgeModel != "" {
			payload["judge_model"] = event.JudgeModel
			payload["judge_probability"] = event.JudgeProbability
		}
		if event.JudgeNote != "" {
			payload["judge_note"] = event.JudgeNote
		}
		writer.writeJSON(payload)
		return
	}
	if writer.format == execOutputStreamJSON {
		risk := event.Risk
		permissionGranted := event.PermissionGranted
		judgeProbability := event.JudgeProbability
		writer.writeStreamJSON(streamjson.Event{
			Type:              streamJSONPermissionEventType(event),
			RunID:             writer.runID,
			SessionID:         writer.sessionID,
			ID:                event.ToolCallID,
			Name:              event.ToolName,
			Action:            string(event.Action),
			Permission:        event.Permission,
			PermissionGranted: &permissionGranted,
			PermissionMode:    string(event.PermissionMode),
			Autonomy:          event.Autonomy,
			SideEffect:        event.SideEffect,
			Reason:            event.Reason,
			DecisionReason:    event.DecisionReason,
			JudgeModel:        event.JudgeModel,
			JudgeProbability:  permissionJudgeProbabilityPointer(event.JudgeModel, judgeProbability),
			JudgeNote:         event.JudgeNote,
			Risk:              &risk,
			Block:             event.Block,
			GrantMatched:      event.GrantMatched,
			Grant:             event.Grant,
		})
		return
	}
	if note := strings.TrimSpace(event.JudgeNote); note != "" {
		writer.writeStderr("[juiz] " + note + "\n")
	}
	if event.Action == agent.PermissionActionAllow && event.JudgeModel != "" && event.JudgeNote == "" {
		writer.writeStderr("[juiz] " + humanPermissionJudgeApproval(event) + "\n")
	}
	if event.Action != agent.PermissionActionAllow {
		writer.writeStderr("[permission] " + event.ToolName + " " + humanPermissionAction(event.Action) + ": " + humanPermissionReason(event.Reason) + "\n")
	}
}

func humanPermissionJudgeApproval(event agent.PermissionEvent) string {
	if reason := strings.TrimSpace(event.DecisionReason); reason != "" {
		return reason
	}
	return helpText(i18n.CLIExecJudgeAllowed, event.JudgeModel)
}

func permissionJudgeProbabilityPointer(model string, probability float64) *float64 {
	if model == "" {
		return nil
	}
	return &probability
}

func humanPermissionAction(action agent.PermissionAction) string {
	switch action {
	case agent.PermissionActionPrompt:
		return helpText(i18n.CLIExecPermissionPrompt)
	case agent.PermissionActionAllow:
		return helpText(i18n.CLIExecPermissionAllowed)
	case agent.PermissionActionDeny:
		return helpText(i18n.CLIExecPermissionDenied)
	case agent.PermissionActionCancel:
		return helpText(i18n.CLIExecPermissionCancelled)
	default:
		return string(action)
	}
}

func humanPermissionReason(reason string) string {
	return agent.DisplayPermissionReason(reason)
}

func streamJSONPermissionEventType(event agent.PermissionEvent) streamjson.EventType {
	if event.Action == agent.PermissionActionPrompt {
		return streamjson.EventPermissionRequest
	}
	if event.Action == agent.PermissionActionAllow || event.Action == agent.PermissionActionDeny || event.Action == agent.PermissionActionCancel {
		return streamjson.EventPermissionDecision
	}
	return streamjson.EventPermission
}

func (writer *execEventWriter) usage(usage agent.Usage) {
	if writer.format == execOutputJSON {
		writer.writeJSON(map[string]any{
			"type":                "usage",
			"prompt_tokens":       usage.PromptTokens,
			"completion_tokens":   usage.CompletionTokens,
			"cached_input_tokens": usage.CachedInputTokens,
			"cache_write_tokens":  usage.CacheWriteTokens,
			"total_tokens":        usage.TotalTokens(),
		})
		return
	}
	if writer.format == execOutputStreamJSON {
		promptTokens := usage.EffectiveInputTokens()
		completionTokens := usage.EffectiveOutputTokens()
		cachedInputTokens := usage.CachedInputTokens
		cacheWriteTokens := usage.CacheWriteTokens
		totalTokens := usage.TotalTokens()
		model := usage.ModelID
		if model == "" {
			model = writer.model
		}
		costBRL, costUSD := writer.pricing.cost(model, usage)
		writer.writeStreamJSON(streamjson.Event{
			CostBRL:           costBRL,
			CostUSD:           costUSD,
			Type:              streamjson.EventUsage,
			RunID:             writer.runID,
			PromptTokens:      &promptTokens,
			CompletionTokens:  &completionTokens,
			CachedInputTokens: &cachedInputTokens,
			CacheWriteTokens:  &cacheWriteTokens,
			TotalTokens:       &totalTokens,
		})
	}
}

func (writer *execEventWriter) final(answer string) {
	if writer.format == execOutputJSON {
		writer.writeJSON(map[string]any{"type": "final", "text": answer})
		writer.writeJSON(map[string]any{"type": "done", "exit_code": exitSuccess})
		return
	}
	if writer.format == execOutputStreamJSON {
		writer.writeStreamJSON(streamjson.Event{Type: streamjson.EventFinal, RunID: writer.runID, Text: answer})
		return
	}

	if writer.streamedText.Len() == 0 && answer != "" {
		writer.writeStdout(answer)
		writer.streamedText.WriteString(answer)
	}
	if writer.streamedText.Len() > 0 && !strings.HasSuffix(writer.streamedText.String(), "\n") {
		writer.writeStdout("\n")
	}
}

func (writer *execEventWriter) errorEvent(code string, message string, recoverable bool) {
	if writer.format == execOutputStreamJSON {
		writer.writeStreamJSON(streamjson.Event{
			Type:        streamjson.EventError,
			RunID:       writer.runID,
			Code:        code,
			Message:     message,
			Recoverable: &recoverable,
		})
		return
	}
	if writer.format == execOutputJSON {
		writer.writeJSON(map[string]any{"type": "error", "code": code, "message": message})
		return
	}
	writer.writeStderr("[qg] " + humanExecMessage(message) + "\n")
}

func (writer *execEventWriter) runEnd(status string, exitCode int) {
	if writer.format != execOutputStreamJSON {
		return
	}
	writer.writeStreamJSON(streamjson.Event{
		Type:     streamjson.EventRunEnd,
		RunID:    writer.runID,
		Status:   status,
		ExitCode: &exitCode,
	})
}

func (writer *execEventWriter) writeStreamJSON(event streamjson.Event) {
	if writer.err != nil {
		return
	}
	line, err := streamjson.FormatEvent(event)
	if err != nil {
		writer.err = err
		return
	}
	writer.writeStdout(line + "\n")
}

func (writer *execEventWriter) writeJSON(payload map[string]any) {
	if writer.err != nil {
		return
	}
	writer.err = writeJSONLine(writer.stdout, payload)
}

func (writer *execEventWriter) writeStdout(value string) {
	if writer.err != nil {
		return
	}
	_, writer.err = io.WriteString(writer.stdout, value)
}

func (writer *execEventWriter) writeStderr(value string) {
	if writer.err != nil {
		return
	}
	_, writer.err = io.WriteString(writer.stderr, value)
}

func writeJSONLine(w io.Writer, payload map[string]any) error {
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	if _, err := w.Write(append(data, '\n')); err != nil {
		return err
	}
	return nil
}

func parseToolCallArgs(arguments string) any {
	if strings.TrimSpace(arguments) == "" {
		return nil
	}
	var args any
	if err := json.Unmarshal([]byte(arguments), &args); err != nil {
		return arguments
	}
	return args
}

func streamJSONSideEffect(name string, registry *tools.Registry) string {
	tool, ok := registry.Get(name)
	if !ok {
		return "unknown"
	}
	switch tool.Safety().SideEffect {
	case tools.SideEffectRead:
		return "read"
	case tools.SideEffectWrite:
		return "write"
	case tools.SideEffectShell:
		return "shell"
	case tools.SideEffectNetwork:
		return "network"
	case tools.SideEffectNone:
		return "none"
	default:
		return "unknown"
	}
}

func truncateForStatus(value string) string {
	compact := strings.Join(strings.Fields(value), " ")
	if len(compact) > 200 {
		return cutRuneBoundary(compact, 200) + "..."
	}
	return compact
}

func truncateForStreamJSONOutput(value string) (string, bool) {
	if len(value) <= streamJSONToolResultOutputLimit {
		return value, false
	}
	return cutRuneBoundary(value, streamJSONToolResultOutputLimit) + "\n[truncated]", true
}

func cutRuneBoundary(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func writeStreamJSONError(stdout io.Writer, code string, message string, recoverable bool, exitCode int) int {
	runID, err := streamjson.CreateRunID(timeNow())
	if err != nil {
		return exitCrash
	}
	writer := execEventWriter{
		stdout: stdout,
		format: execOutputStreamJSON,
		runID:  runID,
	}
	writer.errorEvent(code, message, recoverable)
	writer.runEnd("error", exitCode)
	if writer.err != nil {
		return exitCrash
	}
	return exitCode
}

func timeNow() time.Time {
	return time.Now()
}
