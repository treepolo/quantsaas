import { Fragment, useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  BookmarkPlus,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  Database,
  Layers,
  Pause,
  Play,
  RefreshCw,
  Search,
  Square,
  Trash2,
  XCircle
} from "lucide-react";
import {
  defaultResonanceSearchSpace,
  resonanceApi,
  type FloatRange,
  type IntRange,
  type ResonanceCandidateResult,
  type ResonanceExitRule,
  type ResonanceObjective,
  type ResonanceParams,
  type ResonanceSavedModel,
  type ResonanceSearchMethod,
  type ResonanceSearchRanges,
  type ResonanceSearchSpace,
  type ResonanceSearchTask,
  type ResonanceSlopeFilter,
  type ResonanceTraceMode,
  type ResonanceTradeMode,
  type SearchVerifyResult
} from "../../shared/services/resonance";
import type { MarketChartSource } from "../../shared/services/marketData";
import { MultiEngineSearchPanel } from "./MultiEngineSearchPanel";
import { Button } from "../../shared/ui/Button";
import { Card, CardDescription, CardHeader, CardTitle } from "../../shared/ui/Card";
import {
  CandidateAuditDetails,
  SearchAllObservationsPlot,
  SearchAuditBanner,
  SearchFormulaAndRejectPanel,
  SearchGridCoveragePanel,
  SearchTraceConsole
} from "./SearchTransparencyWidgets";

const inputClass =
  "min-h-9 w-full rounded-lg border border-white/10 bg-slate-950/75 px-3 text-sm text-slate-100 outline-none focus:border-teal-400/60";
const labelClass = "mb-1 block text-xs font-medium text-slate-400";

function fmtPct(v: number, signed = true) {
  if (!Number.isFinite(v)) return "-";
  return `${signed && v > 0 ? "+" : ""}${v.toFixed(2)}%`;
}

function fmtNum(v: number, digits = 2) {
  if (!Number.isFinite(v)) return "-";
  return v.toFixed(digits);
}

function parseIntList(raw: string): number[] {
  return raw
    .split(/[,\s]+/)
    .map((s) => Number(s.trim()))
    .filter((n) => Number.isFinite(n))
    .map((n) => Math.round(n));
}

function parseFloatList(raw: string): number[] {
  return raw
    .split(/[,\s]+/)
    .map((s) => Number(s.trim()))
    .filter((n) => Number.isFinite(n));
}

const objectiveLabels: Record<ResonanceObjective, string> = {
  calmar: "卡瑪比率 (Calmar)",
  win_rate_trades_dd: "勝率×筆數×低回撤綜合",
  total_return: "總報酬率",
  annualized_return: "年化報酬率",
  profit_factor: "盈虧比 (PF)",
  excess_return: "超額報酬 (vs B&H)",
  win_rate: "勝率"
};

const tradeModeLabels: Record<ResonanceTradeMode, string> = {
  combined: "左右合一",
  right_only: "純右側",
  left_only: "純左側",
  adaptive_swing: "波動自適應",
  dual_engine: "雙引擎正交融合(原版)",
  dual_engine_or: "OR融合雙引擎(滿載100%)",
  dual_engine_fast: "OR融合+EMA20快進(W1)",
  dual_engine_max_wave: "OR融合+EMA10+全IBS(W6)",
  dual_engine_v2: "雙引擎V2 (牛加熊空)",
  tri_core: "三核多空雙引擎",
  dual_engine_shield: "低回撤盾(實驗)",
  universal_shield: "普適波動熊盾",
  bear_swing: "熊市波段多空(B2)",
  bull_alpha: "多頭高頻超額",
  bear_sniper: "熊市崩盤狙擊",
  chop_harvester: "震盪箱型收割"
};

const VOL_ADAPTIVE_MODES = new Set<ResonanceTradeMode>([
  "adaptive_swing",
  "dual_engine",
  "dual_engine_or",
  "dual_engine_fast",
  "dual_engine_max_wave",
  "dual_engine_v2",
  "tri_core",
  "bull_alpha",
  "bear_sniper",
  "chop_harvester",
  "bear_swing",
  "universal_shield"
]);

function isVolAdaptiveMode(m: ResonanceTradeMode) {
  return VOL_ADAPTIVE_MODES.has(m);
}

const slopeFilterLabels: Record<ResonanceSlopeFilter, string> = {
  none: "不限",
  fast: "快線",
  mid: "中線",
  slow: "慢線",
  fast_slow: "快+慢"
};

const exitRuleLabels: Record<ResonanceExitRule, string> = {
  fast_mid: "快/中",
  fast_slow: "快/慢",
  mid_slow: "中/慢",
  close_slow: "破慢線"
};

function ChipToggleGroup({
  label,
  options,
  selectedText,
  onChangeText
}: {
  label: string;
  options: { value: number; text: string }[];
  selectedText: string;
  onChangeText: (next: string) => void;
}) {
  const selected = new Set(parseFloatList(selectedText));
  const toggle = (v: number) => {
    const next = new Set(selected);
    if (next.has(v)) {
      if (next.size <= 1) return; // keep at least one option selected
      next.delete(v);
    } else {
      next.add(v);
    }
    const sorted = Array.from(next).sort((a, b) => a - b);
    onChangeText(sorted.join(", "));
  };
  return (
    <div className="rounded-lg border border-white/[0.07] bg-slate-950/55 p-2.5">
      <div className="mb-1.5 text-[11px] font-medium text-slate-400">{label}</div>
      <div className="flex flex-wrap gap-1.5">
        {options.map((opt) => {
          const active = selected.has(opt.value);
          return (
            <button
              key={opt.value}
              type="button"
              onClick={() => toggle(opt.value)}
              className={`rounded-md px-2 py-1 text-[11px] font-medium transition ${
                active
                  ? "bg-teal-500/25 text-teal-200 ring-1 ring-teal-400/60"
                  : "bg-slate-900/80 text-slate-500 hover:text-slate-300"
              }`}
            >
              {opt.text}
            </button>
          );
        })}
      </div>
    </div>
  );
}

const DEFAULT_RANGES: Required<ResonanceSearchRanges> = {
  fast_ma: { min: 3, max: 20, step: 1 },
  mid_ma: { min: 8, max: 60, step: 1 },
  slow_ma: { min: 15, max: 200, step: 1 },
  left_min_score: { min: 1, max: 6, step: 1 },
  right_min_score: { min: 1, max: 6, step: 1 },
  left_cooldown_bars: { min: 1, max: 15, step: 1 },
  rsi_period: { min: 6, max: 24, step: 1 },
  rsi_oversold: { min: 20, max: 40, step: 1 },
  rsi_overbought: { min: 60, max: 80, step: 1 },
  macd_fast: { min: 5, max: 18, step: 1 },
  macd_slow: { min: 14, max: 40, step: 1 },
  macd_signal: { min: 4, max: 14, step: 1 },
  kdj_period: { min: 5, max: 18, step: 1 },
  kdj_low: { min: 10, max: 35, step: 1 },
  kdj_high: { min: 65, max: 90, step: 1 },
  boll_period: { min: 10, max: 35, step: 1 },
  boll_std_dev: { min: 1.5, max: 2.6, step: 0.1 },
  bias_threshold_pct: { min: 2, max: 10, step: 0.5 },
  divergence_lookback: { min: 8, max: 45, step: 1 },
  stop_loss_pct: { min: 5, max: 20, step: 1, allow_zero: false },
  trailing_stop_pct: { min: 5, max: 25, step: 1, allow_zero: false },
  atr_period: { min: 7, max: 28, step: 1 },
  atr_stop_mult: { min: 1.5, max: 5, step: 0.5, allow_zero: false },
  take_profit_pct: { min: 10, max: 80, step: 5, allow_zero: false },
  slope_lookback: { min: 1, max: 10, step: 1 },
  exit_confirm_bars: { min: 1, max: 3, step: 1 },
  ibs_threshold: { min: 0.2, max: 0.35, step: 0.05 },
  vol_period: { min: 5, max: 20, step: 5 },
  calm_vol_cap_pct: { min: 16, max: 26, step: 2 },
  bear_rebound_rsi2: { min: 3, max: 8, step: 1, allow_zero: true }
};

function IntRangeField({
  label,
  value,
  disabled = false,
  onChange
}: {
  label: string;
  value: IntRange;
  disabled?: boolean;
  onChange: (next: IntRange) => void;
}) {
  return (
    <div className={`rounded-lg border border-white/[0.07] bg-slate-950/55 p-2 transition ${disabled ? "opacity-45" : ""}`}>
      <div className="mb-1 text-[11px] font-medium text-slate-400">{label}</div>
      <div className="flex items-center gap-1.5">
        <input
          type="number"
          disabled={disabled}
          className="h-7 w-full rounded border border-white/10 bg-slate-900/90 px-2 text-xs text-slate-100 outline-none focus:border-teal-400/60 disabled:cursor-not-allowed"
          value={value.min}
          onChange={(e) => onChange({ ...value, min: Number(e.target.value) || 0 })}
        />
        <span className="text-[11px] text-slate-500">～</span>
        <input
          type="number"
          disabled={disabled}
          className="h-7 w-full rounded border border-white/10 bg-slate-900/90 px-2 text-xs text-slate-100 outline-none focus:border-teal-400/60 disabled:cursor-not-allowed"
          value={value.max}
          onChange={(e) => onChange({ ...value, max: Number(e.target.value) || 0 })}
        />
      </div>
    </div>
  );
}

function FloatRangeField({
  label,
  value,
  step = 1,
  disabled = false,
  enabled,
  onToggleEnabled,
  onChange
}: {
  label: string;
  value: FloatRange;
  step?: number;
  disabled?: boolean;
  enabled?: boolean;
  onToggleEnabled?: (next: boolean) => void;
  onChange: (next: FloatRange) => void;
}) {
  const isDisabled = disabled || enabled === false;
  return (
    <div className={`rounded-lg border border-white/[0.07] bg-slate-950/55 p-2 transition ${isDisabled ? "opacity-50" : ""}`}>
      <div className="mb-1 flex items-center justify-between gap-1 text-[11px] font-medium text-slate-400">
        <span>{label}</span>
        {onToggleEnabled !== undefined && enabled !== undefined && (
          <button
            type="button"
            onClick={() => onToggleEnabled(!enabled)}
            className={`rounded px-1.5 py-0.5 text-[10px] font-semibold transition ${
              enabled
                ? "bg-teal-500/25 text-teal-200 ring-1 ring-teal-400/60"
                : "bg-slate-800 text-slate-400 ring-1 ring-white/10 hover:text-slate-200"
            }`}
          >
            {enabled ? "開啟" : "關閉"}
          </button>
        )}
      </div>
      <div className="flex items-center gap-1.5">
        <input
          type="number"
          step={step}
          disabled={isDisabled}
          className="h-7 w-full rounded border border-white/10 bg-slate-900/90 px-2 text-xs text-slate-100 outline-none focus:border-teal-400/60 disabled:cursor-not-allowed"
          value={value.min}
          onChange={(e) => onChange({ ...value, min: Number(e.target.value) || 0 })}
        />
        <span className="text-[11px] text-slate-500">～</span>
        <input
          type="number"
          step={step}
          disabled={isDisabled}
          className="h-7 w-full rounded border border-white/10 bg-slate-900/90 px-2 text-xs text-slate-100 outline-none focus:border-teal-400/60 disabled:cursor-not-allowed"
          value={value.max}
          onChange={(e) => onChange({ ...value, max: Number(e.target.value) || 0 })}
        />
      </div>
    </div>
  );
}

function rangeFromArrInt(arr: number[] | undefined, fallback: IntRange): IntRange {
  if (!arr || !arr.length) return fallback;
  return { min: Math.min(...arr), max: Math.max(...arr), step: fallback.step };
}

function rangeFromArrFloat(arr: number[] | undefined, fallback: FloatRange): FloatRange {
  if (!arr || !arr.length) return fallback;
  const allowZero = arr.includes(0);
  const nonZero = arr.filter((v) => v > 0);
  if (!nonZero.length) return { min: 0, max: 0, step: fallback.step, allow_zero: true };
  return { min: Math.min(...nonZero), max: Math.max(...nonZero), step: fallback.step, allow_zero: allowZero };
}

const SEARCH_STORAGE_KEY = "quantsaas:resonance-search-settings:v1";

function loadSavedSearchSettings(): Record<string, any> | null {
  try {
    const raw = window.localStorage.getItem(SEARCH_STORAGE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw);
    return parsed && typeof parsed === "object" ? parsed : null;
  } catch {
    return null;
  }
}

const LANDSCAPE_AXES: { key: keyof ResonanceParams; label: string }[] = [
  { key: "fast_ma", label: "快線 EMA" },
  { key: "mid_ma", label: "中線 EMA" },
  { key: "slow_ma", label: "慢線 EMA" },
  { key: "rsi_period", label: "RSI 週期" },
  { key: "macd_fast", label: "MACD 快線" },
  { key: "macd_slow", label: "MACD 慢線" },
  { key: "boll_period", label: "BOLL 週期" },
  { key: "left_min_score", label: "左側門檻" },
  { key: "right_min_score", label: "右側門檻" },
  { key: "bias_threshold_pct", label: "乖離門檻%" }
];

function ResonanceLandscape2D({
  candidates,
  onSelect
}: {
  candidates: ResonanceCandidateResult[];
  onSelect: (cand: ResonanceCandidateResult) => void;
}) {
  const [axisX, setAxisX] = useState<keyof ResonanceParams>("fast_ma");
  const [axisY, setAxisY] = useState<keyof ResonanceParams>("mid_ma");
  const [metric, setMetric] = useState<"calmar" | "return" | "dd">("calmar");
  const [hovered, setHovered] = useState<ResonanceCandidateResult | null>(null);

  if (candidates.length < 2) return null;

  const getVal = (c: ResonanceCandidateResult, k: keyof ResonanceParams) => Number(c.params[k] ?? 0);
  const getMetric = (c: ResonanceCandidateResult) =>
    metric === "calmar" ? c.train.calmar_ratio : metric === "return" ? c.train.total_return_pct : -Math.abs(c.train.max_drawdown_pct);

  const xs = candidates.map((c) => getVal(c, axisX));
  const ys = candidates.map((c) => getVal(c, axisY));
  const ms = candidates.map(getMetric);
  const minX = Math.min(...xs),
    maxX = Math.max(...xs);
  const minY = Math.min(...ys),
    maxY = Math.max(...ys);
  const minM = Math.min(...ms),
    maxM = Math.max(...ms);

  const W = 720,
    H = 240,
    padL = 52,
    padR = 24,
    padT = 18,
    padB = 34;
  const xAt = (v: number) => padL + ((v - minX) / Math.max(1e-9, maxX - minX)) * (W - padL - padR);
  const yAt = (v: number) => padT + ((maxY - v) / Math.max(1e-9, maxY - minY)) * (H - padT - padB);

  return (
    <div className="rounded-xl border border-white/10 bg-slate-950/55 p-3">
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2 text-xs">
        <div className="font-semibold text-slate-200">2D 參數穩健地形圖（檢視高原 vs 孤立尖峰，點擊圓點檢視回測）</div>
        <div className="flex flex-wrap items-center gap-2">
          <select
            className="h-7 rounded border border-white/10 bg-slate-900 px-2 text-xs text-slate-200"
            value={String(axisX)}
            onChange={(e) => setAxisX(e.target.value as keyof ResonanceParams)}
          >
            {LANDSCAPE_AXES.map((a) => (
              <option key={String(a.key)} value={String(a.key)}>
                X: {a.label}
              </option>
            ))}
          </select>
          <select
            className="h-7 rounded border border-white/10 bg-slate-900 px-2 text-xs text-slate-200"
            value={String(axisY)}
            onChange={(e) => setAxisY(e.target.value as keyof ResonanceParams)}
          >
            {LANDSCAPE_AXES.map((a) => (
              <option key={String(a.key)} value={String(a.key)}>
                Y: {a.label}
              </option>
            ))}
          </select>
          <select
            className="h-7 rounded border border-white/10 bg-slate-900 px-2 text-xs text-slate-200"
            value={metric}
            onChange={(e) => setMetric(e.target.value as "calmar" | "return" | "dd")}
          >
            <option value="calmar">色階：Calmar</option>
            <option value="return">色階：訓練報酬%</option>
            <option value="dd">色階：低回撤</option>
          </select>
        </div>
      </div>

      {hovered && (
        <div className="mb-2 rounded-lg border border-white/10 bg-slate-900/90 px-2.5 py-1 text-[11px] text-slate-200">
          #{hovered.rank} {hovered.qualified ? "達標" : "未達標"} ・ EMA {hovered.params.fast_ma}/{hovered.params.mid_ma}/
          {hovered.params.slow_ma} ・ Calmar {fmtNum(hovered.train.calmar_ratio)} ・ 報酬 {fmtPct(hovered.train.total_return_pct)} ・ 回撤{" "}
          {fmtPct(hovered.train.max_drawdown_pct, false)} ・ 筆數 {hovered.train.trade_count}
        </div>
      )}

      <svg viewBox={`0 0 ${W} ${H}`} className="h-[220px] w-full rounded-lg border border-white/5 bg-[#060c19]">
        {[0, 0.5, 1].map((t, i) => {
          const gy = padT + t * (H - padT - padB);
          const val = maxY - t * (maxY - minY);
          return (
            <g key={i}>
              <line x1={padL} y1={gy} x2={W - padR} y2={gy} stroke="rgba(148,163,184,0.12)" strokeDasharray="3 3" />
              <text x={padL - 6} y={gy + 3} textAnchor="end" fill="#64748b" fontSize="10">
                {val.toFixed(val % 1 === 0 ? 0 : 1)}
              </text>
            </g>
          );
        })}
        {[0, 0.5, 1].map((t, i) => {
          const gx = padL + t * (W - padL - padR);
          const val = minX + t * (maxX - minX);
          return (
            <text key={i} x={gx} y={H - 10} textAnchor="middle" fill="#64748b" fontSize="10">
              {val.toFixed(val % 1 === 0 ? 0 : 1)}
            </text>
          );
        })}
        {candidates.map((c) => {
          const cx = xAt(getVal(c, axisX));
          const cy = yAt(getVal(c, axisY));
          const ratio = maxM === minM ? 0.6 : (getMetric(c) - minM) / (maxM - minM);
          const fill = c.qualified
            ? `rgba(45, 212, 191, ${(0.28 + 0.72 * ratio).toFixed(2)})`
            : `rgba(251, 113, 133, ${(0.22 + 0.5 * (1 - ratio)).toFixed(2)})`;
          const radius = Math.max(4, Math.min(9, 3.5 + Math.log1p(c.train.trade_count)));
          return (
            <circle
              key={c.rank}
              cx={cx}
              cy={cy}
              r={radius}
              fill={fill}
              stroke={hovered?.rank === c.rank ? "#f8fafc" : "#020617"}
              strokeWidth={hovered?.rank === c.rank ? 1.8 : 1}
              className="cursor-pointer"
              onMouseEnter={() => setHovered(c)}
              onMouseLeave={() => setHovered(null)}
              onClick={() => onSelect(c)}
            />
          );
        })}
      </svg>
    </div>
  );
}

export function ResonanceSearchPanel({
  selectedSource,
  availableSources = [],
  baseParams,
  startTimeMs,
  endTimeMs,
  defaultAssetTarget,
  defaultCutoffDate,
  defaultRoles,
  onInspectBacktest,
  onAddCompare
}: {
  selectedSource: MarketChartSource | null;
  availableSources?: MarketChartSource[];
  baseParams: ResonanceParams;
  startTimeMs?: number;
  endTimeMs?: number;
  defaultAssetTarget?: "stock" | "futures";
  defaultCutoffDate?: string;
  defaultRoles?: Array<"terminal" | "ingredient">;
  onInspectBacktest: (
    params: ResonanceParams,
    source?: { instrument_id: string; version_id: number; interval: string },
    multiEngine?: { spec_type?: string; multi_engine_spec?: import("../../shared/services/resonance").MultiEngineSpec }
  ) => void;
  onAddCompare?: (label: string, params: ResonanceParams) => void;
}) {
  const queryClient = useQueryClient();
  const [extraTargetKeys, setExtraTargetKeys] = useState<string[]>([]);
  const sourceKeyOf = (s: MarketChartSource) => `${s.instrument.id}|${s.version_id || 0}|${s.interval || "1d"}`;
  const dailySources = useMemo(
    () => availableSources.filter((s) => (s.interval || "1d") === "1d"),
    [availableSources]
  );
  const toggleExtraTarget = (key: string) => {
    setExtraTargetKeys((prev) => (prev.includes(key) ? prev.filter((k) => k !== key) : [...prev, key]));
  };
  const applyCrossMarketBundle = (symbols: string[]) => {
    const primaryKey = selectedSource ? sourceKeyOf(selectedSource) : "";
    const matched = dailySources
      .filter((s) => {
        const sym = (s.instrument.symbol || "").toUpperCase();
        const name = (s.instrument.display_name || "").toUpperCase();
        return symbols.some((t) => sym.includes(t) || name.includes(t));
      })
      .map(sourceKeyOf)
      .filter((k) => k !== primaryKey);
    setExtraTargetKeys(matched);
    setNotice(
      matched.length > 0
        ? `已選取 ${matched.length + (primaryKey ? 1 : 0)} 個市場聯合尋優（採 55% 平均 + 45% 最弱市場防過擬合評分）`
        : "目前資料庫尚未找到對應的額外日線市場"
    );
  };
  const saved = useMemo(() => loadSavedSearchSettings(), []);

  const [taskName, setTaskName] = useState("");
  const [method, setMethod] = useState<ResonanceSearchMethod>(saved?.method ?? "ga");
  const [maxSamples, setMaxSamples] = useState<number>(saved?.maxSamples ?? 1000);
  const [continueSamples, setContinueSamples] = useState<number>(saved?.continueSamples ?? 1000);
  const [splitMode, setSplitMode] = useState<"cutoff" | "ratio" | "full">(
    defaultCutoffDate ? "cutoff" : saved?.splitMode ?? "cutoff"
  );
  const [searchArch, setSearchArch] = useState<"multi_engine" | "legacy">("multi_engine");
  const [cutoffDate, setCutoffDate] = useState<string>(defaultCutoffDate ?? saved?.cutoffDate ?? "2015-12-31");
  const [trainRatio, setTrainRatio] = useState<number>(saved?.trainRatio ?? 0.7);
  const [seed, setSeed] = useState<number>(saved?.seed ?? 20260401);
  const [traceMode, setTraceMode] = useState<ResonanceTraceMode>(saved?.traceMode ?? "summary");
  const [minTrades, setMinTrades] = useState<number>(saved?.minTrades ?? 8);
  const [maxDDLimitPct, setMaxDDLimitPct] = useState<number>(saved?.maxDDLimitPct ?? 30);
  const [longLeverage, setLongLeverage] = useState<number>(saved?.longLeverage ?? 1);
  const [shortLeverage, setShortLeverage] = useState<number>(saved?.shortLeverage ?? 1);
  const [objective, setObjective] = useState<ResonanceObjective>(saved?.objective ?? "calmar");
  const [showSpace, setShowSpace] = useState(false);
  const [showUnqualified, setShowUnqualified] = useState(false);

  // Search space editors: continuous min~max ranges for all indicator & risk params + chip toggles for weights
  const [tradeModes, setTradeModes] = useState<ResonanceTradeMode[]>(
    saved?.tradeModes?.length ? saved.tradeModes : ["combined", "right_only", "left_only"]
  );
  const [allowShorts, setAllowShorts] = useState<boolean[]>(
    saved?.allowShorts?.length ? saved.allowShorts : [false]
  );
  const [regimeFilters, setRegimeFilters] = useState<boolean[]>(
    saved?.regimeFilters?.length ? saved.regimeFilters : [true]
  );
  const [slopeFilters, setSlopeFilters] = useState<ResonanceSlopeFilter[]>(
    saved?.slopeFilters?.length ? saved.slopeFilters : ["none", "fast", "mid", "slow", "fast_slow"]
  );
  const [longExitRules, setLongExitRules] = useState<ResonanceExitRule[]>(
    saved?.longExitRules?.length ? saved.longExitRules : ["fast_mid", "fast_slow", "mid_slow", "close_slow"]
  );
  const [shortCoverRules, setShortCoverRules] = useState<ResonanceExitRule[]>(
    saved?.shortCoverRules?.length ? saved.shortCoverRules : ["fast_mid", "fast_slow", "mid_slow", "close_slow"]
  );
  const [ranges, setRanges] = useState<Required<ResonanceSearchRanges>>(
    saved?.ranges ? { ...DEFAULT_RANGES, ...saved.ranges } : { ...DEFAULT_RANGES }
  );
  const [enableStopLoss, setEnableStopLoss] = useState<boolean>(saved?.enableStopLoss ?? false);
  const [enableTrailingStop, setEnableTrailingStop] = useState<boolean>(saved?.enableTrailingStop ?? false);
  const [enableATRStop, setEnableATRStop] = useState<boolean>(saved?.enableATRStop ?? false);
  const [enableTakeProfit, setEnableTakeProfit] = useState<boolean>(saved?.enableTakeProfit ?? false);
  const [weightMAText, setWeightMAText] = useState<string>(saved?.weightMAText ?? "0, 1, 2");
  const [weightRSIText, setWeightRSIText] = useState<string>(saved?.weightRSIText ?? "0, 1, 2");
  const [weightMACDText, setWeightMACDText] = useState<string>(saved?.weightMACDText ?? "0, 1, 2");
  const [weightKDJText, setWeightKDJText] = useState<string>(saved?.weightKDJText ?? "0, 1, 2");
  const [weightBOLLText, setWeightBOLLText] = useState<string>(saved?.weightBOLLText ?? "0, 1, 2");
  const [weightDivText, setWeightDivText] = useState<string>(saved?.weightDivText ?? "0, 1, 2");

  // Auto-save last search settings to localStorage
  useEffect(() => {
    try {
      window.localStorage.setItem(
        SEARCH_STORAGE_KEY,
        JSON.stringify({
          method,
          maxSamples,
          continueSamples,
          splitMode,
          cutoffDate,
          trainRatio,
          seed,
          traceMode,
          minTrades,
          maxDDLimitPct,
          longLeverage,
          shortLeverage,
          objective,
          tradeModes,
          allowShorts,
          regimeFilters,
          slopeFilters,
          longExitRules,
          shortCoverRules,
          ranges,
          enableStopLoss,
          enableTrailingStop,
          enableATRStop,
          enableTakeProfit,
          weightMAText,
          weightRSIText,
          weightMACDText,
          weightKDJText,
          weightBOLLText,
          weightDivText
        })
      );
    } catch {
      // ignore storage quota errors
    }
  }, [
    method,
    maxSamples,
    continueSamples,
    splitMode,
    cutoffDate,
    trainRatio,
    seed,
    traceMode,
    minTrades,
    maxDDLimitPct,
    longLeverage,
    shortLeverage,
    objective,
    tradeModes,
    allowShorts,
    regimeFilters,
    slopeFilters,
    longExitRules,
    shortCoverRules,
    ranges,
    enableStopLoss,
    enableTrailingStop,
    enableATRStop,
    enableTakeProfit,
    weightMAText,
    weightRSIText,
    weightMACDText,
    weightKDJText,
    weightBOLLText,
    weightDivText
  ]);

  const updateRange = <K extends keyof Required<ResonanceSearchRanges>>(
    key: K,
    next: Required<ResonanceSearchRanges>[K]
  ) => {
    setRanges((prev) => ({ ...prev, [key]: next }));
  };

  const [selectedTaskId, setSelectedTaskId] = useState<number | null>(null);
  const [savingCandidateRank, setSavingCandidateRank] = useState<number | null>(null);
  const [expandedRank, setExpandedRank] = useState<number | null>(null);
  const [verifyResults, setVerifyResults] = useState<Record<number, SearchVerifyResult>>({});
  const [verifyingRank, setVerifyingRank] = useState<number | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  useEffect(() => {
    setExpandedRank(null);
    setVerifyResults({});
    setVerifyingRank(null);
  }, [selectedTaskId]);

  const tasksQuery = useQuery({
    queryKey: ["resonance-search-tasks"],
    queryFn: () => resonanceApi.listSearchTasks(30),
    refetchInterval: (query) => {
      const items = query.state.data?.items ?? [];
      const hasRunning = items.some((t) => t.status === "running" || t.status === "queued");
      return hasRunning ? 600 : false;
    }
  });

  const tasks = tasksQuery.data?.items ?? [];

  useEffect(() => {
    if (!selectedTaskId && tasks.length > 0) {
      setSelectedTaskId(tasks[0].id);
    }
  }, [selectedTaskId, tasks]);

  const selectedTaskSummary = useMemo(
    () => tasks.find((t) => t.id === selectedTaskId) ?? null,
    [tasks, selectedTaskId]
  );

  const taskDetailQuery = useQuery({
    queryKey: ["resonance-search-task", selectedTaskId],
    queryFn: () => resonanceApi.getSearchTask(selectedTaskId!),
    enabled: selectedTaskId !== null,
    refetchInterval: (query) => {
      const st = query.state.data?.status;
      return st === "running" || st === "queued" ? 600 : false;
    }
  });

  const activeTask: ResonanceSearchTask | null = taskDetailQuery.data ?? selectedTaskSummary;

  const startMutation = useMutation({
    mutationFn: () => {
      if (!selectedSource) throw new Error("請先選擇行情標的");
      const effectiveRanges: ResonanceSearchRanges = {
        ...ranges,
        stop_loss_pct: enableStopLoss
          ? { ...ranges.stop_loss_pct, allow_zero: false }
          : { min: 0, max: 0, step: 1, allow_zero: false },
        trailing_stop_pct: enableTrailingStop
          ? { ...ranges.trailing_stop_pct, allow_zero: false }
          : { min: 0, max: 0, step: 1, allow_zero: false },
        atr_stop_mult: enableATRStop
          ? { ...ranges.atr_stop_mult, allow_zero: false }
          : { min: 0, max: 0, step: 0.5, allow_zero: false },
        take_profit_pct: enableTakeProfit
          ? { ...ranges.take_profit_pct, allow_zero: false }
          : { min: 0, max: 0, step: 5, allow_zero: false }
      };
      const space: ResonanceSearchSpace = {
        ...defaultResonanceSearchSpace,
        ranges: effectiveRanges,
        trade_modes: tradeModes.length ? tradeModes : ["combined"],
        allow_shorts: allowShorts.length ? allowShorts : [false],
        regime_filters: regimeFilters.length ? regimeFilters : [true],
        slope_filters: slopeFilters.length ? slopeFilters : ["none"],
        long_exit_rules: longExitRules.length ? longExitRules : ["fast_mid"],
        short_cover_rules: shortCoverRules.length ? shortCoverRules : ["fast_mid"],
        weight_mas: parseIntList(weightMAText),
        weight_rsis: parseIntList(weightRSIText),
        weight_macds: parseIntList(weightMACDText),
        weight_kdjs: parseIntList(weightKDJText),
        weight_bolls: parseIntList(weightBOLLText),
        weight_divergences: parseIntList(weightDivText)
      };
      const extraTargets = dailySources
        .filter((s) => extraTargetKeys.includes(sourceKeyOf(s)) && sourceKeyOf(s) !== sourceKeyOf(selectedSource))
        .map((s) => ({
          instrument_id: s.version_id ? "" : s.instrument.id,
          version_id: s.version_id || 0,
          symbol_label: s.instrument.symbol || s.instrument.display_name || s.instrument.id,
          interval: s.interval || "1d"
        }));
      const parsedCutoffMs =
        splitMode === "cutoff" && cutoffDate ? Date.parse(`${cutoffDate}T23:59:59Z`) || 0 : 0;
      const effectiveTrainRatio = splitMode === "ratio" ? trainRatio : 0;
      return resonanceApi.startSearchTask({
        name: taskName.trim() || undefined,
        instrument_id: selectedSource.version_id ? undefined : selectedSource.instrument.id,
        version_id: selectedSource.version_id || undefined,
        symbol_label: selectedSource.instrument.display_name || selectedSource.instrument.symbol,
        interval: selectedSource.interval || "1d",
        start_time_ms: startTimeMs,
        end_time_ms: endTimeMs,
        search: {
          base_params: {
            ...baseParams,
            long_leverage: longLeverage,
            short_leverage: shortLeverage
          },
          space,
          extra_targets: extraTargets.length > 0 ? extraTargets : undefined,
          method,
          max_samples: maxSamples,
          seed: seed > 0 ? seed : Date.now() % 100000000,
          train_ratio: effectiveTrainRatio,
          train_cutoff_ms: parsedCutoffMs > 0 ? parsedCutoffMs : undefined,
          trace_mode: traceMode,
          min_trades: minTrades,
          max_drawdown_limit_pct: maxDDLimitPct,
          objective,
          top_k: 50
        }
      });
    },
    onSuccess: (created) => {
      setSelectedTaskId(created.id);
      setTaskName("");
      setNotice(`已建立並啟動搜尋任務 #${created.id}（共 ${created.total_candidates} 組參數）`);
      queryClient.invalidateQueries({ queryKey: ["resonance-search-tasks"] });
    }
  });

  const pauseMutation = useMutation({
    mutationFn: (id: number) => resonanceApi.pauseSearchTask(id),
    onSuccess: () => {
      setNotice("已暫停任務，隨時可點「繼續運算」接續剩餘代數");
      queryClient.invalidateQueries({ queryKey: ["resonance-search-tasks"] });
      if (selectedTaskId) {
        queryClient.invalidateQueries({ queryKey: ["resonance-search-task", selectedTaskId] });
      }
    }
  });

  const resumeMutation = useMutation({
    mutationFn: (id: number) => resonanceApi.resumeSearchTask(id),
    onSuccess: (updated) => {
      setNotice(`已從斷點恢復任務 #${updated.id}（第 ${updated.generation} 代）`);
      queryClient.invalidateQueries({ queryKey: ["resonance-search-tasks"] });
      queryClient.invalidateQueries({ queryKey: ["resonance-search-task", updated.id] });
    }
  });

  const cancelMutation = useMutation({
    mutationFn: (id: number) => resonanceApi.cancelSearchTask(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["resonance-search-tasks"] });
      if (selectedTaskId) {
        queryClient.invalidateQueries({ queryKey: ["resonance-search-task", selectedTaskId] });
      }
    }
  });

  const continueMutation = useMutation({
    mutationFn: ({ id, mode }: { id: number; mode: "refine" | "expand" }) =>
      resonanceApi.continueSearchTask(id, { mode, extra_samples: Math.max(50, continueSamples || 400) }),
    onSuccess: (updated, vars) => {
      setNotice(
        `已接續任務 #${updated.id}（第 ${updated.generation} 輪・${
          vars.mode === "refine" ? "精英鄰域精細搜尋" : "同設定擴大探索"
        }，累計總組數 ${updated.total_candidates}）`
      );
      queryClient.invalidateQueries({ queryKey: ["resonance-search-tasks"] });
      queryClient.invalidateQueries({ queryKey: ["resonance-search-task", updated.id] });
    }
  });

  const applyTaskSpecToForm = (task: ResonanceSearchTask) => {
    setObjective(task.objective);
    setMethod(task.method);
    if (task.search_spec?.train_cutoff_ms && task.search_spec.train_cutoff_ms > 0) {
      setSplitMode("cutoff");
      setCutoffDate(new Date(task.search_spec.train_cutoff_ms).toISOString().slice(0, 10));
    } else if (task.train_ratio > 0) {
      setSplitMode("ratio");
      setTrainRatio(task.train_ratio);
    } else {
      setSplitMode("full");
    }
    if (task.search_spec?.seed) {
      setSeed(task.search_spec.seed);
    }
    if (task.trace_mode) {
      setTraceMode(task.trace_mode);
    }
    setMinTrades(task.min_trades);
    const spec = task.search_spec;
    if (spec) {
      setMaxSamples(spec.max_samples || 400);
      setMaxDDLimitPct(spec.max_drawdown_limit_pct ?? 0);
      setLongLeverage(spec.base_params?.long_leverage || 1);
      setShortLeverage(spec.base_params?.short_leverage || 1);
      const sp = spec.space;
      if (sp) {
        if (sp.trade_modes?.length) setTradeModes(sp.trade_modes);
        if (sp.allow_shorts?.length) setAllowShorts(sp.allow_shorts);
        if (sp.slope_filters?.length) setSlopeFilters(sp.slope_filters);
        if (sp.long_exit_rules?.length) setLongExitRules(sp.long_exit_rules);
        if (sp.short_cover_rules?.length) setShortCoverRules(sp.short_cover_rules);
        if (sp.weight_mas?.length) setWeightMAText(sp.weight_mas.join(", "));
        if (sp.weight_rsis?.length) setWeightRSIText(sp.weight_rsis.join(", "));
        if (sp.weight_macds?.length) setWeightMACDText(sp.weight_macds.join(", "));
        if (sp.weight_kdjs?.length) setWeightKDJText(sp.weight_kdjs.join(", "));
        if (sp.weight_bolls?.length) setWeightBOLLText(sp.weight_bolls.join(", "));
        if (sp.weight_divergences?.length) setWeightDivText(sp.weight_divergences.join(", "));
        if (sp.ranges) {
          const merged = { ...DEFAULT_RANGES, ...sp.ranges };
          setEnableStopLoss((merged.stop_loss_pct.max ?? 0) > 0);
          setEnableTrailingStop((merged.trailing_stop_pct.max ?? 0) > 0);
          setEnableATRStop((merged.atr_stop_mult.max ?? 0) > 0);
          setEnableTakeProfit((merged.take_profit_pct.max ?? 0) > 0);
          setRanges({
            ...merged,
            stop_loss_pct: (merged.stop_loss_pct.max ?? 0) > 0 ? merged.stop_loss_pct : DEFAULT_RANGES.stop_loss_pct,
            trailing_stop_pct:
              (merged.trailing_stop_pct.max ?? 0) > 0 ? merged.trailing_stop_pct : DEFAULT_RANGES.trailing_stop_pct,
            atr_stop_mult: (merged.atr_stop_mult.max ?? 0) > 0 ? merged.atr_stop_mult : DEFAULT_RANGES.atr_stop_mult,
            take_profit_pct:
              (merged.take_profit_pct.max ?? 0) > 0 ? merged.take_profit_pct : DEFAULT_RANGES.take_profit_pct
          });
        } else {
          setRanges({
            ...DEFAULT_RANGES,
            fast_ma: rangeFromArrInt(sp.fast_mas, DEFAULT_RANGES.fast_ma),
            mid_ma: rangeFromArrInt(sp.mid_mas, DEFAULT_RANGES.mid_ma),
            slow_ma: rangeFromArrInt(sp.slow_mas, DEFAULT_RANGES.slow_ma),
            left_min_score: rangeFromArrInt(sp.left_min_scores, DEFAULT_RANGES.left_min_score),
            right_min_score: rangeFromArrInt(sp.right_min_scores, DEFAULT_RANGES.right_min_score),
            left_cooldown_bars: rangeFromArrInt(sp.left_cooldown_bars, DEFAULT_RANGES.left_cooldown_bars),
            rsi_period: rangeFromArrInt(sp.rsi_periods, DEFAULT_RANGES.rsi_period),
            rsi_oversold: rangeFromArrFloat(sp.rsi_oversolds, DEFAULT_RANGES.rsi_oversold),
            rsi_overbought: rangeFromArrFloat(sp.rsi_overboughts, DEFAULT_RANGES.rsi_overbought),
            macd_fast: rangeFromArrInt(sp.macd_fasts, DEFAULT_RANGES.macd_fast),
            macd_slow: rangeFromArrInt(sp.macd_slows, DEFAULT_RANGES.macd_slow),
            macd_signal: rangeFromArrInt(sp.macd_signals, DEFAULT_RANGES.macd_signal),
            kdj_period: rangeFromArrInt(sp.kdj_periods, DEFAULT_RANGES.kdj_period),
            kdj_low: rangeFromArrFloat(sp.kdj_lows, DEFAULT_RANGES.kdj_low),
            kdj_high: rangeFromArrFloat(sp.kdj_highs, DEFAULT_RANGES.kdj_high),
            boll_period: rangeFromArrInt(sp.boll_periods, DEFAULT_RANGES.boll_period),
            boll_std_dev: rangeFromArrFloat(sp.boll_std_devs, DEFAULT_RANGES.boll_std_dev),
            bias_threshold_pct: rangeFromArrFloat(sp.bias_threshold_pcts, DEFAULT_RANGES.bias_threshold_pct),
            divergence_lookback: rangeFromArrInt(sp.divergence_lookbacks, DEFAULT_RANGES.divergence_lookback),
            stop_loss_pct: rangeFromArrFloat(sp.stop_loss_pcts, DEFAULT_RANGES.stop_loss_pct),
            trailing_stop_pct: rangeFromArrFloat(sp.trailing_stop_pcts, DEFAULT_RANGES.trailing_stop_pct),
            atr_period: rangeFromArrInt(sp.atr_periods, DEFAULT_RANGES.atr_period),
            atr_stop_mult: rangeFromArrFloat(sp.atr_stop_mults, DEFAULT_RANGES.atr_stop_mult),
            take_profit_pct: rangeFromArrFloat(sp.take_profit_pcts, DEFAULT_RANGES.take_profit_pct)
          });
        }
      }
    }
    setShowSpace(true);
    setNotice(`已將任務 #${task.id} 的完整設定載入至上方搜尋設定頁`);
  };

  const deleteMutation = useMutation({
    mutationFn: (id: number) => resonanceApi.deleteSearchTask(id),
    onSuccess: (_, deletedId) => {
      if (selectedTaskId === deletedId) setSelectedTaskId(null);
      queryClient.invalidateQueries({ queryKey: ["resonance-search-tasks"] });
    }
  });

  const saveModelMutation = useMutation({
    mutationFn: (cand: ResonanceCandidateResult) => {
      if (!activeTask) throw new Error("無有效任務");
      setSavingCandidateRank(cand.rank);
      return resonanceApi.createModel({
        name: `${activeTask.symbol_label} #${cand.rank} (${tradeModeLabels[cand.params.trade_mode]})`,
        notes: `來源任務 #${activeTask.id}・Calmar ${fmtNum(cand.train.calmar_ratio)}・樣本內報酬 ${fmtPct(cand.train.total_return_pct)}${
          cand.test ? `・樣本外報酬 ${fmtPct(cand.test.total_return_pct)}` : ""
        }`,
        tags: `${cand.params.trade_mode},${cand.params.allow_short ? "多空" : "純多"}`,
        source_task_id: activeTask.id,
        source_method: activeTask.method,
        ...(defaultAssetTarget ? { asset_target: defaultAssetTarget } : {}),
        ...(defaultRoles?.length ? { roles: defaultRoles } : {}),
        instrument_id: activeTask.instrument_id,
        version_id: activeTask.version_id,
        symbol_label: activeTask.symbol_label,
        interval: activeTask.interval,
        params: cand.params,
        summary: cand.full,
        markets: cand.markets
      });
    },
    onSuccess: (saved) => {
      setSavingCandidateRank(null);
      setNotice(`已保存到共鳴模型庫：「${saved.name}」`);
      queryClient.invalidateQueries({ queryKey: ["resonance-saved-models"] });
    },
    onError: () => {
      setSavingCandidateRank(null);
    }
  });

  const traceModeMutation = useMutation({
    mutationFn: ({ id, mode }: { id: number; mode: ResonanceTraceMode }) =>
      resonanceApi.setSearchTaskTraceMode(id, mode),
    onSuccess: (_, vars) => {
      queryClient.invalidateQueries({ queryKey: ["resonance-search-task", vars.id] });
      queryClient.invalidateQueries({ queryKey: ["resonance-search-tasks"] });
    }
  });

  const verifyMutation = useMutation({
    mutationFn: async ({ id, rank, params }: { id: number; rank: number; params: ResonanceParams }) => {
      setVerifyingRank(rank);
      return resonanceApi.verifySearchCandidate(id, { rank, params });
    },
    onSuccess: (res, vars) => {
      setVerifyingRank(null);
      setVerifyResults((prev) => ({ ...prev, [vars.rank]: res }));
    },
    onError: (err) => {
      setVerifyingRank(null);
      setNotice(`獨立重算驗證失敗：${(err as Error).message}`);
    }
  });

  const toggleTradeMode = (m: ResonanceTradeMode) => {
    setTradeModes((prev) => (prev.includes(m) ? prev.filter((x) => x !== m) : [...prev, m]));
  };

  const toggleAllowShort = (v: boolean) => {
    setAllowShorts((prev) => (prev.includes(v) ? prev.filter((x) => x !== v) : [...prev, v]));
  };

  const applyPreset = (
    preset: "adaptive_swing" | "full" | "fast_swing" | "swing" | "trend_verified" | "pure_indicator" | "lev3x"
  ) => {
    if (preset === "adaptive_swing") {
      setTradeModes(["adaptive_swing"]);
      setAllowShorts([false]);
      setRegimeFilters([true]);
      setLongLeverage(1);
      setShortLeverage(1);
      setObjective("calmar");
      setMinTrades(40);
      setMaxDDLimitPct(0);
      setRanges({
        ...DEFAULT_RANGES,
        fast_ma: { min: 3, max: 10, step: 1 },
        mid_ma: { min: 8, max: 25, step: 1 },
        slow_ma: { min: 50, max: 150, step: 10 },
        exit_confirm_bars: { min: 1, max: 4, step: 1 },
        ibs_threshold: { min: 0.15, max: 0.3, step: 0.05 },
        vol_period: { min: 10, max: 25, step: 5 },
        calm_vol_cap_pct: { min: 18, max: 28, step: 2 },
        bear_rebound_rsi2: { min: 4, max: 8, step: 1, allow_zero: true }
      });
      setEnableStopLoss(false);
      setEnableTrailingStop(false);
      setEnableATRStop(false);
      setEnableTakeProfit(false);
      setNotice(
        "已套用預設：「波動自適應短波段 (IBS+5/10均線)」，採 1x 尋優避免槓桿回撤門檻誤殺短波段，跑完後可於回測頁直接切換 2x/3x 驗證。"
      );
      return;
    }
    if (preset === "trend_verified") {
      setTradeModes(["right_only"]);
      setAllowShorts([false]);
      setRegimeFilters([true]);
      setLongExitRules(["close_slow", "fast_slow", "mid_slow"]);
      setSlopeFilters(["none", "slow"]);
      setRanges({
        ...DEFAULT_RANGES,
        fast_ma: { min: 5, max: 20, step: 1 },
        mid_ma: { min: 15, max: 55, step: 1 },
        slow_ma: { min: 100, max: 220, step: 5 },
        right_min_score: { min: 1, max: 4, step: 1 },
        exit_confirm_bars: { min: 1, max: 3, step: 1 }
      });
      setWeightMAText("1, 2");
      setWeightRSIText("0, 1");
      setWeightMACDText("0, 1");
      setWeightKDJText("0");
      setWeightBOLLText("0, 1");
      setWeightDivText("0");
      setEnableStopLoss(false);
      setEnableTrailingStop(false);
      setEnableATRStop(false);
      setEnableTakeProfit(false);
      setNotice(
        "已套用預設：「順大勢防過擬合版」（純右側＋純做多＋牛熊慢線濾網＋出場確認1~3根，已於 NDX/SOX/GSPC/TWII 盲測驗證）"
      );
      return;
    }
    if (preset === "full") {
      setTradeModes(["combined", "right_only", "left_only"]);
      setAllowShorts([true, false]);
      setRanges({ ...DEFAULT_RANGES });
      setWeightMAText("0, 1, 2");
      setWeightRSIText("0, 1, 2");
      setWeightMACDText("0, 1, 2");
      setWeightKDJText("0, 1, 2");
      setWeightBOLLText("0, 1, 2");
      setWeightDivText("0, 1, 2");
      setEnableStopLoss(false);
      setEnableTrailingStop(false);
      setEnableATRStop(false);
      setEnableTakeProfit(false);
      setNotice("已套用預設：「全空間區間探索」（保留你的回撤上限設定，停損預設關閉）");
    } else if (preset === "fast_swing") {
      setTradeModes(["combined", "right_only", "left_only"]);
      setAllowShorts([true, false]);
      setRanges({
        ...DEFAULT_RANGES,
        fast_ma: { min: 3, max: 10, step: 1 },
        mid_ma: { min: 8, max: 25, step: 1 },
        slow_ma: { min: 15, max: 60, step: 1 },
        left_min_score: { min: 2, max: 5, step: 1 },
        right_min_score: { min: 2, max: 5, step: 1 },
        left_cooldown_bars: { min: 1, max: 8, step: 1 },
        rsi_period: { min: 5, max: 14, step: 1 },
        macd_fast: { min: 4, max: 12, step: 1 },
        macd_slow: { min: 10, max: 26, step: 1 },
        macd_signal: { min: 3, max: 9, step: 1 },
        kdj_period: { min: 5, max: 12, step: 1 },
        boll_period: { min: 8, max: 22, step: 1 },
        divergence_lookback: { min: 6, max: 24, step: 1 },
        atr_period: { min: 5, max: 16, step: 1 }
      });
      setNotice(
        "已套用預設：「短中波段快線」（EMA 3~10/8~25/15~60，同步配合 RSI 5~14、MACD 4~12/10~26/3~9、KDJ 5~12、BOLL 8~22）"
      );
    } else if (preset === "swing") {
      setTradeModes(["right_only", "combined"]);
      setAllowShorts([true, false]);
      setRanges({
        ...DEFAULT_RANGES,
        fast_ma: { min: 8, max: 20, step: 1 },
        mid_ma: { min: 18, max: 45, step: 1 },
        slow_ma: { min: 45, max: 150, step: 5 },
        left_min_score: { min: 3, max: 6, step: 1 },
        right_min_score: { min: 3, max: 6, step: 1 }
      });
      setNotice("已套用預設：「大波段低雜訊」");
    } else if (preset === "pure_indicator") {
      setEnableStopLoss(false);
      setEnableTrailingStop(false);
      setEnableATRStop(false);
      setEnableTakeProfit(false);
      setNotice("已套用預設：「純指標不停損」（固定停損／移動停損／ATR／固定停利皆已關閉）");
    } else if (preset === "lev3x") {
      setLongLeverage(3);
      setShortLeverage(3);
      setMaxDDLimitPct(60);
      setEnableStopLoss(true);
      setEnableTrailingStop(true);
      setEnableATRStop(true);
      setRanges((prev) => ({
        ...prev,
        stop_loss_pct: { min: 8, max: 25, step: 1, allow_zero: false },
        trailing_stop_pct: { min: 10, max: 30, step: 1, allow_zero: false },
        atr_stop_mult: { min: 2.5, max: 6, step: 0.5, allow_zero: false }
      }));
      setNotice("已套用預設：「3x 槓桿風控版（寬止損區間＋回撤上限 60%）」");
    }
  };

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader>
          <div className="flex flex-wrap items-center gap-3">
            <CardTitle className="flex items-center gap-2 text-base">
              <Search className="h-4 w-4 text-teal-400" />
              自動參數搜尋與模型建立
            </CardTitle>
            <div className="flex items-center gap-1 rounded-lg border border-white/10 bg-slate-900/80 p-0.5 text-[11px]">
              <button
                type="button"
                onClick={() => setSearchArch("multi_engine")}
                className={`rounded px-2.5 py-1 transition ${
                  searchArch === "multi_engine" ? "bg-teal-500/20 text-teal-200 font-medium" : "text-slate-400 hover:text-slate-200"
                }`}
              >
                多引擎新架構（邏輯＋行為＋環境）
              </button>
              <button
                type="button"
                onClick={() => setSearchArch("legacy")}
                className={`rounded px-2.5 py-1 transition ${
                  searchArch === "legacy" ? "bg-slate-700/80 text-slate-100 font-medium" : "text-slate-400 hover:text-slate-200"
                }`}
              >
                傳統參數搜尋（相容）
              </button>
            </div>
          </div>
          {searchArch === "legacy" && (
            <Button
              icon={Play}
              loading={startMutation.isPending}
              disabled={!selectedSource}
              onClick={() => startMutation.mutate()}
            >
              啟動參數搜尋
            </Button>
          )}
        </CardHeader>

        {searchArch === "multi_engine" ? (
          selectedSource ? (
            <MultiEngineSearchPanel
              instrumentId={selectedSource.instrument.id}
              versionId={selectedSource.version_id}
              interval={selectedSource.interval || "1d"}
              trainCutoffMs={splitMode === "cutoff" && cutoffDate ? new Date(`${cutoffDate}T23:59:59.999Z`).getTime() : 0}
              objective={objective}
              minTrades={minTrades}
              maxDDLimitPct={maxDDLimitPct}
            />
          ) : (
            <div className="mt-3 rounded-lg border border-dashed border-white/10 p-4 text-center text-xs text-slate-400">
              請先於上方選擇行情標的。
            </div>
          )
        ) : (
          <>

        <div className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-7">
          <div className="xl:col-span-2">
            <label className={labelClass}>任務名稱（選填）</label>
            <input
              type="text"
              placeholder={
                selectedSource
                  ? `${selectedSource.instrument.display_name || selectedSource.instrument.symbol} 共鳴搜尋`
                  : "自動命名"
              }
              className={inputClass}
              value={taskName}
              onChange={(e) => setTaskName(e.target.value)}
            />
          </div>
          <div>
            <label className={labelClass}>排序指標（預設卡瑪）</label>
            <select
              className={inputClass}
              value={objective}
              onChange={(e) => setObjective(e.target.value as ResonanceObjective)}
            >
              {Object.entries(objectiveLabels).map(([k, label]) => (
                <option key={k} value={k}>
                  {label}
                </option>
              ))}
            </select>
          </div>
          <div>
            <label className={labelClass}>搜尋模式</label>
            <select
              className={inputClass}
              value={method}
              onChange={(e) => setMethod(e.target.value as ResonanceSearchMethod)}
            >
              <option value="ga">遺傳演化 (GA 多代收斂)</option>
              <option value="random">隨機採樣</option>
              <option value="grid">網格展開</option>
            </select>
          </div>
          <div>
            <label className={labelClass}>採樣組數</label>
            <input
              type="number"
              min={10}
              max={20000}
              step={100}
              className={inputClass}
              value={maxSamples}
              onChange={(e) => setMaxSamples(Math.max(10, Number(e.target.value) || 400))}
            />
          </div>
          <div>
            <label className={labelClass}>樣本切分 (物理截斷 / 比例)</label>
            <div className="grid grid-cols-2 gap-1.5">
              <select
                className={inputClass}
                value={splitMode === "cutoff" ? "cutoff" : splitMode === "full" ? "0" : String(trainRatio)}
                onChange={(e) => {
                  const v = e.target.value;
                  if (v === "cutoff") {
                    setSplitMode("cutoff");
                  } else if (v === "0") {
                    setSplitMode("full");
                    setTrainRatio(0);
                  } else {
                    setSplitMode("ratio");
                    setTrainRatio(Number(v));
                  }
                }}
              >
                <option value="cutoff">依截止日期</option>
                <option value="0.7">70% / 30%</option>
                <option value="0.8">80% / 20%</option>
                <option value="0.6">60% / 40%</option>
                <option value="0">全樣本</option>
              </select>
              {splitMode === "cutoff" ? (
                <input
                  type="date"
                  className={inputClass}
                  value={cutoffDate}
                  title="訓練集物理截斷日期（≤ 此日進入搜尋，之後完全封鎖至凍榜後才盲測揭露）"
                  onChange={(e) => setCutoffDate(e.target.value)}
                />
              ) : (
                <div className="flex items-center rounded-lg border border-white/10 bg-slate-950/50 px-2 text-[11px] text-slate-400">
                  {splitMode === "full" ? "無盲測" : `前 ${Math.round(trainRatio * 100)}%`}
                </div>
              )}
            </div>
          </div>
          <div>
            <label className={labelClass}>最低筆數 / 回撤上限%</label>
            <div className="grid grid-cols-2 gap-1.5">
              <input
                type="number"
                min={0}
                max={200}
                className={inputClass}
                value={minTrades}
                title="樣本內最低交易次數"
                onChange={(e) => setMinTrades(Math.max(0, Number(e.target.value) || 0))}
              />
              <input
                type="number"
                min={0}
                max={95}
                step={5}
                className={inputClass}
                value={maxDDLimitPct}
                title="樣本內最大回撤上限 %（0=不限）"
                onChange={(e) => setMaxDDLimitPct(Math.max(0, Number(e.target.value) || 0))}
              />
            </div>
          </div>
        </div>

        <div className="mt-2.5 grid grid-cols-1 gap-3 md:grid-cols-3">
          <div>
            <label className={labelClass}>亂數種子 Seed（固定可重現）</label>
            <div className="flex items-center gap-1.5">
              <input
                type="number"
                className={inputClass}
                value={seed}
                onChange={(e) => setSeed(Math.max(1, Number(e.target.value) || 1))}
              />
              <button
                type="button"
                className="min-h-9 shrink-0 rounded-lg border border-white/10 bg-slate-900 px-2.5 text-xs text-slate-300 hover:border-teal-400/50"
                onClick={() => setSeed((Date.now() % 89999999) + 10000000)}
              >
                隨機
              </button>
            </div>
          </div>
          <div>
            <label className={labelClass}>原始追蹤日誌 Trace Mode</label>
            <select
              className={inputClass}
              value={traceMode}
              onChange={(e) => setTraceMode(e.target.value as ResonanceTraceMode)}
            >
              <option value="off">關閉 (Off)</option>
              <option value="summary">摘要 (Summary)</option>
              <option value="detailed">詳細 (Detailed)</option>
              <option value="full">逐筆全紀錄 (Full)</option>
            </select>
          </div>
          <div className="flex items-end">
            <div className="w-full rounded-lg border border-emerald-500/25 bg-emerald-500/[0.06] px-3 py-2 text-[11px] text-emerald-200/90">
              {splitMode === "cutoff"
                ? `零洩漏物理截斷：訓練引擎僅讀入 <= ${cutoffDate} K 線，盲測盤於搜尋凍榜後才揭露。`
                : splitMode === "ratio"
                  ? `比例切分：前 ${Math.round(trainRatio * 100)}% 進搜尋引擎，其餘於凍榜後盲測。`
                  : "注意：全樣本模式無盲測留存，建議僅供檢查用。"}
            </div>
          </div>
        </div>

        <div className="mt-3 space-y-2.5 border-t border-white/10 pt-3">
          <div>
            <div className="mb-1.5 text-[11px] font-medium text-slate-400">
              搜尋空間範本（點選即套用下方對應的實際機制參數，右側皆可再手動微調）：
            </div>
            <div className="grid grid-cols-1 gap-1.5 md:grid-cols-2 xl:grid-cols-3">
              {[
                {
                  key: "adaptive_swing" as const,
                  mech: "模式=波動自適應｜純多｜MA 5/20/60~120｜IBS＋波動上限｜無停損",
                  purpose: "目的：搜尋「低波順勢＋高波 IBS 低點買進」參數，避免固定停損在洗盤被掃出場"
                },
                {
                  key: "trend_verified" as const,
                  mech: "模式=純右側｜純多｜開啟慢線濾網＋出場確認 1~3 根｜僅 MA 權重｜無停損",
                  purpose: "目的：壓縮參數自由度以防過擬合，專找純右側順大勢波段"
                },
                {
                  key: "full" as const,
                  mech: "模式=左右合一/右側/左側｜多空雙向｜全指標權重 0~2｜預設全區間｜無停損",
                  purpose: "目的：不做先驗限制，讓搜尋引擎探索完整指標共鳴參數空間"
                },
                {
                  key: "fast_swing" as const,
                  mech: "均線縮短為 3~10 / 8~25 / 15~60｜同步縮短 RSI(5~14) / KDJ(5~12) / BOLL(8~22)",
                  purpose: "目的：加快訊號反應並提高交易次數，專攻短中波段進出"
                },
                {
                  key: "swing" as const,
                  mech: "均線拉長為 8~20 / 18~45 / 45~150｜左右共鳴門檻提高至 3~6 分",
                  purpose: "目的：濾除短線雜訊與頻繁換手，專抓大週期主波段"
                },
                {
                  key: "lev3x" as const,
                  mech: "槓桿=3x｜啟用固定/移動/ATR 寬停損 (8%~30%)｜樣本內回撤上限 60%",
                  purpose: "目的：直接以 3x 槓桿淨值尋優，並強制加上硬止損與最大回撤約束"
                }
              ].map((item) => (
                <button
                  key={item.key}
                  type="button"
                  onClick={() => applyPreset(item.key)}
                  className="rounded-lg border border-white/10 bg-slate-950/70 px-2.5 py-2 text-left transition hover:border-teal-400/50 hover:bg-slate-900/90"
                >
                  <div className="font-mono text-[11px] font-medium text-teal-200">{item.mech}</div>
                  <div className="mt-0.5 text-[10px] text-slate-400">{item.purpose}</div>
                </button>
              ))}
            </div>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-3 text-xs text-slate-300">
            <span className="text-slate-400">訊號引擎：</span>
            {(
              [
                "tri_core",
                "dual_engine",
                "dual_engine_v2",
                "adaptive_swing",
                "bull_alpha",
                "bear_sniper",
                "chop_harvester",
                "dual_engine_or",
                "dual_engine_fast",
                "dual_engine_max_wave",
                "bear_swing",
                "universal_shield",
                "combined",
                "right_only",
                "left_only"
              ] as ResonanceTradeMode[]
            ).map((m) => (
              <label key={m} className="inline-flex cursor-pointer items-center gap-1">
                <input
                  type="checkbox"
                  checked={tradeModes.includes(m)}
                  onChange={() => toggleTradeMode(m)}
                />
                {tradeModeLabels[m]}
              </label>
            ))}
            <span className="ml-2 text-slate-400">方向：</span>
            <label className="inline-flex cursor-pointer items-center gap-1">
              <input type="checkbox" checked={allowShorts.includes(true)} onChange={() => toggleAllowShort(true)} />
              多空雙向
            </label>
            <label className="inline-flex cursor-pointer items-center gap-1">
              <input type="checkbox" checked={allowShorts.includes(false)} onChange={() => toggleAllowShort(false)} />
              純做多
            </label>
            <span className="ml-2 text-slate-400">牛熊濾網：</span>
            <label className="inline-flex cursor-pointer items-center gap-1" title="開啟後做多須站上慢線，避免大空頭接飛刀">
              <input
                type="checkbox"
                checked={regimeFilters.includes(true)}
                onChange={() =>
                  setRegimeFilters((prev) =>
                    prev.includes(true) ? (prev.length > 1 ? prev.filter((x) => !x) : prev) : [...prev, true]
                  )
                }
              />
              順大勢
            </label>
            <label className="inline-flex cursor-pointer items-center gap-1">
              <input
                type="checkbox"
                checked={regimeFilters.includes(false)}
                onChange={() =>
                  setRegimeFilters((prev) =>
                    prev.includes(false) ? (prev.length > 1 ? prev.filter((x) => x) : prev) : [...prev, false]
                  )
                }
              />
              不限
            </label>
            <span className="ml-2 text-slate-400" title="建議先用 1x 尋優找出真實高卡瑪訊號，再到回測切換 2x/3x，可避免 3x 長期歷史回撤門檻誤殺短波段策略">
              合成每日槓桿ETF <span className="text-[10px] text-slate-500">(建議1x尋優)</span>：
            </span>
            <label className="inline-flex items-center gap-1">
              <span>做多</span>
              <input
                type="number"
                min={1}
                max={10}
                step={0.5}
                className="h-7 w-14 rounded border border-white/10 bg-slate-950/80 px-1.5 text-xs text-slate-100"
                value={longLeverage}
                title="看原始標的訊號，以每日 +Lx 合成槓桿ETF做多（1=原標的）"
                onChange={(e) => setLongLeverage(Math.max(1, Number(e.target.value) || 1))}
              />
              <span>x</span>
            </label>
            <label className="inline-flex items-center gap-1">
              <span>做空反向</span>
              <input
                type="number"
                min={1}
                max={10}
                step={0.5}
                className="h-7 w-14 rounded border border-white/10 bg-slate-950/80 px-1.5 text-xs text-slate-100"
                value={shortLeverage}
                title="看原始標的訊號，以每日 -Sx 合成反向槓桿ETF做空（1=原標的）"
                onChange={(e) => setShortLeverage(Math.max(1, Number(e.target.value) || 1))}
              />
              <span>x</span>
            </label>
          </div>

          <button
            type="button"
            onClick={() => setShowSpace((v) => !v)}
            className="inline-flex items-center gap-1 text-xs text-teal-300 hover:text-teal-200"
          >
            {showSpace ? <ChevronUp className="h-4 w-4" /> : <ChevronDown className="h-4 w-4" />}
            {showSpace ? "收起全參數搜尋區間" : "展開全參數搜尋區間（最小～最大）"}
          </button>
          </div>
        </div>

        {/* 跨市場聯合尋優選擇列 */}
        {dailySources.length > 1 && (
          <div className="mt-2.5 flex flex-wrap items-center gap-1.5 rounded-lg border border-cyan-500/20 bg-cyan-500/[0.06] px-2.5 py-2 text-[11px]">
            <span className="font-semibold text-cyan-200">跨市場聯測防過擬合：</span>
            <button
              type="button"
              onClick={() => setExtraTargetKeys([])}
              className={`rounded px-2 py-0.5 transition ${
                extraTargetKeys.length === 0
                  ? "bg-teal-500/25 text-teal-100 ring-1 ring-teal-400/50"
                  : "bg-slate-900/80 text-slate-400 hover:text-slate-200"
              }`}
            >
              僅單一標的
            </button>
            <button
              type="button"
              onClick={() => applyCrossMarketBundle(["QQQ", "^SOX"])}
              className="rounded border border-cyan-400/35 bg-cyan-500/15 px-2 py-0.5 text-cyan-100 hover:bg-cyan-500/25"
            >
              QQQ + 費半
            </button>
            <button
              type="button"
              onClick={() => applyCrossMarketBundle(["EWT", "QQQ", "SPY", "^SOX"])}
              className="rounded border border-emerald-400/40 bg-emerald-500/15 px-2 py-0.5 font-medium text-emerald-100 hover:bg-emerald-500/25"
            >
              標準四市全聯測 (EWT+QQQ+SPY+^SOX)
            </button>
            <span className="mx-1 text-slate-600">|</span>
            {dailySources.map((s) => {
              const key = sourceKeyOf(s);
              const isPrimary = selectedSource ? key === sourceKeyOf(selectedSource) : false;
              const checked = isPrimary || extraTargetKeys.includes(key);
              return (
                <button
                  key={key}
                  type="button"
                  disabled={isPrimary}
                  onClick={() => toggleExtraTarget(key)}
                  className={`rounded px-2 py-0.5 transition ${
                    isPrimary
                      ? "cursor-default bg-teal-500/30 text-teal-100 ring-1 ring-teal-400/60"
                      : checked
                        ? "bg-cyan-500/25 text-cyan-100 ring-1 ring-cyan-400/60"
                        : "bg-slate-900/70 text-slate-400 hover:text-slate-200"
                  }`}
                >
                  {s.instrument.symbol || s.instrument.display_name}
                  {isPrimary ? " (主)" : ""}
                </button>
              );
            })}
          </div>
        )}

        {showSpace && (
          <div className="mt-3 space-y-3 border-t border-white/10 pt-3">
            {tradeModes.some(isVolAdaptiveMode) && (
              <div>
                <div className="mb-1.5 text-[11px] font-semibold text-cyan-300">
                  0. 波動自適應短波段參數（IBS 低點買進 + 低波趨勢上限）
                </div>
                <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-5">
                  <FloatRangeField
                    label="IBS 低點門檻 (0.05~0.50)"
                    step={0.05}
                    value={ranges.ibs_threshold}
                    onChange={(v) => updateRange("ibs_threshold", v)}
                  />
                  <IntRangeField
                    label="波動率窗口 (日)"
                    value={ranges.vol_period}
                    onChange={(v) => updateRange("vol_period", v)}
                  />
                  <FloatRangeField
                    label="低波趨勢上限 (%)"
                    step={1}
                    value={ranges.calm_vol_cap_pct}
                    onChange={(v) => updateRange("calm_vol_cap_pct", v)}
                  />
                  <FloatRangeField
                    label="熊市搶反彈 RSI2 (0=關)"
                    step={1}
                    value={ranges.bear_rebound_rsi2}
                    onChange={(v) => updateRange("bear_rebound_rsi2", v)}
                  />
                  <IntRangeField
                    label="跌破慢線確認根數"
                    value={ranges.exit_confirm_bars}
                    onChange={(v) => updateRange("exit_confirm_bars", v)}
                  />
                </div>
              </div>
            )}
            {/* 群組 A：6 項指標開關與權重 */}
            <div>
              <div className="mb-1.5 text-[11px] font-semibold text-slate-300">
                1. 指標權重開關（可自由關閉或加權）
              </div>
              <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-6">
                {(
                  [
                    ["MA 均線權重", weightMAText, setWeightMAText],
                    ["RSI 權重", weightRSIText, setWeightRSIText],
                    ["MACD 權重", weightMACDText, setWeightMACDText],
                    ["KDJ 權重", weightKDJText, setWeightKDJText],
                    ["BOLL 權重", weightBOLLText, setWeightBOLLText],
                    ["頂底背離權重", weightDivText, setWeightDivText]
                  ] as const
                ).map(([title, val, setter]) => (
                  <ChipToggleGroup
                    key={title}
                    label={title}
                    options={[
                      { value: 0, text: "關" },
                      { value: 1, text: "1x" },
                      { value: 2, text: "2x" }
                    ]}
                    selectedText={val}
                    onChangeText={setter}
                  />
                ))}
              </div>
            </div>

            {/* 群組 B：均線與共鳴門檻（最小～最大） */}
            {(() => {
              const maActive = parseIntList(weightMAText).some((v) => v > 0);
              const hasRightMode = tradeModes.includes("right_only") || tradeModes.includes("combined");
              const hasLeftMode = tradeModes.includes("left_only") || tradeModes.includes("combined");
              return (
                <div>
                  <div className="mb-1.5 text-[11px] font-semibold text-slate-300">
                    2. 均線與共鳴門檻區間（MA 權重設為「關」時 EMA 與乖離會自動停用、不參與搜尋）
                  </div>
                  <div className="grid grid-cols-2 gap-2 sm:grid-cols-4 lg:grid-cols-7">
                    <IntRangeField
                      label="快線 EMA"
                      value={ranges.fast_ma}
                      disabled={!maActive}
                      onChange={(v) => updateRange("fast_ma", v)}
                    />
                    <IntRangeField
                      label="中線 EMA"
                      value={ranges.mid_ma}
                      disabled={!maActive}
                      onChange={(v) => updateRange("mid_ma", v)}
                    />
                    <IntRangeField
                      label="慢線 EMA"
                      value={ranges.slow_ma}
                      disabled={!maActive}
                      onChange={(v) => updateRange("slow_ma", v)}
                    />
                    <IntRangeField
                      label="左側共鳴門檻"
                      value={ranges.left_min_score}
                      disabled={!hasLeftMode}
                      onChange={(v) => updateRange("left_min_score", v)}
                    />
                    <IntRangeField
                      label="右側共鳴門檻"
                      value={ranges.right_min_score}
                      disabled={!hasRightMode}
                      onChange={(v) => updateRange("right_min_score", v)}
                    />
                    <IntRangeField
                      label="左側冷卻根數"
                      value={ranges.left_cooldown_bars}
                      disabled={!hasLeftMode}
                      onChange={(v) => updateRange("left_cooldown_bars", v)}
                    />
                    <FloatRangeField
                      label="乖離門檻 %"
                      value={ranges.bias_threshold_pct}
                      step={0.5}
                      disabled={!maActive}
                      onChange={(v) => updateRange("bias_threshold_pct", v)}
                    />
                  </div>
                </div>
              );
            })()}

            {/* 群組 C：全震盪／動能／布林／背離指標區間 */}
            {(() => {
              const rsiActive = parseIntList(weightRSIText).some((v) => v > 0);
              const macdActive = parseIntList(weightMACDText).some((v) => v > 0);
              const kdjActive = parseIntList(weightKDJText).some((v) => v > 0);
              const bollActive = parseIntList(weightBOLLText).some((v) => v > 0);
              const divActive = parseIntList(weightDivText).some((v) => v > 0);
              return (
                <div>
                  <div className="mb-1.5 text-[11px] font-semibold text-slate-300">
                    3. 全指標週期與閾值區間（權重設為「關」的指標會自動停用、不參與搜尋）
                  </div>
                  <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-6">
                    <IntRangeField
                      label="RSI 週期"
                      value={ranges.rsi_period}
                      disabled={!rsiActive}
                      onChange={(v) => updateRange("rsi_period", v)}
                    />
                    <FloatRangeField
                      label="RSI 超賣"
                      value={ranges.rsi_oversold}
                      disabled={!rsiActive}
                      onChange={(v) => updateRange("rsi_oversold", v)}
                    />
                    <FloatRangeField
                      label="RSI 超買"
                      value={ranges.rsi_overbought}
                      disabled={!rsiActive}
                      onChange={(v) => updateRange("rsi_overbought", v)}
                    />
                    <IntRangeField
                      label="MACD 快線"
                      value={ranges.macd_fast}
                      disabled={!macdActive}
                      onChange={(v) => updateRange("macd_fast", v)}
                    />
                    <IntRangeField
                      label="MACD 慢線"
                      value={ranges.macd_slow}
                      disabled={!macdActive}
                      onChange={(v) => updateRange("macd_slow", v)}
                    />
                    <IntRangeField
                      label="MACD 訊號"
                      value={ranges.macd_signal}
                      disabled={!macdActive}
                      onChange={(v) => updateRange("macd_signal", v)}
                    />
                    <IntRangeField
                      label="KDJ 週期"
                      value={ranges.kdj_period}
                      disabled={!kdjActive}
                      onChange={(v) => updateRange("kdj_period", v)}
                    />
                    <FloatRangeField
                      label="KDJ 低檔"
                      value={ranges.kdj_low}
                      disabled={!kdjActive}
                      onChange={(v) => updateRange("kdj_low", v)}
                    />
                    <FloatRangeField
                      label="KDJ 高檔"
                      value={ranges.kdj_high}
                      disabled={!kdjActive}
                      onChange={(v) => updateRange("kdj_high", v)}
                    />
                    <IntRangeField
                      label="BOLL 週期"
                      value={ranges.boll_period}
                      disabled={!bollActive}
                      onChange={(v) => updateRange("boll_period", v)}
                    />
                    <FloatRangeField
                      label="BOLL 標準差倍數"
                      value={ranges.boll_std_dev}
                      step={0.1}
                      disabled={!bollActive}
                      onChange={(v) => updateRange("boll_std_dev", v)}
                    />
                    <IntRangeField
                      label="頂底背離回望根數"
                      value={ranges.divergence_lookback}
                      disabled={!divActive}
                      onChange={(v) => updateRange("divergence_lookback", v)}
                    />
                  </div>
                </div>
              );
            })()}

            {/* 群組 D：進出場非對稱規則與均線斜率濾網 */}
            <div>
              <div className="mb-1.5 text-[11px] font-semibold text-slate-300">
                4. 均線斜率濾網與獨立進出規則（多進／多出轉空手／空進／空補轉空手）
              </div>
              <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-4">
                <div className="rounded-lg border border-white/[0.07] bg-slate-950/55 p-2">
                  <div className="mb-1.5 text-[11px] font-medium text-slate-400">均線斜率濾網（做多轉正／做空轉負）</div>
                  <div className="flex flex-wrap gap-1.5">
                    {(["none", "fast", "mid", "slow", "fast_slow"] as ResonanceSlopeFilter[]).map((sf) => {
                      const active = slopeFilters.includes(sf);
                      return (
                        <button
                          key={sf}
                          type="button"
                          onClick={() =>
                            setSlopeFilters((prev) =>
                              prev.includes(sf) ? (prev.length > 1 ? prev.filter((x) => x !== sf) : prev) : [...prev, sf]
                            )
                          }
                          className={`rounded-md px-2 py-1 text-[11px] font-medium transition ${
                            active
                              ? "bg-teal-500/25 text-teal-200 ring-1 ring-teal-400/60"
                              : "bg-slate-900/80 text-slate-500 hover:text-slate-300"
                          }`}
                        >
                          {slopeFilterLabels[sf]}
                        </button>
                      );
                    })}
                  </div>
                </div>
                <IntRangeField
                  label="斜率回看根數"
                  value={ranges.slope_lookback}
                  onChange={(v) => updateRange("slope_lookback", v)}
                />
                <div className="rounded-lg border border-white/[0.07] bg-slate-950/55 p-2">
                  <div className="mb-1.5 text-[11px] font-medium text-slate-400">做多賣出規則（平多轉空手）</div>
                  <div className="flex flex-wrap gap-1.5">
                    {(["fast_mid", "fast_slow", "mid_slow", "close_slow"] as ResonanceExitRule[]).map((er) => {
                      const active = longExitRules.includes(er);
                      return (
                        <button
                          key={er}
                          type="button"
                          onClick={() =>
                            setLongExitRules((prev) =>
                              prev.includes(er) ? (prev.length > 1 ? prev.filter((x) => x !== er) : prev) : [...prev, er]
                            )
                          }
                          className={`rounded-md px-2 py-1 text-[11px] font-medium transition ${
                            active
                              ? "bg-teal-500/25 text-teal-200 ring-1 ring-teal-400/60"
                              : "bg-slate-900/80 text-slate-500 hover:text-slate-300"
                          }`}
                        >
                          {exitRuleLabels[er]}
                        </button>
                      );
                    })}
                  </div>
                </div>
                <div className="rounded-lg border border-white/[0.07] bg-slate-950/55 p-2">
                  <div className="mb-1.5 text-[11px] font-medium text-slate-400">做空回補規則（平空轉空手）</div>
                  <div className="flex flex-wrap gap-1.5">
                    {(["fast_mid", "fast_slow", "mid_slow", "close_slow"] as ResonanceExitRule[]).map((er) => {
                      const active = shortCoverRules.includes(er);
                      return (
                        <button
                          key={er}
                          type="button"
                          onClick={() =>
                            setShortCoverRules((prev) =>
                              prev.includes(er) ? (prev.length > 1 ? prev.filter((x) => x !== er) : prev) : [...prev, er]
                            )
                          }
                          className={`rounded-md px-2 py-1 text-[11px] font-medium transition ${
                            active
                              ? "bg-teal-500/25 text-teal-200 ring-1 ring-teal-400/60"
                              : "bg-slate-900/80 text-slate-500 hover:text-slate-300"
                          }`}
                        >
                          {exitRuleLabels[er]}
                        </button>
                      );
                    })}
                  </div>
                </div>
              </div>
            </div>

            {/* 群組 E：停損停利風控區間 */}
            <div>
              <div className="mb-1.5 text-[11px] font-semibold text-slate-300">
                5. 外掛停損與停利保險（預設關閉，由上述 4 種進出訊號主導；需要時可獨立開啟）
              </div>
              <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 lg:grid-cols-5">
                <FloatRangeField
                  label="固定停損 %"
                  value={ranges.stop_loss_pct}
                  enabled={enableStopLoss}
                  onToggleEnabled={setEnableStopLoss}
                  onChange={(v) => updateRange("stop_loss_pct", v)}
                />
                <FloatRangeField
                  label="移動停損 Trailing %"
                  value={ranges.trailing_stop_pct}
                  enabled={enableTrailingStop}
                  onToggleEnabled={setEnableTrailingStop}
                  onChange={(v) => updateRange("trailing_stop_pct", v)}
                />
                <IntRangeField
                  label="ATR 週期"
                  value={ranges.atr_period}
                  disabled={!enableATRStop}
                  onChange={(v) => updateRange("atr_period", v)}
                />
                <FloatRangeField
                  label="ATR 追蹤倍數"
                  value={ranges.atr_stop_mult}
                  step={0.5}
                  enabled={enableATRStop}
                  onToggleEnabled={setEnableATRStop}
                  onChange={(v) => updateRange("atr_stop_mult", v)}
                />
                <FloatRangeField
                  label="固定停利 %"
                  value={ranges.take_profit_pct}
                  step={5}
                  enabled={enableTakeProfit}
                  onToggleEnabled={setEnableTakeProfit}
                  onChange={(v) => updateRange("take_profit_pct", v)}
                />
              </div>
            </div>
          </div>
        )}

        {startMutation.isError && (
          <div className="mt-3 rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
            {(startMutation.error as Error).message}
          </div>
        )}
        {notice && (
          <div className="mt-3 flex items-center justify-between rounded-lg border border-teal-500/40 bg-teal-500/10 px-3 py-2 text-xs text-teal-200">
            <span>{notice}</span>
            <button type="button" className="text-teal-300 hover:underline" onClick={() => setNotice(null)}>
              關閉
            </button>
          </div>
        )}
          </>
        )}
      </Card>

      {/* 運算任務清單 + 即時進度 */}
      <div className="grid grid-cols-1 gap-4 xl:grid-cols-12">
        <Card className="xl:col-span-4">
          <CardHeader>
            <CardTitle className="text-sm">搜尋任務與運算紀錄 ({tasks.length})</CardTitle>
            <button
              type="button"
              onClick={() => tasksQuery.refetch()}
              className="inline-flex items-center gap-1 text-xs text-slate-400 hover:text-slate-200"
            >
              <RefreshCw className="h-3.5 w-3.5" />
              重新整理
            </button>
          </CardHeader>
          <div className="max-h-[420px] space-y-2 overflow-y-auto pr-1">
            {tasks.length === 0 ? (
              <div className="rounded-lg border border-dashed border-white/10 p-4 text-center text-xs text-slate-400">
                尚未建立任何參數搜尋任務，請點上方「啟動參數搜尋」。
              </div>
            ) : (
              tasks.map((t) => {
                const isSelected = t.id === selectedTaskId;
                const isRunning = t.status === "running" || t.status === "queued";
                return (
                  <div
                    key={t.id}
                    onClick={() => setSelectedTaskId(t.id)}
                    className={`cursor-pointer rounded-xl border p-3 transition ${
                      isSelected
                        ? "border-teal-400/60 bg-teal-500/10"
                        : "border-white/10 bg-slate-950/50 hover:border-white/20"
                    }`}
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <div className="truncate text-xs font-semibold text-slate-100">{t.name}</div>
                        <div className="mt-0.5 text-[11px] text-slate-400">
                          {t.symbol_label} [{t.interval}] ・ {objectiveLabels[t.objective] ?? t.objective}
                        </div>
                      </div>
                      <span
                        className={`shrink-0 rounded-full px-2 py-0.5 text-[10px] font-medium ${
                          t.status === "completed"
                            ? "bg-emerald-500/20 text-emerald-300"
                            : isRunning
                              ? "bg-amber-500/20 text-amber-300"
                              : "bg-slate-700 text-slate-300"
                        }`}
                      >
                        {t.status === "completed"
                          ? "已完成"
                          : isRunning
                            ? `運算中 ${t.progress_pct.toFixed(0)}%`
                            : t.status === "cancelled"
                              ? "已取消"
                              : "失敗"}
                      </span>
                    </div>

                    <div className="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-slate-800">
                      <div
                        className={`h-full transition-all ${isRunning ? "bg-amber-400" : "bg-teal-400"}`}
                        style={{ width: `${Math.min(100, Math.max(0, t.progress_pct))}%` }}
                      />
                    </div>

                    <div className="mt-1.5 flex items-center justify-between text-[11px] text-slate-400">
                      <span>
                        {t.completed_candidates}/{t.total_candidates} 組（達標 {t.qualified_candidates}）
                      </span>
                      <span className="font-mono text-teal-300">最佳 {fmtNum(t.best_score)}</span>
                    </div>
                  </div>
                );
              })
            )}
          </div>
        </Card>

        {/* 選定任務詳情與排行榜 */}
        <Card className="xl:col-span-8">
          {!activeTask ? (
            <div className="py-12 text-center text-sm text-slate-400">請從左側選擇一筆搜尋任務檢視結果。</div>
          ) : (
            <div className="space-y-4">
              <div className="flex flex-wrap items-start justify-between gap-3 border-b border-white/10 pb-3">
                <div>
                  <div className="flex items-center gap-2">
                    <h3 className="text-base font-semibold text-slate-100">{activeTask.name}</h3>
                    <span className="rounded bg-teal-500/20 px-1.5 py-0.5 text-[11px] font-medium text-teal-200">
                      第 {activeTask.generation || 1} 輪
                    </span>
                    {activeTask.status === "completed" && <CheckCircle2 className="h-4 w-4 text-emerald-400" />}
                    {activeTask.status === "cancelled" && <XCircle className="h-4 w-4 text-slate-400" />}
                  </div>
                  <div className="mt-1 text-xs text-slate-400">
                    標的：{activeTask.symbol_label} [{activeTask.interval}]（{activeTask.bar_count} 根） ・ 切分：
                    {activeTask.search_spec?.train_cutoff_ms && activeTask.search_spec.train_cutoff_ms > 0
                      ? `物理截斷 <= ${new Date(activeTask.search_spec.train_cutoff_ms).toISOString().slice(0, 10)}`
                      : activeTask.train_ratio > 0
                        ? `樣本內 ${Math.round(activeTask.train_ratio * 100)}% / 樣本外 ${Math.round(
                            (1 - activeTask.train_ratio) * 100
                          )}%`
                        : "全樣本"}{" "}
                    ・ 排序：{objectiveLabels[activeTask.objective] ?? activeTask.objective} ・ 耗時：
                    {(activeTask.elapsed_ms / 1000).toFixed(2)}s
                  </div>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <Button size="sm" variant="ghost" onClick={() => applyTaskSpecToForm(activeTask)}>
                    套用設定到上方
                  </Button>
                  {activeTask.status !== "running" && activeTask.status !== "queued" && (
                    <>
                      <label className="inline-flex items-center gap-1 text-xs text-slate-400">
                        <span>追加組數</span>
                        <input
                          type="number"
                          min={50}
                          max={10000}
                          step={100}
                          className="h-8 w-20 rounded-lg border border-white/15 bg-slate-950/80 px-2 text-xs text-slate-100"
                          value={continueSamples}
                          onChange={(e) => setContinueSamples(Math.max(50, Math.min(10000, Number(e.target.value) || 400)))}
                        />
                      </label>
                      <Button
                        size="sm"
                        icon={Play}
                        loading={continueMutation.isPending}
                        onClick={() => continueMutation.mutate({ id: activeTask.id, mode: "refine" })}
                      >
                        接續精細搜尋 (+{continueSamples})
                      </Button>
                      <Button
                        size="sm"
                        variant="secondary"
                        icon={Search}
                        loading={continueMutation.isPending}
                        onClick={() => continueMutation.mutate({ id: activeTask.id, mode: "expand" })}
                      >
                        繼續擴大探索 (+{continueSamples})
                      </Button>
                    </>
                  )}
                  {activeTask.status === "paused" && (
                    <Button
                      size="sm"
                      icon={Play}
                      loading={resumeMutation.isPending}
                      onClick={() => resumeMutation.mutate(activeTask.id)}
                    >
                      繼續運算
                    </Button>
                  )}
                  {(activeTask.status === "running" || activeTask.status === "queued") && (
                    <>
                      <Button
                        size="sm"
                        variant="secondary"
                        icon={Pause}
                        loading={pauseMutation.isPending}
                        onClick={() => pauseMutation.mutate(activeTask.id)}
                      >
                        暫停
                      </Button>
                      <Button
                        size="sm"
                        variant="ghost"
                        icon={Square}
                        loading={cancelMutation.isPending}
                        onClick={() => cancelMutation.mutate(activeTask.id)}
                      >
                        取消
                      </Button>
                    </>
                  )}
                  <Button
                    variant="ghost"
                    icon={Trash2}
                    loading={deleteMutation.isPending}
                    onClick={() => deleteMutation.mutate(activeTask.id)}
                  >
                    刪除
                  </Button>
                </div>
              </div>

              {/* 即時進度條 */}
              <div className="rounded-xl border border-white/10 bg-slate-950/60 p-3">
                <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                  <span className="text-slate-300">
                    運算進度：<span className="font-mono font-semibold text-teal-300">{activeTask.progress_pct.toFixed(1)}%</span>（
                    {activeTask.completed_candidates} / {activeTask.total_candidates} 組，達標{" "}
                    <span className="font-semibold text-emerald-300">{activeTask.qualified_candidates}</span> 組
                    {activeTask.search_spec?.max_drawdown_limit_pct
                      ? `｜回撤上限 ≤ ${activeTask.search_spec.max_drawdown_limit_pct}%`
                      : ""}
                    ｜筆數 ≥ {activeTask.min_trades}）
                  </span>
                  <div className="flex items-center gap-3">
                    <label className="inline-flex cursor-pointer items-center gap-1 text-[11px] text-slate-400">
                      <input
                        type="checkbox"
                        checked={showUnqualified}
                        onChange={(e) => setShowUnqualified(e.target.checked)}
                      />
                      顯示未達標候選
                    </label>
                    <span className="font-mono text-emerald-300">達標最高分：{fmtNum(activeTask.best_score)}</span>
                  </div>
                </div>
                <div className="mt-2 h-2 w-full overflow-hidden rounded-full bg-slate-800">
                  <div
                    className={`h-full transition-all ${
                      activeTask.status === "running" ? "bg-amber-400" : "bg-teal-400"
                    }`}
                    style={{ width: `${Math.min(100, Math.max(0, activeTask.progress_pct))}%` }}
                  />
                </div>
              </div>

              {/* 防黑箱與零洩漏稽核面板 */}
              {activeTask.audit && (
                <div className="space-y-3">
                  <SearchAuditBanner audit={activeTask.audit} accent="teal" />
                  <SearchFormulaAndRejectPanel audit={activeTask.audit} />
                </div>
              )}

              {((activeTask.grid_coverage?.length ?? 0) > 0 || (activeTask.observations?.length ?? 0) > 0) && (
                <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
                  <SearchGridCoveragePanel axes={activeTask.grid_coverage} />
                  <SearchAllObservationsPlot
                    observations={activeTask.observations}
                    title={`全樣本觀測散點圖 (${activeTask.observations?.length ?? 0} 組含淘汰點)`}
                  />
                </div>
              )}

              {(activeTask.trace_mode || (activeTask.trace?.length ?? 0) > 0) && (
                <SearchTraceConsole
                  trace={activeTask.trace}
                  mode={activeTask.trace_mode ?? "summary"}
                  onChangeMode={(next) =>
                    traceModeMutation.mutate({ id: activeTask.id, mode: next })
                  }
                />
              )}

              {/* Top-K 排行榜 */}
              <div className="overflow-x-auto">
                <table className="w-full text-left text-xs">
                  <thead>
                    <tr className="border-b border-white/10 text-slate-400">
                      <th className="py-2 pr-2">#</th>
                      <th className="py-2 pr-2">模式 / 均線 / 停損利</th>
                      <th className="py-2 pr-2">樣本內 Calmar</th>
                      <th className="py-2 pr-2">樣本內報酬 / 回撤</th>
                      <th className="py-2 pr-2">樣本外 Calmar</th>
                      <th className="py-2 pr-2">樣本外報酬 / 回撤</th>
                      <th className="py-2 pr-2">勝率 / 筆數</th>
                      <th className="py-2 text-right">操作</th>
                    </tr>
                  </thead>
                  <tbody>
                    {(() => {
                      const allResults = activeTask.top_results ?? [];
                      const visibleResults = showUnqualified ? allResults : allResults.filter((c) => c.qualified);
                      if (visibleResults.length === 0) {
                        return (
                          <tr>
                            <td colSpan={8} className="py-8 text-center text-slate-400">
                              {activeTask.status === "running"
                                ? "運算進行中，完成後將自動顯示達標候選模型..."
                                : allResults.length > 0
                                  ? `本輪沒有模型符合門檻（最低筆數 ≥ ${activeTask.min_trades}${
                                      activeTask.search_spec?.max_drawdown_limit_pct
                                        ? `、訓練集回撤 ≤ ${activeTask.search_spec.max_drawdown_limit_pct}%`
                                        : ""
                                    }）。可放寬回撤上限、繼續演化，或勾選上方「顯示未達標候選」檢視。`
                                  : "此任務無候選結果。"}
                            </td>
                          </tr>
                        );
                      }
                      return visibleResults.map((c) => {
                        const isExpanded = expandedRank === c.rank;
                        return (
                          <Fragment key={c.rank}>
                            <tr className="border-b border-white/5 hover:bg-white/[0.03]">
                              <td className="py-2 pr-2 font-mono text-slate-300">
                                {c.rank}
                                {!c.qualified && (
                                  <span
                                    className="ml-1 rounded bg-slate-800 px-1 text-[10px] text-slate-400"
                                    title={c.reject_reason || "未達標"}
                                  >
                                    未達標
                                  </span>
                                )}
                              </td>
                          <td className="py-2 pr-2 text-slate-200">
                            <div className="font-medium">
                              {tradeModeLabels[c.params.trade_mode]}・{c.params.allow_short ? "多空" : "純多"}
                              {(c.params.long_leverage > 1 || c.params.short_leverage > 1) && (
                                <span className="ml-1 rounded bg-amber-500/20 px-1.5 py-0.5 text-[10px] text-amber-200">
                                  {c.params.long_leverage}x多{c.params.allow_short ? `/${c.params.short_leverage}x空` : ""}
                                </span>
                              )}
                              ・左{c.params.left_min_score}/右{c.params.right_min_score}
                            </div>
                            {isVolAdaptiveMode(c.params.trade_mode) ? (
                              <div className="font-mono text-[11px] text-cyan-300">
                                EMA {c.params.fast_ma}/{c.params.mid_ma}/{c.params.slow_ma} ・ IBS&lt;{c.params.ibs_threshold ?? 0.3} ・ HV
                                {c.params.vol_period ?? 10}&lt;{c.params.calm_vol_cap_pct ?? 20}% ・ 熊反彈RSI2&lt;
                                {c.params.bear_rebound_rsi2 ?? 0} ・ 確認{c.params.exit_confirm_bars ?? 3}日
                              </div>
                            ) : (
                              <>
                                <div className="font-mono text-[11px] text-slate-400">
                                  EMA {c.params.fast_ma}/{c.params.mid_ma}/{c.params.slow_ma} ・ 權重 M{c.params.weight_ma}/R
                                  {c.params.weight_rsi}/D{c.params.weight_macd}/K{c.params.weight_kdj}/B{c.params.weight_boll}/背
                                  {c.params.weight_divergence}
                                </div>
                                <div className="font-mono text-[10px] text-slate-400">
                                  斜率:{slopeFilterLabels[c.params.slope_filter || "none"]}
                                  {c.params.slope_filter && c.params.slope_filter !== "none" ? `(${c.params.slope_lookback ?? 3})` : ""} ・ 多出:
                                  {exitRuleLabels[c.params.long_exit_rule || "fast_mid"]} ・ 空補:
                                  {exitRuleLabels[c.params.short_cover_rule || "fast_mid"]}
                                </div>
                              </>
                            )}
                            <div className="font-mono text-[10px] text-slate-500">
                              SL {c.params.stop_loss_pct}% / Trail {c.params.trailing_stop_pct}% / ATR {c.params.atr_stop_mult}x / TP{" "}
                              {c.params.take_profit_pct}%
                            </div>
                            {c.markets && c.markets.length > 1 && (
                              <div className="mt-1 flex flex-wrap gap-1">
                                {c.markets.map((mk) => {
                                  const s = mk.test ?? mk.train;
                                  return (
                                    <span
                                      key={mk.label}
                                      className="rounded border border-white/10 bg-slate-900/90 px-1.5 py-0.5 font-mono text-[10px] text-slate-200"
                                      title={`樣本內 Cal=${fmtNum(mk.train.calmar_ratio)} / 樣本外 Cal=${fmtNum(s.calmar_ratio)} 年化${fmtPct(s.annualized_return_pct)} 回撤${fmtPct(s.max_drawdown_pct)} 勝率${s.win_rate.toFixed(0)}% (${s.trade_count}筆)`}
                                    >
                                      <span className="text-cyan-300">{mk.label}</span>{" "}
                                      <span className={s.calmar_ratio >= 0.5 ? "text-emerald-300" : "text-amber-300"}>
                                        Cal {fmtNum(s.calmar_ratio)}
                                      </span>{" "}
                                      ({fmtPct(s.annualized_return_pct)}/{fmtPct(s.max_drawdown_pct)})
                                    </span>
                                  );
                                })}
                              </div>
                            )}
                          </td>
                          <td className="py-2 pr-2 font-mono font-semibold text-teal-300">
                            {fmtNum(c.train.calmar_ratio)}
                          </td>
                          <td className="py-2 pr-2 font-mono">
                            <span className={c.train.total_return_pct >= 0 ? "text-emerald-300" : "text-rose-300"}>
                              {fmtPct(c.train.total_return_pct)}
                            </span>
                            <span className="ml-1 text-slate-400">/ {fmtPct(c.train.max_drawdown_pct, false)}</span>
                          </td>
                          <td className="py-2 pr-2 font-mono font-semibold text-sky-300">
                            {c.test ? fmtNum(c.test.calmar_ratio) : "-"}
                          </td>
                          <td className="py-2 pr-2 font-mono">
                            {c.test ? (
                              <>
                                <span className={c.test.total_return_pct >= 0 ? "text-emerald-300" : "text-rose-300"}>
                                  {fmtPct(c.test.total_return_pct)}
                                </span>
                                <span className="ml-1 text-slate-400">/ {fmtPct(c.test.max_drawdown_pct, false)}</span>
                              </>
                            ) : (
                              <span className="text-slate-500">無切分</span>
                            )}
                          </td>
                          <td className="py-2 pr-2 font-mono text-slate-300">
                            {(c.train.win_rate * 100).toFixed(1)}% / {c.train.trade_count}
                          </td>
                          <td className="py-2 text-right">
                            <div className="inline-flex items-center gap-1.5">
                              <button
                                type="button"
                                className="rounded-md border border-teal-400/40 bg-teal-500/10 px-2 py-1 text-[11px] text-teal-200 hover:bg-teal-500/20"
                                onClick={() =>
                                  onInspectBacktest(c.params, {
                                    instrument_id: activeTask.instrument_id,
                                    version_id: activeTask.version_id,
                                    interval: activeTask.interval
                                  })
                                }
                              >
                                檢視回測
                              </button>
                              {onAddCompare && (
                                <button
                                  type="button"
                                  className="inline-flex items-center gap-0.5 rounded-md border border-sky-400/35 bg-sky-500/10 px-2 py-1 text-[11px] text-sky-200 hover:bg-sky-500/20"
                                  title="加入多模型同圖疊加比較"
                                  onClick={() =>
                                    onAddCompare(
                                      `#${c.rank} EMA${c.params.fast_ma}/${c.params.mid_ma}/${c.params.slow_ma}`,
                                      c.params
                                    )
                                  }
                                >
                                  <Layers className="h-3 w-3" />
                                  疊圖
                                </button>
                              )}
                              <button
                                type="button"
                                className={`inline-flex items-center gap-0.5 rounded-md border px-2 py-1 text-[11px] ${
                                  isExpanded
                                    ? "border-emerald-400/50 bg-emerald-500/15 text-emerald-200"
                                    : "border-white/15 bg-slate-900/70 text-slate-300 hover:bg-slate-800"
                                }`}
                                title="展開完整參數 JSON 並執行獨立零洩漏重算驗證"
                                onClick={() => setExpandedRank(isExpanded ? null : c.rank)}
                              >
                                {isExpanded ? <ChevronUp className="h-3 w-3" /> : <ChevronDown className="h-3 w-3" />}
                                稽核
                              </button>
                              <button
                                type="button"
                                disabled={saveModelMutation.isPending && savingCandidateRank === c.rank}
                                className="inline-flex items-center gap-1 rounded-md border border-white/15 bg-slate-800/80 px-2 py-1 text-[11px] text-slate-200 hover:bg-slate-700"
                                onClick={() => saveModelMutation.mutate(c)}
                              >
                                <BookmarkPlus className="h-3 w-3" />
                                存入庫
                              </button>
                            </div>
                          </td>
                        </tr>
                        {isExpanded && (
                          <tr className="border-b border-white/10 bg-slate-950/75">
                            <td colSpan={8} className="p-3">
                              <CandidateAuditDetails
                                payload={c}
                                onVerify={() =>
                                  verifyMutation.mutate({
                                    id: activeTask.id,
                                    rank: c.rank,
                                    params: c.params
                                  })
                                }
                                verifyLoading={verifyingRank === c.rank && verifyMutation.isPending}
                                verifyResult={verifyResults[c.rank] ?? null}
                              />
                            </td>
                          </tr>
                        )}
                          </Fragment>
                        );
                      });
                    })()}
                  </tbody>
                </table>
              </div>

              {(activeTask.top_results?.length ?? 0) >= 2 && (
                <ResonanceLandscape2D
                  candidates={activeTask.top_results ?? []}
                  onSelect={(c) =>
                    onInspectBacktest(c.params, {
                      instrument_id: activeTask.instrument_id,
                      version_id: activeTask.version_id,
                      interval: activeTask.interval
                    })
                  }
                />
              )}
            </div>
          )}
        </Card>
      </div>
    </div>
  );
}

export function ResonanceModelLibraryPanel({
  selectedSource,
  startTimeMs,
  endTimeMs,
  onInspectBacktest
}: {
  selectedSource: MarketChartSource | null;
  startTimeMs?: number;
  endTimeMs?: number;
  onInspectBacktest: (
    params: ResonanceParams,
    source?: { instrument_id: string; version_id: number; interval: string },
    multiEngine?: { spec_type?: string; multi_engine_spec?: import("../../shared/services/resonance").MultiEngineSpec }
  ) => void;
}) {
  const queryClient = useQueryClient();
  const modelsQuery = useQuery({
    queryKey: ["resonance-saved-models"],
    queryFn: resonanceApi.listModels
  });
  const models = modelsQuery.data?.items ?? [];

  const [liveMap, setLiveMap] = useState<Record<number, { summary: ResonanceSavedModel["summary"]; err?: string }>>({});
  const [liveScope, setLiveScope] = useState<{ label: string; rangeText: string } | null>(null);
  const [isComparingAll, setIsComparingAll] = useState(false);

  const deleteMutation = useMutation({
    mutationFn: (id: number) => resonanceApi.deleteModel(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["resonance-saved-models"] });
    }
  });

  const handleRunAllOnCurrent = async () => {
    if (!selectedSource || models.length === 0) return;
    setIsComparingAll(true);
    const label = selectedSource.instrument.display_name || selectedSource.instrument.symbol;
    const fmtD = (ms?: number) => (ms ? new Date(ms).toISOString().slice(0, 10) : "");
    const rangeText = startTimeMs || endTimeMs ? `${fmtD(startTimeMs) || "起始"} ~ ${fmtD(endTimeMs) || "最新"}` : "全歷史區間";
    try {
      const entries = await Promise.all(
        models.map(async (m) => {
          try {
            const res = await resonanceApi.backtest({
              instrument_id: selectedSource.version_id ? "" : selectedSource.instrument.id,
              version_id: selectedSource.version_id ?? 0,
              interval: selectedSource.interval,
              start_time_ms: startTimeMs,
              end_time_ms: endTimeMs,
              params: m.params
            });
            return [m.id, { summary: res.summary }] as const;
          } catch (e) {
            return [m.id, { summary: m.summary, err: e instanceof Error ? e.message : String(e) }] as const;
          }
        })
      );
      const next: Record<number, { summary: ResonanceSavedModel["summary"]; err?: string }> = {};
      for (const [id, val] of entries) next[id] = val;
      setLiveMap(next);
      setLiveScope({ label, rangeText });
    } finally {
      setIsComparingAll(false);
    }
  };

  const displayedModels = useMemo(() => {
    if (!liveScope) return models;
    return [...models].sort((a, b) => {
      const ca = liveMap[a.id]?.summary?.calmar_ratio ?? -999;
      const cb = liveMap[b.id]?.summary?.calmar_ratio ?? -999;
      return cb - ca;
    });
  }, [models, liveScope, liveMap]);

  const handleLoad = (m: ResonanceSavedModel, crossValidate: boolean) => {
    const multiEngine =
      m.spec_type === "multi_engine" && m.multi_engine_spec
        ? { spec_type: m.spec_type, multi_engine_spec: m.multi_engine_spec }
        : undefined;
    if (crossValidate && selectedSource) {
      onInspectBacktest(
        m.params,
        {
          instrument_id: selectedSource.version_id ? "" : selectedSource.instrument.id,
          version_id: selectedSource.version_id ?? 0,
          interval: selectedSource.interval
        },
        multiEngine
      );
      return;
    }
    onInspectBacktest(
      m.params,
      {
        instrument_id: m.instrument_id,
        version_id: m.version_id,
        interval: m.interval
      },
      multiEngine
    );
  };

  return (
    <Card>
      <CardHeader className="flex-wrap gap-3">
        <CardTitle className="flex items-center gap-2 text-base">
          <Database className="h-4 w-4 text-teal-400" />
          共鳴模型保存庫 ({models.length})
        </CardTitle>
        <div className="flex flex-wrap items-center gap-2">
          {selectedSource && models.length > 0 && (
            <Button size="sm" onClick={handleRunAllOnCurrent} disabled={isComparingAll}>
              <Play className="h-3.5 w-3.5" />
              {isComparingAll
                ? "正在同步實測全部模型..."
                : `用「${selectedSource.instrument.display_name || selectedSource.instrument.symbol}」全部實測排名`}
            </Button>
          )}
          {liveScope && (
            <Button
              size="sm"
              variant="secondary"
              onClick={() => {
                setLiveScope(null);
                setLiveMap({});
              }}
            >
              切回靜態快照
            </Button>
          )}
          <button
            type="button"
            onClick={() => modelsQuery.refetch()}
            className="inline-flex items-center gap-1 text-xs text-slate-400 hover:text-slate-200"
          >
            <RefreshCw className="h-3.5 w-3.5" />
            重新整理
          </button>
        </div>
      </CardHeader>

      {liveScope && (
        <div className="mb-3 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-teal-500/35 bg-teal-500/10 px-3 py-2 text-xs text-teal-200">
          <span>
            <strong>✅ 同標的即時公平對決模式</strong>：標的 <strong>{liveScope.label}</strong> ・ 區間{" "}
            <strong>{liveScope.rangeText}</strong>（已依 Calmar 由高到低排序）
          </span>
          <span className="text-[11px] text-teal-300/80">變更上方標的或日期區間後，再點一次即可更新排名</span>
        </div>
      )}

      {models.length === 0 ? (
        <div className="rounded-xl border border-dashed border-white/10 py-12 text-center text-sm text-slate-400">
          模型保存庫目前是空的。你可以從「參數搜尋」排行榜或「單組回測」頁面點擊「存入模型庫」。
        </div>
      ) : (
        <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
          {displayedModels.map((m, idx) => {
            const liveEntry = liveScope ? liveMap[m.id] : undefined;
            const sum = liveEntry?.summary ?? m.summary;
            const calVal = liveEntry ? sum?.calmar_ratio ?? 0 : m.calmar_ratio;
            const annVal = sum?.annualized_return_pct ?? 0;
            const mddVal = liveEntry ? sum?.max_drawdown_pct ?? 0 : m.max_drawdown_pct;
            const wrRaw = sum?.win_rate ?? 0;
            const wrPct = wrRaw > 1 ? wrRaw : wrRaw * 100;
            const trCnt = liveEntry ? sum?.trade_count ?? 0 : m.trade_count;
            return (
            <div
              key={m.id}
              className={`rounded-xl border p-4 ${
                liveScope && idx === 0
                  ? "border-teal-400/50 bg-teal-950/20"
                  : "border-white/10 bg-slate-950/60"
              }`}
            >
              <div className="flex items-start justify-between gap-2">
                <div>
                  <div className="flex flex-wrap items-center gap-2">
                    {liveScope && (
                      <span className="rounded bg-teal-500/25 px-1.5 py-0.5 font-mono text-[11px] font-bold text-teal-200">
                        #{idx + 1}
                      </span>
                    )}
                    <span className="text-sm font-semibold text-slate-100">{m.name}</span>
                  </div>
                  <div className="mt-1 flex flex-wrap items-center gap-1.5 text-[11px]">
                    {liveScope ? (
                      <span className="rounded border border-teal-400/30 bg-teal-500/15 px-1.5 py-0.5 text-teal-200">
                        即時實測：{liveScope.label}（{liveScope.rangeText}）
                      </span>
                    ) : (
                      <span className="rounded border border-amber-400/25 bg-amber-500/10 px-1.5 py-0.5 text-amber-200/90">
                        靜態快照（原標的：{m.symbol_label || m.instrument_id} [{m.interval}]）
                      </span>
                    )}
                    <span className="text-slate-500">保存於 {new Date(m.created_at).toLocaleDateString()}</span>
                  </div>
                </div>
                <button
                  type="button"
                  className="text-slate-500 hover:text-rose-400"
                  title="刪除模型"
                  onClick={() => deleteMutation.mutate(m.id)}
                >
                  <Trash2 className="h-4 w-4" />
                </button>
              </div>

              {liveEntry?.err && (
                <div className="mt-2 rounded border border-rose-500/30 bg-rose-500/10 px-2 py-1 text-[11px] text-rose-200">
                  實測失敗：{liveEntry.err}
                </div>
              )}

              {m.notes && <p className="mt-2 text-xs text-slate-300">{m.notes}</p>}

              <div className="mt-3 grid grid-cols-5 gap-2 rounded-lg bg-slate-900/80 p-2.5 text-center text-xs">
                <div>
                  <div className="text-[11px] text-slate-400">Calmar</div>
                  <div className="font-mono font-semibold text-teal-300">{fmtNum(calVal)}</div>
                </div>
                <div>
                  <div className="text-[11px] text-slate-400">年化報酬</div>
                  <div
                    className={`font-mono font-semibold ${
                      annVal >= 0 ? "text-emerald-300" : "text-rose-300"
                    }`}
                  >
                    {fmtPct(annVal)}
                  </div>
                </div>
                <div>
                  <div className="text-[11px] text-slate-400">最大回撤</div>
                  <div className="font-mono font-semibold text-rose-300">{fmtPct(mddVal, false)}</div>
                </div>
                <div>
                  <div className="text-[11px] text-slate-400">勝率</div>
                  <div className="font-mono font-semibold text-amber-200">{wrPct.toFixed(1)}%</div>
                </div>
                <div>
                  <div className="text-[11px] text-slate-400">交易筆數</div>
                  <div className="font-mono font-semibold text-slate-200">{trCnt}</div>
                </div>
              </div>

              {m.markets && m.markets.length > 1 && (
                <div className="mt-2.5 overflow-x-auto rounded-lg border border-cyan-500/20 bg-slate-900/70 p-2">
                  <div className="mb-1 text-[11px] font-semibold text-cyan-300">
                    跨標的表現明細（{m.markets.length} 市場，70% 訓練 / 30% 盲測）
                  </div>
                  <table className="w-full text-left font-mono text-[11px]">
                    <thead>
                      <tr className="border-b border-white/10 text-slate-400">
                        <th className="py-1 pr-2">標的</th>
                        <th className="py-1 pr-2">訓練 Cal</th>
                        <th className="py-1 pr-2">盲測 Cal</th>
                        <th className="py-1 pr-2">盲測年化</th>
                        <th className="py-1 pr-2">盲測回撤</th>
                        <th className="py-1 pr-2">勝率</th>
                        <th className="py-1 text-right">筆數</th>
                      </tr>
                    </thead>
                    <tbody>
                      {m.markets.map((mk) => {
                        const s = mk.test ?? mk.train;
                        const wr = s.win_rate > 1 ? s.win_rate : s.win_rate * 100;
                        return (
                          <tr key={mk.label} className="border-b border-white/5 last:border-0">
                            <td className="py-1 pr-2 font-semibold text-cyan-200">{mk.label}</td>
                            <td className="py-1 pr-2 text-slate-300">{fmtNum(mk.train.calmar_ratio)}</td>
                            <td className={`py-1 pr-2 font-semibold ${s.calmar_ratio >= 0.5 ? "text-emerald-300" : "text-amber-300"}`}>
                              {fmtNum(s.calmar_ratio)}
                            </td>
                            <td className={`py-1 pr-2 ${s.annualized_return_pct >= 0 ? "text-emerald-300" : "text-rose-300"}`}>
                              {fmtPct(s.annualized_return_pct)}
                            </td>
                            <td className="py-1 pr-2 text-rose-300">{fmtPct(s.max_drawdown_pct, false)}</td>
                            <td className="py-1 pr-2 text-slate-200">{wr.toFixed(1)}%</td>
                            <td className="py-1 text-right text-slate-300">{s.trade_count}</td>
                          </tr>
                        );
                      })}
                    </tbody>
                  </table>
                </div>
              )}

              <div className="mt-2 font-mono text-[11px] text-slate-400">
                {m.spec_type === "multi_engine" && m.multi_engine_spec ? (
                  <>
                    <span className="rounded bg-teal-500/15 px-1.5 py-0.5 text-teal-300">
                      多引擎 · {m.multi_engine_spec.fusion_mode}
                    </span>{" "}
                    ・ {m.multi_engine_spec.direction || "long_only"} ・ {m.multi_engine_spec.long_leverage}x
                    {m.multi_engine_spec.target_vol_pct ? ` ・ 目標波動${m.multi_engine_spec.target_vol_pct}%` : ""}
                    {m.multi_engine_spec.stop_loss_pct ? ` ・ SL${m.multi_engine_spec.stop_loss_pct}%` : ""}
                    {m.multi_engine_spec.trailing_stop_pct ? ` ・ TS${m.multi_engine_spec.trailing_stop_pct}%` : ""}
                    {m.multi_engine_spec.atr_stop_mult ? ` ・ ATR${m.multi_engine_spec.atr_stop_mult}x` : ""}
                    {" ・ "}
                    {(m.multi_engine_spec.engines ?? []).filter((e) => e.enabled).map((e) => e.name).join(" + ")}
                  </>
                ) : m.params.trade_mode === "adaptive_swing" ||
                m.params.trade_mode === "dual_engine" ||
                m.params.trade_mode === "tri_core" ||
                m.params.trade_mode === "dual_engine_shield" ||
                m.params.trade_mode === "universal_shield" ? (
                  <>
                    {m.params.trade_mode === "universal_shield"
                      ? "普適波動熊盾(M6全天候多空)"
                      : m.params.trade_mode === "dual_engine_shield"
                        ? "雙引擎低回撤盾(體制降載實驗)"
                        : m.params.trade_mode === "tri_core"
                          ? "三核多空雙引擎(50%短+50%200+IBS/空)"
                          : m.params.trade_mode === "dual_engine"
                            ? "雙引擎正交融合(原版純50/50)"
                            : "波動自適應"}{" "}
                    ・ {m.params.long_leverage}x多{m.params.allow_short ? `/${m.params.short_leverage}x空` : "(純多)"} ・{" "}
                    {m.params.target_vol_pct && m.params.target_vol_pct > 0 ? (
                      <span className="text-amber-300">
                        動態控倉(目標波動{m.params.target_vol_pct}%/緩衝{m.params.rebalance_deadband_pct ?? 15}%)
                      </span>
                    ) : (
                      "100%滿倉"
                    )}{" "}
                    ・ EMA {m.params.fast_ma}/{m.params.mid_ma}/{m.params.slow_ma} ・ IBS&lt;
                    {m.params.ibs_threshold ?? 0.2} ・ 熊RSI2&lt;{m.params.bear_rebound_rsi2 ?? 0}
                  </>
                ) : (
                  <>
                    {tradeModeLabels[m.params.trade_mode]} ・ {m.params.allow_short ? "多空" : "純多"} ・ 左
                    {m.params.left_min_score}/右{m.params.right_min_score} ・ EMA {m.params.fast_ma}/{m.params.mid_ma}/
                    {m.params.slow_ma}
                  </>
                )}
              </div>

              <div className="mt-3 flex flex-wrap gap-2">
                <Button size="sm" variant="secondary" onClick={() => handleLoad(m, false)}>
                  帶入原標的回測
                </Button>
                {selectedSource && (
                  <Button size="sm" variant="ghost" onClick={() => handleLoad(m, true)}>
                    跨標的驗證 ({selectedSource.instrument.display_name || selectedSource.instrument.symbol})
                  </Button>
                )}
              </div>
            </div>
            );
          })}
        </div>
      )}
    </Card>
  );
}
