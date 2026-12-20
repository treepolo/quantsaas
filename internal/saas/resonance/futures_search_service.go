package resonance

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"

	resengine "quantsaas/internal/resonance"
	saasstore "quantsaas/internal/saas/store"
)

// StartFuturesSearchRequest 期貨參數搜尋請求（支援契約、日/夜盤、截斷日、跨市場訓練集、與全部倉位／合成參數軸）。
type StartFuturesSearchRequest struct {
	Name              string                      `json:"name"`
	ExtraTrainSymbols []string                    `json:"extra_train_symbols,omitempty"` // 例如 ["^GSPC", "^NDX", "^SOX"]
	Search            resengine.FuturesSearchSpec `json:"search"`
}

// FuturesSearchTaskDTO 期貨參數搜尋任務回傳結構（含白箱稽核、格點覆蓋、全探索樣本與追蹤日誌）。
type FuturesSearchTaskDTO struct {
	ID             uint                             `json:"id"`
	CreatedAt      time.Time                        `json:"created_at"`
	UpdatedAt      time.Time                        `json:"updated_at"`
	Name           string                           `json:"name"`
	ContractType   string                           `json:"contract_type"`
	ExecMode       string                           `json:"exec_mode"`
	ModelMode      string                           `json:"model_mode"`
	Status         string                           `json:"status"` // running | completed | cancelled | failed
	TraceMode      string                           `json:"trace_mode"`
	Seed           int64                            `json:"seed"`
	TrainCutoffMs  int64                            `json:"train_cutoff_ms"`
	Done           int                              `json:"done"`
	Total          int                              `json:"total"`
	QualifiedCount int                              `json:"qualified_count"`
	BestScore      float64                          `json:"best_score"`
	Phase          string                           `json:"phase"`
	ErrorMessage   string                           `json:"error_message,omitempty"`
	StartedAt      *time.Time                       `json:"started_at,omitempty"`
	CompletedAt    *time.Time                       `json:"completed_at,omitempty"`
	Spec           *StartFuturesSearchRequest       `json:"spec,omitempty"`
	Results        []resengine.FuturesSearchCandidate `json:"results,omitempty"`
	Audit          *resengine.SearchAuditSummary    `json:"audit,omitempty"`
	GridCoverage   []resengine.SearchGridAxis       `json:"grid_coverage,omitempty"`
	Observations   []resengine.SearchObservation    `json:"observations,omitempty"`
	Trace          []resengine.SearchTraceEvent     `json:"trace,omitempty"`
}

type activeFuturesSearch struct {
	mu     sync.Mutex
	userID uint
	cancel context.CancelFunc
	dto    FuturesSearchTaskDTO
}

var (
	futuresJobsMu sync.Mutex
	futuresJobs   = map[uint]*activeFuturesSearch{}
)

func (j *activeFuturesSearch) snapshot() FuturesSearchTaskDTO {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.dto
}

func (s *Service) StartFuturesSearchTask(ctx context.Context, userID uint, req StartFuturesSearchRequest) (*FuturesSearchTaskDTO, error) {
	if s.db == nil {
		return nil, fmt.Errorf("資料庫未就緒")
	}
	sp := &req.Search
	ct := normalizeFuturesContractType(sp.ContractType)
	sp.ContractType = ct
	execMode := strings.TrimSpace(sp.ExecMode)
	if execMode == "" {
		execMode = resengine.FuturesExecNextDayOpen
	}
	if !isTXContract(ct) {
		execMode = resengine.FuturesExecNextDayOpen
	}
	sp.ExecMode = execMode
	if sp.InitialCapital <= 0 {
		if defSpec, _, _, _, derr := resolveFuturesContract(ct, 0, execMode); derr == nil && defSpec.InitialCapital > 0 {
			sp.InitialCapital = defSpec.InitialCapital
		} else {
			sp.InitialCapital = 1_000_000
		}
	}
	if strings.TrimSpace(sp.ModelMode) == "" {
		sp.ModelMode = "single"
	}
	if sp.TrainCutoffMs <= 0 {
		sp.TrainCutoffMs = time.Date(2004, 12, 31, 23, 59, 59, 999000000, time.UTC).UnixMilli()
	}
	if sp.Trials <= 0 {
		sp.Trials = 1000
	}
	if sp.Trials > 20000 {
		sp.Trials = 20000
	}
	if sp.TopN <= 0 {
		sp.TopN = 15
	}
	if sp.Seed == 0 {
		sp.Seed = (time.Now().UnixNano() % 900000000) + 100000000
	}
	sp.TraceMode = defaultTraceMode(sp.TraceMode)
	if strings.TrimSpace(sp.Objective) == "" {
		sp.Objective = resengine.ObjectiveCalmar
	}
	if sp.TriRegimeModelIDs == [3]uint{} {
		sp.TriRegimeModelIDs = [3]uint{34, 35, 36}
	}

	name := strings.TrimSpace(req.Name)
	if name == "" {
		cutoffStr := time.UnixMilli(sp.TrainCutoffMs).UTC().Format("2006-01-02")
		name = fmt.Sprintf("%s [%s] 期貨搜尋 (≤%s, %d組)", ct, sp.ModelMode, cutoffStr, sp.Trials)
	}
	now := time.Now().UTC()
	specBytes, _ := json.Marshal(req)
	row := saasstore.ResonanceFuturesSearchTask{
		OwnerUserID:   userID,
		Name:          name,
		ContractType:  ct,
		ExecMode:      execMode,
		ModelMode:     sp.ModelMode,
		Status:        TaskStatusRunning,
		TraceMode:     sp.TraceMode,
		Seed:          sp.Seed,
		TrainCutoffMs: sp.TrainCutoffMs,
		Done:          0,
		Total:         sp.Trials,
		Phase:         "載入期貨歷史與契約規格（嚴格物理截斷訓練集）",
		SpecJSON:      string(specBytes),
		ResultsJSON:   "[]",
		StartedAt:     &now,
	}
	if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
		return nil, fmt.Errorf("建立期貨搜尋任務失敗: %w", err)
	}

	jctx, cancel := context.WithCancel(context.Background())
	job := &activeFuturesSearch{userID: userID, cancel: cancel}
	job.dto = FuturesSearchTaskDTO{
		ID:            row.ID,
		CreatedAt:     row.CreatedAt,
		UpdatedAt:     row.UpdatedAt,
		Name:          name,
		ContractType:  ct,
		ExecMode:      execMode,
		ModelMode:     sp.ModelMode,
		Status:        TaskStatusRunning,
		TraceMode:     sp.TraceMode,
		Seed:          sp.Seed,
		TrainCutoffMs: sp.TrainCutoffMs,
		Total:         sp.Trials,
		Phase:         row.Phase,
		StartedAt:     &now,
		Spec:          &req,
	}
	futuresJobsMu.Lock()
	futuresJobs[row.ID] = job
	futuresJobsMu.Unlock()

	go s.runFuturesSearchWorker(jctx, row.ID, job, userID, req)
	snap := job.snapshot()
	return &snap, nil
}

func (s *Service) buildFuturesTrainDataset(
	ctx context.Context,
	dbSymbol string,
	label string,
	contractSpec resengine.FuturesContractSpec,
	req StartFuturesSearchRequest,
	rollGaps map[int64]float64,
	usLeadLoad func(bars []resengine.FuturesBar) []resengine.USLeadSignal,
) (resengine.FuturesTrainDataset, error) {
	type klineRow struct {
		OpenTime int64
		Open     float64
		High     float64
		Low      float64
		Close    float64
	}
	var rows []klineRow
	if err := s.db.WithContext(ctx).
		Raw("SELECT open_time, open, high, low, close FROM k_lines WHERE symbol = ? AND interval = '1d' AND open_time <= ? ORDER BY open_time ASC",
			dbSymbol, req.Search.TrainCutoffMs).
		Scan(&rows).Error; err != nil {
		return resengine.FuturesTrainDataset{}, fmt.Errorf("讀取 %s 訓練 K 線失敗: %w", dbSymbol, err)
	}
	if len(rows) < 220 {
		return resengine.FuturesTrainDataset{}, fmt.Errorf("市場 %s 在截斷日前僅有 %d 根日線（至少需 220 根）", dbSymbol, len(rows))
	}

	bars := make([]resengine.FuturesBar, len(rows))
	for i, r := range rows {
		fb := resengine.FuturesBar{
			TimeMs: r.OpenTime,
			Open:   r.Open,
			High:   r.High,
			Low:    r.Low,
			Close:  r.Close,
		}
		if dbSymbol == "TX_DAY" {
			if rg, ok := rollGaps[r.OpenTime]; ok {
				fb.Rolled = true
				fb.RollGap = rg
			}
		}
		bars[i] = fb
	}

	loadSavedParams := func(id uint) (resengine.Params, error) {
		var pStr string
		if err := s.db.WithContext(ctx).Raw("SELECT params_json FROM resonance_saved_models WHERE id = ?", id).Scan(&pStr).Error; err != nil || pStr == "" {
			return resengine.Params{}, fmt.Errorf("找不到模型 #%d", id)
		}
		var p resengine.Params
		if err := json.Unmarshal([]byte(pStr), &p); err != nil {
			return resengine.Params{}, err
		}
		return p, nil
	}

	sp := req.Search
	ds := resengine.FuturesTrainDataset{
		InstrumentID: dbSymbol,
		Label:        label,
		Spec:         contractSpec,
		Bars:         bars,
		Warmup:       160,
	}
	if sp.UseUSLead && usLeadLoad != nil {
		ds.Lead = usLeadLoad(bars)
	}

	blendFour := func(ids [4]uint, priors []float64, pow float64) ([]float64, int, error) {
		convs := make([][]float64, 4)
		rets := make([][]float64, 4)
		maxW := 160
		for k, id := range ids {
			p, err := loadSavedParams(id)
			if err != nil {
				return nil, maxW, err
			}
			c, rt, w := resengine.ExtractFuturesConviction(bars, p)
			convs[k], rets[k] = c, rt
			if w > maxW {
				maxW = w
			}
		}
		base := resengine.BlendFuturesConvictionsCausal(convs, rets, priors, 30, pow, 0.01)
		var mr []float64
		if sp.UseMR3 {
			mr = resengine.ExtractRSI2MRConviction(bars, 3, 20, 65, 100, 10)
		} else {
			mr = resengine.ExtractRSI2MRConviction(bars, 2, 12, 68, 150, 8)
		}
		mrb := sp.MRBoost
		if mrb < 0 {
			mrb = 0
		}
		out := make([]float64, len(base))
		for i := range base {
			v := base[i] + mrb*mr[i]
			if v > 1 {
				v = 1
			} else if v < -1 {
				v = -1
			}
			out[i] = v
		}
		return out, maxW, nil
	}

	switch sp.ModelMode {
	case "tri_regime_v1":
		ids := sp.TriRegimeModelIDs
		if ids == [3]uint{} {
			ids = [3]uint{34, 35, 36}
		}
		pA, err := loadSavedParams(ids[0])
		if err != nil {
			return ds, err
		}
		pB, err := loadSavedParams(ids[1])
		if err != nil {
			return ds, err
		}
		pC, err := loadSavedParams(ids[2])
		if err != nil {
			return ds, err
		}
		cA, _, wA := resengine.ExtractFuturesConviction(bars, pA)
		cB, _, wB := resengine.ExtractFuturesConviction(bars, pB)
		cC, _, wC := resengine.ExtractFuturesConviction(bars, pC)
		ds.ConvA, ds.ConvB, ds.ConvC = cA, cB, cC
		ds.StdBars = resengine.FuturesBarsToStdBars(bars)
		for _, w := range []int{wA, wB, wC, 160} {
			if w > ds.Warmup {
				ds.Warmup = w
			}
		}
	case "quad_futures_v2":
		c, w, err := blendFour([4]uint{27, 28, 29, 30}, []float64{1.2, 1.2, 1.0, 1.0}, 2.5)
		if err != nil {
			return ds, err
		}
		ds.BaseConv, ds.Warmup = c, w
	case "quad_futures":
		c, w, err := blendFour([4]uint{23, 24, 25, 26}, []float64{1.2, 1.0, 0.8, 0.7}, 2.5)
		if err != nil {
			return ds, err
		}
		ds.BaseConv, ds.Warmup = c, w
	case "tri_engine":
		c, w, err := blendFour([4]uint{17, 21, 19, 16}, []float64{3.0, 5.0, 1.0, 1.0}, 3.5)
		if err != nil {
			return ds, err
		}
		ds.BaseConv, ds.Warmup = c, w
	default:
		mid := sp.ModelID
		if mid == 0 {
			mid = 21
		}
		p, err := loadSavedParams(mid)
		if err != nil {
			return ds, err
		}
		c, _, w := resengine.ExtractFuturesConviction(bars, p)
		ds.BaseConv = c
		if w > ds.Warmup {
			ds.Warmup = w
		}
	}
	if ds.Warmup >= len(bars)-20 {
		return ds, fmt.Errorf("市場 %s 暖機長度不足", dbSymbol)
	}
	return ds, nil
}

func (s *Service) runFuturesSearchWorker(ctx context.Context, taskID uint, job *activeFuturesSearch, userID uint, req StartFuturesSearchRequest) {
	defer func() {
		futuresJobsMu.Lock()
		delete(futuresJobs, taskID)
		futuresJobsMu.Unlock()
	}()

	finish := func(status, errMsg string, out *resengine.FuturesSearchOutput) {
		now := time.Now().UTC()
		var qualCount int
		var bestScore float64
		var resJSON, auditJSON, gridJSON, obsJSON, traceJSON string
		var results []resengine.FuturesSearchCandidate
		var auditPtr *resengine.SearchAuditSummary
		var grid []resengine.SearchGridAxis
		var obs []resengine.SearchObservation
		var trace []resengine.SearchTraceEvent

		if out != nil {
			results = out.Results
			for _, r := range results {
				if r.Qualified {
					qualCount++
				}
			}
			if len(results) > 0 {
				bestScore = results[0].Score
			}
			a := out.Audit
			auditPtr = &a
			grid = out.GridCoverage
			obs = out.Observations
			trace = out.Trace
			if b, err := json.Marshal(results); err == nil {
				resJSON = string(b)
			}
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
		job.dto.ErrorMessage = errMsg
		job.dto.Phase = ""
		job.dto.CompletedAt = &now
		job.dto.QualifiedCount = qualCount
		job.dto.BestScore = bestScore
		job.dto.Results = results
		job.dto.Audit = auditPtr
		job.dto.GridCoverage = grid
		job.dto.Observations = obs
		job.dto.Trace = trace
		doneCnt := job.dto.Done
		totalCnt := job.dto.Total
		job.mu.Unlock()

		_ = s.db.Model(&saasstore.ResonanceFuturesSearchTask{}).
			Where("id = ?", taskID).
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

	sp := req.Search
	primarySpec, primarySym, isTX, isGeneric, rerr := resolveFuturesContract(sp.ContractType, sp.InitialCapital, sp.ExecMode)
	if rerr != nil {
		finish(TaskStatusFailed, rerr.Error(), nil)
		return
	}
	if isGeneric {
		var cutPrice float64
		_ = s.db.WithContext(ctx).Raw("SELECT close FROM k_lines WHERE symbol = ? AND interval = '1d' AND open_time <= ? ORDER BY open_time DESC LIMIT 1", primarySym, sp.TrainCutoffMs).Scan(&cutPrice).Error
		cur := s.inferSymbolCurrency(ctx, primarySym)
		primarySpec = resengine.SpecGenericSymbolFutures(primarySym, cutPrice, sp.InitialCapital, cur)
	}
	// 訓練期若選台指夜盤，因 2017/05 前無夜盤，一律用同契約日盤訓練並於事後揭露夜盤盲測
	trainSpec := primarySpec
	trainSpec.ExecMode = resengine.FuturesExecNextDayOpen

	rollGaps := map[int64]float64{}
	if isTX {
		rollGaps = loadTXRollGaps()
	}
	var usLeadLoader func([]resengine.FuturesBar) []resengine.USLeadSignal
	if sp.UseUSLead {
		type krow struct {
			OpenTime int64
			Open     float64
			High     float64
			Low      float64
			Close    float64
		}
		loadStdUS := func(sym string) []resengine.Bar {
			var urows []krow
			_ = s.db.WithContext(ctx).Raw("SELECT open_time, open, high, low, close FROM k_lines WHERE symbol = ? AND interval = '1d' AND open_time <= ? ORDER BY open_time ASC", sym, sp.TrainCutoffMs).Scan(&urows).Error
			out := make([]resengine.Bar, len(urows))
			for i, ur := range urows {
				out[i] = resengine.Bar{TimeMs: ur.OpenTime, Open: ur.Open, High: ur.High, Low: ur.Low, Close: ur.Close}
			}
			return out
		}
		sox := loadStdUS("^SOX")
		ndx := loadStdUS("^NDX")
		spx := loadStdUS("^GSPC")
		usLeadLoader = func(bars []resengine.FuturesBar) []resengine.USLeadSignal {
			return resengine.BuildUSLeadSeries(bars, sox, ndx, spx)
		}
	}

	primaryDS, err := s.buildFuturesTrainDataset(ctx, primarySym, fmt.Sprintf("%s (%s)", sp.ContractType, primarySym), trainSpec, req, rollGaps, usLeadLoader)
	if err != nil {
		finish(TaskStatusFailed, err.Error(), nil)
		return
	}
	datasets := []resengine.FuturesTrainDataset{primaryDS}

	seenSym := map[string]bool{primarySym: true}
	for _, rawSym := range req.ExtraTrainSymbols {
		sym := strings.TrimSpace(rawSym)
		if sym == "" || seenSym[sym] {
			continue
		}
		seenSym[sym] = true
		var lastPrice float64
		_ = s.db.WithContext(ctx).Raw("SELECT close FROM k_lines WHERE symbol = ? AND interval = '1d' AND open_time <= ? ORDER BY open_time DESC LIMIT 1", sym, sp.TrainCutoffMs).Scan(&lastPrice).Error
		proxySpec := resengine.SpecGenericTrainProxy(sym, lastPrice)
		ds, derr := s.buildFuturesTrainDataset(ctx, sym, sym+" (代理訓練期貨)", proxySpec, req, rollGaps, nil)
		if derr == nil {
			datasets = append(datasets, ds)
		}
	}

	cutoffStr := time.UnixMilli(sp.TrainCutoffMs).UTC().Format("2006-01-02")
	phaseText := fmt.Sprintf("期貨訓練集 (≤ %s) Sobol + 演化搜尋中（%d 個訓練市場，Option B 強制檢核）", cutoffStr, len(datasets))
	job.mu.Lock()
	job.dto.Phase = phaseText
	job.mu.Unlock()
	_ = s.db.Model(&saasstore.ResonanceFuturesSearchTask{}).Where("id = ?", taskID).Update("phase", phaseText).Error

	out, err := resengine.RunFuturesSearch(ctx, datasets, sp, func(done, total int) {
		job.mu.Lock()
		job.dto.Done = done
		job.dto.Total = total
		job.mu.Unlock()
		if done%50 == 0 || done == total {
			_ = s.db.Model(&saasstore.ResonanceFuturesSearchTask{}).Where("id = ?", taskID).Updates(map[string]any{"done": done, "total": total}).Error
		}
	})
	if err != nil {
		if ctx.Err() != nil {
			finish(TaskStatusCancelled, "", nil)
		} else {
			finish(TaskStatusFailed, err.Error(), nil)
		}
		return
	}

	revealPhase := fmt.Sprintf("排名凍結，事後揭露真實期貨全區間／訓練／盲測 (> %s) 績效", cutoffStr)
	job.mu.Lock()
	job.dto.Phase = revealPhase
	job.mu.Unlock()

	var testStartMs, testEndMs int64
	var testBars int
	for i := range out.Results {
		if ctx.Err() != nil {
			finish(TaskStatusCancelled, "", nil)
			return
		}
		r := &out.Results[i]
		btReq := FuturesBacktestRequest{
			ContractType:   sp.ContractType,
			ExecMode:       sp.ExecMode,
			InitialCapital: sp.InitialCapital,
			ModelMode:      sp.ModelMode,
			ModelID:        sp.ModelID,
			MRBoost:        sp.MRBoost,
			UseMR3:         sp.UseMR3,
			TriRegime:      r.TriRegime,
			Sizing:         r.Sizing,
		}
		if _, splits, serr := s.ComputeFuturesSplitsAtCutoff(ctx, userID, btReq, sp.TrainCutoffMs); serr == nil && splits != nil {
			r.Splits = splits
			if i == 0 && splits.Test != nil {
				if t0, err := time.Parse("2006-01-02", splits.Test.StartDate); err == nil {
					testStartMs = t0.UnixMilli()
				}
				if t1, err := time.Parse("2006-01-02", splits.Test.EndDate); err == nil {
					testEndMs = t1.UnixMilli()
				}
				testBars = splits.Test.TradeCount
			}
		}
	}
	if len(out.Audit.Markets) > 0 && testStartMs > 0 {
		out.Audit.Markets[0].TestStartMs = testStartMs
		out.Audit.Markets[0].TestEndMs = testEndMs
		out.Audit.Markets[0].TestBars = testBars
	}
	out.Trace = append(out.Trace, resengine.SearchTraceEvent{
		ID: len(out.Trace) + 1, Level: "summary", TimeMs: time.Now().UnixMilli(),
		Source: "blind_reveal", Scope: "post_search",
		Message: fmt.Sprintf("排名凍結後已完成 %d 名期貨候選之事後真實契約三段績效揭露", len(out.Results)),
		Fields:  map[string]any{"cutoff_date": cutoffStr, "contract": sp.ContractType, "exec": sp.ExecMode, "ranking_reordered": false},
	})

	finish(TaskStatusCompleted, "", out)
}

func (s *Service) ListFuturesSearchTasks(ctx context.Context, userID uint, limit int) ([]FuturesSearchTaskDTO, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	var rows []saasstore.ResonanceFuturesSearchTask
	if err := s.db.WithContext(ctx).Where("owner_user_id = ?", userID).Order("id DESC").Limit(limit).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]FuturesSearchTaskDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, s.toFuturesSearchDTO(r, false))
	}
	return out, nil
}

func (s *Service) GetFuturesSearchTask(ctx context.Context, userID uint, id uint) (*FuturesSearchTaskDTO, error) {
	futuresJobsMu.Lock()
	active := futuresJobs[id]
	futuresJobsMu.Unlock()
	if active != nil && active.userID == userID {
		snap := active.snapshot()
		return &snap, nil
	}
	var row saasstore.ResonanceFuturesSearchTask
	if err := s.db.WithContext(ctx).Where("id = ? AND owner_user_id = ?", id, userID).First(&row).Error; err != nil {
		return nil, fmt.Errorf("找不到指定的期貨搜尋任務")
	}
	dto := s.toFuturesSearchDTO(row, true)
	return &dto, nil
}

func (s *Service) CancelFuturesSearchTask(ctx context.Context, userID uint, id uint) error {
	futuresJobsMu.Lock()
	active := futuresJobs[id]
	futuresJobsMu.Unlock()
	if active != nil && active.userID == userID {
		active.cancel()
		return nil
	}
	now := time.Now().UTC()
	res := s.db.WithContext(ctx).Model(&saasstore.ResonanceFuturesSearchTask{}).
		Where("id = ? AND owner_user_id = ? AND status = ?", id, userID, TaskStatusRunning).
		Updates(map[string]any{"status": TaskStatusCancelled, "completed_at": &now})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("找不到運行中的期貨搜尋任務")
	}
	return nil
}

func (s *Service) DeleteFuturesSearchTask(ctx context.Context, userID uint, id uint) error {
	_ = s.CancelFuturesSearchTask(ctx, userID, id)
	res := s.db.WithContext(ctx).Where("id = ? AND owner_user_id = ?", id, userID).Delete(&saasstore.ResonanceFuturesSearchTask{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("找不到指定的期貨搜尋任務")
	}
	return nil
}

func (s *Service) VerifyFuturesSearchCandidate(ctx context.Context, userID uint, id uint, rank int) (*resengine.SearchVerifyResult, error) {
	dto, err := s.GetFuturesSearchTask(ctx, userID, id)
	if err != nil {
		return nil, err
	}
	var target *resengine.FuturesSearchCandidate
	for i := range dto.Results {
		if dto.Results[i].Rank == rank {
			target = &dto.Results[i]
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("找不到第 #%d 名期貨候選參數", rank)
	}
	cutoff := dto.TrainCutoffMs
	if cutoff <= 0 {
		cutoff = time.Date(2004, 12, 31, 23, 59, 59, 0, time.UTC).UnixMilli()
	}
	var modelID uint
	var mrBoost float64
	var useMR3 bool
	if dto.Spec != nil {
		modelID = dto.Spec.Search.ModelID
		mrBoost = dto.Spec.Search.MRBoost
		useMR3 = dto.Spec.Search.UseMR3
	}
	capAmt := 1_000_000.0
	if dto.Spec != nil && dto.Spec.Search.InitialCapital > 0 {
		capAmt = dto.Spec.Search.InitialCapital
	}
	btReq := FuturesBacktestRequest{
		ContractType:   dto.ContractType,
		ExecMode:       dto.ExecMode,
		InitialCapital: capAmt,
		ModelMode:      dto.ModelMode,
		ModelID:        modelID,
		MRBoost:        mrBoost,
		UseMR3:         useMR3,
		TriRegime:      target.TriRegime,
		Sizing:         target.Sizing,
	}
	_, splits, err := s.ComputeFuturesSplitsAtCutoff(ctx, userID, btReq, cutoff)
	if err != nil {
		return nil, err
	}
	var origTrainCal float64
	var trRet, trDD float64
	if splits.Train != nil {
		trRet = splits.Train.AnnualizedReturnPct
		trDD = splits.Train.MaxDrawdownPct
	}
	if target.Splits != nil && target.Splits.Train != nil {
		origTrainCal = target.Splits.Train.CalmarRatio
	} else {
		origTrainCal = target.Train.CalmarRatio
	}
	var actualTrainCal float64
	if splits.Train != nil {
		actualTrainCal = splits.Train.CalmarRatio
	}
	diff := math.Abs(actualTrainCal - origTrainCal)
	out := &resengine.SearchVerifyResult{
		Verified:       diff < 1e-3,
		Rank:           rank,
		MaxDiff:        math.Round(diff*100000) / 100000,
		TrainScore:     actualTrainCal,
		OrigTrainScore: origTrainCal,
		TrainReturnPct: trRet,
		TrainMaxDDPct:  trDD,
		Message:        fmt.Sprintf("已以同一契約與截斷日（%s）獨立重算期貨三段績效：主契約訓練 Calmar %.2f（原 %.2f，誤差 %.5f）", time.UnixMilli(cutoff).UTC().Format("2006-01-02"), actualTrainCal, origTrainCal, diff),
	}
	if splits.Test != nil {
		teRet := splits.Test.AnnualizedReturnPct
		teDD := splits.Test.MaxDrawdownPct
		teCal := splits.Test.CalmarRatio
		out.TestReturnPct = &teRet
		out.TestMaxDDPct = &teDD
		out.TestCalmar = &teCal
	}
	return out, nil
}

func (s *Service) toFuturesSearchDTO(r saasstore.ResonanceFuturesSearchTask, includeDetail bool) FuturesSearchTaskDTO {
	dto := FuturesSearchTaskDTO{
		ID:             r.ID,
		CreatedAt:      r.CreatedAt,
		UpdatedAt:      r.UpdatedAt,
		Name:           r.Name,
		ContractType:   r.ContractType,
		ExecMode:       r.ExecMode,
		ModelMode:      r.ModelMode,
		Status:         r.Status,
		TraceMode:      defaultTraceMode(r.TraceMode),
		Seed:           r.Seed,
		TrainCutoffMs:  r.TrainCutoffMs,
		Done:           r.Done,
		Total:          r.Total,
		QualifiedCount: r.QualifiedCount,
		BestScore:      r.BestScore,
		Phase:          r.Phase,
		ErrorMessage:   r.ErrorMessage,
		StartedAt:      r.StartedAt,
		CompletedAt:    r.CompletedAt,
	}
	futuresJobsMu.Lock()
	active := futuresJobs[r.ID]
	futuresJobsMu.Unlock()
	if active != nil {
		snap := active.snapshot()
		if !includeDetail {
			snap.Results = nil
			snap.Audit = nil
			snap.GridCoverage = nil
			snap.Observations = nil
			snap.Trace = nil
		}
		return snap
	}
	if includeDetail {
		if r.SpecJSON != "" {
			var sp StartFuturesSearchRequest
			if json.Unmarshal([]byte(r.SpecJSON), &sp) == nil {
				dto.Spec = &sp
			}
		}
		if r.ResultsJSON != "" {
			var res []resengine.FuturesSearchCandidate
			if json.Unmarshal([]byte(r.ResultsJSON), &res) == nil {
				dto.Results = res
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
