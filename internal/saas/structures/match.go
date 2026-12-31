package structures

// Only comparable new episodes are counted. Intervals below resample months
// in contiguous three-month blocks, not stock-days. They describe stability
// on the observed training panel, not formal significance or a holdout test.
type Delta struct {
	N, NoControl, Dates, Months, Stocks, Smallest, Lost int
	Observed                                            Count
	Expected, Day, Month, Stock                         [3]float64
	WorstYear, BestYear, Low, Median, High              [2]float64
	Years                                               [5]int
	Edges                                               [5][2]float64
	Blocks                                              int
}
type Timing struct {
	ID                                                                     string
	Full, UnknownRisk, UnknownBreakout, FirstDayN, FirstTenN, TriggerDates int
	Distribution                                                           Count
	EffectiveDays                                                          float64
	Broad, Joint, Context                                                  Delta
}
