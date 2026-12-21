package legacy

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	c "quantsaas/internal/researchcore"
	old "quantsaas/internal/resonance"
	"testing"
)

func read(t *testing.T, root, name string, out any) {
	b, err := os.ReadFile(filepath.Join(root, name))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(b, out); err != nil {
		t.Fatal(err)
	}
}
func TestFrozenDaily(t *testing.T) {
	strict := os.Getenv("S6STRICT") == "1"
	root := os.Getenv("S6ROOT")
	if strict && root == "" {
		t.Fatal("S6ROOT missing")
	}
	if root == "" {
		t.Skip("requires independent local snapshot")
	}
	var data struct {
		Models []struct {
			ID        int
			Kind, Key string
			Params    old.Params
		}
		Series map[string]json.RawMessage
	}
	read(t, root, "input.json", &data)
	verified := 0
	seen := map[int]bool{}
	for _, m := range data.Models {
		if seen[m.ID] {
			t.Fatalf("duplicate %d", m.ID)
		}
		seen[m.ID] = true
		var rows []old.Bar
		if err := json.Unmarshal(data.Series[m.Key], &rows); err != nil {
			t.Fatal(err)
		}
		if m.Kind == "futures" {
			var f []old.FuturesBar
			if err := json.Unmarshal(data.Series[m.Key], &f); err != nil {
				t.Fatal(err)
			}
			rows = old.FuturesBarsToStdBars(f)
			m.Params.LongLeverage = 1
			m.Params.ShortLeverage = 1
			m.Params.AnnualDragPct = 0
			m.Params.DividendYieldPct = 0
		}
		p, err := Import(m.Params)
		if err != nil {
			t.Log("unconverted", m.ID, err)
			continue
		}
		encoded, err := json.Marshal(p)
		if err != nil {
			t.Fatal(err)
		}
		p = c.Plan{}
		if err = json.Unmarshal(encoded, &p); err != nil {
			t.Fatal(err)
		}
		verified++
		t.Run(fmt.Sprint(m.ID), func(t *testing.T) {
			var frozen []json.RawMessage
			read(t, root, fmt.Sprintf("trace-%d.json", m.ID), &frozen)
			var path []old.EquityPoint
			var trades []old.TradeRecord
			if err := json.Unmarshal(frozen[0], &path); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(frozen[1], &trades); err != nil {
				t.Fatal(err)
			}
			bars := make([]c.Bar, len(rows))
			for i, r := range rows {
				bars[i] = c.Bar{Time: r.TimeMs / 1000, Open: r.Open, High: r.High, Low: r.Low, Close: r.Close, Volume: r.Volume}
			}
			res, err := c.Run(p, bars)
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Points) != len(path) {
				t.Fatal(len(res.Points), len(path))
			}
			peak := 1.
			for i, v := range res.Points {
				want := path[i]
				mark := v.Equity
				if v.BeforeLiquidation > 0 {
					mark = v.BeforeLiquidation
				}
				peak = max(peak, mark)
				badWeight := math.Round(math.Abs(v.Exposure)*10000)/100 != want.WeightPct
				if p.Full != nil {
					badWeight = int(v.Exposure) != want.Position
				}
				if v.Time != want.TimeMs/1000 || math.Round(v.Equity*1e4)/1e4 != want.Equity || badWeight || math.Round((mark-peak)/peak*10000)/100 != want.DrawdownPct {
					t.Fatalf("bar %d got %+v want %+v", i, v, want)
				}
			}
			var entry int64
			count := 0
			for _, e := range res.Events {
				if e.From == 0 && e.To != 0 {
					entry = e.Time
				}
				if e.From != 0 && (e.To == 0 || e.Reason == "settle") {
					if count >= len(trades) || trades[count].EntryTimeMs/1000 != entry || trades[count].ExitTimeMs/1000 != e.Time {
						t.Fatalf("trade %d %v %v", count, entry, e.Time)
					}
					count++
				}
			}
			if count != len(trades) {
				t.Fatalf("trades %d want %d", count, len(trades))
			}
		})
	}
	if verified != len(data.Models) || strict && verified != 33 || verified == 0 {
		t.Fatal("incomplete replay", verified)
	}
	t.Logf("converted %d/%d", verified, len(data.Models))
}

// No historical record exercised the reversal-only configuration. Test both
// short policies against independent old calculations on an oscillating path.
func TestReversalOnly(t *testing.T) {
	var bars []c.Bar
	var rows []old.Bar
	for i := 0; i < 1500; i++ {
		x := float64(i)
		px := 100 + 14*math.Sin(x/5) + 4*math.Sin(x/2) + 10*math.Cos(x/14)
		o := px + math.Sin(x)
		b := c.Bar{Time: int64(900000000 + i*86400), Open: o, High: px + 1.5, Low: px - 1.5, Close: px, Volume: 10}
		bars = append(bars, b)
		rows = append(rows, old.Bar{TimeMs: b.Time * 1000, Open: o, High: b.High, Low: b.Low, Close: px, Volume: 10})
	}
	for _, short := range []bool{false, true} {
		raw := old.DefaultParams()
		raw.TradeMode = old.ModeLeftOnly
		raw.AllowShort = short
		raw.RegimeFilter = false
		raw.LeftMinScore = 1
		raw.RSIOversold = 40
		raw.RSIOverbought = 60
		raw.ExecutionMode = old.ExecNextOpen
		raw.TargetVolPct = 0
		raw.LongLeverage = 1
		raw.ShortLeverage = 1
		raw.StopLossPct = 10
		p, err := Import(raw)
		if err != nil {
			t.Fatal(err)
		}
		want, err := old.RunBacktest(rows, raw)
		if err != nil {
			t.Fatal(err)
		}
		got, err := c.Run(p, bars)
		if err != nil {
			t.Fatal(err)
		}
		if len(want.Trades) == 0 || len(want.Equity) != len(got.Points) {
			t.Fatal("no reference trades or point count differs")
		}
		for i, pt := range got.Points {
			ref := want.Equity[i]
			if math.Round(pt.Equity*1e4)/1e4 != ref.Equity || pt.NextTarget != float64(ref.NextTargetPos) || int(pt.Exposure) != ref.Position {
				t.Fatalf("short=%t bar %d got %+v want %+v", short, i, pt, ref)
			}
		}
		t.Logf("short=%t %d trades", short, len(want.Trades))
	}
}
