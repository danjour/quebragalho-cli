package qgaccount

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

const SystemOneTimeout = 8 * time.Second

type SystemOneQuestion struct {
	Type         string            `json:"type"`
	Instructions string            `json:"instructions"`
	Criteria     map[string]string `json:"criteria,omitempty"`
}

type SystemOneRequest struct {
	Model     string                       `json:"model"`
	State     any                          `json:"state"`
	Questions map[string]SystemOneQuestion `json:"questions"`
}

type SystemOneUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

type SystemOneAnswer struct {
	Type          string             `json:"type"`
	Choice        string             `json:"choice"`
	Confidence    float64            `json:"confidence"`
	Probabilities map[string]float64 `json:"probabilities"`
}

type SystemOneResponse struct {
	Model   string                     `json:"model"`
	Answers map[string]SystemOneAnswer `json:"answers"`
	Usage   SystemOneUsage             `json:"usage"`
}

func (c *Client) SystemOne(ctx context.Context, input SystemOneRequest) (SystemOneResponse, error) {
	var response SystemOneResponse
	body, err := json.Marshal(input)
	if err != nil {
		return response, err
	}
	ctx, cancel := context.WithTimeout(ctx, SystemOneTimeout)
	defer cancel()
	endpoint := strings.TrimRight(c.BaseURL, "/") + "/systemone"
	if err := c.doJSONContentType(ctx, http.MethodPost, endpoint, bytes.NewReader(body), "application/json", &response); err != nil {
		return SystemOneResponse{}, err
	}
	return response, nil
}
