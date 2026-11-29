import { apiFetch } from "./client";

export type ResonanceTradeMode = "right_only" | "left_only" | "combined";
export type ResonanceExecutionMode = "next_open" | "same_close";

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
  trade_mode: ResonanceTradeMode;
  allow_short: boolean;
  execution_mode: ResonanceExecutionMode;
  stop_loss_pct: number;
  take_profit_pct: number;
  fee_rate: number;
  slippage_rate: number;
};

export type ResonanceSignalMarker = {
  index: number;
  time_ms: number;
  type: "left_buy" | "left_sell" | "right_entry" | "right_exit";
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
  position: number;
  drawdown_pct: number;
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
  excess_return_pct: number;
  max_drawdown_pct: number;
  buy_hold_max_drawdown_pct: number;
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
  trade_mode: "combined",
  allow_short: true,
  execution_mode: "next_open",
  stop_loss_pct: 0,
  take_profit_pct: 0,
  fee_rate: 0.001,
  slippage_rate: 0.0005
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
    })
};
