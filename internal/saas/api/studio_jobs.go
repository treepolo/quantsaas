package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
	"quantsaas/internal/saas/research"
	"quantsaas/internal/saas/store"
)

// One native server owns the FIFO. A study already parallelizes each wave.
type studioQueue struct {
	studioHandler
	mu            sync.Mutex
	draining      bool
	active        uint
	cancel        context.CancelFunc
	foregroundKey string
}

func (h studioHandler) registerJobs(g *gin.RouterGroup) *studioQueue {
	q := &studioQueue{studioHandler: h}
	g.GET("/jobs", q.listJobs)
	g.GET("/jobs/:id", q.get)
	g.GET("/jobs/:id/results", q.results)
	g.POST("/jobs", q.start(false))
	g.POST("/jobs/:id/resume", q.start(true))
	g.POST("/jobs/:id/pause", q.pause)
	q.recoverJobs()
	return q
}
func (q *studioQueue) recoverJobs() {
	q.mu.Lock()
	defer q.mu.Unlock()
	tx := q.db.Model(&store.ResearchJob{}).Where("status = ? AND policy IN ?", "running", []string{"continuous", "batch"}).Updates(map[string]any{"status": "queued", "restarts": gorm.Expr("COALESCE(restarts,0)+1"), "message": "服務中斷，接續已保存進度"})
	if tx.Error != nil {
		log.Printf("研究恢復失敗 %v", tx.Error)
		return
	}
	if err := q.db.Model(&store.ResearchJob{}).Where("status = ?", "running").Updates(map[string]any{"status": "interrupted", "message": "舊版服務中斷，請確認後繼續"}).Error; err != nil {
		log.Printf("研究恢復失敗 %v", err)
		return
	}
	q.kick()
}
func jobView(j store.ResearchJob) gin.H {
	return gin.H{"id": j.ID, "status": j.Status, "request": json.RawMessage(j.Input), "digest": j.Digest, "done": j.Done, "total": j.Total, "total_exact": j.Exact, "remaining": j.Total - j.Done, "target": j.Target, "policy": j.Policy, "restarts": j.Restarts, "failures": j.Failures, "updated_at": j.UpdatedAt, "started_at": j.StartedAt, "error": j.Message}
}
func (q *studioQueue) listJobs(c *gin.Context) {
	var jobs []store.ResearchJob
	if err := q.db.WithContext(c.Request.Context()).Where("owner = ?", currentUserID(c)).Order("updated_at DESC").Find(&jobs).Error; err != nil {
		c.JSON(500, gin.H{"error": "背景工作讀取失敗"})
		return
	}
	views := []gin.H{}
	for _, j := range jobs {
		if !sealedJob(j.Input) {
			views = append(views, q.view(j))
		}
	}
	c.JSON(200, views)
}
func (q *studioQueue) view(j store.ResearchJob) gin.H {
	q.mu.Lock()
	defer q.mu.Unlock()
	if !q.draining && (j.Status == "running" || j.Status == "queued") {
		// Check again after acquiring the queue lock, since the worker may have just finished.
		if q.db.First(&j, j.ID).Error == nil && (j.Status == "running" || j.Status == "queued") {
			j.Status = "interrupted"
			j.Message = "排程中斷，請檢查資料庫後重新接續"
		}
	}
	return jobView(j)
}
func (q *studioQueue) own(c *gin.Context) (store.ResearchJob, bool) {
	var j store.ResearchJob
	id, e := strconv.ParseUint(c.Param("id"), 10, 64)
	if e != nil || id == 0 || q.db.WithContext(c.Request.Context()).Where("owner=? AND id=?", currentUserID(c), id).First(&j).Error != nil {
		c.JSON(404, gin.H{"error": "查無工作"})
		return j, false
	}
	if sealedJob(j.Input) {
		refuse(c)
		return j, false
	}
	return j, true
}
func (q *studioQueue) get(c *gin.Context) {
	if j, ok := q.own(c); ok {
		c.JSON(200, q.view(j))
	}
}
func (q *studioQueue) pause(c *gin.Context) {
	q.mu.Lock()
	defer q.mu.Unlock()
	j, ok := q.own(c)
	if !ok {
		return
	}
	if j.Status == "queued" || j.Status == "running" {
		if j.Done == j.Total && j.Status == "running" {
			c.JSON(200, jobView(j))
			return
		}
		if q.active == j.ID {
			q.cancel()
		}
		if err := q.db.Model(&j).Updates(map[string]any{"status": "paused", "message": "手動暫停"}).Error; err != nil {
			studioError(c, err)
			return
		}
	}
	if j, ok = q.own(c); ok {
		c.JSON(200, jobView(j))
	}
}
func jobKey(owner uint, id string) string { return fmt.Sprintf("%d/%s", owner, id) }
func (q *studioQueue) foreground(owner uint, id string) (func(), bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	var count int64
	if q.foregroundKey != "" || q.db.Model(&store.ResearchJob{}).Where("owner=? AND digest=? AND status IN ?", owner, id, []string{"queued", "running"}).Count(&count).Error != nil || count > 0 {
		return nil, false
	}
	q.foregroundKey = jobKey(owner, id)
	return func() { q.mu.Lock(); q.foregroundKey = ""; q.mu.Unlock() }, true
}
func (q *studioQueue) syncProgress(owner uint, id string, r research.Report) error {
	failures := 0
	for _, p := range r.Points {
		if p.Outcome == "failed" {
			failures++
		}
	}
	fields := map[string]any{"done": r.Done, "failures": failures}
	if r.Done == r.Total {
		fields["status"] = "completed"
		fields["message"] = ""
		if r.Exact != "" {
			fields["status"] = "sample_limit"
		}
	}
	return q.db.Model(&store.ResearchJob{}).Where("owner=? AND digest=?", owner, id).Updates(fields).Error
}
func (q *studioQueue) start(resume bool) gin.HandlerFunc {
	return func(c *gin.Context) {
		owner := currentUserID(c)
		var spec research.Request
		var j store.ResearchJob
		if resume {
			var ok bool
			j, ok = q.own(c)
			if !ok {
				return
			}
			if json.Unmarshal(j.Input, &spec) != nil {
				studioError(c, errors.New("無法還原設定"))
				return
			}
		} else if !studioBind(c, &spec) {
			return
		}
		s, e := q.load(c, spec, j.Digest)
		if e != nil {
			studioError(c, e)
			return
		}
		if s.Historical {
			studioError(c, errors.New("歷史工作僅供查閱，請還原設定另算"))
			return
		}
		q.mu.Lock()
		defer q.mu.Unlock()
		db := q.db.WithContext(c.Request.Context())
		if q.foregroundKey == jobKey(owner, s.ID) {
			c.JSON(409, gin.H{"error": "前景正在計算此研究"})
			return
		}
		tx := db.Where("owner=? AND digest=?", owner, s.ID).Limit(1).Find(&j)
		if tx.Error != nil {
			studioError(c, tx.Error)
			return
		}
		if (j.Status == "running" || j.Status == "queued") && q.draining || j.Status == "completed" || j.Status == "sample_limit" {
			c.JSON(200, jobView(j))
			return
		}
		if !resume && j.ID != 0 && c.Query("policy") == "" {
			c.JSON(200, jobView(j))
			return
		}
		done, e := research.CachedCount(db, owner, s.ID, len(spec.Instruments))
		if e != nil {
			studioError(c, e)
			return
		}
		policy := c.DefaultQuery("policy", j.Policy)
		if policy == "" {
			policy = "batch"
		}
		if policy != "continuous" && policy != "batch" {
			studioError(c, errors.New("請選擇單批或持續執行"))
			return
		}
		if spec.Budget == 0 {
			spec.Budget = 128
		}
		target := s.Total
		if policy == "batch" {
			target = done + min(spec.Budget, s.Total-done)
		}
		if resume && j.Target > done && c.Query("policy") == "" {
			target = j.Target
		}
		if v, ok := c.GetQuery("target"); ok {
			target, e = strconv.Atoi(v)
			if e != nil || target <= 0 || policy != "continuous" {
				studioError(c, errors.New("累計預算僅適用持續執行，請填正整數"))
				return
			}
		}
		target = min(target, s.Total)
		if !resume && j.Status == "budget" && target == j.Target && done == target {
			c.JSON(200, jobView(j))
			return
		}
		if target <= done && done < s.Total {
			studioError(c, errors.New("已達累計預算，請提高上限或選擇跑完全程"))
			return
		}
		now := time.Now()
		j.StartedAt = &now
		j.Owner = owner
		j.Digest = s.ID
		j.Total = s.Total
		j.Exact = s.ExactTotal()
		j.MarketHash = s.MarketHash
		j.ResolvedAxes, e = json.Marshal(s.Axes)
		if e != nil {
			studioError(c, e)
			return
		}
		j.Done = done
		j.Policy = policy
		j.Target = target
		j.Message = ""
		j.Status = "queued"
		j.Input, e = json.Marshal(spec)
		if e != nil || db.Save(&j).Error != nil {
			c.JSON(500, gin.H{"error": "工作排程寫入失敗"})
			return
		}
		q.kick()
		c.JSON(200, jobView(j))
	}
}
func (q *studioQueue) kick() {
	if !q.draining {
		q.draining = true
		go q.drain()
	}
}
func (q *studioQueue) drain() {
	q.mu.Lock()
	defer func() { q.draining = false; q.mu.Unlock() }()
	for {
		var j store.ResearchJob
		tx := q.db.Where("status=?", "queued").Order("updated_at,id").Limit(1).Find(&j)
		if tx.Error != nil {
			log.Printf("研究排程失敗 %v", tx.Error)
			return
		}
		if tx.RowsAffected == 0 {
			return
		}
		tx = q.db.Model(&j).Where("status=?", "queued").Update("status", "running")
		if tx.Error != nil {
			watchResearch(j.ID)("failed", j.Done, j.Failures)
			log.Printf("研究啟動失敗 %v", tx.Error)
			return
		}
		if tx.RowsAffected == 0 {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		q.active = j.ID
		q.cancel = cancel
		q.mu.Unlock()
		notify := watchResearch(j.ID)
		status, message := q.work(ctx, &j)
		q.mu.Lock()
		cancel()
		q.active = 0
		q.cancel = nil
		tx = q.db.Model(&j).Where("status=?", "running").Updates(map[string]any{"status": status, "message": message})
		if tx.Error != nil {
			log.Printf("研究 #%d 結案失敗 %v", j.ID, tx.Error)
			notify("failed", j.Done, j.Failures)
			return
		}
		if tx.RowsAffected == 1 {
			notify(status, j.Done, j.Failures)
		} else {
			notify("paused", 0, 0)
		}
	}
}
func (q *studioQueue) work(ctx context.Context, j *store.ResearchJob) (status, message string) {
	defer func() {
		if v := recover(); v != nil {
			status = "failed"
			message = fmt.Sprintf("研究執行異常 (%T)", v)
		}
	}()
	var spec research.Request
	if json.Unmarshal(j.Input, &spec) != nil {
		return "failed", "設定無法還原"
	}
	s, e := q.open(ctx, j.Owner, spec, j.Digest)
	if e != nil {
		return "failed", e.Error()
	}
	r, e := s.Background(ctx, q.db, j.Owner, research.Execution{Target: j.Target, Progress: func(db *gorm.DB, done, failures int) error {
		tx := db.Model(&store.ResearchJob{}).Where("id=? AND status=?", j.ID, "running").Updates(map[string]any{"done": done, "failures": failures})
		if tx.Error != nil {
			return tx.Error
		}
		if tx.RowsAffected != 1 {
			return errors.New("工作已停止")
		}
		j.Done = done
		j.Failures = failures
		return nil
	}})
	if e != nil {
		return "failed", e.Error()
	}
	if r.Done == r.Total {
		if r.Exact != "" {
			return "sample_limit", "已達可取樣上限，仍有未遍歷範圍"
		}
		return "completed", ""
	}
	if j.Policy == "batch" {
		return "batch_done", "單批結束"
	}
	return "budget", "已達累計預算"
}
func (q *studioQueue) results(c *gin.Context) {
	j, ok := q.own(c)
	if !ok {
		return
	}
	var spec research.Request
	if json.Unmarshal(j.Input, &spec) != nil {
		studioError(c, errors.New("設定無法還原"))
		return
	}
	cursor, e := strconv.Atoi(c.DefaultQuery("cursor", "0"))
	until, err := strconv.Atoi(c.DefaultQuery("until", strconv.Itoa(j.Done)))
	if e != nil || err != nil || cursor < 0 || until < cursor || until > j.Done {
		studioError(c, errors.New("成果範圍有誤"))
		return
	}
	out := gin.H{"id": j.Digest, "done": until, "total": j.Total}
	if cursor == 0 && j.MarketHash != "" && json.Valid(j.ResolvedAxes) {
		out["market_hash"] = j.MarketHash
		out["axes"] = json.RawMessage(j.ResolvedAxes)
		out["total_exact"] = j.Exact
	} else if cursor == 0 {
		s, e := q.load(c, spec, j.Digest)
		if e != nil {
			studioError(c, e)
			return
		}
		out["market_hash"] = s.MarketHash
		out["axes"] = s.Axes
		out["historical"] = s.Historical
		out["total_exact"] = s.ExactTotal()
	}
	rows, next, e := research.Page(q.db.WithContext(c.Request.Context()), j.Owner, j.Digest, spec.Instruments, cursor, until)
	if e != nil {
		studioError(c, e)
		return
	}
	out["points"] = rows
	out["next"] = next
	c.JSON(200, out)
}
