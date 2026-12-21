package researchcore

import (
	"fmt"
	"math"
)

// Product specifies the contractual floor of a daily-reset instrument, with
// explicit trading-day carry and a first-open base. A nil product uses NAV zero.
type Product struct {
	Floor    float64 `json:"floor"`
	Base     float64 `json:"base"`
	Dividend float64 `json:"dividend"`
	Drag     float64 `json:"drag"`
}
type Balance struct {
	RiskInput       *Input  `json:"riskInput,omitempty"`
	FixedMultiplier float64 `json:"fixedMultiplier,omitempty"`
	VolFloor        float64 `json:"volFloor,omitempty"`
	OtherWindow     int     `json:"otherWindow,omitempty"`
	Reduce          *Cond   `json:"reduce,omitempty"`
	Factor          float64 `json:"factor,omitempty"`
	Deadband        float64 `json:"deadband"`
	VolWindow       int     `json:"volWindow"`
	VolTarget       float64 `json:"volTarget"`
	VolGate         float64 `json:"volGate"`
	MinCap          float64 `json:"minCap"`
}

func (p Plan) checkExecution() error {
	if p.Warmup < 0 {
		return fmt.Errorf("暖機根數小於零")
	}
	if v := p.Product; v != nil && (!finite(v.Base) || !finite(v.Floor) || v.Floor <= 0 || v.Base <= v.Floor || !finite(v.Dividend) || !finite(v.Drag) || v.Drag < 0 || v.Dividend < 0) {
		return fmt.Errorf("商品重設設定無效")
	}
	if b := p.Balance; b != nil && (!validShare(b.Deadband) || !validShare(b.MinCap) || !finite(b.VolTarget) || b.VolTarget < 0 || !finite(b.VolGate) || b.VolGate < 0 || b.VolTarget > 0 && b.VolWindow < 2) {
		return fmt.Errorf("再平衡設定錯誤")
	}
	if p.NegativeSignalsOnUnderlying && (p.Inverse != nil || p.Balance == nil || p.Execution != "nextOpen" || p.InverseLeverage != 1) {
		return fmt.Errorf("原商品承接反向訊號的設定不完整")
	}
	if p.Full != nil {
		if err := p.Full.validate(p); err != nil {
			return err
		}
	}
	if p.Inverse != nil {
		if p.Full == nil && p.Balance == nil || !finite(p.InverseLeverage) || p.InverseLeverage <= 0 || p.Inverse.Base <= p.Inverse.Floor || p.Inverse.Floor <= 0 || p.Full == nil && p.Execution != "nextOpen" || p.Behavior.Direction == "short" || p.Behavior.TakeProfit+p.Behavior.StopLoss+p.Behavior.Trailing > 0 {
			return fmt.Errorf("多空商品需定義倍數、次開再平衡與有效的價格下限，僅支援邏輯退出")
		}
	}
	if b := p.Balance; b != nil {
		if b.OtherWindow < 0 || b.VolFloor < 0 || !finite(b.VolFloor) {
			return fmt.Errorf("波動下限無效")
		}
		if b.Reduce != nil {
			if err := b.Reduce.check(); err != nil {
				return err
			}
			if !validShare(b.Factor) {
				return fmt.Errorf("調整係數無效")
			}
		}
	}
	if p.Balance != nil && p.Balance.RiskInput != nil {
		if err := p.Balance.RiskInput.check(); err != nil {
			return err
		}
	}
	if len(p.TermTargets) > 0 && (len(p.TermTargets) != len(p.Models) || p.Balance == nil || p.Balance.VolWindow < 2) {
		return fmt.Errorf("個別波動目標未設定")
	}
	for idx, m := range p.Models {
		if len(p.TermTargets) > 0 {
			if len(p.TermTargets[idx]) != len(m.Terms) {
				return fmt.Errorf("行為目標數量錯誤")
			}
			for _, v := range p.TermTargets[idx] {
				if !finite(v) || v < 0 {
					return fmt.Errorf("波動目標錯誤")
				}
			}
		}
		if len(m.Terms) > 0 && (len(m.Groups) > 0 || len(p.Sizing) > 0 || m.Mode != "net") {
			return fmt.Errorf("淨額分配不可重複設定群組")
		}
		if len(m.Terms) == 0 && m.Mode == "net" {
			return fmt.Errorf("淨額分配未設定")
		}
		for _, v := range m.Terms {
			if v.State < 0 || !finite(v.Share) || v.Share < 0 && p.Inverse == nil {
				return fmt.Errorf("未定義的多空份額")
			}
			for _, g := range [][]int{{v.Engine}, v.Exclude, v.Require} {
				for _, j := range g {
					if j < 0 || j >= len(m.Engines) {
						return fmt.Errorf("分配引用不存在")
					}
				}
			}
		}
		if len(m.Groups) > 0 && (len(p.Sizing) > 0 || m.Mode != "equal") {
			return fmt.Errorf("群組要求明確等權分配")
		}
		for _, g := range m.Groups {
			if len(g) == 0 {
				return fmt.Errorf("空白引擎群組")
			}
		}
		for _, g := range append([][]int{m.Veto, m.Exempt}, m.Groups...) {
			for _, j := range g {
				if j < 0 || j >= len(m.Engines) {
					return fmt.Errorf("引擎參照不存在")
				}
			}
		}
	}
	return nil
}
func (p Product) carry(lev float64) float64 { return lev*(p.Dividend/252) - p.Drag/252 }
func (p Product) start(b Bar, lev float64) float64 {
	return max(p.Floor, p.Base*(1+lev*(b.Close/b.Open-1)+p.carry(lev)))
}
func (p Product) prices(nav float64, b Bar, prev, lev float64) (float64, float64, float64, float64) {
	if nav <= p.Floor {
		return p.Floor, p.Floor, p.Floor, p.Floor
	}
	scale := func(price float64) float64 { return max(p.Floor, nav*(1+lev*(price/prev-1)+p.carry(lev))) }
	o := max(p.Floor, nav*(1+lev*(b.Open/prev-1)))
	c := scale(b.Close)
	h, l := scale(b.High), scale(b.Low)
	if o <= p.Floor {
		c = p.Floor
	}
	return o, max(o, c, h, l), min(o, c, h, l), c
}

// Rebalance using turnover calculated before costs and weights applied to net equity.
func (a *book) rebalance(r *Result, p Plan, t int64, price, target float64, reason string) {
	if price <= 0 {
		return
	}
	before := a.value(price)
	if before <= 0 {
		return
	}
	old := a.exposure(price)
	if old == target || old > 0 && target > 0 && math.Abs(target-old) < p.Balance.Deadband {
		return
	}
	fee := math.Abs(before*target-a.units*price) * (p.FeeRate + p.Slippage)
	net := max(0, before-fee)
	qty := net * target / price
	if qty > a.units {
		a.basis = (a.basis*a.units + price*(qty-a.units)) / qty
		a.peak = max(a.peak, price)
	}
	a.units = qty
	a.cash = net * (1 - target)
	a.target = target
	if qty == 0 {
		a.basis = 0
		a.peak = 0
	}
	r.Events = append(r.Events, Event{before, net, a.benchmark(price), t, price, old, target, fee, reason})
	r.Trades++
}
