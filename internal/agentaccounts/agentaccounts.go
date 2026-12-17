package agentaccounts

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/userdirs"
)

var ErrNotFound = errors.New("conta não encontrada")

type Account struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Created string `json:"created"`
	Home    string `json:"home,omitempty"`
}

type accountFile struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Created string `json:"created"`
}

var supportedIDs = []string{"claude-agent", "codex-agent", "antigravity-agent"}

func SupportedIDs() []string {
	return append([]string(nil), supportedIDs...)
}

func Supported(catalogID string) bool {
	switch strings.TrimSpace(catalogID) {
	case "claude-agent", "codex-agent", "antigravity-agent":
		return true
	}
	return false
}

func unsupportedError(catalogID string) error {
	catalogID = strings.TrimSpace(catalogID)
	if catalogID == "devin-agent" {
		return fmt.Errorf("contas múltiplas ainda não são suportadas para o Devin")
	}
	if catalogID == "" {
		return errors.New("contas múltiplas ainda não são suportadas para este cliente")
	}
	return fmt.Errorf("contas múltiplas ainda não são suportadas para %s", catalogID)
}

func IsSistema(accountID string) bool {
	id := strings.ToLower(strings.TrimSpace(accountID))
	return id == "" || id == "sistema" || id == "system"
}

func Root() (string, error) {
	dataHome, err := userdirs.DataHome(userdirs.MapEnvironment(nil), userdirs.DataModeXDGUnvalidated)
	if err != nil {
		return "", err
	}
	if dataHome == "" {
		return "", errors.New("não foi possível localizar a pasta de dados do usuário")
	}
	return filepath.Join(dataHome, "qg", "accounts"), nil
}

func Slug(name string) string {
	var builder strings.Builder
	lastDash := true
	for _, r := range name {
		if r >= 'A' && r <= 'Z' {
			r = r - 'A' + 'a'
		}
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			builder.WriteRune(r)
			lastDash = false
			continue
		}
		if !lastDash {
			builder.WriteByte('-')
			lastDash = true
		}
	}
	slug := strings.Trim(builder.String(), "-")
	if len(slug) > 40 {
		slug = strings.Trim(slug[:40], "-")
	}
	return slug
}

func catalogDir(catalogID string) (string, error) {
	root, err := Root()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, strings.TrimSpace(catalogID)), nil
}

func mkdirAll0700(path string) error {
	if runtime.GOOS == "windows" {
		return os.MkdirAll(path, 0o755)
	}
	return os.MkdirAll(path, 0o700)
}

func writeFile0600(path string, data []byte) error {
	if runtime.GOOS == "windows" {
		return os.WriteFile(path, data, 0o600)
	}
	return os.WriteFile(path, data, 0o600)
}

func validID(id string) bool {
	return id != "" && Slug(id) == id
}

func notFoundError(catalogID, id string) error {
	return fmt.Errorf("%w: %s/%s", ErrNotFound, catalogID, id)
}

func readAccount(catalogID, id string) (Account, error) {
	if !validID(id) {
		return Account{}, notFoundError(catalogID, id)
	}
	dir, err := catalogDir(catalogID)
	if err != nil {
		return Account{}, err
	}
	accountDir := filepath.Join(dir, id)
	info, err := os.Lstat(accountDir)
	if err != nil {
		if os.IsNotExist(err) {
			return Account{}, notFoundError(catalogID, id)
		}
		return Account{}, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return Account{}, notFoundError(catalogID, id)
	}
	homeDir := filepath.Join(accountDir, "home")
	if homeInfo, err := os.Lstat(homeDir); err == nil {
		if homeInfo.Mode()&os.ModeSymlink != 0 || !homeInfo.IsDir() {
			return Account{}, notFoundError(catalogID, id)
		}
	} else if !os.IsNotExist(err) {
		return Account{}, err
	}
	data, err := os.ReadFile(filepath.Join(accountDir, "account.json"))
	if err != nil {
		if os.IsNotExist(err) {
			return Account{ID: id, Name: id, Home: homeDir}, nil
		}
		return Account{}, err
	}
	var stored accountFile
	if err := json.Unmarshal(data, &stored); err != nil {
		return Account{ID: id, Name: id, Home: homeDir}, nil
	}
	account := Account{
		ID:      id,
		Name:    strings.TrimSpace(stored.Name),
		Created: strings.TrimSpace(stored.Created),
		Home:    homeDir,
	}
	if account.Name == "" {
		account.Name = account.ID
	}
	return account, nil
}

func Get(catalogID, id string) (Account, error) {
	if !Supported(catalogID) {
		return Account{}, unsupportedError(catalogID)
	}
	if !validID(id) {
		return Account{}, notFoundError(catalogID, id)
	}
	account, err := readAccount(catalogID, id)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Account{}, notFoundError(catalogID, id)
		}
		return Account{}, err
	}
	return account, nil
}

func List(catalogID string) ([]Account, error) {
	if !Supported(catalogID) {
		return nil, unsupportedError(catalogID)
	}
	dir, err := catalogDir(catalogID)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	accounts := make([]Account, 0, len(entries))
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 || !entry.IsDir() {
			continue
		}
		account, err := readAccount(catalogID, entry.Name())
		if err != nil {
			continue
		}
		accounts = append(accounts, account)
	}
	sort.SliceStable(accounts, func(i, j int) bool {
		left := strings.ToLower(accounts[i].Name)
		right := strings.ToLower(accounts[j].Name)
		if left == right {
			return accounts[i].ID < accounts[j].ID
		}
		return left < right
	})
	return accounts, nil
}

func Add(catalogID, name string) (Account, error) {
	if !Supported(catalogID) {
		return Account{}, unsupportedError(catalogID)
	}
	name = strings.TrimSpace(name)
	id := Slug(name)
	if id == "" {
		return Account{}, fmt.Errorf("nome de conta inválido %q: use letras, números ou hífens", name)
	}
	if id == "sistema" || id == "system" {
		return Account{}, fmt.Errorf("nome de conta %q é reservado (a conta padrão é \"sistema\")", name)
	}
	dir, err := catalogDir(catalogID)
	if err != nil {
		return Account{}, err
	}
	accountDir := filepath.Join(dir, id)
	if _, err := os.Stat(accountDir); err == nil {
		return Account{}, fmt.Errorf("conta %q (%s) já existe para %s", id, name, catalogID)
	} else if !os.IsNotExist(err) {
		return Account{}, err
	}
	home := filepath.Join(accountDir, "home")
	if err := mkdirAll0700(home); err != nil {
		return Account{}, err
	}
	if runtime.GOOS != "windows" {
		_ = os.Chmod(dir, 0o700)
		_ = os.Chmod(accountDir, 0o700)
		_ = os.Chmod(home, 0o700)
	}
	account := Account{
		ID:      id,
		Name:    name,
		Created: time.Now().UTC().Format(time.RFC3339),
		Home:    home,
	}
	data, err := json.MarshalIndent(accountFile{ID: account.ID, Name: account.Name, Created: account.Created}, "", "  ")
	if err != nil {
		return Account{}, err
	}
	data = append(data, '\n')
	if err := writeFile0600(filepath.Join(accountDir, "account.json"), data); err != nil {
		return Account{}, err
	}
	return account, nil
}

func Rename(catalogID, id string, novoNome string) (Account, error) {
	if !Supported(catalogID) {
		return Account{}, unsupportedError(catalogID)
	}
	if IsSistema(id) {
		return Account{}, errors.New("a conta sistema não pode ser renomeada")
	}
	if !validID(id) {
		return Account{}, notFoundError(catalogID, id)
	}
	account, err := Get(catalogID, id)
	if err != nil {
		return Account{}, err
	}
	novoNome = strings.TrimSpace(novoNome)
	novoID := Slug(novoNome)
	if novoID == "" {
		return Account{}, fmt.Errorf("nome de conta inválido %q: use letras, números ou hífens", novoNome)
	}
	if novoID == "sistema" || novoID == "system" {
		return Account{}, fmt.Errorf("nome de conta %q é reservado (a conta padrão é \"sistema\")", novoNome)
	}
	stored, err := List(catalogID)
	if err != nil {
		return Account{}, err
	}
	for _, other := range stored {
		if !strings.EqualFold(other.ID, account.ID) && strings.EqualFold(other.Name, novoNome) {
			return Account{}, fmt.Errorf("conta %q (%s) já existe para %s", novoID, novoNome, catalogID)
		}
	}
	data, err := json.MarshalIndent(accountFile{ID: account.ID, Name: novoNome, Created: account.Created}, "", "  ")
	if err != nil {
		return Account{}, err
	}
	data = append(data, '\n')
	dir, err := catalogDir(catalogID)
	if err != nil {
		return Account{}, err
	}
	accountDir := filepath.Join(dir, account.ID)
	tmp, err := os.CreateTemp(accountDir, ".account-*.tmp")
	if err != nil {
		return Account{}, err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return Account{}, err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return Account{}, err
	}
	if err := os.Rename(tmpPath, filepath.Join(accountDir, "account.json")); err != nil {
		_ = os.Remove(tmpPath)
		return Account{}, err
	}
	account.Name = novoNome
	return account, nil
}

func Remove(catalogID, id string) error {
	if !Supported(catalogID) {
		return unsupportedError(catalogID)
	}
	if IsSistema(id) {
		return errors.New("a conta sistema não pode ser removida")
	}
	if !validID(id) {
		return notFoundError(catalogID, id)
	}
	account, err := Get(catalogID, id)
	if err != nil {
		return err
	}
	dir, err := catalogDir(catalogID)
	if err != nil {
		return err
	}
	target := filepath.Join(dir, account.ID)
	if !strings.HasPrefix(filepath.Clean(target), filepath.Clean(dir)+string(filepath.Separator)) {
		return fmt.Errorf("caminho da conta %q é inválido", account.ID)
	}
	return os.RemoveAll(target)
}

func DefaultHome(catalogID string) (string, error) {
	homeDir, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	switch strings.TrimSpace(catalogID) {
	case "claude-agent":
		if value := strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR")); value != "" {
			return value, nil
		}
		return filepath.Join(homeDir, ".claude"), nil
	case "codex-agent":
		if value := strings.TrimSpace(os.Getenv("CODEX_HOME")); value != "" {
			return value, nil
		}
		return filepath.Join(homeDir, ".codex"), nil
	case "antigravity-agent":
		return homeDir, nil
	}
	return "", unsupportedError(catalogID)
}

func DefaultAccount(catalogID string) (Account, error) {
	home, err := DefaultHome(catalogID)
	if err != nil {
		return Account{}, err
	}
	return Account{ID: "sistema", Name: "sistema", Home: home}, nil
}

func State(catalogID string, account Account) (bool, string) {
	home := strings.TrimSpace(account.Home)
	if home == "" {
		return false, ""
	}
	switch strings.TrimSpace(catalogID) {
	case "claude-agent":
		path := filepath.Join(home, ".claude.json")
		if IsSistema(account.ID) && strings.TrimSpace(os.Getenv("CLAUDE_CONFIG_DIR")) == "" {
			if userHome, err := os.UserHomeDir(); err == nil {
				path = filepath.Join(userHome, ".claude.json")
			}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return false, ""
		}
		var parsed struct {
			OAuthAccount map[string]json.RawMessage `json:"oauthAccount"`
		}
		if err := json.Unmarshal(data, &parsed); err != nil || len(parsed.OAuthAccount) == 0 {
			return false, ""
		}
		email := ""
		if raw, ok := parsed.OAuthAccount["emailAddress"]; ok {
			_ = json.Unmarshal(raw, &email)
		}
		return true, strings.TrimSpace(email)
	case "codex-agent":
		if _, err := os.Stat(filepath.Join(home, "auth.json")); err == nil {
			return true, ""
		}
		return false, ""
	case "antigravity-agent":
		if _, err := os.Stat(filepath.Join(home, ".gemini", "antigravity-cli", "antigravity-oauth-token")); err == nil {
			return true, ""
		}
		return false, ""
	}
	return false, ""
}

func envValue(env []string, key string) string {
	for _, entry := range env {
		name, value, ok := strings.Cut(entry, "=")
		if ok && strings.EqualFold(name, key) {
			return value
		}
	}
	return ""
}

func withEnv(env []string, key, value string) []string {
	out := make([]string, 0, len(env)+1)
	for _, entry := range env {
		name, _, _ := strings.Cut(entry, "=")
		if strings.EqualFold(name, key) {
			continue
		}
		out = append(out, entry)
	}
	return append(out, key+"="+value)
}

var claudeSharedItems = []string{"projects", "file-history", "todos", "plans", "skills", "agents", "commands", "plugins", "CLAUDE.md"}

func prepareClaude(home string, base []string) {
	sourceDir := strings.TrimSpace(envValue(base, "CLAUDE_CONFIG_DIR"))
	if sourceDir == "" {
		if value := strings.TrimSpace(envValue(base, "HOME")); value != "" {
			sourceDir = filepath.Join(value, ".claude")
		} else if userHome, err := os.UserHomeDir(); err == nil {
			sourceDir = filepath.Join(userHome, ".claude")
		}
	}
	if sourceDir == "" {
		return
	}
	_ = mkdirAll0700(home)
	for _, item := range claudeSharedItems {
		source := filepath.Join(sourceDir, item)
		if _, err := os.Lstat(source); err != nil {
			continue
		}
		dest := filepath.Join(home, item)
		if _, err := os.Lstat(dest); err == nil {
			continue
		}
		_ = os.Symlink(source, dest)
	}
}

func Env(catalogID, accountID string, base []string) ([]string, error) {
	if IsSistema(accountID) {
		return base, nil
	}
	if !Supported(catalogID) {
		return nil, unsupportedError(catalogID)
	}
	account, err := Get(catalogID, accountID)
	if err != nil {
		return nil, err
	}
	home := account.Home
	switch strings.TrimSpace(catalogID) {
	case "claude-agent":
		prepareClaude(home, base)
		return withEnv(base, "CLAUDE_CONFIG_DIR", home), nil
	case "codex-agent":
		return withEnv(base, "CODEX_HOME", home), nil
	case "antigravity-agent":
		out := withEnv(base, "HOME", home)
		if runtime.GOOS == "windows" {
			out = withEnv(out, "USERPROFILE", home)
		}
		out = withEnv(out, "AGY_CLI_FORCE_FILE_TOKEN_STORAGE", "1")
		return out, nil
	}
	return nil, unsupportedError(catalogID)
}
