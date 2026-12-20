export type BehaviorState = {
  direction: "long_only" | "short_only" | "both";
  longLeverage: number;
  shortLeverage: number;
  targetVolPct: number;
  rebalanceDeadbandPct: number;
  stopLossPct: number;
  trailingStopPct: number;
  atrPeriod: number;
  atrStopMult: number;
  takeProfitPct: number;
};

export const DEFAULT_BEHAVIOR_STATE: BehaviorState = {
  direction: "long_only",
  longLeverage: 1,
  shortLeverage: 1,
  targetVolPct: 0,
  rebalanceDeadbandPct: 15,
  stopLossPct: 0,
  trailingStopPct: 0,
  atrPeriod: 14,
  atrStopMult: 0,
  takeProfitPct: 0
};

export function behaviorToPayload(b: BehaviorState) {
  return {
    direction: b.direction,
    long_leverage: b.longLeverage > 0 ? b.longLeverage : 1,
    short_leverage: b.shortLeverage > 0 ? b.shortLeverage : 1,
    target_vol_pct: Math.max(0, b.targetVolPct || 0),
    rebalance_deadband_pct: b.rebalanceDeadbandPct > 0 ? b.rebalanceDeadbandPct : 15,
    stop_loss_pct: Math.max(0, b.stopLossPct || 0),
    trailing_stop_pct: Math.max(0, b.trailingStopPct || 0),
    atr_period: b.atrPeriod > 0 ? b.atrPeriod : 14,
    atr_stop_mult: Math.max(0, b.atrStopMult || 0),
    take_profit_pct: Math.max(0, b.takeProfitPct || 0)
  };
}

export function BehaviorControls({
  value,
  onChange
}: {
  value: BehaviorState;
  onChange: (next: BehaviorState) => void;
}) {
  const set = <K extends keyof BehaviorState>(k: K, v: BehaviorState[K]) =>
    onChange({ ...value, [k]: v });

  const inputCls =
    "h-6 w-12 rounded border border-white/10 bg-slate-900 px-1 font-mono text-[11px] text-slate-100";

  return (
    <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1.5 rounded-lg border border-cyan-400/25 bg-cyan-500/[0.06] px-2.5 py-1.5 text-[11px] text-slate-200">
      <span className="font-semibold text-cyan-300">行為</span>
      <label className="inline-flex items-center gap-1">
        <span className="text-slate-400">方向</span>
        <select
          className="h-6 rounded border border-white/10 bg-slate-900 px-1 text-[11px] text-slate-100"
          value={value.direction}
          onChange={(e) => set("direction", e.target.value as BehaviorState["direction"])}
        >
          <option value="long_only">純多</option>
          <option value="both">多空</option>
          <option value="short_only">純空</option>
        </select>
      </label>
      <label className="inline-flex items-center gap-1">
        <span className="text-slate-400">多槓桿</span>
        <input
          type="number"
          step="any"
          min="0.1"
          className={inputCls}
          value={value.longLeverage}
          onChange={(e) => set("longLeverage", Math.max(0.1, Number(e.target.value) || 1))}
        />
      </label>
      <label className="inline-flex items-center gap-1">
        <span className="text-slate-400">空槓桿</span>
        <input
          type="number"
          step="any"
          min="0.1"
          className={inputCls}
          value={value.shortLeverage}
          onChange={(e) => set("shortLeverage", Math.max(0.1, Number(e.target.value) || 1))}
        />
      </label>
      <label className="inline-flex items-center gap-1">
        <span className="text-slate-400">目標波動%</span>
        <input
          type="number"
          step="any"
          min="0"
          className={inputCls}
          value={value.targetVolPct}
          onChange={(e) => set("targetVolPct", Math.max(0, Number(e.target.value) || 0))}
        />
      </label>
      <label className="inline-flex items-center gap-1">
        <span className="text-slate-400">緩衝%</span>
        <input
          type="number"
          step="any"
          min="0"
          className={inputCls}
          value={value.rebalanceDeadbandPct}
          onChange={(e) => set("rebalanceDeadbandPct", Math.max(0, Number(e.target.value) || 0))}
        />
      </label>
      <label className="inline-flex items-center gap-1">
        <span className="text-slate-400">停損%</span>
        <input
          type="number"
          step="any"
          min="0"
          className={inputCls}
          value={value.stopLossPct}
          onChange={(e) => set("stopLossPct", Math.max(0, Number(e.target.value) || 0))}
        />
      </label>
      <label className="inline-flex items-center gap-1">
        <span className="text-slate-400">移動停利%</span>
        <input
          type="number"
          step="any"
          min="0"
          className={inputCls}
          value={value.trailingStopPct}
          onChange={(e) => set("trailingStopPct", Math.max(0, Number(e.target.value) || 0))}
        />
      </label>
      <label className="inline-flex items-center gap-1">
        <span className="text-slate-400">ATR週期</span>
        <input
          type="number"
          step="1"
          min="1"
          className={inputCls}
          value={value.atrPeriod}
          onChange={(e) => set("atrPeriod", Math.max(1, Math.round(Number(e.target.value) || 14)))}
        />
      </label>
      <label className="inline-flex items-center gap-1">
        <span className="text-slate-400">ATR倍數</span>
        <input
          type="number"
          step="any"
          min="0"
          className={inputCls}
          value={value.atrStopMult}
          onChange={(e) => set("atrStopMult", Math.max(0, Number(e.target.value) || 0))}
        />
      </label>
      <label className="inline-flex items-center gap-1">
        <span className="text-slate-400">停利%</span>
        <input
          type="number"
          step="any"
          min="0"
          className={inputCls}
          value={value.takeProfitPct}
          onChange={(e) => set("takeProfitPct", Math.max(0, Number(e.target.value) || 0))}
        />
      </label>
    </div>
  );
}
