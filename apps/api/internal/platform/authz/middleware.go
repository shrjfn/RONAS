// Package authz is the access-token gate for product routes.
// Therapist routes require the twoFactor claim. Admin routes require role admin or super_admin.
package authz

import (
	"context"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ronas/api/internal/domain/roles"
	"github.com/ronas/api/internal/platform/httpserver"
)

const (
	// AccessCookie is the HttpOnly access-token cookie.
	AccessCookie = "ronas_access"
	// RefreshCookie is the HttpOnly refresh-token cookie.
	RefreshCookie = "ronas_refresh"

	principalKey = "auth_principal"

	// ErrProtectedAccount is the error code for a change to the super admin.
	ErrProtectedAccount = "protected_account"
)

// Principal is the verified access token.
type Principal struct {
	UserID    uuid.UUID
	Role      string
	TwoFactor bool
}

// AccessParser verifies an access token. A rejected token returns an error.
type AccessParser func(token string) (Principal, error)

// Token returns the bearer token when Authorization is set, otherwise the named cookie.
// An Authorization header is never replaced by the cookie, even when the header is unusable.
func Token(c *gin.Context, cookieName string) (string, bool) {
	if header := c.GetHeader("Authorization"); header != "" {
		scheme, rest, found := strings.Cut(strings.TrimSpace(header), " ")
		if !found || !strings.EqualFold(scheme, "Bearer") {
			return "", true
		}
		return strings.TrimSpace(rest), true
	}
	ck, err := c.Request.Cookie(cookieName)
	if err != nil || ck == nil {
		return "", false
	}
	return ck.Value, true
}

// Bearer returns the Authorization bearer token without reading a cookie.
func Bearer(c *gin.Context) (string, bool) {
	if c.GetHeader("Authorization") == "" {
		return "", false
	}
	return Token(c, "")
}

// Current returns the principal stored by a successful gate.
func Current(c *gin.Context) (Principal, bool) {
	v, ok := c.Get(principalKey)
	if !ok {
		return Principal{}, false
	}
	p, ok := v.(Principal)
	return p, ok
}

// OptionalAccess allows a missing token. A present but rejected token is unauthorized.
func OptionalAccess(parse AccessParser) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, present := Token(c, AccessCookie)
		if !present {
			c.Next()
			return
		}
		p, ok := accept(c, parse, raw)
		if !ok {
			return
		}
		c.Set(principalKey, p)
		c.Next()
	}
}

// RequireAccess requires any role. twoFactor is not required.
func RequireAccess(parse AccessParser) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := require(c, parse)
		if !ok {
			return
		}
		c.Set(principalKey, p)
		c.Next()
	}
}

// RequireClient requires role client. twoFactor is not required.
func RequireClient(parse AccessParser) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := require(c, parse)
		if !ok {
			return
		}
		if p.Role != "client" {
			httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
			return
		}
		c.Set(principalKey, p)
		c.Next()
	}
}

// RequireTherapist requires role therapist and a true twoFactor claim.
func RequireTherapist(parse AccessParser) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := require(c, parse)
		if !ok {
			return
		}
		if p.Role != "therapist" || !p.TwoFactor {
			httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
			return
		}
		c.Set(principalKey, p)
		c.Next()
	}
}

// RequireAdmin requires role admin or super_admin. Admin routes do not require twoFactor.
func RequireAdmin(parse AccessParser) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := require(c, parse)
		if !ok {
			return
		}
		if !roles.IsStaff(p.Role) {
			httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
			return
		}
		c.Set(principalKey, p)
		c.Next()
	}
}

// PermissionChecker verifies whether a user has a specific permission.
type PermissionChecker interface {
	HasPermission(ctx context.Context, userID uuid.UUID, role, perm string) bool
}

// RequirePermission requires role admin or super_admin and the given permission.
// Super Admin always has implicit wildcard permission.
func RequirePermission(parse AccessParser, checker PermissionChecker, perm string) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := require(c, parse)
		if !ok {
			return
		}
		if !roles.IsStaff(p.Role) {
			httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
			return
		}
		if checker != nil && !checker.HasPermission(c.Request.Context(), p.UserID, p.Role, perm) {
			httpserver.WriteError(c, http.StatusForbidden, "forbidden")
			return
		}
		c.Set(principalKey, p)
		c.Next()
	}
}

// RequireUnprotected requires any role except the protected super admin. Put it
// on every route that changes the caller's own account, so the super admin
// cannot be changed through the UI even by its own session.
func RequireUnprotected(parse AccessParser) gin.HandlerFunc {
	return func(c *gin.Context) {
		p, ok := require(c, parse)
		if !ok {
			return
		}
		if roles.IsProtected(p.Role) {
			httpserver.WriteError(c, http.StatusForbidden, ErrProtectedAccount)
			return
		}
		c.Set(principalKey, p)
		c.Next()
	}
}

func require(c *gin.Context, parse AccessParser) (Principal, bool) {
	raw, present := Token(c, AccessCookie)
	if !present {
		httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
		return Principal{}, false
	}
	return accept(c, parse, raw)
}

func accept(c *gin.Context, parse AccessParser, raw string) (Principal, bool) {
	if strings.TrimSpace(raw) == "" || parse == nil {
		httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
		return Principal{}, false
	}
	p, err := parse(raw)
	if err != nil || p.UserID == uuid.Nil {
		httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
		return Principal{}, false
	}
	return p, true
}
