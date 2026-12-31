package api

import (
	"encoding/json"
	"fmt"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"math"
	"net/http/httptest"
	"quantsaas/internal/saas/store"
	"quantsaas/internal/saas/universefeed"
	u "quantsaas/internal/universe"
	"strings"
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
	if e = db.AutoMigrate(&store.UniverseRun{}, &store.UniverseResult{}, &store.UniverseNote{}); e != nil {
		t.Fatal(e)
	}
	var b universefeed.Batch
	benchmark := map[string]float64{}
	for i := 1; i <= 9; i++ {
		day := fmt.Sprintf("2020-01-%02d", i)
		benchmark[day] = 100
		v := 100 + float64(i)
		b.Quotes = append(b.Quotes, universefeed.Quote{Volume: 1000000, Date: day, Market: "TW", Symbol: "X", Source: "finmind-tw", Basis: "raw", Open: v, High: v, Low: v, Close: v})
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
	run := func(kind string, v any, id uint) store.UniverseRun { return runFixture(t, db, kind, v, id) }
	run("portfolio", s, 1)
	run("product", map[string]int{"Run": 1, "Candidate": 0}, 2)
	run("method", methodSpec{Source: 1, Selection: "excess", Windows: []methodWindow{{"2020-01-01", "2020-01-03", "2020-01-04", "2020-01-06", "2020-01-07", "2020-01-09"}}}, 3)
	idx := 0
	run("method", methodSpec{Source: 1, Selection: "fixed", Fixed: &idx, Windows: []methodWindow{{"2020-01-01", "2020-01-03", "2020-01-04", "2020-01-06", "2020-01-07", "2020-01-09"}}}, 4)

	var us universefeed.Batch
	s.Actions = map[string]map[string]action{}
	for _, price := range b.Quotes {
		price.Market = "US"
		price.Symbol = "Y"
		price.Source = "alpaca"
		us.Quotes = append(us.Quotes, price)
		s.Actions[price.Date] = map[string]action{"Y": {FX: 30}}
	}
	uhash, e := universeArchive(1).Save(universefeed.Request{Source: "alpaca", Symbol: "Y", Date: "2020-01-01", End: "2020-01-09"}, us)
	if e != nil {
		t.Fatal(e)
	}
	s.Members["US/Y"] = "Y"
	s.Manifests = append(s.Manifests, uhash)
	s.Trial.Event = u.EventSpec{Trigger: "yes", Horizon: 1, Direction: "up"}
	s.References = map[string]map[string]float64{"other": benchmark}
	run("events", s, 5)
	run("replay", map[string]int{"Run": 5, "Candidate": 0}, 6)
	run("portfolio", s, 7)
	run("product", map[string]int{"Run": 7, "Candidate": 0}, 8)
	run("replay", map[string]int{"Run": 7, "Candidate": 0}, 9)
	run("method", methodSpec{Source: 7, Selection: "excess", Excluded: []string{"Y"}, Windows: []methodWindow{{"2020-01-01", "2020-01-03", "2020-01-04", "2020-01-06", "2020-01-07", "2020-01-09"}}}, 10)
	var records []store.UniverseResult
	if e = db.Where("run_id in ?", []int{8, 9}).Order("run_id").Find(&records).Error; e != nil || len(records) != 2 || string(records[0].Detail) != string(records[1].Detail) {
		t.Fatal("saved and replay diverged")
	}
	q := universeQueue{db: db, active: true, feeds: [2]bool{true, true}, builders: universeBuilders(db)}
	router := gin.New()
	router.Use(func(c *gin.Context) { c.Set("user_id", uint(1)); c.Next() })
	q.routes(router.Group("/u"))
	size, calls := 0, 0
	check := func(path, body, expected string) {
		w := httptest.NewRecorder()
		op := "GET"
		if body != "" {
			op = "POST"
		}
		router.ServeHTTP(w, httptest.NewRequest(op, "/u/runs/"+path, strings.NewReader(body)))
		if w.Code >= 300 || !strings.Contains(w.Body.String(), expected) {
			t.Fatal(path, w.Code, w.Body.String())
		}
		size += w.Body.Len()
		calls++
	}
	check("7/notes", `{"Author":"AI","Kind":"假設","Body":"證據","Evidence":"R5/C0","Candidate":0}`, "R5/C0")
	check("7/notes", "", "證據")
	check("8/summary", "", `"Run":7`)
	check("8/trace/0?symbol=Y&date=2020-01-02", "", `#date=2020-01-02`)
	check("6/trace/0?symbol=Y&date=2020-01-02", "", "#Y%402020-01-02")
	check("8/trace/0?symbol=Y&date=2020-01-02", "", `"c":102`)
	check("10/summary", "", `"windows"`)
	var before, after int64
	db.Model(&store.UniverseRun{}).Count(&before)
	check("7/notes", `{"Author":"human","Kind":"觀察","Body":"回覆","Evidence":"R8/C0","Candidate":0}`, "R8/C0")
	check("7/notes", "", "回覆")
	check("9/summary", "", `"Run":7`)
	check("7/results?limit=1", "", "train")
	db.Model(&store.UniverseRun{}).Count(&after)
	if before != after {
		t.Fatal("inspecting created runs")
	}
	var source, product store.UniverseResult
	db.Where("run_id=? and step=0", 7).First(&source)
	db.Where("run_id=?", 8).First(&product)
	if string(source.Summary) != string(product.Summary) || len(source.Detail) > 0 {
		t.Fatal("mutated original or divergent product")
	}
	// Re-run with a separate USD account. Nine shares at 102, then 103.
	s.Members = map[string]string{"US/Y": "Y"}
	s.BaseCurrency = "USD"
	s.Trial.Plan.Lot = 1
	s.Manifests = []string{uhash}
	s.Actions = nil
	s.Search = u.Search{Method: "full"}
	run("portfolio", s, 11)
	run("replay", map[string]int{"Run": 11, "Candidate": 0}, 12)
	var replay store.UniverseResult
	db.Where("run_id=?", 12).First(&replay)
	var ledger []struct{ Cash, Equity float64 }
	if err := json.Unmarshal(replay.Detail, &ledger); err != nil || len(ledger) != 3 || ledger[2].Cash != 82 || ledger[2].Equity != 1009 {
		t.Fatal("USD book", ledger, err)
	}
	s.Trial.Plan.Lot = 0
	run("portfolio", s, 13)
	run("replay", map[string]int{"Run": 13, "Candidate": 0}, 14)
	var fraction store.UniverseResult
	db.Where("run_id=?", 14).First(&fraction)
	if err := json.Unmarshal(fraction.Detail, &ledger); err != nil || len(ledger) != 3 || math.Abs(ledger[2].Cash) > 1e-9 || math.Abs(ledger[2].Equity-1000.0*103/102) > 1e-9 {
		t.Fatal("fraction", ledger, err)
	}
	// An overlap must be rejected before touching the source.
	invalid, _ := json.Marshal(methodSpec{Source: 7, Selection: "excess", Windows: []methodWindow{{"2020-01-01", "2020-01-03", "2020-01-03", "2020-01-06", "2020-01-07", "2020-01-09"}}})
	if _, err := buildMethod(db)(1, invalid); err == nil {
		t.Fatal("overlap accepted")
	}
	for _, kind := range []string{"replay", "product"} {
		task, err := q.builders[kind](1, []byte(`{"Run":7,"Candidate":0}`))
		if err != nil {
			t.Fatal(err)
		}
		info := describeEstimate(store.UniverseRun{Total: 1}, task, nil)
		if info.Symbols != 2 || info.Versions != 2 || info.Currency != "TWD" || info.Role != "train" || info.Start != "2020-01-01" {
			t.Fatal(info)
		}
	}
	// Restore the actual sequence from persisted scores and check the next item.
	var saved store.UniverseRun
	db.First(&saved, 7)
	restarted, err := studyBuilder("portfolio")(1, saved.Input)
	if err != nil {
		t.Fatal(err)
	}
	var tail store.UniverseResult
	db.Where("run_id=7 and step=1").First(&tail)
	if err := db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Delete(&tail).Error; err != nil {
			return err
		}
		saved.Done = 1
		task := restarted.(*studyTask)
		if err := task.Restore(tx, saved); err != nil {
			return err
		}
		state, out, _, err := task.Step(1)
		if err != nil {
			return err
		}
		data, err := json.Marshal(out)
		if err != nil {
			return err
		}
		if state != tail.State || string(data) != string(tail.Summary) {
			return fmt.Errorf("resume mismatch")
		}
		return tx.Create(&tail).Error
	}); err != nil {
		t.Fatal(err)
	}
	// Same input, three outcomes. Never merge an unevaluable candidate with an invalid definition.
	s.Search = u.Search{Method: "full", Axes: []u.Axis{{Path: "Plan.Allocation.Limit", Values: []json.RawMessage{[]byte("1"), []byte("-1")}}}}
	run("portfolio", s, 15)
	check("15/summary", "", "\"conflict\":1")
	check("15/summary", "", "\"valid\":1")
	check("15/summary", "", "\"remaining\":0")
	s.Benchmark = map[string]float64{}
	payload, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	task, err := studyBuilder("portfolio")(1, payload)
	if err != nil {
		t.Fatal(err)
	}
	status, v, _, err := task.Step(0)
	if err != nil || status != "failed" || v.(studySummary).Error == "" || v.(studySummary).Score != nil {
		t.Fatal("missing data was ranked", err, status)
	}
	s.Search.Budget = 1
	payload, _ = json.Marshal(s)
	if _, err := studyBuilder("portfolio")(1, payload); err == nil {
		t.Fatal("truncated full search accepted")
	}
	t.Logf("handoff calls=%d response bytes=%d", calls, size)
}

func runFixture(t *testing.T, db *gorm.DB, kind string, v any, id uint) store.UniverseRun {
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
	if db.Where("run_id = ?", r.ID).First(&row).Error != nil || row.State != "valid" && row.State != "verified" {
		t.Fatal(string(row.Summary))
	}
	if kind == "product" && len(row.Detail) == 0 {
		t.Fatal("no ledger")
	}
	return r
}
