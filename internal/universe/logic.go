package universe

import (
	"errors"
	"fmt"
	"math"
	"sort"
)

type Factor struct{ Entry, Exit string }
type Engine struct {
	Factors     []Factor
	Entry, Exit string
	Scope       []string
	Weight      float64
}
type Model struct {
	Engines       []Engine
	Rule, Missing string
	Threshold     float64
}
type Route struct {
	When  string
	Model Model
}
type Allocation struct {
	Filter, Dynamic                string
	Fraction                       bool
	CorrelationDays                int
	Score, Weight, Exposure, Event string
	Compare, Shortage, Schedule    string
	Limit                          int
}
type Rates struct{ Buy, Sell, Tax float64 }
type Plan struct {
	Rates                   map[string]Rates
	TopN                    int
	FXCost                  float64
	Lots                    map[string]int
	Execution               string
	TotalReturn             bool
	Nodes                   []Expr
	Trade                   []string
	Routes                  []Route
	Overlap, Gap            string
	Allocation              Allocation
	Cost, Slippage, Capital float64
	Lot                     int
	Benchmark               string
}
type decision struct {
	warming  bool
	previous vector
	returns  map[string][]float64
	plan     Plan
	ev       *evaluator
	active   map[string]map[[2]int]bool
	eligible map[string]bool
	lastWeek string
}

func validatePlan(p Plan) (*decision, error) {
	ev, e := compile(p.Nodes)
	if e != nil {
		return nil, e
	}
	a := p.Allocation
	if a.CorrelationDays < 0 || a.CorrelationDays == 1 || a.Dynamic != "" && ev.memory[a.Dynamic] == nil || a.Filter != "" && ev.memory[a.Filter] == nil {
		return nil, errors.New("配置條件或相關期間無效")
	}
	if p.TopN < 0 {
		return nil, errors.New("歸因檔數不能為負")
	}
	if p.Execution != "" && p.Execution != "open" && p.Execution != "close" || p.FXCost < 0 || p.FXCost >= 1 {
		return nil, errors.New("換匯成本或成交時點無效")
	}
	for _, lot := range p.Lots {
		if lot < 0 {
			return nil, errors.New("交易單位不能為負")
		}
	}
	for market, r := range p.Rates {
		if market != "TW" && market != "US" || !finite(r.Buy+r.Sell+r.Tax) || r.Buy < 0 || r.Sell < 0 || r.Tax < 0 || r.Buy+p.FXCost >= 1 || r.Sell+r.Tax+p.FXCost >= 1 {
			return nil, errors.New("市場費率或賣出稅不合法")
		}
	}
	if p.Cost < 0 || p.Slippage < 0 || p.Cost >= 1 || p.Slippage >= 1 || p.Capital <= 0 || p.Lot < 0 || len(p.Routes) == 0 || a.Limit < 0 {
		return nil, errors.New("交易設定不完整")
	}
	if a.Compare != "all" && a.Compare != "eligible" || a.Shortage != "cash" && a.Shortage != "redistribute" {
		return nil, errors.New("未指定比較集合或候選不足分配方式")
	}
	switch a.Schedule {
	case "daily", "weekly", "entry", "exit":
	case "event":
		if ev.memory[a.Event] == nil {
			return nil, errors.New("缺少調整事件")
		}
	default:
		return nil, errors.New("無效調整時機")
	}
	if p.Gap != "cash" && p.Gap != "hold" && p.Gap != "reject" || p.Overlap != "first" && p.Overlap != "any" && p.Overlap != "all" && p.Overlap != "reject" {
		return nil, errors.New("未定義調度空窗或重疊")
	}
	for _, id := range []string{a.Score, a.Weight, a.Exposure} {
		if ev.memory[id] == nil {
			return nil, fmt.Errorf("缺少配置指標 %q", id)
		}
	}
	for _, route := range p.Routes {
		m := route.Model
		if len(m.Engines) == 0 || ev.memory[route.When] == nil {
			return nil, errors.New("需指定調度條件及引擎")
		}
		switch m.Rule {
		case "and", "or", "priority":
		case "vote", "weighted":
			if m.Threshold <= 0 || m.Threshold > 1 {
				return nil, errors.New("表決門檻無效")
			}
		default:
			return nil, errors.New("模型協作無效")
		}
		if m.Missing != "skip" && m.Missing != "false" && m.Missing != "reject" {
			return nil, errors.New("未指定資料不足規則")
		}
		for _, g := range m.Engines {
			if len(g.Factors) == 0 || g.Entry != "and" && g.Entry != "or" || g.Exit != "and" && g.Exit != "or" || m.Rule == "weighted" && g.Weight <= 0 {
				return nil, errors.New("引擎設定不完整")
			}
			for _, f := range g.Factors {
				if f.Entry == f.Exit || ev.memory[f.Entry] == nil || ev.memory[f.Exit] == nil {
					return nil, errors.New("因子進出場相同或未定義")
				}
			}
		}
	}
	return &decision{plan: p, ev: ev, eligible: map[string]bool{}, active: map[string]map[[2]int]bool{}}, nil
}
func combine(rule string, a, b bool) bool {
	if rule == "and" {
		return a && b
	}
	return a || b
}
func (d *decision) qualify(p Price, v map[string]vector) (bool, error) {
	id := p.Symbol
	if p.ObserveOnly || p.Settlement != nil || !in(d.plan.Trade, p) {
		return false, nil
	}
	if d.active[id] == nil {
		d.active[id] = map[[2]int]bool{}
	}
	var matches []bool
	for i, r := range d.plan.Routes {
		m := r.Model
		votes, total := 0., 0.
		for j, g := range m.Engines {
			if !in(g.Scope, p) {
				continue
			}
			enter, exit, ready := g.Entry == "and", g.Exit == "and", true
			for _, f := range g.Factors {
				x, xok := v[f.Entry][id]
				y, yok := v[f.Exit][id]
				if !xok || !yok {
					ready = false
					continue
				}
				if x != 0 && y != 0 {
					return false, fmt.Errorf("%s 因子進出場同時成立", id)
				}
				enter = combine(g.Entry, enter, x != 0)
				exit = combine(g.Exit, exit, y != 0)
			}
			key := [2]int{i, j}
			if !ready {
				if m.Missing == "reject" && !d.warming {
					return false, fmt.Errorf("%s 引擎資料不足", id)
				}
				if m.Missing == "skip" || d.warming {
					continue
				}
			} else {
				if enter && exit {
					return false, fmt.Errorf("%s 引擎進出場重疊", id)
				}
				if enter || exit {
					d.active[id][key] = enter
				}
			}
			if m.Rule == "priority" && total > 0 {
				continue
			}
			w := 1.
			if m.Rule == "weighted" {
				w = g.Weight
			}
			total += w
			if ready && d.active[id][key] {
				votes += w
			}
		}
		signal, known := v[r.When][id]
		if !known && m.Missing == "reject" && !d.warming {
			return false, errors.New("調度條件資料不足")
		}
		if !known || signal == 0 {
			continue
		}
		ok := votes > 0
		switch m.Rule {
		case "and":
			ok = total > 0 && votes == total
		case "weighted", "vote":
			ok = total > 0 && votes/total >= m.Threshold
		}
		matches = append(matches, ok)
	}
	if len(matches) == 0 {
		if d.warming {
			return d.eligible[id], nil
		}
		switch d.plan.Gap {
		case "reject":
			return false, errors.New("未涵蓋調度狀態")
		case "hold":
			return d.eligible[id], nil
		}
		return false, nil
	}
	if len(matches) > 1 && d.plan.Overlap == "reject" {
		return false, errors.New("調度重疊")
	}
	out := matches[0]
	for _, hit := range matches[1:] {
		switch d.plan.Overlap {
		case "all":
			out = out && hit
		case "any":
			out = out || hit
		}
	}
	return out, nil
}
func (d *decision) targets(f Frame, week string) (vector, bool, error) {
	v := d.ev.next(f)
	d.recordMoves()
	for id := range d.eligible {
		if _, ok := d.ev.quotes[id]; !ok {
			if _, missing := d.ev.absent[id]; missing {
				continue
			}
			delete(d.eligible, id)
			delete(d.active, id)
		}
	}
	a := d.plan.Allocation
	adjust := a.Schedule == "daily" || a.Schedule == "weekly" && d.lastWeek != week
	d.lastWeek = week
	for _, p := range f.Bars {
		ok, e := d.qualify(p, v)
		if e != nil {
			return nil, false, e
		}
		old := d.eligible[p.Symbol]
		if a.Schedule == "entry" && ok && !old || a.Schedule == "exit" && !ok && old || a.Schedule == "event" && v[a.Event][p.Symbol] != 0 {
			adjust = true
		}
		d.eligible[p.Symbol] = ok
	}
	list := []string{}
	for id := range v[a.Score] {
		if (a.Filter == "" || v[a.Filter][id] != 0) && (a.Compare == "all" || d.eligible[id]) {
			list = append(list, id)
		}
	}
	sort.Slice(list, func(i, j int) bool {
		x, y := v[a.Score][list[i]], v[a.Score][list[j]]
		return x > y || x == y && list[i] < list[j]
	})
	limit, err := a.limit(list, v)
	if err != nil {
		return nil, false, err
	}
	if len(list) > limit {
		list = list[:limit]
	}
	goal := vector{}
	budget, total := 0., 0.
	for _, id := range list {
		if !d.eligible[id] {
			continue
		}
		w, wok := v[a.Weight][id]
		x, xok := v[a.Exposure][id]
		if !wok || !xok {
			continue
		}
		if w < 0 || x < 0 || x > 1 || len(goal) > 0 && x != budget {
			return nil, false, errors.New("總投入比例不一致、越界或權重為負")
		}
		budget = x
		goal[id] = w
		total += w
	}
	if a.CorrelationDays > 0 {
		total = d.diversify(list, goal)
	}
	if total == 0 {
		return vector{}, adjust, nil
	}
	if a.Shortage == "cash" && len(goal) < limit {
		budget *= float64(len(goal)) / float64(limit)
	}
	for _, id := range list {
		if _, ok := goal[id]; ok {
			goal[id] = budget * goal[id] / total
			if !finite(goal[id]) || math.IsInf(total, 0) {
				return nil, false, errors.New("配置溢位")
			}
		}
	}
	return goal, adjust, nil
}
