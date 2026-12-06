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
  | "bear_swing";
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

export type ResonanceSearchConfig = {
  base_params: ResonanceParams;
  space: ResonanceSearchSpace;
  extra_targets?: ResonanceMarketTarget[];
  method: ResonanceSearchMethod;
  max_samples: number;
  seed: number;
  train_ratio: number;
  min_trades: number;
  max_drawdown_limit_pct?: number;
  objective: ResonanceObjective;
  top_k: number;
};

export type ResonanceCandidateResult = {
  rank: number;
  params: ResonanceParams;
  score: number;
  qualified: boolean;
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
  search_spec?: ResonanceSearchConfig;
  top_results?: ResonanceCandidateResult[];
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
    params: ResonanceParams;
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

  startStrategySearch: (payload: {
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
  }) =>
    apiFetch<ResonanceStrategySearchJob>("/lab/resonance/portfolio/search", {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  getStrategySearch: (id: string) =>
    apiFetch<ResonanceStrategySearchJob>(`/lab/resonance/portfolio/search/${id}`),

  cancelStrategySearch: (id: string) =>
    apiFetch<{ status: string }>(`/lab/resonance/portfolio/search/${id}`, { method: "DELETE" }),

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
    apiFetch<{ updated: number }>("/lab/resonance/futures/strategies/refresh", { method: "POST" })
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

export type ResonanceFuturesContractType = "TMF" | "MTX" | "TX" | "NYF_0050";
export type ResonanceFuturesExecMode = "next_day_open" | "after_hours_open";
export type ResonanceFuturesModelMode = "single" | "tri_engine" | "quad_futures";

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
};

export type ResonanceFuturesBacktestRequest = {
  contract_type: ResonanceFuturesContractType;
  exec_mode: ResonanceFuturesExecMode;
  initial_capital: number;
  model_mode: ResonanceFuturesModelMode;
  model_id?: number;
  mr_boost?: number;
  use_mr3?: boolean;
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

export type ResonanceStrategySearchItem = {
  rank: number;
  upside_label: string;
  bear_label: string;
  config: ResonancePortfolioConfig;
  score: number;
  qualified: boolean;
  calmar_half_a: number;
  calmar_half_b: number;
  splits?: ResonancePortfolioSplitStats;
  baseline?: ResonancePortfolioSplitStats;
};

export type ResonanceStrategySearchJob = {
  id: string;
  name: string;
  status: "running" | "completed" | "failed" | "cancelled";
  done: number;
  total: number;
  phase: string;
  error?: string;
  started_at: string;
  finished_at?: string;
  items?: ResonanceStrategySearchItem[];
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
