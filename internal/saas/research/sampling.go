package research

import (
	"context"
	"math"
	"runtime"
	"sync"
)

// Selection only uses earlier completed waves, so a pause or a different
// worker count cannot affect the next candidate. Global slots cover all
// unvisited cells even if a local optimum persists.
type sampler struct {
	study       *Study
	used        map[int]bool
	cursor      int
	focus       int
	best        float64
	safest      int
	risk        float64
	edge        int
	biggestMove float64
	prior       map[int]observation
	boundary    []int
}

type observation struct {
	excess, risk float64
	trades       int
}

func newSampler(s *Study) *sampler {
	v := &sampler{study: s, used: map[int]bool{}, focus: -1, best: math.Inf(-1), safest: -1, risk: math.Inf(1), edge: -1, prior: map[int]observation{}}
	if s.jump != nil || s.tree != nil {
		return v
	}
	center := 0
	stride := 1
	for _, a := range s.Axes {
		center += len(a.Values) / 2 * stride
		stride *= len(a.Values)
	}
	v.boundary = []int{center, 0, s.Total - 1}
	stride = 1
	for _, a := range s.Axes {
		n := len(a.Values)
		zero := center - n/2*stride
		v.boundary = append(v.boundary, zero, zero+(n-1)*stride)
		stride *= n
	}
	return v
}
func (v *sampler) observe(rows []Point) {
	if len(rows) == 0 {
		return
	}
	score, risk, trades := 0., 0., 0
	for _, p := range rows {
		if p.Error != "" {
			return
		}
		score += p.Excess
		risk += p.Drawdown
		trades += p.Trades
	}
	if m := rows[0].Joint; m != nil {
		score = m.Score
		risk = m.Risk
	}
	index := rows[0].Index
	if risk < v.risk {
		v.safest = index
		v.risk = risk
	}
	if v.study.jump == nil && v.study.tree == nil {
		stride := 1
		for _, a := range v.study.Axes {
			n := len(a.Values)
			at := index / stride % n
			for _, off := range []int{-1, 1} {
				if at+off < 0 || at+off >= n {
					continue
				}
				prev, ok := v.prior[index+off*stride]
				if !ok {
					continue
				}
				move := math.Abs(score-prev.excess) + math.Abs(risk-prev.risk) + math.Abs(float64(trades-prev.trades))/float64(1+trades+prev.trades)
				if move > v.biggestMove {
					v.biggestMove = move
					v.edge = index
				}
			}
			stride *= n
		}
		v.prior[index] = observation{score, risk, trades}
	}
	if score > v.best {
		v.best = score
		v.focus = rows[0].Index
	}
}
func (v *sampler) local(focus int) int {
	if v.study.tree != nil && focus >= 0 && v.study.jump == nil {
		for _, i := range []int{focus - 1, focus + 1} {
			if i >= 0 && i < v.study.Total && !v.used[i] {
				return i
			}
		}
		return -1
	}
	if focus < 0 || v.study.jump != nil {
		return -1
	}
	stride := 1
	for _, a := range v.study.Axes {
		n := len(a.Values)
		at := focus / stride % n
		for _, off := range []int{-1, 1} {
			next := focus + off*stride
			if at+off >= 0 && at+off < n && !v.used[next] {
				return next
			}
		}
		stride *= n
	}
	return -1
}
func (v *sampler) next(ordinal int) int {
	idx := -1
	if ordinal%4 == 3 {
		idx = v.local([]int{v.focus, v.safest, v.edge}[(ordinal/4)%3])
	}
	if idx < 0 && ordinal%2 == 0 {
		for len(v.boundary) > 0 {
			c := v.boundary[0]
			v.boundary = v.boundary[1:]
			if !v.used[c] {
				idx = c
				break
			}
		}
	}
	if idx < 0 {
		if ordinal%2 == 1 {
			candidate := v.study.sobol(ordinal/2 + 1)
			if candidate >= 0 && !v.used[candidate] {
				idx = candidate
			}
		}
	}
	if idx < 0 {
		for v.used[v.cursor] {
			v.cursor = (v.cursor + v.study.stride) % v.study.Total
		}
		idx = v.cursor
	}
	v.used[idx] = true
	return idx
}

const waveSize = 8

func (s *Study) wave(ctx context.Context, indices []int) ([]Point, error) {
	out := make([]Point, len(indices)*len(s.Instruments))
	workers := min(runtime.GOMAXPROCS(0), len(indices), 4)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for j := w; j < len(indices); j += workers {
				if ctx.Err() != nil {
					return
				}
				copy(out[j*len(s.Instruments):], s.safeEvaluate(indices[j]))
			}
		}(w)
	}
	wg.Wait()
	return out, ctx.Err()
}
func (v *sampler) completed(points []Point) {
	n := len(v.study.Instruments)
	if len(points)%(waveSize*n) != 0 {
		return
	}
	for i := len(points) - waveSize*n; i < len(points); i += n {
		v.observe(points[i : i+n])
	}
}
