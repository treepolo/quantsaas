package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"quantsaas/internal/eventstudy"
	"quantsaas/internal/saas/marketdata"
	saasstore "quantsaas/internal/saas/store"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type EventStudyHandler struct {
	db         *gorm.DB
	marketData *marketdata.Service
}

func NewEventStudyHandler(db *gorm.DB, md *marketdata.Service) *EventStudyHandler {
	return &EventStudyHandler{db: db, marketData: md}
}

type eventStudyAPIRequest struct {
	InstrumentID string                      `json:"instrument_id"`
	VersionID    uint                        `json:"version_id"`
	Interval     string                      `json:"interval"`
	StartTimeMs  int64                       `json:"start_time_ms"`
	EndTimeMs    int64                       `json:"end_time_ms"`
	Trigger      eventstudy.TriggerCondition `json:"trigger"`
	Outcome      eventstudy.OutcomeConfig    `json:"outcome"`
	Path         []eventstudy.BranchRule     `json:"path,omitempty"`
	Branches     []eventstudy.BranchRule     `json:"branches,omitempty"`
}

type eventStateReportAPIRequest struct {
	InstrumentID string                   `json:"instrument_id"`
	VersionID    uint                     `json:"version_id"`
	Interval     string                   `json:"interval"`
	StartTimeMs  int64                    `json:"start_time_ms"`
	EndTimeMs    int64                    `json:"end_time_ms"`
	AsOfTimeMs   int64                    `json:"as_of_time_ms,omitempty"`
	Windows      []int                    `json:"windows,omitempty"`
	Outcome      eventstudy.OutcomeConfig `json:"outcome"`
	MinMovePct   float64                  `json:"min_move_pct,omitempty"`
	NextStepBars int                      `json:"next_step_bars,omitempty"`
	NextStepPct  float64                  `json:"next_step_pct,omitempty"`
}

type eventStateScanTarget struct {
	InstrumentID string `json:"instrument_id"`
	VersionID    uint   `json:"version_id"`
	SymbolLabel  string `json:"symbol_label"`
	Interval     string `json:"interval"`
}

type eventStateScanAPIRequest struct {
	Targets      []eventStateScanTarget   `json:"targets"`
	Windows      []int                    `json:"windows,omitempty"`
	Outcome      eventstudy.OutcomeConfig `json:"outcome"`
	MinMovePct   float64                  `json:"min_move_pct,omitempty"`
	NextStepBars int                      `json:"next_step_bars,omitempty"`
	NextStepPct  float64                  `json:"next_step_pct,omitempty"`
}

type eventStateScanItem struct {
	InstrumentID       string                       `json:"instrument_id"`
	VersionID          uint                         `json:"version_id"`
	SymbolLabel        string                       `json:"symbol_label"`
	Interval           string                       `json:"interval"`
	AsOfTimeMs         int64                        `json:"as_of_time_ms"`
	AsOfClose          float64                      `json:"as_of_close"`
	ConsecutiveBars    int                          `json:"consecutive_bars"`
	ConsecutiveMovePct float64                      `json:"consecutive_move_pct"`
	Diagnosis          eventstudy.PrimaryDiagnosis  `json:"diagnosis"`
	Metrics            []eventstudy.WindowStateMetric `json:"metrics"`
	Error              string                       `json:"error,omitempty"`
}

type createEventSnapshotAPIRequest struct {
	Name         string                         `json:"name"`
	Notes        string                         `json:"notes"`
	InstrumentID string                         `json:"instrument_id"`
	VersionID    uint                           `json:"version_id"`
	SymbolLabel  string                         `json:"symbol_label"`
	Interval     string                         `json:"interval"`
	Report       eventstudy.StateReportResponse `json:"report"`
}

type eventSnapshotDTO struct {
	ID           uint                            `json:"id"`
	CreatedAt    time.Time                       `json:"created_at"`
	Name         string                          `json:"name"`
	Notes        string                          `json:"notes"`
	InstrumentID string                          `json:"instrument_id"`
	VersionID    uint                            `json:"version_id"`
	SymbolLabel  string                          `json:"symbol_label"`
	Interval     string                          `json:"interval"`
	AsOfTimeMs   int64                           `json:"as_of_time_ms"`
	AsOfClose    float64                         `json:"as_of_close"`
	Diagnosis    string                          `json:"diagnosis"`
	Report       *eventstudy.StateReportResponse `json:"report,omitempty"`
}

func (h *EventStudyHandler) loadBars(c *gin.Context, instrumentID string, versionID uint, interval string, startMs, endMs int64) ([]eventstudy.Bar, error) {
	if strings.TrimSpace(interval) == "" {
		interval = "1d"
	}
	if startMs <= 0 {
		startMs = 1
	}
	if endMs <= 0 {
		endMs = time.Now().AddDate(5, 0, 0).UnixMilli()
	}
	rawBars, err := h.marketData.MarketChartBars(
		c.Request.Context(),
		currentUserID(c),
		strings.TrimSpace(instrumentID),
		versionID,
		strings.TrimSpace(interval),
		startMs,
		endMs,
		50000,
	)
	if err != nil {
		return nil, err
	}
	bars := make([]eventstudy.Bar, len(rawBars))
	for i, b := range rawBars {
		bars[i] = eventstudy.Bar{
			TimeMs: b.OpenTime,
			Open:   b.Open,
			High:   b.High,
			Low:    b.Low,
			Close:  b.Close,
			Volume: b.Volume,
		}
	}
	return bars, nil
}

func (h *EventStudyHandler) Analyze(c *gin.Context) {
	var req eventStudyAPIRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的請求格式: " + err.Error()})
		return
	}
	if strings.TrimSpace(req.InstrumentID) == "" && req.VersionID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "請選擇行情標的"})
		return
	}
	bars, err := h.loadBars(c, req.InstrumentID, req.VersionID, req.Interval, req.StartTimeMs, req.EndTimeMs)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	res, err := eventstudy.Analyze(bars, eventstudy.Request{
		Trigger:  req.Trigger,
		Outcome:  req.Outcome,
		Path:     req.Path,
		Branches: req.Branches,
	})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *EventStudyHandler) StateReport(c *gin.Context) {
	var req eventStateReportAPIRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的請求格式: " + err.Error()})
		return
	}
	if strings.TrimSpace(req.InstrumentID) == "" && req.VersionID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "請選擇行情標的"})
		return
	}
	bars, err := h.loadBars(c, req.InstrumentID, req.VersionID, req.Interval, req.StartTimeMs, req.EndTimeMs)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	asOfIdx := len(bars) - 1
	if req.AsOfTimeMs > 0 {
		for i := len(bars) - 1; i >= 0; i-- {
			if bars[i].TimeMs <= req.AsOfTimeMs {
				asOfIdx = i
				break
			}
		}
	}
	res, err := eventstudy.BuildStateReport(bars, eventstudy.StateReportRequest{
		AsOfIndex:    asOfIdx,
		Windows:      req.Windows,
		Outcome:      req.Outcome,
		MinMovePct:   req.MinMovePct,
		NextStepBars: req.NextStepBars,
		NextStepPct:  req.NextStepPct,
	})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *EventStudyHandler) StateScan(c *gin.Context) {
	var req eventStateScanAPIRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的請求格式: " + err.Error()})
		return
	}
	if len(req.Targets) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "請至少選擇一個標的進行狀態掃描"})
		return
	}
	if len(req.Targets) > 30 {
		req.Targets = req.Targets[:30]
	}

	items := make([]eventStateScanItem, 0, len(req.Targets))
	for _, t := range req.Targets {
		interval := strings.TrimSpace(t.Interval)
		if interval == "" {
			interval = "1d"
		}
		label := strings.TrimSpace(t.SymbolLabel)
		if label == "" {
			label = strings.TrimSpace(t.InstrumentID)
		}
		bars, err := h.loadBars(c, t.InstrumentID, t.VersionID, interval, 0, 0)
		if err != nil {
			items = append(items, eventStateScanItem{
				InstrumentID: t.InstrumentID,
				VersionID:    t.VersionID,
				SymbolLabel:  label,
				Interval:     interval,
				Error:        err.Error(),
			})
			continue
		}
		report, err := eventstudy.BuildStateReport(bars, eventstudy.StateReportRequest{
			Windows:      req.Windows,
			Outcome:      req.Outcome,
			MinMovePct:   req.MinMovePct,
			NextStepBars: req.NextStepBars,
			NextStepPct:  req.NextStepPct,
		})
		if err != nil {
			items = append(items, eventStateScanItem{
				InstrumentID: t.InstrumentID,
				VersionID:    t.VersionID,
				SymbolLabel:  label,
				Interval:     interval,
				Error:        err.Error(),
			})
			continue
		}
		items = append(items, eventStateScanItem{
			InstrumentID:       t.InstrumentID,
			VersionID:          t.VersionID,
			SymbolLabel:        label,
			Interval:           interval,
			AsOfTimeMs:         report.AsOfTimeMs,
			AsOfClose:          report.AsOfClose,
			ConsecutiveBars:    report.ConsecutiveBars,
			ConsecutiveMovePct: report.ConsecutiveMovePct,
			Diagnosis:          report.Diagnosis,
			Metrics:            report.Metrics,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *EventStudyHandler) ListSnapshots(c *gin.Context) {
	if h.db == nil {
		c.JSON(http.StatusOK, gin.H{"items": []any{}})
		return
	}
	var rows []saasstore.EventStateSnapshot
	if err := h.db.WithContext(c.Request.Context()).
		Where("owner_user_id = ?", currentUserID(c)).
		Order("created_at DESC").
		Limit(50).
		Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	items := make([]eventSnapshotDTO, 0, len(rows))
	for _, r := range rows {
		var rep eventstudy.StateReportResponse
		var repPtr *eventstudy.StateReportResponse
		if r.ReportJSON != "" && json.Unmarshal([]byte(r.ReportJSON), &rep) == nil {
			repPtr = &rep
		}
		items = append(items, eventSnapshotDTO{
			ID:           r.ID,
			CreatedAt:    r.CreatedAt,
			Name:         r.Name,
			Notes:        r.Notes,
			InstrumentID: r.InstrumentID,
			VersionID:    r.VersionID,
			SymbolLabel:  r.SymbolLabel,
			Interval:     r.Interval,
			AsOfTimeMs:   r.AsOfTimeMs,
			AsOfClose:    r.AsOfClose,
			Diagnosis:    r.Diagnosis,
			Report:       repPtr,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *EventStudyHandler) CreateSnapshot(c *gin.Context) {
	if h.db == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "資料庫未就緒"})
		return
	}
	var req createEventSnapshotAPIRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的請求格式: " + err.Error()})
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = strings.TrimSpace(req.SymbolLabel) + " 市場狀態報告"
	}
	repBytes, _ := json.Marshal(req.Report)
	row := saasstore.EventStateSnapshot{
		OwnerUserID:  currentUserID(c),
		Name:         name,
		Notes:        strings.TrimSpace(req.Notes),
		InstrumentID: strings.TrimSpace(req.InstrumentID),
		VersionID:    req.VersionID,
		SymbolLabel:  strings.TrimSpace(req.SymbolLabel),
		Interval:     strings.TrimSpace(req.Interval),
		AsOfTimeMs:   req.Report.AsOfTimeMs,
		AsOfClose:    req.Report.AsOfClose,
		Diagnosis:    req.Report.Diagnosis.Headline,
		ReportJSON:   string(repBytes),
	}
	if err := h.db.WithContext(c.Request.Context()).Create(&row).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, eventSnapshotDTO{
		ID:           row.ID,
		CreatedAt:    row.CreatedAt,
		Name:         row.Name,
		Notes:        row.Notes,
		InstrumentID: row.InstrumentID,
		VersionID:    row.VersionID,
		SymbolLabel:  row.SymbolLabel,
		Interval:     row.Interval,
		AsOfTimeMs:   row.AsOfTimeMs,
		AsOfClose:    row.AsOfClose,
		Diagnosis:    row.Diagnosis,
		Report:       &req.Report,
	})
}

func (h *EventStudyHandler) DeleteSnapshot(c *gin.Context) {
	if h.db == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "資料庫未就緒"})
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "無效的快照 ID"})
		return
	}
	res := h.db.WithContext(c.Request.Context()).
		Where("id = ? AND owner_user_id = ?", uint(id), currentUserID(c)).
		Delete(&saasstore.EventStateSnapshot{})
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": res.Error.Error()})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "找不到指定的狀態報告快照"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"status": "deleted"})
}
