// Package anthropic is a small Messages API client. It implements the domain
// interfaces for the crisis classifier and the matching reorder. Errors carry a
// status code at most: never the request, the response body, or the key.
package anthropic

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/ronas/api/internal/domain/matching"
	"github.com/ronas/api/internal/domain/messaging"
)

const (
	defaultBaseURL = "https://api.anthropic.com"
	apiVersion     = "2023-06-01"
	maxResponse    = 1 << 20
)

// ErrRequest is returned for any transport, status, or decode failure.
var ErrRequest = errors.New("anthropic request failed")

// Client calls the Messages API with one key.
type Client struct {
	apiKey  string
	baseURL string
	http    *http.Client
}

// New returns a client. baseURL is empty for the real API; tests pass a local server.
func New(apiKey, baseURL string) *Client {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = defaultBaseURL
	}
	return &Client{apiKey: apiKey, baseURL: baseURL, http: &http.Client{Timeout: 20 * time.Second}}
}

type message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type request struct {
	Model        string         `json:"model"`
	MaxTokens    int            `json:"max_tokens"`
	System       string         `json:"system"`
	Messages     []message      `json:"messages"`
	OutputConfig map[string]any `json:"output_config,omitempty"`
}

type block struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type response struct {
	Content []block `json:"content"`
}

// Classify implements messaging.Classifier.
func (c *Client) Classify(ctx context.Context, req messaging.ClassifyRequest) ([]messaging.ContentBlock, error) {
	blocks, err := c.send(ctx, request{
		Model:     req.Model,
		MaxTokens: req.MaxTokens,
		System:    req.System,
		Messages:  []message{{Role: "user", Content: req.Text}},
	})
	if err != nil {
		return nil, err
	}
	out := make([]messaging.ContentBlock, len(blocks))
	for i, b := range blocks {
		out[i] = messaging.ContentBlock{Type: b.Type, Text: b.Text}
	}
	return out, nil
}

// Rank implements matching.Ranker. The reply is constrained to {"rankedIds": [...]}.
func (c *Client) Rank(ctx context.Context, req matching.RankRequest) ([]matching.ContentBlock, error) {
	blocks, err := c.send(ctx, request{
		Model:     req.Model,
		MaxTokens: req.MaxTokens,
		System:    req.System,
		Messages:  []message{{Role: "user", Content: req.User}},
		OutputConfig: map[string]any{
			"format": map[string]any{
				"type": "json_schema",
				"schema": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"rankedIds": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
					},
					"required":             []string{"rankedIds"},
					"additionalProperties": false,
				},
			},
		},
	})
	if err != nil {
		return nil, err
	}
	out := make([]matching.ContentBlock, len(blocks))
	for i, b := range blocks {
		out[i] = matching.ContentBlock{Type: b.Type, Text: b.Text}
	}
	return out, nil
}

func (c *Client) send(ctx context.Context, body request) ([]block, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, ErrRequest
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/v1/messages", bytes.NewReader(payload))
	if err != nil {
		return nil, ErrRequest
	}
	httpReq.Header.Set("content-type", "application/json")
	httpReq.Header.Set("x-api-key", c.apiKey)
	httpReq.Header.Set("anthropic-version", apiVersion)
	res, err := c.http.Do(httpReq)
	if err != nil {
		return nil, ErrRequest
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, maxResponse))
	if err != nil {
		return nil, ErrRequest
	}
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return nil, fmt.Errorf("%w: status %d", ErrRequest, res.StatusCode)
	}
	var parsed response
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, ErrRequest
	}
	return parsed.Content, nil
}
