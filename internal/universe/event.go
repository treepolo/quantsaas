package universe

import (
	"errors"
	"math"
	"math/rand/v2"
	"sort"
	"time"
)

type EventSpec struct {
	Trigger         string
	Horizon, Radius int
	Threshold       float64
	Direction       string
	Seed            uint64
}
type Hit struct {
	Symbol, Day, TriggerDay   string
	Move, PriceError, Adverse float64
	Lag                       *int
}
type Events struct {
	Triggers, Controls, Opportunities, Hits, RandomHits, Incomplete int
	Cases                                                           []Hit
}
type point struct {
	day     string
	price   Price
	trigger bool
}

func validFrame(f Frame, prior string) error {
	if _, e := time.Parse(time.DateOnly, f.Day); e != nil || prior >= f.Day {
		return errors.New("需依序提供不重複交易日")
	}
	ids := map[string]bool{}
	for _, p := range f.Bars {
		if p.Symbol == "" || ids[p.Symbol] || p.Low <= 0 || p.Open < p.Low || p.Close < p.Low || p.Open > p.High || p.Close > p.High {
			return errors.New("代號重複或行情無效")
		}
		ids[p.Symbol] = true
	}
	return nil
}

// Explore is passed training frames only. No labels enter the evaluator.
func Explore(nodes []Expr, s EventSpec, training []Frame) (Events, error) {
	var out Events
	ev, err := compile(nodes)
	if err != nil {
		return out, err
	}
	if ev.memory[s.Trigger] == nil || s.Horizon <= 0 || s.Radius < 0 || s.Threshold < 0 || s.Direction != "up" && s.Direction != "down" {
		return out, errors.New("無效的事件定義")
	}
	paths := map[string][]point{}
	prior := ""
	for _, f := range training {
		if err = validFrame(f, prior); err != nil {
			return out, err
		}
		prior = f.Day
		signals := ev.next(f)[s.Trigger]
		for _, p := range f.Bars {
			on := signals[p.Symbol] != 0
			if on {
				out.Triggers++
			}
			paths[p.Symbol] = append(paths[p.Symbol], point{f.Day, p, on})
		}
	}
	var ids []string
	for id := range paths {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	rng := rand.New(rand.NewPCG(s.Seed, 1))
	sign := 1.
	if s.Direction == "down" {
		sign = -1
	}
	for _, id := range ids {
		path := paths[id]
		control := make([]bool, len(path))
		for i, p := range path {
			control[i] = p.trigger
			if p.trigger {
				out.Controls++
			}
		}
		rng.Shuffle(len(control), func(i, j int) { control[i], control[j] = control[j], control[i] })
		for i, p := range path {
			if s.Horizon >= len(path)-i {
				out.Incomplete++
				continue
			}
			pivot := p.price.Close
			hit := Hit{Symbol: id, Day: p.day}
			for _, q := range path[i+1 : i+s.Horizon+1] {
				change := sign * (q.price.Close/pivot - 1)
				hit.Move = math.Max(hit.Move, change)
				hit.Adverse = math.Min(hit.Adverse, change)
			}
			if hit.Move < s.Threshold {
				continue
			}
			// The event anchor must be a local low (or high for a decline).
			local, random := true, false
			left, right := i-min(i, s.Radius), i+min(len(path)-1-i, s.Radius)
			for j := left; j <= right; j++ {
				q := path[j]
				if sign*(q.price.Close-pivot) < 0 {
					local = false
					break
				}
				random = random || control[j]
				lag := j - i
				if q.trigger && (hit.Lag == nil || math.Abs(float64(lag)) < math.Abs(float64(*hit.Lag))) {
					hit.Lag = &lag
					hit.TriggerDay = q.day
					hit.PriceError = q.price.Close/pivot - 1
				}
			}
			if !local {
				continue
			}
			out.Opportunities++
			if random {
				out.RandomHits++
			}
			if hit.Lag != nil {
				out.Hits++
			}
			out.Cases = append(out.Cases, hit)
		}
	}
	return out, nil
}
