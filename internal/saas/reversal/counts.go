package reversal

import "math"

type Summary struct {
	Columns, Empty    int
	Signals, Eligible uint64
	Hits              [3]uint64
	Expected          [3]float64
	Fate              [4]uint64
	Exceeds           [3]int
	Annual            [5][3]uint64
	Rate, Surplus     [3]Aggregate
}
type Group struct {
	Family     int
	Name       string
	Directions [2]Summary
}
type Counts struct {
	Files  Files
	Groups [Families]Group
}

func (x *Summary) Add(id int, p Probe) {
	x.Columns++
	if p.Total == 0 {
		x.Empty++
	}
	x.Signals += uint64(p.Total)
	x.Eligible += uint64(p.Known)
	for k, v := range p.Fate {
		x.Fate[k] += uint64(v)
	}
	for k, h := range p.Hit {
		x.Hits[k] += uint64(h)
		e := float64(p.Expected[k])
		x.Expected[k] += e
		for yr, y := range p.Years {
			x.Annual[yr][k] += uint64(y[k])
		}
		if p.Known == 0 {
			continue
		}
		// Descriptive only. Never use this comparison for eligibility.
		if float64(h) > e {
			x.Exceeds[k]++
		}
		x.Rate[k].Add(float64(h)/float64(p.Known), id)
		x.Surplus[k].Add((float64(h)-e)/float64(p.Known), id)
	}
}
func (c *Counts) Check(a *Checkpoint) error {
	n := 0
	for j, p := range c.Groups {
		if p.Family != j || p.Name != Names[j] {
			return Err
		}
		for _, g := range p.Directions {
			n += g.Columns
			if g.Columns != a.Groups[j].Deltas[0][0].N || g.Eligible > g.Signals || g.Empty > g.Columns {
				return Err
			}
			for k, v := range g.Hits {
				var m uint64
				for _, yr := range g.Annual {
					m += yr[k]
				}
				if m != v || v > g.Eligible || math.IsNaN(g.Expected[k]) || g.Expected[k] < 0 || g.Rate[k].N > g.Columns {
					return Err
				}
			}
		}
	}
	if n != 2*Columns {
		return Err
	}
	return nil
}

const Results = Families + 2

type Coverage struct {
	SourceRun                                                                                uint
	Source, Edition, Archive, From, To                                                       string
	Stocks, Days, Quoted, Columns, Parameters, Cells, Directions, Windows, Scales, Contrasts int
	Roles                                                                                    [3]int
	Fates                                                                                    [4]int
	Names                                                                                    [Families]string
}

func (i Index) Coverage(id string) Coverage {
	return Coverage{SourceRun: 1, Source: Source, Edition: Edition, Archive: id, From: i.Calendar[Warm], To: i.Calendar[Days-1], Stocks: Stocks, Days: Days - Warm, Quoted: Quoted, Columns: Columns, Parameters: Single + Pairs*241, Cells: Cells, Directions: 2 * Columns, Windows: 63, Scales: 239, Contrasts: NP, Roles: i.Roles, Fates: i.Fates, Names: Names}
}
