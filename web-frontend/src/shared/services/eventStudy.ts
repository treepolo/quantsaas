import { apiFetch } from "./client";

export type EventTriggerKind = "window_return" | "drawdown_from_high" | "rebound_from_low";
export type EventDirection = "down" | "up";

export type EventTriggerCondition = {
  kind: EventTriggerKind;
  window_bars: number;
  direction: EventDirection;
  threshold_pct: number;
};

export type EventOutcomeConfig = {
  up_threshold_pct: number;
  down_threshold_pct: number;
  reversal_pct: number;
  max_lookahead_bars: number;
};

export type EventBranchRule = {
  label?: string;
  window_bars: number;
  direction: EventDirection;
  threshold_pct: number;
};

export type EventStudyRequest = {
  instrument_id?: string;
  version_id?: number;
  interval: string;
  start_time_ms?: number;
  end_time_ms?: number;
  trigger: EventTriggerCondition;
  outcome: EventOutcomeConfig;
  path?: EventBranchRule[];
  branches?: EventBranchRule[];
};

export type DistributionStats = {
  count: number;
  mean: number;
  median: number;
  p25: number;
  p75: number;
  min: number;
  max: number;
};

export type UpScenarioSummary = {
  count: number;
  probability: number;
  hit_bars: DistributionStats;
  peak_bars: DistributionStats;
  peak_gain_pct: DistributionStats;
  completed_count: number;
};

export type DownScenarioSummary = {
  count: number;
  probability: number;
  hit_bars: DistributionStats;
  trough_bars: DistributionStats;
  max_drop_pct: DistributionStats;
  recovered_trigger_count: number;
  recovered_trigger_rate: number;
  recover_trigger_bars: DistributionStats;
  recovered_window_high_count: number;
  recovered_window_high_rate: number;
  recover_window_high_bars: DistributionStats;
};

export type EventMiniPoint = {
  offset: number;
  time_ms: number;
  rel_pct: number;
};

export type EventOutcomeItem = {
  event_id: number;
  origin_index: number;
  origin_time_ms: number;
  anchor_index: number;
  anchor_time_ms: number;
  anchor_price: number;
  trigger_move_pct: number;
  window_high_price: number;
  scenario: "up" | "down" | "pending";
  hit_bars: number;
  extreme_bars: number;
  extreme_move_pct: number;
  wave_completed: boolean;
  recovered_trigger: boolean;
  recover_trigger_bars: number;
  recovered_window_high: boolean;
  recover_window_high_bars: number;
  mini_series?: EventMiniPoint[];
};

export type EventNodeSummary = {
  label: string;
  sample_count: number;
  parent_count: number;
  match_rate: number;
  pending_count: number;
  pending_probability: number;
  up: UpScenarioSummary;
  down: DownScenarioSummary;
};

export type EventBranchResult = {
  rule: EventBranchRule;
  summary: EventNodeSummary;
  events: EventOutcomeItem[];
};

export type EventStudyResponse = {
  bar_count: number;
  first_time_ms: number;
  last_time_ms: number;
  path_labels: string[];
  current: EventNodeSummary;
  events: EventOutcomeItem[];
  branches: EventBranchResult[];
  unmatched?: EventNodeSummary;
};

export type WindowStateMetric = {
  window_bars: number;
  window_return_pct: number;
  drawdown_from_high_pct: number;
  rebound_from_low_pct: number;
  window_high: number;
  window_low: number;
  bars_since_high: number;
  bars_since_low: number;
  range_position_pct: number;
};

export type ActiveStateScenario = {
  id: string;
  title: string;
  current_value_pct: number;
  trigger: EventTriggerCondition;
  summary: EventNodeSummary;
  branches: EventBranchResult[];
  recent_events: EventOutcomeItem[];
  total_events: number;
  is_primary: boolean;
};

export type PrimaryDiagnosis = {
  has_match: boolean;
  regime_tag: string;
  headline: string;
  detail: string;
  scenario_id?: string;
  sample_count: number;
  up_probability: number;
  down_probability: number;
  median_max_drop_pct: number;
  median_trough_bars: number;
  median_recover_trigger_bars: number;
};

export type EventStateReportResponse = {
  bar_count: number;
  as_of_index: number;
  as_of_time_ms: number;
  as_of_open: number;
  as_of_high: number;
  as_of_low: number;
  as_of_close: number;
  consecutive_bars: number;
  consecutive_move_pct: number;
  outcome: EventOutcomeConfig;
  metrics: WindowStateMetric[];
  active_scenarios: ActiveStateScenario[];
  diagnosis: PrimaryDiagnosis;
};

export type EventStateScanTarget = {
  instrument_id?: string;
  version_id?: number;
  symbol_label: string;
  interval: string;
};

export type EventStateScanItem = {
  instrument_id: string;
  version_id: number;
  symbol_label: string;
  interval: string;
  as_of_time_ms: number;
  as_of_close: number;
  consecutive_bars: number;
  consecutive_move_pct: number;
  diagnosis: PrimaryDiagnosis;
  metrics: WindowStateMetric[];
  error?: string;
};

export type EventStateSnapshot = {
  id: number;
  created_at: string;
  name: string;
  notes: string;
  instrument_id: string;
  version_id: number;
  symbol_label: string;
  interval: string;
  as_of_time_ms: number;
  as_of_close: number;
  diagnosis: string;
  report?: EventStateReportResponse;
};

export const eventStudyApi = {
  analyze: (payload: EventStudyRequest) =>
    apiFetch<EventStudyResponse>("/lab/event-study/analyze", {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  stateReport: (payload: {
    instrument_id?: string;
    version_id?: number;
    interval: string;
    as_of_time_ms?: number;
    windows?: number[];
    outcome: EventOutcomeConfig;
    min_move_pct?: number;
    next_step_bars?: number;
    next_step_pct?: number;
  }) =>
    apiFetch<EventStateReportResponse>("/lab/event-study/state-report", {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  stateScan: (payload: {
    targets: EventStateScanTarget[];
    windows?: number[];
    outcome: EventOutcomeConfig;
    min_move_pct?: number;
    next_step_bars?: number;
    next_step_pct?: number;
  }) =>
    apiFetch<{ items: EventStateScanItem[] }>("/lab/event-study/state-scan", {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  listSnapshots: () => apiFetch<{ items: EventStateSnapshot[] }>("/lab/event-study/snapshots"),

  createSnapshot: (payload: {
    name: string;
    notes?: string;
    instrument_id?: string;
    version_id?: number;
    symbol_label: string;
    interval: string;
    report: EventStateReportResponse;
  }) =>
    apiFetch<EventStateSnapshot>("/lab/event-study/snapshots", {
      method: "POST",
      body: JSON.stringify(payload)
    }),

  deleteSnapshot: (id: number) =>
    apiFetch<{ status: string }>(`/lab/event-study/snapshots/${id}`, { method: "DELETE" })
};
