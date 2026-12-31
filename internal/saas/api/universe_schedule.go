package api

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/robfig/cron/v3"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"quantsaas/internal/saas/store"
	feed "quantsaas/internal/saas/universefeed"
)

// Only explicitly enabled accounts may submit daily requests. A stale or
// holiday response fails validation rather than replacing the last snapshot.
func (q *universeQueue) schedule(g *gin.RouterGroup) {
	if sealed(time.Now().UTC().Format(time.DateOnly), "") {
		g.GET("/daily", refuse)
		g.POST("/daily", refuse)
		return
	}
	g.GET("/daily", func(c *gin.Context) {
		var items []store.UniverseSchedule
		if q.db.Where("owner = ?", currentUserID(c)).Find(&items).Error != nil {
			c.Status(500)
			return
		}
		c.JSON(200, items)
	})
	g.POST("/daily", func(c *gin.Context) {
		var edit struct {
			Source  string
			Enabled *bool
		}
		if c.ShouldBindJSON(&edit) != nil || edit.Enabled == nil || edit.Source != "twse" && edit.Source != "tpex" && edit.Source != "massive" {
			c.Status(400)
			return
		}
		entry := store.UniverseSchedule{Owner: currentUserID(c), Source: edit.Source, Enabled: *edit.Enabled}
		if q.db.Clauses(clause.OnConflict{Columns: []clause.Column{{Name: "owner"}, {Name: "source"}}, DoUpdates: clause.AssignmentColumns([]string{"enabled", "updated_at"})}).Create(&entry).Error != nil {
			c.Status(500)
			return
		}
		c.JSON(200, gin.H{"source": edit.Source, "enabled": *edit.Enabled})
	})
	schedule := cron.New()
	for _, rule := range []string{"CRON_TZ=Asia/Taipei 0 20 * * 1-5", "CRON_TZ=America/New_York 25 20 * * 1-5"} {
		if _, e := schedule.AddFunc(rule, func() { q.enqueueDaily(time.Now()) }); e != nil {
			log.Print(e)
			return
		}
	}
	schedule.Start()
	q.enqueueDaily(time.Now())
}
func dailyDate(source string, now time.Time) string {
	zone, h, m := "Asia/Taipei", 20, 0
	if source == "massive" {
		zone = "America/New_York"
		m = 25
	}
	loc, e := time.LoadLocation(zone)
	if e != nil {
		return ""
	}
	t := now.In(loc)
	if t.Hour()*60+t.Minute() < 60*h+m {
		t = t.AddDate(0, 0, -1)
	}
	for t.Weekday() == time.Saturday || t.Weekday() == time.Sunday {
		t = t.AddDate(0, 0, -1)
	}
	return t.Format(time.DateOnly)
}
func (q *universeQueue) enqueueDaily(now time.Time) {
	if sealed(now.UTC().Format(time.DateOnly), "") {
		return
	}
	var plans []store.UniverseSchedule
	if e := q.db.Where("enabled = ?", true).Find(&plans).Error; e != nil {
		log.Print(e)
		return
	}
	for _, p := range plans {
		day := dailyDate(p.Source, now)
		if sealed(day, day) {
			continue
		}
		if day == "" || day <= p.LastDay {
			continue
		}
		input, _ := json.Marshal(fetchUniverse{Requests: []feed.Request{{Date: day, Source: p.Source}}})
		digest := fmt.Sprintf("%x", sha256.Sum256(append([]byte(universeVersion+"/daily/"), input...)))
		r := store.UniverseRun{Owner: p.Owner, Kind: "fetch", Version: universeVersion, Input: input, Digest: digest, Status: "queued", Total: 1}
		e := q.db.Transaction(func(tx *gorm.DB) error {
			res := tx.Model(&p).Where("enabled = ? AND last_day = ?", true, p.LastDay).Update("last_day", day)
			if res.Error != nil || res.RowsAffected == 0 {
				return res.Error
			}
			return tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&r).Error
		})
		if e != nil {
			log.Print(e)
			continue
		}
		if r.ID != 0 {
			q.kick()
		}
	}
}
