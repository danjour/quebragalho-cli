package cli

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/term"
)

const apiKeyArgvWarning = "aviso: --api-key deixa a chave no histórico do shell e na lista de processos; prefira QG_API_KEY ou --api-key-stdin."

func warnAPIKeyArgv(stderr io.Writer) {
	_, _ = fmt.Fprintln(stderr, apiKeyArgvWarning)
}

func readAPIKeyStdin(stdin io.Reader, stderr io.Writer) (string, error) {
	if stdin == nil {
		return "", errors.New("--api-key-stdin requer uma entrada padrão")
	}
	if file, ok := stdin.(*os.File); ok && term.IsTerminal(int(file.Fd())) {
		if _, err := fmt.Fprint(stderr, "Chave de API: "); err != nil {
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
