package acpagent

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/quebragalho-dev/quebragalho-cli/internal/agentaccounts"
)

const devinModelsMaxOutput = 4 << 20

const devinModelsTextLimit = 200

type DevinModelPrice struct {
	Free   bool
	Input  float64
	Output float64
	Cached float64
}

func stripDevinText(s string) string {
	var out strings.Builder
	for _, r := range s {
		if r == '\n' {
			continue
		}
		if r == '\t' {
			continue
		}
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			continue
		}
		out.WriteRune(r)
		if out.Len() > devinModelsTextLimit*4 {
			break
		}
	}
	trimmed := strings.TrimSpace(out.String())
	runes := []rune(trimmed)
	if len(runes) > devinModelsTextLimit {
		return string(runes[:devinModelsTextLimit-1]) + "…"
	}
	return trimmed
}

var (
	devinInputRe  = regexp.MustCompile(`\$([0-9]+(?:\.[0-9]+)?)\s*/\s*1M\s+Input`)
	devinCachedRe = regexp.MustCompile(`\$([0-9]+(?:\.[0-9]+)?)\s*/\s*1M\s+Cached\s+input`)
	devinOutputRe = regexp.MustCompile(`\$([0-9]+(?:\.[0-9]+)?)\s*/\s*1M\s+Output`)
)

func devinPriceNumbers(costSummary string) (input, output, cached float64, ok bool) {
	input, hasInput := devinAmount(devinInputRe, costSummary)
	output, hasOutput := devinAmount(devinOutputRe, costSummary)
	cached, hasCached := devinAmount(devinCachedRe, costSummary)
	if !hasInput && !hasOutput && !hasCached {
		return 0, 0, 0, false
	}
	return input, output, cached, true
}

func devinAmount(re *regexp.Regexp, s string) (float64, bool) {
	match := re.FindStringSubmatch(s)
	if len(match) != 2 {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(match[1]), 64)
	if err != nil {
		return 0, false
	}
	return v, true
}

func ParseDevinModelsJSON(data []byte) (map[string]DevinModelPrice, error) {
	if len(data) > devinModelsMaxOutput {
		return nil, fmt.Errorf("devin models output over %d bytes", devinModelsMaxOutput)
	}
	var root struct {
		Families []struct {
			Variants []struct {
				ModelUID    string `json:"model_uid"`
				CostTier    string `json:"cost_tier"`
				CostSummary string `json:"cost_summary"`
			} `json:"variants"`
		} `json:"families"`
	}
	if err := json.Unmarshal(data, &root); err != nil {
		return nil, err
	}
	out := map[string]DevinModelPrice{}
	for _, family := range root.Families {
		for _, variant := range family.Variants {
			uid := stripDevinText(strings.TrimSpace(variant.ModelUID))
			if uid == "" {
				continue
			}
			key := strings.ToLower(uid)
			if _, seen := out[key]; seen {
				continue
			}
			tier := strings.TrimSpace(variant.CostTier)
			summary := strings.TrimSpace(variant.CostSummary)
			if len(summary) > 2000 {
				summary = summary[:2000]
			}
			if strings.EqualFold(tier, "Free") {
				out[key] = DevinModelPrice{Free: true}
				continue
			}
			if input, output, cached, ok := devinPriceNumbers(summary); ok {
				out[key] = DevinModelPrice{Input: input, Output: output, Cached: cached}
				continue
			}
		}
	}
	return out, nil
}

func ModelsFromCommand(ctx context.Context, options Options, modelsArgs []string, format string) (map[string]DevinModelPrice, error) {
	if options.LookPath == nil {
		options.LookPath = exec.LookPath
	}
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	tmp, err := os.MkdirTemp("", "qg-models-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	path, err := options.LookPath(options.Command)
	if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(path) {
		return nil, fmt.Errorf("%s: refused a relative client path %q", options.Name, path)
	}
	env := options.Env
	if env == nil {
		env = os.Environ()
	}
	env, err = agentaccounts.Env(options.ProviderID, options.Account, env)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, path, modelsArgs...)
	cmd.Env = ScrubEnv(env)
	cmd.Dir = tmp
	cmd.WaitDelay = 2 * time.Second
	output, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	if len(output) > devinModelsMaxOutput {
		return nil, fmt.Errorf("devin models output over %d bytes", devinModelsMaxOutput)
	}
	switch strings.TrimSpace(format) {
	case "devin-models-json":
		return ParseDevinModelsJSON(output)
	default:
		return nil, fmt.Errorf("unknown models format %q", format)
	}
}
