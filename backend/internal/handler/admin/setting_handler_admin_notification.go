package admin

import (
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *SettingHandler) SetAdminNotificationService(svc *service.AdminNotificationService) {
	h.adminNotificationService = svc
}

func (h *SettingHandler) GetAdminNotificationSettings(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	settings, err := h.adminNotificationService.GetSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, settings)
}

func (h *SettingHandler) UpdateAdminNotificationSettings(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var input struct {
		Enabled         *bool    `json:"enabled" binding:"required"`
		RechargeEnabled *bool    `json:"recharge_enabled" binding:"required"`
		LoginEnabled    *bool    `json:"login_enabled" binding:"required"`
		WebhookEnabled  *bool    `json:"webhook_enabled" binding:"required"`
		EmailEnabled    *bool    `json:"email_enabled" binding:"required"`
		EmailRecipients []string `json:"email_recipients" binding:"max=20,dive,max=320"`
	}
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 16<<10)
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "Invalid admin notification settings")
		return
	}
	settings, err := h.adminNotificationService.UpdateSettings(c.Request.Context(), service.UpdateAdminNotificationSettings{
		Enabled:         *input.Enabled,
		RechargeEnabled: *input.RechargeEnabled,
		LoginEnabled:    *input.LoginEnabled,
		WebhookEnabled:  *input.WebhookEnabled,
		EmailEnabled:    *input.EmailEnabled,
		EmailRecipients: input.EmailRecipients,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, settings)
}
