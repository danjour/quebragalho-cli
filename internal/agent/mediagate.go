package agent

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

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

// mediaNegations are normalized tokens that negate a model mention standing
// after them in the same clause ("do not" arrives as ["do" "not"], so "not"
// covers it; "don't" keeps its inner apostrophe through the tokenizer).
// "no" is deliberately absent: in pt-BR "gere no seedance" / "faz no gpt
// image" is the everyday affirmative phrasing (preposition "em" + article),
// and blocking it would break normal use. An English "no minimax" is rare,
// and the price approval that follows the gate still guards the spend.
// Exclusions that affirm instead of refusing also live here: "exceto",
// "except" (including the "anything but" / "everything but" collocation,
// rewritten to "except" below), "menos" and "salvo".
var mediaNegations = map[string]bool{
	"nao": true, "nem": true, "nunca": true, "evite": true, "sem": true,
	"exceto": true, "except": true, "menos": true, "salvo": true,
	"don't": true, "not": true, "without": true, "never": true, "avoid": true,
}

// mediaAnythingBut rewrites the English "anything but X" / "everything but
// X" collocation to "anything except X" before clause splitting, so the
// "but" is read as the exclusion it is instead of a clause barrier.
var mediaAnythingBut = regexp.MustCompile(`(?i)\b(anything|everything)\s+but\b`)

// splitMediaSentences splits human text on sentence-ending punctuation
// (. ! ? ;) only when the mark is followed by whitespace or the end of the
// text, so versions and decimals ("2.6", "v2.5") never split a sentence
// while "não. use o X" still ends one.
func splitMediaSentences(s string) []string {
	var sentences []string
	start := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '.' && c != '!' && c != '?' && c != ';' {
			continue
		}
		if i+1 < len(s) && s[i+1] != ' ' && s[i+1] != '\t' && s[i+1] != '\n' && s[i+1] != '\r' {
			continue
		}
		sentences = append(sentences, s[start:i+1])
		start = i + 1
	}
	sentences = append(sentences, s[start:])
	return sentences
}

// isMediaWordRune reports whether r can sit inside a word for clause
// splitting: letters and digits bind, everything else bounds.
func isMediaWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// normalizeMediaWord folds a raw word the way the matcher normalizes
// tokens: lowercase with accents stripped.
func normalizeMediaWord(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range strings.ToLower(s) {
		b.WriteRune(stripMediaAccent(r))
	}
	return b.String()
}

// splitOnMediaWord cuts s on standalone occurrences of a normalized word:
// letter/digit runs bound the match, so "mascar" never splits on "mas".
// The delimiter itself is dropped; the matcher re-tokenizes the pieces.
func splitOnMediaWord(s, word string) []string {
	var parts []string
	start, i := 0, 0
	for i < len(s) {
		r, size := utf8.DecodeRuneInString(s[i:])
		if !isMediaWordRune(r) {
			i += size
			continue
		}
		j := i
		for j < len(s) {
			r2, sz := utf8.DecodeRuneInString(s[j:])
			if !isMediaWordRune(r2) {
				break
			}
			j += sz
		}
		if normalizeMediaWord(s[i:j]) == word {
			parts = append(parts, s[start:i])
			start = j
		}
		i = j
	}
	parts = append(parts, s[start:])
	return parts
}

// splitMediaClauses splits human text into negation scopes: sentences,
// then commas, then "mas"/"but" as standalone words. A negation only
// reaches a mention standing after it in the same clause — "nunca use
// minimax, use seedance-2.5" refuses minimax but frees seedance, while
// "não quero usar o gpt image 2" refuses with no clause left to affirm.
func splitMediaClauses(s string) []string {
	s = mediaAnythingBut.ReplaceAllString(s, "$1 except")
	var clauses []string
	for _, sentence := range splitMediaSentences(s) {
		for _, comma := range strings.Split(sentence, ",") {
			for _, mas := range splitOnMediaWord(comma, "mas") {
				clauses = append(clauses, splitOnMediaWord(mas, "but")...)
			}
		}
	}
	return clauses
}

// mediaClauseTokens tokenizes each clause of the human text with the same
// normalization as the matcher, preserving clause boundaries for the
// negation scan.
func mediaClauseTokens(humanText string) [][]string {
	raw := splitMediaClauses(humanText)
	clauses := make([][]string, 0, len(raw))
	for _, clause := range raw {
		if tokens := mediaModelTokens(clause); len(tokens) > 0 {
			clauses = append(clauses, tokens)
		}
	}
	return clauses
}

// mediaVariantAffirmed reports whether the candidate token sequence appears
// contiguously and in order in some clause with at least one affirmative
// (non-negated) occurrence. An empty candidate never matches, a scattered
// mention ("Nano Banana Pro" plus a lone "2" elsewhere) never unlocks
// "nano-banana-2", and a mention whose every occurrence is negated
// ("não use o gpt image 2") fails closed.
func mediaVariantAffirmed(candidate []string, clauses [][]string) bool {
	if len(candidate) == 0 {
		return false
	}
	for _, text := range clauses {
		if len(text) < len(candidate) {
			continue
		}
		for i := 0; i+len(candidate) <= len(text); i++ {
			match := true
			for j := range candidate {
				if text[i+j] != candidate[j] {
					match = false
					break
				}
			}
			if match && !mediaNegatedBefore(text, i) {
				return true
			}
		}
	}
	return false
}

// mediaNegatedBefore reports whether a negation word stands anywhere before
// position i in the same clause. "sem" followed by "dúvida" or "falta"
// ("sem dúvida", "sem falta") affirms instead of refusing, so that pair is
// skipped — but the scan continues, and an earlier real negation still
// counts. Negation after the mention ("gpt image 2 não") is out of scope:
// only what precedes the mention in its clause counts, and the price
// approval that follows the gate remains the spending guard.
func mediaNegatedBefore(text []string, i int) bool {
	for k := i - 1; k >= 0; k-- {
		tok := text[k]
		if tok == "sem" && k+1 < len(text) && (text[k+1] == "duvida" || text[k+1] == "falta") {
			continue
		}
		if mediaNegations[tok] {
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
// contiguously and in order in the human text with at least one affirmative
// (non-negated) occurrence: a mention preceded in the same clause by a
// negation ("não use o gpt image 2") does not count, while an affirmation
// elsewhere ("use o gpt image 2, não o 2.5") still unlocks. A negation
// never crosses a clause boundary — comma included by decision ("não, gpt
// image 2" is the everyday affirmative answer in pt-BR, e.g. to ask_user;
// the price approval after the gate guards the spend). When kind is
// non-empty (the tool declares tools.MediaKindTool), only entries of that
// media kind match: a video model named for the image tool (or vice versa)
// fails closed here. Pure and local: no filesystem, process, DNS, or
// network access, so it is safe to run before any cost and before the
// permission flow.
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
	textClauses := mediaClauseTokens(humanText)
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
			if mediaTokenSlicesEqual(argTokens, variant) && mediaVariantAffirmed(variant, textClauses) {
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
