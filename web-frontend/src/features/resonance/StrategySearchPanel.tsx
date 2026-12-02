import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { BookmarkPlus, Play, Search, Square } from "lucide-react";
import {
  resonanceApi,
  STANDARD_4_BENCHMARKS,
  type ResonancePortfolioConfig,
  type ResonancePortfolioLegSpec,
  type ResonancePortfolioStrategy,
  type ResonanceStrategySearchItem,
  type ResonanceStrategySearchJob
} from "../../shared/services/resonance";
import type { MarketChartSource } from "../../shared/services/marketData";
import { Button } from "../../shared/ui/Button";
import { Card, CardDescription, CardHeader, CardTitle } from "../../shared/ui/Card";
import { SPLIT_LABELS, SplitMetricsTable, type SplitRowData } from "./PerformanceSplit";

function makeTempStrategy(item: ResonanceStrategySearchItem): ResonancePortfolioStrategy {
  const modeLabel = item.config.model_alloc_mode === "active_dnvol" ? "活躍優先反下行切換" : "反下行方差切換";
  return {
    id: 0,
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
    name: `搜尋 #${item.rank}：${item.upside_label} ↔ ${item.bear_label} (${modeLabel})`,
    notes: "",
    tags: "strategy_search",
    config: item.config,
    summary: {
      total_return_pct: item.splits?.full.total_return_pct ?? 0,
      annualized_return_pct: item.splits?.full.annualized_return_pct ?? 0,
      max_drawdown_pct: item.splits?.full.max_drawdown_pct ?? 0,
      calmar_ratio: item.splits?.full.calmar_ratio ?? 0,
      buy_hold_return_pct: 0,
      buy_hold_annualized_pct: item.splits?.full.buy_hold_annualized_pct ?? 0,
      buy_hold_max_drawdown_pct: 0,
      excess_return_pct: 0,
      rebalance_count: 0,
      start_time_ms: item.splits?.full.start_time_ms ?? 0,
      end_time_ms: item.splits?.full.end_time_ms ?? 0,
      trading_days: item.splits?.full.trading_days ?? 0,
      splits: item.splits
    },
    calmar_ratio: item.splits?.full.calmar_ratio ?? 0,
    total_return_pct: item.splits?.full.total_return_pct ?? 0,
    annualized_return_pct: item.splits?.full.annualized_return_pct ?? 0,
    max_drawdown_pct: item.splits?.full.max_drawdown_pct ?? 0,
    leg_count: item.config.legs.length,
    rebalance_mode: item.config.rebalance_mode,
    benchmark_scope: "standard_4"
  };
}

export function StrategySearchPanel({
  availableSources,
  onLoadStrategyToBacktest
}: {
  availableSources: MarketChartSource[];
  onLoadStrategyToBacktest: (strategy: ResonancePortfolioStrategy) => void;
}) {
  const qc = useQueryClient();
  const modelsQuery = useQuery({
    queryKey: ["resonance-models"],
    queryFn: () => resonanceApi.listModels()
  });
  const models = modelsQuery.data?.items ?? [];

  const [upsideIds, setUpsideIds] = useState<number[]>([]);
  const [bearIds, setBearIds] = useState<number[]>([]);
  const [havenText, setHavenText] = useState("GLD, TLT, UUP, DBC");
  const [havenCash, setHavenCash] = useState("SHY");
  const [trials, setTrials] = useState(2000);
  const [jobId, setJobId] = useState<string | null>(null);
  const [job, setJob] = useState<ResonanceStrategySearchJob | null>(null);
  const [savedRanks, setSavedRanks] = useState<Record<number, boolean>>({});

  // Default pre-select W6 / W1 / U1 as upside and B2 as bear once models load
  useEffect(() => {
    if (models.length === 0) return;
    if (upsideIds.length === 0) {
      const defUp = models
        .filter((m) => ["dual_engine_max_wave", "dual_engine_fast", "dual_engine_or"].includes(m.params.trade_mode))
        .map((m) => m.id);
      if (defUp.length > 0) setUpsideIds(defUp);
    }
    if (bearIds.length === 0) {
      const defBear = models.filter((m) => m.params.trade_mode === "bear_swing").map((m) => m.id);
      if (defBear.length > 0) setBearIds(defBear);
    }
  }, [models.length]);

  // Poll active search job
  useEffect(() => {
    if (!jobId) return;
    let alive = true;
    const timer = window.setInterval(async () => {
      try {
        const cur = await resonanceApi.getStrategySearch(jobId);
        if (!alive) return;
        setJob(cur);
        if (cur.status !== "running") {
          window.clearInterval(timer);
        }
      } catch {
        window.clearInterval(timer);
      }
    }, 1500);
    return () => {
      alive = false;
      window.clearInterval(timer);
    };
  }, [jobId]);

  const std4Legs = useMemo<ResonancePortfolioLegSpec[]>(() => {
    const out: ResonancePortfolioLegSpec[] = [];
    const fallbackParams = models[0]?.params;
    if (!fallbackParams) return out;
    for (const bm of STANDARD_4_BENCHMARKS) {
      const src = availableSources.find((s) => bm.match(s.instrument.symbol, s.instrument.id));
      if (src) {
        out.push({
          instrument_id: src.instrument.id,
          version_id: src.version_id || 0,
          symbol_label: src.instrument.display_name || src.instrument.symbol,
          interval: "1d",
          weight_pct: 25,
          params: fallbackParams
        });
      }
    }
    return out;
  }, [availableSources, models]);

  const startMut = useMutation({
    mutationFn: () =>
      resonanceApi.startStrategySearch({
        name: `策略參數搜尋 (${upsideIds.length}上漲 × ${bearIds.length}熊市)`,
        legs: std4Legs,
        upside_model_ids: upsideIds,
        bear_model_ids: bearIds,
        haven_symbols: havenText
          .split(/[,\s]+/)
          .map((s) => s.trim())
          .filter(Boolean),
        haven_cash: havenCash.trim(),
        rebalance_fee_pct: 0.07,
        trials,
        top_n: 8
      }),
    onSuccess: (res) => {
      setSavedRanks({});
      setJob(res);
      setJobId(res.id);
    }
  });

  const saveMut = useMutation({
    mutationFn: async (item: ResonanceStrategySearchItem) => {
      const modeName = item.config.model_alloc_mode === "active_dnvol" ? "活躍優先反下行切換" : "反下行方差切換";
      const cfg: ResonancePortfolioConfig = item.config;
      return resonanceApi.createPortfolioStrategy({
        name: `搜尋勝出 #${item.rank}：${item.upside_label} ↔ ${item.bear_label}`,
        notes: "",
        tags: `standard_4,strategy_search,${cfg.model_alloc_mode || "inv_dnvol"}`,
        dispatch_method: `${modeName} (lb=${cfg.model_alloc_lookback}, p=${cfg.model_alloc_power}, every=${cfg.model_alloc_every}, eps=${cfg.model_alloc_eps})`,
        benchmark_scope: "standard_4",
        config: cfg,
        summary: makeTempStrategy(item).summary
      });
    },
    onSuccess: (_, item) => {
      setSavedRanks((prev) => ({ ...prev, [item.rank]: true }));
      qc.invalidateQueries({ queryKey: ["resonance-portfolio-strategies"] });
    }
  });

  const toggleId = (list: number[], setList: (v: number[]) => void, id: number) => {
    setList(list.includes(id) ? list.filter((x) => x !== id) : [...list, id]);
  };

  return (
    <div className="space-y-4">
      <Card className="border-sky-500/25 bg-sky-500/[0.04]">
        <CardHeader className="mb-3">
          <div>
            <CardTitle className="flex items-center gap-2 text-sm text-sky-200">
              <Search className="h-4 w-4" />
              策略層參數搜尋引擎（嚴格只在訓練集 &lt;2016 搜尋，測驗集 2016~今僅事後揭露）
            </CardTitle>
            <CardDescription>
              所有切換模式（inv_dnvol / active_dnvol）、回看天數、反下行次方、下限 eps、先驗比、再平衡週期與避險資產組合全由引擎在訓練期自動搜尋，絕不人工手調。
            </CardDescription>
          </div>
          <div className="flex items-center gap-2">
            {job?.status === "running" ? (
              <Button
                size="sm"
                variant="secondary"
                onClick={() => jobId && resonanceApi.cancelStrategySearch(jobId)}
              >
                <Square className="mr-1 h-3.5 w-3.5" />
                中止搜尋
              </Button>
            ) : (
              <Button
                size="sm"
                onClick={() => startMut.mutate()}
                disabled={startMut.isPending || upsideIds.length === 0 || bearIds.length === 0 || std4Legs.length === 0}
              >
                <Play className="mr-1 h-3.5 w-3.5" />
                開始訓練集搜尋
              </Button>
            )}
          </div>
        </CardHeader>

        <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
          <div className="rounded-lg border border-white/10 bg-slate-950/60 p-2.5">
            <div className="mb-1.5 text-xs font-medium text-emerald-300">
              候選「上漲波段模型」（來自模型庫，已選 {upsideIds.length}）
            </div>
            <div className="flex max-h-40 flex-wrap gap-1.5 overflow-y-auto">
              {models.map((m) => {
                const on = upsideIds.includes(m.id);
                return (
                  <button
                    key={m.id}
                    type="button"
                    onClick={() => toggleId(upsideIds, setUpsideIds, m.id)}
                    className={`rounded border px-2 py-1 text-[11px] transition ${
                      on
                        ? "border-emerald-400/60 bg-emerald-500/20 text-emerald-100"
                        : "border-white/10 bg-slate-900/80 text-slate-400 hover:text-slate-200"
                    }`}
                  >
                    #{m.id} {m.name}
                  </button>
                );
              })}
            </div>
          </div>

          <div className="rounded-lg border border-white/10 bg-slate-950/60 p-2.5">
            <div className="mb-1.5 text-xs font-medium text-rose-300">
              候選「熊市／對沖模型」（來自模型庫，已選 {bearIds.length}）
            </div>
            <div className="flex max-h-40 flex-wrap gap-1.5 overflow-y-auto">
              {models.map((m) => {
                const on = bearIds.includes(m.id);
                return (
                  <button
                    key={m.id}
                    type="button"
                    onClick={() => toggleId(bearIds, setBearIds, m.id)}
                    className={`rounded border px-2 py-1 text-[11px] transition ${
                      on
                        ? "border-rose-400/60 bg-rose-500/20 text-rose-100"
                        : "border-white/10 bg-slate-900/80 text-slate-400 hover:text-slate-200"
                    }`}
                  >
                    #{m.id} {m.name}
                  </button>
                );
              })}
            </div>
          </div>
        </div>

        <div className="mt-3 grid grid-cols-1 gap-3 md:grid-cols-3">
          <div>
            <label className="mb-1 block text-[11px] text-slate-400">候選避險池（引擎會自動搜尋子集與規則）</label>
            <input
              className="h-9 w-full rounded-lg border border-white/10 bg-slate-950/80 px-2.5 text-xs text-slate-100 outline-none"
              value={havenText}
              onChange={(e) => setHavenText(e.target.value)}
            />
          </div>
          <div>
            <label className="mb-1 block text-[11px] text-slate-400">短債保底候選（例：SHY）</label>
            <input
              className="h-9 w-full rounded-lg border border-white/10 bg-slate-950/80 px-2.5 text-xs text-slate-100 outline-none"
              value={havenCash}
              onChange={(e) => setHavenCash(e.target.value)}
            />
          </div>
          <div>
            <label className="mb-1 block text-[11px] text-slate-400">試驗次數（30 ~ 20000）</label>
            <input
              type="number"
              min={30}
              max={20000}
              step={100}
              className="h-9 w-full rounded-lg border border-white/10 bg-slate-950/80 px-2.5 text-xs text-slate-100 outline-none"
              value={trials}
              onChange={(e) => setTrials(Math.max(30, Math.min(20000, Number(e.target.value) || 1000)))}
            />
          </div>
        </div>

        {startMut.isError && (
          <div className="mt-2 text-xs text-rose-300">
            {(startMut.error as Error)?.message || "啟動策略搜尋失敗"}
          </div>
        )}

        {job && (
          <div className="mt-3 rounded-lg border border-white/10 bg-slate-950/75 p-2.5 text-xs">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <span className="font-medium text-slate-200">
                狀態：{job.status} {job.phase ? `· ${job.phase}` : ""}
              </span>
              <span className="font-mono text-sky-300">
                {job.done} / {job.total} ({job.total > 0 ? Math.round((job.done / job.total) * 100) : 0}%)
              </span>
            </div>
            {job.error && <div className="mt-1 text-rose-300">{job.error}</div>}
          </div>
        )}
      </Card>

      {job?.items && job.items.length > 0 && (
        <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
          {job.items.map((it) => {
            const cfg = it.config;
            const rows: SplitRowData[] = it.splits
              ? (["full", "train", "test"] as const).map((k) => {
                  const p = it.splits![k];
                  return {
                    key: k,
                    ...SPLIT_LABELS[k],
                    ann: p.annualized_return_pct,
                    dd: p.max_drawdown_pct,
                    calmar: p.calmar_ratio,
                    uwDays: p.max_underwater_days,
                    uwBars: p.max_underwater_bars,
                    uwOngoing: p.max_underwater_ongoing,
                    upWave: p.up_wave_capture_pct,
                    downWave: p.down_wave_ret_pct,
                    invested: p.invested_pct,
                    yearlyWin: p.yearly_win_rate_pct
                  };
                })
              : [];
            return (
              <Card key={it.rank} className="border border-sky-400/35 bg-sky-500/[0.03]">
                <CardHeader className="mb-2">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <span className="rounded bg-amber-500/20 px-1.5 py-0.5 font-mono text-[10px] font-bold text-amber-200">
                      #{it.rank}
                    </span>
                    <CardTitle className="text-sm">
                      {it.upside_label} ↔ {it.bear_label}
                    </CardTitle>
                    {it.qualified && (
                      <span className="rounded bg-emerald-500/20 px-1.5 py-0.5 text-[10px] text-emerald-200">
                        訓練期達標
                      </span>
                    )}
                  </div>
                  <span className="font-mono text-[11px] text-slate-400">
                    訓練評分 {it.score.toFixed(2)} (前半 {it.calmar_half_a.toFixed(2)} / 後半 {it.calmar_half_b.toFixed(2)})
                  </span>
                </CardHeader>

                <div className="mb-2 flex flex-wrap gap-1.5 font-mono text-[10px] text-slate-200">
                  <span className="rounded bg-sky-500/20 px-1.5 py-0.5 text-sky-200">
                    模式={cfg.model_alloc_mode}
                  </span>
                  <span className="rounded bg-slate-800 px-1.5 py-0.5">
                    lb={cfg.model_alloc_lookback}d / p={cfg.model_alloc_power} / 每{cfg.model_alloc_every}日 / eps={cfg.model_alloc_eps}
                  </span>
                  <span className="rounded bg-slate-800 px-1.5 py-0.5">
                    先驗={cfg.model_pool?.[0]?.prior_weight ?? 1}:1
                  </span>
                  <span className="rounded bg-slate-800 px-1.5 py-0.5">再平衡={cfg.rebalance_mode}</span>
                  <span className="rounded bg-amber-500/15 px-1.5 py-0.5 text-amber-200">
                    避險={cfg.idle_cash_mode === "cash" ? "純現金" : `${cfg.idle_cash_mode} [${(cfg.safe_haven_symbols ?? []).join("/")}${cfg.safe_haven_cash_symbol ? "+" + cfg.safe_haven_cash_symbol : ""}]`}
                  </span>
                </div>

                {rows.length > 0 && <SplitMetricsTable rows={rows} showWin />}

                {it.baseline && (
                  <div className="mb-2.5 rounded border border-white/10 bg-slate-950/50 px-2 py-1 font-mono text-[10px] text-slate-400">
                    同避險只用上漲模型對照：全 {it.baseline.full.annualized_return_pct.toFixed(1)}%/{it.baseline.full.max_drawdown_pct.toFixed(1)}% (Cal {it.baseline.full.calmar_ratio.toFixed(2)}) · 訓 {it.baseline.train.annualized_return_pct.toFixed(1)}% (Cal {it.baseline.train.calmar_ratio.toFixed(2)}) · 測 {it.baseline.test.annualized_return_pct.toFixed(1)}% (Cal {it.baseline.test.calmar_ratio.toFixed(2)})
                  </div>
                )}

                <div className="flex justify-end gap-2">
                  <Button size="sm" variant="secondary" onClick={() => onLoadStrategyToBacktest(makeTempStrategy(it))}>
                    <Play className="mr-1 h-3.5 w-3.5" />
                    帶入回測頁
                  </Button>
                  <Button
                    size="sm"
                    disabled={saveMut.isPending || savedRanks[it.rank]}
                    onClick={() => saveMut.mutate(it)}
                  >
                    <BookmarkPlus className="mr-1 h-3.5 w-3.5" />
                    {savedRanks[it.rank] ? "已存入策略庫" : "存入策略庫"}
                  </Button>
                </div>
              </Card>
            );
          })}
        </div>
      )}
    </div>
  );
}
