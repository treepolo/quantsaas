package api

import (
	"bytes"
	"encoding/json"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"math"
	"os"
	"quantsaas/internal/saas/store"
	feed "quantsaas/internal/saas/universefeed"
	u "quantsaas/internal/universe"
	"sort"
	"testing"
	"time"
)

// Explicit live smoke test. No production records or real trades.
func TestUniversePublicPipeline(t *testing.T) {
	if os.Getenv("QUANT_UNIVERSE_PUBLIC") != "1" {
		t.Skip("network disabled")
	}
	t.Chdir(t.TempDir())
	spec := universeSpec{Members: map[string]string{"TW/2330": "TW/2330", "US/AAPL": "US/AAPL"}, Role: "train", Start: "2023-01-03", End: "2023-01-06", Search: u.Search{Method: "full"}}
	spec.Trial.Plan.Nodes = []u.Expr{{ID: "c", Op: "close"}}
	spec.Trial.Event = u.EventSpec{Trigger: "c", Direction: "up", Horizon: 1}
	var tw []feed.Quote
	for _, r := range []feed.Request{{Source: "finmind-us", Symbol: "AAPL"}, {Source: "finmind-tw", Symbol: "2330"}} {
		r.Date, r.End = spec.Start, spec.End
		time.Sleep(reserveFeed(r.Source))
		b, e := (feed.Client{}).Fetch(r, time.Now())
		if e != nil {
			t.Fatal(e)
		}
		if r.Source == "finmind-tw" {
			tw = b.Quotes
		}
		h, e := universeArchive(1).Save(r, b)
		if e != nil {
			t.Fatal(e)
		}
		spec.Manifests = append(spec.Manifests, h)
	}
	raw, _ := json.Marshal(spec)
	task, e := studyBuilder("events")(1, raw)
	if e != nil {
		t.Fatal(e)
	}
	state, summary, details, e := task.(*studyTask).evaluate(0, true)
	if e != nil || state != "valid" {
		t.Fatal(e, summary)
	}
	counts := map[string]int{}
	for _, p := range details.([]u.Hit) {
		counts[p.Symbol]++
	}
	if counts["US/AAPL"] != 3 || counts["TW/2330"] != 3 {
		t.Fatal(counts)
	}
	spec.Role = "test"
	raw, _ = json.Marshal(spec)
	if _, e = studyBuilder("events")(1, raw); e == nil {
		t.Fatal("test leakage")
	}
	if len(tw) != 4 {
		t.Fatalf("TW history length %d", len(tw))
	}
	sort.Slice(tw, func(i, j int) bool { return tw[i].Date < tw[j].Date })
	spec.BaseCurrency = "TWD"
	spec.Benchmark = map[string]float64{}
	for _, bar := range tw {
		if bar.Basis != "raw" {
			t.Fatal("need original opens")
		}
		spec.Benchmark[bar.Date] = bar.Close
	}
	spec.Trial.Plan = u.Plan{
		Nodes:      []u.Expr{{ID: "c", Op: "close"}, {ID: "yes", Op: "constant", Value: 1}, {ID: "no", Op: "constant"}},
		Routes:     []u.Route{{When: "yes", Model: u.Model{Rule: "or", Missing: "skip", Engines: []u.Engine{{Entry: "or", Exit: "and", Factors: []u.Factor{{Entry: "yes", Exit: "no"}}}}}}},
		Allocation: u.Allocation{Score: "c", Weight: "yes", Exposure: "yes", Compare: "eligible", Shortage: "cash", Schedule: "daily", Limit: 1},
		Benchmark:  "2330", Capital: 100000, Lot: 1, Overlap: "reject", Gap: "cash"}
	// Real US history here is split adjusted. No fabricated factor or exchange rate.
	raw, _ = json.Marshal(spec)
	mixed, err := studyBuilder("portfolio")(1, raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := mixed.(*studyTask).evaluate(0, true); err == nil {
		t.Fatal("accepted unsupported US fills")
	}
	delete(spec.Members, "US/AAPL")
	raw, _ = json.Marshal(spec)
	task, err = studyBuilder("portfolio")(1, raw)
	if err != nil {
		t.Fatal(err)
	}
	state, summary, details, err = task.(*studyTask).evaluate(0, true)
	if err != nil || state != "valid" {
		t.Fatal(err, summary)
	}
	ledger := details.([]u.Ledger)
	units := math.Floor(100000 / tw[1].Open)
	for i, day := range ledger {
		expected := 100000.0
		if i > 0 {
			expected += units * (tw[i].Close - tw[1].Open)
		}
		if math.Abs(day.Equity-expected) > 1e-7 {
			t.Fatal(day.Day, day.Equity, expected)
		}
	}
	if len(ledger) != 4 || ledger[1].Held["TW/2330"] != units {
		t.Fatal("unexpected execution")
	}
	t.Logf("verified four TW closes, %.0f shares; US adjusted execution rejected", units)
}

// Opt-in integration test only. No HTTP orders, live database or user records.
// Deterministic price inputs and publication cutoffs are documented in the plan.
func TestUniversePublicJoint(t *testing.T) {
	if os.Getenv("QUANT_UNIVERSE_PUBLIC") != "1" {
		t.Skip("network disabled")
	}
	t.Chdir(t.TempDir())
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	conn, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	conn.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&store.UniverseRun{}, &store.UniverseResult{}, &store.UniverseNote{}); err != nil {
		t.Fatal(err)
	}
	spec := universeSpec{Members: map[string]string{"US/AAPL": "AAPL", "TW/2330": "2330"}, Start: "2023-01-03", End: "2023-01-05", Role: "train", BaseCurrency: "TWD", Benchmark: map[string]float64{}, Actions: map[string]map[string]action{}, Search: u.Search{Method: "full"}}
	for _, r := range []feed.Request{{Source: "finmind-us", Symbol: "AAPL"}, {Source: "finmind-tw", Symbol: "2330"}} {
		r.Date, r.End = spec.Start, "2023-01-13"
		time.Sleep(reserveFeed(r.Source))
		b, e := (feed.Client{}).Fetch(r, time.Now())
		if e != nil {
			t.Fatal(e)
		}
		if len(b.Quotes) != 9 {
			t.Fatalf("%s coverage %d/9", r.Symbol, len(b.Quotes))
		}
		for _, q := range b.Quotes {
			if q.Market == "TW" {
				if q.Basis != "raw" {
					t.Fatal(q.Basis)
				}
				spec.Benchmark[q.Date] = q.Close
				continue
			}
			if q.Basis != "split-adjusted" {
				t.Fatal(q.Basis)
			}
			// H.10: last observation from the preceding published report.
			fx, known := 30.73, "2022-12-28"
			if q.Date >= "2023-01-04" {
				known = "2023-01-04"
			}
			if q.Date >= "2023-01-10" {
				fx, known = 30.72, "2023-01-10"
			}
			cutoff, e := time.Parse(time.DateOnly, known)
			if e != nil {
				t.Fatal(e)
			}
			spec.Actions[q.Date] = map[string]action{"AAPL": {FX: fx, FXKnownMS: cutoff.UnixMilli(), RawMultiplier: 1}}
		}
		hash, e := universeArchive(1).Save(r, b)
		if e != nil {
			t.Fatal(e)
		}
		spec.Manifests = append(spec.Manifests, hash)
	}
	spec.Trial.Plan = u.Plan{Nodes: []u.Expr{{ID: "close", Op: "close"}, {ID: "one", Op: "constant", Value: 1}, {ID: "zero", Op: "constant"}},
		Routes:     []u.Route{{When: "one", Model: u.Model{Rule: "or", Missing: "skip", Engines: []u.Engine{{Entry: "or", Exit: "and", Factors: []u.Factor{{Entry: "close", Exit: "zero"}}}}}}},
		Allocation: u.Allocation{Score: "close", Weight: "one", Exposure: "one", Compare: "eligible", Shortage: "cash", Schedule: "daily", Limit: 2},
		Benchmark:  "2330", Capital: 100000, Lot: 1, Overlap: "reject", Gap: "cash"}
	spec.Trial.Event = u.EventSpec{Trigger: "close", Direction: "up", Horizon: 1}
	runFixture(t, db, "events", spec, 1)
	if err := db.Create(&store.UniverseNote{RunID: 1, Author: "human", Kind: "假設", Body: "驗證兩檔共用資金帳戶"}).Error; err != nil {
		t.Fatal(err)
	}
	spec.Search.Axes = []u.Axis{{Path: "Plan.Allocation.Limit", Values: []json.RawMessage{[]byte("2"), []byte("1")}}}
	runFixture(t, db, "portfolio", spec, 2)
	runFixture(t, db, "method", methodSpec{Source: 2, Selection: "excess", Windows: []methodWindow{{"2023-01-03", "2023-01-05", "2023-01-06", "2023-01-10", "2023-01-11", "2023-01-13"}}}, 3)
	for i, k := range []string{"product", "replay"} {
		runFixture(t, db, k, map[string]int{"Run": 2, "Candidate": 0}, uint(i+4))
	}
	var pair []store.UniverseResult
	if e := db.Where("run_id in ?", []int{4, 5}).Order("run_id").Find(&pair).Error; e != nil || len(pair) != 2 || !bytes.Equal(pair[0].Detail, pair[1].Detail) || !bytes.Equal(pair[0].Summary, pair[1].Summary) {
		t.Fatal("replay mismatch", e)
	}
	var ledger []u.Ledger
	if e := json.Unmarshal(pair[0].Detail, &ledger); e != nil || len(ledger) != 3 || ledger[1].Held["AAPL"] <= 0 || ledger[1].Held["2330"] <= 0 {
		t.Fatal("expected joint holdings", e)
	}
	cash := 100000.0
	for _, day := range ledger {
		for _, fill := range day.Orders {
			cash -= fill.Change*fill.Price + fill.Fee
		}
		equity := cash
		for id, n := range day.Held {
			equity += n * day.Marks[id]
		}
		if cash < -1e-6 || math.Abs(cash-day.Cash) > 1e-6 || math.Abs(equity-day.Equity) > 1e-6 {
			t.Fatal("account mismatch", day.Day)
		}
	}
	t.Log("18 historical quotes; joint holdings; 3 disjoint windows; identical replay")
}
