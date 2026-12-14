package providerurl

import (
	"errors"
	"testing"
)

func TestValidateBaseURLAllowsHTTPSAndLocalHTTP(t *testing.T) {
	for _, baseURL := range []string{
		"https://api.example.com/v1",
		"http://localhost:11434/v1",
		"http://127.0.0.1:8080/v1",
		"http://[::1]:1234/v1",
		"http://10.0.0.12/v1",
		"http://192.168.1.20/v1",
	} {
		if err := Validate(baseURL); err != nil {
			t.Errorf("Validate(%q) = %v, want nil", baseURL, err)
		}
	}
}

func TestValidateTransportOnlyRestrictsPlainHTTP(t *testing.T) {
	for _, baseURL := range []string{
		"https://gateway.example.com/v1?api-version=1",
		"https://user:pass@gateway.example.com/v1?api-version=1",
		"http://localhost:11434/v1",
		"http://127.0.0.1:11434/v1",
		"http://[::1]:11434/v1",
		"http://10.0.0.12/v1",
	} {
		if err := ValidateTransport(baseURL); err != nil {
			t.Errorf("ValidateTransport(%q) = %v, want nil", baseURL, err)
		}
	}
	var urlErr *Error
	if err := ValidateTransport("http://gw.example.com/v1"); !errors.As(err, &urlErr) || urlErr.Problem != Insecure {
		t.Fatalf("ValidateTransport remote http = %v, want problem %q", err, Insecure)
	}
}

func TestValidateBaseURLRejectsRemoteHTTPAndUnsafeURLs(t *testing.T) {
	cases := map[string]Problem{
		"http://gw.example.com/v1":        Insecure,
		"https://user:pass@example.com":   Credentials,
		"https://example.com/v1?key=x":    Query,
		"https://example.com/v1#fragment": Query,
		"ftp://example.com/v1":            Insecure,
		"not a URL":                       NoHost,
	}
	for baseURL, want := range cases {
		var urlErr *Error
		if err := Validate(baseURL); !errors.As(err, &urlErr) || urlErr.Problem != want {
			t.Errorf("Validate(%q) = %v, want problem %q", baseURL, err, want)
		}
	}
}
