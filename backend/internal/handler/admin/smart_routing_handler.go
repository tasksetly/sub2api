package admin

import (
	"errors"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// SmartRoutingHandler 提供智能路由的配置、账号评分与探测记录接口。
type SmartRoutingHandler struct {
	svc *service.SmartRoutingService
}

func NewSmartRoutingHandler(svc *service.SmartRoutingService) *SmartRoutingHandler {
	return &SmartRoutingHandler{svc: svc}
}

func (h *SmartRoutingHandler) GetConfig(c *gin.Context) {
	cfg, err := h.svc.GetConfig(c.Request.Context())
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, cfg)
}

func (h *SmartRoutingHandler) UpdateConfig(c *gin.Context) {
	var req service.SmartRoutingConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	cfg, err := h.svc.SaveConfig(c.Request.Context(), req)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, cfg)
}

type smartRoutingScoresRequest struct {
	AccountIDs []int64 `json:"account_ids"`
}

func (h *SmartRoutingHandler) BatchScores(c *gin.Context) {
	var req smartRoutingScoresRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	if len(req.AccountIDs) > 1000 {
		response.BadRequest(c, "too many account ids (max 1000)")
		return
	}
	items, err := h.svc.ListScores(c.Request.Context(), req.AccountIDs)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	scores := make(map[string]*service.AccountSmartScore, len(items))
	for _, item := range items {
		scores[strconv.FormatInt(item.AccountID, 10)] = item
	}
	response.Success(c, gin.H{"scores": scores})
}

func (h *SmartRoutingHandler) ListProbeResults(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "invalid account id")
		return
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	items, err := h.svc.ListProbeResults(c.Request.Context(), id, limit)
	if err != nil {
		response.InternalError(c, err.Error())
		return
	}
	response.Success(c, items)
}

func (h *SmartRoutingHandler) ProbeNow(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "invalid account id")
		return
	}
	if err := h.svc.ProbeAccountNow(c.Request.Context(), id); err != nil {
		if errors.Is(err, service.ErrSmartRoutingProbeRunning) {
			response.BadRequest(c, err.Error())
			return
		}
		response.ErrorFrom(c, err)
		return
	}
	response.Accepted(c, gin.H{"queued": true})
}
