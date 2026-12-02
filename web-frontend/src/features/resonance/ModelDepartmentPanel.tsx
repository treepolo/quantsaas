import { useEffect, useMemo, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Award, CheckCircle2, Database, FlaskConical, Layers, Play, RefreshCw, Sparkles, Trash2, Trophy } from "lucide-react";
import {
  formatUnderwaterDuration,
  loadStoredStd4Cache,
  resonanceApi,
  saveStoredStd4Cache,
  STANDARD_4_BENCHMARKS,
  type ResonanceParams,
  type ResonanceSavedModel,
  type ResonanceSummary
} from "../../shared/services/resonance";
import type { MarketChartSource } from "../../shared/services/marketData";
import { Button } from "../../shared/ui/Button";
import { Card, CardDescription, CardHeader, CardTitle } from "../../shared/ui/Card";
import { ResonanceSearchPanel } from "./ResonanceSearchAndModels";

function fmtPct(v?: number, signed = true) {
  if (v === undefined || !Number.isFinite(v)) return "-";
  return `${signed && v > 0 ? "+" : ""}${v.toFixed(2)}%`;
}

const modeLabelMap: Record<string, string> = {
  combined: "左右合一",
  right_only: "純右側",
  left_only: "純左側",
  adaptive_swing: "波動自適應",
  dual_engine: "原版雙引擎(50/50)",
  dual_engine_or: "OR融合雙引擎(100%)",
  dual_engine_fast: "OR融合+EMA20快進(W1)",
  dual_engine_max_wave: "OR融合+EMA10+全IBS(W6)",
  dual_engine_v2: "雙引擎V2(牛加熊空)",
  tri_core: "三核多空(S3/S5)",
  bear_swing: "熊市波段多空(B2)",
  dual_engine_shield: "低回撤盾(實驗)",
  universal_shield: "普適波動熊盾"
};

type BenchmarkRefStats = {
  bh1Ann: number;
  bh1DD: number;
  levAnn: number;
  levDD: number;
};

type WaveEfficiencyStats = {
  upWaveCapturePct: number;
  downWaveRetPct: number;
  investedPct: number;
  inMarketCagrPct: number;
};

type FourMarketEvalRow = {
  key: string;
  label: string;
  train?: ResonanceSummary;
  test?: ResonanceSummary;
  trainRef?: BenchmarkRefStats;
  testRef?: BenchmarkRefStats;
  trainWave?: WaveEfficiencyStats;
  testWave?: WaveEfficiencyStats;
  error?: string;
};

type ModelFourMarketEval = {
  rows: FourMarketEvalRow[];
  avgTrainAnn: number;
  avgTestAnn: number;
  avgTestDD: number;
  avgTestCalmar: number;
  maxTestUWDays: number;
  maxTestUWBars: number;
  maxTestUWOngoing: boolean;
  refTrain1xAnn: number;
  refTest1xAnn: number;
  refTest1xDD: number;
  refTrainLevAnn: number;
  refTestLevAnn: number;
  refTestLevDD: number;
  avgTrainUpWavePct: number;
  avgTestUpWavePct: number;
  avgTestDownWavePct: number;
  avgTestInvestedPct: number;
  avgTestInMarketCagr: number;
};

function calcWaveAndEfficiency(
  equity: Array<{ time_ms: number; equity: number; buy_hold_equity: number; lev_buy_hold_equity?: number; weight_pct?: number; position: number }>,
  leverage: number
): WaveEfficiencyStats {
  const n = equity.length;
  if (n < 10) {
    return { upWaveCapturePct: 0, downWaveRetPct: 0, investedPct: 0, inMarketCagrPct: 0 };
  }
  // 1) Invested% & In-Market CAGR
  let wtSum = 0;
  for (let i = 0; i < n; i++) {
    const w = equity[i].weight_pct !== undefined && equity[i].weight_pct! > 0
      ? Math.min(100, Math.abs(equity[i].weight_pct!))
      : equity[i].position !== 0
        ? 100
        : 0;
    wtSum += w;
  }
  const investedPct = wtSum / n;
  const years = Math.max(0.05, (equity[n - 1].time_ms - equity[0].time_ms) / (365.25 * 24 * 3600 * 1000));
  const finalMult = equity[n - 1].equity / Math.max(1e-6, equity[0].equity);
  const invYears = Math.max(0.1, years * Math.max(0.05, investedPct / 100));
  const inMarketCagrPct = finalMult > 0 ? (Math.pow(finalMult, 1 / invYears) - 1) * 100 : -100;

  // 2) Objective ZigZag chart swing-low <-> swing-high waves
  const revPct = leverage >= 2 ? 0.35 : 0.15;
  const px = equity.map((pt) => (pt.lev_buy_hold_equity && pt.lev_buy_hold_equity > 0 ? pt.lev_buy_hold_equity : pt.buy_hold_equity));
  const pivots: Array<{ idx: number; kind: "L" | "H"; price: number }> = [];
  let mode = 0;
  let hiI = 0, hiP = px[0];
  let loI = 0, loP = px[0];
  for (let i = 1; i < n; i++) {
    const p = px[i];
    if (mode === 0) {
      if (p >= loP * (1 + revPct)) {
        pivots.push({ idx: loI, kind: "L", price: loP });
        mode = 1; hiI = i; hiP = p;
      } else if (p <= hiP * (1 - revPct)) {
        pivots.push({ idx: hiI, kind: "H", price: hiP });
        mode = -1; loI = i; loP = p;
      } else {
        if (p > hiP) { hiI = i; hiP = p; }
        if (p < loP) { loI = i; loP = p; }
      }
    } else if (mode === 1) {
      if (p > hiP) { hiI = i; hiP = p; }
      else if (p <= hiP * (1 - revPct)) {
        pivots.push({ idx: hiI, kind: "H", price: hiP });
        mode = -1; loI = i; loP = p;
      }
    } else {
      if (p < loP) { loI = i; loP = p; }
      else if (p >= loP * (1 + revPct)) {
        pivots.push({ idx: loI, kind: "L", price: loP });
        mode = 1; hiI = i; hiP = p;
      }
    }
  }
  if (mode === 1 && (pivots.length === 0 || pivots[pivots.length - 1].idx !== hiI)) {
    pivots.push({ idx: hiI, kind: "H", price: hiP });
  } else if (mode === -1 && (pivots.length === 0 || pivots[pivots.length - 1].idx !== loI)) {
    pivots.push({ idx: loI, kind: "L", price: loP });
  }

  let upSum = 0, upCnt = 0;
  let dnSum = 0, dnCnt = 0;
  for (let k = 0; k < pivots.length - 1; k++) {
    const a = pivots[k];
    const b = pivots[k + 1];
    const bhMult = b.price / Math.max(1e-9, a.price);
    const stMult = equity[b.idx].equity / Math.max(1e-9, equity[a.idx].equity);
    if (a.kind === "L" && b.kind === "H" && bhMult > 1 + revPct) {
      upSum += (Math.log(Math.max(0.01, stMult)) / Math.log(bhMult)) * 100;
      upCnt++;
    } else if (a.kind === "H" && b.kind === "L" && bhMult < 1 - revPct) {
      dnSum += (stMult - 1) * 100;
      dnCnt++;
    }
  }
  return {
    upWaveCapturePct: upCnt > 0 ? upSum / upCnt : 0,
    downWaveRetPct: dnCnt > 0 ? dnSum / dnCnt : 0,
    investedPct,
    inMarketCagrPct
  };
}

function calcBenchRef(res: { summary: ResonanceSummary; equity: { time_ms: number }[] }): BenchmarkRefStats {
  const eq = res.equity ?? [];
  const years =
    eq.length >= 2 ? Math.max(0.05, (eq[eq.length - 1].time_ms - eq[0].time_ms) / (365.25 * 24 * 3600 * 1000)) : 0;
  const ann = (totPct: number) => {
    if (years <= 0.05) return 0;
    const mult = 1 + totPct / 100;
    if (mult <= 0) return -100;
    return (Math.pow(mult, 1 / years) - 1) * 100;
  };
  const bh1Ann = ann(res.summary.buy_hold_return_pct);
  const levRet = res.summary.lev_buy_hold_return_pct ?? res.summary.buy_hold_return_pct;
  const levAnn = ann(levRet);
  return {
    bh1Ann,
    bh1DD: res.summary.buy_hold_max_drawdown_pct,
    levAnn,
    levDD: res.summary.lev_buy_hold_max_drawdown_pct ?? res.summary.buy_hold_max_drawdown_pct
  };
}

const TRAIN_END_MS = Date.UTC(2015, 11, 31, 23, 59, 59, 999);
const TEST_START_MS = Date.UTC(2016, 0, 1, 0, 0, 0, 0);

export function ModelDepartmentPanel({
  department,
  selectedSource,
  availableSources,
  baseParams,
  startTimeMs,
  endTimeMs,
  onInspectBacktest,
  onSendToStrategyBacktest,
  onAddCompare
}: {
  department: "terminal" | "ingredient";
  selectedSource: MarketChartSource | null;
  availableSources: MarketChartSource[];
  baseParams: ResonanceParams;
  startTimeMs?: number;
  endTimeMs?: number;
  onInspectBacktest: (params: ResonanceParams, sourceOverride?: { instrument_id: string; version_id: number; interval: string }) => void;
  onSendToStrategyBacktest: (model: ResonanceSavedModel) => void;
  onAddCompare: (label: string, params: ResonanceParams) => void;
}) {
  const qc = useQueryClient();
  const [subTab, setSubTab] = useState<"library" | "method">("library");
  const [editingMetaId, setEditingMetaId] = useState<number | null>(null);
  const [editSourceMethod, setEditSourceMethod] = useState("");
  const [editStrategyNeed, setEditStrategyNeed] = useState("");
  const [ingredientGoal, setIngredientGoal] = useState("高進攻滿載型（單標的盡可能賺滿，交由策略層統一削減風險）");

  // Standard 4-market live benchmark evaluation state (persisted in localStorage — zero redundant recompute!)
  const [fourMarketEvals, setFourMarketEvals] = useState<Record<number, ModelFourMarketEval>>(() => {
    const cached = loadStoredStd4Cache();
    return (cached?.evals as Record<number, ModelFourMarketEval>) ?? {};
  });
  const [evalRunning, setEvalRunning] = useState(false);
  const [evalProgress, setEvalProgress] = useState("");
  const [leaderboardMode, setLeaderboardMode] = useState<"cagr" | "wave">("cagr");
  const [championId, setChampionId] = useState<number | null>(() => loadStoredStd4Cache()?.championId ?? null);
  const [cachedAt, setCachedAt] = useState<string | null>(() => loadStoredStd4Cache()?.updatedAt ?? null);
  const autoRanRef = useRef(false);

  const modelsQuery = useQuery({
    queryKey: ["resonance-models"],
    queryFn: () => resonanceApi.listModels()
  });

  const updateMetaMut = useMutation({
    mutationFn: (payload: {
      id: number;
      roles?: Array<"terminal" | "ingredient">;
      source_method?: string;
      strategy_need?: string;
    }) =>
      resonanceApi.updateModel(payload.id, {
        roles: payload.roles,
        source_method: payload.source_method,
        strategy_need: payload.strategy_need
      }),
    onSuccess: () => {
      setEditingMetaId(null);
      qc.invalidateQueries({ queryKey: ["resonance-models"] });
    }
  });

  const deleteMut = useMutation({
    mutationFn: (id: number) => resonanceApi.deleteModel(id),
    onSuccess: () => qc.invalidateQueries({ queryKey: ["resonance-models"] })
  });

  const allModels = modelsQuery.data?.items ?? [];

  const visibleModels = useMemo(() => {
    return allModels.filter((m) => {
      const roles = m.roles && m.roles.length > 0 ? m.roles : ["terminal"];
      return roles.includes(department);
    });
  }, [allModels, department]);

  // Match the 4 standard benchmark sources from availableSources
  const benchmarkSources = useMemo(() => {
    return STANDARD_4_BENCHMARKS.map((bm) => {
      const src = availableSources.find((s) => bm.match(s.instrument.symbol, s.instrument.id));
      return { ...bm, source: src ?? null };
    });
  }, [availableSources]);

  const handleRunStandard4Benchmark = async () => {
    if (allModels.length === 0) return;
    setEvalRunning(true);
    const out: Record<number, ModelFourMarketEval> = {};
    try {
      for (let mi = 0; mi < allModels.length; mi++) {
        const m = allModels[mi];
        setEvalProgress(`正在以標準四市驗收 (${mi + 1}/${allModels.length})：${m.name}`);
        const lev = m.params.long_leverage || 1;
        const rows: FourMarketEvalRow[] = await Promise.all(
          benchmarkSources.map(async (bm) => {
            if (!bm.source) {
              return { key: bm.key, label: bm.label, error: "缺少行情" };
            }
            try {
              const [trRes, teRes] = await Promise.all([
                resonanceApi.backtest({
                  instrument_id: bm.source.instrument.id,
                  version_id: bm.source.version_id || 0,
                  interval: "1d",
                  end_time_ms: TRAIN_END_MS,
                  params: m.params
                }),
                resonanceApi.backtest({
                  instrument_id: bm.source.instrument.id,
                  version_id: bm.source.version_id || 0,
                  interval: "1d",
                  start_time_ms: TEST_START_MS,
                  params: m.params
                })
              ]);
              return {
                key: bm.key,
                label: bm.label,
                train: trRes.summary,
                test: teRes.summary,
                trainRef: calcBenchRef(trRes),
                testRef: calcBenchRef(teRes),
                trainWave: calcWaveAndEfficiency(trRes.equity ?? [], lev),
                testWave: calcWaveAndEfficiency(teRes.equity ?? [], lev)
              };
            } catch (e) {
              return { key: bm.key, label: bm.label, error: e instanceof Error ? e.message : "失敗" };
            }
          })
        );
        const validTrain = rows.filter((r) => r.train);
        const validTest = rows.filter((r) => r.test);
        const avgTrainAnn =
          validTrain.length > 0 ? validTrain.reduce((s, r) => s + (r.train?.annualized_return_pct ?? 0), 0) / validTrain.length : 0;
        const avgTestAnn =
          validTest.length > 0 ? validTest.reduce((s, r) => s + (r.test?.annualized_return_pct ?? 0), 0) / validTest.length : 0;
        const avgTestDD =
          validTest.length > 0 ? validTest.reduce((s, r) => s + (r.test?.max_drawdown_pct ?? 0), 0) / validTest.length : 0;
        const avgTestCalmar =
          validTest.length > 0 ? validTest.reduce((s, r) => s + (r.test?.calmar_ratio ?? 0), 0) / validTest.length : 0;
        let maxTestUWDays = 0;
        let maxTestUWBars = 0;
        let maxTestUWOngoing = false;
        for (const r of validTest) {
          const d = r.test?.max_underwater_days ?? 0;
          if (d > maxTestUWDays) {
            maxTestUWDays = d;
            maxTestUWBars = r.test?.max_underwater_bars ?? 0;
            maxTestUWOngoing = Boolean(r.test?.max_underwater_ongoing);
          }
        }
        const refTrain1xAnn =
          validTrain.length > 0 ? validTrain.reduce((s, r) => s + (r.trainRef?.bh1Ann ?? 0), 0) / validTrain.length : 0;
        const refTest1xAnn =
          validTest.length > 0 ? validTest.reduce((s, r) => s + (r.testRef?.bh1Ann ?? 0), 0) / validTest.length : 0;
        const refTest1xDD =
          validTest.length > 0 ? validTest.reduce((s, r) => s + (r.testRef?.bh1DD ?? 0), 0) / validTest.length : 0;
        const refTrainLevAnn =
          validTrain.length > 0 ? validTrain.reduce((s, r) => s + (r.trainRef?.levAnn ?? 0), 0) / validTrain.length : 0;
        const refTestLevAnn =
          validTest.length > 0 ? validTest.reduce((s, r) => s + (r.testRef?.levAnn ?? 0), 0) / validTest.length : 0;
        const refTestLevDD =
          validTest.length > 0 ? validTest.reduce((s, r) => s + (r.testRef?.levDD ?? 0), 0) / validTest.length : 0;
        const avgTrainUpWavePct =
          validTrain.length > 0 ? validTrain.reduce((s, r) => s + (r.trainWave?.upWaveCapturePct ?? 0), 0) / validTrain.length : 0;
        const avgTestUpWavePct =
          validTest.length > 0 ? validTest.reduce((s, r) => s + (r.testWave?.upWaveCapturePct ?? 0), 0) / validTest.length : 0;
        const avgTestDownWavePct =
          validTest.length > 0 ? validTest.reduce((s, r) => s + (r.testWave?.downWaveRetPct ?? 0), 0) / validTest.length : 0;
        const avgTestInvestedPct =
          validTest.length > 0 ? validTest.reduce((s, r) => s + (r.testWave?.investedPct ?? 0), 0) / validTest.length : 0;
        const avgTestInMarketCagr =
          validTest.length > 0 ? validTest.reduce((s, r) => s + (r.testWave?.inMarketCagrPct ?? 0), 0) / validTest.length : 0;
        out[m.id] = {
          rows,
          avgTrainAnn,
          avgTestAnn,
          avgTestDD,
          avgTestCalmar,
          maxTestUWDays,
          maxTestUWBars,
          maxTestUWOngoing,
          refTrain1xAnn,
          refTest1xAnn,
          refTest1xDD,
          refTrainLevAnn,
          refTestLevAnn,
          refTestLevDD,
          avgTrainUpWavePct,
          avgTestUpWavePct,
          avgTestDownWavePct,
          avgTestInvestedPct,
          avgTestInMarketCagr
        };
      }
      setFourMarketEvals(out);
      // Auto-select #1 Champion by combined Standard-4 Train + Test avg annualized return
      const rankedIds = Object.entries(out)
        .sort((a, b) => (b[1].avgTrainAnn + b[1].avgTestAnn) - (a[1].avgTrainAnn + a[1].avgTestAnn))
        .map(([idStr]) => Number(idStr));
      const nextChamp = rankedIds.length > 0 ? rankedIds[0] : null;
      setChampionId(nextChamp);
      saveStoredStd4Cache(out, nextChamp);
      setCachedAt(new Date().toISOString());
    } finally {
      setEvalRunning(false);
      setEvalProgress("");
    }
  };

  // Auto-run ONLY if cache is missing any model (applies to BOTH terminal & ingredient tabs!)
  useEffect(() => {
    if (
      subTab === "library" &&
      !autoRanRef.current &&
      !evalRunning &&
      allModels.length > 0 &&
      benchmarkSources.every((b) => b.source !== null)
    ) {
      const hasAllCached = allModels.every((m) => Boolean(fourMarketEvals[m.id]));
      if (!hasAllCached) {
        autoRanRef.current = true;
        void handleRunStandard4Benchmark();
      }
    }
  }, [subTab, allModels, benchmarkSources, fourMarketEvals, evalRunning]);

  const rankedModels = useMemo(() => {
    if (department !== "terminal" || Object.keys(fourMarketEvals).length === 0) {
      return visibleModels;
    }
    return [...visibleModels].sort((a, b) => {
      const ea = fourMarketEvals[a.id];
      const eb = fourMarketEvals[b.id];
      if (!ea && !eb) return 0;
      if (!ea) return 1;
      if (!eb) return -1;
      if (leaderboardMode === "wave") {
        return ((eb.avgTrainUpWavePct ?? 0) + (eb.avgTestUpWavePct ?? 0)) - ((ea.avgTrainUpWavePct ?? 0) + (ea.avgTestUpWavePct ?? 0));
      }
      return (eb.avgTrainAnn + eb.avgTestAnn) - (ea.avgTrainAnn + ea.avgTestAnn);
    });
  }, [department, visibleModels, fourMarketEvals, leaderboardMode]);

  const toggleRole = (m: ResonanceSavedModel, role: "terminal" | "ingredient") => {
    const cur = new Set<"terminal" | "ingredient">(m.roles && m.roles.length > 0 ? m.roles : ["terminal"]);
    if (cur.has(role)) {
      if (cur.size === 1) return; // keep at least one role
      cur.delete(role);
    } else {
      cur.add(role);
    }
    updateMetaMut.mutate({ id: m.id, roles: Array.from(cur) });
  };

  const isTerminal = department === "terminal";

  return (
    <div className="space-y-4">
      {/* 部門頂部說明與二分子分頁（成品庫 vs 產出方法，嚴格分離） */}
      <Card>
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <div className="flex items-center gap-2 text-sm font-semibold text-slate-100">
              {isTerminal ? <Award className="h-4 w-4 text-teal-400" /> : <Layers className="h-4 w-4 text-amber-400" />}
              {isTerminal ? "終端模型部門（單標的獨立實戰）" : "策略原料模型部門（服務跨標的調度策略）"}
            </div>
            <p className="mt-1 text-xs text-slate-400">
              {isTerminal
                ? "此部門專注於「單一標的直接實戰」的終端成品與產出方法。晉級基準：EWT / QQQ / SPY / ^SOX 四市（2000~今完整無時差）在訓練集 (<2016) 與測驗集 (2016~今) 年化皆勝過當前冠軍。"
                : "此部門專注於「供給跨標的策略調度」的原料模型（含專用原料與兼任終端模型）。不套用終端晉級門檻，重點標明來源方法、單標的原始表現與服務的策略需求。"}
            </p>
          </div>
          <div className="inline-flex rounded-xl border border-white/10 bg-slate-950/75 p-1">
            <button
              type="button"
              onClick={() => setSubTab("library")}
              className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
                subTab === "library"
                  ? isTerminal
                    ? "bg-teal-500/20 text-teal-200 border border-teal-400/40"
                    : "bg-amber-500/20 text-amber-200 border border-amber-400/40"
                  : "text-slate-400 hover:text-slate-200"
              }`}
            >
              <Database className="h-3.5 w-3.5" />
              {isTerminal ? `終端成品庫 (${visibleModels.length})` : `原料模型庫 (${visibleModels.length})`}
            </button>
            <button
              type="button"
              onClick={() => setSubTab("method")}
              className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
                subTab === "method"
                  ? isTerminal
                    ? "bg-teal-500/20 text-teal-200 border border-teal-400/40"
                    : "bg-amber-500/20 text-amber-200 border border-amber-400/40"
                  : "text-slate-400 hover:text-slate-200"
              }`}
            >
              <FlaskConical className="h-3.5 w-3.5" />
              {isTerminal ? "終端產出方法" : "原料產出方法"}
            </button>
          </div>
        </div>
      </Card>

      {/* 子分頁 B：產出方法（終端方法與原料方法完全獨立！） */}
      {subTab === "method" && (
        <div className="space-y-3">
          {!isTerminal && (
            <Card className="border-amber-500/25 bg-amber-500/5">
              <div className="flex flex-wrap items-center justify-between gap-2">
                <div className="text-xs font-medium text-amber-200">
                  原料設計目標（先鎖定要補齊的策略缺口，再於下方跑搜尋／實驗）：
                </div>
                <select
                  className="h-8 rounded-lg border border-amber-400/30 bg-slate-950/80 px-2.5 text-xs text-amber-100 outline-none"
                  value={ingredientGoal}
                  onChange={(e) => setIngredientGoal(e.target.value)}
                >
                  <option value="高進攻滿載型（單標的盡可能賺滿，交由策略層統一削減風險）">
                    高進攻滿載型（單標的盡可能賺滿，交由策略層削風險）
                  </option>
                  <option value="純空／熊市對沖型（專補多頭策略在深熊期的回撤與水下期）">
                    純空／熊市對沖型（專補深熊期回撤與水下期）
                  </option>
                  <option value="震盪均值回歸型（專補盤整市場的橫盤水下期）">
                    震盪均值回歸型（專補盤整市場橫盤水下期）
                  </option>
                  <option value="低波動穩健底倉型（拉低組合整體波動與回撤）">
                    低波動穩健底倉型（拉低組合整體波動與回撤）
                  </option>
                </select>
              </div>
            </Card>
          )}
          <ResonanceSearchPanel
            selectedSource={selectedSource}
            availableSources={availableSources}
            baseParams={baseParams}
            startTimeMs={startTimeMs}
            endTimeMs={endTimeMs}
            onInspectBacktest={(p) => onInspectBacktest(p)}
            onAddCompare={onAddCompare}
          />
        </div>
      )}

      {/* 子分頁 A：成品庫 / 原料庫 */}
      {subTab === "library" && (
        <div className="space-y-4">
          {/* 終端部門專屬：標準四市基準同步驗收列 */}
          {isTerminal && (
            <Card className="border-teal-500/25 bg-teal-500/5">
              <div className="flex flex-wrap items-center justify-between gap-3">
                <div>
                  <div className="text-xs font-semibold text-teal-200">
                    終端成品四市晉級基準：
                    {benchmarkSources.map((b) => (
                      <span
                        key={b.key}
                        className={`ml-1.5 inline-flex rounded px-1.5 py-0.5 font-mono text-[11px] ${
                          b.source ? "bg-teal-500/20 text-teal-200" : "bg-rose-500/20 text-rose-300"
                        }`}
                      >
                        {b.key} {b.source ? "✓" : "缺資料"}
                      </span>
                    ))}
                  </div>
                  <div className="mt-1 text-[11px] text-slate-400">
                    判斷規則：4 個基準標的在「訓練集 (&lt;2016)」與「測驗集 (2016~今)」共 8 項年化報酬率全部勝過當前冠軍，才符合正式晉級標準。
                  </div>
                </div>
                <div className="flex flex-wrap items-center gap-2">
                    <Button size="sm" onClick={handleRunStandard4Benchmark} disabled={evalRunning || visibleModels.length === 0}>
                    <Play className="mr-1 h-3.5 w-3.5" />
                    {evalRunning ? "四市驗收中..." : cachedAt ? "重新計算四市排行" : "一鍵四市訓練＋測驗集實測比對"}
                  </Button>
                  <Button size="sm" variant="secondary" onClick={() => modelsQuery.refetch()}>
                    <RefreshCw className="mr-1 h-3.5 w-3.5" />
                    重新整理
                  </Button>
                </div>
              </div>
              {evalProgress && <div className="mt-2 text-xs text-teal-300">{evalProgress}</div>}

              {/* 四市績效冠軍總覽排行榜（支援切換年化報酬 / 上漲波捕捉%排行） */}
              {Object.keys(fourMarketEvals).length > 0 && (
                <div className="mt-3 overflow-x-auto rounded-lg border border-teal-500/25 bg-slate-950/80 p-2.5">
                  <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-1.5 text-xs font-semibold text-amber-300">
                      <Trophy className="h-3.5 w-3.5" />
                      {leaderboardMode === "cagr"
                        ? "標準四市績效排行榜（依訓練＋測驗四市均年化排序）"
                        : "標準四市波段捕捉排行榜（依訓練＋測驗 ZigZag 上漲波捕捉%排序）"}
                    </div>
                    <div className="inline-flex rounded-lg border border-white/10 bg-slate-900/90 p-0.5 text-[11px]">
                      <button
                        type="button"
                        onClick={() => setLeaderboardMode("cagr")}
                        className={`rounded-md px-2.5 py-0.5 font-medium transition ${
                          leaderboardMode === "cagr"
                            ? "bg-teal-500/25 text-teal-200 border border-teal-400/40"
                            : "text-slate-400 hover:text-slate-200"
                        }`}
                      >
                        年化報酬率
                      </button>
                      <button
                        type="button"
                        onClick={() => setLeaderboardMode("wave")}
                        className={`rounded-md px-2.5 py-0.5 font-medium transition ${
                          leaderboardMode === "wave"
                            ? "bg-sky-500/25 text-sky-200 border border-sky-400/40"
                            : "text-slate-400 hover:text-slate-200"
                        }`}
                      >
                        上漲波捕捉%
                      </button>
                    </div>
                  </div>
                  <table className="w-full text-left font-mono text-[11px]">
                    <thead className="border-b border-white/10 text-slate-400">
                      {leaderboardMode === "cagr" ? (
                        <tr>
                          <th className="py-1 pr-2">名次</th>
                          <th className="py-1 pr-2 font-sans">模型</th>
                          <th className="py-1 pr-2 text-right">四市訓練均年化</th>
                          <th className="py-1 pr-2 text-right">四市測驗均年化</th>
                          <th className="py-1 pr-2 text-right text-sky-300">測驗上漲波捕捉%</th>
                          <th className="py-1 pr-2 text-right">測驗均最大回撤</th>
                          <th className="py-1 text-right">測驗最長水下</th>
                        </tr>
                      ) : (
                        <tr>
                          <th className="py-1 pr-2">名次</th>
                          <th className="py-1 pr-2 font-sans">模型</th>
                          <th className="py-1 pr-2 text-right text-sky-300">訓練上漲波捕捉%</th>
                          <th className="py-1 pr-2 text-right text-sky-200">測驗上漲波捕捉%</th>
                          <th className="py-1 pr-2 text-right">測驗在場年化效率</th>
                          <th className="py-1 pr-2 text-right">下跌波段均報</th>
                          <th className="py-1 text-right">持倉 / 閒置%</th>
                        </tr>
                      )}
                    </thead>
                    <tbody className="divide-y divide-white/5">
                      {rankedModels.map((m, idx) => {
                        const ev = fourMarketEvals[m.id];
                        if (!ev) return null;
                        const isChamp = leaderboardMode === "cagr" ? m.id === championId : idx === 0;
                        return (
                          <tr key={m.id} className={isChamp ? "bg-amber-500/10 text-amber-100" : "text-slate-200"}>
                            <td className="py-1.5 pr-2 font-bold">
                              {leaderboardMode === "cagr"
                                ? isChamp
                                  ? "🏆 #1 冠軍"
                                  : `#${idx + 1}`
                                : idx === 0
                                  ? "🌊 #1 波段王"
                                  : `#${idx + 1}`}
                            </td>
                            <td className="py-1.5 pr-2 font-sans font-medium">{m.name}</td>
                            {leaderboardMode === "cagr" ? (
                              <>
                                <td className="py-1.5 pr-2 text-right text-emerald-300">{fmtPct(ev.avgTrainAnn)}</td>
                                <td className="py-1.5 pr-2 text-right font-semibold text-teal-300">{fmtPct(ev.avgTestAnn)}</td>
                                <td className="py-1.5 pr-2 text-right text-sky-300">{(ev.avgTestUpWavePct ?? 0).toFixed(1)}%</td>
                                <td className="py-1.5 pr-2 text-right text-rose-300">{ev.avgTestDD.toFixed(1)}%</td>
                                <td className="py-1.5 text-right text-amber-300">
                                  {formatUnderwaterDuration(ev.maxTestUWDays, ev.maxTestUWBars, ev.maxTestUWOngoing)}
                                </td>
                              </>
                            ) : (
                              <>
                                <td className="py-1.5 pr-2 text-right text-sky-300">{(ev.avgTrainUpWavePct ?? 0).toFixed(1)}%</td>
                                <td className="py-1.5 pr-2 text-right font-semibold text-sky-200">{(ev.avgTestUpWavePct ?? 0).toFixed(1)}%</td>
                                <td className="py-1.5 pr-2 text-right text-emerald-300">{fmtPct(ev.avgTestInMarketCagr)}</td>
                                <td
                                  className={`py-1.5 pr-2 text-right ${
                                    (ev.avgTestDownWavePct ?? 0) >= 0 ? "text-emerald-300" : "text-rose-300"
                                  }`}
                                >
                                  {fmtPct(ev.avgTestDownWavePct)}
                                </td>
                                <td className="py-1.5 text-right text-amber-200">
                                  {(ev.avgTestInvestedPct ?? 0).toFixed(0)}% / {(100 - (ev.avgTestInvestedPct ?? 0)).toFixed(0)}%
                                </td>
                              </>
                            )}
                          </tr>
                        );
                      })}
                      {/* 基準對照列：1x 原型四市買持 & 3x 槓桿四市買持 */}
                      {(() => {
                        const ref3x = rankedModels.find((m) => (m.params.long_leverage ?? 1) >= 2.5 && fourMarketEvals[m.id]);
                        const refAny = ref3x ? fourMarketEvals[ref3x.id] : Object.values(fourMarketEvals)[0];
                        if (!refAny) return null;
                        return (
                          <>
                            <tr className="border-t border-white/15 bg-slate-900/70 text-slate-400">
                              <td className="py-1.5 pr-2 font-sans">對照基準</td>
                              <td className="py-1.5 pr-2 font-sans">1x 原型買進持有（四市平均）</td>
                              {leaderboardMode === "cagr" ? (
                                <>
                                  <td className="py-1.5 pr-2 text-right">{fmtPct(refAny.refTrain1xAnn)}</td>
                                  <td className="py-1.5 pr-2 text-right">{fmtPct(refAny.refTest1xAnn)}</td>
                                  <td className="py-1.5 pr-2 text-right">100.0%</td>
                                  <td className="py-1.5 pr-2 text-right">{refAny.refTest1xDD.toFixed(1)}%</td>
                                  <td className="py-1.5 text-right">-</td>
                                </>
                              ) : (
                                <>
                                  <td className="py-1.5 pr-2 text-right">100.0%</td>
                                  <td className="py-1.5 pr-2 text-right">100.0%</td>
                                  <td className="py-1.5 pr-2 text-right">{fmtPct(refAny.refTest1xAnn)}</td>
                                  <td className="py-1.5 pr-2 text-right">-</td>
                                  <td className="py-1.5 text-right">100% / 0%</td>
                                </>
                              )}
                            </tr>
                            {ref3x && (
                              <tr className="bg-slate-900/70 text-purple-300/90">
                                <td className="py-1.5 pr-2 font-sans">對照基準</td>
                                <td className="py-1.5 pr-2 font-sans">3x 槓桿買進持有（四市平均）</td>
                                {leaderboardMode === "cagr" ? (
                                  <>
                                    <td className="py-1.5 pr-2 text-right">{fmtPct(refAny.refTrainLevAnn)}</td>
                                    <td className="py-1.5 pr-2 text-right">{fmtPct(refAny.refTestLevAnn)}</td>
                                    <td className="py-1.5 pr-2 text-right">100.0%</td>
                                    <td className="py-1.5 pr-2 text-right">{refAny.refTestLevDD.toFixed(1)}%</td>
                                    <td className="py-1.5 text-right">-</td>
                                  </>
                                ) : (
                                  <>
                                    <td className="py-1.5 pr-2 text-right">100.0%</td>
                                    <td className="py-1.5 pr-2 text-right">100.0%</td>
                                    <td className="py-1.5 pr-2 text-right">{fmtPct(refAny.refTestLevAnn)}</td>
                                    <td className="py-1.5 pr-2 text-right">-</td>
                                    <td className="py-1.5 text-right">100% / 0%</td>
                                  </>
                                )}
                              </tr>
                            )}
                          </>
                        );
                      })()}
                    </tbody>
                  </table>
                </div>
              )}
            </Card>
          )}

          {/* 模型卡片清單 */}
          {rankedModels.length === 0 ? (
            <Card>
              <div className="py-10 text-center text-sm text-slate-400">
                {isTerminal ? "尚無終端成品模型" : "尚無策略原料模型（可在任一模型卡片勾選「兼任原料」加入）"}
              </div>
            </Card>
          ) : (
            <div className="grid grid-cols-1 gap-4 xl:grid-cols-2">
              {rankedModels.map((m, rankIdx) => {
                const roles = m.roles && m.roles.length > 0 ? m.roles : ["terminal"];
                const isBoth = roles.includes("terminal") && roles.includes("ingredient");
                const ev = fourMarketEvals[m.id];
                const champEv = championId ? fourMarketEvals[championId] : undefined;
                let beatsAll8 = false;
                let beatCount = 0;
                if (isTerminal && ev && champEv && m.id !== championId) {
                  for (let i = 0; i < ev.rows.length; i++) {
                    const mr = ev.rows[i];
                    const cr = champEv.rows[i];
                    if (mr?.train && cr?.train && mr.train.annualized_return_pct > cr.train.annualized_return_pct) beatCount++;
                    if (mr?.test && cr?.test && mr.test.annualized_return_pct > cr.test.annualized_return_pct) beatCount++;
                  }
                  beatsAll8 = beatCount === 8;
                }

                return (
                  <Card
                    key={m.id}
                    className={`border ${
                      isTerminal && championId === m.id
                        ? "border-teal-400/60 bg-teal-500/5"
                        : beatsAll8
                          ? "border-emerald-400/60 bg-emerald-500/5"
                          : "border-white/10"
                    }`}
                  >
                    <CardHeader className="mb-2">
                      <div className="flex flex-wrap items-center gap-1.5">
                        {(isTerminal ? Object.keys(fourMarketEvals).length > 0 : championId === m.id) && (
                          <span
                            className={`rounded px-1.5 py-0.5 font-mono text-[10px] font-bold ${
                              championId === m.id
                                ? "bg-amber-400/25 text-amber-200 border border-amber-400/50"
                                : "bg-slate-800 text-slate-300"
                            }`}
                          >
                            {championId === m.id ? "🏆 #1 四市冠軍" : `#${rankIdx + 1}`}
                          </span>
                        )}
                        <CardTitle className="text-sm">{m.name}</CardTitle>
                        {beatsAll8 && (
                          <span className="inline-flex items-center gap-0.5 rounded bg-emerald-500/25 px-1.5 py-0.5 text-[10px] font-semibold text-emerald-200">
                            <CheckCircle2 className="h-3 w-3" /> 8/8 達標可晉級
                          </span>
                        )}
                        {isBoth && (
                          <span className="rounded border border-amber-400/35 bg-amber-500/15 px-1.5 py-0.5 text-[10px] text-amber-200">
                            終端＋原料雙棲
                          </span>
                        )}
                      </div>
                      <div className="flex items-center gap-1.5">
                        {isTerminal && ev && championId !== m.id && (
                          <button
                            type="button"
                            onClick={() => {
                              setChampionId(m.id);
                              saveStoredStd4Cache(fourMarketEvals, m.id);
                            }}
                            className="rounded border border-white/10 px-2 py-0.5 text-[11px] text-slate-300 hover:border-teal-400/50 hover:text-teal-200"
                          >
                            設為對照冠軍
                          </button>
                        )}
                        <button
                          type="button"
                          onClick={() => {
                            if (window.confirm(`確定刪除模型「${m.name}」嗎？`)) {
                              deleteMut.mutate(m.id);
                            }
                          }}
                          className="rounded p-1 text-slate-500 hover:bg-rose-500/15 hover:text-rose-300"
                          title="刪除模型"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      </div>
                    </CardHeader>

                    {/* 結構化模型設定項（直接由 m.params 讀取，非散文敘述） */}
                    <div className="mb-2.5 space-y-1.5 rounded-lg border border-white/10 bg-slate-950/60 px-2.5 py-2 text-[11px]">
                      <div className="flex flex-wrap items-center justify-between gap-2">
                        <div className="flex flex-wrap items-center gap-1.5 font-mono text-[10px] text-slate-200">
                          <span className="rounded bg-slate-800 px-1.5 py-0.5 text-teal-200">
                            引擎={m.params.trade_mode}
                          </span>
                          <span className="rounded bg-slate-800 px-1.5 py-0.5">
                            MA={m.params.fast_ma}/{m.params.mid_ma}/{m.params.slow_ma}
                          </span>
                          <span className="rounded bg-slate-800 px-1.5 py-0.5">
                            槓桿={m.params.long_leverage}x{m.params.allow_short ? `/-${m.params.short_leverage}x` : "(純多)"}
                          </span>
                          <span className="rounded bg-slate-800 px-1.5 py-0.5 text-amber-200">
                            控倉={m.params.target_vol_pct ? `TV${m.params.target_vol_pct}%/帶${m.params.rebalance_deadband_pct ?? 15}%` : "100%滿倉"}
                          </span>
                          {(m.params.ibs_threshold ?? 0) > 0 && (
                            <span className="rounded bg-slate-800 px-1.5 py-0.5">IBS&lt;{m.params.ibs_threshold}</span>
                          )}
                          {(m.params.calm_vol_cap_pct ?? 0) > 0 && (
                            <span className="rounded bg-slate-800 px-1.5 py-0.5">
                              下行波&lt;{m.params.calm_vol_cap_pct}%({m.params.vol_period ?? 20}d)
                            </span>
                          )}
                          {(m.params.bear_rebound_rsi2 ?? 0) > 0 && (
                            <span className="rounded bg-slate-800 px-1.5 py-0.5">熊RSI2&lt;{m.params.bear_rebound_rsi2}</span>
                          )}
                          <span className="rounded bg-slate-800 px-1.5 py-0.5">
                            確認={m.params.exit_confirm_bars}根
                          </span>
                          <span className="rounded bg-slate-800 px-1.5 py-0.5">
                            停損={
                              (m.params.stop_loss_pct ?? 0) > 0 || (m.params.trailing_stop_pct ?? 0) > 0 || (m.params.atr_stop_mult ?? 0) > 0
                                ? `SL${m.params.stop_loss_pct ?? 0}%/TS${m.params.trailing_stop_pct ?? 0}%/ATR${m.params.atr_stop_mult ?? 0}`
                                : "無"
                            }
                          </span>
                        </div>
                        <button
                          type="button"
                          className="shrink-0 text-[10px] text-teal-300 hover:underline"
                          onClick={() => {
                            if (editingMetaId === m.id) {
                              setEditingMetaId(null);
                            } else {
                              setEditingMetaId(m.id);
                              setEditSourceMethod(m.source_method ?? "");
                              setEditStrategyNeed(m.strategy_need ?? "");
                            }
                          }}
                        >
                          {editingMetaId === m.id ? "取消" : "編輯設定標籤"}
                        </button>
                      </div>
                      <div className="font-mono text-[10px] text-slate-400">
                        <span>產出設定：</span>
                        <span className="text-slate-200">{m.source_method || "未標註"}</span>
                        {!isTerminal && (
                          <>
                            <span className="mx-1.5 text-slate-600">|</span>
                            <span>策略需求：</span>
                            <span className="text-amber-200">{m.strategy_need || "未標註"}</span>
                          </>
                        )}
                      </div>
                      {editingMetaId === m.id && (
                        <div className="mt-2 space-y-1.5 border-t border-white/10 pt-2">
                          <input
                            className="h-7 w-full rounded border border-white/15 bg-slate-900 px-2 font-mono text-xs text-slate-100"
                            placeholder="訓練=<2016 | 標的=EWT,QQQ,SPY,^SOX | 尋優=四市聯合 | 目標=Calmar+年化"
                            value={editSourceMethod}
                            onChange={(e) => setEditSourceMethod(e.target.value)}
                          />
                          <input
                            className="h-7 w-full rounded border border-white/15 bg-slate-900 px-2 font-mono text-xs text-slate-100"
                            placeholder="需求標籤（例：高進攻滿載 / 低波底倉 / 熊市對沖）"
                            value={editStrategyNeed}
                            onChange={(e) => setEditStrategyNeed(e.target.value)}
                          />
                          <Button
                            size="sm"
                            onClick={() =>
                              updateMetaMut.mutate({
                                id: m.id,
                                source_method: editSourceMethod,
                                strategy_need: editStrategyNeed
                              })
                            }
                          >
                            儲存設定標籤
                          </Button>
                        </div>
                      )}
                    </div>

                    {/* KPI 摘要列：若已跑完標準四市實測，直接顯示即時四市口徑（與上方排行榜 100% 一致，不再混用舊快照！） */}
                    <div className="mb-2 grid grid-cols-5 gap-2 rounded-lg border border-white/10 bg-slate-950/60 p-2 text-center text-xs">
                      {ev ? (
                        <>
                          <div>
                            <div className="text-[10px] text-slate-500">測驗四市均年化</div>
                            <div className="font-mono font-semibold text-emerald-300">{fmtPct(ev.avgTestAnn)}</div>
                            <div className="font-mono text-[9px] text-slate-500">
                              1x {fmtPct(ev.refTest1xAnn)} / {m.params.long_leverage}x {fmtPct(ev.refTestLevAnn)}
                            </div>
                          </div>
                          <div>
                            <div className="text-[10px] text-slate-500">測驗四市均回撤</div>
                            <div className="font-mono font-semibold text-rose-300">{ev.avgTestDD.toFixed(1)}%</div>
                            <div className="font-mono text-[9px] text-slate-500">
                              1x {ev.refTest1xDD.toFixed(1)}% / {m.params.long_leverage}x {ev.refTestLevDD.toFixed(1)}%
                            </div>
                          </div>
                          <div>
                            <div className="text-[10px] text-slate-500">測驗最長水下</div>
                            <div className="font-mono text-[11px] font-semibold text-amber-300">
                              {formatUnderwaterDuration(ev.maxTestUWDays, ev.maxTestUWBars, ev.maxTestUWOngoing)}
                            </div>
                          </div>
                          <div>
                            <div className="text-[10px] text-slate-500">測驗均 Calmar</div>
                            <div className="font-mono font-semibold text-teal-300">{ev.avgTestCalmar.toFixed(2)}</div>
                          </div>
                          <div>
                            <div className="text-[10px] text-slate-500">訓練四市均年化</div>
                            <div className="font-mono font-semibold text-slate-200">{fmtPct(ev.avgTrainAnn)}</div>
                            <div className="font-mono text-[9px] text-slate-500">
                              1x {fmtPct(ev.refTrain1xAnn)} / {m.params.long_leverage}x {fmtPct(ev.refTrainLevAnn)}
                            </div>
                          </div>
                        </>
                      ) : (
                        <>
                          <div>
                            <div className="text-[10px] text-slate-500">快照年化</div>
                            <div className="font-mono font-semibold text-emerald-300">
                              {fmtPct(m.summary?.annualized_return_pct)}
                            </div>
                          </div>
                          <div>
                            <div className="text-[10px] text-slate-500">快照最大回撤</div>
                            <div className="font-mono font-semibold text-rose-300">{fmtPct(m.max_drawdown_pct, false)}</div>
                          </div>
                          <div>
                            <div className="text-[10px] text-slate-500">快照最長水下</div>
                            <div className="font-mono text-[11px] font-semibold text-amber-300">
                              {formatUnderwaterDuration(
                                m.summary?.max_underwater_days,
                                m.summary?.max_underwater_bars,
                                m.summary?.max_underwater_ongoing
                              )}
                            </div>
                          </div>
                          <div>
                            <div className="text-[10px] text-slate-500">Calmar</div>
                            <div className="font-mono font-semibold text-teal-300">{(m.calmar_ratio ?? 0).toFixed(2)}</div>
                          </div>
                          <div>
                            <div className="text-[10px] text-slate-500">交易筆數</div>
                            <div className="font-mono font-semibold text-slate-200">{m.trade_count}</div>
                          </div>
                        </>
                      )}
                    </div>

                    {/* 模型波段與效率特性列（終端模型與原料模型兩邊同步顯示！） */}
                    {ev && (
                      <div className="mb-3 grid grid-cols-4 gap-2 rounded-lg border border-sky-500/20 bg-sky-500/[0.04] p-2 text-center text-xs">
                        <div>
                          <div className="text-[10px] text-slate-400">上漲波段捕捉 (ZigZag)</div>
                          <div className="font-mono font-semibold text-sky-300">{(ev.avgTestUpWavePct ?? 0).toFixed(1)}%</div>
                          <div className="font-mono text-[9px] text-slate-500">
                            訓練期 {(ev.avgTrainUpWavePct ?? 0).toFixed(1)}%
                          </div>
                        </div>
                        <div>
                          <div className="text-[10px] text-slate-400">在場年化效率</div>
                          <div className="font-mono font-semibold text-emerald-300">
                            {fmtPct(ev.avgTestInMarketCagr)}
                          </div>
                          <div className="font-mono text-[9px] text-slate-500">單位持倉時間複利</div>
                        </div>
                        <div>
                          <div className="text-[10px] text-slate-400">持倉 / 閒置資金</div>
                          <div className="font-mono font-semibold text-amber-200">
                            {(ev.avgTestInvestedPct ?? 0).toFixed(0)}% / {(100 - (ev.avgTestInvestedPct ?? 0)).toFixed(0)}%
                          </div>
                          <div className="font-mono text-[9px] text-slate-500">閒置可供避險調度</div>
                        </div>
                        <div>
                          <div className="text-[10px] text-slate-400">下跌波段均報</div>
                          <div
                            className={`font-mono font-semibold ${
                              (ev.avgTestDownWavePct ?? 0) >= 0 ? "text-emerald-300" : "text-rose-300"
                            }`}
                          >
                            {fmtPct(ev.avgTestDownWavePct)}
                          </div>
                          <div className="font-mono text-[9px] text-slate-500">ZigZag 熊市波段表現</div>
                        </div>
                      </div>
                    )}

                    {/* 若已執行標準四市驗收，顯示 4 市訓練/測驗明細表（含 1x 原型與 Lx 槓桿對照！） */}
                    {ev && (
                      <div className="mb-3 overflow-x-auto rounded-lg border border-teal-500/20 bg-slate-950/75 p-2">
                        <div className="mb-1 flex items-center justify-between text-[11px]">
                          <span className="font-medium text-teal-200">
                            標準四市即時實測（策略 vs 1x 原型 / {m.params.long_leverage}x 槓桿買持）
                          </span>
                          {m.id !== championId && champEv && (
                            <span className={beatsAll8 ? "font-semibold text-emerald-300" : "text-slate-400"}>
                              勝冠軍項目：{beatCount} / 8
                            </span>
                          )}
                        </div>
                        <table className="w-full text-left font-mono text-[11px]">
                          <thead className="text-slate-500">
                            <tr>
                              <th className="py-0.5">標的</th>
                              <th className="py-0.5 text-right">訓練年化/回撤</th>
                              <th className="py-0.5 text-right">測驗年化/回撤</th>
                              <th className="py-0.5 text-right">測驗對照 (1x / {m.params.long_leverage}x)</th>
                              <th className="py-0.5 text-right">測驗最長水下</th>
                            </tr>
                          </thead>
                          <tbody>
                            {ev.rows.map((r) => (
                              <tr key={r.key} className="border-t border-white/5 text-slate-200">
                                <td className="py-0.5">{r.key}</td>
                                <td className="py-0.5 text-right">
                                  {r.train
                                    ? `${fmtPct(r.train.annualized_return_pct)} / ${r.train.max_drawdown_pct.toFixed(1)}%`
                                    : r.error || "-"}
                                </td>
                                <td className="py-0.5 text-right">
                                  {r.test
                                    ? `${fmtPct(r.test.annualized_return_pct)} / ${r.test.max_drawdown_pct.toFixed(1)}%`
                                    : r.error || "-"}
                                </td>
                                <td className="py-0.5 text-right text-[10px] text-slate-400">
                                  {r.testRef
                                    ? `${fmtPct(r.testRef.bh1Ann)} / ${fmtPct(r.testRef.levAnn)}`
                                    : "-"}
                                </td>
                                <td className="py-0.5 text-right text-amber-300">
                                  {r.test
                                    ? formatUnderwaterDuration(
                                        r.test.max_underwater_days,
                                        r.test.max_underwater_bars,
                                        r.test.max_underwater_ongoing
                                      )
                                    : "-"}
                                </td>
                              </tr>
                            ))}
                          </tbody>
                        </table>
                      </div>
                    )}

                    {/* 操作列：角色雙標籤切換 + 帶去回測 */}
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <div className="flex flex-wrap items-center gap-1.5">
                        <Button size="sm" onClick={() => onInspectBacktest(m.params)}>
                          載入至模型回測頁
                        </Button>
                        <Button size="sm" variant="secondary" onClick={() => onSendToStrategyBacktest(m)}>
                          <Sparkles className="mr-1 h-3 w-3" />
                          帶去策略回測
                        </Button>
                      </div>
                      <div className="flex items-center gap-1.5 text-[11px]">
                        <button
                          type="button"
                          onClick={() => toggleRole(m, "terminal")}
                          className={`rounded border px-2 py-0.5 ${
                            roles.includes("terminal")
                              ? "border-teal-400/50 bg-teal-500/20 text-teal-200"
                              : "border-white/10 text-slate-500 hover:text-slate-300"
                          }`}
                        >
                          終端成品 {roles.includes("terminal") ? "✓" : "+"}
                        </button>
                        <button
                          type="button"
                          onClick={() => toggleRole(m, "ingredient")}
                          className={`rounded border px-2 py-0.5 ${
                            roles.includes("ingredient")
                              ? "border-amber-400/50 bg-amber-500/20 text-amber-200"
                              : "border-white/10 text-slate-500 hover:text-slate-300"
                          }`}
                        >
                          策略原料 {roles.includes("ingredient") ? "✓" : "+"}
                        </button>
                      </div>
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
