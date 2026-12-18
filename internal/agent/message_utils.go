package agent

import (
	"encoding/json"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
)

func isImageRejectionError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	if !strings.Contains(msg, "400") {
		return false
	}
	for _, keyword := range []string{"image", "vision", "multimodal", "unsupported content type", "does not support"} {
		if strings.Contains(msg, keyword) {
			return true
		}
	}
	return false
}

const abortedToolResultNotice = "aborted: run halted by the repeated-failure guard"

func historySafeToolCalls(calls []ToolCall) []ToolCall {
	if len(calls) == 0 {
		return nil
	}
	safe := make([]ToolCall, len(calls))
	for i, call := range calls {
		safe[i] = call
		if call.Freeform {
			continue
		}
		args := strings.TrimSpace(call.Arguments)
		switch {
		case args == "":
			safe[i].Arguments = "{}"
		case json.Valid([]byte(args)):
		default:
			if first, ok := recoverableToolArguments(args); ok {
				safe[i].Arguments = first
			} else {
				safe[i].Arguments = "{}"
			}
		}
	}
	return safe
}

func scrubInterceptedOutput(output string) (string, bool) {
	scrubbed := redaction.RedactString(output, redaction.Options{})
	return scrubbed, scrubbed != output
}

func appendAbortedToolResults(messages []Message, remaining []ToolCall) []Message {
	for _, call := range remaining {
		messages = append(messages, qgruntime.Message{
			Role:               qgruntime.MessageRoleTool,
			Content:            abortedToolResultNotice,
			ToolCallID:         call.ID,
			ToolCallProviderID: call.ProviderCallID,
			IsError:            true,
		})
	}
	return messages
}

func copyMessages(messages []Message) []Message {
	copied := make([]Message, len(messages))
	for index, message := range messages {
		copied[index] = message
		if message.ToolCalls != nil {
			copied[index].ToolCalls = append([]ToolCall{}, message.ToolCalls...)
		}
		if message.Reasoning != nil {
			copied[index].Reasoning = append([]qgruntime.ReasoningBlock{}, message.Reasoning...)
		}
		if message.ChangedFiles != nil {
			copied[index].ChangedFiles = append([]string(nil), message.ChangedFiles...)
		}
		if message.ClientTools != nil {
			copied[index].ClientTools = append([]qgruntime.ClientToolUse(nil), message.ClientTools...)
		}
		copied[index].Images = qgruntime.CloneImageBlocks(message.Images)
	}
	return copied
}

func toolResultImageMessage(result ToolResult) (qgruntime.Message, bool) {
	images := make([]qgruntime.ImageBlock, 0, len(result.Images))
	for _, image := range result.Images {
		if len(image.Data) == 0 {
			continue
		}
		mediaType := qgruntime.NormalizeImageMediaType(image.MediaType)
		if mediaType == "" {
			continue
		}
		images = append(images, qgruntime.ImageBlock{MediaType: mediaType, Data: image.Data})
	}
	if len(images) == 0 {
		return qgruntime.Message{}, false
	}
	label := result.Name
	if label == "" {
		label = "tool"
	}
	return qgruntime.Message{
		Role:    qgruntime.MessageRoleUser,
		Content: "Image output from " + label + ":",
		Images:  images,
	}, true
}

func seedRunMessages(promptParts systemPromptParts, prompt string, options Options) []qgruntime.Message {
	messages := qgruntime.SeedMessagesWithImages(promptParts.prompt, prompt, options.Images)
	if len(options.Continuation) > 0 {
		if options.Continuation[0].Role == qgruntime.MessageRoleSystem {
			messages = append(copyMessages(options.Continuation), continuationUserMessage(promptParts, options, prompt))
		} else {
			messages = append([]qgruntime.Message{{Role: qgruntime.MessageRoleSystem, Content: promptParts.prompt}}, copyMessages(options.Continuation)...)
			messages = append(messages, qgruntime.Message{Role: qgruntime.MessageRoleUser, Content: prompt, Images: qgruntime.CloneImageBlocks(options.Images)})
		}
	}
	for _, message := range options.ExtraUserMessages {
		if message.Role != qgruntime.MessageRoleUser {
			continue
		}
		if strings.TrimSpace(message.Content) == "" {
			continue
		}
		messages = append(messages, message)
	}
	return messages
}
