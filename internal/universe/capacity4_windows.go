//go:build stage4capacity

package universe

// Only compiled for the optional throughput test. This measures the cost of
// reusing the real fills after signals and targets are already available.
// It is NOT Book.Step: no expressions, per-symbol attribution, gap reports,
// deferred multi-market dispatch or per-day proof generation.
type Capacity4Ledger struct {
	b      *Book
	orders Ledger
}

func NewCapacity4Ledger(p Plan) (*Capacity4Ledger, error) {
	b, e := NewBook(p, false)
	if e != nil {
		return nil, e
	}
	return &Capacity4Ledger{b: b, orders: Ledger{Income: vector{}}}, nil
}

// rows is the sorted union of held and requested symbols with today's quote.
// targets is scratch space, replaced with only the surviving positions. The
// client supplies a fresh prior-close target each day (daily adjustment).
func (x *Capacity4Ledger) Day(rows []Price, targets map[string]float64) (float64, error) {
	b := x.b
	x.orders.Orders = x.orders.Orders[:0]
	clear(x.orders.Income)
	b.pending = targets
	if e := b.execute(rows, &x.orders); e != nil {
		return 0, e
	}
	b.cash += b.lateCash
	b.lateCash = 0
	clear(targets)
	for id, qty := range b.positions {
		if qty == 0 {
			delete(b.positions, id)
			delete(b.marks, id)
		} else {
			targets[id] = 0
		}
	}
	return b.value(), nil
}

// Capacity checks compare the actual balances, not a rounded return.
func (x *Capacity4Ledger) State() (cash, fees float64, trades int) {
	return x.b.cash, x.b.report.Fees, x.b.report.Trades
}
func (x *Capacity4Ledger) Units(id string) float64 { return x.b.positions[id] }
