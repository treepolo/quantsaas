package api

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"sync"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm/clause"
	"quantsaas/internal/saas/research"
	"quantsaas/internal/saas/store"
)

type studioQueue struct {
	studioHandler
	mu     sync.Mutex
	active map[uint]context.CancelFunc
}

func (h studioHandler) registerJobs(g *gin.RouterGroup) {
	q := &studioQueue{studioHandler: h, active: map[uint]context.CancelFunc{}}
	g.GET("/jobs", q.listJobs)
	g.POST("/jobs", q.start(false))
	g.POST("/jobs/:id/resume", q.start(true))
	g.POST("/jobs/:id/pause", q.pause)
}
func jobView(j store.ResearchJob) gin.H {
	return gin.H{"id": j.ID, "status": j.Status, "request": json.RawMessage(j.Input), "digest": j.Digest, "done": j.Done, "total": j.Total, "error": j.Message}
}
func (q *studioQueue) listJobs(c *gin.Context) {
	var jobs []store.ResearchJob
	if err := q.db.WithContext(c.Request.Context()).Where("owner = ?", currentUserID(c)).Order("updated_at DESC").Find(&jobs).Error; err != nil {
		c.JSON(500, gin.H{"error": "背景工作讀取失敗"})
		return
	}
	views := []gin.H{}
	q.mu.Lock()
	for _, j := range jobs {
		// After a process restart the durable batches survive but no worker owns them.
		if j.Status == "running" && q.active[j.ID] == nil {
			j.Status = "paused"
		}
		views = append(views, jobView(j))
	}
	q.mu.Unlock()
	c.JSON(200, views)
}
func (q *studioQueue) own(c *gin.Context) (store.ResearchJob, bool) {
	var j store.ResearchJob
	id, e := strconv.ParseUint(c.Param("id"), 10, 64)
	if e != nil || q.db.WithContext(c.Request.Context()).Where("owner = ? AND id = ?", currentUserID(c), id).First(&j).Error != nil {
		c.JSON(404, gin.H{"error": "查無工作"})
		return j, false
	}
	return j, true
}
func (q *studioQueue) pause(c *gin.Context) {
	j, ok := q.own(c)
	if !ok {
		return
	}
	q.mu.Lock()
	if cancel := q.active[j.ID]; cancel != nil {
		cancel()
		j.Status = "paused"
	}
	q.mu.Unlock()
	c.JSON(200, jobView(j))
}
func (q *studioQueue) start(resume bool) gin.HandlerFunc {
	return func(c *gin.Context) {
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
		owner := currentUserID(c)
		db := q.db.WithContext(c.Request.Context())
		q.mu.Lock()
		defer q.mu.Unlock()
		input, e := json.Marshal(spec)
		if e != nil {
			studioError(c, e)
			return
		}
		if !resume {
			j = store.ResearchJob{Owner: owner, Digest: s.ID, Input: input, Status: "paused", Total: s.Total}
			if db.Clauses(clause.OnConflict{DoNothing: true}).Create(&j).Error != nil || db.Where("owner = ? AND digest = ?", owner, s.ID).First(&j).Error != nil {
				c.JSON(500, gin.H{"error": "背景工作建立失敗"})
				return
			}
		}
		if q.active[j.ID] != nil {
			c.JSON(200, jobView(j))
			return
		}
		if len(q.active) >= 4 {
			c.JSON(429, gin.H{"error": "背景運算已滿，請等候或暫停其他工作"})
			return
		}
		j.Input = input
		j.Status = "running"
		j.Message = ""
		if db.Save(&j).Error != nil {
			c.JSON(500, gin.H{"error": "工作進度寫入失敗"})
			return
		}
		ctx, cancel := context.WithCancel(context.Background())
		q.active[j.ID] = cancel
		go q.work(ctx, j, s)
		c.JSON(200, jobView(j))
	}
}
func (q *studioQueue) work(ctx context.Context, j store.ResearchJob, s *research.Study) {
	status, message := "paused", ""
	defer func() {
		q.mu.Lock()
		defer q.mu.Unlock()
		q.active[j.ID]()
		delete(q.active, j.ID)
		q.db.Model(&j).Updates(map[string]any{"done": j.Done, "status": status, "message": message})
	}()
	remaining := s.Budget
	if remaining == 0 {
		remaining = 128
	}
	// Progress is committed by Run at wave boundaries. Cancellation discards
	// the in-flight wave, never a previously committed result.
	for remaining > 0 && ctx.Err() == nil {
		s.Budget = min(remaining, 128)
		r, err := s.Run(ctx, q.db, j.Owner)
		if err != nil {
			if ctx.Err() == nil {
				status = "failed"
				message = err.Error()
			}
			return
		}
		j.Done = r.Done
		if j.Done == r.Total {
			status = "completed"
			return
		}
		remaining -= s.Budget
		if q.db.Model(&j).Update("done", j.Done).Error != nil {
			status = "failed"
			message = "進度寫入失敗"
			return
		}
	}
}
