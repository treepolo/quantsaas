import { apiFetch } from "./client";

export type ResonanceTradeMode =
  | "right_only"
  | "left_only"
  | "combined"
  | "adaptive_swing"
  | "dual_engine"
  | "dual_engine_or"
  | "dual_engine_fast"
  | "dual_engine_max_wave"
  | "dual_engine_v2"
  | "tri_core"
  | "dual_engine_shield"
  | "universal_shield"
  | "bear_swing"
  | "bull_alpha"
  | "bear_sniper"
  | "chop_harvester";
export type ResonanceSlopeFilter = "none" | "fast" | "mid" | "slow" | "fast_slow";
export type ResonanceExitRule = "fast_mid" | "fast_slow" | "mid_slow" | "close_slow";
export type ResonanceExecutionMode = "next_open" | "same_close";
export type ResonanceSearchMethod = "ga" | "random" | "grid";
export type ResonanceObjective =
  | "calmar"
  | "total_return"
  | "annualized_return"
  | "profit_factor"
  | "excess_return"
  | "win_rate"
  | "win_rate_trades_dd";

export type ResonanceParams = {
  fast_ma: number;
  mid_ma: number;
  slow_ma: number;
  rsi_period: number;
  rsi_oversold: number;
  rsi_overbought: number;
  macd_fast: number;
  macd_slow: number;
  macd_signal: number;
  kdj_period: number;
  kdj_low: number;
  kdj_high: number;
  boll_period: number;
  boll_std_dev: number;
  bias_threshold_pct: number;
  left_min_score: number;
  right_min_score: number;
  left_cooldown_bars: number;
  weight_ma: number;
  weight_rsi: number;
  weight_macd: number;
  weight_kdj: number;
  weight_boll: number;
  weight_divergence: number;
  divergence_lookback: number;
  ibs_threshold?: number;
  vol_period?: number;
  calm_vol_cap_pct?: number;
  bear_rebound_rsi2?: number;
  trade_mode: ResonanceTradeMode;
  allow_short: boolean;
  regime_filter?: boolean;
  exit_confirm_bars?: number;
  slope_filter?: ResonanceSlopeFilter;
  slope_lookback?: number;
  long_exit_rule?: ResonanceExitRule;
  short_cover_rule?: ResonanceExitRule;
  long_leverage: number;
  short_leverage: number;
  target_vol_pct?: number;
  rebalance_deadband_pct?: number;
  annual_drag_pct?: number;
  dividend_yield_pct?: number;
  execution_mode: ResonanceExecutionMode;
  stop_loss_pct: number;
  trailing_stop_pct: number;
  atr_period: number;
  atr_stop_mult: number;
  take_profit_pct: number;
  fee_rate: number;
  slippage_rate: number;
};

export type ResonanceSignalMarker = {
  index: number;
  time_ms: number;
  type: "left_buy" | "left_sell" | "right_entry" | "right_exit" | "long_exit" | "short_cover";
  price: number;
  score: number;
  reasons: string[];
};

export type ResonanceChartBar = {
  time_ms: number;
  open: number;
  high: number;
  low: number;
  close: number;
  fast_ma?: number;
  mid_ma?: number;
  slow_ma?: number;
  boll_upper?: number;
  boll_lower?: number;
};

export type ResonanceEquityPoint = {
  time_ms: number;
  equity: number;
  buy_hold_equity: number;
  lev_buy_hold_equity?: number;
  position: number;
  drawdown_pct: number;
  weight_pct?: number;
};

export type ResonanceTradeRecord = {
  trade_id: number;
  side: "long" | "short";
  entry_index: number;
  entry_time_ms: number;
  entry_price: number;
  entry_reason: string;
  exit_index: number;
  exit_time_ms: number;
  exit_price: number;
  exit_reason: string;
  hold_bars: number;
  return_pct: number;
};

export type ResonanceSideStats = {
  trades: number;
  win_rate: number;
  avg_return_pct: number;
  total_contrib_pct: number;
};

export type ResonanceSummary = {
  total_return_pct: number;
  annualized_return_pct: number;
  buy_hold_return_pct: number;
  lev_buy_hold_return_pct?: number;
  excess_return_pct: number;
  max_drawdown_pct: number;
  max_underwater_bars?: number;
  max_underwater_days?: number;
  max_underwater_start_ms?: number;
  max_underwater_end_ms?: number;
  max_underwater_ongoing?: boolean;
  calmar_ratio: number;
  buy_hold_max_drawdown_pct: number;
  lev_buy_hold_max_drawdown_pct?: number;
  trade_count: number;
  win_rate: number;
  profit_factor: number;
  avg_return_pct: number;
  avg_hold_bars: number;
  stop_loss_count: number;
  take_profit_count: number;
  signal_counts: Record<string, number>;
  long: ResonanceSideStats;
  short: ResonanceSideStats;
};

export type ResonanceBacktestResponse = {
  params: ResonanceParams;
  spec_type?: "legacy" | "multi_engine" | string;
  multi_engine_spec?: MultiEngineSpec;
  summary: ResonanceSummary;
  bars: ResonanceChartBar[];
  signals: ResonanceSignalMarker[];
  equity: ResonanceEquityPoint[];
  trades: ResonanceTradeRecord[];
};

export type IntRange = {
  min: number;
  max: number;
  step?: number;
};

export type FloatRange = {
  min: number;
  max: number;
  step?: number;
  allow_zero?: boolean;
};

export type ResonanceSearchRanges = {
  fast_ma?: IntRange;
  mid_ma?: IntRange;
  slow_ma?: IntRange;
  left_min_score?: IntRange;
  right_min_score?: IntRange;
  left_cooldown_bars?: IntRange;
  rsi_period?: IntRange;
  rsi_oversold?: FloatRange;
  rsi_overbought?: FloatRange;
  macd_fast?: IntRange;
  macd_slow?: IntRange;
  macd_signal?: IntRange;
  kdj_period?: IntRange;
  kdj_low?: FloatRange;
  kdj_high?: FloatRange;
  boll_period?: IntRange;
  boll_std_dev?: FloatRange;
  bias_threshold_pct?: FloatRange;
  divergence_lookback?: IntRange;
  stop_loss_pct?: FloatRange;
  trailing_stop_pct?: FloatRange;
  atr_period?: IntRange;
  atr_stop_mult?: FloatRange;
  take_profit_pct?: FloatRange;
  slope_lookback?: IntRange;
  exit_confirm_bars?: IntRange;
  ibs_threshold?: FloatRange;
  vol_period?: IntRange;
  calm_vol_cap_pct?: FloatRange;
  bear_rebound_rsi2?: FloatRange;
};

export type ResonanceSearchSpace = {
  ranges?: ResonanceSearchRanges;
  trade_modes?: ResonanceTradeMode[];
  allow_shorts?: boolean[];
  regime_filters?: boolean[];
  slope_filters?: ResonanceSlopeFilter[];
  long_exit_rules?: ResonanceExitRule[];
  short_cover_rules?: ResonanceExitRule[];
  left_min_scores?: number[];
  right_min_scores?: number[];
  left_cooldown_bars?: number[];
  fast_mas?: number[];
  mid_mas?: number[];
  slow_mas?: number[];
  rsi_periods?: number[];
  rsi_oversolds?: number[];
  rsi_overboughts?: number[];
  macd_fasts?: number[];
  macd_slows?: number[];
  macd_signals?: number[];
  kdj_periods?: number[];
  kdj_lows?: number[];
  kdj_highs?: number[];
  boll_periods?: number[];
  boll_std_devs?: number[];
  bias_threshold_pcts?: number[];
  weight_mas?: number[];
  weight_rsis?: number[];
  weight_macds?: number[];
  weight_kdjs?: number[];
  weight_bolls?: number[];
  weight_divergences?: number[];
  divergence_lookbacks?: number[];
  stop_loss_pcts?: number[];
  trailing_stop_pcts?: number[];
  atr_periods?: number[];
  atr_stop_mults?: number[];
  take_profit_pcts?: number[];
  long_leverages?: number[];
  short_leverages?: number[];
};

export type ResonanceMarketTarget = {
  instrument_id: string;
  version_id: number;
  symbol_label: string;
  interval: string;
};

export type ResonanceMarketEvalSummary = {
  label: string;
  score: number;
  qualified: boolean;
  train: ResonanceSummary;
  test?: ResonanceSummary;
  full: ResonanceSummary;
};

export type ResonanceTraceMode = "off" | "summary" | "detailed" | "full";

export type SearchMarketAudit = {
  label: string;
  instrument_id?: string;
  train_start_ms: number;
  train_end_ms: number;
  test_start_ms?: number;
  test_end_ms?: number;
  train_bars: number;
  test_bars: number;
  blind_loaded_in_search: boolean;
};

export type RejectReasonStat = {
  key: string;
  label: string;
  count: number;
  tone: "success" | "warning" | "error" | "muted" | string;
};

export type SearchGridPoint = {
  value: number;
  count: number;
};

export type SearchGridAxis = {
  key: string;
  label: string;
  state: "evolving" | "fixed" | "disabled" | string;
  min: number;
  max: number;
  step?: number;
  fixed_value?: number;
  grid_size: number;
  total_count: number;
  points: SearchGridPoint[];
};

export type SearchObservation = {
  id: number;
  generation: number;
  qualified: boolean;
  reject_reason?: string;
  score: number;
  train_return_pct: number;
  train_max_dd_pct: number;
  params: Record<string, number>;
};

export type SearchTraceEvent = {
  id: number;
  level: "summary" | "detailed" | "full" | string;
  time_ms: number;
  source: string;
  scope: string;
  message: string;
  fields?: Record<string, unknown>;
};

export type SearchAuditSummary = {
  audit_hash: string;
  split_mode: "cutoff_date" | "ratio" | "full" | string;
  train_cutoff_ms?: number;
  execution_assumption: string;
  fee_summary: string;
  formula_text: string;
  hard_constraints: string[];
  seed: number;
  total_units_planned: number;
  units_per_candidate: number;
  computed_units: number;
  markets: SearchMarketAudit[];
  reject_breakdown: RejectReasonStat[];
};

export type SearchVerifyResult = {
  verified: boolean;
  rank: number;
  max_diff: number;
  train_score: number;
  orig_train_score: number;
  train_return_pct: number;
  train_max_dd_pct: number;
  test_return_pct?: number;
  test_max_dd_pct?: number;
  test_calmar?: number;
  message: string;
};

export type ResonanceSearchConfig = {
  base_params: ResonanceParams;
  space: ResonanceSearchSpace;
  extra_targets?: ResonanceMarketTarget[];
  method: ResonanceSearchMethod;
  max_samples: number;
  seed: number;
  train_ratio: number;
  train_cutoff_ms?: number;
  min_trades: number;
  max_drawdown_limit_pct?: number;
  objective: ResonanceObjective;
  top_k: number;
  trace_mode?: ResonanceTraceMode;
};

export type ResonanceCandidateResult = {
  rank: number;
  params: ResonanceParams;
  score: number;
  qualified: boolean;
  reject_reason?: string;
  train: ResonanceSummary;
  test?: ResonanceSummary;
  full: ResonanceSummary;
  markets?: ResonanceMarketEvalSummary[];
};

export type ResonanceSearchTask = {
  id: number;
  created_at: string;
  updated_at: string;
  name: string;
  instrument_id: string;
  version_id: number;
  symbol_label: string;
  interval: string;
  start_time_ms: number;
  end_time_ms: number;
  bar_count: number;
  split_index: number;
  split_time_ms: number;
  status: "queued" | "running" | "paused" | "completed" | "cancelled" | "failed";
  generation: number;
  objective: ResonanceObjective;
  method: ResonanceSearchMethod;
  train_ratio: number;
  min_trades: number;
  total_candidates: number;
  completed_candidates: number;
  qualified_candidates: number;
  progress_pct: number;
  best_score: number;
  elapsed_ms: number;
  error_message?: string;
  started_at?: string;
  completed_at?: string;
  trace_mode?: ResonanceTraceMode;
  search_spec?: ResonanceSearchConfig;
  top_results?: ResonanceCandidateResult[];
  audit?: SearchAuditSummary;
  grid_coverage?: SearchGridAxis[];
  observations?: SearchObservation[];
  trace?: SearchTraceEvent[];
};

export type ResonanceSavedModel = {
  id: number;
  created_at: string;
  updated_at: string;
  name: string;
  notes: string;
  tags: string;
  roles?: Array<"terminal" | "ingredient">;
  asset_target?: "stock" | "futures";
  source_method?: string;
  strategy_need?: string;
  source_task_id?: number;
  instrument_id: string;
  version_id: number;
  symbol_label: string;
  interval: string;
  params: ResonanceParams;
  spec_type?: "legacy" | "multi_engine" | string;
  multi_engine_spec?: MultiEngineSpec;
  summary: ResonanceSummary;
  markets?: ResonanceMarketEvalSummary[];
  calmar_ratio: number;
  total_return_pct: number;
  max_drawdown_pct: number;
  trade_count: number;
};

export const defaultResonanceParams: ResonanceParams = {
  fast_ma: 10,
  mid_ma: 20,
  slow_ma: 60,
  rsi_period: 14,
  rsi_oversold: 30,
  rsi_overbought: 70,
  macd_fast: 12,
  macd_slow: 26,
  macd_signal: 9,
  kdj_period: 9,
  kdj_low: 20,
  kdj_high: 80,
  boll_period: 20,
  boll_std_dev: 2.0,
  bias_threshold_pct: 5.0,
  left_min_score: 3,
  right_min_score: 3,
  left_cooldown_bars: 5,
  weight_ma: 1,
  weight_rsi: 1,
  weight_macd: 1,
  weight_kdj: 1,
  weight_boll: 1,
  weight_divergence: 1,
  divergence_lookback: 20,
  trade_mode: "combined",
  allow_short: false,
  regime_filter: true,
  exit_confirm_bars: 2,
  slope_filter: "none",
  slope_lookback: 3,
  long_exit_rule: "close_slow",
  short_cover_rule: "close_slow",
  long_leverage: 1,
  short_leverage: 1,
  execution_mode: "next_open",
  stop_loss_pct: 0,
  trailing_stop_pct: 0,
  atr_period: 14,
  atr_stop_mult: 0,
  take_profit_pct: 0,
  fee_rate: 0.001,
  slippage_rate: 0.0005
};

export const defaultResonanceSearchSpace: ResonanceSearchSpace = {
  trade_modes: ["combined", "right_only", "left_only"],
  allow_shorts: [true, false],
  left_min_scores: [2, 3, 4],
  right_min_scores: [2, 3, 4],
  left_cooldown_bars: [3, 5, 8],
  fast_mas: [5, 8, 10, 13],
  mid_mas: [15, 20, 30],
  slow_mas: [50, 60, 90, 120],
  rsi_periods: [10, 14, 21],
  rsi_oversolds: [25, 30, 35],
  rsi_overboughts: [65, 70, 75],
  boll_std_devs: [1.8, 2.0, 2.2],
  bias_threshold_pcts: [3, 5, 8],
  weight_mas: [0, 1, 2],
  weight_rsis: [0, 1, 2],
  weight_macds: [0, 1, 2],
  weight_kdjs: [0, 1, 2],
  weight_bolls: [0, 1, 2],
  weight_divergences: [0, 1, 2],
  divergence_lookbacks: [14, 20, 30],
  stop_loss_pcts: [0, 5, 8, 12],
  trailing_stop_pcts: [0, 6, 10, 15],
  atr_stop_mults: [0, 2.0, 3.0, 4.0],
  take_profit_pcts: [0, 15, 25, 40]
};

export const resonanceApi = {
  backtest: (payload: {
    instrument_id?: string;
    version_id?: number;
    interval: string;
    start_time_ms?: number;
    end_time_ms?: number;
    params: ResonanceParams;
    spec_type?: "legacy" | "multi_engine" | string;
    multi_engine_spec?: MultiEngineSpec;
  }) =>
    apiFetch<ResonanceBacktestResponse>("/lab/resonance/backtest", {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  startSearchTask: (payload: {
    name?: string;
    instrument_id?: string;
    version_id?: number;
    symbol_label?: string;
    interval: string;
    start_time_ms?: number;
    end_time_ms?: number;
    search: ResonanceSearchConfig;
  }) =>
    apiFetch<ResonanceSearchTask>("/lab/resonance/search/tasks", {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  listSearchTasks: (limit = 30) =>
    apiFetch<{ items: ResonanceSearchTask[] }>(`/lab/resonance/search/tasks?limit=${limit}`),

  getSearchTask: (id: number) => apiFetch<ResonanceSearchTask>(`/lab/resonance/search/tasks/${id}`),

  continueSearchTask: (id: number, payload: { mode: "refine" | "expand"; extra_samples: number }) =>
    apiFetch<ResonanceSearchTask>(`/lab/resonance/search/tasks/${id}/continue`, {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  pauseSearchTask: (id: number) =>
    apiFetch<{ status: string }>(`/lab/resonance/search/tasks/${id}/pause`, { method: "POST" }),

  resumeSearchTask: (id: number) =>
    apiFetch<ResonanceSearchTask>(`/lab/resonance/search/tasks/${id}/resume`, { method: "POST" }),

  cancelSearchTask: (id: number) =>
    apiFetch<{ status: string }>(`/lab/resonance/search/tasks/${id}/cancel`, { method: "POST" }),

  setSearchTaskTraceMode: (id: number, mode: ResonanceTraceMode) =>
    apiFetch<{ mode: ResonanceTraceMode }>(`/lab/resonance/search/tasks/${id}/trace-mode`, {
      method: "PATCH",
      body: JSON.stringify({ mode })
    }),

  verifySearchCandidate: (id: number, payload: { rank: number; params?: ResonanceParams }) =>
    apiFetch<SearchVerifyResult>(`/lab/resonance/search/tasks/${id}/verify`, {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  deleteSearchTask: (id: number) =>
    apiFetch<{ status: string }>(`/lab/resonance/search/tasks/${id}`, { method: "DELETE" }),

  listModels: () => apiFetch<{ items: ResonanceSavedModel[] }>("/lab/resonance/models"),

  createModel: (payload: {
    name: string;
    notes?: string;
    tags?: string;
    roles?: Array<"terminal" | "ingredient">;
    asset_target?: "stock" | "futures";
    source_method?: string;
    strategy_need?: string;
    source_task_id?: number;
    instrument_id?: string;
    version_id?: number;
    symbol_label?: string;
    interval: string;
    params?: ResonanceParams;
    spec_type?: "legacy" | "multi_engine";
    multi_engine_spec?: MultiEngineSpec;
    summary: ResonanceSummary;
    markets?: ResonanceMarketEvalSummary[];
  }) =>
    apiFetch<ResonanceSavedModel>("/lab/resonance/models", {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  updateModel: (
    id: number,
    payload: {
      name?: string;
      notes?: string;
      tags?: string;
      roles?: Array<"terminal" | "ingredient">;
      asset_target?: "stock" | "futures";
      source_method?: string;
      strategy_need?: string;
    }
  ) =>
    apiFetch<ResonanceSavedModel>(`/lab/resonance/models/${id}`, {
      method: "PATCH",
      body: JSON.stringify(payload)
    }),

  deleteModel: (id: number) =>
    apiFetch<{ status: string }>(`/lab/resonance/models/${id}`, { method: "DELETE" }),

  portfolioBacktest: (payload: {
    start_time_ms?: number;
    end_time_ms?: number;
    config: ResonancePortfolioConfig;
  }) =>
    apiFetch<ResonancePortfolioBacktestResponse>("/lab/resonance/portfolio/backtest", {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  listPortfolioStrategies: () =>
    apiFetch<{ items: ResonancePortfolioStrategy[] }>("/lab/resonance/portfolio/strategies"),

  createPortfolioStrategy: (payload: {
    name: string;
    notes?: string;
    tags?: string;
    dispatch_method?: string;
    benchmark_scope?: "standard_4" | "custom";
    config: ResonancePortfolioConfig;
    summary: ResonancePortfolioSummary;
    legs?: ResonancePortfolioLegResult[];
  }) =>
    apiFetch<ResonancePortfolioStrategy>("/lab/resonance/portfolio/strategies", {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  deletePortfolioStrategy: (id: number) =>
    apiFetch<{ status: string }>(`/lab/resonance/portfolio/strategies/${id}`, { method: "DELETE" }),

  refreshPortfolioStrategies: () =>
    apiFetch<{ updated: number }>("/lab/resonance/portfolio/strategies/refresh", { method: "POST" }),

  listStrategySearchTasks: (limit = 30) =>
    apiFetch<{ items: ResonanceStrategySearchJob[] }>(`/lab/resonance/portfolio/search?limit=${limit}`),

  startStrategySearch: (payload: ResonanceStrategySearchRequest) =>
    apiFetch<ResonanceStrategySearchJob>("/lab/resonance/portfolio/search", {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  getStrategySearch: (id: string) =>
    apiFetch<ResonanceStrategySearchJob>(`/lab/resonance/portfolio/search/${id}`),

  cancelStrategySearch: (id: string) =>
    apiFetch<{ status: string }>(`/lab/resonance/portfolio/search/${id}`, { method: "DELETE" }),

  deleteStrategySearchTask: (id: string) =>
    apiFetch<{ status: string }>(`/lab/resonance/portfolio/search/${id}/record`, { method: "DELETE" }),

  verifyStrategySearchCandidate: (id: string, rank: number) =>
    apiFetch<SearchVerifyResult>(`/lab/resonance/portfolio/search/${id}/verify`, {
      method: "POST",
      body: JSON.stringify({ rank })
    }),

  startFuturesSearchTask: (payload: StartFuturesSearchRequest) =>
    apiFetch<ResonanceFuturesSearchTask>("/lab/resonance/futures/search/tasks", {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  listFuturesSearchTasks: (limit = 30) =>
    apiFetch<{ items: ResonanceFuturesSearchTask[] }>(`/lab/resonance/futures/search/tasks?limit=${limit}`),

  getFuturesSearchTask: (id: number) =>
    apiFetch<ResonanceFuturesSearchTask>(`/lab/resonance/futures/search/tasks/${id}`),

  cancelFuturesSearchTask: (id: number) =>
    apiFetch<{ status: string }>(`/lab/resonance/futures/search/tasks/${id}/cancel`, { method: "POST" }),

  deleteFuturesSearchTask: (id: number) =>
    apiFetch<{ status: string }>(`/lab/resonance/futures/search/tasks/${id}`, { method: "DELETE" }),

  verifyFuturesSearchCandidate: (id: number, rank: number) =>
    apiFetch<SearchVerifyResult>(`/lab/resonance/futures/search/tasks/${id}/verify`, {
      method: "POST",
      body: JSON.stringify({ rank })
    }),

  futuresBacktest: (payload: ResonanceFuturesBacktestRequest) =>
    apiFetch<ResonanceFuturesBacktestResponse>("/lab/resonance/futures/backtest", {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  listFuturesStrategies: () =>
    apiFetch<{ items: ResonanceFuturesStrategy[] }>("/lab/resonance/futures/strategies"),

  createFuturesStrategy: (payload: {
    name: string;
    notes?: string;
    tags?: string;
    asset_target?: "futures" | "stock";
    config: ResonanceFuturesBacktestRequest;
  }) =>
    apiFetch<ResonanceFuturesStrategy>("/lab/resonance/futures/strategies", {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  deleteFuturesStrategy: (id: number) =>
    apiFetch<{ status: string }>(`/lab/resonance/futures/strategies/${id}`, { method: "DELETE" }),

  refreshFuturesStrategies: () =>
    apiFetch<{ updated: number }>("/lab/resonance/futures/strategies/refresh", { method: "POST" }),

  runAblation: (payload: RunAblationRequest) =>
    apiFetch<RunAblationResponse>("/lab/resonance/ablation/run", {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  listAblationRuns: (limit = 50) =>
    apiFetch<{ items: AblationRunDTO[] }>(`/lab/resonance/ablation/runs?limit=${limit}`),

  deleteAblationRun: (id: number) =>
    apiFetch<{ status: string }>(`/lab/resonance/ablation/runs/${id}`, { method: "DELETE" }),

  searchMultiEngine: (payload: MultiEngineSearchRequest) =>
    apiFetch<MultiEngineSearchResponse>("/lab/resonance/multi-engine/search", {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  factorResearchScan: (payload: FactorScanRequest) =>
    apiFetch<FactorScanResponse>("/lab/resonance/factor-research/scan", {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  getFactorCatalog: () =>
    apiFetch<FactorCatalogResponse>("/lab/resonance/factors/catalog"),

  factorCrossCheck: (payload: FactorCrossCheckRequest) =>
    apiFetch<FactorCrossCheckResponse>("/lab/resonance/factor-research/cross-check", {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  factorResearchCoverage: (groupId?: number) =>
    apiFetch<FactorCoverageResponse>(
      groupId ? `/lab/resonance/factor-research/coverage?group_id=${groupId}` : "/lab/resonance/factor-research/coverage"
    ),

  factorDynamicAnalyze: (payload: FactorDynamicRequest) =>
    apiFetch<FactorDynamicResponse>("/lab/resonance/factor-dynamic/analyze", {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  factorDynamicCoverage: (groupId?: number, stateMode?: string) => {
    const params = new URLSearchParams();
    if (groupId) params.set("group_id", String(groupId));
    if (stateMode) params.set("state_mode", stateMode);
    const qs = params.toString();
    return apiFetch<DynamicCoverageResponse>(
      qs ? `/lab/resonance/factor-dynamic/coverage?${qs}` : "/lab/resonance/factor-dynamic/coverage"
    );
  },

  listResearchGroups: () =>
    apiFetch<{ items: ResearchGroup[] }>("/lab/resonance/research-groups"),

  createResearchGroup: (payload: { name: string; instrument_ids?: string[] }) =>
    apiFetch<ResearchGroup>("/lab/resonance/research-groups", {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  updateResearchGroup: (id: number, payload: { name?: string; instrument_ids?: string[] }) =>
    apiFetch<ResearchGroup>(`/lab/resonance/research-groups/${id}`, {
      method: "PUT",
      body: JSON.stringify(payload)
    }),

  deleteResearchGroup: (id: number) =>
    apiFetch<{ deleted: boolean }>(`/lab/resonance/research-groups/${id}`, {
      method: "DELETE"
    }),

  engineResearchAnalyze: (payload: EngineResearchAnalyzeRequest) =>
    apiFetch<EngineResearchAnalyzeResponse>("/lab/resonance/engine-research/analyze", {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  engineResearchCoverage: (groupId?: number) =>
    apiFetch<EngineCoverageResponse>(
      groupId ? `/lab/resonance/engine-research/coverage?group_id=${groupId}` : "/lab/resonance/engine-research/coverage"
    ),

  behaviorResearchAnalyze: (payload: BehaviorAnalyzeRequest) =>
    apiFetch<BehaviorAnalyzeResponse>("/lab/resonance/behavior-research/analyze", {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  behaviorResearchCoverage: (groupId?: number) =>
    apiFetch<BehaviorCoverageResponse>(
      groupId ? `/lab/resonance/behavior-research/coverage?group_id=${groupId}` : "/lab/resonance/behavior-research/coverage"
    )
};

export type FactorDefinition = {
  key: string;
  label: string;
  category: "trend" | "volatility" | "mean_reversion" | "oscillator" | "structure";
  group_key: string;
  value_type: "int" | "float";
  default_value: number;
  default_sweep: number[];
  min: number;
  max: number;
  step: number;
  core_default: boolean;
};

export type BehaviorDefinition = {
  key: string;
  label: string;
  category: "direction" | "leverage" | "sizing" | "risk";
  value_type: "int" | "float";
  default_value: number;
  default_sweep: number[];
  min: number;
  max: number;
  step: number;
  search_by_default: boolean;
};

export type MultiEnginePreset = {
  id: string;
  name: string;
  category: string;
  legacy_mode?: string;
  spec: MultiEngineSpec;
};

export type BehaviorScanPoint = {
  value_label: string;
  value: number;
  annualized_return_pct: number;
  max_drawdown_pct: number;
  calmar_ratio: number;
  win_rate_pct: number;
  trade_count: number;
  avg_exposure_pct: number;
  cache_mode: string;
  curve?: { time_ms: number; equity: number; drawdown_pct: number; position: number }[];
};

export type BehaviorAxisResult = {
  field: string;
  label: string;
  points: BehaviorScanPoint[];
  best_val: string;
  best_ann: number;
};

export type BehaviorAnalyzeRequest = {
  instrument_id: string;
  version_id?: number;
  interval?: string;
  start_time_ms?: number;
  end_time_ms?: number;
  base_logic: MultiEngineSpec;
  behavior_key?: string;
  sweep_values?: number[];
  include_curve?: boolean;
};

export type BehaviorAnalyzeResponse = {
  instrument_id: string;
  symbol: string;
  bar_count: number;
  buy_hold_ann_pct: number;
  buy_hold_max_dd_pct: number;
  axes: BehaviorAxisResult[];
};

export type BehaviorCoverageCell = {
  instrument_id: string;
  symbol: string;
  behavior_key: string;
  behavior_name: string;
  status: "up_to_date" | "needs_resume" | "not_run" | "no_data";
  best_val: string;
  best_ann_pct: number;
  best_max_dd_pct: number;
  total_bars: number;
};

export type BehaviorCoverageResponse = {
  group_id: number;
  group_name: string;
  items: ResearchGroupItem[];
  behavior_keys: string[];
  behavior_names: string[];
  cells: BehaviorCoverageCell[];
  total_cells: number;
  completed_cells: number;
  needs_resume_cells: number;
  coverage_pct: number;
};

export type FactorCatalogResponse = {
  factors: FactorDefinition[];
  behaviors: BehaviorDefinition[];
  presets: MultiEnginePreset[];
};

export type ResonanceFuturesStrategy = {
  id: number;
  created_at: string;
  updated_at: string;
  name: string;
  notes: string;
  tags: string;
  asset_target: "futures" | "stock";
  contract_type: ResonanceFuturesContractType | string;
  exec_mode: ResonanceFuturesExecMode | string;
  model_mode: ResonanceFuturesModelMode | string;
  config: ResonanceFuturesBacktestRequest;
  summary: ResonanceFuturesBacktestSummary;
  annualized_return_pct: number;
  max_drawdown_pct: number;
  calmar_ratio: number;
  min_maint_ratio: number;
  margin_call_days: number;
};

export type ResonanceFuturesContractType =
  | "TMF"
  | "MTX"
  | "TX"
  | "NYF_0050"
  | "SRF_0050"
  | "1OZ_GOLD"
  | "MGC_GOLD"
  | "GC_GOLD"
  | "SIL_SILVER"
  | "MNQ_NDX"
  | "MES_SPX"
  | (string & {});
export type ResonanceFuturesExecMode = "next_day_open" | "after_hours_open";
export type ResonanceFuturesModelMode = "single" | "tri_engine" | "quad_futures" | "quad_futures_v2" | "tri_regime_v1";

export const FUTURES_CONTRACT_GROUPS = [
  {
    label: "台灣期交所 (TWD)",
    options: [
      { value: "TMF", label: "TMF 微台指 (10 元/點)" },
      { value: "MTX", label: "MTX 小台指 (50 元/點)" },
      { value: "TX", label: "TX 大台指 (200 元/點)" },
      { value: "NYF_0050", label: "NYF 0050 股期 (10,000 股/口)" },
      { value: "SRF_0050", label: "SRF 小0050 股期 (1,000 股/口)" }
    ]
  },
  {
    label: "海外期貨 CME / COMEX (USD)",
    options: [
      { value: "1OZ_GOLD", label: "1OZ 黃金期貨 (1 USD/點・1 盎司)" },
      { value: "MGC_GOLD", label: "MGC 微型黃金期貨 (10 USD/點・10 盎司)" },
      { value: "GC_GOLD", label: "GC 標準黃金期貨 (100 USD/點・100 盎司)" },
      { value: "SIL_SILVER", label: "SI 微/小型白銀期貨 (1,000 USD/點)" },
      { value: "MNQ_NDX", label: "MNQ 微型那斯達克 100 (2 USD/點)" },
      { value: "MES_SPX", label: "MES 微型標普 500 (5 USD/點)" }
    ]
  }
] as const;

export function isTAIFEXContract(ct: string): boolean {
  const u = (ct || "").trim().toUpperCase();
  return u === "TMF" || u === "MTX" || u === "TX" || u === "NYF_0050" || u === "SRF_0050";
}

export function getFuturesContractDefaults(
  ct: string,
  sources?: Array<{ instrument: { id: string; symbol: string; market?: string } }>
): { currency: "TWD" | "USD"; defaultCapital: number; capitalStep: number; minCapital: number } {
  const u = (ct || "").trim().toUpperCase();
  switch (u) {
    case "TMF":
    case "MTX":
    case "TX":
      return { currency: "TWD", defaultCapital: 1000000, capitalStep: 100000, minCapital: 100000 };
    case "NYF_0050":
      return { currency: "TWD", defaultCapital: 3000000, capitalStep: 500000, minCapital: 500000 };
    case "SRF_0050":
      return { currency: "TWD", defaultCapital: 300000, capitalStep: 50000, minCapital: 50000 };
    case "1OZ_GOLD":
      return { currency: "USD", defaultCapital: 10000, capitalStep: 5000, minCapital: 1000 };
    case "MGC_GOLD":
    case "MNQ_NDX":
    case "MES_SPX":
      return { currency: "USD", defaultCapital: 30000, capitalStep: 5000, minCapital: 2000 };
    case "SIL_SILVER":
      return { currency: "USD", defaultCapital: 50000, capitalStep: 10000, minCapital: 5000 };
    case "GC_GOLD":
      return { currency: "USD", defaultCapital: 300000, capitalStep: 50000, minCapital: 25000 };
    default: {
      if (u.startsWith("SYM:")) {
        const sym = ct.slice(4).trim();
        const found = sources?.find(
          (s) => s.instrument.symbol.toUpperCase() === sym.toUpperCase() || s.instrument.id.toUpperCase() === sym.toUpperCase()
        );
        const isTW =
          (found?.instrument.market || "").toLowerCase() === "tw" ||
          sym.toUpperCase().endsWith(".TW") ||
          sym.toUpperCase().endsWith(".TWO");
        if (isTW) {
          return { currency: "TWD", defaultCapital: 1000000, capitalStep: 100000, minCapital: 50000 };
        }
      }
      return { currency: "USD", defaultCapital: 100000, capitalStep: 10000, minCapital: 1000 };
    }
  }
}

export function buildExtraFuturesOptions(
  sources?: Array<{ interval?: string; version_id?: number; instrument: { id: string; symbol: string; display_name?: string; data_source?: string } }>
): Array<{ value: string; label: string }> {
  if (!sources || sources.length === 0) return [];
  const covered = new Set(["TX_DAY", "TX_NIGHT", "0050.TW", "GC=F", "SI=F", "^NDX", "^GSPC"]);
  const seen = new Set<string>();
  const out: Array<{ value: string; label: string }> = [];
  for (const s of sources) {
    if ((s.interval || "1d") !== "1d" || s.version_id) continue;
    const ds = (s.instrument.data_source || "").toLowerCase();
    const sym = s.instrument.symbol;
    const up = sym.toUpperCase();
    if (ds === "fred" || /^(LVR|LSP)/i.test(s.instrument.id) || covered.has(up) || seen.has(up)) continue;
    seen.add(up);
    out.push({
      value: `SYM:${sym}`,
      label: `${sym} ・ ${s.instrument.display_name || sym}`
    });
  }
  return out;
}

export type ResonanceFuturesSizingParams = {
  vol_lookback: number;
  target_vol_pct: number;
  max_long_lev: number;
  max_short_lev: number;
  short_lev_scale: number;
  pyramid_mult: number;
  rebal_deadband: number;
  dn_vol_brake_lb: number;
  dn_vol_brake_pct: number;
  min_conviction: number;
  dd_gov_floor_pct?: number;
  dd_gov_power?: number;
  max_contracts?: number;
  intraday_trail_atr_mult?: number;
  intraday_stop_pct?: number;
  use_us_lead?: boolean;
  us_lead_boost?: number;
  us_crash_cut_pct?: number;
};

export type ResonanceFuturesBacktestRequest = {
  contract_type: ResonanceFuturesContractType;
  exec_mode: ResonanceFuturesExecMode;
  initial_capital: number;
  model_mode: ResonanceFuturesModelMode;
  model_id?: number;
  mr_boost?: number;
  use_mr3?: boolean;
  tri_regime?: Record<string, unknown>;
  sizing: ResonanceFuturesSizingParams;
  start_time_ms?: number;
  end_time_ms?: number;
};

export type ResonanceFuturesBar = {
  time_ms: number;
  open: number;
  high: number;
  low: number;
  close: number;
  rolled?: boolean;
  roll_gap?: number;
  ah_open?: number;
  ah_high?: number;
  ah_low?: number;
  ah_close?: number;
};

export type ResonanceFuturesContractSpec = {
  symbol: string;
  currency?: "TWD" | "USD" | string;
  multiplier: number;
  initial_margin_rate: number;
  maint_margin_rate: number;
  tax_rate: number;
  fee_slip_rate: number;
  initial_capital: number;
  cash_buffer_rate: number;
  exec_mode: ResonanceFuturesExecMode;
};

export type ResonanceFuturesEquityPoint = {
  time_ms: number;
  equity: number;
  contracts: number;
  float_leverage: number;
  maint_ratio: number;
  drawdown_pct: number;
};

export type ResonanceFuturesTradeRecord = {
  side: "long" | "short" | string;
  entry_time_ms: number;
  exit_time_ms: number;
  entry_price: number;
  exit_price: number;
  max_contracts: number;
  peak_leverage: number;
  pnl: number;
  return_on_eq_pct: number;
  hold_bars: number;
  exit_reason: string;
};

export type ResonanceFuturesSplitWindow = {
  start_date: string;
  end_date: string;
  annualized_return_pct: number;
  max_drawdown_pct: number;
  calmar_ratio: number;
  max_underwater_months: number;
  yearly_win_rate_pct: number;
  win_rate_pct: number;
  trade_count: number;
  avg_float_lev: number;
  peak_float_lev: number;
  min_maint_ratio: number;
  margin_call_days: number;
};

export type ResonanceFuturesBacktestSummary = {
  initial_capital: number;
  final_equity: number;
  total_return_pct: number;
  annualized_return_pct: number;
  max_drawdown_pct: number;
  calmar_ratio: number;
  max_underwater_months: number;
  yearly_win_rate_pct: number;
  trade_count: number;
  win_rate_pct: number;
  avg_float_lev: number;
  peak_float_lev: number;
  min_maint_ratio: number;
  margin_call_days: number;
  blown_up: boolean;
  total_cost_paid: number;
  roll_count: number;
  splits?: {
    full?: ResonanceFuturesSplitWindow;
    train?: ResonanceFuturesSplitWindow;
    test?: ResonanceFuturesSplitWindow;
  };
};

export type ResonanceFuturesBacktestResponse = {
  spec: ResonanceFuturesContractSpec;
  summary: ResonanceFuturesBacktestSummary;
  bars: ResonanceFuturesBar[];
  equity: ResonanceFuturesEquityPoint[];
  trades: ResonanceFuturesTradeRecord[];
  yearly: Record<string, number>;
};

export type ResonanceRebalanceMode = "none" | "monthly" | "quarterly" | "yearly" | "momentum" | "inv_vol";

export type ResonancePortfolioLegSpec = {
  instrument_id: string;
  version_id: number;
  symbol_label: string;
  interval: string;
  weight_pct: number;
  params: ResonanceParams;
};

export type ResonanceIdleCashMode = "cash" | "safe_haven_top1" | "safe_haven_ew" | "safe_haven_top2_invvol";
export type ResonanceModelAllocMode = "single" | "inv_dnvol" | "active_dnvol" | "global_inv_dnvol" | "norm_global_inv_dnvol" | "active_global_inv_dnvol" | "sortino_global" | "multi_sleeve";

export type ResonancePortfolioSleeveSpec = {
  label: string;
  weight_pct: number;
  config?: ResonancePortfolioConfig;
  single_leg?: ResonancePortfolioLegSpec;
};

export type ResonancePortfolioModelPoolItem = {
  label: string;
  prior_weight?: number;
  params: ResonanceParams;
};

export type ResonancePortfolioConfig = {
  legs: ResonancePortfolioLegSpec[];
  rebalance_mode: ResonanceRebalanceMode;
  rebalance_fee_rate: number;
  idle_cash_mode?: ResonanceIdleCashMode;
  safe_haven_symbols?: string[];
  safe_haven_cash_symbol?: string;
  safe_haven_trend_ma?: number;
  safe_haven_mom_days?: number;
  model_alloc_mode?: ResonanceModelAllocMode;
  model_pool?: ResonancePortfolioModelPoolItem[];
  model_alloc_lookback?: number;
  model_alloc_power?: number;
  model_alloc_every?: number;
  model_alloc_eps?: number;
  model_alloc_max_slot_w?: number;
  model_alloc_idle_scale?: number;
  model_alloc_mom_power?: number;
  portfolio_target_vol_pct?: number;
  portfolio_max_lev?: number;
  dynamic_onboarding?: boolean;
  use_leg_leverage?: boolean;
  sleeves?: ResonancePortfolioSleeveSpec[];
};

export type ResonancePortfolioEquityPoint = {
  time_ms: number;
  equity: number;
  buy_hold_equity: number;
  lev_buy_hold_equity?: number;
  drawdown_pct: number;
  invested_pct?: number;
  safe_haven_pct?: number;
  safe_haven_active?: string;
  scale?: number;
  regime?: string;
};

export type ResonancePortfolioLegResult = {
  symbol_label: string;
  weight_pct: number;
  long_leverage: number;
  target_vol_pct: number;
  total_return_pct: number;
  annualized_return_pct: number;
  max_drawdown_pct: number;
  max_underwater_bars?: number;
  max_underwater_days?: number;
  max_underwater_start_ms?: number;
  max_underwater_end_ms?: number;
  max_underwater_ongoing?: boolean;
  calmar_ratio: number;
  win_rate: number;
  trade_count: number;
  buy_hold_return_pct: number;
  buy_hold_max_drawdown_pct: number;
};

export type ResonancePortfolioSummary = {
  total_return_pct: number;
  annualized_return_pct: number;
  max_drawdown_pct: number;
  max_underwater_bars?: number;
  max_underwater_days?: number;
  max_underwater_start_ms?: number;
  max_underwater_end_ms?: number;
  max_underwater_ongoing?: boolean;
  calmar_ratio: number;
  buy_hold_return_pct: number;
  buy_hold_annualized_pct: number;
  buy_hold_max_drawdown_pct: number;
  lev_buy_hold_return_pct?: number;
  lev_buy_hold_annualized_pct?: number;
  lev_buy_hold_max_drawdown_pct?: number;
  excess_return_pct: number;
  rebalance_count: number;
  win_years?: number;
  total_years?: number;
  yearly_win_rate_pct?: number;
  worst_year_alpha_pct?: number;
  safe_haven_avg_pct?: number;
  safe_haven_days_pct?: number;
  start_time_ms: number;
  end_time_ms: number;
  trading_days: number;
  splits?: ResonancePortfolioSplitStats;
};

/** 單一區間績效（全區間／訓練集／測驗集），由伺服端正式引擎實算 */
export type ResonancePortfolioPeriodStats = {
  start_time_ms: number;
  end_time_ms: number;
  trading_days: number;
  total_return_pct: number;
  annualized_return_pct: number;
  max_drawdown_pct: number;
  calmar_ratio: number;
  max_underwater_bars?: number;
  max_underwater_days?: number;
  max_underwater_ongoing?: boolean;
  yearly_win_rate_pct: number;
  up_wave_capture_pct: number;
  down_wave_ret_pct: number;
  invested_pct: number;
  in_market_cagr_pct: number;
  buy_hold_annualized_pct: number;
  lev_buy_hold_annualized_pct: number;
};

export type ResonancePortfolioSplitStats = {
  full: ResonancePortfolioPeriodStats;
  train: ResonancePortfolioPeriodStats;
  test: ResonancePortfolioPeriodStats;
};

export type ResonanceStrategySearchRequest = {
  name?: string;
  legs: ResonancePortfolioLegSpec[];
  upside_model_ids: number[];
  bear_model_ids: number[];
  haven_symbols?: string[];
  haven_cash?: string;
  rebalance_fee_pct?: number;
  trials: number;
  seed?: number;
  top_n?: number;
  train_cutoff_ms?: number;
  trace_mode?: ResonanceTraceMode;
  max_dd_limit_pct?: number;
  alloc_modes?: string[];
  lookback_range?: IntRange;
  power_range?: FloatRange;
  every_choices?: number[];
  eps_range?: FloatRange;
  prior_ratio_range?: FloatRange;
  max_slot_w_range?: FloatRange;
  rebal_modes?: string[];
  idle_modes?: string[];
  trend_ma_choices?: number[];
  mom_days_choices?: number[];
  fixed_axes?: Record<string, number>;
  disabled_axes?: Record<string, boolean>;
};

export type ResonanceStrategySearchItem = {
  rank: number;
  upside_label: string;
  bear_label: string;
  config: ResonancePortfolioConfig;
  score: number;
  qualified: boolean;
  reject_reason?: string;
  calmar_half_a: number;
  calmar_half_b: number;
  splits?: ResonancePortfolioSplitStats;
  baseline?: ResonancePortfolioSplitStats;
};

export type ResonanceStrategySearchJob = {
  id: string;
  name: string;
  status: "running" | "completed" | "failed" | "cancelled";
  trace_mode?: ResonanceTraceMode;
  seed?: number;
  train_cutoff_ms?: number;
  done: number;
  total: number;
  qualified_count?: number;
  best_score?: number;
  phase: string;
  error?: string;
  started_at: string;
  finished_at?: string;
  spec?: ResonanceStrategySearchRequest;
  items?: ResonanceStrategySearchItem[];
  audit?: SearchAuditSummary;
  grid_coverage?: SearchGridAxis[];
  observations?: SearchObservation[];
  trace?: SearchTraceEvent[];
};

export type ResonanceFuturesSearchSpec = {
  contract_type: ResonanceFuturesContractType;
  exec_mode: ResonanceFuturesExecMode;
  initial_capital: number;
  model_mode: ResonanceFuturesModelMode;
  model_id?: number;
  tri_regime_model_ids?: [number, number, number];
  mr_boost?: number;
  use_mr3?: boolean;
  train_cutoff_ms: number;
  trials: number;
  seed: number;
  top_n: number;
  trace_mode: ResonanceTraceMode;
  objective: "calmar" | "total_return" | "annualized_return";
  max_dd_limit_pct: number;
  require_option_b: boolean;
  min_trades: number;
  use_us_lead?: boolean;
  target_vol_range?: FloatRange;
  max_long_lev_range?: FloatRange;
  max_short_lev_range?: FloatRange;
  dd_gov_floor_range?: FloatRange;
  pyramid_mult_range?: FloatRange;
  rebal_deadband_range?: FloatRange;
  dn_vol_brake_range?: FloatRange;
  intraday_atr_range?: FloatRange;
  bear_override_modes?: number[];
  w_bear_b_range?: FloatRange;
  w_chop_short_range?: FloatRange;
  er_chop_max_range?: FloatRange;
  bear_vol_ratio_range?: FloatRange;
  fixed_axes?: Record<string, number>;
  disabled_axes?: Record<string, boolean>;
};

export type StartFuturesSearchRequest = {
  name?: string;
  extra_train_symbols?: string[];
  search: ResonanceFuturesSearchSpec;
};

export type ResonanceFuturesSearchCandidate = {
  rank: number;
  score: number;
  qualified: boolean;
  reject_reason?: string;
  model_mode: ResonanceFuturesModelMode | string;
  sizing: ResonanceFuturesSizingParams;
  tri_regime?: Record<string, unknown>;
  train: ResonanceFuturesBacktestSummary;
  splits?: {
    full?: ResonanceFuturesSplitWindow;
    train?: ResonanceFuturesSplitWindow;
    test?: ResonanceFuturesSplitWindow;
  };
};

export type ResonanceFuturesSearchTask = {
  id: number;
  created_at: string;
  updated_at: string;
  name: string;
  contract_type: ResonanceFuturesContractType | string;
  exec_mode: ResonanceFuturesExecMode | string;
  model_mode: ResonanceFuturesModelMode | string;
  status: "running" | "completed" | "cancelled" | "failed";
  trace_mode: ResonanceTraceMode;
  seed: number;
  train_cutoff_ms: number;
  done: number;
  total: number;
  qualified_count: number;
  best_score: number;
  phase: string;
  error_message?: string;
  started_at?: string;
  completed_at?: string;
  spec?: StartFuturesSearchRequest;
  results?: ResonanceFuturesSearchCandidate[];
  audit?: SearchAuditSummary;
  grid_coverage?: SearchGridAxis[];
  observations?: SearchObservation[];
  trace?: SearchTraceEvent[];
};

export type ResonancePortfolioYearlyStat = {
  year: number;
  strategy_return_pct: number;
  buy_hold_return_pct: number;
  lev_buy_hold_return_pct?: number;
  excess_return_pct: number;
};

export type ResonancePortfolioTradeRecord = {
  symbol: string;
  model_label: string;
  sleeve_label?: string;
  side: "long" | "short" | string;
  leverage: number;
  weight_pct?: number;
  entry_time_ms: number;
  entry_price: number;
  entry_reason: string;
  exit_time_ms: number;
  exit_price: number;
  exit_reason: string;
  hold_bars: number;
  return_pct: number;
};

export type ResonancePortfolioSymbolPoint = {
  time_ms: number;
  open: number;
  high: number;
  low: number;
  close: number;
};

export type ResonancePortfolioSymbolSeries = {
  symbol: string;
  label: string;
  leverage: number;
  bars: ResonancePortfolioSymbolPoint[];
};

export type ResonancePortfolioAllocPoint = {
  time_ms: number;
  regime: string;
  scale: number;
  long_pct: number;
  short_pct: number;
  safe_haven_pct: number;
  cash_pct: number;
  bucket_weights?: Record<string, number>;
};

export type ResonancePortfolioRegimeEvent = {
  time_ms: number;
  from_regime: string;
  to_regime: string;
  scale: number;
  invested_pct: number;
  safe_haven?: string;
  safe_haven_pct: number;
  reason: string;
  top_holdings?: string[];
};

export type ResonancePortfolioBacktestResponse = {
  config: ResonancePortfolioConfig;
  summary: ResonancePortfolioSummary;
  legs: ResonancePortfolioLegResult[];
  equity: ResonancePortfolioEquityPoint[];
  yearly_stats?: ResonancePortfolioYearlyStat[];
  trades?: ResonancePortfolioTradeRecord[];
  alloc_timeline?: ResonancePortfolioAllocPoint[];
  regime_events?: ResonancePortfolioRegimeEvent[];
  symbol_series?: ResonancePortfolioSymbolSeries[];
};

export type ResonancePortfolioStrategy = {
  id: number;
  created_at: string;
  updated_at: string;
  name: string;
  notes: string;
  tags: string;
  config: ResonancePortfolioConfig;
  summary: ResonancePortfolioSummary;
  legs?: ResonancePortfolioLegResult[];
  calmar_ratio: number;
  total_return_pct: number;
  annualized_return_pct: number;
  max_drawdown_pct: number;
  leg_count: number;
  rebalance_mode: ResonanceRebalanceMode;
  dispatch_method?: string;
  benchmark_scope?: "standard_4" | "custom" | string;
  asset_target?: "stock" | "futures";
};

export const STANDARD_4_BENCHMARKS = [
  { key: "EWT", label: "EWT 台灣MSCI", match: (sym: string, id: string) => /^EWT$/i.test(sym) || /^EWT$/i.test(id) },
  { key: "QQQ", label: "QQQ 那斯達克100", match: (sym: string, id: string) => /^QQQ$/i.test(sym) || /^QQQ$/i.test(id) },
  { key: "SPY", label: "SPY 標普500", match: (sym: string, id: string) => /^SPY$/i.test(sym) || /^SPY$/i.test(id) },
  { key: "^SOX", label: "^SOX 費城半導體", match: (sym: string, id: string) => /^\^?SOX$/i.test(sym) || /^SOX$/i.test(id) }
] as const;

export const STD4_EVAL_CACHE_KEY = "quantsaas:resonance-std4-evals:v5";

export type StoredStd4Cache = {
  updatedAt: string;
  championId: number | null;
  evals: Record<number, unknown>;
};

export function loadStoredStd4Cache(): StoredStd4Cache | null {
  try {
    const raw = window.localStorage.getItem(STD4_EVAL_CACHE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as StoredStd4Cache;
    if (!parsed || typeof parsed !== "object" || !parsed.evals) return null;
    return parsed;
  } catch {
    return null;
  }
}

export function saveStoredStd4Cache(evals: Record<number, unknown>, championId: number | null): void {
  try {
    const payload: StoredStd4Cache = {
      updatedAt: new Date().toISOString(),
      championId,
      evals
    };
    window.localStorage.setItem(STD4_EVAL_CACHE_KEY, JSON.stringify(payload));
  } catch {
    // ignore quota errors
  }
}

export function getStoredChampionId(): number | null {
  return loadStoredStd4Cache()?.championId ?? null;
}

export function formatModelSelectLabel(m: { id: number; name: string }, champId?: number | null): string {
  const cid = champId !== undefined ? champId : getStoredChampionId();
  return cid && m.id === cid ? `🏆 [四市冠軍] ${m.name}` : m.name;
}

export function formatUnderwaterDuration(days?: number, bars?: number, ongoing?: boolean): string {
  if (!days && !bars) return "-";
  const d = days ?? 0;
  const months = (d / 30.4375).toFixed(1);
  const base = d >= 60 ? `${months} 月 (${bars ?? d} 交易日)` : `${d} 天 (${bars ?? d} 交易日)`;
  return ongoing ? `${base}・未創新高` : base;
}

export type TriStateMode = "off" | "fixed" | "search";

export type TriStateParam = {
  mode: TriStateMode;
  fixed_value: number;
  search_values?: number[];
};

export type MultiEngineFusionMode = "or" | "equal_weight" | "majority" | "and";

export type EngineUnitSpec = {
  id: string;
  name: string;
  enabled: boolean;
  fast_ma_period: TriStateParam;
  mid_ma_period: TriStateParam;
  slow_ma_period: TriStateParam;
  exit_confirm_bars: TriStateParam;
  downside_vol_period: TriStateParam;
  calm_vol_cap_pct: TriStateParam;
  rel_vol_short_period: TriStateParam;
  rel_vol_long_period: TriStateParam;
  rel_vol_ratio_cap: TriStateParam;
  rel_vol_guard_ma_period: TriStateParam;
  ibs_threshold: TriStateParam;
  bear_rebound_rsi2: TriStateParam;
  fast_entry_enabled: boolean;
};

export type MultiEngineSpec = {
  fusion_mode: MultiEngineFusionMode;
  engines: EngineUnitSpec[];
  direction?: "long_only" | "short_only" | "both" | string;
  long_leverage: number;
  short_leverage?: number;
  annual_drag_pct: number;
  dividend_yield_pct: number;
  fee_rate: number;
  slippage_rate: number;
  target_vol_pct: number;
  rebalance_deadband_pct?: number;
  stop_loss_pct?: number;
  trailing_stop_pct?: number;
  atr_period?: number;
  atr_stop_mult?: number;
  take_profit_pct?: number;
};

export type AblationVariantRow = {
  key: string;
  category: "baseline" | "solo_engine" | "loo_engine" | "loo_item";
  label: string;
  cache_status: "cache_hit" | "incremental_resume" | "full_compute";
  resumed_bars: number;
  summary: ResonanceSummary;
  avg_exposure_pct: number;
  delta_cagr_pct: number;
  delta_mdd_pct: number;
  delta_calmar: number;
  spec_hash: string;
};

export type RunAblationRequest = {
  instrument_id: string;
  version_id?: number;
  symbol_label?: string;
  interval?: string;
  start_time_ms?: number;
  end_time_ms?: number;
  label?: string;
  spec: MultiEngineSpec;
  include_ablation: boolean;
};

export type RunAblationResponse = {
  run_id: number;
  cache_status: "cache_hit" | "incremental_resume" | "full_compute";
  resumed_bars: number;
  bar_count: number;
  symbol: string;
  interval: string;
  spec_hash: string;
  baseline: {
    summary: ResonanceSummary;
    avg_exposure_pct: number;
    engine_lit_counts: Record<string, number>;
    equity_curve: ResonanceEquityPoint[];
    trades: ResonanceTradeRecord[];
  };
  ablation_rows?: AblationVariantRow[];
};

export type AblationRunDTO = {
  id: number;
  updated_at: string;
  spec_hash: string;
  label: string;
  symbol: string;
  interval: string;
  start_time_ms: number;
  end_time_ms: number;
  bar_count: number;
  first_bar_time_ms: number;
  last_bar_time_ms: number;
  spec: MultiEngineSpec;
  summary: ResonanceSummary;
  ablation_rows?: AblationVariantRow[];
  annualized_return_pct: number;
  max_drawdown_pct: number;
  calmar_ratio: number;
  trade_count: number;
};

export type MultiEngineSearchRequest = {
  instrument_id: string;
  version_id?: number;
  symbol_label?: string;
  interval?: string;
  start_time_ms?: number;
  end_time_ms?: number;
  train_cutoff_ms?: number;
  train_ratio?: number;
  max_candidates?: number;
  objective?: string;
  min_trades?: number;
  max_dd_limit_pct?: number;
  spec: MultiEngineSpec;
  fusion_modes?: MultiEngineFusionMode[];
  directions?: string[];
  behavior_space?: Record<string, TriStateParam>;
};

export type MultiEngineSearchCandidate = {
  rank: number;
  spec_hash: string;
  spec: MultiEngineSpec;
  train: ResonanceSummary;
  test: ResonanceSummary;
  full: ResonanceSummary;
  score: number;
};

export type MultiEngineSearchResponse = {
  total_evaluated: number;
  split_time_ms: number;
  candidates: MultiEngineSearchCandidate[];
};

export function createDefaultEngineUnit(index: number): EngineUnitSpec {
  return {
    id: `engine_${index}`,
    name: `引擎 ${index}`,
    enabled: true,
    fast_ma_period: { mode: "fixed", fixed_value: 5, search_values: [3, 5, 8] },
    mid_ma_period: { mode: "fixed", fixed_value: 20, search_values: [15, 20, 30] },
    slow_ma_period: { mode: "fixed", fixed_value: 80, search_values: [60, 80, 120] },
    exit_confirm_bars: { mode: "fixed", fixed_value: 3, search_values: [2, 3, 5] },
    downside_vol_period: { mode: "fixed", fixed_value: 20, search_values: [15, 20] },
    calm_vol_cap_pct: { mode: "fixed", fixed_value: 28, search_values: [24, 28, 34] },
    rel_vol_short_period: { mode: "off", fixed_value: 10, search_values: [10] },
    rel_vol_long_period: { mode: "off", fixed_value: 120, search_values: [120] },
    rel_vol_ratio_cap: { mode: "off", fixed_value: 1.25, search_values: [1.15, 1.25, 1.4] },
    rel_vol_guard_ma_period: { mode: "off", fixed_value: 20, search_values: [20] },
    ibs_threshold: { mode: "fixed", fixed_value: 0.15, search_values: [0.1, 0.15, 0.25] },
    bear_rebound_rsi2: { mode: "fixed", fixed_value: 6, search_values: [4, 6, 10] },
    fast_entry_enabled: false
  };
}

export function presetDualEngineORSpec(fastEntry = false, leverage = 3.0): MultiEngineSpec {
  return {
    fusion_mode: "or",
    long_leverage: leverage,
    annual_drag_pct: 5.5,
    dividend_yield_pct: 0.8,
    fee_rate: 0.0002,
    slippage_rate: 0.0005,
    target_vol_pct: 0,
    rebalance_deadband_pct: 15,
    engines: [
      {
        id: "engine_1",
        name: "引擎 1：短波段控波",
        enabled: true,
        fast_ma_period: { mode: "fixed", fixed_value: 5, search_values: [3, 5, 8] },
        mid_ma_period: { mode: "fixed", fixed_value: 20, search_values: [15, 20, 30] },
        slow_ma_period: { mode: "fixed", fixed_value: 80, search_values: [60, 80, 120] },
        exit_confirm_bars: { mode: "fixed", fixed_value: 3, search_values: [2, 3, 5] },
        downside_vol_period: { mode: "fixed", fixed_value: 20, search_values: [20] },
        calm_vol_cap_pct: { mode: "fixed", fixed_value: 28, search_values: [24, 28, 35] },
        rel_vol_short_period: { mode: "off", fixed_value: 10 },
        rel_vol_long_period: { mode: "off", fixed_value: 120 },
        rel_vol_ratio_cap: { mode: "off", fixed_value: 1.25 },
        rel_vol_guard_ma_period: { mode: "off", fixed_value: 20 },
        ibs_threshold: { mode: "fixed", fixed_value: 0.15, search_values: [0.1, 0.15, 0.2] },
        bear_rebound_rsi2: { mode: "fixed", fixed_value: 6, search_values: [4, 6, 10] },
        fast_entry_enabled: fastEntry
      },
      {
        id: "engine_2",
        name: "引擎 2：宏觀 200MA + 相對波動防護",
        enabled: true,
        fast_ma_period: { mode: "off", fixed_value: 5 },
        mid_ma_period: { mode: "off", fixed_value: 20 },
        slow_ma_period: { mode: "fixed", fixed_value: 200, search_values: [150, 200, 250] },
        exit_confirm_bars: { mode: "fixed", fixed_value: 3, search_values: [2, 3, 5] },
        downside_vol_period: { mode: "off", fixed_value: 20 },
        calm_vol_cap_pct: { mode: "off", fixed_value: 28 },
        rel_vol_short_period: { mode: "fixed", fixed_value: 10 },
        rel_vol_long_period: { mode: "fixed", fixed_value: 120 },
        rel_vol_ratio_cap: { mode: "fixed", fixed_value: 1.25, search_values: [1.15, 1.25, 1.4] },
        rel_vol_guard_ma_period: { mode: "fixed", fixed_value: 20, search_values: [15, 20, 30] },
        ibs_threshold: { mode: "fixed", fixed_value: 0.15, search_values: [0.1, 0.15, 0.2] },
        bear_rebound_rsi2: { mode: "fixed", fixed_value: 6, search_values: [4, 6, 10] },
        fast_entry_enabled: false
      }
    ]
  };
}

export type FactorScanAxis = {
  field: string;
  label: string;
  values: number[];
};

export type FactorEngineScanInput = {
  id: string;
  name: string;
  base_unit: EngineUnitSpec;
  scan_axes: FactorScanAxis[];
  long_leverage: number;
  annual_drag_pct: number;
  dividend_yield_pct: number;
};

export type FactorScanRequest = {
  instrument_id: string;
  version_id?: number;
  interval?: string;
  start_time_ms?: number;
  end_time_ms?: number;
  fee_rate?: number;
  slippage_rate?: number;
  direction?: string;
  long_leverage?: number;
  short_leverage?: number;
  target_vol_pct?: number;
  rebalance_deadband_pct?: number;
  stop_loss_pct?: number;
  trailing_stop_pct?: number;
  atr_period?: number;
  atr_stop_mult?: number;
  take_profit_pct?: number;
  engines: FactorEngineScanInput[];
};

export type FactorScanPoint = {
  param_label: string;
  param_values: Record<string, number>;
  annualized_return_pct: number;
  max_drawdown_pct: number;
  calmar_ratio: number;
  trade_count: number;
  win_rate: number;
  avg_exposure_pct: number;
  cache_status: "cache_hit" | "incremental_resume" | "full_compute";
  resumed_bars: number;
  spec: MultiEngineSpec;
};

export type FactorCurvePoint = {
  t: number;
  eq: number;
  bh: number;
  dd: number;
};

export type FactorEngineScanResult = {
  id: string;
  name: string;
  axis_count: number;
  axis_labels: string[];
  points: FactorScanPoint[];
  best_index: number;
  best_curve: FactorCurvePoint[];
};

export type FactorScanResponse = {
  instrument_id: string;
  interval: string;
  bar_count: number;
  buy_hold_annualized_pct: number;
  buy_hold_max_dd_pct: number;
  cache_hits: number;
  incremental_resumes: number;
  full_computes: number;
  total_resumed_bars: number;
  engines: FactorEngineScanResult[];
};

export type FactorCrossCheckRequest = {
  instrument_id: string;
  version_id?: number;
  interval?: string;
  spec: MultiEngineSpec;
};

export type FactorCrossItem = {
  label: string;
  category: "market" | "regime";
  bar_count: number;
  annualized_return_pct: number;
  max_drawdown_pct: number;
  buy_hold_ann_pct: number;
  buy_hold_max_dd_pct: number;
  cache_status: string;
  resumed_bars: number;
};

export type FactorCrossCheckResponse = {
  items: FactorCrossItem[];
};

export type FactorCoverageCell = {
  instrument_id: string;
  symbol: string;
  engine_id: string;
  engine_name: string;
  status: "up_to_date" | "needs_resume" | "not_run" | "no_data";
  point_count: number;
  completed_points: number;
  total_bars: number;
  pending_bars: number;
  best_param_label?: string;
  best_cagr_pct?: number;
  best_mdd_pct?: number;
};

export type ResearchGroupItem = {
  instrument_id: string;
  symbol: string;
  display_name: string;
  bar_count: number;
};

export type ResearchGroup = {
  id: number;
  name: string;
  is_default: boolean;
  items: ResearchGroupItem[];
};

export type FactorCoverageResponse = {
  group_id: number;
  group_name: string;
  total_cells: number;
  completed_cells: number;
  needs_resume_cells: number;
  coverage_pct: number;
  benchmarks: string[];
  items: ResearchGroupItem[];
  engine_names: string[];
  cells: FactorCoverageCell[];
};

export type FactorDynamicRequest = {
  instrument_id: string;
  version_id?: number;
  interval?: string;
  engine_id: string;
  engine_name: string;
  base_unit: EngineUnitSpec;
  scan_axis: FactorScanAxis;
  state_mode: "sma200_pos" | "sma200_slope" | "vol_regime";
  window_years: number;
  direction?: string;
  long_leverage: number;
  short_leverage?: number;
  target_vol_pct?: number;
  rebalance_deadband_pct?: number;
  stop_loss_pct?: number;
  trailing_stop_pct?: number;
  atr_period?: number;
  atr_stop_mult?: number;
  take_profit_pct?: number;
  fee_rate?: number;
  slippage_rate?: number;
  annual_drag_pct?: number;
  dividend_yield_pct?: number;
};

export type DynamicStateStat = {
  param_label: string;
  days: number;
  cagr_pct: number;
  max_dd_pct: number;
  bh_cagr_pct: number;
  avg_exposure_pct: number;
};

export type DynamicStateGroup = {
  state_key: string;
  state_label: string;
  best_index: number;
  points: DynamicStateStat[];
};

export type RollingSlicePoint = {
  t: number;
  date: string;
  best_idx: number;
  best_label: string;
  cagrs: number[];
  mdds: number[];
};

export type FactorDynamicResponse = {
  instrument_id: string;
  interval: string;
  bar_count: number;
  engine_id: string;
  engine_name: string;
  state_mode: string;
  window_years: number;
  param_labels: string[];
  cache_status: string;
  state_groups: DynamicStateGroup[];
  rolling_slices: RollingSlicePoint[];
  has_state_split: boolean;
  split_summary: string;
};

export type DynamicModeStatus = {
  state_mode: "sma200_pos" | "sma200_slope" | "vol_regime";
  mode_label: string;
  status: "up_to_date" | "needs_update" | "not_run" | "no_data";
  has_state_split: boolean;
  split_summary?: string;
};

export type DynamicCoverageCell = {
  instrument_id: string;
  symbol: string;
  engine_id: string;
  engine_name: string;
  state_mode: string;
  status: "up_to_date" | "partial" | "needs_update" | "not_run" | "no_data";
  has_state_split: boolean;
  split_summary?: string;
  total_bars: number;
  modes: DynamicModeStatus[];
};

export type DynamicCoverageResponse = {
  group_id: number;
  group_name: string;
  state_mode: string;
  total_cells: number;
  completed_cells: number;
  coverage_pct: number;
  benchmarks: string[];
  items: ResearchGroupItem[];
  engine_names: string[];
  cells: DynamicCoverageCell[];
};

export type EngineResearchAxis = {
  engine_index: number;
  field: string;
  label: string;
  values: number[];
};

export type EngineResearchAnalyzeRequest = {
  instrument_id: string;
  version_id?: number;
  interval?: string;
  start_time_ms?: number;
  end_time_ms?: number;
  spec: MultiEngineSpec;
  axis1?: EngineResearchAxis;
  axis2?: EngineResearchAxis;
};

export type EngineCompareItem = {
  key: string;
  label: string;
  kind: "solo" | "fusion" | "buy_hold";
  ann_pct: number;
  max_dd_pct: number;
  avg_exposure_pct: number;
  trade_count: number;
  win_rate: number;
  cache_status: string;
  resumed_bars: number;
};

export type EngineHeatmapCell = {
  x_index: number;
  y_index: number;
  x_label: string;
  y_label: string;
  ann_pct: number;
  max_dd_pct: number;
  exposure_pct: number;
  beats_solo: boolean;
};

export type EngineRelayPoint = {
  t: number;
  eq: number;
  bh: number;
  dd: number;
  mask: number;
  active_count: number;
  solo_eqs: number[];
};

export type EngineResearchAnalyzeResponse = {
  instrument_id: string;
  interval: string;
  bar_count: number;
  engine_names: string[];
  selected_fusion: string;
  comparisons: EngineCompareItem[];
  relay_timeline: EngineRelayPoint[];
  heatmap_x_labels: string[];
  heatmap_y_labels: string[];
  heatmap_cells: EngineHeatmapCell[];
  cross_items: FactorCrossItem[];
  cache_hits: number;
  incremental_resumes: number;
  full_computes: number;
};

export type EngineCoverageCell = {
  instrument_id: string;
  symbol: string;
  preset_id: string;
  preset_name: string;
  status: "up_to_date" | "needs_resume" | "not_run" | "no_data";
  total_bars: number;
  pending_bars: number;
  ann_pct: number;
  max_dd_pct: number;
  best_solo_ann_pct: number;
  best_solo_mdd_pct: number;
  delta_ann_pct: number;
  delta_mdd_pct: number;
};

export type EngineCoverageResponse = {
  group_id: number;
  group_name: string;
  total_cells: number;
  completed_cells: number;
  needs_resume_cells: number;
  coverage_pct: number;
  items: ResearchGroupItem[];
  preset_names: string[];
  cells: EngineCoverageCell[];
};

export function createBlankEngineUnit(id: string, name: string): EngineUnitSpec {
  const off: TriStateParam = { mode: "off", fixed_value: 0 };
  return {
    id,
    name,
    enabled: true,
    fast_ma_period: { ...off },
    mid_ma_period: { ...off },
    slow_ma_period: { ...off },
    exit_confirm_bars: { mode: "fixed", fixed_value: 3 },
    downside_vol_period: { ...off },
    calm_vol_cap_pct: { ...off },
    rel_vol_short_period: { ...off },
    rel_vol_long_period: { ...off },
    rel_vol_ratio_cap: { ...off },
    rel_vol_guard_ma_period: { ...off },
    ibs_threshold: { ...off },
    bear_rebound_rsi2: { ...off },
    fast_entry_enabled: false
  };
}

export function defaultFactorScanEngines(leverage = 1.0): FactorEngineScanInput[] {
  const make = (id: string, name: string, patch: Partial<EngineUnitSpec>, field: string, label: string, values: number[]): FactorEngineScanInput => {
    const unit = { ...createBlankEngineUnit(id, name), ...patch };
    return {
      id,
      name,
      base_unit: unit,
      scan_axes: [{ field, label, values }],
      long_leverage: leverage,
      annual_drag_pct: leverage > 1 ? 5.5 : 0,
      dividend_yield_pct: 0.8
    };
  };

  return [
    make("f1_sma", "單因子：SMA(N) 慢線", { slow_ma_period: { mode: "fixed", fixed_value: 80 } }, "slow_ma_period", "SMA(N)", [20, 40, 60, 80, 120, 160, 200, 250]),
    make("f1_dnv", "單因子：20日下行波動 < V%", { downside_vol_period: { mode: "fixed", fixed_value: 20 }, calm_vol_cap_pct: { mode: "fixed", fixed_value: 28 } }, "calm_vol_cap_pct", "dnVol%", [16, 20, 24, 28, 32, 38, 45]),
    make("f1_ema", "單因子：EMA(5) > EMA(M)", { fast_ma_period: { mode: "fixed", fixed_value: 5 }, mid_ma_period: { mode: "fixed", fixed_value: 20 } }, "mid_ma_period", "EMA(M)", [10, 15, 20, 25, 30, 40, 50]),
    make("f1_ibs", "單因子：IBS < T 抄底", { ibs_threshold: { mode: "fixed", fixed_value: 0.15 } }, "ibs_threshold", "IBS", [0.05, 0.1, 0.15, 0.2, 0.25, 0.3, 0.4]),
    make("f2_sma_dnv", "雙因子(AND)：SMA(80) 且 dnVol < V%", { slow_ma_period: { mode: "fixed", fixed_value: 80 }, downside_vol_period: { mode: "fixed", fixed_value: 20 }, calm_vol_cap_pct: { mode: "fixed", fixed_value: 28 } }, "calm_vol_cap_pct", "dnVol%", [18, 22, 25, 28, 32, 36, 42]),
    make("f2_dnv_sma", "雙因子(AND)：SMA(N) 且 dnVol < 28%", { slow_ma_period: { mode: "fixed", fixed_value: 80 }, downside_vol_period: { mode: "fixed", fixed_value: 20 }, calm_vol_cap_pct: { mode: "fixed", fixed_value: 28 } }, "slow_ma_period", "SMA(N)", [40, 60, 80, 100, 120, 160, 200]),
    make("f3_sma_dnv_k", "三因子(AND)：SMA(80) 且 dnVol<28% 且 K", { slow_ma_period: { mode: "fixed", fixed_value: 80 }, downside_vol_period: { mode: "fixed", fixed_value: 20 }, calm_vol_cap_pct: { mode: "fixed", fixed_value: 28 }, exit_confirm_bars: { mode: "fixed", fixed_value: 3 } }, "exit_confirm_bars", "確認K", [1, 2, 3, 4, 5, 7])
  ];
}
