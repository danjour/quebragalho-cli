package providerconnect

import (
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"github.com/quebragalho-dev/quebragalho-cli/internal/oauth"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providercatalog"
	"github.com/quebragalho-dev/quebragalho-cli/internal/providerurl"
	"github.com/quebragalho-dev/quebragalho-cli/internal/redaction"
)

type oauthLookup struct {
	token oauth.Token
	ok    bool
	err   error
}

type credentialView struct {
	service     *Service
	dir         string
	keys        KeyStore
	keysErr     error
	keysOpened  bool
	store       *oauth.Store
	storeErr    error
	storeOpened bool
	tokens      map[string]oauthLookup
}

func (v *credentialView) status(profile config.ProviderProfile, active bool) ProviderStatus {
	descriptor, known := providercatalog.Get(profile.CatalogID)
	row := ProviderStatus{
		Name:      strings.TrimSpace(profile.Name),
		CatalogID: strings.TrimSpace(profile.CatalogID),
		Label:     strings.TrimSpace(profile.Name),
		Model:     strings.TrimSpace(WithCatalogDefaults(profile).Model),
		Active:    active,
	}
	if known {
		row.CatalogID = descriptor.ID
		row.Label = descriptor.DisplayName()
	}
	if known && descriptor.Agent != nil {
		row.Method = MethodAgent
		row.State, row.Detail = v.agentState(descriptor)
		return row
	}
	if v.usesOAuth(profile, descriptor, known) {
		row.Method = MethodOAuth
		row.State, row.Detail = v.oauthState(profile)
		return row
	}
	row.Method = MethodAPIKey
	row.State, row.Detail = v.keyState(profile)
	return row
}

// agentState reports whether the official client is installed. Whether it is
// still signed in is only known by starting it, which connecting does.
func (v *credentialView) agentState(descriptor providercatalog.Descriptor) (State, string) {
	if _, err := v.service.options.LookPath(descriptor.Agent.Command); err != nil {
		return StateMissing, i18n.T(i18n.ProviderconnectStatusAgentMissing, descriptor.Agent.Command, descriptor.Agent.InstallHintText())
	}
	return StateConnected, ""
}

func (v *credentialView) usesOAuth(profile config.ProviderProfile, descriptor providercatalog.Descriptor, known bool) bool {
	switch strings.ToLower(strings.TrimSpace(profile.AuthMethod)) {
	case config.AuthMethodOAuth:
		return true
	case config.AuthMethodAPIKey:
		return false
	}
	if profile.HasConfiguredCredential() {
		return false
	}
	if !descriptor.APIKey && descriptor.OAuth != nil && known {
		return true
	}
	if reserved, ok := providercatalog.Get(profile.Name); ok && reserved.ID == providercatalog.QGID {
		return false
	}
	return v.token(profile.Name).ok
}

func (v *credentialView) oauthState(profile config.ProviderProfile) (State, string) {
	if config.IsLegacyOpenAILogin(profile) {
		return StateMissing, i18n.T(i18n.ProviderconnectStatusOAuthLegacy, ReconnectCommand(profile))
	}
	lookup := v.token(profile.Name)
	switch {
	case lookup.err != nil:
		return StateMissing, i18n.T(i18n.ProviderconnectStatusOAuthReadFailed, redaction.ErrorMessage(lookup.err, redaction.Options{}))
	case !lookup.ok:
		return StateMissing, i18n.T(i18n.ProviderconnectStatusOAuthMissingLogin)
	}
	binding := lookup.token.Binding
	if oauth.IsDeprecatedToken(binding) {
		return StateMissing, i18n.T(i18n.ProviderconnectStatusOAuthLegacy, ReconnectCommand(profile))
	}
	if binding == nil || strings.TrimSpace(binding.BaseURL) == "" {
		return StateBindingError, i18n.T(i18n.ProviderconnectStatusOAuthBindingMissing)
	}
	if baseURL := EffectiveBaseURL(profile); !binding.Allows(baseURL) {
		return StateBindingError, i18n.T(i18n.ProviderconnectStatusOAuthBindingMismatch, binding.BaseURL, baseURL)
	}
	if lookup.token.Expired(v.service.options.Now()) && strings.TrimSpace(lookup.token.RefreshToken) == "" {
		return StateExpired, i18n.T(i18n.ProviderconnectStatusOAuthExpired)
	}
	return StateConnected, ""
}

func (v *credentialView) keyState(profile config.ProviderProfile) (State, string) {
	if strings.TrimSpace(profile.APIKey) != "" || strings.TrimSpace(profile.AuthHeaderValue) != "" {
		return StateConnected, ""
	}
	storeDetail := ""
	if profile.APIKeyStored {
		stored, detail := v.storedKey(profile.Name)
		if stored {
			return StateConnected, ""
		}
		storeDetail = detail
	}
	withDefaults := WithCatalogDefaults(profile)
	if withDefaults.EnvAPIKey(v.service.options.Getenv) != "" {
		return StateConnected, i18n.T(i18n.ProviderconnectStatusKeyFromEnv)
	}
	if storeDetail != "" {
		return StateMissing, storeDetail
	}
	if !strings.EqualFold(strings.TrimSpace(profile.AuthMethod), config.AuthMethodAPIKey) && !credentialRequired(withDefaults) {
		return StateConnected, ""
	}
	return StateMissing, i18n.T(i18n.ProviderconnectStatusKeyMissing)
}

func (v *credentialView) storedKey(name string) (bool, string) {
	keys, err := v.keyStore()
	if err != nil {
		return false, i18n.T(i18n.ProviderconnectStatusStoreOpenFailed, redaction.ErrorMessage(err, redaction.Options{}))
	}
	key, ok, err := keys.Get(name)
	if err != nil {
		return false, i18n.T(i18n.ProviderconnectStatusStoreReadFailed, redaction.ErrorMessage(err, redaction.Options{}))
	}
	if ok && strings.TrimSpace(key) != "" {
		return true, ""
	}
	return false, i18n.T(i18n.ProviderconnectStatusStoreKeyGone)
}

func (v *credentialView) keyStore() (KeyStore, error) {
	if !v.keysOpened {
		v.keys, v.keysErr = v.service.options.KeyStore(v.dir)
		v.keysOpened = true
	}
	return v.keys, v.keysErr
}

func (v *credentialView) oauthStore() (*oauth.Store, error) {
	if !v.storeOpened {
		v.store, v.storeErr = v.service.options.OAuthStore()
		v.storeOpened = true
	}
	return v.store, v.storeErr
}

func (v *credentialView) token(name string) oauthLookup {
	key := oauth.ProviderKey(name)
	if cached, ok := v.tokens[key]; ok {
		return cached
	}
	var lookup oauthLookup
	if oauth.ValidateProviderName(strings.TrimSpace(name)) != nil {
		v.tokens[key] = lookup
		return lookup
	}
	if store, err := v.oauthStore(); err != nil {
		lookup.err = err
	} else {
		lookup.token, lookup.ok, lookup.err = store.Load(key)
	}
	v.tokens[key] = lookup
	return lookup
}

func credentialRequired(profile config.ProviderProfile) bool {
	if providerurl.IsLocal(profile.BaseURL) {
		return false
	}
	probe := profile
	probe.APIKeyStored = false
	_, missing := probe.MissingCredentialEnv()
	return missing
}
