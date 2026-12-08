package permissionjudge

import (
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
)

func TestEvaluateAnswerThresholdAndMargin(t *testing.T) {
	answer := qgaccount.SystemOneAnswer{
		Type:       "choice",
		Choice:     choiceAllow,
		Confidence: 0.99,
		Probabilities: map[string]float64{
			choiceAllow:  0.85,
			choicePrompt: 0.3,
			choiceBlock:  0.3,
		},
	}
	allow, choice, probability, margin, err := evaluateAnswer(answer)
	if err != nil {
		t.Fatalf("evaluateAnswer() error = %v", err)
	}
	if !allow || probability != 0.85 || margin != 0.55 {
		t.Fatalf("evaluateAnswer() = %v %.3f %.3f", allow, probability, margin)
	}
	if choice != choiceAllow {
		t.Fatalf("choice = %q", choice)
	}

	answer.Probabilities[choiceAllow] = 0.849999
	allow, _, _, _, err = evaluateAnswer(answer)
	if err != nil {
		t.Fatalf("evaluateAnswer() error = %v", err)
	}
	if allow {
		t.Fatal("evaluateAnswer allowed below the threshold")
	}

	answer.Probabilities[choiceAllow] = 0.86
	answer.Probabilities[choiceBlock] = 0.4
	allow, _, _, margin, err = evaluateAnswer(answer)
	if err != nil {
		t.Fatalf("evaluateAnswer() error = %v", err)
	}
	if allow || margin < 0.459999 || margin > 0.460001 {
		t.Fatalf("evaluateAnswer low margin = %v %.3f", allow, margin)
	}
}

func TestEvaluateAnswerRejectsMalformedResponses(t *testing.T) {
	valid := func() qgaccount.SystemOneAnswer {
		return qgaccount.SystemOneAnswer{
			Type:       "choice",
			Choice:     choiceAllow,
			Confidence: 0.99,
			Probabilities: map[string]float64{
				choiceAllow:  0.97,
				choicePrompt: 0.02,
				choiceBlock:  0.01,
			},
		}
	}
	tests := []func(qgaccount.SystemOneAnswer) qgaccount.SystemOneAnswer{
		func(answer qgaccount.SystemOneAnswer) qgaccount.SystemOneAnswer { answer.Type = "score"; return answer },
		func(answer qgaccount.SystemOneAnswer) qgaccount.SystemOneAnswer { answer.Choice = "sim"; return answer },
		func(answer qgaccount.SystemOneAnswer) qgaccount.SystemOneAnswer {
			delete(answer.Probabilities, choiceAllow)
			return answer
		},
		func(answer qgaccount.SystemOneAnswer) qgaccount.SystemOneAnswer {
			answer.Probabilities[choiceAllow] = 1.1
			return answer
		},
		func(answer qgaccount.SystemOneAnswer) qgaccount.SystemOneAnswer {
			answer.Probabilities[choicePrompt] = -0.1
			return answer
		},
	}
	for index, mutate := range tests {
		if allow, _, _, _, err := evaluateAnswer(mutate(valid())); err == nil || allow {
			t.Fatalf("case %d: evaluateAnswer accepted malformed response", index)
		}
	}
}

func TestEvaluateAnswerMalformedKinds(t *testing.T) {
	answer := qgaccount.SystemOneAnswer{
		Type:   "score",
		Choice: choiceAllow,
		Probabilities: map[string]float64{
			choiceAllow:  0.97,
			choicePrompt: 0.02,
			choiceBlock:  0.01,
		},
	}
	_, _, _, _, err := evaluateAnswer(answer)
	invalid, ok := err.(*InvalidResponseError)
	if !ok || invalid.Kind != InvalidAnswerType {
		t.Fatalf("err = %#v", err)
	}
}

func TestStateForSendsFullCommandWithoutTruncation(t *testing.T) {
	command := "go test ./internal/sandbox"
	state := stateFor(Input{
		ToolName:      "exec_command",
		Args:          map[string]any{"cmd": command},
		WorkspaceRoot: "/workspace",
	})
	if state["command"] != command {
		t.Fatalf("command = %#v", state["command"])
	}
}
