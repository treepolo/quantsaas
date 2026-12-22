package researchcore

type Bar struct {
	Time   int64   `json:"time"`
	Open   float64 `json:"open"`
	High   float64 `json:"high"`
	Low    float64 `json:"low"`
	Close  float64 `json:"close"`
	Volume float64 `json:"volume"`
}
type Input struct {
	Scale  float64 `json:"scale,omitempty"`
	Kind   string  `json:"kind"`
	Period int     `json:"period,omitempty"`
	Value  float64 `json:"value"`
	Lag    int     `json:"lag,omitempty"`
}
type Cond struct {
	Consecutive int       `json:"consecutive,omitempty"`
	First       bool      `json:"first,omitempty"`
	All         []Cond    `json:"all,omitempty"`
	Any         []Cond    `json:"any,omitempty"`
	Left        Input     `json:"left"`
	Right       Input     `json:"right"`
	Op          string    `json:"op,omitempty"`
	Weights     []float64 `json:"weights,omitempty"`
	Threshold   float64   `json:"threshold,omitempty"`
}
type Factor struct {
	Entry Cond `json:"entry"`
	Exit  Cond `json:"exit"`
}

// Transition rules execute in declared order. State zero denotes idle.
type Transition struct {
	From     int   `json:"from"`
	To       int   `json:"to"`
	When     Cond  `json:"when"`
	Continue bool  `json:"continue,omitempty"`
	MinBars  int   `json:"minBars,omitempty"`
	Cooldown int   `json:"cooldown,omitempty"`
	Reset    *Cond `json:"reset,omitempty"`
}
type Change struct {
	Time   int64 `json:"time"`
	Model  int   `json:"model"`
	Engine int   `json:"engine"`
	Rule   int   `json:"rule"`
	From   int   `json:"from"`
	To     int   `json:"to"`
}
type Engine struct {
	Scores      *ScorePair   `json:"scores,omitempty"`
	Transitions []Transition `json:"transitions,omitempty"`
	Factors     []Factor     `json:"factors"`
	EntryMode   string       `json:"entryMode"`
	ExitMode    string       `json:"exitMode"`
	Weight      float64      `json:"weight,omitempty"`
	BlockedBy   []int        `json:"blockedBy,omitempty"`
}
type Term struct {
	Engine  int     `json:"engine"`
	State   int     `json:"state,omitempty"`
	Require []int   `json:"require,omitempty"`
	Exclude []int   `json:"exclude,omitempty"`
	Share   float64 `json:"share"`
}
type Model struct {
	Terms   []Term   `json:"terms,omitempty"`
	Groups  [][]int  `json:"groups,omitempty"`
	Veto    []int    `json:"veto,omitempty"`
	Exempt  []int    `json:"exempt,omitempty"`
	Engines []Engine `json:"engines"`
	Mode    string   `json:"mode"`
	When    *Cond    `json:"when,omitempty"`
	Weight  float64  `json:"weight,omitempty"`
}
type Behavior struct {
	Leverage   float64 `json:"leverage"`
	Allocation float64 `json:"allocation"`
	Direction  string  `json:"direction,omitempty"`
	StopLoss   float64 `json:"stopLoss,omitempty"`
	TakeProfit float64 `json:"takeProfit,omitempty"`
	Trailing   float64 `json:"trailing,omitempty"`
	Cooldown   int     `json:"cooldown,omitempty"`
	Resume     string  `json:"resume,omitempty"`
	Path       string  `json:"path,omitempty"`
}

// Sizing applies an individual allocation and cap before the common behavior.
type Sizing struct {
	Allocation float64  `json:"allocation"`
	Cap        *float64 `json:"cap,omitempty"`
}
type Plan struct {
	Sleeves      []Sleeve `json:"sleeves,omitempty"`
	CapitalMode  string   `json:"capitalMode,omitempty"`
	Reserve      float64  `json:"reserve,omitempty"`
	Conflict     string   `json:"conflict,omitempty"`
	Handoff      string   `json:"handoff,omitempty"`
	HandoffBars  int      `json:"handoffBars,omitempty"`
	HandoffPower float64  `json:"handoffPower,omitempty"`
	// NegativeSignalsOnUnderlying preserves the allocation to the unmodified
	// underlying when an inverse vehicle has not been specified.
	NegativeSignalsOnUnderlying bool        `json:"negativeSignalsOnUnderlying,omitempty"`
	SeparateLegCosts            bool        `json:"separateLegCosts,omitempty"`
	PriceOnlyBenchmark          bool        `json:"priceOnlyBenchmark,omitempty"`
	Full                        *FullFill   `json:"full,omitempty"`
	TermTargets                 [][]float64 `json:"termTargets,omitempty"`
	Inverse                     *Product    `json:"inverse,omitempty"`
	InverseLeverage             float64     `json:"inverseLeverage,omitempty"`
	Warmup                      int         `json:"warmup,omitempty"`
	Product                     *Product    `json:"product,omitempty"`
	Balance                     *Balance    `json:"balance,omitempty"`
	Observers                   []Cond      `json:"observers,omitempty"`
	Sizing                      [][]Sizing  `json:"sizing,omitempty"`
	CommonCap                   *float64    `json:"commonCap,omitempty"`
	Trace                       bool        `json:"trace,omitempty"`
	Models                      []Model     `json:"models"`
	Behavior                    Behavior    `json:"behavior"`
	FeeRate                     float64     `json:"feeRate,omitempty"`
	Slippage                    float64     `json:"slippage,omitempty"`
	Initial                     float64     `json:"initial,omitempty"`
	Execution                   string      `json:"execution,omitempty"`
	Gap                         string      `json:"gap,omitempty"`
	Overlap                     string      `json:"overlap,omitempty"`
	End                         string      `json:"end,omitempty"`
	Start                       int64       `json:"start,omitempty"`
}
type Point struct {
	BeforeLiquidation float64 `json:"beforeLiquidation,omitempty"`
	NextTarget        float64 `json:"nextTarget"`
	Time              int64   `json:"time"`
	Equity            float64 `json:"equity"`
	Benchmark         float64 `json:"benchmark"`
	Exposure          float64 `json:"exposure"`
}
type Event struct {
	EquityBefore float64 `json:"equityBefore"`
	EquityAfter  float64 `json:"equityAfter"`
	Benchmark    float64 `json:"benchmark"`
	Time         int64   `json:"time"`
	Price        float64 `json:"price"`
	From         float64 `json:"from"`
	To           float64 `json:"to"`
	Fee          float64 `json:"fee"`
	Reason       string  `json:"reason"`
}
type Result struct {
	Ledgers     []Ledger `json:"ledgers,omitempty"`
	Changes     []Change `json:"changes,omitempty"`
	Annual      float64  `json:"annual"`
	Benchmark   float64  `json:"benchmark"`
	Excess      float64  `json:"excess"`
	MaxDrawdown float64  `json:"maxDrawdown"`
	Total       float64  `json:"total"`
	Trades      int      `json:"trades"`
	Points      []Point  `json:"points"`
	Events      []Event  `json:"events"`
}
