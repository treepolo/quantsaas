package api

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"net/http"
	core "quantsaas/internal/researchcore"
	"quantsaas/internal/researchcore/legacy"
	"quantsaas/internal/resonance"
	"quantsaas/internal/saas/marketdata"
	"quantsaas/internal/saas/research"
	"quantsaas/internal/saas/store"
	"strconv"
	"strings"
	"time"
)

type studioHandler struct {
	db *gorm.DB
	md *marketdata.Service
}
type productSnapshot struct {
	Request research.Request `json:"request"`
	Index   int              `json:"index"`
	Plan    core.Plan        `json:"plan"`
	Warm    int              `json:"warm,omitempty"`
}
type studioInput struct {
	research.Request
	Index    int    `json:"index"`
	Digest   string `json:"digest"`
	Compact  bool   `json:"compact"`
	ReadOnly bool   `json:"read_only"`
}

func registerResearch(g *gin.RouterGroup, db *gorm.DB, md *marketdata.Service) {
	h := studioHandler{db, md}
	q := h.registerJobs(g)
	g.POST("/preview", func(c *gin.Context) {
		var spec research.Request
		if !studioBind(c, &spec) {
			return
		}
		s, e := h.load(c, spec, "")
		if e != nil {
			studioError(c, e)
			return
		}
		var alt map[string]research.Span
		if s.Alternate != nil {
			alt = s.Alternate.Spans
		}
		c.JSON(200, gin.H{"total": s.Total, "exact": s.ExactTotal(), "spans": s.Spans, "other": alt, "market_hash": s.MarketHash, "axes": s.Axes})
	})
	g.POST("/run", q.execute(false))
	g.POST("/point", q.execute(true))
	g.POST("/contributions", func(c *gin.Context) {
		var input struct {
			studioInput
			Instrument string `json:"instrument"`
		}
		if !studioBind(c, &input) {
			return
		}
		s, e := h.load(c, input.Request, input.Digest)
		if e != nil {
			studioError(c, e)
			return
		}
		result, e := s.Contributions(c.Request.Context(), input.Index, input.Instrument)
		if e != nil {
			studioError(c, e)
			return
		}
		c.JSON(200, result)
	})
	g.POST("/products", h.save)
	g.GET("/products", h.list)
	g.GET("/legacy", h.legacy)
	g.DELETE("/products/:id", h.hide)
}
func studioError(c *gin.Context, e error) { c.JSON(400, gin.H{"error": e.Error()}) }
func studioBind(c *gin.Context, v any) bool {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 2<<20)
	if e := c.ShouldBindJSON(v); e != nil {
		studioError(c, errors.New("研究設定格式有誤"))
		return false
	}
	return true
}
func (h studioHandler) load(c *gin.Context, q research.Request, digest string) (*research.Study, error) {
	return h.open(c.Request.Context(), currentUserID(c), q, digest)
}
func (h studioHandler) open(ctx context.Context, owner uint, q research.Request, digest string) (*research.Study, error) {
	if len(q.Instruments) == 0 || len(q.Instruments) > 32 {
		return nil, errors.New("請選擇 1 至 32 個標的")
	}
	end := q.End
	if end == 0 {
		end = time.Now().UnixMilli()
	}
	if sealedMS(1, end) {
		return nil, errSealed
	}
	data := map[string][]core.Bar{}
	for _, inst := range q.Instruments {
		rows, e := h.md.MarketChartBars(ctx, owner, inst, 0, "1d", 1, end, 50000)
		if e != nil {
			return nil, e
		}
		if len(rows) >= 50000 {
			return nil, errors.New("行情可能截斷，請核對區間")
		}
		bars := make([]core.Bar, len(rows))
		for i, b := range rows {
			if sealedMS(b.OpenTime, b.OpenTime) {
				return nil, errSealed
			}
			bars[i] = core.Bar{Time: b.OpenTime / 1000, Open: b.Open, High: b.High, Low: b.Low, Close: b.Close, Volume: b.Volume}
		}
		data[inst] = bars
	}
	return research.OpenStudy(q, data, digest)
}
func (h *studioQueue) execute(detail bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		var input studioInput
		if !studioBind(c, &input) {
			return
		}
		s, e := h.load(c, input.Request, input.Digest)
		if e != nil {
			studioError(c, e)
			return
		}
		if detail {
			r, e := s.Detail(input.Index)
			if e != nil {
				studioError(c, e)
				return
			}
			c.JSON(200, r)
			return
		}
		if input.ReadOnly {
			s.Budget = -1
		}
		owner := currentUserID(c)
		if !input.ReadOnly {
			release, ok := h.foreground(owner, s.ID)
			if !ok {
				c.JSON(409, gin.H{"error": "相同研究正在執行或排隊，請至背景工作查看"})
				return
			}
			defer release()
		}
		run := s.Run
		if input.Compact {
			run = s.Compact
		}
		r, e := run(c.Request.Context(), h.db, owner)
		if e == nil && !input.ReadOnly {
			e = h.syncProgress(owner, s.ID, r)
		}
		if e != nil {
			studioError(c, e)
			return
		}
		c.JSON(200, r)
	}
}
func (h studioHandler) save(c *gin.Context) {
	var in struct {
		Name    string           `json:"name"`
		Request research.Request `json:"request"`
		Index   int              `json:"index"`
		Digest  string           `json:"digest"`
	}
	if !studioBind(c, &in) {
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > 160 || in.Digest == "" {
		studioError(c, errors.New("需有名稱及實測研究識別"))
		return
	}
	s, e := h.load(c, in.Request, in.Digest)
	if e != nil {
		studioError(c, e)
		return
	}
	d, e := s.Detail(in.Index)
	if e != nil {
		studioError(c, e)
		return
	}
	if s.Historical {
		studioError(c, errors.New("歷史計分僅供查閱，請先另算"))
		return
	}
	raw, e := json.Marshal(productSnapshot{Request: in.Request, Index: in.Index, Plan: d.Plan, Warm: d.Warm})
	if e != nil {
		studioError(c, e)
		return
	}
	p := store.ResearchProduct{Name: name, Owner: currentUserID(c), Digest: s.ID, Snapshot: raw}
	if e = h.db.WithContext(c.Request.Context()).Create(&p).Error; e != nil {
		c.JSON(500, gin.H{"error": "成品保存失敗"})
		return
	}
	c.JSON(201, p)
}
func (h studioHandler) list(c *gin.Context) {
	var rows []store.ResearchProduct
	if e := h.db.WithContext(c.Request.Context()).Where("owner = ? AND hidden = ?", currentUserID(c), false).Order("id DESC").Find(&rows).Error; e != nil {
		c.JSON(500, gin.H{"error": "成品讀取失敗"})
		return
	}
	out := []gin.H{}
	for _, p := range rows {
		var snapshot productSnapshot
		if e := json.Unmarshal(p.Snapshot, &snapshot); e != nil {
			c.JSON(500, gin.H{"error": "成品快照損毀"})
			return
		}
		out = append(out, gin.H{"id": p.ID, "name": p.Name, "created_at": p.CreatedAt, "digest": p.Digest, "plan": snapshot.Plan, "request": snapshot.Request, "warm": snapshot.Warm, "index": snapshot.Index})
	}
	c.JSON(200, out)
}
func (h studioHandler) hide(c *gin.Context) {
	id, e := strconv.ParseUint(c.Param("id"), 10, 64)
	if e != nil {
		studioError(c, errors.New("成品識別有誤"))
		return
	}
	tx := h.db.WithContext(c.Request.Context()).Model(&store.ResearchProduct{}).Where("id = ? AND owner = ? AND hidden = ?", id, currentUserID(c), false).Update("hidden", true)
	if tx.Error != nil {
		c.JSON(500, gin.H{"error": "移出失敗"})
		return
	}
	if tx.RowsAffected == 0 {
		c.JSON(404, gin.H{"error": "查無成品"})
		return
	}
	c.Status(204)
}

func (h studioHandler) legacy(c *gin.Context) {
	var models []store.ResonanceSavedModel
	if e := h.db.WithContext(c.Request.Context()).Where("owner_user_id = ? AND interval = ? AND spec_type = ?", currentUserID(c), "1d", "legacy").Order("id ASC").Find(&models).Error; e != nil {
		c.JSON(500, gin.H{"error": "讀取舊成品失敗"})
		return
	}
	rows := []gin.H{}
	for _, m := range models {
		item := gin.H{"id": m.ID, "name": m.Name, "instrument": m.InstrumentID, "asset": m.AssetTarget, "verified": false}
		convert := legacy.Import
		if m.AssetTarget == "futures" {
			convert = legacy.ImportFutures
		}
		var raw resonance.Params
		if m.VersionID != 0 {
			item["error"] = "原件綁定指定行情版本，不能自動替換成最新行情"
		} else if err := json.Unmarshal([]byte(m.ParamsJSON), &raw); err != nil {
			item["error"] = "舊件參數無法讀取"
		} else if plan, err := convert(raw); err != nil {
			item["error"] = err.Error()
		} else {
			item["plan"] = plan
		}
		rows = append(rows, item)
	}
	c.JSON(200, rows)
}
