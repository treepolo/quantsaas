package universe

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"math"
	"sort"
	"time"
)

type Fill struct {
	Intraday                      bool
	Tax                           float64
	Symbol, Reason                string
	FXFee, Slippage, Requested    float64
	Change, Price, Fee, Remaining float64
}
type Ledger struct {
	Marks, Income, Pending vector
	Signals                map[string]vector
	Actions                map[string]Price
	Benchmark              float64
	Day                    string
	Cash, Equity, Drawdown float64
	Goal, Held             vector
	Eligible               []string
	Orders                 []Fill
	Adjust                 bool
}
type Report struct {
	WarmDays, RequiredBars, ColdStarts                          int
	Gaps                                                        []Gap `json:",omitempty"`
	LedgerDigest                                                string
	References                                                  map[string]Reference `json:",omitempty"`
	Stats                                                       Diagnostics
	First, Last, Benchmark                                      string
	Equity, Annual, Drawdown, Excess, Reference, Fees, Turnover float64
	Days, Trades                                                int
	Ledger                                                      []Ledger `json:",omitempty"`
}
type Book struct {
	lateCash                         float64
	warmLast                         string
	warmed                           map[string]int
	gaps                             map[string]int
	proof                            hash.Hash
	metrics                          diagnostics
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
	return &Book{proof: sha256.New(), d: d, scale: vector{}, cash: p.Capital, high: p.Capital, positions: vector{}, marks: vector{}, detail: detail, report: Report{Benchmark: p.Benchmark}}, nil
}
func (b *Book) value() float64 {
	ids := make([]string, 0, len(b.positions))
	for id := range b.positions {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	eq := b.cash + b.lateCash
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
	if f.Day <= b.warmLast {
		return errors.New("暖機與計分重疊")
	}
	if b.report.Days == 0 {
		b.warmCheck(f)
	}
	b.checkGaps(f)
	p := b.d.plan
	rows := append([]Price(nil), f.Bars...)
	sort.Slice(rows, func(i, j int) bool { return rows[i].Symbol < rows[j].Symbol })
	line := Ledger{Day: f.Day, Benchmark: benchmark}
	line.Income = vector{}
	if b.detail {
		line.Actions = map[string]Price{}
	}
	// Openings are separate cash events. An American sale cannot fund
	// an earlier Taiwan buy, nor can the US open mark a Taiwan order.
	sessions := map[string][]Price{}
	if b.markets == nil {
		b.markets = map[string]string{}
	}
	var ready int64
	for _, x := range rows {
		if x.Lot < 0 || x.Settlement != nil && (*x.Settlement < 0 || !finite(*x.Settlement)) {
			return errors.New("交易單位或清算價不合法")
		}
		if b.detail && (x.Settlement != nil || x.Split != 0 || x.Dividend != 0) {
			line.Actions[x.Symbol] = x
		}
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
						if _, missing := b.gaps[id]; missing {
							delete(order.weights, id)
							continue
						}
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
	b.cash += b.lateCash
	b.lateCash = 0
	target, adjust, e := b.signal(f, ready)
	if e != nil {
		return e
	}
	t, _ := time.Parse(time.DateOnly, f.Day)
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
	if e := b.account(f, eq, &line); e != nil {
		return e
	}
	// Same path for search and replay. Include unfilled orders and each daily account close.
	if err := json.NewEncoder(b.proof).Encode([]any{f.Day, eq, b.cash, benchmark, dd, line.Orders, target, adjust, line.Income, b.positions, b.pending}); err != nil {
		return err
	}
	b.report.LedgerDigest = fmt.Sprintf("%x", b.proof.Sum(nil))
	if b.detail {
		line.Pending = cloneVector(b.pending)
		line.Signals = map[string]vector{}
		for name, v := range b.d.ev.previous {
			line.Signals[name] = cloneVector(v)
		}
		line.Cash = b.cash
		line.Equity = eq
		line.Drawdown = dd
		line.Adjust = adjust
		line.Goal = target
		line.Held = cloneVector(b.positions)
		line.Marks = cloneVector(b.marks)
		for id, ok := range b.d.eligible {
			if _, missing := b.d.ev.absent[id]; ok && !missing {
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
func (b *Book) Result() Report { r := b.report; r.Stats = b.diagnostics(); return r }
func lotFor(p Plan, x Price) int {
	if x.Lot > 0 {
		return x.Lot
	}
	if n, exists := p.Lots[x.Market]; exists {
		return n
	}
	return p.Lot
}
func blocked(x Price, want float64) bool {
	return !x.Tradable || x.Settlement != nil || want > 0 && (x.NoBuy || x.ObserveOnly || x.Upper > 0 && x.Low >= x.Upper) || want < 0 && (x.NoSell || x.Lower > 0 && x.High <= x.Lower)
}
func (p Plan) blocked(x Price, want float64) bool {
	if p.Execution == "close" {
		x.Low = x.Close
		x.High = x.Close
	}
	return blocked(x, want)
}
func fxRate(p Plan, x Price) float64 {
	if x.Foreign {
		return p.FXCost
	}
	return 0
}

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
		if x.Dividend != 0 {
			line.Income[x.Symbol] = b.positions[x.Symbol] * x.Dividend * x.FX
		}
		if x.Settlement != nil {
			amount := b.positions[x.Symbol] * (*x.Settlement) * x.FX
			b.cash += amount
			b.positions[x.Symbol] = 0
			delete(b.pending, x.Symbol)
			line.Income[x.Symbol] += amount
		}
		b.marks[x.Symbol] = x.Open * x.FX
		if p.Execution == "close" {
			b.marks[x.Symbol] = x.Close * x.FX
		}
	}
	// Only yesterday's target is available at today's open. Never spend
	// theoretical proceeds of a blocked sale. Scale all buys together.
	if b.pending != nil {
		nav := b.value()
		delta, requested := vector{}, vector{}
		limited := map[string]bool{}
		need := 0.
		for _, x := range rows {
			id := x.Symbol
			if _, pending := b.pending[id]; !pending {
				continue
			}
			requested[id] = nav*b.pending[id]/b.marks[id] - b.positions[id]
			delta[id] = units(nav*b.pending[id]/b.marks[id], lotFor(p, x)) - b.positions[id]
			// One net order per symbol and session. validFrame rejects duplicates.
			capShares := units(float64(max(x.Volume, 0))/10, lotFor(p, x))
			if math.Abs(delta[id]) > capShares {
				limited[id] = true
				delta[id] = math.Copysign(capShares, delta[id])
			}
			if x.Tradable && !x.NoBuy && !x.ObserveOnly && x.Settlement == nil && delta[id] > 0 && (p.Execution != "close" || !p.blocked(x, delta[id])) {
				rate, _ := p.charge(x, true)
				need += delta[id] * b.marks[id] * (1 + p.Slippage) * (1 + rate + fxRate(p, x))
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
				if requested[id] == 0 || buy != (want > 0) {
					continue
				}
				dx := want
				if buy {
					dx = units(dx*scale, lotFor(p, x))
				}
				if p.blocked(x, want) {
					dx = 0
				}
				px := b.marks[id] * (1 + math.Copysign(p.Slippage, dx))
				intraday := p.Execution != "close" && (dx > 0 && x.Upper > 0 && x.Open >= x.Upper || dx < 0 && x.Lower > 0 && x.Open <= x.Lower)
				if x.Upper > 0 {
					px = math.Min(px, x.Upper*x.FX)
				}
				if x.Lower > 0 {
					px = math.Max(px, x.Lower*x.FX)
				}
				rate, tax := p.charge(x, buy)
				fx := math.Abs(dx) * px * fxRate(p, x)
				fee := math.Abs(dx)*px*rate + fx
				if dx != 0 {
					if intraday && dx < 0 {
						b.lateCash -= dx*px + fee
					} else {
						b.cash -= dx*px + fee
					}
					b.positions[id] += dx
					b.report.Fees += fee
					b.report.Trades++
					b.report.Turnover += math.Abs(dx) * px / nav
				}
				reason := ""
				if p.blocked(x, want) {
					reason = "交易受限"
				} else if limited[id] {
					reason = "每日成交量上限"
				} else if want != dx {
					reason = "可用資金或交易單位"
				} else if want != requested[id] {
					reason = "交易單位"
				}
				line.Orders = append(line.Orders, Fill{Intraday: intraday, Tax: math.Abs(dx) * px * tax, Symbol: id, Change: dx, Price: px, Fee: fee, FXFee: fx, Slippage: math.Abs(dx) * math.Abs(px-b.marks[id]), Requested: requested[id], Remaining: requested[id] - dx, Reason: reason})
			}
		}
		// Blocked or volume-limited targets are reconsidered at the next decision.
		for _, x := range rows {
			if !limited[x.Symbol] && (!p.blocked(x, delta[x.Symbol]) || delta[x.Symbol] == 0) {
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

func (b *Book) signal(f Frame, ready int64) (vector, bool, error) {
	signals := Frame{Day: f.Day, Bars: append([]Price(nil), f.Bars...)}
	for i, x := range signals.Bars {
		scale := x.SignalScale(b.scale[x.Symbol])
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
		return nil, false, e
	}
	if adjust || len(b.pending) > 0 {
		if !adjust {
			retry := vector{}
			for id := range b.pending {
				retry[id] = target[id]
			}
			b.deferred = append(b.deferred, decisionOrder{ready, retry})
		} else {
			w := cloneVector(target)
			for id := range b.markets {
				if _, missing := b.gaps[id]; missing {
					continue
				}
				if _, ok := w[id]; !ok {
					w[id] = 0
				}
			}
			b.deferred = append(b.deferred, decisionOrder{ready, w})
		}
	}
	kept := b.deferred[:0]
	for _, order := range b.deferred {
		if len(order.weights) > 0 {
			kept = append(kept, order)
		}
	}
	b.deferred = kept
	return target, adjust, nil
}
