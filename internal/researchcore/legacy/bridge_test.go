package legacy

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	c "quantsaas/internal/researchcore"
	old "quantsaas/internal/resonance"
	"reflect"
	"testing"
)

// The micro contract and sizing below are a shared test fixture, not a claim
// about historical execution settings. The input already includes roll gaps.
func TestFrozenFuturesBridge(t *testing.T) {
	root := os.Getenv("S6ROOT")
	if root == "" {
		if os.Getenv("S6STRICT") == "1" {
			t.Fatal("S6ROOT required")
		}
		t.Skip("requires independent local snapshot")
	}
	var input struct {
		Models []struct {
			ID        int
			Kind, Key string
			Params    old.Params
		}
		Series map[string]json.RawMessage
	}
	read(t, root, "input.json", &input)
	var audit []struct{ ID, W int }
	read(t, root, "results.json", &audit)
	warm := map[int]int{}
	for _, r := range audit {
		warm[r.ID] = r.W
	}
	baseline, converted := 0, 0
	var missing []int
	for _, m := range input.Models {
		if m.Kind != "futures" {
			continue
		}
		t.Run(fmt.Sprint(m.ID), func(t *testing.T) {
			var fb []old.FuturesBar
			if err := json.Unmarshal(input.Series[m.Key], &fb); err != nil {
				t.Fatal(err)
			}
			rolls := 0
			for _, b := range fb {
				if b.Rolled {
					rolls++
				}
			}
			if rolls != 323 {
				t.Fatal("unexpected roll count", rolls)
			}
			var trace []json.RawMessage
			read(t, root, fmt.Sprintf("trace-%d.json", m.ID), &trace)
			if len(trace) != 5 {
				t.Fatal("missing trace")
			}
			var signal, returns []float64
			if err := json.Unmarshal(trace[3], &signal); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(trace[4], &returns); err != nil {
				t.Fatal(err)
			}
			raw, daily, w := old.ExtractFuturesConviction(fb, m.Params)
			if w != warm[m.ID] || len(raw) != len(fb) || !reflect.DeepEqual(raw, signal) || !reflect.DeepEqual(daily, returns) {
				t.Fatal("old bridge differs from frozen data")
			}
			spec := old.SpecMicroTX(1_000_000, old.FuturesExecNextDayOpen)
			sizing := old.FuturesSizingParams{VolLookback: 20, TargetVolPct: 40, MaxLongLev: 3, MaxShortLev: 2, ShortLevScale: 1, RebalDeadband: .15, MinConviction: .05}
			want, err := old.RunFuturesFromConviction(fb, spec, signal, sizing, w, true)
			if err != nil || len(want.Equity) == 0 {
				t.Fatal("fixture", err)
			}
			baseline++
			plan, err := ImportFutures(m.Params)
			if err != nil {
				missing = append(missing, m.ID)
				if os.Getenv("S6STRICT") == "1" {
					t.Fatalf("required conversion: %v", err)
				}
				t.Skipf("no conversion: %v", err)
			}
			// Contract execution uses its own warm-up, independent of signal initialization.
			bridgeWarmup := old.WarmupBars(m.Params)
			if bridgeWarmup != w {
				t.Fatalf("warmup %d want %d", bridgeWarmup, w)
			}
			bars := make([]c.Bar, len(fb))
			for i, r := range old.FuturesBarsToStdBars(fb) {
				bars[i] = c.Bar{Time: r.TimeMs / 1000, Open: r.Open, High: r.High, Low: r.Low, Close: r.Close, Volume: r.Volume}
			}
			result, err := c.Run(plan, bars)
			if err != nil || len(result.Points) != len(fb) {
				t.Fatal(len(result.Points), len(fb), err)
			}
			actual := make([]float64, len(fb))
			prev := 1.
			for i, pt := range result.Points {
				if pt.Time*1000 != fb[i].TimeMs {
					t.Fatal("misaligned", i)
				}
				if math.Abs(pt.NextTarget) > 1e-6 {
					actual[i] = math.Copysign(min(1, math.Abs(pt.NextTarget)), pt.NextTarget)
				}
				equity := math.Round(pt.Equity*1e4) / 1e4
				dailyReturn := 0.
				if equity > 0 {
					dailyReturn = equity/prev - 1
					prev = equity
				}
				if actual[i] != signal[i] || dailyReturn != returns[i] {
					t.Fatalf("bar %d signal %.17g want %.17g return %.17g want %.17g", i, actual[i], signal[i], dailyReturn, returns[i])
				}
			}
			got, err := old.RunFuturesFromConviction(fb, spec, actual, sizing, bridgeWarmup, true)
			if err != nil || !reflect.DeepEqual(got, want) {
				t.Fatal("contract replay differs", err)
			}
			converted++
			t.Logf("verified %d bars, %d contract trades", len(actual), len(got.Trades))
		})
	}
	if baseline != 11 {
		t.Errorf("expected 11 frozen futures records; found %d", baseline)
	}
	t.Logf("frozen bridges %d, converted and matched %d, missing %v", baseline, converted, missing)
}
