type Props = {
  feeRatePct: number;
  slippagePct: number;
  onFeeRatePctChange: (v: number) => void;
  onSlippagePctChange: (v: number) => void;
};

export function EnvironmentInputs({
  feeRatePct,
  slippagePct,
  onFeeRatePctChange,
  onSlippagePctChange
}: Props) {
  return (
    <div className="inline-flex items-center gap-2 rounded-lg border border-white/10 bg-slate-950/60 px-2 py-1 text-[11px] text-slate-300">
      <label className="inline-flex items-center gap-1">
        <span className="text-slate-400">手續費%</span>
        <input
          type="number"
          step="0.01"
          min="0"
          className="h-6 w-14 rounded border border-white/10 bg-slate-900 px-1.5 font-mono text-[11px] text-slate-100"
          value={feeRatePct}
          onChange={(e) => onFeeRatePctChange(Math.max(0, Number(e.target.value) || 0))}
        />
      </label>
      <label className="inline-flex items-center gap-1">
        <span className="text-slate-400">滑價%</span>
        <input
          type="number"
          step="0.01"
          min="0"
          className="h-6 w-14 rounded border border-white/10 bg-slate-900 px-1.5 font-mono text-[11px] text-slate-100"
          value={slippagePct}
          onChange={(e) => onSlippagePctChange(Math.max(0, Number(e.target.value) || 0))}
        />
      </label>
    </div>
  );
}
