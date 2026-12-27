package universefeed

import (
	"os"
	"testing"
	"time"
)

// Explicit opt-in, including a trading date to catch stale daily snapshots.
func TestPublicFeeds(t *testing.T) {
	day := os.Getenv("QUANT_UNIVERSE_SNAPSHOT")
	if day == "" {
		t.Skip("set QUANT_UNIVERSE_SNAPSHOT to a published trading date")
	}
	a := Archive{Root: t.TempDir(), Owner: 1}
	for _, r := range []Request{
		{Source: "twse", Date: day}, {Source: "tpex", Date: day},
		{Source: "finmind-us", Date: "2023-01-03", End: "2023-01-06", Symbol: "AAPL"},
		{Source: "finmind-tw", Date: "2023-01-03", End: "2023-01-06", Symbol: "2330"},
	} {
		t.Run(r.Source, func(t *testing.T) {
			b, e := (Client{}).Fetch(r, time.Now())
			if e != nil {
				t.Fatal(e)
			}
			id, e := a.Save(r, b)
			if e != nil {
				t.Fatal(e)
			}
			m, e := a.Open(id)
			if e != nil {
				t.Fatal(e)
			}
			total := 0
			for _, p := range m.Parts {
				rows, e := a.Read(p)
				if e != nil {
					t.Fatal(e)
				}
				total += len(rows)
			}
			if total != len(b.Quotes) || total == 0 {
				t.Fatal("筆數不符")
			}
			t.Logf("%s %d rows %d gaps", r.Source, total, len(b.Gaps))
		})
	}
}
func TestPublicDirectory(t *testing.T) {
	if os.Getenv("QUANT_UNIVERSE_SNAPSHOT") == "" {
		t.Skip("network disabled")
	}
	for _, s := range []string{"twse", "tpex", "nasdaq"} {
		d, e := DirectorySnapshot(s)
		if e != nil {
			t.Errorf("%s %v", s, e)
			continue
		}
		t.Logf("%s %d symbols %d unknown %s", s, len(d.Symbols), len(d.Unclassified), d.Date)
	}
}
