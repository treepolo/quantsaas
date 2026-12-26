package research

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	core "quantsaas/internal/researchcore"
	"strconv"
	"strings"
)

type Axis struct {
	Path   string   `json:"path"`
	Values []any    `json:"values"`
	Links  []string `json:"links,omitempty"`
}
type Request struct {
	Joint       *Joint         `json:"joint,omitempty"`
	MarketHash  string         `json:"market_hash,omitempty"`
	Kind        string         `json:"kind"`
	Mode        string         `json:"mode"`
	Instruments []string       `json:"instruments"`
	Start       int64          `json:"start_time_ms,omitempty"`
	End         int64          `json:"end_time_ms,omitempty"`
	Plan        map[string]any `json:"plan"`
	Axes        []Axis         `json:"axes"`
	Budget      int            `json:"budget,omitempty"`
	Window      int            `json:"window,omitempty"`
	Independent bool           `json:"independent,omitempty"`
	Holdout     int            `json:"holdout,omitempty"`
	MaxDrawdown *float64       `json:"max_drawdown,omitempty"`
}
type Design struct {
	tree *component
	Request
	Total  int
	stride int
	space  *big.Int
	jump   *big.Int
	base   []byte
}

func steps(lo, hi int, scale float64) []any {
	v := make([]any, 0, hi-lo+1)
	for i := lo; i <= hi; i++ {
		v = append(v, float64(i)/scale)
	}
	return v
}
func domain(path string, n int, plan map[string]any) ([]any, error) {
	key := path[strings.LastIndex(path, ".")+1:]
	switch key {
	case "period":
		return steps(2, max(2, n/2), 1), nil
	case "stopLoss", "trailing":
		return steps(1, 99, 100), nil
	case "allocation", "takeProfit":
		return steps(1, 100, 100), nil
	case "leverage":
		// A finite first exploration around the configured exposure. Explicit axes can go beyond this range.
		b, _, err := locate(plan, path)
		if err != nil {
			return nil, err
		}
		x, _ := b["leverage"].(float64)
		if x <= 0 || x > 5000 {
			return nil, errors.New("請指定有效的倍數探索範圍")
		}
		return steps(1, int(math.Ceil(x*40)), 10), nil
	case "value":
		parent, _, err := locate(plan, path)
		if err == nil && parent["kind"] == "value" {
			parts := strings.Split(path, ".")
			side := len(parts) - 2
			if side > 0 {
				if parts[side] == "left" {
					parts[side] = "right"
				} else {
					parts[side] = "left"
				}
				other, _, e := locate(plan, strings.Join(parts, "."))
				if e == nil && other["kind"] == "rsi" {
					return steps(0, 100, 1), nil
				}
			}
		}
	case "entryMode", "exitMode":
		return []any{"and", "or"}, nil
	case "mode":
		return []any{"or", "and", "equal", "majority"}, nil
	case "gap":
		return []any{"flat", "hold"}, nil
	case "overlap":
		return []any{"first", "equal"}, nil
	}
	return nil, fmt.Errorf("無法推導 %s 的範圍，請提供候選值", path)
}
func locate(plan map[string]any, path string) (map[string]any, string, error) {
	parts := strings.Split(path, ".")
	var v any = plan
	bad := fmt.Errorf("無效的操縱變因 %s", path)
	if len(parts) > 64 || path == "start" {
		return nil, "", bad
	}
	for _, p := range parts[:len(parts)-1] {
		switch x := v.(type) {
		case map[string]any:
			v = x[p]
		case []any:
			i, e := strconv.Atoi(p)
			if e != nil || i < 0 || i >= len(x) || strconv.Itoa(i) != p {
				return nil, "", bad
			}
			v = x[i]
		default:
			return nil, "", bad
		}
	}
	m, ok := v.(map[string]any)
	k := parts[len(parts)-1]
	if !ok || m == nil || k == "" || k[0] < 'a' || k[0] > 'z' {
		return nil, "", bad
	}
	return m, k, nil
}
func NewDesign(q Request, n int) (Design, error) {
	d := Design{Request: q, Total: 1, stride: 1}
	if n < 3 || (q.Joint == nil && len(q.Axes) > 64) || q.Holdout < 0 || q.Window < 0 || q.Window == 1 || q.Budget < 0 || q.Start < 0 || q.End < 0 || q.End > 0 && q.End < q.Start || q.MaxDrawdown != nil && (*q.MaxDrawdown < 0 || *q.MaxDrawdown > 1) {
		return d, errors.New("區間、資料量或限制無效")
	}
	switch q.Kind {
	case "factor", "engine", "model", "strategy", "behavior", "dynamic":
	default:
		return d, errors.New("未知研究類別")
	}
	switch q.Mode {
	case "research", "optimize", "backtest":
	default:
		return d, errors.New("未知研究用途")
	}
	var err error
	d.base, err = json.Marshal(q.Plan)
	if err != nil {
		return d, err
	}
	d.space = big.NewInt(1)
	seen := map[string]bool{}
	d.Axes = append([]Axis(nil), q.Axes...)
	for i, a := range d.Axes {
		for _, path := range append([]string{a.Path}, a.Links...) {
			if _, _, e := locate(q.Plan, path); e != nil {
				return d, e
			}
			for other := range seen {
				if path == other || strings.HasPrefix(path, other+".") || strings.HasPrefix(other, path+".") {
					return d, errors.New("操縱變因路徑重複或相互覆蓋")
				}
			}
			seen[path] = true
		}
		if len(a.Values) == 0 {
			a.Values, err = domain(a.Path, n, q.Plan)
			if err != nil {
				return d, err
			}
		}
		unique := map[string]bool{}
		vals := []any{}
		for _, v := range a.Values {
			b, e := json.Marshal(v)
			if e != nil || v == nil {
				return d, errors.New("無效候選值")
			}
			if !unique[string(b)] {
				unique[string(b)] = true
				vals = append(vals, v)
			}
		}
		d.Axes[i].Values = vals
		if len(vals) == 0 {
			return d, errors.New("空的候選範圍")
		}
		d.space.Mul(d.space, big.NewInt(int64(len(vals))))
	}
	d.tree, err = structure(d.Axes)
	if err != nil {
		return d, err
	}
	if d.tree != nil {
		d.space = d.tree.count
	}
	const safe = 9007199254740991
	if d.space.BitLen() > 53 {
		d.Total = safe
		// Map a safe integer ordinal to the mixed-radix grid with an invertible stride.
		d.jump = new(big.Int).Sqrt(new(big.Int).Mul(big.NewInt(5), new(big.Int).Mul(d.space, d.space)))
		d.jump.Sub(d.jump, d.space).Rsh(d.jump, 1)
		one := big.NewInt(1)
		for new(big.Int).GCD(nil, nil, d.space, d.jump).Cmp(one) != 0 {
			d.jump.Add(d.jump, one)
		}
	} else {
		d.Total = int(d.space.Int64())
	}
	// Permute the grid without replacement. Coprimality guarantees eventual full coverage.
	if d.Total > 2 && d.jump == nil {
		d.stride = int(float64(d.Total) * 0.6180339887498949)
		for gcd(d.stride, d.Total) != 1 {
			d.stride++
		}
	}
	if _, _, err = d.Candidate(0); err != nil {
		return d, err
	}
	return d, nil
}
func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}
func (d Design) Candidate(index int) (core.Plan, []any, error) {
	var plan core.Plan
	values := []any{}
	if index < 0 || index >= d.Total {
		return plan, nil, errors.New("候選索引超出範圍")
	}
	var raw map[string]any
	if err := json.Unmarshal(d.base, &raw); err != nil {
		return plan, nil, err
	}
	position := big.NewInt(int64(index))
	if d.jump != nil {
		position.Mul(position, d.jump).Mod(position, d.space)
	}
	var digit big.Int
	values = make([]any, len(d.Axes))
	if d.tree != nil {
		d.tree.decode(position, d.Axes, values)
	}
	for i, a := range d.Axes {
		if d.tree == nil {
			position.QuoRem(position, big.NewInt(int64(len(a.Values))), &digit)
			values[i] = a.Values[digit.Int64()]
		}
		v := values[i]
		if v == nil {
			values[i] = "—"
			continue
		}
		for _, path := range append([]string{a.Path}, a.Links...) {
			obj, k, e := locate(raw, path)
			if e != nil {
				return plan, nil, e
			}
			obj[k] = v
		}
	}
	if d.tree != nil {
		if e := prune(raw); e != nil {
			return plan, values, e
		}
	}
	b, e := json.Marshal(raw)
	if e != nil {
		return plan, nil, e
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	e = dec.Decode(&plan)
	return plan, values, e
}
