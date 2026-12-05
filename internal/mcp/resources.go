package mcp

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/quebragalho-dev/quebragalho-cli/internal/workspaceindex"
)

// jsonRPCResourceNotFound is the MCP convention for a resource the server knows
// about but cannot serve (missing or out-of-scope). It is distinct from the
// transport-level method-not-found and parameter codes already defined.
const jsonRPCResourceNotFound = -32002

const maxResourceBytes = maxMessageBytes

type Resource struct {
	URI         string `json:"uri"`
	Name        string `json:"name"`
	MimeType    string `json:"mimeType,omitempty"`
	Description string `json:"description,omitempty"`
}

type ResourceContents struct {
	URI      string `json:"uri"`
	MimeType string `json:"mimeType,omitempty"`
	Text     string `json:"text,omitempty"`
	Blob     string `json:"blob,omitempty"`
}

func (server toolServer) resourceRoots() []string {
	var raw []string
	if server.scope != nil {
		raw = server.scope.Roots()
	}
	if len(raw) == 0 {
		raw = []string{server.workspaceRoot}
	}
	roots := make([]string, 0, len(raw))
	for _, root := range raw {
		trimmed := strings.TrimSpace(root)
		if trimmed == "" {
			continue
		}
		if absolute, err := filepath.Abs(trimmed); err == nil {
			roots = append(roots, filepath.Clean(absolute))
		}
	}
	return roots
}

func (server toolServer) listResources() []Resource {
	roots := server.resourceRoots()
	resources := make([]Resource, 0)
	seen := map[string]struct{}{}
	for _, root := range roots {
		summary, err := workspaceindex.Scan(root, workspaceindex.Options{MaxDepth: -1})
		if err != nil {
			if len(summary.Files) == 0 {
				continue
			}
		}
		for _, file := range summary.Files {
			absolute := filepath.Join(root, filepath.FromSlash(file.Path))
			uri := fileURI(absolute)
			if _, ok := seen[uri]; ok {
				continue
			}
			seen[uri] = struct{}{}
			resources = append(resources, Resource{
				URI:         uri,
				Name:        file.Path,
				MimeType:    mimeTypeForPath(file.Path),
				Description: resourceDescription(file),
			})
		}
	}
	return resources
}

func resourceDescription(file workspaceindex.File) string {
	if file.Language != "" {
		return file.Language + " file"
	}
	return ""
}

func (server toolServer) readResource(rawParams json.RawMessage) ([]ResourceContents, int, error) {
	var params struct {
		URI string `json:"uri"`
	}
	if len(rawParams) > 0 {
		if err := json.Unmarshal(rawParams, &params); err != nil {
			return nil, jsonRPCInvalidParams, fmt.Errorf("invalid resources/read params: %w", err)
		}
	}
	uri := strings.TrimSpace(params.URI)
	if uri == "" {
		return nil, jsonRPCInvalidParams, errors.New("resources/read requires a uri")
	}

	requested, err := pathFromURI(uri)
	if err != nil {
		return nil, jsonRPCInvalidParams, err
	}

	absolute, err := server.resolveResourcePath(requested)
	if err != nil {
		return nil, jsonRPCResourceNotFound, err
	}

	info, err := os.Stat(absolute)
	if err != nil {
		return nil, jsonRPCResourceNotFound, fmt.Errorf("resource not found: %s", uri)
	}
	if info.IsDir() {
		return nil, jsonRPCInvalidParams, fmt.Errorf("resource is a directory, not a file: %s", uri)
	}
	if info.Size() > maxResourceBytes {
		return nil, jsonRPCInvalidParams, fmt.Errorf("resource exceeds %d-byte limit: %s", maxResourceBytes, uri)
	}

	data, err := os.ReadFile(absolute)
	if err != nil {
		return nil, jsonRPCResourceNotFound, fmt.Errorf("resource not found: %s", uri)
	}

	contents := ResourceContents{
		URI:      uri,
		MimeType: mimeTypeForPath(absolute),
	}
	if looksBinary(absolute, data) {
		contents.Blob = base64.StdEncoding.EncodeToString(data)
		if contents.MimeType == "" || strings.HasPrefix(contents.MimeType, "text/") {
			contents.MimeType = "application/octet-stream"
		}
	} else {
		contents.Text = string(data)
		if contents.MimeType == "" {
			contents.MimeType = "text/plain; charset=utf-8"
		}
	}
	return []ResourceContents{contents}, 0, nil
}

func (server toolServer) resolveResourcePath(requested string) (string, error) {
	if !filepath.IsAbs(requested) {
		return "", errors.New("resource uri must be an absolute file path")
	}
	cleaned := filepath.Clean(requested)

	resolved, err := filepath.EvalSymlinks(cleaned)
	if err != nil {
		return "", errors.New("resource is outside the allowed workspace scope")
	}
	for _, root := range server.resourceRoots() {
		realRoot, rootErr := filepath.EvalSymlinks(root)
		if rootErr != nil {
			realRoot = filepath.Clean(root)
		}
		if containedInRoot(realRoot, resolved) {
			return resolved, nil
		}
	}
	return "", errors.New("resource is outside the allowed workspace scope")
}

func containedInRoot(root string, target string) bool {
	root = filepath.Clean(root)
	target = filepath.Clean(target)
	if target == root {
		return true
	}
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	if rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return false
	}
	return !filepath.IsAbs(rel)
}

func fileURI(absolute string) string {
	slashed := filepath.ToSlash(absolute)
	if !strings.HasPrefix(slashed, "/") {
		slashed = "/" + slashed
	}
	u := url.URL{Scheme: "file", Path: slashed}
	return u.String()
}

func pathFromURI(uri string) (string, error) {
	parsed, err := url.Parse(uri)
	if err != nil {
		return "", fmt.Errorf("invalid resource uri: %s", uri)
	}
	if parsed.Scheme != "file" {
		return "", fmt.Errorf("unsupported resource uri scheme: %s", uri)
	}
	if parsed.Host != "" && !strings.EqualFold(parsed.Host, "localhost") {
		return "", fmt.Errorf("resource uri host is not supported: %s", uri)
	}
	if parsed.Path == "" {
		return "", errors.New("resource uri has no path")
	}
	decoded := filepath.FromSlash(parsed.Path)
	if len(decoded) >= 3 && decoded[0] == filepath.Separator && decoded[2] == ':' {
		decoded = decoded[1:]
	}
	return decoded, nil
}

func mimeTypeForPath(file string) string {
	ext := strings.ToLower(path.Ext(filepath.ToSlash(file)))
	if ext == "" {
		return "text/plain; charset=utf-8"
	}
	if mimeType := mime.TypeByExtension(ext); mimeType != "" {
		return mimeType
	}
	switch ext {
	case ".go", ".rs", ".py", ".rb", ".sh", ".bash", ".zsh", ".c", ".h", ".cc",
		".cpp", ".hpp", ".java", ".kt", ".swift", ".php", ".lua", ".sql", ".proto",
		".tf", ".dart", ".ex", ".exs", ".vue", ".svelte", ".toml":
		return "text/plain; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}

func looksBinary(file string, data []byte) bool {
	if workspaceindex.LooksBinaryPath(file) {
		return true
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return true
	}
	if !utf8.Valid(data) {
		return true
	}
	sniff := data
	if len(sniff) > 512 {
		sniff = sniff[:512]
	}
	contentType := http.DetectContentType(sniff)
	return strings.HasPrefix(contentType, "application/octet-stream")
}
