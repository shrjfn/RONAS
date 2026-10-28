package httpserver_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/ronas/api/internal/platform/httpserver"
	"github.com/ronas/api/internal/platform/logging"
)

// The log carries the route pattern, never the raw path: /api/calendar/:token
// is a capability URL, and a panic or an unmatched probe must not write it.
func TestLogsRoutePatternNotRawPath(t *testing.T) {
	const feedToken = "feedtoken0123456789abcdefghijklmnopqrstuvwx"
	const probe = "secret-probe-segment"
	var logs bytes.Buffer
	r := httpserver.New(logging.New(&logs), stubPinger{}, httpserver.Options{
		Mount: func(r *gin.Engine) {
			r.GET("/api/calendar/:token", func(*gin.Context) { panic("boom") })
			r.GET("/api/ok/:token", func(c *gin.Context) { c.Status(http.StatusNoContent) })
		},
	})

	for _, path := range []string{"/api/calendar/" + feedToken, "/api/ok/" + feedToken, "/nowhere/" + probe} {
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	}

	out := logs.String()
	if strings.Contains(out, feedToken) || strings.Contains(out, probe) {
		t.Fatalf("a raw request path reached the log:\n%s", out)
	}
	for _, want := range []string{"/api/calendar/:token", "/api/ok/:token", "unmatched", `"code":"panic"`} {
		if !strings.Contains(out, want) {
			t.Fatalf("log is missing %q:\n%s", want, out)
		}
	}
}
