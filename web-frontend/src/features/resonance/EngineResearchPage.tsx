import { useEffect, useMemo, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Cpu, Play, Plus, RefreshCw, Trash2, X } from "lucide-react";
import { MarketSourcePicker } from "./MarketSourcePicker";
import { ResearchGroupBar } from "./ResearchGroupBar";
import { EnvironmentInputs } from "./EnvironmentInputs";
import { BehaviorControls, DEFAULT_BEHAVIOR_STATE, behaviorToPayload, type BehaviorState } from "./BehaviorControls";
import { useContainerWidth } from "../../shared/lib/useContainerWidth";
import { marketSourceKey } from "../../shared/lib/marketChartSources";
import { marketDataApi, type MarketChartSource } from "../../shared/services/marketData";
import {
  createBlankEngineUnit,
  resonanceApi,
  type EngineResearchAnalyzeResponse,
  type EngineUnitSpec,
  type MultiEngineSpec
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

const ENGINE_TEMPLATES: { id: string; name: string; build: () => EngineUnitSpec }[] = [
  {
    id: "e_trend_vol",
    name: "趨勢控波(SMA80+dnVol28%)",
    build: () => {
      const u = createBlankEngineUnit("e_trend_vol", "趨勢控波(SMA80+dnVol28%)");
      u.fast_ma_period = { mode: "fixed", fixed_value: 5 };
      u.mid_ma_period = { mode: "fixed", fixed_value: 20 };
      u.slow_ma_period = { mode: "fixed", fixed_value: 80 };
      u.downside_vol_period = { mode: "fixed", fixed_value: 20 };
      u.calm_vol_cap_pct = { mode: "fixed", fixed_value: 28 };
      return u;
    }
  },
  {
    id: "e_macro",
    name: "宏觀防禦(SMA200+HV比1.25)",
    build: () => {
      const u = createBlankEngineUnit("e_macro", "宏觀防禦(SMA200+HV比1.25)");
      u.mid_ma_period = { mode: "fixed", fixed_value: 20 };
      u.slow_ma_period = { mode: "fixed", fixed_value: 200 };
      u.rel_vol_short_period = { mode: "fixed", fixed_value: 10 };
      u.rel_vol_long_period = { mode: "fixed", fixed_value: 120 };
      u.rel_vol_ratio_cap = { mode: "fixed", fixed_value: 1.25 };
      u.rel_vol_guard_ma_period = { mode: "fixed", fixed_value: 20 };
      return u;
    }
  },
  {
    id: "e_ibs",
    name: "急殺抄底(IBS<0.15)",
    build: () => {
      const u = createBlankEngineUnit("e_ibs", "急殺抄底(IBS<0.15)");
      u.ibs_threshold = { mode: "fixed", fixed_value: 0.15 };
      u.exit_confirm_bars = { mode: "fixed", fixed_value: 1 };
      return u;
    }
  },
  {
    id: "e_ema_dnv",
    name: "短波均線(EMA5/20+dnVol28%)",
    build: () => {
      const u = createBlankEngineUnit("e_ema_dnv", "短波均線(EMA5/20+dnVol28%)");
      u.fast_ma_period = { mode: "fixed", fixed_value: 5 };
      u.mid_ma_period = { mode: "fixed", fixed_value: 20 };
      u.downside_vol_period = { mode: "fixed", fixed_value: 20 };
      u.calm_vol_cap_pct = { mode: "fixed", fixed_value: 28 };
      return u;
    }
  }
];

const CORE_MULTI_PRESETS: { id: string; name: string; fusion: MultiEngineSpec["fusion_mode"]; tplIds: string[] }[] = [
  { id: "e2_trend_macro_or", name: "趨勢控波 + 宏觀防禦 (OR)", fusion: "or", tplIds: ["e_trend_vol", "e_macro"] },
  { id: "e2_trend_macro_eq", name: "趨勢控波 + 宏觀防禦 (等權)", fusion: "equal_weight", tplIds: ["e_trend_vol", "e_macro"] },
  { id: "e2_trend_ibs_or", name: "趨勢控波 + 急殺抄底 (OR)", fusion: "or", tplIds: ["e_trend_vol", "e_ibs"] },
  { id: "e3_dual_ibs_or", name: "雙尺度趨勢 + 抄底三引擎 (OR)", fusion: "or", tplIds: ["e_trend_vol", "e_macro", "e_ibs"] },
  { id: "e3_dual_ibs_maj", name: "雙尺度趨勢 + 抄底三引擎 (多數決)", fusion: "majority", tplIds: ["e_trend_vol", "e_macro", "e_ibs"] },
  { id: "e2_strict_and", name: "雙濾網嚴格共識 (AND)", fusion: "and", tplIds: ["e_trend_vol", "e_ema_dnv"] }
];

const SWEEP_AXES: { field: string; label: string; values: number[] }[] = [
  { field: "slow_ma_period", label: "慢線 SMA(N)", values: [40, 60, 80, 120, 160, 200] },
  { field: "calm_vol_cap_pct", label: "下行波動 < V%", values: [18, 22, 25, 28, 32, 38] },
  { field: "rel_vol_ratio_cap", label: "HV10/HV120 ≤ R", values: [1.05, 1.15, 1.25, 1.35, 1.5, 1.7] },
  { field: "mid_ma_period", label: "中線 EMA(M)", values: [10, 15, 20, 30, 40, 60] },
  { field: "ibs_threshold", label: "IBS 抄底 < T", values: [0.05, 0.1, 0.15, 0.2, 0.25, 0.3] }
];

function buildSpecFromPreset(presetId: string, leverage = 1.0): MultiEngineSpec {
  const p = CORE_MULTI_PRESETS.find((x) => x.id === presetId) ?? CORE_MULTI_PRESETS[0];
  const engines = p.tplIds.map((tid) => {
    const tpl = ENGINE_TEMPLATES.find((t) => t.id === tid) ?? ENGINE_TEMPLATES[0];
    return tpl.build();
  });
  return {
    fusion_mode: p.fusion,
    engines,
    long_leverage: leverage,
    target_vol_pct: 0,
    annual_drag_pct: leverage > 1 ? 5.5 : 0,
    dividend_yield_pct: 0.8,
    fee_rate: 0.0002,
    slippage_rate: 0.0005,
    rebalance_deadband_pct: 15
  };
}

function dayStartMs(d: string): number {
  return d ? new Date(`${d}T00:00:00.000Z`).getTime() : 0;
}
function dayEndMs(d: string): number {
  return d ? new Date(`${d}T23:59:59.999Z`).getTime() : 0;
}
function fmtDate(ms: number): string {
  return new Date(ms).toISOString().slice(0, 10);
}

const SOLO_COLORS = ["#38bdf8", "#a78bfa", "#fbbf24", "#f472b6"];

export function EngineResearchPage() {
  const queryClient = useQueryClient();
  const [viewTab, setViewTab] = useState<"overview" | "lab">("overview");
  const [activeGroupId, setActiveGroupId] = useState(0);
  const sourcesQuery = useQuery({ queryKey: ["market-chart-sources"], queryFn: marketDataApi.chartSources });
  const catalogQuery = useQuery({ queryKey: ["factor-catalog"], queryFn: resonanceApi.getFactorCatalog });
  const sweepAxes = useMemo(
    () =>
      (catalogQuery.data?.factors ?? []).map((f) => ({
        field: f.key,
        label: f.label,
        values: f.default_sweep?.length ? f.default_sweep : [f.default_value]
      })),
    [catalogQuery.data?.factors]
  );
  const coverageQuery = useQuery({
    queryKey: ["engine-research-coverage", activeGroupId],
    queryFn: () => resonanceApi.engineResearchCoverage(activeGroupId || undefined)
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
  const [activePresetId, setActivePresetId] = useState(CORE_MULTI_PRESETS[0].id);
  const [spec, setSpec] = useState<MultiEngineSpec>(() => buildSpecFromPreset(CORE_MULTI_PRESETS[0].id, 1.0));
  const [axis1Idx, setAxis1Idx] = useState(0);
  const [axis1Field, setAxis1Field] = useState("slow_ma_period");
  const [axis2Idx, setAxis2Idx] = useState(1);
  const [axis2Field, setAxis2Field] = useState("slow_ma_period");
  const [showHeatmap, setShowHeatmap] = useState(true);
  const [resData, setResData] = useState<EngineResearchAnalyzeResponse | null>(null);

  const removeItemMut = useMutation({
    mutationFn: async (instId: string) => {
      const cov = coverageQuery.data;
      if (!cov || !cov.group_id) return;
      const nextIds = (cov.items ?? []).map((it) => it.instrument_id).filter((id) => id !== instId);
      await resonanceApi.updateResearchGroup(cov.group_id, { instrument_ids: nextIds });
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["research-groups"] });
      queryClient.invalidateQueries({ queryKey: ["engine-research-coverage"] });
    }
  });

  const analyzeMutation = useMutation({
    mutationFn: (overrideSpec?: MultiEngineSpec) => {
      if (!activeSource) throw new Error("請先選擇行情標的");
      const targetSpec = overrideSpec ?? spec;
      const scaled: MultiEngineSpec = {
        ...targetSpec,
        ...behaviorToPayload(behavior),
        annual_drag_pct: behavior.longLeverage > 1 ? 5.5 : 0,
        fee_rate: feeRatePct / 100,
        slippage_rate: slippagePct / 100
      };
      const a1 = sweepAxes.find((a) => a.field === axis1Field);
      const a2 = sweepAxes.find((a) => a.field === axis2Field);
      return resonanceApi.engineResearchAnalyze({
        instrument_id: activeSource.instrument.id,
        version_id: activeSource.version_id,
        interval: activeSource.interval,
        start_time_ms: dayStartMs(startDate),
        end_time_ms: dayEndMs(endDate),
        spec: scaled,
        axis1:
          showHeatmap && a1 && scaled.engines.length >= 2
            ? { engine_index: axis1Idx, field: a1.field, label: `E${axis1Idx + 1} ${a1.label}`, values: a1.values }
            : undefined,
        axis2:
          showHeatmap && a2 && scaled.engines.length >= 2
            ? { engine_index: axis2Idx, field: a2.field, label: `E${axis2Idx + 1} ${a2.label}`, values: a2.values }
            : undefined
      });
    },
    onSuccess: (data) => {
      setResData(data);
      queryClient.invalidateQueries({ queryKey: ["engine-research-coverage"] });
    }
  });

  const fillMissingMutation = useMutation({
    mutationFn: async () => {
      const cov = coverageQuery.data;
      if (!cov) return;
      for (const cell of cov.cells) {
        if (cell.status !== "not_run" && cell.status !== "needs_resume") continue;
        await resonanceApi.engineResearchAnalyze({
          instrument_id: cell.instrument_id,
          interval: "1d",
          spec: buildSpecFromPreset(cell.preset_id, 1.0)
        });
      }
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["engine-research-coverage"] });
    }
  });

  useEffect(() => {
    if (viewTab === "lab" && activeSource && !resData && !analyzeMutation.isPending) {
      analyzeMutation.mutate(undefined);
    }
  }, [viewTab, activeSource]);

  const applyPreset = (presetId: string) => {
    const next = buildSpecFromPreset(presetId, leverage);
    setActivePresetId(presetId);
    setSpec(next);
    if (viewTab === "lab" && activeSource) {
      analyzeMutation.mutate(next);
    }
  };

  const addEngineTemplate = (tplId: string) => {
    const tpl = ENGINE_TEMPLATES.find((t) => t.id === tplId) ?? ENGINE_TEMPLATES[0];
    const u = tpl.build();
    u.id = `${tpl.id}_${Date.now()}`;
    setSpec((prev) => ({ ...prev, engines: [...prev.engines, u] }));
  };

  const removeEngineAt = (idx: number) => {
    if (spec.engines.length <= 2) return;
    setSpec((prev) => ({ ...prev, engines: prev.engines.filter((_, i) => i !== idx) }));
  };

  const relayContainerRef = useRef<HTMLDivElement | null>(null);
  const relayW = useContainerWidth(relayContainerRef, 920);

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h1 className="flex items-center gap-2 text-xl font-bold text-slate-100">
          <Cpu className="h-5 w-5 text-sky-300" />
          引擎研究
        </h1>
        <div className="flex rounded-lg border border-white/10 bg-slate-900/70 p-1">
          <button
            type="button"
            onClick={() => setViewTab("overview")}
            className={cn(
              "rounded-md px-3 py-1.5 text-xs font-semibold transition",
              viewTab === "overview" ? "bg-sky-400/20 text-sky-200" : "text-slate-400 hover:text-slate-200"
            )}
          >
            研究成果與覆蓋度
          </button>
          <button
            type="button"
            onClick={() => setViewTab("lab")}
            className={cn(
              "rounded-md px-3 py-1.5 text-xs font-semibold transition",
              viewTab === "lab" ? "bg-sky-400/20 text-sky-200" : "text-slate-400 hover:text-slate-200"
            )}
          >
            引擎研究操作
          </button>
        </div>
      </div>

      {viewTab === "overview" && (
        <Card className="space-y-4 p-4">
          <ResearchGroupBar
            activeGroupId={activeGroupId || coverageQuery.data?.group_id || 0}
            onSelectGroup={setActiveGroupId}
            sources={sources}
          />
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <div className="text-sm font-bold text-slate-100">
                {coverageQuery.data?.group_name || "選定清單"} × 核心多引擎組合覆蓋度
              </div>
              <div className="mt-1 flex items-center gap-3 text-xs text-slate-400">
                <span>
                  已完成：<strong className="font-mono text-sky-300">{coverageQuery.data?.completed_cells ?? 0}</strong> /{" "}
                  {coverageQuery.data?.total_cells ?? 0}（{coverageQuery.data?.coverage_pct ?? 0}%）
                </span>
                {(coverageQuery.data?.needs_resume_cells ?? 0) > 0 && (
                  <span className="text-amber-300">待續算：{coverageQuery.data?.needs_resume_cells} 格</span>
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
                    <th className="py-2 pr-3 text-left">多引擎組合 \ 選定清單</th>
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
                  {coverageQuery.data.preset_names.map((pName) => (
                    <tr key={pName}>
                      <td className="py-2 pr-3 text-left font-semibold text-slate-200 whitespace-nowrap">{pName}</td>
                      {(coverageQuery.data!.items ?? []).map((item) => {
                        const bm = item.instrument_id;
                        const cell = coverageQuery.data!.cells.find(
                          (c) => c.instrument_id === bm && c.preset_name === pName
                        );
                        if (!cell || cell.status === "no_data") {
                          return (
                            <td key={bm} className="p-1.5 text-[11px] text-slate-600">
                              無資料
                            </td>
                          );
                        }
                        const beats = cell.delta_ann_pct > 0;
                        const bg =
                          cell.status === "up_to_date"
                            ? beats
                              ? "border-emerald-400/35 bg-emerald-400/10 text-emerald-200"
                              : "border-sky-400/30 bg-sky-400/10 text-sky-200"
                            : cell.status === "needs_resume"
                              ? "border-amber-400/30 bg-amber-400/10 text-amber-200"
                              : "border-white/10 bg-white/[0.02] text-slate-400 hover:border-white/25";
                        return (
                          <td key={bm} className="p-1">
                            <button
                              type="button"
                              onClick={() => {
                                const match = sources.find((s) => s.instrument.id === bm && s.interval === "1d");
                                if (match) setSourceKey(marketSourceKey(match));
                                const nextSpec = buildSpecFromPreset(cell.preset_id, leverage);
                                setActivePresetId(cell.preset_id);
                                setSpec(nextSpec);
                                setViewTab("lab");
                                if (match) {
                                  analyzeMutation.mutate(nextSpec);
                                }
                              }}
                              className={cn("w-full rounded-lg border px-2 py-1.5 text-center transition", bg)}
                            >
                              {cell.status === "up_to_date" ? (
                                <>
                                  <div className="font-mono font-bold">
                                    {cell.ann_pct >= 0 ? "+" : ""}
                                    {cell.ann_pct.toFixed(1)}%
                                  </div>
                                  <div className="font-mono text-[10px] text-rose-300">
                                    {cell.max_dd_pct.toFixed(1)}%
                                  </div>
                                  {cell.best_solo_ann_pct !== 0 && (
                                    <div
                                      className={cn(
                                        "font-mono text-[9.5px]",
                                        cell.delta_ann_pct >= 0 ? "text-emerald-300" : "text-slate-400"
                                      )}
                                    >
                                      vs單 {cell.delta_ann_pct >= 0 ? "+" : ""}
                                      {cell.delta_ann_pct.toFixed(1)}%
                                    </div>
                                  )}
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
          <Card className="space-y-3 p-3">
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
                        "rounded-md border px-2 py-1.5 text-xs transition",
                        startDate === p.start && endDate === p.end
                          ? "border-sky-400/50 bg-sky-400/15 text-sky-200"
                          : "border-white/10 bg-slate-950/60 text-slate-400 hover:text-slate-200"
                      )}
                    >
                      {p.label}
                    </button>
                  ))}
                </div>
                <BehaviorControls value={behavior} onChange={setBehavior} />
              </div>
              <EnvironmentInputs
                feeRatePct={feeRatePct}
                slippagePct={slippagePct}
                onFeeRatePctChange={setFeeRatePct}
                onSlippagePctChange={setSlippagePct}
              />
              <Button icon={Play} loading={analyzeMutation.isPending} onClick={() => analyzeMutation.mutate(undefined)}>
                執行引擎研究
              </Button>
            </div>

            {/* 範本套用（動態讀取共用設定檔目錄） */}
            <div className="flex flex-wrap items-center gap-2 border-t border-white/[0.06] pt-2.5 text-xs">
              <span className="text-slate-400">載入設定檔：</span>
              <select
                className="h-7 rounded border border-white/10 bg-slate-950 px-2 text-xs text-slate-200"
                value={activePresetId}
                onChange={(e) => {
                  const id = e.target.value;
                  const catPreset = (catalogQuery.data?.presets ?? []).find((x) => x.id === id);
                  if (catPreset) {
                    setActivePresetId(id);
                    setSpec(JSON.parse(JSON.stringify(catPreset.spec)) as MultiEngineSpec);
                    return;
                  }
                  applyPreset(id);
                }}
              >
                {(catalogQuery.data?.presets ?? []).map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
                {CORE_MULTI_PRESETS.filter(
                  (cp) => !(catalogQuery.data?.presets ?? []).some((p) => p.id === cp.id)
                ).map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </select>
            </div>

            {/* 當前引擎組件與融合模式設定 */}
            <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-white/[0.06] bg-slate-950/50 px-3 py-2 text-xs">
              <div className="flex flex-wrap items-center gap-2">
                <span className="text-slate-400">融合方式：</span>
                {(
                  [
                    { k: "or", l: "OR 聯集" },
                    { k: "equal_weight", l: "等權分倉" },
                    { k: "majority", l: "多數決" },
                    { k: "and", l: "AND 交集" }
                  ] as const
                ).map((fm) => (
                  <button
                    key={fm.k}
                    type="button"
                    onClick={() => setSpec((prev) => ({ ...prev, fusion_mode: fm.k }))}
                    className={cn(
                      "rounded border px-2 py-0.5 transition",
                      spec.fusion_mode === fm.k
                        ? "border-teal-400/50 bg-teal-400/15 text-teal-200"
                        : "border-white/10 text-slate-400"
                    )}
                  >
                    {fm.l}
                  </button>
                ))}
                <span className="mx-1 text-slate-600">｜</span>
                {spec.engines.map((eng, idx) => (
                  <span
                    key={`${eng.id}-${idx}`}
                    className="inline-flex items-center gap-1.5 rounded-md border border-white/10 bg-white/[0.04] px-2 py-0.5 text-slate-200"
                  >
                    <span className="h-2 w-2 rounded-full" style={{ backgroundColor: SOLO_COLORS[idx % SOLO_COLORS.length] }} />
                    <span>E{idx + 1}: {eng.name}</span>
                    {spec.engines.length > 2 && (
                      <button
                        type="button"
                        onClick={() => removeEngineAt(idx)}
                        className="text-slate-500 hover:text-rose-300"
                      >
                        <Trash2 className="h-3 w-3" />
                      </button>
                    )}
                  </span>
                ))}
                <select
                  value=""
                  onChange={(e) => {
                    if (e.target.value) addEngineTemplate(e.target.value);
                  }}
                  className="h-7 rounded border border-dashed border-white/15 bg-slate-900 px-2 text-xs text-slate-300 outline-none"
                >
                  <option value="">＋ 加入引擎</option>
                  {ENGINE_TEMPLATES.map((t) => (
                    <option key={t.id} value={t.id}>
                      {t.name}
                    </option>
                  ))}
                </select>
              </div>
              {resData && (
                <span className="font-mono text-[11px] text-slate-400">
                  快取命中 {resData.cache_hits} ・ 續算 {resData.incremental_resumes} ・ 新算 {resData.full_computes}
                </span>
              )}
            </div>

            {/* 2D 雙引擎參數地形軸向選擇 */}
            <div className="flex flex-wrap items-center gap-2 text-xs text-slate-300">
              <label className="inline-flex items-center gap-1.5">
                <input
                  type="checkbox"
                  checked={showHeatmap}
                  onChange={(e) => setShowHeatmap(e.target.checked)}
                  className="accent-sky-400"
                />
                <span>雙引擎參數地形 (2D)</span>
              </label>
              {showHeatmap && (
                <>
                  <select
                    value={axis1Idx}
                    onChange={(e) => setAxis1Idx(Number(e.target.value))}
                    className="h-7 rounded border border-white/10 bg-slate-950 px-2 text-xs"
                  >
                    {spec.engines.map((e, i) => (
                      <option key={i} value={i}>X: E{i + 1} ({e.name})</option>
                    ))}
                  </select>
                  <select
                    value={axis1Field}
                    onChange={(e) => setAxis1Field(e.target.value)}
                    className="h-7 rounded border border-white/10 bg-slate-950 px-2 text-xs"
                  >
                    {sweepAxes.map((a) => (
                      <option key={a.field} value={a.field}>{a.label}</option>
                    ))}
                  </select>
                  <span className="text-slate-500">×</span>
                  <select
                    value={axis2Idx}
                    onChange={(e) => setAxis2Idx(Number(e.target.value))}
                    className="h-7 rounded border border-white/10 bg-slate-950 px-2 text-xs"
                  >
                    {spec.engines.map((e, i) => (
                      <option key={i} value={i}>Y: E{i + 1} ({e.name})</option>
                    ))}
                  </select>
                  <select
                    value={axis2Field}
                    onChange={(e) => setAxis2Field(e.target.value)}
                    className="h-7 rounded border border-white/10 bg-slate-950 px-2 text-xs"
                  >
                    {sweepAxes.map((a) => (
                      <option key={a.field} value={a.field}>{a.label}</option>
                    ))}
                  </select>
                </>
              )}
            </div>
          </Card>

          {analyzeMutation.error && (
            <div className="rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
              {String((analyzeMutation.error as Error).message)}
            </div>
          )}

          {resData && (
            <div className="space-y-3">
              {/* 視覺 1：融合方式 × 單引擎對照圖（年化% + 最大回撤% 同步對比） */}
              <div className="grid gap-3 xl:grid-cols-2">
                <Card className="p-3">
                  <div className="mb-2 flex items-center justify-between text-xs font-bold text-slate-100">
                    <span>融合方式 × 單引擎對照（年化報酬% vs 最大回撤%）</span>
                    <span className="font-mono text-slate-400">{resData.bar_count.toLocaleString()} 根</span>
                  </div>
                  {(() => {
                    const maxAnn = Math.max(10, ...resData.comparisons.map((c) => Math.abs(c.ann_pct)));
                    const maxDD = Math.max(15, ...resData.comparisons.map((c) => Math.abs(c.max_dd_pct)));
                    return (
                      <div className="space-y-2">
                        {resData.comparisons.map((c) => {
                          const isSelected = c.key === `fusion_${resData.selected_fusion}`;
                          const annW = Math.min(100, (Math.max(0, c.ann_pct) / maxAnn) * 100);
                          const ddW = Math.min(100, (Math.abs(c.max_dd_pct) / maxDD) * 100);
                          return (
                            <div
                              key={c.key}
                              className={cn(
                                "rounded-lg border px-2.5 py-1.5 text-xs",
                                isSelected
                                  ? "border-teal-400/50 bg-teal-400/[0.07]"
                                  : c.kind === "buy_hold"
                                    ? "border-white/10 bg-white/[0.02]"
                                    : "border-white/[0.06] bg-slate-950/40"
                              )}
                            >
                              <div className="mb-1 flex items-center justify-between">
                                <span className="font-semibold text-slate-200">{c.label}</span>
                                <span className="font-mono text-[11px] text-slate-400">
                                  曝險 {c.avg_exposure_pct.toFixed(0)}% ・ {c.trade_count} 筆
                                </span>
                              </div>
                              <div className="grid grid-cols-2 items-center gap-2">
                                <div className="flex items-center gap-2">
                                  <div className="h-2 flex-1 overflow-hidden rounded bg-white/[0.05]">
                                    <div
                                      className={cn(
                                        "h-full rounded",
                                        c.kind === "fusion" ? "bg-teal-400" : c.kind === "solo" ? "bg-sky-400" : "bg-slate-400"
                                      )}
                                      style={{ width: `${annW}%` }}
                                    />
                                  </div>
                                  <span className="w-14 text-right font-mono font-bold text-teal-300">
                                    {c.ann_pct >= 0 ? "+" : ""}
                                    {c.ann_pct.toFixed(1)}%
                                  </span>
                                </div>
                                <div className="flex items-center gap-2">
                                  <div className="h-2 flex-1 overflow-hidden rounded bg-white/[0.05]">
                                    <div className="h-full rounded bg-rose-400/80" style={{ width: `${ddW}%` }} />
                                  </div>
                                  <span className="w-14 text-right font-mono font-bold text-rose-300">
                                    {c.max_dd_pct.toFixed(1)}%
                                  </span>
                                </div>
                              </div>
                            </div>
                          );
                        })}
                      </div>
                    );
                  })()}
                </Card>

                {/* 視覺 2：雙引擎 2D 雙行參數地形圖 */}
                <Card className="p-3">
                  <div className="mb-2 flex items-center justify-between text-xs font-bold text-slate-100">
                    <span>雙引擎 2D 參數地形（年化% / 最大回撤%）</span>
                    <span className="text-[11px] font-normal text-emerald-300">綠框＝勝過所有單引擎</span>
                  </div>
                  {resData.heatmap_cells && resData.heatmap_cells.length > 0 ? (
                    (() => {
                      const xCount = resData.heatmap_x_labels.length;
                      const anns = resData.heatmap_cells.map((c) => c.ann_pct);
                      const minA = Math.min(...anns);
                      const maxA = Math.max(...anns);
                      return (
                        <div className="overflow-x-auto">
                          <div
                            className="grid gap-1 text-center font-mono text-[10px]"
                            style={{ gridTemplateColumns: `46px repeat(${xCount}, minmax(52px, 1fr))` }}
                          >
                            <div className="text-slate-500">Y \ X</div>
                            {resData.heatmap_x_labels.map((xl) => (
                              <div key={xl} className="py-1 font-bold text-slate-300">
                                {xl}
                              </div>
                            ))}
                            {resData.heatmap_y_labels.map((yl, yi) => (
                              <>
                                <div key={`y-${yl}`} className="flex items-center justify-end pr-1.5 font-bold text-slate-300">
                                  {yl}
                                </div>
                                {resData.heatmap_x_labels.map((xl, xi) => {
                                  const cell = resData.heatmap_cells.find((c) => c.x_index === xi && c.y_index === yi);
                                  if (!cell) return <div key={`${yi}-${xi}`} />;
                                  const ratio = maxA > minA ? (cell.ann_pct - minA) / (maxA - minA) : 0.5;
                                  const bgAlpha = (0.1 + ratio * 0.45).toFixed(2);
                                  return (
                                    <div
                                      key={`${yi}-${xi}`}
                                      className={cn(
                                        "rounded border px-1 py-1.5",
                                        cell.beats_solo ? "border-emerald-400/70" : "border-white/10"
                                      )}
                                      style={{ backgroundColor: `rgba(20, 184, 166, ${bgAlpha})` }}
                                      title={`${xl} × ${yl} | 曝險 ${cell.exposure_pct.toFixed(0)}%`}
                                    >
                                      <div className="font-bold text-slate-100">
                                        {cell.ann_pct >= 0 ? "+" : ""}
                                        {cell.ann_pct.toFixed(1)}%
                                      </div>
                                      <div className="text-[9.5px] text-rose-300">{cell.max_dd_pct.toFixed(1)}%</div>
                                    </div>
                                  );
                                })}
                              </>
                            ))}
                          </div>
                        </div>
                      );
                    })()
                  ) : (
                    <div className="flex h-48 items-center justify-center text-xs text-slate-500">
                      勾選上方「雙引擎參數地形 (2D)」並執行即可繪製雙引擎熱力圖
                    </div>
                  )}
                </Card>
              </div>

              {/* 視覺 3：接力因果驗證圖（同場資金曲線＋逐日引擎亮燈接力帶＋水下回撤） */}
              <Card className="p-3">
                <div className="mb-2 flex flex-wrap items-center justify-between gap-2 text-xs">
                  <span className="font-bold text-slate-100">接力因果驗證（同場曲線 × 逐日引擎亮燈帶 × 水下回撤）</span>
                  <div className="flex flex-wrap items-center gap-3 text-[11px]">
                    <span className="inline-flex items-center gap-1 text-teal-300">
                      <span className="h-2 w-3 rounded bg-teal-400" /> 融合組合
                    </span>
                    {resData.engine_names.map((en, i) => (
                      <span key={en} className="inline-flex items-center gap-1 text-slate-300">
                        <span className="h-2 w-2 rounded-full" style={{ backgroundColor: SOLO_COLORS[i % SOLO_COLORS.length] }} />
                        E{i + 1}: {en}
                      </span>
                    ))}
                    <span className="inline-flex items-center gap-1 text-slate-400">
                      <span className="h-0.5 w-3 bg-slate-400" /> 買進持有
                    </span>
                  </div>
                </div>

                <div ref={relayContainerRef} className="w-full">
                  {resData.relay_timeline && resData.relay_timeline.length > 1 && (() => {
                    const pts = resData.relay_timeline;
                    const w = relayW;
                    const padL = 56;
                    const padR = 16;
                    const plotW = w - padL - padR;
                    const eqH = 190;
                    const trackH = 16;
                    const engCount = resData.engine_names.length;
                    const relayTop = eqH + 8;
                    const ddTop = relayTop + engCount * trackH + 10;
                    const ddH = 68;
                    const totalH = ddTop + ddH + 22;

                    const allEqs = pts.flatMap((p) => [p.eq, p.bh, ...(p.solo_eqs ?? [])]).filter((v) => v > 0);
                    const minLog = Math.log(Math.max(0.1, Math.min(...allEqs)));
                    const maxLog = Math.log(Math.max(0.2, ...allEqs));
                    const minDD = Math.min(-5, ...pts.map((p) => p.dd));

                    const xAt = (i: number) => padL + (i / Math.max(1, pts.length - 1)) * plotW;
                    const yEq = (v: number) => {
                      const lv = Math.log(Math.max(0.1, v));
                      return 12 + ((maxLog - lv) / Math.max(1e-6, maxLog - minLog)) * (eqH - 22);
                    };
                    const yDD = (dd: number) => ddTop + ((0 - dd) / Math.max(1, 0 - minDD)) * ddH;
                    const buildPath = (getter: (p: typeof pts[0]) => number) =>
                      pts.map((p, i) => `${i === 0 ? "M" : "L"}${xAt(i).toFixed(1)},${yEq(getter(p)).toFixed(1)}`).join(" ");

                    const slotW = Math.max(1.5, plotW / pts.length);
                    return (
                      <svg viewBox={`0 0 ${w} ${totalH}`} className="w-full" style={{ height: `${totalH}px` }}>
                        <line x1={padL} y1={12} x2={padL} y2={eqH - 10} stroke="rgba(148,163,184,0.15)" />
                        <path d={buildPath((p) => p.bh)} fill="none" stroke="#64748b" strokeDasharray="4 4" strokeWidth={1.3} />
                        {resData.engine_names.map((_, ei) => (
                          <path
                            key={`solo-c-${ei}`}
                            d={buildPath((p) => p.solo_eqs?.[ei] ?? 1)}
                            fill="none"
                            stroke={SOLO_COLORS[ei % SOLO_COLORS.length]}
                            strokeWidth={1.3}
                            opacity={0.78}
                          />
                        ))}
                        <path d={buildPath((p) => p.eq)} fill="none" stroke="#2dd4bf" strokeWidth={2.2} />

                        {/* 逐日引擎亮燈接力帶 */}
                        {resData.engine_names.map((_, ei) => {
                          const y = relayTop + ei * trackH;
                          return (
                            <g key={`relay-${ei}`}>
                              <text x={padL - 6} y={y + 11} textAnchor="end" fontSize="10" fill={SOLO_COLORS[ei % SOLO_COLORS.length]}>
                                E{ei + 1}
                              </text>
                              <rect x={padL} y={y + 2} width={plotW} height={trackH - 4} fill="rgba(255,255,255,0.03)" rx={2} />
                              {pts.map((p, idx) =>
                                (p.mask & (1 << ei)) !== 0 ? (
                                  <rect
                                    key={idx}
                                    x={xAt(idx) - slotW / 2}
                                    y={y + 2}
                                    width={Math.max(1.5, slotW)}
                                    height={trackH - 4}
                                    fill={SOLO_COLORS[ei % SOLO_COLORS.length]}
                                    opacity={0.75}
                                  />
                                ) : null
                              )}
                            </g>
                          );
                        })}

                        {/* 水下回撤 */}
                        <path
                          d={`${pts.map((p, i) => `${i === 0 ? "M" : "L"}${xAt(i).toFixed(1)},${yDD(p.dd).toFixed(1)}`).join(" ")} L${xAt(pts.length - 1).toFixed(1)},${yDD(0).toFixed(1)} L${xAt(0).toFixed(1)},${yDD(0).toFixed(1)} Z`}
                          fill="rgba(244,63,94,0.22)"
                        />
                        <path
                          d={pts.map((p, i) => `${i === 0 ? "M" : "L"}${xAt(i).toFixed(1)},${yDD(p.dd).toFixed(1)}`).join(" ")}
                          fill="none"
                          stroke="#fb7185"
                          strokeWidth={1.4}
                        />
                        {[0, 0.25, 0.5, 0.75, 1].map((r) => {
                          const idx = Math.min(pts.length - 1, Math.round(r * (pts.length - 1)));
                          return (
                            <text key={r} x={xAt(idx)} y={totalH - 4} textAnchor="middle" fontSize="10" fill="#94a3b8">
                              {fmtDate(pts[idx].t)}
                            </text>
                          );
                        })}
                      </svg>
                    );
                  })()}
                </div>
              </Card>

              {/* 視覺 4：跨標的 × 跨時期雙色柱 */}
              {resData.cross_items && resData.cross_items.length > 0 && (
                <Card className="p-3">
                  <div className="mb-2 text-xs font-bold text-slate-100">跨標的 × 跨時期一致性（年化% / 最大回撤%）</div>
                  <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-4">
                    {resData.cross_items.map((it) => (
                      <div key={it.label} className="rounded-lg border border-white/[0.06] bg-slate-950/50 p-2.5 text-xs">
                        <div className="font-semibold text-slate-200">{it.label}</div>
                        <div className="mt-1 flex items-baseline justify-between font-mono">
                          <span className="font-bold text-teal-300">
                            {it.annualized_return_pct >= 0 ? "+" : ""}
                            {it.annualized_return_pct.toFixed(1)}%
                          </span>
                          <span className="text-rose-300">{it.max_drawdown_pct.toFixed(1)}%</span>
                        </div>
                        <div className="mt-0.5 font-mono text-[10px] text-slate-500">
                          B&H {it.buy_hold_ann_pct >= 0 ? "+" : ""}
                          {it.buy_hold_ann_pct.toFixed(1)}% / {it.buy_hold_max_dd_pct.toFixed(1)}%
                        </div>
                      </div>
                    ))}
                  </div>
                </Card>
              )}
            </div>
          )}
        </>
      )}
    </div>
  );
}
