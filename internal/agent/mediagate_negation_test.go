package agent

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
)

// negationTestCatalog carries image and video models whose names collide on
// purpose (gpt-image-2 vs gpt-image-2.5), so the table pins both the negation
// window and the exact-token matching at once.
func negationTestCatalog() []MediaModel {
	return []MediaModel{
		{ID: "gpt-image-2", DisplayNames: []string{"GPT Image 2"}, Kind: MediaKindImage},
		{ID: "gpt-image-2.5", DisplayNames: []string{"GPT Image 2.5"}, Kind: MediaKindImage},
		{ID: "seedance-2.5", DisplayNames: []string{"Seedance 2.5"}, Kind: MediaKindVideo},
		{ID: "nano-banana-pro", DisplayNames: []string{"Nano Banana", "Nano Banana Pro"}, Kind: MediaKindImage},
		{ID: "minimax-h3", DisplayNames: []string{"Minimax", "Minimax H3"}, Kind: MediaKindVideo},
	}
}

// TestMediaGateNegationTable pins the negation rule at the gate layer: a
// model mention preceded in the same clause by a negation word does not
// unlock; an affirmative mention of the same model in another clause still
// does. Clauses split on sentence ends, commas, and mas/but — a negation
// never crosses a comma ("não, gpt image 2" is the everyday affirmative
// answer in pt-BR). Fail closed: in doubt, the mention does not count.
func TestMediaGateNegationTable(t *testing.T) {
	cases := []struct {
		name      string
		kind      string
		modelArg  string
		humanText string
		wantID    string
		wantOK    bool
	}{
		{name: "negação direta bloqueia", kind: MediaKindImage, modelArg: "gpt-image-2", humanText: "não use o gpt image 2", wantOK: false},
		{name: "afirmação com negação de outro destrava", kind: MediaKindImage, modelArg: "gpt-image-2", humanText: "use o gpt image 2, não o 2.5", wantID: "gpt-image-2", wantOK: true},
		{name: "modelo só negado não destrava", kind: MediaKindImage, modelArg: "gpt-image-2.5", humanText: "use o gpt image 2, não o 2.5", wantOK: false},
		{name: "sem bloqueia", kind: MediaKindImage, modelArg: "gpt-image-2", humanText: "sem gpt-image-2", wantOK: false},
		{name: "negação de outro assunto destrava", kind: MediaKindVideo, modelArg: "seedance-2.5", humanText: "não quero svg, use o seedance 2.5", wantID: "seedance-2.5", wantOK: true},
		// A vírgula encerra a cláusula: a negação da primeira não alcança
		// a afirmação da segunda.
		{name: "negação noutra cláusula não pega", kind: MediaKindImage, modelArg: "Nano Banana", humanText: "não sei qual, use o nano banana", wantID: "nano-banana-pro", wantOK: true},
		// B1: negações longas na mesma cláusula bloqueiam — sem janela.
		{name: "negação longa bloqueia", kind: MediaKindImage, modelArg: "gpt-image-2", humanText: "não quero usar o gpt image 2", wantOK: false},
		{name: "negação com verbo auxiliar bloqueia", kind: MediaKindImage, modelArg: "gpt-image-2", humanText: "eu não vou usar o gpt image 2", wantOK: false},
		{name: "negação com advérbio bloqueia", kind: MediaKindImage, modelArg: "gpt-image-2", humanText: "não quero mais usar o gpt image 2", wantOK: false},
		// B2: exclusões negam o que vem depois na mesma cláusula.
		{name: "anything but bloqueia", kind: MediaKindImage, modelArg: "gpt-image-2", humanText: "use anything but gpt image 2", wantOK: false},
		{name: "menos bloqueia", kind: MediaKindVideo, modelArg: "seedance-2.5", humanText: "qualquer um menos o seedance 2.5", wantOK: false},
		{name: "exceto bloqueia", kind: MediaKindVideo, modelArg: "Minimax", humanText: "todos exceto o minimax", wantOK: false},
		{name: "salvo bloqueia", kind: MediaKindVideo, modelArg: "Minimax", humanText: "todos salvo o minimax", wantOK: false},
		// B3: "sem dúvida" e "sem falta" afirmam em vez de negar.
		{name: "sem dúvida não nega", kind: MediaKindImage, modelArg: "gpt-image-2", humanText: "sem dúvida, gpt image 2", wantID: "gpt-image-2", wantOK: true},
		{name: "sem falta não nega", kind: MediaKindImage, modelArg: "gpt-image-2", humanText: "use sem falta o gpt image 2", wantID: "gpt-image-2", wantOK: true},
		{name: "nunca do outro não pega", kind: MediaKindVideo, modelArg: "seedance-2.5", humanText: "nunca use minimax, use seedance-2.5", wantID: "seedance-2.5", wantOK: true},
		{name: "nunca direto bloqueia", kind: MediaKindVideo, modelArg: "Minimax", humanText: "nunca use minimax, use seedance-2.5", wantOK: false},
		{name: "caixa alta e acento bloqueiam", kind: MediaKindImage, modelArg: "gpt-image-2", humanText: "NÃO USE O GPT IMAGE 2", wantOK: false},
		{name: "sem maiúsculo bloqueia", kind: MediaKindImage, modelArg: "gpt-image-2", humanText: "SEM Gpt-Image-2, faça em svg", wantOK: false},
		{name: "afirmação simples destrava", kind: MediaKindVideo, modelArg: "Seedance 2.5", humanText: "USE O Seedance 2.5", wantID: "seedance-2.5", wantOK: true},
		// "no" é preposição em pt-BR ("gere no seedance"), não negação:
		// o jeito mais comum de pedir destrava normalmente.
		{name: "no preposição não bloqueia", kind: MediaKindVideo, modelArg: "seedance-2.5", humanText: "gere no seedance 2.5", wantID: "seedance-2.5", wantOK: true},
		// O ponto final encerra a cláusula: a negação da primeira frase
		// não atravessa para a afirmação da segunda.
		{name: "ponto final encerra a negação", kind: MediaKindImage, modelArg: "gpt-image-2", humanText: "não. use o gpt image 2", wantID: "gpt-image-2", wantOK: true},
		// Decisão: a vírgula encerra a cláusula mesmo sem verbo entre a
		// negação e o modelo — "não, gpt image 2" é a resposta
		// afirmativa mais comum em pt-BR (p. ex. ao ask_user), e a
		// aprovação com preço que segue o gate segura o gasto.
		{name: "não vírgula modelo destrava", kind: MediaKindImage, modelArg: "gpt-image-2", humanText: "não, gpt image 2", wantID: "gpt-image-2", wantOK: true},
		{name: "não vírgula use destrava", kind: MediaKindImage, modelArg: "gpt-image-2", humanText: "não, use o gpt image 2", wantID: "gpt-image-2", wantOK: true},
		// "mas" encerra o alcance: o "não" antes dele não conta para o
		// que vem depois.
		{name: "mas encerra a negação", kind: MediaKindVideo, modelArg: "Minimax", humanText: "não, mas use minimax", wantID: "minimax-h3", wantOK: true},
		{name: "mas com negação longe destrava", kind: MediaKindImage, modelArg: "gpt-image-2", humanText: "não use svg mas use o gpt image 2", wantID: "gpt-image-2", wantOK: true},
		{name: "evite bloqueia", kind: MediaKindVideo, modelArg: "Minimax", humanText: "evite o minimax", wantOK: false},
		{name: "nem bloqueia", kind: MediaKindVideo, modelArg: "Minimax", humanText: "nem minimax nem seedance", wantOK: false},
		{name: "don't bloqueia", kind: MediaKindVideo, modelArg: "Minimax", humanText: "don't use minimax", wantOK: false},
		{name: "do not bloqueia", kind: MediaKindVideo, modelArg: "seedance-2.5", humanText: "do not use the seedance-2.5", wantOK: false},
		// "without" a 3 tokens da menção, sem barreira no caminho: na
		// dúvida, falha fechado mesmo que a frase afirme outro modelo.
		{name: "without perto falha fechado", kind: MediaKindVideo, modelArg: "seedance-2.5", humanText: "without minimax use seedance-2.5", wantOK: false},
		{name: "afirmação após without longe destrava", kind: MediaKindImage, modelArg: "Nano Banana", humanText: "video without watermark, use o nano banana", wantID: "nano-banana-pro", wantOK: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotID, ok := checkExplicitModelGate(map[string]any{"model": tc.modelArg}, "model", tc.kind, negationTestCatalog(), tc.humanText)
			if ok != tc.wantOK || gotID != tc.wantID {
				t.Fatalf("checkExplicitModelGate(%q, kind %q, %q) = (%q, %v), want (%q, %v)",
					tc.modelArg, tc.kind, tc.humanText, gotID, ok, tc.wantID, tc.wantOK)
			}
		})
	}
}

// TestVideoAskUserNegatedAnswerRefuses: a regra vale para a resposta humana
// do ask_user — uma resposta que nega o modelo não destrava, mesmo vinda de
// pessoa.
func TestVideoAskUserNegatedAnswerRefuses(t *testing.T) {
	root := t.TempDir()
	tool, modelsHits, generationsHits, _ := videoTestServer(t, &fakeVideoGateway{balance: videoTestBalance}, root, nil)
	registry := tools.NewRegistry()
	registry.Register(tool)
	provider := askThenVideoProvider(
		`{"questions":[{"question":"Qual modelo devo usar?","options":["minimax-h3","seedance-2.5"]}]}`,
		`{"model":"minimax-h3","prompt":"um farol","seconds":6}`)
	var results []ToolResult
	_, err := Run(context.Background(), "gere um vídeo de um farol", provider, Options{
		Cwd:         root,
		Registry:    registry,
		HumanPrompt: "gere um vídeo de um farol",
		MediaModels: videoTestCatalogBoth(),
		OnAskUser: func(_ context.Context, _ AskUserRequest) (AskUserResponse, error) {
			return AskUserResponse{Answers: []string{"não use o minimax, tanto faz"}, Human: true}, nil
		},
		OnPermissionRequest: func(context.Context, PermissionRequest) (PermissionDecision, error) {
			t.Fatal("aprovação não deveria ser pedida para modelo negado")
			return PermissionDecision{Action: PermissionDecisionDeny}, nil
		},
		OnToolResult: func(r ToolResult) { results = append(results, r) },
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	foundRefusal := false
	for _, r := range results {
		if r.Name == tools.GenerateVideoToolName && r.Status == tools.StatusError {
			foundRefusal = true
		}
	}
	if !foundRefusal {
		t.Fatalf("toolResults = %#v, want generate_video recusado", results)
	}
	if n := atomic.LoadInt32(generationsHits); n != 0 {
		t.Fatalf("geração chamada %d vezes, want 0", n)
	}
	if n := atomic.LoadInt32(modelsHits); n != 0 {
		t.Fatalf("catálogo consultado %d vezes, want 0 (trava é local)", n)
	}
}

// TestVideoAskUserAffirmativeAnswerUnlocks: a resposta humana que afirma o
// modelo destrava — o caminho feliz que o beco sem saída impedia.
func TestVideoAskUserAffirmativeAnswerUnlocks(t *testing.T) {
	root := t.TempDir()
	tracker := &fakeVideoTracker{}
	tool, _, generations, _ := videoTestServer(t, &fakeVideoGateway{balance: videoTestBalance}, root, tracker)
	registry := tools.NewRegistry()
	registry.Register(tool)
	provider := askThenVideoProvider(
		`{"questions":[{"question":"Qual modelo devo usar?","options":["minimax-h3","seedance-2.5"]}]}`,
		`{"model":"seedance-2.5","prompt":"um farol","seconds":5}`)
	var approved *PermissionRequest
	_, err := Run(context.Background(), "gere um vídeo de um farol", provider, Options{
		Cwd:         root,
		Registry:    registry,
		HumanPrompt: "gere um vídeo de um farol",
		MediaModels: videoTestCatalogBoth(),
		OnAskUser: func(_ context.Context, _ AskUserRequest) (AskUserResponse, error) {
			return AskUserResponse{Answers: []string{"pode usar o seedance 2.5"}, Human: true}, nil
		},
		OnPermissionRequest: func(_ context.Context, request PermissionRequest) (PermissionDecision, error) {
			approved = &request
			return PermissionDecision{Action: PermissionDecisionAllow}, nil
		},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if approved == nil {
		t.Fatal("aprovação não foi pedida")
	}
	if n := atomic.LoadInt32(generations); n != 1 {
		t.Fatalf("geração chamada %d vezes, want 1", n)
	}
	if tracker.calls != 1 {
		t.Fatalf("TrackVideo chamado %d vezes, want 1", tracker.calls)
	}
	if !strings.Contains(approved.Reason, "seedance-2.5") {
		t.Fatalf("Reason = %q, want o modelo afirmado na resposta", approved.Reason)
	}
}
