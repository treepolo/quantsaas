package research

import (
	"fmt"
	"math"
	core "quantsaas/internal/researchcore"
	"strconv"
	"strings"
)

type Analysis struct {
	Groups      []Attribution `json:"groups"`
	Forward     []Validation  `json:"forward"`
	Holdout     *Validation   `json:"holdout,omitempty"`
	Unavailable int           `json:"unavailable"`
}
type Validation struct {
	Start    int64   `json:"start"`
	Cut      int64   `json:"cut"`
	End      int64   `json:"end"`
	Train    float64 `json:"train"`
	Test     float64 `json:"test"`
	Drawdown float64 `json:"drawdown"`
}
type Attribution struct {
	State        string    `json:"state"`
	View         string    `json:"view"`
	Exclusive    bool      `json:"exclusive"`
	Count        int       `json:"count"`
	Days         float64   `json:"days"`
	Returns      float64   `json:"returns"`
	Benchmark    float64   `json:"benchmark"`
	Excess       float64   `json:"excess"`
	Annual       *float64  `json:"annual"`
	FullAnnual   *float64  `json:"fullAnnual"`
	LogExcess    *float64  `json:"logExcess"`
	WinRate      float64   `json:"winRate"`
	MAE          float64   `json:"mae"`
	MFE          float64   `json:"mfe"`
	Contribution float64   `json:"contribution"`
	Distribution []float64 `json:"distribution,omitempty"`
}

func annualDifference(growth, bench, days float64) *float64 {
	if days <= 0 || growth < 0 || bench <= 0 {
		return nil
	}
	excess := math.Pow(growth, 365.25/days) - math.Pow(bench, 365.25/days)
	if math.IsNaN(excess) || math.IsInf(excess, 0) {
		return nil
	}
	return &excess
}

// Both folds share one boundary close but no return. Positions are carried;
// the candidate is fixed, never reselected using the following fold.
func validateFold(points []core.Point, start, cut, end int, initial float64) *Validation {
	if cut <= start || end <= cut {
		return nil
	}
	a, b, c := points[start], points[cut], points[end]
	if start == 0 {
		a.Equity = initial
	}
	if a.Equity <= 0 || b.Equity <= 0 {
		return nil
	}
	train := annualDifference(b.Equity/a.Equity, b.Benchmark/a.Benchmark, float64(b.Time-a.Time)/86400)
	test := annualDifference(c.Equity/b.Equity, c.Benchmark/b.Benchmark, float64(c.Time-b.Time)/86400)
	if train == nil || test == nil {
		return nil
	}
	peak, dd := b.Equity, 0.
	for _, x := range points[cut+1 : end+1] {
		peak = max(peak, x.Equity)
		dd = max(dd, 1-x.Equity/peak)
	}
	return &Validation{a.Time * 1000, b.Time * 1000, c.Time * 1000, *train, *test, dd}
}

type observedState struct {
	label     string
	exclusive bool
}

// Individual conditions may overlap. The last label is always the unique joint
// state, so only the latter is suitable for additive log attribution.
func observedAt(values [][]int8, i int) []observedState {
	if len(values) == 0 {
		return []observedState{{"全部", true}}
	}
	hits := []observedState{}
	joint := []string{}
	for j, v := range values {
		name := "狀態 " + strconv.Itoa(j+1)
		switch {
		case i < 0 || v[i] < 0:
			joint = append(joint, name+" 未知")
		case v[i] > 0:
			hits = append(hits, observedState{name, false})
			joint = append(joint, name)
		}
	}
	if len(joint) == 0 {
		joint = append(joint, "未命中")
	}
	label := strings.Join(joint, " ∩ ")
	if len(values) == 1 {
		return []observedState{{label, true}}
	}
	return append(hits, observedState{"組合 " + label, true})
}

type aggregate struct {
	Attribution
	growth, bench float64
}

func analyze(p core.Plan, bars []core.Bar, r core.Result, window, holdout int) (*Analysis, error) {
	return analyzeVersion(p, bars, r, window, holdout, false)
}
func analyzeVersion(p core.Plan, bars []core.Bar, r core.Result, window, holdout int, historical bool) (*Analysis, error) {
	pts := r.Points
	n := len(pts)
	if n < 2 || n > len(bars) || holdout < 0 {
		return nil, fmt.Errorf("歸因期間無效")
	}
	a := &Analysis{Groups: []Attribution{}, Forward: []Validation{}}
	initial := p.Initial
	if initial == 0 {
		initial = 100
	}
	last := n - 1 - holdout
	if last < 1 {
		return nil, fmt.Errorf("暖機後沒有可用的訓練期間")
	}
	if holdout > 0 {
		a.Holdout = validateFold(pts, 0, last, n-1, initial)
		if a.Holdout == nil {
			a.Unavailable++
		}
	}
	if window >= 2 {
		width := window - 1
		for cut := width; cut <= last-width; cut += width {
			if f := validateFold(pts, cut-width, cut, cut+width, initial); f != nil {
				a.Forward = append(a.Forward, *f)
			} else {
				a.Unavailable++
			}
		}
	}
	// No final holdout observations enter attribution or the forward folds.
	vals := make([][]int8, len(p.Observers))
	for j, c := range p.Observers {
		v, err := core.Observe(bars[:len(bars)-holdout], c)
		if err != nil {
			return nil, fmt.Errorf("觀察狀態 %d %w", j+1, err)
		}
		vals[j] = v
	}
	fullDays := float64(pts[last].Time-pts[0].Time) / 86400
	groups := map[string]*aggregate{}
	ordered := []*aggregate{}
	add := func(states []observedState, view string, start, end, base, days, mae, mfe float64) {
		if start <= 0 || base <= 0 {
			a.Unavailable++
			return
		}
		ratio := end / start
		for _, st := range states {
			key := view + st.label
			g := groups[key]
			if g == nil {
				g = &aggregate{Attribution: Attribution{State: st.label, View: view, Exclusive: st.exclusive}, growth: 1, bench: 1}
				groups[key] = g
				ordered = append(ordered, g)
			}
			g.Count++
			if ratio > 1 {
				g.WinRate++
			}
			g.growth *= ratio
			g.bench *= base
			g.Days += days
			g.Contribution += (end - start) / initial
			g.MAE = min(g.MAE, mae, ratio-1)
			g.MFE = max(g.MFE, mfe, ratio-1)
			if view != "segment" {
				g.Distribution = append(g.Distribution, ratio-1)
			}
		}
	}
	offset := len(bars) - n
	var open *core.Event
	var entry []observedState
	mae, mfe := 0., 0.
	event := 0
	var previous []observedState
	for i, x := range pts[:last+1] {
		if bars[offset+i].Time != x.Time {
			return nil, fmt.Errorf("歸因時間未對齊")
		}
		current := observedAt(vals, offset+i)
		if i > 0 {
			prev := pts[i-1]
			if i == 1 {
				prev.Equity = initial
			}
			add(previous, "segment", prev.Equity, x.Equity, x.Benchmark/prev.Benchmark, float64(x.Time-prev.Time)/86400, 0, 0)
		}
		for event < len(r.Events) && r.Events[event].Time == x.Time {
			e := &r.Events[event]
			event++
			if e.Reason == "settle" {
				continue
			}
			state := current
			if e.Reason != "liquidate" && (e.Reason != "signal" || p.Execution == "nextOpen") {
				state = previous
				if i == 0 {
					state = observedAt(vals, offset-1)
				}
			}
			if open == nil && (e.To > 0 || (!historical && e.To < 0)) && e.EquityBefore > 0 {
				open = e
				entry = state
				mae, mfe = 0, 0
			}
			if open != nil && e.To == 0 {
				days := float64(e.Time-open.Time) / 86400
				base := e.Benchmark / open.Benchmark
				if open.Benchmark > 0 && e.Benchmark > 0 {
					add(entry, "entry", open.EquityBefore, e.EquityAfter, base, days, mae, mfe)
					add(state, "exit", open.EquityBefore, e.EquityAfter, base, days, mae, mfe)
				} else {
					a.Unavailable++
				}
				open = nil
			}
		}
		if open != nil {
			change := x.Equity/open.EquityBefore - 1
			mae = min(mae, change)
			mfe = max(mfe, change)
		}
		previous = current
	}
	for _, g := range ordered {
		g.WinRate /= float64(g.Count)
		if math.IsInf(g.growth, 0) || math.IsInf(g.bench, 0) || math.IsNaN(g.growth) || math.IsNaN(g.bench) {
			a.Unavailable++
			continue
		}
		g.Returns = g.growth - 1
		g.Benchmark = g.bench - 1
		g.Excess = g.growth - g.bench
		g.Annual = annualDifference(g.growth, g.bench, g.Days)
		g.FullAnnual = annualDifference(g.growth, g.bench, fullDays)
		if g.Exclusive && g.growth > 0 && g.bench > 0 {
			diff := math.Log(g.growth) - math.Log(g.bench)
			g.LogExcess = &diff
		}
		a.Groups = append(a.Groups, g.Attribution)
	}
	return a, nil
}
