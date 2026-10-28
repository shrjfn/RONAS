package anthropic_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ronas/api/internal/domain/matching"
	"github.com/ronas/api/internal/domain/messaging"
	"github.com/ronas/api/internal/integrations/anthropic"
)

func TestClassifyAndRank(t *testing.T) {
	var gotPath, gotKey, gotVersion string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.Header.Get("x-api-key")
		gotVersion = r.Header.Get("anthropic-version")
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &gotBody)
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"{\"crisis\": false}"}]}`))
	}))
	defer srv.Close()
	c := anthropic.New("test-key", srv.URL+"/")

	blocks, err := c.Classify(context.Background(), messaging.ClassifyRequest{Model: "m", MaxTokens: 16, System: "s", Text: "hello"})
	if err != nil || len(blocks) != 1 || blocks[0].Text != `{"crisis": false}` {
		t.Fatalf("classify: %v %v", blocks, err)
	}
	if gotPath != "/v1/messages" || gotKey != "test-key" || gotVersion != "2023-06-01" {
		t.Fatalf("request: %s %s %s", gotPath, gotKey, gotVersion)
	}
	if _, ok := gotBody["output_config"]; ok {
		t.Fatal("classifier sent output_config")
	}
	if messages, _ := gotBody["messages"].([]any); len(messages) != 1 {
		t.Fatalf("messages: %v", gotBody["messages"])
	}

	if _, err := c.Rank(context.Background(), matching.RankRequest{Model: "m", MaxTokens: 1024, System: "s", User: "{}"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := gotBody["output_config"]; !ok {
		t.Fatal("ranker omitted the json schema")
	}
}

func TestErrorsDoNotLeakBodyOrKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte("sensitive-response-body"))
	}))
	defer srv.Close()
	c := anthropic.New("very-secret-key", srv.URL)
	_, err := c.Classify(context.Background(), messaging.ClassifyRequest{Text: "private intake words"})
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, leak := range []string{"sensitive-response-body", "very-secret-key", "private intake words"} {
		if strings.Contains(err.Error(), leak) {
			t.Fatalf("error leaked %q", leak)
		}
	}

	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("not json"))
	}))
	defer bad.Close()
	if _, err := anthropic.New("k", bad.URL).Classify(context.Background(), messaging.ClassifyRequest{}); err == nil {
		t.Fatal("expected a decode error")
	}
	if _, err := anthropic.New("k", "http://127.0.0.1:1").Classify(context.Background(), messaging.ClassifyRequest{}); err == nil {
		t.Fatal("expected a transport error")
	}
}
