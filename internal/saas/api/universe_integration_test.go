package api

import (
	"encoding/json"
	"fmt"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"quantsaas/internal/saas/store"
	"quantsaas/internal/saas/universefeed"
	"testing"
	"time"
)

func TestUniverseReplayChain(t *testing.T) {
	t.Chdir(t.TempDir())
	db, e := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if e != nil {
		t.Fatal(e)
	}
	conn, _ := db.DB()
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	if e = db.AutoMigrate(&store.UniverseRun{}, &store.UniverseResult{}); e != nil {
		t.Fatal(e)
	}
	var b universefeed.Batch
	benchmark := map[string]float64{}
	for i := 1; i <= 9; i++ {
		day := fmt.Sprintf("2020-01-%02d", i)
		benchmark[day] = 100
		v := 100 + float64(i)
		b.Quotes = append(b.Quotes, universefeed.Quote{Date: day, Market: "TW", Symbol: "X", Source: "finmind-tw", Basis: "raw", Open: v, High: v, Low: v, Close: v})
	}
	h, e := universeArchive(1).Save(universefeed.Request{Source: "finmind-tw", Date: "2020-01-01", End: "2020-01-09", Symbol: "X"}, b)
	if e != nil {
		t.Fatal(e)
	}
	var s universeSpec
	if e = json.Unmarshal([]byte(`{"Trial":{"Plan":{"Capital":1000,"Benchmark":"test","Overlap":"reject","Gap":"cash","Nodes":[{"ID":"c","Op":"close"},{"ID":"yes","Op":"constant","Value":1},{"ID":"no","Op":"constant"}],"Routes":[{"When":"yes","Model":{"Rule":"or","Missing":"skip","Engines":[{"Entry":"or","Exit":"and","Factors":[{"Entry":"yes","Exit":"no"}]}]}}],"Allocation":{"Score":"c","Weight":"yes","Exposure":"yes","Compare":"eligible","Shortage":"cash","Schedule":"daily","Limit":1}}},"Search":{"Method":"adaptive","Budget":2,"Axes":[{"Path":"Plan.Allocation.Limit","Values":[1,2]}]},"Members":{"TW/X":"X"},"BaseCurrency":"TWD","Start":"2020-01-01","End":"2020-01-03","Role":"train"}`), &s); e != nil {
		t.Fatal(e)
	}
	s.Benchmark = benchmark
	s.Manifests = []string{h}
	run := func(kind string, v any, id uint) store.UniverseRun {
		data, e := json.Marshal(v)
		if e != nil {
			t.Fatal(e)
		}
		q := universeQueue{db: db, builders: universeBuilders(db)}
		task, e := q.builders[kind](1, data)
		if e != nil {
			t.Fatal(e)
		}
		r := store.UniverseRun{Owner: 1, Input: data, Kind: kind, Version: universeVersion, Digest: fmt.Sprint(kind, id), Status: "running", Total: task.Count(), CreatedAt: time.Now()}
		if e = db.Create(&r).Error; e != nil {
			t.Fatal(e)
		}
		q.run(r)
		if db.First(&r, r.ID).Error != nil || r.Status != "completed" || r.ID != id {
			t.Fatal(kind, r.Status, r.Message)
		}
		var row store.UniverseResult
		if db.Where("run_id = ?", r.ID).First(&row).Error != nil || row.State == "conflict" {
			t.Fatal(string(row.Summary))
		}
		if kind == "product" && len(row.Detail) == 0 {
			t.Fatal("no ledger")
		}
		return r
	}
	run("portfolio", s, 1)
	run("product", map[string]int{"Run": 1, "Candidate": 0}, 2)
	run("method", methodSpec{Source: 1, Selection: "excess", Windows: []methodWindow{{"2020-01-01", "2020-01-03", "2020-01-04", "2020-01-06", "2020-01-07", "2020-01-09"}}}, 3)
	idx := 0
	run("method", methodSpec{Source: 1, Selection: "fixed", Fixed: &idx, Windows: []methodWindow{{"2020-01-01", "2020-01-03", "2020-01-04", "2020-01-06", "2020-01-07", "2020-01-09"}}}, 4)
}
