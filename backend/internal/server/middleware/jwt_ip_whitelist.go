package middleware

import (
	"log/slog"

	"github.com/gin-gonic/gin"
)

// enforceJWTIPWhitelist 校验账户级 JWT IP 白名单（个人资料 - 安全设置）。
// 只在 JWT 认证链路上调用，API Key 网关请求不经过这里。
// 返回 false 表示已中止请求。
func enforceJWTIPWhitelist(c *gin.Context, checker jwtUserReader, userID int64) bool {
	if checker == nil {
		return true
	}
	clientIP := SecurityClientIP(c)
	allowed, err := checker.IsJWTIPAllowed(c.Request.Context(), userID, clientIP)
	if err != nil {
		// 读取失败时拒绝访问（fail closed），但用 503 区分“暂时无法校验”与“IP 不在白名单”。
		slog.Warn("user JWT IP whitelist check failed", "user_id", userID, "error", err)
		AbortWithError(c, 503, "IP_WHITELIST_UNAVAILABLE", "account IP whitelist could not be verified, please retry")
		return false
	}
	if !allowed {
		AbortWithError(c, 403, "IP_NOT_ALLOWED", "current IP is not allowed by the account IP whitelist")
		return false
	}
	return true
}
