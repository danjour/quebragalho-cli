package testutil

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
)

type ChatTransport struct {
	Models string

	mu     sync.Mutex
	bodies []map[string]any
}

func (transport *ChatTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	switch {
	case strings.HasSuffix(request.URL.Path, "/chat/completions"):
		var body map[string]any
		if err := json.NewDecoder(request.Body).Decode(&body); err != nil {
			return nil, err
		}
		transport.mu.Lock()
		transport.bodies = append(transport.bodies, body)
		transport.mu.Unlock()
		return chatResponse(request, http.StatusOK, "text/event-stream", "data: {\"choices\":[{\"delta\":{\"content\":\"ok\"}}]}\n\ndata: [DONE]\n\n"), nil
	case strings.HasSuffix(request.URL.Path, "/models") && transport.Models != "":
		return chatResponse(request, http.StatusOK, "application/json", transport.Models), nil
	}
	return chatResponse(request, http.StatusNotFound, "text/plain", "not found"), nil
}

func (transport *ChatTransport) Bodies() []map[string]any {
	transport.mu.Lock()
	defer transport.mu.Unlock()
	return append([]map[string]any(nil), transport.bodies...)
}

func chatResponse(request *http.Request, status int, contentType string, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Header:     http.Header{"Content-Type": []string{contentType}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    request,
	}
}
