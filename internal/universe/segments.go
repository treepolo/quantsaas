package universe

import (
	"errors"
	"math"
	"sort"
)

// The stage-one grid is closed. Its values are percentages, not fractions.
type SegmentGrid struct {
	Rise, Drawdown, Days, Continuation, Offsets []int
}

func TrainingGrid() SegmentGrid {
	return SegmentGrid{
		[]int{20, 30, 50, 75, 100, 150, 200, 300, 500, 1000},
		[]int{5, 10, 15, 20, 25, 30, 40, 50},
		[]int{5, 10, 15, 20, 30, 40, 60, 90, 120},
		[]int{1, 2, 3, 5, 10, 15, 20},
		[]int{-120, -60, -40, -30, -20, -15, -10, -5, -4, -3, -2, -1, 0, 1, 2, 3, 4, 5, 10, 15, 20, 30, 40, 60},
	}
}

// All indices are into the market calendar. -1 denotes no observed session.
// Counts of rise thresholds are prefixes of Grid.Rise, not winner filters.
type Cut struct{ Drawdown, Levels, Confirmed int }
type Rally struct {
	Start, Peak, Group, Missing int
	Cuts                        []Cut
}
type Window struct {
	Best, Observed int
}
type HighPoint struct {
	At      int
	Levels  [8]int
	Windows [9]Window
}
type Pause struct {
	First, Last, End, Peak, Days int
	// Each key encodes (drawdown index * 10 + rise index)*7 + continuation index.
	// Only identical intervals are coalesced; threshold memberships survive.
	Keys []int
}
type SegmentCounts struct {
	Rallies, Groups, RawRallies, OpenCuts, Highs, Pauses, RawPauses int
	Checks, Reached, Stalled, Unknown                               int
	Anchors, Positions, Available, Outside, Missing                 int
	Observed, Absent                                                int
}
type SegmentEvidence struct {
	Rallies []Rally
	Highs   []HighPoint
	Pauses  []Pause
	Anchors []int
}

func atLeast(p, base float64, pct int) bool { return p*100 >= base*float64(100+pct)*(1-1e-12) }
func reachedRise(p, base float64, grid []int) int {
	return sort.Search(len(grid), func(i int) bool { return !atLeast(p, base, grid[i]) })
}
func SegmentRule(key int) (dd, rise, continuation int) {
	g := TrainingGrid()
	return g.Drawdown[key/70], g.Rise[(key/7)%10], g.Continuation[key%7]
}

// SegmentEvents is a retrospective labeler. Its outputs must never enter a
// signal evaluator. Zero is an explicit missing observation, never a price.
func SegmentEvents(close []float64) (SegmentEvidence, SegmentCounts, error) {
	var out SegmentEvidence
	var n SegmentCounts
	g := TrainingGrid()
	gaps := make([]int, len(close)+1)
	for i, p := range close {
		if p < 0 || math.IsNaN(p) || math.IsInf(p, 0) {
			return out, n, errors.New("還原行情無效")
		}
		gaps[i+1] = gaps[i]
		if p == 0 {
			gaps[i+1]++
			n.Absent++
		} else {
			n.Observed++
		}
	}
	byPair := map[[2]int]int{}
	levels := make([][8]int, len(close))
	for k, dd := range g.Drawdown {
		// Restart strictly after the peak: the confirmation bar can be
		// the trough of the next rally. Revisit all intervening observations.
		lo, hi := -1, -1
		for i := 0; i <= len(close); i++ {
			if i < len(close) {
				p := close[i]
				if p == 0 {
					continue
				}
				if lo < 0 {
					lo = i
					hi = i
					continue
				}
				if p > close[hi] {
					hi = i
					continue
				}
				if p*100 > close[hi]*float64(100-dd)*(1+1e-12) {
					if p < close[lo] {
						lo = i
						hi = i
					}
					continue
				}
			} else if lo < 0 {
				break
			}
			l := reachedRise(close[hi], close[lo], g.Rise)
			if l > 0 {
				key := [2]int{lo, hi}
				id, exists := byPair[key]
				if !exists {
					id = len(out.Rallies)
					byPair[key] = id
					out.Rallies = append(out.Rallies, Rally{Start: lo, Peak: hi, Missing: gaps[hi+1] - gaps[lo]})
				}
				confirmation := i
				if i == len(close) {
					confirmation = -1
					n.OpenCuts++
				}
				a := &out.Rallies[id]
				a.Cuts = append(a.Cuts, Cut{dd, l, confirmation})
				n.RawRallies += l
				top := close[lo]
				for j := lo + 1; j <= hi; j++ {
					if close[j] > top {
						top = close[j]
						levels[j][k] = reachedRise(top, close[lo], g.Rise)
					}
				}
			}
			if i == len(close) {
				break
			}
			i = hi
			lo, hi = -1, -1
		}
	}
	sort.Slice(out.Rallies, func(i, j int) bool {
		a, b := out.Rallies[i], out.Rallies[j]
		if a.Start == b.Start {
			return a.Peak < b.Peak
		}
		return a.Start < b.Start
	})
	end := -1
	anchors := make([]bool, len(close))
	for i := range out.Rallies {
		r := &out.Rallies[i]
		if r.Start > end {
			n.Groups++
		}
		end = max(end, r.Peak)
		r.Group = n.Groups
		anchors[r.Start] = true
		anchors[r.Peak] = true
	}
	n.Rallies = len(out.Rallies)
	for i, l := range levels {
		if l == [8]int{} {
			continue
		}
		h := HighPoint{At: i, Levels: l}
		best, observed, j := -1, 0, i+1
		for k, days := range g.Days {
			for ; j < len(close) && j <= i+days; j++ {
				if close[j] == 0 {
					continue
				}
				observed++
				if best < 0 || close[j] > close[best] {
					best = j
				}
			}
			h.Windows[k] = Window{best, observed}
		}
		out.Highs = append(out.Highs, h)
	}
	n.Highs = len(out.Highs)
	// Loop per rule so a window belonging to another rule cannot extend a pause.
	for wi, days := range g.Days {
		type span struct{ first, last int }
		merged := map[span]int{}
		for di := range g.Drawdown {
			for ri := range g.Rise {
				for xi, x := range g.Continuation {
					key := (di*len(g.Rise)+ri)*len(g.Continuation) + xi
					first, last := -1, -1
					flush := func() {
						if first < 0 {
							return
						}
						n.RawPauses++
						pair := span{first, last}
						if id, ok := merged[pair]; ok {
							out.Pauses[id].Keys = append(out.Pauses[id].Keys, key)
							return
						}
						merged[pair] = len(out.Pauses)
						peak := first
						for j := first + 1; j <= last+days; j++ {
							if close[j] > close[peak] {
								peak = j
							}
						}
						out.Pauses = append(out.Pauses, Pause{first, last, last + days, peak, days, []int{key}})
						anchors[first] = true
					}
					for j := range out.Highs {
						h := &out.Highs[j]
						if h.Levels[di] <= ri {
							continue
						}
						w := h.Windows[wi]
						n.Checks++
						if w.Best >= 0 && atLeast(close[w.Best], close[h.At], x) {
							n.Reached++
							continue
						}
						if w.Observed != days {
							n.Unknown++
							continue
						}
						n.Stalled++
						if first < 0 || h.At > last+days {
							flush()
							first = h.At
						}
						last = h.At
					}
					flush()
				}
			}
		}
	}
	sort.Slice(out.Pauses, func(i, j int) bool {
		a, b := out.Pauses[i], out.Pauses[j]
		if a.First != b.First {
			return a.First < b.First
		}
		if a.Days != b.Days {
			return a.Days < b.Days
		}
		return a.Last < b.Last
	})
	n.Pauses = len(out.Pauses)
	for i, keep := range anchors {
		if !keep {
			continue
		}
		out.Anchors = append(out.Anchors, i)
		for _, delta := range g.Offsets {
			n.Positions++
			j := i + delta
			if j < 0 || j >= len(close) {
				n.Outside++
			} else if close[j] == 0 {
				n.Missing++
			} else {
				n.Available++
			}
		}
	}
	n.Anchors = len(out.Anchors)
	return out, n, nil
}
