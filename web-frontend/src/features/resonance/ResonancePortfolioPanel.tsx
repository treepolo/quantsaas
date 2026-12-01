import { useMemo, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { BookmarkPlus, ChevronDown, ChevronUp, Layers, Play, Plus, Scale, SlidersHorizontal, Trash2 } from "lucide-react";
import {
  Area,
  AreaChart,
  CartesianGrid,
  Line,
  LineChart as RechartsLineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis
} from "recharts";
import { marketSourceKey } from "../../shared/lib/marketChartSources";
import type { MarketChartSource } from "../../shared/services/marketData";
import {
  defaultResonanceParams,
  resonanceApi,
  type ResonanceParams,
  type ResonancePortfolioBacktestResponse,
  type ResonancePortfolioConfig,
  type ResonancePortfolioLegSpec,
  type ResonancePortfolioStrategy,
  type ResonanceRebalanceMode,
  type ResonanceSavedModel
} from "../../shared/services/resonance";
import { Button } from "../../shared/ui/Button";
import { Card, CardHeader, CardTitle } from "../../shared/ui/Card";

const inputClass =
  "min-h-8 w-full rounded-lg border border-white/10 bg-slate-950/75 px-2.5 text-xs text-slate-100 outline-none focus:border-teal-400/60";
const labelClass = "mb-1 block text-[11px] font-medium text-slate-400";

const rebalanceLabels: Record<ResonanceRebalanceMode, string> = {
  none: "不再平衡（自然漂移）",
  monthly: "每月等權再平衡",
  quarterly: "每季等權再平衡",
  yearly: "每年等權再平衡",
  momentum: "每月動能傾斜輪動",
  inv_vol: "每月反波動風險平價"
};

function fmtDate(ms: number) {
  if (!ms) return "-";
  return new Date(ms).toISOString().slice(0, 10);
}

function fmtPct(v: number, signed = true) {
  if (!Number.isFinite(v)) return "-";
  return `${signed && v > 0 ? "+" : ""}${v.toFixed(2)}%`;
}

function championBaseParams(
  leverage: number,
  targetVolPct: number,
  annualDragPct: number,
  feeRate: number,
  slippageRate: number,
  dividendYieldPct = 0
): ResonanceParams {
  return {
    ...defaultResonanceParams,
    trade_mode: "adaptive_swing",
    allow_short: false,
    regime_filter: true,
    fast_ma: 5,
    mid_ma: 20,
    slow_ma: 100,
    exit_confirm_bars: 3,
    ibs_threshold: 0.15,
    vol_period: 20,
    calm_vol_cap_pct: 28,
    bear_rebound_rsi2: 6,
    stop_loss_pct: 0,
    trailing_stop_pct: 0,
    atr_stop_mult: 0,
    take_profit_pct: 0,
    long_leverage: leverage,
    short_leverage: 1,
    target_vol_pct: targetVolPct,
    rebalance_deadband_pct: targetVolPct > 0 ? 15 : 0,
    annual_drag_pct: annualDragPct,
    dividend_yield_pct: dividendYieldPct,
    fee_rate: feeRate,
    slippage_rate: slippageRate
  };
}

function matchSourceByKeyword(sources: MarketChartSource[], keywords: string[]): MarketChartSource | undefined {
  const daily = sources.filter((s) => s.interval === "1d" && !s.version_id);
  const pool = daily.length > 0 ? daily : sources;
  for (const kw of keywords) {
    const upper = kw.toUpperCase();
    const exact = pool.find(
      (s) =>
        s.instrument.id.toUpperCase() === upper ||
        s.instrument.symbol.toUpperCase() === upper ||
        s.instrument.symbol.toUpperCase() === `^${upper}`
    );
    if (exact) return exact;
  }
  for (const kw of keywords) {
    const upper = kw.toUpperCase();
    const found = pool.find((s) => (s.instrument.display_name || "").toUpperCase().includes(upper));
    if (found) return found;
  }
  return undefined;
}

export function ResonancePortfolioPanel({
  availableSources,
  baseParams,
  startTimeMs,
  endTimeMs
}: {
  availableSources: MarketChartSource[];
  baseParams: ResonanceParams;
  startTimeMs?: number;
  endTimeMs?: number;
}) {
  const queryClient = useQueryClient();
  const resultRef = useRef<HTMLDivElement | null>(null);

  const modelsQuery = useQuery({
    queryKey: ["resonance-saved-models"],
    queryFn: resonanceApi.listModels
  });
  const savedModels: ResonanceSavedModel[] = modelsQuery.data?.items ?? [];

  const strategiesQuery = useQuery({
    queryKey: ["resonance-portfolio-strategies"],
    queryFn: resonanceApi.listPortfolioStrategies
  });
  const savedStrategies: ResonancePortfolioStrategy[] = strategiesQuery.data?.items ?? [];

  const [legs, setLegs] = useState<ResonancePortfolioLegSpec[]>(() => {
    const ndx = matchSourceByKeyword(availableSources, ["NDX", "那斯達克"]);
    const sox = matchSourceByKeyword(availableSources, ["SOX", "費城半導體"]);
    const sp500tr = matchSourceByKeyword(availableSources, ["SP500TR", "標普 500 含息", "GSPC", "標普"]);
    const picked = [ndx, sox, sp500tr].filter((s): s is MarketChartSource => Boolean(s));
    if (picked.length === 0 && availableSources.length > 0) {
      picked.push(availableSources[0]);
    }
    const w = picked.length > 0 ? Number((100 / picked.length).toFixed(2)) : 100;
    const p = championBaseParams(3, 55, 5.5, 0.0002, 0.0005, 0.8);
    return picked.map((s) => ({
      instrument_id: s.version_id ? "" : s.instrument.id,
      version_id: s.version_id || 0,
      symbol_label: s.instrument.display_name || s.instrument.symbol,
      interval: s.interval || "1d",
      weight_pct: w,
      params: { ...p }
    }));
  });

  const [rebalanceMode, setRebalanceMode] = useState<ResonanceRebalanceMode>("momentum");
  const [rebalanceFeeRate, setRebalanceFeeRate] = useState<number>(0.0007);
  const [addSourceKey, setAddSourceKey] = useState<string>("");
  const [saveName, setSaveName] = useState<string>("");
  const [saveNotes, setSaveNotes] = useState<string>("");
  const [activeStrategyId, setActiveStrategyId] = useState<number | null>(null);
  const [activeStrategyLabel, setActiveStrategyLabel] = useState<string>("");
  const [showEditor, setShowEditor] = useState<boolean>(false);
  const [equityScale, setEquityScale] = useState<"linear" | "log">("log");
  const [notice, setNotice] = useState<string | null>(null);
  const [result, setResult] = useState<ResonancePortfolioBacktestResponse | null>(null);

  const runMutation = useMutation({
    mutationFn: (overrideConfig?: ResonancePortfolioConfig) => {
      const cfg: ResonancePortfolioConfig = overrideConfig ?? {
        legs,
        rebalance_mode: rebalanceMode,
        rebalance_fee_rate: rebalanceFeeRate
      };
      if (cfg.legs.length === 0) {
        return Promise.reject(new Error("請至少加入一檔標的"));
      }
      return resonanceApi.portfolioBacktest({
        start_time_ms: startTimeMs,
        end_time_ms: endTimeMs,
        config: cfg
      });
    },
    onSuccess: (data) => {
      setResult(data);
      setNotice(null);
      setTimeout(() => {
        resultRef.current?.scrollIntoView({ behavior: "smooth", block: "start" });
      }, 60);
    }
  });

  const saveStrategyMutation = useMutation({
    mutationFn: () => {
      if (!result) throw new Error("請先執行組合回測再存入策略庫");
      const defaultName = `${result.config.legs.map((l) => l.symbol_label).join("+")}（${rebalanceLabels[result.config.rebalance_mode]}）`;
      return resonanceApi.createPortfolioStrategy({
        name: saveName.trim() || defaultName,
        notes:
          saveNotes.trim() ||
          `Calmar ${result.summary.calmar_ratio.toFixed(2)}・年化 ${fmtPct(result.summary.annualized_return_pct)}・最大回撤 -${Math.abs(result.summary.max_drawdown_pct).toFixed(2)}%`,
        tags: `${result.config.legs.length}檔,${result.config.rebalance_mode}`,
        config: result.config,
        summary: result.summary,
        legs: result.legs
      });
    },
    onSuccess: (saved) => {
      setNotice(`已存入組合策略庫：「${saved.name}」`);
      setActiveStrategyId(saved.id);
      setActiveStrategyLabel(`#${saved.id} ${saved.name}`);
      setSaveName("");
      setSaveNotes("");
      queryClient.invalidateQueries({ queryKey: ["resonance-portfolio-strategies"] });
    }
  });

  const deleteStrategyMutation = useMutation({
    mutationFn: (id: number) => resonanceApi.deletePortfolioStrategy(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["resonance-portfolio-strategies"] });
    }
  });

  const handleAddLeg = () => {
    const src = availableSources.find((s) => marketSourceKey(s) === addSourceKey) ?? availableSources[0];
    if (!src) return;
    setLegs((prev) => {
      const nextCount = prev.length + 1;
      const eqW = Number((100 / nextCount).toFixed(2));
      const newLeg: ResonancePortfolioLegSpec = {
        instrument_id: src.version_id ? "" : src.instrument.id,
        version_id: src.version_id || 0,
        symbol_label: src.instrument.display_name || src.instrument.symbol,
        interval: src.interval || "1d",
        weight_pct: eqW,
        params: { ...baseParams }
      };
      return [...prev, newLeg];
    });
  };

  const handleEqualizeWeights = () => {
    setLegs((prev) => {
      if (prev.length === 0) return prev;
      const w = Number((100 / prev.length).toFixed(2));
      return prev.map((l) => ({ ...l, weight_pct: w }));
    });
  };

  const applyModelToAllLegs = (modelId: number) => {
    const m = savedModels.find((x) => x.id === modelId);
    if (!m) return;
    setLegs((prev) => prev.map((l) => ({ ...l, params: { ...m.params } })));
    setNotice(`已將模型「${m.name}」參數套用到全部 ${legs.length} 檔標的`);
  };

  const loadStrategy = (s: ResonancePortfolioStrategy) => {
    setActiveStrategyId(s.id);
    setActiveStrategyLabel(`#${s.id} ${s.name}`);
    setLegs(s.config.legs);
    setRebalanceMode(s.config.rebalance_mode || "quarterly");
    setRebalanceFeeRate(s.config.rebalance_fee_rate ?? 0.0007);
    setSaveName(s.name);
    setSaveNotes(s.notes || "");
    runMutation.mutate(s.config);
  };

  const chartData = useMemo(() => {
    if (!result) return [];
    const eq = result.equity;
    const step = Math.max(1, Math.ceil(eq.length / 450));
    const out: { date: string; strategy: number; buyHold: number; levBuyHold: number; dd: number; invested: number }[] = [];
    for (let i = 0; i < eq.length; i += step) {
      const pt = eq[i];
      out.push({
        date: fmtDate(pt.time_ms),
        strategy: Number(pt.equity.toFixed(4)),
        buyHold: Number(pt.buy_hold_equity.toFixed(4)),
        levBuyHold: Number((pt.lev_buy_hold_equity ?? pt.buy_hold_equity).toFixed(4)),
        dd: Number((-Math.abs(pt.drawdown_pct)).toFixed(2)),
        invested: Number((pt.invested_pct ?? 0).toFixed(1))
      });
    }
    if (eq.length > 0 && (eq.length - 1) % step !== 0) {
      const last = eq[eq.length - 1];
      out.push({
        date: fmtDate(last.time_ms),
        strategy: Number(last.equity.toFixed(4)),
        buyHold: Number(last.buy_hold_equity.toFixed(4)),
        levBuyHold: Number((last.lev_buy_hold_equity ?? last.buy_hold_equity).toFixed(4)),
        dd: Number((-Math.abs(last.drawdown_pct)).toFixed(2)),
        invested: Number((last.invested_pct ?? 0).toFixed(1))
      });
    }
    return out;
  }, [result]);

  const hasLeveragedLeg = useMemo(
    () => Boolean(result?.config.legs.some((l) => (l.params.long_leverage || 1) > 1.01)),
    [result]
  );

  const avgInvestedPct = useMemo(() => {
    if (!result || result.equity.length === 0) return 0;
    let sum = 0;
    for (const pt of result.equity) sum += pt.invested_pct ?? 0;
    return sum / result.equity.length;
  }, [result]);

  return (
    <div className="space-y-4">
      {notice && (
        <div className="flex items-center justify-between rounded-lg border border-teal-500/40 bg-teal-500/10 px-3 py-2 text-xs text-teal-200">
          <span>{notice}</span>
          <button type="button" className="text-teal-300 hover:underline" onClick={() => setNotice(null)}>
            關閉
          </button>
        </div>
      )}

      {/* 1. 組合策略庫（置頂！點「載入並回測」立刻看成果） */}
      <Card>
        <CardHeader>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div>
              <CardTitle className="flex items-center gap-2 text-sm">
                <BookmarkPlus className="h-4 w-4 text-amber-400" />
                組合策略庫（已保存 {savedStrategies.length} 套實戰策略・點任一張即可回測）
              </CardTitle>
              <p className="mt-1 text-[11px] text-slate-400">
                點「載入並回測」會自動帶入所有標的與參數並捲動到下方結果圖表；上方「區間篩選」可直接用來測 2008 / 2022 / 近 3 年表現。
              </p>
            </div>
            <Button
              variant="secondary"
              icon={SlidersHorizontal}
              onClick={() => setShowEditor((v) => !v)}
            >
              {showEditor ? "收合自訂參數" : "自訂／微調組合參數"}
              {showEditor ? <ChevronUp className="ml-1 h-3.5 w-3.5" /> : <ChevronDown className="ml-1 h-3.5 w-3.5" />}
            </Button>
          </div>
        </CardHeader>

        {savedStrategies.length === 0 ? (
          <div className="py-6 text-center text-xs text-slate-500">
            尚未保存任何組合策略。請展開「自訂／微調組合參數」執行回測後存入。
          </div>
        ) : (
          <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
            {savedStrategies.map((s) => {
              const isSelected = activeStrategyId === s.id;
              return (
                <div
                  key={s.id}
                  className={`flex flex-col justify-between rounded-xl border p-3.5 transition ${
                    isSelected
                      ? "border-teal-400/70 bg-teal-500/10 ring-1 ring-teal-400/40"
                      : "border-white/10 bg-slate-950/60 hover:border-white/20"
                  }`}
                >
                  <div className="space-y-2">
                    <div className="flex items-start justify-between gap-2">
                      <div>
                        <div className="flex flex-wrap items-center gap-2 text-sm font-semibold text-slate-100">
                          <span>
                            #{s.id} {s.name}
                          </span>
                          {isSelected && (
                            <span className="rounded bg-teal-500/25 px-1.5 py-0.5 text-[10px] font-medium text-teal-200">
                              檢視中
                            </span>
                          )}
                        </div>
                        <div className="mt-0.5 text-[11px] text-slate-400">
                          {s.leg_count} 檔標的・{rebalanceLabels[s.rebalance_mode] || s.rebalance_mode}・費率{" "}
                          {((s.config.rebalance_fee_rate || 0) * 100).toFixed(2)}%
                        </div>
                      </div>
                      <button
                        type="button"
                        className="rounded p-1 text-slate-500 hover:bg-rose-500/20 hover:text-rose-300"
                        onClick={() => deleteStrategyMutation.mutate(s.id)}
                        title="刪除此組合策略"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </div>

                    {s.notes && <p className="text-xs leading-relaxed text-slate-300">{s.notes}</p>}

                    <div className="flex flex-wrap gap-1.5">
                      {s.config.legs.map((l, idx) => (
                        <span
                          key={idx}
                          className="rounded-md border border-white/10 bg-slate-900/80 px-2 py-0.5 font-mono text-[10px] text-slate-300"
                        >
                          {l.symbol_label} {l.weight_pct.toFixed(0)}%・{l.params.long_leverage}x
                          {l.params.target_vol_pct ? `・波動${l.params.target_vol_pct}%` : "・滿倉"}
                        </span>
                      ))}
                    </div>

                    <div className="grid grid-cols-4 gap-2 rounded-lg border border-white/5 bg-slate-900/50 p-2 text-center font-mono text-xs">
                      <div>
                        <div className="text-[10px] text-slate-500">年化報酬</div>
                        <div className="font-semibold text-teal-300">{fmtPct(s.annualized_return_pct)}</div>
                      </div>
                      <div>
                        <div className="text-[10px] text-slate-500">最大回撤</div>
                        <div className="font-semibold text-rose-400">-{Math.abs(s.max_drawdown_pct).toFixed(2)}%</div>
                      </div>
                      <div>
                        <div className="text-[10px] text-slate-500">Calmar</div>
                        <div className="font-semibold text-amber-300">{s.calmar_ratio.toFixed(2)}</div>
                      </div>
                      <div>
                        <div className="text-[10px] text-slate-500">年度勝率</div>
                        <div className="font-semibold text-sky-300">
                          {s.summary?.total_years
                            ? `${(s.summary.yearly_win_rate_pct || 0).toFixed(0)}%`
                            : fmtPct(s.total_return_pct)}
                        </div>
                      </div>
                    </div>
                  </div>

                  <div className="mt-3 flex justify-end">
                    <Button
                      icon={Play}
                      loading={runMutation.isPending && activeStrategyId === s.id}
                      onClick={() => loadStrategy(s)}
                    >
                      載入並回測
                    </Button>
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </Card>

      {/* 2. 進階自訂組合編輯器（預設收合，避免一堆選填下拉框造成干擾） */}
      {showEditor && (
        <Card>
          <CardHeader>
            <div className="flex flex-wrap items-center justify-between gap-2">
              <CardTitle className="flex items-center gap-2 text-sm">
                <Layers className="h-4 w-4 text-teal-400" />
                自訂／微調組合參數（選填，直接用上方策略庫可忽略此區）
              </CardTitle>
              <div className="flex flex-wrap items-center gap-2">
                <Button variant="secondary" icon={Scale} onClick={handleEqualizeWeights} disabled={legs.length === 0}>
                  平均分配權重
                </Button>
                <Button
                  icon={Play}
                  loading={runMutation.isPending}
                  onClick={() => {
                    setActiveStrategyId(null);
                    setActiveStrategyLabel("自訂組合");
                    runMutation.mutate(undefined);
                  }}
                  disabled={legs.length === 0}
                >
                  執行自訂組合回測
                </Button>
              </div>
            </div>
          </CardHeader>

          <div className="space-y-3">
            <div className="grid grid-cols-1 gap-3 rounded-xl border border-white/10 bg-slate-950/50 p-3 sm:grid-cols-2 lg:grid-cols-4">
              <div>
                <label className={labelClass}>再平衡／輪動方式</label>
                <select
                  className={inputClass}
                  value={rebalanceMode}
                  onChange={(e) => setRebalanceMode(e.target.value as ResonanceRebalanceMode)}
                >
                  <option value="momentum">每月動能傾斜輪動（高年勝率推薦）</option>
                  <option value="inv_vol">每月反波動風險平價</option>
                  <option value="quarterly">每季等權再平衡</option>
                  <option value="monthly">每月等權再平衡</option>
                  <option value="yearly">每年等權再平衡</option>
                  <option value="none">不再平衡（自然漂移）</option>
                </select>
              </div>
              <div>
                <label className={labelClass}>調倉費率（單邊）</label>
                <input
                  type="number"
                  step="0.0001"
                  min={0}
                  max={0.02}
                  className={inputClass}
                  value={rebalanceFeeRate}
                  onChange={(e) => setRebalanceFeeRate(Number(e.target.value) || 0)}
                />
              </div>
              <div>
                <label className={labelClass}>（選填）批次覆蓋全部標的模型</label>
                <select
                  className={inputClass}
                  defaultValue=""
                  onChange={(e) => {
                    const id = Number(e.target.value);
                    if (id > 0) applyModelToAllLegs(id);
                    e.target.value = "";
                  }}
                >
                  <option value="">— 保持目前參數 —</option>
                  {savedModels.map((m) => (
                    <option key={m.id} value={m.id}>
                      #{m.id} {m.name} ({m.params.long_leverage}x / 波動 {m.params.target_vol_pct || 0}%)
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <label className={labelClass}>（選填）新增一檔標的</label>
                <div className="flex gap-1.5">
                  <select
                    className={inputClass}
                    value={addSourceKey}
                    onChange={(e) => setAddSourceKey(e.target.value)}
                  >
                    <option value="">選擇行情...</option>
                    {availableSources.map((s) => (
                      <option key={marketSourceKey(s)} value={marketSourceKey(s)}>
                        {s.instrument.display_name || s.instrument.symbol} [{s.interval}]
                      </option>
                    ))}
                  </select>
                  <Button variant="secondary" icon={Plus} onClick={handleAddLeg}>
                    加入
                  </Button>
                </div>
              </div>
            </div>

            <div className="overflow-x-auto rounded-xl border border-white/10">
              <table className="w-full min-w-[720px] text-left text-xs">
                <thead className="border-b border-white/10 bg-slate-950/70 text-[11px] text-slate-400">
                  <tr>
                    <th className="px-3 py-2">標的</th>
                    <th className="px-2 py-2 w-24">目標權重 %</th>
                    <th className="px-2 py-2 w-24">多頭槓桿</th>
                    <th className="px-2 py-2 w-28">目標波動 % (0=滿倉)</th>
                    <th className="px-2 py-2 w-24">年化費用 %</th>
                    <th className="px-2 py-2 w-24">還原股息 %</th>
                    <th className="px-2 py-2 w-12 text-center">移除</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-white/5">
                  {legs.map((leg, idx) => (
                    <tr key={`${leg.instrument_id}-${leg.version_id}-${idx}`} className="bg-slate-900/30">
                      <td className="px-3 py-2 font-medium text-slate-100">
                        {leg.symbol_label}
                        <span className="ml-1.5 text-[10px] text-slate-400">[{leg.interval}]</span>
                      </td>
                      <td className="px-2 py-1.5">
                        <input
                          type="number"
                          step="0.5"
                          min={1}
                          max={100}
                          className={inputClass}
                          value={leg.weight_pct}
                          onChange={(e) => {
                            const val = Number(e.target.value) || 0;
                            setLegs((prev) => prev.map((x, i) => (i === idx ? { ...x, weight_pct: val } : x)));
                          }}
                        />
                      </td>
                      <td className="px-2 py-1.5">
                        <select
                          className={inputClass}
                          value={leg.params.long_leverage || 1}
                          onChange={(e) => {
                            const lev = Number(e.target.value) || 1;
                            const autoDrag = lev >= 3 ? 5.5 : lev >= 2 ? 3.1 : 0.2;
                            setLegs((prev) =>
                              prev.map((x, i) =>
                                i === idx
                                  ? { ...x, params: { ...x.params, long_leverage: lev, annual_drag_pct: autoDrag } }
                                  : x
                              )
                            );
                          }}
                        >
                          <option value={1}>1x 原型</option>
                          <option value={2}>2x 正二</option>
                          <option value={3}>3x 正三</option>
                        </select>
                      </td>
                      <td className="px-2 py-1.5">
                        <input
                          type="number"
                          step="5"
                          min={0}
                          max={200}
                          className={inputClass}
                          value={leg.params.target_vol_pct || 0}
                          onChange={(e) => {
                            const tv = Number(e.target.value) || 0;
                            setLegs((prev) =>
                              prev.map((x, i) =>
                                i === idx
                                  ? {
                                      ...x,
                                      params: {
                                        ...x.params,
                                        target_vol_pct: tv,
                                        rebalance_deadband_pct: tv > 0 ? 15 : 0
                                      }
                                    }
                                  : x
                              )
                            );
                          }}
                        />
                      </td>
                      <td className="px-2 py-1.5">
                        <input
                          type="number"
                          step="0.1"
                          min={0}
                          max={15}
                          className={inputClass}
                          value={leg.params.annual_drag_pct || 0}
                          onChange={(e) => {
                            const drag = Number(e.target.value) || 0;
                            setLegs((prev) =>
                              prev.map((x, i) =>
                                i === idx ? { ...x, params: { ...x.params, annual_drag_pct: drag } } : x
                              )
                            );
                          }}
                        />
                      </td>
                      <td className="px-2 py-1.5">
                        <input
                          type="number"
                          step="0.2"
                          min={0}
                          max={20}
                          className={inputClass}
                          value={leg.params.dividend_yield_pct || 0}
                          onChange={(e) => {
                            const div = Number(e.target.value) || 0;
                            setLegs((prev) =>
                              prev.map((x, i) =>
                                i === idx ? { ...x, params: { ...x.params, dividend_yield_pct: div } } : x
                              )
                            );
                          }}
                        />
                      </td>
                      <td className="px-2 py-1.5 text-center">
                        <button
                          type="button"
                          className="rounded p-1 text-slate-400 hover:bg-rose-500/20 hover:text-rose-300"
                          onClick={() => setLegs((prev) => prev.filter((_, i) => i !== idx))}
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        </Card>
      )}

      {runMutation.error && (
        <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-300">
          {runMutation.error instanceof Error ? runMutation.error.message : String(runMutation.error)}
        </div>
      )}

      {/* 3. 組合回測結果區（自動捲動定位於此） */}
      <div ref={resultRef}>
        {result && (
          <Card>
            <CardHeader>
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div>
                  <CardTitle className="text-sm text-teal-200">
                    {activeStrategyLabel ? `目前結果：${activeStrategyLabel}` : "組合回測結果"}
                  </CardTitle>
                  <div className="mt-0.5 text-[11px] text-slate-400">
                    區間 {fmtDate(result.summary.start_time_ms)} ～ {fmtDate(result.summary.end_time_ms)}（共{" "}
                    {result.summary.trading_days} 交易日）・{rebalanceLabels[result.config.rebalance_mode]}
                  </div>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <Button
                    variant="secondary"
                    icon={Play}
                    loading={runMutation.isPending}
                    onClick={() => runMutation.mutate(undefined)}
                  >
                    套用上方日期重跑
                  </Button>
                  <input
                    type="text"
                    placeholder="另存新策略名稱..."
                    className="h-8 w-44 rounded-lg border border-white/10 bg-slate-950/75 px-2.5 text-xs text-slate-100"
                    value={saveName}
                    onChange={(e) => setSaveName(e.target.value)}
                  />
                  <Button
                    variant="secondary"
                    icon={BookmarkPlus}
                    loading={saveStrategyMutation.isPending}
                    onClick={() => saveStrategyMutation.mutate()}
                  >
                    另存策略庫
                  </Button>
                </div>
              </div>
            </CardHeader>

            <div className="space-y-4">
              {/* KPI 卡片 */}
              <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-3 lg:grid-cols-6">
                <div className="rounded-xl border border-white/10 bg-slate-950/60 p-3">
                  <div className="text-[11px] text-slate-400">組合總報酬</div>
                  <div className="mt-1 font-mono text-base font-bold text-emerald-400">
                    {fmtPct(result.summary.total_return_pct)}
                  </div>
                  <div className="text-[10px] text-slate-500">原型 {fmtPct(result.summary.buy_hold_return_pct)}</div>
                  {hasLeveragedLeg && result.summary.lev_buy_hold_return_pct !== undefined && (
                    <div className="text-[10px] text-purple-300">
                      同倍槓桿 {fmtPct(result.summary.lev_buy_hold_return_pct)}
                    </div>
                  )}
                </div>
                <div className="rounded-xl border border-white/10 bg-slate-950/60 p-3">
                  <div className="text-[11px] text-slate-400">年化報酬率</div>
                  <div className="mt-1 font-mono text-base font-bold text-teal-300">
                    {fmtPct(result.summary.annualized_return_pct)}
                  </div>
                  <div className="text-[10px] text-slate-500">原型 {fmtPct(result.summary.buy_hold_annualized_pct)}</div>
                  {hasLeveragedLeg && result.summary.lev_buy_hold_annualized_pct !== undefined && (
                    <div className="text-[10px] text-purple-300">
                      同倍槓桿 {fmtPct(result.summary.lev_buy_hold_annualized_pct)}
                    </div>
                  )}
                </div>
                <div className="rounded-xl border border-white/10 bg-slate-950/60 p-3">
                  <div className="text-[11px] text-slate-400">組合最大回撤</div>
                  <div className="mt-1 font-mono text-base font-bold text-rose-400">
                    -{Math.abs(result.summary.max_drawdown_pct).toFixed(2)}%
                  </div>
                  <div className="text-[10px] text-slate-500">
                    原型 -{Math.abs(result.summary.buy_hold_max_drawdown_pct).toFixed(2)}%
                  </div>
                  {hasLeveragedLeg && result.summary.lev_buy_hold_max_drawdown_pct !== undefined && (
                    <div className="text-[10px] text-purple-300">
                      同倍槓桿 -{Math.abs(result.summary.lev_buy_hold_max_drawdown_pct).toFixed(2)}%
                    </div>
                  )}
                </div>
                <div className="rounded-xl border border-white/10 bg-slate-950/60 p-3">
                  <div className="text-[11px] text-slate-400">卡瑪比率 (Calmar)</div>
                  <div className="mt-1 font-mono text-base font-bold text-amber-300">
                    {result.summary.calmar_ratio.toFixed(2)}
                  </div>
                  <div className="text-[10px] text-slate-500">年化 ÷ 最大回撤</div>
                </div>
                <div className="rounded-xl border border-white/10 bg-slate-950/60 p-3">
                  <div className="text-[11px] text-slate-400">年度勝率（贏大盤年數）</div>
                  <div className="mt-1 font-mono text-base font-bold text-sky-300">
                    {result.summary.total_years
                      ? `${result.summary.win_years}/${result.summary.total_years} (${(result.summary.yearly_win_rate_pct || 0).toFixed(0)}%)`
                      : `${result.summary.rebalance_count} 次調倉`}
                  </div>
                  <div className="text-[10px] text-slate-500">
                    最差年超額 {fmtPct(result.summary.worst_year_alpha_pct ?? 0)}・調倉 {result.summary.rebalance_count} 次
                  </div>
                </div>
                <div className="rounded-xl border border-white/10 bg-slate-950/60 p-3">
                  <div className="text-[11px] text-slate-400">相對基準超額</div>
                  <div
                    className={`mt-1 font-mono text-base font-bold ${
                      result.summary.excess_return_pct >= 0 ? "text-emerald-300" : "text-rose-300"
                    }`}
                  >
                    {fmtPct(result.summary.excess_return_pct)}
                  </div>
                  <div className="text-[10px] text-slate-500">策略 − 等權買入持有</div>
                </div>
              </div>

              {/* 淨值曲線圖 */}
              <div className="space-y-2">
                <div className="flex items-center justify-between text-xs text-slate-400">
                  <span>
                    組合複利淨值曲線（綠：組合策略｜灰虛線：1x 原型買入持有
                    {hasLeveragedLeg ? "｜紫虛線：同倍數槓桿買入持有" : ""}）
                  </span>
                  <div className="inline-flex rounded-lg border border-white/10 bg-slate-950/70 p-0.5">
                    <button
                      type="button"
                      onClick={() => setEquityScale("log")}
                      className={`rounded-md px-2 py-0.5 text-[11px] ${
                        equityScale === "log" ? "bg-teal-500/25 text-teal-200" : "text-slate-400"
                      }`}
                    >
                      對數座標
                    </button>
                    <button
                      type="button"
                      onClick={() => setEquityScale("linear")}
                      className={`rounded-md px-2 py-0.5 text-[11px] ${
                        equityScale === "linear" ? "bg-teal-500/25 text-teal-200" : "text-slate-400"
                      }`}
                    >
                      線性座標
                    </button>
                  </div>
                </div>
                <div className="h-[280px] w-full rounded-xl border border-white/10 bg-[#070d1b] p-2">
                  <ResponsiveContainer width="100%" height="100%">
                    <RechartsLineChart data={chartData}>
                      <CartesianGrid stroke="rgba(148,163,184,0.12)" strokeDasharray="3 3" />
                      <XAxis dataKey="date" tick={{ fill: "#94a3b8", fontSize: 10 }} minTickGap={40} />
                      <YAxis
                        scale={equityScale}
                        domain={["auto", "auto"]}
                        tick={{ fill: "#94a3b8", fontSize: 10 }}
                        width={56}
                      />
                      <Tooltip
                        contentStyle={{
                          backgroundColor: "#0f172a",
                          border: "1px solid rgba(255,255,255,0.12)",
                          borderRadius: "8px",
                          fontSize: "12px"
                        }}
                      />
                      <Line
                        type="monotone"
                        dataKey="strategy"
                        name="組合策略淨值"
                        stroke="#14b8a6"
                        strokeWidth={2}
                        dot={false}
                      />
                      <Line
                        type="monotone"
                        dataKey="buyHold"
                        name="1x 原型買入持有"
                        stroke="#64748b"
                        strokeWidth={1.5}
                        strokeDasharray="4 4"
                        dot={false}
                      />
                      {hasLeveragedLeg && (
                        <Line
                          type="monotone"
                          dataKey="levBuyHold"
                          name="同倍數槓桿買入持有"
                          stroke="#a855f7"
                          strokeWidth={1.5}
                          strokeDasharray="3 3"
                          dot={false}
                        />
                      )}
                    </RechartsLineChart>
                  </ResponsiveContainer>
                </div>
              </div>

              {/* 每日總持股倉位水位圖（部位大小控制視覺化） */}
              <div className="space-y-1.5">
                <div className="flex flex-wrap items-center justify-between gap-2 text-xs text-slate-400">
                  <span>每日總持股倉位水位 %（0%＝全現金避險｜100%＝滿倉｜中間水位＝動態波動縮倉控管）</span>
                  <span className="font-mono text-[11px] text-amber-300">
                    區間平均持股水位：{avgInvestedPct.toFixed(1)}%
                  </span>
                </div>
                <div className="h-[130px] w-full rounded-xl border border-white/10 bg-[#070d1b] p-2">
                  <ResponsiveContainer width="100%" height="100%">
                    <AreaChart data={chartData}>
                      <CartesianGrid stroke="rgba(148,163,184,0.10)" strokeDasharray="3 3" />
                      <XAxis dataKey="date" tick={{ fill: "#94a3b8", fontSize: 10 }} minTickGap={40} />
                      <YAxis
                        domain={[0, 100]}
                        ticks={[0, 25, 50, 75, 100]}
                        tick={{ fill: "#94a3b8", fontSize: 10 }}
                        tickFormatter={(v) => `${v}%`}
                        width={42}
                      />
                      <Tooltip
                        contentStyle={{
                          backgroundColor: "#0f172a",
                          border: "1px solid rgba(255,255,255,0.12)",
                          borderRadius: "8px",
                          fontSize: "12px"
                        }}
                        formatter={(v: number) => [`${Number(v).toFixed(1)}%`, "持股倉位水位"]}
                      />
                      <Area
                        type="stepAfter"
                        dataKey="invested"
                        name="持股倉位水位"
                        stroke="#f59e0b"
                        fill="rgba(245,158,11,0.22)"
                        strokeWidth={1.5}
                      />
                    </AreaChart>
                  </ResponsiveContainer>
                </div>
              </div>

              {/* 各成分標的明細 */}
              <div className="overflow-x-auto rounded-xl border border-white/10">
                <table className="w-full min-w-[680px] text-left text-xs">
                  <thead className="border-b border-white/10 bg-slate-950/70 text-[11px] text-slate-400">
                    <tr>
                      <th className="px-3 py-2">成分標的</th>
                      <th className="px-2 py-2">基準權重</th>
                      <th className="px-2 py-2">槓桿 / 目標波動</th>
                      <th className="px-2 py-2">單檔總報酬</th>
                      <th className="px-2 py-2">單檔年化</th>
                      <th className="px-2 py-2">單檔最大回撤</th>
                      <th className="px-2 py-2">卡瑪</th>
                      <th className="px-2 py-2">交易次數 / 勝率</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-white/5">
                    {result.legs.map((leg, i) => (
                      <tr key={i} className="bg-slate-900/30">
                        <td className="px-3 py-2 font-medium text-slate-100">{leg.symbol_label}</td>
                        <td className="px-2 py-2 font-mono text-slate-300">{leg.weight_pct.toFixed(1)}%</td>
                        <td className="px-2 py-2 font-mono text-teal-300">
                          {leg.long_leverage}x / {leg.target_vol_pct > 0 ? `波動${leg.target_vol_pct}%` : "滿倉"}
                        </td>
                        <td className="px-2 py-2 font-mono text-emerald-400">{fmtPct(leg.total_return_pct)}</td>
                        <td className="px-2 py-2 font-mono text-teal-200">{fmtPct(leg.annualized_return_pct)}</td>
                        <td className="px-2 py-2 font-mono text-rose-400">-{Math.abs(leg.max_drawdown_pct).toFixed(2)}%</td>
                        <td className="px-2 py-2 font-mono text-amber-300">{leg.calmar_ratio.toFixed(2)}</td>
                        <td className="px-2 py-2 font-mono text-slate-300">
                          {leg.trade_count} 筆 ({leg.win_rate.toFixed(1)}%)
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          </Card>
        )}
      </div>
    </div>
  );
}
