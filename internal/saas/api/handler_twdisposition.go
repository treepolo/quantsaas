package api

import (
	"net/http"
	"strconv"
	"strings"

	twdispsvc "quantsaas/internal/saas/twdisposition"
	core "quantsaas/internal/twdisposition"

	"github.com/gin-gonic/gin"
)

type TWDispositionHandler struct {
	service *twdispsvc.Service
}

func NewTWDispositionHandler(svc *twdispsvc.Service) *TWDispositionHandler {
	return &TWDispositionHandler{service: svc}
}

func (h *TWDispositionHandler) ListEvents(c *gin.Context) {
	limit := 300
	if raw := strings.TrimSpace(c.Query("limit")); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 2000 {
			limit = parsed
		}
	}
	intervalMin, _ := strconv.Atoi(strings.TrimSpace(c.Query("match_interval_minutes")))
	filter := core.FilterConfig{
		Market:               strings.TrimSpace(c.Query("market")),
		Regime:               strings.TrimSpace(c.Query("regime")),
		MatchIntervalMinutes: intervalMin,
		CountTag:             strings.TrimSpace(c.Query("count_tag")),
		DayTradeFilter:       strings.TrimSpace(c.Query("day_trade_filter")),
		StartDateFrom:        strings.TrimSpace(c.Query("start_date_from")),
		StartDateTo:          strings.TrimSpace(c.Query("start_date_to")),
	}
	overview, err := h.service.ListEvents(c.Request.Context(), filter, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, overview)
}

func (h *TWDispositionHandler) SyncOfficial(c *gin.Context) {
	var req twdispsvc.SyncRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的請求格式: " + err.Error()})
		return
	}
	res, err := h.service.SyncOfficial(c.Request.Context(), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *TWDispositionHandler) ImportCSV(c *gin.Context) {
	var req twdispsvc.ImportCSVRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的請求格式: " + err.Error()})
		return
	}
	if strings.TrimSpace(req.CSVContent) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "請貼上官方匯出的處置股 CSV 內容"})
		return
	}
	res, err := h.service.ImportCSV(c.Request.Context(), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *TWDispositionHandler) Backtest(c *gin.Context) {
	var req twdispsvc.BacktestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的請求格式: " + err.Error()})
		return
	}
	res, err := h.service.Backtest(c.Request.Context(), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}
