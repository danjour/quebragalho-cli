package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgcommands"
)

func strPtr(value string) *string { return &value }
func int64Ptr(value int64) *int64 { return &value }

func TestRunModelsJSONEnrichesQGPricingLive(t *testing.T) {
	fake := &fakeQGAccount{models: []qgaccount.ModelInfo{
		{
			ID:              "muse-spark-1.3-contributor",
			OwnedBy:         "QG",
			DisplayName:     strPtr("Muse Spark"),
			ContextLength:   int64Ptr(1000000),
			MaxOutputTokens: nil,
			Capabilities:    qgaccount.ModelCapabilities{Tools: true, Vision: false, Reasoning: true},
			AcceptsBonus:    true,
			Pricing:         qgaccount.ModelPricing{Currency: "USD", Input: "0.10", Output: "0.40", CachedInput: "0.01"},
			PricingBRL:      qgaccount.ModelPricing{Currency: "BRL", Input: "0.5", Output: "2.0", CachedInput: "0.05"},
			Offer:           nil,
		},
	}}
	deps := accountDeps(t, fake)

	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"models", "--json"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("exit = %d: %s", code, stderr.String())
	}
	var payload struct {
		Models []map[string]any `json:"models"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatalf("JSON decode: %v\n%s", err, stdout.String())
	}
	var entry map[string]any
	for _, model := range payload.Models {
		if model["id"] == "muse-spark-1.3-contributor" {
			entry = model
		}
	}
	if entry == nil {
		t.Fatalf("model missing from JSON:\n%s", stdout.String())
	}
	if entry["accepts_bonus"] != true {
		t.Fatalf("accepts_bonus = %v, want true", entry["accepts_bonus"])
	}
	if entry["max_output_tokens"] != nil {
		t.Fatalf("max_output_tokens = %v, want null (gateway sent null)", entry["max_output_tokens"])
	}
	pricing, ok := entry["pricing"].(map[string]any)
	if !ok || pricing["input"] != "0.10" {
		t.Fatalf("pricing = %v", entry["pricing"])
	}
	pricingBRL, ok := entry["pricing_brl"].(map[string]any)
	if !ok || pricingBRL["currency"] != "BRL" {
		t.Fatalf("pricing_brl = %v", entry["pricing_brl"])
	}
	if entry["offer"] != nil {
		t.Fatalf("offer = %v, want null", entry["offer"])
	}
	capabilities, ok := entry["capabilities"].([]any)
	if !ok || len(capabilities) == 0 {
		t.Fatalf("capabilities = %v, want the snapshot name list preserved", entry["capabilities"])
	}
}

func TestRunModelsTextShowsPricingPerMillion(t *testing.T) {
	fake := &fakeQGAccount{models: []qgaccount.ModelInfo{
		{
			ID:           "muse-spark-1.3-contributor",
			Pricing:      qgaccount.ModelPricing{Currency: "USD", Input: "0.10", Output: "0.40"},
			PricingBRL:   qgaccount.ModelPricing{Currency: "BRL", Input: "0.50", Output: "2.00"},
			AcceptsBonus: true,
			Offer:        &qgaccount.ModelOffer{Type: "relampago", DiscountPercent: 20},
		},
	}}
	deps := accountDeps(t, fake)

	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"models"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("exit = %d: %s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"0.10", "0.50", "bônus", "relampago"} {
		if !strings.Contains(out, want) {
			t.Fatalf("models text missing %q:\n%s", want, out)
		}
	}
}

func TestRunModelsDegradesWithoutKey(t *testing.T) {
	fake := &fakeQGAccount{modelsErr: &qgaccount.APIError{StatusCode: 401, Message: "invalid api key"}}
	deps := accountDeps(t, fake)

	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"models", "--json"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("exit = %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "muse-wonder") {
		t.Fatalf("static catalog missing when live enrichment fails:\n%s", stdout.String())
	}
}

func TestRunModelsTextShowsCapabilitiesAndDescription(t *testing.T) {
	fake := &fakeQGAccount{models: []qgaccount.ModelInfo{
		{
			ID:           "muse-spark-1.3-contributor",
			Capabilities: qgaccount.ModelCapabilities{Tools: true, Vision: false, Reasoning: true},
			Description:  strPtr("Modelo de código da QG"),
		},
	}}
	deps := accountDeps(t, fake)

	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"models"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("exit = %d: %s", code, stderr.String())
	}
	out := stdout.String()
	if !strings.Contains(out, "recursos: tools, reasoning") {
		t.Fatalf("capabilities missing (or a false flag printed):\n%s", out)
	}
	if !strings.Contains(out, "Modelo de código da QG") {
		t.Fatalf("description missing:\n%s", out)
	}
}

func TestRunModelsDegradesQuietlyWithoutKey(t *testing.T) {
	deps := appDeps{
		newQGAccountClient: func() (qgAccountAPI, error) {
			return nil, errors.New("network disabled in tests")
		},
	}
	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"models"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("exit = %d: %s", code, stderr.String())
	}
	if stderr.Len() != 0 {
		t.Fatalf("quiet resolution leaked to stderr: %q", stderr.String())
	}
	if !strings.Contains(stdout.String(), "Models") {
		t.Fatalf("static catalog missing:\n%s", stdout.String())
	}
}

func TestRunModelsListUsesAccountCatalogForQG(t *testing.T) {
	for _, tc := range []struct {
		name string
		live []qgaccount.ModelInfo
		want []string
	}{
		{"empty account", []qgaccount.ModelInfo{}, []string{}},
		{"partial account", []qgaccount.ModelInfo{
			{ID: "deepseek-v4-pro"},
			{ID: "live-only"},
			{ID: "muse-wonder", Type: strPtr(qgaccount.ModelTypeVideo)},
		}, []string{"deepseek-v4-pro", "live-only"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			deps := accountDeps(t, &fakeQGAccount{models: tc.live})
			var stdout, stderr bytes.Buffer
			if code := runWithDeps([]string{"models", "list", "--provider", "qg", "--json"}, &stdout, &stderr, deps); code != exitSuccess {
				t.Fatalf("exit = %d: %s", code, stderr.String())
			}
			var payload struct {
				Models []modelSummary `json:"models"`
			}
			if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, m := range payload.Models {
				got = append(got, m.ID)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("account models = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestRunModelsListAppendsLiveOnlyModels(t *testing.T) {
	liveOnly := "qg-live-only-test-model"
	fake := &fakeQGAccount{models: []qgaccount.ModelInfo{
		{
			ID:              liveOnly,
			DisplayName:     strPtr("Live Only Test Model"),
			ContextLength:   int64Ptr(262144),
			MaxOutputTokens: int64Ptr(32768),
			Capabilities:    qgaccount.ModelCapabilities{Tools: true, Vision: true, Reasoning: true},
		},
		{ID: "muse-spark-1.3-contributor"},
	}}
	deps := accountDeps(t, fake)

	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"models", "list"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("exit = %d: %s", code, stderr.String())
	}
	out := stdout.String()
	if strings.Contains(out, "muse-wonder") {
		t.Fatal("registry-only model listed despite a live account catalog")
	}
	liveRow := "  " + liveOnly + " [qg] ctx=262144 out=32768"
	if !strings.Contains(out, liveRow) {
		t.Fatalf("live-only model row missing %q:\n%s", liveRow, out)
	}
	if strings.Count(out, "  muse-spark-1.3-contributor [qg] ") != 1 {
		t.Fatalf("registry model must appear once even when live catalog has it:\n%s", out)
	}
}

func TestRunModelsListJSONAppendsLiveOnlyEntryWithRegistryShape(t *testing.T) {
	liveOnly := "qg-live-only-test-model"
	fake := &fakeQGAccount{models: []qgaccount.ModelInfo{
		{
			ID:              liveOnly,
			OwnedBy:         "quebragalho",
			DisplayName:     strPtr("Live Only Test Model"),
			ContextLength:   int64Ptr(262144),
			MaxOutputTokens: int64Ptr(32768),
			Capabilities:    qgaccount.ModelCapabilities{Tools: true, Vision: true, Reasoning: true},
			Description:     strPtr("Modelo só do catálogo ao vivo"),
			AcceptsBonus:    true,
			Pricing:         qgaccount.ModelPricing{Currency: "USD", Input: "0.25", Output: "1.00"},
			PricingBRL:      qgaccount.ModelPricing{Currency: "BRL", Input: "1.25", Output: "5.00"},
		},
		{ID: "muse-spark-1.3-contributor", DisplayName: strPtr("Muse Spark"), Pricing: qgaccount.ModelPricing{Currency: "USD", Input: "0.10", Output: "0.40"}},
	}}
	deps := accountDeps(t, fake)

	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"models", "list", "--json"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("exit = %d: %s", code, stderr.String())
	}
	var payload struct {
		Models []map[string]any `json:"models"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatalf("JSON decode: %v\n%s", err, stdout.String())
	}
	entries := map[string]map[string]any{}
	for _, model := range payload.Models {
		id, _ := model["id"].(string)
		entries[id] = model
	}
	appended := entries[liveOnly]
	if appended == nil {
		t.Fatalf("live-only model missing from JSON:\n%s", stdout.String())
	}
	known := entries["muse-spark-1.3-contributor"]
	if known == nil {
		t.Fatalf("registry model missing from JSON:\n%s", stdout.String())
	}
	appendedKeys := sortedStringKeys(appended)
	knownKeys := sortedStringKeys(known)
	if strings.Join(appendedKeys, ",") != strings.Join(knownKeys, ",") {
		t.Fatalf("appended entry keys %v differ from registry entry keys %v", appendedKeys, knownKeys)
	}
	appendedCaps := stringListValues(appended["capabilities"])
	knownCaps := stringListValues(known["capabilities"])
	if strings.Join(appendedCaps, ",") != strings.Join(knownCaps, ",") {
		t.Fatalf("appended capabilities %v differ from registry capabilities %v", appendedCaps, knownCaps)
	}
	if appended["provider"] != "qg" || appended["apiModel"] != liveOnly || appended["status"] != "active" {
		t.Fatalf("identity fields = provider %v, apiModel %v, status %v", appended["provider"], appended["apiModel"], appended["status"])
	}
	if appended["displayName"] != "Live Only Test Model" {
		t.Fatalf("displayName = %v", appended["displayName"])
	}
	if appended["contextWindow"] != float64(262144) || appended["maxOutputTokens"] != float64(32768) {
		t.Fatalf("context fields = contextWindow %v, maxOutputTokens %v", appended["contextWindow"], appended["maxOutputTokens"])
	}
	capabilities, ok := appended["capabilities"].([]any)
	if !ok {
		t.Fatalf("capabilities = %v, want a list", appended["capabilities"])
	}
	names := map[string]bool{}
	for _, capability := range capabilities {
		if name, _ := capability.(string); name != "" {
			names[name] = true
		}
	}
	for _, want := range []string{"chat", "streaming", "tool-calling", "system-prompt", "vision", "reasoning"} {
		if !names[want] {
			t.Fatalf("capabilities missing %q: %v", want, capabilities)
		}
	}
	pricing, ok := appended["pricing"].(map[string]any)
	if !ok || pricing["input"] != "0.25" {
		t.Fatalf("pricing = %v", appended["pricing"])
	}
	if appended["owned_by"] != "quebragalho" {
		t.Fatalf("owned_by = %v", appended["owned_by"])
	}
	if appended["accepts_bonus"] != true {
		t.Fatalf("accepts_bonus = %v", appended["accepts_bonus"])
	}
}

func TestRunModelsListProviderFilterCoversAppendedModels(t *testing.T) {
	liveOnly := "qg-live-only-test-model"
	fake := &fakeQGAccount{models: []qgaccount.ModelInfo{{ID: liveOnly, DisplayName: strPtr("Live Only Test Model")}}}
	deps := accountDeps(t, fake)

	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"models", "list", "--provider", "qg"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("--provider qg exit = %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), liveOnly) {
		t.Fatalf("--provider qg must include live-only model:\n%s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := runWithDeps([]string{"models", "list", "--provider", "openai"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("--provider openai exit = %d: %s", code, stderr.String())
	}
	if strings.Contains(stdout.String(), liveOnly) {
		t.Fatalf("--provider openai must not include live-only qg model:\n%s", stdout.String())
	}
}

func TestRunModelsListSkipsLiveModelsWithoutID(t *testing.T) {
	fake := &fakeQGAccount{models: []qgaccount.ModelInfo{
		{ID: ""},
		{ID: "muse-spark-1.3-contributor"},
	}}
	deps := accountDeps(t, fake)

	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"models", "list"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("exit = %d: %s", code, stderr.String())
	}
	if strings.Contains(stdout.String(), " [qg] ctx=0 out=0 - \n") {
		t.Fatalf("empty live id must not render a blank model row:\n%s", stdout.String())
	}

	stdout.Reset()
	stderr.Reset()
	if code := runWithDeps([]string{"models", "list", "--json"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("json exit = %d: %s", code, stderr.String())
	}
	var payload struct {
		Models []map[string]any `json:"models"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatalf("JSON decode: %v\n%s", err, stdout.String())
	}
	for _, model := range payload.Models {
		if id, _ := model["id"].(string); id == "" {
			t.Fatalf("empty live id must not appear in JSON:\n%s", stdout.String())
		}
	}
}

func TestRunModelsListSkipsKnownNonConversationLiveModels(t *testing.T) {
	fake := &fakeQGAccount{models: []qgaccount.ModelInfo{
		{ID: "gpt-realtime-mini", DisplayName: strPtr("GPT Realtime Mini")},
		{ID: "muse-spark-1.3-contributor"},
	}}
	deps := accountDeps(t, fake)

	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"models", "list", "--provider", "qg"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("exit = %d: %s", code, stderr.String())
	}
	out := stdout.String()
	if strings.Contains(out, "gpt-realtime-mini") {
		t.Fatalf("non-conversation live model must not appear:\n%s", out)
	}
	if !strings.Contains(out, "muse-spark-1.3-contributor") {
		t.Fatalf("conversation models must stay listed:\n%s", out)
	}
}

func TestRunModelsListNormalizesLiveModelIDs(t *testing.T) {
	fake := &fakeQGAccount{models: []qgaccount.ModelInfo{
		{ID: "   "},
		{ID: " muse-spark-1.3-contributor "},
		{ID: "qg-live-only-test-model"},
		{ID: "  qg-live-only-test-model  ", DisplayName: strPtr("Live Only Test Model")},
	}}
	deps := accountDeps(t, fake)

	modelRows := func(out string) map[string]int {
		rows := map[string]int{}
		for _, line := range strings.Split(out, "\n") {
			marker := strings.Index(line, " [qg] ")
			if marker < 0 {
				continue
			}
			rows[strings.TrimSpace(line[:marker])]++
		}
		return rows
	}

	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"models", "list"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("exit = %d: %s", code, stderr.String())
	}
	rows := modelRows(stdout.String())
	want := map[string]int{"": 0, "muse-spark-1.3-contributor": 1, "qg-live-only-test-model": 1}
	for id, count := range want {
		if rows[id] != count {
			t.Fatalf("model id %q must appear %d time(s), got %d: %v\n%s", id, count, rows[id], rows, stdout.String())
		}
	}

	stdout.Reset()
	stderr.Reset()
	if code := runWithDeps([]string{"models", "list", "--provider", "qg"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("--provider qg exit = %d: %s", code, stderr.String())
	}
	rows = modelRows(stdout.String())
	if rows["muse-spark-1.3-contributor"] != 1 || rows["qg-live-only-test-model"] != 1 || rows[""] != 0 {
		t.Fatalf("padded, blank and duplicate live ids must collapse under --provider qg: %v\n%s", rows, stdout.String())
	}
}

func TestRunModelsListKeepsFirstOccurrenceOfDuplicateLiveID(t *testing.T) {
	fake := &fakeQGAccount{models: []qgaccount.ModelInfo{
		{
			ID:            "qg-live-only-test-model",
			DisplayName:   strPtr("First"),
			ContextLength: int64Ptr(8192),
			Pricing:       qgaccount.ModelPricing{Currency: "USD", Input: "0.25", Output: "1.00"},
		},
		{
			ID:            "qg-live-only-test-model",
			DisplayName:   strPtr("Second"),
			ContextLength: int64Ptr(16384),
			Pricing:       qgaccount.ModelPricing{Currency: "USD", Input: "0.99", Output: "2.00"},
		},
	}}
	deps := accountDeps(t, fake)

	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"models", "list"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("exit = %d: %s", code, stderr.String())
	}
	out := stdout.String()
	if strings.Count(out, "qg-live-only-test-model [qg]") != 1 {
		t.Fatalf("duplicate live id must list once:\n%s", out)
	}
	if !strings.Contains(out, "First") || !strings.Contains(out, "ctx=8192") {
		t.Fatalf("first occurrence must win the snapshot row:\n%s", out)
	}
	if strings.Contains(out, "0.99") {
		t.Fatalf("row must not mix second occurrence metadata:\n%s", out)
	}

	stdout.Reset()
	stderr.Reset()
	if code := runWithDeps([]string{"models", "list", "--json"}, &stdout, &stderr, deps); code != exitSuccess {
		t.Fatalf("json exit = %d: %s", code, stderr.String())
	}
	var payload struct {
		Models []map[string]any `json:"models"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatalf("JSON decode: %v\n%s", err, stdout.String())
	}
	for _, model := range payload.Models {
		if id, _ := model["id"].(string); id != "qg-live-only-test-model" {
			continue
		}
		if model["displayName"] != "First" || model["contextWindow"] != float64(8192) {
			t.Fatalf("first occurrence must win the JSON entry: displayName %v, contextWindow %v", model["displayName"], model["contextWindow"])
		}
		if model["context_length"] != model["contextWindow"] {
			t.Fatalf("contextWindow %v must match context_length %v", model["contextWindow"], model["context_length"])
		}
	}
}

func TestMergeAccountModelsSkipsDeprecatedRegistryIDs(t *testing.T) {
	deprecatedEntry := modelregistry.ModelEntry{
		ID:            "qg-old-deprecated-model",
		DisplayName:   "Old Deprecated Model",
		APIModel:      "qg-old-deprecated-model",
		Provider:      modelregistry.ProviderQG,
		APIProviders:  []modelregistry.ProviderKind{modelregistry.ProviderQG, modelregistry.ProviderOpenAICompatible},
		ContextLimits: modelregistry.ContextLimits{ContextWindow: 128_000},
		Capabilities:  modelregistry.ModelCapabilities{modelregistry.ModelCapabilityChat},
		Cost: modelregistry.ModelCost{
			Currency:           "USD",
			Unit:               "per_1m_tokens",
			InputPerMillion:    0.1,
			OutputPerMillion:   0.2,
			Source:             "test",
			SourceLastVerified: "2026-01-01",
		},
		Status:  modelregistry.ModelStatusDeprecated,
		Aliases: []string{"qg:qg-old-deprecated-model"},
	}
	registry, err := modelregistry.NewRegistry([]modelregistry.ModelEntry{deprecatedEntry})
	if err != nil {
		t.Fatalf("registry build: %v", err)
	}
	models, err := qgcommands.ModelSnapshots(registry, qgcommands.ModelSnapshotOptions{})
	if err != nil {
		t.Fatalf("snapshots: %v", err)
	}
	if len(models) != 0 {
		t.Fatalf("deprecated entry must not be listed without --include-deprecated, got %v", models)
	}

	out := mergeAccountModels(registry, models, []qgaccount.ModelInfo{{ID: "qg-old-deprecated-model"}}, "")
	for _, model := range out {
		if model.ID == "qg-old-deprecated-model" {
			t.Fatalf("gateway-listed id of a deprecated registry model must not be appended as active")
		}
	}
}

func sortedStringKeys(entry map[string]any) []string {
	keys := make([]string, 0, len(entry))
	for key := range entry {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func stringListValues(value any) []string {
	list, _ := value.([]any)
	names := make([]string, 0, len(list))
	for _, item := range list {
		if name, _ := item.(string); name != "" {
			names = append(names, name)
		}
	}
	return names
}

func TestRunModelsJSONPublishesTheOfferedReasoningEfforts(t *testing.T) {
	var live []qgaccount.ModelInfo
	if err := json.Unmarshal([]byte(`[
		{"id":"glm-5.2"},
		{"id":"kimi-k3"},
		{"id":"deepseek-v4-pro","capabilities":{"reasoning":true}},
		{"id":"glm-5.3","capabilities":{"reasoning":true},"reasoning_efforts":["low","high"]},
		{"id":"qg-live-reasoner","capabilities":{"reasoning":true}},
		{"id":"qg-live-levels","capabilities":{"reasoning":true},"supported_reasoning_levels":[{"effort":"medium"}]},
		{"id":"qg-live-levels-only","supported_reasoning_levels":[{"effort":"medium"}]},
		{"id":"qg-live-none","capabilities":{"reasoning":true},"reasoning_efforts":[]},
		{"id":"qg-live-plain","capabilities":{"reasoning":false}},
		{"id":"qg-live-root","reasoning":true},
		{"id":"qg-live-params","supported_parameters":["tools","reasoning_effort"]}
	]`), &live); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := runWithDeps([]string{"models", "list", "--json"}, &stdout, &stderr, accountDeps(t, &fakeQGAccount{models: live})); code != exitSuccess {
		t.Fatalf("exit = %d: %s", code, stderr.String())
	}
	var payload struct {
		Models []struct {
			ID               string   `json:"id"`
			ReasoningEfforts []string `json:"reasoningEfforts"`
			Capabilities     []string `json:"capabilities"`
		} `json:"models"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatalf("decode: %v\n%s", err, stdout.String())
	}
	got := map[string]string{}
	for _, model := range payload.Models {
		got[model.ID] = strings.Join(model.ReasoningEfforts, ",")
		if len(model.ReasoningEfforts) > 0 && !slices.Contains(model.Capabilities, "reasoning") {
			t.Errorf("%s offers %v but capabilities %v lack reasoning", model.ID, model.ReasoningEfforts, model.Capabilities)
		}
	}
	for id, want := range map[string]string{
		"glm-5.2":             "minimal,low,medium,high",
		"deepseek-v4-pro":     "low,high,max",
		"kimi-k3":             "low,medium,high,xhigh,max",
		"glm-5.3":             "low,high",
		"qg-live-reasoner":    "low,medium,high,xhigh,max",
		"qg-live-levels":      "medium",
		"qg-live-levels-only": "medium",
		"qg-live-none":        "",
		"qg-live-plain":       "",
		"qg-live-root":        "low,medium,high,xhigh,max",
		"qg-live-params":      "low,medium,high,xhigh,max",
	} {
		if got[id] != want {
			t.Errorf("%s reasoningEfforts = %q, want %q", id, got[id], want)
		}
	}
}
