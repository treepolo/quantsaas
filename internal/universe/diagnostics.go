package universe

import (
	"errors"
	"math"
	"sort"
)

type Reference struct{ Annual, Excess float64 }
type StockResult struct {
	Symbol, FirstEntry, LastExit, PeakDay                            string
	Profit, Return, MaxWeight, MeanUpWeight, Captured, EntryProgress float64
	HeldDays                                                         int
}
type Band struct {
	Count, Held      int
	Profit, Coverage float64
}
type Diagnostics struct {
	MinHoldings, MaxHoldings                                                                                                                  int
	MeanHoldings, MaxWeight, TopWeight, MeanHHI, MeanExposure, MeanCash, MeanHoldingDays, Unfilled, FXFees, Slippage, ResizeCost, ReplaceCost float64
	Winners, Losers                                                                                                                           []StockResult
	Groups                                                                                                                                    map[string]Band
	Stocks                                                                                                                                    []StockResult `json:",omitempty"`
}
type accountStock struct {
	StockResult
	cash, first, last, peak, entry, weight float64
	ups                                    int
	held                                   bool
}
type diagnostics struct {
	Diagnostics
	stocks       map[string]*accountStock
	starts, days int
}

func (b *Book) account(f Frame, eq float64, line *Ledger) error {
	if eq <= 0 || !finite(eq) {
		return errors.New("帳戶淨值無效")
	}
	m := &b.metrics
	if m.stocks == nil {
		m.stocks = map[string]*accountStock{}
	}
	for _, x := range f.Bars {
		id := x.Symbol
		if m.stocks[id] == nil {
			m.stocks[id] = &accountStock{StockResult: StockResult{Symbol: id}}
		}
		s := m.stocks[id]
		price := x.Close * b.scale[id]
		if s.first == 0 {
			s.first = price
		}
		if price > s.peak {
			s.peak = price
			s.PeakDay = f.Day
		}
		if s.last != 0 && price > s.last {
			s.ups++
			s.MeanUpWeight += s.weight
		}
		s.last = price
		s.cash += line.Income[id]
	}
	for _, o := range line.Orders {
		s := m.stocks[o.Symbol]
		s.cash -= o.Change*o.Price + o.Fee
		m.FXFees += o.FXFee
		m.Slippage += o.Slippage
		m.Unfilled += math.Abs(o.Remaining) * o.Price
		if s.held && b.positions[o.Symbol] > 0 {
			m.ResizeCost += o.Fee + o.Slippage
		} else {
			m.ReplaceCost += o.Fee + o.Slippage
		}
	}
	var weights []float64
	for id, n := range b.positions {
		s := m.stocks[id]
		s.weight = n * b.marks[id] / eq
		if n <= 0 {
			if s.held {
				s.LastExit = f.Day
			}
			s.held = false
			continue
		}
		if !s.held {
			m.starts++
			if s.FirstEntry == "" {
				s.FirstEntry = f.Day
				s.entry = s.last
			}
		}
		s.held = true
		m.days++
		s.HeldDays++
		s.MaxWeight = math.Max(s.MaxWeight, s.weight)
		weights = append(weights, s.weight)
	}
	sort.Sort(sort.Reverse(sort.Float64Slice(weights)))
	if b.report.Days == 1 || len(weights) < m.MinHoldings {
		m.MinHoldings = len(weights)
	}
	m.MaxHoldings = max(m.MaxHoldings, len(weights))
	m.MeanHoldings += float64(len(weights))
	m.MeanCash += b.cash / eq
	top := 0.
	for i, w := range weights {
		m.MeanHHI += w * w
		m.MaxWeight = math.Max(m.MaxWeight, w)
		if i < b.d.plan.TopN {
			top += w
		}
	}
	m.TopWeight = math.Max(m.TopWeight, top)
	return nil
}
func (b *Book) diagnostics() Diagnostics {
	m := b.metrics
	v := m.Diagnostics
	if b.report.Days == 0 {
		return v
	}
	days := float64(b.report.Days)
	v.MeanCash /= days
	v.MeanExposure = 1 - v.MeanCash
	v.MeanHHI /= days
	v.MeanHoldings /= days
	if m.starts > 0 {
		v.MeanHoldingDays = float64(m.days) / float64(m.starts)
	}
	v.Groups = map[string]Band{}
	var all []StockResult
	for id, s := range m.stocks {
		x := s.StockResult
		x.Profit = s.cash + b.positions[id]*b.marks[id]
		x.Return = s.last/s.first - 1
		if s.ups > 0 {
			x.MeanUpWeight /= float64(s.ups)
		}
		if s.peak > s.first && s.entry > 0 {
			x.EntryProgress = (s.entry - s.first) / (s.peak - s.first)
		}
		if x.HeldDays > 0 && x.Return > 0 {
			x.Captured = x.Profit / (b.d.plan.Capital * x.Return)
		}
		all = append(all, x)
	}
	sort.Slice(all, func(i, j int) bool {
		return all[i].Profit > all[j].Profit || all[i].Profit == all[j].Profit && all[i].Symbol < all[j].Symbol
	})
	for _, x := range all {
		k := "平盤"
		if x.Return < 0 {
			k = "下跌"
		} else if x.Return >= 1 {
			k = "翻倍以上"
		} else if x.Return > 0 {
			k = "上漲未翻倍"
		}
		g := v.Groups[k]
		g.Count++
		if x.HeldDays > 0 {
			g.Held++
		}
		g.Profit += x.Profit
		g.Coverage = float64(g.Held) / float64(g.Count)
		v.Groups[k] = g
		if len(v.Winners) < b.d.plan.TopN && x.Profit > 0 {
			v.Winners = append(v.Winners, x)
		}
	}
	for i := len(all) - 1; i >= 0 && len(v.Losers) < b.d.plan.TopN && all[i].Profit < 0; i-- {
		v.Losers = append(v.Losers, all[i])
	}
	if b.detail {
		v.Stocks = all
	}
	return v
}
