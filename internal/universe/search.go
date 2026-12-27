package universe

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"sort"
	"strconv"
	"strings"
)

type Axis struct {
	Path   string
	Values []json.RawMessage
}
type Search struct {
	Branches [][]Axis
	Method   string
	Axes     []Axis
	Budget   int
	Seed     uint64
	Custom   []int
}
type Explorer struct {
	branches     []*Explorer
	config       Search
	base         []byte
	Space, Count int
	rng          *rand.Rand
	chosen       map[int]bool
	shuffled     map[int]int
	cursor, best int
	score        float64
}

func NewExplorer(base any, s Search) (*Explorer, error) {
	raw, e := json.Marshal(base)
	if e != nil {
		return nil, e
	}
	x := &Explorer{config: s, base: raw, Space: 1, rng: rand.New(rand.NewPCG(s.Seed, 17)), chosen: map[int]bool{}, shuffled: map[int]int{}, score: math.Inf(-1)}
	keys := map[string]bool{}
	for _, a := range s.Axes {
		if len(a.Values) == 0 || a.Path == "" || keys[a.Path] {
			return nil, errors.New("空白或重複參數軸")
		}
		for k := range keys {
			if strings.HasPrefix(a.Path, k+".") || strings.HasPrefix(k, a.Path+".") {
				return nil, errors.New("參數軸路徑重疊")
			}
		}
		keys[a.Path] = true
		if x.Space > math.MaxInt/len(a.Values) {
			return nil, errors.New("搜尋空間超過整數容量，未執行")
		}
		x.Space *= len(a.Values)
	}
	if len(s.Branches) > 0 {
		x.Space = 0
		for _, branch := range s.Branches {
			axes := append(append([]Axis{}, s.Axes...), branch...)
			ex, err := NewExplorer(base, Search{Method: "full", Axes: axes})
			if err != nil {
				return nil, err
			}
			if ex.Space > math.MaxInt-x.Space {
				return nil, errors.New("分支空間超過整數容量")
			}
			x.Space += ex.Space
			x.branches = append(x.branches, ex)
		}
	}
	switch s.Method {
	case "full", "region":
		if s.Budget != 0 && s.Budget != x.Space {
			return nil, errors.New("完整區間不可截斷")
		}
		x.Count = x.Space
	case "custom":
		ids := map[int]bool{}
		for _, i := range s.Custom {
			if i < 0 || i >= x.Space || ids[i] {
				return nil, errors.New("指定索引越界或重複")
			}
			ids[i] = true
		}
		x.Count = len(s.Custom)
	case "random", "uniform", "adaptive":
		x.Count = s.Budget
	default:
		return nil, errors.New("未指定搜尋方法")
	}
	if x.Count <= 0 || x.Count > x.Space {
		return nil, errors.New("搜尋數量無效")
	}
	return x, nil
}
func (x *Explorer) Observe(id int, score float64) {
	if score > x.score {
		x.best = id
		x.score = score
	}
}
func (x *Explorer) Next(step int) int {
	switch x.config.Method {
	case "custom":
		return x.config.Custom[step]
	case "uniform":
		// Stratify the mixed-radix index space without overlapping intervals.
		span := x.Space / x.Count
		extra := x.Space % x.Count
		lo := step*span + min(step, extra)
		if step < extra {
			span++
		}
		return lo + x.rng.IntN(span)
	case "adaptive", "random":
		if x.config.Method == "adaptive" && step%2 == 1 && finite(x.score) {
			stride, origin, axes := 1, 0, x.config.Axes
			for _, b := range x.branches {
				if x.best < origin+b.Space {
					axes = b.config.Axes
					break
				}
				origin += b.Space
			}
			for _, axis := range axes {
				k := len(axis.Values)
				v := (x.best - origin) / stride % k
				for _, d := range []int{-1, 1} {
					if v+d >= 0 && v+d < k {
						idx := x.best + d*stride
						if !x.chosen[idx] {
							x.chosen[idx] = true
							return idx
						}
					}
				}
				stride *= k
			}
		}
		for x.cursor < x.Space {
			j := x.cursor + x.rng.IntN(x.Space-x.cursor)
			id, ok := x.shuffled[j]
			if !ok {
				id = j
			}
			replace, ok := x.shuffled[x.cursor]
			if !ok {
				replace = x.cursor
			}
			x.shuffled[j] = replace
			delete(x.shuffled, x.cursor)
			x.cursor++
			if !x.chosen[id] {
				x.chosen[id] = true
				return id
			}
		}
	}
	return step
}
func (x *Explorer) Resolve(index int, output any) (map[string]json.RawMessage, error) {
	if index < 0 || index >= x.Space {
		return nil, errors.New("候選索引越界")
	}
	for _, b := range x.branches {
		if index < b.Space {
			return b.Resolve(index, output)
		}
		index -= b.Space
	}
	params := map[string]json.RawMessage{}
	var obj any
	dec := json.NewDecoder(bytes.NewReader(x.base))
	dec.UseNumber()
	if e := dec.Decode(&obj); e != nil {
		return nil, e
	}
	for _, axis := range x.config.Axes {
		value := axis.Values[index%len(axis.Values)]
		params[axis.Path] = value
		index /= len(axis.Values)
		parts := strings.Split(axis.Path, ".")
		cur := obj
		for j, k := range parts {
			last := j == len(parts)-1
			invalid := fmt.Errorf("無效欄位 %s", axis.Path)
			switch parent := cur.(type) {
			case map[string]any:
				if _, ok := parent[k]; !ok {
					return nil, invalid
				}
				if last {
					parent[k] = value
				} else {
					cur = parent[k]
				}
			case []any:
				n, e := strconv.Atoi(k)
				if e != nil || n < 0 || n >= len(parent) {
					return nil, invalid
				}
				if last {
					parent[n] = value
				} else {
					cur = parent[n]
				}
			default:
				return nil, invalid
			}
		}
	}
	raw, e := json.Marshal(obj)
	if e != nil {
		return nil, e
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	return params, decoder.Decode(output)
}

type Trial struct {
	Plan  Plan
	Event EventSpec
}
type Metrics struct {
	Index       int
	Params      map[string]json.RawMessage
	Performance *Report `json:",omitempty"`
	Events      *Events `json:",omitempty"`
	Error       string  `json:",omitempty"`
}

func (m Metrics) Score() float64 {
	if m.Performance != nil {
		return m.Performance.Excess
	}
	if m.Events != nil {
		best := math.Inf(1)
		for _, c := range m.Events.Cases {
			if c.Lag != nil {
				best = math.Min(best, math.Abs(float64(*c.Lag))+math.Abs(c.PriceError))
			}
		}
		return -best
	}
	return math.Inf(-1)
}
func OrderedSymbols(set map[string]bool) []string {
	ids := []string{}
	for id, on := range set {
		if on {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids
}
