package admin

import (
	"html"
	"net/http"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *SettingHandler) GetSMTPPool(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	settings, err := h.emailService.GetSMTPPoolSettings(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, settings)
}

func (h *SettingHandler) UpdateSMTPPool(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 512<<10)
	var input struct {
		Enabled   *bool                        `json:"enabled" binding:"required"`
		Version   string                       `json:"version"`
		Providers []service.SMTPProviderConfig `json:"providers" binding:"required,max=50"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "Invalid SMTP provider settings")
		return
	}
	settings, err := h.emailService.UpdateSMTPPoolSettings(c.Request.Context(), service.UpdateSMTPPoolInput{
		Enabled: *input.Enabled, Version: input.Version, Providers: input.Providers,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, settings)
}

func (h *SettingHandler) TestSMTPProvider(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4096)
	var input struct {
		Email string `json:"email" binding:"omitempty,email,max=320"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "Invalid SMTP test request")
		return
	}
	var err error
	if input.Email == "" {
		err = h.emailService.TestSMTPProviderConnection(c.Request.Context(), c.Param("id"))
	} else {
		siteName := h.settingService.GetSiteName(c.Request.Context())
		err = h.emailService.SendEmailWithSMTPProvider(c.Request.Context(), c.Param("id"), input.Email,
			"["+siteName+"] Test Email", "<p>"+html.EscapeString(siteName)+": SMTP test email.</p>")
	}
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"success": true})
}
