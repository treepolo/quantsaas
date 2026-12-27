package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/gin-gonic/gin"
	core "quantsaas/internal/researchcore"
	"quantsaas/internal/saas/store"
	u "quantsaas/internal/universe"
	"strconv"
)

// Translate only signal structure. Never inherit the original trading behaviour.
type bridge struct {
	Nodes  []u.Expr
	Routes []u.Route
}

func (b *bridge) add(op string, n int, v float64, args ...string) string {
	id := fmt.Sprintf("來源%d", len(b.Nodes)+1)
	b.Nodes = append(b.Nodes, u.Expr{ID: id, Op: op, N: n, Value: v, Args: append([]string{}, args...), Scope: []string{}})
	return id
}
func (b *bridge) operand(a core.Input) (string, error) {
	var id string
	switch a.Kind {
	case "close", "open", "high", "low":
		id = b.add(a.Kind, 0, 0)
	case "value":
		id = b.add("constant", 0, a.Value)
	case "highest":
		id = b.add("peak", a.Period, 0, b.add("high", 0, 0))
	case "lowest":
		id = b.add("trough", a.Period, 0, b.add("low", 0, 0))
	case "sma", "ema", "roc":
		id = b.add(map[string]string{"sma": "sma", "ema": "emaFirst", "roc": "return"}[a.Kind], a.Period, 0, b.add("close", 0, 0))
	default:
		return "", fmt.Errorf("指標 %s 未通過相容對拍", a.Kind)
	}
	if a.Lag > 0 {
		id = b.add("lag", a.Lag, 0, id)
	}
	if a.Scale != 0 {
		id = b.add("mul", 0, 0, id, b.add("constant", 0, a.Scale))
	}
	return id, nil
}
func (b *bridge) condition(c core.Cond) (string, error) {
	if len(c.Weights) > 0 || c.First || c.Consecutive > 1 || len(c.All)+len(c.Any) > 0 {
		return "", errors.New("組合條件或狀態暖機語義尚不相容")
	}
	left, e := b.operand(c.Left)
	if e != nil {
		return "", e
	}
	right, e := b.operand(c.Right)
	if e != nil {
		return "", e
	}
	op := map[string]string{">": "gt", "<": "lt", ">=": "ge", "<=": "le", "==": "eq"}[c.Op]
	if op == "" {
		return "", fmt.Errorf("條件 %s 尚不相容", c.Op)
	}
	return b.add(op, 0, 0, left, right), nil
}
func translateSignals(p core.Plan) (bridge, error) {
	b := bridge{}
	if len(p.Models) != 1 || len(p.Sleeves) > 0 || len(p.TermTargets) > 0 {
		return b, errors.New("需要另行定義模型調度或多部位規則")
	}
	m := p.Models[0]
	if m.When != nil || len(m.Groups)+len(m.Terms)+len(m.Exempt)+len(m.Veto) > 0 || len(m.Engines) == 0 {
		return b, errors.New("特殊協作或調度條件無法直接移植")
	}
	rule := m.Mode
	if rule == "" && len(m.Engines) == 1 {
		rule = "or"
	}
	if rule != "and" && rule != "or" {
		return b, errors.New("非布林協作需重新設計配置")
	}
	r := u.Route{When: b.add("constant", 0, 1), Model: u.Model{Rule: rule}}
	for _, g := range m.Engines {
		if g.Scores != nil || len(g.Transitions)+len(g.BlockedBy) > 0 || len(g.Factors) == 0 {
			return bridge{}, errors.New("狀態或阻擋機制尚不相容")
		}
		h := u.Engine{Entry: g.EntryMode, Exit: g.ExitMode, Scope: []string{}, Weight: 1}
		if len(g.Factors) == 1 {
			h.Entry = "and"
			h.Exit = "and"
		}
		for _, f := range g.Factors {
			a, e := b.condition(f.Entry)
			if e != nil {
				return bridge{}, e
			}
			z, e := b.condition(f.Exit)
			if e != nil {
				return bridge{}, e
			}
			h.Factors = append(h.Factors, u.Factor{Entry: a, Exit: z})
		}
		r.Model.Engines = append(r.Model.Engines, h)
	}
	b.Routes = []u.Route{r}
	return b, nil
}
func (q *universeQueue) legacy(c *gin.Context) {
	id, e := strconv.ParseUint(c.Param("product"), 10, 64)
	if e != nil || id == 0 {
		c.Status(400)
		return
	}
	var row store.ResearchProduct
	if q.db.Where("owner=? AND id=? AND hidden=?", currentUserID(c), id, false).First(&row).Error != nil {
		c.Status(404)
		return
	}
	var snapshot productSnapshot
	if json.Unmarshal(row.Snapshot, &snapshot) != nil {
		c.Status(409)
		return
	}
	b, e := translateSignals(snapshot.Plan)
	if e != nil {
		c.JSON(422, gin.H{"error": e.Error()})
		return
	}
	c.JSON(200, gin.H{"name": row.Name, "digest": row.Digest, "signals": b, "warm": snapshot.Warm, "excluded": snapshot.Plan.Behavior, "required": []string{"Missing", "Allocation", "Trade", "Execution", "Benchmark", "Capital", "Cost", "Slippage"}})
}
