import { useEffect, useMemo, useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { AlertTriangle, BookmarkPlus, CheckCircle2, Flame, Play, ShieldCheck } from "lucide-react";
import {
  Area,
  AreaChart,
  Bar,
  CartesianGrid,
  ComposedChart,
  Line,
  LineChart,
  ReferenceLine,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis
} from "recharts";
import {
  formatModelSelectLabel,
  resonanceApi,
  type ResonanceFuturesBacktestRequest,
  type ResonanceFuturesBacktestResponse,
  type ResonanceFuturesBar,
  type ResonanceFuturesContractType,
  type ResonanceFuturesEquityPoint,
  type ResonanceFuturesExecMode,
  type ResonanceFuturesModelMode,
  type ResonanceFuturesSizingParams,
  type ResonanceFuturesTradeRecord,
  type ResonanceSavedModel
} from "../../shared/services/resonance";
import { Button } from "../../shared/ui/Button";
import { Card, CardHeader, CardTitle } from "../../shared/ui/Card";
import { ChartRangeSlider, type ChartRange } from "../../shared/ui/ChartRangeSlider";

const inputClass =
  "min-h-9 w-full rounded-lg border border-white/10 bg-slate-950/75 px-3 text-sm text-slate-100 outline-none focus:border-teal-400/60";
const labelClass = "mb-1 block text-xs font-medium text-slate-400";

function fmtDate(ms: number) {
  return new Date(ms).toISOString().slice(0, 10);
}

function fmtPct(v: number, signed = true) {
  if (!Number.isFinite(v)) return "-";
  return `${signed && v > 0 ? "+" : ""}${v.toFixed(2)}%`;
}

function fmtTWD(v: number) {
  if (!Number.isFinite(v)) return "-";
  return `${Math.round(v).toLocaleString("zh-TW")} 元`;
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
  equity,
  trades,
  symbol,
  range,
  onRangeChange
}: {
  bars: ResonanceFuturesBar[];
  equity: ResonanceFuturesEquityPoint[];
  trades: ResonanceFuturesTradeRecord[];
  symbol: string;
  range: ChartRange | null;
  onRangeChange: (next: ChartRange) => void;
}) {
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);
  const [dragStartIdx, setDragStartIdx] = useState<number | null>(null);
  const [dragCurrIdx, setDragCurrIdx] = useState<number | null>(null);

  const start = range?.start ?? 0;
  const end = range?.end ?? Math.max(0, bars.length - 1);
  const visibleBars = bars.slice(start, end + 1);

  const eqByTime = useMemo(() => {
    const m = new Map<number, ResonanceFuturesEquityPoint>();
    for (const pt of equity) m.set(pt.time_ms, pt);
    return m;
  }, [equity]);

  const timeToIdx = useMemo(() => {
    const m = new Map<number, number>();
    bars.forEach((b, i) => m.set(b.time_ms, i));
    return m;
  }, [bars]);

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
          detail: `平倉 @ ${t.exit_price.toFixed(1)}・損益 ${fmtTWD(t.pnl)} (${pctStr})・持有 ${t.hold_bars} 日・${t.exit_reason}`
        });
      }
    }
    return out;
  }, [trades, timeToIdx, start, end]);

  const markerMap = useMemo(() => {
    const m = new Map<number, FuturesTradeMarker[]>();
    for (const mk of tradeMarkers) {
      const list = m.get(mk.index) ?? [];
      list.push(mk);
      m.set(mk.index, list);
    }
    return m;
  }, [tradeMarkers]);

  if (visibleBars.length === 0) return null;

  const width = 1000;
  const height = 340;
  const padL = 56;
  const padR = 16;
  const padT = 18;
  const padB = 26;
  const plotW = width - padL - padR;
  const plotH = height - padT - padB;

  let minP = Infinity;
  let maxP = -Infinity;
  for (const b of visibleBars) {
    if (b.low < minP) minP = b.low;
    if (b.high > maxP) maxP = b.high;
  }
  const pPad = (maxP - minP) * 0.06 || 1;
  minP -= pPad;
  maxP += pPad;

  const xOf = (localIdx: number) =>
    visibleBars.length <= 1 ? padL + plotW / 2 : padL + (localIdx / (visibleBars.length - 1)) * plotW;
  const yOf = (price: number) => padT + ((maxP - price) / (maxP - minP)) * plotH;

  const candleW = Math.max(1.2, Math.min(8, (plotW / Math.max(1, visibleBars.length)) * 0.65));
  const useLineOnly = visibleBars.length > 420;

  const linePath = useMemo(() => {
    if (!useLineOnly) return "";
    return visibleBars
      .map((b, i) => `${i === 0 ? "M" : "L"}${xOf(i).toFixed(1)},${yOf(b.close).toFixed(1)}`)
      .join(" ");
  }, [visibleBars, useLineOnly, minP, maxP]);

  const activeBar = hoverIdx !== null ? visibleBars[hoverIdx] : visibleBars[visibleBars.length - 1];
  const activeGlobalIdx = hoverIdx !== null ? start + hoverIdx : end;
  const activeEq = activeBar ? eqByTime.get(activeBar.time_ms) : undefined;
  const activeMarkers = markerMap.get(activeGlobalIdx) ?? [];

  const handleMouseMove = (e: React.MouseEvent<SVGSVGElement>) => {
    const rect = e.currentTarget.getBoundingClientRect();
    const relX = ((e.clientX - rect.left) / rect.width) * width;
    const clamped = Math.max(padL, Math.min(width - padR, relX));
    const ratio = (clamped - padL) / plotW;
    const localIdx = Math.max(0, Math.min(visibleBars.length - 1, Math.round(ratio * (visibleBars.length - 1))));
    setHoverIdx(localIdx);
    if (dragStartIdx !== null) {
      setDragCurrIdx(localIdx);
    }
  };

  const handleMouseDown = () => {
    if (hoverIdx !== null) {
      setDragStartIdx(hoverIdx);
      setDragCurrIdx(hoverIdx);
    }
  };

  const handleMouseUp = () => {
    if (dragStartIdx !== null && dragCurrIdx !== null) {
      const a = Math.min(dragStartIdx, dragCurrIdx);
      const b = Math.max(dragStartIdx, dragCurrIdx);
      if (b - a >= 5) {
        onRangeChange({ start: start + a, end: start + b });
      }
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
      <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-slate-300">
        <div className="flex flex-wrap items-center gap-3">
          <span className="font-semibold text-teal-300">{symbol} 日盤行情</span>
          {activeBar && (
            <>
              <span className="font-mono text-slate-400">{fmtDate(activeBar.time_ms)}</span>
              <span>開 {activeBar.open.toFixed(1)}</span>
              <span>高 {activeBar.high.toFixed(1)}</span>
              <span>低 {activeBar.low.toFixed(1)}</span>
              <span className="font-semibold text-slate-100">收 {activeBar.close.toFixed(1)}</span>
              {activeBar.ah_open ? (
                <span className="text-violet-300">夜開 {activeBar.ah_open.toFixed(1)}</span>
              ) : null}
              {activeEq && (
                <>
                  <span className="text-sky-300">
                    持倉 {activeEq.contracts > 0 ? `+${activeEq.contracts}` : activeEq.contracts} 口
                  </span>
                  <span className="text-amber-300">槓桿 {activeEq.float_leverage.toFixed(2)}x</span>
                  <span className={activeEq.maint_ratio < 1.0 ? "font-bold text-rose-400" : "text-emerald-300"}>
                    維持率 {activeEq.maint_ratio >= 90 ? "空手" : `${activeEq.maint_ratio.toFixed(2)}x`}
                  </span>
                </>
              )}
            </>
          )}
        </div>
        <span className="text-[11px] text-slate-500">拖曳圖面可全圖連動放大・標註顯示口數與單筆損益%</span>
      </div>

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

      <div className="overflow-hidden rounded-xl border border-white/10 bg-slate-950/70">
        <svg
          viewBox={`0 0 ${width} ${height}`}
          className="h-[340px] w-full select-none"
          onMouseMove={handleMouseMove}
          onMouseDown={handleMouseDown}
          onMouseUp={handleMouseUp}
          onMouseLeave={() => {
            setHoverIdx(null);
            setDragStartIdx(null);
            setDragCurrIdx(null);
          }}
        >
          {yTicks.map((v, i) => (
            <g key={i}>
              <line x1={padL} y1={yOf(v)} x2={width - padR} y2={yOf(v)} stroke="#1e293b" strokeDasharray="3 3" />
              <text x={padL - 6} y={yOf(v) + 4} textAnchor="end" fontSize="10" fill="#64748b">
                {v >= 1000 ? Math.round(v) : v.toFixed(1)}
              </text>
            </g>
          ))}

          {xTickIndices.map((idx, i) => (
            <text key={i} x={xOf(idx)} y={height - 8} textAnchor="middle" fontSize="10" fill="#64748b">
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

          {/* Trade markers (show labels cleanly when visible trades <= 65, dots always) */}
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

          {dragStartIdx !== null && dragCurrIdx !== null && (
            <rect
              x={xOf(Math.min(dragStartIdx, dragCurrIdx))}
              y={padT}
              width={Math.abs(xOf(dragCurrIdx) - xOf(dragStartIdx))}
              height={plotH}
              fill="#14b8a6"
              opacity="0.18"
            />
          )}

          {hoverIdx !== null && (
            <line
              x1={xOf(hoverIdx)}
              y1={padT}
              x2={xOf(hoverIdx)}
              y2={height - padB}
              stroke="#94a3b8"
              strokeWidth="1"
              strokeDasharray="3 3"
              opacity="0.6"
            />
          )}
        </svg>
      </div>
    </div>
  );
}

export function FuturesBacktestPage({
  savedModels,
  mode = "strategy",
  pendingConfig,
  onClearPendingConfig
}: {
  savedModels: ResonanceSavedModel[];
  mode?: "model" | "strategy";
  pendingConfig?: Partial<ResonanceFuturesBacktestRequest> | null;
  onClearPendingConfig?: () => void;
}) {
  const qc = useQueryClient();
  const [contractType, setContractType] = useState<ResonanceFuturesContractType>("TMF");
  const [execMode, setExecMode] = useState<ResonanceFuturesExecMode>("after_hours_open");
  const [initialCapital, setInitialCapital] = useState<number>(1000000);
  const [modelMode, setModelMode] = useState<ResonanceFuturesModelMode>(mode === "model" ? "single" : "quad_futures");
  const [modelId, setModelId] = useState<number>(23);
  const [modelSourceFilter, setModelSourceFilter] = useState<"futures" | "stock" | "all">("futures");
  const [mrBoost, setMrBoost] = useState<number>(0.25);
  const [useMR3, setUseMR3] = useState<boolean>(false);
  const [saveNotice, setSaveNotice] = useState<string | null>(null);

  const [sizing, setSizing] = useState<ResonanceFuturesSizingParams>({
    vol_lookback: 20,
    target_vol_pct: 55,
    max_long_lev: 3.0,
    max_short_lev: 2.0,
    short_lev_scale: 0.7,
    pyramid_mult: 8.0,
    rebal_deadband: 0.15,
    dn_vol_brake_lb: 10,
    dn_vol_brake_pct: 40,
    min_conviction: 0.15,
    dd_gov_floor_pct: 0,
    dd_gov_power: 1.5
  });

  const [startDate, setStartDate] = useState<string>("2017-05-16");
  const [endDate, setEndDate] = useState<string>("");
  const [equityScale, setEquityScale] = useState<"pct" | "log">("log");
  const [result, setResult] = useState<ResonanceFuturesBacktestResponse | null>(null);
  const [range, setRange] = useState<ChartRange | null>(null);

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
    }
  }, [mode, modelMode]);

  const saveStrategyMutation = useMutation({
    mutationFn: () => {
      const defaultName =
        modelMode === "quad_futures"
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
        notes: `目標年化波動 ${sizing.target_vol_pct}% / 多上限 ${sizing.max_long_lev}x / 空上限 ${sizing.max_short_lev}x / 加碼 ${sizing.pyramid_mult}`,
        tags: `futures,${contractType.toLowerCase()},${modelMode}`,
        asset_target: "futures",
        config: {
          contract_type: contractType,
          exec_mode: contractType === "NYF_0050" ? "next_day_open" : execMode,
          initial_capital: initialCapital,
          model_mode: modelMode,
          model_id: modelId,
          mr_boost: mrBoost,
          use_mr3: useMR3,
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
        ct === "NYF_0050" ? "next_day_open" : (override?.exec_mode ?? execMode);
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
        sizing: override?.sizing ?? sizing,
        start_time_ms: sMs,
        end_time_ms: eMs
      };
      return resonanceApi.futuresBacktest(payload);
    },
    onSuccess: (data) => {
      setResult(data);
      setRange({ start: 0, end: Math.max(0, data.bars.length - 1) });
    }
  });

  useEffect(() => {
    if (!pendingConfig) return;
    const ct = (pendingConfig.contract_type as ResonanceFuturesContractType) || "TMF";
    const em: ResonanceFuturesExecMode =
      ct === "NYF_0050" ? "next_day_open" : ((pendingConfig.exec_mode as ResonanceFuturesExecMode) || "next_day_open");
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
  }, [pendingConfig]);

  const applyPreset = (
    name:
      | "quad_strict_day"
      | "quad_agg_night"
      | "quad_agg_0050"
      | "tmf_h6_night"
      | "tmf_tri_night"
      | "tmf_h6_day_full"
      | "nyf_0050_h6"
  ) => {
    if (name === "quad_strict_day") {
      const sz: ResonanceFuturesSizingParams = {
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
      setContractType("TMF");
      setExecMode("next_day_open");
      setInitialCapital(1000000);
      setModelMode("quad_futures");
      setMrBoost(0.25);
      setUseMR3(false);
      setSizing(sz);
      setStartDate("2005-01-01");
      setEndDate("");
      runMutation.mutate({
        contract_type: "TMF",
        exec_mode: "next_day_open",
        initial_capital: 1000000,
        model_mode: "quad_futures",
        mr_boost: 0.25,
        use_mr3: false,
        sizing: sz,
        start_time_ms: new Date("2005-01-01T00:00:00Z").getTime(),
        end_time_ms: undefined
      });
    } else if (name === "quad_agg_night") {
      const sz: ResonanceFuturesSizingParams = {
        vol_lookback: 20,
        target_vol_pct: 120,
        max_long_lev: 6.0,
        max_short_lev: 3.5,
        short_lev_scale: 0.75,
        pyramid_mult: 12.0,
        rebal_deadband: 0.15,
        dn_vol_brake_lb: 8,
        dn_vol_brake_pct: 65,
        min_conviction: 0.12,
        dd_gov_floor_pct: 0,
        dd_gov_power: 1.5
      };
      setContractType("TMF");
      setExecMode("after_hours_open");
      setInitialCapital(1000000);
      setModelMode("quad_futures");
      setMrBoost(0.25);
      setUseMR3(false);
      setSizing(sz);
      setStartDate("2017-05-16");
      setEndDate("");
      runMutation.mutate({
        contract_type: "TMF",
        exec_mode: "after_hours_open",
        initial_capital: 1000000,
        model_mode: "quad_futures",
        mr_boost: 0.25,
        use_mr3: false,
        sizing: sz,
        start_time_ms: new Date("2017-05-16T00:00:00Z").getTime(),
        end_time_ms: undefined
      });
    } else if (name === "quad_agg_0050") {
      const sz: ResonanceFuturesSizingParams = {
        vol_lookback: 20,
        target_vol_pct: 120,
        max_long_lev: 6.0,
        max_short_lev: 3.5,
        short_lev_scale: 0.75,
        pyramid_mult: 12.0,
        rebal_deadband: 0.15,
        dn_vol_brake_lb: 8,
        dn_vol_brake_pct: 65,
        min_conviction: 0.12,
        dd_gov_floor_pct: 0,
        dd_gov_power: 1.5
      };
      setContractType("NYF_0050");
      setExecMode("next_day_open");
      setInitialCapital(3000000);
      setModelMode("quad_futures");
      setMrBoost(0.25);
      setUseMR3(false);
      setSizing(sz);
      setStartDate("2005-01-01");
      setEndDate("");
      runMutation.mutate({
        contract_type: "NYF_0050",
        exec_mode: "next_day_open",
        initial_capital: 3000000,
        model_mode: "quad_futures",
        mr_boost: 0.25,
        use_mr3: false,
        sizing: sz,
        start_time_ms: new Date("2005-01-01T00:00:00Z").getTime(),
        end_time_ms: undefined
      });
    } else if (name === "tmf_h6_night") {
      const sz: ResonanceFuturesSizingParams = {
        vol_lookback: 20,
        target_vol_pct: 55,
        max_long_lev: 3.0,
        max_short_lev: 2.0,
        short_lev_scale: 0.7,
        pyramid_mult: 8.0,
        rebal_deadband: 0.15,
        dn_vol_brake_lb: 10,
        dn_vol_brake_pct: 40,
        min_conviction: 0.15,
        dd_gov_floor_pct: 0,
        dd_gov_power: 1.5
      };
      setContractType("TMF");
      setExecMode("after_hours_open");
      setInitialCapital(1000000);
      setModelMode("single");
      setModelId(21);
      setSizing(sz);
      setStartDate("2017-05-16");
      setEndDate("");
      runMutation.mutate({
        contract_type: "TMF",
        exec_mode: "after_hours_open",
        initial_capital: 1000000,
        model_mode: "single",
        model_id: 21,
        sizing: sz,
        start_time_ms: new Date("2017-05-16T00:00:00Z").getTime(),
        end_time_ms: undefined
      });
    } else if (name === "tmf_tri_night") {
      const sz: ResonanceFuturesSizingParams = {
        vol_lookback: 20,
        target_vol_pct: 45,
        max_long_lev: 2.5,
        max_short_lev: 1.5,
        short_lev_scale: 0.7,
        pyramid_mult: 4.0,
        rebal_deadband: 0.15,
        dn_vol_brake_lb: 10,
        dn_vol_brake_pct: 45,
        min_conviction: 0.15,
        dd_gov_floor_pct: 0,
        dd_gov_power: 1.5
      };
      setContractType("TMF");
      setExecMode("after_hours_open");
      setInitialCapital(1000000);
      setModelMode("tri_engine");
      setMrBoost(0.35);
      setUseMR3(false);
      setSizing(sz);
      setStartDate("2017-05-16");
      setEndDate("");
      runMutation.mutate({
        contract_type: "TMF",
        exec_mode: "after_hours_open",
        initial_capital: 1000000,
        model_mode: "tri_engine",
        mr_boost: 0.35,
        use_mr3: false,
        sizing: sz,
        start_time_ms: new Date("2017-05-16T00:00:00Z").getTime(),
        end_time_ms: undefined
      });
    } else if (name === "tmf_h6_day_full") {
      const sz: ResonanceFuturesSizingParams = {
        vol_lookback: 20,
        target_vol_pct: 55,
        max_long_lev: 3.0,
        max_short_lev: 2.0,
        short_lev_scale: 0.7,
        pyramid_mult: 8.0,
        rebal_deadband: 0.15,
        dn_vol_brake_lb: 10,
        dn_vol_brake_pct: 40,
        min_conviction: 0.15,
        dd_gov_floor_pct: 0,
        dd_gov_power: 1.5
      };
      setContractType("TMF");
      setExecMode("next_day_open");
      setInitialCapital(1000000);
      setModelMode("single");
      setModelId(21);
      setSizing(sz);
      setStartDate("2016-01-01");
      setEndDate("");
      runMutation.mutate({
        contract_type: "TMF",
        exec_mode: "next_day_open",
        initial_capital: 1000000,
        model_mode: "single",
        model_id: 21,
        sizing: sz,
        start_time_ms: new Date("2016-01-01T00:00:00Z").getTime(),
        end_time_ms: undefined
      });
    } else {
      const sz: ResonanceFuturesSizingParams = {
        vol_lookback: 20,
        target_vol_pct: 50,
        max_long_lev: 2.5,
        max_short_lev: 1.5,
        short_lev_scale: 0.7,
        pyramid_mult: 6.0,
        rebal_deadband: 0.2,
        dn_vol_brake_lb: 10,
        dn_vol_brake_pct: 45,
        min_conviction: 0.15,
        dd_gov_floor_pct: 0,
        dd_gov_power: 1.5
      };
      setContractType("NYF_0050");
      setExecMode("next_day_open");
      setInitialCapital(3000000);
      setModelMode("single");
      setModelId(21);
      setSizing(sz);
      setStartDate("2016-01-01");
      setEndDate("");
      runMutation.mutate({
        contract_type: "NYF_0050",
        exec_mode: "next_day_open",
        initial_capital: 3000000,
        model_mode: "single",
        model_id: 21,
        sizing: sz,
        start_time_ms: new Date("2016-01-01T00:00:00Z").getTime(),
        end_time_ms: undefined
      });
    }
  };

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
          date: fmtDate(pt.time_ms),
          equityVal: equityScale === "log" ? Number(Math.max(0.01, mult).toFixed(4)) : Number(((mult - 1) * 100).toFixed(2)),
          equityTwd: Math.round(pt.equity),
          contracts: pt.contracts,
          floatLev: Number(pt.float_leverage.toFixed(2)),
          maintRatio: pt.maint_ratio >= 20 ? 10 : Number(pt.maint_ratio.toFixed(2)),
          rawMaint: pt.maint_ratio,
          drawdown: Number(pt.drawdown_pct.toFixed(2))
        };
      });
  }, [result, rangeStartMs, rangeEndMs, equityScale]);

  const yearlyRows = useMemo(() => {
    if (!result?.yearly) return [];
    return Object.entries(result.yearly)
      .map(([yr, ret]) => ({ year: yr, ret }))
      .sort((a, b) => Number(a.year) - Number(b.year));
  }, [result]);

  const optionBPass = result ? result.summary.margin_call_days === 0 && !result.summary.blown_up && result.summary.min_maint_ratio >= 1.0 : true;

  return (
    <div className="space-y-4">
      <Card>
        <CardHeader>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <CardTitle className="flex items-center gap-2">
                <Flame className="h-4 w-4 text-amber-400" />
                {mode === "model"
                  ? "期貨單模型回測（離散整數口數・浮動槓桿）"
                  : "期貨策略回測（多引擎合成・離散口數・日夜盤分離）"}
              </CardTitle>
              <p className="mt-1 text-xs text-slate-400">
                嚴格日線（1d）收盤訊號、真實整數口數加減碼、期交所稅費滑價與換月價差扣算，並逐日以盤中極值檢核 Option B 零追繳防線（維持率永不低於 1.0x）。
              </p>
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

        <div className="space-y-4 px-5 pb-5">
          {saveNotice && (
            <div className="flex items-center justify-between rounded-lg border border-teal-500/40 bg-teal-500/10 px-3 py-2 text-xs text-teal-200">
              <span>{saveNotice}</span>
              <button type="button" className="text-teal-300 hover:underline" onClick={() => setSaveNotice(null)}>
                關閉
              </button>
            </div>
          )}
          {/* 快速範例列（僅策略回測顯示） */}
          {mode === "strategy" && (
          <div className="flex flex-wrap items-center gap-2 rounded-xl border border-amber-500/20 bg-amber-500/5 px-3 py-2 text-xs">
            <span className="font-semibold text-amber-300">一鍵套用驗證組合：</span>
            <button
              type="button"
              onClick={() => applyPreset("quad_strict_day")}
              className="rounded-lg border border-emerald-400/50 bg-emerald-500/15 px-2.5 py-1 font-medium text-emerald-200 hover:bg-emerald-500/25"
            >
              四引擎期貨・穩健檔 (上限 4x・2005~今)
            </button>
            <button
              type="button"
              onClick={() => applyPreset("quad_agg_night")}
              className="rounded-lg border border-rose-400/50 bg-rose-500/15 px-2.5 py-1 font-medium text-rose-200 hover:bg-rose-500/25"
            >
              四引擎期貨・積極檔 (上限 6x・夜盤 15:00)
            </button>
            <button
              type="button"
              onClick={() => applyPreset("quad_agg_0050")}
              className="rounded-lg border border-violet-400/50 bg-violet-500/15 px-2.5 py-1 font-medium text-violet-200 hover:bg-violet-500/25"
            >
              四引擎期貨・0050股期 (上限 6x・2005~今)
            </button>
            <button
              type="button"
              onClick={() => applyPreset("tmf_h6_night")}
              className="rounded-lg border border-amber-400/30 bg-slate-900/80 px-2.5 py-1 text-amber-200 hover:bg-amber-500/20"
            >
              微台 TMF・H6-Pro (股票模型跨界・夜盤)
            </button>
            <button
              type="button"
              onClick={() => applyPreset("tmf_tri_night")}
              className="rounded-lg border border-teal-400/30 bg-slate-900/80 px-2.5 py-1 text-teal-200 hover:bg-teal-500/20"
            >
              微台 TMF・三引擎融合 (股票模型跨界・夜盤)
            </button>
          </div>
          )}

          {/* 第一排：契約、執行時點、初始本金、訊號來源 */}
          <div className="grid grid-cols-1 gap-3 md:grid-cols-2 lg:grid-cols-5">
            <div>
              <label className={labelClass}>期貨契約規格（真實離散口數）</label>
              <select
                className={inputClass}
                value={contractType}
                onChange={(e) => {
                  const next = e.target.value as ResonanceFuturesContractType;
                  setContractType(next);
                  if (next === "NYF_0050") {
                    setExecMode("next_day_open");
                    if (initialCapital < 2500000) setInitialCapital(3000000);
                  }
                }}
              >
                <option value="TMF">TMF 微台指 (10 元/點)</option>
                <option value="MTX">MTX 小台指 (50 元/點)</option>
                <option value="TX">TX 大台指 (200 元/點)</option>
                <option value="NYF_0050">NYF 0050 股期 (10,000 股/口)</option>
              </select>
            </div>

            <div>
              <label className={labelClass}>下單執行時點（日夜盤嚴格分離）</label>
              <select
                className={inputClass}
                value={contractType === "NYF_0050" ? "next_day_open" : execMode}
                disabled={contractType === "NYF_0050"}
                onChange={(e) => setExecMode(e.target.value as ResonanceFuturesExecMode)}
              >
                <option value="next_day_open">隔日日盤 08:45 開盤 (純日盤)</option>
                <option value="after_hours_open">當日夜盤 15:00 開盤 (獨立夜盤)</option>
              </select>
            </div>

            <div>
              <label className={labelClass}>初始保證金本金 (TWD)</label>
              <input
                type="number"
                step={100000}
                min={200000}
                className={inputClass}
                value={initialCapital}
                onChange={(e) => setInitialCapital(Math.max(100000, Number(e.target.value) || 1000000))}
              />
            </div>

            {mode === "strategy" && (
            <div>
              <label className={labelClass}>訊號引擎模式</label>
              <select
                className={inputClass}
                value={modelMode}
                onChange={(e) => setModelMode(e.target.value as ResonanceFuturesModelMode)}
              >
                <option value="quad_futures">四引擎期貨專用共鳴 (F1+F2+F3+F4+MR2・&lt;2005訓)</option>
                <option value="tri_engine">三引擎正交融合 (U1+H6P+W6+B2+MR)</option>
                <option value="single">單一保存模型</option>
              </select>
            </div>
            )}

            {modelMode === "single" ? (
              <div className={mode === "model" ? "lg:col-span-2" : ""}>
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
                      [{(m.asset_target || "stock") === "futures" ? "期貨" : "股票"}] #{m.id} {formatModelSelectLabel(m)}
                    </option>
                  ))}
                </select>
              </div>
            ) : (
              <div>
                <label className={labelClass}>均值回歸加碼權重 (MR2 / MR3)</label>
                <div className="flex items-center gap-2">
                  <input
                    type="number"
                    step={0.05}
                    min={0}
                    max={1}
                    className={inputClass}
                    value={mrBoost}
                    onChange={(e) => setMrBoost(Math.max(0, Math.min(1, Number(e.target.value) || 0)))}
                  />
                  <label className="flex shrink-0 items-center gap-1 text-xs text-slate-300">
                    <input
                      type="checkbox"
                      checked={useMR3}
                      onChange={(e) => setUseMR3(e.target.checked)}
                    />
                    MR3
                  </label>
                </div>
              </div>
            )}
          </div>

          {/* 第二排：浮動槓桿與風控參數 */}
          <div className="grid grid-cols-2 gap-3 md:grid-cols-3 lg:grid-cols-6">
            <div>
              <label className={labelClass}>目標年化波動率 (%)</label>
              <input
                type="number"
                step={5}
                min={15}
                max={150}
                className={inputClass}
                value={sizing.target_vol_pct}
                onChange={(e) => setSizing((s) => ({ ...s, target_vol_pct: Number(e.target.value) || 45 }))}
              />
            </div>
            <div>
              <label className={labelClass}>做多最大浮動槓桿 (x)</label>
              <input
                type="number"
                step={0.25}
                min={0.5}
                max={8}
                className={inputClass}
                value={sizing.max_long_lev}
                onChange={(e) => setSizing((s) => ({ ...s, max_long_lev: Number(e.target.value) || 2.5 }))}
              />
            </div>
            <div>
              <label className={labelClass}>做空最大浮動槓桿 (x)</label>
              <input
                type="number"
                step={0.25}
                min={0}
                max={5}
                className={inputClass}
                value={sizing.max_short_lev}
                onChange={(e) => setSizing((s) => ({ ...s, max_short_lev: Number(e.target.value) || 0 }))}
              />
            </div>
            <div>
              <label className={labelClass}>浮盈加碼係數</label>
              <input
                type="number"
                step={1}
                min={0}
                max={15}
                className={inputClass}
                value={sizing.pyramid_mult}
                onChange={(e) => setSizing((s) => ({ ...s, pyramid_mult: Number(e.target.value) || 0 }))}
              />
            </div>
            <div>
              <label className={labelClass}>下行波快煞車門檻 (%)</label>
              <input
                type="number"
                step={5}
                min={0}
                max={100}
                className={inputClass}
                value={sizing.dn_vol_brake_pct}
                onChange={(e) => setSizing((s) => ({ ...s, dn_vol_brake_pct: Number(e.target.value) || 0 }))}
              />
            </div>
            <div>
              <label className={labelClass}>調倉緩衝帶 (Deadband)</label>
              <input
                type="number"
                step={0.05}
                min={0.05}
                max={0.5}
                className={inputClass}
                value={sizing.rebal_deadband}
                onChange={(e) => setSizing((s) => ({ ...s, rebal_deadband: Number(e.target.value) || 0.15 }))}
              />
            </div>
          </div>

          {/* 第三排：回測日期區間 */}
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
                    {result.summary.margin_call_days} 天{result.summary.blown_up ? "・已觸及爆倉！" : ""}），請調降目標波動率或槓桿上限。
                  </span>
                </>
              )}
            </div>
            <div className="font-mono text-[11px] opacity-85">
              {result.spec.symbol} ({result.spec.multiplier.toLocaleString()} 元/點)｜
              {result.spec.exec_mode === "after_hours_open" ? "收盤訊號 → 當日夜盤 15:00 開盤執行" : "收盤訊號 → 隔日日盤 08:45 開盤執行"}
            </div>
          </div>

          {/* 六張核心 KPI 卡 */}
          <div className="grid grid-cols-2 gap-3 md:grid-cols-3 lg:grid-cols-6">
            <div className="rounded-xl border border-white/10 bg-slate-900/60 p-3.5">
              <div className="text-[11px] text-slate-400">年化報酬 / Calmar</div>
              <div className="mt-1 font-mono text-xl font-bold text-teal-300">
                {fmtPct(result.summary.annualized_return_pct)}
              </div>
              <div className="mt-0.5 text-[11px] text-slate-400">
                Calmar {result.summary.calmar_ratio.toFixed(2)}・總報 {fmtPct(result.summary.total_return_pct)}
              </div>
            </div>

            <div className="rounded-xl border border-white/10 bg-slate-900/60 p-3.5">
              <div className="text-[11px] text-slate-400">最大回撤 / 水下期</div>
              <div className="mt-1 font-mono text-xl font-bold text-rose-400">
                {fmtPct(result.summary.max_drawdown_pct)}
              </div>
              <div className="mt-0.5 text-[11px] text-slate-400">
                最長水下 {result.summary.max_underwater_months.toFixed(1)} 月
              </div>
            </div>

            <div className="rounded-xl border border-white/10 bg-slate-900/60 p-3.5">
              <div className="text-[11px] text-slate-400">期末淨值 (TWD)</div>
              <div className="mt-1 font-mono text-lg font-bold text-slate-100">
                {fmtTWD(result.summary.final_equity)}
              </div>
              <div className="mt-0.5 text-[11px] text-slate-400">
                初始 {fmtTWD(result.summary.initial_capital)}
              </div>
            </div>

            <div className="rounded-xl border border-white/10 bg-slate-900/60 p-3.5">
              <div className="text-[11px] text-slate-400">均 / 峰浮動槓桿</div>
              <div className="mt-1 font-mono text-xl font-bold text-amber-300">
                {result.summary.avg_float_lev.toFixed(2)}x
              </div>
              <div className="mt-0.5 text-[11px] text-slate-400">
                峰值 {result.summary.peak_float_lev.toFixed(2)}x
              </div>
            </div>

            <div className="rounded-xl border border-white/10 bg-slate-900/60 p-3.5">
              <div className="text-[11px] text-slate-400">盤中最低維持率</div>
              <div
                className={`mt-1 font-mono text-xl font-bold ${
                  optionBPass ? "text-emerald-300" : "text-rose-400"
                }`}
              >
                {result.summary.min_maint_ratio.toFixed(2)}x
              </div>
              <div className="mt-0.5 text-[11px] text-slate-400">
                追繳 {result.summary.margin_call_days} 天（門檻 1.00x）
              </div>
            </div>

            <div className="rounded-xl border border-white/10 bg-slate-900/60 p-3.5">
              <div className="text-[11px] text-slate-400">交易與摩擦成本</div>
              <div className="mt-1 font-mono text-lg font-bold text-sky-300">
                {result.summary.trade_count} 筆・勝 {result.summary.win_rate_pct.toFixed(1)}%
              </div>
              <div className="mt-0.5 text-[11px] text-slate-400">
                稅費 {fmtTWD(result.summary.total_cost_paid)}・換月 {result.summary.roll_count} 次
              </div>
            </div>
          </div>

          {/* 全圖連動縮放滑桿 + K 線與進出標註圖 */}
          <Card>
            <CardHeader>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <CardTitle>全區連動行情、離散口數進出標註與浮動槓桿分析</CardTitle>
                <div className="flex items-center gap-1.5 text-xs">
                  <button
                    type="button"
                    onClick={() => setEquityScale("pct")}
                    className={`rounded px-2.5 py-1 ${
                      equityScale === "pct"
                        ? "bg-teal-500/20 text-teal-200 ring-1 ring-teal-400/40"
                        : "bg-slate-900 text-slate-400"
                    }`}
                  >
                    線性報酬 %
                  </button>
                  <button
                    type="button"
                    onClick={() => setEquityScale("log")}
                    className={`rounded px-2.5 py-1 ${
                      equityScale === "log"
                        ? "bg-teal-500/20 text-teal-200 ring-1 ring-teal-400/40"
                        : "bg-slate-900 text-slate-400"
                    }`}
                  >
                    對數淨值 Log
                  </button>
                </div>
              </div>
            </CardHeader>

            <div className="space-y-5 px-5 pb-5">
              {range && result.bars.length > 0 && (
                <ChartRangeSlider
                  total={result.bars.length}
                  range={range}
                  startLabel={fmtDate(result.bars[Math.max(0, Math.min(result.bars.length - 1, range.start))].time_ms)}
                  endLabel={fmtDate(result.bars[Math.max(0, Math.min(result.bars.length - 1, range.end))].time_ms)}
                  onChange={setRange}
                  onReset={() => setRange({ start: 0, end: result.bars.length - 1 })}
                />
              )}

              <FuturesKlineChart
                bars={result.bars}
                equity={result.equity}
                trades={result.trades}
                symbol={result.spec.symbol}
                range={range}
                onRangeChange={setRange}
              />

              {/* 權益曲線 */}
              <div>
                <div className="mb-1 text-xs font-medium text-slate-400">
                  帳戶權益曲線（{equityScale === "log" ? "對數倍數 1.0x 起" : "累積報酬 %"}・全圖連動）
                </div>
                <div className="h-[220px] w-full rounded-xl border border-white/10 bg-slate-950/60 p-2">
                  <ResponsiveContainer width="100%" height="100%">
                    <LineChart data={chartSeries} syncId="futures-bt">
                      <CartesianGrid stroke="#1e293b" strokeDasharray="3 3" />
                      <XAxis dataKey="date" tick={{ fill: "#64748b", fontSize: 10 }} minTickGap={40} />
                      <YAxis
                        scale={equityScale === "log" ? "log" : "auto"}
                        domain={equityScale === "log" ? ["auto", "auto"] : ["auto", "auto"]}
                        tick={{ fill: "#64748b", fontSize: 10 }}
                        tickFormatter={(v: number) => (equityScale === "log" ? `${v.toFixed(1)}x` : `${v.toFixed(0)}%`)}
                        width={58}
                      />
                      <Tooltip
                        contentStyle={{ backgroundColor: "#0f172a", border: "1px solid #334155", fontSize: 12 }}
                        formatter={(_val: unknown, _name: unknown, item: { payload?: { equityTwd?: number; equityVal?: number } }) => [
                          `${fmtTWD(item?.payload?.equityTwd ?? 0)} (${equityScale === "log" ? `${(item?.payload?.equityVal ?? 1).toFixed(2)}x` : `${(item?.payload?.equityVal ?? 0).toFixed(1)}%`})`,
                          "帳戶淨值"
                        ]}
                      />
                      <Line type="monotone" dataKey="equityVal" stroke="#2dd4bf" strokeWidth={2} dot={false} />
                    </LineChart>
                  </ResponsiveContainer>
                </div>
              </div>

              {/* 每日真實離散口數與浮動槓桿雙軸圖 */}
              <div>
                <div className="mb-1 text-xs font-medium text-slate-400">
                  每日實際持倉口數（有號整數口，左軸）與浮動槓桿倍率（右軸）
                </div>
                <div className="h-[200px] w-full rounded-xl border border-white/10 bg-slate-950/60 p-2">
                  <ResponsiveContainer width="100%" height="100%">
                    <ComposedChart data={chartSeries} syncId="futures-bt">
                      <CartesianGrid stroke="#1e293b" strokeDasharray="3 3" />
                      <XAxis dataKey="date" tick={{ fill: "#64748b", fontSize: 10 }} minTickGap={40} />
                      <YAxis yAxisId="left" tick={{ fill: "#38bdf8", fontSize: 10 }} width={46} />
                      <YAxis
                        yAxisId="right"
                        orientation="right"
                        tick={{ fill: "#f59e0b", fontSize: 10 }}
                        tickFormatter={(v: number) => `${v.toFixed(1)}x`}
                        width={42}
                      />
                      <Tooltip
                        contentStyle={{ backgroundColor: "#0f172a", border: "1px solid #334155", fontSize: 12 }}
                      />
                      <ReferenceLine yAxisId="left" y={0} stroke="#475569" />
                      <Bar yAxisId="left" dataKey="contracts" name="持倉口數" fill="#38bdf8" opacity={0.65} />
                      <Line
                        yAxisId="right"
                        type="stepAfter"
                        dataKey="floatLev"
                        name="浮動槓桿 (x)"
                        stroke="#f59e0b"
                        strokeWidth={1.6}
                        dot={false}
                      />
                    </ComposedChart>
                  </ResponsiveContainer>
                </div>
              </div>

              {/* 盤中最低維持率（含 1.0x 追繳警戒線）與水下回撤 */}
              <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
                <div>
                  <div className="mb-1 flex items-center gap-1.5 text-xs font-medium text-slate-400">
                    <ShieldCheck className="h-3.5 w-3.5 text-emerald-400" />
                    盤中最低維持率（紅線 1.0x = 追繳門檻，上限截斷 10x 顯示）
                  </div>
                  <div className="h-[180px] w-full rounded-xl border border-white/10 bg-slate-950/60 p-2">
                    <ResponsiveContainer width="100%" height="100%">
                      <LineChart data={chartSeries} syncId="futures-bt">
                        <CartesianGrid stroke="#1e293b" strokeDasharray="3 3" />
                        <XAxis dataKey="date" tick={{ fill: "#64748b", fontSize: 10 }} minTickGap={40} />
                        <YAxis domain={[0, 10]} tick={{ fill: "#64748b", fontSize: 10 }} tickFormatter={(v: number) => `${v}x`} width={38} />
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
                        <Line type="monotone" dataKey="maintRatio" stroke="#34d399" strokeWidth={1.5} dot={false} />
                      </LineChart>
                    </ResponsiveContainer>
                  </div>
                </div>

                <div>
                  <div className="mb-1 text-xs font-medium text-slate-400">水下回撤曲線 (%)</div>
                  <div className="h-[180px] w-full rounded-xl border border-white/10 bg-slate-950/60 p-2">
                    <ResponsiveContainer width="100%" height="100%">
                      <AreaChart data={chartSeries} syncId="futures-bt">
                        <CartesianGrid stroke="#1e293b" strokeDasharray="3 3" />
                        <XAxis dataKey="date" tick={{ fill: "#64748b", fontSize: 10 }} minTickGap={40} />
                        <YAxis tick={{ fill: "#64748b", fontSize: 10 }} tickFormatter={(v: number) => `${v}%`} width={44} />
                        <Tooltip
                          contentStyle={{ backgroundColor: "#0f172a", border: "1px solid #334155", fontSize: 12 }}
                          formatter={(v: number) => [`${v.toFixed(2)}%`, "回撤"]}
                        />
                        <Area type="monotone" dataKey="drawdown" stroke="#f43f5e" fill="#f43f5e" fillOpacity={0.22} />
                      </AreaChart>
                    </ResponsiveContainer>
                  </div>
                </div>
              </div>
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
                        {fmtTWD(t.pnl)}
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
