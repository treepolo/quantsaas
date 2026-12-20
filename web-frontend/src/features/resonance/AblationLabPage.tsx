import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Database, FlaskConical, Play, Search, Sparkles, Trash2 } from "lucide-react";
import { MarketSourcePicker } from "./MarketSourcePicker";
import { MultiEngineEditor } from "./MultiEngineEditor";
import { marketSourceKey } from "../../shared/lib/marketChartSources";
import { marketDataApi, type MarketChartSource } from "../../shared/services/marketData";
import {
  presetDualEngineORSpec,
  resonanceApi,
  type AblationRunDTO,
  type MultiEngineSearchResponse,
  type MultiEngineSpec,
  type RunAblationResponse
} from "../../shared/services/resonance";
import { cn } from "../../shared/lib/cn";
import { Button } from "../../shared/ui/Button";
import { Card, CardDescription, CardHeader, CardTitle } from "../../shared/ui/Card";

function dayStartMs(d: string): number {
  if (!d) return 0;
  return new Date(`${d}T00:00:00.000Z`).getTime();
}

function dayEndMs(d: string): number {
  if (!d) return 0;
  return new Date(`${d}T23:59:59.999Z`).getTime();
}

function cacheBadge(status: "cache_hit" | "incremental_resume" | "full_compute", resumedBars: number) {
  if (status === "cache_hit") {
    return (
      <span className="inline-flex items-center rounded-full border border-teal-400/35 bg-teal-400/15 px-2.5 py-0.5 text-[11px] font-medium text-teal-200">
        快取命中・免重算
      </span>
    );
  }
  if (status === "incremental_resume") {
    return (
      <span className="inline-flex items-center rounded-full border border-sky-400/35 bg-sky-400/15 px-2.5 py-0.5 text-[11px] font-medium text-sky-200">
        增量續算・沿用舊結果接續 +{resumedBars} 根新行情
      </span>
    );
  }
  return (
    <span className="inline-flex items-center rounded-full border border-amber-400/35 bg-amber-400/15 px-2.5 py-0.5 text-[11px] font-medium text-amber-200">
      首次全量計算（{resumedBars} 根）・已存檔
    </span>
  );
}

const DATE_PRESETS = [
  { label: "全區間", start: "", end: "" },
  { label: "<2016 訓練", start: "", end: "2015-12-31" },
  { label: "2016+ 盲測", start: "2016-01-01", end: "" },
  { label: "2008 金融海嘯", start: "2007-10-01", end: "2009-06-30" },
  { label: "2020 疫情崩盤", start: "2020-01-01", end: "2020-12-31" },
  { label: "2022 升息熊市", start: "2022-01-01", end: "2023-06-30" }
];

export function AblationLabPage() {
  const queryClient = useQueryClient();
  const sourcesQuery = useQuery({ queryKey: ["market-chart-sources"], queryFn: marketDataApi.chartSources });
  const runsQuery = useQuery({ queryKey: ["ablation-runs"], queryFn: () => resonanceApi.listAblationRuns(50) });

  const sources = useMemo(() => {
    const raw = sourcesQuery.data?.items ?? [];
    return raw.filter((s) => s.can_backtest);
  }, [sourcesQuery.data]);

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
  const [label, setLabel] = useState("雙引擎 OR 消融實驗");
  const [spec, setSpec] = useState<MultiEngineSpec>(() => presetDualEngineORSpec(true, 3.0));
  const [result, setResult] = useState<RunAblationResponse | null>(null);
  const [searchResult, setSearchResult] = useState<MultiEngineSearchResponse | null>(null);

  const runMutation = useMutation({
    mutationFn: (includeAblation: boolean) => {
      if (!activeSource) throw new Error("請先選擇行情標的");
      return resonanceApi.runAblation({
        instrument_id: activeSource.instrument.id,
        version_id: activeSource.version_id,
        symbol_label: activeSource.display_name,
        interval: activeSource.interval,
        start_time_ms: dayStartMs(startDate),
        end_time_ms: dayEndMs(endDate),
        label,
        spec,
        include_ablation: includeAblation
      });
    },
    onSuccess: (data) => {
      setResult(data);
      queryClient.invalidateQueries({ queryKey: ["ablation-runs"] });
    }
  });

  const searchMutation = useMutation({
    mutationFn: () => {
      if (!activeSource) throw new Error("請先選擇行情標的");
      return resonanceApi.searchMultiEngine({
        instrument_id: activeSource.instrument.id,
        version_id: activeSource.version_id,
        symbol_label: activeSource.display_name,
        interval: activeSource.interval,
        start_time_ms: dayStartMs(startDate),
        end_time_ms: dayEndMs(endDate),
        train_cutoff_ms: dayEndMs("2015-12-31"),
        train_ratio: 0.65,
        max_candidates: 120,
        spec
      });
    },
    onSuccess: (data) => {
      setSearchResult(data);
    }
  });

  const deleteRunMutation = useMutation({
    mutationFn: (id: number) => resonanceApi.deleteAblationRun(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["ablation-runs"] })
  });

  const hasSearchAxis = useMemo(
    () =>
      spec.engines.some(
        (e) =>
          e.enabled &&
          [
            e.fast_ma_period,
            e.mid_ma_period,
            e.slow_ma_period,
            e.exit_confirm_bars,
            e.calm_vol_cap_pct,
            e.rel_vol_ratio_cap,
            e.ibs_threshold,
            e.bear_rebound_rsi2
          ].some((p) => p.mode === "search" && (p.search_values?.length ?? 0) > 1)
      ),
    [spec]
  );

  const loadStoredRun = (run: AblationRunDTO) => {
    setSpec(run.spec);
    setLabel(run.label);
    const match = sources.find((s) => s.instrument.id === run.symbol && s.interval === run.interval);
    if (match) setSourceKey(marketSourceKey(match));
    setStartDate(run.start_time_ms > 0 ? new Date(run.start_time_ms).toISOString().slice(0, 10) : "");
    setEndDate(run.end_time_ms > 0 ? new Date(run.end_time_ms).toISOString().slice(0, 10) : "");
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-start justify-between gap-4">
        <div>
          <h1 className="flex items-center gap-2 text-2xl font-bold text-slate-100">
            <FlaskConical className="h-6 w-6 text-teal-300" />
            消融驗證與研究紀錄庫
          </h1>
          <p className="mt-1 text-sm text-slate-400">
            自由配置任意 N 顆引擎與逐項三態（關閉 / 定值 / 搜尋），驗證單獨存在與共同作用績效。同設定直接命中快取免重算，行情更新後沿用狀態快照接續運算（0 誤差）。
          </p>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div className="w-72">
            <MarketSourcePicker sources={sources} value={sourceKey} onChange={setSourceKey} fullWidth />
          </div>
          <Button
            icon={Play}
            loading={runMutation.isPending}
            onClick={() => runMutation.mutate(true)}
          >
            執行消融驗證與記錄
          </Button>
          {hasSearchAxis && (
            <Button
              variant="secondary"
              icon={Search}
              loading={searchMutation.isPending}
              onClick={() => searchMutation.mutate()}
            >
              執行三態多引擎搜尋
            </Button>
          )}
        </div>
      </div>

      <Card className="p-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-2">
            <input
              className="h-9 w-64 rounded-lg border border-white/10 bg-slate-950/70 px-3 text-xs text-slate-100 outline-none focus:border-teal-400/50"
              value={label}
              onChange={(e) => setLabel(e.target.value)}
              placeholder="研究紀錄名稱"
            />
            <input
              type="date"
              className="h-9 rounded-lg border border-white/10 bg-slate-950/70 px-2.5 text-xs text-slate-200"
              value={startDate}
              onChange={(e) => setStartDate(e.target.value)}
            />
            <span className="text-xs text-slate-500">至</span>
            <input
              type="date"
              className="h-9 rounded-lg border border-white/10 bg-slate-950/70 px-2.5 text-xs text-slate-200"
              value={endDate}
              onChange={(e) => setEndDate(e.target.value)}
            />
          </div>

          <div className="flex flex-wrap gap-1.5">
            {DATE_PRESETS.map((p) => (
              <button
                key={p.label}
                type="button"
                onClick={() => {
                  setStartDate(p.start);
                  setEndDate(p.end);
                }}
                className="rounded-md border border-white/10 bg-white/[0.03] px-2.5 py-1 text-[11px] text-slate-300 hover:bg-white/[0.08]"
              >
                {p.label}
              </button>
            ))}
          </div>
        </div>

        <div className="mt-3 flex flex-wrap gap-2 border-t border-white/[0.06] pt-3">
          <Button
            size="sm"
            variant="secondary"
            icon={Sparkles}
            onClick={() => {
              setSpec(presetDualEngineORSpec(false, 3.0));
              setLabel("#17 OR融合雙引擎 3x（全透明展開）");
            }}
          >
            載入 #17 雙引擎 OR
          </Button>
          <Button
            size="sm"
            variant="secondary"
            icon={Sparkles}
            onClick={() => {
              setSpec(presetDualEngineORSpec(true, 3.0));
              setLabel("#18 OR融合+EMA20快進 3x (W1)");
            }}
          >
            載入 #18 OR+快進 W1
          </Button>
        </div>

        <div className="mt-4">
          <MultiEngineEditor spec={spec} onChange={setSpec} allowSearchMode />
        </div>
      </Card>

      {runMutation.error && (
        <div className="rounded-lg border border-rose-400/30 bg-rose-400/10 p-3 text-sm text-rose-200">
          {String((runMutation.error as Error).message)}
        </div>
      )}

      {result && (
        <Card className="p-4">
          <CardHeader className="px-0 pt-0">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <CardTitle>消融對比矩陣（單獨存在 vs 共同作用）</CardTitle>
                <CardDescription>
                  標的：{result.symbol} ({result.interval} · {result.bar_count.toLocaleString("zh-TW")} 根) · SpecHash：
                  <span className="font-mono text-slate-300">{result.spec_hash.slice(0, 12)}</span>
                </CardDescription>
              </div>
              {cacheBadge(result.cache_status, result.resumed_bars)}
            </div>
          </CardHeader>

          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead>
                <tr className="border-b border-white/10 text-slate-400">
                  <th className="py-2 pr-3">實驗組別</th>
                  <th className="py-2 pr-3">年化報酬</th>
                  <th className="py-2 pr-3">Δ年化</th>
                  <th className="py-2 pr-3">最大回撤</th>
                  <th className="py-2 pr-3">Δ回撤</th>
                  <th className="py-2 pr-3">Calmar</th>
                  <th className="py-2 pr-3">交易筆數</th>
                  <th className="py-2 pr-3">勝率</th>
                  <th className="py-2 pr-3">平均曝險</th>
                  <th className="py-2">運算狀態</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-white/[0.05]">
                {(result.ablation_rows ?? []).map((row) => (
                  <tr
                    key={row.key}
                    className={cn(
                      row.category === "baseline" ? "bg-teal-400/[0.06] font-semibold" : "hover:bg-white/[0.02]"
                    )}
                  >
                    <td className="py-2 pr-3 text-slate-100">{row.label}</td>
                    <td className="py-2 pr-3 font-mono text-teal-200">{row.summary.annualized_return_pct.toFixed(2)}%</td>
                    <td
                      className={cn(
                        "py-2 pr-3 font-mono",
                        row.delta_cagr_pct > 0 ? "text-emerald-300" : row.delta_cagr_pct < 0 ? "text-rose-300" : "text-slate-400"
                      )}
                    >
                      {row.category === "baseline"
                        ? "—"
                        : `${row.delta_cagr_pct >= 0 ? "+" : ""}${row.delta_cagr_pct.toFixed(2)}%`}
                    </td>
                    <td className="py-2 pr-3 font-mono text-rose-200">{row.summary.max_drawdown_pct.toFixed(2)}%</td>
                    <td
                      className={cn(
                        "py-2 pr-3 font-mono",
                        row.delta_mdd_pct > 0 ? "text-emerald-300" : row.delta_mdd_pct < 0 ? "text-rose-300" : "text-slate-400"
                      )}
                    >
                      {row.category === "baseline"
                        ? "—"
                        : `${row.delta_mdd_pct >= 0 ? "+" : ""}${row.delta_mdd_pct.toFixed(2)}%`}
                    </td>
                    <td className="py-2 pr-3 font-mono text-slate-200">{row.summary.calmar_ratio.toFixed(2)}</td>
                    <td className="py-2 pr-3 font-mono text-slate-300">{row.summary.trade_count}</td>
                    <td className="py-2 pr-3 font-mono text-slate-300">{row.summary.win_rate.toFixed(1)}%</td>
                    <td className="py-2 pr-3 font-mono text-slate-300">{row.avg_exposure_pct.toFixed(1)}%</td>
                    <td className="py-2">{cacheBadge(row.cache_status, row.resumed_bars)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
      )}

      {searchResult && (
        <Card className="p-4">
          <CardHeader className="px-0 pt-0">
            <CardTitle>三態多引擎參數搜尋結果（共評估 {searchResult.total_evaluated} 組）</CardTitle>
            <CardDescription>
              點擊任一候選即可載入至上方規格表並執行完整消融存檔。
            </CardDescription>
          </CardHeader>
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead>
                <tr className="border-b border-white/10 text-slate-400">
                  <th className="py-2 pr-3">#</th>
                  <th className="py-2 pr-3">訓練年化 / 回撤</th>
                  <th className="py-2 pr-3">盲測年化 / 回撤</th>
                  <th className="py-2 pr-3">全區間 Calmar</th>
                  <th className="py-2 pr-3">綜合評分</th>
                  <th className="py-2">操作</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-white/[0.05]">
                {searchResult.candidates.map((c) => (
                  <tr key={c.spec_hash} className="hover:bg-white/[0.02]">
                    <td className="py-2 pr-3 font-mono text-slate-300">#{c.rank}</td>
                    <td className="py-2 pr-3 font-mono text-slate-200">
                      {c.train.annualized_return_pct.toFixed(2)}% / {c.train.max_drawdown_pct.toFixed(2)}%
                    </td>
                    <td className="py-2 pr-3 font-mono text-teal-200">
                      {c.test.annualized_return_pct.toFixed(2)}% / {c.test.max_drawdown_pct.toFixed(2)}%
                    </td>
                    <td className="py-2 pr-3 font-mono text-slate-200">{c.full.calmar_ratio.toFixed(2)}</td>
                    <td className="py-2 pr-3 font-mono text-amber-200">{c.score.toFixed(2)}</td>
                    <td className="py-2">
                      <Button
                        size="sm"
                        variant="secondary"
                        onClick={() => {
                          setSpec(c.spec);
                          setLabel(`搜尋 #${c.rank} (${activeSource?.instrument.id ?? ""})`);
                        }}
                      >
                        套用規格
                      </Button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </Card>
      )}

      <Card className="p-4">
        <CardHeader className="px-0 pt-0">
          <div className="flex items-center gap-2">
            <Database className="h-4 w-4 text-teal-300" />
            <CardTitle>已保存研究紀錄庫（{runsQuery.data?.items?.length ?? 0} 筆）</CardTitle>
          </div>
          <CardDescription>
            紀錄各商品、各區間與各多引擎參數快照；同設定不重算，行情更新時自動接續計算。
          </CardDescription>
        </CardHeader>

        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs">
            <thead>
              <tr className="border-b border-white/10 text-slate-400">
                <th className="py-2 pr-3">名稱</th>
                <th className="py-2 pr-3">商品 / 週期</th>
                <th className="py-2 pr-3">K 線數</th>
                <th className="py-2 pr-3">年化 / 回撤 / Calmar</th>
                <th className="py-2 pr-3">更新時間</th>
                <th className="py-2">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-white/[0.05]">
              {(runsQuery.data?.items ?? []).map((run) => (
                <tr key={run.id} className="hover:bg-white/[0.02]">
                  <td className="py-2 pr-3 font-medium text-slate-100">{run.label}</td>
                  <td className="py-2 pr-3 font-mono text-slate-300">
                    {run.symbol} · {run.interval}
                  </td>
                  <td className="py-2 pr-3 font-mono text-slate-400">{run.bar_count.toLocaleString("zh-TW")}</td>
                  <td className="py-2 pr-3 font-mono text-teal-200">
                    {run.annualized_return_pct.toFixed(2)}% / {run.max_drawdown_pct.toFixed(2)}% / {run.calmar_ratio.toFixed(2)}
                  </td>
                  <td className="py-2 pr-3 font-mono text-slate-400">{run.updated_at}</td>
                  <td className="flex gap-2 py-2">
                    <Button size="sm" variant="secondary" onClick={() => loadStoredRun(run)}>
                      載入規格
                    </Button>
                    <Button
                      size="sm"
                      variant="danger"
                      icon={Trash2}
                      onClick={() => deleteRunMutation.mutate(run.id)}
                    >
                      刪除
                    </Button>
                  </td>
                </tr>
              ))}
              {!(runsQuery.data?.items?.length ?? 0) && (
                <tr>
                  <td colSpan={6} className="py-6 text-center text-slate-500">
                    尚無已保存的研究紀錄，請於上方執行一次消融驗證即可自動入庫。
                  </td>
                </tr>
              )}
            </tbody>
          </table>
        </div>
      </Card>
    </div>
  );
}
