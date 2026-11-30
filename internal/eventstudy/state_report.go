package eventstudy

import (
	"fmt"
	"math"
	"sort"
)

type StateReportRequest struct {
	AsOfIndex    int           `json:"as_of_index,omitempty"` // <=0 means latest bar
	Windows      []int         `json:"windows,omitempty"`     // default [5, 10, 20, 60]
	Outcome      OutcomeConfig `json:"outcome"`
	MinMovePct   float64       `json:"min_move_pct,omitempty"`   // minimum move % to query history (default 3.0)
	NextStepBars int           `json:"next_step_bars,omitempty"` // default 15
	NextStepPct  float64       `json:"next_step_pct,omitempty"`  // default 10.0
}

type WindowStateMetric struct {
	WindowBars          int     `json:"window_bars"`
	WindowReturnPct     float64 `json:"window_return_pct"`
	DrawdownFromHighPct float64 `json:"drawdown_from_high_pct"` // negative or 0
	ReboundFromLowPct   float64 `json:"rebound_from_low_pct"`   // positive or 0
	WindowHigh          float64 `json:"window_high"`
	WindowLow           float64 `json:"window_low"`
	BarsSinceHigh       int     `json:"bars_since_high"`
	BarsSinceLow        int     `json:"bars_since_low"`
	RangePositionPct    float64 `json:"range_position_pct"` // 0..100
}

type ActiveStateScenario struct {
	ID            string           `json:"id"`
	Title         string           `json:"title"`
	CurrentValue  float64          `json:"current_value_pct"`
	Trigger       TriggerCondition `json:"trigger"`
	Summary       NodeSummary      `json:"summary"`
	Branches      []BranchResult   `json:"branches"`
	RecentEvents  []EventOutcome   `json:"recent_events"`
	TotalEvents   int              `json:"total_events"`
	IsPrimary     bool             `json:"is_primary"`
}

type PrimaryDiagnosis struct {
	HasMatch         bool    `json:"has_match"`
	RegimeTag        string  `json:"regime_tag"` // e.g. "回撤壓力", "短線急彈", "區間震盪", "強勢突破"
	Headline         string  `json:"headline"`
	Detail           string  `json:"detail"`
	ScenarioID       string  `json:"scenario_id,omitempty"`
	SampleCount      int     `json:"sample_count"`
	UpProbability    float64 `json:"up_probability"`
	DownProbability  float64 `json:"down_probability"`
	MedianMaxDropPct float64 `json:"median_max_drop_pct"`
	MedianTroughBars float64 `json:"median_trough_bars"`
	MedianRecoverBar float64 `json:"median_recover_trigger_bars"`
}

type StateReportResponse struct {
	BarCount           int                   `json:"bar_count"`
	AsOfIndex          int                   `json:"as_of_index"`
	AsOfTimeMs         int64                 `json:"as_of_time_ms"`
	AsOfOpen           float64               `json:"as_of_open"`
	AsOfHigh           float64               `json:"as_of_high"`
	AsOfLow            float64               `json:"as_of_low"`
	AsOfClose          float64               `json:"as_of_close"`
	ConsecutiveBars    int                   `json:"consecutive_bars"` // >0 up streak, <0 down streak
	ConsecutiveMovePct float64               `json:"consecutive_move_pct"`
	Outcome            OutcomeConfig         `json:"outcome"`
	Metrics            []WindowStateMetric   `json:"metrics"`
	ActiveScenarios    []ActiveStateScenario `json:"active_scenarios"`
	Diagnosis          PrimaryDiagnosis      `json:"diagnosis"`
}

func DefaultStateReportRequest() StateReportRequest {
	return StateReportRequest{
		Windows: []int{5, 10, 20, 60},
		Outcome: OutcomeConfig{
			UpThresholdPct:   15,
			DownThresholdPct: 10,
			ReversalPct:      10,
			MaxLookaheadBars: 0,
		},
		MinMovePct:   3.0,
		NextStepBars: 15,
		NextStepPct:  10.0,
	}
}

func BuildStateReport(bars []Bar, req StateReportRequest) (*StateReportResponse, error) {
	if len(bars) < 30 {
		return nil, fmt.Errorf("K 線筆數不足（至少需 30 根才能產生當前市場狀態報告）")
	}

	asOf := req.AsOfIndex
	if asOf <= 0 || asOf >= len(bars) {
		asOf = len(bars) - 1
	}
	if asOf < 20 {
		return nil, fmt.Errorf("觀察基準日太早，歷史樣本不足")
	}

	windows := req.Windows
	if len(windows) == 0 {
		windows = []int{5, 10, 20, 60}
	}
	cleanWindows := make([]int, 0, len(windows))
	seenW := make(map[int]bool)
	for _, w := range windows {
		if w >= 2 && w <= asOf && !seenW[w] {
			seenW[w] = true
			cleanWindows = append(cleanWindows, w)
		}
	}
	sort.Ints(cleanWindows)
	if len(cleanWindows) == 0 {
		cleanWindows = []int{minInt(5, asOf), minInt(20, asOf)}
	}

	outcome := req.Outcome
	if outcome.UpThresholdPct <= 0 {
		outcome.UpThresholdPct = 15
	}
	if outcome.DownThresholdPct <= 0 {
		outcome.DownThresholdPct = 10
	}
	if outcome.ReversalPct <= 0 {
		outcome.ReversalPct = 10
	}
	minMove := req.MinMovePct
	if minMove <= 0 {
		minMove = 3.0
	}
	nextBars := req.NextStepBars
	if nextBars <= 0 {
		nextBars = 15
	}
	nextPct := req.NextStepPct
	if nextPct <= 0 {
		nextPct = 10.0
	}

	cur := bars[asOf]
	consecBars, consecMove := computeStreak(bars[:asOf+1])

	metrics := make([]WindowStateMetric, 0, len(cleanWindows))
	for _, w := range cleanWindows {
		metrics = append(metrics, computeWindowMetric(bars, asOf, w))
	}

	// Strictly use bars[:asOf] for historical matching so current unresolved bar is excluded.
	histBars := bars[:asOf]
	nextBranches := []BranchRule{
		{
			Label:        fmt.Sprintf("接下來 %d 根內再跌 %.0f%%", nextBars, nextPct),
			WindowBars:   nextBars,
			Direction:    DirectionDown,
			ThresholdPct: nextPct,
		},
		{
			Label:        fmt.Sprintf("接下來 %d 根內再漲 %.0f%%", nextBars, nextPct),
			WindowBars:   nextBars,
			Direction:    DirectionUp,
			ThresholdPct: nextPct,
		},
	}

	scenarios := make([]ActiveStateScenario, 0, len(metrics)*2)
	addScenario := func(id, title string, curVal float64, trig TriggerCondition) {
		res, err := Analyze(histBars, Request{
			Trigger:  trig,
			Outcome:  outcome,
			Branches: nextBranches,
		})
		if err != nil || res.Current.SampleCount == 0 {
			return
		}
		recent := res.Events
		if len(recent) > 12 {
			recent = recent[len(recent)-12:]
		}
		scenarios = append(scenarios, ActiveStateScenario{
			ID:           id,
			Title:        title,
			CurrentValue: round2(curVal),
			Trigger:      trig,
			Summary:      res.Current,
			Branches:     res.Branches,
			RecentEvents: recent,
			TotalEvents:  len(res.Events),
		})
	}

	for _, m := range metrics {
		// 1. Drawdown from window high
		if math.Abs(m.DrawdownFromHighPct) >= minMove {
			th := quantizeThreshold(math.Abs(m.DrawdownFromHighPct))
			addScenario(
				fmt.Sprintf("dd_%d", m.WindowBars),
				fmt.Sprintf("自 %d 根高點回撤 %.1f%%（比對歷史回撤 ≥ %.1f%%）", m.WindowBars, m.DrawdownFromHighPct, th),
				m.DrawdownFromHighPct,
				TriggerCondition{
					Kind:         TriggerDrawdownFromHigh,
					WindowBars:   m.WindowBars,
					Direction:    DirectionDown,
					ThresholdPct: th,
				},
			)
		}
		// 2. Rebound from window low
		if m.ReboundFromLowPct >= minMove {
			th := quantizeThreshold(m.ReboundFromLowPct)
			addScenario(
				fmt.Sprintf("rb_%d", m.WindowBars),
				fmt.Sprintf("自 %d 根低點反彈 +%.1f%%（比對歷史反彈 ≥ %.1f%%）", m.WindowBars, m.ReboundFromLowPct, th),
				m.ReboundFromLowPct,
				TriggerCondition{
					Kind:         TriggerReboundFromLow,
					WindowBars:   m.WindowBars,
					Direction:    DirectionUp,
					ThresholdPct: th,
				},
			)
		}
		// 3. Window return (up or down)
		if math.Abs(m.WindowReturnPct) >= minMove {
			dir := DirectionUp
			dirText := "上漲"
			if m.WindowReturnPct < 0 {
				dir = DirectionDown
				dirText = "下跌"
			}
			th := quantizeThreshold(math.Abs(m.WindowReturnPct))
			addScenario(
				fmt.Sprintf("ret_%d_%s", m.WindowBars, dir),
				fmt.Sprintf("近 %d 根%s %.1f%%（比對歷史%s ≥ %.1f%%）", m.WindowBars, dirText, m.WindowReturnPct, dirText, th),
				m.WindowReturnPct,
				TriggerCondition{
					Kind:         TriggerWindowReturn,
					WindowBars:   m.WindowBars,
					Direction:    dir,
					ThresholdPct: th,
				},
			)
		}
	}

	// Sort scenarios: prefer sufficient samples (>=5), then stronger absolute move.
	sort.SliceStable(scenarios, func(i, j int) bool {
		iGood := scenarios[i].Summary.SampleCount >= 5
		jGood := scenarios[j].Summary.SampleCount >= 5
		if iGood != jGood {
			return iGood
		}
		return math.Abs(scenarios[i].CurrentValue) > math.Abs(scenarios[j].CurrentValue)
	})

	diag := buildPrimaryDiagnosis(metrics, scenarios, outcome)
	if diag.ScenarioID != "" {
		for i := range scenarios {
			if scenarios[i].ID == diag.ScenarioID {
				scenarios[i].IsPrimary = true
				break
			}
		}
	}

	return &StateReportResponse{
		BarCount:           len(bars),
		AsOfIndex:          asOf,
		AsOfTimeMs:         cur.TimeMs,
		AsOfOpen:           cur.Open,
		AsOfHigh:           cur.High,
		AsOfLow:            cur.Low,
		AsOfClose:          cur.Close,
		ConsecutiveBars:    consecBars,
		ConsecutiveMovePct: round2(consecMove),
		Outcome:            outcome,
		Metrics:            metrics,
		ActiveScenarios:    scenarios,
		Diagnosis:          diag,
	}, nil
}

func computeStreak(bars []Bar) (int, float64) {
	n := len(bars)
	if n < 2 {
		return 0, 0
	}
	dir := 0
	if bars[n-1].Close > bars[n-2].Close {
		dir = 1
	} else if bars[n-1].Close < bars[n-2].Close {
		dir = -1
	} else {
		return 0, 0
	}
	streak := 1
	startIdx := n - 2
	for i := n - 2; i >= 1; i-- {
		if dir > 0 && bars[i].Close > bars[i-1].Close {
			streak++
			startIdx = i - 1
		} else if dir < 0 && bars[i].Close < bars[i-1].Close {
			streak++
			startIdx = i - 1
		} else {
			break
		}
	}
	base := bars[startIdx].Close
	move := 0.0
	if base > 0 {
		move = (bars[n-1].Close/base - 1) * 100
	}
	return dir * streak, move
}

func computeWindowMetric(bars []Bar, asOf int, window int) WindowStateMetric {
	start := asOf - window
	if start < 0 {
		start = 0
	}
	curClose := bars[asOf].Close
	baseClose := bars[start].Close
	retPct := 0.0
	if baseClose > 0 {
		retPct = (curClose/baseClose - 1) * 100
	}

	winHigh := bars[start].High
	highIdx := start
	winLow := bars[start].Low
	lowIdx := start
	for i := start; i <= asOf; i++ {
		if bars[i].High >= winHigh {
			winHigh = bars[i].High
			highIdx = i
		}
		if bars[i].Low <= winLow && bars[i].Low > 0 {
			winLow = bars[i].Low
			lowIdx = i
		}
	}

	ddPct := 0.0
	if winHigh > 0 {
		ddPct = (curClose/winHigh - 1) * 100
		if ddPct > 0 {
			ddPct = 0
		}
	}
	rbPct := 0.0
	if winLow > 0 {
		rbPct = (curClose/winLow - 1) * 100
		if rbPct < 0 {
			rbPct = 0
		}
	}
	posPct := 50.0
	if winHigh > winLow {
		posPct = (curClose - winLow) / (winHigh - winLow) * 100
		if posPct < 0 {
			posPct = 0
		} else if posPct > 100 {
			posPct = 100
		}
	}

	return WindowStateMetric{
		WindowBars:          window,
		WindowReturnPct:     round2(retPct),
		DrawdownFromHighPct: round2(ddPct),
		ReboundFromLowPct:   round2(rbPct),
		WindowHigh:          round4(winHigh),
		WindowLow:           round4(winLow),
		BarsSinceHigh:       asOf - highIdx,
		BarsSinceLow:        asOf - lowIdx,
		RangePositionPct:    round2(posPct),
	}
}

func quantizeThreshold(absMove float64) float64 {
	// Round down to nearest 0.5% (minimum 1.0%) so historical matching is conservative and reproducible.
	q := math.Floor(absMove*2) / 2
	if q < 1.0 {
		q = 1.0
	}
	return q
}

func buildPrimaryDiagnosis(metrics []WindowStateMetric, scenarios []ActiveStateScenario, outcome OutcomeConfig) PrimaryDiagnosis {
	if len(scenarios) == 0 {
		regime := "平穩整理"
		headline := "目前各視窗波動平緩，未達顯著事件門檻"
		detail := "目前距離近期高低點與視窗漲跌幅均未超過設定門檻，可調低最小觸發門檻或切換較短週期觀察。"
		if len(metrics) > 0 {
			m := metrics[len(metrics)-1]
			detail = fmt.Sprintf("近 %d 根漲跌 %.1f%%，位於該視窗高低區間 %.0f%% 分位，尚未出現顯著單邊波動。", m.WindowBars, m.WindowReturnPct, m.RangePositionPct)
		}
		return PrimaryDiagnosis{
			HasMatch:  false,
			RegimeTag: regime,
			Headline:  headline,
			Detail:    detail,
		}
	}

	primary := scenarios[0]
	regime := "事件觸發"
	switch primary.Trigger.Kind {
	case TriggerDrawdownFromHigh:
		regime = "高點回撤"
	case TriggerReboundFromLow:
		regime = "低檔反彈"
	case TriggerWindowReturn:
		if primary.Trigger.Direction == DirectionDown {
			regime = "波段急跌"
		} else {
			regime = "波段強漲"
		}
	}

	upP := primary.Summary.Up.Probability * 100
	dnP := primary.Summary.Down.Probability * 100
	detail := fmt.Sprintf(
		"歷史上共出現 %d 次相似狀態：後續先漲 +%.0f%% 機率 %.1f%%、先跌 -%.0f%% 機率 %.1f%%。",
		primary.Summary.SampleCount, outcome.UpThresholdPct, upP, outcome.DownThresholdPct, dnP,
	)
	if primary.Summary.Down.Count > 0 {
		detail += fmt.Sprintf(
			" 若走跌情境，最大跌幅中位數 %.1f%%，平均 %.1f 根見底，收復現價機率 %.0f%%（中位數 %.0f 根）。",
			primary.Summary.Down.MaxDropPct.Median,
			primary.Summary.Down.TroughBars.Mean,
			primary.Summary.Down.RecoveredTriggerRate*100,
			primary.Summary.Down.RecoverTriggerBars.Median,
		)
	}

	return PrimaryDiagnosis{
		HasMatch:         true,
		RegimeTag:        regime,
		Headline:         primary.Title,
		Detail:           detail,
		ScenarioID:       primary.ID,
		SampleCount:      primary.Summary.SampleCount,
		UpProbability:    primary.Summary.Up.Probability,
		DownProbability:  primary.Summary.Down.Probability,
		MedianMaxDropPct: primary.Summary.Down.MaxDropPct.Median,
		MedianTroughBars: primary.Summary.Down.TroughBars.Median,
		MedianRecoverBar: primary.Summary.Down.RecoverTriggerBars.Median,
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
