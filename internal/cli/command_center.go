package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"unicode"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/modelregistry"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providerconnect"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodelcatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgcommands"
)

type commandCenterOptions struct {
	json              bool
	provider          string
	transport         string
	includeDeprecated bool
}

type configSummary = qgcommands.ConfigSnapshot
type providerSummary = qgcommands.ProviderSnapshot
type modelSummary = qgcommands.ModelSnapshot
type providerCatalogSummary = qgcommands.ProviderCatalogSnapshot

func runConfig(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	options, help, err := parseCommandCenterArgs(args, false, false)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writeConfigHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}

	resolved, exitCode := resolveCommandCenterConfig(stderr, deps)
	if exitCode != exitSuccess {
		return exitCode
	}
	summary := summarizeConfig(resolved, deps.getenv)
	if options.json {
		if err := writePrettyJSON(stdout, summary); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprintln(stdout, formatConfigSummary(summary)); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func runProviders(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	command := "list"
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		command = strings.ToLower(strings.TrimSpace(args[0]))
		args = args[1:]
	}
	if command == "help" {
		if err := writeProvidersHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if command == "add" {
		return runProvidersAdd(args, stdout, stderr, deps)
	}
	if command == "connect" {
		return runProvidersConnect(args, stdout, stderr, deps)
	}
	if command == "accounts" {
		return runProvidersAccounts(args, stdout, stderr, deps)
	}
	if command == "disconnect" {
		return runProvidersDisconnect(args, stdout, stderr, deps)
	}
	if command == "check" {
		return runProvidersCheck(args, stdout, stderr, deps)
	}
	if command == "use" {
		return runProvidersUse(args, stdout, stderr, deps)
	}
	if command == "remove" || command == "rm" {
		return runProvidersRemove(args, stdout, stderr, deps)
	}
	if command == "rename" {
		return runProvidersRename(args, stdout, stderr, deps)
	}
	if command == "setup" {
		return runProvidersSetup(args, stdout, stderr, deps)
	}
	if command == "detect" {
		return runProvidersDetect(args, stdout, stderr, deps)
	}
	if command == "models" {
		return runProvidersModels(args, stdout, stderr, deps)
	}
	if command != "list" && command != "current" && command != "catalog" {
		return writeExecUsageError(stderr, fmt.Sprintf("unknown providers command %q", command))
	}
	options, help, err := parseCommandCenterArgs(args, false, command == "catalog")
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writeProvidersHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if command == "catalog" {
		catalog, err := listProviderCatalogSummaries(options)
		if err != nil {
			return writeExecUsageError(stderr, err.Error())
		}
		if options.json {
			if err := writePrettyJSON(stdout, map[string]any{"providers": catalog}); err != nil {
				return exitCrash
			}
			return exitSuccess
		}
		if _, err := fmt.Fprintln(stdout, formatProviderCatalogSummaries(catalog)); err != nil {
			return exitCrash
		}
		return exitSuccess
	}

	resolved, exitCode := resolveCommandCenterConfig(stderr, deps)
	if exitCode != exitSuccess {
		return exitCode
	}
	if command != "current" {
		for _, warning := range resolved.ProviderWarnings {
			fmt.Fprintln(stderr, "aviso:", warning)
		}
	}
	summary := summarizeConfig(resolved, deps.getenv)
	statuses, err := newProviderConnector(deps).ProfileStatuses(resolved.Providers, resolved.ActiveProvider)
	if err != nil {
		return writeAppError(stderr, err.Error(), exitCrash)
	}
	providers := providerListEntries(summary.Providers, statuses)
	if command == "current" {
		current := []providerListEntry{}
		for _, provider := range providers {
			if provider.Active {
				current = append(current, provider)
				break
			}
		}
		providers = current
	}
	if options.json {
		if command == "current" {
			var provider any
			if len(providers) > 0 {
				provider = providers[0]
			}
			if err := writePrettyJSON(stdout, map[string]any{"provider": provider}); err != nil {
				return exitCrash
			}
			return exitSuccess
		}
		if err := writePrettyJSON(stdout, map[string]any{"providers": providers}); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprintln(stdout, formatProviderSummaries(command, providers)); err != nil {
		return exitCrash
	}
	return exitSuccess
}

type providerListEntry struct {
	providerSummary
	Method string `json:"method,omitempty"`
	State  string `json:"state,omitempty"`
	Detail string `json:"stateDetail,omitempty"`
}

func providerListEntries(providers []providerSummary, statuses []providerconnect.ProviderStatus) []providerListEntry {
	byName := make(map[string]providerconnect.ProviderStatus, len(statuses))
	for _, status := range statuses {
		byName[strings.ToLower(status.Name)] = status
	}
	entries := make([]providerListEntry, 0, len(providers))
	for _, provider := range providers {
		entry := providerListEntry{providerSummary: provider}
		if status, ok := byName[strings.ToLower(strings.TrimSpace(provider.Name))]; ok {
			entry.Method = string(status.Method)
			entry.State = string(status.State)
			entry.Detail = status.Detail
		}
		entries = append(entries, entry)
	}
	return entries
}

func runModels(args []string, stdout io.Writer, stderr io.Writer, deps appDeps) int {
	if len(args) > 0 && (args[0] == "list" || args[0] == "ls") {
		args = args[1:]
	}
	options, help, err := parseCommandCenterArgs(args, true, false)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	if help {
		if err := writeModelsHelp(stdout); err != nil {
			return exitCrash
		}
		return exitSuccess
	}

	registry, err := modelregistry.DefaultRegistry()
	if err != nil {
		return writeAppError(stderr, err.Error(), exitCrash)
	}
	models, err := listModelSummaries(registry, options)
	if err != nil {
		return writeExecUsageError(stderr, err.Error())
	}
	live := loadLiveQGModels(stderr, deps)
	live = uniqueLiveModels(live)
	models = appendLiveOnlyModels(registry, models, live, options.provider)
	applyLiveReasoningEfforts(registry, models, live)
	if options.json {
		entries := snapshotMaps(models)
		if live != nil {
			mergeModelEntriesJSON(entries, live)
		}
		if err := writePrettyJSON(stdout, map[string]any{"models": entries}); err != nil {
			return exitCrash
		}
		return exitSuccess
	}
	if _, err := fmt.Fprintln(stdout, formatModelSummaries(models, live)); err != nil {
		return exitCrash
	}
	return exitSuccess
}

func resolveCommandCenterConfig(stderr io.Writer, deps appDeps) (config.ResolvedConfig, int) {
	workspaceRoot, err := resolveWorkspaceRoot("", deps)
	if err != nil {
		return config.ResolvedConfig{}, writeExecUsageError(stderr, err.Error())
	}
	resolved, err := deps.resolveConfig(workspaceRoot, config.Overrides{})
	if err != nil {
		return config.ResolvedConfig{}, writeAppError(stderr, err.Error(), exitProvider)
	}
	return resolved, exitSuccess
}

func parseCommandCenterArgs(args []string, allowModelFilters bool, allowProviderCatalogFilters bool) (commandCenterOptions, bool, error) {
	options := commandCenterOptions{}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch {
		case arg == "-h" || arg == "--help" || arg == "help":
			return options, true, nil
		case arg == "--json":
			options.json = true
		case allowModelFilters && arg == "--include-deprecated":
			options.includeDeprecated = true
		case allowModelFilters && arg == "--provider":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			options.provider = value
			index = next
		case allowModelFilters && strings.HasPrefix(arg, "--provider="):
			value, err := requiredInlineFlagValue(arg, "--provider")
			if err != nil {
				return options, false, err
			}
			options.provider = value
		case allowProviderCatalogFilters && arg == "--transport":
			value, next, err := nextFlagValue(args, index, arg)
			if err != nil {
				return options, false, err
			}
			options.transport = value
			index = next
		case allowProviderCatalogFilters && strings.HasPrefix(arg, "--transport="):
			value, err := requiredInlineFlagValue(arg, "--transport")
			if err != nil {
				return options, false, err
			}
			options.transport = value
		case strings.HasPrefix(arg, "-"):
			return options, false, execUsageError{fmt.Sprintf("unknown flag %q", arg)}
		default:
			return options, false, execUsageError{fmt.Sprintf("unexpected argument %q", arg)}
		}
	}
	return options, false, nil
}

func summarizeConfig(resolved config.ResolvedConfig, getenv func(string) string) configSummary {
	lang := i18n.Resolve(resolved.Preferences.Language, getenv)
	i18n.SetLanguage(lang)
	summary := qgcommands.ConfigSnapshotFromResolved(resolved)
	summary.Language = string(lang)
	logins := oauthLoggedInProviders()
	if len(logins) > 0 {
		for index := range summary.Providers {
			for _, profile := range resolved.Providers {
				if profile.Name == summary.Providers[index].Name {
					summary.Providers[index].OAuthLogin = providerHasOAuthLogin(profile, logins)
					break
				}
			}
		}
	}
	sort.SliceStable(summary.Providers, func(i int, j int) bool {
		if summary.Providers[i].Active != summary.Providers[j].Active {
			return summary.Providers[i].Active
		}
		return summary.Providers[i].Name < summary.Providers[j].Name
	})
	return summary
}

func listModelSummaries(registry modelregistry.Registry, options commandCenterOptions) ([]modelSummary, error) {
	summaries, err := qgcommands.ModelSnapshots(registry, qgcommands.ModelSnapshotOptions{
		Provider:          modelregistry.ProviderKind(strings.TrimSpace(strings.ToLower(options.provider))),
		IncludeDeprecated: options.includeDeprecated,
	})
	if err != nil {
		return nil, execUsageError{err.Error()}
	}
	sort.SliceStable(summaries, func(i int, j int) bool {
		if summaries[i].Provider == summaries[j].Provider {
			return summaries[i].ID < summaries[j].ID
		}
		return summaries[i].Provider < summaries[j].Provider
	})
	return summaries, nil
}

func listProviderCatalogSummaries(options commandCenterOptions) ([]providerCatalogSummary, error) {
	summaries, err := qgcommands.ProviderCatalogSnapshots(qgcommands.ProviderCatalogSnapshotOptions{
		Transport: options.transport,
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(summaries, func(i int, j int) bool {
		if summaries[i].Recommended != summaries[j].Recommended {
			return summaries[i].Recommended
		}
		return summaries[i].ID < summaries[j].ID
	})
	return summaries, nil
}

func formatConfigSummary(summary configSummary) string {
	lines := []string{
		"Config",
		"runtime: " + summary.Runtime,
		"active provider: " + displayCLIValue(summary.ActiveProvider, "none"),
		fmt.Sprintf("max turns: %d", summary.MaxTurns),
		"language: " + displayCLIValue(summary.Language, "pt-BR"),
		"providers:",
	}
	if len(summary.Providers) == 0 {
		lines = append(lines, "  (none)")
	}
	for _, provider := range summary.Providers {
		lines = append(lines, "  "+formatProviderLine(provider))
	}
	return strings.Join(lines, "\n")
}

func formatProviderSummaries(command string, providers []providerListEntry) string {
	title := "Providers"
	if command == "current" {
		title = "Provider"
	}
	lines := []string{title}
	if len(providers) == 0 {
		lines = append(lines, "  (none)")
		return strings.Join(lines, "\n")
	}
	for _, provider := range providers {
		if command == "current" {
			lines = append(lines,
				"name: "+displayCLIValue(provider.Name, "none"),
				"kind: "+displayCLIValue(provider.ProviderKind, "unknown"),
				"model: "+displayCLIValue(provider.Model, "none"),
				"api model: "+displayCLIValue(provider.APIModel, "unknown"),
				"base url: "+displayCLIValue(provider.BaseURL, "default"),
				"api key: "+providerCredentialState(provider.providerSummary),
			)
			if provider.Method != "" {
				lines = append(lines, "login: "+providerLoginLabel(provider), "estado: "+providerStateLabel(provider.State, provider.Detail))
			}
			if provider.Message != "" {
				lines = append(lines, "status: "+provider.Status+" - "+provider.Message)
			}
			continue
		}
		line := "  " + formatProviderLine(provider.providerSummary)
		if provider.Method != "" {
			line += " | login: " + providerLoginLabel(provider) + " | estado: " + providerStateLabel(provider.State, provider.Detail)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func providerLoginLabel(provider providerListEntry) string {
	label := providerMethodLabel(provider.Method)
	if account := strings.TrimSpace(provider.Account); account != "" && providerconnect.Method(provider.Method) == providerconnect.MethodAgent {
		return label + " (" + account + ")"
	}
	return label
}

func providerMethodLabel(method string) string {
	switch providerconnect.Method(method) {
	case providerconnect.MethodOAuth:
		return "conta (OAuth)"
	case providerconnect.MethodAgent:
		return "conta"
	}
	return "chave de API"
}

func providerStateLabel(state string, detail string) string {
	label := state
	switch providerconnect.State(state) {
	case providerconnect.StateConnected:
		label = "conectado"
	case providerconnect.StateInstalled:
		label = "instalado (sessão não verificada)"
	case providerconnect.StateExpired:
		label = "expirado"
	case providerconnect.StateMissing:
		label = "desconectado"
	case providerconnect.StateBindingError:
		label = "erro de vínculo"
	}
	if detail = strings.TrimSpace(detail); detail != "" {
		label += " (" + detail + ")"
	}
	return label
}

func formatProviderLine(provider providerSummary) string {
	marker := " "
	if provider.Active {
		marker = "*"
	}
	line := fmt.Sprintf("%s %s [%s] model=%s apiModel=%s api key: %s", marker, displayCLIValue(provider.Name, "none"), displayCLIValue(provider.ProviderKind, "unknown"), displayCLIValue(provider.Model, "none"), displayCLIValue(provider.APIModel, "unknown"), providerCredentialState(provider))
	if provider.Message != "" {
		line += " (" + provider.Status + ": " + provider.Message + ")"
	}
	return line
}

func formatProviderCatalogSummaries(providers []providerCatalogSummary) string {
	lines := []string{"Provider Catalog"}
	if len(providers) == 0 {
		lines = append(lines, "  (none)")
		return strings.Join(lines, "\n")
	}
	for _, provider := range providers {
		lines = append(lines, formatProviderCatalogLine(provider))
	}
	return strings.Join(lines, "\n")
}

func formatProviderCatalogLine(provider providerCatalogSummary) string {
	name := formatProviderCatalogValue(provider.Name, "unknown")
	prefix := "  id="
	if provider.Recommended {
		prefix = "  ★ id="
		name += " (recommended)"
	}
	lines := []string{
		fmt.Sprintf("%s%s name=%s",
			prefix,
			formatProviderCatalogValue(provider.ID, "unknown"),
			name,
		),
		fmt.Sprintf("    transport=%s defaultModel=%s",
			formatProviderCatalogValue(provider.Transport, "unknown"),
			formatProviderCatalogValue(provider.DefaultModel, "none"),
		),
		"    defaultBaseURL=" + formatProviderCatalogValue(provider.DefaultBaseURL, "none"),
	}
	if provider.RequiresAuth {
		lines = append(lines, "    authEnvVars="+formatProviderCatalogValue(strings.Join(provider.AuthEnvVars, ","), "none"))
	}
	lines = append(lines, fmt.Sprintf("    requiresAuth=%t local=%t runtimeSupported=%t",
		provider.RequiresAuth,
		provider.Local,
		provider.RuntimeSupported,
	))
	if provider.RuntimeSupported {
		lines = append(lines, "    setup: qg providers setup "+displayCLIValue(provider.ID, "unknown")+" --set-active")
	} else {
		lines = append(lines, "    unsupported: "+displayCLIValue(provider.RuntimeUnsupportedReason, "unknown"))
	}
	return strings.Join(lines, "\n")
}

func formatModelSummaries(models []modelSummary, live []qgaccount.ModelInfo) string {
	lines := []string{"Models"}
	if len(models) == 0 {
		lines = append(lines, "  (none)")
		return strings.Join(lines, "\n")
	}
	index := qgLiveByIndex(live)
	for _, model := range models {
		line := fmt.Sprintf("  %s [%s] ctx=%d out=%d - %s", model.ID, model.Provider, model.ContextWindow, model.MaxOutputTokens, model.DisplayName)
		if info, ok := index[model.ID]; ok {
			line += formatLiveModelSuffix(info)
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

func snapshotMaps(models []modelSummary) []map[string]any {
	entries := make([]map[string]any, 0, len(models))
	for _, model := range models {
		payload, err := json.Marshal(model)
		if err != nil {
			continue
		}
		var entry map[string]any
		if err := json.Unmarshal(payload, &entry); err != nil {
			continue
		}
		entries = append(entries, entry)
	}
	return entries
}

func loadLiveQGModels(stderr io.Writer, deps appDeps) []qgaccount.ModelInfo {
	client, code := resolveQGAccountClient(stderr, deps, true)
	if code != exitSuccess {
		return nil
	}
	ctx, stop := signalContext()
	defer stop()
	models, err := client.Models(ctx)
	if err != nil {
		return nil
	}
	return models
}

func appendLiveOnlyModels(registry modelregistry.Registry, models []modelSummary, live []qgaccount.ModelInfo, providerFilter string) []modelSummary {
	if len(live) == 0 {
		return models
	}
	filter := modelregistry.ProviderKind(strings.TrimSpace(strings.ToLower(providerFilter)))
	if filter != "" && filter != modelregistry.ProviderQG && filter != modelregistry.ProviderOpenAICompatible {
		return models
	}
	entries := registry.List(modelregistry.ListOptions{IncludeDeprecated: true})
	known := make(map[string]struct{}, len(entries))
	for _, entry := range entries {
		known[entry.ID] = struct{}{}
	}
	appended := make([]modelSummary, 0, len(live))
	for _, info := range live {
		info.ID = strings.TrimSpace(info.ID)
		if info.ID == "" || providermodelcatalog.IsKnownNonCodingModelID(info.ID) {
			continue
		}
		if !info.ConversationUsable() {
			continue
		}
		if _, ok := known[info.ID]; ok {
			continue
		}
		known[info.ID] = struct{}{}
		appended = append(appended, liveModelSnapshot(info))
	}
	if len(appended) == 0 {
		return models
	}
	models = append(models, appended...)
	sort.SliceStable(models, func(i, j int) bool {
		if models[i].Provider == models[j].Provider {
			return models[i].ID < models[j].ID
		}
		return models[i].Provider < models[j].Provider
	})
	return models
}

func applyLiveReasoningEfforts(registry modelregistry.Registry, models []modelSummary, live []qgaccount.ModelInfo) {
	index := qgLiveByIndex(live)
	for i := range models {
		info, ok := index[models[i].ID]
		if !ok {
			continue
		}
		effort, _ := registry.EffortModel(models[i].ID, modelregistry.ProviderKind(models[i].Provider))
		models[i].ReasoningEfforts = qgcommands.ReasoningEffortNames(effort.WithAPI(info.SupportsReasoning(), info.ReasoningLevels()).Offered())
	}
}

func liveModelSnapshot(info qgaccount.ModelInfo) modelSummary {
	displayName := info.ID
	if info.DisplayName != nil && strings.TrimSpace(*info.DisplayName) != "" {
		displayName = strings.TrimSpace(*info.DisplayName)
	}
	snapshot := modelSummary{
		ID:           info.ID,
		DisplayName:  displayName,
		Provider:     string(modelregistry.ProviderQG),
		APIModel:     info.ID,
		Status:       string(modelregistry.ModelStatusActive),
		Capabilities: liveSnapshotCapabilities(info),
	}
	if info.ContextLength != nil && *info.ContextLength > 0 {
		snapshot.ContextWindow = int(*info.ContextLength)
	}
	if info.MaxOutputTokens != nil && *info.MaxOutputTokens > 0 {
		snapshot.MaxOutputTokens = int(*info.MaxOutputTokens)
	}
	if info.Description != nil {
		snapshot.Description = strings.TrimSpace(*info.Description)
	}
	return snapshot
}

func liveSnapshotCapabilities(info qgaccount.ModelInfo) []string {
	caps := info.Capabilities
	names := []string{
		string(modelregistry.ModelCapabilityChat),
		string(modelregistry.ModelCapabilityStreaming),
	}
	if caps.Tools {
		names = append(names, string(modelregistry.ModelCapabilityToolCalling))
	}
	names = append(names, string(modelregistry.ModelCapabilitySystemPrompt))
	if caps.Vision {
		names = append(names, string(modelregistry.ModelCapabilityVision))
	}
	if info.SupportsReasoning() || len(info.ReasoningLevels()) > 0 {
		names = append(names, string(modelregistry.ModelCapabilityReasoning))
	}
	return names
}

func qgLiveByIndex(models []qgaccount.ModelInfo) map[string]qgaccount.ModelInfo {
	index := make(map[string]qgaccount.ModelInfo, len(models))
	for _, model := range models {
		if id := strings.TrimSpace(model.ID); id != "" {
			index[id] = model
		}
	}
	return index
}

func uniqueLiveModels(models []qgaccount.ModelInfo) []qgaccount.ModelInfo {
	seen := make(map[string]struct{}, len(models))
	unique := make([]qgaccount.ModelInfo, 0, len(models))
	for _, model := range models {
		model.ID = strings.TrimSpace(model.ID)
		if model.ID == "" {
			continue
		}
		if _, ok := seen[model.ID]; ok {
			continue
		}
		seen[model.ID] = struct{}{}
		unique = append(unique, model)
	}
	return unique
}

func enrichModelSnapshotJSON(entry map[string]any, live qgaccount.ModelInfo) {
	entry["pricing"] = live.Pricing
	entry["pricing_brl"] = live.PricingBRL
	entry["accepts_bonus"] = live.AcceptsBonus
	entry["offer"] = live.Offer
	entry["context_length"] = live.ContextLength
	entry["max_output_tokens"] = live.MaxOutputTokens
	entry["owned_by"] = live.OwnedBy
	if live.DisplayName != nil {
		entry["live_display_name"] = *live.DisplayName
	}
}

func formatLiveModelSuffix(live qgaccount.ModelInfo) string {
	parts := make([]string, 0, 4)
	if live.Pricing.Input != "" {
		parts = append(parts, fmt.Sprintf("in %s/%s out %s por 1M", live.Pricing.Input, live.Pricing.Currency, live.Pricing.Output))
	}
	if live.PricingBRL.Input != "" {
		parts = append(parts, fmt.Sprintf("R$ %s / R$ %s", live.PricingBRL.Input, live.PricingBRL.Output))
	}
	if live.AcceptsBonus {
		parts = append(parts, "aceita bônus")
	}
	if live.Offer != nil {
		offer := "oferta " + live.Offer.Type
		if live.Offer.DiscountPercent > 0 {
			offer = fmt.Sprintf("%s -%d%%", offer, live.Offer.DiscountPercent)
		}
		parts = append(parts, offer)
	}
	if names := liveCapabilityNames(live.Capabilities); names != "" {
		parts = append(parts, "recursos: "+names)
	}
	if live.Description != nil {
		if description := strings.TrimSpace(*live.Description); description != "" {
			parts = append(parts, description)
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return " · " + strings.Join(parts, " · ")
}

func liveCapabilityNames(caps qgaccount.ModelCapabilities) string {
	names := make([]string, 0, 3)
	if caps.Tools {
		names = append(names, "tools")
	}
	if caps.Vision {
		names = append(names, "vision")
	}
	if caps.Reasoning {
		names = append(names, "reasoning")
	}
	return strings.Join(names, ", ")
}

func mergeModelEntriesJSON(entries []map[string]any, live []qgaccount.ModelInfo) {
	index := qgLiveByIndex(live)
	for _, entry := range entries {
		id, _ := entry["id"].(string)
		if info, ok := index[id]; ok {
			enrichModelSnapshotJSON(entry, info)
		}
	}
}

func apiKeyState(set bool) string {
	if set {
		return "set"
	}
	return "not set"
}

func providerCredentialState(provider providerSummary) string {
	if provider.AgentLogin {
		return "not used (official client)"
	}
	if !provider.APIKeySet && provider.OAuthLogin {
		return "oauth login"
	}
	return apiKeyState(provider.APIKeySet)
}

func displayCLIValue(value string, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

func formatProviderCatalogValue(value string, fallback string) string {
	value = displayCLIValue(value, fallback)
	for _, r := range value {
		if unicode.IsSpace(r) || unicode.IsControl(r) || r == '"' {
			return strconv.Quote(value)
		}
	}
	return value
}

func writeConfigHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, `Uso:
  qg config [flags]

Inspeciona a configuração Go resolvida sem imprimir segredos.

Opções:
      --json      Imprime o resumo em JSON
  -h, --help      Mostra esta ajuda
`)
	return err
}

func writeModelsHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, `Uso:
  qg models list [flags]

Lista as entradas do registro de modelos do QG.

Opções:
      --json                  Imprime a lista de modelos em JSON
      --provider <provider>   Filtra por openai, anthropic, google ou
                              openai-compatible
      --include-deprecated    Inclui modelos descontinuados
  -h, --help                  Mostra esta ajuda
`)
	return err
}

func writeProvidersHelp(w io.Writer) error {
	_, err := fmt.Fprint(w, `Uso:
  qg providers current [flags]
  qg providers list [flags]
  qg providers catalog [flags]
  qg providers connect <catalog-id> [flags]
  qg providers disconnect <name> [--json]
  qg providers add <catalog-id> [flags]
  qg providers check [name] [flags]
  qg providers use <name> [flags]
  qg providers remove <name> [flags]
  qg providers rename <old> <new> [flags]
  qg providers setup <catalog-id> [flags]
  qg providers detect [flags]
  qg providers models [name] [flags]
  qg providers accounts list [<catalog-id>] [--json]
  qg providers accounts add <catalog-id> <nome> [--no-login]
  qg providers accounts login <catalog-id> <conta>
  qg providers accounts use <catalog-id> <conta|sistema>
  qg providers accounts rename <catalog-id> <conta> <novo-nome>
  qg providers accounts remove <catalog-id> <conta> [--yes]

Inspeciona perfis de provedor e descritores do catálogo sem imprimir
segredos. List mostra, para cada perfil, o login (conta ou chave de API) e o
estado (conectado, expirado, desconectado ou erro de vínculo).

Connect conecta um provedor do catálogo por chave de API e o deixa ativo;
vários provedores ficam conectados ao mesmo tempo e você troca de modelo
com /model. A chave é validada no provedor, nunca aparece na tela e só é
guardada no cofre de credenciais: se o cofre não estiver disponível, nada é
salvo. Provedores com URL própria também exigem --base-url.
Para entrar com a conta (assinatura), o qg usa o cliente oficial que você
instalou, sem se passar por ele: claude-agent, codex-agent, grok-agent,
antigravity-agent e devin-agent
rodam o cliente em modo ACP, que faz o login e as chamadas por conta própria.
O qg não guarda credencial desse login; ele só confere que o cliente está
instalado e com sessão aberta. O cliente roda as próprias ferramentas na pasta
do projeto, fora do isolamento do qg; o que ele pede para aprovar é recusado e
as ferramentas do qg não são oferecidas a ele.
Disconnect apaga o login e a chave guardados do perfil; o perfil continua
salvo e pode ser conectado de novo. Num cliente oficial ele remove o perfil
e não mexe no login do cliente.

Detect sonda runtimes locais em execução (Ollama, LM Studio) e mostra
comandos de adoção mais os próximos passos por provedor.
Models sonda o endpoint de listagem de modelos do provedor (ex.
/v1/models compatível com OpenAI) e lista os modelos servidos —
incluindo endpoints personalizados compatíveis com OpenAI/Anthropic —
então um provedor próprio não precisa de config por modelo.

Opções:
      --json                    Imprime o resumo em JSON
      --connectivity            Sonda o endpoint do provedor no providers check
      --transport <transport>   Filtra descritores do catálogo por transporte

Opções do connect:
      --api-key-stdin           Lê a chave de API da entrada padrão
      --base-url <url>          URL do endpoint (provedor custom)
      --name <name>             Nome do perfil (padrão: o id do catálogo)
      --model <model>           Modelo padrão do perfil
      --auth-method <id>        Método de login do cliente oficial, quando ele
                                oferece mais de um

Opções do add:
      --name <name>             Nome do perfil de provedor salvo
      --model <model>           Troca o modelo padrão do catálogo
      --base-url <url>          Troca a URL base padrão do catálogo
      --api-key-env <name>      Variável de ambiente com a chave de API
      --auth-header <header>    Nome personalizado do cabeçalho da chave de API
      --auth-scheme <scheme>    Prefixo do auth (ex. Bearer ou Token)
      --auth-header-value <v>   Cabeçalho de auth exato; salvo na config
      --header <key=value>      Cabeçalho personalizado do provedor; repetível
      --set-active              Ativa o provedor adicionado

Opções do setup:
      --name <name>             Nome planejado do perfil de provedor
      --model <model>           Modelo planejado (troca o padrão)
      --base-url <url>          URL base planejada (troca o padrão)
      --api-key-env <name>      Variável de ambiente planejada da chave de API
      --set-active              Inclui --set-active no comando add
  -h, --help                    Mostra esta ajuda
`)
	return err
}
