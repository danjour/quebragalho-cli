package providerconnect

import (
	"context"
	"errors"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
)

var (
	ErrAPIKeyUnavailable   = errors.New("este provedor não aceita chave de API")
	ErrSecureStoreRequired = errors.New("não foi possível guardar a credencial no cofre seguro; nada foi salvo")
	ErrUnknownProvider     = errors.New("provedor desconhecido")
	ErrNotConnected        = errors.New("provedor não está conectado")
)

type Method string

const (
	MethodAPIKey Method = "api-key"
	MethodOAuth  Method = "oauth"
)

type State string

const (
	StateConnected    State = "connected"
	StateExpired      State = "expired"
	StateMissing      State = "missing"
	StateBindingError State = "binding-error"
)

type Option struct {
	CatalogID      string
	Name           string
	APIKey         bool
	CustomBaseURL  bool
	DefaultBaseURL string
	Recommended    bool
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
	Disconnect(name string) (Result, error)
	Status() ([]ProviderStatus, error)
	Profiles() ([]config.ProviderProfile, error)
}
