package universe

import (
	"errors"
	"math"
	"math/rand/v2"
	"sort"
	"time"
)

type EventSpec struct {
	Trigger, Exit, Kind string
	Lookback            int
	Inspect             []string
	Horizon, Radius     int
	Threshold           float64
	Direction           string
	Seed                uint64
}
type Hit struct {
	Kind, ExecutionDay, ExitDay string
	ExecutionError, Capture     *float64
	Control                     bool
	Path                        []Sample `json:",omitempty"`
	Symbol, Day, TriggerDay     string
	Move, PriceError, Adverse   float64
	Lag                         *int
}
type Events struct {
	Triggers, Controls, Opportunities, Hits, RandomHits, Incomplete int
	Cases                                                           []Hit
}
type Sample struct {
	Day                    string
	Price                  float64
	Trigger, Control, Exit bool
	Indicators             vector
}
type point struct {
	open                     float64
	tradable, sellable, exit bool
	values                   vector
	day                      string
	price                    float64
	trigger                  bool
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
	Start    string
	Detail   bool
	scale    vector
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
	switch s.Kind {
	case "", "pivot", "move", "trigger":
	case "breakout", "acceleration", "slowdown", "reversal":
		if s.Lookback <= 0 {
			return nil, errors.New("事件需正回看期")
		}
	default:
		return nil, errors.New("未知價格事件")
	}
	for _, k := range append(append([]string{}, s.Inspect...), s.Exit) {
		if k != "" && ev.memory[k] == nil {
			return nil, errors.New("未知觀察指標或離場")
		}
	}
	if ev.memory[s.Trigger] == nil || s.Horizon <= 0 || s.Radius < 0 || s.Threshold < 0 || s.Direction != "up" && s.Direction != "down" {
		return nil, errors.New("無效的事件定義")
	}
	return &EventScan{scale: vector{}, spec: s, ev: ev, paths: map[string][]point{}}, nil
}
func (scan *EventScan) Add(training []Frame) error {
	for _, f := range training {
		if e := validFrame(f, scan.prior); e != nil {
			return e
		}
		scan.prior = f.Day
		adjusted := Frame{Day: f.Day, Bars: append([]Price(nil), f.Bars...)}
		for i, p := range adjusted.Bars {
			factor := scan.scale[p.Symbol]
			if factor == 0 {
				factor = 1
			}
			if p.Split > 0 {
				factor *= p.Split
			}
			factor *= 1 + p.Dividend/p.Close
			scan.scale[p.Symbol] = factor
			p.Close *= factor
			p.Open *= factor
			p.Low *= factor
			p.High *= factor
			adjusted.Bars[i] = p
		}
		values := scan.ev.next(adjusted)
		if f.Day < scan.Start {
			continue
		}
		signals := values[scan.spec.Trigger]
		for barIndex, p := range adjusted.Bars {
			on := signals[p.Symbol] != 0
			if on {
				scan.triggers++
			}
			scan.paths[p.Symbol] = append(scan.paths[p.Symbol], point{day: f.Day, price: p.Close, trigger: on, open: p.Open, tradable: !blocked(f.Bars[barIndex], 1), sellable: !blocked(f.Bars[barIndex], -1), exit: values[scan.spec.Exit][p.Symbol] != 0})
			if scan.Detail {
				path := scan.paths[p.Symbol]
				x := &path[len(path)-1]
				x.values = vector{}
				for _, name := range scan.spec.Inspect {
					if a, ok := values[name][p.Symbol]; ok {
						x.values[name] = a
					}
				}
			}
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
			hit := Hit{Symbol: id, Day: p.day, Kind: s.Kind}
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
			if s.Kind == "trigger" && !p.trigger {
				continue
			}
			if s.Kind != "" && s.Kind != "pivot" && s.Kind != "move" && s.Kind != "trigger" {
				if i < s.Lookback {
					out.Incomplete++
					continue
				}
				prior := sign * (pivot/path[i-s.Lookback].price - 1)
				forward := sign * (path[i+s.Horizon].price/pivot - 1)
				switch s.Kind {
				case "breakout":
					exceeded := true
					for j := i - s.Lookback; j < i; j++ {
						if sign*(pivot-path[j].price) <= 0 {
							exceeded = false
							break
						}
					}
					if !exceeded {
						continue
					}
				case "acceleration":
					if prior <= 0 || forward/float64(s.Horizon) <= prior/float64(s.Lookback) {
						continue
					}
				case "slowdown":
					if prior <= 0 || forward/float64(s.Horizon) >= prior/float64(s.Lookback) {
						continue
					}
				case "reversal":
					if prior >= 0 || forward <= 0 {
						continue
					}
				}
			}
			if hit.Move < s.Threshold {
				continue
			}
			// The event anchor must be a local low (or high for a decline).
			local, random := true, false
			left, right := i-min(i, s.Radius), i+min(len(path)-1-i, s.Radius)
			for j := left; j <= right; j++ {
				q := path[j]
				if (s.Kind == "" || s.Kind == "pivot") && sign*(q.price-pivot) < 0 {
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
			hit.Control = random
			if scan.Detail {
				for j := left; j <= max(right, i+s.Horizon); j++ {
					z := path[j]
					hit.Path = append(hit.Path, Sample{z.day, z.price, z.trigger, control[j], z.exit, z.values})
				}
			}
			if hit.Lag != nil {
				idx := i + *hit.Lag + 1
				if idx < len(path) && path[idx].tradable {
					x := path[idx].open/pivot - 1
					hit.ExecutionError = &x
					hit.ExecutionDay = path[idx].day
					for j := idx; j < i+s.Horizon; j++ {
						if path[j].exit && path[j+1].sellable && hit.Move > 0 {
							capture := sign * (path[j+1].open - path[idx].open) / (pivot * hit.Move)
							hit.Capture = &capture
							hit.ExitDay = path[j+1].day
							break
						}
					}
				}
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
