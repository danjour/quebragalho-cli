package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
	"github.com/quebragalho-dev/quebragalho-cli/internal/skills"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tools"
	"github.com/quebragalho-dev/quebragalho-cli/internal/usercommands"
)

// media_gate_test.go prova que o HumanPrompt da trava de mídia carrega só o
// que o humano digitou: a skill e o comando de usuário cujo corpo cita o
// modelo contribuem com a linha crua digitada (nunca o corpo expandido), e
// wire pré-expandido, template montado e prompts do sistema contribuem com
// nada.

func TestMediaGateSkillBodyDoesNotCountAsHuman(t *testing.T) {
	m := newSkillTestModel(t, skills.Skill{Name: "gen", Content: "use o GPT Image 2.6 e gere"})
	next, _, handled := m.handleSkillCommand("/gen um cavalo")
	if !handled {
		t.Fatal("skill não tratada")
	}
	if next.lastHumanPrompt != "/gen um cavalo" {
		t.Fatalf("lastHumanPrompt = %q, want a linha crua digitada", next.lastHumanPrompt)
	}
	if strings.Contains(next.lastHumanPrompt, "GPT Image") {
		t.Fatalf("corpo da skill vazou para o HumanPrompt: %q", next.lastHumanPrompt)
	}
}

func TestMediaGateUserCommandTemplateDoesNotCountAsHuman(t *testing.T) {
	m := newSkillTestModel(t)
	m.userCommands = []usercommands.Command{{
		Name:     "capa",
		Template: "use o GPT Image 2.6 e gere $1",
	}}
	// Pelo caminho real: parse do que foi digitado + dispatch. O template
	// expandido vai para o wire; o HumanPrompt fica com a linha crua.
	next, _ := m.dispatchCommand(parseCommand("/capa um cavalo"))
	nm, ok := next.(model)
	if !ok {
		t.Fatal("dispatch não devolveu model")
	}
	if nm.lastHumanPrompt != "/capa um cavalo" {
		t.Fatalf("lastHumanPrompt = %q, want a linha crua digitada", nm.lastHumanPrompt)
	}
	if strings.Contains(nm.lastHumanPrompt, "GPT Image") {
		t.Fatalf("template do comando vazou para o HumanPrompt: %q", nm.lastHumanPrompt)
	}
}

func TestMediaGatePinnedWireCountsAsNothing(t *testing.T) {
	m := newSkillTestModel(t)
	next, _ := m.launchPinnedWire("use o GPT Image 2.6 e gere um cavalo")
	if next.lastHumanPrompt != "" {
		t.Fatalf("lastHumanPrompt = %q, want vazio para wire pré-expandido", next.lastHumanPrompt)
	}
}

func TestMediaGateInitCommandCountsAsNothing(t *testing.T) {
	m := newSkillTestModel(t)
	next, _ := m.handleInitCommand()
	nm, ok := next.(model)
	if !ok {
		t.Fatal("handleInitCommand não devolveu model")
	}
	if nm.lastHumanPrompt != "" {
		t.Fatalf("lastHumanPrompt = %q, want vazio para prompt montado pelo /init", nm.lastHumanPrompt)
	}
}

// /retry depois de um turno do sistema (ex. /init) não promove o texto do
// sistema a humano: o relançamento preserva a origem vazia do turno original.
// Vai pelo caminho real — /init, encerra a run como os testes de /retry, e
// dispatchCommand(parseCommand("/retry")) — sem montar estado à mão.
func TestMediaGateRetryAfterSystemTurnStaysEmpty(t *testing.T) {
	m := newSkillTestModel(t)
	first, _ := m.handleInitCommand()
	fm, ok := first.(model)
	if !ok {
		t.Fatal("handleInitCommand não devolveu model")
	}
	if fm.lastHumanPrompt != "" {
		t.Fatalf("lastHumanPrompt após /init = %q, want vazio", fm.lastHumanPrompt)
	}
	// Encerra a run do /init como os testes de /retry fazem.
	if fm.runCancel != nil {
		fm.runCancel()
	}
	fm.runCancel = nil
	fm.pending = false
	fm.activeRunID = 0
	second, _ := fm.dispatchCommand(parseCommand("/retry"))
	sm, ok := second.(model)
	if !ok {
		t.Fatal("/retry não devolveu model")
	}
	if sm.lastHumanPrompt != "" {
		t.Fatalf("lastHumanPrompt após /retry = %q, want vazio (turno do sistema)", sm.lastHumanPrompt)
	}
}

func TestMediaGatePlainPromptCountsVerbatim(t *testing.T) {
	m := newSkillTestModel(t)
	next, _ := m.launchPrompt("use o GPT Image 2.6 e gere um cavalo")
	if next.lastHumanPrompt != "use o GPT Image 2.6 e gere um cavalo" {
		t.Fatalf("lastHumanPrompt = %q, want o texto digitado", next.lastHumanPrompt)
	}
}

// TestMediaGateHumanPromptReachesAgentRun é o teste de fronteira: o que o
// agente recebe (agent.Options.HumanPrompt) tem que ser o texto digitado,
// não um default vazio perdido entre structs. Vai pelo caminho real —
// composer, Enter, run com provider falso — e lê as Options efetivas pelo
// gancho captureRunOptions.
func TestMediaGateHumanPromptReachesAgentRun(t *testing.T) {
	provider := &fakeProvider{events: []qgruntime.StreamEvent{
		{Type: qgruntime.StreamEventText, Content: "ok"},
		{Type: qgruntime.StreamEventDone},
	}}
	m := newModel(context.Background(), Options{
		Cwd:          t.TempDir(),
		ProviderName: "openai",
		ModelName:    "gpt-4.1",
		Provider:     provider,
		Registry:     tools.NewRegistry(),
		SessionStore: testSessionStore(t),
	})
	var got agent.Options
	m.captureRunOptions = func(options agent.Options) { got = options }
	m.input.SetValue("use o GPT Image 2.6 e gere um cavalo")
	updated, cmd := m.Update(testKey(tea.KeyEnter))
	next := updated.(model)
	if !next.pending {
		t.Fatal("Enter deveria lançar a run")
	}
	_ = execCmd(cmd)
	if got.HumanPrompt != "use o GPT Image 2.6 e gere um cavalo" {
		t.Fatalf("agent.Options.HumanPrompt = %q, want o texto digitado", got.HumanPrompt)
	}
}
