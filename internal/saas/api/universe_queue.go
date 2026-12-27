package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"log"
	"quantsaas/internal/saas/store"
	"sync"
	"time"
)

type universeTask interface {
	Count() int
	Step(int) (state string, summary, detail any, err error)
}
type universeBuilder func(owner uint, input json.RawMessage) (universeTask, error)
type universeQueue struct {
	db       *gorm.DB
	builders map[string]universeBuilder
	watch    func(uint) func(string, int, int)
	mu       sync.Mutex
	active   bool
	feeds    [2]bool
}

const universeVersion = "universe-3"

func (q *universeQueue) recover() error {
	if err := q.db.Model(&store.UniverseRun{}).Where("status = ?", "running").Updates(map[string]any{"status": "queued", "message": "從最後完成的項目接續"}).Error; err != nil {
		return err
	}
	var n int64
	if err := q.db.Model(&store.UniverseRun{}).Where("status = ?", "queued").Count(&n).Error; err != nil {
		return err
	}
	if n > 0 {
		q.kick()
	}
	return nil
}
func (q *universeQueue) kick() {
	q.mu.Lock()
	defer q.mu.Unlock()
	// A multi-day initial import must not prevent a daily close snapshot
	// or block the compute worker while waiting for a free API quota.
	for i := range q.feeds {
		if !q.feeds[i] {
			q.feeds[i] = true
			go q.lane(&q.feeds[i], i+1)
		}
	}
	if q.active {
		return
	}
	q.active = true
	go q.drain()
}
func (q *universeQueue) drain() {
	q.lane(&q.active, 0)
}
func (q *universeQueue) lane(active *bool, kind int) {
	for {
		q.mu.Lock()
		var r store.UniverseRun
		query := q.db.Where("status = ?", "queued")
		switch kind {
		case 1:
			query = query.Where("kind = ? AND total = ?", "fetch", 1)
		case 2:
			query = query.Where("kind = ? AND total > ?", "fetch", 1)
		default:
			query = query.Where("kind <> ?", "fetch")
		}
		res := query.Order("id").Limit(1).Find(&r)
		if res.Error == nil && res.RowsAffected != 0 {
			res = q.db.Model(&r).Where("status = ?", "queued").Update("status", "running")
			if res.Error == nil && res.RowsAffected == 0 {
				q.mu.Unlock()
				continue
			}
		} else if res.Error == nil {
			*active = false
			q.mu.Unlock()
			return
		}
		if res.Error != nil {
			*active = false
			q.mu.Unlock()
			log.Printf("全市場排程讀取失敗 %v", res.Error)
			return
		}
		q.mu.Unlock()
		q.run(r)
	}
}
func (q *universeQueue) run(r store.UniverseRun) {
	watch := q.watch
	if watch == nil {
		watch = watchResearch
	}
	notify := watch(r.ID)
	state := "failed"
	partial := 0
	defer func() {
		if recover() != nil {
			state = "failed"
			q.fail(r.ID, errors.New("計算意外中止"))
		}
		failures := partial
		if state == "failed" {
			failures = 1
		}
		notify(state, r.Done, failures)
	}()
	makeTask := q.builders[r.Kind]
	if r.Version != universeVersion || makeTask == nil {
		q.fail(r.ID, errors.New("原計算版本不可用"))
		return
	}
	task, err := makeTask(r.Owner, r.Input)
	if err != nil {
		q.fail(r.ID, err)
		return
	}
	if task.Count() != r.Total {
		q.fail(r.ID, errors.New("候選數與預估不同"))
		return
	}
	if restorable, ok := task.(interface {
		Restore(*gorm.DB, store.UniverseRun) error
	}); ok && r.Done > 0 {
		if err := restorable.Restore(q.db, r); err != nil {
			q.fail(r.ID, err)
			return
		}
	}
	for r.Done < r.Total {
		if limited, ok := task.(interface{ wait(int) time.Duration }); ok {
			time.Sleep(limited.wait(r.Done))
		}
		var live store.UniverseRun
		if err = q.db.Select("status").First(&live, r.ID).Error; err != nil {
			q.fail(r.ID, err)
			return
		}
		if live.Status != "running" {
			state = "paused"
			return
		}
		row := store.UniverseResult{RunID: r.ID, Step: r.Done}
		status, summary, detail, e := task.Step(r.Done)
		if e != nil {
			q.fail(r.ID, e)
			return
		}
		row.State = status
		if status == "failed" {
			partial++
		}
		if row.Summary, e = json.Marshal(summary); e != nil {
			q.fail(r.ID, e)
			return
		}
		if detail != nil {
			if row.Detail, e = json.Marshal(detail); e != nil {
				q.fail(r.ID, e)
				return
			}
		}
		next := "running"
		if r.Done+1 == r.Total {
			next = "completed"
		}
		// Commit the result and cursor together. A pause wins over an in-flight step.
		e = q.db.Transaction(func(tx *gorm.DB) error {
			u := tx.Model(&store.UniverseRun{}).Where("id = ? AND status = ? AND done = ?", r.ID, "running", r.Done).Updates(map[string]any{"done": r.Done + 1, "status": next, "message": ""})
			if u.Error != nil {
				return u.Error
			}
			if u.RowsAffected != 1 {
				return errUniversePaused
			}
			return tx.Create(&row).Error
		})
		if errors.Is(e, errUniversePaused) {
			state = "paused"
			return
		}
		if e != nil {
			q.fail(r.ID, e)
			return
		}
		r.Done++
	}
	state = "completed"
}

var errUniversePaused = errors.New("研究已暫停")

func (q *universeQueue) fail(id uint, err error) {
	if e := q.db.Model(&store.UniverseRun{}).Where("id = ? AND status = ?", id, "running").Updates(map[string]any{"status": "failed", "message": fmt.Sprint(err)}).Error; e != nil {
		log.Printf("研究 #%d 無法保存錯誤 %v", id, e)
	}
}
