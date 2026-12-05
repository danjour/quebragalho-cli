package tools

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/imageinput"
	"github.com/quebragalho-dev/quebragalho-cli/internal/mediagen"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
)

// videoTrackCancelTimeout bounds the best-effort CancelVideo after a
// TrackVideo failure: the job already exists on the gateway, so the window
// is short, but the turn context is not used — it may already be canceled.
const videoTrackCancelTimeout = 10 * time.Second

// VideoJobTracker receives a gateway video job the generate_video tool just
// created and follows it to completion outside the agent turn (progress,
// download into qg-media/, user notice). It lives in tools — not in
// internal/mediajobs — so the tool does not depend on the TUI tracker: the
// tracker is injected at construction (nil in ACP and exec, in which case
// the tool refuses before spending anything).
type VideoJobTracker interface {
	TrackVideo(jobID, model, display, prompt string, seconds int, resolution, costBRL string) error
}

// GenerateVideoTool spends paid balance to start one video generation through
// the QG gateway and hands the job to a VideoJobTracker, returning at once:
// the agent turn ends while the video renders, and the tracker tells the
// user when the MP4 is saved. It implements both media-gate interfaces: the
// loop only runs it when the human named the model in this turn's own typed
// text (ExplicitModelArg), and it always asks for human approval with model,
// duration, resolution, price, and balance before spending
// (BalanceSpendingTool).
type GenerateVideoTool struct {
	account       *qgaccount.Client
	media         *mediagen.Client
	workspaceRoot string
	tracker       VideoJobTracker
	// quotes holds approved prices keyed by canonical arguments; Run
	// consumes them once so the executed price matches the approved one.
	quotes mediaQuotes
}

// NewGenerateVideoTool builds the video tool for one workspace. The tracker
// follows the job after creation; nil means no one can follow it (ACP, exec,
// or the TUI before its tracker exists), so every spending path refuses in
// Portuguese instead of starting an unwatched job.
func NewGenerateVideoTool(account *qgaccount.Client, workspaceRoot string, tracker VideoJobTracker) *GenerateVideoTool {
	var media *mediagen.Client
	if account != nil {
		media = mediagen.NewClient(account)
	}
	return &GenerateVideoTool{account: account, media: media, workspaceRoot: strings.TrimSpace(workspaceRoot), tracker: tracker}
}

func (t *GenerateVideoTool) Name() string { return GenerateVideoToolName }

func (t *GenerateVideoTool) Description() string {
	return "Generate a video with a QG video model and track it to completion. Call ONLY when the human explicitly named a video model in this turn's message; " +
		"pass that exact model id or display name as `model`. " +
		"`seconds` is required: if the human did not give a duration, use the smallest the model accepts (for example 6 for minimax-h3, 5 for seedance-2.5). " +
		"When the human asks to animate or start from an image (for example, an image generated under qg-media/), pass its workspace-relative path as `first_frame`. " +
		"If the human did not name a model, do NOT call this tool."
}

func (t *GenerateVideoTool) Parameters() Schema {
	return Schema{
		Type: "object",
		Properties: map[string]PropertySchema{
			"model":  {Type: "string", Description: "Video model id or display name, exactly as the human named it."},
			"prompt": {Type: "string", Description: "Scene and motion to generate, in any language."},
			"seconds": {
				Type:        "integer",
				Description: "Duration in whole seconds. Required: when the human gives none, use the smallest the model accepts (for example 6 for minimax-h3, 5 for seedance-2.5).",
			},
			"resolution": {
				Type:        "string",
				Description: "Generation resolution. Defaults to the cheapest resolution with a published price for the model; only resolutions with a published price are accepted.",
			},
			"aspect_ratio": {
				Type:        "string",
				Description: "Optional aspect ratio: 16:9, 9:16, or 1:1. Omitted when empty.",
				Enum:        []string{"16:9", "9:16", "1:1"},
			},
			"first_frame": {
				Type:        "string",
				Description: "Optional still image inside the workspace to use as the video's first frame. Set it when the human asks to animate or start from an image (for example, an image generated under qg-media/). Path relative to the workspace; PNG, JPEG, or WebP up to 10 MiB; symlinks are refused.",
			},
		},
		Required: []string{"model", "prompt", "seconds"},
	}
}

func (t *GenerateVideoTool) Safety() Safety {
	return Safety{
		SideEffect: SideEffectWrite,
		Permission: PermissionPrompt,
		Reason:     "Gera um vídeo com modelo de mídia e gasta saldo pago. Sempre pede aprovação com modelo, duração, resolução, preço e saldo.",
	}
}

// ExplicitModelArg implements tools.ExplicitModelTool: the gate matches this
// argument against the catalog id or display name named by the human.
func (t *GenerateVideoTool) ExplicitModelArg() string { return "model" }

// MediaKind implements tools.MediaKindTool: the gate only accepts video
// catalog entries for this tool and only cites video options on refusal.
func (t *GenerateVideoTool) MediaKind() string { return MediaKindVideo }

// SpendingApprovalReason implements tools.BalanceSpendingTool: it quotes the
// generation against the live video catalog and the paid wallet and returns
// the Portuguese approval text with model, duration, resolution, price, and
// balance. Without a tracker nobody could follow the job, so it refuses
// before any approval or network use. It never spends: approval comes after
// it returns.
func (t *GenerateVideoTool) SpendingApprovalReason(ctx context.Context, args map[string]any) (string, error) {
	if t.tracker == nil {
		return "", fmt.Errorf("geração de vídeo só funciona no terminal do qg (precisa acompanhar o progresso). Use o qg no terminal ou /video")
	}
	// The frame is read before any network: an unreadable frame refuses
	// before the catalog, the balance, or any spend is touched.
	framePath, _, frameHash, err := t.resolveFirstFrame(args)
	if err != nil {
		return "", err
	}
	entry, _, resolution, seconds, err := t.resolveVideoInput(ctx, args)
	if err != nil {
		return "", err
	}
	balance, err := t.account.Balance(ctx)
	if err != nil {
		return "", fmt.Errorf("não foi possível consultar o saldo: %v", err)
	}
	estimate, err := mediagen.EstimateVideo(entry, resolution, seconds, balance)
	if err != nil {
		return "", err
	}
	t.quotes.store(videoQuoteKey(entry.ID, seconds, resolution, videoQuoteAspect(args), framePath, frameHash), estimate.PriceBRL)
	approval, err := estimate.ApprovalText()
	if err != nil {
		return "", err
	}
	if framePath != "" {
		approval += "\nquadro inicial: " + framePath
	}
	return approval, nil
}

// quotedVideoInput resolves the tool arguments against the video catalog:
// model by id (or display name), resolution defaulting to the cheapest with
// a published price, aspect ratio limited to the documented shapes, seconds
// as a positive whole number. Anything unknowable is a Portuguese error —
// never a generation.
func (t *GenerateVideoTool) resolveVideoInput(ctx context.Context, args map[string]any) (qgaccount.ModelInfo, string, string, int, error) {
	if t.account == nil {
		return qgaccount.ModelInfo{}, "", "", 0, fmt.Errorf("geração de vídeo indisponível: sem conta do QG")
	}
	modelID, _ := args["model"].(string)
	modelID = strings.TrimSpace(modelID)
	if modelID == "" {
		return qgaccount.ModelInfo{}, "", "", 0, fmt.Errorf("geração de vídeo: informe o modelo (ex.: minimax-h3)")
	}
	prompt, _ := args["prompt"].(string)
	if strings.TrimSpace(prompt) == "" {
		return qgaccount.ModelInfo{}, "", "", 0, fmt.Errorf("geração de vídeo: descreva a cena")
	}
	aspectRatio, _ := args["aspect_ratio"].(string)
	aspectRatio = strings.TrimSpace(aspectRatio)
	if aspectRatio != "" && aspectRatio != "16:9" && aspectRatio != "9:16" && aspectRatio != "1:1" {
		return qgaccount.ModelInfo{}, "", "", 0, fmt.Errorf("geração de vídeo: proporção inválida %q (use 16:9, 9:16 ou 1:1)", aspectRatio)
	}
	seconds, ok := parseVideoSeconds(args["seconds"])
	if !ok {
		return qgaccount.ModelInfo{}, "", "", 0, fmt.Errorf("geração de vídeo: duração inválida, informe os segundos (ex.: 6)")
	}
	models, err := t.account.Models(ctx)
	if err != nil {
		return qgaccount.ModelInfo{}, "", "", 0, fmt.Errorf("não foi possível consultar os modelos de vídeo: %v", err)
	}
	entry, found := matchVideoModel(models, modelID)
	if !found {
		return qgaccount.ModelInfo{}, "", "", 0, fmt.Errorf("o modelo %s não é um modelo de vídeo publicado (%s). Sem modelo publicado, o qg não gera", modelID, videoModelOptions(models))
	}
	resolution, _ := args["resolution"].(string)
	resolution = strings.TrimSpace(resolution)
	if resolution == "" {
		resolution = cheapestVideoResolution(entry)
		if resolution == "" {
			return qgaccount.ModelInfo{}, "", "", 0, fmt.Errorf("o modelo %s não tem preço publicado para vídeo. Sem preço, o qg não gera", modelLabel(entry))
		}
	}
	return entry, entry.ID, resolution, seconds, nil
}

// Run starts one video generation and registers the gateway job with the
// tracker, then returns at once: the turn ends while the video renders. The
// tracker tells the user when the MP4 lands in qg-media/. CreateVideo runs
// exactly once — the gateway may already have charged on failure, so a repeat
// needs a fresh human decision, never an automatic retry.
func (t *GenerateVideoTool) Run(ctx context.Context, args map[string]any) Result {
	fail := func(err error) Result {
		return Result{Status: StatusError, Output: "Error: " + err.Error()}
	}
	// failGateway reports failures at or after the creation call, when the
	// gateway may already have reserved the balance. The English instruction
	// is for the model: never retry a spent-or-uncertain generation on its
	// own — ask the user first (the next attempt asks for approval again).
	failGateway := func(err error) Result {
		return Result{Status: StatusError, Output: "Error: " + joinNoRetry(err.Error())}
	}
	if t.tracker == nil {
		return fail(fmt.Errorf("geração de vídeo só funciona no terminal do qg (precisa acompanhar o progresso). Use o qg no terminal ou /video"))
	}
	if t.account == nil || t.media == nil {
		return fail(fmt.Errorf("geração de vídeo indisponível: sem conta do QG"))
	}
	if strings.TrimSpace(t.workspaceRoot) == "" {
		return fail(fmt.Errorf("geração de vídeo: pasta de trabalho indisponível"))
	}
	framePath, frameURI, frameHash, err := t.resolveFirstFrame(args)
	if err != nil {
		return fail(err)
	}
	entry, modelID, resolution, seconds, err := t.resolveVideoInput(ctx, args)
	if err != nil {
		return fail(err)
	}
	prompt, _ := args["prompt"].(string)
	aspectRatio, _ := args["aspect_ratio"].(string)
	balance, err := t.account.Balance(ctx)
	if err != nil {
		return fail(fmt.Errorf("não foi possível consultar o saldo: %v", err))
	}
	estimate, err := mediagen.EstimateVideo(entry, resolution, seconds, balance)
	if err != nil {
		return fail(err)
	}
	// The spend the human approved is the spend that runs: consume the
	// quote stored by SpendingApprovalReason and refuse when it is
	// missing or the recalculated price grew past it. Nothing is created
	// on this path, so the refusal is a plain error, not a gateway one.
	approved, ok := t.quotes.consume(videoQuoteKey(modelID, seconds, resolution, videoQuoteAspect(args), framePath, frameHash))
	if !ok || quotePriceHigher(estimate.PriceBRL, approved) {
		return fail(fmt.Errorf("o preço mudou desde a aprovação; peça de novo"))
	}
	job, err := t.media.CreateVideo(ctx, mediagen.VideoRequest{
		Model:          modelID,
		Prompt:         strings.TrimSpace(prompt),
		Seconds:        seconds,
		Resolution:     resolution,
		AspectRatio:    strings.TrimSpace(aspectRatio),
		InputReference: frameURI,
	})
	if err != nil {
		return failGateway(err)
	}
	displayName := modelID
	if entry.DisplayName != nil && strings.TrimSpace(*entry.DisplayName) != "" {
		displayName = strings.TrimSpace(*entry.DisplayName)
	}
	if err := t.tracker.TrackVideo(job.ID, modelID, displayName, strings.TrimSpace(prompt), seconds, resolution, estimate.PriceBRL); err != nil {
		// O job já existe no gateway e seria cobrado sem ninguém para
		// acompanhar: tenta devolver a reserva com um contexto próprio e
		// curto — o do turno pode já estar cancelado. A mensagem diz se a
		// reserva voltou ou se o vídeo pode ser cobrado, sempre com o job
		// id para conferência no gateway.
		cancelCtx, cancel := context.WithTimeout(context.Background(), videoTrackCancelTimeout)
		cancelErr := t.media.CancelVideo(cancelCtx, job.ID)
		cancel()
		if cancelErr != nil {
			return failGateway(fmt.Errorf("o vídeo foi criado (job %s), mas não entrou no acompanhamento (%v) e a reserva pode não ter sido devolvida (%v). O vídeo pode ser cobrado — confira o job %s no gateway antes de gerar de novo", job.ID, err, cancelErr, job.ID))
		}
		return failGateway(fmt.Errorf("o vídeo foi criado (job %s), mas não entrou no acompanhamento (%v); a reserva foi devolvida (job cancelado, sem cobrança). Peça de novo se ainda quiser o vídeo", job.ID, err))
	}
	return Result{
		Status: StatusOK,
		Output: fmt.Sprintf("Video generation started: job %s (model %s, %ds, %s, %s). I will tell you when it is done and save it under qg-media/. Do not call generate_video again for this request.",
			job.ID, modelID, seconds, resolution, estimate.PriceBRL),
		Meta: map[string]string{
			MediaModelMetaKey:   displayName,
			MediaCostBRLMetaKey: estimate.PriceBRL,
		},
	}
}

// matchVideoModel finds a catalog video model by id, falling back to a
// case-insensitive display-name match.
func matchVideoModel(models []qgaccount.ModelInfo, idOrName string) (qgaccount.ModelInfo, bool) {
	for _, entry := range qgaccount.VideoModels(models) {
		if entry.ID == idOrName {
			return entry, true
		}
	}
	for _, entry := range qgaccount.VideoModels(models) {
		if entry.DisplayName != nil && strings.EqualFold(strings.TrimSpace(*entry.DisplayName), idOrName) {
			return entry, true
		}
	}
	return qgaccount.ModelInfo{}, false
}

// videoModelOptions renders the catalog's video display names (ids when a
// model has none) for errors, so the agent can cite real options.
func videoModelOptions(models []qgaccount.ModelInfo) string {
	names := make([]string, 0, len(models))
	for _, entry := range qgaccount.VideoModels(models) {
		if entry.DisplayName != nil && strings.TrimSpace(*entry.DisplayName) != "" {
			names = append(names, strings.TrimSpace(*entry.DisplayName))
		} else if strings.TrimSpace(entry.ID) != "" {
			names = append(names, strings.TrimSpace(entry.ID))
		}
	}
	return strings.Join(names, ", ")
}

// modelLabel renders a catalog model for messages: the display name when the
// catalog gives one, the id otherwise.
func modelLabel(entry qgaccount.ModelInfo) string {
	if entry.DisplayName != nil && strings.TrimSpace(*entry.DisplayName) != "" {
		return strings.TrimSpace(*entry.DisplayName)
	}
	return entry.ID
}

// cheapestVideoResolution returns the resolution with the lowest published
// per-second price in reais, or "" when the catalog publishes none.
func cheapestVideoResolution(entry qgaccount.ModelInfo) string {
	best := ""
	var bestPrice *big.Rat
	for _, row := range entry.VideoPricingBRL {
		resolution := strings.TrimSpace(row.Resolution)
		if resolution == "" {
			continue
		}
		price, ok := new(big.Rat).SetString(strings.TrimSpace(row.PricePerSecond))
		if !ok || price.Sign() <= 0 {
			continue
		}
		if bestPrice == nil || price.Cmp(bestPrice) < 0 {
			bestPrice = price
			best = resolution
		}
	}
	return best
}

// videoQuoteAspect reads the aspect ratio the way resolveVideoInput
// validates it, so the approval and the run key the same quote.
func videoQuoteAspect(args map[string]any) string {
	aspect, _ := args["aspect_ratio"].(string)
	return strings.TrimSpace(aspect)
}

// videoQuoteKey binds a quote to its canonical arguments: resolved model
// id, seconds, resolution (already defaulted), aspect ratio, and the first
// frame (path plus sha256 of the bytes read). A frame edited between the
// approval and the run changes the hash, so no stored quote matches and
// the run refuses like a risen price.
func videoQuoteKey(modelID string, seconds int, resolution, aspect, framePath, frameHash string) string {
	return mediaQuoteKey(modelID, strconv.Itoa(seconds), resolution, aspect, framePath, frameHash)
}

// resolveFirstFrame reads the optional first_frame argument: a still image
// inside the workspace used as the video's first frame. It returns the
// canonical relative path, the data URI for the gateway, and the sha256
// of the bytes read (which binds the approval to these exact bytes).
// Empty when the argument is absent. Reading happens before any network:
// an unreadable frame refuses before the catalog, the balance, or any
// spend is touched.
func (t *GenerateVideoTool) resolveFirstFrame(args map[string]any) (relPath, dataURI, hashHex string, err error) {
	raw, _ := args["first_frame"].(string)
	if strings.TrimSpace(raw) == "" {
		return "", "", "", nil
	}
	if strings.TrimSpace(t.workspaceRoot) == "" {
		return "", "", "", fmt.Errorf("geração de vídeo: pasta de trabalho indisponível")
	}
	rel, err := videoFrameRelPath(t.workspaceRoot, raw)
	if err != nil {
		return "", "", "", err
	}
	data, err := videoFrameRead(t.workspaceRoot, rel)
	if err != nil {
		return "", "", "", err
	}
	subtype, ok := videoFrameImageType(data)
	if !ok {
		return "", "", "", fmt.Errorf("quadro inicial %s: tipo de imagem não suportado (use png, jpeg ou webp)", rel)
	}
	sum := sha256.Sum256(data)
	// Slash form for the approval card and the quote key: filepath.Clean
	// spells nested paths with backslashes on Windows, which would leak
	// into the card and split the key by platform. os.Root keeps using
	// the native path (the read above already happened with it).
	return filepath.ToSlash(rel), "data:image/" + subtype + ";base64," + base64.StdEncoding.EncodeToString(data), fmt.Sprintf("%x", sum), nil
}

// videoFrameRelPath canonicalizes a first_frame argument to a workspace-
// relative path. Absolute paths are accepted only when they resolve inside
// the workspace; anything escaping it is refused with guidance. os.Root
// enforces the same containment again at open time.
func videoFrameRelPath(workspaceRoot, arg string) (string, error) {
	p := strings.TrimSpace(arg)
	if filepath.IsAbs(p) {
		rel, err := filepath.Rel(workspaceRoot, filepath.Clean(p))
		if err != nil {
			return "", fmt.Errorf("quadro inicial fora da pasta de trabalho: %s. Informe o caminho relativo à pasta de trabalho", strings.TrimSpace(arg))
		}
		p = rel
	}
	p = filepath.Clean(p)
	if p == "." || p == ".." || p == string(filepath.Separator) || strings.HasPrefix(p, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("quadro inicial fora da pasta de trabalho: %s. Informe o caminho relativo à pasta de trabalho", strings.TrimSpace(arg))
	}
	return p, nil
}

// videoFrameRead loads a workspace file through os.Root: symlinks escaping
// the workspace fail at open, and only regular files pass. The read is
// bounded by the imageinput per-image cap, so an unbounded source can
// never allocate past it.
func videoFrameRead(workspaceRoot, rel string) ([]byte, error) {
	root, err := os.OpenRoot(workspaceRoot)
	if err != nil {
		return nil, fmt.Errorf("quadro inicial: não foi possível abrir a pasta de trabalho: %v", err)
	}
	defer func() { _ = root.Close() }()
	if info, err := root.Lstat(rel); err != nil {
		return nil, fmt.Errorf("quadro inicial %s indisponível: %v. Informe um caminho de imagem dentro da pasta de trabalho", rel, err)
	} else if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("quadro inicial %s não é um arquivo regular (sem links, pastas ou dispositivos)", rel)
	}
	file, err := root.Open(rel)
	if err != nil {
		return nil, fmt.Errorf("quadro inicial %s indisponível: %v. Informe um caminho de imagem dentro da pasta de trabalho", rel, err)
	}
	defer func() { _ = file.Close() }()
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("quadro inicial %s não é um arquivo regular (sem links, pastas ou dispositivos)", rel)
	}
	data, err := io.ReadAll(io.LimitReader(file, imageinput.MaxImageBytes+1))
	if err != nil {
		return nil, fmt.Errorf("quadro inicial %s não pôde ser lido: %v", rel, err)
	}
	if int64(len(data)) > imageinput.MaxImageBytes {
		return nil, fmt.Errorf("quadro inicial %s maior que o limite de 10 MiB", rel)
	}
	return data, nil
}

// videoFrameImageType sniffs the frame bytes for the gateway-supported
// still types (png, jpeg, webp). http.DetectContentType does not recognize
// webp, so the magic bytes are matched directly; anything else — gif
// included — is refused with guidance.
func videoFrameImageType(data []byte) (string, bool) {
	if len(data) >= 8 && data[0] == 0x89 && data[1] == 'P' && data[2] == 'N' && data[3] == 'G' &&
		data[4] == 0x0D && data[5] == 0x0A && data[6] == 0x1A && data[7] == 0x0A {
		return "png", true
	}
	if len(data) >= 3 && data[0] == 0xFF && data[1] == 0xD8 && data[2] == 0xFF {
		return "jpeg", true
	}
	if len(data) >= 12 && string(data[0:4]) == "RIFF" && string(data[8:12]) == "WEBP" {
		return "webp", true
	}
	return "", false
}

// parseVideoSeconds reads whole seconds out of a decoded JSON argument:
// numbers arrive as float64, strings stay strings.
func parseVideoSeconds(value any) (int, bool) {
	switch seconds := value.(type) {
	case int:
		if seconds > 0 {
			return seconds, true
		}
	case float64:
		if seconds > 0 && seconds == float64(int(seconds)) {
			return int(seconds), true
		}
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(seconds)); err == nil && n > 0 {
			return n, true
		}
	}
	return 0, false
}
