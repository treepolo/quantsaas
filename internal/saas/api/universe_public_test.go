package api

import (
	"encoding/json"
	"os"
	feed "quantsaas/internal/saas/universefeed"
	u "quantsaas/internal/universe"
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
	for _, r := range []feed.Request{{Source: "finmind-us", Symbol: "AAPL"}, {Source: "finmind-tw", Symbol: "2330"}} {
		r.Date, r.End = spec.Start, spec.End
		time.Sleep(reserveFeed(r.Source))
		b, e := (feed.Client{}).Fetch(r, time.Now())
		if e != nil {
			t.Fatal(e)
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
}
