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
	price   float64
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
type EventScan struct {
	spec     EventSpec
	ev       *evaluator
	prior    string
	paths    map[string][]point
	triggers int
}

func NewEventScan(nodes []Expr, s EventSpec) (*EventScan, error) {
	ev, e := compile(nodes)
	if e != nil {
		return nil, e
	}
	if ev.memory[s.Trigger] == nil || s.Horizon <= 0 || s.Radius < 0 || s.Threshold < 0 || s.Direction != "up" && s.Direction != "down" {
		return nil, errors.New("無效的事件定義")
	}
	return &EventScan{spec: s, ev: ev, paths: map[string][]point{}}, nil
}
func (scan *EventScan) Add(training []Frame) error {
	for _, f := range training {
		if e := validFrame(f, scan.prior); e != nil {
			return e
		}
		scan.prior = f.Day
		signals := scan.ev.next(f)[scan.spec.Trigger]
		for _, p := range f.Bars {
			on := signals[p.Symbol] != 0
			if on {
				scan.triggers++
			}
			scan.paths[p.Symbol] = append(scan.paths[p.Symbol], point{f.Day, p.Close, on})
		}
	}
	return nil
}
func Explore(nodes []Expr, s EventSpec, training []Frame) (Events, error) {
	scan, e := NewEventScan(nodes, s)
	if e != nil {
		return Events{}, e
	}
	if e = scan.Add(training); e != nil {
		return Events{}, e
	}
	return scan.Result()
}
func (scan *EventScan) Result() (Events, error) {
	paths, s := scan.paths, scan.spec
	out := Events{Triggers: scan.triggers}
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
		high, low := []int{}, []int{}
		next := 1
		for i, p := range path {
			if s.Horizon >= len(path)-i {
				out.Incomplete++
				continue
			}
			pivot := p.price
			hit := Hit{Symbol: id, Day: p.day}
			// Two monotone queues give both extrema in linear time per symbol.
			for len(high) > 0 && high[0] <= i {
				high = high[1:]
			}
			for len(low) > 0 && low[0] <= i {
				low = low[1:]
			}
			for ; next <= i+s.Horizon; next++ {
				v := path[next].price
				for len(high) > 0 && path[high[len(high)-1]].price <= v {
					high = high[:len(high)-1]
				}
				for len(low) > 0 && path[low[len(low)-1]].price >= v {
					low = low[:len(low)-1]
				}
				high = append(high, next)
				low = append(low, next)
			}
			a, b := sign*(path[high[0]].price/pivot-1), sign*(path[low[0]].price/pivot-1)
			hit.Move = math.Max(0, math.Max(a, b))
			hit.Adverse = math.Min(0, math.Min(a, b))
			if hit.Move < s.Threshold {
				continue
			}
			// The event anchor must be a local low (or high for a decline).
			local, random := true, false
			left, right := i-min(i, s.Radius), i+min(len(path)-1-i, s.Radius)
			for j := left; j <= right; j++ {
				q := path[j]
				if sign*(q.price-pivot) < 0 {
					local = false
					break
				}
				random = random || control[j]
				lag := j - i
				if q.trigger && (hit.Lag == nil || math.Abs(float64(lag)) < math.Abs(float64(*hit.Lag))) {
					hit.Lag = &lag
					hit.TriggerDay = q.day
					hit.PriceError = q.price/pivot - 1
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
