package api

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"

	resonancesvc "quantsaas/internal/saas/resonance"
)

func (h *ResonanceHandler) StartStrategySearch(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "共鳴服務未初始化"})
		return
	}
	var req resonancesvc.StartStrategySearchRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的請求格式: " + err.Error()})
		return
	}
	job, err := h.service.StartStrategySearch(c.Request.Context(), currentUserID(c), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, job)
}

func (h *ResonanceHandler) GetStrategySearchJob(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "共鳴服務未初始化"})
		return
	}
	job, err := h.service.GetStrategySearchJob(currentUserID(c), c.Param("id"))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, job)
}

func (h *ResonanceHandler) CancelStrategySearchJob(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "共鳴服務未初始化"})
		return
	}
	if err := h.service.CancelStrategySearchJob(currentUserID(c), c.Param("id")); err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "cancelling"})
}

func (h *ResonanceHandler) RefreshPortfolioStrategies(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "組合策略庫服務未初始化"})
		return
	}
	n, err := h.service.RefreshPortfolioStrategies(c.Request.Context(), currentUserID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"updated": n, "count": strconv.Itoa(n)})
}

func (h *ResonanceHandler) ListStrategySearchTasks(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusOK, gin.H{"items": []any{}})
		return
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	items, err := h.service.ListStrategySearchTasks(c.Request.Context(), currentUserID(c), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *ResonanceHandler) DeleteStrategySearchTask(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "共鳴服務未初始化"})
		return
	}
	if err := h.service.DeleteStrategySearchTask(c.Request.Context(), currentUserID(c), c.Param("id")); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func (h *ResonanceHandler) VerifyStrategySearchCandidate(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "共鳴服務未初始化"})
		return
	}
	var req struct {
		Rank int `json:"rank"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的請求格式: " + err.Error()})
		return
	}
	res, err := h.service.VerifyStrategySearchCandidate(c.Request.Context(), currentUserID(c), c.Param("id"), req.Rank)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}
