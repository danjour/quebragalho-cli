package sandbox

import (
	"path/filepath"
	"strings"
)

func credentialNameSegment(segment string) bool {
	lower := strings.ToLower(segment)
	switch lower {
	case ".ssh", ".aws", ".azure", ".kube", ".gnupg", ".docker", ".netrc", ".git-credentials", ".pypirc", "credentials", ".env", ".npmrc", ".envrc":
		return true
	}
	if strings.HasPrefix(lower, ".env.") || strings.HasPrefix(lower, "id_rsa") || strings.HasPrefix(lower, "id_ed25519") || strings.HasPrefix(lower, "id_ecdsa") {
		return true
	}
	if strings.HasSuffix(lower, ".pem") || strings.HasSuffix(lower, ".key") {
		return true
	}
	return strings.Contains(lower, "keychain")
}

func PathTouchesCredential(path string) bool {
	for _, segment := range strings.Split(filepath.ToSlash(filepath.Clean(filepath.FromSlash(path))), "/") {
		if credentialNameSegment(segment) {
			return true
		}
	}
	return false
}
