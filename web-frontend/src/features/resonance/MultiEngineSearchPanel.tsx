import { Fragment, useEffect, useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { BookmarkPlus, CheckCircle2, Play, Plus, Trash2 } from "lucide-react";
import { Button } from "../../shared/ui/Button";
import {
  resonanceApi,
  type EngineUnitSpec,
  type FactorDefinition,
  type MultiEngineFusionMode,
  type MultiEngineSearchCandidate,
  type MultiEngineSpec,
  type TriStateParam
} from "../../shared/services/resonance";

type Props = {
  instrumentId: string;
  versionId?: number;
  interval: string;
  trainCutoffMs: number;
  objective?: string;
  minTrades?: number;
  maxDDLimitPct?: number;
};

const FUSION_OPTIONS: { value: MultiEngineFusionMode; label: string }[] = [
  { value: "or", label: "OR（任一觸發）" },
  { value: "and", label: "AND（全部同時）" },
  { value: "equal_weight", label: "等權分配" },
  { value: "majority", label: "多數決" }
];

const DIRECTION_OPTIONS: { value: string; label: string }[] = [
  { value: "long_only", label: "純多" },
  { value: "both", label: "多空雙向" },
  { value: "short_only", label: "純空" }
];

function createEmptyEngine(index: number): EngineUnitSpec {
  return {
    id: `engine_${Date.now()}_${index}`,
    name: `引擎 ${index}`,
    enabled: true,
    fast_ma_period: { mode: "off", fixed_value: 0 },
    mid_ma_period: { mode: "off", fixed_value: 0 },
    slow_ma_period: { mode: "off", fixed_value: 0 },
    exit_confirm_bars: { mode: "off", fixed_value: 0 },
    downside_vol_period: { mode: "off", fixed_value: 0 },
    calm_vol_cap_pct: { mode: "off", fixed_value: 0 },
    rel_vol_short_period: { mode: "off", fixed_value: 0 },
    rel_vol_long_period: { mode: "off", fixed_value: 0 },
    rel_vol_ratio_cap: { mode: "off", fixed_value: 0 },
    rel_vol_guard_ma_period: { mode: "off", fixed_value: 0 },
    ibs_threshold: { mode: "off", fixed_value: 0 },
    bear_rebound_rsi2: { mode: "off", fixed_value: 0 },
    fast_entry_enabled: false
  };
}

function getParam(eng: EngineUnitSpec, key: string): TriStateParam {
  const val = (eng as unknown as Record<string, unknown>)[key] as TriStateParam | undefined;
  return val ?? { mode: "off", fixed_value: 0 };
}

function setParam(eng: EngineUnitSpec, key: string, next: TriStateParam): EngineUnitSpec {
  return { ...eng, [key]: next } as EngineUnitSpec;
}

export function MultiEngineSearchPanel({
  instrumentId,
  versionId,
  interval,
  trainCutoffMs,
  objective,
  minTrades,
  maxDDLimitPct
}: Props) {
  const queryClient = useQueryClient();
  const catalogQuery = useQuery({
    queryKey: ["factor-catalog"],
    queryFn: resonanceApi.getFactorCatalog
  });
  const [savedHashes, setSavedHashes] = useState<Record<string, boolean>>({});
  const [expandedHash, setExpandedHash] = useState<string | null>(null);
  const [behaviorInited, setBehaviorInited] = useState(false);

  const factors = catalogQuery.data?.factors ?? [];
  const behaviors = catalogQuery.data?.behaviors ?? [];
  const presets = catalogQuery.data?.presets ?? [];

  const [engines, setEngines] = useState<EngineUnitSpec[]>(() => {
    const e1 = createEmptyEngine(1);
    e1.name = "引擎 1：趨勢底盤";
    e1.slow_ma_period = { mode: "search", fixed_value: 80, search_values: [60, 80, 120] };
    return [e1];
  });
  const [fusionModes, setFusionModes] = useState<MultiEngineFusionMode[]>(["or"]);
  const [directions, setDirections] = useState<string[]>(["long_only"]);
  const [behaviorSpace, setBehaviorSpace] = useState<Record<string, TriStateParam>>({});

  useEffect(() => {
    if (!behaviorInited && behaviors.length > 0) {
      const init: Record<string, TriStateParam> = {};
      for (const b of behaviors) {
        init[b.key] = {
          mode: b.search_by_default ? "search" : "off",
          fixed_value: b.default_value,
          search_values: b.default_sweep?.length ? b.default_sweep : [b.default_value]
        };
      }
      setBehaviorSpace(init);
      setBehaviorInited(true);
    }
  }, [behaviors, behaviorInited]);
  const [feeRatePct, setFeeRatePct] = useState(0.02);
  const [slippagePct, setSlippagePct] = useState(0.05);
  const [annualDragPct, setAnnualDragPct] = useState(0);
  const [dividendPct, setDividendPct] = useState(0.8);
  const [maxCandidates, setMaxCandidates] = useState(120);
  const [candidates, setCandidates] = useState<MultiEngineSearchCandidate[]>([]);

  const applyPreset = (presetId: string) => {
    const found = presets.find((p) => p.id === presetId);
    if (!found) return;
    const cloned = JSON.parse(JSON.stringify(found.spec)) as MultiEngineSpec;
    setEngines(cloned.engines ?? []);
    setFusionModes([cloned.fusion_mode || "or"]);
    setDirections([cloned.direction || "long_only"]);
    setFeeRatePct((cloned.fee_rate ?? 0.0002) * 100);
    setSlippagePct((cloned.slippage_rate ?? 0.0005) * 100);
    setAnnualDragPct(cloned.annual_drag_pct ?? 0);
    setDividendPct(cloned.dividend_yield_pct ?? 0.8);
  };

  const searchMutation = useMutation({
    mutationFn: () => {
      const spec: MultiEngineSpec = {
        fusion_mode: fusionModes[0] ?? "or",
        engines,
        direction: directions[0] ?? "long_only",
        long_leverage: 1.0,
        target_vol_pct: 0,
        annual_drag_pct: annualDragPct,
        dividend_yield_pct: dividendPct,
        fee_rate: feeRatePct / 100,
        slippage_rate: slippagePct / 100
      };
      return resonanceApi.searchMultiEngine({
        instrument_id: instrumentId,
        version_id: versionId,
        interval: interval || "1d",
        train_cutoff_ms: trainCutoffMs,
        max_candidates: maxCandidates,
        objective,
        min_trades: minTrades,
        max_dd_limit_pct: maxDDLimitPct,
        spec,
        fusion_modes: fusionModes,
        directions,
        behavior_space: behaviorSpace
      });
    },
    onSuccess: (res) => {
      setCandidates(res.candidates ?? []);
    }
  });

  const factorByCat = useMemo(() => {
    const map = new Map<string, FactorDefinition[]>();
    for (const f of factors) {
      const arr = map.get(f.category) ?? [];
      arr.push(f);
      map.set(f.category, arr);
    }
    return Array.from(map.entries());
  }, [factors]);

  return (
    <div className="mt-3 space-y-4 border-t border-white/10 pt-3">
      {/* 1. 現成設定檔（過去寫死組合一鍵展開） */}
      <div>
        <div className="mb-1.5 text-[11px] font-medium text-slate-400">
          1. 現成設定檔（點選直接展開下方引擎與因子，可自由修改）
        </div>
        <div className="flex flex-wrap gap-2">
          {presets.map((p) => (
            <button
              key={p.id}
              type="button"
              onClick={() => applyPreset(p.id)}
              className="rounded-lg border border-white/10 bg-slate-950/70 px-2.5 py-1.5 text-xs text-teal-200 transition hover:border-teal-400/50 hover:bg-slate-900"
            >
              {p.name}
            </button>
          ))}
        </div>
      </div>

      {/* 2. 邏輯建構：引擎 × 共用因子庫 × 協作方式 */}
      <div className="space-y-2.5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="text-[11px] font-semibold text-slate-200">
            2. 邏輯建構（因子「且」組成引擎 → 引擎協作組成模型）
          </div>
          <div className="flex flex-wrap items-center gap-2 text-xs">
            <span className="text-slate-400">引擎協作：</span>
            {FUSION_OPTIONS.map((opt) => (
              <label key={opt.value} className="inline-flex cursor-pointer items-center gap-1 text-slate-200">
                <input
                  type="checkbox"
                  checked={fusionModes.includes(opt.value)}
                  onChange={() =>
                    setFusionModes((prev) =>
                      prev.includes(opt.value)
                        ? prev.length > 1
                          ? prev.filter((x) => x !== opt.value)
                          : prev
                        : [...prev, opt.value]
                    )
                  }
                />
                {opt.label}
              </label>
            ))}
            <Button
              size="sm"
              variant="secondary"
              onClick={() => setEngines((prev) => [...prev, createEmptyEngine(prev.length + 1)])}
            >
              <Plus className="h-3.5 w-3.5" /> 新增引擎
            </Button>
          </div>
        </div>

        {engines.map((eng, idx) => (
          <div key={eng.id} className="rounded-xl border border-white/10 bg-slate-950/60 p-3 space-y-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex items-center gap-2">
                <input
                  type="checkbox"
                  checked={eng.enabled}
                  onChange={(e) =>
                    setEngines((prev) => prev.map((x, i) => (i === idx ? { ...x, enabled: e.target.checked } : x)))
                  }
                />
                <input
                  className="h-7 rounded border border-white/10 bg-slate-900 px-2 text-xs font-medium text-teal-200"
                  value={eng.name}
                  onChange={(e) =>
                    setEngines((prev) => prev.map((x, i) => (i === idx ? { ...x, name: e.target.value } : x)))
                  }
                />
                <label className="inline-flex cursor-pointer items-center gap-1 text-[11px] text-slate-300">
                  <input
                    type="checkbox"
                    checked={Boolean(eng.fast_entry_enabled)}
                    onChange={(e) =>
                      setEngines((prev) =>
                        prev.map((x, i) => (i === idx ? { ...x, fast_entry_enabled: e.target.checked } : x))
                      )
                    }
                  />
                  快進
                </label>
                <select
                  className="h-6 rounded border border-white/10 bg-slate-900 px-1.5 text-[10px] text-slate-200"
                  value={(eng as unknown as { slope_filter?: string }).slope_filter || "none"}
                  onChange={(e) =>
                    setEngines((prev) =>
                      prev.map((x, i) =>
                        i === idx ? ({ ...x, slope_filter: e.target.value } as EngineUnitSpec) : x
                      )
                    )
                  }
                >
                  <option value="none">斜率：關</option>
                  <option value="fast">快線斜率</option>
                  <option value="mid">中線斜率</option>
                  <option value="slow">慢線斜率</option>
                  <option value="fast_slow">快+慢斜率</option>
                </select>
              </div>
              {engines.length > 1 && (
                <button
                  type="button"
                  onClick={() => setEngines((prev) => prev.filter((_, i) => i !== idx))}
                  className="inline-flex items-center gap-1 rounded px-2 py-1 text-[11px] text-rose-300 hover:bg-rose-500/10"
                >
                  <Trash2 className="h-3 w-3" /> 移除
                </button>
              )}
            </div>

            <div className="space-y-2">
              {factorByCat.map(([cat, list]) => (
                <div key={cat} className="grid grid-cols-1 gap-1.5 sm:grid-cols-2 lg:grid-cols-3">
                  {list.map((f) => {
                    const param = getParam(eng, f.key);
                    return (
                      <div
                        key={f.key}
                        className={`flex flex-col gap-1 rounded-lg border p-2 text-[11px] ${
                          param.mode === "off"
                            ? "border-white/5 bg-white/[0.02] text-slate-400"
                            : "border-teal-400/30 bg-teal-500/[0.06] text-slate-100"
                        }`}
                      >
                        <div className="flex items-center justify-between gap-1">
                          <span className="font-medium">{f.label}</span>
                          <select
                            className="h-6 rounded border border-white/10 bg-slate-900 px-1 text-[10px]"
                            value={param.mode}
                            onChange={(e) => {
                              const mode = e.target.value as "off" | "fixed" | "search";
                              const next: TriStateParam = {
                                mode,
                                fixed_value: param.fixed_value || f.default_value,
                                search_values: param.search_values?.length ? param.search_values : f.default_sweep
                              };
                              setEngines((prev) => prev.map((x, i) => (i === idx ? setParam(x, f.key, next) : x)));
                            }}
                          >
                            <option value="off">關</option>
                            <option value="fixed">定值</option>
                            <option value="search">搜尋</option>
                          </select>
                        </div>
                        {param.mode === "fixed" && (
                          <input
                            type="number"
                            step="any"
                            className="h-6 rounded border border-white/10 bg-slate-950 px-1.5 font-mono text-[11px]"
                            value={param.fixed_value}
                            onChange={(e) => {
                              const next = { ...param, fixed_value: Number(e.target.value) || f.default_value };
                              setEngines((prev) => prev.map((x, i) => (i === idx ? setParam(x, f.key, next) : x)));
                            }}
                          />
                        )}
                        {param.mode === "search" && (
                          <input
                            className="h-6 rounded border border-white/10 bg-slate-950 px-1.5 font-mono text-[11px]"
                            value={(param.search_values ?? f.default_sweep).join(", ")}
                            onChange={(e) => {
                              const vals = e.target.value
                                .split(",")
                                .map((s) => Number(s.trim()))
                                .filter((n) => Number.isFinite(n));
                              const next = { ...param, search_values: vals };
                              setEngines((prev) => prev.map((x, i) => (i === idx ? setParam(x, f.key, next) : x)));
                            }}
                          />
                        )}
                      </div>
                    );
                  })}
                </div>
              ))}
            </div>
          </div>
        ))}
      </div>

      {/* 3. 行為設定：預設參與搜尋，可手動控制 */}
      <div className="rounded-xl border border-white/10 bg-slate-950/60 p-3 space-y-2">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="text-[11px] font-semibold text-cyan-300">
            3. 行為設定（方向／槓桿／倉位／停損停利 — 預設參與搜尋，可手動切換為定值或關閉）
          </div>
          <div className="flex items-center gap-3 text-xs">
            <span className="text-slate-400">方向：</span>
            {DIRECTION_OPTIONS.map((d) => (
              <label key={d.value} className="inline-flex cursor-pointer items-center gap-1 text-slate-200">
                <input
                  type="checkbox"
                  checked={directions.includes(d.value)}
                  onChange={() =>
                    setDirections((prev) =>
                      prev.includes(d.value)
                        ? prev.length > 1
                          ? prev.filter((x) => x !== d.value)
                          : prev
                        : [...prev, d.value]
                    )
                  }
                />
                {d.label}
              </label>
            ))}
          </div>
        </div>
        <div className="grid grid-cols-1 gap-2 sm:grid-cols-2 lg:grid-cols-4">
          {behaviors.map((b) => {
            const cur = behaviorSpace[b.key] ?? {
              mode: b.search_by_default ? "search" : "off",
              fixed_value: b.default_value,
              search_values: b.default_sweep
            };
            return (
              <div key={b.key} className="rounded-lg border border-white/10 bg-white/[0.02] p-2 text-[11px] space-y-1">
                <div className="flex items-center justify-between">
                  <span className="text-slate-200">{b.label}</span>
                  <select
                    className="h-6 rounded border border-white/10 bg-slate-900 px-1 text-[10px]"
                    value={cur.mode}
                    onChange={(e) => {
                      const mode = e.target.value as "off" | "fixed" | "search";
                      setBehaviorSpace((prev) => ({
                        ...prev,
                        [b.key]: {
                          mode,
                          fixed_value: cur.fixed_value ?? b.default_value,
                          search_values: cur.search_values?.length ? cur.search_values : b.default_sweep
                        }
                      }));
                    }}
                  >
                    <option value="off">關</option>
                    <option value="fixed">定值</option>
                    <option value="search">搜尋</option>
                  </select>
                </div>
                {cur.mode === "fixed" && (
                  <input
                    type="number"
                    step="any"
                    className="h-6 w-full rounded border border-white/10 bg-slate-950 px-1.5 font-mono text-[11px]"
                    value={cur.fixed_value}
                    onChange={(e) =>
                      setBehaviorSpace((prev) => ({
                        ...prev,
                        [b.key]: { ...cur, fixed_value: Number(e.target.value) || 0 }
                      }))
                    }
                  />
                )}
                {cur.mode === "search" && (
                  <input
                    className="h-6 w-full rounded border border-white/10 bg-slate-950 px-1.5 font-mono text-[11px]"
                    value={(cur.search_values ?? b.default_sweep).join(", ")}
                    onChange={(e) => {
                      const vals = e.target.value
                        .split(",")
                        .map((s) => Number(s.trim()))
                        .filter((n) => Number.isFinite(n));
                      setBehaviorSpace((prev) => ({
                        ...prev,
                        [b.key]: { ...cur, search_values: vals }
                      }));
                    }}
                  />
                )}
              </div>
            );
          })}
        </div>
      </div>

      {/* 4. 環境設定 + 啟動 */}
      <div className="flex flex-wrap items-end justify-between gap-3 rounded-xl border border-white/10 bg-slate-950/60 p-3">
        <div className="grid grid-cols-2 gap-2 sm:grid-cols-5">
          <label className="text-[11px] text-slate-400">
            手續費 (%)
            <input
              type="number"
              step="0.01"
              className="mt-1 h-7 w-full rounded border border-white/10 bg-slate-900 px-2 font-mono text-xs text-slate-100"
              value={feeRatePct}
              onChange={(e) => setFeeRatePct(Number(e.target.value) || 0)}
            />
          </label>
          <label className="text-[11px] text-slate-400">
            滑價 (%)
            <input
              type="number"
              step="0.01"
              className="mt-1 h-7 w-full rounded border border-white/10 bg-slate-900 px-2 font-mono text-xs text-slate-100"
              value={slippagePct}
              onChange={(e) => setSlippagePct(Number(e.target.value) || 0)}
            />
          </label>
          <label className="text-[11px] text-slate-400">
            年化拖曳 (%)
            <input
              type="number"
              step="0.1"
              className="mt-1 h-7 w-full rounded border border-white/10 bg-slate-900 px-2 font-mono text-xs text-slate-100"
              value={annualDragPct}
              onChange={(e) => setAnnualDragPct(Number(e.target.value) || 0)}
            />
          </label>
          <label className="text-[11px] text-slate-400">
            殖利率還原 (%)
            <input
              type="number"
              step="0.1"
              className="mt-1 h-7 w-full rounded border border-white/10 bg-slate-900 px-2 font-mono text-xs text-slate-100"
              value={dividendPct}
              onChange={(e) => setDividendPct(Number(e.target.value) || 0)}
            />
          </label>
          <label className="text-[11px] text-slate-400">
            候選上限
            <input
              type="number"
              className="mt-1 h-7 w-full rounded border border-white/10 bg-slate-900 px-2 font-mono text-xs text-slate-100"
              value={maxCandidates}
              onChange={(e) => setMaxCandidates(Number(e.target.value) || 120)}
            />
          </label>
        </div>
        <Button size="sm" loading={searchMutation.isPending} onClick={() => searchMutation.mutate()}>
          <Play className="h-3.5 w-3.5" /> 啟動多引擎＋行為搜尋
        </Button>
      </div>

      {candidates.length > 0 && (
        <div className="overflow-x-auto rounded-xl border border-white/10 bg-slate-950/60 p-3">
          <div className="mb-2 text-xs font-semibold text-slate-200">
            多引擎搜尋結果（前 {candidates.length} 名）
          </div>
          <table className="w-full text-left text-xs">
            <thead>
              <tr className="border-b border-white/10 text-slate-400">
                <th className="py-1.5 pr-2">#</th>
                <th className="px-2 py-1.5">邏輯（引擎與因子參數）</th>
                <th className="px-2 py-1.5">行為（方向 / 槓桿 / 風控）</th>
                <th className="px-2 py-1.5 text-right">樣本內年化 / 回撤</th>
                <th className="px-2 py-1.5 text-right">盲測年化 / 回撤</th>
                <th className="px-2 py-1.5 text-right">全樣本年化 / 回撤</th>
                <th className="px-2 py-1.5 text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-white/5 font-mono">
              {candidates.slice(0, 30).map((c) => {
                const engSummary = (c.spec.engines ?? [])
                  .filter((e) => e.enabled)
                  .map((e) => {
                    const activeVals = factors
                      .map((f) => {
                        const p = getParam(e, f.key);
                        return p.mode !== "off" ? `${f.key}=${p.fixed_value}` : null;
                      })
                      .filter(Boolean)
                      .join(", ");
                    return `${e.name}(${activeVals || "無"})`;
                  })
                  .join(" + ");
                const isExpanded = expandedHash === c.spec_hash;
                return (
                  <Fragment key={c.spec_hash}>
                    <tr className="hover:bg-white/[0.02]">
                      <td className="py-1.5 pr-2 text-slate-400">{c.rank}</td>
                      <td className="max-w-[280px] truncate px-2 py-1.5 text-slate-200" title={engSummary}>
                        [{c.spec.fusion_mode}] {engSummary}
                      </td>
                      <td className="px-2 py-1.5 text-slate-300">
                        {c.spec.direction || "long_only"} · {c.spec.long_leverage}x
                        {c.spec.target_vol_pct ? ` · TV ${c.spec.target_vol_pct}%` : ""}
                        {c.spec.stop_loss_pct ? ` · SL ${c.spec.stop_loss_pct}%` : ""}
                        {c.spec.trailing_stop_pct ? ` · TS ${c.spec.trailing_stop_pct}%` : ""}
                        {c.spec.atr_stop_mult ? ` · ATR ${c.spec.atr_stop_mult}x` : ""}
                      </td>
                      <td className="px-2 py-1.5 text-right text-teal-300">
                        {c.train.annualized_return_pct.toFixed(1)}% / {c.train.max_drawdown_pct.toFixed(1)}%
                      </td>
                      <td className="px-2 py-1.5 text-right text-sky-300">
                        {c.test.annualized_return_pct.toFixed(1)}% / {c.test.max_drawdown_pct.toFixed(1)}%
                      </td>
                      <td className="px-2 py-1.5 text-right text-slate-100">
                        {c.full.annualized_return_pct.toFixed(1)}% / {c.full.max_drawdown_pct.toFixed(1)}%
                      </td>
                      <td className="px-2 py-1.5 text-right">
                        <div className="inline-flex items-center gap-1.5">
                          <button
                            type="button"
                            onClick={() => setExpandedHash(isExpanded ? null : c.spec_hash)}
                            className="rounded border border-white/10 px-2 py-0.5 text-[11px] text-slate-300 hover:border-teal-400/50"
                          >
                            {isExpanded ? "收合" : "詳情"}
                          </button>
                          <button
                            type="button"
                            disabled={savedHashes[c.spec_hash]}
                            onClick={async () => {
                              await resonanceApi.createModel({
                                name: `${instrumentId} 多引擎 #${c.rank} (${c.spec.fusion_mode})`,
                                instrument_id: instrumentId,
                                version_id: versionId,
                                symbol_label: instrumentId,
                                interval: interval || "1d",
                                spec_type: "multi_engine",
                                multi_engine_spec: c.spec,
                                source_method: `multi_engine_${c.spec.fusion_mode}`,
                                summary: c.full
                              });
                              setSavedHashes((prev) => ({ ...prev, [c.spec_hash]: true }));
                              queryClient.invalidateQueries({ queryKey: ["resonance-models"] });
                            }}
                            className="inline-flex items-center gap-1 rounded border border-teal-500/40 bg-teal-500/15 px-2 py-0.5 text-[11px] text-teal-200 hover:bg-teal-500/25 disabled:opacity-60"
                          >
                            {savedHashes[c.spec_hash] ? (
                              <>
                                <CheckCircle2 className="h-3 w-3" /> 已存
                              </>
                            ) : (
                              <>
                                <BookmarkPlus className="h-3 w-3" /> 存進成品庫
                              </>
                            )}
                          </button>
                        </div>
                      </td>
                    </tr>
                    {isExpanded && (
                      <tr>
                        <td colSpan={7} className="bg-slate-900/70 px-3 py-2 text-[11px] text-slate-300">
                          <div className="mb-1 font-semibold text-teal-300">完整參數明細：</div>
                          <div className="grid grid-cols-1 gap-2 md:grid-cols-2">
                            {(c.spec.engines ?? []).map((e) => (
                              <div key={e.id} className="rounded border border-white/10 bg-slate-950/60 p-2">
                                <div className="font-medium text-slate-100">{e.name}</div>
                                <div className="mt-1 flex flex-wrap gap-1.5">
                                  {factors.map((f) => {
                                    const p = getParam(e, f.key);
                                    if (p.mode === "off") return null;
                                    return (
                                      <span key={f.key} className="rounded bg-teal-500/10 px-1.5 py-0.5 text-[10px] text-teal-200">
                                        {f.label}: {p.fixed_value}
                                      </span>
                                    );
                                  })}
                                </div>
                              </div>
                            ))}
                          </div>
                        </td>
                      </tr>
                    )}
                  </Fragment>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
    </div>
  );
}
