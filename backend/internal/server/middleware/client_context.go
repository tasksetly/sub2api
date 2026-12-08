package middleware

import (
	"context"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
)

// ClientContext 把客户端 IP 与 User-Agent 写入请求上下文。
// 认证入口用它给 service 层提供登录告警所需的来源信息，避免把 gin.Context
// 透传进 service 层。
func ClientContext() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request == nil {
			c.Next()
			return
		}
		ctx := c.Request.Context()
		if clientIP := strings.TrimSpace(SecurityClientIP(c)); clientIP != "" {
			ctx = context.WithValue(ctx, ctxkey.ClientIP, clientIP)
		}
		if userAgent := strings.TrimSpace(c.Request.UserAgent()); userAgent != "" {
			ctx = context.WithValue(ctx, ctxkey.ClientUserAgent, userAgent)
		}
		c.Request = c.Request.WithContext(ctx)
		c.Next()
	}
}
