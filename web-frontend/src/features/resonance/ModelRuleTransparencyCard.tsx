import { useState } from "react";
import { ChevronDown, Eye, FlaskConical } from "lucide-react";
import { Link } from "react-router-dom";
import type { ResonanceParams } from "../../shared/services/resonance";

export function ModelRuleTransparencyCard({
  params,
  contextLabel = "訊號引擎",
  futuresTargetVolPct
}: {
  params?: ResonanceParams | null;
  contextLabel?: string;
  futuresTargetVolPct?: number;
}) {
  const [open, setOpen] = useState(true);
  if (!params) return null;

  const tm = (params.trade_mode || "").toLowerCase();
  const isDualOR = tm === "dual_engine_or" || tm === "dual_engine_fast" || tm === "dual_engine_max_wave";
  const isFast = tm === "dual_engine_fast";

  const sizingText =
    futuresTargetVolPct && futuresTargetVolPct > 0
      ? `期貨離散口數控倉：目標年化波動 ${futuresTargetVolPct}%（動態增減口數，非純 0%/100%）`
      : params.target_vol_pct && params.target_vol_pct > 0
        ? `波動控倉開啟：目標波動 ${params.target_vol_pct}%（死帶 ${params.rebalance_deadband_pct ?? 15}%）`
        : "全有全無（0% 空手 ↔ 100% 滿倉；目標波動控倉 = 0 關閉）";

  const rules: { title: string; detail: string }[] = isDualOR
    ? [
        {
          title: "融合與倉位比例",
          detail: `雙引擎 OR 聯集（任一引擎亮燈即進場，全數熄燈才撤防）；${sizingText}`
        },
        {
          title: "引擎 1（短波段控波）買進／賣出",
          detail: `趨勢買進：收盤 > SMA(${params.slow_ma}) 且 EMA(${params.fast_ma}) > EMA(${params.mid_ma}) 且 ${params.vol_period}日下行波動 < ${params.calm_vol_cap_pct}%。趨勢賣出：連 ${params.exit_confirm_bars} 日收 < SMA(${params.slow_ma})、或 EMA(${params.fast_ma}) 跌破 EMA(${params.mid_ma})、或下行波動 ≥ ${params.calm_vol_cap_pct}%。`
        },
        {
          title: "引擎 1 抄底條件",
          detail: `在慢線上方 IBS < ${params.ibs_threshold}，或慢線下方 RSI(2) < ${params.bear_rebound_rsi2} 且 IBS < ${params.ibs_threshold} 買進；收盤 > 前日最高價即出場。`
        },
        {
          title: "引擎 2（底層常數展開揭露）",
          detail: `使用固定常數 SMA(200) 與相對波動比率 HV(10)/HV(120) > 1.25（高波警戒時須站上 EMA(${params.mid_ma}) 才續抱）；連 ${params.exit_confirm_bars} 日收 < SMA(200) 或高波破線出場；抄底條件同引擎 1。`
        },
        ...(isFast
          ? [
              {
                title: "快進點火通道（W1 啟用中）",
                detail: `只要收盤 > EMA(${params.mid_ma}) 且 EMA(${params.fast_ma}) > EMA(${params.mid_ma})，無視下行波動率門檻直接進場搶 V 轉。`
              }
            ]
          : [])
      ]
    : [
        {
          title: "訊號模式與倉位比例",
          detail: `模式：${params.trade_mode || "標準共鳴"}；${sizingText}`
        },
        {
          title: "均線與波動濾網",
          detail: `快線 ${params.fast_ma} / 中線 ${params.mid_ma} / 慢線 ${params.slow_ma}；跌破確認 ${params.exit_confirm_bars} 日；波動視窗 ${params.vol_period ?? "—"} 日上限 ${params.calm_vol_cap_pct ?? "—"}%。`
        },
        {
          title: "均值回歸與止損",
          detail: `IBS < ${params.ibs_threshold ?? "—"}；空頭反彈 RSI(2) < ${params.bear_rebound_rsi2 ?? "—"}；執行時點：${params.execution_mode || "next_open"}。`
        }
      ];

  return (
    <div className="rounded-xl border border-sky-400/20 bg-sky-400/[0.04] p-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <button
          type="button"
          onClick={() => setOpen((v) => !v)}
          className="flex items-center gap-2 text-left text-xs font-semibold text-sky-200"
        >
          <Eye className="h-4 w-4 text-sky-300" />
          <span>{contextLabel}完整規則與常數揭露（透明展開）</span>
          <ChevronDown className={`h-4 w-4 transition ${open ? "rotate-180" : ""}`} />
        </button>

        <Link
          to="/factor-research"
          className="inline-flex items-center gap-1.5 rounded-lg border border-teal-400/30 bg-teal-400/10 px-2.5 py-1 text-[11px] font-medium text-teal-200 hover:bg-teal-400/20"
        >
          <FlaskConical className="h-3.5 w-3.5" />
          前往因子研究
        </Link>
      </div>

      {open && (
        <div className="mt-2.5 grid gap-2 md:grid-cols-2">
          {rules.map((r) => (
            <div key={r.title} className="rounded-lg border border-white/[0.06] bg-slate-950/55 px-3 py-2">
              <div className="text-[11px] font-semibold text-teal-200">{r.title}</div>
              <div className="mt-1 text-[11px] leading-5 text-slate-300">{r.detail}</div>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
