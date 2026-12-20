import { useEffect, useMemo, useRef, useState } from "react";
import { useContainerWidth } from "../../shared/lib/useContainerWidth";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Award, BookmarkPlus, Compass, Layers, Lock, Play, Radar, Unlock } from "lucide-react";
import { ModelDepartmentPanel } from "./ModelDepartmentPanel";
import { StrategyDepartmentPanel } from "./StrategyDepartmentPanel";
import { StrategyBacktestPage } from "./StrategyBacktestPage";
import { UnderwaterChart } from "./UnderwaterChart";
import { MarketSourcePicker } from "./MarketSourcePicker";
import { ModelRuleTransparencyCard } from "./ModelRuleTransparencyCard";
import {
  Area,
  AreaChart,
  CartesianGrid,
  Line,
  LineChart as RechartsLineChart,
  ReferenceLine,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis
} from "recharts";
import { KeepAlivePane, useRouteTabScroll } from "../../shared/lib/keepAlive";
import { marketSourceKey } from "../../shared/lib/marketChartSources";
import { marketDataApi, type MarketChartSource } from "../../shared/services/marketData";
import {
  defaultResonanceParams,
  formatModelSelectLabel,
  formatUnderwaterDuration,
  resonanceApi,
  type ResonanceBacktestResponse,
  type ResonanceChartBar,
  type ResonanceParams,
  type ResonancePortfolioStrategy,
  type ResonanceRebalanceMode,
  type ResonanceSavedModel,
  type ResonanceSignalMarker,
  type ResonanceTradeRecord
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

const signalMeta: Record<ResonanceSignalMarker["type"], { label: string; color: string; short: string }> = {
  left_buy: { label: "左側博弈", color: "#ef4444", short: "左買" },
  right_entry: { label: "右側多進", color: "#f59e0b", short: "右進" },
  long_exit: { label: "做多賣出", color: "#fb923c", short: "多出" },
  right_exit: { label: "右側空進", color: "#3b82f6", short: "空進" },
  short_cover: { label: "做空回補", color: "#2dd4bf", short: "空補" },
  left_sell: { label: "左側見頂", color: "#22c55e", short: "左頂" }
};

type TradeChartMarker = {
  index: number;
  kind: "long_entry" | "short_entry" | "exit_win" | "exit_loss" | "exit_stop";
  price: number;
  short: string;
  color: string;
  detail: string;
};

function ResonanceSignalChart({
  bars,
  signals,
  trades,
  equity,
  showBoll,
  range,
  activeDate,
  isLocked,
  onRangeChange,
  onHoverDate,
  onToggleLockDate
}: {
  bars: ResonanceChartBar[];
  signals: ResonanceSignalMarker[];
  trades: ResonanceTradeRecord[];
  equity: ResonanceBacktestResponse["equity"];
  showBoll: boolean;
  range: ChartRange | null;
  activeDate?: string | null;
  isLocked?: boolean;
  onRangeChange: (next: ChartRange) => void;
  onHoverDate?: (date: string | null) => void;
  onToggleLockDate?: (date: string) => void;
}) {
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);
  const [dragStartIdx, setDragStartIdx] = useState<number | null>(null);
  const [dragCurrIdx, setDragCurrIdx] = useState<number | null>(null);
  const [markerMode, setMarkerMode] = useState<"trades" | "signals">("trades");

  const start = range?.start ?? 0;
  const end = range?.end ?? Math.max(0, bars.length - 1);
  const visibleBars = bars.slice(start, end + 1);
  const visibleSignals = useMemo(
    () => signals.filter((s) => s.index >= start && s.index <= end),
    [signals, start, end]
  );
  const signalMap = useMemo(() => {
    const m = new Map<number, ResonanceSignalMarker[]>();
    for (const s of visibleSignals) {
      const list = m.get(s.index) ?? [];
      list.push(s);
      m.set(s.index, list);
    }
    return m;
  }, [visibleSignals]);

  const equityWeightByTime = useMemo(() => {
    const m = new Map<number, number>();
    for (const pt of equity) {
      const w = pt.weight_pct && pt.weight_pct > 0 ? pt.weight_pct : pt.position !== 0 ? 100 : 0;
      m.set(pt.time_ms, w);
    }
    return m;
  }, [equity]);

  const tradeMarkers = useMemo(() => {
    const out: TradeChartMarker[] = [];
    for (const tr of trades) {
      const entryWt = equityWeightByTime.get(tr.entry_time_ms) ?? 100;
      const wtLabel = `${entryWt.toFixed(0)}%`;
      if (tr.entry_index >= start && tr.entry_index <= end && bars[tr.entry_index]) {
        const eb = bars[tr.entry_index];
        out.push({
          index: tr.entry_index,
          kind: tr.side === "long" ? "long_entry" : "short_entry",
          price: tr.side === "long" ? eb.low : eb.high,
          short: `${tr.side === "long" ? "多進" : "空進"} ${wtLabel}`,
          color: tr.side === "long" ? "#10b981" : "#a855f7",
          detail: `#${tr.trade_id} ${tr.side === "long" ? "做多進場" : "做空進場"}・部位 ${wtLabel}（${tr.entry_reason}）`
        });
      }
      if (tr.exit_index >= start && tr.exit_index <= end && bars[tr.exit_index]) {
        const xb = bars[tr.exit_index];
        const isStop = tr.exit_reason.includes("停損") && tr.return_pct <= 0;
        const isWin = tr.return_pct >= 0;
        out.push({
          index: tr.exit_index,
          kind: isStop ? "exit_stop" : isWin ? "exit_win" : "exit_loss",
          price: tr.side === "long" ? xb.high : xb.low,
          short: isStop ? "停損" : `${tr.return_pct >= 0 ? "+" : ""}${tr.return_pct.toFixed(0)}%`,
          color: isStop ? "#ef4444" : isWin ? "#38bdf8" : "#94a3b8",
          detail: `#${tr.trade_id} ${tr.exit_reason}・部位 ${wtLabel}・持有 ${tr.hold_bars} 根・損益 ${fmtPct(tr.return_pct)}`
        });
      }
    }
    return out;
  }, [trades, bars, start, end, equityWeightByTime]);

  const tradeMarkerMap = useMemo(() => {
    const m = new Map<number, TradeChartMarker[]>();
    for (const tm of tradeMarkers) {
      const list = m.get(tm.index) ?? [];
      list.push(tm);
      m.set(tm.index, list);
    }
    return m;
  }, [tradeMarkers]);

  const chartContainerRef = useRef<HTMLDivElement | null>(null);
  const width = useContainerWidth(chartContainerRef, 960);
  const height = 400;
  const left = 68;
  const right = 24;
  const top = 22;
  const bottom = 36;
  const plotW = width - left - right;
  const plotH = height - top - bottom;

  const prices = visibleBars.flatMap((b) => {
    const arr = [b.low, b.high];
    if (showBoll && b.boll_upper) arr.push(b.boll_upper);
    if (showBoll && b.boll_lower) arr.push(b.boll_lower);
    return arr;
  });
  const minP = prices.length ? Math.min(...prices) : 0;
  const maxP = prices.length ? Math.max(...prices) : 1;
  const pad = Math.max((maxP - minP) * 0.08, 1e-6);
  const domMin = minP - pad;
  const domMax = maxP + pad;

  const xAt = (localIdx: number) =>
    left + (localIdx / Math.max(1, visibleBars.length - 1)) * plotW;
  const yAt = (price: number) => top + ((domMax - price) / Math.max(1e-9, domMax - domMin)) * plotH;

  const buildLinePath = (getter: (b: ResonanceChartBar) => number | undefined) => {
    let d = "";
    let started = false;
    for (let i = 0; i < visibleBars.length; i++) {
      const v = getter(visibleBars[i]);
      if (v === undefined || !Number.isFinite(v)) {
        started = false;
        continue;
      }
      d += `${started ? "L" : "M"}${xAt(i).toFixed(1)},${yAt(v).toFixed(1)} `;
      started = true;
    }
    return d;
  };

  const stepPx = plotW / Math.max(1, visibleBars.length);
  const candleW = Math.max(1.5, Math.min(stepPx * 0.84, plotW * 0.35));
  const hoveredBar = hoverIdx !== null && visibleBars[hoverIdx] ? visibleBars[hoverIdx] : null;
  const hoveredSignals = hoverIdx !== null ? signalMap.get(start + hoverIdx) ?? [] : [];
  const hoveredTradeMarkers = hoverIdx !== null ? tradeMarkerMap.get(start + hoverIdx) ?? [] : [];

  const yTicks = Array.from({ length: 5 }, (_, i) => domMin + ((domMax - domMin) * i) / 4);

  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-slate-400">
        <div className="flex flex-wrap items-center gap-3">
          <div className="inline-flex rounded-lg border border-white/10 bg-slate-950/70 p-0.5">
            <button
              type="button"
              onClick={() => setMarkerMode("trades")}
              className={`rounded-md px-2 py-0.5 text-[11px] font-medium transition ${
                markerMode === "trades" ? "bg-teal-500/25 text-teal-200" : "text-slate-400 hover:text-slate-200"
              }`}
            >
              實際成交進出點 ({trades.length} 筆)
            </button>
            <button
              type="button"
              onClick={() => setMarkerMode("signals")}
              className={`rounded-md px-2 py-0.5 text-[11px] font-medium transition ${
                markerMode === "signals" ? "bg-teal-500/25 text-teal-200" : "text-slate-400 hover:text-slate-200"
              }`}
            >
              全部指標訊號 ({signals.length})
            </button>
          </div>
          <span className="inline-flex items-center gap-1">
            <span className="h-2 w-2 rounded-full bg-emerald-400" /> 快線
          </span>
          <span className="inline-flex items-center gap-1">
            <span className="h-2 w-2 rounded-full bg-sky-400" /> 中線
          </span>
          <span className="inline-flex items-center gap-1">
            <span className="h-2 w-2 rounded-full bg-rose-400" /> 慢線
          </span>
          {markerMode === "trades" ? (
            <>
              <span className="inline-flex items-center gap-1 text-emerald-300">▲ 多進</span>
              <span className="inline-flex items-center gap-1 text-purple-300">▼ 空進</span>
              <span className="inline-flex items-center gap-1 text-sky-300">● 獲利出</span>
              <span className="inline-flex items-center gap-1 text-rose-400">✕ 停損</span>
            </>
          ) : (
            <>
              <span className="inline-flex items-center gap-1 text-rose-300">● 左側博弈</span>
              <span className="inline-flex items-center gap-1 text-amber-300">● 右側多進</span>
              <span className="inline-flex items-center gap-1 text-orange-300">● 做多賣出</span>
              <span className="inline-flex items-center gap-1 text-blue-300">● 右側空進</span>
              <span className="inline-flex items-center gap-1 text-teal-300">● 做空回補</span>
              <span className="inline-flex items-center gap-1 text-emerald-300">● 左側見頂</span>
            </>
          )}
        </div>
        {hoveredBar && (
          <div className="font-mono text-[11px] text-slate-200">
            {fmtDate(hoveredBar.time_ms)} ・ O:{hoveredBar.open.toFixed(2)} H:{hoveredBar.high.toFixed(2)} L:
            {hoveredBar.low.toFixed(2)} C:{hoveredBar.close.toFixed(2)}
          </div>
        )}
      </div>

      {markerMode === "trades" && hoveredTradeMarkers.length > 0 && (
        <div className="flex flex-wrap gap-3 rounded-lg border border-white/10 bg-slate-900/90 px-3 py-1.5 text-xs">
          {hoveredTradeMarkers.map((tm, idx) => (
            <span key={idx} className="font-medium" style={{ color: tm.color }}>
              {tm.detail}
            </span>
          ))}
        </div>
      )}

      {markerMode === "signals" && hoveredSignals.length > 0 && (
        <div className="flex flex-wrap gap-2 rounded-lg border border-white/10 bg-slate-900/90 px-3 py-1.5 text-xs">
          {hoveredSignals.map((s, idx) => (
            <span key={idx} className="inline-flex items-center gap-1.5">
              <span className="font-semibold" style={{ color: signalMeta[s.type].color }}>
                [{signalMeta[s.type].label} {s.score}分]
              </span>
              <span className="text-slate-300">{s.reasons.join(" + ")}</span>
            </span>
          ))}
        </div>
      )}

      <div ref={chartContainerRef} className="overflow-x-auto">
        <svg
          viewBox={`0 0 ${width} ${height}`}
          className="h-[340px] w-full min-w-[600px] cursor-crosshair select-none rounded-xl border border-white/10 bg-[#070d1b] sm:h-[400px]"
          onMouseLeave={() => {
            setHoverIdx(null);
            onHoverDate?.(null);
            setDragStartIdx(null);
            setDragCurrIdx(null);
          }}
          onMouseDown={(e) => {
            const rect = e.currentTarget.getBoundingClientRect();
            const relX = ((e.clientX - rect.left) / rect.width) * width;
            const idx = Math.max(0, Math.min(visibleBars.length - 1, Math.round(((relX - left) / Math.max(1, plotW)) * Math.max(0, visibleBars.length - 1))));
            setDragStartIdx(idx);
            setDragCurrIdx(idx);
          }}
          onMouseMove={(e) => {
            const rect = e.currentTarget.getBoundingClientRect();
            const relX = ((e.clientX - rect.left) / rect.width) * width;
            const idx = Math.max(0, Math.min(visibleBars.length - 1, Math.round(((relX - left) / Math.max(1, plotW)) * Math.max(0, visibleBars.length - 1))));
            setHoverIdx(idx);
            if (visibleBars[idx]) onHoverDate?.(fmtDate(visibleBars[idx].time_ms));
            if (dragStartIdx !== null) setDragCurrIdx(idx);
          }}
          onMouseUp={(e) => {
            const rect = e.currentTarget.getBoundingClientRect();
            const relX = ((e.clientX - rect.left) / rect.width) * width;
            const idx = Math.max(0, Math.min(visibleBars.length - 1, Math.round(((relX - left) / Math.max(1, plotW)) * Math.max(0, visibleBars.length - 1))));
            if (dragStartIdx !== null && dragCurrIdx !== null) {
              const lo = Math.min(dragStartIdx, dragCurrIdx);
              const hi = Math.max(dragStartIdx, dragCurrIdx);
              if (hi - lo >= 4) {
                onRangeChange({ start: start + lo, end: start + hi });
              } else if (visibleBars[idx]) {
                onToggleLockDate?.(fmtDate(visibleBars[idx].time_ms));
              }
            } else if (visibleBars[idx]) {
              onToggleLockDate?.(fmtDate(visibleBars[idx].time_ms));
            }
            setDragStartIdx(null);
            setDragCurrIdx(null);
          }}
        >
          {/* Horizontal grid & Y axis */}
          {yTicks.map((val, idx) => {
            const y = yAt(val);
            return (
              <g key={idx}>
                <line x1={left} y1={y} x2={width - right} y2={y} stroke="rgba(148,163,184,0.12)" strokeWidth="1" />
                <text x={left - 8} y={y + 4} textAnchor="end" fill="#94a3b8" fontSize="10">
                  {val >= 1000 ? val.toFixed(0) : val.toFixed(2)}
                </text>
              </g>
            );
          })}

          {/* BOLL bands */}
          {showBoll && (
            <>
              <path
                d={buildLinePath((b) => b.boll_upper)}
                fill="none"
                stroke="rgba(148,163,184,0.35)"
                strokeDasharray="4 3"
                strokeWidth="1"
              />
              <path
                d={buildLinePath((b) => b.boll_lower)}
                fill="none"
                stroke="rgba(148,163,184,0.35)"
                strokeDasharray="4 3"
                strokeWidth="1"
              />
            </>
          )}

          {/* Candlesticks */}
          {visibleBars.map((b, i) => {
            const cx = xAt(i);
            const up = b.close >= b.open;
            const color = up ? "#22c55e" : "#ef4444";
            const topY = yAt(Math.max(b.open, b.close));
            const botY = yAt(Math.min(b.open, b.close));
            return (
              <g key={b.time_ms}>
                <line x1={cx} y1={yAt(b.high)} x2={cx} y2={yAt(b.low)} stroke={color} strokeWidth="1" />
                <rect
                  x={cx - candleW / 2}
                  y={topY}
                  width={candleW}
                  height={Math.max(1, botY - topY)}
                  fill={color}
                />
              </g>
            );
          })}

          {/* 3 EMA Lines */}
          <path d={buildLinePath((b) => b.fast_ma)} fill="none" stroke="#34d399" strokeWidth="1.4" />
          <path d={buildLinePath((b) => b.mid_ma)} fill="none" stroke="#38bdf8" strokeWidth="1.5" />
          <path d={buildLinePath((b) => b.slow_ma)} fill="none" stroke="#f43f5e" strokeWidth="1.5" />

          {/* Resonance Signals OR Actual Trades */}
          {markerMode === "signals"
            ? visibleSignals.map((s, idx) => {
                const localIdx = s.index - start;
                const cx = xAt(localIdx);
                const isBelow = s.type === "left_buy" || s.type === "right_entry" || s.type === "short_cover";
                const cy = yAt(s.price) + (isBelow ? 12 : -12);
                const meta = signalMeta[s.type];
                return (
                  <g key={idx}>
                    <circle cx={cx} cy={cy} r="4.5" fill={meta.color} stroke="#020617" strokeWidth="1.2" />
                    {visibleBars.length <= 420 && (
                      <text
                        x={cx}
                        y={isBelow ? cy + 12 : cy - 7}
                        textAnchor="middle"
                        fill={meta.color}
                        fontSize="9"
                        fontWeight="600"
                      >
                        {meta.short}
                      </text>
                    )}
                  </g>
                );
              })
            : tradeMarkers.map((tm, idx) => {
                const localIdx = tm.index - start;
                const cx = xAt(localIdx);
                const isBelow = tm.kind === "long_entry";
                const cy = yAt(tm.price) + (isBelow ? 13 : -13);
                return (
                  <g key={idx}>
                    {tm.kind === "long_entry" ? (
                      <polygon
                        points={`${cx},${cy - 5} ${cx - 5},${cy + 4} ${cx + 5},${cy + 4}`}
                        fill={tm.color}
                        stroke="#020617"
                        strokeWidth="1"
                      />
                    ) : tm.kind === "short_entry" ? (
                      <polygon
                        points={`${cx},${cy + 5} ${cx - 5},${cy - 4} ${cx + 5},${cy - 4}`}
                        fill={tm.color}
                        stroke="#020617"
                        strokeWidth="1"
                      />
                    ) : (
                      <circle cx={cx} cy={cy} r="4.5" fill={tm.color} stroke="#020617" strokeWidth="1.2" />
                    )}
                    {visibleBars.length <= 420 && (
                      <text
                        x={cx}
                        y={isBelow ? cy + 13 : cy - 8}
                        textAnchor="middle"
                        fill={tm.color}
                        fontSize="9"
                        fontWeight="600"
                      >
                        {tm.short}
                      </text>
                    )}
                  </g>
                );
              })}

          {/* Drag zoom selection overlay */}
          {dragStartIdx !== null && dragCurrIdx !== null && dragCurrIdx !== dragStartIdx && (
            <rect
              x={xAt(Math.min(dragStartIdx, dragCurrIdx))}
              y={top}
              width={xAt(Math.max(dragStartIdx, dragCurrIdx)) - xAt(Math.min(dragStartIdx, dragCurrIdx))}
              height={height - top - bottom}
              fill="rgba(45,212,191,0.16)"
              stroke="#2dd4bf"
              strokeWidth="1"
            />
          )}

          {/* Crosshair & Locked vertical line */}
          {(() => {
            const targetIdx = activeDate
              ? visibleBars.findIndex((b) => fmtDate(b.time_ms) === activeDate)
              : -1;
            const lineIdx = targetIdx >= 0 ? targetIdx : hoverIdx;
            if (lineIdx === null || lineIdx < 0 || !visibleBars[lineIdx]) return null;
            return (
              <line
                x1={xAt(lineIdx)}
                y1={top}
                x2={xAt(lineIdx)}
                y2={height - bottom}
                stroke={isLocked && targetIdx >= 0 ? "#f59e0b" : "rgba(226,232,240,0.45)"}
                strokeWidth={isLocked && targetIdx >= 0 ? 1.6 : 1}
                strokeDasharray={isLocked && targetIdx >= 0 ? undefined : "3 3"}
              />
            );
          })()}

          {/* X axis labels */}
          {[0, 0.25, 0.5, 0.75, 1].map((frac, idx) => {
            const i = Math.min(visibleBars.length - 1, Math.round(frac * Math.max(0, visibleBars.length - 1)));
            const b = visibleBars[i];
            if (!b) return null;
            return (
              <text key={idx} x={xAt(i)} y={height - 12} textAnchor="middle" fill="#94a3b8" fontSize="10">
                {fmtDate(b.time_ms)}
              </text>
            );
          })}
        </svg>
      </div>

      {bars.length > 1 && range && (
        <ChartRangeSlider
          range={range}
          total={bars.length}
          startLabel={fmtDate(bars[range.start]?.time_ms ?? bars[0].time_ms)}
          endLabel={fmtDate(bars[range.end]?.time_ms ?? bars[bars.length - 1].time_ms)}
          onChange={onRangeChange}
          onReset={() => onRangeChange({ start: 0, end: bars.length - 1 })}
        />
      )}
    </div>
  );
}

export function ResonanceSwingPage() {
  const queryClient = useQueryClient();
  const sourcesQuery = useQuery({
    queryKey: ["market-chart-sources"],
    queryFn: marketDataApi.chartSources
  });
  const savedModelsQuery = useQuery({
    queryKey: ["resonance-models"],
    queryFn: () => resonanceApi.listModels()
  });
  const savedModels = savedModelsQuery.data?.items ?? [];
  const sources = useMemo(
    () => (sourcesQuery.data?.items ?? []).filter((s) => s.bar_count > 65),
    [sourcesQuery.data?.items]
  );

  const [activeTab, setActiveTab] = useState<
    "terminal" | "ingredient" | "model_backtest" | "strategy" | "strategy_backtest"
  >("terminal");
  useRouteTabScroll("/resonance-swing", activeTab);
  const [pendingStrategy, setPendingStrategy] = useState<ResonancePortfolioStrategy | null>(null);
  const [pendingStrategyModel, setPendingStrategyModel] = useState<ResonanceSavedModel | null>(null);
  const [pendingDispatchMode, setPendingDispatchMode] = useState<ResonanceRebalanceMode | null>(null);
  const [sourceKey, setSourceKey] = useState(() => {
    try {
      return window.localStorage.getItem("quantsaas:resonance-source-key:v1") || "";
    } catch {
      return "";
    }
  });
  const [startDate, setStartDate] = useState(() => {
    try {
      return window.localStorage.getItem("quantsaas:resonance-start-date:v1") || "";
    } catch {
      return "";
    }
  });
  const [endDate, setEndDate] = useState(() => {
    try {
      return window.localStorage.getItem("quantsaas:resonance-end-date:v1") || "";
    } catch {
      return "";
    }
  });
  const [params, setParams] = useState<ResonanceParams>(() => {
    try {
      const raw = window.localStorage.getItem("quantsaas:resonance-backtest-params:v1");
      if (raw) {
        const parsed = JSON.parse(raw);
        if (parsed && typeof parsed === "object") {
          return { ...defaultResonanceParams, ...parsed };
        }
      }
    } catch {
      // ignore
    }
    return defaultResonanceParams;
  });

  useEffect(() => {
    try {
      window.localStorage.setItem("quantsaas:resonance-backtest-params:v1", JSON.stringify(params));
      if (sourceKey) window.localStorage.setItem("quantsaas:resonance-source-key:v1", sourceKey);
      window.localStorage.setItem("quantsaas:resonance-start-date:v1", startDate);
      window.localStorage.setItem("quantsaas:resonance-end-date:v1", endDate);
    } catch {
      // ignore
    }
  }, [params, sourceKey, startDate, endDate]);
  const [showBoll, setShowBoll] = useState(true);
  const [equityScale, setEquityScale] = useState<"linear" | "log">("linear");
  const [result, setResult] = useState<ResonanceBacktestResponse | null>(null);
  const [comparisons, setComparisons] = useState<
    { id: string; label: string; color: string; result: ResonanceBacktestResponse }[]
  >([]);
  const [saveNotice, setSaveNotice] = useState<string | null>(null);

  const startTimeMs = startDate ? new Date(`${startDate}T00:00:00Z`).getTime() : undefined;
  const endTimeMs = endDate ? new Date(`${endDate}T23:59:59Z`).getTime() : undefined;

  useEffect(() => {
    if (!sourceKey && sources.length > 0) {
      const preferred =
        sources.find((s) => s.artifact_kind === "source_snapshot" && s.interval === "1d") ?? sources[0];
      setSourceKey(marketSourceKey(preferred));
    }
  }, [sourceKey, sources]);

  const selectedSource: MarketChartSource | undefined = useMemo(
    () => sources.find((s) => marketSourceKey(s) === sourceKey),
    [sources, sourceKey]
  );

  const runMutation = useMutation({
    mutationFn: (override?: {
      params?: ResonanceParams;
      instrument_id?: string;
      version_id?: number;
      interval?: string;
      spec_type?: string;
      multi_engine_spec?: import("../../shared/services/resonance").MultiEngineSpec;
    }) => {
      const targetParams = override?.params ?? params;
      const instId = override?.instrument_id !== undefined ? override.instrument_id : selectedSource?.version_id ? undefined : selectedSource?.instrument.id;
      const verId = override?.version_id !== undefined ? override.version_id : selectedSource?.version_id;
      const interval = override?.interval ?? selectedSource?.interval ?? "1d";
      if (!instId && !verId) {
        return Promise.reject(new Error("請先在「行情資料」匯入至少 70 根以上的歷史行情"));
      }
      return resonanceApi.backtest({
        instrument_id: instId || undefined,
        version_id: verId || undefined,
        interval,
        start_time_ms: startTimeMs,
        end_time_ms: endTimeMs,
        params: targetParams,
        spec_type: override?.spec_type,
        multi_engine_spec: override?.multi_engine_spec
      });
    },
    onSuccess: (data) => setResult(data)
  });

  const saveCurrentModelMutation = useMutation({
    mutationFn: () => {
      if (!result || !selectedSource) throw new Error("請先執行回測");
      const label = selectedSource.instrument.display_name || selectedSource.instrument.symbol;
      return resonanceApi.createModel({
        name: `${label} [${selectedSource.interval}] 共鳴模型`,
        notes: `手動回測保存・Calmar ${result.summary.calmar_ratio.toFixed(2)}・總報酬 ${fmtPct(result.summary.total_return_pct)}`,
        tags: `${result.params.trade_mode},${result.params.allow_short ? "多空" : "純多"}`,
        instrument_id: selectedSource.version_id ? undefined : selectedSource.instrument.id,
        version_id: selectedSource.version_id || undefined,
        symbol_label: label,
        interval: selectedSource.interval,
        params: result.params,
        summary: result.summary,
        roles: ["terminal", "ingredient"],
        source_method: "模型回測手動微調保存"
      });
    },
    onSuccess: (saved) => {
      setSaveNotice(`已保存到模型庫（終端＋原料）：「${saved.name}」`);
      queryClient.invalidateQueries({ queryKey: ["resonance-models"] });
    }
  });

  const handleInspectBacktest = (
    nextParams: ResonanceParams,
    overrideSource?: { instrument_id: string; version_id: number; interval: string },
    multiEngine?: { spec_type?: string; multi_engine_spec?: import("../../shared/services/resonance").MultiEngineSpec }
  ) => {
    setParams(nextParams);
    setActiveTab("model_backtest");
    if (overrideSource) {
      const matched = sources.find((s) =>
        overrideSource.version_id
          ? s.version_id === overrideSource.version_id && s.interval === overrideSource.interval
          : !s.version_id && s.instrument.id === overrideSource.instrument_id && s.interval === overrideSource.interval
      );
      if (matched) {
        setSourceKey(marketSourceKey(matched));
      }
      runMutation.mutate({
        params: nextParams,
        instrument_id: overrideSource.version_id ? undefined : overrideSource.instrument_id,
        version_id: overrideSource.version_id || undefined,
        interval: overrideSource.interval,
        spec_type: multiEngine?.spec_type,
        multi_engine_spec: multiEngine?.multi_engine_spec
      });
      return;
    }
    runMutation.mutate({
      params: nextParams,
      spec_type: multiEngine?.spec_type,
      multi_engine_spec: multiEngine?.multi_engine_spec
    });
  };

  const patchParam = <K extends keyof ResonanceParams>(key: K, value: ResonanceParams[K]) => {
    setParams((prev) => ({ ...prev, [key]: value }));
  };

  const compareColors = ["#f59e0b", "#a855f7", "#38bdf8", "#f472b6", "#84cc16", "#fb7185"];

  const handleAddCompare = async (label: string, compParams: ResonanceParams) => {
    if (!selectedSource) {
      setSaveNotice("請先選擇行情標的再加入疊圖比較");
      return;
    }
    try {
      const res = await resonanceApi.backtest({
        instrument_id: selectedSource.version_id ? undefined : selectedSource.instrument.id,
        version_id: selectedSource.version_id || undefined,
        interval: selectedSource.interval || "1d",
        start_time_ms: startTimeMs,
        end_time_ms: endTimeMs,
        params: compParams
      });
      setComparisons((prev) => {
        const nextIdx = prev.length % compareColors.length;
        const item = {
          id: `${Date.now()}-${nextIdx}`,
          label,
          color: compareColors[nextIdx],
          result: res
        };
        return [...prev.slice(-5), item];
      });
      if (!result) setResult(res);
      setActiveTab("model_backtest");
      setSaveNotice(`已加入疊圖比較：「${label}」（目前共 ${Math.min(6, comparisons.length + 1)} 組對照曲線）`);
    } catch (err) {
      setSaveNotice(`疊圖回測失敗：${err instanceof Error ? err.message : String(err)}`);
    }
  };

  const [modelChartRange, setModelChartRange] = useState<ChartRange | null>(null);
  const [lockedDate, setLockedDate] = useState<string | null>(null);
  const [hoverDate, setHoverDate] = useState<string | null>(null);

  useEffect(() => {
    if (!result || result.bars.length === 0) {
      setModelChartRange(null);
      setLockedDate(null);
      setHoverDate(null);
      return;
    }
    const preferFull = Boolean(startDate || endDate);
    const defaultWindow = preferFull && result.bars.length <= 1500 ? result.bars.length : Math.min(result.bars.length, 320);
    setModelChartRange({
      start: Math.max(0, result.bars.length - defaultWindow),
      end: result.bars.length - 1
    });
    setLockedDate(null);
    setHoverDate(null);
  }, [result, startDate, endDate]);

  const modelActiveDate =
    lockedDate ??
    hoverDate ??
    (result && result.bars.length > 0
      ? fmtDate(result.bars[modelChartRange?.end ?? result.bars.length - 1]?.time_ms ?? result.bars[result.bars.length - 1].time_ms)
      : null);

  const modelBarByDate = useMemo(() => {
    const m = new Map<string, ResonanceChartBar>();
    if (result) {
      for (const b of result.bars) m.set(fmtDate(b.time_ms), b);
    }
    return m;
  }, [result]);

  const modelEqByDate = useMemo(() => {
    const m = new Map<string, ResonanceBacktestResponse["equity"][number]>();
    if (result) {
      for (const pt of result.equity) m.set(fmtDate(pt.time_ms), pt);
    }
    return m;
  }, [result]);

  const toggleModelLockDate = (d: string) => setLockedDate((prev) => (prev === d ? null : d));

  const modelRangeStartMs = useMemo(() => {
    if (!result || result.bars.length === 0) return 0;
    const s = modelChartRange ? Math.max(0, Math.min(modelChartRange.start, result.bars.length - 1)) : 0;
    return result.bars[s]?.time_ms ?? result.bars[0].time_ms;
  }, [result, modelChartRange]);

  const modelRangeEndMs = useMemo(() => {
    if (!result || result.bars.length === 0) return 0;
    const e = modelChartRange ? Math.max(0, Math.min(modelChartRange.end, result.bars.length - 1)) : result.bars.length - 1;
    return result.bars[e]?.time_ms ?? result.bars[result.bars.length - 1].time_ms;
  }, [result, modelChartRange]);

  const visibleModelEquity = useMemo(() => {
    if (!result) return [];
    if (!modelRangeStartMs || !modelRangeEndMs) return result.equity;
    const sliced = result.equity.filter((pt) => pt.time_ms >= modelRangeStartMs && pt.time_ms <= modelRangeEndMs);
    return sliced.length >= 2 ? sliced : result.equity;
  }, [result, modelRangeStartMs, modelRangeEndMs]);

  const modelTradeWeightMap = useMemo(() => {
    const m = new Map<number, number>();
    if (!result) return m;
    for (const pt of result.equity) {
      const w = pt.weight_pct !== undefined && pt.weight_pct > 0 ? pt.weight_pct : pt.position !== 0 ? 100 : 0;
      m.set(pt.time_ms, w);
    }
    return m;
  }, [result]);

  const equityChartData = useMemo(() => {
    if (!result) return [];
    const eq = visibleModelEquity;
    const step = eq.length > 800 ? Math.max(1, Math.floor(eq.length / 800)) : 1;
    const compMaps = comparisons.map((c) => {
      const m = new Map<number, number>();
      for (const pt of c.result.equity) {
        m.set(pt.time_ms, pt.equity);
      }
      return m;
    });
    return eq
      .filter((_, i) => i % step === 0 || i === eq.length - 1)
      .map((pt) => {
        const wPct =
          pt.weight_pct !== undefined && pt.weight_pct > 0
            ? pt.weight_pct
            : pt.position !== 0
              ? 100
              : 0;
        const row: Record<string, string | number> = {
          time_ms: pt.time_ms,
          date: fmtDate(pt.time_ms),
          weight: Number(wPct.toFixed(1)),
          strategy:
            equityScale === "log"
              ? Number(Math.max(0.0001, pt.equity).toFixed(4))
              : Number(((pt.equity - 1) * 100).toFixed(2)),
          buyHold:
            equityScale === "log"
              ? Number(Math.max(0.0001, pt.buy_hold_equity).toFixed(4))
              : Number(((pt.buy_hold_equity - 1) * 100).toFixed(2)),
          levBuyHold:
            equityScale === "log"
              ? Number(Math.max(0.0001, pt.lev_buy_hold_equity ?? pt.buy_hold_equity).toFixed(4))
              : Number((((pt.lev_buy_hold_equity ?? pt.buy_hold_equity) - 1) * 100).toFixed(2))
        };
        comparisons.forEach((c, idx) => {
          const val = compMaps[idx].get(pt.time_ms);
          if (val !== undefined) {
            row[`cmp_${c.id}`] =
              equityScale === "log"
                ? Number(Math.max(0.0001, val).toFixed(4))
                : Number(((val - 1) * 100).toFixed(2));
          }
        });
        return row;
      });
  }, [result, visibleModelEquity, comparisons, equityScale]);

  const yearlyBreakdown = useMemo(() => {
    if (!result || result.equity.length < 2) return [];
    const byYear = new Map<
      string,
      { startEq: number; endEq: number; startBH: number; endBH: number; peak: number; maxDD: number }
    >();
    let prevEq = result.equity[0].equity;
    let prevBH = result.equity[0].buy_hold_equity;
    for (const pt of result.equity) {
      const yr = new Date(pt.time_ms).toISOString().slice(0, 4);
      const cur = byYear.get(yr);
      if (!cur) {
        byYear.set(yr, {
          startEq: prevEq,
          endEq: pt.equity,
          startBH: prevBH,
          endBH: pt.buy_hold_equity,
          peak: pt.equity,
          maxDD: 0
        });
      } else {
        cur.endEq = pt.equity;
        cur.endBH = pt.buy_hold_equity;
        if (pt.equity > cur.peak) cur.peak = pt.equity;
        const dd = cur.peak > 0 ? ((pt.equity - cur.peak) / cur.peak) * 100 : 0;
        if (dd < cur.maxDD) cur.maxDD = dd;
      }
      prevEq = pt.equity;
      prevBH = pt.buy_hold_equity;
    }
    return Array.from(byYear.entries()).map(([year, v]) => {
      const stratRet = v.startEq > 0 ? ((v.endEq - v.startEq) / v.startEq) * 100 : 0;
      const bhRet = v.startBH > 0 ? ((v.endBH - v.startBH) / v.startBH) * 100 : 0;
      return {
        year,
        stratRet,
        bhRet,
        excess: stratRet - bhRet,
        maxDD: v.maxDD
      };
    });
  }, [result]);

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="flex items-center gap-2 text-lg font-bold text-slate-100">
            <Radar className="h-5 w-5 text-teal-400" />
            多指標共鳴波段（股票／ETF）
          </h1>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <MarketSourcePicker sources={sources} value={sourceKey} onChange={setSourceKey} />
          {activeTab === "model_backtest" && (
            <>
              <Button
                icon={Play}
                loading={runMutation.isPending}
                onClick={() => runMutation.mutate(undefined)}
                disabled={!selectedSource}
              >
                執行模型回測
              </Button>
              {result && (
                <Button
                  variant="secondary"
                  icon={BookmarkPlus}
                  loading={saveCurrentModelMutation.isPending}
                  onClick={() => saveCurrentModelMutation.mutate()}
                >
                  存入模型庫
                </Button>
              )}
            </>
          )}
        </div>
      </div>

      {/* 五大一級頁籤：左邊模型區（終端 / 原料 / 模型回測）｜ 右邊策略區（跨標的策略 / 策略回測） */}
      <div className="flex flex-wrap items-center gap-2 border-b border-white/10 pb-2.5">
        <span className="rounded bg-slate-800/80 px-2 py-1 text-[10px] font-semibold tracking-wider text-slate-400">
          模型區
        </span>
        <button
          type="button"
          onClick={() => setActiveTab("terminal")}
          className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
            activeTab === "terminal"
              ? "bg-teal-500/20 text-teal-200 ring-1 ring-teal-400/50"
              : "bg-slate-900/60 text-slate-400 hover:text-slate-200"
          }`}
        >
          <Award className="h-3.5 w-3.5" />
          1. 終端模型
        </button>
        <button
          type="button"
          onClick={() => setActiveTab("ingredient")}
          className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
            activeTab === "ingredient"
              ? "bg-amber-500/20 text-amber-200 ring-1 ring-amber-400/50"
              : "bg-slate-900/60 text-slate-400 hover:text-slate-200"
          }`}
        >
          <Layers className="h-3.5 w-3.5" />
          2. 策略原料模型
        </button>
        <button
          type="button"
          onClick={() => setActiveTab("model_backtest")}
          className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
            activeTab === "model_backtest"
              ? "bg-teal-500/20 text-teal-200 ring-1 ring-teal-400/50"
              : "bg-slate-900/60 text-slate-400 hover:text-slate-200"
          }`}
        >
          <Radar className="h-3.5 w-3.5" />
          3. 模型回測
        </button>

        <span className="mx-1 h-4 w-px bg-white/15" />

        <span className="rounded bg-slate-800/80 px-2 py-1 text-[10px] font-semibold tracking-wider text-slate-400">
          策略區
        </span>
        <button
          type="button"
          onClick={() => setActiveTab("strategy")}
          className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
            activeTab === "strategy"
              ? "bg-sky-500/20 text-sky-200 ring-1 ring-sky-400/50"
              : "bg-slate-900/60 text-slate-400 hover:text-slate-200"
          }`}
        >
          <Compass className="h-3.5 w-3.5" />
          4. 跨標的策略
        </button>
        <button
          type="button"
          onClick={() => setActiveTab("strategy_backtest")}
          className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
            activeTab === "strategy_backtest"
              ? "bg-sky-500/20 text-sky-200 ring-1 ring-sky-400/50"
              : "bg-slate-900/60 text-slate-400 hover:text-slate-200"
          }`}
        >
          <Play className="h-3.5 w-3.5" />
          5. 策略回測
        </button>
      </div>

      {saveNotice && (
        <div className="flex items-center justify-between rounded-lg border border-teal-500/40 bg-teal-500/10 px-3 py-2 text-xs text-teal-200">
          <span>{saveNotice}</span>
          <button type="button" className="text-teal-300 hover:underline" onClick={() => setSaveNotice(null)}>
            關閉
          </button>
        </div>
      )}

      {/* 日期區間快速切片列（搜尋與回測共用） */}
      <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-white/10 bg-slate-950/50 px-3 py-2 text-xs">
        <div className="flex flex-wrap items-center gap-2">
          <span className="text-slate-400">區間篩選：</span>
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
          {[
            { label: "全區間", start: "", end: "" },
            { label: "2000 網路泡沫", start: "2000-03-01", end: "2003-06-30" },
            { label: "2008 金融危機", start: "2007-08-01", end: "2010-06-30" },
            { label: "2011 歐債危機", start: "2011-04-01", end: "2012-12-31" },
            { label: "2015 股災震盪", start: "2015-05-01", end: "2016-12-31" },
            { label: "2020 疫情崩盤", start: "2020-01-01", end: "2021-06-30" },
            { label: "2022 升息熊市", start: "2021-10-01", end: "2023-12-31" },
            { label: "訓練集 (<2016)", start: "1980-01-01", end: "2015-12-31" },
            { label: "十年盲測 (2016~今)", start: "2016-01-01", end: "" }
          ].map((preset) => {
            const active = startDate === preset.start && endDate === preset.end;
            return (
              <button
                key={preset.label}
                type="button"
                className={`rounded-md border px-2 py-1 text-[11px] transition ${
                  active
                    ? "border-teal-400/60 bg-teal-500/20 text-teal-200 font-medium"
                    : "border-white/10 bg-slate-900/70 text-slate-300 hover:border-teal-400/50"
                }`}
                onClick={() => {
                  setStartDate(preset.start);
                  setEndDate(preset.end);
                }}
              >
                {preset.label}
              </button>
            );
          })}
          <button
            type="button"
            className="rounded-md border border-white/10 bg-slate-900/70 px-2 py-1 text-[11px] text-slate-300 hover:border-teal-400/50"
            onClick={() => {
              const now = new Date();
              const prev = new Date(now);
              prev.setFullYear(prev.getFullYear() - 3);
              setStartDate(prev.toISOString().slice(0, 10));
              setEndDate("");
            }}
          >
            近 3 年
          </button>
        </div>
      </div>

      <KeepAlivePane active={activeTab === "terminal"}>
        <ModelDepartmentPanel
          department="terminal"
          selectedSource={selectedSource ?? null}
          availableSources={sources}
          baseParams={params}
          startTimeMs={startTimeMs}
          endTimeMs={endTimeMs}
          onInspectBacktest={handleInspectBacktest}
          onSendToStrategyBacktest={(model) => {
            setPendingStrategy(null);
            setPendingDispatchMode(null);
            setPendingStrategyModel(model);
            setActiveTab("strategy_backtest");
          }}
          onAddCompare={handleAddCompare}
        />
      </KeepAlivePane>

      <KeepAlivePane active={activeTab === "ingredient"}>
        <ModelDepartmentPanel
          department="ingredient"
          selectedSource={selectedSource ?? null}
          availableSources={sources}
          baseParams={params}
          startTimeMs={startTimeMs}
          endTimeMs={endTimeMs}
          onInspectBacktest={handleInspectBacktest}
          onSendToStrategyBacktest={(model) => {
            setPendingStrategy(null);
            setPendingDispatchMode(null);
            setPendingStrategyModel(model);
            setActiveTab("strategy_backtest");
          }}
          onAddCompare={handleAddCompare}
        />
      </KeepAlivePane>

      <KeepAlivePane active={activeTab === "strategy"}>
        <StrategyDepartmentPanel
          availableSources={sources}
          onLoadStrategyToBacktest={(strategy) => {
            setPendingStrategyModel(null);
            setPendingDispatchMode(null);
            setPendingStrategy(strategy);
            setActiveTab("strategy_backtest");
          }}
          onStartMethodInBacktest={(mode) => {
            setPendingStrategy(null);
            setPendingStrategyModel(null);
            setPendingDispatchMode(mode);
            setActiveTab("strategy_backtest");
          }}
        />
      </KeepAlivePane>

      <KeepAlivePane active={activeTab === "strategy_backtest"}>
        <StrategyBacktestPage
          availableSources={sources}
          startTimeMs={startTimeMs}
          endTimeMs={endTimeMs}
          initialStrategy={pendingStrategy}
          initialModel={pendingStrategyModel}
          initialDispatchMode={pendingDispatchMode}
        />
      </KeepAlivePane>

      <KeepAlivePane active={activeTab === "model_backtest"} className="space-y-4">
      {/* 精簡回測控制列：只保留模型選擇、槓桿與動態倉位，不混雜搜尋參數 */}
      <Card>
        <div className="grid grid-cols-1 items-end gap-3 md:grid-cols-12">
          <div className="md:col-span-5">
            <label className={labelClass}>切換已保存模型</label>
            <select
              className={inputClass}
              value=""
              onChange={(e) => {
                const m = savedModels.find((x) => String(x.id) === e.target.value);
                if (!m) return;
                setParams({ ...m.params });
                runMutation.mutate({ params: { ...m.params } });
              }}
            >
              <option value="">
                目前：{params.trade_mode} ・ {params.long_leverage ?? 1}x多
                {params.allow_short ? `/${params.short_leverage ?? 1}x空` : "(純多)"} ・ TV{params.target_vol_pct ?? 0}%（點此切換模型）
              </option>
              {savedModels.map((m) => (
                <option key={m.id} value={String(m.id)}>
                  {formatModelSelectLabel(m)}
                </option>
              ))}
            </select>
          </div>

          <div className="md:col-span-3">
            <label className={labelClass}>合成每日槓桿ETF (多 / 空反向)</label>
            <div className="grid grid-cols-2 gap-1.5">
              <input
                type="number"
                min={1}
                max={10}
                step={0.5}
                className={inputClass}
                title="做多合成槓桿倍數（1=原標的）"
                value={params.long_leverage ?? 1}
                onChange={(e) => patchParam("long_leverage", Math.max(1, Number(e.target.value) || 1))}
              />
              <input
                type="number"
                min={1}
                max={10}
                step={0.5}
                className={inputClass}
                title="做空反向合成槓桿倍數（1=原標的）"
                value={params.short_leverage ?? 1}
                onChange={(e) => patchParam("short_leverage", Math.max(1, Number(e.target.value) || 1))}
              />
            </div>
          </div>

          <div className="md:col-span-3">
            <label className={labelClass}>動態倉位目標波動% / 緩衝帶%</label>
            <div className="grid grid-cols-2 gap-1.5">
              <input
                type="number"
                min={0}
                max={300}
                step={5}
                className={inputClass}
                title="目標年化波動率%（0=關閉動態控倉、固定100%滿倉）"
                value={params.target_vol_pct ?? 0}
                onChange={(e) => patchParam("target_vol_pct", Math.max(0, Number(e.target.value) || 0))}
              />
              <input
                type="number"
                min={0}
                max={50}
                step={1}
                className={inputClass}
                title="調倉緩衝帶%（倉位變化小於此值不調倉，減少磨損）"
                value={params.rebalance_deadband_pct ?? 15}
                onChange={(e) => patchParam("rebalance_deadband_pct", Math.max(0, Number(e.target.value) || 0))}
              />
            </div>
          </div>

          <div className="md:col-span-1 flex items-center justify-end pb-2">
            <label className="inline-flex cursor-pointer items-center gap-1.5 text-xs text-slate-300 whitespace-nowrap">
              <input type="checkbox" checked={showBoll} onChange={(e) => setShowBoll(e.target.checked)} />
              布林軌
            </label>
          </div>
        </div>

        <div className="mt-3">
          <ModelRuleTransparencyCard params={params} contextLabel="目前模型" />
        </div>

        {runMutation.error && (
          <div className="mt-3 rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
            {String(runMutation.error instanceof Error ? runMutation.error.message : runMutation.error)}
          </div>
        )}

        {selectedSource &&
          (params.long_leverage ?? 1) > 1.01 &&
          /TQQQ|SQQQ|SOXL|SOXS|SPXL|00631L|00670L|00647L|00663L|_2X|_3X|正2|正二|三倍|兩倍|倍做多/i.test(
            `${selectedSource.instrument.id} ${selectedSource.instrument.symbol} ${selectedSource.instrument.display_name || ""}`
          ) && (
            <div className="mt-3 flex flex-wrap items-center justify-between gap-2 rounded-lg border border-amber-500/40 bg-amber-500/15 px-3 py-2 text-xs text-amber-200">
              <span>
                <strong>⚠️ 重複疊加槓桿警告：</strong>目前所選標的「
                {selectedSource.instrument.display_name || selectedSource.instrument.symbol}」<strong>本身已經是槓桿 ETF</strong>
                ，下方又開啟了 {params.long_leverage}x 合成槓桿（會變成 6x～9x 槓桿而歸零失真）！若要測真實 ETF 請改回 1x，或改選原型指數（如 ^SOX、^NDX）。
              </span>
              <button
                type="button"
                className="rounded-md border border-amber-400/50 bg-amber-500/25 px-2.5 py-1 text-[11px] font-medium text-amber-100 hover:bg-amber-500/35"
                onClick={() => {
                  const fixed = { ...params, long_leverage: 1, short_leverage: 1, annual_drag_pct: 0, dividend_yield_pct: 0 };
                  setParams(fixed);
                  runMutation.mutate({ params: fixed });
                }}
              >
                一鍵改回 1x 並重跑
              </button>
            </div>
          )}
      </Card>

      {/* 回測結果 */}
      {result && (
        <>
          {/* 實際有效資料區間與暖機狀態提示 */}
          {result.bars.length > 0 && (() => {
            const firstMs = result.bars[0].time_ms;
            const lastMs = result.bars[result.bars.length - 1].time_ms;
            const firstStr = fmtDate(firstMs);
            const lastStr = fmtDate(lastMs);
            const truncatedStart = Boolean(startTimeMs && firstMs > startTimeMs + 7 * 86400 * 1000);
            return (
              <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-white/10 bg-slate-950/50 px-3.5 py-2 text-xs">
                <div className="flex flex-wrap items-center gap-2 text-slate-300">
                  <span className="text-slate-400">實際有效回測區間：</span>
                  <span className="font-mono font-medium text-teal-300">
                    {firstStr} ~ {lastStr}
                  </span>
                  <span className="text-slate-500">（共 {result.bars.length} 根 K 棒）</span>
                </div>
                {truncatedStart && (
                  <div className="rounded-md border border-amber-500/35 bg-amber-500/15 px-2.5 py-1 text-[11px] text-amber-200">
                    ⚠️ 本標的資料庫最早僅自 <span className="font-mono">{firstStr}</span> 起（晚於設定起點{" "}
                    <span className="font-mono">{startDate}</span>），無更早歷史 K 棒可做前置暖機，前段均線須從開頭重新累積。
                  </div>
                )}
              </div>
            );
          })()}

          {/* KPI 條 */}
          {(() => {
            const lev = result.params?.long_leverage ?? params.long_leverage ?? 1;
            const showLev = lev > 1.01;
            const eq = result.equity ?? [];
            const years =
              eq.length >= 2
                ? Math.max(0.05, (eq[eq.length - 1].time_ms - eq[0].time_ms) / (365.25 * 24 * 3600 * 1000))
                : 0;
            const calcAnn = (totPct: number) => {
              if (years <= 0.05) return 0;
              const mult = 1 + totPct / 100;
              if (mult <= 0) return -100;
              return (Math.pow(mult, 1 / years) - 1) * 100;
            };
            const bh1Ann = calcAnn(result.summary.buy_hold_return_pct);
            const levRet = result.summary.lev_buy_hold_return_pct ?? result.summary.buy_hold_return_pct;
            const levAnn = calcAnn(levRet);
            const levDD = result.summary.lev_buy_hold_max_drawdown_pct ?? result.summary.buy_hold_max_drawdown_pct;
            return (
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
                    年化 <span className="font-mono text-slate-200">{fmtPct(result.summary.annualized_return_pct)}</span>
                    {" ・ "}Cal {result.summary.calmar_ratio.toFixed(2)}
                  </div>
                  {showLev && (
                    <div className="mt-0.5 text-[10px] text-slate-500">
                      1x年化 {fmtPct(bh1Ann)} ・ {lev}x年化 {fmtPct(levAnn)}
                    </div>
                  )}
                </Card>
                <Card className="p-3">
                  <div className="text-xs text-slate-400">買進持有對照</div>
                  <div className="mt-1 text-lg font-bold text-slate-200">
                    {fmtPct(result.summary.buy_hold_return_pct)}
                  </div>
                  <div className="text-[11px] text-slate-400">
                    1x原型 (年化 {fmtPct(bh1Ann)})
                  </div>
                  {showLev ? (
                    <div className="mt-0.5 text-[11px] text-purple-300/90">
                      {lev}x槓桿 {fmtPct(levRet)} (年化 {fmtPct(levAnn)})
                    </div>
                  ) : (
                    <div className="mt-0.5 text-[11px] text-slate-500">
                      超額 {fmtPct(result.summary.excess_return_pct)}
                    </div>
                  )}
                </Card>
                <Card className="p-3">
                  <div className="text-xs text-slate-400">最大回撤 / 最長水下期</div>
                  <div className="mt-1 text-lg font-bold text-rose-300">
                    {fmtPct(result.summary.max_drawdown_pct, false)}
                  </div>
                  <div className="text-[11px] font-medium text-amber-300">
                    水下 {formatUnderwaterDuration(
                      result.summary.max_underwater_days,
                      result.summary.max_underwater_bars,
                      result.summary.max_underwater_ongoing
                    )}
                  </div>
                  <div className="text-[10px] text-slate-400">
                    1x 回撤 {fmtPct(result.summary.buy_hold_max_drawdown_pct, false)}
                    {showLev ? ` ・ ${lev}x 回撤 ${fmtPct(levDD, false)}` : ""}
                  </div>
                </Card>
                <Card className="p-3">
                  <div className="text-xs text-slate-400">勝率 / 盈虧比</div>
                  <div className="mt-1 text-lg font-bold text-teal-300">
                    {(result.summary.win_rate * 100).toFixed(1)}% / {result.summary.profit_factor.toFixed(2)}
                  </div>
                  <div className="text-[11px] text-slate-500">
                    {result.summary.trade_count} 筆・停損 {result.summary.stop_loss_count}
                  </div>
                </Card>
                <Card className="p-3">
                  <div className="text-xs text-slate-400">做多分項</div>
                  <div className="mt-1 text-base font-bold text-emerald-300">
                    {result.summary.long.trades} 筆 ({(result.summary.long.win_rate * 100).toFixed(0)}%)
                  </div>
                  <div className="text-[11px] text-slate-500">均報 {fmtPct(result.summary.long.avg_return_pct)}</div>
                </Card>
                <Card className="p-3">
                  <div className="text-xs text-slate-400">做空分項</div>
                  <div className="mt-1 text-base font-bold text-sky-300">
                    {result.summary.short.trades} 筆 ({(result.summary.short.win_rate * 100).toFixed(0)}%)
                  </div>
                  <div className="text-[11px] text-slate-500">均報 {fmtPct(result.summary.short.avg_return_pct)}</div>
                </Card>
              </div>
            );
          })()}

          {/* 主圖：K線 + 均線 + 左右側共鳴訊號 */}
          <Card>
            <CardHeader className="mb-2">
              <CardTitle className="text-sm">左右側共鳴訊號圖（游標移動查看因子・點擊鎖定日期全圖連動）</CardTitle>
              <div className="text-xs text-slate-400">
                左買 {result.summary.signal_counts?.left_buy ?? 0} ・ 右進 {result.summary.signal_counts?.right_entry ?? 0} ・ 右出{" "}
                {result.summary.signal_counts?.right_exit ?? 0} ・ 左頂 {result.summary.signal_counts?.left_sell ?? 0}
              </div>
            </CardHeader>
            <ResonanceSignalChart
              bars={result.bars}
              signals={result.signals}
              trades={result.trades}
              equity={result.equity}
              showBoll={showBoll}
              range={modelChartRange}
              activeDate={modelActiveDate}
              isLocked={Boolean(lockedDate)}
              onRangeChange={setModelChartRange}
              onHoverDate={(d) => {
                if (!lockedDate) setHoverDate(d);
              }}
              onToggleLockDate={toggleModelLockDate}
            />
          </Card>

          {/* 選定日期全圖同步資訊列 */}
          {(() => {
            const actBar = modelActiveDate ? modelBarByDate.get(modelActiveDate) : undefined;
            const actEq = modelActiveDate ? modelEqByDate.get(modelActiveDate) : undefined;
            return (
              <div
                className={`sticky top-2 z-20 flex flex-wrap items-center justify-between gap-2 rounded-xl border px-4 py-2 text-xs backdrop-blur-md ${
                  lockedDate
                    ? "border-amber-400/50 bg-slate-900/95 text-slate-100 shadow-lg"
                    : "border-white/10 bg-slate-950/85 text-slate-300"
                }`}
              >
                <div className="flex flex-wrap items-center gap-3 font-mono">
                  <span className={`inline-flex items-center gap-1 font-sans font-semibold ${lockedDate ? "text-amber-300" : "text-teal-300"}`}>
                    {lockedDate ? <Lock className="h-3.5 w-3.5" /> : <Radar className="h-3.5 w-3.5" />}
                    {lockedDate ? `已鎖定 ${modelActiveDate}` : `日期 ${modelActiveDate ?? "-"}`}
                  </span>
                  {actBar && <span className="text-white">收盤 {actBar.close.toFixed(2)}</span>}
                  {actEq && (
                    <>
                      <span className="text-teal-300">策略淨值 {actEq.equity.toFixed(3)}x ({fmtPct((actEq.equity - 1) * 100)})</span>
                      <span className="text-slate-300">1x買持 {actEq.buy_hold_equity.toFixed(3)}x</span>
                      <span className="text-amber-300">
                        持股倉位 {(actEq.weight_pct !== undefined && actEq.weight_pct > 0 ? actEq.weight_pct : actEq.position !== 0 ? 100 : 0).toFixed(1)}%
                      </span>
                      <span className="text-rose-300">回撤 {actEq.drawdown_pct.toFixed(2)}%</span>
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
            );
          })()}

          {/* 累積報酬曲線（支援對數座標 Log 與多模型同圖疊加比較） */}
          <Card>
            <CardHeader className="mb-2">
              <div className="flex flex-wrap items-center gap-2">
                <CardTitle className="text-sm">
                  累積報酬曲線（{equityScale === "log" ? "對數淨值 Log" : "線性累積報酬 %"} ・ 策略 vs 買進持有）
                </CardTitle>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <div className="inline-flex rounded-lg border border-white/10 bg-slate-950/70 p-0.5 text-[11px]">
                  <button
                    type="button"
                    onClick={() => setEquityScale("linear")}
                    className={`rounded-md px-2 py-0.5 font-medium ${
                      equityScale === "linear" ? "bg-teal-500/25 text-teal-200" : "text-slate-400 hover:text-slate-200"
                    }`}
                  >
                    線性 %
                  </button>
                  <button
                    type="button"
                    onClick={() => setEquityScale("log")}
                    className={`rounded-md px-2 py-0.5 font-medium ${
                      equityScale === "log" ? "bg-teal-500/25 text-teal-200" : "text-slate-400 hover:text-slate-200"
                    }`}
                  >
                    對數 Log
                  </button>
                </div>
                <button
                  type="button"
                  className="rounded-md border border-sky-400/35 bg-sky-500/10 px-2 py-1 text-[11px] text-sky-200 hover:bg-sky-500/20"
                  onClick={() =>
                    handleAddCompare(
                      `EMA${params.fast_ma}/${params.mid_ma}/${params.slow_ma}`,
                      params
                    )
                  }
                >
                  + 固定當前曲線至疊圖
                </button>
                {comparisons.length > 0 && (
                  <button
                    type="button"
                    className="rounded-md border border-white/10 bg-slate-900 px-2 py-1 text-[11px] text-slate-400 hover:text-slate-200"
                    onClick={() => setComparisons([])}
                  >
                    清除疊圖 ({comparisons.length})
                  </button>
                )}
              </div>
            </CardHeader>

            {comparisons.length > 0 && (
              <div className="mb-2 flex flex-wrap gap-2 text-[11px]">
                {comparisons.map((c) => (
                  <span
                    key={c.id}
                    className="inline-flex items-center gap-1.5 rounded-full border border-white/10 bg-slate-900/80 px-2.5 py-0.5 text-slate-200"
                  >
                    <span className="h-2 w-2 rounded-full" style={{ backgroundColor: c.color }} />
                    {c.label} ({fmtPct(c.result.summary.total_return_pct)} / DD {fmtPct(c.result.summary.max_drawdown_pct, false)})
                    <button
                      type="button"
                      className="ml-1 text-slate-400 hover:text-rose-300"
                      onClick={() => setComparisons((prev) => prev.filter((x) => x.id !== c.id))}
                    >
                      ✕
                    </button>
                  </span>
                ))}
              </div>
            )}

            {(() => {
              let snappedDate: string | undefined;
              if (modelActiveDate && equityChartData.length > 0) {
                if (equityChartData.some((r) => r.date === modelActiveDate)) {
                  snappedDate = modelActiveDate;
                } else {
                  const tMs = new Date(`${modelActiveDate}T00:00:00Z`).getTime();
                  let best = String(equityChartData[0].date);
                  let bestD = Infinity;
                  for (const r of equityChartData) {
                    const d = Math.abs(Number(r.time_ms) - tMs);
                    if (d < bestD) {
                      bestD = d;
                      best = String(r.date);
                    }
                  }
                  snappedDate = best;
                }
              }
              return (
                <div className="space-y-3">
                  <div className="h-64 w-full">
                    <ResponsiveContainer width="100%" height="100%">
                      <RechartsLineChart
                        data={equityChartData}
                        syncId="model-backtest"
                        margin={{ top: 10, right: 24, left: 0, bottom: 0 }}
                        onClick={(st) => {
                          if (st?.activeLabel) toggleModelLockDate(String(st.activeLabel));
                        }}
                        onMouseMove={(st) => {
                          if (!lockedDate && st?.activeLabel) setHoverDate(String(st.activeLabel));
                        }}
                        onMouseLeave={() => {
                          if (!lockedDate) setHoverDate(null);
                        }}
                      >
                        <CartesianGrid strokeDasharray="3 3" stroke="rgba(148,163,184,0.12)" />
                        <XAxis dataKey="date" tick={{ fill: "#94a3b8", fontSize: 11 }} minTickGap={40} />
                        <YAxis
                          width={68}
                          scale={equityScale === "log" ? "log" : "auto"}
                          domain={equityScale === "log" ? ["auto", "auto"] : ["auto", "auto"]}
                          tick={{ fill: "#94a3b8", fontSize: 11 }}
                          tickFormatter={(v) => (equityScale === "log" ? `${Number(v).toFixed(2)}x` : `${v}%`)}
                        />
                        <Tooltip
                          contentStyle={{ backgroundColor: "#0f172a", border: "1px solid rgba(255,255,255,0.1)" }}
                          formatter={(v: number) => (equityScale === "log" ? `${Number(v).toFixed(3)}x` : `${v}%`)}
                        />
                        {snappedDate && (
                          <ReferenceLine
                            x={snappedDate}
                            stroke={lockedDate ? "#f59e0b" : "#94a3b8"}
                            strokeDasharray={lockedDate ? undefined : "3 3"}
                            strokeWidth={lockedDate ? 1.5 : 1}
                          />
                        )}
                        <Line type="monotone" dataKey="strategy" name="目前策略" stroke="#2dd4bf" strokeWidth={2} dot={false} />
                        <Line type="monotone" dataKey="buyHold" name="1x 原型買進持有" stroke="#64748b" strokeWidth={1.5} strokeDasharray="4 4" dot={false} />
                        {(result.params.long_leverage ?? 1) > 1.01 && (
                          <Line
                            type="monotone"
                            dataKey="levBuyHold"
                            name={`${result.params.long_leverage}x 槓桿買進持有`}
                            stroke="#a855f7"
                            strokeWidth={1.5}
                            strokeDasharray="3 3"
                            dot={false}
                          />
                        )}
                        {comparisons.map((c) => (
                          <Line
                            key={c.id}
                            type="monotone"
                            dataKey={`cmp_${c.id}`}
                            name={c.label}
                            stroke={c.color}
                            strokeWidth={1.6}
                            dot={false}
                          />
                        ))}
                      </RechartsLineChart>
                    </ResponsiveContainer>
                  </div>
                  {result.bars.length > 1 && modelChartRange && (
                    <ChartRangeSlider
                      range={modelChartRange}
                      total={result.bars.length}
                      startLabel={fmtDate(result.bars[modelChartRange.start]?.time_ms ?? result.bars[0].time_ms)}
                      endLabel={fmtDate(result.bars[modelChartRange.end]?.time_ms ?? result.bars[result.bars.length - 1].time_ms)}
                      onChange={setModelChartRange}
                      onReset={() => setModelChartRange({ start: 0, end: result.bars.length - 1 })}
                    />
                  )}

                  <div className="mt-3 space-y-2">
                    <div className="flex items-center justify-between text-[11px] text-slate-400">
                      <span>
                        每日實際持股倉位 %（{params.target_vol_pct && params.target_vol_pct > 0
                          ? `動態波動控倉：目標波動 ${params.target_vol_pct}%・緩衝帶 ${params.rebalance_deadband_pct ?? 15}%`
                          : "固定滿倉模式：0% 空手 / 100% 滿倉"}
                        ）
                      </span>
                      <span className="font-mono text-amber-300">
                        平均持股水位：
                        {(
                          result.equity.reduce(
                            (acc, pt) => acc + (pt.weight_pct && pt.weight_pct > 0 ? pt.weight_pct : pt.position !== 0 ? 100 : 0),
                            0
                          ) / Math.max(1, result.equity.length)
                        ).toFixed(1)}
                        %
                      </span>
                    </div>
                    <div className="h-28 w-full">
                      <ResponsiveContainer width="100%" height="100%">
                        <AreaChart
                          data={equityChartData}
                          syncId="model-backtest"
                          margin={{ top: 6, right: 24, left: 0, bottom: 0 }}
                          onClick={(st) => {
                            if (st?.activeLabel) toggleModelLockDate(String(st.activeLabel));
                          }}
                          onMouseMove={(st) => {
                            if (!lockedDate && st?.activeLabel) setHoverDate(String(st.activeLabel));
                          }}
                          onMouseLeave={() => {
                            if (!lockedDate) setHoverDate(null);
                          }}
                        >
                          <CartesianGrid strokeDasharray="3 3" stroke="rgba(148,163,184,0.10)" />
                          <XAxis dataKey="date" tick={{ fill: "#94a3b8", fontSize: 10 }} minTickGap={40} />
                          <YAxis
                            domain={[0, 100]}
                            ticks={[0, 25, 50, 75, 100]}
                            tick={{ fill: "#94a3b8", fontSize: 10 }}
                            tickFormatter={(v) => `${v}%`}
                            width={68}
                          />
                          <Tooltip
                            contentStyle={{ backgroundColor: "#0f172a", border: "1px solid rgba(255,255,255,0.1)", fontSize: "12px" }}
                            formatter={(v: number) => [`${Number(v).toFixed(1)}%`, "持股倉位"]}
                          />
                          {snappedDate && (
                            <ReferenceLine
                              x={snappedDate}
                              stroke={lockedDate ? "#f59e0b" : "#94a3b8"}
                              strokeDasharray={lockedDate ? undefined : "3 3"}
                              strokeWidth={lockedDate ? 1.5 : 1}
                            />
                          )}
                          <Area
                            type="stepAfter"
                            dataKey="weight"
                            name="持股倉位"
                            stroke="#f59e0b"
                            fill="rgba(245,158,11,0.22)"
                            strokeWidth={1.5}
                          />
                        </AreaChart>
                      </ResponsiveContainer>
                    </div>
                    {result.bars.length > 1 && modelChartRange && (
                      <ChartRangeSlider
                        range={modelChartRange}
                        total={result.bars.length}
                        startLabel={fmtDate(result.bars[modelChartRange.start]?.time_ms ?? result.bars[0].time_ms)}
                        endLabel={fmtDate(result.bars[modelChartRange.end]?.time_ms ?? result.bars[result.bars.length - 1].time_ms)}
                        onChange={setModelChartRange}
                        onReset={() => setModelChartRange({ start: 0, end: result.bars.length - 1 })}
                      />
                    )}
                  </div>
                </div>
              );
            })()}
          </Card>

          {/* 水下回撤曲線（Underwater Chart・與主圖連動縮放） */}
          <Card>
            <CardHeader className="mb-2">
              <CardTitle className="text-sm">水下回撤曲線（Underwater Chart・琥珀色標示最長水下期・全圖連動縮放）</CardTitle>
            </CardHeader>
            <div className="space-y-3">
              <UnderwaterChart
                points={visibleModelEquity}
                maxUnderwaterDays={result.summary.max_underwater_days}
                maxUnderwaterBars={result.summary.max_underwater_bars}
                maxUnderwaterStartMs={result.summary.max_underwater_start_ms}
                maxUnderwaterEndMs={result.summary.max_underwater_end_ms}
                maxUnderwaterOngoing={result.summary.max_underwater_ongoing}
                activeDate={modelActiveDate}
                isLocked={Boolean(lockedDate)}
                onHoverDate={(d) => {
                  if (!lockedDate) setHoverDate(d);
                }}
                onToggleLockDate={toggleModelLockDate}
              />
              {result.bars.length > 1 && modelChartRange && (
                <ChartRangeSlider
                  range={modelChartRange}
                  total={result.bars.length}
                  startLabel={fmtDate(result.bars[modelChartRange.start]?.time_ms ?? result.bars[0].time_ms)}
                  endLabel={fmtDate(result.bars[modelChartRange.end]?.time_ms ?? result.bars[result.bars.length - 1].time_ms)}
                  onChange={setModelChartRange}
                  onReset={() => setModelChartRange({ start: 0, end: result.bars.length - 1 })}
                />
              )}
            </div>
          </Card>

          {/* 年度報酬與回撤拆解 */}
          {yearlyBreakdown.length > 0 && (
            <Card>
              <CardHeader className="mb-2">
                <CardTitle className="text-sm">年度報酬與回撤拆解（逐年檢視牛熊表現）</CardTitle>
              </CardHeader>
              <div className="overflow-x-auto">
                <table className="w-full min-w-[560px] text-left text-xs">
                  <thead className="border-b border-white/10 text-slate-400">
                    <tr>
                      <th className="py-1.5 pr-3">年份</th>
                      <th className="py-1.5 pr-3">策略報酬</th>
                      <th className="py-1.5 pr-3">買進持有</th>
                      <th className="py-1.5 pr-3">超額報酬</th>
                      <th className="py-1.5 text-right">年度最大回撤</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-white/[0.05] font-mono">
                    {yearlyBreakdown.map((row) => (
                      <tr key={row.year} className="hover:bg-white/[0.02]">
                        <td className="py-1.5 pr-3 font-semibold text-slate-200">{row.year}</td>
                        <td className={`py-1.5 pr-3 ${row.stratRet >= 0 ? "text-emerald-300" : "text-rose-300"}`}>
                          {fmtPct(row.stratRet)}
                        </td>
                        <td className={`py-1.5 pr-3 ${row.bhRet >= 0 ? "text-slate-300" : "text-slate-400"}`}>
                          {fmtPct(row.bhRet)}
                        </td>
                        <td className={`py-1.5 pr-3 ${row.excess >= 0 ? "text-teal-300" : "text-amber-300"}`}>
                          {fmtPct(row.excess)}
                        </td>
                        <td className="py-1.5 text-right text-rose-300">{fmtPct(row.maxDD, false)}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </Card>
          )}

          {/* 交易明細 */}
          <Card>
            <CardHeader className="mb-2">
              <CardTitle className="text-sm">交易明細（最近 200 筆）</CardTitle>
            </CardHeader>
            <div className="overflow-x-auto">
              <table className="w-full min-w-[700px] text-left text-xs">
                <thead className="border-b border-white/10 text-slate-400">
                  <tr>
                    <th className="py-2 pr-2">#</th>
                    <th className="py-2 pr-2">方向</th>
                    <th className="py-2 pr-2 text-right">部位大小</th>
                    <th className="py-2 pr-2">進場日期</th>
                    <th className="py-2 pr-2">進場價 / 訊號</th>
                    <th className="py-2 pr-2">出場日期</th>
                    <th className="py-2 pr-2">出場價 / 原因</th>
                    <th className="py-2 pr-2">持有</th>
                    <th className="py-2 text-right">單筆報酬</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-white/[0.05]">
                  {result.trades
                    .slice(-200)
                    .reverse()
                    .map((tr) => (
                      <tr key={tr.trade_id} className="hover:bg-white/[0.02]">
                        <td className="py-2 pr-2 text-slate-500">{tr.trade_id}</td>
                        <td className="py-2 pr-2">
                          <span
                            className={`rounded px-1.5 py-0.5 font-medium ${
                              tr.side === "long"
                                ? "bg-emerald-500/15 text-emerald-300"
                                : "bg-sky-500/15 text-sky-300"
                            }`}
                          >
                            {tr.side === "long" ? "做多" : "做空"}
                          </span>
                        </td>
                        <td className="py-2 pr-2 text-right font-mono text-amber-300">
                          {(modelTradeWeightMap.get(tr.entry_time_ms) ?? 100).toFixed(0)}%
                        </td>
                        <td className="py-2 pr-2 font-mono">{fmtDate(tr.entry_time_ms)}</td>
                        <td className="py-2 pr-2 font-mono">
                          {tr.entry_price.toFixed(2)} <span className="text-slate-400">({tr.entry_reason})</span>
                        </td>
                        <td className="py-2 pr-2 font-mono">{fmtDate(tr.exit_time_ms)}</td>
                        <td className="py-2 pr-2 font-mono">
                          {tr.exit_price.toFixed(2)} <span className="text-slate-400">({tr.exit_reason})</span>
                        </td>
                        <td className="py-2 pr-2 font-mono">{tr.hold_bars} 根</td>
                        <td
                          className={`py-2 text-right font-mono font-semibold ${
                            tr.return_pct >= 0 ? "text-emerald-300" : "text-rose-300"
                          }`}
                        >
                          {fmtPct(tr.return_pct)}
                        </td>
                      </tr>
                    ))}
                </tbody>
              </table>
            </div>
          </Card>
        </>
      )}
      </KeepAlivePane>
    </div>
  );
}
