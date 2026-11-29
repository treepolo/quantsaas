package api

import (
	"net/http"
	"strings"
	"time"

	"quantsaas/internal/resonance"
	"quantsaas/internal/saas/marketdata"

	"github.com/gin-gonic/gin"
)

type ResonanceHandler struct {
	marketData *marketdata.Service
}

func NewResonanceHandler(md *marketdata.Service) *ResonanceHandler {
	return &ResonanceHandler{marketData: md}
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

	startMs := req.StartTimeMs
	endMs := req.EndTimeMs
	if startMs <= 0 {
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
	c.JSON(http.StatusOK, res)
}
