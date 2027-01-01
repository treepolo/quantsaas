//go:build stage4capacity

// Timing only. Run explicitly from the workspace root with the locally built
// test binary. There is no queue/write path, no ranking output and no search.
package main

import (
	"math/bits"
	r "quantsaas/internal/saas/reversal"
	s "quantsaas/internal/saas/structures"
	v "quantsaas/internal/universe"
	u "quantsaas/internal/universe/structure"
)

func timedInput() (*origin, *s.Library, *s.Article) {
	o := verified()
	var reply struct {
		Run struct {
			Kind, Status, Digest string
			Done, Total          int
		}
		Structure s.Digest
	}
	official("runs/3/summary", &reply)
	x := reply.Structure
	assert(reply.Run.Status == "completed" && reply.Run.Kind == "structure" && reply.Run.Done == 861 && reply.Run.Total == 861 && x.ArchiveID == "525e69d51cd26f91e4bc57f3ea3e76d90a03f6fdb5849a83d1750eaa53be8ff7", "unexpected #3")
	l, a, e := s.Open(x.ArchiveID)
	must(e)
	assert(l.Source == x && x.Rules == 860 && x.Tests == 171974 && o.idx.Valid() && x.From == s.Epoch && x.To == s.End, "timing input")
	return o, l, a
}

// Keep just the price and execution data. All references to the label fields
// in the input archive are excluded from the account workload.
type quote4 struct {
	open, high, low, close, upper, lower, split, div float64
	volume                                           int64
}

func (q quote4) price(id string) v.Price {
	return v.Price{Symbol: id, Market: "TW", Open: q.open, High: q.high, Low: q.low, Close: q.close,
		FX: 1, Tradable: true, Volume: q.volume, Upper: q.upper, Lower: q.lower, Split: q.split, Dividend: q.div}
}
func budget4(n int) v.Plan {
	// Small generic graph to cross-check the existing complete account path.
	return v.Plan{Capital: 1e6, Lot: 1, Execution: "open", Rates: map[string]v.Rates{"TW": {Buy: u.Commission, Sell: u.Commission, Tax: u.Tax}}, Slippage: u.Slip,
		Benchmark: "capacity", Gap: "reject", Overlap: "reject",
		Nodes: []v.Expr{{ID: "c", Op: "close"}, {ID: "o", Op: "open"}, {ID: "one", Op: "constant", Value: 1},
			{ID: "up", Op: "gt", Args: []string{"c", "o"}}, {ID: "down", Op: "lt", Args: []string{"c", "o"}},
			{ID: "order", Op: "return", Args: []string{"c"}, N: 20}},
		Routes:     []v.Route{{When: "one", Model: v.Model{Rule: "or", Missing: "skip", Engines: []v.Engine{{Entry: "and", Exit: "or", Factors: []v.Factor{{Entry: "up", Exit: "down"}}}}}}},
		Allocation: v.Allocation{Score: "order", Weight: "one", Exposure: "one", Limit: n, Compare: "eligible", Shortage: "redistribute", Schedule: "daily"}}
}

const (
	dates4 = r.Days - r.Warm
	words4 = (r.Stocks + 63) / 64
)

type day4 [words4]uint64
type mask4 [dates4]day4

func (m *mask4) add(d, j int) { m[d][j/64] |= 1 << (j % 64) }

// A is the entry event. B provides the exit and maximum signal age. Never
// combine completed trade masks: they already depend on the original exit.
type scratch4 struct {
	expires, goal mask4
	when          [r.Stocks]int
}

func (z *scratch4) combineMasks(present, on, can, off *mask4, horizon int) {
	clear(z.expires[:])
	var held, late day4
	for d := 0; d < dates4; d++ {
		expiry := d + horizon
		for w := 0; w < words4; w++ {
			quote := present[d][w]
			due := late[w] | z.expires[d][w]
			late[w] = due &^ quote
			buy := on[d][w] & can[d][w] &^ held[w]
			sell := held[w] & quote & (off[d][w] | due)
			// If the signal ended early, its old timer cannot close a later entry.
			for m := sell &^ due; m != 0; m &= m - 1 {
				k := bits.TrailingZeros64(m)
				if end := z.when[w*64+k]; end < dates4 {
					z.expires[end][w] &^= 1 << k
				}
			}
			for m := buy; m != 0; m &= m - 1 {
				z.when[w*64+bits.TrailingZeros64(m)] = expiry
			}
			if expiry < dates4 {
				z.expires[expiry][w] = buy
			}
			held[w] = held[w]&^sell | buy
			z.goal[d][w] = held[w] & quote
		}
	}
}
