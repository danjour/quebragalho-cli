package modelregistry

import "testing"

func TestQGDefaultModelIsMuseEmber(t *testing.T) {
	if DefaultModelID != "muse-ember-1.1" {
		t.Fatalf("DefaultModelID = %q, want muse-ember-1.1", DefaultModelID)
	}
	registry, err := DefaultRegistry()
	if err != nil {
		t.Fatalf("DefaultRegistry: %v", err)
	}
	entry, err := registry.Require("muse-ember-1.1")
	if err != nil {
		t.Fatalf("Require(qg default): %v", err)
	}
	if !entry.AllowsProvider(ProviderOpenAICompatible) {
		t.Fatalf("qg default %q must allow openai-compatible transport", entry.ID)
	}
}
