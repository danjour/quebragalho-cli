package tools

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"

	"github.com/quebragalho-dev/quebragalho-cli/internal/imageinput"
	"github.com/quebragalho-dev/quebragalho-cli/internal/mediagen"
	"github.com/quebragalho-dev/quebragalho-cli/internal/pathjail"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

// GenerateImageTool spends paid balance to generate one image through the QG
// gateway and saves it inside the workspace. It implements both media-gate
// interfaces: the loop only runs it when the human named the model in this
// turn's own typed text (ExplicitModelArg), and it always asks for human
// approval with model, price, and balance before spending (BalanceSpendingTool).
// The constructor takes the workspace the file lands in; Run never leaves it
// (pathjail) and never overwrites an existing file (numeric suffix instead).
type GenerateImageTool struct {
	account       *qgaccount.Client
	media         *mediagen.Client
	workspaceRoot string
	// quotes holds approved prices keyed by canonical arguments; Run
	// consumes them once so the executed price matches the approved one.
	quotes mediaQuotes
}

// NewGenerateImageTool builds the media tool for one workspace. A nil account
// keeps the value usable as a placeholder: every spending path refuses in
// Portuguese instead of touching the network.
func NewGenerateImageTool(account *qgaccount.Client, workspaceRoot string) *GenerateImageTool {
	var media *mediagen.Client
	if account != nil {
		media = mediagen.NewClient(account)
	}
	return &GenerateImageTool{account: account, media: media, workspaceRoot: strings.TrimSpace(workspaceRoot)}
}

func (t *GenerateImageTool) Name() string { return GenerateImageToolName }

func (t *GenerateImageTool) Description() string {
	return "Generate an image with a QG image model, saved inside the workspace. " +
		"Call ONLY when the human explicitly named an image model in this turn's message; " +
		"pass that exact model id or display name as `model`. " +
		"If the human did not name a model, do NOT call this tool: draw what you can yourself " +
		"(for example SVG or code) and tell them the available image models and how to request one " +
		"— naming the model (for example \"use o GPT Image 2.6 ...\") or /imagem."
}

func (t *GenerateImageTool) Parameters() Schema {
	return Schema{
		Type: "object",
		Properties: map[string]PropertySchema{
			"model":  {Type: "string", Description: "Image model id or display name, exactly as the human named it."},
			"prompt": {Type: "string", Description: "What to draw, in any language."},
			"resolution": {
				Type:        "string",
				Description: "Generation resolution. Only resolutions with a published price for the model are accepted.",
				Default:     mediagen.DefaultResolution,
			},
		},
		Required: []string{"model", "prompt"},
	}
}

func (t *GenerateImageTool) Safety() Safety {
	return Safety{
		SideEffect: SideEffectWrite,
		Permission: PermissionPrompt,
		Reason:     "Gera uma imagem com modelo de mídia e gasta saldo pago. Sempre pede aprovação com modelo, preço e saldo.",
	}
}

// ExplicitModelArg implements tools.ExplicitModelTool: the gate matches this
// argument against the catalog id or display name named by the human.
func (t *GenerateImageTool) ExplicitModelArg() string { return "model" }

// MediaKind implements tools.MediaKindTool: the gate only accepts image
// catalog entries for this tool and only cites image options on refusal.
func (t *GenerateImageTool) MediaKind() string { return MediaKindImage }

// SpendingApprovalReason implements tools.BalanceSpendingTool: it quotes the
// generation against the live catalog and the paid wallet and returns the
// Portuguese approval text. The argument already carries the canonical catalog
// id (the gate rewrites it before approval), but a display-name spelling is
// still resolved defensively. It never spends: approval comes after it returns.
func (t *GenerateImageTool) SpendingApprovalReason(ctx context.Context, args map[string]any) (string, error) {
	entry, resolution, err := t.quotedEstimateInput(ctx, args)
	if err != nil {
		return "", err
	}
	balance, err := t.account.Balance(ctx)
	if err != nil {
		return "", fmt.Errorf("não foi possível consultar o saldo: %v", err)
	}
	estimate, err := mediagen.EstimateGenerate(entry, resolution, balance)
	if err != nil {
		return "", err
	}
	t.quotes.store(imageQuoteKey(entry.ID, resolution), estimate.PriceBRL)
	return estimate.ApprovalText()
}

// quotedEstimateInput resolves the tool arguments to a catalog image-model
// entry plus the requested resolution (default 1K). Anything unknowable —
// missing model, model outside the image catalog, unknown resolution — is a
// Portuguese error, never a generation.
func (t *GenerateImageTool) quotedEstimateInput(ctx context.Context, args map[string]any) (qgaccount.ModelInfo, string, error) {
	if t.account == nil {
		return qgaccount.ModelInfo{}, "", fmt.Errorf("geração de imagem indisponível: sem conta do QG")
	}
	modelID, _ := args["model"].(string)
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return qgaccount.ModelInfo{}, "", fmt.Errorf("geração de imagem: informe o modelo (ex.: nano-banana-2)")
	}
	resolution, _ := args["resolution"].(string)
	if strings.TrimSpace(resolution) == "" {
		resolution = mediagen.DefaultResolution
	}
	models, err := t.account.Models(ctx)
	if err != nil {
		return qgaccount.ModelInfo{}, "", fmt.Errorf("não foi possível consultar os modelos de imagem: %v", err)
	}
	for _, entry := range qgaccount.ImageModels(models) {
		if entry.ID == modelID {
			return entry, strings.TrimSpace(resolution), nil
		}
	}
	for _, entry := range qgaccount.ImageModels(models) {
		if entry.DisplayName != nil && strings.EqualFold(strings.TrimSpace(*entry.DisplayName), modelID) {
			return entry, strings.TrimSpace(resolution), nil
		}
	}
	return qgaccount.ModelInfo{}, "", fmt.Errorf("o modelo %q não é um modelo de imagem publicado (%s). Sem modelo publicado, o qg não gera", modelID, imageModelOptions(models))
}

// imageQuoteKey binds a quote to its canonical arguments: resolved model
// id and resolution (already defaulted).
func imageQuoteKey(modelID, resolution string) string {
	return mediaQuoteKey(modelID, resolution)
}

// imageModelOptions renders the catalog's image display names (ids when a
// model has none) for errors, so the agent can cite real options.
func imageModelOptions(models []qgaccount.ModelInfo) string {
	names := make([]string, 0, len(models))
	for _, entry := range qgaccount.ImageModels(models) {
		if entry.DisplayName != nil && strings.TrimSpace(*entry.DisplayName) != "" {
			names = append(names, strings.TrimSpace(*entry.DisplayName))
		} else if strings.TrimSpace(entry.ID) != "" {
			names = append(names, strings.TrimSpace(entry.ID))
		}
	}
	return strings.Join(names, ", ")
}

// Run generates one image, saves it under qg-media/ in the workspace, and
// reports the saved path, the model, and the quoted cost in Result Meta. The
// output stays short English for the model; the Portuguese price already went
// through the approval prompt.
func (t *GenerateImageTool) Run(ctx context.Context, args map[string]any) Result {
	fail := func(err error) Result {
		return Result{Status: StatusError, Output: "Error: " + err.Error()}
	}
	// failGateway reports failures at or after the generation call, when the
	// gateway may already have charged. The English instruction is for the
	// model: never retry a spent-or-uncertain generation on its own — ask
	// the user first (the next attempt asks for approval again anyway).
	failGateway := func(err error) Result {
		return Result{Status: StatusError, Output: "Error: " + err.Error() + " Do not retry this generation without asking the user first."}
	}
	if t.account == nil || t.media == nil {
		return fail(fmt.Errorf("geração de imagem indisponível: sem conta do QG"))
	}
	if strings.TrimSpace(t.workspaceRoot) == "" {
		return fail(fmt.Errorf("geração de imagem: pasta de trabalho indisponível"))
	}
	prompt, _ := args["prompt"].(string)
	if strings.TrimSpace(prompt) == "" {
		return fail(fmt.Errorf("geração de imagem: descreva a imagem"))
	}
	entry, resolution, err := t.quotedEstimateInput(ctx, args)
	if err != nil {
		return fail(err)
	}
	modelID := entry.ID
	balance, err := t.account.Balance(ctx)
	if err != nil {
		return fail(fmt.Errorf("não foi possível consultar o saldo: %v", err))
	}
	estimate, err := mediagen.EstimateGenerate(entry, resolution, balance)
	if err != nil {
		return fail(err)
	}
	// The spend the human approved is the spend that runs: consume the
	// quote stored by SpendingApprovalReason and refuse when it is
	// missing or the recalculated price grew past it. Nothing is generated
	// on this path, so the refusal is a plain error, not a gateway one.
	approved, ok := t.quotes.consume(imageQuoteKey(modelID, resolution))
	if !ok || quotePriceHigher(estimate.PriceBRL, approved) {
		return fail(fmt.Errorf("o preço mudou desde a aprovação; peça de novo"))
	}
	file, err := t.media.GenerateImage(ctx, modelID, prompt, resolution)
	if err != nil {
		return failGateway(err)
	}
	relPath, absPath, err := t.saveGeneration(file.Data, file.Extension, prompt)
	if err != nil {
		return failGateway(fmt.Errorf("a imagem foi gerada e cobrada, mas não foi salva: %v", err))
	}
	displayName := modelID
	if entry.DisplayName != nil && strings.TrimSpace(*entry.DisplayName) != "" {
		displayName = strings.TrimSpace(*entry.DisplayName)
	}
	saved := fmt.Sprintf("Saved generated image to %s (model %s, %s).", relPath, modelID, estimate.PriceBRL)
	// The model only sees the image when it fits the same cap as attached
	// files: oversized generations stay saved and reported, but travel
	// without bytes.
	image, err := imageinput.LoadFile(absPath, "")
	if err != nil {
		if oversized, statErr := isOversizedImage(absPath); statErr == nil && oversized {
			return Result{
				Status:       StatusOK,
				Output:       saved + " The image is too large for me to see.",
				ChangedFiles: []string{absPath},
				Meta: map[string]string{
					MediaPathMetaKey:    relPath,
					MediaModelMetaKey:   displayName,
					MediaCostBRLMetaKey: estimate.PriceBRL,
				},
			}
		}
		return failGateway(fmt.Errorf("a imagem foi gerada e cobrada, mas não foi salva de forma legível: %v", err))
	}
	return Result{
		Status:       StatusOK,
		Output:       saved,
		Images:       []qgruntime.ImageBlock{image},
		ChangedFiles: []string{absPath},
		Meta: map[string]string{
			MediaPathMetaKey:    relPath,
			MediaModelMetaKey:   displayName,
			MediaCostBRLMetaKey: estimate.PriceBRL,
		},
	}
}

// saveGeneration stores the bytes under qg-media/<date>-<prompt-slug>.<ext>
// inside the workspace through pathjail: never outside the root, never
// through a link, never overwriting — an existing name gains a -2, -3 suffix.
// It returns the workspace-relative path (for Meta) and the absolute path
// (for ChangedFiles).
func (t *GenerateImageTool) saveGeneration(data []byte, extension, prompt string) (string, string, error) {
	if len(data) == 0 {
		return "", "", fmt.Errorf("geração de imagem: o gateway devolveu a imagem vazia")
	}
	root, err := os.OpenRoot(t.workspaceRoot)
	if err != nil {
		return "", "", fmt.Errorf("geração de imagem: não foi possível abrir a pasta de trabalho: %v", err)
	}
	defer func() { _ = root.Close() }()
	stem := time.Now().Format("2006-01-02") + "-" + MediaFileSlug(prompt)
	for attempt := 0; attempt < 100; attempt++ {
		name := stem + extension
		if attempt > 0 {
			name = fmt.Sprintf("%s-%d%s", stem, attempt+1, extension)
		}
		rel := filepath.Join("qg-media", name)
		file, cleaned, err := pathjail.CreateFileExclusive(root, rel)
		if err != nil {
			// Nome ocupado: tenta o próximo sufixo. Qualquer outro erro
			// (fora da raiz, link no caminho) aborta na hora.
			if errors.Is(err, fs.ErrExist) {
				continue
			}
			return "", "", fmt.Errorf("geração de imagem: não foi possível reservar o arquivo: %v", err)
		}
		if _, err := file.Write(data); err != nil {
			_ = file.Close()
			_ = os.Remove(filepath.Join(t.workspaceRoot, cleaned))
			return "", "", fmt.Errorf("geração de imagem: falha ao salvar o arquivo: %v", err)
		}
		if err := file.Close(); err != nil {
			_ = os.Remove(filepath.Join(t.workspaceRoot, cleaned))
			return "", "", fmt.Errorf("geração de imagem: falha ao salvar o arquivo: %v", err)
		}
		return cleaned, filepath.Join(t.workspaceRoot, cleaned), nil
	}
	// Unreachable in practice (100 attempts), but fail closed, never overwrite.
	return "", "", fmt.Errorf("geração de imagem: não há nome livre em qg-media para salvar")
}

// MediaFileSlug shortens the prompt to a filename stem: lowercase words of
// letters and digits joined by hyphens, capped at six words. Anything else
// becomes a separator; an empty result falls back to "imagem". Shared with
// the video tracker (mediajobs), so image and video files stem alike.
func MediaFileSlug(prompt string) string {
	words := make([]string, 0, 6)
	for _, field := range strings.Fields(strings.ToLower(prompt)) {
		var b strings.Builder
		for _, r := range field {
			if unicode.IsLetter(r) || unicode.IsDigit(r) {
				b.WriteRune(r)
			}
		}
		if s := b.String(); s != "" {
			words = append(words, s)
		}
		if len(words) >= 6 {
			break
		}
	}
	slug := strings.Join(words, "-")
	if runes := []rune(slug); len(runes) > 50 {
		// Corte em fronteira de runa: fatiar por bytes poderia partir um
		// caractere multibyte no meio e gerar um nome UTF-8 inválido.
		slug = strings.Trim(string(runes[:50]), "-")
	}
	if slug == "" {
		return "imagem"
	}
	return slug
}

// isOversizedImage reports whether the saved file exceeds what the model
// can see (the same cap view_image enforces on attachments).
func isOversizedImage(absPath string) (bool, error) {
	info, err := os.Stat(absPath)
	if err != nil {
		return false, err
	}
	return info.Size() > imageinput.MaxImageBytes, nil
}
