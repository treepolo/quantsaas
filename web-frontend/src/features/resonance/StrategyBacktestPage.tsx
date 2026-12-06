import { useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { BookmarkPlus, Layers, Lock, Play, Plus, Trash2, Unlock } from "lucide-react";
import {
  defaultResonanceParams,
  formatModelSelectLabel,
  formatUnderwaterDuration,
  resonanceApi,
  STANDARD_4_BENCHMARKS,
  type ResonanceIdleCashMode,
  type ResonanceModelAllocMode,
  type ResonancePortfolioBacktestResponse,
  type ResonancePortfolioConfig,
  type ResonancePortfolioEquityPoint,
  type ResonancePortfolioLegSpec,
  type ResonancePortfolioModelPoolItem,
  type ResonancePortfolioStrategy,
  type ResonanceRebalanceMode,
  type ResonanceSavedModel
} from "../../shared/services/resonance";
import type { MarketChartSource } from "../../shared/services/marketData";
import { Button } from "../../shared/ui/Button";
import { Card, CardDescription, CardHeader, CardTitle } from "../../shared/ui/Card";
import { ChartRangeSlider, type ChartRange } from "../../shared/ui/ChartRangeSlider";
import { UnderwaterChart } from "./UnderwaterChart";
import { PortfolioAuditPanel } from "./PortfolioAuditPanel";
import { PortfolioSymbolChartsPanel } from "./PortfolioSymbolChartsPanel";

const inputClass =
  "h-8 w-full rounded-lg border border-white/10 bg-slate-950/75 px-2.5 text-xs text-slate-100 outline-none focus:border-sky-400/60";

function fmtPct(v?: number, signed = true) {
  if (v === undefined || !Number.isFinite(v)) return "-";
  return `${signed && v > 0 ? "+" : ""}${v.toFixed(2)}%`;
}

function fmtDate(ms?: number) {
  if (!ms) return "-";
  const d = new Date(ms);
  if (Number.isNaN(d.getTime())) return "-";
  return `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, "0")}-${String(d.getUTCDate()).padStart(2, "0")}`;
}

function StrategyEquityChart({
  equity,
  scale,
  activeDate,
  isLocked,
  onHoverDate,
  onToggleLockDate,
  onZoomRange
}: {
  equity: ResonancePortfolioEquityPoint[];
  scale: "linear" | "log";
  activeDate?: string | null;
  isLocked?: boolean;
  onHoverDate?: (d: string | null) => void;
  onToggleLockDate?: (d: string) => void;
  onZoomRange?: (startMs: number, endMs: number) => void;
}) {
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);
  const [dragStartIdx, setDragStartIdx] = useState<number | null>(null);
  const [dragCurrIdx, setDragCurrIdx] = useState<number | null>(null);
  if (equity.length < 2) return null;

  const w = 960;
  const h = 250;
  const padL = 68;
  const padR = 24;
  const padT = 18;
  const padB = 28;
  const plotW = w - padL - padR;
  const plotH = h - padT - padB;

  const step = equity.length > 900 ? Math.max(1, Math.floor(equity.length / 900)) : 1;
  const sampled = step === 1 ? equity : equity.filter((_, idx) => idx % step === 0 || idx === equity.length - 1);

  const hasLev = sampled.some((p) => p.lev_buy_hold_equity && Math.abs(p.lev_buy_hold_equity - p.buy_hold_equity) > 0.01);
  const baseStrat = Math.max(0.0001, sampled[0].equity);
  const baseBH = Math.max(0.0001, sampled[0].buy_hold_equity);
  const baseLBH = Math.max(0.0001, sampled[0].lev_buy_hold_equity || sampled[0].buy_hold_equity);
  const valOf = (eq: number, base: number) => {
    const rel = eq / base;
    return scale === "log" ? Math.log10(Math.max(0.0001, rel)) : (rel - 1) * 100;
  };

  const allVals: number[] = [];
  for (const p of sampled) {
    allVals.push(valOf(p.equity, baseStrat), valOf(p.buy_hold_equity, baseBH));
    if (hasLev && p.lev_buy_hold_equity) allVals.push(valOf(p.lev_buy_hold_equity, baseLBH));
  }
  const minV = Math.min(...allVals);
  const maxV = Math.max(...allVals);
  const span = Math.max(0.05, maxV - minV);

  const xOf = (idx: number) => padL + (idx / Math.max(1, sampled.length - 1)) * plotW;
  const yOf = (v: number) => padT + ((maxV - v) / span) * plotH;

  const makePath = (getter: (p: ResonancePortfolioEquityPoint) => number, base: number) =>
    sampled.map((p, i) => `${i === 0 ? "M" : "L"}${xOf(i).toFixed(1)},${yOf(valOf(getter(p), base)).toFixed(1)}`).join(" ");

  const stratPath = makePath((p) => p.equity, baseStrat);
  const bhPath = makePath((p) => p.buy_hold_equity, baseBH);
  const lbhPath = hasLev ? makePath((p) => p.lev_buy_hold_equity || p.buy_hold_equity, baseLBH) : "";

  const hoverPt = hoverIdx !== null && sampled[hoverIdx] ? sampled[hoverIdx] : null;
  const yTicks = [0, 0.25, 0.5, 0.75, 1].map((f) => maxV - f * span);
  const dragMin = dragStartIdx !== null && dragCurrIdx !== null ? Math.min(dragStartIdx, dragCurrIdx) : null;
  const dragMax = dragStartIdx !== null && dragCurrIdx !== null ? Math.max(dragStartIdx, dragCurrIdx) : null;

  const relIdx = (e: React.MouseEvent<SVGSVGElement>) => {
    const rect = e.currentTarget.getBoundingClientRect();
    const relX = ((e.clientX - rect.left) / rect.width) * w;
    return Math.max(0, Math.min(sampled.length - 1, Math.round(((relX - padL) / plotW) * (sampled.length - 1))));
  };

  return (
    <div className="space-y-1.5">
      <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
        <div className="flex flex-wrap items-center gap-3 text-[11px]">
          <span className="inline-flex items-center gap-1.5 text-teal-300">
            <span className="h-2 w-2 rounded-full bg-teal-400" /> 組合策略
          </span>
          <span className="inline-flex items-center gap-1.5 text-slate-400">
            <span className="h-2 w-2 rounded-full bg-slate-400" /> 1x 原型買進持有
          </span>
          {hasLev && (
            <span className="inline-flex items-center gap-1.5 text-amber-300">
              <span className="h-2 w-2 rounded-full bg-amber-400" /> 槓桿買進持有
            </span>
          )}
          <span className="text-[10px] text-slate-500">（拖曳框選可全圖連動放大）</span>
        </div>
        {hoverPt && (
          <div className="font-mono text-[11px] text-slate-200">
            {fmtDate(hoverPt.time_ms)} ・ 策略 {fmtPct((hoverPt.equity / baseStrat - 1) * 100)} ・ 1x買持{" "}
            {fmtPct((hoverPt.buy_hold_equity / baseBH - 1) * 100)}
            {hasLev && hoverPt.lev_buy_hold_equity ? ` ・ 槓桿買持 ${fmtPct((hoverPt.lev_buy_hold_equity / baseLBH - 1) * 100)}` : ""}
            {hoverPt.scale ? ` ・ 縮放 ${hoverPt.scale.toFixed(2)}x` : ""}
          </div>
        )}
      </div>

      <svg
        viewBox={`0 0 ${w} ${h}`}
        className="w-full cursor-crosshair select-none rounded-lg border border-white/10 bg-slate-950/60"
        onMouseLeave={() => {
          setHoverIdx(null);
          onHoverDate?.(null);
          setDragStartIdx(null);
          setDragCurrIdx(null);
        }}
        onMouseDown={(e) => {
          const idx = relIdx(e);
          setDragStartIdx(idx);
          setDragCurrIdx(idx);
        }}
        onMouseMove={(e) => {
          const idx = relIdx(e);
          setHoverIdx(idx);
          if (sampled[idx]) onHoverDate?.(fmtDate(sampled[idx].time_ms));
          if (dragStartIdx !== null) setDragCurrIdx(idx);
        }}
        onMouseUp={(e) => {
          const idx = relIdx(e);
          if (dragMin !== null && dragMax !== null && dragMax - dragMin >= 4 && onZoomRange) {
            onZoomRange(sampled[dragMin].time_ms, sampled[dragMax].time_ms);
          } else if (sampled[idx] && onToggleLockDate) {
            onToggleLockDate(fmtDate(sampled[idx].time_ms));
          }
          setDragStartIdx(null);
          setDragCurrIdx(null);
        }}
      >
        {yTicks.map((tv, idx) => (
          <g key={idx}>
            <line x1={padL} x2={w - padR} y1={yOf(tv)} y2={yOf(tv)} stroke="rgba(148,163,184,0.12)" />
            <text x={padL - 6} y={yOf(tv) + 3} textAnchor="end" fontSize="10" fill="#94a3b8">
              {scale === "log" ? `${Math.pow(10, tv).toFixed(1)}x` : `${tv >= 0 ? "+" : ""}${tv.toFixed(0)}%`}
            </text>
          </g>
        ))}
        <path d={bhPath} fill="none" stroke="#94a3b8" strokeWidth="1.2" strokeDasharray="4 3" />
        {hasLev && <path d={lbhPath} fill="none" stroke="#f59e0b" strokeWidth="1.2" strokeDasharray="2 2" opacity="0.8" />}
        <path d={stratPath} fill="none" stroke="#2dd4bf" strokeWidth="2" />
        {dragMin !== null && dragMax !== null && dragMax > dragMin && (
          <rect
            x={xOf(dragMin)}
            y={padT}
            width={xOf(dragMax) - xOf(dragMin)}
            height={plotH}
            fill="rgba(45,212,191,0.18)"
            stroke="#2dd4bf"
            strokeWidth="1"
          />
        )}
        {(() => {
          let lineIdx = hoverIdx;
          let lockedMatch = false;
          if (activeDate) {
            const exact = sampled.findIndex((p) => fmtDate(p.time_ms) === activeDate);
            if (exact >= 0) {
              lineIdx = exact;
              lockedMatch = Boolean(isLocked);
            } else {
              const tMs = new Date(`${activeDate}T00:00:00Z`).getTime();
              let best = 0;
              let bestD = Infinity;
              for (let i = 0; i < sampled.length; i++) {
                const d = Math.abs(sampled[i].time_ms - tMs);
                if (d < bestD) {
                  bestD = d;
                  best = i;
                }
              }
              lineIdx = best;
              lockedMatch = Boolean(isLocked);
            }
          }
          if (lineIdx === null || lineIdx < 0 || !sampled[lineIdx]) return null;
          return (
            <line
              x1={xOf(lineIdx)}
              x2={xOf(lineIdx)}
              y1={padT}
              y2={h - padB}
              stroke={lockedMatch ? "#f59e0b" : "rgba(255,255,255,0.28)"}
              strokeWidth={lockedMatch ? 1.6 : 1}
              strokeDasharray={lockedMatch ? undefined : "2 2"}
            />
          );
        })()}
        {[0, 0.25, 0.5, 0.75, 1].map((frac, idx) => {
          const si = Math.min(sampled.length - 1, Math.round(frac * (sampled.length - 1)));
          return (
            <text key={idx} x={xOf(si)} y={h - 8} textAnchor="middle" fontSize="10" fill="#94a3b8">
              {fmtDate(sampled[si].time_ms)}
            </text>
          );
        })}
      </svg>
    </div>
  );
}

export function StrategyBacktestPage({
  availableSources,
  startTimeMs,
  endTimeMs,
  initialStrategy,
  initialModel,
  initialDispatchMode
}: {
  availableSources: MarketChartSource[];
  startTimeMs?: number;
  endTimeMs?: number;
  initialStrategy?: ResonancePortfolioStrategy | null;
  initialModel?: ResonanceSavedModel | null;
  initialDispatchMode?: ResonanceRebalanceMode | null;
}) {
  const qc = useQueryClient();
  const [legs, setLegs] = useState<ResonancePortfolioLegSpec[]>([]);
  const [rebalanceMode, setRebalanceMode] = useState<ResonanceRebalanceMode>("quarterly");
  const [rebalanceFeePct, setRebalanceFeePct] = useState(0.07);
  const [idleCashMode, setIdleCashMode] = useState<ResonanceIdleCashMode>("cash");
  const [safeHavenSymbolsText, setSafeHavenSymbolsText] = useState("GLD, TLT, UUP, DBC");
  const [safeHavenCashSymbol, setSafeHavenCashSymbol] = useState("SHY");
  const [safeHavenTrendMA, setSafeHavenTrendMA] = useState(150);
  const [safeHavenMomDays, setSafeHavenMomDays] = useState(63);
  const [modelAllocMode, setModelAllocMode] = useState<ResonanceModelAllocMode>("single");
  const [modelPool, setModelPool] = useState<ResonancePortfolioModelPoolItem[]>([]);
  const [modelAllocLookback, setModelAllocLookback] = useState(30);
  const [modelAllocPower, setModelAllocPower] = useState(2.0);
  const [modelAllocEvery, setModelAllocEvery] = useState(5);
  const [modelAllocEps, setModelAllocEps] = useState(0.08);
  const [modelAllocMaxSlotW, setModelAllocMaxSlotW] = useState(0.4);
  const [portTargetVolPct, setPortTargetVolPct] = useState(0);
  const [portMaxLev, setPortMaxLev] = useState(1.35);
  const [selectedBulkModelId, setSelectedBulkModelId] = useState<string>("");
  const [loadedStrategyName, setLoadedStrategyName] = useState<string>("");
  const [equityScale, setEquityScale] = useState<"linear" | "log">("log");
  const [result, setResult] = useState<ResonancePortfolioBacktestResponse | null>(null);
  const [chartRange, setChartRange] = useState<ChartRange | null>(null);
  const [lockedDate, setLockedDate] = useState<string | null>(null);
  const [hoverDate, setHoverDate] = useState<string | null>(null);
  const [saveOpen, setSaveOpen] = useState(false);

  useEffect(() => {
    const eq = result?.equity ?? [];
    if (eq.length >= 2) {
      setChartRange({ start: 0, end: eq.length - 1 });
    } else {
      setChartRange(null);
    }
    setLockedDate(null);
    setHoverDate(null);
  }, [result]);

  const stratEqByDate = useMemo(() => {
    const m = new Map<string, ResonancePortfolioEquityPoint>();
    if (result) {
      for (const pt of result.equity) m.set(fmtDate(pt.time_ms), pt);
    }
    return m;
  }, [result]);

  const stratActiveDate =
    lockedDate ??
    hoverDate ??
    (result && result.equity.length > 0 ? fmtDate(result.equity[chartRange?.end ?? result.equity.length - 1]?.time_ms) : null);

  const toggleStratLockDate = (d: string) => setLockedDate((prev) => (prev === d ? null : d));

  const zoomToMsRange = (sMs: number, eMs: number) => {
    const eq = result?.equity ?? [];
    if (eq.length < 2) return;
    let sIdx = 0;
    let eIdx = eq.length - 1;
    for (let i = 0; i < eq.length; i++) {
      if (eq[i].time_ms >= sMs) {
        sIdx = i;
        break;
      }
    }
    for (let i = eq.length - 1; i >= 0; i--) {
      if (eq[i].time_ms <= eMs) {
        eIdx = i;
        break;
      }
    }
    if (eIdx - sIdx >= 4) {
      setChartRange({ start: sIdx, end: eIdx });
    }
  };

  const visibleEquity = useMemo(() => {
    const eq = result?.equity ?? [];
    if (!chartRange || eq.length < 2) return eq;
    const s = Math.max(0, Math.min(chartRange.start, eq.length - 2));
    const e = Math.max(s + 1, Math.min(chartRange.end, eq.length - 1));
    return eq.slice(s, e + 1);
  }, [result?.equity, chartRange]);

  const rangeStartMs = visibleEquity.length > 0 ? visibleEquity[0].time_ms : 0;
  const rangeEndMs = visibleEquity.length > 0 ? visibleEquity[visibleEquity.length - 1].time_ms : 0;
  const [saveName, setSaveName] = useState("");
  const [saveNotes, setSaveNotes] = useState("");
  const [saveDispatchDesc, setSaveDispatchDesc] = useState("");

  const modelsQuery = useQuery({
    queryKey: ["resonance-models"],
    queryFn: () => resonanceApi.listModels()
  });
  const savedModels = modelsQuery.data?.items ?? [];

  const runMut = useMutation({
    mutationFn: (cfg: ResonancePortfolioConfig) =>
      resonanceApi.portfolioBacktest({
        start_time_ms: startTimeMs,
        end_time_ms: endTimeMs,
        config: cfg
      }),
    onSuccess: (res) => setResult(res)
  });

  const saveMut = useMutation({
    mutationFn: () => {
      if (!result) throw new Error("請先執行策略回測");
      const isStd4 =
        legs.length === 4 &&
        STANDARD_4_BENCHMARKS.every((bm) => legs.some((l) => bm.match(l.symbol_label, l.instrument_id)));
      return resonanceApi.createPortfolioStrategy({
        name: saveName.trim() || `四市組合策略 (${rebalanceMode})`,
        notes: saveNotes.trim(),
        dispatch_method: saveDispatchDesc.trim() || rebalanceMode,
        benchmark_scope: isStd4 ? "standard_4" : "custom",
        config: result.config,
        summary: result.summary,
        legs: result.legs
      });
    },
    onSuccess: () => {
      setSaveOpen(false);
      setSaveName("");
      setSaveNotes("");
      qc.invalidateQueries({ queryKey: ["resonance-portfolio-strategies"] });
    }
  });

  // Helper: build standard 4-market legs (0050.TW + QQQ + SPY + ^SOX) using a given model
  const buildStandard4Legs = (model?: ResonanceSavedModel | null): ResonancePortfolioLegSpec[] => {
    const p = model?.params ?? savedModels[0]?.params ?? defaultResonanceParams;
    const out: ResonancePortfolioLegSpec[] = [];
    for (const bm of STANDARD_4_BENCHMARKS) {
      const src = availableSources.find((s) => bm.match(s.instrument.symbol, s.instrument.id));
      if (src) {
        out.push({
          instrument_id: src.instrument.id,
          version_id: src.version_id || 0,
          symbol_label: src.instrument.display_name || src.instrument.symbol,
          interval: "1d",
          weight_pct: 25,
          params: { ...p }
        });
      }
    }
    return out;
  };

  const buildIdleCashFields = () => {
    const syms = safeHavenSymbolsText
      .split(/[,\s]+/)
      .map((s) => s.trim())
      .filter(Boolean);
    const cashSym = safeHavenCashSymbol.trim();
    if (idleCashMode === "cash" || (syms.length === 0 && !cashSym)) {
      return { idle_cash_mode: "cash" as ResonanceIdleCashMode };
    }
    return {
      idle_cash_mode: idleCashMode,
      safe_haven_symbols: syms,
      safe_haven_cash_symbol: cashSym || undefined,
      safe_haven_trend_ma: Math.max(0, safeHavenTrendMA),
      safe_haven_mom_days: Math.max(5, safeHavenMomDays)
    };
  };

  const isMultiAlloc = (m: ResonanceModelAllocMode) =>
    m === "inv_dnvol" || m === "active_dnvol" || m === "global_inv_dnvol" || m === "norm_global_inv_dnvol" || m === "active_global_inv_dnvol";

  const buildModelAllocFields = (): Partial<ResonancePortfolioConfig> => {
    if (!isMultiAlloc(modelAllocMode) || modelPool.length < 2) {
      return { model_alloc_mode: "single" };
    }
    return {
      model_alloc_mode: modelAllocMode,
      model_pool: modelPool,
      model_alloc_lookback: Math.max(10, modelAllocLookback),
      model_alloc_power: Math.max(0.5, modelAllocPower),
      model_alloc_every: Math.max(1, modelAllocEvery),
      model_alloc_eps: Math.max(0.005, modelAllocEps),
      model_alloc_max_slot_w: Math.max(0.2, Math.min(0.85, modelAllocMaxSlotW)),
      portfolio_target_vol_pct: portTargetVolPct > 0 ? portTargetVolPct : undefined,
      portfolio_max_lev: portTargetVolPct > 0 ? Math.max(1.0, Math.min(1.5, portMaxLev)) : undefined
    };
  };

  // React to incoming strategy / model / dispatch mode from other tabs
  useEffect(() => {
    if (initialStrategy) {
      setLegs(initialStrategy.config.legs);
      setRebalanceMode(initialStrategy.config.rebalance_mode);
      setRebalanceFeePct(Number(((initialStrategy.config.rebalance_fee_rate ?? 0.0007) * 100).toFixed(3)));
      setIdleCashMode(initialStrategy.config.idle_cash_mode || "cash");
      if (initialStrategy.config.safe_haven_symbols && initialStrategy.config.safe_haven_symbols.length > 0) {
        setSafeHavenSymbolsText(initialStrategy.config.safe_haven_symbols.join(", "));
      }
      setSafeHavenCashSymbol(initialStrategy.config.safe_haven_cash_symbol ?? "");
      if (initialStrategy.config.safe_haven_trend_ma !== undefined) {
        setSafeHavenTrendMA(initialStrategy.config.safe_haven_trend_ma);
      }
      if (initialStrategy.config.safe_haven_mom_days !== undefined) {
        setSafeHavenMomDays(initialStrategy.config.safe_haven_mom_days);
      }
      setModelAllocMode(initialStrategy.config.model_alloc_mode || "single");
      setModelPool(initialStrategy.config.model_pool ?? []);
      if (initialStrategy.config.model_alloc_lookback) setModelAllocLookback(initialStrategy.config.model_alloc_lookback);
      if (initialStrategy.config.model_alloc_power) setModelAllocPower(initialStrategy.config.model_alloc_power);
      if (initialStrategy.config.model_alloc_every) setModelAllocEvery(initialStrategy.config.model_alloc_every);
      if (initialStrategy.config.model_alloc_eps) setModelAllocEps(initialStrategy.config.model_alloc_eps);
      if (initialStrategy.config.model_alloc_max_slot_w) setModelAllocMaxSlotW(initialStrategy.config.model_alloc_max_slot_w);
      setPortTargetVolPct(initialStrategy.config.portfolio_target_vol_pct ?? 0);
      setPortMaxLev(initialStrategy.config.portfolio_max_lev ?? 1.35);
      setSelectedBulkModelId("");
      setLoadedStrategyName(initialStrategy.name || "");
      runMut.mutate(initialStrategy.config);
    }
  }, [initialStrategy]);

  useEffect(() => {
    if (initialModel && availableSources.length > 0) {
      const nextLegs = buildStandard4Legs(initialModel);
      if (nextLegs.length > 0) {
        setLegs(nextLegs);
        setSelectedBulkModelId(String(initialModel.id));
        const cfg: ResonancePortfolioConfig = {
          legs: nextLegs,
          rebalance_mode: rebalanceMode,
          rebalance_fee_rate: rebalanceFeePct / 100,
          ...buildIdleCashFields()
        };
        runMut.mutate(cfg);
      }
    }
  }, [initialModel]);

  useEffect(() => {
    if (initialDispatchMode && availableSources.length > 0) {
      setRebalanceMode(initialDispatchMode);
      const nextLegs = legs.length > 0 ? legs : buildStandard4Legs(savedModels[0]);
      if (nextLegs.length > 0) {
        setLegs(nextLegs);
        runMut.mutate({
          legs: nextLegs,
          rebalance_mode: initialDispatchMode,
          rebalance_fee_rate: rebalanceFeePct / 100,
          ...buildIdleCashFields()
        });
      }
    }
  }, [initialDispatchMode]);

  // Initialize default standard 4 legs once when empty (NEVER overwrite incoming initialStrategy/initialModel)
  useEffect(() => {
    if (
      legs.length === 0 &&
      !initialStrategy &&
      !initialModel &&
      !initialDispatchMode &&
      availableSources.length > 0 &&
      savedModels.length > 0
    ) {
      setLegs(buildStandard4Legs(savedModels[0]));
      setSelectedBulkModelId(String(savedModels[0].id));
    }
  }, [availableSources.length, savedModels.length, initialStrategy, initialModel, initialDispatchMode]);

  const handleRun = () => {
    if (legs.length === 0) return;
    if (
      modelAllocMode === "multi_sleeve" &&
      initialStrategy?.config?.model_alloc_mode === "multi_sleeve" &&
      (initialStrategy.config.sleeves?.length ?? 0) >= 2
    ) {
      runMut.mutate({
        ...initialStrategy.config,
        rebalance_mode: rebalanceMode,
        rebalance_fee_rate: rebalanceFeePct / 100,
        portfolio_target_vol_pct: portTargetVolPct > 0 ? portTargetVolPct : 0,
        portfolio_max_lev: portTargetVolPct > 0 ? portMaxLev : 0
      });
      return;
    }
    runMut.mutate({
      legs,
      rebalance_mode: rebalanceMode,
      rebalance_fee_rate: rebalanceFeePct / 100,
      ...buildIdleCashFields(),
      ...buildModelAllocFields()
    });
  };

  const applyBulkModel = (modelIdStr: string) => {
    setSelectedBulkModelId(modelIdStr);
    const m = savedModels.find((x) => String(x.id) === modelIdStr);
    if (!m) return;
    setLegs((prev) => prev.map((l) => ({ ...l, params: { ...m.params } })));
  };

  const isStandard4 = useMemo(
    () =>
      legs.length === 4 &&
      STANDARD_4_BENCHMARKS.every((bm) => legs.some((l) => bm.match(l.symbol_label, l.instrument_id))),
    [legs]
  );

  return (
    <div className="space-y-4">
      {/* 策略建構與參數設定面板 */}
      <Card>
        <CardHeader className="mb-3">
          <div>
            <CardTitle className="flex items-center gap-2 text-sm">
              <Layers className="h-4 w-4 text-sky-400" />
              跨標的策略回測工作台
              <span
                className={`rounded px-1.5 py-0.5 text-[10px] font-medium ${
                  isStandard4 ? "bg-sky-500/20 text-sky-200" : "bg-slate-800 text-slate-400"
                }`}
              >
                {isStandard4 ? "標準四市基準 (EWT+QQQ+SPY+^SOX)" : `自訂成分 (${legs.length} 檔)`}
              </span>
              {loadedStrategyName && (
                <span className="rounded border border-emerald-500/35 bg-emerald-500/15 px-2 py-0.5 text-[11px] font-medium text-emerald-200">
                  目前載入：{loadedStrategyName}
                </span>
              )}
            </CardTitle>
            <CardDescription>
              上方日期篩選器可隨時切換訓練集 / 測驗集 / 2008 / 2022 / 全區間；系統會自動向前預載暖機 K 棒。
            </CardDescription>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Button
              size="sm"
              variant="secondary"
              onClick={() => {
                const m = savedModels.find((x) => String(x.id) === selectedBulkModelId) ?? savedModels[0];
                setLegs(buildStandard4Legs(m));
              }}
            >
              一鍵載入標準四市
            </Button>
            <Button size="sm" onClick={handleRun} disabled={runMut.isPending || legs.length === 0}>
              <Play className="mr-1 h-3.5 w-3.5" />
              {runMut.isPending ? "回測運算中..." : "執行策略回測"}
            </Button>
            {result && (
              <Button size="sm" variant="secondary" onClick={() => setSaveOpen((v) => !v)}>
                <BookmarkPlus className="mr-1 h-3.5 w-3.5" />
                存入策略成品庫
              </Button>
            )}
          </div>
        </CardHeader>

        {/* 調度設定列 */}
        <div className="mb-3 grid grid-cols-1 gap-3 md:grid-cols-3">
          <div>
            <label className="mb-1 block text-[11px] text-slate-400">調度方法（再平衡／輪動規則）</label>
            <select
              className={inputClass}
              value={rebalanceMode}
              onChange={(e) => setRebalanceMode(e.target.value as ResonanceRebalanceMode)}
            >
              <option value="quarterly">每季等權再平衡（推薦主力）</option>
              <option value="monthly">每月等權再平衡</option>
              <option value="yearly">每年等權再平衡</option>
              <option value="inv_vol">每月反波動率平價 (InvVol)</option>
              <option value="momentum">每月風險調整動能傾斜輪動</option>
              <option value="none">買入持有不再平衡（對照組）</option>
            </select>
          </div>
          <div>
            <label className="mb-1 block text-[11px] text-slate-400">批次套用模型（可為全部標的統一選模型）</label>
            <select className={inputClass} value={selectedBulkModelId} onChange={(e) => applyBulkModel(e.target.value)}>
              <option value="">-- 選擇模型庫（終端／原料）批次套用 --</option>
              {savedModels.map((m) => (
                <option key={m.id} value={String(m.id)}>
                  {formatModelSelectLabel(m)}
                </option>
              ))}
            </select>
          </div>
          <div>
            <label className="mb-1 block text-[11px] text-slate-400">再平衡單邊費率 (%)</label>
            <input
              type="number"
              step="0.01"
              min="0"
              className={inputClass}
              value={rebalanceFeePct}
              onChange={(e) => setRebalanceFeePct(Math.max(0, Number(e.target.value) || 0))}
            />
          </div>
        </div>

        {/* 閒置現金避險調度設定列（透明機制選項） */}
        <div className="mb-3 rounded-xl border border-amber-500/20 bg-amber-500/[0.04] p-3">
          <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
            <div className="text-xs font-medium text-amber-200">
              閒置現金避險調度（各股票腿空倉或未滿倉時，將閒置資金轉入 1x 趨勢避險資產）
            </div>
            <span className="text-[11px] text-slate-400">
              嚴格因果：僅依前一日收盤價判斷 Close &gt; SMA 趨勢與動能排名
            </span>
          </div>
          <div className="grid grid-cols-1 gap-3 md:grid-cols-5">
            <div>
              <label className="mb-1 block text-[11px] text-slate-400">閒置現金去向</label>
              <select
                className={inputClass}
                value={idleCashMode}
                onChange={(e) => setIdleCashMode(e.target.value as ResonanceIdleCashMode)}
              >
                <option value="cash">留現金（0% 報酬・基準對照）</option>
                <option value="safe_haven_top2_invvol">Top2 Sharpe 反波動配權（推薦）</option>
                <option value="safe_haven_top1">最強趨勢避險 Top1</option>
                <option value="safe_haven_ew">趨勢避險等權（全部符合者均分）</option>
              </select>
            </div>
            <div>
              <label className="mb-1 block text-[11px] text-slate-400">避險資產池（逗號分隔代號）</label>
              <input
                type="text"
                className={inputClass}
                disabled={idleCashMode === "cash"}
                value={safeHavenSymbolsText}
                onChange={(e) => setSafeHavenSymbolsText(e.target.value)}
                placeholder="GLD, TLT, UUP, DBC"
              />
            </div>
            <div>
              <label className="mb-1 block text-[11px] text-slate-400">短債保底與門檻（選填，如 SHY）</label>
              <input
                type="text"
                className={inputClass}
                disabled={idleCashMode === "cash"}
                value={safeHavenCashSymbol}
                onChange={(e) => setSafeHavenCashSymbol(e.target.value)}
                placeholder="SHY（留空=0%現金）"
              />
            </div>
            <div>
              <label className="mb-1 block text-[11px] text-slate-400">避險趨勢均線 SMA（0=不濾）</label>
              <input
                type="number"
                min="0"
                step="10"
                className={inputClass}
                disabled={idleCashMode === "cash"}
                value={safeHavenTrendMA}
                onChange={(e) => setSafeHavenTrendMA(Math.max(0, Number(e.target.value) || 0))}
              />
            </div>
            <div>
              <label className="mb-1 block text-[11px] text-slate-400">動能／Sharpe 回看天數</label>
              <input
                type="number"
                min="5"
                step="5"
                className={inputClass}
                disabled={idleCashMode === "cash" || idleCashMode === "safe_haven_ew"}
                value={safeHavenMomDays}
                onChange={(e) => setSafeHavenMomDays(Math.max(5, Number(e.target.value) || 63))}
              />
            </div>
          </div>
        </div>

        {/* 多模型動態調度（模型自身反下行方差風險平價） */}
        <div className="mb-3 rounded-xl border border-sky-500/20 bg-sky-500/[0.04] p-3">
          <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
            <div className="text-xs font-medium text-sky-200">
              多模型動態調度（依各模型自身近 N 日下行波動率自動調整配權：w ∝ 先驗 / (dnVol + 8%)^p）
            </div>
            <span className="text-[11px] text-slate-400">
              無需均線硬切換：牛市自動偏向低跌波主升模型，崩盤自動轉向熊市波段模型與避險池
            </span>
          </div>
          <div className="grid grid-cols-1 gap-3 md:grid-cols-5">
            <div>
              <label className="mb-1 block text-[11px] text-slate-400">模型調度方式</label>
              <select
                className={inputClass}
                value={modelAllocMode}
                onChange={(e) => {
                  const next = e.target.value as ResonanceModelAllocMode;
                  setModelAllocMode(next);
                  if (isMultiAlloc(next) && modelPool.length === 0 && savedModels.length >= 2) {
                    const mU1 = savedModels.find((m) => m.params.trade_mode === "dual_engine_or") ?? savedModels[0];
                    const mB2 = savedModels.find((m) => m.params.trade_mode === "bear_swing") ?? savedModels[1];
                    setModelPool([
                      { label: mU1.name, prior_weight: 2.0, params: { ...mU1.params } },
                      { label: mB2.name, prior_weight: 1.0, params: { ...mB2.params } }
                    ]);
                  }
                }}
              >
                <option value="single">單一模型（各標的固定模型）</option>
                <option value="global_inv_dnvol">全域多槽反下行調度（所有 標的×模型 同場競爭，推薦）</option>
                <option value="norm_global_inv_dnvol">資產波動正規化全域多槽（高波標的永不被稀釋）</option>
                <option value="active_global_inv_dnvol">活躍優先全域多槽（閒置模型不稀釋多頭波段）</option>
                <option value="inv_dnvol">單腿反下行方差風險平價（各市獨立切換）</option>
                <option value="active_dnvol">單腿活躍優先反下行切換（空倉不搶資金）</option>
              </select>
            </div>
            <div>
              <label className="mb-1 block text-[11px] text-slate-400">下行波動回看天數</label>
              <input
                type="number"
                min="10"
                step="5"
                className={inputClass}
                disabled={!isMultiAlloc(modelAllocMode)}
                value={modelAllocLookback}
                onChange={(e) => setModelAllocLookback(Math.max(10, Number(e.target.value) || 30))}
              />
            </div>
            <div>
              <label className="mb-1 block text-[11px] text-slate-400">反下行波動次方 p</label>
              <input
                type="number"
                min="0.5"
                step="0.1"
                className={inputClass}
                disabled={!isMultiAlloc(modelAllocMode)}
                value={modelAllocPower}
                onChange={(e) => setModelAllocPower(Math.max(0.5, Number(e.target.value) || 2.0))}
              />
            </div>
            <div>
              <label className="mb-1 block text-[11px] text-slate-400">調度頻率（每 N 交易日）</label>
              <input
                type="number"
                min="1"
                step="1"
                className={inputClass}
                disabled={!isMultiAlloc(modelAllocMode)}
                value={modelAllocEvery}
                onChange={(e) => setModelAllocEvery(Math.max(1, Number(e.target.value) || 5))}
              />
            </div>
            <div>
              <label className="mb-1 block text-[11px] text-slate-400">下限 eps / 單槽上限</label>
              <div className="flex gap-1.5">
                <input
                  type="number"
                  min="0.005"
                  max="0.5"
                  step="0.005"
                  className={inputClass}
                  disabled={!isMultiAlloc(modelAllocMode)}
                  value={modelAllocEps}
                  onChange={(e) => setModelAllocEps(Math.max(0.005, Number(e.target.value) || 0.02))}
                  title="下行波動下限 eps"
                />
                <input
                  type="number"
                  min="0.2"
                  max="0.85"
                  step="0.05"
                  className={inputClass}
                  disabled={modelAllocMode !== "global_inv_dnvol" && modelAllocMode !== "norm_global_inv_dnvol" && modelAllocMode !== "active_global_inv_dnvol"}
                  value={modelAllocMaxSlotW}
                  onChange={(e) => setModelAllocMaxSlotW(Math.max(0.2, Math.min(0.85, Number(e.target.value) || 0.4)))}
                  title="全域多槽單槽權重上限"
                />
              </div>
            </div>
          </div>

          {isMultiAlloc(modelAllocMode) && (
            <div className="mt-2.5 space-y-2 rounded-lg border border-white/10 bg-slate-950/60 p-2.5">
              {(modelAllocMode === "global_inv_dnvol" || modelAllocMode === "norm_global_inv_dnvol" || modelAllocMode === "active_global_inv_dnvol") && (
                <div className="grid grid-cols-1 gap-2 border-b border-white/10 pb-2 md:grid-cols-2">
                  <div>
                    <label className="mb-1 block text-[11px] text-slate-400">
                      組合波動率目標 %（0=純1.0x不放大；例 60%=低波牛市自動放大、高波自動縮倉）
                    </label>
                    <input
                      type="number"
                      min="0"
                      max="80"
                      step="5"
                      className={inputClass}
                      value={portTargetVolPct}
                      onChange={(e) => setPortTargetVolPct(Math.max(0, Math.min(80, Number(e.target.value) || 0)))}
                    />
                  </div>
                  <div>
                    <label className="mb-1 block text-[11px] text-slate-400">
                      組合最大槓桿上限（1.0~1.5x；超過 1.0x 部分自動扣 5%/年融資息）
                    </label>
                    <input
                      type="number"
                      min="1.0"
                      max="1.5"
                      step="0.05"
                      className={inputClass}
                      disabled={portTargetVolPct <= 0}
                      value={portMaxLev}
                      onChange={(e) => setPortMaxLev(Math.max(1.0, Math.min(1.5, Number(e.target.value) || 1.35)))}
                    />
                  </div>
                </div>
              )}
              <div className="flex items-center justify-between text-[11px] text-slate-400">
                <span>動態模型池（至少 2 組正交模型，例：主升段模型 ×2.0 ＋ 熊市波段模型 ×1.0）</span>
                <button
                  type="button"
                  onClick={() => {
                    const m = savedModels[0];
                    if (!m) return;
                    setModelPool((prev) => [...prev, { label: m.name, prior_weight: 1.0, params: { ...m.params } }]);
                  }}
                  className="inline-flex items-center gap-1 rounded border border-sky-400/30 px-2 py-0.5 text-[11px] text-sky-300 hover:border-sky-400/60"
                >
                  <Plus className="h-3 w-3" /> 加入池中模型
                </button>
              </div>
              {modelPool.map((mp, idx) => (
                <div key={idx} className="grid grid-cols-1 gap-2 md:grid-cols-12">
                  <div className="md:col-span-8">
                    <select
                      className={inputClass}
                      value={mp.label}
                      onChange={(e) => {
                        const found = savedModels.find((m) => m.name === e.target.value);
                        if (!found) return;
                        setModelPool((prev) =>
                          prev.map((x, j) => (j === idx ? { ...x, label: found.name, params: { ...found.params } } : x))
                        );
                      }}
                    >
                      {!savedModels.some((m) => m.name === mp.label) && <option value={mp.label}>{mp.label}</option>}
                      {savedModels.map((m) => (
                        <option key={m.id} value={m.name}>
                          {formatModelSelectLabel(m)}
                        </option>
                      ))}
                    </select>
                  </div>
                  <div className="flex items-center gap-1.5 md:col-span-3">
                    <span className="whitespace-nowrap text-[11px] text-slate-400">先驗權重</span>
                    <input
                      type="number"
                      min="0.1"
                      step="0.5"
                      className={inputClass}
                      value={mp.prior_weight ?? 1.0}
                      onChange={(e) =>
                        setModelPool((prev) =>
                          prev.map((x, j) => (j === idx ? { ...x, prior_weight: Math.max(0.1, Number(e.target.value) || 1) } : x))
                        )
                      }
                    />
                  </div>
                  <div className="flex items-center justify-end md:col-span-1">
                    <button
                      type="button"
                      disabled={modelPool.length <= 2}
                      onClick={() => setModelPool((prev) => prev.filter((_, j) => j !== idx))}
                      className="rounded p-1.5 text-slate-500 hover:bg-rose-500/15 hover:text-rose-300 disabled:opacity-30"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </div>

        {/* 成分標的清單（支援新增任意標的，預留未來加入黃金/美債） */}
        <div className="space-y-2 rounded-xl border border-white/10 bg-slate-950/50 p-3">
          <div className="flex items-center justify-between text-xs text-slate-400">
            <span>成分標的與各腿搭載模型（權重將自動歸一化）</span>
            <button
              type="button"
              className="inline-flex items-center gap-1 rounded border border-white/10 px-2 py-0.5 text-[11px] text-sky-300 hover:border-sky-400/50"
              onClick={() => {
                const src = availableSources[0];
                if (!src) return;
                const m = savedModels.find((x) => String(x.id) === selectedBulkModelId) ?? savedModels[0];
                setLegs((prev) => [
                  ...prev,
                  {
                    instrument_id: src.instrument.id,
                    version_id: src.version_id || 0,
                    symbol_label: src.instrument.display_name || src.instrument.symbol,
                    interval: "1d",
                    weight_pct: 20,
                    params: { ...(m?.params ?? defaultResonanceParams) }
                  }
                ]);
              }}
            >
              <Plus className="h-3 w-3" /> 新增標的（可加黃金/美債等）
            </button>
          </div>

          <div className="space-y-1.5">
            {legs.map((leg, idx) => (
              <div key={idx} className="grid grid-cols-12 items-center gap-2 text-xs">
                <div className="col-span-4">
                  <select
                    className={inputClass}
                    value={leg.instrument_id}
                    onChange={(e) => {
                      const src = availableSources.find((s) => s.instrument.id === e.target.value);
                      if (!src) return;
                      setLegs((prev) =>
                        prev.map((item, i) =>
                          i === idx
                            ? {
                                ...item,
                                instrument_id: src.instrument.id,
                                version_id: src.version_id || 0,
                                symbol_label: src.instrument.display_name || src.instrument.symbol
                              }
                            : item
                        )
                      );
                    }}
                  >
                    {availableSources.map((s) => (
                      <option key={s.instrument.id} value={s.instrument.id}>
                        {s.instrument.symbol} — {s.instrument.display_name || s.instrument.symbol}
                      </option>
                    ))}
                  </select>
                </div>
                <div className="col-span-2">
                  <input
                    type="number"
                    min="1"
                    max="100"
                    className={inputClass}
                    value={leg.weight_pct}
                    onChange={(e) => {
                      const v = Math.max(1, Number(e.target.value) || 0);
                      setLegs((prev) => prev.map((item, i) => (i === idx ? { ...item, weight_pct: v } : item)));
                    }}
                    title="目標權重 %"
                  />
                </div>
                <div className="col-span-5">
                  <select
                    className={inputClass}
                    value=""
                    onChange={(e) => {
                      const m = savedModels.find((x) => String(x.id) === e.target.value);
                      if (!m) return;
                      setLegs((prev) => prev.map((item, i) => (i === idx ? { ...item, params: { ...m.params } } : item)));
                    }}
                  >
                    <option value="">
                      目前：{leg.params.trade_mode}・{leg.params.long_leverage}x・TV{leg.params.target_vol_pct ?? 0}%（點此替換模型）
                    </option>
                    {savedModels.map((m) => (
                      <option key={m.id} value={String(m.id)}>
                        套用：{formatModelSelectLabel(m)}
                      </option>
                    ))}
                  </select>
                </div>
                <div className="col-span-1 flex justify-end">
                  <button
                    type="button"
                    className="rounded p-1 text-slate-500 hover:bg-rose-500/15 hover:text-rose-300"
                    onClick={() => setLegs((prev) => prev.filter((_, i) => i !== idx))}
                    disabled={legs.length <= 1}
                  >
                    <Trash2 className="h-3.5 w-3.5" />
                  </button>
                </div>
              </div>
            ))}
          </div>
        </div>

        {/* 存入策略成品庫表單 */}
        {saveOpen && result && (
          <div className="mt-3 space-y-2 rounded-xl border border-sky-400/30 bg-sky-500/10 p-3">
            <div className="text-xs font-medium text-sky-200">存入策略成品庫</div>
            <div className="grid grid-cols-1 gap-2 md:grid-cols-2">
              <input
                className={inputClass}
                placeholder="策略名稱（例：S3 標準四市等權季平衡）"
                value={saveName}
                onChange={(e) => setSaveName(e.target.value)}
              />
              <input
                className={inputClass}
                placeholder="調度方法說明（例：每季等權再平衡 25%×4）"
                value={saveDispatchDesc}
                onChange={(e) => setSaveDispatchDesc(e.target.value)}
              />
            </div>
            <input
              className={inputClass}
              placeholder="備註（搭載模型與觀察重點）"
              value={saveNotes}
              onChange={(e) => setSaveNotes(e.target.value)}
            />
            <div className="flex justify-end gap-2">
              <Button size="sm" variant="secondary" onClick={() => setSaveOpen(false)}>
                取消
              </Button>
              <Button size="sm" onClick={() => saveMut.mutate()} disabled={saveMut.isPending}>
                {saveMut.isPending ? "儲存中..." : "確認存入策略成品庫"}
              </Button>
            </div>
          </div>
        )}

        {runMut.isError && (
          <div className="mt-3 rounded-lg border border-rose-500/40 bg-rose-500/15 px-3 py-2 text-xs text-rose-200">
            回測失敗：{runMut.error instanceof Error ? runMut.error.message : "未知錯誤"}
          </div>
        )}
      </Card>

      {/* 回測結果區 */}
      {result && (
        <>
          {/* 實際有效回測區間 */}
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-white/10 bg-slate-950/50 px-3.5 py-2 text-xs text-slate-300">
            <div>
              實際共同重疊回測區間：
              <span className="ml-1 font-mono font-medium text-sky-300">
                {fmtDate(result.summary.start_time_ms)} ~ {fmtDate(result.summary.end_time_ms)}
              </span>
              <span className="ml-2 text-slate-500">（共 {result.summary.trading_days} 個交易日 ・ 再平衡 {result.summary.rebalance_count} 次）</span>
            </div>
            {result.config.idle_cash_mode && result.config.idle_cash_mode !== "cash" && (
              <div className="rounded-lg border border-amber-400/30 bg-amber-500/10 px-2.5 py-1 text-[11px] text-amber-200">
                閒置現金避險：
                <span className="font-mono font-semibold">
                  {(result.config.safe_haven_symbols ?? []).join("/")} (SMA{result.config.safe_haven_trend_ma ?? 150})
                </span>
                ・平均避險水位{" "}
                <span className="font-mono font-semibold">{(result.summary.safe_haven_avg_pct ?? 0).toFixed(1)}%</span>
                ・啟動天數{" "}
                <span className="font-mono font-semibold">{(result.summary.safe_haven_days_pct ?? 0).toFixed(1)}%</span>
              </div>
            )}
          </div>

          {/* 6 張完整 KPI 卡片（含最長水下期！） */}
          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
            <Card className="p-3">
              <div className="text-xs text-slate-400">策略總報酬</div>
              <div className={`mt-1 text-lg font-bold ${result.summary.total_return_pct >= 0 ? "text-emerald-300" : "text-rose-300"}`}>
                {fmtPct(result.summary.total_return_pct)}
              </div>
              <div className="text-[11px] text-slate-400">
                年化 <span className="font-mono text-slate-200">{fmtPct(result.summary.annualized_return_pct)}</span> ・ Cal{" "}
                {result.summary.calmar_ratio.toFixed(2)}
              </div>
            </Card>

            <Card className="p-3">
              <div className="text-xs text-slate-400">買進持有對照</div>
              <div className="mt-1 text-lg font-bold text-slate-200">{fmtPct(result.summary.buy_hold_return_pct)}</div>
              <div className="text-[11px] text-slate-400">
                1x 年化 {fmtPct(result.summary.buy_hold_annualized_pct)}
                {result.summary.lev_buy_hold_annualized_pct !== undefined &&
                  Math.abs(result.summary.lev_buy_hold_annualized_pct - result.summary.buy_hold_annualized_pct) > 0.1 && (
                    <span className="block text-amber-300/90">
                      槓桿買持 {fmtPct(result.summary.lev_buy_hold_return_pct)} (年化 {fmtPct(result.summary.lev_buy_hold_annualized_pct)})
                    </span>
                  )}
              </div>
            </Card>

            <Card className="p-3">
              <div className="text-xs text-slate-400">最大回撤</div>
              <div className="mt-1 text-lg font-bold text-rose-300">{fmtPct(result.summary.max_drawdown_pct, false)}</div>
              <div className="text-[11px] text-slate-400">
                1x 持有 {fmtPct(result.summary.buy_hold_max_drawdown_pct, false)}
                {result.summary.lev_buy_hold_max_drawdown_pct !== undefined &&
                  Math.abs(result.summary.lev_buy_hold_max_drawdown_pct - result.summary.buy_hold_max_drawdown_pct) > 0.1 && (
                    <span className="block text-amber-300/90">
                      槓桿持有 {fmtPct(result.summary.lev_buy_hold_max_drawdown_pct, false)}
                    </span>
                  )}
              </div>
            </Card>

            <Card className="p-3">
              <div className="text-xs text-slate-400">最長水下期</div>
              <div className="mt-1 text-sm font-bold text-amber-300">
                {formatUnderwaterDuration(
                  result.summary.max_underwater_days,
                  result.summary.max_underwater_bars,
                  result.summary.max_underwater_ongoing
                )}
              </div>
              <div className="mt-0.5 font-mono text-[10px] text-slate-500">
                {result.summary.max_underwater_start_ms
                  ? `${fmtDate(result.summary.max_underwater_start_ms)} ~ ${fmtDate(result.summary.max_underwater_end_ms)}`
                  : "-"}
              </div>
            </Card>

            <Card className="p-3">
              <div className="text-xs text-slate-400">年度勝率 (對 1x)</div>
              <div className="mt-1 text-lg font-bold text-sky-300">
                {result.summary.yearly_win_rate_pct !== undefined ? `${result.summary.yearly_win_rate_pct.toFixed(1)}%` : "-"}
              </div>
              <div className="text-[11px] text-slate-400">
                {result.summary.win_years ?? 0} / {result.summary.total_years ?? 0} 年勝出
              </div>
            </Card>

            <Card className="p-3">
              <div className="text-xs text-slate-400">最差單年超額</div>
              <div
                className={`mt-1 text-lg font-bold ${
                  (result.summary.worst_year_alpha_pct ?? 0) >= 0 ? "text-emerald-300" : "text-amber-300"
                }`}
              >
                {fmtPct(result.summary.worst_year_alpha_pct)}
              </div>
              <div className="text-[11px] text-slate-500">再平衡 {result.summary.rebalance_count} 次</div>
            </Card>
          </div>

          {/* 選定日期全圖同步資訊列 */}
          {(() => {
            const actPt = stratActiveDate ? stratEqByDate.get(stratActiveDate) : undefined;
            const baseStrat = result.equity[0]?.equity || 1;
            const baseBH = result.equity[0]?.buy_hold_equity || 1;
            return (
              <div
                className={`sticky top-2 z-20 flex flex-wrap items-center justify-between gap-2 rounded-xl border px-4 py-2 text-xs backdrop-blur-md ${
                  lockedDate
                    ? "border-amber-400/50 bg-slate-900/95 text-slate-100 shadow-lg"
                    : "border-white/10 bg-slate-950/85 text-slate-300"
                }`}
              >
                <div className="flex flex-wrap items-center gap-3 font-mono">
                  <span className={`inline-flex items-center gap-1 font-sans font-semibold ${lockedDate ? "text-amber-300" : "text-teal-300"}`}>
                    {lockedDate ? <Lock className="h-3.5 w-3.5" /> : null}
                    {lockedDate ? `已鎖定 ${stratActiveDate}` : `日期 ${stratActiveDate ?? "-"}`}
                  </span>
                  {actPt && (
                    <>
                      <span className="text-teal-300">
                        策略淨值 {actPt.equity.toFixed(2)}x ({fmtPct((actPt.equity / baseStrat - 1) * 100)})
                      </span>
                      <span className="text-slate-300">
                        1x買持 {actPt.buy_hold_equity.toFixed(2)}x ({fmtPct((actPt.buy_hold_equity / baseBH - 1) * 100)})
                      </span>
                      <span className="text-rose-300">水下回撤 {actPt.drawdown_pct.toFixed(2)}%</span>
                      {actPt.scale ? <span className="text-amber-300">縮放 {actPt.scale.toFixed(2)}x</span> : null}
                    </>
                  )}
                </div>
                <div className="flex items-center gap-2 text-[11px] text-slate-400">
                  <span>點擊曲線或回撤圖可鎖定／解鎖該日全圖對照</span>
                  {lockedDate && (
                    <button
                      type="button"
                      onClick={() => setLockedDate(null)}
                      className="inline-flex items-center gap-1 rounded border border-amber-400/40 bg-amber-500/15 px-2 py-0.5 text-amber-200 hover:bg-amber-500/25"
                    >
                      <Unlock className="h-3 w-3" /> 取消鎖定
                    </button>
                  )}
                </div>
              </div>
            );
          })()}

          {/* 累積報酬曲線（線性 / 對數 Log・全圖連動縮放滑桿） */}
          <Card>
            <CardHeader className="mb-2 flex flex-wrap items-center justify-between gap-2">
              <CardTitle className="text-sm">
                組合累積報酬曲線（{equityScale === "log" ? "對數淨值 Log" : "線性累積報酬 %"}・全圖連動縮放）
              </CardTitle>
              <div className="flex flex-wrap items-center gap-2">
                <div className="inline-flex rounded-lg border border-white/10 bg-slate-950/70 p-0.5 text-[11px]">
                  {[
                    { label: "近 1 年", days: 365 },
                    { label: "近 3 年", days: 365 * 3 },
                    { label: "2022 熊市", fixed: [Date.UTC(2021, 9, 1), Date.UTC(2023, 2, 31)] as [number, number] },
                    { label: "2016~今", fixed: [Date.UTC(2016, 0, 1), Date.UTC(2028, 0, 1)] as [number, number] },
                    { label: "全區間", days: 0 }
                  ].map((q) => (
                    <button
                      key={q.label}
                      type="button"
                      onClick={() => {
                        const eq = result.equity;
                        if (eq.length < 2) return;
                        if (q.fixed) {
                          zoomToMsRange(q.fixed[0], Math.min(q.fixed[1], eq[eq.length - 1].time_ms));
                        } else if (q.days && q.days > 0) {
                          const endT = eq[eq.length - 1].time_ms;
                          zoomToMsRange(endT - q.days * 86400 * 1000, endT);
                        } else {
                          setChartRange({ start: 0, end: eq.length - 1 });
                        }
                      }}
                      className="rounded px-2 py-0.5 text-slate-300 hover:bg-white/10 hover:text-white"
                    >
                      {q.label}
                    </button>
                  ))}
                </div>
                <div className="inline-flex rounded-lg border border-white/10 bg-slate-950/70 p-0.5 text-[11px]">
                  <button
                    type="button"
                    onClick={() => setEquityScale("linear")}
                    className={`rounded-md px-2 py-0.5 font-medium ${
                      equityScale === "linear" ? "bg-teal-500/25 text-teal-200" : "text-slate-400"
                    }`}
                  >
                    線性 %
                  </button>
                  <button
                    type="button"
                    onClick={() => setEquityScale("log")}
                    className={`rounded-md px-2 py-0.5 font-medium ${
                      equityScale === "log" ? "bg-teal-500/25 text-teal-200" : "text-slate-400"
                    }`}
                  >
                    對數 Log
                  </button>
                </div>
              </div>
            </CardHeader>
            <div className="space-y-3">
              <StrategyEquityChart
                equity={visibleEquity}
                scale={equityScale}
                activeDate={stratActiveDate}
                isLocked={Boolean(lockedDate)}
                onHoverDate={(d) => {
                  if (!lockedDate) setHoverDate(d);
                }}
                onToggleLockDate={toggleStratLockDate}
                onZoomRange={zoomToMsRange}
              />
              <ChartRangeSlider
                range={chartRange}
                total={result.equity.length}
                startLabel={fmtDate(rangeStartMs)}
                endLabel={fmtDate(rangeEndMs)}
                onChange={setChartRange}
                onReset={() => setChartRange({ start: 0, end: Math.max(0, result.equity.length - 1) })}
              />
            </div>
          </Card>

          {/* 水下回撤曲線（Underwater Chart・連動縮放） */}
          <Card>
            <CardHeader className="mb-2">
              <CardTitle className="text-sm">組合水下回撤曲線（Underwater Chart・琥珀色標示最長水下期）</CardTitle>
            </CardHeader>
            <div className="space-y-3">
              <UnderwaterChart
                points={visibleEquity}
                maxUnderwaterDays={result.summary.max_underwater_days}
                maxUnderwaterBars={result.summary.max_underwater_bars}
                maxUnderwaterStartMs={result.summary.max_underwater_start_ms}
                maxUnderwaterEndMs={result.summary.max_underwater_end_ms}
                maxUnderwaterOngoing={result.summary.max_underwater_ongoing}
                activeDate={stratActiveDate}
                isLocked={Boolean(lockedDate)}
                onHoverDate={(d) => {
                  if (!lockedDate) setHoverDate(d);
                }}
                onToggleLockDate={toggleStratLockDate}
              />
              <ChartRangeSlider
                range={chartRange}
                total={result.equity.length}
                startLabel={fmtDate(rangeStartMs)}
                endLabel={fmtDate(rangeEndMs)}
                onChange={setChartRange}
                onReset={() => setChartRange({ start: 0, end: Math.max(0, result.equity.length - 1) })}
              />
            </div>
          </Card>

          {/* 各成分商品行情與買賣訊號（含部位大小 % 與損益 %・全圖連動縮放） */}
          {result.symbol_series && result.symbol_series.length > 0 && (
            <PortfolioSymbolChartsPanel
              series={result.symbol_series}
              trades={result.trades ?? []}
              startMs={rangeStartMs}
              endMs={rangeEndMs}
              onZoomRange={zoomToMsRange}
            />
          )}

          {/* 各成分標的歸因明細表 */}
          <Card>
            <CardHeader className="mb-2">
              <CardTitle className="text-sm">各成分標的獨立表現與風險歸因</CardTitle>
            </CardHeader>
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs">
                <thead className="border-b border-white/10 text-[11px] text-slate-400">
                  <tr>
                    <th className="py-2">標的</th>
                    <th className="py-2 text-right">權重</th>
                    <th className="py-2 text-right">槓桿</th>
                    <th className="py-2 text-right">年化報酬</th>
                    <th className="py-2 text-right">最大回撤</th>
                    <th className="py-2 text-right">最長水下期</th>
                    <th className="py-2 text-right">Calmar</th>
                    <th className="py-2 text-right">勝率 / 筆數</th>
                    <th className="py-2 text-right">1x 買持總報/回撤</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-white/5 font-mono">
                  {result.legs.map((leg, idx) => (
                    <tr key={idx} className="text-slate-200">
                      <td className="py-2 font-sans font-medium">{leg.symbol_label}</td>
                      <td className="py-2 text-right">{leg.weight_pct.toFixed(1)}%</td>
                      <td className="py-2 text-right">{leg.long_leverage}x</td>
                      <td className={`py-2 text-right ${leg.annualized_return_pct >= 0 ? "text-emerald-300" : "text-rose-300"}`}>
                        {fmtPct(leg.annualized_return_pct)}
                      </td>
                      <td className="py-2 text-right text-rose-300">{fmtPct(leg.max_drawdown_pct, false)}</td>
                      <td className="py-2 text-right text-amber-300">
                        {formatUnderwaterDuration(leg.max_underwater_days, leg.max_underwater_bars)}
                      </td>
                      <td className="py-2 text-right text-teal-300">{leg.calmar_ratio.toFixed(2)}</td>
                      <td className="py-2 text-right">
                        {(leg.win_rate * 100).toFixed(0)}% / {leg.trade_count}
                      </td>
                      <td className="py-2 text-right text-slate-400">
                        {fmtPct(leg.buy_hold_return_pct)} / {fmtPct(leg.buy_hold_max_drawdown_pct, false)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </Card>

          {/* 逐年績效對照表 */}
          {result.yearly_stats && result.yearly_stats.length > 0 && (
            <Card>
              <CardHeader className="mb-2">
                <CardTitle className="text-sm">逐年報酬對照表（策略 vs 1x 原型買持 vs 槓桿買持）</CardTitle>
              </CardHeader>
              <div className="max-h-72 overflow-y-auto">
                <table className="w-full text-left text-xs">
                  <thead className="sticky top-0 bg-slate-950/95 text-[11px] text-slate-400">
                    <tr>
                      <th className="py-1.5">年份</th>
                      <th className="py-1.5 text-right">策略報酬</th>
                      <th className="py-1.5 text-right">1x 買持</th>
                      <th className="py-1.5 text-right">槓桿買持</th>
                      <th className="py-1.5 text-right">相對 1x 超額</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-white/5 font-mono">
                    {result.yearly_stats.map((yr) => (
                      <tr key={yr.year} className="text-slate-200">
                        <td className="py-1.5">{yr.year}</td>
                        <td className={`py-1.5 text-right ${yr.strategy_return_pct >= 0 ? "text-emerald-300" : "text-rose-300"}`}>
                          {fmtPct(yr.strategy_return_pct)}
                        </td>
                        <td className="py-1.5 text-right text-slate-400">{fmtPct(yr.buy_hold_return_pct)}</td>
                        <td className="py-1.5 text-right text-amber-300/80">{fmtPct(yr.lev_buy_hold_return_pct)}</td>
                        <td className={`py-1.5 text-right ${yr.excess_return_pct >= 0 ? "text-teal-300" : "text-rose-300"}`}>
                          {fmtPct(yr.excess_return_pct)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </Card>
          )}

          {/* 透明化三件套：資金權重與縮放時間軸 / 市場狀態切換日誌 / 跨資產逐筆交易明細（全圖連動縮放） */}
          <PortfolioAuditPanel
            result={result}
            startMs={rangeStartMs}
            endMs={rangeEndMs}
            onZoomRange={zoomToMsRange}
          />
        </>
      )}
    </div>
  );
}
