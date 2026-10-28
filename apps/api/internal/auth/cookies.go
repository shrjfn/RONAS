package auth

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/ronas/api/internal/platform/authz"
	"github.com/ronas/api/internal/platform/jwt"
)

type cookies struct {
	secure bool
}

func (k cookies) set(c *gin.Context, access, refresh string) {
	k.write(c, authz.AccessCookie, access, int(jwt.AccessTTL.Seconds()))
	k.write(c, authz.RefreshCookie, refresh, int(jwt.RefreshTTL.Seconds()))
}

func (k cookies) clear(c *gin.Context) {
	k.write(c, authz.AccessCookie, "", -1)
	k.write(c, authz.RefreshCookie, "", -1)
}

func (k cookies) write(c *gin.Context, name, value string, maxAge int) {
	ck := &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   k.secure,
	}
	if maxAge > 0 {
		ck.Expires = time.Now().UTC().Add(time.Duration(maxAge) * time.Second)
	} else {
		ck.Value = ""
		ck.Expires = time.Unix(0, 0).UTC()
	}
	http.SetCookie(c.Writer, ck)
}
