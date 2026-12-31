package universe

import (
	"math"
	"math/rand/v2"
	"reflect"
	"testing"
)

func TestSegmentBoundaries(t *testing.T) {
	series := []float64{100, 120, 114, 120, 180, 90, 112}
	v, n, e := SegmentEvents(series)
	if e != nil || n.Checks != n.Reached+n.Stalled+n.Unknown || n.Available+n.Outside+n.Missing != n.Positions || n.Positions != 24*n.Anchors {
		t.Fatal(e, n)
	}
	found := func(a, b, dd, levels, confirmed int) bool {
		for _, r := range v.Rallies {
			if r.Start == a && r.Peak == b {
				for _, c := range r.Cuts {
					if c == (Cut{dd, levels, confirmed}) {
						return true
					}
				}
			}
		}
		return false
	}
	if !found(0, 1, 5, 1, 2) || !found(0, 4, 10, 4, 5) || !found(2, 4, 5, 3, 5) || !found(5, 6, 50, 1, -1) {
		t.Fatal(v.Rallies)
	}
	if n.Groups != 2 {
		t.Fatal(n)
	}
	if _, _, e = SegmentEvents([]float64{math.NaN()}); e == nil {
		t.Fatal("nan")
	}
	for _, data := range [][]float64{nil, {0, 0}, {1}, {1, 1.19999, 1}, {10, 9, 6, 2, 0}} {
		_, n, e = SegmentEvents(data)
		if e != nil || n.Rallies != 0 {
			t.Fatal(n, e)
		}
	}
}
func TestSegmentPauseAndMissing(t *testing.T) {
	v, n, e := SegmentEvents([]float64{100, 120, 121, 122, 121, 120, 121, 120, 119, 110})
	if e != nil {
		t.Fatal(e)
	}
	seen := false
	for _, p := range v.Pauses {
		if p.Days == 5 && p.First == 1 && p.Last == 3 && p.Peak == 3 && p.End == 8 {
			for _, key := range p.Keys {
				d, r, x := SegmentRule(key)
				if d == 5 && r == 20 && x == 2 {
					seen = true
				}
			}
		}
	}
	if !seen {
		t.Fatal(v.Pauses, n)
	}
	v, n, e = SegmentEvents([]float64{100, 120, 0, 120, 122.4, 120, 120})
	if e != nil || n.Stalled != 0 || n.Reached == 0 || n.Unknown == 0 || n.Missing == 0 || len(v.Pauses) > 0 {
		t.Fatal(e, n)
	}
	if len(v.Highs) != 2 || v.Highs[0].Windows[0] != (Window{4, 4}) {
		t.Fatal(v.Highs)
	}
}

// Independent single-rule oracle: revisit every eligible high, scan the
// entire future window and merge only intervals for this rule.
func TestSegmentGridAgainstOracle(t *testing.T) {
	g := TrainingGrid()
	if len(g.Rise)*len(g.Drawdown) != 80 || len(g.Continuation)*len(g.Days) != 63 || len(g.Offsets) != 24 {
		t.Fatal(g)
	}
	rng := rand.New(rand.NewPCG(10, 21))
	for trial := 0; trial < 6; trial++ {
		p := make([]float64, 205)
		for i := range p {
			if rng.IntN(12) != 0 {
				p[i] = float64(10 + rng.IntN(120))
			}
		}
		v, n, e := SegmentEvents(p)
		if e != nil {
			t.Fatal(e)
		}
		var wantRises, wantChecks, up, flat, missing int
		type pair struct{ a, b int }
		type pauseKey struct{ key, days int }
		want := map[pauseKey][]pair{}
		got := map[pauseKey][]pair{}
		for _, a := range v.Pauses {
			for _, k := range a.Keys {
				key := pauseKey{k, a.Days}
				got[key] = append(got[key], pair{a.First, a.Last})
			}
		}
		for di, dd := range g.Drawdown {
			for ri, minRise := range g.Rise {
				i := 0
				for i < len(p) {
					if p[i] == 0 {
						i++
						continue
					}
					lo, top := i, i
					j := i + 1
					for ; j < len(p); j++ {
						if p[j] == 0 {
							continue
						}
						if 100*p[j] <= float64(100-dd)*p[top] {
							break
						}
						if p[j] < p[lo] {
							lo = j
							top = j
						}
						if p[j] > p[top] {
							top = j
						}
					}
					if p[top]*100 >= p[lo]*float64(100+minRise) {
						wantRises++
						prev := p[lo]
						for h := lo + 1; h <= top; h++ {
							if p[h] <= prev {
								continue
							}
							prev = p[h]
							if prev*100 < p[lo]*float64(100+minRise) {
								continue
							}
							for _, days := range g.Days {
								for xi, x := range g.Continuation {
									wantChecks++
									hit, gap := false, false
									for d := h + 1; d <= h+days; d++ {
										if d >= len(p) || p[d] == 0 {
											gap = true
											continue
										}
										if p[d]*100 >= prev*float64(100+x) {
											hit = true
											break
										}
									}
									if hit {
										up++
										continue
									}
									if gap {
										missing++
										continue
									}
									flat++
									key := pauseKey{(10*di+ri)*7 + xi, days}
									seq := want[key]
									if len(seq) == 0 || seq[len(seq)-1].b+days < h {
										seq = append(seq, pair{h, h})
									} else {
										seq[len(seq)-1].b = h
									}
									want[key] = seq
								}
							}
						}
					}
					if j == len(p) {
						break
					}
					i = top + 1
				}
			}
		}
		if n.RawRallies != wantRises || n.Checks != wantChecks || n.Reached != up || n.Stalled != flat || n.Unknown != missing || !reflect.DeepEqual(want, got) {
			t.Fatalf("trial=%d actual=%+v want=%d/%d/%d/%d/%d", trial, n, wantRises, wantChecks, up, flat, missing)
		}
	}
}
