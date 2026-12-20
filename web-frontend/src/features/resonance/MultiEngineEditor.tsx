import { Plus, Power, Trash2 } from "lucide-react";
import {
  createDefaultEngineUnit,
  type EngineUnitSpec,
  type MultiEngineFusionMode,
  type MultiEngineSpec,
  type TriStateMode,
  type TriStateParam
} from "../../shared/services/resonance";
import { cn } from "../../shared/lib/cn";
import { Button } from "../../shared/ui/Button";

type ParamFieldKey =
  | "fast_ma_period"
  | "mid_ma_period"
  | "slow_ma_period"
  | "exit_confirm_bars"
  | "downside_vol_period"
  | "calm_vol_cap_pct"
  | "rel_vol_short_period"
  | "rel_vol_long_period"
  | "rel_vol_ratio_cap"
  | "rel_vol_guard_ma_period"
  | "ibs_threshold"
  | "bear_rebound_rsi2";

const PARAM_DEFS: { key: ParamFieldKey; label: string; hint: string; step?: string }[] = [
  { key: "fast_ma_period", label: "快線 EMA", hint: "短均線期數（需配中線）", step: "1" },
  { key: "mid_ma_period", label: "中線 EMA", hint: "波段中軸線期數", step: "1" },
  { key: "slow_ma_period", label: "慢線 SMA", hint: "牛熊分界線（如 80 或 200）", step: "1" },
  { key: "exit_confirm_bars", label: "跌破確認天數", hint: "連跌幾日收於慢線下才撤防", step: "1" },
  { key: "downside_vol_period", label: "下行波動視窗", hint: "計算負報酬波動天數（如 20）", step: "1" },
  { key: "calm_vol_cap_pct", label: "下行波動上限 %", hint: "超過此 % 強制避險熄燈", step: "1" },
  { key: "rel_vol_short_period", label: "短波 HV 天數", hint: "相對波動分子天數（如 10）", step: "1" },
  { key: "rel_vol_long_period", label: "長波 HV 天數", hint: "相對波動分母基準（如 120）", step: "1" },
  { key: "rel_vol_ratio_cap", label: "相對波動倍數上限", hint: "短波/長波超過此倍數警戒（如 1.25）", step: "0.05" },
  { key: "rel_vol_guard_ma_period", label: "高波防守均線 EMA", hint: "高波警戒時須站上此線才續抱", step: "1" },
  { key: "ibs_threshold", label: "IBS 抄底門檻", hint: "(收-低)/(高-低) 小於此值觸發", step: "0.01" },
  { key: "bear_rebound_rsi2", label: "慢線下 RSI(2) 抄底", hint: "跌破慢線時須同時 RSI(2) 小於此值", step: "1" }
];

const FUSION_OPTIONS: { value: MultiEngineFusionMode; label: string; desc: string }[] = [
  { value: "or", label: "OR 聯集（任一亮燈即滿倉）", desc: "任一啟用引擎亮燈即為 100%，全數熄燈才空手。" },
  { value: "equal_weight", label: "等權分倉（按亮燈比例）", desc: "每顆亮燈引擎貢獻 1/N 倉位，平滑切換。" },
  { value: "majority", label: "多數決（> 半數亮燈滿倉）", desc: "超過半數啟用引擎同意才滿倉進場。" },
  { value: "and", label: "AND 共識（全數亮燈才滿倉）", desc: "所有啟用引擎皆同意才進場，最嚴格過濾。" }
];

export function describeEnginePlainRules(eng: EngineUnitSpec): string[] {
  const lines: string[] = [];
  const slowOn = eng.slow_ma_period.mode !== "off";
  const maOn = eng.fast_ma_period.mode !== "off" && eng.mid_ma_period.mode !== "off";
  const dnOn = eng.downside_vol_period.mode !== "off" && eng.calm_vol_cap_pct.mode !== "off";
  const rvOn =
    eng.rel_vol_short_period.mode !== "off" &&
    eng.rel_vol_long_period.mode !== "off" &&
    eng.rel_vol_ratio_cap.mode !== "off";
  const exitBars = eng.exit_confirm_bars.mode === "off" ? 3 : Math.round(eng.exit_confirm_bars.fixed_value || 3);

  const conds: string[] = [];
  if (slowOn) conds.push(`收盤 > SMA(${eng.slow_ma_period.fixed_value})`);
  if (maOn) conds.push(`EMA(${eng.fast_ma_period.fixed_value}) > EMA(${eng.mid_ma_period.fixed_value})`);
  if (dnOn) conds.push(`${eng.downside_vol_period.fixed_value}日下行波動 < ${eng.calm_vol_cap_pct.fixed_value}%`);
  if (rvOn) {
    const g = eng.rel_vol_guard_ma_period.mode !== "off" ? eng.rel_vol_guard_ma_period.fixed_value : eng.mid_ma_period.fixed_value;
    conds.push(
      `HV(${eng.rel_vol_short_period.fixed_value})/HV(${eng.rel_vol_long_period.fixed_value}) ≤ ${eng.rel_vol_ratio_cap.fixed_value}（或站上 EMA(${g})）`
    );
  }
  lines.push(`趨勢買進：${conds.length ? conds.join(" 且 ") : "無條件常駐做多"}`);

  const exits: string[] = [];
  if (slowOn) exits.push(`連續 ${exitBars} 日收 < SMA(${eng.slow_ma_period.fixed_value})`);
  if (maOn) exits.push(`EMA(${eng.fast_ma_period.fixed_value}) < EMA(${eng.mid_ma_period.fixed_value}) 且破中線`);
  if (dnOn) exits.push(`下行波動 ≥ ${eng.calm_vol_cap_pct.fixed_value}%`);
  if (rvOn) exits.push(`相對波動超標且跌破防守線`);
  lines.push(`趨勢賣出：${exits.length ? exits.join(" 或 ") : "無趨勢出場"}`);

  if (eng.ibs_threshold.mode !== "off") {
    const bear =
      eng.bear_rebound_rsi2.mode !== "off"
        ? `；慢線下方需同時 RSI(2) < ${eng.bear_rebound_rsi2.fixed_value}`
        : "";
    lines.push(`抄底買賣：IBS < ${eng.ibs_threshold.fixed_value}${bear} 進場；收盤 > 昨高出場`);
  } else {
    lines.push("抄底買賣：已關閉");
  }
  lines.push(
    eng.fast_entry_enabled && maOn
      ? `快進通道（W1）：開啟 — 收盤 > EMA(${eng.mid_ma_period.fixed_value}) 且快線 > 中線即無視波動率直接進場`
      : "快進通道（W1）：關閉"
  );
  return lines;
}

export function MultiEngineEditor({
  spec,
  onChange,
  allowSearchMode = true,
  compact = false
}: {
  spec: MultiEngineSpec;
  onChange: (next: MultiEngineSpec) => void;
  allowSearchMode?: boolean;
  compact?: boolean;
}) {
  const inputCls =
    "h-8 rounded border border-white/10 bg-slate-950/80 px-2 text-xs text-slate-100 outline-none focus:border-teal-400/50";

  const updateEngine = (idx: number, patch: Partial<EngineUnitSpec>) => {
    const engines = spec.engines.map((e, i) => (i === idx ? { ...e, ...patch } : e));
    onChange({ ...spec, engines });
  };

  const updateTri = (idx: number, key: ParamFieldKey, next: TriStateParam) => {
    const engines = spec.engines.map((e, i) => (i === idx ? { ...e, [key]: next } : e));
    onChange({ ...spec, engines });
  };

  const addEngine = () => {
    const nextIdx = spec.engines.length + 1;
    onChange({
      ...spec,
      engines: [...spec.engines, createDefaultEngineUnit(nextIdx)]
    });
  };

  const removeEngine = (idx: number) => {
    if (spec.engines.length <= 1) return;
    onChange({
      ...spec,
      engines: spec.engines.filter((_, i) => i !== idx)
    });
  };

  const activeFusion = FUSION_OPTIONS.find((f) => f.value === spec.fusion_mode) ?? FUSION_OPTIONS[0];

  return (
    <div className="space-y-4">
      <div className="grid gap-3 rounded-xl border border-white/10 bg-slate-900/50 p-3 md:grid-cols-2 xl:grid-cols-5">
        <label className="block xl:col-span-2">
          <span className="mb-1 block text-[11px] text-slate-400">多引擎融合方式（共 {spec.engines.filter((e) => e.enabled).length} / {spec.engines.length} 顆啟用）</span>
          <select
            className="h-9 w-full rounded-lg border border-white/10 bg-slate-950/80 px-2.5 text-xs text-slate-100 outline-none focus:border-teal-400/50"
            value={spec.fusion_mode}
            onChange={(e) => onChange({ ...spec, fusion_mode: e.target.value as MultiEngineFusionMode })}
          >
            {FUSION_OPTIONS.map((opt) => (
              <option key={opt.value} value={opt.value}>
                {opt.label}
              </option>
            ))}
          </select>
          <span className="mt-1 block text-[10px] text-slate-500">{activeFusion.desc}</span>
        </label>

        <label className="block">
          <span className="mb-1 block text-[11px] text-slate-400">模擬槓桿倍數 (x)</span>
          <input
            type="number"
            step="0.5"
            min="0.5"
            max="5"
            className="h-9 w-full rounded-lg border border-white/10 bg-slate-950/80 px-2.5 text-xs text-slate-100"
            value={spec.long_leverage}
            onChange={(e) => onChange({ ...spec, long_leverage: Number(e.target.value) || 1 })}
          />
        </label>

        <label className="block">
          <span className="mb-1 block text-[11px] text-slate-400">目標年化波動控倉 % (0=全關)</span>
          <input
            type="number"
            step="5"
            min="0"
            max="120"
            className="h-9 w-full rounded-lg border border-white/10 bg-slate-950/80 px-2.5 text-xs text-slate-100"
            value={spec.target_vol_pct}
            onChange={(e) => onChange({ ...spec, target_vol_pct: Math.max(0, Number(e.target.value) || 0) })}
          />
        </label>

        <div className="flex items-end">
          <Button type="button" variant="secondary" icon={Plus} className="w-full" onClick={addEngine}>
            新增第 {spec.engines.length + 1} 顆引擎
          </Button>
        </div>
      </div>

      <div className="space-y-3">
        {spec.engines.map((eng, idx) => {
          const rules = describeEnginePlainRules(eng);
          return (
            <div
              key={`${eng.id}-${idx}`}
              className={cn(
                "rounded-xl border p-3 transition",
                eng.enabled ? "border-teal-400/25 bg-slate-900/45" : "border-white/5 bg-slate-950/40 opacity-60"
              )}
            >
              <div className="flex flex-wrap items-center justify-between gap-2 border-b border-white/[0.06] pb-2.5">
                <div className="flex items-center gap-2">
                  <button
                    type="button"
                    onClick={() => updateEngine(idx, { enabled: !eng.enabled })}
                    className={cn(
                      "inline-flex items-center gap-1.5 rounded-lg border px-2.5 py-1 text-xs font-medium",
                      eng.enabled
                        ? "border-teal-400/40 bg-teal-400/15 text-teal-200"
                        : "border-white/10 bg-white/5 text-slate-400"
                    )}
                  >
                    <Power className="h-3.5 w-3.5" />
                    {eng.enabled ? "啟用中" : "已停用"}
                  </button>
                  <input
                    className="h-8 w-64 rounded border border-white/10 bg-slate-950/70 px-2.5 text-xs font-semibold text-slate-100 outline-none focus:border-teal-400/50"
                    value={eng.name}
                    onChange={(e) => updateEngine(idx, { name: e.target.value })}
                  />
                </div>

                <div className="flex items-center gap-2">
                  <label className="inline-flex cursor-pointer items-center gap-1.5 rounded-lg border border-white/10 bg-white/[0.03] px-2.5 py-1 text-xs text-slate-200">
                    <input
                      type="checkbox"
                      className="accent-teal-400"
                      checked={eng.fast_entry_enabled}
                      onChange={(e) => updateEngine(idx, { fast_entry_enabled: e.target.checked })}
                    />
                    快進點火通道 (W1)
                  </label>
                  {spec.engines.length > 1 && (
                    <button
                      type="button"
                      onClick={() => removeEngine(idx)}
                      className="inline-flex items-center gap-1 rounded-lg border border-rose-400/25 bg-rose-400/10 px-2 py-1 text-xs text-rose-200 hover:bg-rose-400/20"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                      移除
                    </button>
                  )}
                </div>
              </div>

              <div className="mt-2.5 rounded-lg border border-sky-400/15 bg-sky-400/[0.04] px-3 py-2 text-[11px] leading-5 text-slate-300">
                {rules.map((line, rIdx) => (
                  <div key={rIdx}>• {line}</div>
                ))}
              </div>

              <div className={cn("mt-3 grid gap-2", compact ? "md:grid-cols-2 xl:grid-cols-3" : "md:grid-cols-2 xl:grid-cols-4")}>
                {PARAM_DEFS.map((def) => {
                  const tp = eng[def.key];
                  const modes: { m: TriStateMode; label: string }[] = allowSearchMode
                    ? [
                        { m: "off", label: "關閉" },
                        { m: "fixed", label: "定值" },
                        { m: "search", label: "搜尋" }
                      ]
                    : [
                        { m: "off", label: "關閉" },
                        { m: "fixed", label: "定值" }
                      ];

                  return (
                    <div key={def.key} className="rounded-lg border border-white/[0.06] bg-slate-950/50 p-2">
                      <div className="flex items-center justify-between gap-1">
                        <span className="text-[11px] font-medium text-slate-200" title={def.hint}>
                          {def.label}
                        </span>
                        <div className="flex rounded border border-white/10 bg-slate-900 p-0.5">
                          {modes.map(({ m, label }) => (
                            <button
                              key={m}
                              type="button"
                              onClick={() => updateTri(idx, def.key, { ...tp, mode: m })}
                              className={cn(
                                "rounded px-1.5 py-0.5 text-[10px] transition",
                                tp.mode === m
                                  ? m === "off"
                                    ? "bg-slate-700 text-slate-200"
                                    : m === "fixed"
                                      ? "bg-teal-400/20 text-teal-200"
                                      : "bg-amber-400/20 text-amber-200"
                                  : "text-slate-500 hover:text-slate-300"
                              )}
                            >
                              {label}
                            </button>
                          ))}
                        </div>
                      </div>
                      <div className="mt-1 text-[10px] text-slate-500">{def.hint}</div>
                      {tp.mode === "fixed" && (
                        <input
                          type="number"
                          step={def.step ?? "1"}
                          className={`${inputCls} mt-1.5 w-full`}
                          value={tp.fixed_value}
                          onChange={(e) =>
                            updateTri(idx, def.key, { ...tp, fixed_value: Number(e.target.value) || 0 })
                          }
                        />
                      )}
                      {tp.mode === "search" && (
                        <input
                          type="text"
                          className={`${inputCls} mt-1.5 w-full font-mono`}
                          placeholder="逗號分隔候選值，如 5,10,20"
                          value={(tp.search_values ?? [tp.fixed_value]).join(", ")}
                          onChange={(e) => {
                            const vals = e.target.value
                              .split(",")
                              .map((s) => Number(s.trim()))
                              .filter((v) => Number.isFinite(v) && v > 0);
                            updateTri(idx, def.key, {
                              ...tp,
                              search_values: vals.length ? vals : [tp.fixed_value]
                            });
                          }}
                        />
                      )}
                    </div>
                  );
                })}
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}
