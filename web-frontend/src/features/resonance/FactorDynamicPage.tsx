import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Compass, Play, RefreshCw, X } from "lucide-react";
import { MarketSourcePicker } from "./MarketSourcePicker";
import { ResearchGroupBar } from "./ResearchGroupBar";
import { EnvironmentInputs } from "./EnvironmentInputs";
import { BehaviorControls, DEFAULT_BEHAVIOR_STATE, behaviorToPayload, type BehaviorState } from "./BehaviorControls";
import { marketSourceKey } from "../../shared/lib/marketChartSources";
import { marketDataApi, type MarketChartSource } from "../../shared/services/marketData";
import {
  defaultFactorScanEngines,
  resonanceApi,
  type FactorDynamicResponse
} from "../../shared/services/resonance";
import { cn } from "../../shared/lib/cn";
import { Button } from "../../shared/ui/Button";
import { Card } from "../../shared/ui/Card";

export function FactorDynamicPage() {
  const queryClient = useQueryClient();
  const [viewTab, setViewTab] = useState<"overview" | "lab">("overview");
  const [activeGroupId, setActiveGroupId] = useState(0);
  const [covStateMode, setCovStateMode] = useState<"all" | "sma200_pos" | "sma200_slope" | "vol_regime">("all");
  const sourcesQuery = useQuery({ queryKey: ["market-chart-sources"], queryFn: marketDataApi.chartSources });
  const catalogQuery = useQuery({ queryKey: ["factor-catalog"], queryFn: resonanceApi.getFactorCatalog });
  const coverageQuery = useQuery({
    queryKey: ["factor-dynamic-coverage", activeGroupId, covStateMode],
    queryFn: () => resonanceApi.factorDynamicCoverage(activeGroupId || undefined, covStateMode)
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

  const enginePresets = useMemo(() => {
    const base = defaultFactorScanEngines(1.0);
    const seenFields = new Set(base.flatMap((e) => e.scan_axes.map((a) => a.field)));
    const extra = (catalogQuery.data?.factors ?? [])
      .filter((f) => !seenFields.has(f.key))
      .map((f) => {
        const u = JSON.parse(JSON.stringify(base[0].base_unit));
        u.slow_ma_period = { mode: "off", fixed_value: 0 };
        (u as Record<string, unknown>)[f.key] = { mode: "fixed", fixed_value: f.default_value };
        return {
          id: `cat_${f.key}`,
          name: f.label,
          base_unit: u,
          scan_axes: [{ field: f.key, label: f.label, values: f.default_sweep?.length ? f.default_sweep : [f.default_value] }],
          long_leverage: 1.0,
          annual_drag_pct: 0,
          dividend_yield_pct: 0.8
        };
      });
    return [...base, ...extra];
  }, [catalogQuery.data?.factors]);
  const [engineId, setEngineId] = useState(enginePresets[0].id);
  const [stateMode, setStateMode] = useState<"sma200_pos" | "sma200_slope" | "vol_regime">("sma200_pos");
  const [windowYears, setWindowYears] = useState(3);
  const [behavior, setBehavior] = useState<BehaviorState>(DEFAULT_BEHAVIOR_STATE);
  const [feeRatePct, setFeeRatePct] = useState(0);
  const [slippagePct, setSlippagePct] = useState(0);
  const [result, setResult] = useState<FactorDynamicResponse | null>(null);

  const selectedPreset = useMemo(
    () => enginePresets.find((e) => e.id === engineId) ?? enginePresets[0],
    [enginePresets, engineId]
  );

  const analyzeMutation = useMutation({
    mutationFn: () => {
      if (!activeSource) throw new Error("請先選擇行情標的");
      return resonanceApi.factorDynamicAnalyze({
        instrument_id: activeSource.instrument.id,
        version_id: activeSource.version_id,
        interval: activeSource.interval,
        engine_id: selectedPreset.id,
        engine_name: selectedPreset.name,
        base_unit: selectedPreset.base_unit,
        scan_axis: selectedPreset.scan_axes[0],
        state_mode: stateMode,
        window_years: windowYears,
        ...behaviorToPayload(behavior),
        fee_rate: feeRatePct / 100,
        slippage_rate: slippagePct / 100
      });
    },
    onSuccess: (data) => {
      setResult(data);
      queryClient.invalidateQueries({ queryKey: ["factor-dynamic-coverage"] });
    }
  });

  const fillMissingMutation = useMutation({
    mutationFn: async () => {
      const cov = coverageQuery.data;
      if (!cov) return;
      for (const cell of cov.cells) {
        if (cell.status === "no_data") continue;
        const preset = enginePresets.find((e) => e.id === cell.engine_id);
        if (!preset) continue;
        for (const m of cell.modes ?? []) {
          if (m.status !== "not_run" && m.status !== "needs_update") continue;
          await resonanceApi.factorDynamicAnalyze({
            instrument_id: cell.instrument_id,
            interval: "1d",
            engine_id: preset.id,
            engine_name: preset.name,
            base_unit: preset.base_unit,
            scan_axis: preset.scan_axes[0],
            state_mode: m.state_mode,
            window_years: 3,
            long_leverage: 1.0
          });
        }
      }
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["factor-dynamic-coverage"] });
    }
  });

  useEffect(() => {
    if (viewTab === "lab" && activeSource && !analyzeMutation.isPending) {
      analyzeMutation.mutate();
    }
  }, [viewTab, sourceKey, engineId, stateMode]);

  return (
    <div className="space-y-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h1 className="flex items-center gap-2 text-xl font-bold text-slate-100">
          <Compass className="h-5 w-5 text-sky-300" />
          因子動態研究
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
            動態與狀態實驗操作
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
                {coverageQuery.data?.group_name || "選定清單"} × 市場狀態分叉與時變研究覆蓋度
              </div>
              <div className="mt-1 flex flex-wrap items-center gap-3 text-xs text-slate-400">
                <span>
                  已完成：<strong className="font-mono text-sky-300">{coverageQuery.data?.completed_cells ?? 0}</strong> /{" "}
                  {coverageQuery.data?.total_cells ?? 0}（{coverageQuery.data?.coverage_pct ?? 0}%）
                </span>
                <div className="inline-flex rounded-lg border border-white/10 bg-slate-950/60 p-0.5 text-[11px]">
                  {(
                    [
                      { key: "all", label: "全部狀態維度" },
                      { key: "sma200_pos", label: "年線位階" },
                      { key: "sma200_slope", label: "年線斜率" },
                      { key: "vol_regime", label: "高低波動" }
                    ] as const
                  ).map((tab) => (
                    <button
                      key={tab.key}
                      type="button"
                      onClick={() => setCovStateMode(tab.key)}
                      className={cn(
                        "rounded-md px-2 py-0.5 font-medium transition",
                        covStateMode === tab.key
                          ? "bg-sky-400/20 text-sky-200"
                          : "text-slate-400 hover:text-slate-200"
                      )}
                    >
                      {tab.label}
                    </button>
                  ))}
                </div>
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
                一鍵補齊未研究項目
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
                              資料不足
                            </td>
                          );
                        }
                        const modes = cell.modes ?? [];
                        const openLab = (mode: "sma200_pos" | "sma200_slope" | "vol_regime") => {
                          const match = sources.find((s) => s.instrument.id === bm && s.interval === "1d");
                          if (match) setSourceKey(marketSourceKey(match));
                          setEngineId(cell.engine_id);
                          setStateMode(mode);
                          setViewTab("lab");
                        };

                        if (covStateMode === "all" && modes.length > 1) {
                          const shortLabel: Record<string, string> = {
                            sma200_pos: "位階",
                            sma200_slope: "斜率",
                            vol_regime: "波動"
                          };
                          return (
                            <td key={bm} className="p-1">
                              <div className="flex items-center justify-center gap-1">
                                {modes.map((m) => {
                                  const cls =
                                    m.status === "up_to_date"
                                      ? m.has_state_split
                                        ? "border-amber-400/40 bg-amber-400/15 text-amber-200"
                                        : "border-teal-400/35 bg-teal-400/15 text-teal-200"
                                      : "border-white/10 bg-white/[0.02] text-slate-500 hover:border-white/25 hover:text-slate-300";
                                  return (
                                    <button
                                      key={m.state_mode}
                                      type="button"
                                      onClick={() => openLab(m.state_mode)}
                                      className={cn("rounded border px-1.5 py-1 text-[10px] font-medium transition", cls)}
                                      title={`${m.mode_label}：${
                                        m.status === "up_to_date"
                                          ? m.has_state_split
                                            ? `參數有分叉 (${m.split_summary || ""})`
                                            : "參數一致"
                                          : "未研究（點擊檢視/補齊）"
                                      }`}
                                    >
                                      {shortLabel[m.state_mode] ?? m.mode_label}
                                    </button>
                                  );
                                })}
                              </div>
                            </td>
                          );
                        }

                        const single = modes[0];
                        const isDone = single ? single.status === "up_to_date" : cell.status === "up_to_date";
                        const hasSplit = single ? single.has_state_split : cell.has_state_split;
                        const bg = isDone
                          ? hasSplit
                            ? "border-amber-400/40 bg-amber-400/10 text-amber-200"
                            : "border-teal-400/30 bg-teal-400/10 text-teal-200"
                          : "border-white/10 bg-white/[0.02] text-slate-400 hover:border-white/25";
                        const targetMode = (single?.state_mode ?? (covStateMode === "all" ? "sma200_pos" : covStateMode)) as
                          | "sma200_pos"
                          | "sma200_slope"
                          | "vol_regime";
                        return (
                          <td key={bm} className="p-1">
                            <button
                              type="button"
                              onClick={() => openLab(targetMode)}
                              className={cn("w-full rounded-lg border px-2 py-1.5 text-center transition", bg)}
                              title={single?.split_summary || cell.split_summary || "點擊進入動態實驗"}
                            >
                              {isDone ? (
                                <>
                                  <div className="font-mono text-[10.5px] font-bold">
                                    {hasSplit ? "參數有分叉" : "參數一致"}
                                  </div>
                                  <div className="truncate text-[9.5px] opacity-80">點擊檢視圖表</div>
                                </>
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
          <Card className="p-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-2">
                <div className="w-64">
                  <MarketSourcePicker sources={sources} value={sourceKey} onChange={setSourceKey} fullWidth />
                </div>
                <select
                  className="h-9 rounded-lg border border-white/10 bg-slate-950/80 px-2.5 text-xs text-slate-100"
                  value={engineId}
                  onChange={(e) => setEngineId(e.target.value)}
                >
                  {enginePresets.map((e) => (
                    <option key={e.id} value={e.id}>
                      {e.name}
                    </option>
                  ))}
                </select>
                <select
                  className="h-9 rounded-lg border border-white/10 bg-slate-950/80 px-2.5 text-xs text-slate-100"
                  value={stateMode}
                  onChange={(e) => setStateMode(e.target.value as "sma200_pos" | "sma200_slope" | "vol_regime")}
                >
                  <option value="sma200_pos">狀態分叉：年線(200MA) 上方 vs 下方</option>
                  <option value="sma200_slope">狀態分叉：年線斜率 &gt; 0 vs ≤ 0</option>
                  <option value="vol_regime">狀態分叉：低波平靜 vs 高波警戒</option>
                </select>
                <select
                  className="h-9 rounded-lg border border-white/10 bg-slate-950/80 px-2.5 text-xs text-slate-100"
                  value={windowYears}
                  onChange={(e) => setWindowYears(Number(e.target.value) || 3)}
                >
                  <option value={2}>滾動視窗：2 年</option>
                  <option value={3}>滾動視窗：3 年</option>
                  <option value={5}>滾動視窗：5 年</option>
                </select>
              </div>
              <div className="flex flex-wrap items-center gap-2">
                <BehaviorControls value={behavior} onChange={setBehavior} />
                <EnvironmentInputs
                  feeRatePct={feeRatePct}
                  slippagePct={slippagePct}
                  onFeeRatePctChange={setFeeRatePct}
                  onSlippagePctChange={setSlippagePct}
                />
                {result && (
                  <span className="rounded-full border border-sky-400/30 bg-sky-400/10 px-2.5 py-1 font-mono text-[11px] text-sky-200">
                    {result.cache_status === "cache_hit" ? "快取命中・免重算" : "已計算並存檔"}
                  </span>
                )}
                <Button size="sm" icon={Play} loading={analyzeMutation.isPending} onClick={() => analyzeMutation.mutate()}>
                  執行分析
                </Button>
              </div>
            </div>
          </Card>

          {analyzeMutation.error && (
            <div className="rounded-lg border border-rose-400/30 bg-rose-400/10 p-3 text-xs text-rose-200">
              {String((analyzeMutation.error as Error).message)}
            </div>
          )}

          {result && (
            <div className="grid gap-3 lg:grid-cols-2">
              {/* Visual 1: State-Conditional Parameter Curves */}
              <Card className="p-3">
                <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                  <div className="text-xs font-bold text-slate-100">一、市場狀態分叉對比（嚴格 t-1 無斷裂歸因）</div>
                  <span className="font-mono text-[11px] text-amber-200">{result.split_summary}</span>
                </div>
                {(() => {
                  const gA = result.state_groups[0];
                  const gB = result.state_groups[1];
                  if (!gA || !gB || !gA.points.length) return null;
                  const ptsA = gA.points;
                  const ptsB = gB.points;
                  const allC = [...ptsA.map((p) => p.cagr_pct), ...ptsB.map((p) => p.cagr_pct)];
                  const minC = Math.min(...allC, 0) - 3;
                  const maxC = Math.max(...allC, 15) + 3;
                  const xAt = (i: number) => 38 + (i / Math.max(1, ptsA.length - 1)) * 484;
                  const yAt = (v: number) => 170 - ((v - minC) / Math.max(1, maxC - minC)) * 140;
                  const pA = ptsA.map((p, i) => `${i === 0 ? "M" : "L"}${xAt(i).toFixed(1)},${yAt(p.cagr_pct).toFixed(1)}`).join(" ");
                  const pB = ptsB.map((p, i) => `${i === 0 ? "M" : "L"}${xAt(i).toFixed(1)},${yAt(p.cagr_pct).toFixed(1)}`).join(" ");
                  return (
                    <svg viewBox="0 0 560 210" className="w-full">
                      <rect x="30" y="14" width="505" height="162" rx="4" fill="#050b16" />
                      <line x1="30" y1={yAt(0)} x2="535" y2={yAt(0)} stroke="rgba(255,255,255,0.18)" strokeDasharray="3 3" />
                      <path d={pA} fill="none" stroke="#2dd4bf" strokeWidth="2.5" />
                      <path d={pB} fill="none" stroke="#fbbf24" strokeWidth="2.5" />
                      {ptsA.map((p, i) => (
                        <g key={p.param_label}>
                          <circle cx={xAt(i)} cy={yAt(p.cagr_pct)} r={i === gA.best_index ? 5 : 2.8} fill="#2dd4bf" />
                          <circle cx={xAt(i)} cy={yAt(ptsB[i]?.cagr_pct ?? 0)} r={i === gB.best_index ? 5 : 2.8} fill="#fbbf24" />
                          <text x={xAt(i)} y="192" fill="#94a3b8" fontSize="9.5" textAnchor="middle">
                            {p.param_label}
                          </text>
                        </g>
                      ))}
                      <text x="42" y="30" fill="#2dd4bf" fontSize="10.5">
                        ━ {gA.state_label} ({ptsA[0]?.days ?? 0}日)
                      </text>
                      <text x="260" y="30" fill="#fbbf24" fontSize="10.5">
                        ━ {gB.state_label} ({ptsB[0]?.days ?? 0}日)
                      </text>
                    </svg>
                  );
                })()}
              </Card>

              {/* Visual 2: Continuous Rolling Time x Parameter Heatmap + Best Trajectory */}
              <Card className="p-3">
                <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                  <div className="text-xs font-bold text-slate-100">
                    二、連續「時間 × 參數」滾動地形（過去 {result.window_years} 年滾動・白線為最佳參數軌跡）
                  </div>
                </div>
                {(() => {
                  const slices = result.rolling_slices ?? [];
                  const labels = result.param_labels ?? [];
                  if (!slices.length || !labels.length) {
                    return <div className="py-12 text-center text-xs text-slate-500">資料長度不足以建立滾動視窗。</div>;
                  }
                  const cw = 480 / slices.length;
                  const ch = 152 / labels.length;
                  const traj = slices
                    .map((sl, ci) => `${ci === 0 ? "M" : "L"}${(50 + (ci + 0.5) * cw).toFixed(1)},${(14 + (sl.best_idx + 0.5) * ch).toFixed(1)}`)
                    .join(" ");
                  return (
                    <svg viewBox="0 0 560 210" className="w-full">
                      <rect x="48" y="12" width="484" height="156" rx="4" fill="#050b16" />
                      {labels.map((lbl, rIdx) => (
                        <g key={lbl}>
                          <text x="42" y={14 + (rIdx + 0.65) * ch} fill="#94a3b8" fontSize="9.5" textAnchor="end">
                            {lbl}
                          </text>
                          {slices.map((sl, cIdx) => {
                            const cg = sl.cagrs[rIdx] ?? 0;
                            const col =
                              cg >= 0
                                ? `rgba(45,212,191,${(0.12 + Math.min(0.75, cg / 35)).toFixed(2)})`
                                : `rgba(251,113,133,${(0.15 + Math.min(0.75, Math.abs(cg) / 35)).toFixed(2)})`;
                            return (
                              <rect
                                key={`${cIdx}-${rIdx}`}
                                x={50 + cIdx * cw}
                                y={14 + rIdx * ch}
                                width={Math.max(1, cw - 0.5)}
                                height={Math.max(1, ch - 0.5)}
                                fill={col}
                              />
                            );
                          })}
                        </g>
                      ))}
                      <path d={traj} fill="none" stroke="#ffffff" strokeWidth="1.8" />
                      {slices
                        .filter((_, idx) => idx % Math.max(1, Math.floor(slices.length / 6)) === 0)
                        .map((sl) => {
                          const idx = slices.indexOf(sl);
                          return (
                            <text key={sl.date} x={50 + (idx + 0.5) * cw} y="186" fill="#94a3b8" fontSize="9" textAnchor="middle">
                              {sl.date}
                            </text>
                          );
                        })}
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
