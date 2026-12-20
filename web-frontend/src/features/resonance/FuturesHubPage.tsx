import { useEffect, useMemo, useState } from "react";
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
  Search,
  ShieldAlert,
  Trash2
} from "lucide-react";
import { FuturesBacktestPage } from "./FuturesBacktestPage";
import { FuturesSearchPanel } from "./FuturesSearchPanel";
import { ModelSpecChips } from "./PerformanceSplit";
import { ResonanceSearchPanel } from "./ResonanceSearchAndModels";
import { KeepAlivePane, useRouteTabScroll } from "../../shared/lib/keepAlive";
import { marketDataApi, type MarketChartSource } from "../../shared/services/marketData";
import {
  defaultResonanceParams,
  isTAIFEXContract,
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
  const [terminalSubTab, setTerminalSubTab] = useState<"library" | "search">("library");
  const [ingredientSubTab, setIngredientSubTab] = useState<"library" | "search">("library");
  const [strategySubTab, setStrategySubTab] = useState<"library" | "search">("library");
  useRouteTabScroll(
    "/futures-leverage",
    `${activeTab}:${
      activeTab === "terminal"
        ? terminalSubTab
        : activeTab === "ingredient"
          ? ingredientSubTab
          : activeTab === "strategy"
            ? strategySubTab
            : ""
    }`
  );
  const [selectedSourceKey, setSelectedSourceKey] = useState<string>("");
  const [modelSearchNotice, setModelSearchNotice] = useState<string | null>(null);
  const [modelTargetFilter, setModelTargetFilter] = useState<TargetFilter>("futures");
  const [strategyTargetFilter, setStrategyTargetFilter] = useState<TargetFilter>("futures");
  const [pendingConfig, setPendingConfig] = useState<Partial<ResonanceFuturesBacktestRequest> | null>(null);
  const [pendingStrategyId, setPendingStrategyId] = useState<number | null>(null);

  const chartSourcesQuery = useQuery({
    queryKey: ["market-chart-sources"],
    queryFn: () => marketDataApi.chartSources()
  });

  const dailySources = useMemo(
    () => (chartSourcesQuery.data?.items ?? []).filter((s) => (s.interval || "1d") === "1d"),
    [chartSourcesQuery.data?.items]
  );

  const sourceKeyOf = (s: MarketChartSource) => `${s.instrument.id}|${s.version_id || 0}`;

  useEffect(() => {
    if (dailySources.length === 0 || selectedSourceKey) return;
    const preferred =
      dailySources.find((s) => /TX_DAY/i.test(s.instrument.symbol) || /TX_DAY/i.test(s.instrument.id)) ??
      dailySources.find((s) => /\^TWII/i.test(s.instrument.symbol)) ??
      dailySources[0];
    if (preferred) setSelectedSourceKey(sourceKeyOf(preferred));
  }, [dailySources.length]);

  const selectedSource: MarketChartSource | null = useMemo(
    () => dailySources.find((s) => sourceKeyOf(s) === selectedSourceKey) ?? dailySources[0] ?? null,
    [dailySources, selectedSourceKey]
  );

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

  const modelsByRole = useMemo(() => {
    const build = (roleKey: "terminal" | "ingredient") => {
      let futures = 0;
      let stock = 0;
      const visible: ResonanceSavedModel[] = [];
      for (const m of allModels) {
        const roles = m.roles && m.roles.length > 0 ? m.roles : ["terminal"];
        if (!roles.includes(roleKey)) continue;
        const t = m.asset_target || "stock";
        if (t === "futures") futures++;
        else stock++;
        if (modelTargetFilter === "all" || t === modelTargetFilter) {
          visible.push(m);
        }
      }
      return { visible, counts: { futures, stock, all: futures + stock } };
    };
    return {
      terminal: build("terminal"),
      ingredient: build("ingredient")
    };
  }, [allModels, modelTargetFilter]);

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
      {(["terminal", "ingredient"] as const).map((roleKey) => {
        const subTab = roleKey === "terminal" ? terminalSubTab : ingredientSubTab;
        const setSubTab = roleKey === "terminal" ? setTerminalSubTab : setIngredientSubTab;
        const { visible: roleModels, counts } = modelsByRole[roleKey];
        return (
          <KeepAlivePane key={roleKey} active={activeTab === roleKey} className="space-y-4">
            <Card>
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div>
                  <div className="flex items-center gap-2 text-sm font-semibold text-slate-100">
                    {roleKey === "terminal" ? (
                      <Award className="h-4 w-4 text-amber-400" />
                    ) : (
                      <Layers className="h-4 w-4 text-amber-400" />
                    )}
                    {roleKey === "terminal"
                      ? "期貨終端模型庫"
                      : "期貨策略原料模型庫"}
                  </div>
                  <div className="mt-2 inline-flex rounded-lg border border-white/10 bg-slate-950/70 p-0.5 text-xs">
                    <button
                      type="button"
                      onClick={() => setSubTab("library")}
                      className={`inline-flex items-center gap-1.5 rounded-md px-3 py-1 font-medium transition ${
                        subTab === "library"
                          ? "bg-amber-500/20 text-amber-200"
                          : "text-slate-400 hover:text-slate-200"
                      }`}
                    >
                      <Layers className="h-3.5 w-3.5" />
                      模型庫 ({roleModels.length})
                    </button>
                    <button
                      type="button"
                      onClick={() => setSubTab("search")}
                      className={`inline-flex items-center gap-1.5 rounded-md px-3 py-1 font-medium transition ${
                        subTab === "search"
                          ? "bg-amber-500/20 text-amber-200"
                          : "text-slate-400 hover:text-slate-200"
                      }`}
                    >
                      <Search className="h-3.5 w-3.5" />
                      參數搜尋（期貨 &lt;2005 截斷）
                    </button>
                  </div>
                </div>
                {subTab === "library" ? (
                  <div className="flex flex-wrap items-center gap-1.5 text-xs">
                    <span className="text-slate-400">來源目標篩選：</span>
                    {(
                      [
                        { key: "futures", label: `期貨目標 (${counts.futures})` },
                        { key: "stock", label: `股票／ETF 目標 (${counts.stock})` },
                        { key: "all", label: `全部含跨界 (${counts.all})` }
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
                ) : (
                  <div className="flex items-center gap-2 text-xs">
                    <span className="text-slate-400">主搜尋標的：</span>
                    <select
                      className="h-8 rounded-lg border border-white/10 bg-slate-950/80 px-2.5 text-xs text-slate-100 outline-none focus:border-amber-400/60"
                      value={selectedSource ? sourceKeyOf(selectedSource) : ""}
                      onChange={(e) => setSelectedSourceKey(e.target.value)}
                    >
                      {dailySources.map((s) => (
                        <option key={sourceKeyOf(s)} value={sourceKeyOf(s)}>
                          {s.instrument.display_name || s.instrument.symbol} [{s.interval || "1d"}]
                        </option>
                      ))}
                    </select>
                  </div>
                )}
              </div>
            </Card>

            <KeepAlivePane active={subTab === "search"} className="space-y-3">
              {modelSearchNotice && (
                <div className="flex items-center justify-between rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs text-amber-200">
                  <span>{modelSearchNotice}</span>
                  <button type="button" className="text-amber-300 hover:underline" onClick={() => setModelSearchNotice(null)}>
                    關閉
                  </button>
                </div>
              )}
              <ResonanceSearchPanel
                selectedSource={selectedSource}
                availableSources={dailySources}
                baseParams={defaultResonanceParams}
                defaultAssetTarget="futures"
                defaultCutoffDate="2004-12-31"
                defaultRoles={[roleKey]}
                onInspectBacktest={() =>
                  setModelSearchNotice("請點右側「存入庫」將模型保存為期貨模型，即可於模型庫中「送入期貨模型回測」或至「3. 模型回測」選用。")
                }
              />
            </KeepAlivePane>

            <KeepAlivePane active={subTab === "library"}>
              {roleModels.length === 0 ? (
                <Card>
                  <div className="py-10 text-center text-sm text-slate-400">目前篩選條件下尚無模型。</div>
                </Card>
              ) : (
                <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
                  {roleModels.map((m) => {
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
            </KeepAlivePane>
          </KeepAlivePane>
        );
      })}

      {/* 3. 期貨模型回測 */}
      <KeepAlivePane active={activeTab === "model_backtest"}>
        <FuturesBacktestPage
          savedModels={allModels}
          savedStrategies={allFuturesStrategies}
          availableSources={dailySources}
          mode="model"
          pendingConfig={pendingConfig}
          onClearPendingConfig={() => setPendingConfig(null)}
        />
      </KeepAlivePane>

      {/* 4. 期貨策略庫 */}
      <KeepAlivePane active={activeTab === "strategy"} className="space-y-4">
        <div className="space-y-4">
          <Card>
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div>
                <div className="flex items-center gap-2 text-sm font-semibold text-slate-100">
                  <Compass className="h-4 w-4 text-sky-400" />
                  期貨策略庫
                </div>
                <div className="mt-2 inline-flex rounded-lg border border-white/10 bg-slate-950/70 p-0.5 text-xs">
                  <button
                    type="button"
                    onClick={() => setStrategySubTab("library")}
                    className={`inline-flex items-center gap-1.5 rounded-md px-3 py-1 font-medium transition ${
                      strategySubTab === "library"
                        ? "bg-sky-500/20 text-sky-200"
                        : "text-slate-400 hover:text-slate-200"
                    }`}
                  >
                    <Compass className="h-3.5 w-3.5" />
                    策略成品庫 ({visibleStrategies.length})
                  </button>
                  <button
                    type="button"
                    onClick={() => setStrategySubTab("search")}
                    className={`inline-flex items-center gap-1.5 rounded-md px-3 py-1 font-medium transition ${
                      strategySubTab === "search"
                        ? "bg-amber-500/20 text-amber-200"
                        : "text-slate-400 hover:text-slate-200"
                    }`}
                  >
                    <Search className="h-3.5 w-3.5" />
                    期貨策略搜尋（Option B ＋ 物理截斷）
                  </button>
                </div>
              </div>
              {strategySubTab === "library" && (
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
              )}
            </div>
          </Card>

          <KeepAlivePane active={strategySubTab === "search"}>
            <FuturesSearchPanel
              savedModels={allModels}
              availableSources={dailySources}
              onLoadConfigToBacktest={(cfg) => {
                setPendingStrategyId(null);
                setPendingConfig(cfg);
                setActiveTab("strategy_backtest");
              }}
            />
          </KeepAlivePane>
          <KeepAlivePane active={strategySubTab === "library"}>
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
                  mm === "tri_regime_v1"
                    ? [
                        { id: 34, prior: 1.0 },
                        { id: 35, prior: 1.0 },
                        { id: 36, prior: 1.0 }
                      ]
                    : mm === "quad_futures_v2"
                    ? [
                        { id: 27, prior: 1.2 },
                        { id: 28, prior: 1.2 },
                        { id: 29, prior: 1.0 },
                        { id: 30, prior: 1.0 }
                      ]
                    : mm === "quad_futures"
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
                  (st.exec_mode || cfg?.exec_mode) === "after_hours_open" && isTAIFEXContract(st.contract_type);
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
                          {mm === "tri_regime_v1" ? (
                            <>合成=三盤勢因果合成 (A多頭+B熊市+C震盪)</>
                          ) : (
                            <>
                              合成={mm} (lb=30d,{" "}
                              {mm === "quad_futures" || mm === "quad_futures_v2"
                                ? "p=2.5"
                                : mm === "tri_engine"
                                  ? "p=3.5"
                                  : "單核"}
                              {(cfg?.mr_boost ?? 0) > 0 ? `, +${cfg?.use_mr3 ? "MR3" : "MR2"}×${cfg?.mr_boost}` : ""})
                            </>
                          )}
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
                            {(sz.dd_gov_floor_pct ?? 0) > 0 && (
                              <span className="rounded bg-slate-800 px-1.5 py-0.5 text-rose-200">
                                回撤煞車={sz.dd_gov_floor_pct}%
                              </span>
                            )}
                            {(sz.intraday_trail_atr_mult ?? 0) > 0 && (
                              <span className="rounded bg-slate-800 px-1.5 py-0.5 text-orange-200">
                                盤中停損={sz.intraday_trail_atr_mult}ATR
                              </span>
                            )}
                            {sz.use_us_lead && (
                              <span className="rounded border border-sky-400/35 bg-sky-500/15 px-1.5 py-0.5 text-sky-200">
                                美股清晨領先(砍{sz.us_crash_cut_pct ?? 2}%/追+{Math.round((sz.us_lead_boost ?? 0) * 100)}%)
                              </span>
                            )}
                            {(sz.max_contracts ?? 0) > 0 && (
                              <span className="rounded bg-slate-800 px-1.5 py-0.5 text-amber-200">
                                口數上限={sz.max_contracts}口
                              </span>
                            )}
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
          </KeepAlivePane>
        </div>
      </KeepAlivePane>

      {/* 5. 期貨策略回測 */}
      <KeepAlivePane active={activeTab === "strategy_backtest"}>
        <FuturesBacktestPage
          savedModels={allModels}
          savedStrategies={allFuturesStrategies}
          availableSources={dailySources}
          mode="strategy"
          pendingConfig={pendingConfig}
          pendingStrategyId={pendingStrategyId}
          onClearPendingConfig={() => {
            setPendingConfig(null);
            setPendingStrategyId(null);
          }}
        />
      </KeepAlivePane>
    </div>
  );
}
