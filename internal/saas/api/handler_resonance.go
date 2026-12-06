package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"quantsaas/internal/resonance"
	"quantsaas/internal/saas/marketdata"
	resonancesvc "quantsaas/internal/saas/resonance"

	"github.com/gin-gonic/gin"
)

type ResonanceHandler struct {
	marketData *marketdata.Service
	service    *resonancesvc.Service
}

func NewResonanceHandler(md *marketdata.Service, svc *resonancesvc.Service) *ResonanceHandler {
	return &ResonanceHandler{marketData: md, service: svc}
}

type resonanceBacktestAPIRequest struct {
	InstrumentID string           `json:"instrument_id"`
	VersionID    uint             `json:"version_id"`
	Interval     string           `json:"interval"`
	StartTimeMs  int64            `json:"start_time_ms"`
	EndTimeMs    int64            `json:"end_time_ms"`
	Params       resonance.Params `json:"params"`
}

func (h *ResonanceHandler) DefaultParams(c *gin.Context) {
	c.JSON(http.StatusOK, resonance.DefaultParams())
}

func (h *ResonanceHandler) DefaultSearchConfig(c *gin.Context) {
	c.JSON(http.StatusOK, resonance.DefaultSearchConfig())
}

func (h *ResonanceHandler) Backtest(c *gin.Context) {
	var req resonanceBacktestAPIRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的請求格式: " + err.Error()})
		return
	}
	if strings.TrimSpace(req.InstrumentID) == "" && req.VersionID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "請選擇行情標的"})
		return
	}
	if strings.TrimSpace(req.Interval) == "" {
		req.Interval = "1d"
	}

	const warmupDurationMs int64 = 400 * 24 * 3600 * 1000
	evalStartMs := req.StartTimeMs
	startMs := req.StartTimeMs
	endMs := req.EndTimeMs
	if startMs > 0 {
		startMs -= warmupDurationMs
		if startMs < 1 {
			startMs = 1
		}
	} else {
		startMs = 1
	}
	if endMs <= 0 {
		endMs = time.Now().AddDate(5, 0, 0).UnixMilli()
	}

	rawBars, err := h.marketData.MarketChartBars(
		c.Request.Context(),
		currentUserID(c),
		strings.TrimSpace(req.InstrumentID),
		req.VersionID,
		strings.TrimSpace(req.Interval),
		startMs,
		endMs,
		50000,
	)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	bars := make([]resonance.Bar, len(rawBars))
	for i, b := range rawBars {
		bars[i] = resonance.Bar{
			TimeMs: b.OpenTime,
			Open:   b.Open,
			High:   b.High,
			Low:    b.Low,
			Close:  b.Close,
			Volume: b.Volume,
		}
	}

	res, err := resonance.RunBacktest(bars, req.Params)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	warmupIdx := resonance.WarmupBars(res.Params)
	if warmupIdx > 0 && warmupIdx < len(bars)-10 {
		if minTradableMs := bars[warmupIdx].TimeMs; minTradableMs > evalStartMs {
			evalStartMs = minTradableMs
		}
	}
	if evalStartMs > 0 {
		res = resonance.SliceBacktestResult(res, evalStartMs)
	}
	c.JSON(http.StatusOK, res)
}

func (h *ResonanceHandler) StartSearchTask(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "搜尋服務未初始化"})
		return
	}
	var req resonancesvc.CreateSearchTaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的請求格式: " + err.Error()})
		return
	}
	task, err := h.service.StartSearchTask(c.Request.Context(), currentUserID(c), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, task)
}

func (h *ResonanceHandler) ListSearchTasks(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusOK, gin.H{"items": []any{}})
		return
	}
	limit, _ := strconv.Atoi(c.Query("limit"))
	items, err := h.service.ListSearchTasks(c.Request.Context(), currentUserID(c), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *ResonanceHandler) GetSearchTask(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "搜尋服務未初始化"})
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的任務 ID"})
		return
	}
	task, err := h.service.GetSearchTask(c.Request.Context(), currentUserID(c), uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, task)
}

func (h *ResonanceHandler) ContinueSearchTask(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "搜尋服務未初始化"})
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的任務 ID"})
		return
	}
	var req resonancesvc.ContinueSearchTaskRequest
	_ = c.ShouldBindJSON(&req)
	task, err := h.service.ContinueSearchTask(c.Request.Context(), currentUserID(c), uint(id), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, task)
}

func (h *ResonanceHandler) PauseSearchTask(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "搜尋服務未初始化"})
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的任務 ID"})
		return
	}
	if err := h.service.PauseSearchTask(c.Request.Context(), currentUserID(c), uint(id)); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "paused"})
}

func (h *ResonanceHandler) ResumeSearchTask(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "搜尋服務未初始化"})
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的任務 ID"})
		return
	}
	task, err := h.service.ResumeSearchTask(c.Request.Context(), currentUserID(c), uint(id))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, task)
}

func (h *ResonanceHandler) CancelSearchTask(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "搜尋服務未初始化"})
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的任務 ID"})
		return
	}
	if err := h.service.CancelSearchTask(c.Request.Context(), currentUserID(c), uint(id)); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "cancelled"})
}

func (h *ResonanceHandler) DeleteSearchTask(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "搜尋服務未初始化"})
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的任務 ID"})
		return
	}
	if err := h.service.DeleteSearchTask(c.Request.Context(), currentUserID(c), uint(id)); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func (h *ResonanceHandler) ListModels(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusOK, gin.H{"items": []any{}})
		return
	}
	items, err := h.service.ListModels(c.Request.Context(), currentUserID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *ResonanceHandler) CreateModel(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "模型庫服務未初始化"})
		return
	}
	var req resonancesvc.CreateSavedModelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的請求格式: " + err.Error()})
		return
	}
	item, err := h.service.CreateModel(c.Request.Context(), currentUserID(c), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, item)
}

func (h *ResonanceHandler) UpdateModel(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "模型庫服務未初始化"})
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的模型 ID"})
		return
	}
	var req resonancesvc.UpdateSavedModelRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的請求格式: " + err.Error()})
		return
	}
	item, err := h.service.UpdateModel(c.Request.Context(), currentUserID(c), uint(id), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, item)
}

func (h *ResonanceHandler) DeleteModel(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "模型庫服務未初始化"})
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的模型 ID"})
		return
	}
	if err := h.service.DeleteModel(c.Request.Context(), currentUserID(c), uint(id)); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func (h *ResonanceHandler) PortfolioBacktest(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "組合回測服務未初始化"})
		return
	}
	var req resonancesvc.PortfolioBacktestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的請求格式: " + err.Error()})
		return
	}
	res, err := h.service.RunPortfolioBacktest(c.Request.Context(), currentUserID(c), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *ResonanceHandler) ListPortfolioStrategies(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusOK, gin.H{"items": []any{}})
		return
	}
	items, err := h.service.ListPortfolioStrategies(c.Request.Context(), currentUserID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *ResonanceHandler) CreatePortfolioStrategy(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "組合策略庫服務未初始化"})
		return
	}
	var req resonancesvc.CreatePortfolioStrategyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的請求格式: " + err.Error()})
		return
	}
	item, err := h.service.CreatePortfolioStrategy(c.Request.Context(), currentUserID(c), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, item)
}

func (h *ResonanceHandler) DeletePortfolioStrategy(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "組合策略庫服務未初始化"})
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的策略 ID"})
		return
	}
	if err := h.service.DeletePortfolioStrategy(c.Request.Context(), currentUserID(c), uint(id)); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func (h *ResonanceHandler) FuturesBacktest(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "期貨回測服務未初始化"})
		return
	}
	var req resonancesvc.FuturesBacktestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的請求格式: " + err.Error()})
		return
	}
	res, err := h.service.RunFuturesBacktest(c.Request.Context(), currentUserID(c), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *ResonanceHandler) ListFuturesStrategies(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusOK, gin.H{"items": []any{}})
		return
	}
	items, err := h.service.ListFuturesStrategies(c.Request.Context(), currentUserID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *ResonanceHandler) CreateFuturesStrategy(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "期貨策略庫服務未初始化"})
		return
	}
	var req resonancesvc.CreateFuturesStrategyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的請求格式: " + err.Error()})
		return
	}
	item, err := h.service.CreateFuturesStrategy(c.Request.Context(), currentUserID(c), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, item)
}

func (h *ResonanceHandler) DeleteFuturesStrategy(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "期貨策略庫服務未初始化"})
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的期貨策略 ID"})
		return
	}
	if err := h.service.DeleteFuturesStrategy(c.Request.Context(), currentUserID(c), uint(id)); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}

func (h *ResonanceHandler) RefreshFuturesStrategies(c *gin.Context) {
	if h.service == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "期貨策略庫服務未初始化"})
		return
	}
	updated, err := h.service.RefreshAllFuturesStrategies(c.Request.Context(), currentUserID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"updated": updated})
}
