package resonance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	resengine "quantsaas/internal/resonance"
	"quantsaas/internal/saas/marketdata"
	saasstore "quantsaas/internal/saas/store"

	"gorm.io/gorm"
)

const (
	TaskStatusQueued    = "queued"
	TaskStatusRunning   = "running"
	TaskStatusPaused    = "paused"
	TaskStatusCompleted = "completed"
	TaskStatusCancelled = "cancelled"
	TaskStatusFailed    = "failed"
)

type activeSearch struct {
	cancel      context.CancelFunc
	paused      atomic.Bool
	startedAt   time.Time
	total       int64
	completed   atomic.Int64
	qualified   atomic.Int64
	bestScoreMu sync.Mutex
	bestScore   float64
	hasBest     bool
}

type Service struct {
	db         *gorm.DB
	marketData *marketdata.Service
	mu         sync.RWMutex
	active     map[uint]*activeSearch
}

func NewService(db *gorm.DB, md *marketdata.Service) *Service {
	return &Service{
		db:         db,
		marketData: md,
		active:     make(map[uint]*activeSearch),
	}
}

type CreateSearchTaskRequest struct {
	Name         string                 `json:"name"`
	InstrumentID string                 `json:"instrument_id"`
	VersionID    uint                   `json:"version_id"`
	SymbolLabel  string                 `json:"symbol_label"`
	Interval     string                 `json:"interval"`
	StartTimeMs  int64                  `json:"start_time_ms"`
	EndTimeMs    int64                  `json:"end_time_ms"`
	Search       resengine.SearchConfig `json:"search"`
}

type SearchTaskDTO struct {
	ID                  uint                        `json:"id"`
	CreatedAt           time.Time                   `json:"created_at"`
	UpdatedAt           time.Time                   `json:"updated_at"`
	Name                string                      `json:"name"`
	InstrumentID        string                      `json:"instrument_id"`
	VersionID           uint                        `json:"version_id"`
	SymbolLabel         string                      `json:"symbol_label"`
	Interval            string                      `json:"interval"`
	StartTimeMs         int64                       `json:"start_time_ms"`
	EndTimeMs           int64                       `json:"end_time_ms"`
	BarCount            int                         `json:"bar_count"`
	SplitIndex          int                         `json:"split_index"`
	SplitTimeMs         int64                       `json:"split_time_ms"`
	Status              string                      `json:"status"`
	Generation          int                         `json:"generation"`
	Objective           string                      `json:"objective"`
	Method              string                      `json:"method"`
	TrainRatio          float64                     `json:"train_ratio"`
	MinTrades           int                         `json:"min_trades"`
	TotalCandidates     int                         `json:"total_candidates"`
	CompletedCandidates int                         `json:"completed_candidates"`
	QualifiedCandidates int                         `json:"qualified_candidates"`
	ProgressPct         float64                     `json:"progress_pct"`
	BestScore           float64                     `json:"best_score"`
	ElapsedMs           int64                       `json:"elapsed_ms"`
	ErrorMessage        string                      `json:"error_message,omitempty"`
	StartedAt           *time.Time                  `json:"started_at,omitempty"`
	CompletedAt         *time.Time                  `json:"completed_at,omitempty"`
	SearchSpec          *resengine.SearchConfig     `json:"search_spec,omitempty"`
	TopResults          []resengine.CandidateResult `json:"top_results,omitempty"`
}

type SavedModelDTO struct {
	ID             uint              `json:"id"`
	CreatedAt      time.Time         `json:"created_at"`
	UpdatedAt      time.Time         `json:"updated_at"`
	Name           string            `json:"name"`
	Notes          string            `json:"notes"`
	Tags           string            `json:"tags"`
	Roles          []string          `json:"roles,omitempty"`
	AssetTarget    string            `json:"asset_target"`
	SourceMethod   string            `json:"source_method,omitempty"`
	StrategyNeed   string            `json:"strategy_need,omitempty"`
	SourceTaskID   *uint             `json:"source_task_id,omitempty"`
	InstrumentID   string            `json:"instrument_id"`
	VersionID      uint              `json:"version_id"`
	SymbolLabel    string            `json:"symbol_label"`
	Interval       string            `json:"interval"`
	Params         resengine.Params              `json:"params"`
	Summary        resengine.Summary             `json:"summary"`
	Markets        []resengine.MarketEvalSummary `json:"markets,omitempty"`
	CalmarRatio    float64                       `json:"calmar_ratio"`
	TotalReturnPct float64           `json:"total_return_pct"`
	MaxDrawdownPct float64           `json:"max_drawdown_pct"`
	TradeCount     int               `json:"trade_count"`
}

type CreateSavedModelRequest struct {
	Name         string            `json:"name"`
	Notes        string            `json:"notes"`
	Tags         string            `json:"tags"`
	Roles        []string          `json:"roles,omitempty"`
	AssetTarget  string            `json:"asset_target,omitempty"`
	SourceMethod string            `json:"source_method,omitempty"`
	StrategyNeed string            `json:"strategy_need,omitempty"`
	SourceTaskID *uint             `json:"source_task_id,omitempty"`
	InstrumentID string            `json:"instrument_id"`
	VersionID    uint              `json:"version_id"`
	SymbolLabel  string            `json:"symbol_label"`
	Interval     string            `json:"interval"`
	Params       resengine.Params              `json:"params"`
	Summary      resengine.Summary             `json:"summary"`
	Markets      []resengine.MarketEvalSummary `json:"markets,omitempty"`
}

type UpdateSavedModelRequest struct {
	Name         string   `json:"name"`
	Notes        string   `json:"notes"`
	Tags         string   `json:"tags"`
	Roles        []string `json:"roles,omitempty"`
	AssetTarget  *string  `json:"asset_target,omitempty"`
	SourceMethod *string  `json:"source_method,omitempty"`
	StrategyNeed *string  `json:"strategy_need,omitempty"`
}

func (s *Service) loadSearchDatasets(
	ctx context.Context,
	userID uint,
	primaryInstrumentID string,
	primaryVersionID uint,
	primaryLabel string,
	interval string,
	startMs int64,
	endMs int64,
	cfg resengine.SearchConfig,
) ([]resengine.MarketDataset, error) {
	loadOne := func(instID string, verID uint, iv string, label string) (resengine.MarketDataset, error) {
		iv = strings.TrimSpace(iv)
		if iv == "" {
			iv = interval
		}
		rawBars, err := s.marketData.MarketChartBars(ctx, userID, strings.TrimSpace(instID), verID, iv, startMs, endMs, 50000)
		if err != nil {
			return resengine.MarketDataset{}, err
		}
		if len(rawBars) < 80 {
			return resengine.MarketDataset{}, fmt.Errorf("標的 %s K 線筆數不足（目前 %d 根，參數搜尋至少需 80 根）", label, len(rawBars))
		}
		bars := make([]resengine.Bar, len(rawBars))
		for i, b := range rawBars {
			bars[i] = resengine.Bar{
				TimeMs: b.OpenTime,
				Open:   b.Open,
				High:   b.High,
				Low:    b.Low,
				Close:  b.Close,
				Volume: b.Volume,
			}
		}
		if strings.TrimSpace(label) == "" {
			label = strings.TrimSpace(instID)
		}
		return resengine.MarketDataset{
			Label:      label,
			Bars:       bars,
			SplitIndex: resengine.SplitBarIndex(len(bars), cfg.TrainRatio),
		}, nil
	}

	primary, err := loadOne(primaryInstrumentID, primaryVersionID, interval, primaryLabel)
	if err != nil {
		return nil, err
	}
	datasets := []resengine.MarketDataset{primary}
	seen := map[string]bool{
		fmt.Sprintf("%s|%d", strings.TrimSpace(primaryInstrumentID), primaryVersionID): true,
	}
	for _, ex := range cfg.ExtraTargets {
		key := fmt.Sprintf("%s|%d", strings.TrimSpace(ex.InstrumentID), ex.VersionID)
		if seen[key] || (strings.TrimSpace(ex.InstrumentID) == "" && ex.VersionID == 0) {
			continue
		}
		seen[key] = true
		ds, err := loadOne(ex.InstrumentID, ex.VersionID, ex.Interval, ex.SymbolLabel)
		if err != nil {
			return nil, err
		}
		datasets = append(datasets, ds)
	}
	return datasets, nil
}

func (s *Service) StartSearchTask(ctx context.Context, userID uint, req CreateSearchTaskRequest) (*SearchTaskDTO, error) {
	if s.db == nil {
		return nil, fmt.Errorf("資料庫未就緒")
	}
	if strings.TrimSpace(req.InstrumentID) == "" && req.VersionID == 0 {
		return nil, fmt.Errorf("請選擇行情標的")
	}
	interval := strings.TrimSpace(req.Interval)
	if interval == "" {
		interval = "1d"
	}
	cfg, err := resengine.NormalizeSearchConfig(req.Search)
	if err != nil {
		return nil, err
	}
	isGA := cfg.Method == resengine.SearchMethodGA
	var candidates []resengine.Params
	var popSize, generations int
	plannedTotal := cfg.MaxSamples
	if isGA {
		popSize, generations = resengine.GAPlan(cfg.MaxSamples)
		plannedTotal = popSize * generations
	} else {
		candidates, err = resengine.GenerateCandidates(cfg)
		if err != nil {
			return nil, err
		}
		if len(candidates) == 0 {
			return nil, fmt.Errorf("搜尋空間未產生任何合法參數組合，請確認均線與指標範圍設定")
		}
		plannedTotal = len(candidates)
	}

	startMs := req.StartTimeMs
	endMs := req.EndTimeMs
	if startMs <= 0 {
		startMs = 1
	}
	if endMs <= 0 {
		endMs = time.Now().AddDate(5, 0, 0).UnixMilli()
	}

	symbolLabel := strings.TrimSpace(req.SymbolLabel)
	if symbolLabel == "" {
		symbolLabel = strings.TrimSpace(req.InstrumentID)
	}
	datasets, err := s.loadSearchDatasets(ctx, userID, req.InstrumentID, req.VersionID, symbolLabel, interval, startMs, endMs, cfg)
	if err != nil {
		return nil, err
	}
	bars := datasets[0].Bars
	splitIdx := datasets[0].SplitIndex
	var splitTimeMs int64
	if splitIdx > 0 && splitIdx < len(bars) {
		splitTimeMs = bars[splitIdx].TimeMs
	}
	if len(datasets) > 1 {
		labels := make([]string, len(datasets))
		for i, d := range datasets {
			labels[i] = d.Label
		}
		symbolLabel = fmt.Sprintf("聯測 %d 市場 (%s)", len(datasets), strings.Join(labels, " + "))
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		if isGA {
			name = fmt.Sprintf("%s [%s] GA演化 (%d×%d代)", symbolLabel, interval, popSize, generations)
		} else {
			name = fmt.Sprintf("%s [%s] 共鳴搜尋 (%d組)", symbolLabel, interval, plannedTotal)
		}
	}

	specBytes, _ := json.Marshal(cfg)
	now := time.Now().UTC()
	row := saasstore.ResonanceSearchTask{
		OwnerUserID:         userID,
		Name:                name,
		InstrumentID:        strings.TrimSpace(req.InstrumentID),
		VersionID:           req.VersionID,
		SymbolLabel:         symbolLabel,
		Interval:            interval,
		StartTimeMs:         bars[0].TimeMs,
		EndTimeMs:           bars[len(bars)-1].TimeMs,
		BarCount:            len(bars),
		SplitIndex:          splitIdx,
		SplitTimeMs:         splitTimeMs,
		Status:              TaskStatusRunning,
		Generation:          1,
		Objective:           cfg.Objective,
		Method:              cfg.Method,
		TrainRatio:          cfg.TrainRatio,
		MinTrades:           cfg.MinTrades,
		TotalCandidates:     plannedTotal,
		CompletedCandidates: 0,
		QualifiedCandidates: 0,
		ProgressPct:         0,
		BestScore:           0,
		SearchSpecJSON:      string(specBytes),
		TopResultsJSON:      "[]",
		StartedAt:           &now,
	}
	if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
		return nil, fmt.Errorf("建立搜尋任務失敗: %w", err)
	}

	runCtx, cancel := context.WithCancel(context.Background())
	act := &activeSearch{
		cancel:    cancel,
		startedAt: now,
		total:     int64(plannedTotal),
	}
	s.mu.Lock()
	s.active[row.ID] = act
	s.mu.Unlock()

	if isGA {
		go s.runGAWorker(runCtx, row.ID, datasets, cfg, act, nil, 0, 1, popSize, generations)
	} else {
		go s.runSearchWorker(runCtx, row.ID, datasets, candidates, cfg, act, nil, 0, 0)
	}

	return s.toTaskDTO(row, false), nil
}

type ContinueSearchTaskRequest struct {
	Mode         string `json:"mode"`          // "refine" (default) | "expand"
	ExtraSamples int    `json:"extra_samples"` // default 400
}

func (s *Service) ContinueSearchTask(ctx context.Context, userID uint, taskID uint, req ContinueSearchTaskRequest) (*SearchTaskDTO, error) {
	if s.db == nil {
		return nil, fmt.Errorf("資料庫未就緒")
	}
	var row saasstore.ResonanceSearchTask
	if err := s.db.WithContext(ctx).Where("id = ? AND owner_user_id = ?", taskID, userID).First(&row).Error; err != nil {
		return nil, fmt.Errorf("找不到指定的搜尋任務")
	}
	s.mu.RLock()
	_, alreadyRunning := s.active[taskID]
	s.mu.RUnlock()
	if alreadyRunning || row.Status == TaskStatusRunning || row.Status == TaskStatusQueued {
		return nil, fmt.Errorf("此任務仍在運算中，請待完成或取消後再接續")
	}

	var cfg resengine.SearchConfig
	if err := json.Unmarshal([]byte(row.SearchSpecJSON), &cfg); err != nil {
		cfg = resengine.DefaultSearchConfig()
	}
	cfg, _ = resengine.NormalizeSearchConfig(cfg)

	var prevTop []resengine.CandidateResult
	_ = json.Unmarshal([]byte(row.TopResultsJSON), &prevTop)

	extra := req.ExtraSamples
	if extra <= 0 {
		extra = 400
	}
	if extra > 10000 {
		extra = 10000
	}
	mode := strings.ToLower(strings.TrimSpace(req.Mode))
	if mode == "" {
		mode = "refine"
	}

	exclude := make(map[string]struct{}, len(prevTop))
	elites := make([]resengine.Params, 0, 12)
	for _, c := range prevTop {
		exclude[resengine.ParamKey(c.Params)] = struct{}{}
		if len(elites) < 10 {
			elites = append(elites, c.Params)
		}
	}

	nextSeed := time.Now().UnixNano()
	useGA := mode == "refine" && len(prevTop) >= 2
	var newCandidates []resengine.Params
	var popSize, gens int
	plannedExtra := extra
	if useGA {
		popSize, gens = resengine.GAPlan(extra)
		plannedExtra = popSize * gens
		cfg.Seed = nextSeed
	} else if mode == "refine" && len(elites) > 0 {
		newCandidates = resengine.GenerateRefinedCandidates(elites, cfg, extra, nextSeed, exclude)
		plannedExtra = len(newCandidates)
	} else {
		expCfg := cfg
		expCfg.Method = resengine.SearchMethodRandom
		expCfg.MaxSamples = extra
		expCfg.Seed = nextSeed
		rawCands, err := resengine.GenerateCandidates(expCfg)
		if err != nil {
			return nil, err
		}
		for _, p := range rawCands {
			if _, dup := exclude[resengine.ParamKey(p)]; !dup {
				newCandidates = append(newCandidates, p)
			}
		}
		plannedExtra = len(newCandidates)
	}
	if !useGA && len(newCandidates) == 0 {
		return nil, fmt.Errorf("未能產生新的未探索參數組合，可嘗試切換為擴大探索模式")
	}

	datasets, err := s.loadSearchDatasets(ctx, userID, row.InstrumentID, row.VersionID, row.SymbolLabel, row.Interval, row.StartTimeMs, row.EndTimeMs, cfg)
	if err != nil {
		return nil, err
	}
	if len(datasets) == 1 && row.SplitIndex > 0 && row.SplitIndex < len(datasets[0].Bars) {
		datasets[0].SplitIndex = row.SplitIndex
	}

	baseCompleted := row.CompletedCandidates
	baseQualified := row.QualifiedCandidates
	newTotal := baseCompleted + plannedExtra
	newGen := row.Generation + 1
	if newGen < 2 {
		newGen = 2
	}
	now := time.Now().UTC()
	if err := s.db.WithContext(ctx).Model(&row).Updates(map[string]any{
		"status":           TaskStatusRunning,
		"generation":       newGen,
		"total_candidates": newTotal,
		"progress_pct":     math.Round(float64(baseCompleted)/float64(newTotal)*1000) / 10,
		"started_at":       &now,
		"completed_at":     nil,
	}).Error; err != nil {
		return nil, err
	}
	row.Status = TaskStatusRunning
	row.Generation = newGen
	row.TotalCandidates = newTotal

	runCtx, cancel := context.WithCancel(context.Background())
	act := &activeSearch{
		cancel:    cancel,
		startedAt: now,
		total:     int64(newTotal),
		bestScore: row.BestScore,
		hasBest:   len(prevTop) > 0,
	}
	act.completed.Store(int64(baseCompleted))
	act.qualified.Store(int64(baseQualified))

	s.mu.Lock()
	s.active[row.ID] = act
	s.mu.Unlock()

	if useGA {
		go s.runGAWorker(runCtx, row.ID, datasets, cfg, act, prevTop, baseCompleted, newGen, popSize, gens)
	} else {
		go s.runSearchWorker(runCtx, row.ID, datasets, newCandidates, cfg, act, prevTop, baseCompleted, baseQualified)
	}
	return s.toTaskDTO(row, true), nil
}

func (s *Service) runSearchWorker(
	ctx context.Context,
	taskID uint,
	datasets []resengine.MarketDataset,
	candidates []resengine.Params,
	cfg resengine.SearchConfig,
	act *activeSearch,
	prevTop []resengine.CandidateResult,
	baseCompleted int,
	baseQualified int,
) {
	defer func() {
		s.mu.Lock()
		delete(s.active, taskID)
		s.mu.Unlock()
	}()

	workers := runtime.NumCPU()
	if workers > 4 {
		workers = 4
	}
	if workers < 1 {
		workers = 1
	}

	jobs := make(chan int, workers*4)
	results := make([]resengine.CandidateResult, len(candidates))
	valid := make([]bool, len(candidates))

	var lastPersistMu sync.Mutex
	lastPersist := time.Now()
	total := baseCompleted + len(candidates)
	_ = baseQualified

	persistProgress := func(force bool) {
		lastPersistMu.Lock()
		if !force && time.Since(lastPersist) < 400*time.Millisecond {
			lastPersistMu.Unlock()
			return
		}
		lastPersist = time.Now()
		lastPersistMu.Unlock()

		comp := int(act.completed.Load())
		qual := int(act.qualified.Load())
		pct := 0.0
		if total > 0 {
			pct = math.Round(float64(comp)/float64(total)*1000) / 10
		}
		act.bestScoreMu.Lock()
		best := act.bestScore
		act.bestScoreMu.Unlock()

		_ = s.db.Model(&saasstore.ResonanceSearchTask{}).
			Where("id = ?", taskID).
			Updates(map[string]any{
				"completed_candidates": comp,
				"qualified_candidates": qual,
				"progress_pct":         pct,
				"best_score":           best,
			}).Error
	}

	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				if ctx.Err() != nil {
					return
				}
				cand, err := resengine.EvaluateCandidateMultiMarket(datasets, candidates[idx], cfg.Objective, cfg.MinTrades, cfg.MaxDrawdownLimitPct)
				if err == nil {
					results[idx] = cand
					valid[idx] = true
					if cand.Qualified {
						act.qualified.Add(1)
						act.bestScoreMu.Lock()
						if !act.hasBest || cand.Score > act.bestScore {
							act.bestScore = cand.Score
							act.hasBest = true
						}
						act.bestScoreMu.Unlock()
					}
				}
				comp := act.completed.Add(1)
				if comp%20 == 0 {
					persistProgress(false)
				}
			}
		}()
	}

	cancelled := false
	for i := range candidates {
		select {
		case <-ctx.Done():
			cancelled = true
		case jobs <- i:
		}
		if cancelled {
			break
		}
	}
	close(jobs)
	wg.Wait()

	collected := make([]resengine.CandidateResult, 0, len(candidates))
	for i, ok := range valid {
		if ok {
			collected = append(collected, results[i])
		}
	}
	ranked := resengine.MergeAndRankCandidates(prevTop, collected, cfg.TopK)
	topBytes, _ := json.Marshal(ranked)

	status := TaskStatusCompleted
	if cancelled || ctx.Err() != nil {
		status = TaskStatusCancelled
	}
	comp := int(act.completed.Load())
	qual := int(act.qualified.Load())
	pct := 100.0
	if status != TaskStatusCompleted && total > 0 {
		pct = math.Round(float64(comp)/float64(total)*1000) / 10
	}
	best := 0.0
	if len(ranked) > 0 && ranked[0].Qualified {
		best = ranked[0].Score
	}
	completedAt := time.Now().UTC()
	_ = s.db.Model(&saasstore.ResonanceSearchTask{}).
		Where("id = ?", taskID).
		Updates(map[string]any{
			"status":               status,
			"completed_candidates": comp,
			"qualified_candidates": qual,
			"progress_pct":         pct,
			"best_score":           best,
			"top_results_json":     string(topBytes),
			"completed_at":         &completedAt,
		}).Error
}

func (s *Service) runGAWorker(
	ctx context.Context,
	taskID uint,
	datasets []resengine.MarketDataset,
	cfg resengine.SearchConfig,
	act *activeSearch,
	prevTop []resengine.CandidateResult,
	baseCompleted int,
	startGen int,
	popSize int,
	generations int,
) {
	defer func() {
		s.mu.Lock()
		delete(s.active, taskID)
		s.mu.Unlock()
	}()

	workers := runtime.NumCPU()
	if workers > 4 {
		workers = 4
	}
	if workers < 1 {
		workers = 1
	}

	totalPlanned := baseCompleted + popSize*generations
	seen := make(map[string]struct{}, popSize*generations+len(prevTop))
	pool := make([]resengine.CandidateResult, 0, len(prevTop)+popSize*2)
	for _, c := range prevTop {
		seen[resengine.ParamKey(c.Params)] = struct{}{}
		pool = append(pool, c)
	}
	ranked := resengine.RankCandidates(pool, cfg.TopK)

	evalBatch := func(batch []resengine.Params) ([]resengine.CandidateResult, bool) {
		if len(batch) == 0 {
			return nil, false
		}
		jobs := make(chan int, workers*4)
		results := make([]resengine.CandidateResult, len(batch))
		valid := make([]bool, len(batch))
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				for idx := range jobs {
					if ctx.Err() != nil {
						return
					}
					cand, err := resengine.EvaluateCandidateMultiMarket(datasets, batch[idx], cfg.Objective, cfg.MinTrades, cfg.MaxDrawdownLimitPct)
					if err == nil {
						results[idx] = cand
						valid[idx] = true
						if cand.Qualified {
							act.qualified.Add(1)
							act.bestScoreMu.Lock()
							if !act.hasBest || cand.Score > act.bestScore {
								act.bestScore = cand.Score
								act.hasBest = true
							}
							act.bestScoreMu.Unlock()
						}
					}
					act.completed.Add(1)
				}
			}()
		}
		cancelled := false
		for i := range batch {
			select {
			case <-ctx.Done():
				cancelled = true
			case jobs <- i:
			}
			if cancelled {
				break
			}
		}
		close(jobs)
		wg.Wait()

		out := make([]resengine.CandidateResult, 0, len(batch))
		for i, ok := range valid {
			if ok {
				out = append(out, results[i])
			}
		}
		return out, cancelled
	}

	cancelled := false
	currentGen := startGen
	for g := 0; g < generations; g++ {
		if ctx.Err() != nil {
			cancelled = true
			break
		}
		currentGen = startGen + g
		genSeed := cfg.Seed + int64(currentGen)*104729

		var batch []resengine.Params
		if g == 0 && len(pool) < 2 {
			// Use Joe-Kuo Sobol low-discrepancy quasi-random sequence for Gen 0 uniform coverage
			batch = resengine.GenerateSobolCandidates(cfg, popSize, genSeed, seen)
		} else {
			batch = resengine.BreedNextGeneration(pool, cfg, popSize, g, generations, genSeed, seen)
		}

		genResults, wasCancelled := evalBatch(batch)
		if len(genResults) > 0 {
			pool = append(pool, genResults...)
			// Keep bounded breeding pool of top 300 to stay low-memory while preserving diversity
			if len(pool) > 300 {
				pool = resengine.RankCandidates(pool, 300)
			}
			ranked = resengine.MergeAndRankCandidates(ranked, genResults, cfg.TopK)
		}

		comp := int(act.completed.Load())
		qual := int(act.qualified.Load())
		pct := 0.0
		if totalPlanned > 0 {
			pct = math.Min(99.5, math.Round(float64(comp)/float64(totalPlanned)*1000)/10)
		}
		best := 0.0
		if len(ranked) > 0 && ranked[0].Qualified {
			best = ranked[0].Score
		}
		topBytes, _ := json.Marshal(ranked)
		_ = s.db.Model(&saasstore.ResonanceSearchTask{}).
			Where("id = ?", taskID).
			Updates(map[string]any{
				"generation":           currentGen,
				"completed_candidates": comp,
				"qualified_candidates": qual,
				"progress_pct":         pct,
				"best_score":           best,
				"top_results_json":     string(topBytes),
			}).Error

		if wasCancelled {
			cancelled = true
			break
		}
	}

	status := TaskStatusCompleted
	if cancelled || ctx.Err() != nil {
		if act.paused.Load() {
			status = TaskStatusPaused
		} else {
			status = TaskStatusCancelled
		}
	}
	comp := int(act.completed.Load())
	qual := int(act.qualified.Load())
	pct := 100.0
	finalTotal := comp
	if status != TaskStatusCompleted && totalPlanned > 0 {
		finalTotal = totalPlanned
		pct = math.Round(float64(comp)/float64(totalPlanned)*1000) / 10
	}
	best := 0.0
	if len(ranked) > 0 && ranked[0].Qualified {
		best = ranked[0].Score
	}
	topBytes, _ := json.Marshal(ranked)
	var completedAt *time.Time
	if status != TaskStatusPaused {
		nowEnd := time.Now().UTC()
		completedAt = &nowEnd
	}
	_ = s.db.Model(&saasstore.ResonanceSearchTask{}).
		Where("id = ?", taskID).
		Updates(map[string]any{
			"status":               status,
			"generation":           currentGen,
			"total_candidates":     finalTotal,
			"completed_candidates": comp,
			"qualified_candidates": qual,
			"progress_pct":         pct,
			"best_score":           best,
			"top_results_json":     string(topBytes),
			"completed_at":         completedAt,
		}).Error
}

func (s *Service) ListSearchTasks(ctx context.Context, userID uint, limit int) ([]SearchTaskDTO, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	var rows []saasstore.ResonanceSearchTask
	if err := s.db.WithContext(ctx).
		Where("owner_user_id = ?", userID).
		Order("id DESC").
		Limit(limit).
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]SearchTaskDTO, 0, len(rows))
	for _, row := range rows {
		out = append(out, *s.toTaskDTO(row, false))
	}
	return out, nil
}

func (s *Service) GetSearchTask(ctx context.Context, userID uint, taskID uint) (*SearchTaskDTO, error) {
	var row saasstore.ResonanceSearchTask
	if err := s.db.WithContext(ctx).Where("id = ? AND owner_user_id = ?", taskID, userID).First(&row).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, fmt.Errorf("找不到指定的搜尋任務")
		}
		return nil, err
	}
	return s.toTaskDTO(row, true), nil
}

func (s *Service) PauseSearchTask(ctx context.Context, userID uint, taskID uint) error {
	var row saasstore.ResonanceSearchTask
	if err := s.db.WithContext(ctx).Where("id = ? AND owner_user_id = ?", taskID, userID).First(&row).Error; err != nil {
		return fmt.Errorf("找不到指定的搜尋任務")
	}
	s.mu.RLock()
	act := s.active[taskID]
	s.mu.RUnlock()
	if act != nil {
		act.paused.Store(true)
		act.cancel()
		return nil
	}
	if row.Status == TaskStatusRunning || row.Status == TaskStatusQueued {
		return s.db.WithContext(ctx).Model(&row).Updates(map[string]any{
			"status": TaskStatusPaused,
		}).Error
	}
	return nil
}

func (s *Service) ResumeSearchTask(ctx context.Context, userID uint, taskID uint) (*SearchTaskDTO, error) {
	var row saasstore.ResonanceSearchTask
	if err := s.db.WithContext(ctx).Where("id = ? AND owner_user_id = ?", taskID, userID).First(&row).Error; err != nil {
		return nil, fmt.Errorf("找不到指定的搜尋任務")
	}
	remaining := row.TotalCandidates - row.CompletedCandidates
	if remaining < 100 {
		remaining = 200
	}
	return s.ContinueSearchTask(ctx, userID, taskID, ContinueSearchTaskRequest{
		Mode:         "refine",
		ExtraSamples: remaining,
	})
}

func (s *Service) CancelSearchTask(ctx context.Context, userID uint, taskID uint) error {
	var row saasstore.ResonanceSearchTask
	if err := s.db.WithContext(ctx).Where("id = ? AND owner_user_id = ?", taskID, userID).First(&row).Error; err != nil {
		return fmt.Errorf("找不到指定的搜尋任務")
	}
	s.mu.RLock()
	act := s.active[taskID]
	s.mu.RUnlock()
	if act != nil {
		act.cancel()
		return nil
	}
	if row.Status == TaskStatusRunning || row.Status == TaskStatusQueued {
		now := time.Now().UTC()
		return s.db.WithContext(ctx).Model(&row).Updates(map[string]any{
			"status":       TaskStatusCancelled,
			"completed_at": &now,
		}).Error
	}
	return nil
}

func (s *Service) DeleteSearchTask(ctx context.Context, userID uint, taskID uint) error {
	_ = s.CancelSearchTask(ctx, userID, taskID)
	res := s.db.WithContext(ctx).Where("id = ? AND owner_user_id = ?", taskID, userID).Delete(&saasstore.ResonanceSearchTask{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("找不到指定的搜尋任務")
	}
	return nil
}

func (s *Service) toTaskDTO(row saasstore.ResonanceSearchTask, includeResults bool) *SearchTaskDTO {
	dto := &SearchTaskDTO{
		ID:                  row.ID,
		CreatedAt:           row.CreatedAt,
		UpdatedAt:           row.UpdatedAt,
		Name:                row.Name,
		InstrumentID:        row.InstrumentID,
		VersionID:           row.VersionID,
		SymbolLabel:         row.SymbolLabel,
		Interval:            row.Interval,
		StartTimeMs:         row.StartTimeMs,
		EndTimeMs:           row.EndTimeMs,
		BarCount:            row.BarCount,
		SplitIndex:          row.SplitIndex,
		SplitTimeMs:         row.SplitTimeMs,
		Status:              row.Status,
		Generation:          maxInt1(row.Generation),
		Objective:           row.Objective,
		Method:              row.Method,
		TrainRatio:          row.TrainRatio,
		MinTrades:           row.MinTrades,
		TotalCandidates:     row.TotalCandidates,
		CompletedCandidates: row.CompletedCandidates,
		QualifiedCandidates: row.QualifiedCandidates,
		ProgressPct:         row.ProgressPct,
		BestScore:           row.BestScore,
		ErrorMessage:        row.ErrorMessage,
		StartedAt:           row.StartedAt,
		CompletedAt:         row.CompletedAt,
	}

	s.mu.RLock()
	act := s.active[row.ID]
	s.mu.RUnlock()
	if act != nil {
		comp := int(act.completed.Load())
		dto.CompletedCandidates = comp
		dto.QualifiedCandidates = int(act.qualified.Load())
		if act.total > 0 {
			dto.ProgressPct = math.Round(float64(comp)/float64(act.total)*1000) / 10
		}
		act.bestScoreMu.Lock()
		if act.hasBest {
			dto.BestScore = act.bestScore
		}
		act.bestScoreMu.Unlock()
		dto.ElapsedMs = time.Since(act.startedAt).Milliseconds()
		dto.Status = TaskStatusRunning
	} else if row.StartedAt != nil && row.CompletedAt != nil {
		dto.ElapsedMs = row.CompletedAt.Sub(*row.StartedAt).Milliseconds()
	}

	if includeResults {
		if row.SearchSpecJSON != "" {
			var spec resengine.SearchConfig
			if err := json.Unmarshal([]byte(row.SearchSpecJSON), &spec); err == nil {
				dto.SearchSpec = &spec
			}
		}
		if row.TopResultsJSON != "" {
			var tops []resengine.CandidateResult
			if err := json.Unmarshal([]byte(row.TopResultsJSON), &tops); err == nil {
				dto.TopResults = tops
			}
		}
	}
	return dto
}

func (s *Service) ListModels(ctx context.Context, userID uint) ([]SavedModelDTO, error) {
	var rows []saasstore.ResonanceSavedModel
	if err := s.db.WithContext(ctx).
		Where("owner_user_id = ?", userID).
		Order("id DESC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]SavedModelDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, toSavedModelDTO(r))
	}
	return out, nil
}

func (s *Service) CreateModel(ctx context.Context, userID uint, req CreateSavedModelRequest) (*SavedModelDTO, error) {
	normParams, err := resengine.NormalizeAndValidate(req.Params)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = fmt.Sprintf("%s [%s] 共鳴模型", strings.TrimSpace(req.SymbolLabel), strings.TrimSpace(req.Interval))
	}
	paramsBytes, _ := json.Marshal(normParams)
	summaryBytes, _ := json.Marshal(req.Summary)
	marketsJSON := ""
	if len(req.Markets) > 0 {
		if b, err := json.Marshal(req.Markets); err == nil {
			marketsJSON = string(b)
		}
	}

	roles := req.Roles
	if len(roles) == 0 {
		roles = []string{"terminal", "ingredient"}
	}
	rolesBytes, _ := json.Marshal(roles)

	assetTarget := normalizeAssetTarget(req.AssetTarget, req.Tags, req.SourceMethod)

	row := saasstore.ResonanceSavedModel{
		OwnerUserID:    userID,
		Name:           name,
		Notes:          strings.TrimSpace(req.Notes),
		Tags:           strings.TrimSpace(req.Tags),
		RolesJSON:      string(rolesBytes),
		AssetTarget:    assetTarget,
		SourceMethod:   strings.TrimSpace(req.SourceMethod),
		StrategyNeed:   strings.TrimSpace(req.StrategyNeed),
		SourceTaskID:   req.SourceTaskID,
		InstrumentID:   strings.TrimSpace(req.InstrumentID),
		VersionID:      req.VersionID,
		SymbolLabel:    strings.TrimSpace(req.SymbolLabel),
		Interval:       strings.TrimSpace(req.Interval),
		ParamsJSON:     string(paramsBytes),
		SummaryJSON:    string(summaryBytes),
		MarketsJSON:    marketsJSON,
		CalmarRatio:    req.Summary.CalmarRatio,
		TotalReturnPct: req.Summary.TotalReturnPct,
		MaxDrawdownPct: req.Summary.MaxDrawdownPct,
		TradeCount:     req.Summary.TradeCount,
	}
	if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
		return nil, err
	}
	dto := toSavedModelDTO(row)
	return &dto, nil
}

func (s *Service) UpdateModel(ctx context.Context, userID uint, modelID uint, req UpdateSavedModelRequest) (*SavedModelDTO, error) {
	var row saasstore.ResonanceSavedModel
	if err := s.db.WithContext(ctx).Where("id = ? AND owner_user_id = ?", modelID, userID).First(&row).Error; err != nil {
		return nil, fmt.Errorf("找不到指定的共鳴模型")
	}
	updates := map[string]any{
		"notes": strings.TrimSpace(req.Notes),
		"tags":  strings.TrimSpace(req.Tags),
	}
	if name := strings.TrimSpace(req.Name); name != "" {
		updates["name"] = name
	}
	if req.Roles != nil {
		b, _ := json.Marshal(req.Roles)
		updates["roles_json"] = string(b)
	}
	if req.AssetTarget != nil {
		updates["asset_target"] = normalizeAssetTarget(*req.AssetTarget, "", "")
	}
	if req.SourceMethod != nil {
		updates["source_method"] = strings.TrimSpace(*req.SourceMethod)
	}
	if req.StrategyNeed != nil {
		updates["strategy_need"] = strings.TrimSpace(*req.StrategyNeed)
	}
	if err := s.db.WithContext(ctx).Model(&row).Updates(updates).Error; err != nil {
		return nil, err
	}
	_ = s.db.WithContext(ctx).First(&row, modelID).Error
	dto := toSavedModelDTO(row)
	return &dto, nil
}

func (s *Service) DeleteModel(ctx context.Context, userID uint, modelID uint) error {
	res := s.db.WithContext(ctx).Where("id = ? AND owner_user_id = ?", modelID, userID).Delete(&saasstore.ResonanceSavedModel{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("找不到指定的共鳴模型")
	}
	return nil
}

func maxInt1(v int) int {
	if v < 1 {
		return 1
	}
	return v
}

func toSavedModelDTO(r saasstore.ResonanceSavedModel) SavedModelDTO {
	var p resengine.Params
	_ = json.Unmarshal([]byte(r.ParamsJSON), &p)
	var sum resengine.Summary
	_ = json.Unmarshal([]byte(r.SummaryJSON), &sum)
	var markets []resengine.MarketEvalSummary
	if strings.TrimSpace(r.MarketsJSON) != "" {
		_ = json.Unmarshal([]byte(r.MarketsJSON), &markets)
	}
	var roles []string
	if strings.TrimSpace(r.RolesJSON) != "" {
		_ = json.Unmarshal([]byte(r.RolesJSON), &roles)
	}
	if len(roles) == 0 {
		roles = []string{"terminal", "ingredient"}
	}
	return SavedModelDTO{
		ID:             r.ID,
		CreatedAt:      r.CreatedAt,
		UpdatedAt:      r.UpdatedAt,
		Name:           r.Name,
		Notes:          r.Notes,
		Tags:           r.Tags,
		Roles:          roles,
		AssetTarget:    normalizeAssetTarget(r.AssetTarget, r.Tags, r.SourceMethod),
		SourceMethod:   r.SourceMethod,
		StrategyNeed:   r.StrategyNeed,
		SourceTaskID:   r.SourceTaskID,
		InstrumentID:   r.InstrumentID,
		VersionID:      r.VersionID,
		SymbolLabel:    r.SymbolLabel,
		Interval:       r.Interval,
		Params:         p,
		Summary:        sum,
		Markets:        markets,
		CalmarRatio:    r.CalmarRatio,
		TotalReturnPct: r.TotalReturnPct,
		MaxDrawdownPct: r.MaxDrawdownPct,
		TradeCount:     r.TradeCount,
	}
}

type PortfolioBacktestRequest struct {
	StartTimeMs int64                     `json:"start_time_ms"`
	EndTimeMs   int64                     `json:"end_time_ms"`
	Config      resengine.PortfolioConfig `json:"config"`
}

type PortfolioStrategyDTO struct {
	ID                  uint                           `json:"id"`
	CreatedAt           time.Time                      `json:"created_at"`
	UpdatedAt           time.Time                      `json:"updated_at"`
	Name                string                         `json:"name"`
	Notes               string                         `json:"notes"`
	Tags                string                         `json:"tags"`
	Config              resengine.PortfolioConfig      `json:"config"`
	Summary             resengine.PortfolioSummary     `json:"summary"`
	Legs                []resengine.PortfolioLegResult `json:"legs,omitempty"`
	CalmarRatio         float64                        `json:"calmar_ratio"`
	TotalReturnPct      float64                        `json:"total_return_pct"`
	AnnualizedReturnPct float64                        `json:"annualized_return_pct"`
	MaxDrawdownPct      float64                        `json:"max_drawdown_pct"`
	LegCount            int                            `json:"leg_count"`
	RebalanceMode       string                         `json:"rebalance_mode"`
	DispatchMethod      string                         `json:"dispatch_method,omitempty"`
	BenchmarkScope      string                         `json:"benchmark_scope,omitempty"`
	AssetTarget         string                         `json:"asset_target"`
}

type CreatePortfolioStrategyRequest struct {
	Name           string                         `json:"name"`
	Notes          string                         `json:"notes"`
	Tags           string                         `json:"tags"`
	DispatchMethod string                         `json:"dispatch_method,omitempty"`
	BenchmarkScope string                         `json:"benchmark_scope,omitempty"`
	AssetTarget    string                         `json:"asset_target,omitempty"`
	Config         resengine.PortfolioConfig      `json:"config"`
	Summary        resengine.PortfolioSummary     `json:"summary"`
	Legs           []resengine.PortfolioLegResult `json:"legs,omitempty"`
}

// portfolioInputs 為一次載入完成的組合回測輸入（K 線 + 避險 K 線 + 已調整暖機起點的設定）。
type portfolioInputs struct {
	legBars       [][]resengine.Bar
	safeHavenBars map[string][]resengine.Bar
	cfg           resengine.PortfolioConfig
}

func truncateBarsUntil(bars []resengine.Bar, endMs int64) []resengine.Bar {
	n := sort.Search(len(bars), func(i int) bool { return bars[i].TimeMs > endMs })
	return bars[:n]
}

func (in portfolioInputs) truncated(endMs int64) portfolioInputs {
	out := portfolioInputs{cfg: in.cfg}
	out.legBars = make([][]resengine.Bar, len(in.legBars))
	for i, b := range in.legBars {
		out.legBars[i] = truncateBarsUntil(b, endMs)
	}
	out.safeHavenBars = make(map[string][]resengine.Bar, len(in.safeHavenBars))
	for k, b := range in.safeHavenBars {
		out.safeHavenBars[k] = truncateBarsUntil(b, endMs)
	}
	return out
}

func (s *Service) RunPortfolioBacktest(ctx context.Context, userID uint, req PortfolioBacktestRequest) (*resengine.PortfolioBacktestResult, error) {
	in, err := s.loadPortfolioInputs(ctx, userID, req)
	if err != nil {
		return nil, err
	}
	res, err := resengine.RunPortfolioBacktestWithSafeHavens(in.legBars, in.safeHavenBars, in.cfg)
	if err != nil {
		return nil, err
	}
	return &res, nil
}

// ComputePortfolioSplits 一次載入全部行情，分別實算「全區間／訓練集(<2016)／測驗集(2016~今)」三段績效。
// 訓練集以截斷 K 線計算（因果引擎，與逐日重播結果一致）；測驗集以 EvalStartMs 重新起算。
func (s *Service) ComputePortfolioSplits(ctx context.Context, userID uint, cfg resengine.PortfolioConfig) (*resengine.PortfolioBacktestResult, *resengine.PortfolioSplitStats, error) {
	cfg.EvalStartMs = 0
	in, err := s.loadPortfolioInputs(ctx, userID, PortfolioBacktestRequest{Config: cfg})
	if err != nil {
		return nil, nil, err
	}
	full, err := resengine.RunPortfolioBacktestWithSafeHavens(in.legBars, in.safeHavenBars, in.cfg)
	if err != nil {
		return nil, nil, err
	}
	splits := &resengine.PortfolioSplitStats{Full: resengine.PeriodStatsFromResult(full)}

	trIn := in.truncated(resengine.StrategyTrainEndMs)
	if train, terr := resengine.RunPortfolioBacktestWithSafeHavens(trIn.legBars, trIn.safeHavenBars, trIn.cfg); terr == nil {
		splits.Train = resengine.PeriodStatsFromResult(train)
	}
	teCfg := in.cfg
	teCfg.EvalStartMs = resengine.StrategyTestStartMs
	if test, eerr := resengine.RunPortfolioBacktestWithSafeHavens(in.legBars, in.safeHavenBars, teCfg); eerr == nil {
		splits.Test = resengine.PeriodStatsFromResult(test)
	}
	full.Summary.Splits = splits
	return &full, splits, nil
}

func (s *Service) loadPortfolioInputs(ctx context.Context, userID uint, req PortfolioBacktestRequest) (portfolioInputs, error) {
	if len(req.Config.Legs) == 0 {
		return portfolioInputs{}, fmt.Errorf("請至少加入一個組合標的")
	}
	const warmupDurationMs int64 = 400 * 24 * 3600 * 1000 // ~270 trading days for MA/HV/126d momentum warmup
	startMs := req.StartTimeMs
	endMs := req.EndTimeMs
	fetchStartMs := startMs
	if startMs > 0 {
		req.Config.EvalStartMs = startMs
		fetchStartMs = startMs - warmupDurationMs
		if fetchStartMs < 1 {
			fetchStartMs = 1
		}
	} else {
		fetchStartMs = 1
	}
	if endMs <= 0 {
		endMs = time.Now().AddDate(5, 0, 0).UnixMilli()
	}

	legBars := make([][]resengine.Bar, len(req.Config.Legs))
	for i, leg := range req.Config.Legs {
		if strings.TrimSpace(leg.InstrumentID) == "" && leg.VersionID == 0 {
			return portfolioInputs{}, fmt.Errorf("第 %d 檔標的未指定行情來源", i+1)
		}
		interval := strings.TrimSpace(leg.Interval)
		if interval == "" {
			interval = "1d"
			req.Config.Legs[i].Interval = interval
		}
		rawBars, err := s.marketData.MarketChartBars(
			ctx,
			userID,
			strings.TrimSpace(leg.InstrumentID),
			leg.VersionID,
			interval,
			fetchStartMs,
			endMs,
			50000,
		)
		if err != nil {
			return portfolioInputs{}, fmt.Errorf("讀取標的 %s 行情失敗: %w", leg.SymbolLabel, err)
		}
		if len(rawBars) < 30 {
			if req.Config.DynamicOnboarding {
				legBars[i] = nil
				continue
			}
			return portfolioInputs{}, fmt.Errorf("標的 %s K 線不足（僅 %d 根）", leg.SymbolLabel, len(rawBars))
		}
		bars := make([]resengine.Bar, len(rawBars))
		for j, b := range rawBars {
			bars[j] = resengine.Bar{
				TimeMs: b.OpenTime,
				Open:   b.Open,
				High:   b.High,
				Low:    b.Low,
				Close:  b.Close,
				Volume: b.Volume,
			}
		}
		legBars[i] = bars
		if !req.Config.DynamicOnboarding || i < 4 {
			if normP, nErr := resengine.NormalizeAndValidate(leg.Params); nErr == nil {
				wIdx := resengine.WarmupBars(normP)
				if wIdx > 0 && wIdx < len(bars)-10 {
					if minMs := bars[wIdx].TimeMs; minMs > req.Config.EvalStartMs {
						req.Config.EvalStartMs = minMs
					}
				}
			}
		}
	}

	var safeHavenBars map[string][]resengine.Bar
	idleMode := strings.TrimSpace(req.Config.IdleCashMode)
	cashSym := strings.TrimSpace(req.Config.SafeHavenCashSymbol)
	symsToLoad := make([]string, 0, len(req.Config.SafeHavenSymbols)+6)
	if (idleMode == resengine.IdleCashModeSafeHavenTop1 || idleMode == resengine.IdleCashModeSafeHavenEW || idleMode == resengine.IdleCashModeSafeHavenTop2InvVol) && (len(req.Config.SafeHavenSymbols) > 0 || cashSym != "") {
		symsToLoad = append(symsToLoad, req.Config.SafeHavenSymbols...)
		if cashSym != "" {
			symsToLoad = append(symsToLoad, cashSym)
		}
	}
	if strings.TrimSpace(req.Config.ModelAllocMode) == resengine.ModelAllocMultiSleeve {
		for _, sl := range req.Config.Sleeves {
			if sl.Config != nil {
				symsToLoad = append(symsToLoad, sl.Config.SafeHavenSymbols...)
				if cs := strings.TrimSpace(sl.Config.SafeHavenCashSymbol); cs != "" {
					symsToLoad = append(symsToLoad, cs)
				}
			}
		}
	}
	if len(symsToLoad) > 0 {
		safeHavenBars = make(map[string][]resengine.Bar, len(symsToLoad))
		for _, rawSym := range symsToLoad {
			sym := strings.TrimSpace(rawSym)
			if sym == "" {
				continue
			}
			if _, exists := safeHavenBars[sym]; exists {
				continue
			}
			instKey := sym
			var inst saasstore.ResearchInstrument
			if err := s.db.WithContext(ctx).
				Where("id = ? OR symbol = ?", sym, sym).
				First(&inst).Error; err == nil && inst.ID != "" {
				instKey = inst.ID
			}
			rawSH, err := s.marketData.MarketChartBars(
				ctx,
				userID,
				instKey,
				0,
				"1d",
				fetchStartMs,
				endMs,
				50000,
			)
			if err != nil || len(rawSH) < 20 {
				return portfolioInputs{}, fmt.Errorf("讀取避險標的 %s 行情失敗（請確認行情資料已入庫）: %v", sym, err)
			}
			shBars := make([]resengine.Bar, len(rawSH))
			for j, b := range rawSH {
				shBars[j] = resengine.Bar{
					TimeMs: b.OpenTime,
					Open:   b.Open,
					High:   b.High,
					Low:    b.Low,
					Close:  b.Close,
					Volume: b.Volume,
				}
			}
			safeHavenBars[sym] = shBars
		}
	}

	return portfolioInputs{legBars: legBars, safeHavenBars: safeHavenBars, cfg: req.Config}, nil
}

func (s *Service) ListPortfolioStrategies(ctx context.Context, userID uint) ([]PortfolioStrategyDTO, error) {
	var rows []saasstore.ResonancePortfolioStrategy
	if err := s.db.WithContext(ctx).
		Where("owner_user_id = ?", userID).
		Order("id DESC").
		Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]PortfolioStrategyDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, toPortfolioStrategyDTO(r))
	}
	return out, nil
}

func (s *Service) CreatePortfolioStrategy(ctx context.Context, userID uint, req CreatePortfolioStrategyRequest) (*PortfolioStrategyDTO, error) {
	if len(req.Config.Legs) == 0 {
		return nil, fmt.Errorf("組合策略至少需包含一個標的")
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = fmt.Sprintf("%d 檔多標的組合策略", len(req.Config.Legs))
	}
	mode := strings.TrimSpace(req.Config.RebalanceMode)
	if mode == "" {
		mode = resengine.RebalanceQuarterly
		req.Config.RebalanceMode = mode
	}
	req.Config.EvalStartMs = 0
	// 績效一律由正式引擎在伺服端實算（全區間／訓練集／測驗集），不採用前端傳入的數字，杜絕手填或口徑不一。
	fullRes, _, calcErr := s.ComputePortfolioSplits(ctx, userID, req.Config)
	if calcErr != nil {
		return nil, fmt.Errorf("策略績效實算失敗: %w", calcErr)
	}
	req.Summary = fullRes.Summary
	req.Legs = fullRes.Legs
	cfgBytes, _ := json.Marshal(req.Config)
	sumBytes, _ := json.Marshal(req.Summary)
	legsJSON := ""
	if len(req.Legs) > 0 {
		if b, err := json.Marshal(req.Legs); err == nil {
			legsJSON = string(b)
		}
	}

	scope := strings.TrimSpace(req.BenchmarkScope)
	if scope == "" {
		scope = "custom"
	}
	row := saasstore.ResonancePortfolioStrategy{
		OwnerUserID:         userID,
		Name:                name,
		Notes:               strings.TrimSpace(req.Notes),
		Tags:                strings.TrimSpace(req.Tags),
		ConfigJSON:          string(cfgBytes),
		SummaryJSON:         string(sumBytes),
		LegsJSON:            legsJSON,
		CalmarRatio:         req.Summary.CalmarRatio,
		TotalReturnPct:      req.Summary.TotalReturnPct,
		AnnualizedReturnPct: req.Summary.AnnualizedReturnPct,
		MaxDrawdownPct:      req.Summary.MaxDrawdownPct,
		LegCount:            len(req.Config.Legs),
		RebalanceMode:       mode,
		DispatchMethod:      strings.TrimSpace(req.DispatchMethod),
		BenchmarkScope:      scope,
		AssetTarget:         normalizeAssetTarget(req.AssetTarget, req.Tags, req.DispatchMethod),
	}
	if err := s.db.WithContext(ctx).Create(&row).Error; err != nil {
		return nil, err
	}
	dto := toPortfolioStrategyDTO(row)
	return &dto, nil
}

func (s *Service) DeletePortfolioStrategy(ctx context.Context, userID uint, id uint) error {
	res := s.db.WithContext(ctx).Where("id = ? AND owner_user_id = ?", id, userID).Delete(&saasstore.ResonancePortfolioStrategy{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return fmt.Errorf("找不到指定的組合策略")
	}
	return nil
}

func toPortfolioStrategyDTO(r saasstore.ResonancePortfolioStrategy) PortfolioStrategyDTO {
	var cfg resengine.PortfolioConfig
	_ = json.Unmarshal([]byte(r.ConfigJSON), &cfg)
	var sum resengine.PortfolioSummary
	_ = json.Unmarshal([]byte(r.SummaryJSON), &sum)
	var legs []resengine.PortfolioLegResult
	if strings.TrimSpace(r.LegsJSON) != "" {
		_ = json.Unmarshal([]byte(r.LegsJSON), &legs)
	}
	return PortfolioStrategyDTO{
		ID:                  r.ID,
		CreatedAt:           r.CreatedAt,
		UpdatedAt:           r.UpdatedAt,
		Name:                r.Name,
		Notes:               r.Notes,
		Tags:                r.Tags,
		Config:              cfg,
		Summary:             sum,
		Legs:                legs,
		CalmarRatio:         r.CalmarRatio,
		TotalReturnPct:      r.TotalReturnPct,
		AnnualizedReturnPct: r.AnnualizedReturnPct,
		MaxDrawdownPct:      r.MaxDrawdownPct,
		LegCount:            r.LegCount,
		RebalanceMode:       r.RebalanceMode,
		DispatchMethod:      r.DispatchMethod,
		BenchmarkScope:      r.BenchmarkScope,
		AssetTarget:         normalizeAssetTarget(r.AssetTarget, r.Tags, r.DispatchMethod),
	}
}

func normalizeAssetTarget(explicit, tags, method string) string {
	v := strings.ToLower(strings.TrimSpace(explicit))
	if v == "futures" || v == "stock" {
		return v
	}
	low := strings.ToLower(tags + " " + method)
	if strings.Contains(low, "futures") || strings.Contains(low, "期貨") {
		return "futures"
	}
	return "stock"
}
