package admin

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type globalIPBlacklistResponse struct {
	*service.GlobalIPBlacklistSettings
	CurrentIP string `json:"current_ip"`
	MaxRules  int    `json:"max_rules"`
}

func (h *SettingHandler) GetGlobalIPBlacklistSettings(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	settings, err := h.settingService.GetGlobalIPBlacklistSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, globalIPBlacklistResponse{
		GlobalIPBlacklistSettings: settings,
		CurrentIP:                 middleware.SecurityClientIP(c),
		MaxRules:                  service.GlobalIPBlacklistMaxRules,
	})
}

func (h *SettingHandler) UpdateGlobalIPBlacklistSettings(c *gin.Context) {
	var req struct {
		Enabled *bool     `json:"enabled" binding:"required"`
		Rules   *[]string `json:"rules" binding:"required"`
		Version string    `json:"version" binding:"required,len=64,hexadecimal"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 1<<20)
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, "Invalid request: "+err.Error())
		return
	}
	currentIP := middleware.SecurityClientIP(c)
	settings, err := h.settingService.SetGlobalIPBlacklistSettings(c.Request.Context(), &service.GlobalIPBlacklistSettings{
		Enabled: *req.Enabled, Rules: *req.Rules, Version: req.Version,
	}, currentIP)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, globalIPBlacklistResponse{
		GlobalIPBlacklistSettings: settings,
		CurrentIP:                 currentIP,
		MaxRules:                  service.GlobalIPBlacklistMaxRules,
	})
}
