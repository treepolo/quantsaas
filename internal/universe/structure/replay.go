package structure

import (
	"math"
)

// Eligibility never sees fills or future data. Conflicts give priority to exits.
// Missing prices imply no decision. Age is measured since the signal, not since
// a successful fill. The horizon is a cap in market sessions.
type Signal struct{ Ready, Detect, Enter, Exit, Want, Conflict bool }

func Decisions(dates []int, start int, x Outputs, dst []Signal) {
	clear(dst)
	expiry := -1
	for j := start; j < len(dates); j++ {
		u, v := x.Enter[j], x.Leave[j]
		yes, no := u > 0, v > 0
		s := Signal{Ready: finite(u) && finite(v), Detect: yes, Conflict: yes && no}
		if expiry >= 0 {
			if no || dates[j] >= expiry {
				s.Exit = true
				expiry = -1
			}
		} else if s.Ready && yes && !no {
			expiry = dates[j] + x.Horizon
			s.Enter = true
		}
		s.Want = expiry >= 0
		dst[j] = s
	}
}

// Separate from the price frame. Volume and same-day high/low only govern fills.
type Session struct {
	T, Year                                                                                        int
	RawOpen, RawClose, AdjOpen, AdjClose, AdjLow, AdjHigh, Upper, Lower, Share, Dividend, Capacity float64
	BlockBuy, BlockSell, Uncertain                                                                 bool
}
type PriceMove struct {
	Quantity, Mark, Net, Cost float64
}

const (
	Commission = .001425
	Tax        = .003
	Slip       = .001
)

func (x Session) Fill(buy bool, qty float64) PriceMove {
	if qty <= 0 || x.Uncertain || x.RawOpen <= 0 || x.Capacity < 1 || (buy && x.BlockBuy) || (!buy && x.BlockSell) {
		return PriceMove{}
	}
	qty = min(qty, x.Capacity)
	change, rate := -Slip, Commission+Tax
	if buy {
		change, rate = Slip, Commission
	}
	px := x.RawOpen * (1 + change)
	if x.Upper > 0 {
		px = min(x.Upper, px)
	}
	if x.Lower > 0 {
		px = max(x.Lower, px)
	}
	net := px * (1 - rate)
	if buy {
		net = px * (1 + rate)
	}
	return PriceMove{qty, px, qty * net, qty * math.Abs(net-x.RawOpen)}
}

type PositionDay struct {
	Buy, Sell, Partial, Gap, Uncertain, Cancelled, Delayed, NoFill, Open bool
	// CumExposure is a sum of adjusted price moves for geometric capture, before costs.
	CumExposure               float64
	ExposureBars, BlockedBars int
}
type Trade struct {
	Signal, In, Out, Trigger                    int
	Buy, Exit, Income, Net, Cost, Adverse, Peak float64
	Partial, Gap, Uncertain                     bool
}
type Tail struct {
	Signal, In              int
	Mark, Value, Income     float64
	Holding, Pending, Stale bool
}

// Replay buys one initial share per active episode. Share distributions carry
// through splits. Decimal residuals can be extinguished on complete exit. A
// partial sale cannot re-enter unless a fresh signal generates a target.
func Replay(market []Session, start int, signals []Signal, days []PositionDay, trades []Trade) ([]Trade, Tail) {
	clear(days)
	trades = trades[:0]
	var a Trade
	shares, remaining, proceeds := 0., 0., 0.
	var area float64
	elapsed, flags := 0, 0
	pending, entry, exit := -1, -1, -1
	for j := start; j < len(market); j++ {
		v := market[j]
		s := signals[j]
		var d PositionDay
		adjacent := j > start && market[j-1].T+1 == v.T
		held := shares > 0
		if held {
			area += remaining * (v.AdjOpen - market[j-1].AdjClose)
			if !adjacent {
				a.Gap = true
				d.Gap = true
			}
			if v.Share > 0 {
				shares *= v.Share
			}
			a.Income += v.Dividend * shares
		}
		if !adjacent && j > start {
			if pending >= 0 {
				d.Cancelled = true
			}
			pending = -1
		}
		if adjacent {
			wanted := signals[j-1].Want
			if held && !wanted {
				if exit < 0 {
					exit = j - 1
				}
				if v.Uncertain {
					d.Uncertain = true
					a.Uncertain = true
				}
				move := v.Fill(false, shares)
				if move.Quantity > 0 {
					d.Sell = true
					remaining *= 1 - move.Quantity/shares
					shares -= move.Quantity
					a.Cost += move.Cost
					proceeds += move.Net
					if shares < 1e-10 {
						shares = 0
						remaining = 0
						a.Out = j
						a.Trigger = exit
						a.Exit = proceeds
						a.Net = (proceeds+a.Income)/a.Buy - 1
						a.Cost /= a.Buy
						trades = append(trades, a)
						d.Delayed = j > exit+1
						exit = -1
					} else {
						a.Partial = true
						d.Partial = true
					}
				} else {
					d.NoFill = true
				}
			} else if wanted && !held {
				if pending < 0 {
					pending = j - 1
				}
				if v.Uncertain {
					d.Uncertain = true
				}
				move := v.Fill(true, 1)
				if move.Quantity > 0 {
					shares, remaining, proceeds = 1, 1, 0
					a = Trade{In: j, Signal: entry, Buy: move.Net, Cost: move.Cost, Trigger: -1}
					d.Buy = true
					d.Delayed = j > entry+1
					pending = -1
				} else {
					d.NoFill = true
				}
			}
		}
		if shares > 0 {
			area += remaining * (v.AdjClose - v.AdjOpen)
			lo := (v.RawClose*v.AdjLow/v.AdjClose*shares+proceeds+a.Income)/a.Buy - 1
			hi := (v.RawClose*v.AdjHigh/v.AdjClose*shares+proceeds+a.Income)/a.Buy - 1
			// After an opening limit unpins the unknown intraday ordering makes these bounds only.
			a.Adverse = min(a.Adverse, lo)
			a.Peak = max(a.Peak, hi)
			d.Open = true
		}
		if held || d.Buy {
			elapsed++
		}
		if d.Uncertain || d.Gap {
			flags++
		}
		d.CumExposure = area
		d.ExposureBars = elapsed
		d.BlockedBars = flags
		if s.Enter {
			entry = j
			exit = -1
		}
		if s.Want && shares == 0 && pending < 0 {
			pending = j
		}
		if !s.Want && pending >= 0 {
			d.Cancelled = true
			pending = -1
		}
		days[j] = d
	}
	last := market[len(market)-1]
	tail := Tail{Holding: shares > 0, Pending: pending >= 0 || shares > 0 && !signals[len(market)-1].Want}
	if shares > 0 {
		tail.Signal = a.Signal
		tail.In = a.In
		tail.Mark = last.RawClose
		tail.Value = (shares*last.RawClose+proceeds+a.Income)/a.Buy - 1
		tail.Income = a.Income
	}
	return trades, tail
}
