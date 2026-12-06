import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Compass, Database, FlaskConical, Play, RefreshCw, Search, Trash2 } from "lucide-react";
import {
  resonanceApi,
  type ResonancePortfolioStrategy,
  type ResonanceRebalanceMode
} from "../../shared/services/resonance";
import type { MarketChartSource } from "../../shared/services/marketData";
import { Button } from "../../shared/ui/Button";
import { Card, CardDescription, CardHeader, CardTitle } from "../../shared/ui/Card";
import {
  fmtPct,
  matchLibraryModel,
  ModelSpecChips,
  SPLIT_LABELS,
  SplitMetricsTable,
  type SplitRowData
} from "./PerformanceSplit";
import { StrategySearchPanel } from "./StrategySearchPanel";

const rebalanceLabels: Record<string, string> = {
  quarterly: "每季等權再平衡",
  monthly: "每月等權再平衡",
  yearly: "每年等權再平衡",
  inv_vol: "每月反波動率平價 (InvVol)",
  momentum: "每月風險調整動能輪動",
  none: "買入持有不再平衡"
};

const DISPATCH_METHODS: Array<{
  mode: ResonanceRebalanceMode;
  title: string;
  rule: string;
  bestFor: string;
  tradeoff: string;
}> = [
  {
    mode: "quarterly",
    title: "等權季再平衡（目前四市主力調度法）",
    rule: "每季初將四個標的權重拉回等權（25% × 4），高賣漲多標的、低補落後標的。",
    bestFor: "高進攻滿載型原料（如 S3 三核多空 3x、波動自適應 3x），讓各市場獨立擇時、組合層自然避震。",
    tradeoff: "換倉次數少、成本極低，能完整保留多市場分散避震效果；單一市場大漲時會適度獲利了結。"
  },
  {
    mode: "monthly",
    title: "等權月再平衡",
    rule: "每月初拉回等權，相較季平衡更頻繁收割跨市場波動差。",
    bestFor: "高波動多空原料，或未來加入黃金／美債等低相關資產時強化再平衡紅利。",
    tradeoff: "換倉頻率為季平衡的 3 倍，在強單邊趨勢中可能略早減碼最強標的。"
  },
  {
    mode: "inv_vol",
    title: "每月反波動率風險平價 (InvVol)",
    rule: "依近 60 日實現波動率倒數動態配權，高波動市場（如 ^SOX）配較低權重、低波動市場（如 SPY / 0050）配較高權重。",
    bestFor: "當組合混入不同波動層級資產（例如高波半導體＋低波公債／黃金）時，避免單一高波標的綁架整體回撤。",
    tradeoff: "在科技股大牛市時對 ^SOX / QQQ 的配置比重低於等權。"
  },
  {
    mode: "momentum",
    title: "每月風險調整動能傾斜輪動",
    rule: "每月底計算各標的 63 日／126 日風險調整動能（報酬 ÷ 波動），將較高權重傾斜至前兩名強勢市場。",
    bestFor: "純順勢且較少內建擇時的原料模型。",
    tradeoff: "與已內建強擇時的雙引擎／三核模型容易重疊追高殺低，歷史實測在極端熊市回撤常大於等權。"
  },
  {
    mode: "none",
    title: "初期等權・不再平衡（對照基準）",
    rule: "期初等權分配後全程不動，用於檢驗再平衡本身是否創造正超額報酬。",
    bestFor: "對照實驗基準。",
    tradeoff: "長期會漂移成單一最強標的獨大，喪失跨標的降回撤能力。"
  }
];

export function StrategyDepartmentPanel({
  availableSources,
  onLoadStrategyToBacktest,
  onStartMethodInBacktest
}: {
  availableSources: MarketChartSource[];
  onLoadStrategyToBacktest: (strategy: ResonancePortfolioStrategy) => void;
  onStartMethodInBacktest: (mode: ResonanceRebalanceMode) => void;
}) {
  const qc = useQueryClient();
  const [subTab, setSubTab] = useState<"library" | "search" | "method">("library");
  const [scopeFilter, setScopeFilter] = useState<"all" | "standard_4" | "custom">("all");
  const [targetFilter, setTargetFilter] = useState<"stock" | "futures" | "all">("stock");

  const strategiesQuery = useQuery({
    queryKey: ["resonance-portfolio-strategies"],
    queryFn: () => resonanceApi.listPortfolioStrategies()
  });
  const modelsQuery = useQuery({
    queryKey: ["resonance-models"],
    queryFn: () => resonanceApi.listModels()
  });

  const deleteMut = useMutation({
    mutationFn: (id: number) => resonanceApi.deletePortfolioStrategy(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["resonance-portfolio-strategies"] })
  });

  const refreshAllMut = useMutation({
    mutationFn: () => resonanceApi.refreshPortfolioStrategies(),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["resonance-portfolio-strategies"] })
  });

  const allStrategies = strategiesQuery.data?.items ?? [];
  const libraryModels = modelsQuery.data?.items ?? [];
  const filtered = useMemo(() => {
    return allStrategies.filter((s) => {
      const t = s.asset_target || "stock";
      if (targetFilter !== "all" && t !== targetFilter) return false;
      if (scopeFilter === "all") return true;
      return (s.benchmark_scope || "custom") === scopeFilter;
    });
  }, [allStrategies, scopeFilter, targetFilter]);

  const std4Count = allStrategies.filter((s) => s.benchmark_scope === "standard_4").length;

  return (
    <div className="space-y-4">
      <Card>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <div className="flex items-center gap-2 text-sm font-semibold text-slate-100">
              <Compass className="h-4 w-4 text-sky-400" />
              跨標的策略部門（統一基準：EWT ＋ QQQ ＋ SPY ＋ ^SOX）
            </div>
            <p className="mt-1 text-xs text-slate-400">
              策略成品卡與模型卡採用完全相同的三段績效表（全區間／訓練集 &lt;2016／測驗集 2016~今），數值一律由伺服端正式引擎實算並直接對應模型庫規格。
            </p>
          </div>
          <div className="inline-flex rounded-xl border border-white/10 bg-slate-950/75 p-1">
            <button
              type="button"
              onClick={() => setSubTab("library")}
              className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
                subTab === "library"
                  ? "bg-sky-500/20 text-sky-200 border border-sky-400/40"
                  : "text-slate-400 hover:text-slate-200"
              }`}
            >
              <Database className="h-3.5 w-3.5" />
              策略成品庫 ({allStrategies.length})
            </button>
            <button
              type="button"
              onClick={() => setSubTab("search")}
              className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
                subTab === "search"
                  ? "bg-sky-500/20 text-sky-200 border border-sky-400/40"
                  : "text-slate-400 hover:text-slate-200"
              }`}
            >
              <Search className="h-3.5 w-3.5" />
              策略參數搜尋
            </button>
            <button
              type="button"
              onClick={() => setSubTab("method")}
              className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
                subTab === "method"
                  ? "bg-sky-500/20 text-sky-200 border border-sky-400/40"
                  : "text-slate-400 hover:text-slate-200"
              }`}
            >
              <FlaskConical className="h-3.5 w-3.5" />
              策略調度方法 ({DISPATCH_METHODS.length})
            </button>
          </div>
        </div>
      </Card>

      {subTab === "search" && (
        <StrategySearchPanel
          availableSources={availableSources}
          onLoadStrategyToBacktest={onLoadStrategyToBacktest}
        />
      )}

      {subTab === "method" && (
        <div className="grid grid-cols-1 gap-4 lg:grid-cols-2">
          {DISPATCH_METHODS.map((dm) => (
            <Card key={dm.mode} className="border border-white/10">
              <CardHeader className="mb-2">
                <CardTitle className="text-sm text-sky-200">{dm.title}</CardTitle>
                <Button size="sm" onClick={() => onStartMethodInBacktest(dm.mode)}>
                  <Play className="mr-1 h-3.5 w-3.5" />
                  用標準四市開跑
                </Button>
              </CardHeader>
              <div className="space-y-1.5 text-xs text-slate-300">
                <div>
                  <span className="text-slate-500">調度規則：</span>
                  {dm.rule}
                </div>
                <div>
                  <span className="text-slate-500">適用原料：</span>
                  <span className="text-emerald-200/90">{dm.bestFor}</span>
                </div>
                <div>
                  <span className="text-slate-500">權衡與風險：</span>
                  <span className="text-amber-200/90">{dm.tradeoff}</span>
                </div>
              </div>
            </Card>
          ))}
        </div>
      )}

      {subTab === "library" && (
        <div className="space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-2">
              <div className="inline-flex rounded-lg border border-white/10 bg-slate-950/70 p-0.5 text-xs">
                {[
                  { key: "stock" as const, label: "股票／ETF 策略" },
                  { key: "futures" as const, label: "期貨策略" },
                  { key: "all" as const, label: "全部" }
                ].map((opt) => (
                  <button
                    key={opt.key}
                    type="button"
                    onClick={() => setTargetFilter(opt.key)}
                    className={`rounded-md px-2.5 py-1 transition ${
                      targetFilter === opt.key ? "bg-teal-500/20 text-teal-200 font-medium" : "text-slate-400 hover:text-slate-200"
                    }`}
                  >
                    {opt.label}
                  </button>
                ))}
              </div>
              <div className="inline-flex rounded-lg border border-white/10 bg-slate-950/70 p-0.5 text-xs">
                {[
                  { key: "all" as const, label: `全部範圍 (${allStrategies.length})` },
                  { key: "standard_4" as const, label: `標準四市基準 (${std4Count})` },
                  { key: "custom" as const, label: `歷史／其他成分 (${allStrategies.length - std4Count})` }
                ].map((opt) => (
                  <button
                    key={opt.key}
                    type="button"
                    onClick={() => setScopeFilter(opt.key)}
                    className={`rounded-md px-2.5 py-1 transition ${
                      scopeFilter === opt.key ? "bg-sky-500/20 text-sky-200 font-medium" : "text-slate-400 hover:text-slate-200"
                    }`}
                  >
                    {opt.label}
                  </button>
                ))}
              </div>
            </div>
            <div className="flex items-center gap-2">
              <Button
                size="sm"
                variant="secondary"
                disabled={refreshAllMut.isPending}
                onClick={() => refreshAllMut.mutate()}
              >
                <RefreshCw className={`mr-1 h-3.5 w-3.5 ${refreshAllMut.isPending ? "animate-spin" : ""}`} />
                {refreshAllMut.isPending ? "引擎重算中..." : "引擎重算全部三段績效"}
              </Button>
              <Button size="sm" variant="secondary" onClick={() => strategiesQuery.refetch()}>
                <RefreshCw className="mr-1 h-3.5 w-3.5" />
                重新整理
              </Button>
            </div>
          </div>

          {filtered.length === 0 ? (
            <Card>
              <div className="py-10 text-center text-sm text-slate-400">
                尚無符合條件的策略成品，請至「策略參數搜尋」或「5. 策略回測」建構並存入。
              </div>
            </Card>
          ) : (
            <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
              {filtered.map((st) => {
                const isStd4 = st.benchmark_scope === "standard_4";
                const cfg = st.config;
                const isSleeve = cfg?.model_alloc_mode === "multi_sleeve" && (cfg.sleeves?.length ?? 0) >= 2;
                const isMulti =
                  (cfg?.model_alloc_mode === "inv_dnvol" ||
                    cfg?.model_alloc_mode === "active_dnvol" ||
                    cfg?.model_alloc_mode === "global_inv_dnvol" ||
                    cfg?.model_alloc_mode === "norm_global_inv_dnvol" ||
                    cfg?.model_alloc_mode === "active_global_inv_dnvol" ||
                    cfg?.model_alloc_mode === "sortino_global") &&
                  (cfg.model_pool?.length ?? 0) >= 2;
                const primaryLegParams = cfg?.legs?.[0]?.params;
                const matchedSingle = !isMulti ? matchLibraryModel(primaryLegParams, libraryModels) : undefined;
                const splits = st.summary?.splits;
                const splitRows: SplitRowData[] = splits
                  ? (["full", "train", "test"] as const).map((k) => {
                      const p = splits[k];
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
                        yearlyWin: p.yearly_win_rate_pct,
                        refText: `${fmtPct(p.buy_hold_annualized_pct)} / ${fmtPct(p.lev_buy_hold_annualized_pct)}`
                      };
                    })
                  : [];

                return (
                  <Card
                    key={st.id}
                    className={`border ${isStd4 ? "border-sky-400/45 bg-sky-500/5" : "border-white/10"}`}
                  >
                    <CardHeader className="mb-2">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <CardTitle className="text-sm">{st.name}</CardTitle>
                        <span
                          className={`rounded px-1.5 py-0.5 text-[10px] font-medium ${
                            isStd4 ? "bg-sky-500/25 text-sky-200" : "bg-slate-800 text-slate-400"
                          }`}
                        >
                          {isStd4 ? "標準四市基準" : "歷史／自訂成分"}
                        </span>
                      </div>
                      <button
                        type="button"
                        onClick={() => {
                          if (window.confirm(`確定刪除策略「${st.name}」嗎？`)) {
                            deleteMut.mutate(st.id);
                          }
                        }}
                        className="rounded p-1 text-slate-500 hover:bg-rose-500/15 hover:text-rose-300"
                        title="刪除策略"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </CardHeader>

                    {/* 結構化策略規格（全部從 st.config 與模型庫自動讀取，不依賴手寫文字） */}
                    <div className="mb-2.5 space-y-1.5 rounded-lg border border-white/10 bg-slate-950/60 px-2.5 py-2 text-[11px]">
                      <div className="flex flex-wrap items-center gap-1.5 font-mono text-[10px] text-slate-200">
                        <span className="rounded bg-slate-800 px-1.5 py-0.5 text-sky-200">
                          再平衡={rebalanceLabels[st.rebalance_mode] || st.rebalance_mode}
                        </span>
                        <span className="rounded bg-slate-800 px-1.5 py-0.5">
                          費率={((cfg?.rebalance_fee_rate ?? 0) * 100).toFixed(2)}%
                        </span>
                        {isSleeve ? (
                          <span className="rounded border border-emerald-400/40 bg-emerald-500/15 px-1.5 py-0.5 text-emerald-200">
                            跨資產分層子組合 ({cfg.sleeves!.length} 層
                            {cfg.portfolio_target_vol_pct
                              ? ` · 頂層10d下行縮放 ${cfg.portfolio_target_vol_pct}%/${cfg.portfolio_max_lev ?? 1.35}x`
                              : ""}
                            )
                          </span>
                        ) : isMulti ? (
                          <span className="rounded border border-sky-400/35 bg-sky-500/15 px-1.5 py-0.5 text-sky-200">
                            切換={cfg.model_alloc_mode} (lb={cfg.model_alloc_lookback ?? 30}d, p={cfg.model_alloc_power ?? 2}, 每
                            {cfg.model_alloc_every ?? 5}日, eps={cfg.model_alloc_eps ?? 0.08}
                            {cfg.model_alloc_max_slot_w ? `, maxW=${cfg.model_alloc_max_slot_w}` : ""}
                            {cfg.portfolio_target_vol_pct
                              ? `, 組合TV=${cfg.portfolio_target_vol_pct}%/${cfg.portfolio_max_lev ?? 1.35}x`
                              : ""}
                            )
                          </span>
                        ) : (
                          <span className="rounded bg-slate-800 px-1.5 py-0.5 text-slate-300">切換=單一模型</span>
                        )}
                        {cfg?.idle_cash_mode && cfg.idle_cash_mode !== "cash" ? (
                          <span className="rounded border border-amber-400/30 bg-amber-500/10 px-1.5 py-0.5 text-amber-200">
                            避險={cfg.idle_cash_mode} [{(cfg.safe_haven_symbols ?? []).join("/")}
                            {cfg.safe_haven_cash_symbol ? `+${cfg.safe_haven_cash_symbol}` : ""}] SMA
                            {(cfg.safe_haven_trend_ma ?? 150) < 0 ? "無" : cfg.safe_haven_trend_ma ?? 150}/
                            {cfg.safe_haven_mom_days ?? 63}d
                          </span>
                        ) : (
                          <span className="rounded bg-slate-800 px-1.5 py-0.5 text-slate-400">避險=純現金(0%)</span>
                        )}
                      </div>

                      {/* 使用的模型庫模型與參數指紋 */}
                      <div className="space-y-1 border-t border-white/5 pt-1.5">
                        {isSleeve ? (
                          cfg.sleeves!.map((sl, idx) => (
                            <div key={idx} className="font-mono text-[10px] text-slate-300">
                              <span className="text-emerald-300">分層#{idx + 1} ({sl.weight_pct.toFixed(0)}%)</span>：
                              <strong className="text-slate-100">{sl.label}</strong>
                              {sl.single_leg ? (
                                <span className="ml-1.5 text-slate-400">
                                  [{sl.single_leg.symbol_label} {sl.single_leg.params.long_leverage}x · {sl.single_leg.params.trade_mode}]
                                </span>
                              ) : sl.config?.model_pool ? (
                                <span className="ml-1.5 text-slate-400">
                                  [{sl.config.model_alloc_mode} · {sl.config.model_pool.map((m) => m.label).join(" / ")}]
                                </span>
                              ) : null}
                            </div>
                          ))
                        ) : isMulti ? (
                          cfg.model_pool!.map((mp, idx) => {
                            const matched = matchLibraryModel(mp.params, libraryModels);
                            return (
                              <div key={idx} className="space-y-1">
                                <div className="font-mono text-[10px] text-slate-300">
                                  <span className="text-sky-300">模型#{idx + 1}</span>：
                                  <strong className="text-slate-100">
                                    {matched ? `#${matched.id} ${matched.name}` : mp.label}
                                  </strong>
                                  <span className="ml-1.5 text-amber-200">先驗×{mp.prior_weight ?? 1}</span>
                                  {!matched && (
                                    <span className="ml-1.5 rounded bg-rose-500/20 px-1 text-[9px] text-rose-200">
                                      模型庫未匹配
                                    </span>
                                  )}
                                </div>
                                <ModelSpecChips params={mp.params} />
                              </div>
                            );
                          })
                        ) : primaryLegParams ? (
                          <div className="space-y-1">
                            <div className="font-mono text-[10px] text-slate-300">
                              <span className="text-teal-300">使用模型</span>：
                              <strong className="text-slate-100">
                                {matchedSingle ? `#${matchedSingle.id} ${matchedSingle.name}` : "自訂參數（模型庫未匹配）"}
                              </strong>
                            </div>
                            <ModelSpecChips params={primaryLegParams} />
                          </div>
                        ) : null}
                      </div>

                      {/* 成分標的 */}
                      <div className="flex flex-wrap gap-1 border-t border-white/5 pt-1.5">
                        {(cfg?.legs ?? []).map((leg, i) => (
                          <span
                            key={i}
                            className="rounded border border-white/10 bg-slate-900/70 px-1.5 py-0.5 font-mono text-[10px] text-slate-300"
                          >
                            {leg.symbol_label || leg.instrument_id} {leg.weight_pct}%
                          </span>
                        ))}
                      </div>
                    </div>

                    {st.notes && <CardDescription className="mb-2 text-[11px]">{st.notes}</CardDescription>}

                    {/* 三段績效（全區間／訓練集／測驗集）：與模型卡完全一致的欄位與版面 */}
                    {splitRows.length > 0 ? (
                      <SplitMetricsTable rows={splitRows} showWin showRef />
                    ) : (
                      <div className="mb-2.5 rounded-lg border border-amber-500/25 bg-amber-500/5 px-2.5 py-2 text-[11px] text-amber-200">
                        此舊策略尚未計算訓練集／測驗集分段績效（全區間年化 {fmtPct(st.annualized_return_pct)} / 回撤{" "}
                        {fmtPct(st.max_drawdown_pct, false)} / Calmar {(st.calmar_ratio ?? 0).toFixed(2)}）。請點上方「引擎重算全部三段績效」。
                      </div>
                    )}

                    <div className="flex justify-end">
                      <Button size="sm" onClick={() => onLoadStrategyToBacktest(st)}>
                        <Play className="mr-1 h-3.5 w-3.5" />
                        載入至策略回測頁
                      </Button>
                    </div>
                  </Card>
                );
              })}
            </div>
          )}
        </div>
      )}
    </div>
  );
}
