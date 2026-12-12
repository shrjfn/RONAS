package auth

import (
	"encoding/json"
	"errors"
	"github.com/google/uuid"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/authz"
	"github.com/ronas/api/internal/platform/httpserver"
	"github.com/ronas/api/internal/platform/ratelimit"
)

// Handler is the identity HTTP API.
type Handler struct {
	svc     *Service
	cookies cookies
	// signIns and resets throttle per email address (audit J-08).
	signIns *ratelimit.Limiter
	resets  *ratelimit.Limiter
	// factors throttles TOTP and backup-code attempts per account, whichever
	// route makes them (sign-in verify, enable, disable).
	factors *ratelimit.Limiter
}

// Per-email limits. A person who mistypes a password a few times never meets
// them; a script trying passwords against one account does.
const (
	SignInAttempts = 10
	SignInWindow   = 15 * time.Minute
	ResetRequests  = 5
	ResetWindow    = time.Hour
	// A six-digit code is one guess in a million (three accepted steps), so
	// five tries per quarter hour puts an expected break-in years away.
	FactorAttempts = 5
	FactorWindow   = 15 * time.Minute
)

// NewHandler binds the service. secureCookies is true when the public origin is https.
func NewHandler(svc *Service, secureCookies bool) *Handler {
	return &Handler{
		svc: svc, cookies: cookies{secure: secureCookies},
		signIns: ratelimit.New(SignInAttempts, SignInWindow, nil),
		resets:  ratelimit.New(ResetRequests, ResetWindow, nil),
		factors: ratelimit.New(FactorAttempts, FactorWindow, nil),
	}
}

type publicUser struct {
	ID               string `json:"id"`
	Role             string `json:"role"`
	Name             string `json:"name"`
	Email            string `json:"email"`
	TwoFactorEnabled bool   `json:"twoFactorEnabled"`
}

type tokenResponse struct {
	OK          bool       `json:"ok"`
	AccessToken string     `json:"accessToken"`
	User        publicUser `json:"user"`
}

type challengeResponse struct {
	OK                bool   `json:"ok"`
	TwoFactorRequired bool   `json:"twoFactorRequired"`
	ChallengeToken    string `json:"challengeToken"`
}

type sessionResponse struct {
	OK   bool        `json:"ok"`
	User *publicUser `json:"user"`
}

type okResponse struct {
	OK bool `json:"ok"`
}

type backupResponse struct {
	OK          bool     `json:"ok"`
	BackupCodes []string `json:"backupCodes"`
}

type setupResponse struct {
	OK      bool   `json:"ok"`
	TotpURI string `json:"totpUri"`
	Secret  string `json:"secret"`
}

// Mount registers the identity routes. The therapist bookings route that served
// as a gate stub in phase 3 is now the real read in internal/bookings.
func (h *Handler) Mount(r *gin.Engine) {
	parse := h.parseAccess
	v1 := r.Group("/api/v1")
	v1.Use(noStore)

	identity := v1.Group("/auth")
	identity.POST("/sign-up", h.signUp)
	identity.POST("/sign-in", h.signIn)
	identity.POST("/refresh", h.refresh)
	identity.POST("/sign-out", h.signOut)
	identity.GET("/session", authz.OptionalAccess(parse), h.session)
	identity.POST("/password/forgot", h.forgot)
	identity.POST("/password/reset", h.reset)
	identity.POST("/email/verify", h.verifyEmail)
	// Two-factor routes are open to every signed-in role, the super admin
	// included: staff routes need a two-factor token.
	identity.POST("/two-factor/setup", authz.RequireAccess(parse), h.setupTOTP)
	identity.POST("/two-factor/enable", authz.RequireAccess(parse), h.enableTOTP)
	identity.POST("/two-factor/verify", h.verifyTOTP)
	identity.POST("/two-factor/disable", authz.RequireAccess(parse), h.disableTOTP)
	identity.POST("/two-factor/backup-codes", authz.RequireAccess(parse), h.backupCodes)
}

// Parser verifies access tokens for the route gates other packages mount.
func (h *Handler) Parser() authz.AccessParser { return h.parseAccess }

func (h *Handler) parseAccess(token string) (authz.Principal, error) {
	access, err := h.svc.ParseAccess(token)
	if err != nil {
		return authz.Principal{}, err
	}
	return authz.Principal{UserID: access.UserID, Role: access.Role, TwoFactor: access.TwoFactor}, nil
}

func (h *Handler) signUp(c *gin.Context) {
	var req struct {
		Name     string   `json:"name"`
		Email    string   `json:"email"`
		Password string   `json:"password"`
		Role     string   `json:"role"`
		Locale   string   `json:"locale"`
		Consents []string `json:"consents"`
	}
	if !decode(c, &req) {
		return
	}
	res, err := h.svc.SignUp(c.Request.Context(), req.Name, req.Email, req.Password, req.Role, req.Locale, req.Consents)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.writeAuth(c, res)
}

func (h *Handler) signIn(c *gin.Context) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if !decode(c, &req) {
		return
	}
	if !h.signIns.Allow(req.Email) {
		httpserver.WriteError(c, http.StatusTooManyRequests, "too_many")
		return
	}
	res, err := h.svc.SignIn(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.signIns.Reset(req.Email)
	h.writeAuth(c, res)
}

func (h *Handler) refresh(c *gin.Context) {
	raw, present := authz.Token(c, authz.RefreshCookie)
	if !present || strings.TrimSpace(raw) == "" {
		httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
		return
	}
	res, err := h.svc.Refresh(c.Request.Context(), raw)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.writeAuth(c, res)
}

// signOut revokes the refresh family and always clears both cookies. The
// refresh cookie is read first: a browser that also sends its access token as
// a bearer must still be signed out (that header used to win, the refresh
// parse failed, and nothing was revoked or cleared).
func (h *Handler) signOut(c *gin.Context) {
	raw := ""
	if ck, err := c.Request.Cookie(authz.RefreshCookie); err == nil && ck != nil {
		raw = ck.Value
	}
	if strings.TrimSpace(raw) == "" {
		raw, _ = authz.Bearer(c)
	}
	h.cookies.clear(c)
	if strings.TrimSpace(raw) == "" {
		httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
		return
	}
	if err := h.svc.SignOut(c.Request.Context(), raw); err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, okResponse{OK: true})
}

// factorAllowed spends one factor attempt for the account, answering
// too_many when they are used up.
func (h *Handler) factorAllowed(c *gin.Context, userID uuid.UUID) bool {
	if h.factors.Allow("factor:" + userID.String()) {
		return true
	}
	httpserver.WriteError(c, http.StatusTooManyRequests, "too_many")
	return false
}

func (h *Handler) session(c *gin.Context) {
	principal, ok := authz.Current(c)
	if !ok {
		c.JSON(http.StatusOK, sessionResponse{OK: true})
		return
	}
	user, err := h.svc.SessionUser(c.Request.Context(), principal.UserID)
	if err != nil {
		h.fail(c, err)
		return
	}
	body := publicOf(user)
	c.JSON(http.StatusOK, sessionResponse{OK: true, User: &body})
}

func (h *Handler) forgot(c *gin.Context) {
	var req struct {
		Email  string `json:"email"`
		Locale string `json:"locale"`
	}
	if !decode(c, &req) {
		return
	}
	if strings.TrimSpace(req.Email) == "" {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return
	}
	// Over the limit the answer is the same ok, so the response never says
	// whether an address exists; no further reset mail is issued.
	if h.resets.Allow(req.Email) {
		h.svc.ForgotPassword(c.Request.Context(), req.Email, req.Locale)
	}
	c.JSON(http.StatusOK, okResponse{OK: true})
}

func (h *Handler) reset(c *gin.Context) {
	var req struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if !decode(c, &req) {
		return
	}
	if err := h.svc.ResetPassword(c.Request.Context(), req.Token, req.Password); err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, okResponse{OK: true})
}

func (h *Handler) verifyEmail(c *gin.Context) {
	var req struct {
		Token string `json:"token"`
	}
	if !decode(c, &req) {
		return
	}
	if err := h.svc.VerifyEmail(c.Request.Context(), req.Token); err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, okResponse{OK: true})
}

func (h *Handler) setupTOTP(c *gin.Context) {
	principal, ok := authz.Current(c)
	if !ok {
		httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req struct {
		Password string `json:"password"`
	}
	if !decode(c, &req) {
		return
	}
	uri, secret, err := h.svc.SetupTOTP(c.Request.Context(), principal.UserID, req.Password)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, setupResponse{OK: true, TotpURI: uri, Secret: secret})
}

func (h *Handler) enableTOTP(c *gin.Context) {
	principal, ok := authz.Current(c)
	if !ok {
		httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if !decode(c, &req) {
		return
	}
	if !h.factorAllowed(c, principal.UserID) {
		return
	}
	keep := ""
	if ck, err := c.Request.Cookie(authz.RefreshCookie); err == nil && ck != nil {
		keep = ck.Value
	}
	codes, err := h.svc.EnableTOTP(c.Request.Context(), principal.UserID, req.Code, keep)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.factors.Reset("factor:" + principal.UserID.String())
	c.JSON(http.StatusOK, backupResponse{OK: true, BackupCodes: codes})
}

func (h *Handler) verifyTOTP(c *gin.Context) {
	raw, present := authz.Bearer(c)
	if !present || strings.TrimSpace(raw) == "" {
		httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if !decode(c, &req) {
		return
	}
	userID, ok := h.svc.ChallengeUser(raw)
	if !ok {
		httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
		return
	}
	if !h.factorAllowed(c, userID) {
		return
	}
	res, err := h.svc.VerifyTOTP(c.Request.Context(), raw, req.Code)
	if err != nil {
		h.fail(c, err)
		return
	}
	h.factors.Reset("factor:" + userID.String())
	h.writeAuth(c, res)
}

func (h *Handler) disableTOTP(c *gin.Context) {
	principal, ok := authz.Current(c)
	if !ok {
		httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
		return
	}
	var req struct {
		Code string `json:"code"`
	}
	if !decode(c, &req) {
		return
	}
	if !h.factorAllowed(c, principal.UserID) {
		return
	}
	if err := h.svc.DisableTOTP(c.Request.Context(), principal.UserID, req.Code); err != nil {
		h.fail(c, err)
		return
	}
	h.factors.Reset("factor:" + principal.UserID.String())
	c.JSON(http.StatusOK, okResponse{OK: true})
}

func (h *Handler) backupCodes(c *gin.Context) {
	principal, ok := authz.Current(c)
	if !ok {
		httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
		return
	}
	// New codes replace the old ones and work as a second factor, so only a
	// session that itself passed two-factor may mint them.
	if !principal.TwoFactor {
		httpserver.WriteError(c, http.StatusForbidden, "two_factor_required")
		return
	}
	codes, err := h.svc.RegenerateBackupCodes(c.Request.Context(), principal.UserID)
	if err != nil {
		h.fail(c, err)
		return
	}
	c.JSON(http.StatusOK, backupResponse{OK: true, BackupCodes: codes})
}

func (h *Handler) writeAuth(c *gin.Context, res Result) {
	if res.ChallengeToken != "" {
		c.JSON(http.StatusOK, challengeResponse{
			OK:                true,
			TwoFactorRequired: true,
			ChallengeToken:    res.ChallengeToken,
		})
		return
	}
	h.cookies.set(c, res.AccessToken, res.RefreshToken)
	c.JSON(http.StatusOK, tokenResponse{
		OK:          true,
		AccessToken: res.AccessToken,
		User:        publicOf(res.User),
	})
}

func (h *Handler) fail(c *gin.Context, err error) {
	switch {
	case errors.Is(err, errInvalid):
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
	case errors.Is(err, errUnauthorized):
		httpserver.WriteError(c, http.StatusUnauthorized, "unauthorized")
	case errors.Is(err, errWeakPassword):
		httpserver.WriteError(c, http.StatusBadRequest, "weak_password")
	case errors.Is(err, errEmailTaken):
		httpserver.WriteError(c, http.StatusConflict, "email_taken")
	case errors.Is(err, errConsentRequired):
		httpserver.WriteError(c, http.StatusBadRequest, "consent_required")
	case errors.Is(err, errProtected):
		httpserver.WriteError(c, http.StatusForbidden, authz.ErrProtectedAccount)
	default:
		c.Set(httpserver.ErrorCodeKey, "auth_failed")
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"ok": false})
	}
}

func publicOf(user model.User) publicUser {
	return publicUser{
		ID:               user.ID.String(),
		Role:             user.Role,
		Name:             user.Name,
		Email:            user.Email,
		TwoFactorEnabled: user.TwoFactorEnabled,
	}
}

// decode reads a JSON body. The identity routes set cookies without a prior
// session, so a cross-site HTML form (text/plain, urlencoded, multipart) must
// not reach them: that would sign a visitor into an attacker's account (login
// CSRF). Browsers send application/json cross-site only after a CORS
// preflight, which the API grants to its own origin alone.
func decode(c *gin.Context, dst any) bool {
	if mt, _, err := mime.ParseMediaType(c.GetHeader("Content-Type")); err != nil || mt != "application/json" {
		httpserver.WriteError(c, http.StatusUnsupportedMediaType, "invalid")
		return false
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<16)
	if err := json.NewDecoder(c.Request.Body).Decode(dst); err != nil {
		httpserver.WriteError(c, http.StatusBadRequest, "invalid")
		return false
	}
	return true
}

func noStore(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Next()
}
