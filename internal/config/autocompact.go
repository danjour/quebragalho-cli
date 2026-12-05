package config

import (
	"fmt"
	"strings"
)

const (
	AutoCompactAutomatic = 0
	AutoCompactOff       = -1
	MinAutoCompactLimit  = 20_000
	MaxAutoCompactLimit  = 100_000_000
)

func NormalizeAutoCompactLimit(limit int) int {
	if limit < 0 {
		return AutoCompactOff
	}
	if limit == 0 {
		return AutoCompactAutomatic
	}
	if limit < MinAutoCompactLimit {
		return MinAutoCompactLimit
	}
	if limit > MaxAutoCompactLimit {
		return MaxAutoCompactLimit
	}
	return limit
}

func ParseAutoCompactLimit(text string) (int, error) {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return 0, fmt.Errorf("auto-compact limit is required: expected auto, off, or a token count like 400k")
	}
	lowered := strings.ToLower(trimmed)
	if lowered == "auto" {
		return AutoCompactAutomatic, nil
	}
	if lowered == "off" {
		return AutoCompactOff, nil
	}
	multiplier := 1
	digits := lowered
	if strings.HasSuffix(lowered, "k") {
		multiplier = 1_000
		digits = lowered[:len(lowered)-1]
	} else if strings.HasSuffix(lowered, "m") {
		multiplier = 1_000_000
		digits = lowered[:len(lowered)-1]
	}
	if digits == "" {
		return 0, fmt.Errorf("invalid auto-compact limit %q: expected auto, off, or a token count like 400k", text)
	}
	for _, r := range digits {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("invalid auto-compact limit %q: expected auto, off, or a token count like 400k", text)
		}
	}
	digitLimit := MaxAutoCompactLimit / multiplier
	value := 0
	for _, r := range digits {
		digit := int(r - '0')
		if value > (digitLimit-digit)/10 {
			return 0, fmt.Errorf("invalid auto-compact limit %q: exceeds the maximum of %d tokens", text, MaxAutoCompactLimit)
		}
		value = value*10 + digit
	}
	result := value * multiplier
	if result < MinAutoCompactLimit {
		return 0, fmt.Errorf("invalid auto-compact limit %q: must be auto, off, or at least %d tokens", text, MinAutoCompactLimit)
	}
	return result, nil
}

func FormatAutoCompactLimit(limit int) string {
	if limit == 0 {
		return "auto"
	}
	if limit < 0 {
		return "off"
	}
	if limit%1_000_000 == 0 {
		return fmt.Sprintf("%dm", limit/1_000_000)
	}
	if limit%1_000 == 0 {
		return fmt.Sprintf("%dk", limit/1_000)
	}
	return fmt.Sprintf("%d", limit)
}
