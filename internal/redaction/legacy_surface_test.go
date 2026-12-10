package redaction

import (
	"strings"
	"testing"
)

func TestRedactStringCoversLegacySurfaceSecretShapes(t *testing.T) {
	cases := []struct {
		name   string
		input  string
		secret string
	}{
		{name: "short openai key", input: "key sk-abcdef1234567890 done", secret: "sk-abcdef1234567890"},
		{name: "bare bearer token", input: "use Bearer abcdef1234567890abcdef now", secret: "abcdef1234567890abcdef"},
		{name: "api key colon", input: "apiKey: abcdefghijklmnop1234567890", secret: "abcdefghijklmnop1234567890"},
		{name: "suffixed api key colon", input: "serviceapikey: abcdefghijklmnop1234567890", secret: "abcdefghijklmnop1234567890"},
		{name: "quoted api key base64", input: `apiKey: "abcdef123456+abcdef/ghi=" end`, secret: "abcdef123456+abcdef/ghi="},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := RedactString(tc.input, Options{})
			if strings.Contains(got, tc.secret) {
				t.Fatalf("RedactString(%q) leaked %q: %q", tc.input, tc.secret, got)
			}
			if !strings.Contains(got, RedactedSecret) {
				t.Fatalf("RedactString(%q) = %q, want redaction marker", tc.input, got)
			}
		})
	}
}

func TestRedactStringKeepsLegacyOpaqueProse(t *testing.T) {
	for _, clean := range []string{
		"set the bearer token in the header",
		"the bearer of bad news arrived",
		"the api_key: foo setting is documented here",
		"the user's apiKey value spans two lines",
		"key sk-abcdefghijklmnop done",
		"apiKey: abcdef123456+abcdef/ghi= end",
	} {
		if got := RedactString(clean, Options{}); got != clean {
			t.Errorf("RedactString(%q) = %q, want unchanged", clean, got)
		}
	}
}

func TestRedactStringKeepsSourceCodeConfigAndProse(t *testing.T) {
	for _, clean := range []string{
		"apiKey: process.env.OPENAI_API_KEY",
		"api_key=settings.openai_api_key",
		"const apiKey = getConfig().providerKey",
		"apiKey = config.ProviderKeyFromEnvironment(\"x\")",
		"apiKey := os.Getenv(\"OPENAI_API_KEY\")",
		"const apiKey = process.env.OPENAI_API_KEY",
		"api_key = os.environ[\"OPENAI_API_KEY\"]",
		"apiKey: ${OPENAI_API_KEY}",
		"OPENAI_API_KEY=sk-your-key-here",
		"API_KEY=replace-with-your-openai-key",
		"Bearer authentication",
		"Use Bearer authentication for this endpoint",
		"headers: { Authorization: `Bearer ${token}` }",
	} {
		if got := RedactString(clean, Options{}); got != clean {
			t.Errorf("RedactString(%q) = %q, want unchanged", clean, got)
		}
	}
}

func TestIsSensitiveKeyCoversLegacyStreamJSONShapes(t *testing.T) {
	for _, key := range []string{
		"accesstoken",
		"clientsecret",
		"privatekey",
		"idtoken",
		"refreshtoken",
		"serviceAccessToken",
		"service_client_secret",
	} {
		if !IsSensitiveKey(key, Options{}) {
			t.Errorf("IsSensitiveKey(%q) = false, want true", key)
		}
	}
	for _, key := range []string{"promptTokens", "maxTokens", "tokenCount", "pwd", "PWD", "validToken", "invalidToken", "paidToken", "valid_token", "serviceaccesstoken", "serviceclientsecret"} {
		if IsSensitiveKey(key, Options{}) {
			t.Errorf("IsSensitiveKey(%q) = true, want false", key)
		}
	}
	if !IsSensitiveKey("PWD", Options{ExtraSensitiveKeys: []string{"PWD"}}) {
		t.Error("explicit extra sensitive key PWD was not honored")
	}
}

func TestRedactValueTreatsPwdKeyAsSensitive(t *testing.T) {
	secret := "plain-password-value"
	out, ok := RedactValue(map[string]any{"pwd": secret, "PWD": secret}, Options{}).(map[string]any)
	if !ok {
		t.Fatalf("expected map result, got %T", RedactValue(map[string]any{"pwd": secret}, Options{}))
	}
	if out["pwd"] != RedactedSecret || out["PWD"] != RedactedSecret {
		t.Fatalf("pwd object keys were not redacted: %#v", out)
	}
	if IsSensitiveKey("PWD", Options{}) {
		t.Error("PWD environment-style key must stay public outside structured value redaction")
	}
}
