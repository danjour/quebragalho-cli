package oauth

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestDeprecatedLoginIsNotUsedOrRefreshed(t *testing.T) {
	for _, endpoint := range []string{
		"https://auth.openai.com/oauth/token",
		"https://auth.x.ai/oauth2/token",
	} {
		t.Run(endpoint, func(t *testing.T) {
			m := newTestManager(t, map[string]string{})
			key := ProviderKey("chatgpt")
			seed := Token{
				AccessToken:  "at-legacy",
				RefreshToken: "rt-legacy",
				ExpiresAt:    time.Now().Add(time.Hour),
				Binding:      &Binding{BaseURL: "https://api.openai.com/v1", ClientID: "legacy-client", TokenEndpoint: endpoint},
			}
			if err := m.store.Save(key, seed); err != nil {
				t.Fatalf("seed: %v", err)
			}
			if _, err := m.GetFresh(context.Background(), key); !errors.Is(err, ErrDeprecatedLogin) {
				t.Fatalf("GetFresh err = %v, want ErrDeprecatedLogin", err)
			}
			if _, err := m.GetFreshFor(context.Background(), key, "https://api.openai.com/v1"); !errors.Is(err, ErrDeprecatedLogin) {
				t.Fatalf("GetFreshFor err = %v, want ErrDeprecatedLogin", err)
			}
			if _, err := m.RefreshFor(context.Background(), key, "https://api.openai.com/v1"); !errors.Is(err, ErrDeprecatedLogin) {
				t.Fatalf("RefreshFor err = %v, want ErrDeprecatedLogin", err)
			}
			if _, err := m.Handle401(context.Background(), key); !errors.Is(err, ErrDeprecatedLogin) {
				t.Fatalf("Handle401 err = %v, want ErrDeprecatedLogin", err)
			}
			if _, _, ok, err := m.BoundResolver(key, "https://api.openai.com/v1")(context.Background(), false); ok || !errors.Is(err, ErrDeprecatedLogin) {
				t.Fatalf("BoundResolver = (ok=%v, err=%v), want ErrDeprecatedLogin", ok, err)
			}
			if _, _, ok := FirstStored(m.store, []string{"chatgpt"}); ok {
				t.Fatal("FirstStored returned a deprecated login")
			}
			statuses, err := m.store.Status(KeyPrefixProvider)
			if err != nil {
				t.Fatalf("Status: %v", err)
			}
			if len(statuses) != 0 {
				t.Fatalf("Status = %+v, want the deprecated login hidden", statuses)
			}
		})
	}
}

func TestIsDeprecatedTokenMatchesOnlyLegacyHosts(t *testing.T) {
	cases := map[string]bool{
		"https://auth.openai.com/oauth/token": true,
		"https://auth.x.ai/oauth2/token":      true,
		"https://AUTH.OpenAI.COM/oauth/token": true,
		"https://auth.example.com/token":      false,
		"https://huggingface.co/oauth/token":  false,
		"":                                    false,
	}
	for endpoint, want := range cases {
		if got := IsDeprecatedToken(&Binding{TokenEndpoint: endpoint}); got != want {
			t.Errorf("IsDeprecatedToken(%q) = %v, want %v", endpoint, got, want)
		}
	}
	if IsDeprecatedToken(nil) {
		t.Error("nil binding must not be deprecated")
	}
}
