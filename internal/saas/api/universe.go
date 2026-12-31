package api

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"quantsaas/internal/saas/store"
)

func registerUniverse(g *gin.RouterGroup, db *gorm.DB) {
	q := &universeQueue{db: db, builders: universeBuilders(db)}
	q.routes(g)
	if err := q.recover(); err != nil {
		log.Printf("全市場研究接續失敗，原工作未刪除: %v", err)
	}
	q.schedule(g)
}
func (q *universeQueue) routes(g *gin.RouterGroup) {
	g.Use(func(c *gin.Context) {
		if currentUserID(c) == 0 {
			c.AbortWithStatus(401)
		}
	})
	g.POST("/estimate", q.estimate)
	g.GET("/capabilities", func(c *gin.Context) {
		c.JSON(200, gin.H{"version": universeVersion, "accounting": []string{"corporate", "warmup", "gaps", "total_return_reference", "limit_reopen", "market_rates", "volume_cap_10pct", "holdout_from_2021"}, "tasks": []string{"inventory", "fetch", "events", "segments", "reverse", "structure", "portfolio", "method", "product", "replay"}, "search": []string{"full", "region", "custom", "adaptive", "uniform", "random"}, "page": 200, "event_role": "train"})
	})
	g.GET("/sources", q.sources)
	g.GET("/legacy/:product", q.legacy)
	g.GET("/directory/:source", universeDirectory)
	g.POST("/dataset", q.dataset)
	g.POST("/refill", refillAction)
	g.GET("/runs", func(c *gin.Context) {
		var rows []store.UniverseRun
		query := q.db.Where("version = ?", universeVersion).Omit("input").Where("owner = ?", currentUserID(c))
		if k := c.Query("kind"); k != "" {
			query = query.Where("kind = ?", k)
		}
		if cursor := c.Query("before"); cursor != "" {
			query = query.Where("id < ?", cursor)
		}
		if e := query.Order("id DESC").Limit(50).Find(&rows).Error; e != nil {
			c.Status(500)
			return
		}
		c.JSON(200, rows)
	})
	runs := g.Group("/runs/:id", func(c *gin.Context) {
		id, e := strconv.ParseUint(c.Param("id"), 10, 64)
		var r store.UniverseRun
		if e != nil || id == 0 {
			c.AbortWithStatus(400)
			return
		}
		tx := q.db.Where("owner = ? AND id = ?", currentUserID(c), id).Limit(1).Find(&r)
		if tx.Error != nil {
			c.AbortWithStatus(500)
			return
		}
		if tx.RowsAffected == 0 {
			c.AbortWithStatus(404)
			return
		}
		if r.Version != universeVersion && r.Kind != "inventory" {
			refuse(c)
			return
		}
		c.Set("universeRun", r)
	})
	runs.GET("", func(c *gin.Context) {
		r := getUniverse(c)
		out := gin.H{"run": r, "url": fmt.Sprintf("/universe?run=%d", r.ID)}
		if c.Query("input") == "1" {
			out["input"] = json.RawMessage(r.Input)
		}
		c.JSON(200, out)
	})
	runs.POST("/start", q.transition("queued", "estimated"))
	runs.POST("/resume", q.transition("queued", "paused", "failed"))
	runs.POST("/pause", q.transition("paused", "running", "queued"))
	runs.GET("/results", q.results)
	runs.GET("/summary", q.summary)
	runs.GET("/trace/:step", q.trace)
	runs.GET("/reverse", q.reverse)
	runs.GET("/structure", q.structure)
	runs.GET("/notes", func(c *gin.Context) {
		var notes []store.UniverseNote
		query := q.db.Where("run_id = ?", getUniverse(c).ID)
		if before := c.Query("before"); before != "" {
			query = query.Where("id < ?", before)
		}
		if e := query.Order("id DESC").Limit(25).Find(&notes).Error; e != nil {
			c.Status(500)
			return
		}
		c.JSON(200, notes)
	})
	runs.POST("/notes", func(c *gin.Context) {
		var note store.UniverseNote
		r := getUniverse(c)
		if c.ShouldBindJSON(&note) != nil || strings.TrimSpace(note.Body) == "" || note.Kind == "" || (note.Author != "AI" && note.Author != "human") || note.Candidate != nil && (*note.Candidate < 0 || *note.Candidate >= r.Total) {
			c.Status(400)
			return
		}
		saved := store.UniverseNote{RunID: r.ID, Author: note.Author, Kind: note.Kind, Body: note.Body, Evidence: note.Evidence, Candidate: note.Candidate, Symbol: note.Symbol, Date: note.Date}
		if e := q.db.Create(&saved).Error; e != nil {
			c.Status(500)
			return
		}
		c.JSON(201, saved)
	})
}
func getUniverse(c *gin.Context) store.UniverseRun {
	return c.MustGet("universeRun").(store.UniverseRun)
}
func (q *universeQueue) estimate(c *gin.Context) {
	var req struct {
		Kind   string
		Parent uint
		Input  map[string]json.RawMessage
	}
	if c.ShouldBindJSON(&req) != nil {
		c.Status(400)
		return
	}
	owner := currentUserID(c)
	var previous map[string]json.RawMessage
	if req.Parent != 0 {
		var p store.UniverseRun
		if q.db.Where("id = ? AND owner = ?", req.Parent, owner).First(&p).Error != nil {
			c.Status(404)
			return
		}
		if p.Version != universeVersion {
			refuse(c)
			return
		}
		if req.Kind != "" && req.Kind != p.Kind {
			c.Status(400)
			return
		}
		req.Kind = p.Kind
		var base map[string]json.RawMessage
		if json.Unmarshal(p.Input, &base) != nil || base == nil {
			c.Status(409)
			return
		}
		previous = make(map[string]json.RawMessage, len(base))
		for k, v := range base {
			previous[k] = v
		}
		for k, v := range req.Input {
			base[k] = v
		}
		req.Input = base
	}
	if req.Kind == "product" {
		var source uint
		if json.Unmarshal(req.Input["Run"], &source) != nil || source == 0 {
			c.Status(400)
			return
		}
		var n int64
		if q.db.Model(&store.UniverseRun{}).Where("id=? AND owner=? AND kind=?", source, owner, "portfolio").Count(&n).Error != nil || n != 1 {
			c.JSON(422, gin.H{"error": "僅可保存交易方案，事件證據不可作成品"})
			return
		}
	}
	makeTask := q.builders[req.Kind]
	if makeTask == nil || req.Input == nil {
		c.JSON(400, gin.H{"error": "不支援的研究類型或缺少設定"})
		return
	}
	input, e := json.Marshal(req.Input)
	if e != nil {
		c.Status(400)
		return
	}
	task, e := makeTask(owner, input)
	if e != nil {
		c.JSON(422, gin.H{"error": e.Error()})
		return
	}
	if task.Count() <= 0 {
		c.JSON(422, gin.H{"error": "沒有可執行的項目"})
		return
	}
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%s/%s/%d/%s", universeVersion, req.Kind, req.Parent, input))))
	row := store.UniverseRun{Owner: owner, Kind: req.Kind, Parent: req.Parent, Input: input, Digest: digest, Version: universeVersion, Total: task.Count(), Status: "estimated"}
	if q.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error != nil {
		c.Status(500)
		return
	}
	var found store.UniverseRun
	if q.db.Where("owner = ? AND digest = ?", owner, digest).First(&found).Error != nil {
		c.Status(500)
		return
	}
	c.JSON(200, describeEstimate(found, task, previous))
}
func (q *universeQueue) transition(to string, from ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		r := getUniverse(c)
		res := q.db.Model(&r).Where("status IN ?", from).Updates(map[string]any{"status": to, "message": ""})
		if res.Error != nil {
			c.Status(500)
			return
		}
		if res.RowsAffected > 0 && to == "queued" {
			q.kick()
		}
		if q.db.First(&r, r.ID).Error != nil {
			c.Status(500)
			return
		}
		c.JSON(http.StatusOK, r)
	}
}
func (q *universeQueue) results(c *gin.Context) {
	r := getUniverse(c)
	start, e := strconv.Atoi(c.DefaultQuery("offset", "0"))
	limit, e2 := strconv.Atoi(c.DefaultQuery("limit", "25"))
	detail := c.Query("detail") == "1"
	if e != nil || e2 != nil || start < 0 || limit < 1 || limit > 200 || detail && limit != 1 {
		c.Status(400)
		return
	}
	var records []store.UniverseResult
	query := q.db.Where("run_id = ? AND step >= ?", r.ID, start).Order("step").Limit(limit)
	if !detail {
		query = query.Omit("detail")
	}
	if query.Find(&records).Error != nil {
		c.Status(500)
		return
	}
	rows := []gin.H{}
	for _, v := range records {
		item := gin.H{"candidate": v.Step, "status": v.State, "summary": json.RawMessage(v.Summary)}
		if detail && len(v.Detail) > 0 {
			item["detail"] = json.RawMessage(v.Detail)
		}
		rows = append(rows, item)
	}
	c.JSON(200, gin.H{"run": r, "rows": rows})
}
func decodeUniverse(input json.RawMessage, out any) error {
	d := json.NewDecoder(bytes.NewReader(input))
	d.DisallowUnknownFields()
	return d.Decode(out)
}
