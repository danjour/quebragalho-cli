package cli

import (
	"fmt"
	neturl "net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/config"
	"github.com/quebragalho-dev/quebragalho-cli/internal/dictation"
	"github.com/quebragalho-dev/quebragalho-cli/internal/tui"
)

const (
	defaultGroqSTTModel   = "whisper-large-v3-turbo"
	defaultOpenAISTTModel = "whisper-1"
	groqSTTBaseURL        = "https://api.groq.com/openai/v1"
)

func newDictationTranscriberFactory(resolved config.ResolvedConfig, userConfigPath string) func(config.STTConfig, bool) (tui.Transcriber, bool, error) {
	return func(stt config.STTConfig, preferStreaming bool) (tui.Transcriber, bool, error) {
		if preferStreaming {
			t, err := buildStreamingTranscriber(stt, resolved, userConfigPath)
			switch {
			case err == nil && t != nil:
				return t, true, nil
			case err != nil && stt.STTStreamProvider() != config.STTProviderLocal:
				return nil, true, err
			}
		}
		t, err := buildBatchTranscriber(stt, resolved, userConfigPath)
		return t, false, err
	}
}

func buildStreamingTranscriber(stt config.STTConfig, resolved config.ResolvedConfig, userConfigPath string) (dictation.Transcriber, error) {
	switch stt.STTStreamProvider() {
	case config.STTProviderDeepgram:
		key := resolveSTTKey(resolved, userConfigPath, dictation.StreamProviderDeepgram, "DEEPGRAM_API_KEY")
		return dictation.NewDeepgramTranscriber(dictation.DeepgramConfig{
			APIKey:   key,
			Model:    stt.StreamModel,
			Language: stt.Language,
		})
	case config.STTProviderOpenAI:
		key := resolveSTTKey(resolved, userConfigPath, dictation.ProviderOpenAI, "OPENAI_API_KEY")
		return dictation.NewOpenAIRealtimeTranscriber(dictation.OpenAIRealtimeConfig{
			APIKey: key,
			Model:  stt.StreamModel,
		})
	default:
		localWanted := stt.StreamProvider == config.STTProviderLocal || stt.STTProvider() == config.STTProviderLocal
		if !localWanted {
			return nil, nil
		}
		if strings.TrimSpace(stt.LocalModelPath) == "" {
			return nil, nil
		}
		if libPath := dictation.CanUseSherpaCAPI(stt.LocalModelPath, resolveLocalOnlineBinary(stt)); libPath != "" {
			return dictation.NewLocalStreamingTranscriber(dictation.LocalConfig{
				Binary:     resolveLocalOnlineBinary(stt),
				ModelPath:  stt.LocalModelPath,
				NumThreads: stt.NumThreads,
				Online:     true,
			}, libPath)
		}
		inner, err := newLocalFileTranscriber(stt)
		if err != nil {
			return nil, err
		}
		return dictation.NewRollingTranscriber(inner, dictation.RollingOptions{}), nil
	}
}

func buildBatchTranscriber(stt config.STTConfig, resolved config.ResolvedConfig, userConfigPath string) (dictation.Transcriber, error) {
	switch stt.STTProvider() {
	case config.STTProviderGroq:
		key := resolveSTTKey(resolved, userConfigPath, dictation.ProviderGroq, "GROQ_API_KEY")
		model := stt.Model
		if model == "" {
			model = defaultGroqSTTModel
		}
		return dictation.NewCloudTranscriber(dictation.CloudConfig{
			Provider: dictation.ProviderGroq,
			BaseURL:  groqSTTBaseURL,
			APIKey:   key,
			Model:    model,
			Language: stt.Language,
		})
	case config.STTProviderOpenAI:
		key := resolveSTTKey(resolved, userConfigPath, dictation.ProviderOpenAI, "OPENAI_API_KEY")
		model := stt.Model
		if model == "" {
			model = defaultOpenAISTTModel
		}
		return dictation.NewCloudTranscriber(dictation.CloudConfig{
			Provider: dictation.ProviderOpenAI,
			BaseURL:  config.OpenAIBaseURL,
			APIKey:   key,
			Model:    model,
			Language: stt.Language,
		})
	default:
		return newLocalFileTranscriber(stt)
	}
}

func newLocalFileTranscriber(stt config.STTConfig) (dictation.Transcriber, error) {
	online := dictation.StreamingModelDir(stt.LocalModelPath)
	binary := stt.LocalBinary
	if online {
		binary = resolveLocalOnlineBinary(stt)
	}
	return dictation.NewLocalTranscriber(dictation.LocalConfig{
		Binary:     binary,
		ModelPath:  stt.LocalModelPath,
		NumThreads: stt.NumThreads,
		Online:     online,
	})
}

func resolveLocalOnlineBinary(stt config.STTConfig) string {
	if b := strings.TrimSpace(stt.LocalOnlineBinary); b != "" {
		return b
	}
	if bin := strings.TrimSpace(stt.LocalBinary); bin != "" && strings.ContainsAny(bin, `/\`) {
		name := "sherpa-onnx"
		if strings.EqualFold(filepath.Ext(bin), ".exe") {
			name += ".exe"
		}
		candidate := filepath.Join(filepath.Dir(bin), name)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

func sttEnvVar(provider string) string {
	switch provider {
	case dictation.ProviderGroq:
		return "GROQ_API_KEY"
	case dictation.ProviderOpenAI:
		return "OPENAI_API_KEY"
	case dictation.StreamProviderDeepgram:
		return "DEEPGRAM_API_KEY"
	}
	return ""
}

func newSTTKeyStatus(resolved config.ResolvedConfig, userConfigPath string) func(string) bool {
	return func(provider string) bool {
		return resolveSTTKey(resolved, userConfigPath, provider, sttEnvVar(provider)) != ""
	}
}

func newSaveSTTKey(userConfigPath string) func(string, string) error {
	return func(provider, key string) error {
		if strings.TrimSpace(userConfigPath) == "" {
			return fmt.Errorf("no config path to store the key")
		}
		store, err := config.ProviderKeyStoreAt(filepath.Dir(userConfigPath))
		if err != nil {
			return err
		}
		return store.Set(provider, strings.TrimSpace(key))
	}
}

func resolveSTTKey(resolved config.ResolvedConfig, userConfigPath, provider, envVar string) string {
	if key := keyFromConfiguredProviders(resolved, provider); key != "" {
		return key
	}
	if userConfigPath != "" {
		if store, err := config.ProviderKeyStoreAt(filepath.Dir(userConfigPath)); err == nil {
			if key, ok, _ := store.Get(provider); ok && strings.TrimSpace(key) != "" {
				return strings.TrimSpace(key)
			}
		}
	}
	return strings.TrimSpace(os.Getenv(envVar))
}

func keyFromConfiguredProviders(resolved config.ResolvedConfig, provider string) string {
	provider = strings.ToLower(provider)
	profiles := append([]config.ProviderProfile{resolved.Provider}, resolved.Providers...)
	for _, p := range profiles {
		if strings.TrimSpace(p.APIKey) == "" {
			continue
		}
		if providerMatches(p, provider) {
			return strings.TrimSpace(p.APIKey)
		}
	}
	return ""
}

func providerMatches(p config.ProviderProfile, provider string) bool {
	provider = strings.ToLower(provider)
	for _, f := range []string{
		strings.ToLower(p.CatalogID),
		strings.ToLower(p.Provider),
		strings.ToLower(string(p.ProviderKind)),
		strings.ToLower(p.Name),
	} {
		if f != "" && strings.Contains(f, provider) {
			return true
		}
	}
	if u, err := neturl.Parse(p.BaseURL); err == nil && u.Host != "" {
		if host := strings.ToLower(u.Host); strings.Contains(host, provider) {
			return true
		}
	}
	return false
}
