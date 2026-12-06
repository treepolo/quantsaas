import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Award,
  CheckCircle2,
  Compass,
  Flame,
  Layers,
  Play,
  Radar,
  RefreshCw,
  ShieldAlert,
  Trash2
} from "lucide-react";
import { FuturesBacktestPage } from "./FuturesBacktestPage";
import { ModelSpecChips } from "./PerformanceSplit";
import {
  resonanceApi,
  type ResonanceFuturesBacktestRequest,
  type ResonanceFuturesStrategy,
  type ResonanceSavedModel
} from "../../shared/services/resonance";
import { Button } from "../../shared/ui/Button";
import { Card, CardHeader, CardTitle } from "../../shared/ui/Card";

type FuturesTab = "terminal" | "ingredient" | "model_backtest" | "strategy" | "strategy_backtest";
type TargetFilter = "futures" | "stock" | "all";

function fmtPct(v: number, signed = true) {
  if (!Number.isFinite(v)) return "-";
  return `${signed && v > 0 ? "+" : ""}${v.toFixed(2)}%`;
}

export function FuturesHubPage() {
  const qc = useQueryClient();
  const [activeTab, setActiveTab] = useState<FuturesTab>("terminal");
  const [modelTargetFilter, setModelTargetFilter] = useState<TargetFilter>("futures");
  const [strategyTargetFilter, setStrategyTargetFilter] = useState<TargetFilter>("futures");
  const [pendingConfig, setPendingConfig] = useState<Partial<ResonanceFuturesBacktestRequest> | null>(null);
  const [pendingStrategyId, setPendingStrategyId] = useState<number | null>(null);

  const modelsQuery = useQuery({
    queryKey: ["resonance-models"],
    queryFn: () => resonanceApi.listModels()
  });

  const futuresStrategiesQuery = useQuery({
    queryKey: ["resonance-futures-strategies"],
    queryFn: () => resonanceApi.listFuturesStrategies()
  });

  const deleteFuturesStrategyMut = useMutation({
    mutationFn: (id: number) => resonanceApi.deleteFuturesStrategy(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["resonance-futures-strategies"] })
  });

  const refreshAllMut = useMutation({
    mutationFn: () => resonanceApi.refreshFuturesStrategies(),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["resonance-futures-strategies"] })
  });

  const allModels = modelsQuery.data?.items ?? [];
  const allFuturesStrategies = futuresStrategiesQuery.data?.items ?? [];

  const visibleModels = useMemo(() => {
    const roleKey = activeTab === "ingredient" ? "ingredient" : "terminal";
    return allModels.filter((m) => {
      const roles = m.roles && m.roles.length > 0 ? m.roles : ["terminal"];
      if (!roles.includes(roleKey)) return false;
      const t = m.asset_target || "stock";
      if (modelTargetFilter === "all") return true;
      return t === modelTargetFilter;
    });
  }, [allModels, activeTab, modelTargetFilter]);

  const roleCounts = useMemo(() => {
    const roleKey = activeTab === "ingredient" ? "ingredient" : "terminal";
    let f = 0;
    let s = 0;
    for (const m of allModels) {
      const roles = m.roles && m.roles.length > 0 ? m.roles : ["terminal"];
      if (!roles.includes(roleKey)) continue;
      if ((m.asset_target || "stock") === "futures") f++;
      else s++;
    }
    return { futures: f, stock: s, all: f + s };
  }, [allModels, activeTab]);

  const visibleStrategies = useMemo(() => {
    return allFuturesStrategies.filter((st) => {
      const t = st.asset_target || "futures";
      if (strategyTargetFilter === "all") return true;
      return t === strategyTargetFilter;
    });
  }, [allFuturesStrategies, strategyTargetFilter]);

  const sendModelToBacktest = (m: ResonanceSavedModel) => {
    setPendingStrategyId(null);
    setPendingConfig({
      contract_type: "TMF",
      exec_mode: "next_day_open",
      initial_capital: 1000000,
      model_mode: "single",
      model_id: m.id,
      start_time_ms: new Date("2005-01-01T00:00:00Z").getTime(),
      sizing: {
        vol_lookback: 20,
        target_vol_pct: 50,
        max_long_lev: 3.5,
        max_short_lev: 2.5,
        short_lev_scale: 0.75,
        pyramid_mult: 4,
        rebal_deadband: 0.15,
        dn_vol_brake_lb: 10,
        dn_vol_brake_pct: 45,
        min_conviction: 0.15
      }
    });
    setActiveTab("model_backtest");
  };

  const loadStrategyToBacktest = (st: ResonanceFuturesStrategy) => {
    setPendingStrategyId(st.id);
    setPendingConfig(st.config);
    setActiveTab("strategy_backtest");
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="flex items-center gap-2 text-lg font-bold text-slate-100">
            <Flame className="h-5 w-5 text-amber-400" />
            多指標共鳴波段（期貨）
          </h1>
          <p className="text-xs text-slate-400">
            採用相同多指標共鳴波段架構，針對台指期／0050 股期以日線（1d）、真實離散整數口數、日／夜盤分離與 Option B 盤中零追繳口徑進行研究與回測。
          </p>
        </div>
      </div>

      {/* 與股票區完全對稱的五大一級頁籤：模型區（1~3）｜策略區（4~5） */}
      <div className="flex flex-wrap items-center gap-2 border-b border-white/10 pb-2.5">
        <span className="rounded bg-amber-950/80 px-2 py-1 text-[10px] font-semibold tracking-wider text-amber-300">
          期貨模型區
        </span>
        <button
          type="button"
          onClick={() => setActiveTab("terminal")}
          className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
            activeTab === "terminal"
              ? "bg-amber-500/20 text-amber-200 ring-1 ring-amber-400/50"
              : "bg-slate-900/60 text-slate-400 hover:text-slate-200"
          }`}
        >
          <Award className="h-3.5 w-3.5" />
          1. 終端模型
        </button>
        <button
          type="button"
          onClick={() => setActiveTab("ingredient")}
          className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
            activeTab === "ingredient"
              ? "bg-amber-500/20 text-amber-200 ring-1 ring-amber-400/50"
              : "bg-slate-900/60 text-slate-400 hover:text-slate-200"
          }`}
        >
          <Layers className="h-3.5 w-3.5" />
          2. 策略原料模型
        </button>
        <button
          type="button"
          onClick={() => setActiveTab("model_backtest")}
          className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
            activeTab === "model_backtest"
              ? "bg-amber-500/20 text-amber-200 ring-1 ring-amber-400/50"
              : "bg-slate-900/60 text-slate-400 hover:text-slate-200"
          }`}
        >
          <Radar className="h-3.5 w-3.5" />
          3. 模型回測
        </button>

        <span className="mx-1 h-4 w-px bg-white/15" />

        <span className="rounded bg-sky-950/80 px-2 py-1 text-[10px] font-semibold tracking-wider text-sky-300">
          期貨策略區
        </span>
        <button
          type="button"
          onClick={() => setActiveTab("strategy")}
          className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
            activeTab === "strategy"
              ? "bg-sky-500/20 text-sky-200 ring-1 ring-sky-400/50"
              : "bg-slate-900/60 text-slate-400 hover:text-slate-200"
          }`}
        >
          <Compass className="h-3.5 w-3.5" />
          4. 期貨策略庫 ({allFuturesStrategies.length})
        </button>
        <button
          type="button"
          onClick={() => setActiveTab("strategy_backtest")}
          className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
            activeTab === "strategy_backtest"
              ? "bg-sky-500/20 text-sky-200 ring-1 ring-sky-400/50"
              : "bg-slate-900/60 text-slate-400 hover:text-slate-200"
          }`}
        >
          <Play className="h-3.5 w-3.5" />
          5. 策略回測
        </button>
      </div>

      {/* 1. 終端模型 / 2. 策略原料模型 */}
      {(activeTab === "terminal" || activeTab === "ingredient") && (
        <div className="space-y-4">
          <Card>
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div>
                <div className="flex items-center gap-2 text-sm font-semibold text-slate-100">
                  {activeTab === "terminal" ? (
                    <Award className="h-4 w-4 text-amber-400" />
                  ) : (
                    <Layers className="h-4 w-4 text-amber-400" />
                  )}
                  {activeTab === "terminal"
                    ? "期貨終端模型庫（單模型直接驅動浮動槓桿期貨）"
                    : "期貨策略原料模型庫（供多引擎期貨正交融合使用）"}
                </div>
                <p className="mt-1 text-xs text-slate-400">
                  預設顯示以「期貨」為目標演化產生的模型，亦可透過下方篩選器跨界檢視並測試股票／ETF 目標模型。
                </p>
              </div>
              <div className="flex flex-wrap items-center gap-1.5 text-xs">
                <span className="text-slate-400">來源目標篩選：</span>
                {(
                  [
                    { key: "futures", label: `期貨目標 (${roleCounts.futures})` },
                    { key: "stock", label: `股票／ETF 目標 (${roleCounts.stock})` },
                    { key: "all", label: `全部含跨界 (${roleCounts.all})` }
                  ] as const
                ).map((opt) => (
                  <button
                    key={opt.key}
                    type="button"
                    onClick={() => setModelTargetFilter(opt.key)}
                    className={`rounded-md px-2.5 py-1 transition ${
                      modelTargetFilter === opt.key
                        ? opt.key === "futures"
                          ? "bg-amber-500/20 text-amber-200 ring-1 ring-amber-400/50 font-medium"
                          : "bg-teal-500/20 text-teal-200 ring-1 ring-teal-400/50 font-medium"
                        : "bg-slate-900/70 text-slate-400 hover:text-slate-200"
                    }`}
                  >
                    {opt.label}
                  </button>
                ))}
              </div>
            </div>
          </Card>

          {visibleModels.length === 0 ? (
            <Card>
              <div className="py-10 text-center text-sm text-slate-400">目前篩選條件下尚無模型。</div>
            </Card>
          ) : (
            <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
              {visibleModels.map((m) => {
                const isFuturesTarget = (m.asset_target || "stock") === "futures";
                return (
                  <Card
                    key={m.id}
                    className={`border ${isFuturesTarget ? "border-amber-400/35 bg-amber-500/[0.03]" : "border-white/10"}`}
                  >
                    <CardHeader className="mb-2">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="rounded bg-slate-800 px-1.5 py-0.5 font-mono text-[10px] text-slate-300">
                          #{m.id}
                        </span>
                        <CardTitle className="text-sm">{m.name}</CardTitle>
                        <span
                          className={`rounded border px-1.5 py-0.5 text-[10px] font-medium ${
                            isFuturesTarget
                              ? "border-amber-400/40 bg-amber-500/15 text-amber-200"
                              : "border-sky-400/35 bg-sky-500/10 text-sky-200"
                          }`}
                        >
                          {isFuturesTarget ? "期貨目標" : "股票目標"}
                        </span>
                      </div>
                      <Button size="sm" icon={Play} onClick={() => sendModelToBacktest(m)}>
                        送入期貨模型回測
                      </Button>
                    </CardHeader>
                    <div className="space-y-2 text-xs text-slate-300">
                      {m.notes && <p className="text-slate-400">{m.notes}</p>}
                      <div className="grid grid-cols-3 gap-2 rounded-lg border border-white/10 bg-slate-950/60 p-2.5 font-mono">
                        <div>
                          <div className="text-[10px] text-slate-500">參考年化 / 總報</div>
                          <div className="text-teal-300 font-semibold">{fmtPct(m.total_return_pct)}</div>
                        </div>
                        <div>
                          <div className="text-[10px] text-slate-500">參考回撤</div>
                          <div className="text-rose-400 font-semibold">{fmtPct(m.max_drawdown_pct)}</div>
                        </div>
                        <div>
                          <div className="text-[10px] text-slate-500">Calmar</div>
                          <div className="text-amber-300 font-semibold">{m.calmar_ratio.toFixed(2)}</div>
                        </div>
                      </div>
                      <div className="flex flex-wrap gap-2 text-[11px] text-slate-400">
                        <span>均線 {m.params.fast_ma}/{m.params.mid_ma}/{m.params.slow_ma}</span>
                        <span>模式 {m.params.trade_mode}</span>
                        <span>{m.params.allow_short ? "多空雙向" : "純做多"}</span>
                        <span>出場 {m.params.long_exit_rule}</span>
                        {m.params.atr_stop_mult > 0 && <span>ATR 停損 {m.params.atr_stop_mult}x</span>}
                      </div>
                    </div>
                  </Card>
                );
              })}
            </div>
          )}
        </div>
      )}

      {/* 3. 期貨模型回測 */}
      {activeTab === "model_backtest" && (
        <FuturesBacktestPage
          savedModels={allModels}
          savedStrategies={allFuturesStrategies}
          mode="model"
          pendingConfig={pendingConfig}
          onClearPendingConfig={() => setPendingConfig(null)}
        />
      )}

      {/* 4. 期貨策略庫 */}
      {activeTab === "strategy" && (
        <div className="space-y-4">
          <Card>
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div>
                <div className="flex items-center gap-2 text-sm font-semibold text-slate-100">
                  <Compass className="h-4 w-4 text-sky-400" />
                  期貨策略庫（已驗證之多引擎／浮動槓桿期貨成品）
                </div>
                <p className="mt-1 text-xs text-slate-400">
                  所有期貨策略績效皆由伺服端以真實離散整數口數、期交所稅費滑價、換月價差與 Option B 盤中維持率實算保存。
                </p>
              </div>
              <div className="flex flex-wrap items-center gap-2 text-xs">
                <span className="text-slate-400">來源目標篩選：</span>
                {(
                  [
                    { key: "futures", label: `期貨策略 (${allFuturesStrategies.filter((s) => (s.asset_target || "futures") === "futures").length})` },
                    { key: "all", label: `全部 (${allFuturesStrategies.length})` }
                  ] as const
                ).map((opt) => (
                  <button
                    key={opt.key}
                    type="button"
                    onClick={() => setStrategyTargetFilter(opt.key)}
                    className={`rounded-md px-2.5 py-1 transition ${
                      strategyTargetFilter === opt.key
                        ? "bg-sky-500/20 text-sky-200 ring-1 ring-sky-400/50 font-medium"
                        : "bg-slate-900/70 text-slate-400 hover:text-slate-200"
                    }`}
                  >
                    {opt.label}
                  </button>
                ))}
                <Button
                  size="sm"
                  variant="secondary"
                  disabled={refreshAllMut.isPending}
                  onClick={() => refreshAllMut.mutate()}
                >
                  <RefreshCw className={`mr-1 h-3.5 w-3.5 ${refreshAllMut.isPending ? "animate-spin" : ""}`} />
                  {refreshAllMut.isPending ? "引擎重算中..." : "引擎重算全部三段績效"}
                </Button>
                <Button size="sm" variant="secondary" onClick={() => futuresStrategiesQuery.refetch()}>
                  <RefreshCw className="mr-1 h-3.5 w-3.5" />
                  重新整理
                </Button>
              </div>
            </div>
          </Card>

          {visibleStrategies.length === 0 ? (
            <Card>
              <div className="py-10 text-center text-sm text-slate-400">
                尚無保存的期貨策略，請至「5. 策略回測」執行並點選「存入期貨策略庫」。
              </div>
            </Card>
          ) : (
            <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
              {visibleStrategies.map((st) => {
                const passB = st.margin_call_days === 0 && st.min_maint_ratio >= 1.0;
                const cfg = st.config;
                const sz = cfg?.sizing;
                const mm = st.model_mode || cfg?.model_mode || "quad_futures";
                const subSpecs =
                  mm === "quad_futures"
                    ? [
                        { id: 23, prior: 1.2 },
                        { id: 24, prior: 1.0 },
                        { id: 25, prior: 0.8 },
                        { id: 26, prior: 0.7 }
                      ]
                    : mm === "tri_engine"
                      ? [
                          { id: 17, prior: 3.0 },
                          { id: 21, prior: 5.0 },
                          { id: 19, prior: 1.0 },
                          { id: 16, prior: 1.0 }
                        ]
                      : [{ id: cfg?.model_id ?? 23, prior: 1.0 }];

                const splits = st.summary?.splits;
                const isNight =
                  (st.exec_mode || cfg?.exec_mode) === "after_hours_open" && st.contract_type !== "NYF_0050";
                const splitRows = [
                  splits?.full
                    ? { key: "full", label: "全區間", hint: `${splits.full.start_date} ~ ${splits.full.end_date}`, data: splits.full }
                    : null,
                  splits?.train
                    ? {
                        key: "train",
                        label: "訓練集",
                        hint: isNight
                          ? `${splits.train.start_date} ~ ${splits.train.end_date} (<2005 日盤訓練，2017.5前無夜盤)`
                          : `${splits.train.start_date} ~ ${splits.train.end_date} (<2005)`,
                        data: splits.train
                      }
                    : null,
                  splits?.test
                    ? {
                        key: "test",
                        label: "測驗集",
                        hint: `${splits.test.start_date} ~ ${splits.test.end_date} (${isNight ? "夜盤全段" : "2005+含海嘯"})`,
                        data: splits.test
                      }
                    : null
                ].filter((x): x is NonNullable<typeof x> => x !== null);

                return (
                  <Card key={st.id} className="border border-sky-400/25">
                    <CardHeader className="mb-2">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <span className="rounded bg-slate-800 px-1.5 py-0.5 font-mono text-[10px] text-slate-300">
                          #{st.id}
                        </span>
                        <CardTitle className="text-sm">{st.name}</CardTitle>
                        <span className="rounded border border-amber-400/40 bg-amber-500/15 px-1.5 py-0.5 text-[10px] font-medium text-amber-200">
                          期貨策略
                        </span>
                        {passB ? (
                          <span className="inline-flex items-center gap-0.5 rounded bg-emerald-500/20 px-1.5 py-0.5 text-[10px] font-medium text-emerald-200">
                            <CheckCircle2 className="h-3 w-3" /> 零追繳
                          </span>
                        ) : (
                          <span className="inline-flex items-center gap-0.5 rounded bg-rose-500/20 px-1.5 py-0.5 text-[10px] font-medium text-rose-200">
                            <ShieldAlert className="h-3 w-3" /> 追繳 {st.margin_call_days} 天
                          </span>
                        )}
                      </div>
                      <button
                        type="button"
                        title="刪除此期貨策略"
                        className="rounded-lg border border-white/10 p-1.5 text-slate-400 hover:border-rose-400/50 hover:text-rose-300"
                        onClick={() => {
                          if (window.confirm(`確定刪除期貨策略「${st.name}」？`)) {
                            deleteFuturesStrategyMut.mutate(st.id);
                          }
                        }}
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </CardHeader>

                    {/* 結構化期貨策略規格（對齊股票策略卡顯示粒度） */}
                    <div className="mb-2.5 space-y-1.5 rounded-lg border border-white/10 bg-slate-950/60 px-2.5 py-2 text-[11px]">
                      <div className="flex flex-wrap items-center gap-1.5 font-mono text-[10px] text-slate-200">
                        <span className="rounded bg-slate-800 px-1.5 py-0.5 text-amber-200">
                          契約={st.contract_type}
                        </span>
                        <span className="rounded bg-slate-800 px-1.5 py-0.5 text-violet-200">
                          執行={st.exec_mode === "after_hours_open" ? "夜盤 15:00 開盤" : "隔日日盤 08:45 開盤"}
                        </span>
                        <span className="rounded bg-slate-800 px-1.5 py-0.5">
                          本金={Math.round((cfg?.initial_capital ?? 1000000) / 10000)}萬
                        </span>
                        <span className="rounded border border-sky-400/35 bg-sky-500/15 px-1.5 py-0.5 text-sky-200">
                          合成={mm} (lb=30d, {mm === "quad_futures" ? "p=2.5" : mm === "tri_engine" ? "p=3.5" : "單核"}
                          {(cfg?.mr_boost ?? 0) > 0 ? `, +${cfg?.use_mr3 ? "MR3" : "MR2"}×${cfg?.mr_boost}` : ""})
                        </span>
                        {sz && (
                          <>
                            <span className="rounded bg-slate-800 px-1.5 py-0.5 text-teal-200">
                              目標波動=TV{sz.target_vol_pct}% ({sz.vol_lookback}d)
                            </span>
                            <span className="rounded bg-slate-800 px-1.5 py-0.5 text-emerald-200">
                              上限=多{sz.max_long_lev}x / 空{sz.max_short_lev}x
                            </span>
                            <span className="rounded bg-slate-800 px-1.5 py-0.5">
                              浮盈加碼={sz.pyramid_mult} ・ 緩衝={sz.rebal_deadband}
                            </span>
                            <span className="rounded bg-slate-800 px-1.5 py-0.5">
                              下行煞車={sz.dn_vol_brake_pct}%({sz.dn_vol_brake_lb}d)
                            </span>
                          </>
                        )}
                      </div>

                      {/* 構成模型與完整參數指紋 */}
                      <div className="space-y-1.5 border-t border-white/5 pt-1.5">
                        {subSpecs.map((sub, idx) => {
                          const matched = allModels.find((m) => m.id === sub.id);
                          return (
                            <div key={`${sub.id}-${idx}`} className="space-y-1">
                              <div className="font-mono text-[10px] text-slate-300">
                                <span className="text-sky-300">模型#{idx + 1}</span>：
                                <strong className="text-slate-100">
                                  {matched ? `#${matched.id} ${matched.name}` : `#${sub.id}`}
                                </strong>
                                {subSpecs.length > 1 && (
                                  <span className="ml-1.5 text-amber-200">先驗×{sub.prior}</span>
                                )}
                              </div>
                              {matched && <ModelSpecChips params={matched.params} futuresSignalOnly />}
                            </div>
                          );
                        })}
                      </div>
                    </div>

                    {st.notes && <p className="mb-2 text-[11px] text-slate-400">{st.notes}</p>}

                    {/* 三段實算績效表（全區間／訓練集 <2005／測驗集 2005+） */}
                    {splitRows.length > 0 ? (
                      <div className="mb-2.5 overflow-x-auto rounded-lg border border-white/10 bg-slate-950/60 p-2">
                        <table className="w-full text-right font-mono text-[11px]">
                          <thead className="text-[10px] text-slate-500">
                            <tr>
                              <th className="py-0.5 pr-2 text-left font-sans">區間</th>
                              <th className="py-0.5 pr-2">年化</th>
                              <th className="py-0.5 pr-2">最大回撤</th>
                              <th className="py-0.5 pr-2">Calmar</th>
                              <th className="py-0.5 pr-2">最長水下</th>
                              <th className="py-0.5 pr-2">均/峰槓桿</th>
                              <th className="py-0.5 pr-2">最低維持率</th>
                              <th className="py-0.5 pr-2">年度勝率</th>
                              <th className="py-0.5">勝率 / 筆數</th>
                            </tr>
                          </thead>
                          <tbody>
                            {splitRows.map((row) => (
                              <tr key={row.key} className="border-t border-white/5 text-slate-200">
                                <td className="py-1 pr-2 text-left font-sans">
                                  <div className="font-medium text-slate-100">{row.label}</div>
                                  <div className="text-[9px] text-slate-500">{row.hint}</div>
                                </td>
                                <td className="py-1 pr-2 font-semibold text-emerald-300">
                                  {fmtPct(row.data.annualized_return_pct)}
                                </td>
                                <td className="py-1 pr-2 text-rose-300">{row.data.max_drawdown_pct.toFixed(2)}%</td>
                                <td className="py-1 pr-2 text-teal-300">{row.data.calmar_ratio.toFixed(2)}</td>
                                <td className="py-1 pr-2 text-amber-300">
                                  {row.data.max_underwater_months.toFixed(1)} 月
                                </td>
                                <td className="py-1 pr-2 text-sky-300">
                                  {row.data.avg_float_lev.toFixed(2)}x / {row.data.peak_float_lev.toFixed(2)}x
                                </td>
                                <td
                                  className={`py-1 pr-2 font-semibold ${
                                    row.data.margin_call_days === 0 && row.data.min_maint_ratio >= 1.0
                                      ? "text-emerald-300"
                                      : "text-rose-400"
                                  }`}
                                >
                                  {row.data.min_maint_ratio.toFixed(2)}x
                                </td>
                                <td className="py-1 pr-2 text-sky-200">{row.data.yearly_win_rate_pct.toFixed(0)}%</td>
                                <td className="py-1 text-slate-300">
                                  {row.data.win_rate_pct.toFixed(0)}% / {row.data.trade_count}
                                </td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      </div>
                    ) : (
                      <div className="mb-2.5 grid grid-cols-4 gap-2 rounded-lg border border-white/10 bg-slate-950/60 p-2.5 font-mono text-xs">
                        <div>
                          <div className="text-[10px] text-slate-500">年化報酬</div>
                          <div className="font-semibold text-teal-300">{fmtPct(st.annualized_return_pct)}</div>
                        </div>
                        <div>
                          <div className="text-[10px] text-slate-500">最大回撤</div>
                          <div className="font-semibold text-rose-400">{fmtPct(st.max_drawdown_pct)}</div>
                        </div>
                        <div>
                          <div className="text-[10px] text-slate-500">Calmar</div>
                          <div className="font-semibold text-amber-300">{st.calmar_ratio.toFixed(2)}</div>
                        </div>
                        <div>
                          <div className="text-[10px] text-slate-500">最低維持率</div>
                          <div className={`font-semibold ${passB ? "text-emerald-300" : "text-rose-400"}`}>
                            {st.min_maint_ratio.toFixed(2)}x
                          </div>
                        </div>
                      </div>
                    )}

                    <div className="flex justify-end">
                      <Button size="sm" icon={Play} onClick={() => loadStrategyToBacktest(st)}>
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

      {/* 5. 期貨策略回測 */}
      {activeTab === "strategy_backtest" && (
        <FuturesBacktestPage
          savedModels={allModels}
          savedStrategies={allFuturesStrategies}
          mode="strategy"
          pendingConfig={pendingConfig}
          pendingStrategyId={pendingStrategyId}
          onClearPendingConfig={() => {
            setPendingConfig(null);
            setPendingStrategyId(null);
          }}
        />
      )}
    </div>
  );
}
