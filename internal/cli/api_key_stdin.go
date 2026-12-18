package cli

import (
	"errors"
	"fmt"
	"github.com/quebragalho-dev/quebragalho-cli/internal/i18n"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

func warnAPIKeyArgv(stderr io.Writer) {
	_, _ = fmt.Fprintln(stderr, helpText(i18n.CLIErrorAPIKeyArgvWarning))
}

func readAPIKeyStdin(stdin io.Reader, stderr io.Writer) (string, error) {
	if stdin == nil {
		return "", errors.New("--api-key-stdin requer uma entrada padrão")
	}
	if file, ok := stdin.(*os.File); ok && term.IsTerminal(int(file.Fd())) {
		if _, err := fmt.Fprint(stderr, helpText(i18n.CLIErrorAPIKeyPrompt)); err != nil {
			return "", err
		}
		hidden, err := term.ReadPassword(int(file.Fd()))
		_, _ = fmt.Fprintln(stderr)
		if err != nil {
			return "", fmt.Errorf("ler a chave de API da entrada padrão: %w", err)
		}
		return cleanAPIKeyStdin(string(hidden))
	}
	var value strings.Builder
	for {
		var b [1]byte
		n, err := stdin.Read(b[:])
		if n > 0 {
			if b[0] == '\n' {
				break
			}
			value.WriteByte(b[0])
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return "", fmt.Errorf("ler a chave de API da entrada padrão: %w", err)
		}
	}
	return cleanAPIKeyStdin(value.String())
}

func cleanAPIKeyStdin(value string) (string, error) {
	key := strings.TrimSpace(value)
	if key == "" {
		return "", errors.New("--api-key-stdin: entrada padrão vazia; envie a chave de API")
	}
	return key, nil
}
