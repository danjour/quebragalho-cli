package mediagen

import (
	"fmt"
	"math/big"
	"regexp"
	"strings"

	"github.com/quebragalho-dev/quebragalho-cli/internal/qgaccount"
)

// Estimate is the exact-decimal quote for one image generation: the "generate"
// price at a resolution in both currencies plus the paid balance left after
// the generation. Amounts stay decimal strings; floats never touch money.
type Estimate struct {
	ModelID     string
	DisplayName string
	Resolution  string
	// Seconds is set for video quotes (price per second times duration);
	// zero means an image quote (fixed price per image).
	Seconds      int
	PriceUSD     string
	PriceBRL     string
	PaidAfterBRL string
}

// EstimateGenerate quotes operation "generate" at a resolution ("1K" when
// empty) against the paid ("default") wallet: media models take
// accepts_bonus=false, so bonus never counts. A model without a published
// price for the resolution, an unreadable balance, or a balance short of the
// price is a Portuguese error — never a generation.
func EstimateGenerate(model qgaccount.ModelInfo, resolution string, balance qgaccount.Balance) (Estimate, error) {
	if strings.TrimSpace(resolution) == "" {
		resolution = DefaultResolution
	}
	resolution = strings.TrimSpace(resolution)
	priceUSD, ok := imagePrice(model.ImagePricing, "generate", resolution)
	if !ok {
		return Estimate{}, fmt.Errorf("o modelo %s não tem preço publicado para gerar em %s. Sem preço, o qg não gera", modelLabel(model), resolution)
	}
	priceBRL, ok := imagePrice(model.ImagePricingBRL, "generate", resolution)
	if !ok {
		return Estimate{}, fmt.Errorf("o modelo %s não tem preço em reais para gerar em %s. Sem preço, o qg não gera", modelLabel(model), resolution)
	}
	after, ok := subtractDecimals(strings.TrimSpace(balance.Default), strings.TrimSpace(priceBRL))
	if !ok {
		return Estimate{}, fmt.Errorf("não foi possível ler o saldo pago. Tente de novo")
	}
	if strings.HasPrefix(after, "-") {
		return Estimate{}, fmt.Errorf("saldo recarregado insuficiente para gerar a imagem; bônus não vale para imagem e vídeo. Recarregue o saldo e tente de novo")
	}
	return Estimate{
		ModelID:      model.ID,
		DisplayName:  modelLabel(model),
		Resolution:   resolution,
		PriceUSD:     strings.TrimSpace(priceUSD),
		PriceBRL:     strings.TrimSpace(priceBRL),
		PaidAfterBRL: after,
	}, nil
}

// ApprovalText renders the quote for the permission prompt: model, resolution,
// price in reais (and dollars) and the paid balance left after the generation.
// PR E uses it as the permission Reason.
func (e Estimate) ApprovalText() (string, error) {
	priceBRL, err := qgaccount.FormatBRL(e.PriceBRL)
	if err != nil {
		return "", fmt.Errorf("aprovação: preço inválido (%v)", err)
	}
	afterBRL, err := qgaccount.FormatBRL(e.PaidAfterBRL)
	if err != nil {
		return "", fmt.Errorf("aprovação: saldo inválido (%v)", err)
	}
	priceUSD, err := formatUSD(e.PriceUSD)
	if err != nil {
		return "", fmt.Errorf("aprovação: preço em dólar inválido (%v)", err)
	}
	if e.Seconds > 0 {
		return fmt.Sprintf("Gerar vídeo\nmodelo: %s (%s)\nduração: %ds\nresolução: %s\npreço: %s (%s)\nsaldo pago depois: %s",
			e.DisplayName, e.ModelID, e.Seconds, e.Resolution, priceBRL, priceUSD, afterBRL), nil
	}
	return fmt.Sprintf("Gerar imagem\nmodelo: %s (%s)\nresolução: %s\npreço: %s (%s)\nsaldo pago depois: %s",
		e.DisplayName, e.ModelID, e.Resolution, priceBRL, priceUSD, afterBRL), nil
}

// multiplyPrice returns a per-second price times whole seconds as a plain
// decimal string, exact like subtractDecimals: the rate carries the decimals,
// the seconds carry none.
func multiplyPrice(price string, seconds int) (string, bool) {
	rate, ok := parsePrice(price)
	if !ok || seconds <= 0 {
		return "", false
	}
	total := new(big.Rat).Mul(rate, big.NewRat(int64(seconds), 1))
	text := total.FloatString(maxDecimalPlaces(price))
	if strings.Contains(text, ".") {
		text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	}
	if text == "" || text == "-0" {
		text = "0"
	}
	return text, true
}

// subtractDecimals returns minuend minus subtrahend as a plain decimal string
// ("86.0" minus "0.4635" is "85.5365"). big.Rat keeps the math exact and the
// result is rendered with the decimal places of the longest operand, so no
// digit is invented or lost.
func subtractDecimals(minuend, subtrahend string) (string, bool) {
	a, ok := parseBalance(minuend)
	if !ok {
		return "", false
	}
	b, ok := parsePrice(subtrahend)
	if !ok {
		return "", false
	}
	diff := new(big.Rat).Sub(a, b)
	text := diff.FloatString(maxDecimalPlaces(minuend, subtrahend))
	if strings.Contains(text, ".") {
		text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	}
	if text == "" || text == "-0" {
		text = "0"
	}
	return text, true
}

// maxDecimalPlaces counts the fraction digits of the longest operand.
func maxDecimalPlaces(values ...string) int {
	places := 0
	for _, value := range values {
		if _, fraction, found := strings.Cut(strings.TrimSpace(value), "."); found && len(fraction) > places {
			places = len(fraction)
		}
	}
	return places
}

// imagePrice finds the raw decimal price for an operation at a resolution.
// Comparison ignores case and surrounding spaces; empty rows never match.
func imagePrice(rows []qgaccount.ImagePriceEntry, operation, resolution string) (string, bool) {
	for _, row := range rows {
		if !strings.EqualFold(strings.TrimSpace(row.Operation), operation) {
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(row.Resolution), resolution) {
			continue
		}
		if _, ok := parsePrice(row.Price); !ok {
			continue
		}
		return strings.TrimSpace(row.Price), true
	}
	return "", false
}

func modelLabel(model qgaccount.ModelInfo) string {
	if model.DisplayName != nil && strings.TrimSpace(*model.DisplayName) != "" {
		return strings.TrimSpace(*model.DisplayName)
	}
	return model.ID
}

// plainDecimal matches gateway money shapes only: digits with an optional
// fraction. big.Rat.SetString would also take "1/3" or "1e3", which are never
// valid amounts here.
var plainDecimal = regexp.MustCompile(`^\d+(\.\d+)?$`)
var signedDecimal = regexp.MustCompile(`^-?\d+(\.\d+)?$`)

// parsePrice accepts a catalog price: plain decimal and strictly positive.
// Zero, negatives and exotic Rat spellings are never a price.
func parsePrice(value string) (*big.Rat, bool) {
	value = strings.TrimSpace(value)
	if !plainDecimal.MatchString(value) {
		return nil, false
	}
	amount, ok := new(big.Rat).SetString(value)
	if !ok || amount.Sign() <= 0 {
		return nil, false
	}
	return amount, true
}

// parseBalance accepts the paid wallet in the same plain shape, allowing a
// negative sign: the wallet can legitimately read below zero.
func parseBalance(value string) (*big.Rat, bool) {
	value = strings.TrimSpace(value)
	if !signedDecimal.MatchString(value) {
		return nil, false
	}
	amount, ok := new(big.Rat).SetString(value)
	if !ok {
		return nil, false
	}
	return amount, true
}

// formatUSD renders a gateway decimal as "US$ 0,09" with two decimals: in
// Portuguese the dollar takes a comma too.
func formatUSD(decimal string) (string, error) {
	amount, ok := parsePrice(decimal)
	if !ok {
		return "", fmt.Errorf("not a decimal amount: %q", decimal)
	}
	return "US$ " + strings.Replace(amount.FloatString(2), ".", ",", 1), nil
}
