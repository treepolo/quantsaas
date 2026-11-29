import { apiFetch } from "./client";

export type TWDispositionEvent = {
  id: number;
  market: "TWSE" | "TPEx";
  stock_code: string;
  stock_name: string;
  yahoo_symbol: string;
  announce_date: string;
  start_date: string;
  end_date: string;
  disposition_days: number;
  match_interval_minutes: number;
  pre_collect_type: string;
  is_day_trade_related: boolean;
  cumulative_count: number;
  count_tag: "first" | "repeat";
  regime: "legacy_pre_202608" | "new_202608";
  measure_text: string;
  reason_text: string;
};

export type TWDispositionOverview = {
  total_count: number;
  twse_count: number;
  tpex_count: number;
  legacy_count: number;
  new_2026_count: number;
  earliest_date?: string;
  latest_date?: string;
  items: TWDispositionEvent[];
};

export type TWDispositionFilter = {
  market: string;
  regime: string;
  match_interval_minutes: number;
  min_days: number;
  max_days: number;
  count_tag: string;
  day_trade_filter: string;
  start_date_from: string;
  start_date_to: string;
  stock_codes?: string[];
};

export type TWDispositionStrategy = {
  side: "long" | "short";
  entry_rule: "start_open" | "start_close" | "day_n_close" | "before_end_n_close";
  entry_offset: number;
  exit_rule: "end_close" | "release_open" | "release_close" | "after_release_n_close";
  exit_offset: number;
  stop_loss_pct: number;
  fee_rate: number;
  tax_rate: number;
};

export type TWDispositionGroupStats = {
  group_key: string;
  group_label: string;
  trade_count: number;
  win_rate: number;
  mean_return_pct: number;
  median_return_pct: number;
  p25_return_pct: number;
  p75_return_pct: number;
  best_return_pct: number;
  worst_return_pct: number;
};

export type TWDispositionTradeResult = {
  event_id: number;
  market: string;
  stock_code: string;
  stock_name: string;
  start_date: string;
  end_date: string;
  disposition_days: number;
  match_interval_minutes: number;
  count_tag: string;
  regime: string;
  is_day_trade_related: boolean;
  entry_date: string;
  entry_price: number;
  exit_date: string;
  exit_price: number;
  exit_reason: string;
  hold_bars: number;
  return_pct: number;
  max_favorable_pct: number;
  max_adverse_pct: number;
};

export type TWDispositionCurvePoint = {
  index: number;
  date: string;
  stock_code: string;
  trade_return_pct: number;
  compound_equity: number;
  cumulative_sum_pct: number;
};

export type TWDispositionBacktestResponse = {
  result: {
    strategy: TWDispositionStrategy;
    summary: {
      matched_events: number;
      executed_trades: number;
      missing_price_events: number;
      win_rate: number;
      mean_return_pct: number;
      median_return_pct: number;
      p25_return_pct: number;
      p75_return_pct: number;
      best_return_pct: number;
      worst_return_pct: number;
      avg_hold_bars: number;
      stop_loss_count: number;
      compound_return_pct: number;
      max_drawdown_pct: number;
    };
    by_regime: TWDispositionGroupStats[];
    by_interval: TWDispositionGroupStats[];
    by_count_tag: TWDispositionGroupStats[];
    by_market: TWDispositionGroupStats[];
    curve: TWDispositionCurvePoint[];
    trades: TWDispositionTradeResult[];
  };
  fetched_stocks: number;
  fetch_warnings?: string[];
};

export const twDispositionApi = {
  listEvents: (params?: { market?: string; regime?: string; limit?: number }) => {
    const q = new URLSearchParams();
    if (params?.market && params.market !== "all") q.set("market", params.market);
    if (params?.regime && params.regime !== "all") q.set("regime", params.regime);
    if (params?.limit) q.set("limit", String(params.limit));
    const qs = q.toString();
    return apiFetch<TWDispositionOverview>(`/lab/tw-disposition/events${qs ? `?${qs}` : ""}`);
  },
  syncOfficial: (payload: {
    start_date: string;
    end_date: string;
    markets: string[];
    common_stocks_only: boolean;
  }) =>
    apiFetch<{ fetched: number; upserted: number; warnings?: string[] }>("/lab/tw-disposition/sync", {
      method: "POST",
      body: JSON.stringify(payload)
    }),
  importCSV: (payload: { market: string; csv_content: string; common_stocks_only: boolean }) =>
    apiFetch<{ fetched: number; upserted: number }>("/lab/tw-disposition/import-csv", {
      method: "POST",
      body: JSON.stringify(payload)
    }),
  backtest: (payload: {
    filter: TWDispositionFilter;
    strategy: TWDispositionStrategy;
    auto_fetch_klines: boolean;
    max_fetch_symbols?: number;
  }) =>
    apiFetch<TWDispositionBacktestResponse>("/lab/tw-disposition/backtest", {
      method: "POST",
      body: JSON.stringify(payload)
    })
};
