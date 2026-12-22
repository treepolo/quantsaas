package researchcore

import (
	"fmt"
	"math"
	"slices"
)

// Sleeve binds a logic output to an independently sized daily-reset product.
type Sleeve struct {
	Model    int      `json:"model"`
	Engine   *int     `json:"engine,omitempty"`
	Weight   float64  `json:"weight"`
	Behavior Behavior `json:"behavior"`
}

// Ledger is one closing attribution row. Transfer is signed internal notional,
// CashFlow includes internal transfers, net external fills and fees.
type Ledger struct {
	Time      int64   `json:"time"`
	Sleeve    int     `json:"sleeve"`
	Units     float64 `json:"units"`
	Value     float64 `json:"value"`
	Transfer  float64 `json:"transfer"`
	Fee       float64 `json:"fee"`
	CashFlow  float64 `json:"cashFlow"`
	Cost      float64 `json:"cost"`
	Reference float64 `json:"reference"`
	Peak      float64 `json:"peak"`
	Since     int64   `json:"since"`
	Reason    string  `json:"reason"`
}

func signed(b Behavior) float64 {
	if b.Direction == "short" {
		return -b.Leverage
	}
	return b.Leverage
}
func controls(b Behavior) bool { return b.StopLoss+b.TakeProfit+b.Trailing > 0 }
func (p Plan) validateSleeves() error {
	if len(p.Sleeves) == 0 {
		if p.CapitalMode != "" || p.Reserve != 0 || p.Conflict != "" || p.Handoff != "" || p.HandoffBars != 0 || p.HandoffPower != 0 {
			return fmt.Errorf("分帳參數缺少行為群組")
		}
		return nil
	}
	if len(p.Sizing) > 0 || len(p.TermTargets) > 0 || p.Full != nil || p.Product != nil || p.Inverse != nil || p.Balance != nil || p.NegativeSignalsOnUnderlying || p.SeparateLegCosts || p.InverseLeverage != 0 || p.Behavior.Leverage != 1 || p.Behavior.Direction == "short" {
		return fmt.Errorf("分帳時僅各組行為可指定商品及倍數，禁止混用其他成交合約")
	}
	if !among(p.CapitalMode, "fixed", "dynamic") || !validShare(p.Reserve) || !among(p.Conflict, "", "independent", "net", "long", "short", "priority", "hold", "flat") {
		return fmt.Errorf("分帳資金配置不完整")
	}
	if !among(p.Handoff, "", "keep", "reset", "untilExit") || p.HandoffBars < 0 || p.HandoffPower < 0 || !finite(p.HandoffPower) || p.HandoffBars == 0 && p.HandoffPower != 0 || p.Handoff == "untilExit" && p.HandoffBars > 0 {
		return fmt.Errorf("交接設定衝突")
	}
	weights := make([]float64, len(p.Models))
	plus, minus := false, false
	for i, z := range p.Sleeves {
		if z.Model < 0 || z.Model >= len(p.Models) || !finite(z.Weight) || z.Weight < 0 {
			return fmt.Errorf("分帳 %d 模型或權重無效", i+1)
		}
		m := p.Models[z.Model]
		if z.Engine != nil && (*z.Engine < 0 || *z.Engine >= len(m.Engines) || !among(m.Mode, "", "or") || len(m.Veto)+len(m.Groups)+len(m.Terms) > 0) {
			return fmt.Errorf("直接綁定引擎須採 OR 且僅能指定一層權重")
		}
		for _, e := range m.Engines {
			if e.Scores != nil {
				return fmt.Errorf("分帳不支援依實際成交方向決策的計分模式")
			}
		}
		b := z.Behavior
		if !finite(b.Leverage) || b.Leverage <= 0 || !validShare(b.Allocation) || !among(b.Direction, "", "long", "short") || !validShare(b.StopLoss) || b.StopLoss == 1 || !validShare(b.Trailing) || b.Trailing == 1 || !finite(b.TakeProfit) || b.TakeProfit < 0 {
			return fmt.Errorf("分帳 %d 行為範圍錯誤", i+1)
		}
		if controls(b) && (b.Cooldown <= 0 || !among(b.Resume, "state", "event") || !among(b.Path, "optimistic", "conservative")) {
			return fmt.Errorf("分帳 %d 未指定冷卻、恢復或風控路徑", i+1)
		}
		if controls(b) && controls(p.Behavior) && p.Behavior.Path != b.Path {
			return fmt.Errorf("共同與個別風控路徑需一致")
		}
		if controls(p.Behavior) && signed(b) != signed(p.Sleeves[0].Behavior) {
			return fmt.Errorf("共同價格風控僅適用於相同商品，跨商品請使用共同倉位上限與個別風控")
		}
		weights[z.Model] += z.Weight
		if signed(b) > 0 {
			plus = true
		} else {
			minus = true
		}
	}
	if plus && minus && p.Conflict == "" {
		return fmt.Errorf("必須指定多空衝突處理")
	}
	for _, v := range weights {
		if v <= 0 || !finite(v) || p.CapitalMode == "fixed" && v > 1 {
			return fmt.Errorf("模型分帳權重無效")
		}
	}
	return nil
}

type pause struct {
	after        int
	active, last bool
}

func (v *pause) allows(b Behavior, i int, on bool) bool {
	fresh := on && !v.last
	v.last = on
	if v.active && i >= v.after && (b.Resume == "state" || fresh) {
		v.active = false
	}
	return !v.active
}

type portfolio struct {
	cash        float64
	groups      []pool
	positions   []piece
	prior, base []float64
	from        []float64
	step        int
	common      pause
}
type piece struct {
	lots   []lot
	pause  pause
	ledger Ledger
}
type lot struct {
	qty, cost, reference, peak float64
	since                      int64
}

func (z piece) units() float64 {
	total := 0.
	for _, a := range z.lots {
		total += a.qty
	}
	return total
}

type pool struct {
	lev, nav, previous, open, high, low float64
	owners                              []int
}

func setup(p Plan) portfolio {
	n := len(p.Sleeves)
	f := portfolio{cash: p.Initial, positions: make([]piece, n), prior: make([]float64, n), base: make([]float64, n)}
	for i, z := range p.Sleeves {
		lev := signed(z.Behavior)
		j := slices.IndexFunc(f.groups, func(g pool) bool { return g.lev == lev })
		if j < 0 {
			j = len(f.groups)
			f.groups = append(f.groups, pool{lev: lev, nav: 1, previous: 1, open: 1, high: 1, low: 1})
		}
		f.groups[j].owners = append(f.groups[j].owners, i)
	}
	return f
}
func (g *pool) advance(b Bar, prev float64) {
	g.previous = g.nav
	mark := func(x float64) float64 { return max(0, g.previous*(1+g.lev*(x/prev-1))) }
	g.open = mark(b.Open)
	h, l := mark(b.High), mark(b.Low)
	g.high, g.low = max(h, l), min(h, l)
	g.nav = mark(b.Close)
	if g.low == 0 {
		g.nav = 0
	}
}
func (g pool) price(open bool) float64 {
	if open {
		return g.open
	}
	return g.nav
}
func (f *portfolio) value(open bool) float64 {
	equity := f.cash
	for _, g := range f.groups {
		for _, j := range g.owners {
			equity += g.price(open) * f.positions[j].units()
		}
	}
	return equity
}
func sumValues(xs []float64) float64 {
	s := 0.
	for _, v := range xs {
		s += v
	}
	return s
}
func (f *portfolio) targets(p Plan, states []modelState, i int) ([]float64, error) {
	x := make([]float64, len(f.positions))
	weights := make([]float64, len(states))
	selected := 0.
	for _, st := range states {
		selected += st.selectedWeight
	}
	hold := selected == 0 && p.Gap == "hold"
	anyActive := false
	disabled := make([]bool, len(x))
	for j, z := range p.Sleeves {
		st := states[z.Model]
		level := st.allocation
		if z.Engine != nil {
			level = 0
			if st.engines[*z.Engine].active {
				level = 1
			}
		}
		active := level > 0
		anyActive = anyActive || active && st.selectedWeight > 0
		if !f.positions[j].pause.allows(z.Behavior, i, active) {
			disabled[j] = true
			continue
		}
		if hold {
			x[j] = f.prior[j]
			continue
		}
		if !active {
			continue
		}
		if st.selectedWeight == 0 {
			if p.Handoff == "untilExit" {
				x[j] = f.prior[j]
			}
			continue
		}
		weights[z.Model] += z.Weight
		x[j] = level
	}
	if !f.common.allows(p.Behavior, i, anyActive) {
		clear(x)
		return x, nil
	}
	if hold {
		return x, nil
	}
	retained := 0.
	for j, z := range p.Sleeves {
		if states[z.Model].selectedWeight == 0 {
			retained += x[j]
		}
	}
	budget := (1 - p.Reserve) * p.Behavior.Allocation
	for j, z := range p.Sleeves {
		st := states[z.Model]
		if x[j] == 0 || st.selectedWeight == 0 {
			continue
		}
		w := z.Weight
		if p.CapitalMode == "dynamic" {
			if weights[z.Model] == 0 {
				return nil, fmt.Errorf("有效行為群組權重全零")
			}
			w /= weights[z.Model]
		}
		x[j] *= max(0, budget-retained) * st.selectedWeight / selected * w * z.Behavior.Allocation
	}
	long, short := 0., 0.
	first := 0.
	for j, z := range p.Sleeves {
		if x[j] <= 0 {
			continue
		}
		d := signed(z.Behavior)
		if first == 0 {
			first = d
		}
		if d > 0 {
			long += x[j]
		} else {
			short += x[j]
		}
	}
	if long > 0 && short > 0 {
		for j, z := range p.Sleeves {
			d := signed(z.Behavior)
			switch p.Conflict {
			case "net":
				if d > 0 {
					x[j] *= max(0, long-short) / long
				} else {
					x[j] *= max(0, short-long) / short
				}
			case "long", "short", "priority", "flat":
				if p.Conflict == "flat" || p.Conflict == "long" && d < 0 || p.Conflict == "short" && d > 0 || p.Conflict == "priority" && d*first < 0 {
					x[j] = 0
				}
			case "hold":
				x[j] = f.prior[j]
			}
		}
	}
	if p.CommonCap != nil {
		if sum := sumValues(x); sum > *p.CommonCap {
			for j := range x {
				x[j] *= *p.CommonCap / sum
			}
		}
	}
	if p.HandoffBars > 1 {
		if !slices.Equal(f.base, x) {
			f.base = slices.Clone(x)
			f.from = nil
			if sumValues(f.prior) > 0 && sumValues(x) > 0 {
				eq := f.value(false)
				if eq > 0 {
					f.from = make([]float64, len(x))
					for _, g := range f.groups {
						for _, j := range g.owners {
							f.from[j] = f.positions[j].units() * g.nav / eq
						}
					}
				}
			}
			f.step = 0
		}
		if f.step < p.HandoffBars && f.from != nil {
			f.step++
			ratio := float64(f.step) / float64(p.HandoffBars)
			if p.HandoffPower > 0 {
				ratio = math.Pow(ratio, p.HandoffPower)
			}
			for j := range x {
				x[j] = f.from[j]*(1-ratio) + ratio*x[j]
			}
		}
	}
	if p.CommonCap != nil {
		budget = min(budget, *p.CommonCap)
	}
	if used := sumValues(x); used > budget {
		for j := range x {
			x[j] *= budget / used
		}
	}
	for j := range x {
		if disabled[j] {
			x[j] = 0
		}
	}
	return x, nil
}
