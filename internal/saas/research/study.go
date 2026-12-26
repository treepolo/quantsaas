package research

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"math"
	core "quantsaas/internal/researchcore"
	"quantsaas/internal/saas/store"
	"slices"
	"sort"
	"strings"
)

type Window struct {
	Time     int64   `json:"time"`
	Excess   float64 `json:"excess"`
	Drawdown float64 `json:"drawdown"`
}
type Point struct {
	Leveraged  *float64  `json:"leveraged,omitempty"`
	Joint      *Metrics  `json:"joint,omitempty"`
	Other      *Point    `json:"other,omitempty"`
	Index      int       `json:"index"`
	Values     []any     `json:"values"`
	Instrument string    `json:"instrument"`
	Excess     float64   `json:"excess"`
	Drawdown   float64   `json:"drawdown"`
	Annual     float64   `json:"annual"`
	Trades     int       `json:"trades"`
	Wealth     float64   `json:"wealth"`
	Pareto     bool      `json:"pareto"`
	Outcome    string    `json:"outcome,omitempty"`
	Error      string    `json:"error,omitempty"`
	Analysis   *Analysis `json:"analysis,omitempty"`
	Windows    []Window  `json:"windows"`
	Start      int64     `json:"start_time_ms"`
	End        int64     `json:"end_time_ms"`
}
type Report struct {
	Historical bool    `json:"historical,omitempty"`
	MarketHash string  `json:"market_hash"`
	ID         string  `json:"id"`
	Total      int     `json:"total"`
	Done       int     `json:"done"`
	Points     []Point `json:"points"`
	Exact      string  `json:"total_exact,omitempty"`
	Axes       []Axis  `json:"axes"`
}
type Evaluation struct {
	Effective  *core.Plan  `json:"effective,omitempty"`
	Score      Point       `json:"score"`
	Instrument string      `json:"instrument"`
	Analysis   *Analysis   `json:"analysis,omitempty"`
	Result     core.Result `json:"result"`
}
type Detail struct {
	Warm       int          `json:"warm,omitempty"`
	MarketHash string       `json:"market_hash"`
	Historical bool         `json:"historical,omitempty"`
	Plan       core.Plan    `json:"plan"`
	Results    []Evaluation `json:"results"`
	ID         string       `json:"id"`
}
type Study struct {
	Train        map[string][]core.Bar
	Spans        map[string]Span
	ResolvedWarm int
	Alternate    *Study
	Historical   bool
	MarketHash   string
	Design
	ID   string
	Bars map[string][]core.Bar
}

func NewStudy(q Request, bars map[string][]core.Bar) (*Study, error) {
	return OpenStudy(q, bars, "")
}

// Only an exact match of the original request and every bar permits historical replay.
func OpenStudy(q Request, bars map[string][]core.Bar, digest string) (*Study, error) {
	n := math.MaxInt
	seen := map[string]bool{}
	if len(q.Instruments) == 0 || len(q.Instruments) > 32 {
		return nil, errors.New("請選擇 1 至 32 個標的")
	}
	for _, inst := range q.Instruments {
		if seen[inst] || inst == "" {
			return nil, errors.New("標的重複或空白")
		}
		seen[inst] = true
		rows := bars[inst]
		if q.Holdout < 0 || q.Holdout >= len(rows) {
			return nil, fmt.Errorf("%s 缺少可研究行情", inst)
		}
		n = min(n, len(rows)-q.Holdout)
	}
	train, e := selection(q, bars)
	if e != nil {
		return nil, e
	}
	for _, b := range train {
		n = min(n, len(b))
	}
	tq := q
	tq.Holdout = 0
	tq, e = thresholds(tq, train)
	q.Axes = tq.Axes
	if e != nil {
		return nil, e
	}
	d, e := NewDesign(q, n)
	if e != nil {
		return nil, e
	}
	d.Start = max(q.Start, 0)
	// Use a common warm-up boundary across candidates, independent of the sampled order.
	warm := 0
	if d.Start == 0 || q.Joint != nil {
		for _, a := range d.Axes {
			if strings.HasSuffix(a.Path, ".period") || strings.HasSuffix(a.Path, ".lag") {
				for _, v := range a.Values {
					if x, ok := v.(float64); ok {
						if x > float64(n) {
							return nil, errors.New("指標所需暖機期間超出可用資料")
						}
						warm = max(warm, int(x))
					}
				}
			}
		}
		if warm > 0 && q.Joint == nil {
			if warm > n-2 {
				return nil, errors.New("暖機後不足兩根，請調整期間")
			}
			for _, key := range d.Instruments {
				d.Start = max(d.Start, bars[key][warm].Time*1000)
			}
		}
	}
	h := sha256.New()
	enc := json.NewEncoder(h)
	spec := d.Request
	spec.Budget = 0
	spec.MarketHash = ""
	if e = enc.Encode(bars); e != nil {
		return nil, e
	}
	market := fmt.Sprintf("%x", h.Sum(nil))
	if q.MarketHash != "" && market != q.MarketHash {
		return nil, errors.New("行情內容已變更，請解除行情鎖定後另算")
	}
	for _, version := range []string{"daily-v7", "daily-v6"} {
		h.Reset()
		if e = enc.Encode([]any{version, spec, bars}); e != nil {
			return nil, e
		}
		id := fmt.Sprintf("%x", h.Sum(nil))
		if digest == "" || digest == id {
			s := &Study{Design: d, ID: id, Bars: bars, Historical: version == "daily-v6", MarketHash: market, Train: train}
			if q.Joint != nil {
				s.Train = map[string][]core.Bar{}
				if e := s.split(train, warm); e != nil {
					return nil, e
				}
				alt := *s
				j := *q.Joint
				if j.Period == "full" {
					j.Period = "common"
				} else {
					j.Period = "full"
				}
				alt.Joint = &j
				alt.Train = map[string][]core.Bar{}
				if err := alt.split(train, warm); err == nil {
					s.Alternate = &alt
				} else if j.Period == "full" {
					return nil, err
				}
			}
			return s, nil
		}
	}
	return nil, errors.New("行情或設定已改變，請重新研究後再選點")
}

func (s *Study) plan(index int) (core.Plan, []any, error) {
	p, v, e := s.Candidate(index)
	if s.Start > 0 {
		p.Start = (s.Start + 999) / 1000
	}
	return p, v, e
}
func (s *Study) training(p core.Plan) core.Plan {
	// A training boundary is a valuation, never the end of a continuous position.
	if !s.Historical && (s.Holdout > 0 || s.Joint != nil && s.Joint.Cutoff > 0) {
		p.End = "mark"
	}
	return p
}
func (s *Study) simulate(p core.Plan, bars []core.Bar) (core.Result, error) {
	if s.Historical {
		return core.Run(p, bars)
	}
	return core.RunStudy(p, bars)
}
func (s *Study) Detail(index int) (Detail, error) {
	p, values, e := s.plan(index)
	if e != nil {
		return Detail{}, e
	}
	out := Detail{Warm: s.ResolvedWarm, MarketHash: s.MarketHash, Historical: s.Historical, Plan: p, ID: s.ID}
	for _, inst := range s.Instruments {
		p := s.market(p, inst)
		hold := s.hold(inst)
		bars := s.Bars[inst]
		if hold == 0 {
			bars = s.trainingBars(inst)
		}
		r, e := s.simulate(p, bars)
		if e != nil {
			return Detail{}, fmt.Errorf("%s %w", inst, e)
		}
		a, err := analyzeVersion(p, bars, r, s.Window, hold, s.Historical)
		if err != nil {
			return Detail{}, err
		}
		scoreResult := r
		if hold > 0 {
			scoreResult, e = s.simulate(s.training(p), s.trainingBars(inst))
			if e != nil {
				return Detail{}, fmt.Errorf("%s %w", inst, e)
			}
			if !s.Historical {
				n := len(scoreResult.Points)
				cut := r.Points[n-1].Time
				events := sort.Search(len(r.Events), func(i int) bool { return r.Events[i].Time > cut })
				ledgers := sort.Search(len(r.Ledgers), func(i int) bool { return r.Ledgers[i].Time > cut })
				changes := sort.Search(len(r.Changes), func(i int) bool { return r.Changes[i].Time > cut })
				if !slices.Equal(r.Points[:n], scoreResult.Points) || !slices.Equal(r.Events[:events], scoreResult.Events) ||
					!slices.Equal(r.Ledgers[:ledgers], scoreResult.Ledgers) || !slices.Equal(r.Changes[:changes], scoreResult.Changes) {
					return Detail{}, fmt.Errorf("%s 訓練與全期逐筆路徑不一致", inst)
				}
				if a.Holdout != nil {
					a.Holdout.Train = scoreResult.Excess
				}
			}
		}
		score := Point{Index: index, Instrument: inst, Values: values}
		score.measure(scoreResult)
		if s.Joint != nil {
			score.benchmark(p, s.trainingBars(inst))
		}
		ev := Evaluation{Score: score, Instrument: inst, Result: r, Analysis: a}
		if s.Joint != nil {
			ev.Effective = &p
		}
		out.Results = append(out.Results, ev)
	}
	return out, nil
}
func (s *Study) windows(p core.Plan, b []core.Bar, r core.Result) ([]Window, error) {
	out := []Window{}
	if s.Window < 2 {
		return out, nil
	}
	for start := 0; start+1 < len(r.Points); {
		end := min(start+s.Window-1, len(r.Points)-1)
		a, z := r.Points[start], r.Points[end]
		w := Window{Time: z.Time * 1000}
		if start == 0 && !s.Historical {
			a.Equity = p.Initial
			if a.Equity == 0 {
				a.Equity = 100
			}
		}
		if s.Independent {
			p.Start = a.Time
			part, e := s.simulate(p, b[:len(b)-len(r.Points)+end+1])
			if e != nil {
				return nil, e
			}
			w.Excess = part.Excess
			w.Drawdown = part.MaxDrawdown
		} else {
			if a.Equity <= 0 {
				break
			}
			rate := 365.25 * 86400 / float64(z.Time-a.Time)
			w.Excess = math.Pow(z.Equity/a.Equity, rate) - math.Pow(z.Benchmark/a.Benchmark, rate)
			if math.IsNaN(w.Excess) || math.IsInf(w.Excess, 0) {
				return nil, errors.New("切窗年化超出數值範圍")
			}
			peak := a.Equity
			for _, x := range r.Points[start : end+1] {
				peak = max(peak, x.Equity)
				w.Drawdown = max(w.Drawdown, 1-x.Equity/peak)
			}
		}
		out = append(out, w)
		start = end
	}
	return out, nil
}
func (x *Point) measure(r core.Result) {
	x.Trades = r.Trades
	x.Annual = r.Annual
	x.Excess = r.Excess
	x.Drawdown = r.MaxDrawdown
	x.Start = r.Points[0].Time * 1000
	x.End = r.Points[len(r.Points)-1].Time * 1000
	x.Wealth = r.Points[len(r.Points)-1].Equity
}
func (s *Study) evaluate(index int) []Point {
	plan, values, planErr := s.plan(index)
	out := make([]Point, 0, len(s.Instruments))
	for _, key := range s.Instruments {
		x := Point{Index: index, Instrument: key, Values: values, Windows: []Window{}}
		b := s.trainingBars(key)
		plan := s.market(plan, key)
		err := planErr
		if err == nil {
			err = core.Validate(s.training(plan))
		}
		if err != nil {
			x.Outcome = "invalid"
		}
		if err == nil {
			var r core.Result
			r, err = s.simulate(s.training(plan), b)
			if err == nil {
				x.measure(r)
				if s.Joint != nil {
					x.benchmark(plan, b)
				}
				x.Windows, err = s.windows(plan, b, r)
				if err == nil {
					x.Analysis, err = analyzeVersion(plan, b, r, s.Window, 0, s.Historical)
				}
				if err == nil && s.MaxDrawdown != nil && x.Drawdown > *s.MaxDrawdown {
					x.Outcome = "constraint"
					err = errors.New("超過最大回撤限制")
				}
			}
		}
		if err != nil {
			if x.Outcome == "" {
				x.Outcome = "failed"
			}
			x.Error = err.Error()
			if x.Windows == nil {
				x.Windows = []Window{}
			}
		}
		classify(&x)
		out = append(out, x)
	}
	if s.Joint != nil {
		out[0].Joint = jointMetrics(out, s.Joint.Weights)
		if s.Alternate != nil {
			other := s.Alternate.evaluate(index)
			for i := range out {
				other[i].Analysis = nil
				out[i].Other = &other[i]
			}
		}
	}
	return out
}

func classify(p *Point) {
	if p.Outcome != "" {
		return
	}
	switch {
	case p.Error == "超過最大回撤限制":
		p.Outcome = "constraint"
	case p.Error != "":
		p.Outcome = "legacy_error"
	case p.Trades == 0:
		p.Outcome = "zero"
	default:
		p.Outcome = "valid"
	}
}

func (s *Study) safeEvaluate(index int) (rows []Point) {
	defer func() {
		if v := recover(); v != nil {
			rows = nil
			var values = []any{}
			for _, key := range s.Instruments {
				rows = append(rows, Point{Index: index, Instrument: key, Values: values, Outcome: "failed", Error: fmt.Sprintf("候選計算異常 (%T)", v)})
			}
		}
	}()
	return s.evaluate(index)
}

// Compare only like-for-like instruments and periods. Tied points are all retained.
func frontier(points []Point) {
	type group struct {
		instrument string
		start, end int64
	}
	groups := map[group][]*Point{}
	for i := range points {
		p := &points[i]
		p.Pareto = false
		if p.Error == "" {
			k := group{p.Instrument, p.Start, p.End}
			groups[k] = append(groups[k], p)
		}
	}
	for _, g := range groups {
		sort.Slice(g, func(i, j int) bool {
			if g[i].Drawdown == g[j].Drawdown {
				return g[i].Excess > g[j].Excess
			}
			return g[i].Drawdown < g[j].Drawdown
		})
		best := math.Inf(-1)
		risk := math.Inf(1)
		for _, p := range g {
			if p.Excess > best || p.Excess == best && p.Drawdown == risk {
				p.Pareto = true
				best = p.Excess
				risk = p.Drawdown
			}
		}
	}
}
func (s *Study) Run(ctx context.Context, db *gorm.DB, owner uint) (Report, error) {
	return s.compute(ctx, db, owner, nil, false)
}

type Execution struct {
	Target   int
	Progress func(*gorm.DB, int, int) error
}

func (s *Study) ExactTotal() string {
	if s.jump != nil {
		return s.space.String()
	}
	return ""
}
func (s *Study) Background(ctx context.Context, db *gorm.DB, owner uint, run Execution) (Report, error) {
	return s.compute(ctx, db, owner, &run, true)
}
func (s *Study) Compact(ctx context.Context, db *gorm.DB, owner uint) (Report, error) {
	return s.compute(ctx, db, owner, nil, true)
}
func (s *Study) compute(ctx context.Context, db *gorm.DB, owner uint, run *Execution, compact bool) (Report, error) {
	if s.Historical && s.Budget >= 0 {
		return Report{}, errors.New("歷史計分僅供查閱，請還原設定另算")
	}
	out := Report{Historical: s.Historical, MarketHash: s.MarketHash, ID: s.ID, Total: s.Total, Axes: s.Axes, Points: []Point{}}
	if s.jump != nil {
		out.Exact = s.space.String()
	}
	db = db.WithContext(ctx)
	sampler := newSampler(s)
	failures := 0
	wave := make([]Point, 0, waveSize*len(s.Instruments))
	accept := func(rows []Point) {
		for i := range rows {
			classify(&rows[i])
			if rows[i].Outcome == "failed" {
				failures++
			}
			if compact {
				rows[i].Analysis = nil
			}
			if run != nil {
				rows[i].Windows = nil
				rows[i].Values = nil
			}
		}
		if run == nil {
			out.Points = append(out.Points, rows...)
		}
		wave = append(wave, rows...)
		if len(wave) == cap(wave) {
			sampler.completed(wave)
			wave = wave[:0]
		}
	}
	for {
		var batch store.ResearchBatch
		query := db.Where("owner=? AND digest=? AND cursor>=?", owner, s.ID, out.Done).Order("cursor").Limit(1)
		if compact {
			query = query.Select("id", "cursor", "summary")
		}
		tx := query.Find(&batch)
		if tx.Error != nil {
			return out, tx.Error
		}
		if tx.RowsAffected == 0 {
			break
		}
		if compact {
			if len(batch.Summary) > 0 {
				batch.Data = batch.Summary
			} else if e := db.Select("data").First(&batch, batch.ID).Error; e != nil {
				return out, e
			}
		}
		if batch.Cursor != out.Done {
			return out, errors.New("快取進度不連續")
		}
		var rows []Point
		if e := json.Unmarshal(batch.Data, &rows); e != nil {
			return out, e
		}
		if len(rows) == 0 || len(rows)%len(s.Instruments) != 0 {
			return out, errors.New("快取筆數不符")
		}
		n := len(s.Instruments)
		for i := 0; i < len(rows); i += n {
			if out.Done >= s.Total {
				return out, errors.New("快取超出研究範圍")
			}
			index := sampler.next(out.Done)
			for j, key := range s.Instruments {
				if rows[i+j].Index != index || rows[i+j].Instrument != key {
					return out, errors.New("快取候選不一致")
				}
			}
			accept(rows[i : i+n])
			out.Done++
		}
	}
	budget := s.Budget
	if budget == 0 {
		budget = 128
	}
	end := min(s.Total, out.Done+max(0, min(budget, 1024)))
	if run != nil {
		end = min(run.Target, s.Total)
		if e := run.Progress(db, out.Done, failures); e != nil {
			return out, e
		}
	}
	batchEnd := out.Done
	for out.Done < end {
		if batchEnd == out.Done {
			batchEnd = out.Done + min(budget, end-out.Done)
		}
		start := out.Done
		stop := min(start+waveSize-start%waveSize, batchEnd)
		indices := make([]int, 0, stop-start)
		for out.Done < stop {
			indices = append(indices, sampler.next(out.Done))
			out.Done++
		}
		rows, e := s.wave(ctx, indices)
		if e != nil {
			return out, e
		}
		data, e := json.Marshal(rows)
		if e != nil {
			for i, p := range rows {
				if _, err := json.Marshal(p); err != nil {
					rows[i] = Point{Index: p.Index, Values: p.Values, Instrument: p.Instrument, Error: "計算結果無法編碼", Outcome: "failed"}
				}
			}
			data, e = json.Marshal(rows)
			if e != nil {
				return out, e
			}
		}
		batch := store.ResearchBatch{Owner: owner, Digest: s.ID, Cursor: start, Data: data}
		summary := slices.Clone(rows)
		for i := range summary {
			summary[i].Analysis = nil
		}
		batch.Summary, e = json.Marshal(summary)
		accept(rows)
		if e != nil {
			return out, e
		}
		e = db.Transaction(func(db *gorm.DB) error {
			tx := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&batch)
			if tx.Error != nil {
				return tx.Error
			}
			if tx.RowsAffected == 0 {
				return errors.New("同一研究進度已更新，請重新載入")
			}
			if run != nil {
				return run.Progress(db, out.Done, failures)
			}
			return nil
		})
		if e != nil {
			return out, e
		}
	}
	frontier(out.Points)
	return out, nil
}
