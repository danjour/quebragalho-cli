package providerhealth

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
)

func TestProbeAuthenticatesWithTheOAuthResolverAndRetriesOnceAfter401(t *testing.T) {
	var seen []string
	client := &http.Client{Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
		seen = append(seen, r.Header.Get("Authorization"))
		status, body := http.StatusUnauthorized, `{"error":{"message":"expired"}}`
		if r.Header.Get("Authorization") == "Bearer at-fresh" {
			status, body = http.StatusOK, `{"data":[{"id":"m1"}]}`
		}
		return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})}
	var forced []bool
	resolver := func(_ context.Context, forceRefresh bool) (string, string, bool, error) {
		forced = append(forced, forceRefresh)
		if forceRefresh {
			return "Authorization", "Bearer at-fresh", true, nil
		}
		return "Authorization", "Bearer at-stale", true, nil
	}

	result := Probe(context.Background(), Options{
		Profile:       config.ProviderProfile{Name: "corp", ProviderKind: config.ProviderKindOpenAICompatible, AuthMethod: config.AuthMethodOAuth, BaseURL: "https://gw.example.com/v1", Model: "m1"},
		Connectivity:  true,
		HTTPClient:    client,
		Resolver:      staticResolver{addr: netip.MustParseAddr("93.184.216.34")},
		OAuthResolver: resolver,
	})

	if result.Status != StatusPass {
		t.Fatalf("Status = %q, want pass: %#v", result.Status, result.Checks)
	}
	if auth := result.Check("provider.auth"); auth == nil || !strings.Contains(auth.Message, "OAuth") {
		t.Fatalf("provider.auth = %#v, want the OAuth credential reported", auth)
	}
	if len(seen) != 2 || seen[0] != "Bearer at-stale" || seen[1] != "Bearer at-fresh" {
		t.Fatalf("Authorization headers = %q, want the stale token then the forced refresh", seen)
	}
	if len(forced) != 2 || forced[0] || !forced[1] {
		t.Fatalf("resolver calls = %v, want one normal and one forced refresh", forced)
	}
	for _, check := range result.Checks {
		if strings.Contains(check.Message, "at-stale") || strings.Contains(check.Message, "at-fresh") {
			t.Fatalf("check %s leaked a token: %q", check.ID, check.Message)
		}
	}
}

func TestProbeReportsAnUnresolvableOAuthLoginWithoutTouchingTheNetwork(t *testing.T) {
	client := &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		t.Fatal("network reached although the OAuth credential failed")
		return nil, errors.New("unreachable")
	})}
	result := Probe(context.Background(), Options{
		Profile: config.ProviderProfile{
			Name:         "corp",
			ProviderKind: config.ProviderKindOpenAICompatible,
			AuthMethod:   config.AuthMethodOAuth,
			BaseURL:      "https://gw.example.com/v1",
			Model:        "m1",
		},
		Connectivity: true,
		HTTPClient:   client,
		OAuthResolver: func(context.Context, bool) (string, string, bool, error) {
			return "", "", false, errors.New("o login do provedor expirou")
		},
	})
	auth := result.Check("provider.auth")
	if result.Status != StatusFail || auth == nil || auth.Status != StatusFail || !strings.Contains(auth.Message, "expirou") {
		t.Fatalf("result = %#v, want the OAuth failure as the auth check", result.Checks)
	}
}
