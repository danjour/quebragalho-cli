package providercatalog

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"unicode"

	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
)

type Transport string

const (
	TransportOpenAI           Transport = "openai"
	TransportOpenAICompatible Transport = "openai-compatible"
	TransportAnthropic        Transport = "anthropic"
	TransportGoogle           Transport = "google"
	// TransportACPAgent is an official client the user installed, driven over
	// the Agent Client Protocol. The client holds the login and makes the model
	// calls; QG holds no credential for it.
	TransportACPAgent Transport = "acp-agent"
)

// Agent says how to run an official client in ACP mode. Command is looked up on
// PATH and Args are fixed: a project config cannot change what gets executed.
type Agent struct {
	Command string
	Args    []string
	// InstallHint tells the user how to get the client.
	InstallHint string
	// LoginHint tells the user how to sign in with the client itself.
	LoginHint      string
	InstallHintKey i18n.Key
	LoginHintKey   i18n.Key
	InstallNPM     string
	InstallUnix    string
	InstallWindows string
	AuthMethod     string
	LoginCommand   string
	LoginArgs      []string
	UsageArgs      []string
	UsageFormat    string
	ModelsArgs     []string
	ModelsFormat   string
}

type OAuthMethod struct {
	Preset       string
	Transport    Transport
	BaseURL      string
	DefaultModel string
	Models       []string
}

type APIFormat string

const (
	APIFormatOpenAIChatCompletions APIFormat = "chat-completions"
	APIFormatOpenAIResponses       APIFormat = "responses"
	APIFormatAnthropicMessages     APIFormat = "messages"
	APIFormatGoogleGenerateContent APIFormat = "generate-content"
)

var ErrUnknownProvider = errors.New("unknown provider")

const KeyEnvHint = "QG_API_KEY (or QUEBRAGALHO_API_KEY)"

func DisplayKeyEnv(name string) string {
	switch strings.TrimSpace(name) {
	case "QG_API_KEY", "QUEBRAGALHO_API_KEY":
		return KeyEnvHint
	default:
		return strings.TrimSpace(name)
	}
}

const QGID = "qg"

type Descriptor struct {
	ID                  string
	Name                string
	Transport           Transport
	DefaultBaseURL      string
	DefaultModel        string
	AuthEnvVars         []string
	CustomHeaders       map[string]string
	RequiresAuth        bool
	UsesAmbientAuth     bool
	Public              bool
	Local               bool
	SupportedAPIFormats []APIFormat
	Aliases             []string

	Recommended bool

	APIKey              bool
	CustomBaseURL       bool
	OAuth               *OAuthMethod
	OAuthUnavailable    string
	OAuthUnavailableKey i18n.Key
	// Agent is set for account login through an official client.
	Agent *Agent
}

func RuntimeSupported(descriptor Descriptor) bool {
	switch descriptor.Transport {
	case TransportOpenAI, TransportOpenAICompatible, TransportAnthropic, TransportGoogle, TransportACPAgent:
		return true
	default:
		return false
	}
}

func RuntimeUnsupportedReason(descriptor Descriptor) string {
	if RuntimeSupported(descriptor) {
		return ""
	}
	return "provider transport not implemented yet"
}

const anthropicOAuthUnavailable = "O login com a conta do Claude não está disponível: a Anthropic bloqueia o uso da assinatura fora dos apps dela. Use uma chave de API da Anthropic."

const xaiOAuthUnavailable = "O login com a conta do xAI ainda não é suportado. Use uma chave de API da xAI."

var descriptors = []Descriptor{
	recommended(withAPIKey(openAICompat(QGID, "Quebra Galho", "https://api.quebragalho.dev/v1", "muse-spark-1.3-contributor", []string{"QUEBRAGALHO_API_KEY"}, "quebragalho", "quebra-galho"))),
	withAPIKey(openAI("openai", "OpenAI", "https://api.openai.com/v1", "gpt-4.1", []string{"OPENAI_API_KEY"})),
	withOAuthUnavailableKey(withOAuthUnavailable(withAPIKey(anthropic("anthropic", "Anthropic", "https://api.anthropic.com", "claude-sonnet-4-5", []string{"ANTHROPIC_API_KEY"}, "claude")), anthropicOAuthUnavailable), i18n.ProvidercatalogOAuthUnavailableAnthropic),
	withAPIKey(google("google", "Google Gemini", "https://generativelanguage.googleapis.com", "gemini-2.5-pro", []string{"GEMINI_API_KEY", "GOOGLE_API_KEY"}, "gemini", "google-gemini")),
	withAPIKey(openAICompat("openrouter", "OpenRouter", "https://openrouter.ai/api/v1", "openai/gpt-4.1", []string{"OPENROUTER_API_KEY"}, "open-router")),
	withOAuthUnavailableKey(withOAuthUnavailable(withAPIKey(openAICompat("xai", "xAI", "https://api.x.ai/v1", "grok-4", []string{"XAI_API_KEY"}, "grok", "x-ai")), xaiOAuthUnavailable), i18n.ProvidercatalogOAuthUnavailableXAI),
	withAPIKey(openAICompat("groq", "Groq", "https://api.groq.com/openai/v1", "llama-3.3-70b-versatile", []string{"GROQ_API_KEY"})),
	withAPIKey(openAICompat("deepseek", "DeepSeek", "https://api.deepseek.com/v1", "deepseek-chat", []string{"DEEPSEEK_API_KEY"})),
	withAPIKey(openAICompat("mistral", "Mistral", "https://api.mistral.ai/v1", "mistral-large-latest", []string{"MISTRAL_API_KEY"}, "mistral-ai")),
	customOpenAICompatible(),
	officialAgent("claude-agent", "Claude", Agent{
		Command:        "claude-agent-acp",
		InstallHint:    "npm install -g @agentclientprotocol/claude-agent-acp, e entre na sua conta com `claude-agent-acp --cli auth login`",
		LoginHint:      "rode `claude-agent-acp --cli auth login` e entre na sua conta",
		InstallHintKey: i18n.FinalACPHintInstallClaude,
		LoginHintKey:   i18n.FinalACPHintLoginClaude,
		InstallNPM:     "@agentclientprotocol/claude-agent-acp",
		LoginCommand:   "claude-agent-acp",
		LoginArgs:      []string{"--cli", "auth", "login"},
	}),
	officialAgent("codex-agent", "Codex", Agent{
		Command:        "codex-acp",
		InstallHint:    "npm install -g @agentclientprotocol/codex-acp, e entre pelo /connect",
		LoginHint:      "entre pelo /connect (abre o navegador) ou rode `qg providers connect codex-agent --auth-method chat-gpt`",
		InstallHintKey: i18n.FinalACPHintInstallCodex,
		LoginHintKey:   i18n.FinalACPHintLoginCodex,
		InstallNPM:     "@agentclientprotocol/codex-acp",
		AuthMethod:     "chat-gpt",
	}),
	officialAgent("gemini-agent", "Gemini", Agent{
		Command:        "gemini",
		Args:           []string{"--acp"},
		InstallHint:    "npm install -g @google/gemini-cli",
		LoginHint:      "entre pelo /connect (abre o navegador) ou rode `qg providers connect gemini-agent --auth-method oauth-personal`",
		InstallHintKey: i18n.FinalACPHintInstallGemini,
		LoginHintKey:   i18n.FinalACPHintLoginGemini,
		InstallNPM:     "@google/gemini-cli",
		AuthMethod:     "oauth-personal",
	}),
	officialAgent("grok-agent", "Grok", Agent{
		Command:        "grok",
		Args:           []string{"agent", "stdio"},
		InstallHint:    "curl -fsSL https://x.ai/cli/install.sh | bash, e entre na sua conta com `grok login`",
		LoginHint:      "rode `grok login` e entre na sua conta",
		InstallHintKey: i18n.FinalACPHintInstallGrok,
		LoginHintKey:   i18n.FinalACPHintLoginGrok,
		InstallUnix:    "curl -fsSL https://x.ai/cli/install.sh | bash",
		InstallWindows: "irm https://x.ai/cli/install.ps1 | iex",
		LoginCommand:   "grok",
		LoginArgs:      []string{"login"},
	}),
	officialAgent("antigravity-agent", "Antigravity", Agent{
		Command:        "agy",
		Args:           []string{"acp"},
		InstallHint:    "instale o Antigravity e entre na sua conta com `agy login`",
		LoginHint:      "rode `agy login` e entre na sua conta",
		InstallHintKey: i18n.FinalACPHintInstallAntigravity,
		LoginHintKey:   i18n.FinalACPHintLoginAntigravity,
		InstallUnix:    "curl -fsSL https://antigravity.google/cli/install.sh | bash",
		InstallWindows: "irm https://antigravity.google/cli/install.ps1 | iex",
		LoginCommand:   "agy",
		LoginArgs:      []string{"login"},
		UsageArgs:      []string{"usage", "--json"},
		UsageFormat:    "antigravity-json",
	}),
	officialAgent("devin-agent", "Devin", Agent{
		Command:        "devin",
		Args:           []string{"acp"},
		ModelsArgs:     []string{"models", "list", "--format", "json", "--process-model", "in-process"},
		ModelsFormat:   "devin-models-json",
		InstallHint:    "instale o Devin CLI e entre na sua conta com `devin auth login`",
		LoginHint:      "rode `devin auth login` e entre na sua conta",
		InstallHintKey: i18n.FinalACPHintInstallDevin,
		LoginHintKey:   i18n.FinalACPHintLoginDevin,
		InstallUnix:    "curl -fsSL https://cli.devin.ai/install.sh | bash",
		InstallWindows: "irm https://cli.devin.ai/install.ps1 | iex",
		LoginCommand:   "devin",
		LoginArgs:      []string{"auth", "login"},
	}),
}

func All() []Descriptor {
	copied := make([]Descriptor, 0, len(descriptors))
	for _, descriptor := range descriptors {
		copied = append(copied, cloneDescriptor(descriptor))
	}
	return copied
}

func Get(id string) (Descriptor, bool) {
	normalized := NormalizeID(id)
	for _, descriptor := range descriptors {
		if descriptor.ID == normalized {
			return cloneDescriptor(descriptor), true
		}
		for _, alias := range descriptor.Aliases {
			if NormalizeID(alias) == normalized {
				return cloneDescriptor(descriptor), true
			}
		}
	}
	return Descriptor{}, false
}

func Require(id string) (Descriptor, error) {
	normalized := NormalizeID(id)
	descriptor, ok := Get(normalized)
	if !ok {
		return Descriptor{}, fmt.Errorf("%w %q", ErrUnknownProvider, normalized)
	}
	return descriptor, nil
}

func NormalizeID(id string) string {
	var builder strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(id)) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			builder.WriteRune(r)
			lastDash = false
		default:
			if builder.Len() > 0 && !lastDash {
				builder.WriteByte('-')
				lastDash = true
			}
		}
	}
	return strings.Trim(builder.String(), "-")
}
func recommended(descriptor Descriptor) Descriptor {
	descriptor.Recommended = true
	return descriptor
}

func withAPIKey(descriptor Descriptor) Descriptor {
	descriptor.APIKey = true
	return descriptor
}

func withOAuthUnavailable(descriptor Descriptor, reason string) Descriptor {
	descriptor.OAuthUnavailable = reason
	return descriptor
}

func withOAuthUnavailableKey(descriptor Descriptor, key i18n.Key) Descriptor {
	descriptor.OAuthUnavailableKey = key
	return descriptor
}

func (descriptor Descriptor) OAuthUnavailableText() string {
	if descriptor.OAuthUnavailableKey != "" {
		return i18n.T(descriptor.OAuthUnavailableKey)
	}
	return descriptor.OAuthUnavailable
}

func (descriptor Descriptor) DisplayName() string {
	if descriptor.ID == "custom" {
		return i18n.T(i18n.ProvidercatalogCustomName)
	}
	return descriptor.Name
}

// officialAgent describes an account login handled entirely by the user's own
// official client. The model is chosen inside that client.
func officialAgent(id string, name string, agent Agent) Descriptor {
	return Descriptor{
		ID:              id,
		Name:            name,
		Transport:       TransportACPAgent,
		DefaultModel:    AgentDefaultModel,
		UsesAmbientAuth: true,
		Agent:           &agent,
	}
}

// AgentDefaultModel is the model name of an official client profile: the
// client decides which model answers.
const AgentDefaultModel = "default"

func (a Agent) InstallHintText() string {
	if a.InstallHintKey != "" {
		return i18n.T(a.InstallHintKey)
	}
	return a.InstallHint
}

func (a Agent) LoginHintText() string {
	if a.LoginHintKey != "" {
		return i18n.T(a.LoginHintKey)
	}
	return a.LoginHint
}

func (a Agent) InstallDisplay() string {
	if a.InstallNPM != "" {
		return "npm install -g " + a.InstallNPM
	}
	if runtime.GOOS == "windows" {
		if a.InstallWindows != "" {
			return a.InstallWindows
		}
	}
	return a.InstallUnix
}

func OfficialOrder() []string {
	return []string{"codex-agent", "claude-agent", "grok-agent", "antigravity-agent", "devin-agent"}
}

func customOpenAICompatible() Descriptor {
	descriptor := withAPIKey(openAICompat("custom", "Outro endpoint compatível com OpenAI", "", "", nil, "custom-openai-compatible", "outro"))
	descriptor.CustomBaseURL = true
	return descriptor
}

func openAI(id string, name string, baseURL string, model string, env []string, aliases ...string) Descriptor {
	return Descriptor{
		ID:                  id,
		Name:                name,
		Transport:           TransportOpenAI,
		DefaultBaseURL:      baseURL,
		DefaultModel:        model,
		AuthEnvVars:         env,
		RequiresAuth:        true,
		SupportedAPIFormats: []APIFormat{APIFormatOpenAIChatCompletions},
		Aliases:             aliases,
	}
}

func anthropic(id string, name string, baseURL string, model string, env []string, aliases ...string) Descriptor {
	return Descriptor{
		ID:                  id,
		Name:                name,
		Transport:           TransportAnthropic,
		DefaultBaseURL:      baseURL,
		DefaultModel:        model,
		AuthEnvVars:         env,
		RequiresAuth:        true,
		SupportedAPIFormats: []APIFormat{APIFormatAnthropicMessages},
		Aliases:             aliases,
	}
}

func google(id string, name string, baseURL string, model string, env []string, aliases ...string) Descriptor {
	return Descriptor{
		ID:                  id,
		Name:                name,
		Transport:           TransportGoogle,
		DefaultBaseURL:      baseURL,
		DefaultModel:        model,
		AuthEnvVars:         env,
		RequiresAuth:        true,
		SupportedAPIFormats: []APIFormat{APIFormatGoogleGenerateContent},
		Aliases:             aliases,
	}
}
func openAICompat(id string, name string, baseURL string, model string, env []string, aliases ...string) Descriptor {
	return Descriptor{
		ID:                  id,
		Name:                name,
		Transport:           TransportOpenAICompatible,
		DefaultBaseURL:      baseURL,
		DefaultModel:        model,
		AuthEnvVars:         env,
		RequiresAuth:        len(env) > 0,
		SupportedAPIFormats: []APIFormat{APIFormatOpenAIChatCompletions},
		Aliases:             aliases,
	}
}
func cloneDescriptor(descriptor Descriptor) Descriptor {
	descriptor.AuthEnvVars = append([]string{}, descriptor.AuthEnvVars...)
	descriptor.SupportedAPIFormats = append([]APIFormat{}, descriptor.SupportedAPIFormats...)
	descriptor.Aliases = append([]string{}, descriptor.Aliases...)
	if descriptor.CustomHeaders != nil {
		descriptor.CustomHeaders = copyStringMap(descriptor.CustomHeaders)
	}
	if descriptor.OAuth != nil {
		method := *descriptor.OAuth
		method.Models = append([]string{}, method.Models...)
		descriptor.OAuth = &method
	}
	if descriptor.Agent != nil {
		agent := *descriptor.Agent
		agent.Args = append([]string{}, agent.Args...)
		agent.LoginArgs = append([]string{}, agent.LoginArgs...)
		agent.UsageArgs = append([]string{}, agent.UsageArgs...)
		agent.ModelsArgs = append([]string{}, agent.ModelsArgs...)
		descriptor.Agent = &agent
	}
	return descriptor
}

func copyStringMap(values map[string]string) map[string]string {
	if values == nil {
		return nil
	}
	copied := make(map[string]string, len(values))
	for key, value := range values {
		copied[key] = value
	}
	return copied
}
