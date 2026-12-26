package researchcore

import (
	"fmt"
	"math"
)

// RunStudy uses the full input for indicator initialization. Only the eligible
// suffix enters the account and its unlevered benchmark. Run retains the
// original scoring convention for legacy bridges and archived studies.
func RunStudy(p Plan, bars []Bar) (Result, error) {
	if p.Warmup > 0 {
		if p.Warmup >= len(bars)-1 {
			return Result{}, fmt.Errorf("暖機後有效比較期間不足")
		}
		p.Start = max(p.Start, bars[p.Warmup].Time)
	}
	r, err := Run(p, bars)
	if err != nil {
		return Result{}, err
	}
	if p.Initial == 0 {
		p.Initial = 100
	}
	bars = bars[len(bars)-len(r.Points):]
	// Use observed underlying prices at open/close. Inferring them from
	// leveraged NAV would mix daily product drag into the benchmark.
	dividend := 0.
	if p.Product != nil && !p.PriceOnlyBenchmark {
		dividend = p.Product.Dividend
	}
	event := 0
	for i, b := range bars {
		bench := p.Initial
		if i > 0 {
			bench = p.Initial * b.Close / bars[0].Close * math.Pow(1+dividend/252, float64(i))
		}
		if !finite(bench) || bench <= 0 {
			return Result{}, fmt.Errorf("基準無法計分")
		}
		r.Points[i].Benchmark = bench
		for event < len(r.Events) && r.Events[event].Time == b.Time {
			x := &r.Events[event]
			event++
			switch x.Reason {
			case "signal", "liquidate", "settle":
				x.Benchmark = bench
				if x.Reason == "signal" && p.Execution == "nextOpen" && i > 0 {
					x.Benchmark = r.Points[i-1].Benchmark * b.Open / bars[i-1].Close
				}
			default:
				// Intraday protective fills already carry their underlying price ratio.
				x.Benchmark *= math.Pow(1+dividend/252, float64(max(0, i-1)))
			}
		}
	}
	return metrics(r, p.Initial)
}

// LeveragedHold buys the synthetic product at the first scoring close.
func LeveragedHold(p Plan, b []Bar) (float64, bool) {
	if len(b) < 2 || b[0].Time >= b[len(b)-1].Time {
		return 0, false
	}
	v := Product{Base: 100, Floor: .000001}
	if p.Product != nil {
		v = *p.Product
	}
	nav := v.Base
	for i := 1; i < len(b); i++ {
		_, _, _, nav = v.prices(nav, b[i], b[i-1].Close, p.Behavior.Leverage)
	}
	annual := math.Pow(nav/v.Base, 365.25*86400/float64(b[len(b)-1].Time-b[0].Time)) - 1
	return annual, finite(annual)
}
