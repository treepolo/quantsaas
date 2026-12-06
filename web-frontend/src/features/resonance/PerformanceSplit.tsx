import type { ReactNode } from "react";
import {
  formatUnderwaterDuration,
  type ResonanceParams,
  type ResonanceSavedModel
} from "../../shared/services/resonance";

export function fmtPct(v?: number, signed = true) {
  if (v === undefined || v === null || !Number.isFinite(v)) return "-";
  return `${signed && v > 0 ? "+" : ""}${v.toFixed(2)}%`;
}

/** 統一的區間績效列：模型卡（四市平均）與策略卡（組合實算）共用同一版面與欄位。 */
export type SplitRowData = {
  key: "full" | "train" | "test";
  label: string;
  hint: string;
  ann?: number;
  dd?: number;
  calmar?: number;
  uwDays?: number;
  uwBars?: number;
  uwOngoing?: boolean;
  upWave?: number;
  downWave?: number;
  invested?: number;
  yearlyWin?: number;
  refText?: string;
};

export const SPLIT_LABELS: Record<SplitRowData["key"], { label: string; hint: string }> = {
  full: { label: "全區間", hint: "全部歷史" },
  train: { label: "訓練集", hint: "< 2016" },
  test: { label: "測驗集", hint: "2016 ~ 今" }
};

export function SplitMetricsTable({
  rows,
  title,
  showWin,
  showRef,
  footnote
}: {
  rows: SplitRowData[];
  title?: ReactNode;
  showWin?: boolean;
  showRef?: boolean;
  footnote?: ReactNode;
}) {
  return (
    <div className="mb-2.5 overflow-x-auto rounded-lg border border-white/10 bg-slate-950/60 p-2">
      {title && <div className="mb-1 text-[11px] font-medium text-slate-300">{title}</div>}
      <table className="w-full text-right font-mono text-[11px]">
        <thead className="text-[10px] text-slate-500">
          <tr>
            <th className="py-0.5 pr-2 text-left font-sans">區間</th>
            <th className="py-0.5 pr-2">年化</th>
            <th className="py-0.5 pr-2">最大回撤</th>
            <th className="py-0.5 pr-2">Calmar</th>
            <th className="py-0.5 pr-2">最長水下</th>
            <th className="py-0.5 pr-2 text-sky-300">上漲波捕捉</th>
            <th className="py-0.5 pr-2">下跌波均報</th>
            <th className="py-0.5 pr-2">持倉%</th>
            {showWin && <th className="py-0.5 pr-2">年度勝率</th>}
            {showRef && <th className="py-0.5">買持對照 (1x / 槓桿)</th>}
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => (
            <tr key={r.key} className="border-t border-white/5 text-slate-200">
              <td className="py-1 pr-2 text-left font-sans">
                <span className="font-medium text-slate-100">{r.label}</span>
                <span className="ml-1 text-[9px] text-slate-500">{r.hint}</span>
              </td>
              <td className="py-1 pr-2 font-semibold text-emerald-300">{fmtPct(r.ann)}</td>
              <td className="py-1 pr-2 text-rose-300">{r.dd !== undefined ? `${r.dd.toFixed(1)}%` : "-"}</td>
              <td className="py-1 pr-2 text-teal-300">{r.calmar !== undefined ? r.calmar.toFixed(2) : "-"}</td>
              <td className="py-1 pr-2 text-amber-300">
                {formatUnderwaterDuration(r.uwDays, r.uwBars, r.uwOngoing)}
              </td>
              <td className="py-1 pr-2 text-sky-300">{r.upWave !== undefined ? `${r.upWave.toFixed(1)}%` : "-"}</td>
              <td className={`py-1 pr-2 ${(r.downWave ?? 0) >= 0 ? "text-emerald-300" : "text-rose-300"}`}>
                {fmtPct(r.downWave)}
              </td>
              <td className="py-1 pr-2 text-amber-200">{r.invested !== undefined ? `${r.invested.toFixed(0)}%` : "-"}</td>
              {showWin && (
                <td className="py-1 pr-2 text-sky-300">
                  {r.yearlyWin !== undefined ? `${Math.min(100, r.yearlyWin).toFixed(0)}%` : "-"}
                </td>
              )}
              {showRef && <td className="py-1 text-[10px] text-slate-400">{r.refText ?? "-"}</td>}
            </tr>
          ))}
        </tbody>
      </table>
      {footnote && <div className="mt-1 text-[10px] text-slate-500">{footnote}</div>}
    </div>
  );
}

/** 結構化模型設定標籤（直接由參數讀取，模型卡與策略卡共用）。 */
export function ModelSpecChips({
  params,
  futuresSignalOnly = false
}: {
  params: ResonanceParams;
  futuresSignalOnly?: boolean;
}) {
  const p = params;
  const chip = "rounded bg-slate-800 px-1.5 py-0.5";
  return (
    <div className="flex flex-wrap items-center gap-1.5 font-mono text-[10px] text-slate-200">
      <span className={`${chip} text-teal-200`}>引擎={p.trade_mode}</span>
      <span className={chip}>
        MA={p.fast_ma}/{p.mid_ma}/{p.slow_ma}
      </span>
      {futuresSignalOnly ? (
        <span className={`${chip} ${p.allow_short ? "text-sky-200" : "text-emerald-200"}`}>
          方向={p.allow_short ? "多空雙向" : "純做多"}
        </span>
      ) : (
        <>
          <span className={chip}>
            槓桿={p.long_leverage}x{p.allow_short ? `/-${p.short_leverage}x` : "(純多)"}
          </span>
          <span className={`${chip} text-amber-200`}>
            控倉={p.target_vol_pct ? `TV${p.target_vol_pct}%/帶${p.rebalance_deadband_pct ?? 15}%` : "100%滿倉"}
          </span>
        </>
      )}
      {(p.ibs_threshold ?? 0) > 0 && <span className={chip}>IBS&lt;{p.ibs_threshold}</span>}
      {(p.calm_vol_cap_pct ?? 0) > 0 && (
        <span className={chip}>
          下行波&lt;{p.calm_vol_cap_pct}%({p.vol_period ?? 20}d)
        </span>
      )}
      {(p.bear_rebound_rsi2 ?? 0) > 0 && <span className={chip}>熊RSI2&lt;{p.bear_rebound_rsi2}</span>}
      <span className={chip}>確認={p.exit_confirm_bars}根</span>
      <span className={chip}>
        停損=
        {(p.stop_loss_pct ?? 0) > 0 || (p.trailing_stop_pct ?? 0) > 0 || (p.atr_stop_mult ?? 0) > 0
          ? `SL${p.stop_loss_pct ?? 0}%/TS${p.trailing_stop_pct ?? 0}%/ATR${p.atr_stop_mult ?? 0}`
          : "無"}
      </span>
    </div>
  );
}

function modelSignature(p: ResonanceParams): string {
  return [
    p.trade_mode,
    p.long_leverage,
    p.allow_short ? p.short_leverage : 0,
    p.target_vol_pct ?? 0,
    p.ibs_threshold ?? 0,
    p.calm_vol_cap_pct ?? 0,
    p.bear_rebound_rsi2 ?? 0,
    p.exit_confirm_bars,
    p.fast_ma,
    p.mid_ma,
    p.slow_ma
  ].join("|");
}

/** 依參數指紋回溯模型庫中的同款模型（找不到代表該模型尚未入庫）。 */
export function matchLibraryModel(
  params: ResonanceParams | undefined,
  models: ResonanceSavedModel[]
): ResonanceSavedModel | undefined {
  if (!params) return undefined;
  const sig = modelSignature(params);
  return models.find((m) => modelSignature(m.params) === sig);
}
