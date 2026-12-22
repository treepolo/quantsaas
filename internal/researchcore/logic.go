package researchcore

import (
	"fmt"
	"math"
)

// The intervals describe the current observation, including the strict edge of a crossing.
func bounds(c Cond) (Input, Input, float64, float64) {
	a, b := c.Left, c.Right
	v := 0.
	if b.Kind == "value" {
		v = b.Value
		if b.Scale != 0 {
			v *= b.Scale
		}
		b = Input{Kind: "value"}
	}
	low, high := math.Inf(-1), math.Inf(1)
	switch c.Op {
	case ">", "crossUp":
		low = math.Nextafter(v, high)
	case ">=":
		low = v
	case "<", "crossDown":
		high = math.Nextafter(v, low)
	case "<=":
		high = v
	case "==":
		low = v
		high = v
	}
	return a, b, low, high
}
func separated(a, b Cond) bool {
	if len(a.All) > 0 {
		for _, v := range a.All {
			if separated(v, b) {
				return true
			}
		}
		return false
	}
	if len(b.All) > 0 {
		return separated(b, a)
	}
	if len(a.Any) > 0 {
		possible := 0.
		for i, v := range a.Any {
			if !separated(v, b) {
				if len(a.Weights) == 0 {
					return false
				}
				possible += a.Weights[i]
			}
		}
		return len(a.Weights) == 0 || possible < a.Threshold
	}
	if len(b.Any) > 0 {
		return separated(b, a)
	}
	x, y, l, h := bounds(a)
	u, v, j, k := bounds(b)
	if x == v && y == u && x.Kind != "value" && y.Kind != "value" {
		j, k = -k, -j
		u, v = v, u
	}
	if x != u || y != v {
		return false
	}
	if a.Op == "!=" && b.Op == "==" || b.Op == "!=" && a.Op == "==" {
		return a.Right == b.Right
	}
	return h < j || k < l
}
func (e Engine) rules() (Cond, Cond) {
	var enter, exit Cond
	for _, f := range e.Factors {
		if e.EntryMode == "or" {
			enter.Any = append(enter.Any, f.Entry)
		} else {
			enter.All = append(enter.All, f.Entry)
		}
		if e.ExitMode == "or" {
			exit.Any = append(exit.Any, f.Exit)
		} else {
			exit.All = append(exit.All, f.Exit)
		}
	}
	return enter, exit
}
func Validate(p Plan) error {
	if err := p.validateSleeves(); err != nil {
		return err
	}
	if err := p.checkExecution(); err != nil {
		return err
	}
	b := p.Behavior
	for _, x := range []float64{p.Initial, p.FeeRate, p.Slippage, b.Leverage, b.Allocation, b.StopLoss, b.TakeProfit, b.Trailing} {
		if !finite(x) || x < 0 {
			return fmt.Errorf("環境或行為參數無效")
		}
	}
	if p.FeeRate >= 1 || p.Slippage >= 1 || b.Leverage == 0 || b.Allocation == 0 || b.Allocation > 1 || b.StopLoss >= 1 || b.Trailing >= 1 || !among(b.Direction, "", "long", "short") {
		return fmt.Errorf("費率、方向、倍數、倉位或風控超出有效範圍")
	}
	if b.StopLoss+b.Trailing+b.TakeProfit > 0 && (b.Cooldown < 1 || !among(b.Path, "optimistic", "conservative") || !among(b.Resume, "event", "state")) {
		return fmt.Errorf("風控需冷卻期、盤中路徑與恢復方式")
	}
	if !among(p.Execution, "", "close", "nextOpen") || !among(p.End, "", "mark", "liquidate", "settle") {
		return fmt.Errorf("無效成交或期末模式")
	}
	if len(p.Models) == 0 {
		return fmt.Errorf("模型不可為空")
	}
	if !among(p.Gap, "", "flat", "hold") || !among(p.Overlap, "", "first", "equal", "weighted") {
		return fmt.Errorf("無效調度方式")
	}
	if p.CommonCap != nil && !validShare(*p.CommonCap) {
		return fmt.Errorf("共同上限錯誤")
	}
	if len(p.Sizing) > 0 && len(p.Sizing) != len(p.Models) {
		return fmt.Errorf("行為群組與模型數量不符")
	}
	sum := 0.
	for i, m := range p.Models {
		if !finite(m.Weight) || m.Weight < 0 {
			return fmt.Errorf("模型權重錯誤")
		}
		sum += m.Weight
		if m.When != nil {
			if err := m.When.check(); err != nil {
				return err
			}
			if p.Gap == "" {
				return fmt.Errorf("請設定調度空窗")
			}
		}
		if len(p.Models) > 1 && p.Overlap == "" {
			return fmt.Errorf("請設定模型重疊處理")
		}
		if len(m.Engines) == 0 || !among(m.Mode, "net", "or", "and", "equal", "majority", "fixed", "dynamic") && !(len(m.Engines) == 1 && m.Mode == "") {
			return fmt.Errorf("模型 %d 引擎或協作模式未定義", i+1)
		}
		if len(p.Sizing) > 0 {
			if len(p.Sizing[i]) != len(m.Engines) || !among(m.Mode, "fixed", "dynamic", "equal") {
				return fmt.Errorf("個別行為需逐引擎配對及明確分配方式")
			}
			for _, v := range p.Sizing[i] {
				if !validShare(v.Allocation) || v.Cap != nil && !validShare(*v.Cap) {
					return fmt.Errorf("個別行為超出範圍")
				}
			}
		}
		w := 0.
		for j, e := range m.Engines {
			if !finite(e.Weight) || e.Weight < 0 {
				return fmt.Errorf("引擎權重錯誤")
			}
			w += e.Weight
			for _, n := range e.BlockedBy {
				if n >= j || n < 0 {
					return fmt.Errorf("阻擋資格需引用已完成引擎")
				}
			}
			if len(e.Transitions) > 0 {
				if e.Scores != nil || len(e.Factors) > 0 || e.EntryMode != "" || e.ExitMode != "" {
					return fmt.Errorf("事件轉移不得覆蓋因子規則")
				}
				for _, tr := range e.Transitions {
					if tr.From < 0 || tr.To < 0 || tr.MinBars < 0 || tr.Cooldown < 0 {
						return fmt.Errorf("事件參數無效")
					}
					if err := tr.When.check(); err != nil {
						return err
					}
					if tr.Reset != nil {
						if err := tr.Reset.check(); err != nil {
							return err
						}
					}
				}
				continue
			}
			if e.Scores != nil {
				if len(m.Engines) != 1 || len(p.Models) != 1 || len(e.Factors) > 0 || len(e.Transitions) > 0 || m.When != nil || p.Full == nil && p.Inverse == nil && !p.NegativeSignalsOnUnderlying {
					return fmt.Errorf("雙向計分需要單一引擎與方向帳戶")
				}
				if err := e.Scores.check(); err != nil {
					return err
				}
				continue
			}
			if len(e.Factors) == 0 || !among(e.EntryMode, "and", "or") && !(len(e.Factors) == 1 && e.EntryMode == "") || !among(e.ExitMode, "and", "or") && !(len(e.Factors) == 1 && e.ExitMode == "") {
				return fmt.Errorf("引擎 %d 因子或集合規則未定義", j+1)
			}
			for k, f := range e.Factors {
				if err := f.Entry.check(); err != nil {
					return err
				}
				if err := f.Exit.check(); err != nil {
					return err
				}
				if !separated(f.Entry, f.Exit) {
					return fmt.Errorf("模型 %d 引擎 %d 因子 %d 無法證明進出場互斥", i+1, j+1, k+1)
				}
			}
			a, b := e.rules()
			if !separated(a, b) {
				return fmt.Errorf("引擎 %d 進出場可能重疊", j+1)
			}
		}
		if m.Mode == "fixed" && (w > 1 || w == 0) || m.Mode == "dynamic" && w == 0 {
			return fmt.Errorf("引擎分配無效")
		}
	}
	if p.Overlap == "weighted" && sum == 0 {
		return fmt.Errorf("模型分配全零")
	}
	return nil
}

func validShare(v float64) bool { return finite(v) && v >= 0 && v <= 1 }

type trigger struct {
	when, reset []truth
	spent       bool
	last        int
}
type signals struct {
	votes          []votes
	steps          []trigger
	state, changed int
	enter, exit    []truth
	active         bool
}
type modelState struct {
	allocation, selectedWeight float64
	capVol                     []float64
	engines                    []signals
	when                       []truth
}

func (s *series) prepare(p Plan) []modelState {
	states := make([]modelState, len(p.Models))
	for i, m := range p.Models {
		if len(p.TermTargets) > 0 {
			states[i].capVol = append([]float64{}, s.get(Input{Kind: "volatility", Period: p.Balance.VolWindow})...)
			if p.Balance.OtherWindow > 0 {
				for j, v := range s.get(Input{Kind: "volatility", Period: p.Balance.OtherWindow}) {
					states[i].capVol[j] = max(v, states[i].capVol[j])
				}
			}
		}
		if m.When != nil {
			states[i].when = s.compile(*m.When)
		}
		for _, e := range m.Engines {
			row := signals{changed: p.Warmup}
			if e.Scores != nil {
				row.votes = e.Scores.compile(s.bars, p.Warmup)
			} else if len(e.Transitions) > 0 {
				for _, step := range e.Transitions {
					t := trigger{when: s.compile(step.When), last: -1}
					if step.Reset != nil {
						t.reset = s.compile(*step.Reset)
					}
					row.steps = append(row.steps, t)
				}
			} else {
				a, b := e.rules()
				row.enter = s.compile(a)
				row.exit = s.compile(b)
			}
			states[i].engines = append(states[i].engines, row)
		}
	}
	return states
}
func ready(states []modelState, i int) bool {
	for _, m := range states {
		if m.when != nil && m.when[i] == unknown {
			return false
		}
		for _, e := range m.engines {
			if e.votes != nil {
				continue
			}
			if len(e.steps) > 0 {
				for _, t := range e.steps {
					if t.when[i] == unknown || t.reset != nil && t.reset[i] == unknown {
						return false
					}
				}
				continue
			}
			if e.enter[i] == unknown || e.exit[i] == unknown {
				return false
			}
		}
	}
	return true
}
func decide(p Plan, states []modelState, i int, prev float64, t int64, r *Result) (float64, error) {
	total, weights := 0., 0.
	selected := 0
	for k, m := range p.Models {
		st := states[k]
		count := 0
		share, weighted, portion := 0., 0., 0.
		for j, e := range m.Engines {
			row := &st.engines[j]
			blocked := false
			for _, q := range e.BlockedBy {
				if st.engines[q].active {
					blocked = true
				}
			}
			if len(row.steps) > 0 {
				for h := range row.steps {
					v := &row.steps[h]
					if v.reset != nil && v.reset[i] == yes {
						v.spent = false
					}
				}
				for h, step := range e.Transitions {
					v := &row.steps[h]
					if step.From != row.state || v.spent || v.when[i] != yes || step.From == 0 && step.To != 0 && blocked || i-row.changed < step.MinBars || v.last >= 0 && i-v.last <= step.Cooldown {
						continue
					}
					v.spent = v.reset != nil
					v.last = i
					row.state = step.To
					row.changed = i
					row.active = row.state != 0
					if p.Trace {
						r.Changes = append(r.Changes, Change{t, k, j, h, step.From, step.To})
					}
					if !step.Continue {
						break
					}
				}
			} else {
				if row.enter[i] == yes && row.exit[i] == yes {
					return 0, fmt.Errorf("進出場衝突")
				}
				if row.exit[i] == yes {
					row.active = false
				} else if !row.active && row.enter[i] == yes && !blocked {
					row.active = true
				}
			}
			if row.active {
				count++
				a := 1.
				if len(p.Sizing) > 0 {
					z := p.Sizing[k][j]
					a = z.Allocation
					if z.Cap != nil {
						a = min(a, *z.Cap)
					}
				}
				share += e.Weight
				weighted += e.Weight * a
				portion += a
			}
		}
		enabled := !(st.when != nil && st.when[i] != yes || selected > 0 && p.Overlap == "first")
		allocation := 0.
		n := len(m.Engines)
		switch m.Mode {
		case "equal":
			allocation = portion / float64(n)
		case "fixed":
			allocation = weighted
		case "dynamic":
			if count > 0 {
				if share == 0 {
					return 0, fmt.Errorf("有效權重全零")
				}
				allocation = weighted / share
			}
		case "and":
			if count == n {
				allocation = 1
			}
		case "majority":
			if count*2 > n {
				allocation = 1
			}
		default:
			if count > 0 {
				allocation = 1
			}
		}
		if len(m.Groups) > 0 {
			active := 0
			for _, g := range m.Groups {
				for _, node := range g {
					if st.engines[node].active {
						active++
						break
					}
				}
			}
			allocation = float64(active) / float64(len(m.Groups))
		}
		if len(m.Terms) > 0 {
			allocation = 0
			for index, term := range m.Terms {
				e := st.engines[term.Engine]
				ok := e.active && (term.State == 0 || term.State == e.state)
				for _, j := range term.Require {
					ok = ok && st.engines[j].active
				}
				for _, j := range term.Exclude {
					ok = ok && !st.engines[j].active
				}
				if ok {
					share := term.Share
					if len(p.TermTargets) > 0 && p.TermTargets[k][index] > 0 {
						v := max(p.Balance.VolFloor, st.capVol[i])
						if !finite(v) || v <= 0 {
							return 0, fmt.Errorf("個別波動率未就緒")
						}
						lev := p.Behavior.Leverage
						if share < 0 {
							lev = p.InverseLeverage
						}
						share *= min(1, p.TermTargets[k][index]/(lev*v))
					}
					allocation += share
				}
			}
			allocation = min(1, max(-1, allocation))
		}
		veto := false
		for _, j := range m.Veto {
			if st.engines[j].active {
				veto = true
			}
		}
		for _, j := range m.Exempt {
			if st.engines[j].active {
				veto = false
			}
		}
		if veto {
			allocation = 0
		}
		states[k].allocation = allocation
		states[k].selectedWeight = 0
		if !enabled {
			continue
		}
		selected++
		w := 1.
		if p.Overlap == "weighted" {
			w = m.Weight
		}
		states[k].selectedWeight = w
		total += w * allocation
		weights += w
	}
	if selected == 0 {
		if p.Gap == "hold" {
			return prev, nil
		}
		return 0, nil
	}
	if weights == 0 {
		return 0, fmt.Errorf("模型分配全零")
	}
	goal := p.Behavior.Allocation * total / weights
	if p.CommonCap != nil {
		goal = min(goal, *p.CommonCap)
	}
	return goal, nil
}
