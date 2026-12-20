import { useEffect, useMemo, useRef, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangle,
  BookmarkPlus,
  CheckCircle2,
  Flame,
  Lock,
  Play,
  RotateCcw,
  ShieldCheck,
  SlidersHorizontal,
  Unlock
} from "lucide-react";
import { ModelRuleTransparencyCard } from "./ModelRuleTransparencyCard";
import { useContainerWidth } from "../../shared/lib/useContainerWidth";
import {
  Area,
  AreaChart,
  CartesianGrid,
  Line,
  LineChart,
  ReferenceLine,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis
} from "recharts";
import {
  buildExtraFuturesOptions,
  formatModelSelectLabel,
  FUTURES_CONTRACT_GROUPS,
  getFuturesContractDefaults,
  isTAIFEXContract,
  resonanceApi,
  type ResonanceFuturesBacktestRequest,
  type ResonanceFuturesBacktestResponse,
  type ResonanceFuturesBar,
  type ResonanceFuturesContractType,
  type ResonanceFuturesEquityPoint,
  type ResonanceFuturesExecMode,
  type ResonanceFuturesModelMode,
  type ResonanceFuturesSizingParams,
  type ResonanceFuturesStrategy,
  type ResonanceFuturesTradeRecord,
  type ResonanceSavedModel
} from "../../shared/services/resonance";
import type { MarketChartSource } from "../../shared/services/marketData";
import { Button } from "../../shared/ui/Button";
import { Card, CardHeader, CardTitle } from "../../shared/ui/Card";
import { ChartRangeSlider, type ChartRange } from "../../shared/ui/ChartRangeSlider";

const inputClass =
  "min-h-9 w-full rounded-lg border border-white/10 bg-slate-950/75 px-3 text-sm text-slate-100 outline-none focus:border-teal-400/60";
const labelClass = "mb-1 block text-xs font-medium text-slate-400";

const DEFAULT_MODEL_SIZING: ResonanceFuturesSizingParams = {
  vol_lookback: 20,
  target_vol_pct: 50,
  max_long_lev: 3.5,
  max_short_lev: 2.5,
  short_lev_scale: 0.75,
  pyramid_mult: 4.0,
  rebal_deadband: 0.15,
  dn_vol_brake_lb: 10,
  dn_vol_brake_pct: 45,
  min_conviction: 0.15,
  dd_gov_floor_pct: 0,
  dd_gov_power: 1.5
};

const DEFAULT_STRATEGY_SIZING: ResonanceFuturesSizingParams = {
  vol_lookback: 20,
  target_vol_pct: 95,
  max_long_lev: 4.0,
  max_short_lev: 2.4,
  short_lev_scale: 0.75,
  pyramid_mult: 4.0,
  rebal_deadband: 0.15,
  dn_vol_brake_lb: 8,
  dn_vol_brake_pct: 45,
  min_conviction: 0.12,
  dd_gov_floor_pct: 0,
  dd_gov_power: 1.5
};

function fmtDate(ms: number) {
  return new Date(ms).toISOString().slice(0, 10);
}

function fmtPct(v: number, signed = true) {
  if (!Number.isFinite(v)) return "-";
  return `${signed && v > 0 ? "+" : ""}${v.toFixed(2)}%`;
}

function fmtMoney(v: number, currency = "TWD") {
  if (!Number.isFinite(v)) return "-";
  if (currency === "USD") {
    return `$${Math.round(v).toLocaleString("en-US")}`;
  }
  return `${Math.round(v).toLocaleString("zh-TW")} 元`;
}

function modelModeLabel(mm: ResonanceFuturesModelMode | string, mrBoost: number, useMR3: boolean) {
  if (mm === "tri_regime_v1") return "三盤勢因果合成 (A多頭+B熊市+C震盪)";
  if (mm === "quad_futures_v2")
    return `四引擎零洩漏V2 (V2-OR+WHV+SW2+CR+${useMR3 ? "MR3" : "MR2"} ${mrBoost.toFixed(2)})`;
  if (mm === "quad_futures") return `四引擎期貨共鳴 (F1+F2+F3+F4+${useMR3 ? "MR3" : "MR2"} ${mrBoost.toFixed(2)})`;
  if (mm === "tri_engine") return `三引擎融合 (U1+H6P+W6+B2+${useMR3 ? "MR3" : "MR2"} ${mrBoost.toFixed(2)})`;
  return "單一保存模型";
}

type FuturesTradeMarker = {
  index: number;
  kind: "long_entry" | "short_entry" | "exit_win" | "exit_loss";
  price: number;
  short: string;
  color: string;
  detail: string;
};

function FuturesKlineChart({
  bars,
  trades,
  currency = "TWD",
  range,
  activeDate,
  isLocked,
  onRangeChange,
  onHoverDate,
  onToggleLockDate
}: {
  bars: ResonanceFuturesBar[];
  trades: ResonanceFuturesTradeRecord[];
  currency?: string;
  range: ChartRange | null;
  activeDate: string | null;
  isLocked: boolean;
  onRangeChange: (next: ChartRange) => void;
  onHoverDate: (date: string | null) => void;
  onToggleLockDate: (date: string) => void;
}) {
  const [dragStartIdx, setDragStartIdx] = useState<number | null>(null);
  const [dragCurrIdx, setDragCurrIdx] = useState<number | null>(null);
  const hoverLocalIdxRef = useRef<number | null>(null);

  const start = range?.start ?? 0;
  const end = range?.end ?? Math.max(0, bars.length - 1);
  const visibleBars = useMemo(() => bars.slice(start, end + 1), [bars, start, end]);

  const timeToIdx = useMemo(() => {
    const m = new Map<number, number>();
    bars.forEach((b, i) => m.set(b.time_ms, i));
    return m;
  }, [bars]);

  const dateToLocalIdx = useMemo(() => {
    const m = new Map<string, number>();
    visibleBars.forEach((b, i) => m.set(fmtDate(b.time_ms), i));
    return m;
  }, [visibleBars]);

  const tradeMarkers = useMemo(() => {
    const out: FuturesTradeMarker[] = [];
    for (const t of trades) {
      const eIdx = timeToIdx.get(t.entry_time_ms);
      if (eIdx !== undefined && eIdx >= start && eIdx <= end) {
        const isLong = t.side === "long";
        out.push({
          index: eIdx,
          kind: isLong ? "long_entry" : "short_entry",
          price: t.entry_price,
          short: `${isLong ? "多" : "空"}${t.max_contracts}口`,
          color: isLong ? "#22c55e" : "#38bdf8",
          detail: `${isLong ? "做多" : "放空"}進場 @ ${t.entry_price.toFixed(1)}・最大 ${t.max_contracts} 口 (峰槓 ${t.peak_leverage.toFixed(2)}x)`
        });
      }
      const xIdx = timeToIdx.get(t.exit_time_ms);
      if (xIdx !== undefined && xIdx >= start && xIdx <= end) {
        const win = t.pnl >= 0;
        const pctStr = `${t.return_on_eq_pct >= 0 ? "+" : ""}${t.return_on_eq_pct.toFixed(1)}%`;
        out.push({
          index: xIdx,
          kind: win ? "exit_win" : "exit_loss",
          price: t.exit_price,
          short: pctStr,
          color: win ? "#f59e0b" : "#f43f5e",
          detail: `平倉 @ ${t.exit_price.toFixed(1)}・損益 ${fmtMoney(t.pnl, currency)} (${pctStr})・持有 ${t.hold_bars} 日・${t.exit_reason}`
        });
      }
    }
    return out;
  }, [trades, timeToIdx, start, end, currency]);

  const markerMap = useMemo(() => {
    const m = new Map<number, FuturesTradeMarker[]>();
    for (const mk of tradeMarkers) {
      const list = m.get(mk.index) ?? [];
      list.push(mk);
      m.set(mk.index, list);
    }
    return m;
  }, [tradeMarkers]);

  const chartContainerRef = useRef<HTMLDivElement | null>(null);
  const width = useContainerWidth(chartContainerRef, 1000);
  const height = 340;
  const padL = 68;
  const padR = 24;
  const padT = 18;
  const padB = 26;
  const plotW = width - padL - padR;
  const plotH = height - padT - padB;

  const { minP, maxP } = useMemo(() => {
    let mn = Infinity;
    let mx = -Infinity;
    for (const b of visibleBars) {
      if (b.low < mn) mn = b.low;
      if (b.high > mx) mx = b.high;
    }
    if (!Number.isFinite(mn) || !Number.isFinite(mx)) return { minP: 0, maxP: 100 };
    const pPad = (mx - mn) * 0.06 || 1;
    return { minP: mn - pPad, maxP: mx + pPad };
  }, [visibleBars]);

  const xOf = (localIdx: number) =>
    visibleBars.length <= 1 ? padL + plotW / 2 : padL + (localIdx / (visibleBars.length - 1)) * plotW;
  const yOf = (price: number) => padT + ((maxP - price) / Math.max(1e-6, maxP - minP)) * plotH;

  const useLineOnly = visibleBars.length > 420;
  const linePath = useMemo(() => {
    if (!useLineOnly || visibleBars.length === 0) return "";
    return visibleBars
      .map((b, i) => `${i === 0 ? "M" : "L"}${xOf(i).toFixed(1)},${yOf(b.close).toFixed(1)}`)
      .join(" ");
  }, [visibleBars, useLineOnly, minP, maxP]);

  if (visibleBars.length === 0) return null;

  const stepPx = plotW / Math.max(1, visibleBars.length);
  const candleW = Math.max(1.5, Math.min(stepPx * 0.84, plotW * 0.35));
  const activeLocalIdx = activeDate ? dateToLocalIdx.get(activeDate) ?? null : null;
  const activeGlobalIdx = activeLocalIdx !== null ? start + activeLocalIdx : null;
  const activeMarkers = activeGlobalIdx !== null ? markerMap.get(activeGlobalIdx) ?? [] : [];

  const calcLocalIdx = (e: React.MouseEvent<SVGSVGElement>) => {
    const rect = e.currentTarget.getBoundingClientRect();
    const relX = ((e.clientX - rect.left) / Math.max(1, rect.width)) * width;
    const clamped = Math.max(padL, Math.min(width - padR, relX));
    const ratio = (clamped - padL) / plotW;
    return Math.max(0, Math.min(visibleBars.length - 1, Math.round(ratio * (visibleBars.length - 1))));
  };

  const handleMouseMove = (e: React.MouseEvent<SVGSVGElement>) => {
    const localIdx = calcLocalIdx(e);
    hoverLocalIdxRef.current = localIdx;
    onHoverDate(fmtDate(visibleBars[localIdx].time_ms));
    if (dragStartIdx !== null) {
      setDragCurrIdx(localIdx);
    }
  };

  const handleMouseDown = (e: React.MouseEvent<SVGSVGElement>) => {
    const localIdx = calcLocalIdx(e);
    hoverLocalIdxRef.current = localIdx;
    setDragStartIdx(localIdx);
    setDragCurrIdx(localIdx);
  };

  const handleMouseUp = (e: React.MouseEvent<SVGSVGElement>) => {
    const localIdx = calcLocalIdx(e);
    if (dragStartIdx !== null && dragCurrIdx !== null) {
      const a = Math.min(dragStartIdx, dragCurrIdx);
      const b = Math.max(dragStartIdx, dragCurrIdx);
      if (b - a >= 5) {
        onRangeChange({ start: start + a, end: start + b });
      } else if (visibleBars[localIdx]) {
        onToggleLockDate(fmtDate(visibleBars[localIdx].time_ms));
      }
    } else if (visibleBars[localIdx]) {
      onToggleLockDate(fmtDate(visibleBars[localIdx].time_ms));
    }
    setDragStartIdx(null);
    setDragCurrIdx(null);
  };

  const yTicks = Array.from({ length: 5 }, (_, k) => minP + ((maxP - minP) * k) / 4);
  const xTickIndices = Array.from({ length: 6 }, (_, k) =>
    Math.min(visibleBars.length - 1, Math.round((k * (visibleBars.length - 1)) / 5))
  );

  return (
    <div className="space-y-2">
      {activeMarkers.length > 0 && (
        <div className="flex flex-wrap gap-2 rounded-lg border border-white/10 bg-slate-900/70 px-3 py-1.5 text-xs">
          {activeMarkers.map((m, idx) => (
            <span key={idx} className="inline-flex items-center gap-1.5">
              <span className="h-2 w-2 rounded-full" style={{ backgroundColor: m.color }} />
              <span className="text-slate-200">{m.detail}</span>
            </span>
          ))}
        </div>
      )}

      <div ref={chartContainerRef} className="overflow-hidden rounded-xl border border-white/10 bg-slate-950/70">
        <svg
          viewBox={`0 0 ${width} ${height}`}
          className="h-[340px] w-full cursor-crosshair select-none"
          onMouseMove={handleMouseMove}
          onMouseDown={handleMouseDown}
          onMouseUp={handleMouseUp}
          onMouseLeave={() => {
            onHoverDate(null);
            setDragStartIdx(null);
            setDragCurrIdx(null);
          }}
        >
          {yTicks.map((v, i) => (
            <g key={i}>
              <line x1={padL} y1={yOf(v)} x2={width - padR} y2={yOf(v)} stroke="#1e293b" strokeDasharray="3 3" />
              <text x={padL - 8} y={yOf(v) + 4} textAnchor="end" fontSize="10" fill="#94a3b8">
                {v >= 1000 ? Math.round(v) : v.toFixed(1)}
              </text>
            </g>
          ))}

          {xTickIndices.map((idx, i) => (
            <text key={i} x={xOf(idx)} y={height - 8} textAnchor="middle" fontSize="10" fill="#94a3b8">
              {fmtDate(visibleBars[idx].time_ms)}
            </text>
          ))}

          {useLineOnly ? (
            <path d={linePath} fill="none" stroke="#94a3b8" strokeWidth="1.4" />
          ) : (
            visibleBars.map((b, i) => {
              const x = xOf(i);
              const up = b.close >= b.open;
              const col = up ? "#22c55e" : "#f43f5e";
              const top = yOf(Math.max(b.open, b.close));
              const bot = yOf(Math.min(b.open, b.close));
              const bh = Math.max(1, bot - top);
              return (
                <g key={b.time_ms}>
                  <line x1={x} y1={yOf(b.high)} x2={x} y2={yOf(b.low)} stroke={col} strokeWidth="1" opacity="0.8" />
                  <rect x={x - candleW / 2} y={top} width={candleW} height={bh} fill={col} opacity="0.88" />
                </g>
              );
            })
          )}

          {tradeMarkers.map((mk, idx) => {
            const localIdx = mk.index - start;
            if (localIdx < 0 || localIdx >= visibleBars.length) return null;
            const x = xOf(localIdx);
            const y = yOf(mk.price);
            const isEntry = mk.kind === "long_entry" || mk.kind === "short_entry";
            const showText = tradeMarkers.length <= 70;
            return (
              <g key={`${mk.index}-${idx}`}>
                {isEntry ? (
                  <polygon
                    points={
                      mk.kind === "long_entry"
                        ? `${x},${y - 6} ${x - 4.5},${y + 3} ${x + 4.5},${y + 3}`
                        : `${x},${y + 6} ${x - 4.5},${y - 3} ${x + 4.5},${y - 3}`
                    }
                    fill={mk.color}
                    stroke="#020617"
                    strokeWidth="0.8"
                  />
                ) : (
                  <circle cx={x} cy={y} r="3.6" fill={mk.color} stroke="#020617" strokeWidth="0.8" />
                )}
                {showText && (
                  <text
                    x={x}
                    y={isEntry ? y + 14 : y - 8}
                    textAnchor="middle"
                    fontSize="9"
                    fontWeight="600"
                    fill={mk.color}
                  >
                    {mk.short}
                  </text>
                )}
              </g>
            );
          })}

          {dragStartIdx !== null && dragCurrIdx !== null && dragCurrIdx !== dragStartIdx && (
            <rect
              x={xOf(Math.min(dragStartIdx, dragCurrIdx))}
              y={padT}
              width={Math.abs(xOf(dragCurrIdx) - xOf(dragStartIdx))}
              height={plotH}
              fill="#14b8a6"
              opacity="0.18"
            />
          )}

          {activeLocalIdx !== null && (
            <line
              x1={xOf(activeLocalIdx)}
              y1={padT}
              x2={xOf(activeLocalIdx)}
              y2={height - padB}
              stroke={isLocked ? "#f59e0b" : "#94a3b8"}
              strokeWidth={isLocked ? 1.6 : 1}
              strokeDasharray={isLocked ? undefined : "3 3"}
              opacity={isLocked ? 0.9 : 0.65}
            />
          )}
        </svg>
      </div>
    </div>
  );
}

export function FuturesBacktestPage({
  savedModels,
  savedStrategies = [],
  availableSources = [],
  mode = "strategy",
  pendingConfig,
  pendingStrategyId,
  onClearPendingConfig
}: {
  savedModels: ResonanceSavedModel[];
  savedStrategies?: ResonanceFuturesStrategy[];
  availableSources?: MarketChartSource[];
  mode?: "model" | "strategy";
  pendingConfig?: Partial<ResonanceFuturesBacktestRequest> | null;
  pendingStrategyId?: number | null;
  onClearPendingConfig?: () => void;
}) {
  const qc = useQueryClient();
  const didInitRef = useRef(false);
  const [selectedStrategyId, setSelectedStrategyId] = useState<number>(0);
  const [contractType, setContractType] = useState<ResonanceFuturesContractType>("TMF");
  const contractDefaults = useMemo(
    () => getFuturesContractDefaults(contractType, availableSources),
    [contractType, availableSources]
  );
  const extraContractOptions = useMemo(
    () => buildExtraFuturesOptions(availableSources),
    [availableSources]
  );
  const [execMode, setExecMode] = useState<ResonanceFuturesExecMode>("after_hours_open");
  const [initialCapital, setInitialCapital] = useState<number>(1000000);
  const [modelMode, setModelMode] = useState<ResonanceFuturesModelMode>(
    mode === "model" ? "single" : "quad_futures"
  );
  const [modelId, setModelId] = useState<number>(23);
  const [modelSourceFilter, setModelSourceFilter] = useState<"futures" | "stock" | "all">("futures");
  const [mrBoost, setMrBoost] = useState<number>(0.25);
  const [useMR3, setUseMR3] = useState<boolean>(false);
  const [triRegime, setTriRegime] = useState<Record<string, unknown> | undefined>(undefined);
  const [sizing, setSizing] = useState<ResonanceFuturesSizingParams>(
    mode === "model" ? DEFAULT_MODEL_SIZING : DEFAULT_STRATEGY_SIZING
  );
  const [saveNotice, setSaveNotice] = useState<string | null>(null);

  const [startDate, setStartDate] = useState<string>("2005-01-01");
  const [endDate, setEndDate] = useState<string>("");
  const [equityScale, setEquityScale] = useState<"pct" | "log">("log");
  const [result, setResult] = useState<ResonanceFuturesBacktestResponse | null>(null);
  const [range, setRange] = useState<ChartRange | null>(null);
  const [lockedDate, setLockedDate] = useState<string | null>(null);
  const [hoverDate, setHoverDate] = useState<string | null>(null);

  const filteredModels = useMemo(() => {
    const list = savedModels.filter((m) => {
      const t = m.asset_target || "stock";
      if (modelSourceFilter === "all") return true;
      return t === modelSourceFilter;
    });
    return list.length > 0 ? list : savedModels;
  }, [savedModels, modelSourceFilter]);

  useEffect(() => {
    if (filteredModels.length > 0 && !filteredModels.some((m) => m.id === modelId)) {
      setModelId(filteredModels[0].id);
    }
  }, [filteredModels, modelId]);

  useEffect(() => {
    if (mode === "model" && modelMode !== "single") {
      setModelMode("single");
      setSizing(DEFAULT_MODEL_SIZING);
    }
  }, [mode, modelMode]);

  const applyStrategyRecord = (st: ResonanceFuturesStrategy) => {
    setSelectedStrategyId(st.id);
    const cfg = st.config;
    const ct = (cfg.contract_type as ResonanceFuturesContractType) || "TMF";
    const em: ResonanceFuturesExecMode =
      !isTAIFEXContract(ct) ? "next_day_open" : ((cfg.exec_mode as ResonanceFuturesExecMode) || "next_day_open");
    setContractType(ct);
    setExecMode(em);
    if (cfg.initial_capital) setInitialCapital(cfg.initial_capital);
    setModelMode((cfg.model_mode as ResonanceFuturesModelMode) || "quad_futures");
    if (cfg.model_id) setModelId(cfg.model_id);
    if (cfg.mr_boost !== undefined) setMrBoost(cfg.mr_boost);
    if (cfg.use_mr3 !== undefined) setUseMR3(cfg.use_mr3);
    setTriRegime(cfg.tri_regime);
    if (cfg.sizing) setSizing(cfg.sizing);
    setStartDate(cfg.start_time_ms ? fmtDate(cfg.start_time_ms) : "2005-01-01");
    setEndDate(cfg.end_time_ms ? fmtDate(cfg.end_time_ms) : "");
  };

  useEffect(() => {
    if (didInitRef.current) return;
    if (mode === "strategy" && !pendingConfig && selectedStrategyId === 0 && savedStrategies.length > 0) {
      didInitRef.current = true;
      applyStrategyRecord(savedStrategies[0]);
    }
  }, [mode, pendingConfig, selectedStrategyId, savedStrategies]);

  const saveStrategyMutation = useMutation({
    mutationFn: () => {
      const defaultName =
        modelMode === "tri_regime_v1"
          ? `三盤勢因果合成 (${contractType}・${execMode === "after_hours_open" ? "夜盤15:00" : "日盤08:45"}・上限${sizing.max_long_lev}x)`
          : modelMode === "quad_futures" || modelMode === "quad_futures_v2"
            ? `四引擎期貨 (${contractType}・${execMode === "after_hours_open" ? "夜盤15:00" : "日盤08:45"}・上限${sizing.max_long_lev}x)`
            : modelMode === "tri_engine"
              ? `三引擎期貨 (${contractType}・上限${sizing.max_long_lev}x)`
              : `單模型 #${modelId} 期貨 (${contractType}・上限${sizing.max_long_lev}x)`;
      const name = window.prompt("請輸入期貨策略名稱：", defaultName);
      if (!name || !name.trim()) return Promise.reject(new Error("已取消儲存"));
      const sMs = startDate ? new Date(`${startDate}T00:00:00Z`).getTime() : undefined;
      const eMs = endDate ? new Date(`${endDate}T23:59:59Z`).getTime() : undefined;
      return resonanceApi.createFuturesStrategy({
        name: name.trim(),
        notes: `目標波動 ${sizing.target_vol_pct}% / 多上限 ${sizing.max_long_lev}x / 空上限 ${sizing.max_short_lev}x / 加碼 ${sizing.pyramid_mult}`,
        tags: `futures,${contractType.toLowerCase()},${modelMode}`,
        asset_target: "futures",
        config: {
          contract_type: contractType,
          exec_mode: !isTAIFEXContract(contractType) ? "next_day_open" : execMode,
          initial_capital: initialCapital,
          model_mode: modelMode,
          model_id: modelId,
          mr_boost: mrBoost,
          use_mr3: useMR3,
          ...(triRegime ? { tri_regime: triRegime } : {}),
          sizing,
          start_time_ms: sMs,
          end_time_ms: eMs
        }
      });
    },
    onSuccess: (created) => {
      setSaveNotice(`已存入期貨策略庫：${created.name}`);
      qc.invalidateQueries({ queryKey: ["resonance-futures-strategies"] });
    }
  });

  const runMutation = useMutation({
    mutationFn: (override?: Partial<ResonanceFuturesBacktestRequest>) => {
      const ct = override?.contract_type ?? contractType;
      const em: ResonanceFuturesExecMode =
        !isTAIFEXContract(ct) ? "next_day_open" : (override?.exec_mode ?? execMode);
      const sMs =
        override?.start_time_ms !== undefined
          ? override.start_time_ms
          : startDate
            ? new Date(`${startDate}T00:00:00Z`).getTime()
            : undefined;
      const eMs =
        override?.end_time_ms !== undefined
          ? override.end_time_ms
          : endDate
            ? new Date(`${endDate}T23:59:59Z`).getTime()
            : undefined;
      const payload: ResonanceFuturesBacktestRequest = {
        contract_type: ct,
        exec_mode: em,
        initial_capital: override?.initial_capital ?? initialCapital,
        model_mode: override?.model_mode ?? modelMode,
        model_id: override?.model_id ?? modelId,
        mr_boost: override?.mr_boost ?? mrBoost,
        use_mr3: override?.use_mr3 ?? useMR3,
        ...((override?.tri_regime ?? triRegime) ? { tri_regime: override?.tri_regime ?? triRegime } : {}),
        sizing: override?.sizing ?? sizing,
        start_time_ms: sMs,
        end_time_ms: eMs
      };
      return resonanceApi.futuresBacktest(payload);
    },
    onSuccess: (data) => {
      setResult(data);
      setRange({ start: 0, end: Math.max(0, data.bars.length - 1) });
      setLockedDate(null);
      setHoverDate(null);
    }
  });

  useEffect(() => {
    if (!pendingConfig) return;
    didInitRef.current = true;
    if (pendingStrategyId) {
      setSelectedStrategyId(pendingStrategyId);
    }
    const ct = (pendingConfig.contract_type as ResonanceFuturesContractType) || "TMF";
    const em: ResonanceFuturesExecMode =
      !isTAIFEXContract(ct) ? "next_day_open" : ((pendingConfig.exec_mode as ResonanceFuturesExecMode) || "next_day_open");
    const mm: ResonanceFuturesModelMode =
      mode === "model" ? "single" : ((pendingConfig.model_mode as ResonanceFuturesModelMode) || "quad_futures");
    setContractType(ct);
    setExecMode(em);
    if (pendingConfig.initial_capital) setInitialCapital(pendingConfig.initial_capital);
    setModelMode(mm);
    if (pendingConfig.model_id) {
      setModelId(pendingConfig.model_id);
      const targetModel = savedModels.find((m) => m.id === pendingConfig.model_id);
      if (targetModel && (targetModel.asset_target || "stock") !== modelSourceFilter) {
        setModelSourceFilter("all");
      }
    }
    if (pendingConfig.mr_boost !== undefined) setMrBoost(pendingConfig.mr_boost);
    if (pendingConfig.use_mr3 !== undefined) setUseMR3(pendingConfig.use_mr3);
    setTriRegime(pendingConfig.tri_regime);
    if (pendingConfig.sizing) setSizing(pendingConfig.sizing);
    setStartDate(pendingConfig.start_time_ms ? fmtDate(pendingConfig.start_time_ms) : "2005-01-01");
    setEndDate(pendingConfig.end_time_ms ? fmtDate(pendingConfig.end_time_ms) : "");
    runMutation.mutate({
      ...pendingConfig,
      contract_type: ct,
      exec_mode: em,
      model_mode: mm
    });
    onClearPendingConfig?.();
  }, [pendingConfig, pendingStrategyId]);

  const rangeStartMs = result && range ? result.bars[range.start]?.time_ms : undefined;
  const rangeEndMs = result && range ? result.bars[range.end]?.time_ms : undefined;

  const chartSeries = useMemo(() => {
    if (!result) return [];
    const eq =
      rangeStartMs && rangeEndMs
        ? result.equity.filter((pt) => pt.time_ms >= rangeStartMs && pt.time_ms <= rangeEndMs)
        : result.equity;
    const baseCap = result.summary.initial_capital || 1;
    const step = eq.length > 750 ? Math.max(1, Math.floor(eq.length / 750)) : 1;
    return eq
      .filter((_, i) => i % step === 0 || i === eq.length - 1)
      .map((pt) => {
        const mult = pt.equity / baseCap;
        return {
          time_ms: pt.time_ms,
          date: fmtDate(pt.time_ms),
          equityVal:
            equityScale === "log" ? Number(Math.max(0.01, mult).toFixed(4)) : Number(((mult - 1) * 100).toFixed(2)),
          equityTwd: Math.round(pt.equity),
          mult,
          contracts: pt.contracts,
          floatLev: Number(pt.float_leverage.toFixed(2)),
          maintRatio: pt.maint_ratio >= 20 ? 10 : Number(pt.maint_ratio.toFixed(2)),
          rawMaint: pt.maint_ratio,
          drawdown: Number(pt.drawdown_pct.toFixed(2))
        };
      });
  }, [result, rangeStartMs, rangeEndMs, equityScale]);

  const barByDate = useMemo(() => {
    const m = new Map<string, ResonanceFuturesBar>();
    if (result) {
      for (const b of result.bars) m.set(fmtDate(b.time_ms), b);
    }
    return m;
  }, [result]);

  const eqByDate = useMemo(() => {
    const m = new Map<string, ResonanceFuturesEquityPoint>();
    if (result) {
      for (const pt of result.equity) m.set(fmtDate(pt.time_ms), pt);
    }
    return m;
  }, [result]);

  const activeDate = lockedDate ?? hoverDate ?? (result && result.bars.length > 0 ? fmtDate(result.bars[range?.end ?? result.bars.length - 1].time_ms) : null);

  // Snap activeDate to nearest date present in sampled chartSeries so <ReferenceLine> always renders across all Recharts charts
  const snappedRechartsDate = useMemo(() => {
    if (!activeDate || chartSeries.length === 0) return undefined;
    if (chartSeries.some((row) => row.date === activeDate)) return activeDate;
    const targetMs = new Date(`${activeDate}T00:00:00Z`).getTime();
    let bestDate = chartSeries[0].date;
    let bestDiff = Infinity;
    for (const row of chartSeries) {
      const diff = Math.abs(row.time_ms - targetMs);
      if (diff < bestDiff) {
        bestDiff = diff;
        bestDate = row.date;
      }
    }
    return bestDate;
  }, [activeDate, chartSeries]);

  const activeBar = activeDate ? barByDate.get(activeDate) : undefined;
  const activeEq = activeDate ? eqByDate.get(activeDate) : undefined;

  const toggleLockDate = (d: string) => {
    setLockedDate((prev) => (prev === d ? null : d));
  };

  const handleRechartsClick = (state: { activeLabel?: string | number }) => {
    if (state?.activeLabel) {
      toggleLockDate(String(state.activeLabel));
    }
  };

  const handleRechartsMouseMove = (state: { activeLabel?: string | number }) => {
    if (!lockedDate && state?.activeLabel) {
      setHoverDate(String(state.activeLabel));
    }
  };

  const yearlyRows = useMemo(() => {
    if (!result?.yearly) return [];
    return Object.entries(result.yearly)
      .map(([yr, ret]) => ({ year: yr, ret }))
      .sort((a, b) => Number(a.year) - Number(b.year));
  }, [result]);

  const optionBPass = result
    ? result.summary.margin_call_days === 0 && !result.summary.blown_up && result.summary.min_maint_ratio >= 1.0
    : true;

  const rangeSliderStartLabel =
    result && range && result.bars.length > 0
      ? fmtDate(result.bars[Math.max(0, Math.min(result.bars.length - 1, range.start))].time_ms)
      : "-";
  const rangeSliderEndLabel =
    result && range && result.bars.length > 0
      ? fmtDate(result.bars[Math.max(0, Math.min(result.bars.length - 1, range.end))].time_ms)
      : "-";

  const renderRangeSlider = () =>
    range && result && result.bars.length > 1 ? (
      <ChartRangeSlider
        total={result.bars.length}
        range={range}
        startLabel={rangeSliderStartLabel}
        endLabel={rangeSliderEndLabel}
        onChange={setRange}
        onReset={() => setRange({ start: 0, end: result.bars.length - 1 })}
      />
    ) : null;

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <CardTitle className="flex items-center gap-2">
                <Flame className="h-4 w-4 text-amber-400" />
                {mode === "model"
                  ? "期貨模型回測"
                  : "期貨策略回測"}
              </CardTitle>
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <Button icon={Play} loading={runMutation.isPending} onClick={() => runMutation.mutate(undefined)}>
                執行期貨回測
              </Button>
              {mode === "strategy" && result && (
                <Button
                  variant="secondary"
                  icon={BookmarkPlus}
                  loading={saveStrategyMutation.isPending}
                  onClick={() => saveStrategyMutation.mutate()}
                >
                  存入期貨策略庫
                </Button>
              )}
            </div>
          </div>
        </CardHeader>

        <div className="space-y-3 px-5 pb-5">
          {saveNotice && (
            <div className="flex items-center justify-between rounded-lg border border-teal-500/40 bg-teal-500/10 px-3 py-2 text-xs text-teal-200">
              <span>{saveNotice}</span>
              <button type="button" className="text-teal-300 hover:underline" onClick={() => setSaveNotice(null)}>
                關閉
              </button>
            </div>
          )}

          {/* 第一排：選擇目標（策略 / 模型）＋ 契約環境控制（無可編輯策略參數） */}
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-5">
            {mode === "strategy" ? (
              <div>
                <label className={labelClass}>選擇已保存期貨策略</label>
                <select
                  className={inputClass}
                  value={selectedStrategyId || ""}
                  onChange={(e) => {
                    const id = Number(e.target.value);
                    const found = savedStrategies.find((s) => s.id === id);
                    if (found) {
                      applyStrategyRecord(found);
                      runMutation.mutate(found.config);
                    }
                  }}
                >
                  {savedStrategies.length === 0 ? (
                    <option value="">（尚無已保存期貨策略，採用預設四引擎規格）</option>
                  ) : (
                    savedStrategies.map((st) => (
                      <option key={st.id} value={st.id}>
                        #{st.id} {st.name}
                      </option>
                    ))
                  )}
                </select>
              </div>
            ) : (
              <div>
                <div className="mb-1 flex items-center justify-between gap-2">
                  <label className="text-xs font-medium text-slate-400">選擇訊號模型</label>
                  <div className="inline-flex gap-1 text-[10px]">
                    {(
                      [
                        { key: "futures", label: "期貨" },
                        { key: "stock", label: "股票" },
                        { key: "all", label: "全部" }
                      ] as const
                    ).map((o) => (
                      <button
                        key={o.key}
                        type="button"
                        onClick={() => setModelSourceFilter(o.key)}
                        className={`rounded px-1.5 py-0.5 ${
                          modelSourceFilter === o.key
                            ? "bg-amber-500/25 text-amber-200"
                            : "bg-slate-900 text-slate-500 hover:text-slate-300"
                        }`}
                      >
                        {o.label}
                      </button>
                    ))}
                  </div>
                </div>
                <select
                  className={inputClass}
                  value={modelId}
                  onChange={(e) => setModelId(Number(e.target.value))}
                >
                  {filteredModels.map((m) => (
                    <option key={m.id} value={m.id}>
                      [{(m.asset_target || "stock") === "futures" ? "期貨" : "股票"}] #{m.id}{" "}
                      {formatModelSelectLabel(m)}
                    </option>
                  ))}
                </select>
              </div>
            )}

            <div>
              <label className={labelClass}>期貨契約規格（真實離散口數）</label>
              <select
                className={inputClass}
                value={contractType}
                onChange={(e) => {
                  const next = e.target.value as ResonanceFuturesContractType;
                  const defs = getFuturesContractDefaults(next, availableSources);
                  setContractType(next);
                  if (!isTAIFEXContract(next)) {
                    setExecMode("next_day_open");
                  }
                  setInitialCapital(defs.defaultCapital);
                }}
              >
                {FUTURES_CONTRACT_GROUPS.map((grp) => (
                  <optgroup key={grp.label} label={grp.label}>
                    {grp.options.map((opt) => (
                      <option key={opt.value} value={opt.value}>
                        {opt.label}
                      </option>
                    ))}
                  </optgroup>
                ))}
                {extraContractOptions.length > 0 && (
                  <optgroup label="資料庫其他日線標的（通用期貨規格）">
                    {extraContractOptions.map((opt) => (
                      <option key={opt.value} value={opt.value}>
                        {opt.label}
                      </option>
                    ))}
                  </optgroup>
                )}
              </select>
            </div>

            <div>
              <label className={labelClass}>下單執行時點（日夜盤嚴格分離）</label>
              <select
                className={inputClass}
                value={!isTAIFEXContract(contractType) ? "next_day_open" : execMode}
                disabled={!isTAIFEXContract(contractType)}
                onChange={(e) => setExecMode(e.target.value as ResonanceFuturesExecMode)}
              >
                <option value="next_day_open">隔日日盤 08:45 / 次日開盤</option>
                <option value="after_hours_open">當日夜盤 15:00 開盤 (期交所夜盤)</option>
              </select>
              {!isTAIFEXContract(contractType) && (
                <div className="mt-1 text-[10px] text-slate-400">此契約目前統一採收盤訊號→次日開盤執行。</div>
              )}
            </div>

            <div>
              <label className={labelClass}>初始保證金本金 ({contractDefaults.currency})</label>
              <input
                type="number"
                step={contractDefaults.capitalStep}
                min={contractDefaults.minCapital}
                className={inputClass}
                value={initialCapital}
                onChange={(e) =>
                  setInitialCapital(Math.max(1000, Number(e.target.value) || contractDefaults.defaultCapital))
                }
              />
            </div>

            <div>
              <label className={labelClass}>單邊口數上限 (0=不限)</label>
              <input
                type="number"
                step={10}
                min={0}
                className={inputClass}
                value={sizing.max_contracts ?? 0}
                onChange={(e) => {
                  const v = Math.max(0, Math.floor(Number(e.target.value) || 0));
                  setSizing((prev) => ({ ...prev, max_contracts: v }));
                }}
              />
            </div>
          </div>

          {/* 模型回測規格（可調整 + 一鍵恢復預設）／策略回測維持唯讀 */}
          {mode === "strategy" ? (
            <div className="flex flex-wrap items-center gap-x-4 gap-y-1 rounded-xl border border-white/10 bg-slate-900/60 px-3.5 py-2 text-xs text-slate-300">
              <span className="inline-flex items-center gap-1 font-semibold text-amber-300">
                <Lock className="h-3.5 w-3.5" />
                鎖定策略參數（唯讀）
              </span>
              <span>引擎：{modelModeLabel(modelMode, mrBoost, useMR3)}</span>
              <span>目標年化波動：{sizing.target_vol_pct}%</span>
              <span>做多上限：{sizing.max_long_lev}x</span>
              <span>做空上限：{sizing.max_short_lev}x</span>
              <span>浮盈加碼：{sizing.pyramid_mult}</span>
              <span>下行煞車：{sizing.dn_vol_brake_pct}%</span>
              {sizing.dd_gov_floor_pct ? <span>回撤煞車：{sizing.dd_gov_floor_pct}%</span> : null}
              {sizing.intraday_trail_atr_mult ? <span>盤中移動停損：{sizing.intraday_trail_atr_mult}ATR</span> : null}
              {sizing.intraday_stop_pct ? <span>盤中固定停損：{sizing.intraday_stop_pct}%</span> : null}
              {sizing.use_us_lead ? (
                <span className="text-sky-300">
                  美股清晨領先：急殺≥{sizing.us_crash_cut_pct ?? 2}%撤防 / 順風+{Math.round((sizing.us_lead_boost ?? 0) * 100)}%
                </span>
              ) : null}
              {sizing.max_contracts ? <span>口數上限：{sizing.max_contracts}口</span> : null}
              <span>調倉緩衝：{sizing.rebal_deadband}</span>
            </div>
          ) : (
            (() => {
              const isDefaultModelSizing =
                sizing.target_vol_pct === DEFAULT_MODEL_SIZING.target_vol_pct &&
                sizing.max_long_lev === DEFAULT_MODEL_SIZING.max_long_lev &&
                sizing.max_short_lev === DEFAULT_MODEL_SIZING.max_short_lev &&
                sizing.pyramid_mult === DEFAULT_MODEL_SIZING.pyramid_mult &&
                sizing.dn_vol_brake_pct === DEFAULT_MODEL_SIZING.dn_vol_brake_pct &&
                sizing.rebal_deadband === DEFAULT_MODEL_SIZING.rebal_deadband &&
                (sizing.dd_gov_floor_pct ?? 0) === (DEFAULT_MODEL_SIZING.dd_gov_floor_pct ?? 0);
              const specInputCls =
                "h-8 w-full rounded-lg border border-white/10 bg-slate-950/80 px-2 font-mono text-xs text-slate-100 outline-none focus:border-amber-400/60";
              return (
                <div className="rounded-xl border border-amber-400/25 bg-slate-900/65 px-3.5 py-2.5 text-xs text-slate-300">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex flex-wrap items-center gap-x-3 gap-y-1">
                      <span className="inline-flex items-center gap-1.5 font-semibold text-amber-300">
                        <SlidersHorizontal className="h-3.5 w-3.5" />
                        標準模型回測規格（可調整）
                      </span>
                      <span className="text-slate-400">引擎：{modelModeLabel(modelMode, mrBoost, useMR3)}</span>
                      {!isDefaultModelSizing && (
                        <span className="rounded bg-amber-500/20 px-1.5 py-0.5 text-[10px] font-medium text-amber-200">
                          已自訂
                        </span>
                      )}
                    </div>
                    <button
                      type="button"
                      disabled={isDefaultModelSizing}
                      onClick={() => setSizing({ ...DEFAULT_MODEL_SIZING })}
                      className="inline-flex items-center gap-1 rounded-lg border border-white/10 bg-slate-950/75 px-2.5 py-1 text-[11px] font-medium text-slate-200 transition hover:border-amber-400/50 hover:text-amber-200 disabled:cursor-not-allowed disabled:opacity-40"
                    >
                      <RotateCcw className="h-3 w-3" />
                      恢復預設
                    </button>
                  </div>

                  <div className="mt-2 grid grid-cols-2 gap-2 sm:grid-cols-4 lg:grid-cols-7">
                    <div>
                      <div className="mb-0.5 text-[10px] text-slate-400">目標年化波動 %</div>
                      <input
                        type="number"
                        step={5}
                        min={5}
                        max={500}
                        className={specInputCls}
                        value={sizing.target_vol_pct}
                        onChange={(e) => {
                          const v = Math.max(0, Math.min(500, Number(e.target.value) || 0));
                          setSizing((prev) => ({ ...prev, target_vol_pct: v }));
                        }}
                        onBlur={() =>
                          setSizing((prev) => ({ ...prev, target_vol_pct: Math.max(5, prev.target_vol_pct) }))
                        }
                      />
                    </div>
                    <div>
                      <div className="mb-0.5 text-[10px] text-slate-400">做多上限 (x)</div>
                      <input
                        type="number"
                        step={0.5}
                        min={0.5}
                        max={25}
                        className={specInputCls}
                        value={sizing.max_long_lev}
                        onChange={(e) => {
                          const v = Math.max(0, Math.min(25, Number(e.target.value) || 0));
                          setSizing((prev) => ({ ...prev, max_long_lev: v }));
                        }}
                        onBlur={() =>
                          setSizing((prev) => ({ ...prev, max_long_lev: Math.max(0.5, prev.max_long_lev) }))
                        }
                      />
                    </div>
                    <div>
                      <div className="mb-0.5 text-[10px] text-slate-400">做空上限 (x)</div>
                      <input
                        type="number"
                        step={0.5}
                        min={0}
                        max={25}
                        className={specInputCls}
                        value={sizing.max_short_lev}
                        onChange={(e) => {
                          const v = Math.max(0, Math.min(25, Number(e.target.value) || 0));
                          setSizing((prev) => ({ ...prev, max_short_lev: v }));
                        }}
                      />
                    </div>
                    <div>
                      <div className="mb-0.5 text-[10px] text-slate-400">浮盈加碼</div>
                      <input
                        type="number"
                        step={0.5}
                        min={0}
                        max={20}
                        className={specInputCls}
                        value={sizing.pyramid_mult}
                        onChange={(e) => {
                          const v = Math.max(0, Math.min(20, Number(e.target.value) || 0));
                          setSizing((prev) => ({ ...prev, pyramid_mult: v }));
                        }}
                      />
                    </div>
                    <div>
                      <div className="mb-0.5 text-[10px] text-slate-400">下行煞車 % (0=關)</div>
                      <input
                        type="number"
                        step={5}
                        min={0}
                        max={300}
                        className={specInputCls}
                        value={sizing.dn_vol_brake_pct}
                        onChange={(e) => {
                          const v = Math.max(0, Math.min(300, Number(e.target.value) || 0));
                          setSizing((prev) => ({
                            ...prev,
                            dn_vol_brake_pct: v,
                            dn_vol_brake_lb: v > 0 ? prev.dn_vol_brake_lb || 10 : 0
                          }));
                        }}
                      />
                    </div>
                    <div>
                      <div className="mb-0.5 text-[10px] text-slate-400">調倉緩衝</div>
                      <input
                        type="number"
                        step={0.05}
                        min={0}
                        max={0.5}
                        className={specInputCls}
                        value={sizing.rebal_deadband}
                        onChange={(e) => {
                          const v = Math.max(0, Math.min(0.5, Number(e.target.value) || 0));
                          setSizing((prev) => ({ ...prev, rebal_deadband: v }));
                        }}
                      />
                    </div>
                    <div>
                      <div className="mb-0.5 text-[10px] text-slate-400">回撤煞車 % (0=關)</div>
                      <input
                        type="number"
                        step={5}
                        min={0}
                        max={90}
                        className={specInputCls}
                        value={sizing.dd_gov_floor_pct ?? 0}
                        onChange={(e) => {
                          const v = Math.max(0, Math.min(90, Number(e.target.value) || 0));
                          setSizing((prev) => ({ ...prev, dd_gov_floor_pct: v }));
                        }}
                      />
                    </div>
                  </div>
                </div>
              );
            })()
          )}

          {/* 回測日期區間列 */}
          <ModelRuleTransparencyCard
            params={savedModels.find((m) => m.id === modelId)?.params}
            contextLabel="選用訊號模型"
            futuresTargetVolPct={sizing.target_vol_pct}
          />
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-white/10 bg-slate-950/50 px-3 py-2 text-xs">
            <div className="flex flex-wrap items-center gap-2">
              <span className="text-slate-400">回測區間：</span>
              <input
                type="date"
                className="h-8 rounded-lg border border-white/10 bg-slate-900/80 px-2 text-xs text-slate-100"
                value={startDate}
                onChange={(e) => setStartDate(e.target.value)}
              />
              <span className="text-slate-500">至</span>
              <input
                type="date"
                className="h-8 rounded-lg border border-white/10 bg-slate-900/80 px-2 text-xs text-slate-100"
                value={endDate}
                onChange={(e) => setEndDate(e.target.value)}
              />
            </div>
            <div className="flex flex-wrap items-center gap-1.5">
              <button
                type="button"
                className="rounded border border-white/10 bg-slate-900/70 px-2 py-1 text-slate-300 hover:border-teal-400/40"
                onClick={() => {
                  setStartDate("");
                  setEndDate("");
                }}
              >
                全區間 (2000~今)
              </button>
              <button
                type="button"
                className="rounded border border-white/10 bg-slate-900/70 px-2 py-1 text-slate-300 hover:border-teal-400/40"
                onClick={() => {
                  setStartDate("2000-01-01");
                  setEndDate("2004-12-31");
                }}
              >
                訓練 (&lt;2005 含網路泡沫)
              </button>
              <button
                type="button"
                className="rounded border border-amber-400/30 bg-amber-500/10 px-2 py-1 text-amber-200 hover:bg-amber-500/20"
                onClick={() => {
                  setStartDate("2005-01-01");
                  setEndDate("");
                }}
              >
                盲測 (2005~今 含金融海嘯)
              </button>
              <button
                type="button"
                className="rounded border border-white/10 bg-slate-900/70 px-2 py-1 text-slate-300 hover:border-teal-400/40"
                onClick={() => {
                  setStartDate("2016-01-01");
                  setEndDate("");
                }}
              >
                現代盲測 (2016~今)
              </button>
              <button
                type="button"
                className="rounded border border-violet-400/30 bg-violet-500/10 px-2 py-1 text-violet-200 hover:bg-violet-500/20"
                onClick={() => {
                  setStartDate("2017-05-16");
                  setEndDate("");
                }}
              >
                夜盤完整區間 (2017.5~今)
              </button>
            </div>
          </div>

          {runMutation.isError && (
            <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
              {(runMutation.error as Error)?.message || "回測執行失敗"}
            </div>
          )}
        </div>
      </Card>

      {result && (
        <>
          {/* Option B 零追繳檢核橫幅 */}
          <div
            className={`flex flex-wrap items-center justify-between gap-2 rounded-xl border px-4 py-2.5 text-xs ${
              optionBPass
                ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-200"
                : "border-rose-500/50 bg-rose-500/15 text-rose-200"
            }`}
          >
            <div className="flex items-center gap-2 font-medium">
              {optionBPass ? (
                <>
                  <CheckCircle2 className="h-4 w-4 text-emerald-400" />
                  <span>
                    Option B 盤中零追繳防線通過：全區間日／夜盤盤中極值最低維持率{" "}
                    <strong className="font-mono">{result.summary.min_maint_ratio.toFixed(2)}x</strong>（追繳 0 次・爆倉 0 次）
                  </span>
                </>
              ) : (
                <>
                  <AlertTriangle className="h-4 w-4 text-rose-400" />
                  <span>
                    警告：盤中觸發追繳！最低維持率{" "}
                    <strong className="font-mono">{result.summary.min_maint_ratio.toFixed(2)}x</strong>（追繳{" "}
                    {result.summary.margin_call_days} 天{result.summary.blown_up ? "・已觸及爆倉！" : ""}）
                  </span>
                </>
              )}
            </div>
            <div className="font-mono text-[11px] opacity-85">
              {result.spec.symbol} ({result.spec.multiplier.toLocaleString()}{" "}
              {(result.spec.currency || (isTAIFEXContract(result.spec.symbol) || result.spec.symbol === "NYF_0050" ? "TWD" : "USD")) === "USD"
                ? "USD/點"
                : "元/點"}
              )｜
              {result.spec.exec_mode === "after_hours_open"
                ? "收盤訊號 → 當日夜盤 15:00 開盤執行"
                : "收盤訊號 → 隔日／次日開盤執行"}
            </div>
          </div>

          {/* 6 張統一風格 KPI 卡（與多指標股票／策略區一致） */}
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
            <Card className="p-3">
              <div className="text-xs text-slate-400">策略總報酬</div>
              <div
                className={`mt-1 text-lg font-bold ${
                  result.summary.total_return_pct >= 0 ? "text-emerald-300" : "text-rose-300"
                }`}
              >
                {fmtPct(result.summary.total_return_pct)}
              </div>
              <div className="text-[11px] text-slate-400">
                年化 <span className="font-mono text-slate-200">{fmtPct(result.summary.annualized_return_pct)}</span> ・ Cal{" "}
                {result.summary.calmar_ratio.toFixed(2)}
              </div>
            </Card>

            <Card className="p-3">
              <div className="text-xs text-slate-400">
                期末淨值 ({result.spec.currency || (isTAIFEXContract(result.spec.symbol) || result.spec.symbol === "NYF_0050" ? "TWD" : "USD")})
              </div>
              <div className="mt-1 text-lg font-bold text-slate-100">
                {fmtMoney(result.summary.final_equity, result.spec.currency || (isTAIFEXContract(result.spec.symbol) || result.spec.symbol === "NYF_0050" ? "TWD" : "USD"))}
              </div>
              <div className="text-[11px] text-slate-400">
                初始 {fmtMoney(result.summary.initial_capital, result.spec.currency || (isTAIFEXContract(result.spec.symbol) || result.spec.symbol === "NYF_0050" ? "TWD" : "USD"))}
              </div>
            </Card>

            <Card className="p-3">
              <div className="text-xs text-slate-400">最大回撤 / 水下期</div>
              <div className="mt-1 text-lg font-bold text-rose-300">
                {fmtPct(result.summary.max_drawdown_pct, false)}
              </div>
              <div className="text-[11px] text-amber-300">
                最長水下 {result.summary.max_underwater_months.toFixed(1)} 月
              </div>
            </Card>

            <Card className="p-3">
              <div className="text-xs text-slate-400">均 / 峰浮動槓桿</div>
              <div className="mt-1 text-lg font-bold text-amber-300">{result.summary.avg_float_lev.toFixed(2)}x</div>
              <div className="text-[11px] text-slate-400">峰值 {result.summary.peak_float_lev.toFixed(2)}x</div>
            </Card>

            <Card className="p-3">
              <div className="text-xs text-slate-400">盤中最低維持率</div>
              <div className={`mt-1 text-lg font-bold ${optionBPass ? "text-emerald-300" : "text-rose-400"}`}>
                {result.summary.min_maint_ratio.toFixed(2)}x
              </div>
              <div className="text-[11px] text-slate-400">
                追繳 {result.summary.margin_call_days} 天（門檻 1.00x）
              </div>
            </Card>

            <Card className="p-3">
              <div className="text-xs text-slate-400">勝率 / 交易成本</div>
              <div className="mt-1 text-lg font-bold text-sky-300">
                {result.summary.win_rate_pct.toFixed(1)}% / {result.summary.trade_count} 筆
              </div>
              <div className="text-[11px] text-slate-400">
                稅費 {fmtMoney(result.summary.total_cost_paid, result.spec.currency || (isTAIFEXContract(result.spec.symbol) || result.spec.symbol === "NYF_0050" ? "TWD" : "USD"))}・換月 {result.summary.roll_count} 次
              </div>
            </Card>
          </div>

          {/* 選定日期全圖同步資訊列（點擊任一張圖即鎖定該日） */}
          <div
            className={`sticky top-2 z-20 flex flex-wrap items-center justify-between gap-2 rounded-xl border px-4 py-2 text-xs backdrop-blur-md ${
              lockedDate
                ? "border-amber-400/50 bg-slate-900/95 text-slate-100 shadow-lg"
                : "border-white/10 bg-slate-950/85 text-slate-300"
            }`}
          >
            <div className="flex flex-wrap items-center gap-3 font-mono">
              <span className={`inline-flex items-center gap-1 font-sans font-semibold ${lockedDate ? "text-amber-300" : "text-teal-300"}`}>
                {lockedDate ? <Lock className="h-3.5 w-3.5" /> : <ShieldCheck className="h-3.5 w-3.5" />}
                {lockedDate ? `已鎖定 ${activeDate}` : `日期 ${activeDate ?? "-"}`}
              </span>
              {activeBar && (
                <>
                  <span>開 {activeBar.open.toFixed(1)}</span>
                  <span>高 {activeBar.high.toFixed(1)}</span>
                  <span>低 {activeBar.low.toFixed(1)}</span>
                  <span className="font-semibold text-white">收 {activeBar.close.toFixed(1)}</span>
                  {activeBar.ah_open ? <span className="text-violet-300">夜開 {activeBar.ah_open.toFixed(1)}</span> : null}
                </>
              )}
              {activeEq && (
                <>
                  <span className="text-teal-300">
                    淨值 {fmtMoney(activeEq.equity, result.spec.currency || (isTAIFEXContract(result.spec.symbol) || result.spec.symbol === "NYF_0050" ? "TWD" : "USD"))} ({(activeEq.equity / (result.summary.initial_capital || 1)).toFixed(2)}x)
                  </span>
                  <span className="text-sky-300">
                    持倉 {activeEq.contracts > 0 ? `+${activeEq.contracts}` : activeEq.contracts} 口
                  </span>
                  <span className="text-amber-300">槓桿 {activeEq.float_leverage.toFixed(2)}x</span>
                  <span className={activeEq.maint_ratio < 1.0 ? "font-bold text-rose-400" : "text-emerald-300"}>
                    維持率 {activeEq.maint_ratio >= 90 ? "空手" : `${activeEq.maint_ratio.toFixed(2)}x`}
                  </span>
                  <span className="text-rose-300">回撤 {activeEq.drawdown_pct.toFixed(2)}%</span>
                </>
              )}
            </div>
            <div className="flex items-center gap-2 text-[11px] text-slate-400">
              <span>點擊任一圖表可鎖定／解鎖該日全圖對照</span>
              {lockedDate && (
                <button
                  type="button"
                  onClick={() => setLockedDate(null)}
                  className="inline-flex items-center gap-1 rounded border border-amber-400/40 bg-amber-500/15 px-2 py-0.5 text-amber-200 hover:bg-amber-500/25"
                >
                  <Unlock className="h-3 w-3" /> 取消鎖定
                </button>
              )}
            </div>
          </div>

          {/* 圖 1：K 線行情與離散口數進出標註 */}
          <Card>
            <CardHeader className="mb-2">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <CardTitle className="text-sm">{result.spec.symbol} 行情與離散口數買賣標註（拖曳可局部放大・點擊鎖定日期）</CardTitle>
                <span className="text-[11px] text-slate-400">▲/▼ 口數進場・● 單筆淨值報酬 %</span>
              </div>
            </CardHeader>
            <div className="space-y-3 px-5 pb-5">
              <FuturesKlineChart
                bars={result.bars}
                trades={result.trades}
                currency={result.spec.currency || (isTAIFEXContract(result.spec.symbol) || result.spec.symbol === "NYF_0050" ? "TWD" : "USD")}
                range={range}
                activeDate={activeDate}
                isLocked={Boolean(lockedDate)}
                onRangeChange={setRange}
                onHoverDate={(d) => {
                  if (!lockedDate) setHoverDate(d);
                }}
                onToggleLockDate={toggleLockDate}
              />
              {renderRangeSlider()}
            </div>
          </Card>

          {/* 圖 2：帳戶權益曲線 */}
          <Card>
            <CardHeader className="mb-2">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <CardTitle className="text-sm">
                  帳戶權益曲線（{equityScale === "log" ? "對數倍數 1.0x 起" : "累積報酬 %"}・全圖像素對齊）
                </CardTitle>
                <div className="inline-flex rounded-lg border border-white/10 bg-slate-950/70 p-0.5 text-[11px]">
                  <button
                    type="button"
                    onClick={() => setEquityScale("pct")}
                    className={`rounded-md px-2.5 py-0.5 ${
                      equityScale === "pct" ? "bg-teal-500/25 text-teal-200 font-medium" : "text-slate-400"
                    }`}
                  >
                    線性報酬 %
                  </button>
                  <button
                    type="button"
                    onClick={() => setEquityScale("log")}
                    className={`rounded-md px-2.5 py-0.5 ${
                      equityScale === "log" ? "bg-teal-500/25 text-teal-200 font-medium" : "text-slate-400"
                    }`}
                  >
                    對數 Log
                  </button>
                </div>
              </div>
            </CardHeader>
            <div className="space-y-3 px-5 pb-5">
              <div className="h-[240px] w-full rounded-xl border border-white/10 bg-slate-950/60 p-2">
                <ResponsiveContainer width="100%" height="100%">
                  <LineChart
                    data={chartSeries}
                    syncId="futures-bt"
                    margin={{ top: 10, right: 56, left: 0, bottom: 0 }}
                    onClick={handleRechartsClick}
                    onMouseMove={handleRechartsMouseMove}
                    onMouseLeave={() => {
                      if (!lockedDate) setHoverDate(null);
                    }}
                  >
                    <CartesianGrid stroke="#1e293b" strokeDasharray="3 3" />
                    <XAxis dataKey="date" tick={{ fill: "#64748b", fontSize: 10 }} minTickGap={40} />
                    <YAxis
                      scale={equityScale === "log" ? "log" : "auto"}
                      domain={["auto", "auto"]}
                      tick={{ fill: "#64748b", fontSize: 10 }}
                      tickFormatter={(v: number) => (equityScale === "log" ? `${v.toFixed(1)}x` : `${v.toFixed(0)}%`)}
                      width={68}
                    />
                    <Tooltip
                      contentStyle={{ backgroundColor: "#0f172a", border: "1px solid #334155", fontSize: 12 }}
                      formatter={(_val: unknown, _name: unknown, item: { payload?: { equityTwd?: number; equityVal?: number } }) => [
                        `${fmtMoney(item?.payload?.equityTwd ?? 0, result.spec.currency || (isTAIFEXContract(result.spec.symbol) || result.spec.symbol === "NYF_0050" ? "TWD" : "USD"))} (${
                          equityScale === "log"
                            ? `${(item?.payload?.equityVal ?? 1).toFixed(2)}x`
                            : `${(item?.payload?.equityVal ?? 0).toFixed(1)}%`
                        })`,
                        "帳戶淨值"
                      ]}
                    />
                    {snappedRechartsDate && (
                      <ReferenceLine
                        x={snappedRechartsDate}
                        stroke={lockedDate ? "#f59e0b" : "#94a3b8"}
                        strokeDasharray={lockedDate ? undefined : "3 3"}
                        strokeWidth={lockedDate ? 1.5 : 1}
                      />
                    )}
                    <Line type="monotone" dataKey="equityVal" stroke="#2dd4bf" strokeWidth={2} dot={false} />
                  </LineChart>
                </ResponsiveContainer>
              </div>
              {renderRangeSlider()}
            </div>
          </Card>

          {/* 圖 3：每日實際持倉口數與浮動槓桿雙軸圖（改用 AreaChart + scale="point" 以確保與其餘圖表 100% X 軸對齊） */}
          <Card>
            <CardHeader className="mb-2">
              <CardTitle className="text-sm">每日實際持倉口數（左軸，有號整數口）與浮動槓桿倍率（右軸）</CardTitle>
            </CardHeader>
            <div className="space-y-3 px-5 pb-5">
              <div className="h-[210px] w-full rounded-xl border border-white/10 bg-slate-950/60 p-2">
                <ResponsiveContainer width="100%" height="100%">
                  <AreaChart
                    data={chartSeries}
                    syncId="futures-bt"
                    margin={{ top: 10, right: 0, left: 0, bottom: 0 }}
                    onClick={handleRechartsClick}
                    onMouseMove={handleRechartsMouseMove}
                    onMouseLeave={() => {
                      if (!lockedDate) setHoverDate(null);
                    }}
                  >
                    <CartesianGrid stroke="#1e293b" strokeDasharray="3 3" />
                    <XAxis dataKey="date" tick={{ fill: "#64748b", fontSize: 10 }} minTickGap={40} />
                    <YAxis yAxisId="left" tick={{ fill: "#38bdf8", fontSize: 10 }} width={68} />
                    <YAxis
                      yAxisId="right"
                      orientation="right"
                      tick={{ fill: "#f59e0b", fontSize: 10 }}
                      tickFormatter={(v: number) => `${v.toFixed(1)}x`}
                      width={56}
                    />
                    <Tooltip contentStyle={{ backgroundColor: "#0f172a", border: "1px solid #334155", fontSize: 12 }} />
                    <ReferenceLine yAxisId="left" y={0} stroke="#475569" />
                    {snappedRechartsDate && (
                      <ReferenceLine
                        yAxisId="left"
                        x={snappedRechartsDate}
                        stroke={lockedDate ? "#f59e0b" : "#94a3b8"}
                        strokeDasharray={lockedDate ? undefined : "3 3"}
                        strokeWidth={lockedDate ? 1.5 : 1}
                      />
                    )}
                    <Area
                      yAxisId="left"
                      type="stepAfter"
                      dataKey="contracts"
                      name="持倉口數"
                      stroke="#38bdf8"
                      fill="#38bdf8"
                      fillOpacity={0.28}
                      strokeWidth={1.2}
                    />
                    <Line
                      yAxisId="right"
                      type="stepAfter"
                      dataKey="floatLev"
                      name="浮動槓桿 (x)"
                      stroke="#f59e0b"
                      strokeWidth={1.6}
                      dot={false}
                    />
                  </AreaChart>
                </ResponsiveContainer>
              </div>
              {renderRangeSlider()}
            </div>
          </Card>

          {/* 圖 4：盤中最低維持率（獨立全寬） */}
          <Card>
            <CardHeader className="mb-2">
              <CardTitle className="flex items-center gap-1.5 text-sm">
                <ShieldCheck className="h-4 w-4 text-emerald-400" />
                盤中最低維持率（紅線 1.0x = Option B 追繳門檻，上限截斷 10x 顯示）
              </CardTitle>
            </CardHeader>
            <div className="space-y-3 px-5 pb-5">
              <div className="h-[190px] w-full rounded-xl border border-white/10 bg-slate-950/60 p-2">
                <ResponsiveContainer width="100%" height="100%">
                  <LineChart
                    data={chartSeries}
                    syncId="futures-bt"
                    margin={{ top: 10, right: 56, left: 0, bottom: 0 }}
                    onClick={handleRechartsClick}
                    onMouseMove={handleRechartsMouseMove}
                    onMouseLeave={() => {
                      if (!lockedDate) setHoverDate(null);
                    }}
                  >
                    <CartesianGrid stroke="#1e293b" strokeDasharray="3 3" />
                    <XAxis dataKey="date" tick={{ fill: "#64748b", fontSize: 10 }} minTickGap={40} />
                    <YAxis
                      domain={[0, 10]}
                      tick={{ fill: "#64748b", fontSize: 10 }}
                      tickFormatter={(v: number) => `${v}x`}
                      width={68}
                    />
                    <Tooltip
                      contentStyle={{ backgroundColor: "#0f172a", border: "1px solid #334155", fontSize: 12 }}
                      formatter={(_v: unknown, _n: unknown, item: { payload?: { rawMaint?: number } }) => [
                        (item?.payload?.rawMaint ?? 99) >= 90
                          ? "空手 (無保證金佔用)"
                          : `${(item?.payload?.rawMaint ?? 0).toFixed(2)}x`,
                        "盤中最低維持率"
                      ]}
                    />
                    <ReferenceLine y={1.0} stroke="#f43f5e" strokeDasharray="4 2" strokeWidth={1.5} />
                    {snappedRechartsDate && (
                      <ReferenceLine
                        x={snappedRechartsDate}
                        stroke={lockedDate ? "#f59e0b" : "#94a3b8"}
                        strokeDasharray={lockedDate ? undefined : "3 3"}
                        strokeWidth={lockedDate ? 1.5 : 1}
                      />
                    )}
                    <Line type="monotone" dataKey="maintRatio" stroke="#34d399" strokeWidth={1.5} dot={false} />
                  </LineChart>
                </ResponsiveContainer>
              </div>
              {renderRangeSlider()}
            </div>
          </Card>

          {/* 圖 5：水下回撤曲線（獨立全寬） */}
          <Card>
            <CardHeader className="mb-2">
              <CardTitle className="text-sm">水下回撤曲線 (%)・與上方全圖像素對齊</CardTitle>
            </CardHeader>
            <div className="space-y-3 px-5 pb-5">
              <div className="h-[190px] w-full rounded-xl border border-white/10 bg-slate-950/60 p-2">
                <ResponsiveContainer width="100%" height="100%">
                  <AreaChart
                    data={chartSeries}
                    syncId="futures-bt"
                    margin={{ top: 10, right: 56, left: 0, bottom: 0 }}
                    onClick={handleRechartsClick}
                    onMouseMove={handleRechartsMouseMove}
                    onMouseLeave={() => {
                      if (!lockedDate) setHoverDate(null);
                    }}
                  >
                    <CartesianGrid stroke="#1e293b" strokeDasharray="3 3" />
                    <XAxis dataKey="date" tick={{ fill: "#64748b", fontSize: 10 }} minTickGap={40} />
                    <YAxis
                      tick={{ fill: "#64748b", fontSize: 10 }}
                      tickFormatter={(v: number) => `${v}%`}
                      width={68}
                    />
                    <Tooltip
                      contentStyle={{ backgroundColor: "#0f172a", border: "1px solid #334155", fontSize: 12 }}
                      formatter={(v: number) => [`${v.toFixed(2)}%`, "回撤"]}
                    />
                    {snappedRechartsDate && (
                      <ReferenceLine
                        x={snappedRechartsDate}
                        stroke={lockedDate ? "#f59e0b" : "#94a3b8"}
                        strokeDasharray={lockedDate ? undefined : "3 3"}
                        strokeWidth={lockedDate ? 1.5 : 1}
                      />
                    )}
                    <Area type="monotone" dataKey="drawdown" stroke="#f43f5e" fill="#f43f5e" fillOpacity={0.22} />
                  </AreaChart>
                </ResponsiveContainer>
              </div>
              {renderRangeSlider()}
            </div>
          </Card>

          {/* 逐年報酬對照表 */}
          <Card>
            <CardHeader>
              <CardTitle>逐年報酬表現（年度勝率 {result.summary.yearly_win_rate_pct.toFixed(1)}%）</CardTitle>
            </CardHeader>
            <div className="flex flex-wrap gap-2 px-5 pb-5">
              {yearlyRows.map((row) => (
                <div
                  key={row.year}
                  className={`min-w-[84px] rounded-lg border px-2.5 py-2 text-center font-mono text-xs ${
                    row.ret >= 0
                      ? "border-emerald-500/30 bg-emerald-500/10 text-emerald-300"
                      : "border-rose-500/30 bg-rose-500/10 text-rose-300"
                  }`}
                >
                  <div className="text-[10px] text-slate-400">{row.year}</div>
                  <div className="mt-0.5 font-semibold">{fmtPct(row.ret)}</div>
                </div>
              ))}
            </div>
          </Card>

          {/* 逐筆交易明細表 */}
          <Card>
            <CardHeader>
              <CardTitle>期貨逐筆交易明細（共 {result.trades.length} 筆）</CardTitle>
            </CardHeader>
            <div className="max-h-[420px] overflow-auto px-5 pb-5">
              <table className="w-full text-left text-xs">
                <thead className="sticky top-0 bg-slate-950 text-slate-400">
                  <tr className="border-b border-white/10">
                    <th className="py-2 pr-2">#</th>
                    <th className="py-2 pr-2">方向</th>
                    <th className="py-2 pr-2">進場日</th>
                    <th className="py-2 pr-2">出場日</th>
                    <th className="py-2 pr-2 text-right">進場價</th>
                    <th className="py-2 pr-2 text-right">出場價</th>
                    <th className="py-2 pr-2 text-right">最大口數</th>
                    <th className="py-2 pr-2 text-right">峰值槓桿</th>
                    <th className="py-2 pr-2 text-right">單筆損益</th>
                    <th className="py-2 pr-2 text-right">淨值報酬%</th>
                    <th className="py-2 pr-2 text-right">持有日</th>
                    <th className="py-2">出場原因</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-white/5 font-mono">
                  {result.trades.map((t, idx) => (
                    <tr key={`${t.entry_time_ms}-${idx}`} className="hover:bg-white/5">
                      <td className="py-1.5 pr-2 text-slate-500">{idx + 1}</td>
                      <td className="py-1.5 pr-2">
                        <span
                          className={`rounded px-1.5 py-0.5 text-[10px] font-semibold ${
                            t.side === "long" ? "bg-emerald-500/20 text-emerald-300" : "bg-sky-500/20 text-sky-300"
                          }`}
                        >
                          {t.side === "long" ? "做多" : "放空"}
                        </span>
                      </td>
                      <td className="py-1.5 pr-2 text-slate-300">{fmtDate(t.entry_time_ms)}</td>
                      <td className="py-1.5 pr-2 text-slate-300">{fmtDate(t.exit_time_ms)}</td>
                      <td className="py-1.5 pr-2 text-right text-slate-200">{t.entry_price.toFixed(1)}</td>
                      <td className="py-1.5 pr-2 text-right text-slate-200">{t.exit_price.toFixed(1)}</td>
                      <td className="py-1.5 pr-2 text-right text-sky-300">{t.max_contracts} 口</td>
                      <td className="py-1.5 pr-2 text-right text-amber-300">{t.peak_leverage.toFixed(2)}x</td>
                      <td className={`py-1.5 pr-2 text-right ${t.pnl >= 0 ? "text-emerald-300" : "text-rose-400"}`}>
                        {fmtMoney(t.pnl, result.spec.currency || (isTAIFEXContract(result.spec.symbol) || result.spec.symbol === "NYF_0050" ? "TWD" : "USD"))}
                      </td>
                      <td
                        className={`py-1.5 pr-2 text-right font-semibold ${
                          t.return_on_eq_pct >= 0 ? "text-emerald-300" : "text-rose-400"
                        }`}
                      >
                        {fmtPct(t.return_on_eq_pct)}
                      </td>
                      <td className="py-1.5 pr-2 text-right text-slate-400">{t.hold_bars}</td>
                      <td className="py-1.5 font-sans text-slate-400">{t.exit_reason}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </Card>
        </>
      )}
    </div>
  );
}
