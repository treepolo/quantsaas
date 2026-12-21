package researchcore

import (
	"fmt"
	"math"
	"slices"
)

type series struct {
	bars   []Bar
	values map[Input][]float64
}

func finite(x float64) bool            { return !math.IsNaN(x) && !math.IsInf(x, 0) }
func among(x string, a ...string) bool { return slices.Contains(a, x) }
func (x Input) check() error {
	if !finite(x.Scale) || !finite(x.Value) || x.Lag < 0 {
		return fmt.Errorf("無效輸入")
	}
	switch x.Kind {
	case "open", "high", "low", "close", "volume", "value", "ibs":
	case "box", "efficiency", "ema", "sma", "rsi", "roc", "atr", "volatility", "downside", "highest", "lowest":
		if x.Period < 1 {
			return fmt.Errorf("%s 週期必須大於零", x.Kind)
		}
	default:
		return fmt.Errorf("未知指標 %q", x.Kind)
	}
	return nil
}
func (s *series) get(x Input) []float64 {
	if v, ok := s.values[x]; ok {
		return v
	}
	n := x.Period
	p := float64(n)
	a := make([]float64, len(s.bars))
	s.values[x] = a
	var sum, down, up, ema, atr, squares, negative float64
	returns := make([]float64, len(a))
	for i, b := range s.bars {
		v := math.NaN()
		switch x.Kind {
		case "open":
			v = b.Open
		case "high":
			v = b.High
		case "low":
			v = b.Low
		case "close":
			v = b.Close
		case "value":
			v = x.Value
		case "volume":
			v = b.Volume
		case "ibs":
			v = .5
			if b.Low != b.High {
				v = (b.Close - b.Low) / (b.High - b.Low)
			}
		case "ema":
			if i == 0 {
				ema = b.Close
			} else {
				alpha := 2 / (p + 1)
				ema = alpha*b.Close + (1-alpha)*ema
			}
			if i >= n-1 {
				v = ema
			}
		case "sma":
			sum += b.Close
			if i >= n {
				sum -= s.bars[i-n].Close
			}
			if i >= n-1 {
				v = sum / p
			}
		case "roc":
			if i >= n {
				v = b.Close/s.bars[i-n].Close - 1
			}
		case "atr":
			tr := b.High - b.Low
			if i > 0 {
				prior := s.bars[i-1].Close
				tr = max(tr, math.Abs(b.High-prior), math.Abs(b.Low-prior))
			}
			atr += (tr - atr) / float64(min(i+1, n))
			if i >= n-1 {
				v = atr
			}
		case "box":
			if i >= n-1 {
				h, l := b.High, b.Low
				for _, t := range s.bars[i-n+1 : i] {
					h = max(h, t.High)
					l = min(l, t.Low)
				}
				v = .5
				if h-l > 1e-9 {
					v = (b.Close - l) / (h - l)
				}
			}
		case "efficiency":
			if i >= n {
				travel := 0.
				for j := i - n + 1; j <= i; j++ {
					travel += math.Abs(s.bars[j].Close - s.bars[j-1].Close)
				}
				v = 0
				if travel > 1e-9 {
					v = math.Abs(b.Close-s.bars[i-n].Close) / travel
				}
			}
		case "highest", "lowest":
			if i >= n-1 {
				v = b.High
				if x.Kind == "lowest" {
					v = b.Low
				}
				for _, r := range s.bars[i-n+1 : i] {
					if x.Kind == "lowest" {
						v = min(v, r.Low)
					} else {
						v = max(v, r.High)
					}
				}
			}
		case "rsi":
			if i > 0 {
				d := b.Close - s.bars[i-1].Close
				w := float64(min(i, n))
				up += (max(0, d) - up) / w
				down += (max(0, -d) - down) / w
			}
			if i >= n {
				v = 50
				if up+down > 0 {
					v = 100 * up / (up + down)
				}
			}
		case "volatility", "downside":
			if i > 0 {
				r := math.Log(b.Close / s.bars[i-1].Close)
				returns[i] = r
				old := 0.
				if i >= n {
					old = returns[i-n]
				}
				sum += r
				sum -= old
				squares += r * r
				squares -= old * old
				negative += min(0, r) * min(0, r)
				negative -= min(0, old) * min(0, old)
				if i >= n {
					v = math.Sqrt(max(0, squares/p-(sum/p)*(sum/p))) * (math.Sqrt(252) * 100)
					if x.Kind == "downside" {
						v = math.Sqrt(max(0, negative/p)) * (math.Sqrt(504) * 100)
					}
				}
			}
		}
		if x.Lag < len(a)-i {
			if x.Scale != 0 {
				v *= x.Scale
			}
			a[i+x.Lag] = v
		}
		if i < x.Lag {
			a[i] = math.NaN()
		}
	}
	return a
}

type truth int8

const (
	unknown truth = -1
	no      truth = 0
	yes     truth = 1
)

func (c Cond) check() error {
	if c.Consecutive < 0 {
		return fmt.Errorf("連續根數無效")
	}
	if c.All != nil || c.Any != nil {
		if c.All != nil && c.Any != nil || c.Op != "" || c.Left.Kind != "" || c.Right.Kind != "" || len(c.All)+len(c.Any) == 0 {
			return fmt.Errorf("條件組合不完整")
		}
		if len(c.Weights) > 0 {
			if len(c.Weights) != len(c.Any) || !finite(c.Threshold) || c.Threshold <= 0 {
				return fmt.Errorf("加權門檻錯誤")
			}
			sum := 0.
			for _, w := range c.Weights {
				if !finite(w) || w < 0 {
					return fmt.Errorf("權重錯誤")
				}
				sum += w
			}
			if sum < c.Threshold {
				return fmt.Errorf("權重不足")
			}
		} else if c.Threshold != 0 {
			return fmt.Errorf("缺少權重")
		}
		for _, group := range [][]Cond{c.All, c.Any} {
			for _, q := range group {
				if err := q.check(); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if len(c.Weights) > 0 || c.Threshold != 0 || !among(c.Op, ">", "<", ">=", "<=", "==", "!=", "crossUp", "crossDown") {
		return fmt.Errorf("條件運算子錯誤")
	}
	if err := c.Left.check(); err != nil {
		return err
	}
	return c.Right.check()
}
func (s *series) compile(c Cond) []truth {
	values := s.raw(c)
	if c.Consecutive > 1 {
		pass, possible := 0, 0
		for i, v := range values {
			if v == yes {
				pass++
			} else {
				pass = 0
			}
			if v != no {
				possible++
			} else {
				possible = 0
			}
			switch {
			case pass >= c.Consecutive:
				values[i] = yes
			case possible >= c.Consecutive || possible == i+1:
				values[i] = unknown
			default:
				values[i] = no
			}
		}
	}
	if c.First {
		prev := unknown
		for i, v := range values {
			if v == yes {
				if prev == yes {
					values[i] = no
				} else if prev == unknown {
					values[i] = unknown
				}
			}
			prev = v
		}
	}
	return values
}
func (s *series) raw(c Cond) []truth {
	out := make([]truth, len(s.bars))
	if len(c.All)+len(c.Any) > 0 {
		group := c.Any
		need := 1.
		if len(c.All) > 0 {
			group = c.All
			need = float64(len(group))
		}
		if len(c.Weights) > 0 {
			need = c.Threshold
		}
		low, high := make([]float64, len(out)), make([]float64, len(out))
		for j, q := range group {
			w := 1.
			if len(c.Weights) > 0 {
				w = c.Weights[j]
			}
			for i, t := range s.compile(q) {
				if t == yes {
					low[i] += w
				}
				if t != no {
					high[i] += w
				}
			}
		}
		for i := range out {
			if low[i] >= need {
				out[i] = yes
			} else if high[i] >= need {
				out[i] = unknown
			}
		}
		return out
	}
	a, b := s.get(c.Left), s.get(c.Right)
	for i, x := range a {
		y := b[i]
		if !finite(x) || !finite(y) || among(c.Op, "crossUp", "crossDown") && (i == 0 || !finite(a[i-1]) || !finite(b[i-1])) {
			out[i] = unknown
			continue
		}
		var ok bool
		switch c.Op {
		case ">":
			ok = x > y
		case "<":
			ok = x < y
		case ">=":
			ok = x >= y
		case "<=":
			ok = x <= y
		case "==":
			ok = x == y
		case "!=":
			ok = x != y
		case "crossUp":
			ok = x > y && a[i-1] <= b[i-1]
		case "crossDown":
			ok = x < y && a[i-1] >= b[i-1]
		}
		if ok {
			out[i] = yes
		}
	}
	return out
}

// Observe returns unknown (-1), false (0), true (1) without changing trading state.
func Observe(bars []Bar, c Cond) ([]int8, error) {
	if err := c.check(); err != nil {
		return nil, err
	}
	s := series{bars: bars, values: map[Input][]float64{}}
	out := make([]int8, len(bars))
	for i, t := range s.compile(c) {
		out[i] = int8(t)
	}
	return out, nil
}
