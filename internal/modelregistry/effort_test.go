package modelregistry

import (
	"reflect"
	"testing"
)

func TestOfferedReasoningEffortsPolicy(t *testing.T) {
	registry, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	five := []ReasoningEffort{ReasoningEffortLow, ReasoningEffortMedium, ReasoningEffortHigh, ReasoningEffortXHigh, ReasoningEffortMax}
	registered := func(id string) EffortModel {
		model, ok := registry.EffortModel(id, ProviderQG)
		if !ok {
			t.Fatalf("%s must resolve in the registry", id)
		}
		return model
	}
	cases := []struct {
		name  string
		model EffortModel
		want  []ReasoningEffort
	}{
		{"declared levels", registered("glm-5.2"), []ReasoningEffort{ReasoningEffortMinimal, ReasoningEffortLow, ReasoningEffortMedium, ReasoningEffortHigh}},
		{"name rule", registered("deepseek-v4-pro"), []ReasoningEffort{ReasoningEffortLow, ReasoningEffortHigh, ReasoningEffortMax}},
		{"qg reasoning without levels", registered("kimi-k3"), five},
		{"qg without reasoning", registered("jev-1.13"), nil},
		{"api levels win over declared", registered("glm-5.2").WithAPI(true, []string{" HIGH ", "none", "bogus", "max", "high"}), []ReasoningEffort{ReasoningEffortHigh, ReasoningEffortMax}},
		{"api explicit empty list", registered("kimi-k3").WithAPI(true, []string{}), []ReasoningEffort{}},
		{"api silent keeps registry", registered("deepseek-v4-pro").WithAPI(true, nil), []ReasoningEffort{ReasoningEffortLow, ReasoningEffortHigh, ReasoningEffortMax}},
		{"live-only qg id with reasoning", EffortModel{ID: "claude-opus-5.5", Provider: ProviderQG}.WithAPI(true, nil), five},
		{"live-only qg id matching a name rule", EffortModel{ID: "deepseek-v4.1-flash-1214", Provider: ProviderQG}, []ReasoningEffort{ReasoningEffortLow, ReasoningEffortHigh, ReasoningEffortMax}},
		{"other provider ignores name rule and default", EffortModel{ID: "deepseek-chat", Provider: ProviderOpenAICompatible}.WithAPI(true, nil), nil},
		{"other provider keeps declared", EffortModel{ID: "custom", Provider: ProviderOpenAICompatible, Declared: []ReasoningEffort{ReasoningEffortHigh}}, []ReasoningEffort{ReasoningEffortHigh}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.model.Offered(); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Offered() = %#v, want %#v", got, tc.want)
			}
		})
	}
}

func TestEffectiveReasoningEffortFollowsOfferedLevels(t *testing.T) {
	registry, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	kimi, _ := registry.EffortModel("kimi-k3", ProviderQG)
	if got := kimi.Effective(ReasoningEffortMax); got != ReasoningEffortMax {
		t.Fatalf("kimi-k3 max = %q, want max", got)
	}
	if got := kimi.Effective(ReasoningEffortUltra); got != ReasoningEffortLow {
		t.Fatalf("kimi-k3 ultra = %q, want the first offered level low", got)
	}
	withAPI := kimi.WithAPI(true, []string{"medium", "high"})
	if got := withAPI.Effective(ReasoningEffortMax); got != ReasoningEffortMedium {
		t.Fatalf("api-limited max = %q, want medium", got)
	}
	jev, _ := registry.EffortModel("jev-1.13", ProviderQG)
	if got := jev.Effective(ReasoningEffortHigh); got != ReasoningEffortNone {
		t.Fatalf("jev-1.13 high = %q, want none", got)
	}
	declaredDefault := EffortModel{ID: "custom", Provider: ProviderQG, Declared: []ReasoningEffort{ReasoningEffortLow, ReasoningEffortHigh}, Default: ReasoningEffortHigh}
	if got := declaredDefault.Effective(ReasoningEffortNone); got != ReasoningEffortNone {
		t.Fatalf("none replaced by %q", got)
	}
	if got := declaredDefault.Effective(ReasoningEffortMax); got != ReasoningEffortHigh {
		t.Fatalf("declared default = %q, want high", got)
	}
	if got := declaredDefault.WithAPI(true, []string{"low"}).Effective(ReasoningEffortMax); got != ReasoningEffortLow {
		t.Fatalf("default outside the api list = %q, want low", got)
	}
}

func TestRegistryEffortModelResolvesPatternsAndUnknownIDs(t *testing.T) {
	registry, err := DefaultRegistry()
	if err != nil {
		t.Fatal(err)
	}
	if model, ok := registry.EffortModel("Muse Spark", ProviderOpenAICompatible); !ok || model.ID != "muse-spark-1.3-contributor" || model.Provider != ProviderOpenAICompatible || model.Offered() != nil {
		t.Fatalf("pattern lookup from another provider = %#v, %v; want the caller's provider and no QG levels", model, ok)
	}
	if model, ok := registry.EffortModel(" claude-opus-5.5 ", ProviderQG); ok || model.ID != "claude-opus-5.5" || model.Provider != ProviderQG {
		t.Fatalf("unknown id = %#v, %v", model, ok)
	}
}
