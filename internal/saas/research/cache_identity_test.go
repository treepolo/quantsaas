package research

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	core "quantsaas/internal/researchcore"
	"quantsaas/internal/researchcore/legacy"
	old "quantsaas/internal/resonance"
)

func TestFrozenCacheSeparation(t *testing.T) {
	root := os.Getenv("S6ROOT")
	if root == "" {
		if os.Getenv("S6STRICT") == "1" {
			t.Fatal("missing isolated input")
		}
		t.Skip("requires frozen input")
	}
	var data struct {
		Models []struct {
			ID        int
			Kind, Key string
			Params    old.Params
		}
		Series map[string]json.RawMessage
	}
	raw, err := os.ReadFile(filepath.Join(root, "input.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(raw, &data); err != nil {
		t.Fatal(err)
	}
	_, _, db := sample(t)
	seen := map[int]bool{}
	for _, m := range data.Models {
		switch m.ID {
		case 21, 22, 28, 34:
		default:
			continue
		}
		var rows []old.Bar
		convert := legacy.Import
		if m.Kind == "futures" {
			var f []old.FuturesBar
			if err = json.Unmarshal(data.Series[m.Key], &f); err != nil {
				t.Fatal(err)
			}
			rows = old.FuturesBarsToStdBars(f)
			convert = legacy.ImportFutures
		} else if err = json.Unmarshal(data.Series[m.Key], &rows); err != nil {
			t.Fatal(err)
		}
		bars := map[string][]core.Bar{}
		for _, r := range rows {
			bars[m.Key] = append(bars[m.Key], core.Bar{Time: r.TimeMs / 1000, Open: r.Open, High: r.High, Low: r.Low, Close: r.Close, Volume: r.Volume})
		}
		study := func(params old.Params, mode string) *Study {
			p, e := convert(params)
			if e != nil {
				t.Fatal(e)
			}
			b, e := json.Marshal(p)
			if e != nil {
				t.Fatal(e)
			}
			q := Request{Kind: "strategy", Mode: mode, Instruments: []string{m.Key}}
			if e = json.Unmarshal(b, &q.Plan); e != nil {
				t.Fatal(e)
			}
			s, e := NewStudy(q, bars)
			if e != nil {
				t.Fatal(e)
			}
			return s
		}
		var original core.Result
		var digest string
		for _, mode := range []string{"research", "optimize", "backtest"} {
			s := study(m.Params, mode)
			report, e := s.Run(context.Background(), db, 1)
			if e != nil || len(report.Points) != 1 || report.Points[0].Error != "" {
				t.Fatal(m.ID, mode, e, report.Points)
			}
			detail, e := s.Detail(0)
			if e != nil {
				t.Fatal(m.ID, e)
			}
			result := detail.Results[0].Result
			if mode == "research" {
				original = result
				digest = s.ID
			} else if !reflect.DeepEqual(original, result) {
				t.Fatalf("path drift %d %s", m.ID, mode)
			}
			if result.Excess != report.Points[0].Excess || result.MaxDrawdown != report.Points[0].Drawdown {
				t.Fatal("summary drift")
			}
		}
		changed := m.Params
		changed.PanicVolCapPct += 10
		other := study(changed, "research")
		if other.ID == digest {
			t.Fatalf("threshold collision %d", m.ID)
		}
		other.Budget = -1
		before, e := other.Run(context.Background(), db, 1)
		if e != nil || before.Done != 0 {
			t.Fatal("false cache hit", m.ID, e)
		}
		next, e := other.Detail(0)
		if e != nil || reflect.DeepEqual(original.Points, next.Results[0].Result.Points) {
			t.Fatal("threshold ineffective", m.ID, e)
		}
		if m.Kind != "futures" {
			changed = m.Params
			changed.DividendYieldPct += .27
			if study(changed, "research").ID == digest {
				t.Fatal("dividend collision", m.ID)
			}
		}
		seen[m.ID] = true
	}
	if len(seen) != 4 {
		t.Fatal(seen)
	}
}
