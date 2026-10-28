package messaging

import (
	"context"
	"encoding/json"
)

// DefaultClassifierModel is used when the caller does not pass a model id.
const DefaultClassifierModel = "claude-haiku-4-5"

const classifierMaxTokens = 16

const classifierSystem = `Classify whether a message (Persian or English) from a therapy-platform client contains crisis language: suicidal ideation, self-harm, intent to harm, or acute danger. Reply with exactly {"crisis": true} or {"crisis": false}. When uncertain, answer true.`

// ClassifyRequest is what the injected classifier receives. Tests use a fake.
// This package does not call the network.
type ClassifyRequest struct {
	Model     string
	MaxTokens int
	System    string
	Text      string
}

// ContentBlock is one model content block. Only type "text" is read.
type ContentBlock struct {
	Type string
	Text string
}

// Classifier classifies free text. A nil client with an API key fails open.
type Classifier interface {
	Classify(ctx context.Context, req ClassifyRequest) ([]ContentBlock, error)
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// DetectCrisisLanguage reports whether text should surface emergency resources.
// Keyword hits return true. A missing API key returns false when keywords miss.
// A classifier error, empty content, or JSON that is not crisis:false returns true.
// Exact JSON {"crisis": false} returns false. The write is never blocked here.
func DetectCrisisLanguage(ctx context.Context, text, apiKey, model string, client Classifier) bool {
	if MatchesCrisisKeywords(text) {
		return true
	}
	if apiKey == "" {
		return false
	}
	if model == "" {
		model = DefaultClassifierModel
	}
	if client == nil {
		return true
	}
	blocks, err := client.Classify(ctx, ClassifyRequest{
		Model:     model,
		MaxTokens: classifierMaxTokens,
		System:    classifierSystem,
		Text:      truncateRunes(text, 2000),
	})
	if err != nil {
		return true
	}
	return crisisFromBlocks(blocks)
}

func crisisFromBlocks(blocks []ContentBlock) bool {
	var text string
	found := false
	for _, b := range blocks {
		if b.Type == "text" {
			text = b.Text
			found = true
			break
		}
	}
	if !found {
		return true
	}
	var parsed struct {
		Crisis *bool `json:"crisis"`
	}
	if err := json.Unmarshal([]byte(text), &parsed); err != nil {
		return true
	}
	if parsed.Crisis == nil {
		return true
	}
	return *parsed.Crisis
}
