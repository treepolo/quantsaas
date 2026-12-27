package universe

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"time"
)

type Fill struct {
	Symbol                        string
	Change, Price, Fee, Remaining float64
}
type Ledger struct {
	Marks, Income          vector
	Benchmark              float64
	Day                    string
	Cash, Equity, Drawdown float64
	Goal, Held             vector
	Eligible               []string
	Orders                 []Fill
	Adjust                 bool
}
type Report struct {
	First, Last, Benchmark                                      string
	Equity, Annual, Drawdown, Excess, Reference, Fees, Turnover float64
	Days, Trades                                                int
	Ledger                                                      []Ledger `json:",omitempty"`
}
type Book struct {
	deferred                         []decisionOrder
	markets                          map[string]string
	d                                *decision
	cash, high                       float64
	positions, marks, pending, scale vector
	firstBenchmark                   float64
	report                           Report
	detail                           bool
}
type decisionOrder struct {
	at      int64
	weights vector
}

func NewBook(p Plan, detail bool) (*Book, error) {
	d, e := validatePlan(p)
	if e != nil {
		return nil, e
	}
	return &Book{d: d, scale: vector{}, cash: p.Capital, high: p.Capital, positions: vector{}, marks: vector{}, detail: detail, report: Report{Benchmark: p.Benchmark}}, nil
}
func (b *Book) value() float64 {
	ids := make([]string, 0, len(b.positions))
	for id := range b.positions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	eq := b.cash
	for _, id := range ids {
		eq += b.positions[id] * b.marks[id]
	}
	return eq
}
func units(v float64, lot int) float64 {
	if lot == 0 {
		return v
	}
	return math.Floor(v/float64(lot)) * float64(lot)
}
func (b *Book) Step(f Frame, benchmark float64) error {
	if err := validFrame(f, b.report.Last); err != nil {
		return err
	}
	if benchmark <= 0 || !finite(benchmark) {
		return errors.New("缺少同期基準")
	}
	p := b.d.plan
	rows := append([]Price(nil), f.Bars...)
	sort.Slice(rows, func(i, j int) bool { return rows[i].Symbol < rows[j].Symbol })
	line := Ledger{Day: f.Day, Benchmark: benchmark}
	if b.detail {
		line.Income = vector{}
	}
	// Openings are separate cash events. An American sale cannot fund
	// an earlier Taiwan buy, nor can the US open mark a Taiwan order.
	sessions := map[string][]Price{}
	if b.markets == nil {
		b.markets = map[string]string{}
	}
	var ready int64
	for _, x := range rows {
		b.markets[x.Symbol] = x.Market
		ready = max(ready, x.KnownMS)
		if x.Market != "TW" && x.Market != "US" {
			return errors.New("未知交易市場")
		}
		sessions[x.Market] = append(sessions[x.Market], x)
	}
	for _, market := range []string{"TW", "US"} {
		if len(sessions[market]) > 0 {
			open := sessions[market][0].OpenMS
			for _, order := range b.deferred {
				if order.at != 0 && order.at >= open {
					continue
				}
				if b.pending == nil {
					b.pending = vector{}
				}
				for id, w := range order.weights {
					if b.markets[id] == market {
						b.pending[id] = w
						delete(order.weights, id)
					}
				}
			}
			if err := b.execute(sessions[market], &line); err != nil {
				return err
			}
		}
	}
	for _, x := range rows {
		b.marks[x.Symbol] = x.Close * x.FX
	}
	signals := Frame{Day: f.Day, Bars: append([]Price(nil), f.Bars...)}
	for i, x := range signals.Bars {
		scale := b.scale[x.Symbol]
		if scale == 0 {
			scale = 1
		}
		if x.Split > 0 {
			scale *= x.Split
		}
		if p.TotalReturn && x.Dividend > 0 {
			scale *= 1 + x.Dividend/x.Close
		}
		b.scale[x.Symbol] = scale
		x.Open *= scale
		x.Close *= scale
		x.Low *= scale
		x.High *= scale
		signals.Bars[i] = x
	}
	t, _ := time.Parse(time.DateOnly, f.Day)
	year, week := t.ISOWeek()
	target, adjust, e := b.d.targets(signals, fmt.Sprintf("%d/%d", year, week))
	if e != nil {
		return e
	}
	if adjust {
		w := cloneVector(target)
		for id := range b.markets {
			if _, ok := w[id]; !ok {
				w[id] = 0
			}
		}
		b.deferred = append(b.deferred, decisionOrder{ready, w})
	}
	kept := b.deferred[:0]
	for _, order := range b.deferred {
		if len(order.weights) > 0 {
			kept = append(kept, order)
		}
	}
	b.deferred = kept
	eq := b.value()
	b.high = math.Max(b.high, eq)
	if b.report.Days == 0 {
		b.report.First = f.Day
		b.firstBenchmark = benchmark
	}
	b.report.Days++
	b.report.Last = f.Day
	b.report.Equity = eq
	dd := eq/b.high - 1
	b.report.Drawdown = math.Min(b.report.Drawdown, dd)
	start, _ := time.Parse(time.DateOnly, b.report.First)
	if days := t.Sub(start).Hours() / 24; days > 0 {
		b.report.Annual = math.Pow(eq/p.Capital, 365.25/days) - 1
		b.report.Reference = math.Pow(benchmark/b.firstBenchmark, 365.25/days) - 1
		b.report.Excess = b.report.Annual - b.report.Reference
	}
	if b.detail {
		line.Cash = b.cash
		line.Equity = eq
		line.Drawdown = dd
		line.Adjust = adjust
		line.Goal = target
		line.Held = cloneVector(b.positions)
		line.Marks = cloneVector(b.marks)
		for id, ok := range b.d.eligible {
			if ok {
				line.Eligible = append(line.Eligible, id)
			}
		}
		sort.Strings(line.Eligible)
		b.report.Ledger = append(b.report.Ledger, line)
	}
	return nil
}
func cloneVector(v vector) vector {
	out := vector{}
	for k, x := range v {
		out[k] = x
	}
	return out
}
func (b *Book) Result() Report { return b.report }

func (b *Book) execute(rows []Price, line *Ledger) error {
	p := b.d.plan
	for _, x := range rows {
		if x.FX <= 0 || x.Split < 0 || x.Dividend < 0 {
			return errors.New("匯率或公司行動無效")
		}
		if x.Split > 0 {
			b.positions[x.Symbol] *= x.Split
		}
		b.cash += b.positions[x.Symbol] * x.Dividend * x.FX
		if b.detail && x.Dividend != 0 {
			line.Income[x.Symbol] = b.positions[x.Symbol] * x.Dividend * x.FX
		}
		b.marks[x.Symbol] = x.Open * x.FX
	}
	// Only yesterday's target is available at today's open. Never spend
	// theoretical proceeds of a blocked sale. Scale all buys together.
	if b.pending != nil {
		nav := b.value()
		delta := vector{}
		need := 0.
		for _, x := range rows {
			id := x.Symbol
			if _, pending := b.pending[id]; !pending {
				continue
			}
			delta[id] = units(nav*b.pending[id]/b.marks[id], p.Lot) - b.positions[id]
			if x.Tradable && delta[id] > 0 {
				need += delta[id] * b.marks[id] * (1 + p.Slippage) * (1 + p.Cost)
			}
		}
		for _, buy := range []bool{false, true} {
			scale := 1.
			if buy && need > b.cash {
				scale = math.Max(0, b.cash/need)
			}
			for _, x := range rows {
				id := x.Symbol
				want := delta[id]
				if want == 0 || buy != (want > 0) {
					continue
				}
				dx := want
				if buy {
					dx = units(dx*scale, p.Lot)
				}
				if !x.Tradable {
					dx = 0
				}
				px := b.marks[id] * (1 + math.Copysign(p.Slippage, dx))
				fee := math.Abs(dx) * px * p.Cost
				if dx != 0 {
					b.cash -= dx*px + fee
					b.positions[id] += dx
					b.report.Fees += fee
					b.report.Trades++
					b.report.Turnover += math.Abs(dx) * px / nav
				}
				if b.detail {
					line.Orders = append(line.Orders, Fill{id, dx, px, fee, want - dx})
				}
			}
		}
		// A cost- or lot-limited fill is final. Only a closed market or
		// non-tradable instrument keeps an outstanding target between reviews.
		for _, x := range rows {
			if x.Tradable || delta[x.Symbol] == 0 {
				delete(b.pending, x.Symbol)
			}
		}
		if len(b.pending) == 0 {
			b.pending = nil
		}
	}
	if b.cash < -1e-8*p.Capital {
		return errors.New("資金不足")
	}
	for _, x := range rows {
		b.marks[x.Symbol] = x.Close * x.FX
	}
	return nil
}
