package providerconnect

import (
	"context"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
)

var (
	ErrAPIKeyUnavailable   = i18n.LocalizedError{Key: i18n.ProviderconnectErrAPIKeyUnavailable}
	ErrSecureStoreRequired = i18n.LocalizedError{Key: i18n.ProviderconnectErrSecureStoreRequired}
	ErrUnknownProvider     = i18n.LocalizedError{Key: i18n.ProviderconnectErrUnknownProvider}
	ErrNotConnected        = i18n.LocalizedError{Key: i18n.ProviderconnectErrNotConnected}
	ErrNotAnOfficialClient = i18n.LocalizedError{Key: i18n.ProviderconnectErrNotAnOfficialClient}
)

type Method string

const (
	MethodAPIKey Method = "api-key"
	MethodOAuth  Method = "oauth"
	// MethodAgent is a login held by an official client that qg drives over ACP.
	MethodAgent Method = "agent"
)

type State string

const (
	StateConnected    State = "connected"
	StateExpired      State = "expired"
	StateMissing      State = "missing"
	StateBindingError State = "binding-error"
	// StateInstalled means an official client binary was found on PATH. The
	// login lives inside that client and is only known by starting it, so
	// this is explicitly not "connected": the session was never verified.
	StateInstalled State = "installed"
)

// Usable reports whether a profile with this state may be offered for use.
// An installed official client counts: signs-in is verified by using it.
func (s State) Usable() bool { return s == StateConnected || s == StateInstalled }

type Option struct {
	CatalogID      string
	Name           string
	APIKey         bool
	CustomBaseURL  bool
	DefaultBaseURL string
	Recommended    bool
	// Agent is set for an official client: connecting it needs no key, only the
	// client installed and signed in.
	Agent bool
}

// AgentRequest connects an official client that the user installed.
type AgentRequest struct {
	CatalogID string
	Name      string
	// AuthMethod picks one of the client's login methods when it offers several.
	AuthMethod string
	Account    string
	Activate   bool
}

type APIKeyRequest struct {
	CatalogID string
	Name      string
	BaseURL   string
	Key       string
	Model     string
	Activate  bool
}

type Result struct {
	Name      string
	CatalogID string
	Method    Method
	Model     string
	ModelName string
	Active    bool
}

type ProviderStatus struct {
	Name      string
	CatalogID string
	Label     string
	Method    Method
	State     State
	Model     string
	Active    bool
	Detail    string
}

type Connector interface {
	Options() []Option
	ConnectAPIKey(ctx context.Context, request APIKeyRequest) (Result, error)
	ConnectAgent(ctx context.Context, request AgentRequest) (Result, error)
	Disconnect(name string) (Result, error)
	Status() ([]ProviderStatus, error)
	Profiles() ([]config.ProviderProfile, error)
	AgentAvailability() map[string]State
}
