import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Activity, CheckCircle2, Layers, Play, Plus, RefreshCw, Trash2, X } from "lucide-react";
import { MarketSourcePicker } from "./MarketSourcePicker";
import { ResearchGroupBar } from "./ResearchGroupBar";
import { EnvironmentInputs } from "./EnvironmentInputs";
import { BehaviorControls, DEFAULT_BEHAVIOR_STATE, behaviorToPayload, type BehaviorState } from "./BehaviorControls";
import { marketSourceKey } from "../../shared/lib/marketChartSources";
import { marketDataApi, type MarketChartSource } from "../../shared/services/marketData";
import {
  createBlankEngineUnit,
  defaultFactorScanEngines,
  resonanceApi,
  type FactorCrossCheckResponse,
  type FactorEngineScanInput,
  type FactorEngineScanResult,
  type FactorScanResponse
} from "../../shared/services/resonance";
import { cn } from "../../shared/lib/cn";
import { Button } from "../../shared/ui/Button";
import { Card } from "../../shared/ui/Card";

const PERIOD_PRESETS = [
  { label: "全區間", start: "", end: "" },
  { label: "2000 網泡", start: "2000-01-01", end: "2002-12-31" },
  { label: "2008 海嘯", start: "2007-10-01", end: "2009-06-30" },
  { label: "2016+ 盲測", start: "2016-01-01", end: "" },
  { label: "2022 熊市", start: "2022-01-01", end: "2023-06-30" }
];

type CustomFactorItem = { field: string; label: string; defVal: number; defSweep: string };

function dayStartMs(d: string): number {
  return d ? new Date(`${d}T00:00:00.000Z`).getTime() : 0;
}
function dayEndMs(d: string): number {
  return d ? new Date(`${d}T23:59:59.999Z`).getTime() : 0;
}

export function FactorResearchPage() {
  const queryClient = useQueryClient();
  const [viewTab, setViewTab] = useState<"overview" | "lab">("overview");
  const [activeGroupId, setActiveGroupId] = useState(0);
  const sourcesQuery = useQuery({ queryKey: ["market-chart-sources"], queryFn: marketDataApi.chartSources });
  const catalogQuery = useQuery({ queryKey: ["factor-catalog"], queryFn: resonanceApi.getFactorCatalog });
  const customFactors: CustomFactorItem[] = useMemo(
    () =>
      (catalogQuery.data?.factors ?? []).map((f) => ({
        field: f.key,
        label: f.label,
        defVal: f.default_value,
        defSweep: (f.default_sweep ?? [f.default_value]).join(", ")
      })),
    [catalogQuery.data?.factors]
  );
  const coverageQuery = useQuery({
    queryKey: ["factor-research-coverage", activeGroupId],
    queryFn: () => resonanceApi.factorResearchCoverage(activeGroupId || undefined)
  });
  const removeItemMut = useMutation({
    mutationFn: async (instId: string) => {
      const cov = coverageQuery.data;
      if (!cov || !cov.group_id) return;
      const nextIds = (cov.items ?? []).map((it) => it.instrument_id).filter((id) => id !== instId);
      await resonanceApi.updateResearchGroup(cov.group_id, { instrument_ids: nextIds });
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["research-groups"] });
      queryClient.invalidateQueries({ queryKey: ["factor-research-coverage"] });
      queryClient.invalidateQueries({ queryKey: ["factor-dynamic-coverage"] });
    }
  });
  const sources = useMemo(() => (sourcesQuery.data?.items ?? []).filter((s) => s.can_backtest), [sourcesQuery.data]);

  const [sourceKey, setSourceKey] = useState("");
  useEffect(() => {
    if (!sourceKey && sources.length > 0) {
      const prefer = sources.find((s) => s.instrument.id === "QQQ" && s.interval === "1d") ?? sources[0];
      setSourceKey(marketSourceKey(prefer));
    }
  }, [sources, sourceKey]);

  const activeSource: MarketChartSource | undefined = useMemo(
    () => sources.find((s) => marketSourceKey(s) === sourceKey) ?? sources[0],
    [sources, sourceKey]
  );

  const [startDate, setStartDate] = useState("");
  const [endDate, setEndDate] = useState("");
  const [behavior, setBehavior] = useState<BehaviorState>(DEFAULT_BEHAVIOR_STATE);
  const leverage = behavior.longLeverage;
  const [feeRatePct, setFeeRatePct] = useState(0);
  const [slippagePct, setSlippagePct] = useState(0);
  const [engines, setEngines] = useState<FactorEngineScanInput[]>(() => defaultFactorScanEngines(1.0));
  const [selectedId, setSelectedId] = useState<string>("f2_sma_dnv");
  const [scanData, setScanData] = useState<FactorScanResponse | null>(null);
  const [crossData, setCrossData] = useState<FactorCrossCheckResponse | null>(null);
  const [showBuilder, setShowBuilder] = useState(false);

  // Custom single-engine builder state
  const [customName, setCustomName] = useState("自訂單引擎");
  const [checkedFactors, setCheckedFactors] = useState<Record<string, boolean>>({
    slow_ma_period: true,
    calm_vol_cap_pct: true
  });
  const [fixedVals, setFixedVals] = useState<Record<string, number>>({
    slow_ma_period: 80,
    calm_vol_cap_pct: 28,
    rel_vol_ratio_cap: 1.25,
    mid_ma_period: 20,
    ibs_threshold: 0.15,
    bear_rebound_rsi2: 6,
    exit_confirm_bars: 3
  });
  const [sweepField, setSweepField] = useState("slow_ma_period");
  const [sweepText, setSweepText] = useState("40, 60, 80, 120, 160, 200");

  const crossMutation = useMutation({
    mutationFn: (eng: FactorEngineScanResult) => {
      if (!activeSource) throw new Error("未選擇商品");
      const best = eng.points[eng.best_index] ?? eng.points[0];
      return resonanceApi.factorCrossCheck({
        instrument_id: activeSource.instrument.id,
        version_id: activeSource.version_id,
        interval: activeSource.interval,
        spec: best.spec
      });
    },
    onSuccess: (d) => setCrossData(d)
  });

  const scanMutation = useMutation({
    mutationFn: (engList: FactorEngineScanInput[]) => {
      if (!activeSource) throw new Error("請先選擇行情標的");
      const scaled = engList.map((e) => ({
        ...e,
        long_leverage: leverage,
        annual_drag_pct: leverage > 1 ? 5.5 : 0
      }));
      return resonanceApi.factorResearchScan({
        instrument_id: activeSource.instrument.id,
        version_id: activeSource.version_id,
        interval: activeSource.interval,
        start_time_ms: dayStartMs(startDate),
        end_time_ms: dayEndMs(endDate),
        fee_rate: feeRatePct / 100,
        slippage_rate: slippagePct / 100,
        ...behaviorToPayload(behavior),
        engines: scaled
      });
    },
    onSuccess: (data) => {
      setScanData(data);
      queryClient.invalidateQueries({ queryKey: ["factor-research-coverage"] });
      const target = data.engines.find((e) => e.id === selectedId) ?? data.engines[0];
      if (target) {
        setSelectedId(target.id);
        crossMutation.mutate(target);
      }
    }
  });

  const fillMissingMutation = useMutation({
    mutationFn: async () => {
      const cov = coverageQuery.data;
      if (!cov) return;
      const missingSyms = Array.from(
        new Set(cov.cells.filter((c) => c.status === "not_run" || c.status === "needs_resume").map((c) => c.instrument_id))
      );
      const baseEngines = defaultFactorScanEngines(1.0);
      for (const sym of missingSyms) {
        await resonanceApi.factorResearchScan({
          instrument_id: sym,
          interval: "1d",
          start_time_ms: 0,
          end_time_ms: 0,
          engines: baseEngines
        });
      }
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["factor-research-coverage"] });
    }
  });

  // Auto-run once when entering lab tab
  useEffect(() => {
    if (viewTab === "lab" && activeSource && !scanData && !scanMutation.isPending) {
      scanMutation.mutate(engines);
    }
  }, [viewTab, activeSource]);

  const activeEngineRes = useMemo(
    () => scanData?.engines.find((e) => e.id === selectedId) ?? scanData?.engines[0] ?? null,
    [scanData, selectedId]
  );

  const selectEngineCard = (eng: FactorEngineScanResult) => {
    setSelectedId(eng.id);
    crossMutation.mutate(eng);
  };

  const addCustomEngine = () => {
    const id = `custom_${Date.now()}`;
    const unit = createBlankEngineUnit(id, customName || "自訂單引擎");
    for (const f of customFactors) {
      if (checkedFactors[f.field]) {
        const val = fixedVals[f.field] || f.defVal;
        (unit as Record<string, unknown>)[f.field] = { mode: "fixed", fixed_value: val };
      }
    }
    if (checkedFactors.calm_vol_cap_pct && !checkedFactors.downside_vol_period) {
      unit.downside_vol_period = { mode: "fixed", fixed_value: 20 };
    }
    if (checkedFactors.rel_vol_ratio_cap) {
      if (!checkedFactors.rel_vol_short_period) unit.rel_vol_short_period = { mode: "fixed", fixed_value: 10 };
      if (!checkedFactors.rel_vol_long_period) unit.rel_vol_long_period = { mode: "fixed", fixed_value: 120 };
      if (!checkedFactors.rel_vol_guard_ma_period) {
        unit.rel_vol_guard_ma_period = { mode: "fixed", fixed_value: fixedVals.mid_ma_period || 20 };
      }
    }
    if (checkedFactors.mid_ma_period && !checkedFactors.fast_ma_period) {
      unit.fast_ma_period = { mode: "fixed", fixed_value: 5 };
    }

    const vals = sweepText
      .split(",")
      .map((s) => Number(s.trim()))
      .filter((n) => Number.isFinite(n) && n > 0);
    const axisDef = customFactors.find((f) => f.field === sweepField) ??
      customFactors[0] ?? { field: sweepField, label: sweepField, defVal: 20, defSweep: "20" };
    const nextEng: FactorEngineScanInput = {
      id,
      name: customName || "自訂單引擎",
      base_unit: unit,
      scan_axes: [{ field: sweepField, label: axisDef.label, values: vals.length ? vals : [axisDef.defVal] }],
      long_leverage: leverage,
      annual_drag_pct: leverage > 1 ? 5.5 : 0,
      dividend_yield_pct: 0.8
    };
    const nextList = [...engines, nextEng];
    setEngines(nextList);
    setSelectedId(id);
    setShowBuilder(false);
    scanMutation.mutate(nextList);
  };

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h1 className="flex items-center gap-2 text-xl font-bold text-slate-100">
          <Layers className="h-5 w-5 text-teal-300" />
          因子研究
        </h1>
        <div className="flex rounded-lg border border-white/10 bg-slate-900/70 p-1">
          <button
            type="button"
            onClick={() => setViewTab("overview")}
            className={cn(
              "rounded-md px-3 py-1.5 text-xs font-semibold transition",
              viewTab === "overview" ? "bg-teal-400/20 text-teal-200" : "text-slate-400 hover:text-slate-200"
            )}
          >
            研究成果與覆蓋度
          </button>
          <button
            type="button"
            onClick={() => setViewTab("lab")}
            className={cn(
              "rounded-md px-3 py-1.5 text-xs font-semibold transition",
              viewTab === "lab" ? "bg-teal-400/20 text-teal-200" : "text-slate-400 hover:text-slate-200"
            )}
          >
            因子掃描操作
          </button>
        </div>
      </div>

      {viewTab === "overview" && (
        <Card className="p-4 space-y-4">
          <ResearchGroupBar
            activeGroupId={activeGroupId || coverageQuery.data?.group_id || 0}
            onSelectGroup={setActiveGroupId}
            sources={sources}
          />
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <div className="text-sm font-bold text-slate-100">
                {coverageQuery.data?.group_name || "選定清單"} × 核心單引擎研究覆蓋度
              </div>
              <div className="mt-1 flex items-center gap-3 text-xs text-slate-400">
                <span>
                  已完成：<strong className="font-mono text-teal-300">{coverageQuery.data?.completed_cells ?? 0}</strong> /{" "}
                  {coverageQuery.data?.total_cells ?? 0}（{coverageQuery.data?.coverage_pct ?? 0}%）
                </span>
                {(coverageQuery.data?.needs_resume_cells ?? 0) > 0 && (
                  <span className="text-sky-300">待續算：{coverageQuery.data?.needs_resume_cells} 格</span>
                )}
              </div>
            </div>
            <div className="flex items-center gap-2">
              <Button
                size="sm"
                variant="secondary"
                icon={RefreshCw}
                loading={coverageQuery.isFetching}
                onClick={() => coverageQuery.refetch()}
              >
                重新整理
              </Button>
              <Button
                size="sm"
                icon={Play}
                loading={fillMissingMutation.isPending}
                onClick={() => fillMissingMutation.mutate()}
              >
                一鍵補齊未研究／待續算項目
              </Button>
            </div>
          </div>

          <div className="h-2.5 w-full overflow-hidden rounded-full bg-white/[0.06]">
            <div
              className="h-full rounded-full bg-gradient-to-r from-sky-400 to-teal-400 transition-all"
              style={{ width: `${coverageQuery.data?.coverage_pct ?? 0}%` }}
            />
          </div>

          {coverageQuery.data && (
            <div className="overflow-x-auto">
              <table className="w-full border-collapse text-center text-xs">
                <thead>
                  <tr className="border-b border-white/10 text-slate-400">
                    <th className="py-2 pr-3 text-left">單引擎 \ 選定清單</th>
                    {(coverageQuery.data.items ?? []).map((item) => (
                      <th key={item.instrument_id} className="px-2 py-2 font-mono">
                        <div className="inline-flex items-center gap-1">
                          <span title={`${item.display_name} (${item.symbol})`}>{item.display_name || item.instrument_id}</span>
                          <button
                            type="button"
                            onClick={() => removeItemMut.mutate(item.instrument_id)}
                            className="rounded p-0.5 text-slate-500 hover:bg-white/10 hover:text-rose-300"
                            title="從此分組移除"
                          >
                            <X className="h-3 w-3" />
                          </button>
                        </div>
                        {item.display_name && item.display_name !== item.symbol && (
                          <div className="text-[10px] font-normal text-slate-500">{item.symbol}</div>
                        )}
                      </th>
                    ))}
                  </tr>
                </thead>
                <tbody className="divide-y divide-white/[0.05]">
                  {coverageQuery.data.engine_names.map((engName) => (
                    <tr key={engName}>
                      <td className="py-2 pr-3 text-left font-semibold text-slate-200 whitespace-nowrap">{engName}</td>
                      {(coverageQuery.data!.items ?? []).map((item) => {
                        const bm = item.instrument_id;
                        const cell = coverageQuery.data!.cells.find(
                          (c) => c.instrument_id === bm && c.engine_name === engName
                        );
                        if (!cell || cell.status === "no_data") {
                          return (
                            <td key={bm} className="p-1.5 text-[11px] text-slate-600">
                              無資料
                            </td>
                          );
                        }
                        const bg =
                          cell.status === "up_to_date"
                            ? "border-teal-400/30 bg-teal-400/10 text-teal-200"
                            : cell.status === "needs_resume"
                              ? "border-sky-400/30 bg-sky-400/10 text-sky-200"
                              : "border-white/10 bg-white/[0.02] text-slate-400 hover:border-white/25";
                        return (
                          <td key={bm} className="p-1">
                            <button
                              type="button"
                              onClick={() => {
                                const match = sources.find((s) => s.instrument.id === bm && s.interval === "1d");
                                if (match) setSourceKey(marketSourceKey(match));
                                setSelectedId(cell.engine_id);
                                setViewTab("lab");
                              }}
                              className={cn("w-full rounded-lg border px-2 py-1.5 text-center transition", bg)}
                            >
                              {cell.status === "up_to_date" ? (
                                <>
                                  <div className="font-mono font-bold text-teal-200">
                                    +{(cell.best_cagr_pct ?? 0).toFixed(1)}%
                                  </div>
                                  <div className="font-mono text-[10px] text-rose-300">
                                    {(cell.best_mdd_pct ?? 0).toFixed(1)}% ({cell.best_param_label})
                                  </div>
                                </>
                              ) : cell.status === "needs_resume" ? (
                                <div className="font-mono text-[10.5px]">待續算 +{cell.pending_bars}根</div>
                              ) : (
                                <div className="text-[10.5px]">未研究（點擊補齊）</div>
                              )}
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
      )}

      {viewTab === "lab" && (
        <>
      {/* Top Control Bar */}
      <Card className="p-3">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="flex flex-wrap items-center gap-2">
            <div className="w-64">
              <MarketSourcePicker sources={sources} value={sourceKey} onChange={setSourceKey} fullWidth />
            </div>
            <div className="flex flex-wrap gap-1">
              {PERIOD_PRESETS.map((p) => (
                <button
                  key={p.label}
                  type="button"
                  onClick={() => {
                    setStartDate(p.start);
                    setEndDate(p.end);
                  }}
                  className={cn(
                    "rounded-md border px-2 py-1 text-[11px]",
                    startDate === p.start && endDate === p.end
                      ? "border-teal-400/50 bg-teal-400/15 text-teal-200"
                      : "border-white/10 bg-white/[0.03] text-slate-300"
                  )}
                >
                  {p.label}
                </button>
              ))}
            </div>
            <BehaviorControls value={behavior} onChange={setBehavior} />
            <EnvironmentInputs
              feeRatePct={feeRatePct}
              slippagePct={slippagePct}
              onFeeRatePctChange={setFeeRatePct}
              onSlippagePctChange={setSlippagePct}
            />
          </div>

          <div className="flex flex-wrap items-center gap-2">
            {scanData && (
              <span className="rounded-full border border-teal-400/30 bg-teal-400/10 px-2.5 py-1 font-mono text-[11px] text-teal-200">
                快取命中 {scanData.cache_hits} ・ 續算 {scanData.incremental_resumes} (+{scanData.total_resumed_bars}根) ・ 新算 {scanData.full_computes}
              </span>
            )}
            <Button size="sm" variant="secondary" icon={Plus} onClick={() => setShowBuilder((v) => !v)}>
              自訂單引擎
            </Button>
            <Button size="sm" icon={Play} loading={scanMutation.isPending} onClick={() => scanMutation.mutate(engines)}>
              執行掃描
            </Button>
          </div>
        </div>

        {showBuilder && (
          <div className="mt-3 rounded-xl border border-white/10 bg-slate-950/60 p-3">
            <div className="grid gap-3 md:grid-cols-3">
              <label className="block">
                <span className="mb-1 block text-[11px] text-slate-400">單引擎名稱</span>
                <input
                  className="h-8 w-full rounded border border-white/10 bg-slate-900 px-2 text-xs text-slate-100"
                  value={customName}
                  onChange={(e) => setCustomName(e.target.value)}
                />
              </label>
              <label className="block">
                <span className="mb-1 block text-[11px] text-slate-400">掃描哪個因子的參數</span>
                <select
                  className="h-8 w-full rounded border border-white/10 bg-slate-900 px-2 text-xs text-slate-100"
                  value={sweepField}
                  onChange={(e) => {
                    const f = e.target.value;
                    setSweepField(f);
                    setCheckedFactors((prev) => ({ ...prev, [f]: true }));
                    const def = customFactors.find((x) => x.field === f);
                    if (def) setSweepText(def.defSweep);
                  }}
                >
                  {customFactors.map((f) => (
                    <option key={f.field} value={f.field}>
                      {f.label}
                    </option>
                  ))}
                </select>
              </label>
              <label className="block">
                <span className="mb-1 block text-[11px] text-slate-400">掃描數值清單（逗號分隔）</span>
                <input
                  className="h-8 w-full rounded border border-white/10 bg-slate-900 px-2 font-mono text-xs text-slate-100"
                  value={sweepText}
                  onChange={(e) => setSweepText(e.target.value)}
                />
              </label>
            </div>
            <div className="mt-2.5 flex flex-wrap items-center gap-2">
              {customFactors.map((f) => (
                <label
                  key={f.field}
                  className="inline-flex items-center gap-1.5 rounded-lg border border-white/10 bg-white/[0.03] px-2.5 py-1 text-xs text-slate-200"
                >
                  <input
                    type="checkbox"
                    className="accent-teal-400"
                    checked={Boolean(checkedFactors[f.field])}
                    onChange={(e) => setCheckedFactors((prev) => ({ ...prev, [f.field]: e.target.checked }))}
                  />
                  {f.label}
                  {checkedFactors[f.field] && f.field !== sweepField && (
                    <input
                      type="number"
                      step="any"
                      className="ml-1 h-6 w-14 rounded border border-white/10 bg-slate-950 px-1 font-mono text-[11px]"
                      value={fixedVals[f.field] ?? f.defVal}
                      onChange={(e) => setFixedVals((prev) => ({ ...prev, [f.field]: Number(e.target.value) || f.defVal }))}
                    />
                  )}
                </label>
              ))}
              <Button size="sm" onClick={addCustomEngine}>
                加入矩陣牆並掃描
              </Button>
            </div>
          </div>
        )}
      </Card>

      {scanMutation.error && (
        <div className="rounded-lg border border-rose-400/30 bg-rose-400/10 p-3 text-xs text-rose-200">
          {String((scanMutation.error as Error).message)}
        </div>
      )}

      {/* DEMO 9 Main Gallery: Small Multiples Wall */}
      {scanData && (
        <div className="grid gap-2.5 md:grid-cols-2 xl:grid-cols-3">
          {scanData.engines.map((eng) => {
            const pts = eng.points;
            if (!pts.length) return null;
            const best = pts[eng.best_index] ?? pts[0];
            const isSel = eng.id === activeEngineRes?.id;

            const cVals = pts.map((p) => p.annualized_return_pct);
            const mVals = pts.map((p) => Math.abs(p.max_drawdown_pct));
            const minC = Math.min(scanData.buy_hold_annualized_pct, ...cVals, 0) - 2;
            const maxC = Math.max(scanData.buy_hold_annualized_pct, ...cVals, 10) + 2;
            const maxM = Math.max(...mVals, Math.abs(scanData.buy_hold_max_dd_pct), 20) + 5;

            const xAt = (i: number) => (pts.length <= 1 ? 150 : 18 + (i / (pts.length - 1)) * 264);
            const yC = (v: number) => 122 - ((v - minC) / Math.max(1, maxC - minC)) * 108;
            const yM = (absM: number) => 122 - (absM / Math.max(1, maxM)) * 108;

            const pathC = pts.map((p, i) => `${i === 0 ? "M" : "L"}${xAt(i).toFixed(1)},${yC(p.annualized_return_pct).toFixed(1)}`).join(" ");
            const areaM =
              `M${xAt(0).toFixed(1)},122 ` +
              pts.map((p, i) => `L${xAt(i).toFixed(1)},${yM(Math.abs(p.max_drawdown_pct)).toFixed(1)}`).join(" ") +
              ` L${xAt(pts.length - 1).toFixed(1)},122 Z`;
            const bhY = yC(scanData.buy_hold_annualized_pct);

            return (
              <div
                key={eng.id}
                onClick={() => selectEngineCard(eng)}
                className={cn(
                  "cursor-pointer rounded-xl border bg-slate-900/60 p-3 transition",
                  isSel ? "border-teal-400/60 ring-1 ring-teal-400/35" : "border-white/10 hover:border-white/25"
                )}
              >
                <div className="mb-1.5 flex items-center justify-between gap-2">
                  <div className="truncate text-xs font-bold text-slate-100">{eng.name}</div>
                  <div className="flex items-center gap-1.5 font-mono text-xs">
                    <span className="text-teal-300">+{best.annualized_return_pct.toFixed(1)}%</span>
                    <span className="text-rose-300">{best.max_drawdown_pct.toFixed(1)}%</span>
                    {engines.length > 1 && (
                      <button
                        type="button"
                        onClick={(ev) => {
                          ev.stopPropagation();
                          setEngines((prev) => prev.filter((x) => x.id !== eng.id));
                        }}
                        className="text-slate-500 hover:text-rose-300"
                        title="移除"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    )}
                  </div>
                </div>

                <svg viewBox="0 0 300 140" className="w-full">
                  <rect x="14" y="8" width="272" height="116" rx="4" fill="#050b16" />
                  <line x1="14" y1={bhY} x2="286" y2={bhY} stroke="rgba(148,163,184,0.35)" strokeDasharray="3 3" />
                  <path d={areaM} fill="rgba(251,113,133,0.18)" stroke="rgba(251,113,133,0.55)" strokeWidth="1.2" />
                  <path d={pathC} fill="none" stroke="#2dd4bf" strokeWidth="2.3" />
                  {pts.map((p, i) => (
                    <g key={p.param_label}>
                      <circle
                        cx={xAt(i)}
                        cy={yC(p.annualized_return_pct)}
                        r={i === eng.best_index ? 4.2 : 2.5}
                        fill={i === eng.best_index ? "#fbbf24" : "#2dd4bf"}
                      />
                      <text x={xAt(i)} y="136" fill="#64748b" fontSize="8.5" textAnchor="middle">
                        {p.param_label}
                      </text>
                    </g>
                  ))}
                </svg>

                <div className="mt-1 flex items-center justify-between font-mono text-[10.5px] text-slate-400">
                  <span>最佳：{best.param_label}</span>
                  <span>
                    {best.trade_count}筆 · 曝險{best.avg_exposure_pct.toFixed(0)}%
                  </span>
                </div>
              </div>
            );
          })}
        </div>
      )}

      {/* Bottom Synchronized Dual Big Charts */}
      {activeEngineRes && (
        <div className="grid gap-3 lg:grid-cols-2">
          <Card className="p-3">
            <div className="mb-2 flex items-center justify-between">
              <div className="text-xs font-bold text-slate-200">
                {activeEngineRes.name}（{activeEngineRes.points[activeEngineRes.best_index]?.param_label}）：跨商品 × 跨時期（青＝年化% / 紅＝回撤%）
              </div>
              {crossMutation.isPending && <span className="text-[11px] text-slate-400">計算中…</span>}
            </div>
            <svg viewBox="0 0 560 185" className="w-full">
              <line x1="20" y1="100" x2="545" y2="100" stroke="rgba(255,255,255,0.2)" />
              {(crossData?.items ?? []).map((it, idx) => {
                const n = crossData?.items.length || 1;
                const step = 500 / Math.max(n, 1);
                const cx = 30 + idx * step + step * 0.25;
                const w = Math.min(28, step * 0.5);
                const c = it.annualized_return_pct;
                const upH = Math.min(82, Math.max(2, Math.abs(c) * 2.4));
                const dnH = Math.min(58, Math.abs(it.max_drawdown_pct) * 0.9);
                const isPos = c >= 0;
                return (
                  <g key={`${it.category}-${it.label}`}>
                    <rect
                      x={cx}
                      y={isPos ? 100 - upH : 100}
                      width={w}
                      height={upH}
                      rx="3"
                      fill={isPos ? "#2dd4bf" : "#fbbf24"}
                    />
                    <text x={cx + w / 2} y={isPos ? 95 - upH : 95} fill={isPos ? "#2dd4bf" : "#fbbf24"} fontSize="9.5" textAnchor="middle">
                      {c >= 0 ? "+" : ""}
                      {c.toFixed(1)}%
                    </text>
                    <rect x={cx + w * 0.15} y="100" width={w * 0.7} height={dnH} rx="2" fill="rgba(251,113,133,0.65)" />
                    <text x={cx + w / 2} y={112 + dnH} fill="#fda4af" fontSize="8.5" textAnchor="middle">
                      {it.max_drawdown_pct.toFixed(0)}%
                    </text>
                    <text x={cx + w / 2} y="178" fill="#94a3b8" fontSize="9" textAnchor="middle">
                      {it.label}
                    </text>
                  </g>
                );
              })}
            </svg>
          </Card>

          <Card className="p-3">
            <div className="mb-2 flex items-center justify-between">
              <div className="flex items-center gap-1.5 text-xs font-bold text-slate-200">
                <Activity className="h-4 w-4 text-teal-300" />
                最佳參數淨值曲線（青）vs 買進持有（灰虛線）＋ 水下回撤（紅）
              </div>
              <span className="font-mono text-[11px] text-slate-400">
                B&amp;H {scanData?.buy_hold_annualized_pct.toFixed(1)}% / {scanData?.buy_hold_max_dd_pct.toFixed(1)}%
              </span>
            </div>
            {(() => {
              const cv = activeEngineRes.best_curve ?? [];
              if (cv.length < 2) return null;
              const logs = cv.flatMap((p) => [Math.log(Math.max(0.05, p.eq)), Math.log(Math.max(0.05, p.bh))]);
              const minL = Math.min(...logs);
              const maxL = Math.max(...logs, minL + 0.2);
              const xAt = (i: number) => 18 + (i / (cv.length - 1)) * 524;
              const yAt = (v: number) => 136 - ((Math.log(Math.max(0.05, v)) - minL) / (maxL - minL)) * 120;
              const eqPath = cv.map((p, i) => `${i === 0 ? "M" : "L"}${xAt(i).toFixed(1)},${yAt(p.eq).toFixed(1)}`).join(" ");
              const bhPath = cv.map((p, i) => `${i === 0 ? "M" : "L"}${xAt(i).toFixed(1)},${yAt(p.bh).toFixed(1)}`).join(" ");
              const ddPath =
                `M${xAt(0).toFixed(1)},176 ` +
                cv.map((p, i) => `L${xAt(i).toFixed(1)},${(176 - Math.min(34, Math.abs(p.dd) * 0.45)).toFixed(1)}`).join(" ") +
                ` L${xAt(cv.length - 1).toFixed(1)},176 Z`;
              return (
                <svg viewBox="0 0 560 185" className="w-full">
                  <rect x="14" y="8" width="532" height="170" rx="4" fill="#050b16" />
                  <path d={ddPath} fill="rgba(251,113,133,0.28)" />
                  <path d={bhPath} fill="none" stroke="#64748b" strokeWidth="1.4" strokeDasharray="4 3" />
                  <path d={eqPath} fill="none" stroke="#2dd4bf" strokeWidth="2.3" />
                </svg>
              );
            })()}
          </Card>
        </div>
      )}
        </>
      )}
    </div>
  );
}
