package handler

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	middleware2 "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/gin-gonic/gin"
)

// UserJWTIPWhitelistResponse 是账户 JWT IP 白名单的返回结构。
// CurrentIP 由服务端填充，方便前端一键把当前 IP 加入白名单。
type UserJWTIPWhitelistResponse struct {
	Enabled   bool     `json:"enabled"`
	Rules     []string `json:"rules"`
	CurrentIP string   `json:"current_ip"`
}

// UpdateJWTIPWhitelistRequest 是保存白名单的请求体。
type UpdateJWTIPWhitelistRequest struct {
	Enabled bool     `json:"enabled"`
	Rules   []string `json:"rules"`
}

// GetJWTIPWhitelist 返回当前账户的 JWT IP 白名单。
// GET /api/v1/user/security/ip-whitelist
func (h *UserHandler) GetJWTIPWhitelist(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	whitelist, err := h.userService.GetJWTIPWhitelist(c.Request.Context(), subject.UserID)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, UserJWTIPWhitelistResponse{
		Enabled:   whitelist.Enabled,
		Rules:     whitelist.Rules,
		CurrentIP: middleware2.SecurityClientIP(c),
	})
}

// UpdateJWTIPWhitelist 保存当前账户的 JWT IP 白名单。
// PUT /api/v1/user/security/ip-whitelist
func (h *UserHandler) UpdateJWTIPWhitelist(c *gin.Context) {
	subject, ok := middleware2.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	var req UpdateJWTIPWhitelistRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	whitelist, err := h.userService.UpdateJWTIPWhitelist(c.Request.Context(), subject.UserID, service.UserJWTIPWhitelistUpdate{
		Enabled: req.Enabled,
		Rules:   req.Rules,
	}, middleware2.SecurityClientIP(c))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, UserJWTIPWhitelistResponse{
		Enabled:   whitelist.Enabled,
		Rules:     whitelist.Rules,
		CurrentIP: middleware2.SecurityClientIP(c),
	})
}
