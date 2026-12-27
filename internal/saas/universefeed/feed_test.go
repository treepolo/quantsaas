package universefeed

import (
	"strings"
	"testing"
	"time"
)

func TestFreeDaily(t *testing.T) {
	for _, tc := range []struct{ day, utc string }{{"2025-07-01", "00:15"}, {"2025-12-01", "01:15"}} {
		tm, e := ReleaseTime(tc.day)
		if e != nil || tm.UTC().Format("15:04") != tc.utc {
			t.Fatal(tm, e)
		}
		if _, e = (Client{}).Fetch(Request{Source: "massive", Date: tc.day}, tm.Add(-time.Second)); e == nil || !strings.Contains(e.Error(), "時刻") {
			t.Fatal(e)
		}
	}
	req := Request{Source: "twse", Date: "2026-12-24"}
	raw := `[{"Date":"1151224","Code":"2330","OpeningPrice":"10","LowestPrice":"9","HighestPrice":"12","ClosingPrice":"11"},{"Date":"1151224","Code":"0000","OpeningPrice":"--"}]`
	b, e := Decode(req, strings.NewReader(raw), time.Unix(9, 0))
	if e != nil || len(b.Quotes) != 1 || len(b.Gaps) != 1 {
		t.Fatal(b, e)
	}
	a := Archive{Root: t.TempDir(), Owner: 7}
	hash, e := a.Save(req, b)
	if e != nil {
		t.Fatal(e)
	}
	m, e := a.Open(hash)
	if e != nil || len(m.Parts) != 1 {
		t.Fatal(m, e)
	}
	got, e := a.Read(m.Parts[0])
	if e != nil || len(got) != 1 || got[0] != b.Quotes[0] {
		t.Fatal(got, e)
	}
	a.Owner++
	if _, e = a.Open(hash); e == nil {
		t.Fatal("shared manifest")
	}
	req.Date = "2026-12-25"
	if _, e = Decode(req, strings.NewReader(raw), time.Now()); e == nil {
		t.Fatal("stale")
	}
}
func TestHistory(t *testing.T) {
	r := Request{Source: "finmind-us", Symbol: "AAPL", Date: "1990-01-02", End: "1991-01-02"}
	b, e := Decode(r, strings.NewReader(`{"status":200,"data":[{"stock_id":"AAPL","date":"1990-01-02","Open":5,"Low":4,"High":6,"Close":6},{"stock_id":"AAPL","date":"1991-01-02","Open":7,"Low":5,"High":8,"Close":6}]}`), time.Now())
	if e != nil || len(b.Quotes) != 2 || b.Quotes[0].Basis != "split-adjusted" {
		t.Fatal(e)
	}
	a := Archive{Root: t.TempDir(), Owner: 9}
	h, e := a.Save(r, b)
	if e != nil {
		t.Fatal(e)
	}
	m, e := a.Open(h)
	if e != nil || len(m.Parts) != 2 || m.Parts[0].Year != 1990 {
		t.Fatal(m, e)
	}
	b.Quotes[1].Close = 7
	newer, err := a.Save(r, b)
	if err != nil || newer == h {
		t.Fatal("missing revision", err)
	}
	updated, err := a.Open(newer)
	if err != nil || updated.Parts[0] != m.Parts[0] || updated.Parts[1].Hash == m.Parts[1].Hash {
		t.Fatal("incorrect reuse", err)
	}
	for hash, want := range map[string]float64{h: 6, newer: 7} {
		snapshot, err := a.Open(hash)
		if err != nil {
			t.Fatal(err)
		}
		prices, err := a.Read(snapshot.Parts[1])
		if err != nil || len(prices) != 1 || prices[0].Close != want {
			t.Fatal("lost snapshot", err)
		}
	}
	a.Owner++
	if _, err := a.Open(h); err == nil {
		t.Fatal("shared owner archive")
	}
}
