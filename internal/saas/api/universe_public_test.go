package api

import (
	"encoding/json"
	"math"
	"os"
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
