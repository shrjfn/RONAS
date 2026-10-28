package httpserver

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/gin-gonic/gin"
)

const maxBodyBytes = 1 << 16

// BindJSON reads one JSON value of at most 64 KiB into dst. A malformed, empty,
// oversized, or multi-value body answers 400 invalid and returns false.
func BindJSON(c *gin.Context, dst any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxBodyBytes)
	dec := json.NewDecoder(c.Request.Body)
	if err := dec.Decode(dst); err != nil {
		WriteError(c, http.StatusBadRequest, "invalid")
		return false
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		WriteError(c, http.StatusBadRequest, "invalid")
		return false
	}
	return true
}

// NoStore marks API responses as not cacheable.
func NoStore(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Next()
}

// Internal answers 500 with the bare envelope and records a stable code for the
// access log. The body never carries the cause.
func Internal(c *gin.Context, code string) {
	c.Set(ErrorCodeKey, code)
	c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"ok": false})
}
