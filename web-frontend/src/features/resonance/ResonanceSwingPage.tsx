import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { ChevronDown, ChevronUp, Play, Radar } from "lucide-react";
import {
  CartesianGrid,
  Line,
  LineChart as RechartsLineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis
} from "recharts";
import { marketSourceKey } from "../../shared/lib/marketChartSources";
import { marketDataApi, type MarketChartSource } from "../../shared/services/marketData";
import {
  defaultResonanceParams,
  resonanceApi,
  type ResonanceBacktestResponse,
  type ResonanceChartBar,
  type ResonanceExecutionMode,
  type ResonanceParams,
  type ResonanceSignalMarker,
  type ResonanceTradeMode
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
  right_entry: { label: "右側進場", color: "#f59e0b", short: "右進" },
  right_exit: { label: "右側出場", color: "#3b82f6", short: "右出" },
  left_sell: { label: "左側見頂", color: "#22c55e", short: "左頂" }
};

function ResonanceSignalChart({
  bars,
  signals,
  showBoll
}: {
  bars: ResonanceChartBar[];
  signals: ResonanceSignalMarker[];
  showBoll: boolean;
}) {
  const [range, setRange] = useState<ChartRange | null>(null);
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);

  useEffect(() => {
    if (bars.length === 0) {
      setRange(null);
      return;
    }
    const defaultWindow = Math.min(bars.length, 320);
    setRange({ start: Math.max(0, bars.length - defaultWindow), end: bars.length - 1 });
  }, [bars]);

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

  const width = 960;
  const height = 400;
  const left = 64;
  const right = 18;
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
  const candleW = Math.max(1.2, Math.min(8, stepPx * 0.65));
  const hoveredBar = hoverIdx !== null && visibleBars[hoverIdx] ? visibleBars[hoverIdx] : null;
  const hoveredSignals = hoverIdx !== null ? signalMap.get(start + hoverIdx) ?? [] : [];

  const yTicks = Array.from({ length: 5 }, (_, i) => domMin + ((domMax - domMin) * i) / 4);

  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-slate-400">
        <div className="flex flex-wrap items-center gap-3">
          <span className="inline-flex items-center gap-1">
            <span className="h-2 w-2 rounded-full bg-emerald-400" /> 快線
          </span>
          <span className="inline-flex items-center gap-1">
            <span className="h-2 w-2 rounded-full bg-sky-400" /> 中線
          </span>
          <span className="inline-flex items-center gap-1">
            <span className="h-2 w-2 rounded-full bg-rose-400" /> 慢線
          </span>
          <span className="inline-flex items-center gap-1 text-rose-300">● 左側博弈</span>
          <span className="inline-flex items-center gap-1 text-amber-300">● 右側進場</span>
          <span className="inline-flex items-center gap-1 text-blue-300">● 右側出場</span>
          <span className="inline-flex items-center gap-1 text-emerald-300">● 左側見頂</span>
        </div>
        {hoveredBar && (
          <div className="font-mono text-[11px] text-slate-200">
            {fmtDate(hoveredBar.time_ms)} ・ O:{hoveredBar.open.toFixed(2)} H:{hoveredBar.high.toFixed(2)} L:
            {hoveredBar.low.toFixed(2)} C:{hoveredBar.close.toFixed(2)}
          </div>
        )}
      </div>

      {hoveredSignals.length > 0 && (
        <div className="flex flex-wrap gap-2 rounded-lg border border-white/10 bg-slate-900/90 px-3 py-1.5 text-xs">
          {hoveredSignals.map((s, idx) => (
            <span key={idx} className="inline-flex items-center gap-1.5">
              <span className="font-semibold" style={{ color: signalMeta[s.type].color }}>
                [{signalMeta[s.type].label} {s.score}/5]
              </span>
              <span className="text-slate-300">{s.reasons.join(" + ")}</span>
            </span>
          ))}
        </div>
      )}

      <div className="overflow-x-auto">
        <svg
          viewBox={`0 0 ${width} ${height}`}
          className="h-[340px] w-full min-w-[600px] select-none rounded-xl border border-white/10 bg-[#070d1b] sm:h-[400px]"
          onMouseLeave={() => setHoverIdx(null)}
          onMouseMove={(e) => {
            const rect = e.currentTarget.getBoundingClientRect();
            const relX = ((e.clientX - rect.left) / rect.width) * width;
            const idx = Math.round(((relX - left) / Math.max(1, plotW)) * Math.max(0, visibleBars.length - 1));
            if (idx >= 0 && idx < visibleBars.length) setHoverIdx(idx);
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

          {/* Resonance Signals */}
          {visibleSignals.map((s, idx) => {
            const localIdx = s.index - start;
            const cx = xAt(localIdx);
            const isBelow = s.type === "left_buy" || s.type === "right_entry";
            const cy = yAt(s.price) + (isBelow ? 12 : -12);
            const meta = signalMeta[s.type];
            return (
              <g key={idx}>
                <circle cx={cx} cy={cy} r="4.5" fill={meta.color} stroke="#020617" strokeWidth="1.2" />
                {visibleBars.length <= 260 && (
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
          })}

          {/* Crosshair */}
          {hoverIdx !== null && visibleBars[hoverIdx] && (
            <line
              x1={xAt(hoverIdx)}
              y1={top}
              x2={xAt(hoverIdx)}
              y2={height - bottom}
              stroke="rgba(226,232,240,0.35)"
              strokeDasharray="3 3"
            />
          )}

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
          onChange={setRange}
          onReset={() => setRange({ start: 0, end: bars.length - 1 })}
        />
      )}
    </div>
  );
}

export function ResonanceSwingPage() {
  const sourcesQuery = useQuery({
    queryKey: ["market-chart-sources"],
    queryFn: marketDataApi.chartSources
  });
  const sources = useMemo(
    () => (sourcesQuery.data?.items ?? []).filter((s) => s.bar_count > 65),
    [sourcesQuery.data?.items]
  );

  const [sourceKey, setSourceKey] = useState("");
  const [params, setParams] = useState<ResonanceParams>(defaultResonanceParams);
  const [showAdvanced, setShowAdvanced] = useState(false);
  const [showBoll, setShowBoll] = useState(true);
  const [result, setResult] = useState<ResonanceBacktestResponse | null>(null);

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
    mutationFn: () => {
      if (!selectedSource) {
        return Promise.reject(new Error("請先在「行情資料」匯入至少 70 根以上的歷史行情"));
      }
      return resonanceApi.backtest({
        instrument_id: selectedSource.version_id ? undefined : selectedSource.instrument.id,
        version_id: selectedSource.version_id,
        interval: selectedSource.interval,
        params
      });
    },
    onSuccess: (data) => setResult(data)
  });

  const patchParam = <K extends keyof ResonanceParams>(key: K, value: ResonanceParams[K]) => {
    setParams((prev) => ({ ...prev, [key]: value }));
  };

  const equityChartData = useMemo(() => {
    if (!result) return [];
    const eq = result.equity;
    const step = Math.max(1, Math.floor(eq.length / 400));
    return eq
      .filter((_, i) => i % step === 0 || i === eq.length - 1)
      .map((pt) => ({
        date: fmtDate(pt.time_ms),
        strategy: Number(((pt.equity - 1) * 100).toFixed(2)),
        buyHold: Number(((pt.buy_hold_equity - 1) * 100).toFixed(2))
      }));
  }, [result]);

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h1 className="flex items-center gap-2 text-lg font-bold text-slate-100">
            <Radar className="h-5 w-5 text-teal-400" />
            多指標共鳴波段系統
          </h1>
          <p className="text-xs text-slate-400">
            結合 MA / RSI / MACD / KDJ / BOLL 五指標共鳴計分，繪製左右側進出訊號並以滿倉多空 (+1 / 0 / -1) 驗證波段績效。
          </p>
        </div>
        <Button
          icon={Play}
          loading={runMutation.isPending}
          onClick={() => runMutation.mutate()}
          disabled={!selectedSource}
        >
          執行共鳴回測
        </Button>
      </div>

      {/* 核心條件列 */}
      <Card>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-6">
          <div className="sm:col-span-2">
            <label className={labelClass}>標的與週期</label>
            <select className={inputClass} value={sourceKey} onChange={(e) => setSourceKey(e.target.value)}>
              {sources.length === 0 && <option value="">尚無足夠長度的行情（至少 70 根）</option>}
              {sources.map((s) => (
                <option key={marketSourceKey(s)} value={marketSourceKey(s)}>
                  {s.instrument.display_name || s.instrument.symbol} [{s.interval}] ({s.bar_count} 根)
                </option>
              ))}
            </select>
          </div>
          <div>
            <label className={labelClass}>訊號模式</label>
            <select
              className={inputClass}
              value={params.trade_mode}
              onChange={(e) => patchParam("trade_mode", e.target.value as ResonanceTradeMode)}
            >
              <option value="combined">左右側合一</option>
              <option value="right_only">純右側順勢</option>
              <option value="left_only">純左側博弈</option>
            </select>
          </div>
          <div>
            <label className={labelClass}>多空方向</label>
            <select
              className={inputClass}
              value={params.allow_short ? "both" : "long"}
              onChange={(e) => patchParam("allow_short", e.target.value === "both")}
            >
              <option value="both">多空雙向 (+1 / -1)</option>
              <option value="long">只做多 (+1 / 0)</option>
            </select>
          </div>
          <div>
            <label className={labelClass}>固定停損 % (0=關閉)</label>
            <input
              type="number"
              min={0}
              max={90}
              step={0.5}
              className={inputClass}
              value={params.stop_loss_pct}
              onChange={(e) => patchParam("stop_loss_pct", Math.max(0, Number(e.target.value)))}
            />
          </div>
          <div>
            <label className={labelClass}>固定停利 % (0=關閉)</label>
            <input
              type="number"
              min={0}
              step={1}
              className={inputClass}
              value={params.take_profit_pct}
              onChange={(e) => patchParam("take_profit_pct", Math.max(0, Number(e.target.value)))}
            />
          </div>
        </div>

        <div className="mt-3 grid grid-cols-2 gap-3 border-t border-white/[0.06] pt-3 sm:grid-cols-4 lg:grid-cols-6">
          <div>
            <label className={labelClass}>左側共鳴門檻 (1–5)</label>
            <input
              type="number"
              min={1}
              max={5}
              className={inputClass}
              value={params.left_min_score}
              onChange={(e) => patchParam("left_min_score", Math.min(5, Math.max(1, Number(e.target.value))))}
            />
          </div>
          <div>
            <label className={labelClass}>右側共鳴門檻 (1–5)</label>
            <input
              type="number"
              min={1}
              max={5}
              className={inputClass}
              value={params.right_min_score}
              onChange={(e) => patchParam("right_min_score", Math.min(5, Math.max(1, Number(e.target.value))))}
            />
          </div>
          <div>
            <label className={labelClass}>成交時點</label>
            <select
              className={inputClass}
              value={params.execution_mode}
              onChange={(e) => patchParam("execution_mode", e.target.value as ResonanceExecutionMode)}
            >
              <option value="next_open">隔根開盤（無偷看）</option>
              <option value="same_close">當根收盤</option>
            </select>
          </div>
          <div>
            <label className={labelClass}>左側冷卻根數</label>
            <input
              type="number"
              min={0}
              className={inputClass}
              value={params.left_cooldown_bars}
              onChange={(e) => patchParam("left_cooldown_bars", Math.max(0, Number(e.target.value)))}
            />
          </div>
          <div className="flex items-end">
            <label className="flex min-h-9 cursor-pointer items-center gap-2 text-xs text-slate-300">
              <input
                type="checkbox"
                checked={showBoll}
                onChange={(e) => setShowBoll(e.target.checked)}
                className="accent-teal-400"
              />
              顯示布林上下軌
            </label>
          </div>
          <div className="flex items-end justify-end">
            <Button
              variant="ghost"
              size="sm"
              icon={showAdvanced ? ChevronUp : ChevronDown}
              onClick={() => setShowAdvanced((v) => !v)}
            >
              {showAdvanced ? "收起指標參數" : "展開指標參數"}
            </Button>
          </div>
        </div>

        {showAdvanced && (
          <div className="mt-3 grid grid-cols-2 gap-3 border-t border-white/[0.06] pt-3 sm:grid-cols-4 lg:grid-cols-6">
            <div>
              <label className={labelClass}>快/中/慢 EMA</label>
              <div className="grid grid-cols-3 gap-1">
                <input
                  type="number"
                  className={inputClass}
                  value={params.fast_ma}
                  onChange={(e) => patchParam("fast_ma", Number(e.target.value))}
                />
                <input
                  type="number"
                  className={inputClass}
                  value={params.mid_ma}
                  onChange={(e) => patchParam("mid_ma", Number(e.target.value))}
                />
                <input
                  type="number"
                  className={inputClass}
                  value={params.slow_ma}
                  onChange={(e) => patchParam("slow_ma", Number(e.target.value))}
                />
              </div>
            </div>
            <div>
              <label className={labelClass}>RSI 週期 / 超賣 / 超買</label>
              <div className="grid grid-cols-3 gap-1">
                <input
                  type="number"
                  className={inputClass}
                  value={params.rsi_period}
                  onChange={(e) => patchParam("rsi_period", Number(e.target.value))}
                />
                <input
                  type="number"
                  className={inputClass}
                  value={params.rsi_oversold}
                  onChange={(e) => patchParam("rsi_oversold", Number(e.target.value))}
                />
                <input
                  type="number"
                  className={inputClass}
                  value={params.rsi_overbought}
                  onChange={(e) => patchParam("rsi_overbought", Number(e.target.value))}
                />
              </div>
            </div>
            <div>
              <label className={labelClass}>MACD 快/慢/訊號</label>
              <div className="grid grid-cols-3 gap-1">
                <input
                  type="number"
                  className={inputClass}
                  value={params.macd_fast}
                  onChange={(e) => patchParam("macd_fast", Number(e.target.value))}
                />
                <input
                  type="number"
                  className={inputClass}
                  value={params.macd_slow}
                  onChange={(e) => patchParam("macd_slow", Number(e.target.value))}
                />
                <input
                  type="number"
                  className={inputClass}
                  value={params.macd_signal}
                  onChange={(e) => patchParam("macd_signal", Number(e.target.value))}
                />
              </div>
            </div>
            <div>
              <label className={labelClass}>KDJ 週期 / 低 / 高</label>
              <div className="grid grid-cols-3 gap-1">
                <input
                  type="number"
                  className={inputClass}
                  value={params.kdj_period}
                  onChange={(e) => patchParam("kdj_period", Number(e.target.value))}
                />
                <input
                  type="number"
                  className={inputClass}
                  value={params.kdj_low}
                  onChange={(e) => patchParam("kdj_low", Number(e.target.value))}
                />
                <input
                  type="number"
                  className={inputClass}
                  value={params.kdj_high}
                  onChange={(e) => patchParam("kdj_high", Number(e.target.value))}
                />
              </div>
            </div>
            <div>
              <label className={labelClass}>BOLL 週期 / 倍數</label>
              <div className="grid grid-cols-2 gap-1">
                <input
                  type="number"
                  className={inputClass}
                  value={params.boll_period}
                  onChange={(e) => patchParam("boll_period", Number(e.target.value))}
                />
                <input
                  type="number"
                  step={0.1}
                  className={inputClass}
                  value={params.boll_std_dev}
                  onChange={(e) => patchParam("boll_std_dev", Number(e.target.value))}
                />
              </div>
            </div>
            <div>
              <label className={labelClass}>乖離門檻 % / 手續費率</label>
              <div className="grid grid-cols-2 gap-1">
                <input
                  type="number"
                  step={0.5}
                  className={inputClass}
                  value={params.bias_threshold_pct}
                  onChange={(e) => patchParam("bias_threshold_pct", Number(e.target.value))}
                />
                <input
                  type="number"
                  step={0.0005}
                  className={inputClass}
                  value={params.fee_rate}
                  onChange={(e) => patchParam("fee_rate", Number(e.target.value))}
                />
              </div>
            </div>
          </div>
        )}

        {runMutation.error && (
          <div className="mt-3 rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
            {String(runMutation.error instanceof Error ? runMutation.error.message : runMutation.error)}
          </div>
        )}
      </Card>

      {/* 回測結果 */}
      {result && (
        <>
          {/* KPI 條 */}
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
              <div className="text-[11px] text-slate-500">年化 {fmtPct(result.summary.annualized_return_pct)}</div>
            </Card>
            <Card className="p-3">
              <div className="text-xs text-slate-400">買進持有對照</div>
              <div className="mt-1 text-lg font-bold text-slate-200">{fmtPct(result.summary.buy_hold_return_pct)}</div>
              <div className="text-[11px] text-slate-500">超額 {fmtPct(result.summary.excess_return_pct)}</div>
            </Card>
            <Card className="p-3">
              <div className="text-xs text-slate-400">最大回撤</div>
              <div className="mt-1 text-lg font-bold text-rose-300">{fmtPct(result.summary.max_drawdown_pct, false)}</div>
              <div className="text-[11px] text-slate-500">
                持有回撤 {fmtPct(result.summary.buy_hold_max_drawdown_pct, false)}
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

          {/* 主圖：K線 + 均線 + 左右側共鳴訊號 */}
          <Card>
            <CardHeader className="mb-2">
              <CardTitle className="text-sm">左右側共鳴訊號圖（游標移動可查看觸發因子）</CardTitle>
              <div className="text-xs text-slate-400">
                左買 {result.summary.signal_counts?.left_buy ?? 0} ・ 右進 {result.summary.signal_counts?.right_entry ?? 0} ・ 右出{" "}
                {result.summary.signal_counts?.right_exit ?? 0} ・ 左頂 {result.summary.signal_counts?.left_sell ?? 0}
              </div>
            </CardHeader>
            <ResonanceSignalChart bars={result.bars} signals={result.signals} showBoll={showBoll} />
          </Card>

          {/* 累積報酬曲線 */}
          <Card>
            <CardHeader className="mb-2">
              <CardTitle className="text-sm">累積報酬曲線（策略 vs 買進持有）</CardTitle>
            </CardHeader>
            <div className="h-60 w-full">
              <ResponsiveContainer width="100%" height="100%">
                <RechartsLineChart data={equityChartData}>
                  <CartesianGrid strokeDasharray="3 3" stroke="rgba(148,163,184,0.12)" />
                  <XAxis dataKey="date" tick={{ fill: "#94a3b8", fontSize: 11 }} minTickGap={40} />
                  <YAxis tick={{ fill: "#94a3b8", fontSize: 11 }} tickFormatter={(v) => `${v}%`} />
                  <Tooltip
                    contentStyle={{ backgroundColor: "#0f172a", border: "1px solid rgba(255,255,255,0.1)" }}
                    formatter={(v: number) => `${v}%`}
                  />
                  <Line type="monotone" dataKey="strategy" name="共鳴策略" stroke="#2dd4bf" strokeWidth={2} dot={false} />
                  <Line type="monotone" dataKey="buyHold" name="買進持有" stroke="#64748b" strokeWidth={1.5} dot={false} />
                </RechartsLineChart>
              </ResponsiveContainer>
            </div>
          </Card>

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
    </div>
  );
}
