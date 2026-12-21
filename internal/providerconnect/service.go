package providerconnect

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/oauth"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providermodeldiscovery"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providers/acpagent"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providerurl"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
)

var (
	ErrEmptyKey          = i18n.LocalizedError{Key: i18n.ProviderconnectErrEmptyKey}
	ErrKeyValidation     = i18n.LocalizedError{Key: i18n.ProviderconnectErrKeyValidation}
	ErrBaseURLRequired   = i18n.LocalizedError{Key: i18n.ProviderconnectErrBaseURLRequired}
	ErrBaseURLNotAllowed = i18n.LocalizedError{Key: i18n.ProviderconnectErrBaseURLNotAllowed}
	ErrModelRequired     = i18n.LocalizedError{Key: i18n.ProviderconnectErrModelRequired}
	ErrInvalidName       = i18n.LocalizedError{Key: i18n.ProviderconnectErrInvalidName}
)

type KeyStore interface {
	Encrypted() bool
	Get(provider string) (string, bool, error)
	Set(provider string, key string) error
	Delete(provider string) (bool, error)
}

type KeyValidator func(ctx context.Context, profile config.ProviderProfile) ([]string, error)

type Options struct {
	ConfigPath  func() (string, error)
	KeyStore    func(dir string) (KeyStore, error)
	OAuthStore  func() (*oauth.Store, error)
	ValidateKey KeyValidator
	// ProbeAgent starts an official client and checks it is signed in;
	// acpagent.Probe by default.
	ProbeAgent func(ctx context.Context, options acpagent.Options, authMethod string) (acpagent.ProbeResult, error)
	// LookPath finds an official client's command; exec.LookPath by default.
	LookPath func(string) (string, error)
	Getenv   func(string) string
	Now      func() time.Time
}

type Service struct {
	options Options
}

var _ Connector = (*Service)(nil)

func New(options Options) *Service {
	if options.Now == nil {
		options.Now = time.Now
	}
	if options.Getenv == nil {
		options.Getenv = os.Getenv
	}
	if options.ConfigPath == nil {
		options.ConfigPath = config.DefaultUserConfigPath
	}
	if options.KeyStore == nil {
		options.KeyStore = CredentialKeyStore
	}
	now := options.Now
	if options.OAuthStore == nil {
		options.OAuthStore = func() (*oauth.Store, error) {
			return oauth.NewStore(oauth.StoreOptions{Now: now})
		}
	}
	if options.ValidateKey == nil {
		options.ValidateKey = DiscoveryValidator("")
	}
	if options.ProbeAgent == nil {
		options.ProbeAgent = acpagent.Probe
	}
	if options.LookPath == nil {
		options.LookPath = exec.LookPath
	}
	return &Service{options: options}
}

func CredentialKeyStore(dir string) (KeyStore, error) {
	store, err := config.ProviderKeyStoreAt(dir)
	if err != nil {
		return nil, err
	}
	return store, nil
}

func DiscoveryValidator(userAgent string) KeyValidator {
	client := &http.Client{
		Timeout:       15 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	return func(ctx context.Context, profile config.ProviderProfile) ([]string, error) {
		models, err := providermodeldiscovery.Discover(ctx, profile, providermodeldiscovery.Options{HTTPClient: client, UserAgent: userAgent})
		if err != nil {
			return nil, err
		}
		ids := make([]string, 0, len(models))
		for _, model := range models {
			if id := strings.TrimSpace(model.ID); id != "" {
				ids = append(ids, id)
			}
		}
		return ids, nil
	}
}

func (s *Service) Options() []Option {
	descriptors := providercatalog.All()
	options := make([]Option, 0, len(descriptors))
	for _, descriptor := range descriptors {
		if !descriptor.APIKey && descriptor.Agent == nil {
			continue
		}
		options = append(options, Option{
			CatalogID:      descriptor.ID,
			Name:           descriptor.DisplayName(),
			APIKey:         descriptor.APIKey,
			CustomBaseURL:  descriptor.CustomBaseURL,
			DefaultBaseURL: descriptor.DefaultBaseURL,
			Recommended:    descriptor.Recommended,
			Agent:          descriptor.Agent != nil,
		})
	}
	return options
}

func IsLoginRequired(err error) bool {
	var loginErr *acpagent.LoginRequiredError
	return errors.As(err, &loginErr)
}

func (s *Service) AgentAvailability() map[string]State {
	states := map[string]State{}
	descriptors := providercatalog.All()
	configPath, err := s.options.ConfigPath()
	var saved map[string]bool
	if err == nil {
		if cfg, readErr := readUserConfig(configPath); readErr == nil {
			saved = map[string]bool{}
			for _, profile := range namedProfiles(cfg.Providers) {
				if descriptor, ok := providercatalog.Get(profile.CatalogID); ok && descriptor.Agent != nil {
					saved[descriptor.ID] = true
				}
			}
		}
	}
	for _, descriptor := range descriptors {
		if descriptor.Agent == nil {
			continue
		}
		if _, err := s.options.LookPath(descriptor.Agent.Command); err != nil {
			states[descriptor.ID] = StateMissing
			continue
		}
		if saved != nil && saved[descriptor.ID] {
			states[descriptor.ID] = StateConnected
			continue
		}
		states[descriptor.ID] = StateInstalled
	}
	return states
}

// ConnectAgent connects an official client the user installed and signed in
// to. Nothing is stored but the profile: the client keeps the login.
func (s *Service) ConnectAgent(ctx context.Context, request AgentRequest) (Result, error) {
	descriptor, err := lookupDescriptor(request.CatalogID)
	if err != nil {
		return Result{}, err
	}
	if descriptor.Agent == nil {
		return Result{}, fmt.Errorf("%w: %s", ErrNotAnOfficialClient, descriptor.DisplayName())
	}
	name, err := connectProfileName(request.Name, descriptor)
	if err != nil {
		return Result{}, err
	}
	spec, err := acpagent.SpecFor(descriptor, request.AuthMethod)
	if err != nil {
		return Result{}, err
	}
	configPath, err := s.options.ConfigPath()
	if err != nil {
		return Result{}, err
	}
	previous, err := readUserConfig(configPath)
	if err != nil {
		return Result{}, err
	}
	account := strings.TrimSpace(request.Account)
	if strings.EqualFold(account, "sistema") || strings.EqualFold(account, "system") {
		account = ""
	}
	if account == "" {
		for _, existing := range previous.Providers {
			if strings.EqualFold(strings.TrimSpace(existing.Name), name) {
				account = strings.TrimSpace(existing.Account)
				break
			}
		}
	}
	probe, err := s.options.ProbeAgent(ctx, acpagent.Options{Spec: spec, LookPath: s.options.LookPath, Account: account}, spec.AuthMethod)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return Result{}, ctxErr
		}
		return Result{}, err
	}
	profile := config.ProviderProfile{
		Name:            name,
		CatalogID:       descriptor.ID,
		Model:           descriptor.DefaultModel,
		AuthMethod:      config.AuthMethodAgent,
		AgentAuthMethod: probe.AuthMethod,
		Account:         account,
	}
	keptChoice := false
	for _, existing := range previous.Providers {
		if strings.EqualFold(strings.TrimSpace(existing.Name), name) && providercatalog.NormalizeID(existing.CatalogID) == descriptor.ID {
			if kept := strings.TrimSpace(existing.Model); kept != "" && !strings.EqualFold(kept, "default") {
				profile.Model = kept
				keptChoice = true
			}
			break
		}
	}
	if !keptChoice {
		if probed := strings.TrimSpace(probe.ModelID); probed != "" {
			profile.Model = probed
		}
	}
	if probe.AuthMethod == "" {
		profile.AgentAuthMethod = spec.AuthMethod
	}
	written, err := config.ReplaceProvider(configPath, profile, request.Activate)
	if err != nil {
		return Result{}, err
	}
	modelName := ""
	if strings.TrimSpace(probe.ModelID) != "" && strings.EqualFold(strings.TrimSpace(profile.Model), strings.TrimSpace(probe.ModelID)) {
		modelName = strings.TrimSpace(probe.ModelName)
	}
	return Result{
		Name:      name,
		CatalogID: descriptor.ID,
		Method:    MethodAgent,
		Model:     profile.Model,
		ModelName: modelName,
		Active:    strings.EqualFold(strings.TrimSpace(written.ActiveProvider), name),
	}, nil
}

func (s *Service) ConnectAPIKey(ctx context.Context, request APIKeyRequest) (Result, error) {
	descriptor, err := lookupDescriptor(request.CatalogID)
	if err != nil {
		return Result{}, err
	}
	if !descriptor.APIKey {
		return Result{}, fmt.Errorf("%w: %s", ErrAPIKeyUnavailable, descriptor.DisplayName())
	}
	name, err := connectProfileName(request.Name, descriptor)
	if err != nil {
		return Result{}, err
	}
	key := strings.TrimSpace(request.Key)
	if key == "" {
		return Result{}, ErrEmptyKey
	}
	baseURL, err := connectBaseURL(descriptor, request.BaseURL)
	if err != nil {
		return Result{}, err
	}
	configPath, err := s.options.ConfigPath()
	if err != nil {
		return Result{}, err
	}
	store, err := s.secureKeyStore(filepath.Dir(configPath))
	if err != nil {
		return Result{}, err
	}
	cfg, err := readUserConfig(configPath)
	if err != nil {
		return Result{}, err
	}
	existing, found := findProfile(cfg.Providers, name)
	models, err := s.options.ValidateKey(ctx, validationProfile(name, descriptor, baseURL, key))
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return Result{}, ctxErr
		}
		detail := redaction.RedactString(err.Error(), redaction.Options{ExtraSecretValues: []string{key}})
		return Result{}, fmt.Errorf(i18n.T(i18n.ProviderconnectErrKeyValidationWith), ErrKeyValidation, descriptor.DisplayName(), detail)
	}
	model := strings.TrimSpace(request.Model)
	if model == "" && found && sameConnection(existing, descriptor, config.AuthMethodAPIKey) {
		model = strings.TrimSpace(existing.Model)
	}
	if model == "" {
		model = strings.TrimSpace(descriptor.DefaultModel)
	}
	if model == "" && len(models) > 0 {
		model = models[0]
	}
	if model == "" {
		return Result{}, fmt.Errorf(i18n.T(i18n.ProviderconnectErrModelList), ErrModelRequired, descriptor.DisplayName())
	}
	previous, hadPrevious, err := store.Get(name)
	if err != nil {
		return Result{}, secureStoreError(err, key)
	}
	if err := store.Set(name, key); err != nil {
		return Result{}, secureStoreError(err, key)
	}
	profile := config.ProviderProfile{
		Name:         name,
		CatalogID:    descriptor.ID,
		BaseURL:      baseURL,
		Model:        model,
		APIKeyStored: true,
		AuthMethod:   config.AuthMethodAPIKey,
	}
	written, err := config.ReplaceProvider(configPath, profile, request.Activate)
	if err != nil {
		return Result{}, errors.Join(err, restoreKey(store, name, previous, hadPrevious))
	}
	if found && legacyOrOAuth(existing) {
		s.dropOAuthLogin(name)
	}
	return Result{
		Name:      name,
		CatalogID: descriptor.ID,
		Method:    MethodAPIKey,
		Model:     model,
		Active:    strings.EqualFold(strings.TrimSpace(written.ActiveProvider), name),
	}, nil
}

func (s *Service) Disconnect(name string) (Result, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return Result{}, ErrNotConnected
	}
	configPath, err := s.options.ConfigPath()
	if err != nil {
		return Result{}, err
	}
	cfg, err := readUserConfig(configPath)
	if err != nil {
		return Result{}, err
	}
	profile, found := findProfile(cfg.Providers, name)
	if found {
		name = strings.TrimSpace(profile.Name)
	}
	if found && profile.UsesAgentLogin() {
		// There is no credential to delete: the login stays with the official
		// client. Disconnecting forgets the profile.
		_, err := config.RemoveProvider(configPath, name)
		return Result{Name: name, CatalogID: profile.CatalogID, Method: MethodAgent}, err
	}
	removed := false
	removedLogin := false
	if oauth.ValidateProviderName(name) == nil {
		if tokens, err := s.options.OAuthStore(); err == nil {
			deleted, err := tokens.Delete(oauth.ProviderKey(name))
			if err != nil {
				return Result{}, err
			}
			removedLogin = deleted
			removed = deleted
		} else if found && legacyOrOAuth(profile) {
			return Result{}, err
		}
	}
	if keys, err := s.options.KeyStore(filepath.Dir(configPath)); err == nil {
		deleted, err := keys.Delete(name)
		if err != nil {
			return Result{}, err
		}
		removed = removed || deleted
	} else if found && profile.APIKeyStored {
		return Result{}, err
	}
	if found {
		cleared, err := config.DisconnectProviderCredentials(configPath, name, removedLogin)
		if err != nil {
			return Result{}, err
		}
		removed = removed || cleared
	}
	if !removed {
		return Result{}, fmt.Errorf("%w: %s", ErrNotConnected, name)
	}
	return Result{Name: name, CatalogID: strings.TrimSpace(profile.CatalogID)}, nil
}

func (s *Service) Status() ([]ProviderStatus, error) {
	configPath, err := s.options.ConfigPath()
	if err != nil {
		return nil, err
	}
	cfg, err := readUserConfig(configPath)
	if err != nil {
		return nil, err
	}
	return s.statuses(filepath.Dir(configPath), cfg.Providers, activeProfileName(cfg)), nil
}

func (s *Service) ProfileStatuses(profiles []config.ProviderProfile, active string) ([]ProviderStatus, error) {
	configPath, err := s.options.ConfigPath()
	if err != nil {
		return nil, err
	}
	return s.statuses(filepath.Dir(configPath), profiles, active), nil
}

func (s *Service) Profiles() ([]config.ProviderProfile, error) {
	configPath, err := s.options.ConfigPath()
	if err != nil {
		return nil, err
	}
	cfg, err := readUserConfig(configPath)
	if err != nil {
		return nil, err
	}
	saved := namedProfiles(cfg.Providers)
	statuses := s.statuses(filepath.Dir(configPath), saved, activeProfileName(cfg))
	usable := make([]config.ProviderProfile, 0, len(saved))
	for index, profile := range saved {
		if statuses[index].State.Usable() {
			usable = append(usable, WithCatalogDefaults(profile))
		}
	}
	return usable, nil
}

func (s *Service) statuses(dir string, profiles []config.ProviderProfile, active string) []ProviderStatus {
	view := &credentialView{service: s, dir: dir, tokens: map[string]oauthLookup{}}
	rows := make([]ProviderStatus, 0, len(profiles))
	for _, profile := range namedProfiles(profiles) {
		rows = append(rows, view.status(profile, strings.EqualFold(strings.TrimSpace(profile.Name), strings.TrimSpace(active))))
	}
	return rows
}

func (s *Service) secureKeyStore(dir string) (KeyStore, error) {
	store, err := s.options.KeyStore(dir)
	if err != nil {
		return nil, fmt.Errorf("%w: %s", ErrSecureStoreRequired, redaction.ErrorMessage(err, redaction.Options{}))
	}
	if !store.Encrypted() {
		return nil, fmt.Errorf(i18n.T(i18n.ProviderconnectErrSecureStorePlaintext), ErrSecureStoreRequired)
	}
	return store, nil
}

func (s *Service) dropOAuthLogin(name string) {
	if tokens, err := s.options.OAuthStore(); err == nil {
		_, _ = tokens.Delete(oauth.ProviderKey(name))
	}
}

func ConnectCommand(profile config.ProviderProfile) string {
	descriptor, ok := providercatalog.Get(profile.CatalogID)
	if !ok {
		return i18n.T(i18n.ProviderconnectConnectPlaceholderCatalog)
	}
	command := "qg providers connect " + descriptor.ID
	if descriptor.CustomBaseURL {
		command += " --base-url <url>"
	}
	if name := strings.TrimSpace(profile.Name); name != "" && !strings.EqualFold(name, descriptor.ID) {
		if oauth.ValidateProviderName(name) != nil {
			name = i18n.T(i18n.ProviderconnectConnectPlaceholderName)
		}
		command += " --name " + name
	}
	return command
}

// ReconnectCommand maps legacy login profiles, saved under the generic qg
// catalog entry, to their actual API-key provider.
func ReconnectCommand(profile config.ProviderProfile) string {
	descriptor, ok := providercatalog.Get(profile.CatalogID)
	if !ok || descriptor.ID == providercatalog.QGID && !strings.EqualFold(profile.Name, providercatalog.QGID) {
		id := strings.TrimSpace(profile.Name)
		if strings.EqualFold(id, "chatgpt") {
			id = "openai"
		}
		descriptor, ok = providercatalog.Get(id)
	}
	if !ok || !descriptor.APIKey {
		profile.CatalogID = "custom"
	} else {
		profile.CatalogID = descriptor.ID
	}
	return ConnectCommand(profile)
}

func WithCatalogDefaults(profile config.ProviderProfile) config.ProviderProfile {
	descriptor, ok := providercatalog.Get(profile.CatalogID)
	if !ok {
		return profile
	}
	profile.CatalogID = descriptor.ID
	transport, baseURL, model := descriptor.Transport, descriptor.DefaultBaseURL, descriptor.DefaultModel
	if profile.UsesOAuth() && descriptor.OAuth != nil {
		transport, baseURL, model = descriptor.OAuth.Transport, descriptor.OAuth.BaseURL, descriptor.OAuth.DefaultModel
	}
	explicitBaseURL := strings.TrimSpace(profile.BaseURL) != ""
	if strings.TrimSpace(string(profile.ProviderKind)) == "" && strings.TrimSpace(profile.Provider) == "" {
		profile.ProviderKind = config.ProviderKindForTransport(transport)
	}
	if !explicitBaseURL {
		profile.BaseURL = baseURL
	}
	if strings.TrimSpace(profile.Model) == "" {
		profile.Model = model
	}
	if !profile.UsesOAuth() && strings.TrimSpace(profile.APIKeyEnv) == "" && len(descriptor.AuthEnvVars) > 0 &&
		(!explicitBaseURL || config.SameBaseURL(profile.BaseURL, descriptor.DefaultBaseURL)) {
		profile.APIKeyEnv = descriptor.AuthEnvVars[0]
	}
	return profile
}

func lookupDescriptor(catalogID string) (providercatalog.Descriptor, error) {
	descriptor, ok := providercatalog.Get(catalogID)
	if !ok {
		return providercatalog.Descriptor{}, fmt.Errorf("%w: %q", ErrUnknownProvider, strings.TrimSpace(catalogID))
	}
	return descriptor, nil
}

func connectProfileName(requested string, descriptor providercatalog.Descriptor) (string, error) {
	name := strings.TrimSpace(requested)
	if name == "" {
		name = descriptor.ID
	}
	if oauth.ValidateProviderName(name) != nil {
		return "", fmt.Errorf(i18n.T(i18n.ProviderconnectErrInvalidNameChars), ErrInvalidName, name)
	}
	if reserved, ok := providercatalog.Get(name); ok && reserved.ID != descriptor.ID {
		return "", fmt.Errorf(i18n.T(i18n.ProviderconnectErrInvalidNameReserved), ErrInvalidName, name, reserved.DisplayName())
	}
	return name, nil
}

func connectBaseURL(descriptor providercatalog.Descriptor, requested string) (string, error) {
	baseURL := strings.TrimSpace(requested)
	if !descriptor.CustomBaseURL {
		if baseURL != "" && !config.SameBaseURL(baseURL, descriptor.DefaultBaseURL) {
			return "", fmt.Errorf("%w (%s)", ErrBaseURLNotAllowed, descriptor.DisplayName())
		}
		return "", nil
	}
	if baseURL == "" {
		return "", fmt.Errorf("%w (%s)", ErrBaseURLRequired, descriptor.DisplayName())
	}
	if err := providerurl.Validate(baseURL); err != nil {
		return "", err
	}
	return baseURL, nil
}

func validationProfile(name string, descriptor providercatalog.Descriptor, baseURL string, key string) config.ProviderProfile {
	profile := config.ProviderProfile{
		Name:         name,
		CatalogID:    descriptor.ID,
		ProviderKind: config.ProviderKindForTransport(descriptor.Transport),
		BaseURL:      baseURL,
		APIKey:       key,
		AuthMethod:   config.AuthMethodAPIKey,
	}
	if profile.BaseURL == "" {
		profile.BaseURL = descriptor.DefaultBaseURL
		profile.CustomHeaders = descriptor.CustomHeaders
	}
	return profile
}

func sameConnection(existing config.ProviderProfile, descriptor providercatalog.Descriptor, method string) bool {
	return providercatalog.NormalizeID(existing.CatalogID) == descriptor.ID &&
		strings.EqualFold(strings.TrimSpace(existing.AuthMethod), method)
}

func legacyOrOAuth(profile config.ProviderProfile) bool {
	switch strings.ToLower(strings.TrimSpace(profile.AuthMethod)) {
	case config.AuthMethodOAuth:
		return true
	case config.AuthMethodAPIKey:
		return false
	default:
		return !profile.HasConfiguredCredential()
	}
}

func secureStoreError(err error, key string) error {
	return fmt.Errorf("%w: %s", ErrSecureStoreRequired, redaction.RedactString(err.Error(), redaction.Options{ExtraSecretValues: []string{key}}))
}

func restoreKey(store KeyStore, name string, previous string, hadPrevious bool) error {
	if hadPrevious {
		return store.Set(name, previous)
	}
	_, err := store.Delete(name)
	return err
}

func readUserConfig(path string) (config.FileConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return config.FileConfig{}, nil
		}
		return config.FileConfig{}, fmt.Errorf(i18n.T(i18n.ProviderconnectReadConfig), path, err)
	}
	var cfg config.FileConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return config.FileConfig{}, fmt.Errorf(i18n.T(i18n.ProviderconnectInvalidConfig), path, err)
	}
	return cfg, nil
}

func findProfile(profiles []config.ProviderProfile, name string) (config.ProviderProfile, bool) {
	for _, profile := range profiles {
		if strings.EqualFold(strings.TrimSpace(profile.Name), name) {
			return profile, true
		}
	}
	return config.ProviderProfile{}, false
}

func activeProfileName(cfg config.FileConfig) string {
	if active := strings.TrimSpace(cfg.ActiveProvider); active != "" {
		return active
	}
	if named := namedProfiles(cfg.Providers); len(named) == 1 {
		return strings.TrimSpace(named[0].Name)
	}
	return ""
}

func namedProfiles(profiles []config.ProviderProfile) []config.ProviderProfile {
	named := make([]config.ProviderProfile, 0, len(profiles))
	for _, profile := range profiles {
		if strings.TrimSpace(profile.Name) != "" {
			named = append(named, profile)
		}
	}
	return named
}
