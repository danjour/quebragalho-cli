package providers

import (
	"context"
	"errors"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

func TestCompactionModelIDResolutionOrder(t *testing.T) {
	t.Setenv(CompactionModelEnv, "my-env-model")
	if got := CompactionModelID("my-config-model"); got != "my-env-model" {
		t.Fatalf("env must win, got %q", got)
	}

	t.Setenv(CompactionModelEnv, "main")
	if got := CompactionModelID("my-config-model"); got != "" {
		t.Fatalf("env 'main' must force the main model, got %q", got)
	}

	t.Setenv(CompactionModelEnv, "")
	if got := CompactionModelID("my-config-model"); got != "my-config-model" {
		t.Fatalf("config preference must apply when env unset, got %q", got)
	}
	if got := CompactionModelID("main"); got != "" {
		t.Fatalf("config 'main' must force the main model, got %q", got)
	}
}

func TestCompactionModelIDHasNoCuratedDefault(t *testing.T) {
	t.Setenv(CompactionModelEnv, "")
	if got := CompactionModelID(""); got != "" {
		t.Fatalf("default compaction model = %q, want \"\" (main model)", got)
	}
}

func TestCompactionSummarizerFactoryHonorsPreference(t *testing.T) {
	t.Setenv(CompactionModelEnv, "")
	base := config.ProviderProfile{Name: "qg", CatalogID: "qg", ProviderKind: config.ProviderKindOpenAICompatible, Model: "muse-spark-1.3-contributor"}
	var built []config.ProviderProfile
	newProvider := func(profile config.ProviderProfile) (qgruntime.Provider, error) {
		built = append(built, profile)
		return nil, errors.New("not needed")
	}

	factory := CompactionSummarizerFactory(base, "", nil, newProvider)
	if factory == nil {
		t.Fatal("factory must exist when a provider builder exists")
	}
	if provider, err := factory(context.Background(), "muse-spark-1.3-contributor"); provider != nil || err != nil || len(built) != 0 {
		t.Fatalf("no preference must yield (nil, nil) without building, got %v %v built=%v", provider, err, built)
	}

	factory = CompactionSummarizerFactory(base, "deepseek-v4.1-flash", nil, newProvider)
	if _, err := factory(context.Background(), "muse-spark-1.3-contributor"); err == nil || len(built) != 1 || built[0].Model != "deepseek-v4.1-flash" || built[0].Name != "qg" {
		t.Fatalf("preferred model must be built, built=%v err=%v", built, err)
	}

	built = nil
	if provider, err := factory(context.Background(), "deepseek-v4.1-flash"); provider != nil || err != nil || len(built) != 0 {
		t.Fatalf("main already equal to preference must yield (nil, nil), got %v %v built=%v", provider, err, built)
	}

	if provider, err := CompactionSummarizerFactory(base, "main", nil, newProvider)(context.Background(), "claude-sonnet-4-5"); provider != nil || err != nil {
		t.Fatalf("preference main must disable the summarizer, got %v %v", provider, err)
	}
	if CompactionSummarizerFactory(base, "", nil, nil) != nil {
		t.Fatal("no provider builder means no factory")
	}
}

func TestCompactionSummarizerFactoryResolvesProviderRef(t *testing.T) {
	t.Setenv(CompactionModelEnv, "")
	base := config.ProviderProfile{Name: "qg", CatalogID: "qg", ProviderKind: config.ProviderKindOpenAICompatible, Model: "main-model"}
	fast := config.ProviderProfile{Name: "fast", CatalogID: "fast", ProviderKind: config.ProviderKindOpenAICompatible, Model: "fast-default", BaseURL: "https://fast.example"}
	var built []config.ProviderProfile
	newProvider := func(profile config.ProviderProfile) (qgruntime.Provider, error) {
		built = append(built, profile)
		return nil, errors.New("not needed")
	}
	profiles := []config.ProviderProfile{base, fast}

	factory := CompactionSummarizerFactory(base, "fast/cheap-model", profiles, newProvider)
	if _, err := factory(context.Background(), "main-model"); err == nil || len(built) != 1 {
		t.Fatalf("provider ref must build once, built=%v err=%v", built, err)
	}
	if built[0].Name != "fast" || built[0].Model != "cheap-model" || built[0].BaseURL != "https://fast.example" {
		t.Fatalf("provider ref must switch provider and keep its settings, built=%+v", built[0])
	}

	built = nil
	factory = CompactionSummarizerFactory(base, "unknown-provider/cheap-model", profiles, newProvider)
	if _, err := factory(context.Background(), "main-model"); err == nil || len(built) != 1 || built[0].Name != "qg" || built[0].Model != "unknown-provider/cheap-model" {
		t.Fatalf("unknown provider prefix must stay a bare model on the base profile, built=%v err=%v", built, err)
	}
}
