package researchcore

import (
	"fmt"
	"math"
)

// ScorePair describes two opposing weighted votes and optional event consumption.
// Reversal votes and trend votes may be enabled independently. They communicate
// through direction changes, never through simulated fills.
type ScorePair struct {
	Reversal    bool    `json:"reversal"`
	Trend       bool    `json:"trend"`
	Short       bool    `json:"short"`
	Filter      bool    `json:"filter"`
	Fast        int     `json:"fast"`
	Mid         int     `json:"mid"`
	Slow        int     `json:"slow"`
	RSIPeriod   int     `json:"rsiPeriod"`
	RSILow      float64 `json:"rsiLow"`
	RSIHigh     float64 `json:"rsiHigh"`
	MACDFast    int     `json:"macdFast"`
	MACDSlow    int     `json:"macdSlow"`
	Signal      int     `json:"signal"`
	Stochastic  int     `json:"stochastic"`
	KLow        float64 `json:"kLow"`
	KHigh       float64 `json:"kHigh"`
	Band        int     `json:"band"`
	Width       float64 `json:"width"`
	Bias        float64 `json:"bias"`
	Divergence  int     `json:"divergence"`
	MAWeight    int     `json:"maWeight"`
	RSIWeight   int     `json:"rsiWeight"`
	BandWeight  int     `json:"bandWeight"`
	KWeight     int     `json:"kWeight"`
	MACDWeight  int     `json:"macdWeight"`
	DivWeight   int     `json:"divWeight"`
	ReversalMin int     `json:"reversalMin"`
	TrendMin    int     `json:"trendMin"`
	Interval    int     `json:"interval"`
	Slope       string  `json:"slope"`
	Lag         int     `json:"lag"`
	Confirm     int     `json:"confirm"`
	Exit        string  `json:"exit"`
	Cover       string  `json:"cover"`
}
type votes struct{ buy, sell, up, down, exit, cover bool }

func (v votes) target(pos int, x ScorePair) int {
	if !x.Trend {
		if v.buy {
			return 1
		}
		if v.sell {
			if x.Short {
				return -1
			}
			return 0
		}
		return pos
	}
	if pos == 0 {
		if v.up && !v.down || v.buy && !v.sell && !v.down {
			return 1
		}
		if v.down && !v.up && x.Short {
			return -1
		}
	} else if pos > 0 {
		if v.sell || v.exit {
			return 0
		}
		if v.down && x.Exit == "fast_mid" {
			if x.Short {
				return -1
			}
			return 0
		}
	} else {
		if v.buy || v.cover {
			return 0
		}
		if v.up && x.Cover == "fast_mid" {
			return 1
		}
	}
	return pos
}
func (x ScorePair) check() error {
	if !x.Trend && !x.Reversal || min(x.Fast, x.Mid, x.Slow, x.RSIPeriod, x.MACDFast, x.MACDSlow, x.Signal, x.Stochastic, x.Band, x.Lag, x.Confirm, x.Divergence, x.ReversalMin, x.TrendMin) <= 0 || min(x.MAWeight, x.RSIWeight, x.BandWeight, x.KWeight, x.MACDWeight, x.DivWeight, x.Interval) < 0 {
		return fmt.Errorf("計分設定不完整")
	}
	for _, q := range []string{x.Exit, x.Cover} {
		if !among(q, "fast_mid", "fast_slow", "mid_slow", "close_slow") {
			return fmt.Errorf("退出條件無效")
		}
	}
	if !among(x.Slope, "none", "fast", "mid", "slow", "fast_slow") {
		return fmt.Errorf("斜率設定無效")
	}
	return nil
}

type sample struct{ fast, mid, slow, rsi, bias, center, upper, lower, dif, hist, k, d, j float64 }

func (x ScorePair) indicators(bars []Bar) []sample {
	points := make([]sample, len(bars))
	ema := func(period int, prev, value float64) float64 {
		alpha := 2 / (float64(period) + 1)
		return alpha*value + (1-alpha)*prev
	}
	f, m, s := bars[0].Close, bars[0].Close, bars[0].Close
	fast, slow := f, s
	k, d := 50., 50.
	var sum, sq, signal, gain, loss float64
	for i, b := range bars {
		if i > 0 {
			f = ema(x.Fast, f, b.Close)
			m = ema(x.Mid, m, b.Close)
			s = ema(x.Slow, s, b.Close)
			fast = ema(x.MACDFast, fast, b.Close)
			slow = ema(x.MACDSlow, slow, b.Close)
			delta := b.Close - bars[i-1].Close
			period := float64(x.RSIPeriod)
			if i <= x.RSIPeriod {
				gain += max(delta, 0)
				loss += max(-delta, 0)
				if i == x.RSIPeriod {
					gain /= period
					loss /= period
				}
			} else {
				gain = (gain*(period-1) + max(delta, 0)) / period
				loss = (loss*(period-1) + max(-delta, 0)) / period
			}
		}
		q := sample{fast: f, mid: m, slow: s, bias: (b.Close - s) / s * 100, dif: fast - slow, rsi: 50}
		signal = ema(x.Signal, signal, q.dif)
		q.hist = q.dif - signal
		if i >= x.RSIPeriod {
			if loss > 0 {
				q.rsi = 100 - 100/(1+gain/loss)
			} else if gain > 0 {
				q.rsi = 100
			}
		}
		sum += b.Close
		sq += b.Close * b.Close
		if i >= x.Band {
			prev := bars[i-x.Band].Close
			sum -= prev
			sq -= prev * prev
		}
		if i >= x.Band-1 {
			q.center = sum / float64(x.Band)
			radius := x.Width * math.Sqrt(max(0, sq/float64(x.Band)-q.center*q.center))
			q.lower = q.center - radius
			q.upper = q.center + radius
		}
		high, low := b.High, b.Low
		for _, r := range bars[max(0, i-x.Stochastic+1):i] {
			high = max(high, r.High)
			low = min(low, r.Low)
		}
		value := 50.
		if high > low {
			value = (b.Close - low) / (high - low) * 100
		}
		k = (2./3)*k + (1./3)*value
		d = (2./3)*d + (1./3)*k
		q.k = k
		q.d = d
		q.j = 3*k - 2*d
		points[i] = q
	}
	return points
}

type memory struct {
	rsi, band, bias, div, slope bool
	last                        int
}
type tally struct {
	fade, follow    int
	fresh, ok, exit bool
}

func (x ScorePair) score(bars []Bar, z []sample, i int, side float64, mem *memory) tally {
	q, y := z[i], z[i-1]
	b, prev := bars[i], bars[i-1]
	up := side > 0
	test := func(a, b float64) bool { return side*(a-b) > 0 }
	low := func(a, b float64) bool { return !test(a, b) }
	pick := func(a, b float64) float64 {
		if up {
			return a
		}
		return b
	}
	extreme := func(j int) float64 { return pick(bars[j].Low, bars[j].High) }
	if !test(50, q.rsi) {
		mem.rsi = false
	}
	if !test(q.center, b.Close) {
		mem.band = false
	}
	if !test(0, q.bias) {
		mem.bias = false
	}
	var v tally
	if x.Reversal {
		div := false
		if x.DivWeight > 0 && i >= x.Divergence && i-x.Divergence >= 2 {
			j := i - x.Divergence
			for k := j + 1; k <= i-3; k++ {
				if test(extreme(j), extreme(k)) {
					j = k
				}
			}
			div = test(extreme(j), extreme(i)) && (test(q.rsi, z[j].rsi+2*side) || test(q.dif, z[j].dif))
		}
		fresh := div && !mem.div
		mem.div = div
		oversold, touch := false, false
		for j := i; j >= max(i-4, 0); j-- {
			if j >= i-2 && low(z[j].rsi, pick(x.RSILow, x.RSIHigh)) {
				oversold = true
			}
			if low(extreme(j), pick(z[j].lower, z[j].upper)) {
				touch = true
			}
		}
		rsi := !mem.rsi && oversold && test(q.rsi, y.rsi)
		if (test(b.Close, prev.Close) || test(b.Close, b.Open)) && (rsi || x.RSIWeight == 0 || fresh) {
			if rsi {
				v.fade += x.RSIWeight
			}
			if !mem.band && touch && test(b.Close, pick(q.lower, q.upper)) {
				v.fade += x.BandWeight
			}
			if (low(y.k, pick(x.KLow+10, x.KHigh-10)) || low(y.j, pick(10, 90))) && low(y.k, y.d) && test(q.k, q.d) {
				v.fade += x.KWeight
			}
			if test(0, y.hist) && low(y.hist, z[i-2].hist) && test(q.hist, y.hist) || low(y.hist, 0) && test(q.hist, 0) && test(0, q.dif) {
				v.fade += x.MACDWeight
			}
			if !mem.bias && (low(y.bias, -side*x.Bias) || low(q.bias, -side*x.Bias)) && test(b.Close, prev.Close) {
				v.fade += x.MAWeight
			}
			if fresh {
				v.fade += x.DivWeight
			}
		}
	}
	if !x.Trend {
		return v
	}
	slope := true
	if i >= x.Lag {
		ago := z[i-x.Lag]
		switch x.Slope {
		case "fast":
			slope = test(q.fast, ago.fast)
		case "mid":
			slope = test(q.mid, ago.mid)
		case "slow":
			slope = test(q.slow, ago.slow)
		case "fast_slow":
			slope = test(q.fast, ago.fast) && test(q.slow, ago.slow)
		}
	}
	v.fresh = x.Slope != "none" && slope && !mem.slope
	mem.slope = slope
	v.ok = slope && (!x.Filter || test(b.Close, q.slow)) && (x.MAWeight == 0 || test(q.fast, q.mid) && test(b.Close, q.mid))
	add := func(w int, pass, flip bool) {
		if pass && w > 0 {
			v.follow += w
			v.fresh = v.fresh || flip
		}
	}
	add(x.MAWeight, test(q.fast, q.mid), low(y.fast, y.mid))
	add(x.BandWeight, test(b.Close, q.mid) && low(q.center, b.Close), low(prev.Close, y.mid) || test(y.center, prev.Close))
	add(x.MACDWeight, test(q.hist, 0), low(y.hist, 0))
	add(x.RSIWeight, test(q.rsi, 50+side*2), low(y.rsi, 50+side*2))
	add(x.KWeight, test(q.k, q.d) && test(q.k, 50), false)
	v.exit = i >= x.Confirm
	exit := x.Exit
	if !up {
		exit = x.Cover
	}
	for j := i; v.exit && j > i-x.Confirm; j-- {
		row := z[j]
		a, b := row.fast, row.mid
		switch exit {
		case "fast_slow":
			b = row.slow
		case "mid_slow":
			a, b = row.mid, row.slow
		case "close_slow":
			a, b = bars[j].Close, row.slow
		}
		v.exit = test(b, a)
	}
	return v
}
func (x ScorePair) compile(bars []Bar, warmup int) []votes {
	z := x.indicators(bars)
	out := make([]votes, len(z))
	buy, sell := memory{last: -1}, memory{last: -1}
	leg, trend := 0, 0
	for i := max(warmup, 2); i < len(bars); i++ {
		a, b := x.score(bars, z, i, 1, &buy), x.score(bars, z, i, -1, &sell)
		var v votes
		allowed := func(m memory) bool { return m.last < 0 || i-m.last > x.Interval }
		consume := func(m *memory) { m.rsi = true; m.band = true; m.bias = true; m.last = i }
		if a.fade >= x.ReversalMin && a.fade > b.fade && allowed(buy) && (!x.Filter || bars[i].Close > z[i].slow) {
			consume(&buy)
			v.buy = true
			leg = 1
			if trend < 0 {
				trend = 0
			}
		} else if b.fade >= x.ReversalMin && b.fade > a.fade && allowed(sell) && (leg == 1 || !x.Trend && x.Short) {
			consume(&sell)
			v.sell = true
			leg = 0
			if trend > 0 {
				trend = 0
			}
			if !x.Trend && x.Short {
				leg = -1
			}
		}
		if x.Trend {
			if leg == 1 && a.exit {
				v.exit = true
				leg = 0
				if trend == 1 {
					trend = 0
				}
			} else if leg == -1 && b.exit {
				v.cover = true
				leg = 0
				if trend == -1 {
					trend = 0
				}
			} else if leg == 0 {
				if a.ok && a.follow >= x.TrendMin && a.follow > b.follow && trend != 1 && (trend == 0 || a.fresh) {
					trend = 1
					leg = 1
					v.up = true
				} else if b.ok && b.follow >= x.TrendMin && b.follow > a.follow && trend != -1 && (trend == 0 || b.fresh) {
					trend = -1
					v.down = true
					if x.Short {
						leg = -1
					}
				}
			}
		}
		out[i] = v
	}
	return out
}
