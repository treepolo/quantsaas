package research

import (
	"context"
	"errors"
	"fmt"
	"slices"

	core "quantsaas/internal/researchcore"
)

type Difference struct {
	Name   string  `json:"name"`
	Excess float64 `json:"excess"`
	Risk   float64 `json:"risk"`
	Trades int     `json:"trades"`
	Error  string  `json:"error,omitempty"`
}
type Overlap struct {
	Name  string `json:"name"`
	Valid int    `json:"valid"`
	Both  int    `json:"both"`
	Left  int    `json:"left"`
	Right int    `json:"right"`
}
type Breakdown struct {
	Differences []Difference `json:"differences"`
	Overlap     []Overlap    `json:"overlap"`
}

// Compare against the same first decision day, without exposing the holdout.
// Excluding a factor leaves the other combination rules unchanged.
func (s *Study) Contributions(ctx context.Context, index int, key string) (Breakdown, error) {
	out := Breakdown{Differences: []Difference{}, Overlap: []Overlap{}}
	if !slices.Contains(s.Instruments, key) {
		return out, errors.New("未選取此標的")
	}
	p, _, e := s.plan(index)
	if e != nil {
		return out, e
	}
	p = s.market(p, key)
	b := s.trainingBars(key)
	p = s.training(p)
	base, e := s.simulate(p, b)
	if e != nil {
		return out, e
	}
	p.Start = base.Points[0].Time
	compare := func(name string, q core.Plan) {
		d := Difference{Name: name}
		r, err := s.simulate(q, b)
		if err != nil {
			d.Error = err.Error()
		} else {
			d.Excess = base.Excess - r.Excess
			d.Risk = base.MaxDrawdown - r.MaxDrawdown
			d.Trades = base.Trades - r.Trades
		}
		out.Differences = append(out.Differences, d)
	}
	for i, m := range p.Models {
		for j, engine := range m.Engines {
			if ctx.Err() != nil {
				return out, ctx.Err()
			}
			prefix := fmt.Sprintf("模型 %d · 引擎 %d", i+1, j+1)
			if len(m.Engines) > 1 {
				// Preserve reference indices, capital weights and all other qualifications.
				q := p
				q.Models = slices.Clone(p.Models)
				q.Models[i].Engines = slices.Clone(m.Engines)
				q.Models[i].Engines[j] = core.Engine{Weight: engine.Weight, Transitions: []core.Transition{{From: 0, To: 1, When: core.Cond{Left: core.Input{Kind: "value"}, Op: ">", Right: core.Input{Kind: "value"}}}}}
				compare(prefix+" 停用", q)
			}
			if len(engine.Factors) < 2 {
				continue
			}
			for k, f := range engine.Factors {
				if ctx.Err() != nil {
					return out, ctx.Err()
				}
				q := p
				q.Models = slices.Clone(p.Models)
				q.Models[i].Engines = slices.Clone(m.Engines)
				q.Models[i].Engines[j].Factors = slices.Delete(slices.Clone(engine.Factors), k, k+1)
				compare(fmt.Sprintf("%s · 移除因子 %d", prefix, k+1), q)
				for _, side := range []string{"進場", "出場"} {
					cond := func(f core.Factor) core.Cond {
						if side == "進場" {
							return f.Entry
						}
						return f.Exit
					}
					x, err := core.Observe(b, cond(f))
					if err != nil {
						return out, err
					}
					for l := k + 1; l < len(engine.Factors); l++ {
						y, err := core.Observe(b, cond(engine.Factors[l]))
						if err != nil {
							return out, err
						}
						o := Overlap{Name: fmt.Sprintf("%s · 因子 %d / %d · %s", prefix, k+1, l+1, side)}
						for n := len(b) - len(base.Points); n < len(b); n++ {
							if x[n] < 0 || y[n] < 0 {
								continue
							}
							o.Valid++
							switch {
							case x[n] == 1 && y[n] == 1:
								o.Both++
							case x[n] == 1:
								o.Left++
							case y[n] == 1:
								o.Right++
							}
						}
						out.Overlap = append(out.Overlap, o)
					}
				}
			}
		}
	}
	return out, nil
}
