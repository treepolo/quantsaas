import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Compass, Database, FlaskConical, Play, RefreshCw, Trash2 } from "lucide-react";
import {
  formatUnderwaterDuration,
  resonanceApi,
  type ResonancePortfolioStrategy,
  type ResonanceRebalanceMode
} from "../../shared/services/resonance";
import { Button } from "../../shared/ui/Button";
import { Card, CardDescription, CardHeader, CardTitle } from "../../shared/ui/Card";

function fmtPct(v?: number, signed = true) {
  if (v === undefined || !Number.isFinite(v)) return "-";
  return `${signed && v > 0 ? "+" : ""}${v.toFixed(2)}%`;
}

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
  onLoadStrategyToBacktest,
  onStartMethodInBacktest
}: {
  onLoadStrategyToBacktest: (strategy: ResonancePortfolioStrategy) => void;
  onStartMethodInBacktest: (mode: ResonanceRebalanceMode) => void;
}) {
  const qc = useQueryClient();
  const [subTab, setSubTab] = useState<"library" | "method">("library");
  const [scopeFilter, setScopeFilter] = useState<"all" | "standard_4" | "custom">("all");

  const strategiesQuery = useQuery({
    queryKey: ["resonance-portfolio-strategies"],
    queryFn: () => resonanceApi.listPortfolioStrategies()
  });

  const deleteMut = useMutation({
    mutationFn: (id: number) => resonanceApi.deletePortfolioStrategy(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["resonance-portfolio-strategies"] })
  });

  const allStrategies = strategiesQuery.data?.items ?? [];
  const filtered = useMemo(() => {
    if (scopeFilter === "all") return allStrategies;
    return allStrategies.filter((s) => (s.benchmark_scope || "custom") === scopeFilter);
  }, [allStrategies, scopeFilter]);

  const std4Count = allStrategies.filter((s) => s.benchmark_scope === "standard_4").length;

  return (
    <div className="space-y-4">
      <Card>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <div className="flex items-center gap-2 text-sm font-semibold text-slate-100">
              <Compass className="h-4 w-4 text-sky-400" />
              跨標的策略部門（暫定統一基準：EWT ＋ QQQ ＋ SPY ＋ ^SOX）
            </div>
            <p className="mt-1 text-xs text-slate-400">
              將「調度方法（怎麼跨標的控風與再平衡）」與「策略成品（固定四市基準實測結果）」清楚分開；未來擴充黃金、美債等低相關商品時可直接對照。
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
            <div className="inline-flex rounded-lg border border-white/10 bg-slate-950/70 p-0.5 text-xs">
              {[
                { key: "all" as const, label: `全部策略 (${allStrategies.length})` },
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
            <Button size="sm" variant="secondary" onClick={() => strategiesQuery.refetch()}>
              <RefreshCw className="mr-1 h-3.5 w-3.5" />
              重新整理
            </Button>
          </div>

          {filtered.length === 0 ? (
            <Card>
              <div className="py-10 text-center text-sm text-slate-400">
                尚無符合條件的策略成品，請至「5. 策略回測」建構並存入。
              </div>
            </Card>
          ) : (
            <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
              {filtered.map((st) => {
                const isStd4 = st.benchmark_scope === "standard_4";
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
                            isStd4
                              ? "bg-sky-500/25 text-sky-200"
                              : "bg-slate-800 text-slate-400"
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

                    <div className="mb-2 text-[11px] text-slate-400">
                      調度方法：<strong className="text-slate-200">{st.dispatch_method || rebalanceLabels[st.rebalance_mode] || st.rebalance_mode}</strong>
                      {" ・ "}
                      {st.leg_count} 檔標的 ・ 費率 {((st.config?.rebalance_fee_rate ?? 0) * 100).toFixed(2)}%
                      {st.config?.model_alloc_mode === "inv_dnvol" && (st.config.model_pool?.length ?? 0) >= 2 && (
                        <span className="ml-1.5 inline-flex items-center rounded border border-sky-400/35 bg-sky-500/10 px-1.5 py-0.5 font-mono text-[10px] text-sky-200">
                          多模型反下行方差({st.config.model_alloc_lookback ?? 30}d, p={st.config.model_alloc_power ?? 2}):{" "}
                          {st.config.model_pool!.map((mp) => `${mp.label}×${mp.prior_weight ?? 1}`).join(" ↔ ")}
                        </span>
                      )}
                      {st.config?.idle_cash_mode && st.config.idle_cash_mode !== "cash" && (
                        <span className="ml-1.5 inline-flex items-center rounded border border-amber-400/30 bg-amber-500/10 px-1.5 py-0.5 font-mono text-[10px] text-amber-200">
                          閒置轉避險: {(st.config.safe_haven_symbols ?? []).join("/")}
                          {st.config.safe_haven_cash_symbol ? ` (+${st.config.safe_haven_cash_symbol}保底)` : ""} SMA
                          {st.config.safe_haven_trend_ma ?? 150} (
                          {st.config.idle_cash_mode === "safe_haven_top2_invvol"
                            ? `Top2反波/${st.config.safe_haven_mom_days ?? 63}d`
                            : st.config.idle_cash_mode === "safe_haven_top1"
                              ? `Top1/${st.config.safe_haven_mom_days ?? 63}d`
                              : "等權"}
                          )
                        </span>
                      )}
                    </div>
                    {st.notes && <CardDescription className="mb-2.5 text-[11px]">{st.notes}</CardDescription>}

                    {/* 成分摘要 */}
                    <div className="mb-2.5 flex flex-wrap gap-1.5">
                      {(st.config?.legs ?? []).map((leg, i) => (
                        <span
                          key={i}
                          className="rounded border border-white/10 bg-slate-950/70 px-2 py-0.5 font-mono text-[10px] text-slate-300"
                        >
                          {leg.symbol_label || leg.instrument_id} {leg.weight_pct}% ({leg.params?.long_leverage ?? 1}x)
                        </span>
                      ))}
                    </div>

                    {/* KPI 條（含最長水下期！） */}
                    <div className="mb-3 grid grid-cols-5 gap-2 rounded-lg border border-white/10 bg-slate-950/60 p-2 text-center text-xs">
                      <div>
                        <div className="text-[10px] text-slate-500">年化報酬</div>
                        <div className="font-mono font-semibold text-emerald-300">{fmtPct(st.annualized_return_pct)}</div>
                      </div>
                      <div>
                        <div className="text-[10px] text-slate-500">最大回撤</div>
                        <div className="font-mono font-semibold text-rose-300">{fmtPct(st.max_drawdown_pct, false)}</div>
                      </div>
                      <div>
                        <div className="text-[10px] text-slate-500">最長水下期</div>
                        <div className="font-mono text-[11px] font-semibold text-amber-300">
                          {formatUnderwaterDuration(
                            st.summary?.max_underwater_days,
                            st.summary?.max_underwater_bars,
                            st.summary?.max_underwater_ongoing
                          )}
                        </div>
                      </div>
                      <div>
                        <div className="text-[10px] text-slate-500">Calmar</div>
                        <div className="font-mono font-semibold text-teal-300">{(st.calmar_ratio ?? 0).toFixed(2)}</div>
                      </div>
                      <div>
                        <div className="text-[10px] text-slate-500">年度勝率</div>
                        <div className="font-mono font-semibold text-sky-300">
                          {st.summary?.yearly_win_rate_pct !== undefined
                            ? `${Math.min(100, st.summary.yearly_win_rate_pct).toFixed(0)}%`
                            : "-"}
                        </div>
                      </div>
                    </div>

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
