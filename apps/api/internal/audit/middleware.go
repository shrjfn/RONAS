package audit

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/ronas/api/internal/model"
	"github.com/ronas/api/internal/platform/authz"
	"gorm.io/gorm"
)

// adminPrefix is the route space whose changes are recorded.
const adminPrefix = "/api/v1/admin/"

const (
	alwaysKey   = "audit.always"
	recordedKey = "audit.recorded"
)

// Recorded marks a request whose handler wrote its own, more specific audit
// row in the same transaction as the change (an override), so the generic
// mutation row is not written twice.
func Recorded(c *gin.Context) { c.Set(recordedKey, true) }

// Always marks the request for an audit row even though it answers an error:
// a handler calls it when a side effect (money moved) happened before the
// failure, so the log still shows who caused it.
func Always(c *gin.Context) { c.Set(alwaysKey, true) }

// Mutations records every successful admin change (audit G-17): who, the
// method and route pattern, the record id in the route, and when. It never
// records the body, a query, or a response. Register it before the routes.
//
// A failed audit write is logged with a stable code and does not undo the
// change, which has already committed; the alert on that code is the remedy.
func Mutations(db *gorm.DB, log *slog.Logger, now func() time.Time) gin.HandlerFunc {
	if now == nil {
		now = time.Now
	}
	return func(c *gin.Context) {
		c.Next()
		route := c.FullPath()
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			return
		}
		if !strings.HasPrefix(route, adminPrefix) || c.GetBool(recordedKey) ||
			(c.Writer.Status() >= http.StatusBadRequest && !c.GetBool(alwaysKey)) {
			return
		}
		p, ok := authz.Current(c)
		if !ok {
			return
		}
		detail := c.Request.Method + " " + route
		row := model.AdminAction{ID: uuid.New(), ActorUserID: p.UserID, Action: Mutation, Detail: &detail, CreatedAt: now().UTC()}
		for _, param := range c.Params {
			if id, err := uuid.Parse(param.Value); err == nil {
				row.SubjectID = &id
				break
			}
		}
		if err := db.WithContext(c.Request.Context()).Create(&row).Error; err != nil {
			log.Error("audit", slog.String("code", "audit_write_failed"))
		}
	}
}
