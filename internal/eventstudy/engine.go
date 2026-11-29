package eventstudy

import (
	"fmt"
	"math"
	"sort"
)

const (
	TriggerWindowReturn     = "window_return"
	TriggerDrawdownFromHigh = "drawdown_from_high"
	TriggerReboundFromLow   = "rebound_from_low"

	DirectionUp   = "up"
	DirectionDown = "down"

	ScenarioUp      = "up"
	ScenarioDown    = "down"
	ScenarioPending = "pending"
)

type Bar struct {
	TimeMs int64   `json:"time_ms"`
	Open   float64 `json:"open"`
	High   float64 `json:"high"`
	Low    float64 `json:"low"`
	Close  float64 `json:"close"`
	Volume float64 `json:"volume,omitempty"`
}

type TriggerCondition struct {
	Kind         string  `json:"kind"`
	WindowBars   int     `json:"window_bars"`
	Direction    string  `json:"direction"`
	ThresholdPct float64 `json:"threshold_pct"`
}

type OutcomeConfig struct {
	UpThresholdPct   float64 `json:"up_threshold_pct"`
	DownThresholdPct float64 `json:"down_threshold_pct"`
	ReversalPct      float64 `json:"reversal_pct"`
	MaxLookaheadBars int     `json:"max_lookahead_bars"`
}

type BranchRule struct {
	Label        string  `json:"label,omitempty"`
	WindowBars   int     `json:"window_bars"`
	Direction    string  `json:"direction"`
	ThresholdPct float64 `json:"threshold_pct"`
}

type Request struct {
	Trigger  TriggerCondition `json:"trigger"`
	Outcome  OutcomeConfig    `json:"outcome"`
	Path     []BranchRule     `json:"path,omitempty"`
	Branches []BranchRule     `json:"branches,omitempty"`
}

type DistributionStats struct {
	Count  int     `json:"count"`
	Mean   float64 `json:"mean"`
	Median float64 `json:"median"`
	P25    float64 `json:"p25"`
	P75    float64 `json:"p75"`
	Min    float64 `json:"min"`
	Max    float64 `json:"max"`
}

type UpScenarioSummary struct {
	Count        int               `json:"count"`
	Probability  float64           `json:"probability"`
	HitBars      DistributionStats `json:"hit_bars"`
	PeakBars     DistributionStats `json:"peak_bars"`
	PeakGainPct  DistributionStats `json:"peak_gain_pct"`
	CompletedCnt int               `json:"completed_count"`
}

type DownScenarioSummary struct {
	Count                    int               `json:"count"`
	Probability              float64           `json:"probability"`
	HitBars                  DistributionStats `json:"hit_bars"`
	TroughBars               DistributionStats `json:"trough_bars"`
	MaxDropPct               DistributionStats `json:"max_drop_pct"`
	RecoveredTriggerCount    int               `json:"recovered_trigger_count"`
	RecoveredTriggerRate     float64           `json:"recovered_trigger_rate"`
	RecoverTriggerBars       DistributionStats `json:"recover_trigger_bars"`
	RecoveredWindowHighCount int               `json:"recovered_window_high_count"`
	RecoveredWindowHighRate  float64           `json:"recovered_window_high_rate"`
	RecoverWindowHighBars    DistributionStats `json:"recover_window_high_bars"`
}

type MiniPoint struct {
	Offset int     `json:"offset"`
	TimeMs int64   `json:"time_ms"`
	RelPct float64 `json:"rel_pct"`
}

type EventOutcome struct {
	EventID               int         `json:"event_id"`
	OriginIndex           int         `json:"origin_index"`
	OriginTimeMs          int64       `json:"origin_time_ms"`
	AnchorIndex           int         `json:"anchor_index"`
	AnchorTimeMs          int64       `json:"anchor_time_ms"`
	AnchorPrice           float64     `json:"anchor_price"`
	TriggerMovePct        float64     `json:"trigger_move_pct"`
	WindowHighPrice       float64     `json:"window_high_price"`
	Scenario              string      `json:"scenario"`
	HitBars               int         `json:"hit_bars"`
	ExtremeBars           int         `json:"extreme_bars"`
	ExtremeMovePct        float64     `json:"extreme_move_pct"`
	WaveCompleted         bool        `json:"wave_completed"`
	RecoveredTrigger      bool        `json:"recovered_trigger"`
	RecoverTriggerBars    int         `json:"recover_trigger_bars"`
	RecoveredWindowHigh   bool        `json:"recovered_window_high"`
	RecoverWindowHighBars int         `json:"recover_window_high_bars"`
	MiniSeries            []MiniPoint `json:"mini_series,omitempty"`
}

type NodeSummary struct {
	Label        string              `json:"label"`
	SampleCount  int                 `json:"sample_count"`
	ParentCount  int                 `json:"parent_count"`
	MatchRate    float64             `json:"match_rate"`
	PendingCount int                 `json:"pending_count"`
	PendingProb  float64             `json:"pending_probability"`
	Up           UpScenarioSummary   `json:"up"`
	Down         DownScenarioSummary `json:"down"`
}

type BranchResult struct {
	Rule    BranchRule     `json:"rule"`
	Summary NodeSummary    `json:"summary"`
	Events  []EventOutcome `json:"events"`
}

type Response struct {
	BarCount   int            `json:"bar_count"`
	FirstMs    int64          `json:"first_time_ms"`
	LastMs     int64          `json:"last_time_ms"`
	PathLabels []string       `json:"path_labels"`
	Current    NodeSummary    `json:"current"`
	Events     []EventOutcome `json:"events"`
	Branches   []BranchResult `json:"branches"`
	Unmatched  *NodeSummary   `json:"unmatched,omitempty"`
}

type anchorEvent struct {
	eventID         int
	originIndex     int
	anchorIndex     int
	anchorPrice     float64
	triggerMovePct  float64
	windowHighPrice float64
}

func ValidateRequest(req Request) error {
	switch req.Trigger.Kind {
	case TriggerWindowReturn, TriggerDrawdownFromHigh, TriggerReboundFromLow:
	default:
		return fmt.Errorf("不支援的起始事件類型: %s", req.Trigger.Kind)
	}
	if req.Trigger.WindowBars < 1 {
		return fmt.Errorf("起始事件窗口根數必須大於等於 1")
	}
	if req.Trigger.Direction != DirectionUp && req.Trigger.Direction != DirectionDown {
		return fmt.Errorf("起始事件方向必須為 up 或 down")
	}
	if req.Trigger.ThresholdPct <= 0 || math.IsNaN(req.Trigger.ThresholdPct) || math.IsInf(req.Trigger.ThresholdPct, 0) {
		return fmt.Errorf("起始事件幅度門檻必須大於 0")
	}
	if req.Outcome.UpThresholdPct <= 0 || req.Outcome.DownThresholdPct <= 0 {
		return fmt.Errorf("後續漲跌門檻皆必須大於 0")
	}
	if req.Outcome.ReversalPct < 0 || math.IsNaN(req.Outcome.ReversalPct) {
		return fmt.Errorf("波段反轉止步門檻不可為負")
	}
	if req.Outcome.MaxLookaheadBars < 0 {
		return fmt.Errorf("最大觀察根數不可為負")
	}
	for i, step := range req.Path {
		if err := validateBranchRule(step); err != nil {
			return fmt.Errorf("路徑條件 #%d 無效: %w", i+1, err)
		}
	}
	for i, br := range req.Branches {
		if err := validateBranchRule(br); err != nil {
			return fmt.Errorf("分支條件 #%d 無效: %w", i+1, err)
		}
	}
	return nil
}

func validateBranchRule(rule BranchRule) error {
	if rule.WindowBars < 1 {
		return fmt.Errorf("分支觀察根數必須大於等於 1")
	}
	if rule.Direction != DirectionUp && rule.Direction != DirectionDown {
		return fmt.Errorf("分支方向必須為 up 或 down")
	}
	if rule.ThresholdPct <= 0 || math.IsNaN(rule.ThresholdPct) || math.IsInf(rule.ThresholdPct, 0) {
		return fmt.Errorf("分支幅度門檻必須大於 0")
	}
	return nil
}

// Analyze executes O(N) edge-triggered event detection, wave-threshold forward
// outcome evaluation, and multi-stage conditional branching in memory.
func Analyze(bars []Bar, req Request) (Response, error) {
	if err := ValidateRequest(req); err != nil {
		return Response{}, err
	}
	if len(bars) < 2 {
		return Response{}, fmt.Errorf("K 線筆數不足，至少需要 2 根")
	}

	outcomeCfg := req.Outcome
	if outcomeCfg.ReversalPct == 0 {
		outcomeCfg.ReversalPct = math.Min(outcomeCfg.UpThresholdPct, outcomeCfg.DownThresholdPct)
	}

	rootAnchors := detectTriggerEvents(bars, req.Trigger)
	rootLabel := formatTriggerLabel(req.Trigger)
	pathLabels := []string{rootLabel}

	currentAnchors := rootAnchors
	parentCount := len(rootAnchors)
	currentLabel := rootLabel

	for _, step := range req.Path {
		parentCount = len(currentAnchors)
		currentAnchors, _ = filterBranchAnchors(bars, currentAnchors, step)
		lbl := formatBranchLabel(step)
		pathLabels = append(pathLabels, lbl)
		currentLabel = lbl
	}

	currentEvents := evaluateAll(bars, currentAnchors, outcomeCfg, true)
	currentSummary := summarize(currentLabel, currentEvents, parentCount)

	branchResults := make([]BranchResult, 0, len(req.Branches))
	matchedIDs := make(map[int]bool, len(currentAnchors))
	for _, rule := range req.Branches {
		matched, _ := filterBranchAnchors(bars, currentAnchors, rule)
		for _, a := range matched {
			matchedIDs[a.eventID] = true
		}
		evList := evaluateAll(bars, matched, outcomeCfg, false)
		lbl := formatBranchLabel(rule)
		rCopy := rule
		rCopy.Label = lbl
		branchResults = append(branchResults, BranchResult{
			Rule:    rCopy,
			Summary: summarize(lbl, evList, len(currentAnchors)),
			Events:  evList,
		})
	}

	var unmatchedSummary *NodeSummary
	if len(req.Branches) > 0 && len(currentAnchors) > 0 {
		unmatched := make([]anchorEvent, 0, len(currentAnchors))
		for _, a := range currentAnchors {
			if !matchedIDs[a.eventID] {
				unmatched = append(unmatched, a)
			}
		}
		evList := evaluateAll(bars, unmatched, outcomeCfg, false)
		s := summarize("未觸發以上任一分支", evList, len(currentAnchors))
		unmatchedSummary = &s
	}

	return Response{
		BarCount:   len(bars),
		FirstMs:    bars[0].TimeMs,
		LastMs:     bars[len(bars)-1].TimeMs,
		PathLabels: pathLabels,
		Current:    currentSummary,
		Events:     currentEvents,
		Branches:   branchResults,
		Unmatched:  unmatchedSummary,
	}, nil
}

// detectTriggerEvents scans bars in O(N) using monotonic deques for rolling
// high/low and edge-trigger deduplication (only re-arms after state clears).
func detectTriggerEvents(bars []Bar, cond TriggerCondition) []anchorEvent {
	n := len(bars)
	w := cond.WindowBars
	events := make([]anchorEvent, 0, 32)

	// Monotonic deques storing indices for rolling max High and rolling min Low
	// over window [i-w, i] (inclusive, w+1 bars; or i-w..i).
	maxDeque := make([]int, 0, w+2)
	minDeque := make([]int, 0, w+2)
	maxHead := 0
	minHead := 0

	inState := false
	nextID := 1

	for i := 0; i < n; i++ {
		// Push i into maxDeque (decreasing High)
		for len(maxDeque) > maxHead && bars[maxDeque[len(maxDeque)-1]].High <= bars[i].High {
			maxDeque = maxDeque[:len(maxDeque)-1]
		}
		maxDeque = append(maxDeque, i)
		for maxHead < len(maxDeque) && maxDeque[maxHead] < i-w {
			maxHead++
		}

		// Push i into minDeque (increasing Low)
		for len(minDeque) > minHead && bars[minDeque[len(minDeque)-1]].Low >= bars[i].Low {
			minDeque = minDeque[:len(minDeque)-1]
		}
		minDeque = append(minDeque, i)
		for minHead < len(minDeque) && minDeque[minHead] < i-w {
			minHead++
		}

		// Periodically compact deque heads to keep memory O(W)
		if maxHead > 1024 && maxHead*2 > len(maxDeque) {
			maxDeque = append(maxDeque[:0], maxDeque[maxHead:]...)
			maxHead = 0
		}
		if minHead > 1024 && minHead*2 > len(minDeque) {
			minDeque = append(minDeque[:0], minDeque[minHead:]...)
			minHead = 0
		}

		if i < w || bars[i].Close <= 0 {
			continue
		}

		windowHigh := bars[maxDeque[maxHead]].High
		windowLow := bars[minDeque[minHead]].Low

		var movePct float64
		valid := false
		switch cond.Kind {
		case TriggerWindowReturn:
			base := bars[i-w].Close
			if base > 0 {
				movePct = (bars[i].Close - base) / base * 100
				valid = true
			}
		case TriggerDrawdownFromHigh:
			if windowHigh > 0 {
				movePct = (bars[i].Close - windowHigh) / windowHigh * 100
				valid = true
			}
		case TriggerReboundFromLow:
			if windowLow > 0 {
				movePct = (bars[i].Close - windowLow) / windowLow * 100
				valid = true
			}
		}

		if !valid {
			continue
		}

		condMet := false
		if cond.Direction == DirectionDown {
			condMet = movePct <= -cond.ThresholdPct
		} else {
			condMet = movePct >= cond.ThresholdPct
		}

		if condMet && !inState {
			events = append(events, anchorEvent{
				eventID:         nextID,
				originIndex:     i,
				anchorIndex:     i,
				anchorPrice:     bars[i].Close,
				triggerMovePct:  round2(movePct),
				windowHighPrice: windowHigh,
			})
			nextID++
			inState = true
		} else if !condMet {
			inState = false
		}
	}
	return events
}

// filterBranchAnchors checks if each anchor event hits the branch threshold
// within [anchorIndex+1, anchorIndex+WindowBars]. First bar that touches the
// threshold becomes the new anchor (priced at that bar's close to avoid
// optimistic intraday fill assumptions).
func filterBranchAnchors(bars []Bar, anchors []anchorEvent, rule BranchRule) (matched []anchorEvent, unmatched []anchorEvent) {
	matched = make([]anchorEvent, 0, len(anchors))
	unmatched = make([]anchorEvent, 0, len(anchors))
	n := len(bars)

	for _, ev := range anchors {
		if ev.anchorPrice <= 0 || ev.anchorIndex >= n-1 {
			unmatched = append(unmatched, ev)
			continue
		}
		endIdx := ev.anchorIndex + rule.WindowBars
		if endIdx >= n {
			endIdx = n - 1
		}
		hitIdx := -1
		downTarget := ev.anchorPrice * (1 - rule.ThresholdPct/100)
		upTarget := ev.anchorPrice * (1 + rule.ThresholdPct/100)

		for j := ev.anchorIndex + 1; j <= endIdx; j++ {
			if rule.Direction == DirectionDown {
				if bars[j].Low <= downTarget {
					hitIdx = j
					break
				}
			} else {
				if bars[j].High >= upTarget {
					hitIdx = j
					break
				}
			}
		}

		if hitIdx >= 0 && bars[hitIdx].Close > 0 {
			nextEv := ev
			nextEv.anchorIndex = hitIdx
			nextEv.anchorPrice = bars[hitIdx].Close
			nextEv.triggerMovePct = round2((bars[hitIdx].Close - ev.anchorPrice) / ev.anchorPrice * 100)
			matched = append(matched, nextEv)
		} else {
			unmatched = append(unmatched, ev)
		}
	}
	return matched, unmatched
}

func evaluateAll(bars []Bar, anchors []anchorEvent, cfg OutcomeConfig, includeMini bool) []EventOutcome {
	out := make([]EventOutcome, 0, len(anchors))
	for _, a := range anchors {
		out = append(out, evaluateSingle(bars, a, cfg, includeMini))
	}
	return out
}

func evaluateSingle(bars []Bar, ev anchorEvent, cfg OutcomeConfig, includeMini bool) EventOutcome {
	n := len(bars)
	base := ev.anchorPrice
	res := EventOutcome{
		EventID:         ev.eventID,
		OriginIndex:     ev.originIndex,
		OriginTimeMs:    bars[ev.originIndex].TimeMs,
		AnchorIndex:     ev.anchorIndex,
		AnchorTimeMs:    bars[ev.anchorIndex].TimeMs,
		AnchorPrice:     base,
		TriggerMovePct:  ev.triggerMovePct,
		WindowHighPrice: ev.windowHighPrice,
		Scenario:        ScenarioPending,
	}

	if includeMini {
		res.MiniSeries = buildMiniSeries(bars, ev.anchorIndex, 15, 30)
	}

	if base <= 0 || ev.anchorIndex >= n-1 {
		return res
	}

	maxEnd := n - 1
	if cfg.MaxLookaheadBars > 0 && ev.anchorIndex+cfg.MaxLookaheadBars < maxEnd {
		maxEnd = ev.anchorIndex + cfg.MaxLookaheadBars
	}

	upTarget := base * (1 + cfg.UpThresholdPct/100)
	downTarget := base * (1 - cfg.DownThresholdPct/100)

	scenario := ScenarioPending
	hitIdx := -1
	for j := ev.anchorIndex + 1; j <= maxEnd; j++ {
		upHit := bars[j].High >= upTarget
		downHit := bars[j].Low <= downTarget
		if !upHit && !downHit {
			continue
		}
		if upHit && downHit {
			if bars[j].Close >= base {
				scenario = ScenarioUp
			} else {
				scenario = ScenarioDown
			}
		} else if upHit {
			scenario = ScenarioUp
		} else {
			scenario = ScenarioDown
		}
		hitIdx = j
		break
	}

	res.Scenario = scenario
	if scenario == ScenarioPending {
		return res
	}
	res.HitBars = hitIdx - ev.anchorIndex

	if scenario == ScenarioUp {
		peakPrice := bars[hitIdx].High
		peakIdx := hitIdx
		for j := hitIdx + 1; j <= maxEnd; j++ {
			if bars[j].High > peakPrice {
				peakPrice = bars[j].High
				peakIdx = j
			}
			if bars[j].Low <= peakPrice*(1-cfg.ReversalPct/100) {
				res.WaveCompleted = true
				break
			}
		}
		res.ExtremeBars = peakIdx - ev.anchorIndex
		res.ExtremeMovePct = round2((peakPrice - base) / base * 100)
		return res
	}

	// ScenarioDown: track trough until rebound >= ReversalPct (or recovery to base),
	// and continue scanning until trigger price and window high are recovered.
	troughPrice := bars[hitIdx].Low
	troughIdx := hitIdx
	waveDone := false
	for j := hitIdx + 1; j <= maxEnd; j++ {
		if !waveDone {
			if bars[j].Low < troughPrice {
				troughPrice = bars[j].Low
				troughIdx = j
			}
			if bars[j].High >= troughPrice*(1+cfg.ReversalPct/100) || bars[j].High >= base {
				waveDone = true
				res.WaveCompleted = true
			}
		}
		if !res.RecoveredTrigger && bars[j].High >= base {
			res.RecoveredTrigger = true
			res.RecoverTriggerBars = j - ev.anchorIndex
		}
		if !res.RecoveredWindowHigh && ev.windowHighPrice > 0 && bars[j].High >= ev.windowHighPrice {
			res.RecoveredWindowHigh = true
			res.RecoverWindowHighBars = j - ev.anchorIndex
		}
		if waveDone && res.RecoveredTrigger && (ev.windowHighPrice <= 0 || res.RecoveredWindowHigh) {
			break
		}
	}
	res.ExtremeBars = troughIdx - ev.anchorIndex
	res.ExtremeMovePct = round2((troughPrice - base) / base * 100)
	return res
}

func buildMiniSeries(bars []Bar, anchorIdx int, before int, after int) []MiniPoint {
	base := bars[anchorIdx].Close
	if base <= 0 {
		return nil
	}
	start := anchorIdx - before
	if start < 0 {
		start = 0
	}
	end := anchorIdx + after
	if end >= len(bars) {
		end = len(bars) - 1
	}
	pts := make([]MiniPoint, 0, end-start+1)
	for i := start; i <= end; i++ {
		pts = append(pts, MiniPoint{
			Offset: i - anchorIdx,
			TimeMs: bars[i].TimeMs,
			RelPct: round2((bars[i].Close - base) / base * 100),
		})
	}
	return pts
}

func summarize(label string, events []EventOutcome, parentCount int) NodeSummary {
	n := len(events)
	summary := NodeSummary{
		Label:       label,
		SampleCount: n,
		ParentCount: parentCount,
	}
	if parentCount > 0 {
		summary.MatchRate = round4(float64(n) / float64(parentCount))
	}
	if n == 0 {
		return summary
	}

	var (
		upHitBars, upPeakBars, upPeakGains                                []float64
		downHitBars, downTroughBars, downMaxDrops                         []float64
		recoverTriggerBars, recoverWindowHighBars                         []float64
		upCompleted, recoveredTriggerCount, recoveredWindowHighCount, pen int
	)

	for _, ev := range events {
		switch ev.Scenario {
		case ScenarioUp:
			upHitBars = append(upHitBars, float64(ev.HitBars))
			upPeakBars = append(upPeakBars, float64(ev.ExtremeBars))
			upPeakGains = append(upPeakGains, ev.ExtremeMovePct)
			if ev.WaveCompleted {
				upCompleted++
			}
		case ScenarioDown:
			downHitBars = append(downHitBars, float64(ev.HitBars))
			downTroughBars = append(downTroughBars, float64(ev.ExtremeBars))
			downMaxDrops = append(downMaxDrops, ev.ExtremeMovePct)
			if ev.RecoveredTrigger {
				recoveredTriggerCount++
				recoverTriggerBars = append(recoverTriggerBars, float64(ev.RecoverTriggerBars))
			}
			if ev.RecoveredWindowHigh {
				recoveredWindowHighCount++
				recoverWindowHighBars = append(recoverWindowHighBars, float64(ev.RecoverWindowHighBars))
			}
		default:
			pen++
		}
	}

	upCnt := len(upHitBars)
	downCnt := len(downHitBars)
	summary.PendingCount = pen
	summary.PendingProb = round4(float64(pen) / float64(n))

	summary.Up = UpScenarioSummary{
		Count:        upCnt,
		Probability:  round4(float64(upCnt) / float64(n)),
		HitBars:      calcDistribution(upHitBars),
		PeakBars:     calcDistribution(upPeakBars),
		PeakGainPct:  calcDistribution(upPeakGains),
		CompletedCnt: upCompleted,
	}

	downSummary := DownScenarioSummary{
		Count:                    downCnt,
		Probability:              round4(float64(downCnt) / float64(n)),
		HitBars:                  calcDistribution(downHitBars),
		TroughBars:               calcDistribution(downTroughBars),
		MaxDropPct:               calcDistribution(downMaxDrops),
		RecoveredTriggerCount:    recoveredTriggerCount,
		RecoverTriggerBars:       calcDistribution(recoverTriggerBars),
		RecoveredWindowHighCount: recoveredWindowHighCount,
		RecoverWindowHighBars:    calcDistribution(recoverWindowHighBars),
	}
	if downCnt > 0 {
		downSummary.RecoveredTriggerRate = round4(float64(recoveredTriggerCount) / float64(downCnt))
		downSummary.RecoveredWindowHighRate = round4(float64(recoveredWindowHighCount) / float64(downCnt))
	}
	summary.Down = downSummary
	return summary
}

func calcDistribution(values []float64) DistributionStats {
	n := len(values)
	if n == 0 {
		return DistributionStats{}
	}
	sorted := make([]float64, n)
	copy(sorted, values)
	sort.Float64s(sorted)

	sum := 0.0
	for _, v := range sorted {
		sum += v
	}
	return DistributionStats{
		Count:  n,
		Mean:   round2(sum / float64(n)),
		Median: round2(percentile(sorted, 0.50)),
		P25:    round2(percentile(sorted, 0.25)),
		P75:    round2(percentile(sorted, 0.75)),
		Min:    round2(sorted[0]),
		Max:    round2(sorted[n-1]),
	}
}

func percentile(sorted []float64, p float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n == 1 {
		return sorted[0]
	}
	pos := p * float64(n-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	if lo == hi {
		return sorted[lo]
	}
	frac := pos - float64(lo)
	return sorted[lo] + frac*(sorted[hi]-sorted[lo])
}

func formatTriggerLabel(c TriggerCondition) string {
	dirText := "下跌"
	if c.Direction == DirectionUp {
		dirText = "上漲"
	}
	switch c.Kind {
	case TriggerDrawdownFromHigh:
		return fmt.Sprintf("近 %d 根自高點回撤 ≥ %.1f%%", c.WindowBars, c.ThresholdPct)
	case TriggerReboundFromLow:
		return fmt.Sprintf("近 %d 根自低點反彈 ≥ %.1f%%", c.WindowBars, c.ThresholdPct)
	default:
		return fmt.Sprintf("近 %d 根累積%s ≥ %.1f%%", c.WindowBars, dirText, c.ThresholdPct)
	}
}

func formatBranchLabel(r BranchRule) string {
	if r.Label != "" {
		return r.Label
	}
	dirText := "再跌"
	if r.Direction == DirectionUp {
		dirText = "再漲"
	}
	return fmt.Sprintf("接下來 %d 根內%s ≥ %.1f%%", r.WindowBars, dirText, r.ThresholdPct)
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}
