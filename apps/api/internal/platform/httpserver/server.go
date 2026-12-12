// Package httpserver is the Gin process.
// GET /healthz is always registered. Identity routes mount when Options.Mount is set.
package httpserver

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// ErrorCodeKey is the request log field for a stable error code.
const ErrorCodeKey = "error_code"

// Pinger reports whether PostgreSQL answered SELECT 1.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Options configures CORS and extra routes. The zero value serves health only.
type Options struct {
	// CORSOrigin is the single allowed browser origin. Empty disables credentialed CORS.
	CORSOrigin string
	// Mount registers product routes. Nil leaves every path except /healthz unregistered.
	Mount func(*gin.Engine)
	// OnResponse sees every finished response: the method, the route pattern
	// (never the raw path), the status, and the stable error code. The error-
	// rate alert hangs off it (audit F-43).
	OnResponse func(method, route string, status int, code string)
}

type healthBody struct {
	OK bool `json:"ok"`
}

// New builds the router. Logs include the request id, route, status, and
// duration. They do not include the client IP or the request body.
// Credentialed CORS is added only when Options.CORSOrigin is set.
func New(log *slog.Logger, db Pinger, opts Options) *gin.Engine {
	gin.SetMode(gin.ReleaseMode)
	r := gin.New()
	r.Use(accessLog(log, opts.OnResponse), recoverPanics(log), cors(opts.CORSOrigin))
	r.GET("/healthz", health(db))
	if opts.Mount != nil {
		opts.Mount(r)
	}
	return r
}

// WriteError sends the product error envelope and records code for the access log.
func WriteError(c *gin.Context, status int, code string) {
	c.Set(ErrorCodeKey, code)
	c.AbortWithStatusJSON(status, gin.H{"ok": false, "error": code})
}

// Run serves handler until ctx is cancelled.
func Run(ctx context.Context, addr string, handler http.Handler) error {
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServe()
	}()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		return nil
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func health(db Pinger) gin.HandlerFunc {
	return func(c *gin.Context) {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if db == nil || db.Ping(ctx) != nil {
			c.Set(ErrorCodeKey, "db_unavailable")
			c.JSON(http.StatusServiceUnavailable, healthBody{OK: false})
			return
		}
		c.JSON(http.StatusOK, healthBody{OK: true})
	}
}

func accessLog(log *slog.Logger, onResponse func(method, route string, status int, code string)) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		if onResponse != nil {
			code, _ := c.Get(ErrorCodeKey)
			s, _ := code.(string)
			onResponse(c.Request.Method, routeLabel(c), c.Writer.Status(), s)
		}
		if log == nil {
			return
		}
		path := routeLabel(c)
		attrs := []any{
			slog.String("request_id", requestID()),
			slog.String("route", path),
			slog.Int("status", c.Writer.Status()),
			slog.Duration("duration", time.Since(start)),
		}
		if code, ok := c.Get(ErrorCodeKey); ok {
			if s, ok := code.(string); ok && s != "" {
				attrs = append(attrs, slog.String("code", s))
			}
		}
		log.Info("request", attrs...)
	}
}

func recoverPanics(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if rec := recover(); rec != nil {
				c.Set(ErrorCodeKey, "panic")
				c.AbortWithStatusJSON(http.StatusInternalServerError, healthBody{OK: false})
				if log != nil {
					log.Error("panic", slog.String("code", "panic"), slog.String("route", routeLabel(c)))
				}
			}
		}()
		c.Next()
	}
}

// routeLabel is the registered route pattern, such as /api/calendar/:token.
// It is never the raw URL path, which can hold a feed token or an id, and a
// request that matched no route is logged as "unmatched".
func routeLabel(c *gin.Context) string {
	if path := c.FullPath(); path != "" {
		return path
	}
	return "unmatched"
}

func cors(origin string) gin.HandlerFunc {
	return func(c *gin.Context) {
		if origin == "" {
			c.Next()
			return
		}
		if c.GetHeader("Origin") == origin {
			header := c.Writer.Header()
			header.Set("Access-Control-Allow-Origin", origin)
			header.Set("Access-Control-Allow-Credentials", "true")
			header.Add("Vary", "Origin")
			header.Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			header.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func requestID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "unknown"
	}
	return hex.EncodeToString(b[:])
}
