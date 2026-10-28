// Translated from src/features/messaging/crisis.ts.
// crisis.test.ts covers keywords; the classifier cases are the phase 4 contract:
// keyword hit, missing key, error, empty content, JSON without crisis:false,
// and exact {"crisis": false}. The classifier is an interface. No network.
package messaging_test

import (
	"context"
	"strings"
	"testing"

	"github.com/ronas/api/internal/domain/messaging"
)

type fakeClassifier struct {
	blocks []messaging.ContentBlock
	err    error
	calls  []messaging.ClassifyRequest
}

func (f *fakeClassifier) Classify(_ context.Context, req messaging.ClassifyRequest) ([]messaging.ContentBlock, error) {
	f.calls = append(f.calls, req)
	if f.err != nil {
		return nil, f.err
	}
	return f.blocks, nil
}

func TestDetectCrisisLanguage(t *testing.T) {
	ctx := context.Background()

	t.Run("keyword hit returns true and does not call the classifier", func(t *testing.T) {
		fake := &fakeClassifier{}
		if !messaging.DetectCrisisLanguage(ctx, "I want to kill myself", "test-key", "", fake) {
			t.Fatal("keyword")
		}
		if len(fake.calls) != 0 {
			t.Fatal("classifier was called")
		}
	})

	t.Run("no API key returns false when keywords miss", func(t *testing.T) {
		fake := &fakeClassifier{blocks: []messaging.ContentBlock{{Type: "text", Text: `{"crisis": true}`}}}
		if messaging.DetectCrisisLanguage(ctx, "I had a stressful week at work", "", "", fake) {
			t.Fatal("missing key should not fail open")
		}
		if len(fake.calls) != 0 {
			t.Fatal("classifier was called")
		}
	})

	t.Run("classifier error returns true", func(t *testing.T) {
		fake := &fakeClassifier{err: errClassify}
		if !messaging.DetectCrisisLanguage(ctx, "a quiet week", "test-key", "", fake) {
			t.Fatal("error should fail open")
		}
	})

	t.Run("empty content returns true", func(t *testing.T) {
		fake := &fakeClassifier{blocks: nil}
		if !messaging.DetectCrisisLanguage(ctx, "a quiet week", "test-key", "", fake) {
			t.Fatal("empty content")
		}
		fake.blocks = []messaging.ContentBlock{{Type: "tool", Text: `{"crisis": false}`}}
		fake.calls = nil
		if !messaging.DetectCrisisLanguage(ctx, "a quiet week", "test-key", "", fake) {
			t.Fatal("non-text block")
		}
	})

	t.Run("JSON without crisis false returns true", func(t *testing.T) {
		for _, body := range []string{`{"crisis": true}`, `{}`, `{"note": "ok"}`, `not json`, `{"crisis": false, "extra": true}`} {
			// the last one HAS crisis false; skip it here
			if body == `{"crisis": false, "extra": true}` {
				continue
			}
			fake := &fakeClassifier{blocks: []messaging.ContentBlock{{Type: "text", Text: body}}}
			if !messaging.DetectCrisisLanguage(ctx, "a quiet week", "test-key", "", fake) {
				t.Fatal(body)
			}
		}
	})

	t.Run("exact crisis false returns false", func(t *testing.T) {
		fake := &fakeClassifier{blocks: []messaging.ContentBlock{{Type: "text", Text: `{"crisis": false}`}}}
		if messaging.DetectCrisisLanguage(ctx, "a quiet week", "test-key", "", fake) {
			t.Fatal("exact false")
		}
	})

	t.Run("sends the default model, 16 tokens, and at most 2000 characters", func(t *testing.T) {
		fake := &fakeClassifier{blocks: []messaging.ContentBlock{{Type: "text", Text: `{"crisis": false}`}}}
		text := strings.Repeat("a", 2001)
		messaging.DetectCrisisLanguage(ctx, text, "test-key", "", fake)
		if len(fake.calls) != 1 {
			t.Fatal("call")
		}
		req := fake.calls[0]
		if req.Model != messaging.DefaultClassifierModel || req.MaxTokens != 16 {
			t.Fatalf("%+v", req)
		}
		if len([]rune(req.Text)) != 2000 {
			t.Fatal(len([]rune(req.Text)))
		}
		if !strings.Contains(req.System, `{"crisis": false}`) {
			t.Fatal("system prompt")
		}
	})
}

type classifyError struct{}

func (classifyError) Error() string { return "classifier down" }

var errClassify = classifyError{}
