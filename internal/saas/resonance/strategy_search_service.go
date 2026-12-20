package resonance

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	resengine "quantsaas/internal/resonance"
	saasstore "quantsaas/internal/saas/store"
)

// StartStrategySearchRequest 策略層參數搜尋請求（訓練切分日、標的與全參數軸皆可自訂，絕不黑箱寫死）。
type StartStrategySearchRequest struct {
	Name            string                       `json:"name"`
	Legs            []resengine.PortfolioLegSpec `json:"legs"`
	UpsideModelIDs  []uint                       `json:"upside_model_ids"`
	BearModelIDs    []uint                       `json:"bear_model_ids"`
	HavenSymbols    []string                     `json:"haven_symbols,omitempty"`
	HavenCash       string                       `json:"haven_cash,omitempty"`
	RebalFeePct     float64                      `json:"rebalance_fee_pct,omitempty"`
	Trials          int                          `json:"trials"`
	Seed            int64                        `json:"seed,omitempty"`
	TopN            int                          `json:"top_n,omitempty"`
	TrainCutoffMs   int64                        `json:"train_cutoff_ms,omitempty"`
	TraceMode       string                       `json:"trace_mode,omitempty"`
	MaxDDLimitPct   float64                      `json:"max_dd_limit_pct,omitempty"`
	AllocModes      []string                     `json:"alloc_modes,omitempty"`
	LookbackRange   *resengine.IntRange          `json:"lookback_range,omitempty"`
	PowerRange      *resengine.FloatRange        `json:"power_range,omitempty"`
	EveryChoices    []int                        `json:"every_choices,omitempty"`
	EpsRange        *resengine.FloatRange        `json:"eps_range,omitempty"`
	PriorRatioRange *resengine.FloatRange        `json:"prior_ratio_range,omitempty"`
	MaxSlotWRange   *resengine.FloatRange        `json:"max_slot_w_range,omitempty"`
	RebalModes      []string                     `json:"rebal_modes,omitempty"`
	IdleModes       []string                     `json:"idle_modes,omitempty"`
	TrendMAChoices  []int                        `json:"trend_ma_choices,omitempty"`
	MomDaysChoices  []int                        `json:"mom_days_choices,omitempty"`
	FixedAxes       map[string]float64           `json:"fixed_axes,omitempty"`
	DisabledAxes    map[string]bool              `json:"disabled_axes,omitempty"`
}

// StrategySearchItemDTO 單一搜尋候選：搜尋期（訓練）指標 + 事後三段績效 + 同設定下「只用上漲模型」的對照。
type StrategySearchItemDTO struct {
	Rank         int                           `json:"rank"`
	UpsideLabel  string                        `json:"upside_label"`
	BearLabel    string                        `json:"bear_label"`
	Config       resengine.PortfolioConfig     `json:"config"`
	Score        float64                       `json:"score"`
	Qualified    bool                          `json:"qualified"`
	RejectReason string                        `json:"reject_reason,omitempty"`
	CalmarHalfA  float64                       `json:"calmar_half_a"`
	CalmarHalfB  float64                       `json:"calmar_half_b"`
	Splits       *resengine.PortfolioSplitStats `json:"splits,omitempty"`
	Baseline     *resengine.PortfolioSplitStats `json:"baseline,omitempty"`
}

type StrategySearchJobDTO struct {
	ID             string                        `json:"id"`
	Name           string                        `json:"name"`
	Status         string                        `json:"status"` // running | completed | failed | cancelled
	TraceMode      string                        `json:"trace_mode"`
	Seed           int64                         `json:"seed"`
	TrainCutoffMs  int64                         `json:"train_cutoff_ms"`
	Done           int                           `json:"done"`
	Total          int                           `json:"total"`
	QualifiedCount int                           `json:"qualified_count"`
	BestScore      float64                       `json:"best_score"`
	Phase          string                        `json:"phase"`
	Error          string                        `json:"error,omitempty"`
	StartedAt      time.Time                     `json:"started_at"`
	FinishedAt     *time.Time                    `json:"finished_at,omitempty"`
	Spec           *StartStrategySearchRequest   `json:"spec,omitempty"`
	Items          []StrategySearchItemDTO       `json:"items,omitempty"`
	Audit          *resengine.SearchAuditSummary `json:"audit,omitempty"`
	GridCoverage   []resengine.SearchGridAxis    `json:"grid_coverage,omitempty"`
	Observations   []resengine.SearchObservation `json:"observations,omitempty"`
	Trace          []resengine.SearchTraceEvent  `json:"trace,omitempty"`
}

type strategySearchJob struct {
	mu     sync.Mutex
	rowID  uint
	userID uint
	cancel context.CancelFunc
	dto    StrategySearchJobDTO
}

var (
	strategyJobsMu sync.Mutex
	strategyJobs   = map[string]*strategySearchJob{}
)

func (j *strategySearchJob) snapshot() StrategySearchJobDTO {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.dto
}

func (s *Service) loadPoolItems(ctx context.Context, userID uint, ids []uint) ([]resengine.PortfolioModelPoolItem, error) {
	out := make([]resengine.PortfolioModelPoolItem, 0, len(ids))
	for _, id := range ids {
		var row saasstore.ResonanceSavedModel
		if err := s.db.WithContext(ctx).Where("id = ? AND owner_user_id = ?", id, userID).First(&row).Error; err != nil {
			return nil, fmt.Errorf("找不到模型庫模型 #%d", id)
		}
		var p resengine.Params
		if err := json.Unmarshal([]byte(row.ParamsJSON), &p); err != nil {
			return nil, fmt.Errorf("模型「%s」參數解析失敗: %w", row.Name, err)
		}
		out = append(out, resengine.PortfolioModelPoolItem{Label: row.Name, PriorWeight: 1, Params: p})
	}
	return out, nil
}

func (s *Service) StartStrategySearch(ctx context.Context, userID uint, req StartStrategySearchRequest) (*StrategySearchJobDTO, error) {
	if s.db == nil {
		return nil, fmt.Errorf("資料庫未就緒")
	}
	if len(req.Legs) == 0 {
		return nil, fmt.Errorf("請提供組合成分標的")
	}
	if len(req.UpsideModelIDs) == 0 || len(req.BearModelIDs) == 0 {
		return nil, fmt.Errorf("請各至少選一個「上漲波段模型」與一個「熊市模型」")
	}
	upside, err := s.loadPoolItems(ctx, userID, req.UpsideModelIDs)
	if err != nil {
		return nil, err
	}
	bear, err := s.loadPoolItems(ctx, userID, req.BearModelIDs)
	if err != nil {
		return nil, err
	}
	if len(req.HavenSymbols) == 0 {
		req.HavenSymbols = []string{"GLD", "TLT", "UUP", "DBC"}
	}
	if req.Trials <= 0 {
		req.Trials = 1500
	}
	if req.Trials > 20000 {
		req.Trials = 20000
	}
	if req.TopN <= 0 {
		req.TopN = 10
	}
	if req.Seed == 0 {
		req.Seed = (time.Now().UnixNano() % 900000000) + 100000000
	}
	if req.TrainCutoffMs <= 0 {
		req.TrainCutoffMs = resengine.StrategyTrainEndMs
	}
	req.TraceMode = defaultTraceMode(req.TraceMode)
	feeRate := req.RebalFeePct / 100.0
	if feeRate <= 0 {
		feeRate = 0.0007
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "策略參數搜尋"
	}
	now := time.Now().UTC()
	specBytes, _ := json.Marshal(req)
	row := saasstore.ResonanceStrategySearchTask{
		OwnerUserID:   userID,
		Name:          name,
		Status:        TaskStatusRunning,
		TraceMode:     req.TraceMode,
		Seed:          req.Seed,
		TrainCutoffMs: req.TrainCutoffMs,
		Done:          0,
		Total:         req.Trials,
		Phase:         "載入行情與預算模型（僅讀取訓練截斷前資料）",
		SpecJSON:      string(specBytes),
		ResultsJSON:   "[]",
		StartedAt:     &now,
	}
	if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
		return nil, fmt.Errorf("建立策略搜尋任務失敗: %w", err)
	}

	id := strconv.FormatUint(uint64(row.ID), 10)
	jctx, cancel := context.WithCancel(context.Background())
	job := &strategySearchJob{rowID: row.ID, userID: userID, cancel: cancel}
	job.dto = StrategySearchJobDTO{
		ID:            id,
		Name:          name,
		Status:        TaskStatusRunning,
		TraceMode:     req.TraceMode,
		Seed:          req.Seed,
		TrainCutoffMs: req.TrainCutoffMs,
		Total:         req.Trials,
		Phase:         row.Phase,
		StartedAt:     now,
		Spec:          &req,
	}
	strategyJobsMu.Lock()
	strategyJobs[id] = job
	strategyJobsMu.Unlock()

	go s.runStrategySearchJob(jctx, job, userID, req, upside, bear, feeRate)
	snap := job.snapshot()
	return &snap, nil
}

func (s *Service) runStrategySearchJob(ctx context.Context, job *strategySearchJob, userID uint, req StartStrategySearchRequest, upside, bear []resengine.PortfolioModelPoolItem, feeRate float64) {
	id := strconv.FormatUint(uint64(job.rowID), 10)
	defer func() {
		strategyJobsMu.Lock()
		delete(strategyJobs, id)
		strategyJobsMu.Unlock()
	}()

	finish := func(status, errMsg string, items []StrategySearchItemDTO, out *resengine.StrategySearchOutput) {
		now := time.Now().UTC()
		var qualCount int
		var bestScore float64
		if len(items) > 0 {
			for _, it := range items {
				if it.Qualified {
					qualCount++
				}
			}
			bestScore = items[0].Score
		}
		var auditJSON, gridJSON, obsJSON, traceJSON, resJSON string
		if b, err := json.Marshal(items); err == nil {
			resJSON = string(b)
		}
		var auditPtr *resengine.SearchAuditSummary
		var grid []resengine.SearchGridAxis
		var obs []resengine.SearchObservation
		var trace []resengine.SearchTraceEvent
		if out != nil {
			a := out.Audit
			auditPtr = &a
			grid = out.GridCoverage
			obs = out.Observations
			trace = out.Trace
			if b, err := json.Marshal(a); err == nil {
				auditJSON = string(b)
			}
			if b, err := json.Marshal(grid); err == nil {
				gridJSON = string(b)
			}
			if b, err := json.Marshal(obs); err == nil {
				obsJSON = string(b)
			}
			if b, err := json.Marshal(trace); err == nil {
				traceJSON = string(b)
			}
		}

		job.mu.Lock()
		job.dto.Status = status
		job.dto.Error = errMsg
		job.dto.Items = items
		job.dto.FinishedAt = &now
		job.dto.Phase = ""
		job.dto.QualifiedCount = qualCount
		job.dto.BestScore = bestScore
		job.dto.Audit = auditPtr
		job.dto.GridCoverage = grid
		job.dto.Observations = obs
		job.dto.Trace = trace
		doneCnt := job.dto.Done
		totalCnt := job.dto.Total
		job.mu.Unlock()

		_ = s.db.Model(&saasstore.ResonanceStrategySearchTask{}).
			Where("id = ?", job.rowID).
			Updates(map[string]any{
				"status":             status,
				"done":               doneCnt,
				"total":              totalCnt,
				"qualified_count":    qualCount,
				"best_score":         bestScore,
				"phase":              "",
				"error_message":      errMsg,
				"results_json":       resJSON,
				"audit_json":         auditJSON,
				"grid_coverage_json": gridJSON,
				"observations_json":  obsJSON,
				"trace_json":         traceJSON,
				"completed_at":       &now,
			}).Error
	}

	cfg := resengine.PortfolioConfig{
		Legs:                req.Legs,
		RebalanceMode:       resengine.RebalanceQuarterly,
		RebalanceFeeRate:    feeRate,
		IdleCashMode:        resengine.IdleCashModeSafeHavenTop2InvVol,
		SafeHavenSymbols:    req.HavenSymbols,
		SafeHavenCashSymbol: req.HavenCash,
	}
	// 物理截斷：僅載入 TrainCutoffMs 之前的訓練 K 線，盲測 K 線不進入搜尋階段
	in, err := s.loadPortfolioInputs(ctx, userID, PortfolioBacktestRequest{EndTimeMs: req.TrainCutoffMs, Config: cfg})
	if err != nil {
		finish(TaskStatusFailed, err.Error(), nil, nil)
		return
	}
	cutoffLabel := time.UnixMilli(req.TrainCutoffMs).UTC().Format("2006-01-02")
	phaseText := fmt.Sprintf("訓練集（≤ %s）搜尋中：模型切換 × 避險／再平衡全空間探索", cutoffLabel)
	job.mu.Lock()
	job.dto.Phase = phaseText
	job.mu.Unlock()
	_ = s.db.Model(&saasstore.ResonanceStrategySearchTask{}).Where("id = ?", job.rowID).Update("phase", phaseText).Error

	spec := resengine.StrategySearchSpec{
		Legs:            req.Legs,
		Upside:          upside,
		Bear:            bear,
		HavenSymbols:    req.HavenSymbols,
		HavenCash:       strings.TrimSpace(req.HavenCash),
		RebalFeeRate:    feeRate,
		Trials:          req.Trials,
		Seed:            req.Seed,
		TopN:            req.TopN,
		TrainCutoffMs:   req.TrainCutoffMs,
		TraceMode:       req.TraceMode,
		MaxDDLimitPct:   req.MaxDDLimitPct,
		AllocModes:      req.AllocModes,
		LookbackRange:   req.LookbackRange,
		PowerRange:      req.PowerRange,
		EveryChoices:    req.EveryChoices,
		EpsRange:        req.EpsRange,
		PriorRatioRange: req.PriorRatioRange,
		MaxSlotWRange:   req.MaxSlotWRange,
		RebalModes:      req.RebalModes,
		IdleModes:       req.IdleModes,
		TrendMAChoices:  req.TrendMAChoices,
		MomDaysChoices:  req.MomDaysChoices,
		FixedAxes:       req.FixedAxes,
		DisabledAxes:    req.DisabledAxes,
	}
	out, err := resengine.RunStrategySearchWithAudit(ctx, in.legBars, in.safeHavenBars, spec, func(done, total int) {
		job.mu.Lock()
		job.dto.Done = done
		job.dto.Total = total
		job.mu.Unlock()
		if done%50 == 0 || done == total {
			_ = s.db.Model(&saasstore.ResonanceStrategySearchTask{}).
				Where("id = ?", job.rowID).
				Updates(map[string]any{"done": done, "total": total}).Error
		}
	})
	if err != nil {
		if ctx.Err() != nil {
			finish(TaskStatusCancelled, "", nil, nil)
		} else {
			finish(TaskStatusFailed, err.Error(), nil, nil)
		}
		return
	}

	revealPhase := fmt.Sprintf("事後揭露：計算全區間／訓練集 (≤ %s)／盲測集 (> %s) 三段績效", cutoffLabel, cutoffLabel)
	job.mu.Lock()
	job.dto.Phase = revealPhase
	job.mu.Unlock()

	items := make([]StrategySearchItemDTO, 0, len(out.Results))
	var fullTestStartMs, fullTestEndMs int64
	var fullTestBars int
	for _, r := range out.Results {
		if ctx.Err() != nil {
			finish(TaskStatusCancelled, "", nil, nil)
			return
		}
		item := StrategySearchItemDTO{
			Rank: r.Rank, UpsideLabel: r.UpsideLabel, BearLabel: r.BearLabel, Config: r.Config,
			Score: r.Score, Qualified: r.Qualified, RejectReason: r.RejectReason, CalmarHalfA: r.CalmarHalfA, CalmarHalfB: r.CalmarHalfB,
		}
		if _, splits, serr := s.ComputePortfolioSplitsAtCutoff(ctx, userID, r.Config, req.TrainCutoffMs); serr == nil {
			item.Splits = splits
			if splits != nil {
				fullTestStartMs = splits.Test.StartTimeMs
				fullTestEndMs = splits.Test.EndTimeMs
				fullTestBars = splits.Test.TradingDays
			}
		}
		bcfg := r.Config
		bcfg.ModelAllocMode = resengine.ModelAllocSingle
		bcfg.ModelPool = nil
		if _, bsplits, berr := s.ComputePortfolioSplitsAtCutoff(ctx, userID, bcfg, req.TrainCutoffMs); berr == nil {
			item.Baseline = bsplits
		}
		items = append(items, item)
	}
	for i := range out.Audit.Markets {
		out.Audit.Markets[i].TestStartMs = fullTestStartMs
		out.Audit.Markets[i].TestEndMs = fullTestEndMs
		out.Audit.Markets[i].TestBars = fullTestBars
	}
	out.Trace = append(out.Trace, resengine.SearchTraceEvent{
		ID: len(out.Trace) + 1, Level: "summary", TimeMs: time.Now().UnixMilli(), Source: "blind_reveal", Scope: "post_search",
		Message: fmt.Sprintf("排名凍結後已完成 %d 名策略的事後盲測揭露與單上漲基準對照", len(items)),
		Fields:  map[string]any{"cutoff_date": cutoffLabel, "ranking_reordered": false},
	})
	finish(TaskStatusCompleted, "", items, out)
}

func (s *Service) ListStrategySearchTasks(ctx context.Context, userID uint, limit int) ([]StrategySearchJobDTO, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	var rows []saasstore.ResonanceStrategySearchTask
	if err := s.db.WithContext(ctx).
		Where("owner_user_id = ?", userID).
		Order("id DESC").
		Limit(limit).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]StrategySearchJobDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, s.toStrategySearchDTO(r, false))
	}
	return out, nil
}

func (s *Service) GetStrategySearchJob(userID uint, id string) (*StrategySearchJobDTO, error) {
	strategyJobsMu.Lock()
	job := strategyJobs[id]
	strategyJobsMu.Unlock()
	if job != nil && job.userID == userID {
		snap := job.snapshot()
		return &snap, nil
	}
	numID, err := strconv.ParseUint(strings.TrimSpace(id), 10, 64)
	if err != nil || numID == 0 || s.db == nil {
		return nil, fmt.Errorf("找不到指定的策略搜尋任務")
	}
	var row saasstore.ResonanceStrategySearchTask
	if err := s.db.Where("id = ? AND owner_user_id = ?", uint(numID), userID).First(&row).Error; err != nil {
		return nil, fmt.Errorf("找不到指定的策略搜尋任務")
	}
	dto := s.toStrategySearchDTO(row, true)
	return &dto, nil
}

func (s *Service) CancelStrategySearchJob(userID uint, id string) error {
	strategyJobsMu.Lock()
	job := strategyJobs[id]
	strategyJobsMu.Unlock()
	if job != nil && job.userID == userID {
		job.cancel()
		return nil
	}
	numID, err := strconv.ParseUint(strings.TrimSpace(id), 10, 64)
	if err != nil || numID == 0 || s.db == nil {
		return fmt.Errorf("找不到指定的策略搜尋任務")
	}
	now := time.Now().UTC()
	res := s.db.Model(&saasstore.ResonanceStrategySearchTask{}).
		Where("id = ? AND owner_user_id = ? AND status = ?", uint(numID), userID, TaskStatusRunning).
		Updates(map[string]any{"status": TaskStatusCancelled, "completed_at": &now})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("找不到運行中的策略搜尋任務")
	}
	return nil
}

func (s *Service) DeleteStrategySearchTask(ctx context.Context, userID uint, id string) error {
	_ = s.CancelStrategySearchJob(userID, id)
	numID, err := strconv.ParseUint(strings.TrimSpace(id), 10, 64)
	if err != nil || numID == 0 {
		return fmt.Errorf("無效的策略搜尋任務 ID")
	}
	res := s.db.WithContext(ctx).Where("id = ? AND owner_user_id = ?", uint(numID), userID).Delete(&saasstore.ResonanceStrategySearchTask{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("找不到指定的策略搜尋任務")
	}
	return nil
}

func (s *Service) VerifyStrategySearchCandidate(ctx context.Context, userID uint, id string, rank int) (*resengine.SearchVerifyResult, error) {
	dto, err := s.GetStrategySearchJob(userID, id)
	if err != nil {
		return nil, err
	}
	var target *StrategySearchItemDTO
	for i := range dto.Items {
		if dto.Items[i].Rank == rank {
			target = &dto.Items[i]
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("找不到第 #%d 名候選策略", rank)
	}
	cutoff := dto.TrainCutoffMs
	if cutoff <= 0 {
		cutoff = resengine.StrategyTrainEndMs
	}
	_, splits, err := s.ComputePortfolioSplitsAtCutoff(ctx, userID, target.Config, cutoff)
	if err != nil {
		return nil, err
	}
	var origTrainCal float64
	if target.Splits != nil {
		origTrainCal = target.Splits.Train.CalmarRatio
	}
	diff := math.Abs(splits.Train.CalmarRatio - origTrainCal)
	teRet := splits.Test.AnnualizedReturnPct
	teDD := splits.Test.MaxDrawdownPct
	teCal := splits.Test.CalmarRatio
	return &resengine.SearchVerifyResult{
		Verified:       diff < 1e-3,
		Rank:           rank,
		MaxDiff:        math.Round(diff*100000) / 100000,
		TrainScore:     splits.Train.CalmarRatio,
		OrigTrainScore: origTrainCal,
		TrainReturnPct: splits.Train.AnnualizedReturnPct,
		TrainMaxDDPct:  splits.Train.MaxDrawdownPct,
		TestReturnPct:  &teRet,
		TestMaxDDPct:   &teDD,
		TestCalmar:     &teCal,
		Message:        fmt.Sprintf("已依同一訓練截斷日（%s）獨立重算組合策略：訓練 Calmar %.2f（原 %.2f，誤差 %.5f）", time.UnixMilli(cutoff).UTC().Format("2006-01-02"), splits.Train.CalmarRatio, origTrainCal, diff),
	}, nil
}

func (s *Service) toStrategySearchDTO(r saasstore.ResonanceStrategySearchTask, includeDetail bool) StrategySearchJobDTO {
	dto := StrategySearchJobDTO{
		ID:             strconv.FormatUint(uint64(r.ID), 10),
		Name:           r.Name,
		Status:         r.Status,
		TraceMode:      defaultTraceMode(r.TraceMode),
		Seed:           r.Seed,
		TrainCutoffMs:  r.TrainCutoffMs,
		Done:           r.Done,
		Total:          r.Total,
		QualifiedCount: r.QualifiedCount,
		BestScore:      r.BestScore,
		Phase:          r.Phase,
		Error:          r.ErrorMessage,
		FinishedAt:     r.CompletedAt,
	}
	if r.StartedAt != nil {
		dto.StartedAt = *r.StartedAt
	} else {
		dto.StartedAt = r.CreatedAt
	}
	strategyJobsMu.Lock()
	active := strategyJobs[dto.ID]
	strategyJobsMu.Unlock()
	if active != nil {
		snap := active.snapshot()
		if !includeDetail {
			snap.Items = nil
			snap.Audit = nil
			snap.GridCoverage = nil
			snap.Observations = nil
			snap.Trace = nil
		}
		return snap
	}
	if includeDetail {
		if r.SpecJSON != "" {
			var sp StartStrategySearchRequest
			if json.Unmarshal([]byte(r.SpecJSON), &sp) == nil {
				dto.Spec = &sp
			}
		}
		if r.ResultsJSON != "" {
			var items []StrategySearchItemDTO
			if json.Unmarshal([]byte(r.ResultsJSON), &items) == nil {
				dto.Items = items
			}
		}
		if r.AuditJSON != "" {
			var a resengine.SearchAuditSummary
			if json.Unmarshal([]byte(r.AuditJSON), &a) == nil {
				dto.Audit = &a
			}
		}
		if r.GridCoverageJSON != "" {
			var g []resengine.SearchGridAxis
			if json.Unmarshal([]byte(r.GridCoverageJSON), &g) == nil {
				dto.GridCoverage = g
			}
		}
		if r.ObservationsJSON != "" {
			var o []resengine.SearchObservation
			if json.Unmarshal([]byte(r.ObservationsJSON), &o) == nil {
				dto.Observations = o
			}
		}
		if r.TraceJSON != "" {
			var tr []resengine.SearchTraceEvent
			if json.Unmarshal([]byte(r.TraceJSON), &tr) == nil {
				dto.Trace = tr
			}
		}
	}
	return dto
}

// RefreshPortfolioStrategies 以正式引擎重算所有已存策略的全區間／訓練集／測驗集績效並寫回（不改動設定本身）。
func (s *Service) RefreshPortfolioStrategies(ctx context.Context, userID uint) (int, error) {
	var rows []saasstore.ResonancePortfolioStrategy
	if err := s.db.WithContext(ctx).Where("owner_user_id = ?", userID).Order("id ASC").Find(&rows).Error; err != nil {
		return 0, err
	}
	updated := 0
	for _, r := range rows {
		var cfg resengine.PortfolioConfig
		if err := json.Unmarshal([]byte(r.ConfigJSON), &cfg); err != nil {
			continue
		}
		full, _, err := s.ComputePortfolioSplits(ctx, userID, cfg)
		if err != nil {
			continue
		}
		sumBytes, _ := json.Marshal(full.Summary)
		legsBytes, _ := json.Marshal(full.Legs)
		if err := s.db.WithContext(ctx).Model(&saasstore.ResonancePortfolioStrategy{}).Where("id = ?", r.ID).Updates(map[string]any{
			"summary_json":          string(sumBytes),
			"legs_json":             string(legsBytes),
			"calmar_ratio":          full.Summary.CalmarRatio,
			"total_return_pct":      full.Summary.TotalReturnPct,
			"annualized_return_pct": full.Summary.AnnualizedReturnPct,
			"max_drawdown_pct":      full.Summary.MaxDrawdownPct,
		}).Error; err == nil {
			updated++
		}
	}
	return updated, nil
}
