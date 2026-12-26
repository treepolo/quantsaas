package research

import (
	"fmt"
	"math/big"
	"strings"
)

// Each optional component has a single absent state, independent of the
// size of its parameter grid. Never materialize the power set.
type component struct {
	path     string
	axis     int
	local    []int
	children []*component
	count    *big.Int
}

func structure(axes []Axis) (*component, error) {
	root := &component{axis: -1}
	for i, a := range axes {
		if !strings.HasSuffix(a.Path, ".include") {
			continue
		}
		if len(a.Values) != 2 || fmt.Sprint(a.Values) != "[1 0]" || len(a.Links) > 0 {
			return nil, fmt.Errorf("組件需提供納入與略過兩種選擇")
		}
		path := strings.TrimSuffix(a.Path, ".include")
		if !strings.HasPrefix(path, "models.") {
			return nil, fmt.Errorf("無效組件")
		}
		root.children = append(root.children, &component{axis: i, path: path})
	}
	if len(root.children) == 0 {
		return nil, nil
	}
	all := append([]*component{root}, root.children...)
	root.children = nil
	for _, c := range all[1:] {
		parent := root
		for _, a := range all[1:] {
			if len(a.path) > len(parent.path) && strings.HasPrefix(c.path, a.path+".") {
				parent = a
			}
		}
		parent.children = append(parent.children, c)
	}
	for i, a := range axes {
		if strings.HasSuffix(a.Path, ".include") {
			continue
		}
		parent := root
		for _, c := range all[1:] {
			if len(c.path) <= len(parent.path) || !strings.HasPrefix(a.Path, c.path+".") {
				continue
			}
			under := true
			for _, l := range a.Links {
				under = under && strings.HasPrefix(l, c.path+".")
			}
			if under {
				parent = c
			}
		}
		parent.local = append(parent.local, i)
	}
	root.size(axes)
	return root, nil
}
func (c *component) size(axes []Axis) {
	c.count = big.NewInt(1)
	for _, child := range c.children {
		child.size(axes)
		c.count.Mul(c.count, new(big.Int).Add(child.count, big.NewInt(1)))
	}
	for _, i := range c.local {
		c.count.Mul(c.count, big.NewInt(int64(len(axes[i].Values))))
	}
}
func (c *component) decode(pos *big.Int, axes []Axis, values []any) {
	var digit big.Int
	for _, i := range c.local {
		pos.QuoRem(pos, big.NewInt(int64(len(axes[i].Values))), &digit)
		values[i] = axes[i].Values[digit.Int64()]
	}
	for _, child := range c.children {
		pos.QuoRem(pos, new(big.Int).Add(child.count, big.NewInt(1)), &digit)
		if digit.Cmp(child.count) == 0 {
			values[child.axis] = 0
			continue
		}
		values[child.axis] = 1
		child.decode(&digit, axes, values)
	}
}
func prune(raw map[string]any) error {
	for _, key := range []string{"models", "engines", "factors"} {
		a, ok := raw[key].([]any)
		if !ok || len(a) == 0 {
			continue
		}
		kept := a[:0]
		for _, v := range a {
			m, ok := v.(map[string]any)
			if !ok {
				return fmt.Errorf("組件格式無效")
			}
			if m["include"] == 0 {
				continue
			}
			delete(m, "include")
			if err := prune(m); err != nil {
				return err
			}
			kept = append(kept, m)
		}
		if len(kept) == 0 {
			return fmt.Errorf("組合未保留必要的模型、引擎或因子")
		}
		raw[key] = kept
	}
	return nil
}
