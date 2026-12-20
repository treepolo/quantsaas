import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  BookmarkPlus,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  Play,
  RefreshCw,
  Search,
  SlidersHorizontal,
  Square,
  Trash2,
  XCircle
} from "lucide-react";
import {
  resonanceApi,
  STANDARD_4_BENCHMARKS,
  type FloatRange,
  type IntRange,
  type ResonancePortfolioConfig,
  type ResonancePortfolioLegSpec,
  type ResonancePortfolioStrategy,
  type ResonanceStrategySearchItem,
  type ResonanceStrategySearchJob,
  type ResonanceStrategySearchRequest,
  type ResonanceTraceMode,
  type SearchVerifyResult
} from "../../shared/services/resonance";
import type { MarketChartSource } from "../../shared/services/marketData";
import { Button } from "../../shared/ui/Button";
import { Card, CardDescription, CardHeader, CardTitle } from "../../shared/ui/Card";
import { SPLIT_LABELS, SplitMetricsTable, type SplitRowData } from "./PerformanceSplit";
import {
  CandidateAuditDetails,
  SearchAllObservationsPlot,
  SearchAuditBanner,
  SearchFormulaAndRejectPanel,
  SearchGridCoveragePanel,
  SearchTraceConsole
} from "./SearchTransparencyWidgets";

const inputClass =
  "h-9 w-full rounded-lg border border-white/10 bg-slate-950/80 px-2.5 text-xs text-slate-100 outline-none focus:border-sky-400/60";
const smallInputClass =
  "h-7 w-full rounded border border-white/10 bg-slate-900/90 px-2 text-xs text-slate-100 outline-none focus:border-sky-400/60";

type AxisMode = "evolve" | "fixed" | "disabled";

type StrategyAxisConfig = {
  mode: AxisMode;
  min: number;
  max: number;
  step: number;
  fixed: number;
};

const DEFAULT_AXES: Record<string, StrategyAxisConfig> = {
  lookback: { mode: "evolve", min: 20, max: 120, step: 10, fixed: 60 },
  power: { mode: "evolve", min: 0.5, max: 3.0, step: 0.25, fixed: 1.5 },
  eps: { mode: "evolve", min: 0.0, max: 0.25, step: 0.05, fixed: 0.05 },
  prior_ratio: { mode: "evolve", min: 1.0, max: 4.0, step: 0.5, fixed: 1.5 },
  max_slot_w: { mode: "evolve", min: 0.5, max: 1.0, step: 0.1, fixed: 0.8 }
};

const AXIS_LABELS: Record<string, string> = {
  lookback: "動態切換回看天數 (lookback)",
  power: "反下行方差次方 (power)",
  eps: "切換配比下限 eps",
  prior_ratio: "先驗權重比 (上漲/熊市)",
  max_slot_w: "單一槽位最大權重 (max_slot_w)"
};

const ALL_ALLOC_MODES = [
  { key: "inv_dnvol", label: "反下行切換 (inv_dnvol)" },
  { key: "active_dnvol", label: "活躍優先切換 (active_dnvol)" },
  { key: "global_inv_dnvol", label: "全域反下行 (global_inv_dnvol)" },
  { key: "norm_global_inv_dnvol", label: "正規化全域 (norm_global)" },
  { key: "active_global_inv_dnvol", label: "活躍全域 (active_global)" },
  { key: "sortino_global", label: "索提諾切換 (sortino_global)" }
];

const ALL_REBAL_MODES = [
  { key: "none", label: "不再平衡" },
  { key: "monthly", label: "每月再平衡" },
  { key: "quarterly", label: "每季再平衡" },
  { key: "yearly", label: "每年再平衡" },
  { key: "momentum", label: "動能再平衡" },
  { key: "inv_vol", label: "反波動再平衡" }
];

const ALL_IDLE_MODES = [
  { key: "cash", label: "純保留現金" },
  { key: "safe_haven_top1", label: "避險最強 Top1" },
  { key: "safe_haven_ew", label: "避險等權分散" },
  { key: "safe_haven_top2_invvol", label: "避險前二反波動" }
];

function parseNumList(raw: string, integer: boolean): number[] {
  return raw
    .split(/[,\s]+/)
    .map((s) => Number(s.trim()))
    .filter((n) => Number.isFinite(n))
    .map((n) => (integer ? Math.round(n) : n));
}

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
    benchmark_scope: item.config.legs.length === 4 ? "standard_4" : "custom"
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

  const dailySources = useMemo(
    () => availableSources.filter((s) => (s.interval || "1d") === "1d"),
    [availableSources]
  );
  const sourceKey = (s: MarketChartSource) => `${s.instrument.id}|${s.version_id || 0}`;

  const [taskName, setTaskName] = useState("");
  const [upsideIds, setUpsideIds] = useState<number[]>([]);
  const [bearIds, setBearIds] = useState<number[]>([]);
  const [selectedLegKeys, setSelectedLegKeys] = useState<string[]>([]);
  const [havenText, setHavenText] = useState("GLD, TLT, UUP, DBC");
  const [havenCash, setHavenCash] = useState("SHY");
  const [cutoffDate, setCutoffDate] = useState("2015-12-31");
  const [trials, setTrials] = useState(2000);
  const [seed, setSeed] = useState(20260401);
  const [maxDDLimitPct, setMaxDDLimitPct] = useState(35);
  const [traceMode, setTraceMode] = useState<ResonanceTraceMode>("summary");

  // White-box axis controls
  const [showWhiteBox, setShowWhiteBox] = useState(false);
  const [axes, setAxes] = useState<Record<string, StrategyAxisConfig>>({ ...DEFAULT_AXES });
  const [allocModes, setAllocModes] = useState<string[]>(["inv_dnvol", "active_dnvol", "global_inv_dnvol"]);
  const [rebalModes, setRebalModes] = useState<string[]>(["none", "monthly", "quarterly"]);
  const [idleModes, setIdleModes] = useState<string[]>(["cash", "safe_haven_top1", "safe_haven_ew"]);
  const [everyChoicesText, setEveryChoicesText] = useState("1, 2, 3, 5, 10");
  const [trendMaChoicesText, setTrendMaChoicesText] = useState("0, 50, 100, 150, 200");
  const [momDaysChoicesText, setMomDaysChoicesText] = useState("20, 40, 60, 120");

  // Task selection & verification
  const [selectedJobId, setSelectedJobId] = useState<string | null>(null);
  const [savedRanks, setSavedRanks] = useState<Record<number, boolean>>({});
  const [expandedRank, setExpandedRank] = useState<number | null>(null);
  const [verifyResults, setVerifyResults] = useState<Record<number, SearchVerifyResult>>({});
  const [verifyingRank, setVerifyingRank] = useState<number | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  // Pre-select default legs matching STANDARD_4_BENCHMARKS once dailySources load
  useEffect(() => {
    if (dailySources.length === 0 || selectedLegKeys.length > 0) return;
    const defKeys: string[] = [];
    for (const bm of STANDARD_4_BENCHMARKS) {
      const src = dailySources.find((s) => bm.match(s.instrument.symbol, s.instrument.id));
      if (src) defKeys.push(sourceKey(src));
    }
    if (defKeys.length > 0) setSelectedLegKeys(defKeys);
  }, [dailySources.length]);

  // Default pre-select W6 / W1 / U1 / bull_alpha as upside and B2 / bear_sniper as bear once models load
  useEffect(() => {
    if (models.length === 0) return;
    if (upsideIds.length === 0) {
      const defUp = models
        .filter((m) =>
          ["dual_engine_max_wave", "dual_engine_fast", "dual_engine_or", "bull_alpha"].includes(m.params.trade_mode)
        )
        .map((m) => m.id);
      if (defUp.length > 0) setUpsideIds(defUp);
    }
    if (bearIds.length === 0) {
      const defBear = models
        .filter((m) => ["bear_swing", "bear_sniper"].includes(m.params.trade_mode))
        .map((m) => m.id);
      if (defBear.length > 0) setBearIds(defBear);
    }
  }, [models.length]);

  useEffect(() => {
    setSavedRanks({});
    setExpandedRank(null);
    setVerifyResults({});
    setVerifyingRank(null);
  }, [selectedJobId]);

  const tasksQuery = useQuery({
    queryKey: ["resonance-strategy-search-tasks"],
    queryFn: () => resonanceApi.listStrategySearchTasks(30),
    refetchInterval: (q) => {
      const items = q.state.data?.items ?? [];
      return items.some((j) => j.status === "running") ? 900 : false;
    }
  });
  const jobs = tasksQuery.data?.items ?? [];

  useEffect(() => {
    if (!selectedJobId && jobs.length > 0) {
      setSelectedJobId(jobs[0].id);
    }
  }, [selectedJobId, jobs]);

  const jobDetailQuery = useQuery({
    queryKey: ["resonance-strategy-search-task", selectedJobId],
    queryFn: () => resonanceApi.getStrategySearch(selectedJobId!),
    enabled: selectedJobId !== null,
    refetchInterval: (q) => (q.state.data?.status === "running" ? 900 : false)
  });

  const activeJob: ResonanceStrategySearchJob | null = useMemo(
    () => jobDetailQuery.data ?? jobs.find((j) => j.id === selectedJobId) ?? null,
    [jobDetailQuery.data, jobs, selectedJobId]
  );

  const selectedLegs = useMemo<ResonancePortfolioLegSpec[]>(() => {
    const fallbackParams = models[0]?.params;
    if (!fallbackParams) return [];
    const chosen = dailySources.filter((s) => selectedLegKeys.includes(sourceKey(s)));
    const w = chosen.length > 0 ? Number((100 / chosen.length).toFixed(2)) : 0;
    return chosen.map((src) => ({
      instrument_id: src.instrument.id,
      version_id: src.version_id || 0,
      symbol_label: src.instrument.display_name || src.instrument.symbol,
      interval: "1d",
      weight_pct: w,
      params: fallbackParams
    }));
  }, [dailySources, selectedLegKeys, models]);

  const startMut = useMutation({
    mutationFn: () => {
      const parsedCutoffMs = cutoffDate ? Date.parse(`${cutoffDate}T23:59:59Z`) || 0 : 0;
      const fixedAxes: Record<string, number> = {};
      const disabledAxes: Record<string, boolean> = {};
      for (const [k, ax] of Object.entries(axes)) {
        if (ax.mode === "fixed") fixedAxes[k] = ax.fixed;
        if (ax.mode === "disabled") disabledAxes[k] = true;
      }
      const makeIntRange = (k: string): IntRange => ({
        min: Math.round(axes[k].min),
        max: Math.round(axes[k].max),
        step: Math.max(1, Math.round(axes[k].step))
      });
      const makeFloatRange = (k: string): FloatRange => ({
        min: axes[k].min,
        max: axes[k].max,
        step: Math.max(0.01, axes[k].step),
        allow_zero: axes[k].min <= 0
      });
      const req: ResonanceStrategySearchRequest = {
        name:
          taskName.trim() ||
          `策略搜尋 (${selectedLegs.length}標的・${upsideIds.length}多×${bearIds.length}空・<=${cutoffDate})`,
        legs: selectedLegs,
        upside_model_ids: upsideIds,
        bear_model_ids: bearIds,
        haven_symbols: havenText
          .split(/[,\s]+/)
          .map((s) => s.trim())
          .filter(Boolean),
        haven_cash: havenCash.trim(),
        rebalance_fee_pct: 0.07,
        trials,
        seed: seed > 0 ? seed : undefined,
        top_n: 12,
        train_cutoff_ms: parsedCutoffMs > 0 ? parsedCutoffMs : undefined,
        trace_mode: traceMode,
        max_dd_limit_pct: maxDDLimitPct,
        alloc_modes: allocModes.length ? allocModes : ["inv_dnvol"],
        lookback_range: makeIntRange("lookback"),
        power_range: makeFloatRange("power"),
        every_choices: parseNumList(everyChoicesText, true),
        eps_range: makeFloatRange("eps"),
        prior_ratio_range: makeFloatRange("prior_ratio"),
        max_slot_w_range: makeFloatRange("max_slot_w"),
        rebal_modes: rebalModes.length ? rebalModes : ["none"],
        idle_modes: idleModes.length ? idleModes : ["cash"],
        trend_ma_choices: parseNumList(trendMaChoicesText, true),
        mom_days_choices: parseNumList(momDaysChoicesText, true),
        fixed_axes: Object.keys(fixedAxes).length > 0 ? fixedAxes : undefined,
        disabled_axes: Object.keys(disabledAxes).length > 0 ? disabledAxes : undefined
      };
      return resonanceApi.startStrategySearch(req);
    },
    onSuccess: (res) => {
      setSavedRanks({});
      setSelectedJobId(res.id);
      setTaskName("");
      setNotice(`已建立並啟動策略搜尋任務：${res.name}`);
      qc.invalidateQueries({ queryKey: ["resonance-strategy-search-tasks"] });
    }
  });

  const cancelMut = useMutation({
    mutationFn: (id: string) => resonanceApi.cancelStrategySearch(id),
    onSuccess: (_, id) => {
      qc.invalidateQueries({ queryKey: ["resonance-strategy-search-tasks"] });
      qc.invalidateQueries({ queryKey: ["resonance-strategy-search-task", id] });
    }
  });

  const deleteMut = useMutation({
    mutationFn: (id: string) => resonanceApi.deleteStrategySearchTask(id),
    onSuccess: (_, deletedId) => {
      if (selectedJobId === deletedId) setSelectedJobId(null);
      qc.invalidateQueries({ queryKey: ["resonance-strategy-search-tasks"] });
    }
  });

  const saveMut = useMutation({
    mutationFn: async (item: ResonanceStrategySearchItem) => {
      const modeName = item.config.model_alloc_mode === "active_dnvol" ? "活躍優先反下行切換" : "反下行方差切換";
      const cfg: ResonancePortfolioConfig = item.config;
      return resonanceApi.createPortfolioStrategy({
        name: `搜尋勝出 #${item.rank}：${item.upside_label} ↔ ${item.bear_label}`,
        notes: "",
        tags: `strategy_search,${cfg.model_alloc_mode || "inv_dnvol"}`,
        dispatch_method: `${modeName} (lb=${cfg.model_alloc_lookback}, p=${cfg.model_alloc_power}, every=${cfg.model_alloc_every}, eps=${cfg.model_alloc_eps})`,
        benchmark_scope: cfg.legs.length === 4 ? "standard_4" : "custom",
        config: cfg,
        summary: makeTempStrategy(item).summary
      });
    },
    onSuccess: (_, item) => {
      setSavedRanks((prev) => ({ ...prev, [item.rank]: true }));
      qc.invalidateQueries({ queryKey: ["resonance-portfolio-strategies"] });
    }
  });

  const verifyMut = useMutation({
    mutationFn: async ({ id, rank }: { id: string; rank: number }) => {
      setVerifyingRank(rank);
      return resonanceApi.verifyStrategySearchCandidate(id, rank);
    },
    onSuccess: (res, vars) => {
      setVerifyingRank(null);
      setVerifyResults((prev) => ({ ...prev, [vars.rank]: res }));
    },
    onError: (err) => {
      setVerifyingRank(null);
      setNotice(`策略獨立重算驗證失敗：${(err as Error).message}`);
    }
  });

  const applyJobToForm = (job: ResonanceStrategySearchJob) => {
    const sp = job.spec;
    if (!sp) return;
    if (sp.upside_model_ids?.length) setUpsideIds(sp.upside_model_ids);
    if (sp.bear_model_ids?.length) setBearIds(sp.bear_model_ids);
    if (sp.haven_symbols) setHavenText(sp.haven_symbols.join(", "));
    if (sp.haven_cash !== undefined) setHavenCash(sp.haven_cash);
    if (sp.trials) setTrials(sp.trials);
    if (sp.seed) setSeed(sp.seed);
    if (sp.max_dd_limit_pct !== undefined) setMaxDDLimitPct(sp.max_dd_limit_pct);
    if (sp.trace_mode) setTraceMode(sp.trace_mode);
    if (sp.train_cutoff_ms && sp.train_cutoff_ms > 0) {
      setCutoffDate(new Date(sp.train_cutoff_ms).toISOString().slice(0, 10));
    }
    if (sp.alloc_modes?.length) setAllocModes(sp.alloc_modes);
    if (sp.rebal_modes?.length) setRebalModes(sp.rebal_modes);
    if (sp.idle_modes?.length) setIdleModes(sp.idle_modes);
    if (sp.every_choices?.length) setEveryChoicesText(sp.every_choices.join(", "));
    if (sp.trend_ma_choices?.length) setTrendMaChoicesText(sp.trend_ma_choices.join(", "));
    if (sp.mom_days_choices?.length) setMomDaysChoicesText(sp.mom_days_choices.join(", "));
    setShowWhiteBox(true);
    setNotice(`已載入任務「${job.name}」的完整設定到上方表單`);
  };

  const toggleStr = (list: string[], setList: (v: string[]) => void, val: string) => {
    setList(list.includes(val) ? list.filter((x) => x !== val) : [...list, val]);
  };
  const toggleNum = (list: number[], setList: (v: number[]) => void, val: number) => {
    setList(list.includes(val) ? list.filter((x) => x !== val) : [...list, val]);
  };

  const updateAxis = (k: string, patch: Partial<StrategyAxisConfig>) => {
    setAxes((prev) => ({ ...prev, [k]: { ...prev[k], ...patch } }));
  };

  return (
    <div className="space-y-4">
      <Card className="border-sky-500/25 bg-sky-500/[0.04]">
        <CardHeader className="mb-3">
          <CardTitle className="flex items-center gap-2 text-sm text-sky-200">
            <Search className="h-4 w-4" />
            策略層參數搜尋引擎
          </CardTitle>
          <div className="flex items-center gap-2">
            <Button
              size="sm"
              onClick={() => startMut.mutate()}
              loading={startMut.isPending}
              disabled={startMut.isPending || upsideIds.length === 0 || bearIds.length === 0 || selectedLegs.length === 0}
            >
              <Play className="mr-1 h-3.5 w-3.5" />
              啟動策略搜尋
            </Button>
          </div>
        </CardHeader>

        {/* 名稱 + 截斷日期 + Seed + 試驗次數 + 回撤門檻 + Trace Mode */}
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-6">
          <div className="xl:col-span-2">
            <label className="mb-1 block text-[11px] text-slate-400">任務名稱（選填）</label>
            <input
              className={inputClass}
              placeholder="自動命名（含標的數與截斷日）"
              value={taskName}
              onChange={(e) => setTaskName(e.target.value)}
            />
          </div>
          <div>
            <label className="mb-1 block text-[11px] text-slate-400">訓練物理截斷日 (&lt;= 進搜尋)</label>
            <input
              type="date"
              className={inputClass}
              value={cutoffDate}
              onChange={(e) => setCutoffDate(e.target.value)}
            />
          </div>
          <div>
            <label className="mb-1 block text-[11px] text-slate-400">試驗次數 (30 ~ 20000)</label>
            <input
              type="number"
              min={30}
              max={20000}
              step={100}
              className={inputClass}
              value={trials}
              onChange={(e) => setTrials(Math.max(30, Math.min(20000, Number(e.target.value) || 1000)))}
            />
          </div>
          <div>
            <label className="mb-1 block text-[11px] text-slate-400">亂數種子 Seed</label>
            <div className="flex items-center gap-1">
              <input
                type="number"
                className={inputClass}
                value={seed}
                onChange={(e) => setSeed(Math.max(1, Number(e.target.value) || 1))}
              />
              <button
                type="button"
                className="h-9 shrink-0 rounded-lg border border-white/10 bg-slate-900 px-2 text-[11px] text-slate-300 hover:border-sky-400/50"
                onClick={() => setSeed((Date.now() % 89999999) + 10000000)}
              >
                隨機
              </button>
            </div>
          </div>
          <div className="grid grid-cols-2 gap-1.5">
            <div>
              <label className="mb-1 block text-[11px] text-slate-400">回撤上限 %</label>
              <input
                type="number"
                min={0}
                max={95}
                step={5}
                className={inputClass}
                value={maxDDLimitPct}
                onChange={(e) => setMaxDDLimitPct(Math.max(0, Number(e.target.value) || 0))}
              />
            </div>
            <div>
              <label className="mb-1 block text-[11px] text-slate-400">Trace</label>
              <select
                className={inputClass}
                value={traceMode}
                onChange={(e) => setTraceMode(e.target.value as ResonanceTraceMode)}
              >
                <option value="off">關閉</option>
                <option value="summary">摘要</option>
                <option value="detailed">詳細</option>
                <option value="full">全紀錄</option>
              </select>
            </div>
          </div>
        </div>

        {/* 標的選擇 + 上漲模型 + 熊市模型 */}
        <div className="mt-3 grid grid-cols-1 gap-3 lg:grid-cols-3">
          <div className="rounded-lg border border-white/10 bg-slate-950/60 p-2.5">
            <div className="mb-1.5 flex items-center justify-between text-xs font-medium text-sky-300">
              <span>組合投資標的（已選 {selectedLegs.length} 檔日線）</span>
              <button
                type="button"
                className="text-[10px] text-slate-400 hover:text-sky-200"
                onClick={() => {
                  const defKeys: string[] = [];
                  for (const bm of STANDARD_4_BENCHMARKS) {
                    const src = dailySources.find((s) => bm.match(s.instrument.symbol, s.instrument.id));
                    if (src) defKeys.push(sourceKey(src));
                  }
                  if (defKeys.length > 0) setSelectedLegKeys(defKeys);
                }}
              >
                重設標準四市
              </button>
            </div>
            <div className="flex max-h-36 flex-wrap gap-1.5 overflow-y-auto">
              {dailySources.map((s) => {
                const key = sourceKey(s);
                const on = selectedLegKeys.includes(key);
                return (
                  <button
                    key={key}
                    type="button"
                    onClick={() => toggleStr(selectedLegKeys, setSelectedLegKeys, key)}
                    className={`rounded border px-2 py-1 text-[11px] transition ${
                      on
                        ? "border-sky-400/60 bg-sky-500/20 text-sky-100"
                        : "border-white/10 bg-slate-900/80 text-slate-400 hover:text-slate-200"
                    }`}
                  >
                    {s.instrument.display_name || s.instrument.symbol}
                  </button>
                );
              })}
            </div>
          </div>

          <div className="rounded-lg border border-white/10 bg-slate-950/60 p-2.5">
            <div className="mb-1.5 text-xs font-medium text-emerald-300">
              候選「上漲波段模型」（已選 {upsideIds.length}）
            </div>
            <div className="flex max-h-36 flex-wrap gap-1.5 overflow-y-auto">
              {models.map((m) => {
                const on = upsideIds.includes(m.id);
                return (
                  <button
                    key={m.id}
                    type="button"
                    onClick={() => toggleNum(upsideIds, setUpsideIds, m.id)}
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
              候選「熊市／對沖模型」（已選 {bearIds.length}）
            </div>
            <div className="flex max-h-36 flex-wrap gap-1.5 overflow-y-auto">
              {models.map((m) => {
                const on = bearIds.includes(m.id);
                return (
                  <button
                    key={m.id}
                    type="button"
                    onClick={() => toggleNum(bearIds, setBearIds, m.id)}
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
            <label className="mb-1 block text-[11px] text-slate-400">候選避險池（引擎會自動搜尋子集）</label>
            <input className={inputClass} value={havenText} onChange={(e) => setHavenText(e.target.value)} />
          </div>
          <div>
            <label className="mb-1 block text-[11px] text-slate-400">短債保底候選（例：SHY）</label>
            <input className={inputClass} value={havenCash} onChange={(e) => setHavenCash(e.target.value)} />
          </div>
          <div className="flex items-end">
            <button
              type="button"
              onClick={() => setShowWhiteBox((v) => !v)}
              className="inline-flex h-9 w-full items-center justify-center gap-1.5 rounded-lg border border-sky-400/35 bg-slate-950/75 px-3 text-xs font-medium text-sky-200 hover:bg-sky-500/10"
            >
              <SlidersHorizontal className="h-3.5 w-3.5" />
              {showWhiteBox ? "收合白箱參數軸與範圍" : "展開全白箱參數軸邊界（演化 / 固定 / 停用）"}
              {showWhiteBox ? <ChevronUp className="h-3.5 w-3.5" /> : <ChevronDown className="h-3.5 w-3.5" />}
            </button>
          </div>
        </div>

        {/* 白箱參數空間設定 */}
        {showWhiteBox && (
          <div className="mt-3 space-y-3 rounded-xl border border-white/10 bg-slate-950/65 p-3">
            <div className="grid grid-cols-1 gap-2 md:grid-cols-2 xl:grid-cols-3">
              {Object.entries(axes).map(([k, ax]) => (
                <div key={k} className="rounded-lg border border-white/[0.08] bg-slate-900/70 p-2.5 text-xs">
                  <div className="mb-1.5 flex items-center justify-between gap-2">
                    <span className="font-medium text-slate-200">{AXIS_LABELS[k] || k}</span>
                    <div className="inline-flex rounded border border-white/10 bg-slate-950 p-0.5 text-[10px]">
                      {(["evolve", "fixed", "disabled"] as AxisMode[]).map((m) => (
                        <button
                          key={m}
                          type="button"
                          onClick={() => updateAxis(k, { mode: m })}
                          className={`rounded px-1.5 py-0.5 ${
                            ax.mode === m
                              ? m === "evolve"
                                ? "bg-sky-500/30 text-sky-100"
                                : m === "fixed"
                                  ? "bg-amber-500/30 text-amber-100"
                                  : "bg-slate-700 text-slate-200"
                              : "text-slate-400"
                          }`}
                        >
                          {m === "evolve" ? "演化" : m === "fixed" ? "固定" : "停用"}
                        </button>
                      ))}
                    </div>
                  </div>
                  {ax.mode === "evolve" ? (
                    <div className="grid grid-cols-3 gap-1.5">
                      <div>
                        <span className="text-[10px] text-slate-500">下界</span>
                        <input
                          type="number"
                          step={ax.step}
                          className={smallInputClass}
                          value={ax.min}
                          onChange={(e) => updateAxis(k, { min: Number(e.target.value) || 0 })}
                        />
                      </div>
                      <div>
                        <span className="text-[10px] text-slate-500">上界</span>
                        <input
                          type="number"
                          step={ax.step}
                          className={smallInputClass}
                          value={ax.max}
                          onChange={(e) => updateAxis(k, { max: Number(e.target.value) || 0 })}
                        />
                      </div>
                      <div>
                        <span className="text-[10px] text-slate-500">步長</span>
                        <input
                          type="number"
                          step={0.01}
                          className={smallInputClass}
                          value={ax.step}
                          onChange={(e) => updateAxis(k, { step: Math.max(0.01, Number(e.target.value) || 0.1) })}
                        />
                      </div>
                    </div>
                  ) : ax.mode === "fixed" ? (
                    <div>
                      <span className="text-[10px] text-slate-500">固定常數值</span>
                      <input
                        type="number"
                        step={ax.step}
                        className={smallInputClass}
                        value={ax.fixed}
                        onChange={(e) => updateAxis(k, { fixed: Number(e.target.value) || 0 })}
                      />
                    </div>
                  ) : (
                    <div className="py-1 text-[11px] text-slate-500">已停用此自由度（退回預設中性值）</div>
                  )}
                </div>
              ))}
            </div>

            <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
              <div className="rounded-lg border border-white/[0.08] bg-slate-900/60 p-2.5">
                <div className="mb-1 text-[11px] font-medium text-slate-300">候選動態切換模式 (alloc_modes)</div>
                <div className="flex flex-wrap gap-1.5 text-[11px]">
                  {ALL_ALLOC_MODES.map((m) => (
                    <label key={m.key} className="inline-flex cursor-pointer items-center gap-1 text-slate-300">
                      <input
                        type="checkbox"
                        checked={allocModes.includes(m.key)}
                        onChange={() => toggleStr(allocModes, setAllocModes, m.key)}
                      />
                      {m.label}
                    </label>
                  ))}
                </div>
              </div>

              <div className="rounded-lg border border-white/[0.08] bg-slate-900/60 p-2.5">
                <div className="mb-1 text-[11px] font-medium text-slate-300">候選跨標的再平衡 (rebal_modes)</div>
                <div className="flex flex-wrap gap-1.5 text-[11px]">
                  {ALL_REBAL_MODES.map((m) => (
                    <label key={m.key} className="inline-flex cursor-pointer items-center gap-1 text-slate-300">
                      <input
                        type="checkbox"
                        checked={rebalModes.includes(m.key)}
                        onChange={() => toggleStr(rebalModes, setRebalModes, m.key)}
                      />
                      {m.label}
                    </label>
                  ))}
                </div>
              </div>

              <div className="rounded-lg border border-white/[0.08] bg-slate-900/60 p-2.5">
                <div className="mb-1 text-[11px] font-medium text-slate-300">候選空手避險規則 (idle_modes)</div>
                <div className="flex flex-wrap gap-1.5 text-[11px]">
                  {ALL_IDLE_MODES.map((m) => (
                    <label key={m.key} className="inline-flex cursor-pointer items-center gap-1 text-slate-300">
                      <input
                        type="checkbox"
                        checked={idleModes.includes(m.key)}
                        onChange={() => toggleStr(idleModes, setIdleModes, m.key)}
                      />
                      {m.label}
                    </label>
                  ))}
                </div>
              </div>
            </div>

            <div className="grid grid-cols-1 gap-3 md:grid-cols-3">
              <div>
                <label className="mb-1 block text-[11px] text-slate-400">檢查頻率候選 (every_choices)</label>
                <input
                  className={smallInputClass}
                  value={everyChoicesText}
                  onChange={(e) => setEveryChoicesText(e.target.value)}
                />
              </div>
              <div>
                <label className="mb-1 block text-[11px] text-slate-400">避險均線門檻候選 (trend_ma)</label>
                <input
                  className={smallInputClass}
                  value={trendMaChoicesText}
                  onChange={(e) => setTrendMaChoicesText(e.target.value)}
                />
              </div>
              <div>
                <label className="mb-1 block text-[11px] text-slate-400">避險動能週期候選 (mom_days)</label>
                <input
                  className={smallInputClass}
                  value={momDaysChoicesText}
                  onChange={(e) => setMomDaysChoicesText(e.target.value)}
                />
              </div>
            </div>
          </div>
        )}

        {startMut.isError && (
          <div className="mt-3 rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
            {(startMut.error as Error)?.message || "啟動策略搜尋失敗"}
          </div>
        )}
        {notice && (
          <div className="mt-3 flex items-center justify-between rounded-lg border border-sky-500/40 bg-sky-500/10 px-3 py-2 text-xs text-sky-200">
            <span>{notice}</span>
            <button type="button" className="text-sky-300 hover:underline" onClick={() => setNotice(null)}>
              關閉
            </button>
          </div>
        )}
      </Card>

      {/* SQLite 持久化任務列表 + 右側稽核與排行 */}
      <div className="grid grid-cols-1 gap-4 xl:grid-cols-12">
        <Card className="xl:col-span-4">
          <CardHeader>
            <CardTitle className="text-sm">策略搜尋任務紀錄 ({jobs.length})</CardTitle>
            <button
              type="button"
              onClick={() => tasksQuery.refetch()}
              className="inline-flex items-center gap-1 text-xs text-slate-400 hover:text-slate-200"
            >
              <RefreshCw className="h-3.5 w-3.5" />
              重新整理
            </button>
          </CardHeader>
          <div className="max-h-[460px] space-y-2 overflow-y-auto pr-1">
            {jobs.length === 0 ? (
              <div className="rounded-lg border border-dashed border-white/10 p-4 text-center text-xs text-slate-400">
                尚無持久化策略搜尋紀錄，請點上方「啟動策略搜尋」。
              </div>
            ) : (
              jobs.map((j) => {
                const isSelected = j.id === selectedJobId;
                const isRunning = j.status === "running";
                const pct = j.total > 0 ? Math.min(100, Math.round((j.done / j.total) * 100)) : 0;
                return (
                  <div
                    key={j.id}
                    onClick={() => setSelectedJobId(j.id)}
                    className={`cursor-pointer rounded-xl border p-3 transition ${
                      isSelected
                        ? "border-sky-400/60 bg-sky-500/10"
                        : "border-white/10 bg-slate-950/50 hover:border-white/20"
                    }`}
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <div className="truncate text-xs font-semibold text-slate-100">{j.name}</div>
                        <div className="mt-0.5 text-[11px] text-slate-400">
                          {j.train_cutoff_ms
                            ? `截斷 <= ${new Date(j.train_cutoff_ms).toISOString().slice(0, 10)}`
                            : "預設 <2016"}{" "}
                          ・ Seed {j.seed ?? "-"}
                        </div>
                      </div>
                      <span
                        className={`shrink-0 rounded-full px-2 py-0.5 text-[10px] font-medium ${
                          j.status === "completed"
                            ? "bg-emerald-500/20 text-emerald-300"
                            : isRunning
                              ? "bg-amber-500/20 text-amber-300"
                              : "bg-slate-700 text-slate-300"
                        }`}
                      >
                        {j.status === "completed"
                          ? "已完成"
                          : isRunning
                            ? `運算中 ${pct}%`
                            : j.status === "cancelled"
                              ? "已中止"
                              : "失敗"}
                      </span>
                    </div>
                    <div className="mt-2 h-1.5 w-full overflow-hidden rounded-full bg-slate-800">
                      <div
                        className={`h-full transition-all ${isRunning ? "bg-amber-400" : "bg-sky-400"}`}
                        style={{ width: `${pct}%` }}
                      />
                    </div>
                    <div className="mt-1.5 flex items-center justify-between text-[11px] text-slate-400">
                      <span>
                        {j.done}/{j.total}（達標 {j.qualified_count ?? 0}）
                      </span>
                      <span className="font-mono text-sky-300">
                        最佳 {(j.best_score ?? 0).toFixed(2)}
                      </span>
                    </div>
                  </div>
                );
              })
            )}
          </div>
        </Card>

        <Card className="xl:col-span-8">
          {!activeJob ? (
            <div className="py-12 text-center text-sm text-slate-400">請從左側選擇一筆策略搜尋任務檢視結果。</div>
          ) : (
            <div className="space-y-4">
              <div className="flex flex-wrap items-start justify-between gap-3 border-b border-white/10 pb-3">
                <div>
                  <div className="flex items-center gap-2">
                    <h3 className="text-base font-semibold text-slate-100">{activeJob.name}</h3>
                    {activeJob.status === "completed" && <CheckCircle2 className="h-4 w-4 text-emerald-400" />}
                    {activeJob.status === "cancelled" && <XCircle className="h-4 w-4 text-slate-400" />}
                  </div>
                  <div className="mt-1 text-xs text-slate-400">
                    狀態：{activeJob.status} {activeJob.phase ? `・${activeJob.phase}` : ""} ・ 進度 {activeJob.done} /{" "}
                    {activeJob.total}
                    {activeJob.error ? ` ・ 錯誤：${activeJob.error}` : ""}
                  </div>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <Button size="sm" variant="ghost" onClick={() => applyJobToForm(activeJob)}>
                    套用設定到上方
                  </Button>
                  {activeJob.status === "running" && (
                    <Button
                      size="sm"
                      variant="secondary"
                      icon={Square}
                      loading={cancelMut.isPending}
                      onClick={() => cancelMut.mutate(activeJob.id)}
                    >
                      中止
                    </Button>
                  )}
                  <Button
                    size="sm"
                    variant="ghost"
                    icon={Trash2}
                    loading={deleteMut.isPending}
                    onClick={() => deleteMut.mutate(activeJob.id)}
                  >
                    刪除紀錄
                  </Button>
                </div>
              </div>

              {activeJob.audit && (
                <div className="space-y-3">
                  <SearchAuditBanner audit={activeJob.audit} accent="sky" />
                  <SearchFormulaAndRejectPanel audit={activeJob.audit} />
                </div>
              )}

              {((activeJob.grid_coverage?.length ?? 0) > 0 || (activeJob.observations?.length ?? 0) > 0) && (
                <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
                  <SearchGridCoveragePanel axes={activeJob.grid_coverage} />
                  <SearchAllObservationsPlot
                    observations={activeJob.observations}
                    title={`全試驗觀測散點 (${activeJob.observations?.length ?? 0} 組含淘汰點)`}
                  />
                </div>
              )}

              {(activeJob.trace?.length ?? 0) > 0 && (
                <SearchTraceConsole trace={activeJob.trace} mode={activeJob.trace_mode ?? "summary"} />
              )}

              {activeJob.items && activeJob.items.length > 0 && (
                <div className="grid grid-cols-1 gap-4">
                  {activeJob.items.map((it) => {
                    const cfg = it.config;
                    const isExpanded = expandedRank === it.rank;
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
                            {it.qualified ? (
                              <span className="rounded bg-emerald-500/20 px-1.5 py-0.5 text-[10px] text-emerald-200">
                                訓練期達標
                              </span>
                            ) : (
                              <span
                                className="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-400"
                                title={it.reject_reason}
                              >
                                {it.reject_reason || "未達標"}
                              </span>
                            )}
                          </div>
                          <span className="font-mono text-[11px] text-slate-400">
                            訓練評分 {it.score.toFixed(2)} (前半 {it.calmar_half_a.toFixed(2)} / 後半{" "}
                            {it.calmar_half_b.toFixed(2)})
                          </span>
                        </CardHeader>

                        <div className="mb-2 flex flex-wrap gap-1.5 font-mono text-[10px] text-slate-200">
                          <span className="rounded bg-sky-500/20 px-1.5 py-0.5 text-sky-200">
                            模式={cfg.model_alloc_mode}
                          </span>
                          <span className="rounded bg-slate-800 px-1.5 py-0.5">
                            lb={cfg.model_alloc_lookback}d / p={cfg.model_alloc_power} / 每{cfg.model_alloc_every}日 /
                            eps={cfg.model_alloc_eps}
                          </span>
                          <span className="rounded bg-slate-800 px-1.5 py-0.5">
                            先驗={cfg.model_pool?.[0]?.prior_weight ?? 1}:1
                          </span>
                          <span className="rounded bg-slate-800 px-1.5 py-0.5">再平衡={cfg.rebalance_mode}</span>
                          <span className="rounded bg-amber-500/15 px-1.5 py-0.5 text-amber-200">
                            避險=
                            {cfg.idle_cash_mode === "cash"
                              ? "純現金"
                              : `${cfg.idle_cash_mode} [${(cfg.safe_haven_symbols ?? []).join("/")}${
                                  cfg.safe_haven_cash_symbol ? "+" + cfg.safe_haven_cash_symbol : ""
                                }]`}
                          </span>
                        </div>

                        {rows.length > 0 && <SplitMetricsTable rows={rows} showWin />}

                        {it.baseline && (
                          <div className="mb-2.5 rounded border border-white/10 bg-slate-950/50 px-2 py-1 font-mono text-[10px] text-slate-400">
                            同避險只用上漲模型對照：全 {it.baseline.full.annualized_return_pct.toFixed(1)}%/
                            {it.baseline.full.max_drawdown_pct.toFixed(1)}% (Cal{" "}
                            {it.baseline.full.calmar_ratio.toFixed(2)}) · 訓{" "}
                            {it.baseline.train.annualized_return_pct.toFixed(1)}% (Cal{" "}
                            {it.baseline.train.calmar_ratio.toFixed(2)}) · 測{" "}
                            {it.baseline.test.annualized_return_pct.toFixed(1)}% (Cal{" "}
                            {it.baseline.test.calmar_ratio.toFixed(2)})
                          </div>
                        )}

                        <div className="flex flex-wrap justify-end gap-2">
                          <Button
                            size="sm"
                            variant="ghost"
                            onClick={() => setExpandedRank(isExpanded ? null : it.rank)}
                          >
                            {isExpanded ? (
                              <ChevronUp className="mr-1 h-3.5 w-3.5" />
                            ) : (
                              <ChevronDown className="mr-1 h-3.5 w-3.5" />
                            )}
                            展開稽核 / 獨立重算
                          </Button>
                          <Button
                            size="sm"
                            variant="secondary"
                            onClick={() => onLoadStrategyToBacktest(makeTempStrategy(it))}
                          >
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

                        {isExpanded && (
                          <div className="mt-3">
                            <CandidateAuditDetails
                              payload={it}
                              onVerify={() => verifyMut.mutate({ id: activeJob.id, rank: it.rank })}
                              verifyLoading={verifyingRank === it.rank && verifyMut.isPending}
                              verifyResult={verifyResults[it.rank] ?? null}
                            />
                          </div>
                        )}
                      </Card>
                    );
                  })}
                </div>
              )}
            </div>
          )}
        </Card>
      </div>
    </div>
  );
}
