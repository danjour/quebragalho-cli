package qgaccount

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestSystemOnePostsJSONWithQGAuth(t *testing.T) {
	var captured struct {
		Method        string
		Path          string
		Authorization string
		APIKey        string
		ContentType   string
		Body          SystemOneRequest
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		captured.Method = r.Method
		captured.Path = r.URL.Path
		captured.Authorization = r.Header.Get("Authorization")
		captured.APIKey = r.Header.Get("x-api-key")
		captured.ContentType = r.Header.Get("Content-Type")
		if err := json.NewDecoder(r.Body).Decode(&captured.Body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model":"jev-1.14","answers":{"permission":{"type":"choice","choice":"liberar","confidence":0.99,"probabilities":{"liberar":0.97}}},"usage":{"input_tokens":10,"output_tokens":2}}`))
	}))
	defer server.Close()

	client := NewClient("secret-key")
	client.BaseURL = server.URL + "/v1"
	response, err := client.SystemOne(context.Background(), SystemOneRequest{
		Model: "jev-1.14",
		State: map[string]any{"tool": "exec_command"},
		Questions: map[string]SystemOneQuestion{
			"permission": {Type: "choice", Instructions: "decide", Criteria: map[string]string{"liberar": "safe"}},
		},
	})
	if err != nil {
		t.Fatalf("SystemOne() error = %v", err)
	}
	if captured.Method != http.MethodPost || captured.Path != "/v1/systemone" {
		t.Fatalf("request = %s %s", captured.Method, captured.Path)
	}
	if captured.Authorization != "Bearer secret-key" || captured.APIKey != "secret-key" {
		t.Fatalf("auth headers missing: %#v", captured)
	}
	if captured.ContentType != "application/json" {
		t.Fatalf("content type = %q", captured.ContentType)
	}
	if captured.Body.Model != "jev-1.14" || captured.Body.Questions["permission"].Type != "choice" {
		t.Fatalf("body = %#v", captured.Body)
	}
	if response.Answers["permission"].Choice != "liberar" || response.Usage.InputTokens != 10 || response.Usage.OutputTokens != 2 {
		t.Fatalf("response = %#v", response)
	}
}

func TestSystemOneHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":"rate limited"}`))
	}))
	defer server.Close()
	client := NewClient("secret-key")
	client.BaseURL = server.URL + "/v1"
	_, err := client.SystemOne(context.Background(), SystemOneRequest{Model: "jev-1.14"})
	if err == nil {
		t.Fatal("SystemOne() succeeded on HTTP 429")
	}
	apiErr, ok := err.(*APIError)
	if !ok || apiErr.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("error = %#v", err)
	}
}
