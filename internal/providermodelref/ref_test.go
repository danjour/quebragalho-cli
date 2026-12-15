package providermodelref

import (
	"strings"
	"testing"
)

func TestResolveOnlySplitsOnConfiguredProviders(t *testing.T) {
	names := []string{"work", "OpenRouter"}
	for _, tc := range []struct {
		raw          string
		wantProvider string
		wantModel    string
	}{
		{"work/gpt-5", "work", "gpt-5"},
		{"WORK/gpt-5", "work", "gpt-5"},
		{"openrouter/openai/gpt-5.6-sol", "OpenRouter", "openai/gpt-5.6-sol"},
		// A gateway model id that merely contains a slash stays whole.
		{"openai/gpt-5.6-sol", "", "openai/gpt-5.6-sol"},
		{"gpt-5", "", "gpt-5"},
		{"work/", "", "work/"},
		{"/gpt-5", "", "/gpt-5"},
		{"  work/gpt-5  ", "work", "gpt-5"},
		{"", "", ""},
	} {
		got := Resolve(tc.raw, names)
		if got.Provider != tc.wantProvider || got.Model != tc.wantModel {
			t.Errorf("Resolve(%q) = %+v, want provider %q model %q", tc.raw, got, tc.wantProvider, tc.wantModel)
		}
	}
}

func TestFormatNeverInventsAProvider(t *testing.T) {
	if got := Format("work", "gpt-5"); got != "work/gpt-5" {
		t.Errorf("Format = %q, want work/gpt-5", got)
	}
	if got := Format("", "gpt-5"); got != "gpt-5" {
		t.Errorf("Format without provider = %q, want the bare model", got)
	}
	if got := Format("work", ""); got != "" {
		t.Errorf("Format without model = %q, want empty", got)
	}
}

func TestValidProviderNameAcceptsOnlyProviderShapedPrefixes(t *testing.T) {
	for _, name := range []string{"work", "qg", "openrouter", "a", "my-provider_1.x", "A1"} {
		if !ValidProviderName(name) {
			t.Errorf("ValidProviderName(%q) = false, want true", name)
		}
	}
	for _, name := range []string{"", "gat way", "-work", ".work", "_work", "gätway", "work/prov", strings.Repeat("a", 65)} {
		if ValidProviderName(name) {
			t.Errorf("ValidProviderName(%q) = true, want false", name)
		}
	}
}

func TestFormatRoundTripsThroughResolve(t *testing.T) {
	ref := Format("openrouter", "openai/gpt-5.6-sol")
	got := Resolve(ref, []string{"openrouter", "openai"})
	if got.Provider != "openrouter" || got.Model != "openai/gpt-5.6-sol" {
		t.Fatalf("Resolve(%q) = %+v", ref, got)
	}
}
