package resonance

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"sort"
)

// SearchMarketAudit 記錄單一市場在搜尋過程中的絕對資料區間與隔離狀態。
type SearchMarketAudit struct {
	Label               string `json:"label"`
	InstrumentID        string `json:"instrument_id,omitempty"`
	TrainStartMs        int64  `json:"train_start_ms"`
	TrainEndMs          int64  `json:"train_end_ms"`
	TestStartMs         int64  `json:"test_start_ms,omitempty"`
	TestEndMs           int64  `json:"test_end_ms,omitempty"`
	TrainBars           int    `json:"train_bars"`
	TestBars            int    `json:"test_bars"`
	BlindLoadedInSearch bool   `json:"blind_loaded_in_search"`
}

// RejectReasonStat 公開交代候選參數達標與各類淘汰原因的筆數統計。
type RejectReasonStat struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Count int    `json:"count"`
	Tone  string `json:"tone"` // "success" | "warning" | "error" | "muted"
}

// SearchGridPoint 記錄參數軸單一離散格點的實測次數。
type SearchGridPoint struct {
	Value float64 `json:"value"`
	Count int     `json:"count"`
}

// SearchGridAxis 記錄單一核心參數軸的演化/固定/停用狀態與格點覆蓋分布。
type SearchGridAxis struct {
	Key        string            `json:"key"`
	Label      string            `json:"label"`
	State      string            `json:"state"` // "evolving" | "fixed" | "disabled"
	Min        float64           `json:"min"`
	Max        float64           `json:"max"`
	Step       float64           `json:"step,omitempty"`
	FixedValue float64           `json:"fixed_value,omitempty"`
	GridSize   int               `json:"grid_size"`
	TotalCount int               `json:"total_count"`
	Points     []SearchGridPoint `json:"points"`
}

// SearchObservation 記錄全體探索樣本（包含被淘汰個體），供前端檢視高原與失敗區域。
type SearchObservation struct {
	ID             int                `json:"id"`
	Generation     int                `json:"generation"`
	Qualified      bool               `json:"qualified"`
	RejectReason   string             `json:"reject_reason,omitempty"`
	Score          float64            `json:"score"`
	TrainReturnPct float64            `json:"train_return_pct"`
	TrainMaxDDPct  float64            `json:"train_max_dd_pct"`
	Params         map[string]float64 `json:"params"`
}

// SearchTraceEvent 記錄引擎執行過程的關鍵因果追蹤事件（摘要 / 詳細 / 逐筆）。
type SearchTraceEvent struct {
	ID      int            `json:"id"`
	Level   string         `json:"level"` // "summary" | "detailed" | "full"
	TimeMs  int64          `json:"time_ms"`
	Source  string         `json:"source"`
	Scope   string         `json:"scope"`
	Message string         `json:"message"`
	Fields  map[string]any `json:"fields,omitempty"`
}

// SearchAuditSummary 保存每次參數搜尋的白箱契約、評分公式、工作量與淘汰明細。
type SearchAuditSummary struct {
	AuditHash           string              `json:"audit_hash"`
	SplitMode           string              `json:"split_mode"` // "cutoff_date" | "ratio" | "full"
	TrainCutoffMs       int64               `json:"train_cutoff_ms,omitempty"`
	ExecutionAssumption string              `json:"execution_assumption"`
	FeeSummary          string              `json:"fee_summary"`
	FormulaText         string              `json:"formula_text"`
	HardConstraints     []string            `json:"hard_constraints"`
	Seed                int64               `json:"seed"`
	TotalUnitsPlanned   int64               `json:"total_units_planned"`
	UnitsPerCandidate   int64               `json:"units_per_candidate"`
	ComputedUnits       int64               `json:"computed_units"`
	Markets             []SearchMarketAudit `json:"markets"`
	RejectBreakdown     []RejectReasonStat  `json:"reject_breakdown"`
}

// SearchVerifyResult 為針對特定候選以同一 Seed 與截斷條件獨立重跑的一致性驗證報告。
type SearchVerifyResult struct {
	Verified       bool     `json:"verified"`
	Rank           int      `json:"rank"`
	MaxDiff        float64  `json:"max_diff"`
	TrainScore     float64  `json:"train_score"`
	OrigTrainScore float64  `json:"orig_train_score"`
	TrainReturnPct float64  `json:"train_return_pct"`
	TrainMaxDDPct  float64  `json:"train_max_dd_pct"`
	TestReturnPct  *float64 `json:"test_return_pct,omitempty"`
	TestMaxDDPct   *float64 `json:"test_max_dd_pct,omitempty"`
	TestCalmar     *float64 `json:"test_calmar,omitempty"`
	Message        string   `json:"message"`
}

// ComputeAuditHash 依據搜尋規格計算決定性 SHA256 前 16 碼指紋，方便確認任務未被偷改。
func ComputeAuditHash(payload any) string {
	b, err := json.Marshal(payload)
	if err != nil {
		return "0000000000000000"
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:8])
}

// FormulaDescriptionForObjective 回傳完全透明的白箱目標函數算式字串。
func FormulaDescriptionForObjective(objective string, multiMarket bool) string {
	var base string
	switch objective {
	case ObjectiveTotalReturn:
		base = "BaseScore_i = Train_TotalReturnPct_i"
	case ObjectiveAnnualizedReturn:
		base = "BaseScore_i = Train_AnnualizedReturnPct_i"
	case ObjectiveProfitFactor:
		base = "BaseScore_i = Train_ProfitFactor_i"
	case ObjectiveExcessReturn:
		base = "BaseScore_i = Train_TotalReturnPct_i - Train_BuyHoldReturnPct_i"
	case ObjectiveWinRate:
		base = "BaseScore_i = Train_WinRate_i * 100"
	case ObjectiveWinRateTradesDD:
		base = "BaseScore_i = Sign(Ret_i) * WinRate_i * ln(1 + Trades_i) * (100 / max(5, |MaxDD_i|))"
	case ObjectiveCalmar:
		fallthrough
	default:
		base = "BaseScore_i = Train_Calmar_i = Train_AnnualizedReturnPct_i / max(1, |Train_MaxDDPct_i|)"
	}
	if multiMarket {
		return base + " ; MultiMarketScore = 0.55 * Mean(BaseScore_i) + 0.45 * Min(BaseScore_i)"
	}
	return base + " ; SingleMarketScore = BaseScore_0"
}

// GridAxisCollector 在搜尋迴圈中累計單一參數軸各離散格點的測試分布。
type GridAxisCollector struct {
	Axis   SearchGridAxis
	Values []float64
	Counts []int
}

// NewGridAxisCollector 建立一個參數軸的格點累計器（支援演化／固定／停用）。
func NewGridAxisCollector(key, label, state string, minV, maxV, stepVal, fixedVal float64, maxBuckets int) *GridAxisCollector {
	if maxBuckets <= 0 {
		maxBuckets = 16
	}
	if state != "evolving" {
		v := fixedVal
		if state == "disabled" {
			v = 0
		}
		return &GridAxisCollector{
			Axis: SearchGridAxis{
				Key:        key,
				Label:      label,
				State:      state,
				Min:        minV,
				Max:        maxV,
				Step:       stepVal,
				FixedValue: fixedVal,
				GridSize:   1,
			},
			Values: []float64{v},
			Counts: []int{0},
		}
	}
	if maxV < minV {
		minV, maxV = maxV, minV
	}
	if stepVal <= 0 {
		stepVal = math.Max(0.01, (maxV-minV)/float64(maxBuckets-1))
	}
	rawSteps := int(math.Floor((maxV-minV)/stepVal+1e-9)) + 1
	if rawSteps < 2 {
		rawSteps = 2
	}
	buckets := rawSteps
	if buckets > maxBuckets {
		buckets = maxBuckets
	}
	vals := make([]float64, buckets)
	for i := 0; i < buckets; i++ {
		if buckets == 1 {
			vals[i] = minV
		} else {
			raw := minV + (maxV-minV)*float64(i)/float64(buckets-1)
			vals[i] = math.Round(raw*1000) / 1000
		}
	}
	return &GridAxisCollector{
		Axis: SearchGridAxis{
			Key:        key,
			Label:      label,
			State:      "evolving",
			Min:        minV,
			Max:        maxV,
			Step:       stepVal,
			FixedValue: fixedVal,
			GridSize:   buckets,
		},
		Values: vals,
		Counts: make([]int, buckets),
	}
}

// Add 記錄一次參數值命中最近的格點。
func (g *GridAxisCollector) Add(val float64) {
	if g == nil || len(g.Values) == 0 {
		return
	}
	if g.Axis.State != "evolving" {
		g.Counts[0]++
		g.Axis.TotalCount++
		return
	}
	bestIdx := 0
	bestDist := math.Abs(val - g.Values[0])
	for i := 1; i < len(g.Values); i++ {
		d := math.Abs(val - g.Values[i])
		if d < bestDist {
			bestDist = d
			bestIdx = i
		}
	}
	g.Counts[bestIdx]++
	g.Axis.TotalCount++
}

// Snapshot 輸出供前端繪圖與儲存的格點覆蓋明細。
func (g *GridAxisCollector) Snapshot() SearchGridAxis {
	out := g.Axis
	pts := make([]SearchGridPoint, 0, len(g.Values))
	for i, v := range g.Values {
		if g.Counts[i] > 0 || out.State != "evolving" {
			pts = append(pts, SearchGridPoint{Value: v, Count: g.Counts[i]})
		}
	}
	out.Points = pts
	return out
}

// DownsampleObservations 在維持完整達標分布與代表性淘汰點的原則下控制觀察樣本數量。
func DownsampleObservations(obs []SearchObservation, maxCount int) []SearchObservation {
	if maxCount <= 0 {
		maxCount = 1500
	}
	if len(obs) <= maxCount {
		cp := make([]SearchObservation, len(obs))
		copy(cp, obs)
		return cp
	}
	qualified := make([]SearchObservation, 0, maxCount)
	rejected := make([]SearchObservation, 0, len(obs))
	for _, o := range obs {
		if o.Qualified {
			qualified = append(qualified, o)
		} else {
			rejected = append(rejected, o)
		}
	}
	sort.Slice(qualified, func(i, j int) bool { return qualified[i].Score > qualified[j].Score })
	qKeep := maxCount / 2
	if len(qualified) < qKeep {
		qKeep = len(qualified)
	}
	rQuota := maxCount - qKeep
	out := make([]SearchObservation, 0, maxCount)
	out = append(out, qualified[:qKeep]...)
	if len(rejected) <= rQuota {
		out = append(out, rejected...)
	} else if rQuota > 0 {
		step := float64(len(rejected)) / float64(rQuota)
		for i := 0; i < rQuota; i++ {
			idx := int(math.Floor(float64(i) * step))
			if idx >= len(rejected) {
				idx = len(rejected) - 1
			}
			out = append(out, rejected[idx])
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// TrimTraceEvents 保留關鍵總結事件與最新事件，避免 JSON 過大。
func TrimTraceEvents(events []SearchTraceEvent, maxCount int) []SearchTraceEvent {
	if maxCount <= 0 {
		maxCount = 600
	}
	if len(events) <= maxCount {
		return events
	}
	headKeep := maxCount / 4
	tailKeep := maxCount - headKeep
	out := make([]SearchTraceEvent, 0, maxCount)
	out = append(out, events[:headKeep]...)
	out = append(out, events[len(events)-tailKeep:]...)
	return out
}
