package structures

import (
	r "quantsaas/internal/saas/reversal"
	u "quantsaas/internal/universe/structure"
	"strings"
	"testing"
)

func TestLibraryGuard(t *testing.T) {
	sample := Sample{Symbol: "1234", Signal: Epoch, In: "2013-01-03", End: "2013-01-03", Out: "2013-01-04"}
	v := Result{ID: "demo", Stocks: r.Stocks, Setting: "原設定", Catch: Capture{Spans: 27992, Groups: 5714}, Best: []Sample{sample}}
	v.Total.Observations.Eligible = r.Quoted
	v.Years[0] = v.Total
	if !v.check("demo") {
		t.Fatal("example")
	}
	for _, day := range []string{"", "2012-12-31", "2013-02-29", "2017-12-30", "2018-01-02", "2021-01-01", "2031-01-01"} {
		v.Best[0].Out = day
		if v.check("demo") {
			t.Fatal(day)
		}
	}
	v.Best[0] = sample
	m := Digest{Coverage: Coverage{From: Epoch, To: End, Origin: Origin, Archive: Archive, Edition: Version, Stocks: r.Stocks, Quotes: r.Quoted, Spans: 27992, Groups: 5714, Rules: 1, Tests: 1}, Run: 2, Periods: 239, Rounds: 2, Directions: 1, Basis: Archive, Evidence: Origin}
	a := Library{Source: m, Rules: []Reference{{"demo", Archive}}}
	q := u.Rule{ID: "demo", Name: "demo", Family: "family", Idea: "idea", Prediction: "forecast", Falsifier: "disproof", Scope: "market", Parent: "origin", Enter: "0", Leave: "0", Horizon: 4}
	page := Sheet{Label: "batch", Notes: []Finding{{Title: "evidence"}}, Item: Item{Rule: q, Result: v}, Match: Timing{ID: "demo"}}
	if a.Check() != nil || a.ValidPage(0, &page) != nil || a.ValidPage(1, &page) == nil {
		t.Fatal("valid case")
	}
	page.Item.Rule.Enter = "future"
	if a.ValidPage(0, &page) == nil {
		t.Fatal("label in trading rule")
	}
	page.Item.Rule.Enter = "0"
	page.Match.Full = 1
	if a.ValidPage(0, &page) == nil {
		t.Fatal("wrong denominator")
	}
	a.Source.To = "2024-01-01"
	if a.Check() == nil {
		t.Fatal("test period")
	}
	for _, id := range []string{"", "unknown", "../x", strings.Repeat("0", 63), Archive} {
		if _, _, e := Open(id); e == nil {
			t.Fatal("accepted a missing digest")
		}
	}
}
