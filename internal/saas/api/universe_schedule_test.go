package api

import (
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"quantsaas/internal/saas/store"
	feed "quantsaas/internal/saas/universefeed"
	"testing"
	"time"
)

func TestUniverseClockAndSchedule(t *testing.T) {
	for _, row := range []struct {
		day, next string
		before    bool
	}{{"2025-07-01", "2025-07-02", true}, {"2025-12-01", "2025-12-02", false}} {
		_, known, e := sessionTimes(feed.Quote{Date: row.day, Market: "US", Source: "massive"})
		if e != nil {
			t.Fatal(e)
		}
		open, _, e := sessionTimes(feed.Quote{Date: row.next, Market: "TW"})
		if e != nil || (known < open) != row.before {
			t.Fatal(row)
		}
	}
	db, e := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if e != nil {
		t.Fatal(e)
	}
	conn, _ := db.DB()
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	if e = db.AutoMigrate(&store.UniverseRun{}, &store.UniverseSchedule{}); e != nil {
		t.Fatal(e)
	}
	q := universeQueue{db: db, active: true, feeds: [2]bool{true, true}}
	for _, s := range []string{"twse", "tpex", "massive"} {
		if e = db.Create(&store.UniverseSchedule{Owner: 1, Source: s, Enabled: s != "massive"}).Error; e != nil {
			t.Fatal(e)
		}
	}
	now := time.Date(2019, 12, 24, 21, 0, 0, 0, taipei)
	q.enqueueDaily(now)
	q.enqueueDaily(now)
	var n int64
	if e = db.Model(&store.UniverseRun{}).Count(&n).Error; e != nil || n != 2 {
		t.Fatal(n, e)
	}
}
