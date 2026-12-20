import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  BookmarkPlus,
  CheckCircle2,
  ChevronDown,
  ChevronUp,
  Flame,
  Play,
  RefreshCw,
  ShieldCheck,
  SlidersHorizontal,
  Square,
  Trash2,
  XCircle
} from "lucide-react";
import {
  buildExtraFuturesOptions,
  formatModelSelectLabel,
  FUTURES_CONTRACT_GROUPS,
  getFuturesContractDefaults,
  isTAIFEXContract,
  resonanceApi,
  type FloatRange,
  type ResonanceFuturesBacktestRequest,
  type ResonanceFuturesContractType,
  type ResonanceFuturesExecMode,
  type ResonanceFuturesModelMode,
  type ResonanceFuturesSearchCandidate,
  type ResonanceFuturesSearchTask,
  type ResonanceSavedModel,
  type ResonanceTraceMode,
  type SearchVerifyResult
} from "../../shared/services/resonance";
import type { MarketChartSource } from "../../shared/services/marketData";
import { Button } from "../../shared/ui/Button";
import { Card, CardDescription, CardHeader, CardTitle } from "../../shared/ui/Card";
import {
  CandidateAuditDetails,
  SearchAllObservationsPlot,
  SearchAuditBanner,
  SearchFormulaAndRejectPanel,
  SearchGridCoveragePanel,
  SearchTraceConsole
} from "./SearchTransparencyWidgets";

const inputClass =
  "h-9 w-full rounded-lg border border-white/10 bg-slate-950/80 px-2.5 text-xs text-slate-100 outline-none focus:border-amber-400/60";
const smallInputClass =
  "h-7 w-full rounded border border-white/10 bg-slate-900/90 px-2 text-xs text-slate-100 outline-none focus:border-amber-400/60";

type AxisMode = "evolve" | "fixed" | "disabled";

type FuturesAxisConfig = {
  mode: AxisMode;
  min: number;
  max: number;
  step: number;
  fixed: number;
};

const DEFAULT_CORE_AXES: Record<string, FuturesAxisConfig> = {
  target_vol_pct: { mode: "evolve", min: 18, max: 55, step: 2.5, fixed: 35 },
  max_long_lev: { mode: "evolve", min: 1.5, max: 4.5, step: 0.25, fixed: 3.0 },
  max_short_lev: { mode: "evolve", min: 1.0, max: 3.0, step: 0.25, fixed: 2.0 },
  dd_gov_floor_pct: { mode: "evolve", min: 0, max: 70, step: 5, fixed: 40 },
  pyramid_mult: { mode: "evolve", min: 0, max: 6, step: 1, fixed: 3 },
  rebal_deadband: { mode: "fixed", min: 0.05, max: 0.25, step: 0.05, fixed: 0.15 },
  dn_vol_brake_pct: { mode: "fixed", min: 30, max: 65, step: 5, fixed: 45 },
  intraday_trail_atr_mult: { mode: "disabled", min: 1.5, max: 4.5, step: 0.5, fixed: 2.5 }
};

const DEFAULT_TRI_AXES: Record<string, FuturesAxisConfig> = {
  w_bear_b: { mode: "evolve", min: 0.5, max: 1.0, step: 0.05, fixed: 0.8 },
  w_chop_short: { mode: "evolve", min: 0.4, max: 1.0, step: 0.05, fixed: 0.7 },
  er_chop_max: { mode: "evolve", min: 0.2, max: 0.38, step: 0.02, fixed: 0.28 },
  bear_vol_ratio: { mode: "evolve", min: 1.05, max: 1.45, step: 0.05, fixed: 1.2 }
};

const CORE_AXIS_LABELS: Record<string, string> = {
  target_vol_pct: "目標波動率 % (target_vol_pct)",
  max_long_lev: "最大做多槓桿倍數 (max_long_lev)",
  max_short_lev: "最大做空槓桿倍數 (max_short_lev)",
  dd_gov_floor_pct: "回撤降槓桿下限 % (dd_gov_floor_pct)",
  pyramid_mult: "順勢加碼倍率 (pyramid_mult)",
  rebal_deadband: "調倉死區 (rebal_deadband)",
  dn_vol_brake_pct: "下行波動煞車 % (dn_vol_brake_pct)",
  intraday_trail_atr_mult: "盤中追蹤停損 ATR 倍數"
};

const TRI_AXIS_LABELS: Record<string, string> = {
  w_bear_b: "熊市模型B權重 (w_bear_b)",
  w_chop_short: "震盪空側縮放 (w_chop_short)",
  er_chop_max: "震盪效率比上限 (er_chop_max)",
  bear_vol_ratio: "熊市波動擴張比 (bear_vol_ratio)"
};

const EXTRA_TRAIN_SYMBOL_OPTIONS = [
  { symbol: "^GSPC", label: "^GSPC 標普500 (<截斷聯合訓練)" },
  { symbol: "^NDX", label: "^NDX 那指100 (<截斷聯合訓練)" },
  { symbol: "^SOX", label: "^SOX 費城半導體 (<截斷聯合訓練)" }
];

function fmtPct(v: number) {
  if (!Number.isFinite(v)) return "-";
  return `${v > 0 ? "+" : ""}${v.toFixed(2)}%`;
}

function toFloatRange(ax: FuturesAxisConfig): FloatRange {
  if (ax.mode === "disabled") return { min: 0, max: 0, step: Math.max(0.01, ax.step), allow_zero: false };
  if (ax.mode === "fixed") return { min: ax.fixed, max: ax.fixed, step: Math.max(0.01, ax.step), allow_zero: false };
  return {
    min: ax.min,
    max: ax.max,
    step: Math.max(0.01, ax.step),
    allow_zero: ax.min <= 0
  };
}

function buildConfigFromCandidate(
  task: ResonanceFuturesSearchTask,
  cand: ResonanceFuturesSearchCandidate
): ResonanceFuturesBacktestRequest {
  const sp = task.spec?.search;
  return {
    contract_type: (sp?.contract_type || task.contract_type || "TMF") as ResonanceFuturesContractType,
    exec_mode: (sp?.exec_mode || task.exec_mode || "next_day_open") as ResonanceFuturesExecMode,
    initial_capital: sp?.initial_capital || 1000000,
    model_mode: (cand.model_mode || sp?.model_mode || task.model_mode || "quad_futures_v2") as ResonanceFuturesModelMode,
    model_id: sp?.model_id,
    mr_boost: sp?.mr_boost,
    use_mr3: sp?.use_mr3,
    tri_regime: cand.tri_regime,
    sizing: {
      ...cand.sizing,
      use_us_lead: sp?.use_us_lead ?? cand.sizing.use_us_lead
    }
  };
}

export function FuturesSearchPanel({
  savedModels,
  availableSources = [],
  onLoadConfigToBacktest
}: {
  savedModels: ResonanceSavedModel[];
  availableSources?: MarketChartSource[];
  onLoadConfigToBacktest: (config: ResonanceFuturesBacktestRequest) => void;
}) {
  const qc = useQueryClient();

  const [taskName, setTaskName] = useState("");
  const [contractType, setContractType] = useState<ResonanceFuturesContractType>("TMF");
  const contractDefaults = useMemo(
    () => getFuturesContractDefaults(contractType, availableSources),
    [contractType, availableSources]
  );
  const extraContractOptions = useMemo(
    () => buildExtraFuturesOptions(availableSources),
    [availableSources]
  );
  const [execMode, setExecMode] = useState<ResonanceFuturesExecMode>("next_day_open");
  const [initialCapital, setInitialCapital] = useState(1000000);
  const [objective, setObjective] = useState<"calmar" | "total_return" | "annualized_return">("calmar");
  const [modelMode, setModelMode] = useState<ResonanceFuturesModelMode>("quad_futures_v2");
  const [singleModelId, setSingleModelId] = useState<number>(0);
  const [triRegimeIds, setTriRegimeIds] = useState<[number, number, number]>([0, 0, 0]);
  const [cutoffDate, setCutoffDate] = useState("2004-12-31");
  const [trials, setTrials] = useState(1000);
  const [seed, setSeed] = useState(20260401);
  const [maxDDLimitPct, setMaxDDLimitPct] = useState(45);
  const [minTrades, setMinTrades] = useState(10);
  const [traceMode, setTraceMode] = useState<ResonanceTraceMode>("summary");
  const [requireOptionB, setRequireOptionB] = useState(true);
  const [useUSLead, setUseUSLead] = useState(false);
  const [extraTrainSymbols, setExtraTrainSymbols] = useState<string[]>(["^GSPC", "^NDX", "^SOX"]);

  // White-box axes
  const [showWhiteBox, setShowWhiteBox] = useState(false);
  const [coreAxes, setCoreAxes] = useState<Record<string, FuturesAxisConfig>>({ ...DEFAULT_CORE_AXES });
  const [triAxes, setTriAxes] = useState<Record<string, FuturesAxisConfig>>({ ...DEFAULT_TRI_AXES });
  const [bearOverrideModes, setBearOverrideModes] = useState<number[]>([0, 1, 2]);

  // Task selection & audit
  const [selectedTaskId, setSelectedTaskId] = useState<number | null>(null);
  const [savedRanks, setSavedRanks] = useState<Record<number, boolean>>({});
  const [expandedRank, setExpandedRank] = useState<number | null>(null);
  const [verifyResults, setVerifyResults] = useState<Record<number, SearchVerifyResult>>({});
  const [verifyingRank, setVerifyingRank] = useState<number | null>(null);
  const [notice, setNotice] = useState<string | null>(null);

  // Auto-select default models for single & tri_regime_v1
  useEffect(() => {
    if (savedModels.length === 0) return;
    if (!singleModelId) {
      const fut = savedModels.find((m) => m.asset_target === "futures") ?? savedModels[0];
      if (fut) setSingleModelId(fut.id);
    }
    if (triRegimeIds[0] === 0 && triRegimeIds[1] === 0 && triRegimeIds[2] === 0) {
      const bull = savedModels.find((m) => m.params.trade_mode === "bull_alpha") ?? savedModels[0];
      const bear = savedModels.find((m) => m.params.trade_mode === "bear_sniper") ?? savedModels[0];
      const chop = savedModels.find((m) => m.params.trade_mode === "chop_harvester") ?? savedModels[0];
      setTriRegimeIds([bull?.id ?? 0, bear?.id ?? 0, chop?.id ?? 0]);
    }
  }, [savedModels.length]);

  useEffect(() => {
    setSavedRanks({});
    setExpandedRank(null);
    setVerifyResults({});
    setVerifyingRank(null);
  }, [selectedTaskId]);

  const tasksQuery = useQuery({
    queryKey: ["resonance-futures-search-tasks"],
    queryFn: () => resonanceApi.listFuturesSearchTasks(30),
    refetchInterval: (q) => {
      const items = q.state.data?.items ?? [];
      return items.some((t) => t.status === "running") ? 900 : false;
    }
  });
  const tasks = tasksQuery.data?.items ?? [];

  useEffect(() => {
    if (!selectedTaskId && tasks.length > 0) {
      setSelectedTaskId(tasks[0].id);
    }
  }, [selectedTaskId, tasks]);

  const detailQuery = useQuery({
    queryKey: ["resonance-futures-search-task", selectedTaskId],
    queryFn: () => resonanceApi.getFuturesSearchTask(selectedTaskId!),
    enabled: selectedTaskId !== null,
    refetchInterval: (q) => (q.state.data?.status === "running" ? 900 : false)
  });

  const activeTask: ResonanceFuturesSearchTask | null = useMemo(
    () => detailQuery.data ?? tasks.find((t) => t.id === selectedTaskId) ?? null,
    [detailQuery.data, tasks, selectedTaskId]
  );

  const startMut = useMutation({
    mutationFn: () => {
      const parsedCutoffMs = cutoffDate ? Date.parse(`${cutoffDate}T23:59:59Z`) || 0 : 0;
      const fixedAxes: Record<string, number> = {};
      const disabledAxes: Record<string, boolean> = {};
      for (const [k, ax] of Object.entries(coreAxes)) {
        if (ax.mode === "fixed") fixedAxes[k] = ax.fixed;
        if (ax.mode === "disabled") disabledAxes[k] = true;
      }
      if (modelMode === "tri_regime_v1") {
        for (const [k, ax] of Object.entries(triAxes)) {
          if (ax.mode === "fixed") fixedAxes[k] = ax.fixed;
          if (ax.mode === "disabled") disabledAxes[k] = true;
        }
      }
      return resonanceApi.startFuturesSearchTask({
        name:
          taskName.trim() ||
          `${contractType} [${modelMode}] 搜尋 (<=${cutoffDate}${requireOptionB ? "・OptionB" : ""})`,
        extra_train_symbols: extraTrainSymbols,
        search: {
          contract_type: contractType,
          exec_mode: execMode,
          initial_capital: initialCapital,
          model_mode: modelMode,
          model_id: modelMode === "single" && singleModelId > 0 ? singleModelId : undefined,
          tri_regime_model_ids: modelMode === "tri_regime_v1" ? triRegimeIds : undefined,
          train_cutoff_ms: parsedCutoffMs,
          trials,
          seed: seed > 0 ? seed : 20260401,
          top_n: 15,
          trace_mode: traceMode,
          objective,
          max_dd_limit_pct: maxDDLimitPct,
          require_option_b: requireOptionB,
          min_trades: minTrades,
          use_us_lead: useUSLead,
          target_vol_range: toFloatRange(coreAxes.target_vol_pct),
          max_long_lev_range: toFloatRange(coreAxes.max_long_lev),
          max_short_lev_range: toFloatRange(coreAxes.max_short_lev),
          dd_gov_floor_range: toFloatRange(coreAxes.dd_gov_floor_pct),
          pyramid_mult_range: toFloatRange(coreAxes.pyramid_mult),
          rebal_deadband_range: toFloatRange(coreAxes.rebal_deadband),
          dn_vol_brake_range: toFloatRange(coreAxes.dn_vol_brake_pct),
          intraday_atr_range: toFloatRange(coreAxes.intraday_trail_atr_mult),
          ...(modelMode === "tri_regime_v1"
            ? {
                bear_override_modes: bearOverrideModes.length ? bearOverrideModes : [0],
                w_bear_b_range: toFloatRange(triAxes.w_bear_b),
                w_chop_short_range: toFloatRange(triAxes.w_chop_short),
                er_chop_max_range: toFloatRange(triAxes.er_chop_max),
                bear_vol_ratio_range: toFloatRange(triAxes.bear_vol_ratio)
              }
            : {}),
          fixed_axes: Object.keys(fixedAxes).length > 0 ? fixedAxes : undefined,
          disabled_axes: Object.keys(disabledAxes).length > 0 ? disabledAxes : undefined
        }
      });
    },
    onSuccess: (created) => {
      setSelectedTaskId(created.id);
      setTaskName("");
      setNotice(`已建立並啟動期貨搜尋任務 #${created.id}（${created.name}）`);
      qc.invalidateQueries({ queryKey: ["resonance-futures-search-tasks"] });
    }
  });

  const cancelMut = useMutation({
    mutationFn: (id: number) => resonanceApi.cancelFuturesSearchTask(id),
    onSuccess: (_, id) => {
      qc.invalidateQueries({ queryKey: ["resonance-futures-search-tasks"] });
      qc.invalidateQueries({ queryKey: ["resonance-futures-search-task", id] });
    }
  });

  const deleteMut = useMutation({
    mutationFn: (id: number) => resonanceApi.deleteFuturesSearchTask(id),
    onSuccess: (_, deletedId) => {
      if (selectedTaskId === deletedId) setSelectedTaskId(null);
      qc.invalidateQueries({ queryKey: ["resonance-futures-search-tasks"] });
    }
  });

  const saveStrategyMut = useMutation({
    mutationFn: ({ task, cand }: { task: ResonanceFuturesSearchTask; cand: ResonanceFuturesSearchCandidate }) => {
      const cfg = buildConfigFromCandidate(task, cand);
      return resonanceApi.createFuturesStrategy({
        name: `${cfg.contract_type} 搜尋#${cand.rank} (${cfg.model_mode}・Calmar ${cand.train.calmar_ratio.toFixed(2)})`,
        notes: `來源期貨搜尋任務 #${task.id}・截斷 ${
          task.train_cutoff_ms ? new Date(task.train_cutoff_ms).toISOString().slice(0, 10) : "-"
        }・最低維持率 ${cand.train.min_maint_ratio.toFixed(2)}x`,
        tags: `futures_search,${cfg.contract_type},${cfg.model_mode}`,
        asset_target: "futures",
        config: cfg
      });
    },
    onSuccess: (saved, vars) => {
      setSavedRanks((prev) => ({ ...prev, [vars.cand.rank]: true }));
      setNotice(`已保存至期貨策略庫：「${saved.name}」`);
      qc.invalidateQueries({ queryKey: ["resonance-futures-strategies"] });
    }
  });

  const verifyMut = useMutation({
    mutationFn: async ({ id, rank }: { id: number; rank: number }) => {
      setVerifyingRank(rank);
      return resonanceApi.verifyFuturesSearchCandidate(id, rank);
    },
    onSuccess: (res, vars) => {
      setVerifyingRank(null);
      setVerifyResults((prev) => ({ ...prev, [vars.rank]: res }));
    },
    onError: (err) => {
      setVerifyingRank(null);
      setNotice(`期貨獨立重算驗證失敗：${(err as Error).message}`);
    }
  });

  const applyTaskToForm = (t: ResonanceFuturesSearchTask) => {
    const sp = t.spec?.search;
    if (!sp) return;
    setContractType(sp.contract_type);
    setExecMode(sp.exec_mode);
    setInitialCapital(sp.initial_capital || 1000000);
    setObjective(sp.objective || "calmar");
    setModelMode(sp.model_mode);
    if (sp.model_id) setSingleModelId(sp.model_id);
    if (sp.tri_regime_model_ids) setTriRegimeIds(sp.tri_regime_model_ids);
    if (sp.train_cutoff_ms > 0) setCutoffDate(new Date(sp.train_cutoff_ms).toISOString().slice(0, 10));
    setTrials(sp.trials || 1000);
    setSeed(sp.seed || 20260401);
    setMaxDDLimitPct(sp.max_dd_limit_pct ?? 45);
    setMinTrades(sp.min_trades ?? 10);
    setTraceMode(sp.trace_mode || "summary");
    setRequireOptionB(sp.require_option_b);
    setUseUSLead(Boolean(sp.use_us_lead));
    if (t.spec?.extra_train_symbols) setExtraTrainSymbols(t.spec.extra_train_symbols);
    setShowWhiteBox(true);
    setNotice(`已載入期貨搜尋任務 #${t.id} 設定至上方表單`);
  };

  const toggleExtraSymbol = (sym: string) => {
    setExtraTrainSymbols((prev) => (prev.includes(sym) ? prev.filter((s) => s !== sym) : [...prev, sym]));
  };

  const updateCoreAxis = (k: string, patch: Partial<FuturesAxisConfig>) => {
    setCoreAxes((prev) => ({ ...prev, [k]: { ...prev[k], ...patch } }));
  };
  const updateTriAxis = (k: string, patch: Partial<FuturesAxisConfig>) => {
    setTriAxes((prev) => ({ ...prev, [k]: { ...prev[k], ...patch } }));
  };

  return (
    <div className="space-y-4">
      <Card className="border-amber-500/25 bg-amber-500/[0.04]">
        <CardHeader className="mb-3">
          <div>
            <CardTitle className="flex items-center gap-2 text-sm text-amber-200">
              <Flame className="h-4 w-4 text-amber-400" />
              期貨策略參數搜尋引擎
            </CardTitle>
          </div>
          <Button size="sm" onClick={() => startMut.mutate()} loading={startMut.isPending} disabled={startMut.isPending}>
            <Play className="mr-1 h-3.5 w-3.5" />
            啟動期貨搜尋
          </Button>
        </CardHeader>

        {/* 主設定列 */}
        <div className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-6">
          <div className="xl:col-span-2">
            <label className="mb-1 block text-[11px] text-slate-400">任務名稱（選填）</label>
            <input
              className={inputClass}
              placeholder="自動命名（合約・引擎・截斷日・Option B）"
              value={taskName}
              onChange={(e) => setTaskName(e.target.value)}
            />
          </div>
          <div>
            <label className="mb-1 block text-[11px] text-slate-400">期貨合約</label>
            <select
              className={inputClass}
              value={contractType}
              onChange={(e) => {
                const next = e.target.value as ResonanceFuturesContractType;
                const defs = getFuturesContractDefaults(next, availableSources);
                setContractType(next);
                if (!isTAIFEXContract(next)) {
                  setExecMode("next_day_open");
                }
                setInitialCapital(defs.defaultCapital);
              }}
            >
              {FUTURES_CONTRACT_GROUPS.map((grp) => (
                <optgroup key={grp.label} label={grp.label}>
                  {grp.options.map((opt) => (
                    <option key={opt.value} value={opt.value}>
                      {opt.label}
                    </option>
                  ))}
                </optgroup>
              ))}
              {extraContractOptions.length > 0 && (
                <optgroup label="資料庫其他日線標的（通用期貨規格）">
                  {extraContractOptions.map((opt) => (
                    <option key={opt.value} value={opt.value}>
                      {opt.label}
                    </option>
                  ))}
                </optgroup>
              )}
            </select>
          </div>
          <div>
            <label className="mb-1 block text-[11px] text-slate-400">執行時點假設</label>
            <select
              className={inputClass}
              value={!isTAIFEXContract(contractType) ? "next_day_open" : execMode}
              disabled={!isTAIFEXContract(contractType)}
              onChange={(e) => setExecMode(e.target.value as ResonanceFuturesExecMode)}
            >
              <option value="next_day_open">隔日 08:45 / 次日開盤進場</option>
              <option value="after_hours_open">夜盤 15:00 開盤進場 (期交所夜盤)</option>
            </select>
          </div>
          <div>
            <label className="mb-1 block text-[11px] text-slate-400">初始本金 ({contractDefaults.currency})</label>
            <input
              type="number"
              min={contractDefaults.minCapital}
              step={contractDefaults.capitalStep}
              className={inputClass}
              value={initialCapital}
              onChange={(e) =>
                setInitialCapital(Math.max(1000, Number(e.target.value) || contractDefaults.defaultCapital))
              }
            />
          </div>
          <div>
            <label className="mb-1 block text-[11px] text-slate-400">優化排序指標</label>
            <select
              className={inputClass}
              value={objective}
              onChange={(e) => setObjective(e.target.value as "calmar" | "total_return" | "annualized_return")}
            >
              <option value="calmar">卡瑪比率 (Calmar)</option>
              <option value="annualized_return">年化報酬率</option>
              <option value="total_return">累積總報酬</option>
            </select>
          </div>
        </div>

        {/* 模型引擎 + 截斷日 + 試驗組數 + Seed + 門檻 + Trace */}
        <div className="mt-3 grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-6">
          <div>
            <label className="mb-1 block text-[11px] text-slate-400">訊號引擎模式</label>
            <select
              className={inputClass}
              value={modelMode}
              onChange={(e) => setModelMode(e.target.value as ResonanceFuturesModelMode)}
            >
              <option value="quad_futures_v2">四引擎台指 V2 (quad_futures_v2)</option>
              <option value="quad_futures">四引擎台指 V1 (quad_futures)</option>
              <option value="tri_engine">三引擎 (tri_engine)</option>
              <option value="tri_regime_v1">三盤勢合成 (tri_regime_v1)</option>
              <option value="single">單模型直驅 (single)</option>
            </select>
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
            <label className="mb-1 block text-[11px] text-slate-400">試驗次數 (Sobol + 微調)</label>
            <input
              type="number"
              min={50}
              max={20000}
              step={100}
              className={inputClass}
              value={trials}
              onChange={(e) => setTrials(Math.max(50, Math.min(20000, Number(e.target.value) || 500)))}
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
                className="h-9 shrink-0 rounded-lg border border-white/10 bg-slate-900 px-2 text-[11px] text-slate-300 hover:border-amber-400/50"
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
              <label className="mb-1 block text-[11px] text-slate-400">最低筆數</label>
              <input
                type="number"
                min={0}
                max={200}
                className={inputClass}
                value={minTrades}
                onChange={(e) => setMinTrades(Math.max(0, Number(e.target.value) || 0))}
              />
            </div>
          </div>
          <div>
            <label className="mb-1 block text-[11px] text-slate-400">Trace 追蹤深度</label>
            <select
              className={inputClass}
              value={traceMode}
              onChange={(e) => setTraceMode(e.target.value as ResonanceTraceMode)}
            >
              <option value="off">關閉 (Off)</option>
              <option value="summary">摘要 (Summary)</option>
              <option value="detailed">詳細 (Detailed)</option>
              <option value="full">全紀錄 (Full)</option>
            </select>
          </div>
        </div>

        {/* 單模型 / 三盤勢模型選擇器 */}
        {modelMode === "single" && (
          <div className="mt-3 rounded-lg border border-white/10 bg-slate-950/60 p-2.5">
            <label className="mb-1 block text-[11px] font-medium text-amber-300">選擇單一驅動模型（來自模型庫）</label>
            <select
              className={inputClass}
              value={singleModelId}
              onChange={(e) => setSingleModelId(Number(e.target.value))}
            >
              {savedModels.map((m) => (
                <option key={m.id} value={m.id}>
                  #{m.id} {formatModelSelectLabel(m)} [{m.params.trade_mode}]
                </option>
              ))}
            </select>
          </div>
        )}

        {modelMode === "tri_regime_v1" && (
          <div className="mt-3 grid grid-cols-1 gap-2 rounded-lg border border-white/10 bg-slate-950/60 p-2.5 md:grid-cols-3">
            {(["多頭/高頻原料 (A)", "熊市崩盤原料 (B)", "震盪收割原料 (C)"] as const).map((lbl, idx) => (
              <div key={lbl}>
                <label className="mb-1 block text-[11px] text-amber-300">{lbl}</label>
                <select
                  className={inputClass}
                  value={triRegimeIds[idx]}
                  onChange={(e) => {
                    const next: [number, number, number] = [...triRegimeIds] as [number, number, number];
                    next[idx] = Number(e.target.value);
                    setTriRegimeIds(next);
                  }}
                >
                  {savedModels.map((m) => (
                    <option key={m.id} value={m.id}>
                      #{m.id} {m.name} [{m.params.trade_mode}]
                    </option>
                  ))}
                </select>
              </div>
            ))}
          </div>
        )}

        {/* Option B / US Lead / 聯合訓練市場 + 白箱展開鈕 */}
        <div className="mt-3 flex flex-wrap items-center justify-between gap-3 rounded-lg border border-white/10 bg-slate-950/55 px-3 py-2 text-xs">
          <div className="flex flex-wrap items-center gap-4">
            <label className="inline-flex cursor-pointer items-center gap-1.5 text-emerald-200">
              <input
                type="checkbox"
                checked={requireOptionB}
                onChange={(e) => setRequireOptionB(e.target.checked)}
              />
              <ShieldCheck className="h-3.5 w-3.5 text-emerald-400" />
              強制 Option B（盤中最低維持率 &ge; 1.0x 且 0 追繳日）
            </label>
            <label className="inline-flex cursor-pointer items-center gap-1.5 text-sky-200">
              <input type="checkbox" checked={useUSLead} onChange={(e) => setUseUSLead(e.target.checked)} />
              啟用美股收盤領先訊號（零洩漏時間差）
            </label>
            <div className="flex flex-wrap items-center gap-2 text-slate-300">
              <span className="text-slate-400">聯合訓練多市場：</span>
              {EXTRA_TRAIN_SYMBOL_OPTIONS.map((opt) => (
                <label key={opt.symbol} className="inline-flex cursor-pointer items-center gap-1 text-[11px]">
                  <input
                    type="checkbox"
                    checked={extraTrainSymbols.includes(opt.symbol)}
                    onChange={() => toggleExtraSymbol(opt.symbol)}
                  />
                  {opt.symbol}
                </label>
              ))}
            </div>
          </div>

          <button
            type="button"
            onClick={() => setShowWhiteBox((v) => !v)}
            className="inline-flex items-center gap-1.5 rounded-lg border border-amber-400/35 bg-slate-900 px-3 py-1.5 text-xs font-medium text-amber-200 hover:bg-amber-500/10"
          >
            <SlidersHorizontal className="h-3.5 w-3.5" />
            {showWhiteBox ? "收合白箱參數空間" : "展開白箱槓桿與風控軸邊界"}
            {showWhiteBox ? <ChevronUp className="h-3.5 w-3.5" /> : <ChevronDown className="h-3.5 w-3.5" />}
          </button>
        </div>

        {/* 白箱參數空間展開 */}
        {showWhiteBox && (
          <div className="mt-3 space-y-3 rounded-xl border border-white/10 bg-slate-950/65 p-3">
            <div className="grid grid-cols-1 gap-2 md:grid-cols-2 xl:grid-cols-4">
              {Object.entries(coreAxes).map(([k, ax]) => (
                <div key={k} className="rounded-lg border border-white/[0.08] bg-slate-900/70 p-2.5 text-xs">
                  <div className="mb-1.5 flex items-center justify-between gap-2">
                    <span className="truncate font-medium text-slate-200" title={CORE_AXIS_LABELS[k] || k}>
                      {CORE_AXIS_LABELS[k] || k}
                    </span>
                    <div className="inline-flex shrink-0 rounded border border-white/10 bg-slate-950 p-0.5 text-[10px]">
                      {(["evolve", "fixed", "disabled"] as AxisMode[]).map((m) => (
                        <button
                          key={m}
                          type="button"
                          onClick={() => updateCoreAxis(k, { mode: m })}
                          className={`rounded px-1.5 py-0.5 ${
                            ax.mode === m
                              ? m === "evolve"
                                ? "bg-amber-500/30 text-amber-100"
                                : m === "fixed"
                                  ? "bg-sky-500/30 text-sky-100"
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
                    <div className="grid grid-cols-3 gap-1">
                      <input
                        type="number"
                        step={ax.step}
                        title="下界"
                        className={smallInputClass}
                        value={ax.min}
                        onChange={(e) => updateCoreAxis(k, { min: Number(e.target.value) || 0 })}
                      />
                      <input
                        type="number"
                        step={ax.step}
                        title="上界"
                        className={smallInputClass}
                        value={ax.max}
                        onChange={(e) => updateCoreAxis(k, { max: Number(e.target.value) || 0 })}
                      />
                      <input
                        type="number"
                        step={0.01}
                        title="步長"
                        className={smallInputClass}
                        value={ax.step}
                        onChange={(e) => updateCoreAxis(k, { step: Math.max(0.01, Number(e.target.value) || 0.1) })}
                      />
                    </div>
                  ) : ax.mode === "fixed" ? (
                    <input
                      type="number"
                      step={ax.step}
                      className={smallInputClass}
                      value={ax.fixed}
                      onChange={(e) => updateCoreAxis(k, { fixed: Number(e.target.value) || 0 })}
                    />
                  ) : (
                    <div className="py-1 text-[11px] text-slate-500">已停用此自由度</div>
                  )}
                </div>
              ))}
            </div>

            {modelMode === "tri_regime_v1" && (
              <div className="border-t border-white/10 pt-3">
                <div className="mb-2 flex flex-wrap items-center justify-between gap-2 text-xs text-amber-200">
                  <span>三盤勢混合參數軸 (tri_regime_v1)</span>
                  <div className="flex items-center gap-3 text-[11px] text-slate-300">
                    <span>熊市強制模式 (bear_override_modes)：</span>
                    {[0, 1, 2].map((bm) => (
                      <label key={bm} className="inline-flex cursor-pointer items-center gap-1">
                        <input
                          type="checkbox"
                          checked={bearOverrideModes.includes(bm)}
                          onChange={() =>
                            setBearOverrideModes((prev) =>
                              prev.includes(bm) ? prev.filter((x) => x !== bm) : [...prev, bm]
                            )
                          }
                        />
                        {bm === 0 ? "0:正常混合" : bm === 1 ? "1:熊訊切換" : "2:極端反彈鎖定"}
                      </label>
                    ))}
                  </div>
                </div>
                <div className="grid grid-cols-1 gap-2 md:grid-cols-2 xl:grid-cols-4">
                  {Object.entries(triAxes).map(([k, ax]) => (
                    <div key={k} className="rounded-lg border border-white/[0.08] bg-slate-900/70 p-2.5 text-xs">
                      <div className="mb-1.5 flex items-center justify-between">
                        <span className="font-medium text-slate-200">{TRI_AXIS_LABELS[k] || k}</span>
                        <select
                          className="rounded border border-white/10 bg-slate-950 px-1 text-[10px] text-slate-200"
                          value={ax.mode}
                          onChange={(e) => updateTriAxis(k, { mode: e.target.value as AxisMode })}
                        >
                          <option value="evolve">演化</option>
                          <option value="fixed">固定</option>
                          <option value="disabled">停用</option>
                        </select>
                      </div>
                      {ax.mode === "evolve" ? (
                        <div className="grid grid-cols-3 gap-1">
                          <input
                            type="number"
                            step={ax.step}
                            className={smallInputClass}
                            value={ax.min}
                            onChange={(e) => updateTriAxis(k, { min: Number(e.target.value) || 0 })}
                          />
                          <input
                            type="number"
                            step={ax.step}
                            className={smallInputClass}
                            value={ax.max}
                            onChange={(e) => updateTriAxis(k, { max: Number(e.target.value) || 0 })}
                          />
                          <input
                            type="number"
                            step={0.01}
                            className={smallInputClass}
                            value={ax.step}
                            onChange={(e) => updateTriAxis(k, { step: Math.max(0.01, Number(e.target.value) || 0.05) })}
                          />
                        </div>
                      ) : (
                        <input
                          type="number"
                          step={ax.step}
                          disabled={ax.mode === "disabled"}
                          className={smallInputClass}
                          value={ax.fixed}
                          onChange={(e) => updateTriAxis(k, { fixed: Number(e.target.value) || 0 })}
                        />
                      )}
                    </div>
                  ))}
                </div>
              </div>
            )}
          </div>
        )}

        {startMut.isError && (
          <div className="mt-3 rounded-lg border border-rose-500/40 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
            {(startMut.error as Error)?.message || "啟動期貨搜尋失敗"}
          </div>
        )}
        {notice && (
          <div className="mt-3 flex items-center justify-between rounded-lg border border-amber-500/40 bg-amber-500/10 px-3 py-2 text-xs text-amber-200">
            <span>{notice}</span>
            <button type="button" className="text-amber-300 hover:underline" onClick={() => setNotice(null)}>
              關閉
            </button>
          </div>
        )}
      </Card>

      {/* 左側持久化任務列表 + 右側稽核與排行 */}
      <div className="grid grid-cols-1 gap-4 xl:grid-cols-12">
        <Card className="xl:col-span-4">
          <CardHeader>
            <CardTitle className="text-sm">期貨搜尋任務紀錄 ({tasks.length})</CardTitle>
            <button
              type="button"
              onClick={() => tasksQuery.refetch()}
              className="inline-flex items-center gap-1 text-xs text-slate-400 hover:text-slate-200"
            >
              <RefreshCw className="h-3.5 w-3.5" />
              重新整理
            </button>
          </CardHeader>
          <div className="max-h-[480px] space-y-2 overflow-y-auto pr-1">
            {tasks.length === 0 ? (
              <div className="rounded-lg border border-dashed border-white/10 p-4 text-center text-xs text-slate-400">
                尚無期貨搜尋紀錄，請點上方「啟動期貨搜尋」。
              </div>
            ) : (
              tasks.map((t) => {
                const isSelected = t.id === selectedTaskId;
                const isRunning = t.status === "running";
                const pct = t.total > 0 ? Math.min(100, Math.round((t.done / t.total) * 100)) : 0;
                return (
                  <div
                    key={t.id}
                    onClick={() => setSelectedTaskId(t.id)}
                    className={`cursor-pointer rounded-xl border p-3 transition ${
                      isSelected
                        ? "border-amber-400/60 bg-amber-500/10"
                        : "border-white/10 bg-slate-950/50 hover:border-white/20"
                    }`}
                  >
                    <div className="flex items-start justify-between gap-2">
                      <div className="min-w-0">
                        <div className="truncate text-xs font-semibold text-slate-100">{t.name}</div>
                        <div className="mt-0.5 text-[11px] text-slate-400">
                          {t.contract_type} ・ {t.model_mode} ・ 截斷{" "}
                          {t.train_cutoff_ms ? new Date(t.train_cutoff_ms).toISOString().slice(0, 10) : "-"}
                        </div>
                      </div>
                      <span
                        className={`shrink-0 rounded-full px-2 py-0.5 text-[10px] font-medium ${
                          t.status === "completed"
                            ? "bg-emerald-500/20 text-emerald-300"
                            : isRunning
                              ? "bg-amber-500/20 text-amber-300"
                              : "bg-slate-700 text-slate-300"
                        }`}
                      >
                        {t.status === "completed"
                          ? "已完成"
                          : isRunning
                            ? `運算中 ${pct}%`
                            : t.status === "cancelled"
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
                        {t.done}/{t.total}（達標 {t.qualified_count}）
                      </span>
                      <span className="font-mono text-amber-300">最佳 {t.best_score.toFixed(2)}</span>
                    </div>
                  </div>
                );
              })
            )}
          </div>
        </Card>

        <Card className="xl:col-span-8">
          {!activeTask ? (
            <div className="py-12 text-center text-sm text-slate-400">請從左側選擇一筆期貨搜尋任務檢視結果。</div>
          ) : (
            <div className="space-y-4">
              <div className="flex flex-wrap items-start justify-between gap-3 border-b border-white/10 pb-3">
                <div>
                  <div className="flex items-center gap-2">
                    <h3 className="text-base font-semibold text-slate-100">{activeTask.name}</h3>
                    {activeTask.status === "completed" && <CheckCircle2 className="h-4 w-4 text-emerald-400" />}
                    {activeTask.status === "cancelled" && <XCircle className="h-4 w-4 text-slate-400" />}
                  </div>
                  <div className="mt-1 text-xs text-slate-400">
                    合約 {activeTask.contract_type} ({activeTask.exec_mode}) ・ 引擎 {activeTask.model_mode} ・ Seed{" "}
                    {activeTask.seed} ・ 進度 {activeTask.done}/{activeTask.total}
                    {activeTask.phase ? ` ・ ${activeTask.phase}` : ""}
                    {activeTask.error_message ? ` ・ 錯誤：${activeTask.error_message}` : ""}
                  </div>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                  <Button size="sm" variant="ghost" onClick={() => applyTaskToForm(activeTask)}>
                    套用設定到上方
                  </Button>
                  {activeTask.status === "running" && (
                    <Button
                      size="sm"
                      variant="secondary"
                      icon={Square}
                      loading={cancelMut.isPending}
                      onClick={() => cancelMut.mutate(activeTask.id)}
                    >
                      中止
                    </Button>
                  )}
                  <Button
                    size="sm"
                    variant="ghost"
                    icon={Trash2}
                    loading={deleteMut.isPending}
                    onClick={() => deleteMut.mutate(activeTask.id)}
                  >
                    刪除
                  </Button>
                </div>
              </div>

              {activeTask.audit && (
                <div className="space-y-3">
                  <SearchAuditBanner audit={activeTask.audit} accent="amber" />
                  <SearchFormulaAndRejectPanel audit={activeTask.audit} />
                </div>
              )}

              {((activeTask.grid_coverage?.length ?? 0) > 0 || (activeTask.observations?.length ?? 0) > 0) && (
                <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
                  <SearchGridCoveragePanel axes={activeTask.grid_coverage} />
                  <SearchAllObservationsPlot
                    observations={activeTask.observations}
                    title={`期貨全試驗散點 (${activeTask.observations?.length ?? 0} 組含淘汰點)`}
                  />
                </div>
              )}

              {(activeTask.trace?.length ?? 0) > 0 && (
                <SearchTraceConsole trace={activeTask.trace} mode={activeTask.trace_mode ?? "summary"} />
              )}

              {activeTask.results && activeTask.results.length > 0 && (
                <div className="space-y-3">
                  {activeTask.results.map((cand) => {
                    const isExpanded = expandedRank === cand.rank;
                    const passB = cand.train.margin_call_days === 0 && cand.train.min_maint_ratio >= 1.0;
                    const splitRows = cand.splits
                      ? (["full", "train", "test"] as const)
                          .map((k) => {
                            const w = cand.splits?.[k];
                            if (!w) return null;
                            return {
                              key: k,
                              label: k === "full" ? "完整區間" : k === "train" ? "訓練集 (<截斷)" : "盲測盤 (事後揭露)",
                              w
                            };
                          })
                          .filter((x): x is { key: "full" | "train" | "test"; label: string; w: NonNullable<typeof x>["w"] } => x !== null)
                      : [];
                    return (
                      <Card key={cand.rank} className="border border-amber-400/25 bg-slate-950/60">
                        <CardHeader className="mb-2">
                          <div className="flex flex-wrap items-center gap-1.5">
                            <span className="rounded bg-amber-500/20 px-1.5 py-0.5 font-mono text-[10px] font-bold text-amber-200">
                              #{cand.rank}
                            </span>
                            <CardTitle className="text-sm text-slate-100">
                              評分 {cand.score.toFixed(2)} ・ TV={cand.sizing.target_vol_pct}% ・ 多上限{" "}
                              {cand.sizing.max_long_lev}x / 空上限 {cand.sizing.max_short_lev}x
                            </CardTitle>
                            <span
                              className={`rounded px-1.5 py-0.5 font-mono text-[10px] font-semibold ${
                                passB ? "bg-emerald-500/20 text-emerald-300" : "bg-rose-500/20 text-rose-300"
                              }`}
                            >
                              {passB ? "Option B 通過" : "追繳風險"} ・ MinMR {cand.train.min_maint_ratio.toFixed(2)}x ・{" "}
                              {cand.train.margin_call_days}d追繳
                            </span>
                            {cand.qualified ? (
                              <span className="rounded bg-teal-500/20 px-1.5 py-0.5 text-[10px] text-teal-200">達標</span>
                            ) : (
                              <span className="rounded bg-slate-800 px-1.5 py-0.5 text-[10px] text-slate-400">
                                {cand.reject_reason || "未達標"}
                              </span>
                            )}
                          </div>
                        </CardHeader>

                        <div className="mb-2 flex flex-wrap gap-1.5 font-mono text-[10px] text-slate-300">
                          <span className="rounded bg-slate-900 px-1.5 py-0.5">加碼={cand.sizing.pyramid_mult}</span>
                          <span className="rounded bg-slate-900 px-1.5 py-0.5">
                            DD降槓={cand.sizing.dd_gov_floor_pct ?? 0}%
                          </span>
                          <span className="rounded bg-slate-900 px-1.5 py-0.5">
                            DnVol煞車={cand.sizing.dn_vol_brake_pct}%
                          </span>
                          {(cand.sizing.intraday_trail_atr_mult ?? 0) > 0 && (
                            <span className="rounded bg-amber-500/15 px-1.5 py-0.5 text-amber-200">
                              盤中ATR停損={cand.sizing.intraday_trail_atr_mult}x
                            </span>
                          )}
                        </div>

                        {splitRows.length > 0 && (
                          <div className="mb-2.5 overflow-x-auto rounded-lg border border-white/10 bg-slate-950/75 p-2">
                            <table className="w-full text-right font-mono text-[11px]">
                              <thead>
                                <tr className="text-[10px] text-slate-500">
                                  <th className="py-0.5 pr-2 text-left font-sans">區間</th>
                                  <th className="py-0.5 pr-2">年化</th>
                                  <th className="py-0.5 pr-2">最大回撤</th>
                                  <th className="py-0.5 pr-2">Calmar</th>
                                  <th className="py-0.5 pr-2">均/峰槓桿</th>
                                  <th className="py-0.5 pr-2">最低維持率</th>
                                  <th className="py-0.5 pr-2">追繳天數</th>
                                  <th className="py-0.5">勝率 / 筆數</th>
                                </tr>
                              </thead>
                              <tbody>
                                {splitRows.map((row) => (
                                  <tr key={row.key} className="border-t border-white/5 text-slate-200">
                                    <td className="py-1 pr-2 text-left font-sans">
                                      <span className="font-medium text-slate-100">{row.label}</span>{" "}
                                      <span className="text-[10px] text-slate-500">
                                        {row.w.start_date}~{row.w.end_date}
                                      </span>
                                    </td>
                                    <td className="py-1 pr-2 font-semibold text-emerald-300">
                                      {fmtPct(row.w.annualized_return_pct)}
                                    </td>
                                    <td className="py-1 pr-2 text-rose-300">{row.w.max_drawdown_pct.toFixed(2)}%</td>
                                    <td className="py-1 pr-2 text-teal-300">{row.w.calmar_ratio.toFixed(2)}</td>
                                    <td className="py-1 pr-2 text-sky-300">
                                      {row.w.avg_float_lev.toFixed(2)}x / {row.w.peak_float_lev.toFixed(2)}x
                                    </td>
                                    <td
                                      className={`py-1 pr-2 font-semibold ${
                                        row.w.margin_call_days === 0 && row.w.min_maint_ratio >= 1.0
                                          ? "text-emerald-300"
                                          : "text-rose-400"
                                      }`}
                                    >
                                      {row.w.min_maint_ratio.toFixed(2)}x
                                    </td>
                                    <td className="py-1 pr-2 text-slate-300">{row.w.margin_call_days}d</td>
                                    <td className="py-1 text-slate-300">
                                      {row.w.win_rate_pct.toFixed(0)}% / {row.w.trade_count}
                                    </td>
                                  </tr>
                                ))}
                              </tbody>
                            </table>
                          </div>
                        )}

                        <div className="flex flex-wrap justify-end gap-2">
                          <Button
                            size="sm"
                            variant="ghost"
                            onClick={() => setExpandedRank(isExpanded ? null : cand.rank)}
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
                            onClick={() => onLoadConfigToBacktest(buildConfigFromCandidate(activeTask, cand))}
                          >
                            <Play className="mr-1 h-3.5 w-3.5" />
                            帶入策略回測
                          </Button>
                          <Button
                            size="sm"
                            disabled={saveStrategyMut.isPending || savedRanks[cand.rank]}
                            onClick={() => saveStrategyMut.mutate({ task: activeTask, cand })}
                          >
                            <BookmarkPlus className="mr-1 h-3.5 w-3.5" />
                            {savedRanks[cand.rank] ? "已存入期貨策略庫" : "存入期貨策略庫"}
                          </Button>
                        </div>

                        {isExpanded && (
                          <div className="mt-3">
                            <CandidateAuditDetails
                              payload={cand}
                              onVerify={() => verifyMut.mutate({ id: activeTask.id, rank: cand.rank })}
                              verifyLoading={verifyingRank === cand.rank && verifyMut.isPending}
                              verifyResult={verifyResults[cand.rank] ?? null}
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
