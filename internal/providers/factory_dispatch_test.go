package providers

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/qgruntime"
)

type capturedRequest struct {
	url    string
	header http.Header
	body   string
}

type routeTransport struct {
	mu       sync.Mutex
	routes   map[string]string
	requests []capturedRequest
}

func (transport *routeTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	body := ""
	if request.Body != nil {
		data, _ := io.ReadAll(request.Body)
		body = string(data)
	}
	transport.mu.Lock()
	transport.requests = append(transport.requests, capturedRequest{url: request.URL.String(), header: request.Header.Clone(), body: body})
	response, ok := transport.routes[request.URL.Host+request.URL.Path]
	transport.mu.Unlock()
	status := http.StatusOK
	if !ok {
		status = http.StatusNotFound
		response = `{"error":{"message":"no route"}}`
	}
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body:       io.NopCloser(strings.NewReader(response)),
		Request:    request,
	}, nil
}

func (transport *routeTransport) captured() []capturedRequest {
	transport.mu.Lock()
	defer transport.mu.Unlock()
	return append([]capturedRequest(nil), transport.requests...)
}

func collectProviderText(t *testing.T, provider qgruntime.Provider) qgruntime.CollectedStream {
	t.Helper()
	stream, err := provider.StreamCompletion(context.Background(), qgruntime.CompletionRequest{
		Messages: []qgruntime.Message{
			{Role: qgruntime.MessageRoleSystem, Content: "be brief"},
			{Role: qgruntime.MessageRoleUser, Content: "hi"},
		},
		PromptCacheKey: "sess-dispatch",
	})
	if err != nil {
		t.Fatalf("StreamCompletion() error = %v", err)
	}
	collected := qgruntime.CollectStream(context.Background(), stream)
	if collected.Error != "" {
		t.Fatalf("stream error: %s", collected.Error)
	}
	return collected
}

func TestNewDispatchesEachProviderKind(t *testing.T) {
	cases := []struct {
		name        string
		profile     config.ProviderProfile
		options     Options
		routes      map[string]string
		wantKind    config.ProviderKind
		wantURLs    []string
		wantHeaders map[string]string
		wantModel   string
	}{
		{
			name:     "openai api key",
			profile:  config.ProviderProfile{Name: "openai", CatalogID: "openai", AuthMethod: config.AuthMethodAPIKey, APIKey: "sk-openai", Model: "gpt-4.1"},
			routes:   map[string]string{"api.openai.com/v1/chat/completions": "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"},
			wantKind: config.ProviderKindOpenAI,
			wantURLs: []string{"https://api.openai.com/v1/chat/completions"},
			wantHeaders: map[string]string{
				"Authorization": "Bearer sk-openai",
			},
			wantModel: "gpt-4.1",
		},
		{
			name:     "openrouter api key keeps the model id",
			profile:  config.ProviderProfile{Name: "openrouter", CatalogID: "openrouter", AuthMethod: config.AuthMethodAPIKey, APIKey: "sk-or", Model: "muse-spark-1.3-contributor"},
			routes:   map[string]string{"openrouter.ai/api/v1/chat/completions": "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n"},
			wantKind: config.ProviderKindOpenAICompatible,
			wantURLs: []string{"https://openrouter.ai/api/v1/chat/completions"},
			wantHeaders: map[string]string{
				"Authorization": "Bearer sk-or",
			},
			wantModel: "muse-spark-1.3-contributor",
		},
		{
			name:     "anthropic api key",
			profile:  config.ProviderProfile{Name: "anthropic", CatalogID: "anthropic", AuthMethod: config.AuthMethodAPIKey, APIKey: "sk-ant", Model: "claude-sonnet-4-5"},
			routes:   map[string]string{"api.anthropic.com/v1/messages": "event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"ok\"}}\n\nevent: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"},
			wantKind: config.ProviderKindAnthropic,
			wantURLs: []string{"https://api.anthropic.com/v1/messages"},
			wantHeaders: map[string]string{
				"X-Api-Key":         "sk-ant",
				"Anthropic-Version": "2023-06-01",
			},
			wantModel: "claude-sonnet-4-5",
		},
		{
			name:     "google api key",
			profile:  config.ProviderProfile{Name: "google", CatalogID: "google", AuthMethod: config.AuthMethodAPIKey, APIKey: "g-key", Model: "gemini-2.5-pro"},
			routes:   map[string]string{"generativelanguage.googleapis.com/v1beta/models/gemini-2.5-pro:streamGenerateContent": "data: {\"candidates\":[{\"content\":{\"parts\":[{\"text\":\"ok\"}]},\"finishReason\":\"STOP\"}]}\n\n"},
			wantKind: config.ProviderKindGoogle,
			wantURLs: []string{"https://generativelanguage.googleapis.com/v1beta/models/gemini-2.5-pro:streamGenerateContent?alt=sse"},
			wantHeaders: map[string]string{
				"X-Goog-Api-Key": "g-key",
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			metadata, err := ResolveRuntimeMetadata(tc.profile, Options{})
			if err != nil {
				t.Fatalf("ResolveRuntimeMetadata() error = %v", err)
			}
			if metadata.ProviderKind != tc.wantKind || metadata.APIModel != tc.profile.Model {
				t.Fatalf("metadata = %#v, want kind %s and model %s passed through", metadata, tc.wantKind, tc.profile.Model)
			}

			transport := &routeTransport{routes: tc.routes}
			options := tc.options
			options.HTTPClient = &http.Client{Transport: transport}
			provider, err := New(tc.profile, options)
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			if collected := collectProviderText(t, provider); collected.Text != "ok" {
				t.Fatalf("text = %q, want ok", collected.Text)
			}
			requests := transport.captured()
			if len(requests) != len(tc.wantURLs) {
				t.Fatalf("requests = %d (%#v), want %v", len(requests), requests, tc.wantURLs)
			}
			for index, want := range tc.wantURLs {
				if requests[index].url != want {
					t.Fatalf("request %d URL = %q, want %q", index, requests[index].url, want)
				}
			}
			last := requests[len(requests)-1]
			for header, want := range tc.wantHeaders {
				if got := last.header.Get(header); got != want {
					t.Fatalf("%s = %q, want %q", header, got, want)
				}
			}
			if tc.wantModel != "" && !strings.Contains(last.body, `"model":"`+tc.wantModel+`"`) {
				t.Fatalf("body = %s, want model %s", last.body, tc.wantModel)
			}
		})
	}
}

func TestNewExplicitBaseURLWinsOverTransportDefault(t *testing.T) {
	transport := &routeTransport{routes: map[string]string{
		"proxy.example/v1/chat/completions": "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n",
	}}
	provider, err := New(config.ProviderProfile{
		Name:         "openai",
		ProviderKind: config.ProviderKindOpenAI,
		AuthMethod:   config.AuthMethodAPIKey,
		APIKey:       "sk-openai",
		BaseURL:      "https://proxy.example/v1",
		Model:        "gpt-4.1",
	}, Options{HTTPClient: &http.Client{Transport: transport}})
	if err != nil {
		t.Fatalf("New() error = %v", err)
	}
	collectProviderText(t, provider)
	if requests := transport.captured(); len(requests) != 1 || requests[0].url != "https://proxy.example/v1/chat/completions" {
		t.Fatalf("requests = %#v, want the profile base URL", requests)
	}
}

type unauthorizedTransport struct{}

func (unauthorizedTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return &http.Response{
		StatusCode: http.StatusUnauthorized,
		Status:     "401 Unauthorized",
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(`{"error":{"message":"invalid key"}}`)),
		Request:    request,
	}, nil
}

func TestNewAuthErrorsPointAtTheRightCredential(t *testing.T) {
	cases := []struct {
		name    string
		profile config.ProviderProfile
		want    string
		reject  string
	}{
		{name: "qg", profile: qgProfile(), want: "QG_API_KEY", reject: "/connect"},
		{name: "openrouter", profile: config.ProviderProfile{Name: "openrouter", CatalogID: "openrouter", APIKey: "sk-or", Model: "openai/gpt-4.1"}, want: "rejected the API key", reject: "QG_API_KEY"},
		{name: "anthropic", profile: config.ProviderProfile{Name: "anthropic", CatalogID: "anthropic", APIKey: "sk-ant", Model: "claude-sonnet-4-5"}, want: "rejected the API key", reject: "QG_API_KEY"},
		{name: "google", profile: config.ProviderProfile{Name: "google", CatalogID: "google", APIKey: "g-key", Model: "gemini-2.5-pro"}, want: "rejected the API key", reject: "QG_API_KEY"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			provider, err := New(tc.profile, Options{HTTPClient: &http.Client{Transport: unauthorizedTransport{}}})
			if err != nil {
				t.Fatalf("New() error = %v", err)
			}
			stream, err := provider.StreamCompletion(context.Background(), qgruntime.CompletionRequest{
				Messages: []qgruntime.Message{{Role: qgruntime.MessageRoleUser, Content: "hi"}},
			})
			if err != nil {
				t.Fatalf("StreamCompletion() error = %v", err)
			}
			collected := qgruntime.CollectStream(context.Background(), stream)
			if !strings.HasPrefix(collected.Error, "auth error:") || !strings.Contains(collected.Error, tc.want) || strings.Contains(collected.Error, tc.reject) {
				t.Fatalf("error = %q, want an auth error mentioning %q and not %q", collected.Error, tc.want, tc.reject)
			}
		})
	}
}
