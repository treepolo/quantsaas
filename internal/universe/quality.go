package universe

import (
	"errors"
	"sort"
)

func (p Plan) charge(x Price, buy bool) (float64, float64) {
	r, ok := p.Rates[x.Market]
	if !ok {
		return p.Cost, 0
	}
	if buy {
		return r.Buy, 0
	}
	return r.Sell + r.Tax, r.Tax
}

// Warm processes only information available before the evaluation period.
// No pre-period cash, positions, returns or fills enter the new account.
func (b *Book) Warm(f Frame) error {
	if b.report.Days > 0 {
		return errors.New("已開始計分")
	}
	if err := validFrame(f, b.warmLast); err != nil {
		return err
	}
	b.warmLast = f.Day
	if b.markets == nil {
		b.markets = map[string]string{}
	}
	if b.warmed == nil {
		b.warmed = map[string]int{}
	}
	var ready int64
	for _, x := range f.Bars {
		b.warmed[x.Symbol]++
		b.markets[x.Symbol] = x.Market
		ready = max(ready, x.KnownMS)
	}
	b.deferred = nil
	b.d.warming = true
	target, _, err := b.signal(f, ready)
	b.d.warming = false
	if err != nil {
		return err
	}
	b.deferred = []decisionOrder{{ready, cloneVector(target)}}
	b.report.WarmDays++
	return nil
}

type Gap struct {
	Symbol, First, Last string
	Held                bool
}

func (b *Book) Markets(ms map[string]bool) { b.d.ev.markets = ms }
func (b *Book) checkGaps(f Frame) {
	seen, open := map[string]bool{}, map[string]bool{}
	for _, p := range f.Bars {
		seen[p.Symbol] = true
		open[p.Market] = true
		delete(b.gaps, p.Symbol)
	}
	if b.gaps == nil {
		b.gaps = map[string]int{}
	}
	var ids []string
	for id, m := range b.markets {
		if seen[id] {
			continue
		}
		if i, ok := b.gaps[id]; ok {
			b.report.Gaps[i].Last = f.Day
			continue
		}
		q, known := b.d.ev.quotes[id]
		if !known || !open[m] && !b.d.ev.markets[m] && (q.Last == "" || q.Last >= f.Day) {
			continue
		}
		if q.Last != "" && q.Last < f.Day && b.positions[id] == 0 {
			continue
		}
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		delete(b.pending, id)
		for _, o := range b.deferred {
			delete(o.weights, id)
		}
		b.gaps[id] = len(b.report.Gaps)
		b.report.Gaps = append(b.report.Gaps, Gap{id, f.Day, f.Day, b.positions[id] != 0})
	}
}
func (b *Book) warmCheck(f Frame) {
	depth := map[string]int{}
	for _, n := range b.d.ev.nodes {
		d := 1
		if n.Filter != "" {
			d = max(d, depth[n.Filter])
		}
		for _, a := range n.Args {
			d = max(d, depth[a])
		}
		if needsN(n.Op) {
			d += n.N - 1
		}
		switch n.Op {
		case "lag", "return", "slope", "change", "rsi", "cross":
			d++
		}
		depth[n.ID] = d
		b.report.RequiredBars = max(b.report.RequiredBars, d)
	}
	if b.d.plan.Allocation.CorrelationDays > 0 {
		b.report.RequiredBars = max(b.report.RequiredBars, b.d.plan.Allocation.CorrelationDays+1)
	}
	if b.report.RequiredBars > 1 {
		for _, x := range f.Bars {
			if b.warmed[x.Symbol] < b.report.RequiredBars {
				b.report.ColdStarts++
			}
		}
	}
}
