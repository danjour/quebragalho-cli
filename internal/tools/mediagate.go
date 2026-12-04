package tools

import (
	"context"
	"strings"
	"unicode/utf8"
)

// ExplicitModelTool is implemented by tools that may only run when the human
// explicitly named the model in this turn's own typed text (for example a
// media-generation tool spending paid balance on a named image model). The
// agent loop enforces the gate before any cost and before the permission
// flow; the tool itself only declares which argument carries the model.
type ExplicitModelTool interface {
	Tool
	// ExplicitModelArg is the args key holding the model id or display name
	// the human must have typed (for example "model").
	ExplicitModelArg() string
}

// Media kinds a media-spending tool accepts from the shared catalog. Values
// mirror agent.MediaKindImage/agent.MediaKindVideo (tools cannot import the
// agent loop); keep the literals in sync.
const (
	MediaKindImage = "image"
	MediaKindVideo = "video"
)

// joinNoRetry appends the no-retry instruction to a gateway-error message.
// The separator is ". " unless the message already ends with punctuation,
// in which case a single space joins them — either way the two sentences
// never glue together.
func joinNoRetry(message string) string {
	const instruction = "Do not retry this generation without asking the user first."
	trimmed := strings.TrimRight(message, " \t\r\n")
	if r, _ := utf8.DecodeLastRuneInString(trimmed); r != utf8.RuneError && strings.ContainsRune(".!?:;…", r) {
		return trimmed + " " + instruction
	}
	return trimmed + ". " + instruction
}

// MediaKindTool is optionally implemented by ExplicitModelTools that only
// accept catalog entries of one media kind (generate_image takes image
// models, generate_video takes video ones). The explicit-model gate matches
// only same-kind entries and the refusal cites only same-kind options; a
// tool without a kind keeps the legacy unfiltered behavior.
type MediaKindTool interface {
	Tool
	// MediaKind is MediaKindImage or MediaKindVideo.
	MediaKind() string
}

// BalanceSpendingTool marks a tool whose run spends paid balance. The agent
// loop always asks for human approval before running it, ignoring the unsafe
// mode (--auto high) and PermissionAllow, and refuses outright when nobody
// can approve (qg exec and other headless modes).
//
// It embeds ExplicitModelTool: a spending tool without a model argument the
// human must name cannot pass the explicit-model gate, so the constraint
// lives in the type rather than in a loop-side special case — a future
// spender that forgets the model arg fails to compile instead of silently
// running ungated.
type BalanceSpendingTool interface {
	ExplicitModelTool
	// SpendingApprovalReason builds the Portuguese approval text shown in the
	// permission prompt: the model, the estimated price, and the paid balance.
	// It runs after the explicit-model gate passed, so it may fetch the price
	// and balance; when it fails the loop refuses the call instead of asking
	// blind. It must never spend: approval comes after it returns.
	SpendingApprovalReason(ctx context.Context, args map[string]any) (string, error)
}

// IsBalanceSpendingTool reports whether tool unconditionally requires human
// approval because running it spends paid balance.
func IsBalanceSpendingTool(tool Tool) bool {
	_, ok := tool.(BalanceSpendingTool)
	return ok
}
