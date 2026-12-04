package agent

import (
	"context"
	"fmt"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

// mediagate.go enforces the harness-side media-spending rules the Gabriel
// approved: a tool that spends media balance only runs when the human named
// the model in this turn's own typed text, and it always asks for human
// approval with model, price, and balance shown.
//
// The gate reads ONLY Options.HumanPrompt (the Run prompt verbatim plus the
// operator's mid-turn interleaves) and Options.MediaModels (id plus display
// names from the catalog). Loop-injected user notes, tool results, files the
// model read, expanded skills, continuations, and previous turns never reach
// the matcher, so none of them can unlock spending — including by prompt
// injection through a file or a tool result.

// mediaModelTokens normalizes a model id, display name, or human text into
// match tokens: lowercase, accents stripped, hyphen and space equal, split on
// whitespace, edge punctuation trimmed. Dots stay inside their token, so
// "2.6" survives "(GPT Image 2.6)," while "2" still never equals "2.6".
func mediaModelTokens(s string) []string {
	lowered := strings.ToLower(s)
	var b strings.Builder
	b.Grow(len(lowered))
	for _, r := range lowered {
		b.WriteRune(stripMediaAccent(r))
	}
	spaced := strings.ReplaceAll(b.String(), "-", " ")
	raw := strings.Fields(spaced)
	out := raw[:0]
	for _, tok := range raw {
		if trimmed := strings.Trim(tok, ".,;:!?\"'()[]{}«»“”‘’—–…/\\|@#$%^&*+=<>~`"); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

// stripMediaAccent folds a rune to its ASCII base. Only Latin letters carry
// accents in practice; anything else passes through unchanged.
func stripMediaAccent(r rune) rune {
	switch r {
	case 'à', 'á', 'â', 'ã', 'ä', 'å', 'ā', 'ă', 'ą', 'ǎ', 'ȁ', 'ȃ':
		return 'a'
	case 'è', 'é', 'ê', 'ë', 'ē', 'ĕ', 'ė', 'ę', 'ě', 'ȅ', 'ȇ':
		return 'e'
	case 'ì', 'í', 'î', 'ï', 'ĩ', 'ī', 'ĭ', 'į', 'ǐ', 'ȉ', 'ȋ':
		return 'i'
	case 'ò', 'ó', 'ô', 'õ', 'ö', 'ō', 'ŏ', 'ő', 'ǒ', 'ȍ', 'ȏ':
		return 'o'
	case 'ù', 'ú', 'û', 'ü', 'ũ', 'ū', 'ŭ', 'ů', 'ű', 'ǔ', 'ȕ', 'ȗ':
		return 'u'
	case 'ý', 'ÿ', 'ŷ':
		return 'y'
	case 'ñ', 'ń', 'ņ', 'ň':
		return 'n'
	case 'ç', 'ć', 'ĉ', 'ċ', 'č':
		return 'c'
	case 'ś', 'ŝ', 'ş', 'š':
		return 's'
	case 'ź', 'ż', 'ž':
		return 'z'
	case 'ď', 'đ':
		return 'd'
	case 'ğ', 'ĝ', 'ġ', 'ģ':
		return 'g'
	case 'ĥ', 'ħ':
		return 'h'
	case 'ĵ':
		return 'j'
	case 'ķ':
		return 'k'
	case 'ĺ', 'ļ', 'ľ', 'ŀ', 'ł':
		return 'l'
	case 'ŕ', 'ŗ', 'ř':
		return 'r'
	case 'ţ', 'ť', 'ŧ':
		return 't'
	case 'ŵ':
		return 'w'
	case 'æ':
		return 'a'
	case 'œ', 'ø', 'ǿ':
		return 'o'
	case 'ß':
		return 's'
	case 'þ':
		return 't'
	case 'ð':
		return 'd'
	}
	return r
}

// mediaTokensInText reports whether the candidate token sequence appears
// contiguously and in order in the text token sequence. An empty candidate
// never matches, and a scattered mention ("Nano Banana Pro" plus a lone
// "2" elsewhere) never unlocks "nano-banana-2".
func mediaTokensInText(candidate, text []string) bool {
	if len(candidate) == 0 || len(text) < len(candidate) {
		return false
	}
	for i := 0; i+len(candidate) <= len(text); i++ {
		match := true
		for j := range candidate {
			if text[i+j] != candidate[j] {
				match = false
				break
			}
		}
		if match {
			return true
		}
	}
	return false
}

// mediaTokenSlicesEqual reports whether two normalized token slices name the
// same model spelling: same length, same tokens, same order.
func mediaTokenSlicesEqual(a, b []string) bool {
	if len(a) != len(b) || len(a) == 0 {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// checkExplicitModelGate verifies the tool's model argument against the human
// text of this turn. It returns the catalog id when the argument token-matches
// the id or one display name of a catalog model whose token sequence appears
// contiguously and in order in the human text. When kind is non-empty (the
// tool declares tools.MediaKindTool), only entries of that media kind match:
// a video model named for the image tool (or vice versa) fails closed here.
// Pure and local: no filesystem, process, DNS, or network access, so it is
// safe to run before any cost and before the permission flow.
func checkExplicitModelGate(args map[string]any, modelArg, kind string, catalog []MediaModel, humanText string) (string, bool) {
	if strings.TrimSpace(modelArg) == "" {
		return "", false
	}
	raw, ok := args[modelArg].(string)
	if !ok || strings.TrimSpace(raw) == "" {
		return "", false
	}
	argTokens := mediaModelTokens(raw)
	if len(argTokens) == 0 {
		return "", false
	}
	textTokens := mediaModelTokens(humanText)
	for _, entry := range catalog {
		// A tool that declares its media kind only matches same-kind
		// entries. Entries without a kind never match a kinded tool:
		// the real catalog always carries one, so an unkinded entry
		// cannot vouch for the price the tool is about to show.
		if kind != "" && entry.Kind != kind {
			continue
		}
		variants := make([][]string, 0, len(entry.DisplayNames)+1)
		variants = append(variants, mediaModelTokens(entry.ID))
		for _, name := range entry.DisplayNames {
			variants = append(variants, mediaModelTokens(name))
		}
		for _, variant := range variants {
			if len(variant) == 0 {
				continue
			}
			if mediaTokenSlicesEqual(argTokens, variant) && mediaTokensInText(variant, textTokens) {
				return entry.ID, true
			}
		}
	}
	return "", false
}

// mediaCatalogOptions renders the catalog's display names (ids when a model
// has none) for the refusal message, so the agent can cite real options.
// When kind is non-empty only entries of that media kind are cited.
func mediaCatalogOptions(catalog []MediaModel, kind string) string {
	names := make([]string, 0, len(catalog))
	for _, entry := range catalog {
		if kind != "" && entry.Kind != kind {
			continue
		}
		if len(entry.DisplayNames) > 0 {
			names = append(names, entry.DisplayNames[0])
		} else if strings.TrimSpace(entry.ID) != "" {
			names = append(names, entry.ID)
		}
	}
	return strings.Join(names, ", ")
}

// explicitModelRefusal explains the rule to the agent, in Portuguese: name
// the model or no media tool runs, spend nothing, and describe the SVG/code
// fallback with the real options. Model-visible, returned as a plain tool
// error without any network call.
// firstMediaOption returns the first cited option of the kind, or "" when
// the refusal cites nothing: the example in the refusal always names a
// model the refusal itself cites, never one of the other kind.
func firstMediaOption(catalog []MediaModel, kind string) string {
	for _, entry := range catalog {
		if kind != "" && entry.Kind != kind {
			continue
		}
		if len(entry.DisplayNames) > 0 {
			return entry.DisplayNames[0]
		} else if strings.TrimSpace(entry.ID) != "" {
			return entry.ID
		}
	}
	return ""
}

func explicitModelRefusal(toolName, kind string, catalog []MediaModel) string {
	options := mediaCatalogOptions(catalog, kind)
	example := "use o GPT Image 2.6 e gere ..."
	if first := firstMediaOption(catalog, kind); first != "" {
		example = "use o " + first + " e gere ..."
	}
	closing := ""
	if options != "" {
		switch kind {
		case MediaKindVideo:
			closing = " Cite as opções de modelos de vídeo: " + options + ". Ou peça direto com /video."
		case MediaKindImage:
			closing = " Cite as opções de modelos de imagem: " + options + ". Ou peça direto com /imagem."
		default:
			closing = " Cite as opções de modelos de imagem e vídeo: " + options + ". Ou peça direto com /imagem."
		}
	}
	return fmt.Sprintf("A ferramenta %q gera mídia pelo gateway e só roda com pedido explícito: o modelo precisa estar nomeado na mensagem do humano neste turno (por exemplo, %q). Sem o modelo nomeado, nenhum modelo de mídia é chamado e nada é gasto: descreva a imagem em SVG ou código.%s", toolName, example, closing)
}

// spendingApprovalReasonMissingError covers a tool that cannot render its
// own price: approving blind is worse than refusing, so the call fails here.
func spendingApprovalReasonMissingError(toolName string) error {
	return fmt.Errorf("a ferramenta %q não informou o preço e o saldo para aprovação; sem preço e saldo a aprovação não pode ser pedida", toolName)
}

// isBalanceSpendingDecisionTarget reports whether the named tool spends paid
// balance. "Always allow" is never offered for it: the harness re-asks on
// every generation, so offering it would promise what the loop will not
// honor — and a future change honoring it would silently drop the
// always-approve rule.
func isBalanceSpendingDecisionTarget(options Options, toolName string) bool {
	if options.Registry == nil || strings.TrimSpace(toolName) == "" {
		return false
	}
	tool, ok := options.Registry.Get(toolName)
	return ok && tools.IsBalanceSpendingTool(tool)
}

// balanceApprovalRefusal refuses a balance-spending call when nobody can
// approve it (qg exec and other headless modes). Portuguese, local only: the
// price and balance stay unread because nobody could consent to them anyway.
func balanceApprovalRefusal(toolName, model string) string {
	modelBit := ""
	if strings.TrimSpace(model) != "" {
		modelBit = fmt.Sprintf(" (modelo %q)", model)
	}
	return fmt.Sprintf("A ferramenta %q gasta saldo de mídia%s e exige aprovação humana com o preço antes de gerar. Rode no TUI para ver o preço e aprovar; `qg exec` e outros modos sem tela recusam esse gasto.", toolName, modelBit)
}

// appendHumanPrompt folds one more verbatim operator text into the turn's
// human text for the explicit-model gate. Empty fragments add nothing.
func appendHumanPrompt(humanPrompt, text string) string {
	if strings.TrimSpace(text) == "" {
		return humanPrompt
	}
	if strings.TrimSpace(humanPrompt) == "" {
		return text
	}
	return humanPrompt + "\n" + text
}

// spendingReasoner matches a tool that prices balance spending without
// declaring the explicit model argument (a BalanceSpendingTool missing its
// embedded ExplicitModelTool). The registry only ever sees tools.Tool, so the
// embedding alone cannot catch the omission at compile time on that path:
// the loop refuses such a half-declared spender loudly instead of running
// it with no model gate.
type spendingReasoner interface {
	SpendingApprovalReason(ctx context.Context, args map[string]any) (string, error)
}

// mediaModelArgOf returns the model argument the tool declares, or "" when
// the tool does not require an explicitly named model.
func mediaModelArgOf(tool tools.Tool) string {
	if t, ok := tool.(tools.ExplicitModelTool); ok {
		return t.ExplicitModelArg()
	}
	return ""
}

// mediaModelKindOf returns the media kind the tool declares, or "" when the
// tool accepts any (or no) catalog kind. Tools that price one catalog only
// (generate_image, generate_video) declare it via tools.MediaKindTool.
func mediaModelKindOf(tool tools.Tool) string {
	if t, ok := tool.(tools.MediaKindTool); ok {
		return t.MediaKind()
	}
	return ""
}
