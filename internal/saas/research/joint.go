package research

import (
	"fmt"
	"math"
	core "quantsaas/internal/researchcore"
	"sort"
)

// Nil inherits the candidate. In particular an explicit zero dividend overrides a product default.
type Market struct {
	Fee       *float64 `json:"fee,omitempty"`
	Slip      *float64 `json:"slip,omitempty"`
	Dividend  *float64 `json:"dividend,omitempty"`
	Drag      *float64 `json:"drag,omitempty"`
	Leverage  *float64 `json:"leverage,omitempty"`
	Benchmark string   `json:"benchmark,omitempty"`
}
type Joint struct {
	Cutoff  int64             `json:"cutoff,omitempty"`
	Period  string            `json:"period"`
	Markets map[string]Market `json:"markets,omitempty"`
	Weights []float64         `json:"weights,omitempty"`
	Warm    int               `json:"warm,omitempty"`
}
type Span struct {
	Start int64 `json:"start"`
	End   int64 `json:"end"`
	Train int   `json:"train"`
	Test  int   `json:"test"`
}

func selection(q Request, bars map[string][]core.Bar) (map[string][]core.Bar, error) {
	train := map[string][]core.Bar{}
	j := q.Joint
	if j != nil {
		if q.Holdout > 0 {
			return nil, fmt.Errorf("聯合研究請使用訓練截止日期")
		}
		if j.Period != "common" && j.Period != "full" || j.Cutoff < 0 || j.Warm < 0 {
			return nil, fmt.Errorf("請核對聯合期間及分界設定")
		}
		if len(j.Weights) > 0 {
			sum := 0.
			for _, w := range j.Weights {
				if w < 0 {
					return nil, fmt.Errorf("權重不可為負")
				}
				sum += w
			}
			if len(j.Weights) != 5 || sum <= 0 || math.IsInf(sum, 0) {
				return nil, fmt.Errorf("請設定五項權重，至少一項大於零")
			}
		}
		for key, m := range j.Markets {
			if _, ok := bars[key]; !ok {
				return nil, fmt.Errorf("找不到行情 %s", key)
			}
			if m.Benchmark != "" && m.Benchmark != "price" && m.Benchmark != "total" || m.Leverage != nil && *m.Leverage <= 0 {
				return nil, fmt.Errorf("%s 基準或槓桿無效", key)
			}
			for _, x := range []*float64{m.Fee, m.Slip, m.Dividend, m.Drag} {
				if x != nil && *x < 0 {
					return nil, fmt.Errorf("%s 成本或股息不可為負", key)
				}
			}
		}
	}
	for _, k := range q.Instruments {
		rows := bars[k]
		n := len(rows) - q.Holdout
		if j != nil && j.Cutoff > 0 {
			n = sort.Search(len(rows), func(i int) bool { return rows[i].Time*1000 > j.Cutoff })
			if len(rows)-n < 1 {
				return nil, fmt.Errorf("%s 分界後沒有測驗行情", k)
			}
		}
		if n < 3 || n > len(rows) {
			return nil, fmt.Errorf("%s 訓練行情不足", k)
		}
		train[k] = rows[:n:n]
	}
	return train, nil
}
func (s *Study) split(train map[string][]core.Bar, warm int) error {
	j := s.Joint
	warm = max(warm, j.Warm)
	var fields func(any)
	fields = func(x any) {
		switch v := x.(type) {
		case map[string]any:
			for k, z := range v {
				if k == "period" || k == "warmup" || k == "lag" {
					if a, ok := z.(float64); ok {
						warm = max(warm, int(a))
					}
				}
				fields(z)
			}
		case []any:
			for _, z := range v {
				fields(z)
			}
		}
	}
	fields(s.Plan)
	s.ResolvedWarm = warm
	lo, hi := s.Start, int64(math.MaxInt64)
	for _, k := range s.Instruments {
		b := train[k]
		if warm > len(b)-2 {
			return fmt.Errorf("%s 暖機後訓練行情不足", k)
		}
		lo = max(lo, b[warm].Time/86400*86400000)
		if j.Cutoff == 0 && s.Holdout == 0 {
			hi = min(hi, (b[len(b)-1].Time/86400+1)*86400000-1)
		}
	}
	s.Spans = map[string]Span{}
	for _, k := range s.Instruments {
		b := train[k]
		start := max(s.Start, b[warm].Time*1000)
		if j.Period == "common" {
			start = max(start, lo)
			b = b[:sort.Search(len(b), func(i int) bool { return b[i].Time*1000 > hi })]
		}
		first := sort.Search(len(b), func(i int) bool { return b[i].Time*1000 >= start })
		if len(b)-first < 2 {
			return fmt.Errorf("%s 指定期間不足兩根訓練行情", k)
		}
		s.Spans[k] = Span{b[first].Time * 1000, b[len(b)-1].Time * 1000, len(b) - first, len(s.Bars[k]) - len(train[k])}
		// Keep the original test boundary. A later close in another calendar is never reclassified as test data.
		s.Train[k] = b
	}
	return nil
}
func (s *Study) market(p core.Plan, k string) core.Plan {
	if s.Joint == nil {
		return p
	}
	p.Start = s.Spans[k].Start / 1000
	m := s.Joint.Markets[k]
	if m.Fee != nil {
		p.FeeRate = *m.Fee
	}
	if m.Slip != nil {
		p.Slippage = *m.Slip
	}
	if m.Leverage != nil {
		p.Behavior.Leverage = *m.Leverage
	}
	if m.Dividend != nil || m.Drag != nil || m.Leverage != nil {
		v := core.Product{Base: 100, Floor: 0.000001}
		if p.Product != nil {
			v = *p.Product
		}
		if m.Dividend != nil {
			v.Dividend = *m.Dividend
		}
		if m.Drag != nil {
			v.Drag = *m.Drag
		}
		p.Product = &v
	}
	if m.Benchmark != "" {
		p.PriceOnlyBenchmark = m.Benchmark == "price"
	}
	return p
}
func (s *Study) hold(k string) int {
	if s.Joint != nil {
		return s.Spans[k].Test
	}
	return s.Holdout
}
func (s *Study) trainingBars(k string) []core.Bar {
	if s.Train != nil {
		return s.Train[k]
	}
	return s.Bars[k][:len(s.Bars[k])-s.Holdout]
}

type Metrics struct {
	Mean      float64 `json:"mean"`
	Worst     float64 `json:"worst"`
	Deviation float64 `json:"deviation"`
	Risk      float64 `json:"risk"`
	Wins      float64 `json:"wins"`
	Score     float64 `json:"score"`
}

func jointMetrics(rows []Point, w []float64) *Metrics {
	if len(rows) == 0 {
		return nil
	}
	m := Metrics{Worst: rows[0].Excess}
	n := float64(len(rows))
	for _, p := range rows {
		if p.Error != "" {
			return nil
		}
		m.Mean += p.Excess / n
		m.Worst = min(m.Worst, p.Excess)
		m.Risk = max(m.Risk, p.Drawdown)
		if p.Excess > 0 {
			m.Wins++
		}
	}
	m.Wins /= n
	for _, p := range rows {
		m.Deviation = math.Hypot(m.Deviation, (p.Excess-m.Mean)/math.Sqrt(n))
	}
	m.Score = m.Mean
	if len(w) == 5 {
		total := w[0] + w[1] + w[2] + w[3] + w[4]
		m.Score = w[0]/total*m.Mean + w[1]/total*m.Worst - w[2]/total*m.Deviation - w[3]/total*m.Risk + w[4]/total*m.Wins
	}
	return &m
}

// Report the daily-reset buy-and-hold comparison separately. It never
// replaces the unlevered benchmark used by the search objective.
func (x *Point) benchmark(p core.Plan, b []core.Bar) {
	if len(p.Sleeves) != 0 || p.Behavior.Direction == "short" {
		return
	}
	first := sort.Search(len(b), func(i int) bool { return b[i].Time*1000 >= x.Start })
	if len(b)-first < 2 {
		return
	}
	annual, ok := core.LeveragedHold(p, b[first:])
	if ok {
		v := x.Annual - annual
		x.Leveraged = &v
	}
}
