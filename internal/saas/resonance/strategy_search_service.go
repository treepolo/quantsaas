package resonance

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	resengine "quantsaas/internal/resonance"
	saasstore "quantsaas/internal/saas/store"
)

// StartStrategySearchRequest 策略層參數搜尋請求（一律只在訓練集 <2016 上挑選，測驗集僅事後揭露）。
type StartStrategySearchRequest struct {
	Name           string                          `json:"name"`
	Legs           []resengine.PortfolioLegSpec    `json:"legs"`
	UpsideModelIDs []uint                          `json:"upside_model_ids"`
	BearModelIDs   []uint                          `json:"bear_model_ids"`
	HavenSymbols   []string                        `json:"haven_symbols,omitempty"`
	HavenCash      string                          `json:"haven_cash,omitempty"`
	RebalFeePct    float64                         `json:"rebalance_fee_pct,omitempty"`
	Trials         int                             `json:"trials"`
	Seed           int64                           `json:"seed,omitempty"`
	TopN           int                             `json:"top_n,omitempty"`
}

// StrategySearchItemDTO 單一搜尋候選：搜尋期（訓練）指標 + 事後三段績效 + 同設定下「只用上漲模型」的對照。
type StrategySearchItemDTO struct {
	Rank        int                               `json:"rank"`
	UpsideLabel string                            `json:"upside_label"`
	BearLabel   string                            `json:"bear_label"`
	Config      resengine.PortfolioConfig         `json:"config"`
	Score       float64                           `json:"score"`
	Qualified   bool                              `json:"qualified"`
	CalmarHalfA float64                           `json:"calmar_half_a"`
	CalmarHalfB float64                           `json:"calmar_half_b"`
	Splits      *resengine.PortfolioSplitStats    `json:"splits,omitempty"`
	Baseline    *resengine.PortfolioSplitStats    `json:"baseline,omitempty"`
}

type StrategySearchJobDTO struct {
	ID         string                  `json:"id"`
	Name       string                  `json:"name"`
	Status     string                  `json:"status"` // running | completed | failed | cancelled
	Done       int                     `json:"done"`
	Total      int                     `json:"total"`
	Phase      string                  `json:"phase"`
	Error      string                  `json:"error,omitempty"`
	StartedAt  time.Time               `json:"started_at"`
	FinishedAt *time.Time              `json:"finished_at,omitempty"`
	Items      []StrategySearchItemDTO `json:"items,omitempty"`
}

type strategySearchJob struct {
	mu     sync.Mutex
	userID uint
	cancel context.CancelFunc
	dto    StrategySearchJobDTO
}

var (
	strategyJobsMu sync.Mutex
	strategyJobs   = map[string]*strategySearchJob{}
	strategyJobSeq int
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
	feeRate := req.RebalFeePct / 100.0
	if feeRate <= 0 {
		feeRate = 0.0007
	}

	strategyJobsMu.Lock()
	strategyJobSeq++
	id := fmt.Sprintf("ss-%d-%d", time.Now().Unix(), strategyJobSeq)
	jctx, cancel := context.WithCancel(context.Background())
	job := &strategySearchJob{userID: userID, cancel: cancel}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = "策略參數搜尋"
	}
	job.dto = StrategySearchJobDTO{ID: id, Name: name, Status: "running", Total: req.Trials, Phase: "載入行情與預算模型", StartedAt: time.Now().UTC()}
	strategyJobs[id] = job
	strategyJobsMu.Unlock()

	go s.runStrategySearchJob(jctx, job, userID, req, upside, bear, feeRate)
	snap := job.snapshot()
	return &snap, nil
}

func (s *Service) runStrategySearchJob(ctx context.Context, job *strategySearchJob, userID uint, req StartStrategySearchRequest, upside, bear []resengine.PortfolioModelPoolItem, feeRate float64) {
	finish := func(status, errMsg string, items []StrategySearchItemDTO) {
		now := time.Now().UTC()
		job.mu.Lock()
		job.dto.Status = status
		job.dto.Error = errMsg
		job.dto.Items = items
		job.dto.FinishedAt = &now
		job.dto.Phase = ""
		job.mu.Unlock()
	}

	cfg := resengine.PortfolioConfig{
		Legs:               req.Legs,
		RebalanceMode:      resengine.RebalanceQuarterly,
		RebalanceFeeRate:   feeRate,
		IdleCashMode:       resengine.IdleCashModeSafeHavenTop2InvVol,
		SafeHavenSymbols:   req.HavenSymbols,
		SafeHavenCashSymbol: req.HavenCash,
	}
	// 只載入訓練集（<2016）K 線；測驗集完全不進入搜尋流程
	in, err := s.loadPortfolioInputs(ctx, userID, PortfolioBacktestRequest{EndTimeMs: resengine.StrategyTrainEndMs, Config: cfg})
	if err != nil {
		finish("failed", err.Error(), nil)
		return
	}
	job.mu.Lock()
	job.dto.Phase = "訓練集搜尋中（上漲模型 × 熊市模型 × 切換參數 × 避險／再平衡）"
	job.mu.Unlock()

	spec := resengine.StrategySearchSpec{
		Legs:         req.Legs,
		Upside:       upside,
		Bear:         bear,
		HavenSymbols: req.HavenSymbols,
		HavenCash:    strings.TrimSpace(req.HavenCash),
		RebalFeeRate: feeRate,
		Trials:       req.Trials,
		Seed:         req.Seed,
		TopN:         req.TopN,
	}
	results, err := resengine.RunStrategySearch(ctx, in.legBars, in.safeHavenBars, spec, func(done, total int) {
		job.mu.Lock()
		job.dto.Done = done
		job.dto.Total = total
		job.mu.Unlock()
	})
	if err != nil {
		if ctx.Err() != nil {
			finish("cancelled", "", nil)
		} else {
			finish("failed", err.Error(), nil)
		}
		return
	}

	job.mu.Lock()
	job.dto.Phase = "事後揭露：計算全區間／訓練集／測驗集三段績效"
	job.mu.Unlock()

	items := make([]StrategySearchItemDTO, 0, len(results))
	for _, r := range results {
		if ctx.Err() != nil {
			finish("cancelled", "", nil)
			return
		}
		item := StrategySearchItemDTO{
			Rank: r.Rank, UpsideLabel: r.UpsideLabel, BearLabel: r.BearLabel, Config: r.Config,
			Score: r.Score, Qualified: r.Qualified, CalmarHalfA: r.CalmarHalfA, CalmarHalfB: r.CalmarHalfB,
		}
		if _, splits, serr := s.ComputePortfolioSplits(ctx, userID, r.Config); serr == nil {
			item.Splits = splits
		}
		bcfg := r.Config
		bcfg.ModelAllocMode = resengine.ModelAllocSingle
		bcfg.ModelPool = nil
		if _, bsplits, berr := s.ComputePortfolioSplits(ctx, userID, bcfg); berr == nil {
			item.Baseline = bsplits
		}
		items = append(items, item)
	}
	finish("completed", "", items)
}

func (s *Service) GetStrategySearchJob(userID uint, id string) (*StrategySearchJobDTO, error) {
	strategyJobsMu.Lock()
	job := strategyJobs[id]
	strategyJobsMu.Unlock()
	if job == nil || job.userID != userID {
		return nil, fmt.Errorf("找不到指定的策略搜尋任務")
	}
	snap := job.snapshot()
	return &snap, nil
}

func (s *Service) CancelStrategySearchJob(userID uint, id string) error {
	strategyJobsMu.Lock()
	job := strategyJobs[id]
	strategyJobsMu.Unlock()
	if job == nil || job.userID != userID {
		return fmt.Errorf("找不到指定的策略搜尋任務")
	}
	job.cancel()
	return nil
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
