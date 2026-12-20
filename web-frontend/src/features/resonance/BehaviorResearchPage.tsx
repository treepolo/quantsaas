import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Play, RefreshCw, Sliders } from "lucide-react";
import { Card } from "../../shared/ui/Card";
import { Button } from "../../shared/ui/Button";
import { ResearchGroupBar } from "./ResearchGroupBar";
import { EnvironmentInputs } from "./EnvironmentInputs";
import { BehaviorControls, DEFAULT_BEHAVIOR_STATE, behaviorToPayload, type BehaviorState } from "./BehaviorControls";
import { marketDataApi } from "../../shared/services/marketData";
import {
  resonanceApi,
  type BehaviorAnalyzeResponse,
  type BehaviorAxisResult,
  type EngineUnitSpec,
  type MultiEngineSpec
} from "../../shared/services/resonance";

function emptyUnit(id: string, name: string): EngineUnitSpec {
  return {
    id,
    name,
    enabled: true,
    fast_ma_period: { mode: "off", fixed_value: 0 },
    mid_ma_period: { mode: "off", fixed_value: 0 },
    slow_ma_period: { mode: "off", fixed_value: 0 },
    exit_confirm_bars: { mode: "off", fixed_value: 0 },
    downside_vol_period: { mode: "off", fixed_value: 0 },
    calm_vol_cap_pct: { mode: "off", fixed_value: 0 },
    rel_vol_short_period: { mode: "off", fixed_value: 0 },
    rel_vol_long_period: { mode: "off", fixed_value: 0 },
    rel_vol_ratio_cap: { mode: "off", fixed_value: 0 },
    rel_vol_guard_ma_period: { mode: "off", fixed_value: 0 },
    ibs_threshold: { mode: "off", fixed_value: 0 },
    bear_rebound_rsi2: { mode: "off", fixed_value: 0 },
    fast_entry_enabled: false
  };
}

function defaultBaselineLogic(): MultiEngineSpec {
  const u = emptyUnit("base_sma80", "慢線 SMA(80) 基準邏輯");
  u.slow_ma_period = { mode: "fixed", fixed_value: 80 };
  return {
    fusion_mode: "or",
    long_leverage: 1.0,
    fee_rate: 0,
    slippage_rate: 0,
    dividend_yield_pct: 0,
    annual_drag_pct: 0,
    target_vol_pct: 0,
    engines: [u]
  };
}

function DualMetricCurve({ axis }: { axis: BehaviorAxisResult }) {
  const pts = axis.points ?? [];
  if (pts.length === 0) return null;
  const w = 420;
  const h = 150;
  const padL = 38;
  const padR = 12;
  const padT = 14;
  const padB = 24;
  const plotW = w - padL - padR;
  const plotH = h - padT - padB;

  const anns = pts.map((p) => p.annualized_return_pct);
  const mdds = pts.map((p) => Math.abs(p.max_drawdown_pct));
  const maxV = Math.max(20, ...anns, ...mdds);
  const minV = Math.min(0, ...anns);
  const span = Math.max(10, maxV - minV);

  const xOf = (idx: number) =>
    pts.length === 1 ? padL + plotW / 2 : padL + (idx / (pts.length - 1)) * plotW;
  const yOf = (val: number) => padT + ((maxV - val) / span) * plotH;

  const annPath = pts.map((p, i) => `${i === 0 ? "M" : "L"}${xOf(i).toFixed(1)},${yOf(p.annualized_return_pct).toFixed(1)}`).join(" ");
  const mddPath = pts.map((p, i) => `${i === 0 ? "M" : "L"}${xOf(i).toFixed(1)},${yOf(Math.abs(p.max_drawdown_pct)).toFixed(1)}`).join(" ");

  return (
    <svg viewBox={`0 0 ${w} ${h}`} className="w-full overflow-visible">
      <line x1={padL} y1={yOf(0)} x2={w - padR} y2={yOf(0)} stroke="rgba(255,255,255,0.12)" strokeDasharray="3 3" />
      <path d={annPath} fill="none" stroke="#2dd4bf" strokeWidth={2.2} />
      <path d={mddPath} fill="none" stroke="#f43f5e" strokeWidth={1.8} strokeDasharray="4 2" />
      {pts.map((p, i) => (
        <g key={p.value_label}>
          <circle cx={xOf(i)} cy={yOf(p.annualized_return_pct)} r={3.5} fill="#2dd4bf" />
          <circle cx={xOf(i)} cy={yOf(Math.abs(p.max_drawdown_pct))} r={3} fill="#f43f5e" />
          <text x={xOf(i)} y={h - 6} textAnchor="middle" className="fill-slate-400 text-[9px] font-mono">
            {p.value_label}
          </text>
        </g>
      ))}
      <text x={padL - 4} y={padT + 4} textAnchor="end" className="fill-slate-500 text-[9px] font-mono">
        {Math.round(maxV)}%
      </text>
      <text x={padL - 4} y={yOf(0) + 3} textAnchor="end" className="fill-slate-500 text-[9px] font-mono">
        0%
      </text>
    </svg>
  );
}

export function BehaviorResearchPage() {
  const queryClient = useQueryClient();
  const [pageTab, setPageTab] = useState<"coverage" | "lab">("coverage");
  const [activeGroupId, setActiveGroupId] = useState(0);

  const sourcesQuery = useQuery({ queryKey: ["market-chart-sources"], queryFn: marketDataApi.chartSources });
  const catalogQuery = useQuery({ queryKey: ["factor-catalog"], queryFn: resonanceApi.getFactorCatalog });
  const coverageQuery = useQuery({
    queryKey: ["behavior-research-coverage", activeGroupId],
    queryFn: () => resonanceApi.behaviorResearchCoverage(activeGroupId || undefined)
  });

  const sources = useMemo(() => {
    const items = sourcesQuery.data?.items ?? [];
    return items.filter((s) => s.interval === "1d" && s.bar_count >= 30);
  }, [sourcesQuery.data?.items]);

  const [selectedSourceKey, setSelectedSourceKey] = useState("");
  useEffect(() => {
    if (!selectedSourceKey && sources.length > 0) {
      const def = sources.find((s) => s.instrument.symbol === "TQQQ" || s.instrument.symbol === "QQQ") ?? sources[0];
      setSelectedSourceKey(`${def.instrument.id}|${def.version_id}`);
    }
  }, [sources, selectedSourceKey]);

  const activeSource = useMemo(() => {
    const [id, vid] = selectedSourceKey.split("|");
    return sources.find((s) => s.instrument.id === id && String(s.version_id) === vid) ?? sources[0];
  }, [sources, selectedSourceKey]);

  const factors = catalogQuery.data?.factors ?? [];
  const behaviors = catalogQuery.data?.behaviors ?? [];
  const presets = catalogQuery.data?.presets ?? [];

  const [logicMode, setLogicMode] = useState<"preset" | "single_factor">("preset");
  const [selectedPresetId, setSelectedPresetId] = useState("baseline_sma80");
  const [selectedFactorKey, setSelectedFactorKey] = useState("slow_ma_period");
  const [factorFixedVal, setFactorFixedVal] = useState(80);
  const [behaviorKey, setBehaviorKey] = useState(""); // "" = all
  const [customSweepText, setCustomSweepText] = useState("");
  const [feeRatePct, setFeeRatePct] = useState(0);
  const [slippagePct, setSlippagePct] = useState(0);
  const [behavior, setBehavior] = useState<BehaviorState>(DEFAULT_BEHAVIOR_STATE);
  const [result, setResult] = useState<BehaviorAnalyzeResponse | null>(null);
  const [batchProgress, setBatchProgress] = useState<string | null>(null);

  const buildBaseLogic = (): MultiEngineSpec => {
    let base = defaultBaselineLogic();
    if (logicMode === "single_factor") {
      const f = factors.find((x) => x.key === selectedFactorKey);
      const u = emptyUnit(`factor_${selectedFactorKey}`, f?.label || selectedFactorKey);
      (u as unknown as Record<string, unknown>)[selectedFactorKey] = {
        mode: "fixed",
        fixed_value: factorFixedVal || f?.default_value || 20
      };
      if (selectedFactorKey === "calm_vol_cap_pct") {
        u.downside_vol_period = { mode: "fixed", fixed_value: 20 };
      } else if (selectedFactorKey === "rel_vol_ratio_cap") {
        u.rel_vol_short_period = { mode: "fixed", fixed_value: 10 };
        u.rel_vol_long_period = { mode: "fixed", fixed_value: 120 };
      } else if (selectedFactorKey === "mid_ma_period") {
        u.fast_ma_period = { mode: "fixed", fixed_value: 5 };
      }
      base = {
        fusion_mode: "or",
        long_leverage: 1.0,
        fee_rate: feeRatePct / 100,
        slippage_rate: slippagePct / 100,
        dividend_yield_pct: 0.8,
        annual_drag_pct: 0,
        target_vol_pct: 0,
        engines: [u]
      };
    } else if (selectedPresetId !== "baseline_sma80") {
      const p = presets.find((x) => x.id === selectedPresetId);
      if (p) base = JSON.parse(JSON.stringify(p.spec)) as MultiEngineSpec;
    }
    const beh = behaviorToPayload(behavior);
    Object.assign(base, beh);
    base.fee_rate = feeRatePct / 100;
    base.slippage_rate = slippagePct / 100;
    return base;
  };

  const analyzeMutation = useMutation({
    mutationFn: async (overrideBehKey?: string) => {
      if (!activeSource) throw new Error("請先選擇研究標的");
      const targetKey = overrideBehKey !== undefined ? overrideBehKey : behaviorKey;
      const sweepVals =
        targetKey && customSweepText.trim()
          ? customSweepText
              .split(",")
              .map((s) => Number(s.trim()))
              .filter((n) => Number.isFinite(n) && n >= 0)
          : undefined;
      return resonanceApi.behaviorResearchAnalyze({
        instrument_id: activeSource.instrument.id,
        version_id: activeSource.version_id,
        interval: "1d",
        base_logic: buildBaseLogic(),
        behavior_key: targetKey || undefined,
        sweep_values: sweepVals && sweepVals.length > 0 ? sweepVals : undefined
      });
    },
    onSuccess: (res) => {
      setResult(res);
      queryClient.invalidateQueries({ queryKey: ["behavior-research-coverage"] });
    }
  });

  const handleBatchFill = async () => {
    const cov = coverageQuery.data;
    if (!cov) return;
    const pendingItems = cov.items.filter((it) =>
      cov.cells.some((c) => c.instrument_id === it.instrument_id && (c.status === "not_run" || c.status === "needs_resume"))
    );
    if (pendingItems.length === 0) return;
    for (let i = 0; i < pendingItems.length; i++) {
      setBatchProgress(`計算中 (${i + 1}/${pendingItems.length})：${pendingItems[i].symbol}`);
      await resonanceApi.behaviorResearchAnalyze({
        instrument_id: pendingItems[i].instrument_id,
        interval: "1d",
        base_logic: defaultBaselineLogic()
      });
    }
    setBatchProgress(null);
    queryClient.invalidateQueries({ queryKey: ["behavior-research-coverage"] });
  };

  const openLabForCell = (instrumentId: string, bKey: string) => {
    const src = sources.find((s) => s.instrument.id === instrumentId);
    if (src) {
      setSelectedSourceKey(`${src.instrument.id}|${src.version_id}`);
    }
    setBehaviorKey(bKey);
    const bDef = behaviors.find((b) => b.key === bKey);
    if (bDef) setCustomSweepText(bDef.default_sweep.join(", "));
    setPageTab("lab");
    if (src) {
      setTimeout(() => analyzeMutation.mutate(bKey), 50);
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="flex items-center gap-2 text-lg font-semibold text-slate-100">
          <Sliders className="h-5 w-5 text-teal-300" />
          行為研究
        </h1>
        <div className="flex items-center gap-1 rounded-xl border border-white/10 bg-slate-900/70 p-1">
          <button
            type="button"
            onClick={() => setPageTab("coverage")}
            className={`rounded-lg px-3 py-1.5 text-xs font-medium transition ${
              pageTab === "coverage" ? "bg-teal-500/20 text-teal-200" : "text-slate-400 hover:text-slate-200"
            }`}
          >
            研究成果與覆蓋度
          </button>
          <button
            type="button"
            onClick={() => setPageTab("lab")}
            className={`rounded-lg px-3 py-1.5 text-xs font-medium transition ${
              pageTab === "lab" ? "bg-teal-500/20 text-teal-200" : "text-slate-400 hover:text-slate-200"
            }`}
          >
            行為研究操作
          </button>
        </div>
      </div>

      {pageTab === "coverage" && (
        <div className="space-y-4">
          <ResearchGroupBar
            activeGroupId={activeGroupId || coverageQuery.data?.group_id || 0}
            onSelectGroup={setActiveGroupId}
            sources={sources}
          />
          <Card>
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div>
                <div className="text-sm font-semibold text-slate-100">
                  {coverageQuery.data?.group_name || "選定清單"} × 核心行為參數覆蓋度
                </div>
                <div className="mt-0.5 text-xs text-slate-400">
                  已完成：<strong className="font-mono text-teal-300">{coverageQuery.data?.completed_cells ?? 0}</strong> /{" "}
                  {coverageQuery.data?.total_cells ?? 0}（{coverageQuery.data?.coverage_pct ?? 0}%）
                  {batchProgress && <span className="ml-3 text-amber-300">{batchProgress}</span>}
                </div>
              </div>
              <div className="flex items-center gap-2">
                <Button size="sm" variant="secondary" loading={coverageQuery.isFetching} onClick={() => coverageQuery.refetch()}>
                  <RefreshCw className="h-3.5 w-3.5" /> 重新整理
                </Button>
                <Button size="sm" disabled={Boolean(batchProgress)} onClick={handleBatchFill}>
                  <Play className="h-3.5 w-3.5" /> 一鍵補齊未研究項目
                </Button>
              </div>
            </div>
            <div className="mt-3 h-1.5 w-full overflow-hidden rounded-full bg-slate-800">
              <div className="h-full bg-teal-400 transition-all" style={{ width: `${coverageQuery.data?.coverage_pct ?? 0}%` }} />
            </div>

            {coverageQuery.data && (
              <div className="mt-4 overflow-x-auto">
                <table className="w-full text-left text-xs">
                  <thead>
                    <tr className="border-b border-white/10 text-slate-400">
                      <th className="py-2 pr-3">標的</th>
                      {coverageQuery.data.behavior_names.map((bn, idx) => (
                        <th key={coverageQuery.data!.behavior_keys[idx]} className="px-2 py-2 text-center font-medium">
                          {bn}
                        </th>
                      ))}
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-white/5">
                    {coverageQuery.data.items.map((item) => (
                      <tr key={item.instrument_id} className="hover:bg-white/[0.02]">
                        <td className="py-2 pr-3 font-medium text-slate-200">{item.symbol}</td>
                        {coverageQuery.data!.behavior_keys.map((bk) => {
                          const cell = coverageQuery.data!.cells.find(
                            (c) => c.instrument_id === item.instrument_id && c.behavior_key === bk
                          );
                          if (!cell || cell.status === "no_data") {
                            return <td key={bk} className="px-2 py-2 text-center text-slate-600">—</td>;
                          }
                          if (cell.status === "not_run") {
                            return (
                              <td key={bk} className="px-2 py-2 text-center">
                                <button
                                  type="button"
                                  onClick={() => openLabForCell(item.instrument_id, bk)}
                                  className="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-400 hover:bg-slate-700 hover:text-slate-200"
                                >
                                  未研究
                                </button>
                              </td>
                            );
                          }
                          return (
                            <td key={bk} className="px-2 py-2 text-center font-mono">
                              <button
                                type="button"
                                onClick={() => openLabForCell(item.instrument_id, bk)}
                                className="rounded px-1.5 py-0.5 transition hover:bg-teal-500/10"
                              >
                                <div className="text-[11px] font-semibold text-teal-300">{cell.best_val}</div>
                                <div className="text-[10px] text-slate-400">
                                  {cell.best_ann_pct.toFixed(1)}% / {cell.best_max_dd_pct.toFixed(1)}%
                                </div>
                              </button>
                            </td>
                          );
                        })}
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            )}
          </Card>
        </div>
      )}

      {pageTab === "lab" && (
        <div className="space-y-4">
          <Card>
            <div className="grid grid-cols-1 gap-3 md:grid-cols-6">
              <label className="block">
                <span className="mb-1 block text-[11px] text-slate-400">研究標的</span>
                <select
                  className="h-8 w-full rounded border border-white/10 bg-slate-900 px-2 text-xs text-slate-100"
                  value={selectedSourceKey}
                  onChange={(e) => setSelectedSourceKey(e.target.value)}
                >
                  {sources.map((s) => (
                    <option key={`${s.instrument.id}|${s.version_id}`} value={`${s.instrument.id}|${s.version_id}`}>
                      {s.instrument.symbol} · {s.instrument.display_name}
                    </option>
                  ))}
                </select>
              </label>
              <label className="block">
                <span className="mb-1 block text-[11px] text-slate-400">固定邏輯來源</span>
                <select
                  className="h-8 w-full rounded border border-white/10 bg-slate-900 px-2 text-xs text-slate-100"
                  value={logicMode}
                  onChange={(e) => setLogicMode(e.target.value as "preset" | "single_factor")}
                >
                  <option value="preset">引擎 / 模型設定檔</option>
                  <option value="single_factor">指定單一因子</option>
                </select>
              </label>
              {logicMode === "preset" ? (
                <label className="block md:col-span-2">
                  <span className="mb-1 block text-[11px] text-slate-400">固定引擎 / 模型</span>
                  <select
                    className="h-8 w-full rounded border border-white/10 bg-slate-900 px-2 text-xs text-slate-100"
                    value={selectedPresetId}
                    onChange={(e) => setSelectedPresetId(e.target.value)}
                  >
                    <option value="baseline_sma80">慢線 SMA(80) 基準邏輯</option>
                    {presets.map((p) => (
                      <option key={p.id} value={p.id}>{p.name}</option>
                    ))}
                  </select>
                </label>
              ) : (
                <>
                  <label className="block">
                    <span className="mb-1 block text-[11px] text-slate-400">固定因子</span>
                    <select
                      className="h-8 w-full rounded border border-white/10 bg-slate-900 px-2 text-xs text-slate-100"
                      value={selectedFactorKey}
                      onChange={(e) => {
                        const k = e.target.value;
                        setSelectedFactorKey(k);
                        const f = factors.find((x) => x.key === k);
                        if (f) setFactorFixedVal(f.default_value);
                      }}
                    >
                      {factors.map((f) => (
                        <option key={f.key} value={f.key}>{f.label}</option>
                      ))}
                    </select>
                  </label>
                  <label className="block">
                    <span className="mb-1 block text-[11px] text-slate-400">因子定值</span>
                    <input
                      type="number"
                      step="any"
                      className="h-8 w-full rounded border border-white/10 bg-slate-900 px-2 font-mono text-xs text-slate-100"
                      value={factorFixedVal}
                      onChange={(e) => setFactorFixedVal(Number(e.target.value) || 0)}
                    />
                  </label>
                </>
              )}
              <div className="flex flex-wrap items-end gap-2 md:col-span-2">
                <BehaviorControls value={behavior} onChange={setBehavior} />
                <EnvironmentInputs
                  feeRatePct={feeRatePct}
                  slippagePct={slippagePct}
                  onFeeRatePctChange={setFeeRatePct}
                  onSlippagePctChange={setSlippagePct}
                />
              </div>
            </div>

            <div className="mt-3 flex flex-wrap items-end justify-between gap-3 border-t border-white/10 pt-3">
              <div className="flex flex-wrap items-end gap-3">
                <label className="block">
                  <span className="mb-1 block text-[11px] text-slate-400">掃描行為軸</span>
                  <select
                    className="h-8 rounded border border-white/10 bg-slate-900 px-2 text-xs text-slate-100"
                    value={behaviorKey}
                    onChange={(e) => {
                      const k = e.target.value;
                      setBehaviorKey(k);
                      const def = behaviors.find((b) => b.key === k);
                      setCustomSweepText(def ? def.default_sweep.join(", ") : "");
                    }}
                  >
                    <option value="">全部核心行為參數</option>
                    {behaviors.map((b) => (
                      <option key={b.key} value={b.key}>{b.label}</option>
                    ))}
                  </select>
                </label>
                {behaviorKey && (
                  <label className="block">
                    <span className="mb-1 block text-[11px] text-slate-400">自訂掃描數值（逗號分隔）</span>
                    <input
                      className="h-8 w-64 rounded border border-white/10 bg-slate-900 px-2 font-mono text-xs text-slate-100"
                      value={customSweepText}
                      onChange={(e) => setCustomSweepText(e.target.value)}
                    />
                  </label>
                )}
              </div>
              <Button size="sm" loading={analyzeMutation.isPending} onClick={() => analyzeMutation.mutate(undefined)}>
                <Play className="h-3.5 w-3.5" /> 執行行為研究掃描
              </Button>
            </div>
          </Card>

          {result && (
            <>
              <div className="flex flex-wrap items-center gap-4 rounded-xl border border-white/10 bg-slate-950/60 px-4 py-2 text-xs text-slate-300">
                <span>標的：<strong className="text-slate-100">{result.symbol}</strong>（{result.bar_count} 根）</span>
                <span>買進持有年化：<strong className="font-mono text-amber-300">{result.buy_hold_ann_pct.toFixed(1)}%</strong></span>
                <span>買進持有回撤：<strong className="font-mono text-rose-400">{result.buy_hold_max_dd_pct.toFixed(1)}%</strong></span>
              </div>
              <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
                {result.axes.map((ax) => (
                  <Card key={ax.field}>
                    <div className="mb-2 flex items-center justify-between">
                      <div className="text-sm font-semibold text-slate-100">{ax.label}</div>
                      <div className="font-mono text-xs text-teal-300">
                        最佳：{ax.best_val}（年化 {ax.best_ann.toFixed(1)}%）
                      </div>
                    </div>
                    <DualMetricCurve axis={ax} />
                    <div className="mt-2 flex items-center gap-4 text-[10px] text-slate-400">
                      <span className="inline-flex items-center gap-1"><span className="h-2 w-2 rounded-full bg-teal-400" /> 年化報酬 %</span>
                      <span className="inline-flex items-center gap-1"><span className="h-2 w-2 rounded-full bg-rose-500" /> 最大回撤幅度 %</span>
                    </div>
                    <div className="mt-3 overflow-x-auto">
                      <table className="w-full text-left font-mono text-[11px]">
                        <thead>
                          <tr className="border-b border-white/10 text-slate-400">
                            <th className="py-1 pr-2">參數值</th>
                            <th className="px-2 py-1 text-right">年化%</th>
                            <th className="px-2 py-1 text-right">回撤%</th>
                            <th className="px-2 py-1 text-right">卡瑪</th>
                            <th className="px-2 py-1 text-right">筆數</th>
                            <th className="px-2 py-1 text-right">曝險%</th>
                          </tr>
                        </thead>
                        <tbody className="divide-y divide-white/5">
                          {ax.points.map((pt) => (
                            <tr key={pt.value_label}>
                              <td className="py-1 pr-2 text-slate-200">{pt.value_label}</td>
                              <td className="px-2 py-1 text-right text-teal-300">{pt.annualized_return_pct.toFixed(1)}%</td>
                              <td className="px-2 py-1 text-right text-rose-400">{pt.max_drawdown_pct.toFixed(1)}%</td>
                              <td className="px-2 py-1 text-right text-slate-300">{pt.calmar_ratio.toFixed(2)}</td>
                              <td className="px-2 py-1 text-right text-slate-300">{pt.trade_count}</td>
                              <td className="px-2 py-1 text-right text-slate-400">{pt.avg_exposure_pct.toFixed(0)}%</td>
                            </tr>
                          ))}
                        </tbody>
                      </table>
                    </div>
                  </Card>
                ))}
              </div>
            </>
          )}
        </div>
      )}
    </div>
  );
}
