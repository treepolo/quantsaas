package structures

import u "quantsaas/internal/universe/structure"

// Each metric has an observable denominator. Returns are one-share path
// diagnostics. Annualized portfolio statistics cannot be derived from this report.
type Count [3]int

func (q Count) Total() int { return q[0] + q[1] + q[2] }

type Comparison struct {
	Matched, NoPeers int
	Hits             Count
	Base             [3]float64
}

func (x *Comparison) Add(fate int, group Count) {
	n := group.Total() - 1
	if n <= 0 {
		x.NoPeers++
		return
	}
	x.Matched++
	x.Hits[fate]++
	for k, v := range group {
		if k == fate {
			v--
		}
		x.Base[k] += float64(v) / float64(n)
	}
}

type Tally struct {
	Detections, Conflict, Unknown, Starts, Stops, Active, Eligible int
	Full                                                           Count
	Resolved                                                       [4]int
	Next, AtStart, AtPeak, AtPause                                 int
	SameStockYear, SameDate, Peers                                 Comparison
}
type Book struct {
	Buys, Closed, Profit, Loss, Open, EndGap, NoFill, Deferred, Pending, Partial, Missing, Uncertain, Cancelled, Days int
	Return, Positive, Negative, Fees, OpenMark, Adverse, Highest, Lowest                                              float64
	Clean, CleanWins, OffRally, OffLosses                                                                             int
	CleanReturn, OffReturn, OffLoss                                                                                   float64
}
type Capture struct {
	Spans, Groups, Observed, Participated, Missed, Positive, NearEntry, NearExit, NearBoth, GroupsSeen, GroupsTouched    int
	Sum, FirstQuartile, Median, ThirdQuartile, MissedRise, TotalRise, Weighted, EqualGroups, PeakDistance, EntryDistance float64
}
type Sample struct {
	Symbol, Signal, In, End, Out string
	Net, Costs, Worst, Best      float64
	Uncertain, Missing           bool
}
type Hit struct {
	Symbol, Start, Peak, Entry, Exit      string
	Fraction, Rise, EntryDelta, ExitDelta float64
	Missed                                bool
}
type Period struct {
	Observations Tally
	Trades       Book
}
type Result struct {
	ID, Setting                               string
	Total                                     Period
	Years                                     [5]Period
	Stocks, Trading, PositiveStocks, YearWins int
	Catch                                     Capture
	Best, Worst                               []Sample
	Precise, Miss                             []Hit
}
type Item struct {
	Rule   u.Rule
	Result Result
	Nearby []Result
}
type Coverage struct {
	From, To, Origin, Archive, Edition          string
	Stocks, Quotes, Spans, Groups, Rules, Tests int
}
type Meta struct {
	Round, Label, Parent, Notes string
	Coverage                    Coverage
}
