package middleware

import (
	"context"
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type globalIPBlacklistChecker interface {
	IsGlobalIPBlocked(context.Context, string) (bool, error)
}

func RegistrationIPContext() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Request = c.Request.WithContext(service.WithRegistrationIP(c.Request.Context(), SecurityClientIP(c)))
		c.Next()
	}
}

// GlobalIPBlacklist runs before CORS and frontend serving, with no route or
// administrator exemptions, using the same client IP as the audit log.
func GlobalIPBlacklist(checker globalIPBlacklistChecker) gin.HandlerFunc {
	return func(c *gin.Context) {
		blocked, err := checker.IsGlobalIPBlocked(c.Request.Context(), SecurityClientIP(c))
		if err != nil {
			c.Header("Cache-Control", "no-store")
			AbortWithError(c, http.StatusServiceUnavailable, "IP_BLACKLIST_UNAVAILABLE", "Access policy is temporarily unavailable")
			return
		}
		if blocked {
			c.Header("Cache-Control", "no-store")
			AbortWithError(c, http.StatusForbidden, "IP_BLOCKED", "Access denied")
			return
		}
		c.Next()
	}
}
