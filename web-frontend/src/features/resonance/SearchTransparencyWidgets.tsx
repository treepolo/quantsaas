import { useMemo, useState } from "react";
import { CheckCircle2, ChevronDown, ChevronUp, ShieldCheck, TerminalSquare } from "lucide-react";
import type {
  ResonanceTraceMode,
  SearchAuditSummary,
  SearchGridAxis,
  SearchObservation,
  SearchTraceEvent,
  SearchVerifyResult
} from "../../shared/services/resonance";
import { Button } from "../../shared/ui/Button";

function fmtDateMs(ms?: number) {
  if (!ms || ms <= 0) return "-";
  return new Date(ms).toISOString().slice(0, 10);
}

function fmtDateTimeMs(ms?: number) {
  if (!ms || ms <= 0) return "-";
  return new Date(ms).toISOString().replace("T", " ").slice(0, 19);
}

/** 區塊 0+1：零洩漏防作弊契約、資料截斷範圍、Seed、指紋與各市場訓練／盲測對照表 */
export function SearchAuditBanner({
  audit,
  accent = "teal"
}: {
  audit?: SearchAuditSummary;
  accent?: "teal" | "sky" | "amber";
}) {
  const [open, setOpen] = useState(true);
  if (!audit) return null;

  const accentBorder =
    accent === "amber"
      ? "border-amber-500/25 bg-amber-500/[0.04]"
      : accent === "sky"
        ? "border-sky-500/25 bg-sky-500/[0.04]"
        : "border-teal-500/25 bg-teal-500/[0.04]";
  const accentText =
    accent === "amber" ? "text-amber-300" : accent === "sky" ? "text-sky-300" : "text-teal-300";

  const splitDesc =
    audit.split_mode === "cutoff_date" && audit.train_cutoff_ms
      ? `絕對日期物理截斷（訓練 ≤ ${fmtDateMs(audit.train_cutoff_ms)}）`
      : audit.split_mode === "ratio"
        ? "比例切分"
        : "全樣本（未保留盲測）";

  return (
    <div className={`rounded-xl border p-3 text-xs ${accentBorder}`}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <ShieldCheck className={`h-4 w-4 ${accentText}`} />
          <span className="font-semibold text-slate-100">零洩漏防作弊契約與資料截斷稽核</span>
          <span className="rounded border border-white/10 bg-slate-950/70 px-2 py-0.5 font-mono text-[11px] text-slate-400">
            Hash {audit.audit_hash}
          </span>
          <span className="rounded border border-white/10 bg-slate-950/70 px-2 py-0.5 font-mono text-[11px] text-slate-300">
            Seed {audit.seed}
          </span>
        </div>
        <button
          type="button"
          onClick={() => setOpen((v) => !v)}
          className="inline-flex items-center gap-1 text-[11px] text-slate-400 hover:text-slate-200"
        >
          {open ? <ChevronUp className="h-3.5 w-3.5" /> : <ChevronDown className="h-3.5 w-3.5" />}
          {open ? "收合稽核明細" : "展開稽核明細"}
        </button>
      </div>

      {open && (
        <div className="mt-3 space-y-3">
          <div className="grid grid-cols-1 gap-2 md:grid-cols-2 xl:grid-cols-4">
            <div className="rounded-lg border border-white/[0.06] bg-slate-950/60 p-2.5">
              <div className="text-[11px] text-slate-500">資料隔離與切分模式</div>
              <div className="mt-0.5 font-medium text-slate-100">{splitDesc}</div>
            </div>
            <div className="rounded-lg border border-white/[0.06] bg-slate-950/60 p-2.5">
              <div className="text-[11px] text-slate-500">成交執行時點假設</div>
              <div className="mt-0.5 font-medium text-slate-100">{audit.execution_assumption}</div>
            </div>
            <div className="rounded-lg border border-white/[0.06] bg-slate-950/60 p-2.5">
              <div className="text-[11px] text-slate-500">手續費／滑價／換月口徑</div>
              <div className="mt-0.5 font-medium text-slate-100">{audit.fee_summary}</div>
            </div>
            <div className="rounded-lg border border-white/[0.06] bg-slate-950/60 p-2.5">
              <div className="text-[11px] text-slate-500">計算量（實算 / 預計 K 棒）</div>
              <div className="mt-0.5 font-mono font-medium text-slate-100">
                {audit.computed_units.toLocaleString("zh-TW")} / {audit.total_units_planned.toLocaleString("zh-TW")}
              </div>
            </div>
          </div>

          {audit.markets && audit.markets.length > 0 && (
            <div className="overflow-x-auto rounded-lg border border-white/[0.06] bg-slate-950/60 p-2">
              <table className="w-full text-left text-[11px]">
                <thead>
                  <tr className="border-b border-white/10 text-slate-400">
                    <th className="py-1 pr-3">市場標的</th>
                    <th className="py-1 pr-3">訓練區間（搜尋可見）</th>
                    <th className="py-1 pr-3">盲測鎖定區間（事後揭露）</th>
                    <th className="py-1 pr-3 text-right">訓練 / 盲測根數</th>
                    <th className="py-1 text-right">搜尋期載入盲測</th>
                  </tr>
                </thead>
                <tbody>
                  {audit.markets.map((mk, idx) => (
                    <tr key={`${mk.label}-${idx}`} className="border-b border-white/5 last:border-0">
                      <td className="py-1 pr-3 font-medium text-slate-200">{mk.label}</td>
                      <td className="py-1 pr-3 font-mono text-emerald-300">
                        {fmtDateMs(mk.train_start_ms)} ～ {fmtDateMs(mk.train_end_ms)}
                      </td>
                      <td className="py-1 pr-3 font-mono text-slate-400">
                        {mk.test_start_ms ? `${fmtDateMs(mk.test_start_ms)} ～ ${fmtDateMs(mk.test_end_ms)}` : "全樣本或事後揭露"}
                      </td>
                      <td className="py-1 pr-3 text-right font-mono text-slate-300">
                        {mk.train_bars.toLocaleString("zh-TW")} / {mk.test_bars.toLocaleString("zh-TW")}
                      </td>
                      <td className="py-1 text-right font-mono text-emerald-300">
                        {mk.blind_loaded_in_search ? "是 (違規)" : "否（物理隔離）"}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}
    </div>
  );
}

/** 區塊 3+4：目標函數白箱公式、硬性淘汰門檻與候選淘汰原因統計條 */
export function SearchFormulaAndRejectPanel({ audit }: { audit?: SearchAuditSummary }) {
  if (!audit) return null;
  const stats = audit.reject_breakdown ?? [];
  const total = stats.reduce((s, r) => s + r.count, 0);

  return (
    <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
      <div className="rounded-xl border border-white/10 bg-slate-950/60 p-3 text-xs space-y-2">
        <div className="font-semibold text-slate-200">目標函數公式與硬性淘汰門檻（完全公開）</div>
        <div className="rounded-lg border border-white/[0.06] bg-slate-900/80 p-2 font-mono text-[11px] text-teal-200">
          {audit.formula_text}
        </div>
        <div className="space-y-1">
          {(audit.hard_constraints ?? []).map((c, idx) => (
            <div key={idx} className="flex items-start gap-1.5 text-[11px] text-slate-300">
              <span className="text-emerald-400">✓</span>
              <span>{c}</span>
            </div>
          ))}
        </div>
      </div>

      <div className="rounded-xl border border-white/10 bg-slate-950/60 p-3 text-xs space-y-2">
        <div className="flex items-center justify-between">
          <span className="font-semibold text-slate-200">候選淘汰原因統計（透明交代過濾比例）</span>
          <span className="font-mono text-[11px] text-slate-400">合計 {total.toLocaleString("zh-TW")} 組</span>
        </div>
        <div className="space-y-2">
          {stats.map((st) => {
            const pct = total > 0 ? (st.count / total) * 100 : 0;
            const barClass =
              st.tone === "success"
                ? "bg-emerald-400"
                : st.tone === "warning"
                  ? "bg-amber-400"
                  : st.tone === "error"
                    ? "bg-rose-400"
                    : "bg-slate-500";
            return (
              <div key={st.key} className="space-y-0.5">
                <div className="flex items-center justify-between text-[11px]">
                  <span className="text-slate-300">{st.label}</span>
                  <span className="font-mono text-slate-400">
                    {st.count.toLocaleString("zh-TW")} ({pct.toFixed(1)}%)
                  </span>
                </div>
                <div className="h-1.5 w-full overflow-hidden rounded-full bg-slate-800">
                  <div className={`h-full ${barClass}`} style={{ width: `${Math.min(100, pct)}%` }} />
                </div>
              </div>
            );
          })}
        </div>
      </div>
    </div>
  );
}

/** 區塊 5：核心參數格點覆蓋（對齊舊版 ParameterGridCoverage） */
export function SearchGridCoveragePanel({ axes }: { axes?: SearchGridAxis[] }) {
  const [open, setOpen] = useState(false);
  if (!axes || axes.length === 0) return null;

  return (
    <div className="rounded-xl border border-white/10 bg-slate-950/60 p-3 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <span className="font-semibold text-slate-200">核心參數格點覆蓋（{axes.length} 個參數軸）</span>
          <span className="ml-2 text-[11px] text-slate-500">
            證實搜尋均勻掃過上下界範圍；演化／固定／停用狀態皆明示
          </span>
        </div>
        <Button size="sm" variant="secondary" onClick={() => setOpen((v) => !v)}>
          {open ? "收合格點覆蓋" : "展開格點覆蓋"}
        </Button>
      </div>

      {open && (
        <div className="mt-3 grid gap-2.5 md:grid-cols-2 xl:grid-cols-3">
          {axes.map((axis) => {
            const width = 340;
            const height = 78;
            const pad = 22;
            const range = Math.max(1e-6, axis.max - axis.min);
            const px = (v: number) => pad + ((v - axis.min) / range) * (width - pad * 2);
            const maxCnt = Math.max(1, ...axis.points.map((p) => p.count));
            const stateText = axis.state === "evolving" ? "演化中" : axis.state === "fixed" ? "固定" : "停用";
            return (
              <div key={axis.key} className="rounded-lg border border-white/[0.06] bg-slate-900/60 p-2.5">
                <div className="mb-1 flex items-center justify-between gap-2">
                  <span className="truncate font-medium text-slate-200">{axis.label}</span>
                  <span className={axis.state === "evolving" ? "text-teal-300" : "text-slate-500"}>{stateText}</span>
                </div>
                <div className="mb-1 font-mono text-[11px] text-slate-500">
                  {axis.state === "evolving"
                    ? `${axis.points.length} / ${axis.grid_size} 格 · ${axis.total_count.toLocaleString("zh-TW")} 次`
                    : axis.state === "disabled"
                      ? "停用 (0)"
                      : `鎖定於 ${axis.fixed_value ?? axis.min}`}
                </div>
                <svg viewBox={`0 0 ${width} ${height}`} className="h-20 w-full">
                  <line x1={pad} x2={width - pad} y1={34} y2={34} stroke="rgba(148,163,184,0.28)" strokeWidth="2" />
                  {axis.points.map((pt, i) => {
                    const cx = axis.state === "evolving" ? px(pt.value) : width / 2;
                    const r = 4 + Math.min(5, Math.log2(pt.count + 1));
                    const op = axis.state === "evolving" ? 0.4 + 0.6 * (pt.count / maxCnt) : 0.6;
                    const fill = axis.state === "evolving" ? "rgb(45,212,191)" : "rgb(148,163,184)";
                    return (
                      <circle key={i} cx={cx} cy={34} r={r} fill={fill} opacity={op}>
                        <title>{`${pt.value} · ${pt.count.toLocaleString("zh-TW")} 次`}</title>
                      </circle>
                    );
                  })}
                  <text x={pad} y={height - 8} fontSize="11" fill="rgb(148,163,184)">
                    {axis.min}
                  </text>
                  <text x={width - pad} y={height - 8} textAnchor="end" fontSize="11" fill="rgb(148,163,184)">
                    {axis.max}
                  </text>
                </svg>
              </div>
            );
          })}
        </div>
      )}
    </div>
  );
}

/** 區塊 6：全體探索樣本 2D 地形圖（包含被淘汰樣本，補齊僅畫 Top-50 倖存者的盲區） */
export function SearchAllObservationsPlot({
  observations,
  title = "全體探索樣本地形圖（含淘汰點，非僅倖存 Top 榜）"
}: {
  observations?: SearchObservation[];
  title?: string;
}) {
  const [open, setOpen] = useState(false);
  const [showRejected, setShowRejected] = useState(true);
  const [hovered, setHovered] = useState<SearchObservation | null>(null);

  const axisKeys = useMemo(() => {
    if (!observations || observations.length === 0) return [];
    const first = observations[0]?.params ?? {};
    return Object.keys(first);
  }, [observations]);

  const [axisX, setAxisX] = useState("");
  const [axisY, setAxisY] = useState("");
  const xKey = axisX && axisKeys.includes(axisX) ? axisX : axisKeys[0] ?? "";
  const yKey = axisY && axisKeys.includes(axisY) ? axisY : axisKeys[1] ?? axisKeys[0] ?? "";

  if (!observations || observations.length < 2 || axisKeys.length === 0) return null;

  const visible = showRejected ? observations : observations.filter((o) => o.qualified);
  const xs = visible.map((o) => Number(o.params[xKey] ?? 0));
  const ys = visible.map((o) => Number(o.params[yKey] ?? 0));
  const minX = xs.length ? Math.min(...xs) : 0;
  const maxX = xs.length ? Math.max(...xs) : 1;
  const minY = ys.length ? Math.min(...ys) : 0;
  const maxY = ys.length ? Math.max(...ys) : 1;

  const W = 720;
  const H = 260;
  const padL = 56;
  const padR = 24;
  const padT = 20;
  const padB = 34;
  const xAt = (v: number) => padL + ((v - minX) / Math.max(1e-9, maxX - minX)) * (W - padL - padR);
  const yAt = (v: number) => padT + ((maxY - v) / Math.max(1e-9, maxY - minY)) * (H - padT - padB);

  return (
    <div className="rounded-xl border border-white/10 bg-slate-950/60 p-3 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <span className="font-semibold text-slate-200">{title}</span>
          <span className="ml-2 text-[11px] text-slate-500">
            顯示 {visible.length.toLocaleString("zh-TW")} 筆樣本（含淘汰區域分布）
          </span>
        </div>
        <Button size="sm" variant="secondary" onClick={() => setOpen((v) => !v)}>
          {open ? "收合探索樣本圖" : "展開全體樣本地形"}
        </Button>
      </div>

      {open && (
        <div className="mt-3 space-y-2">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <label className="inline-flex cursor-pointer items-center gap-1.5 text-[11px] text-slate-300">
              <input type="checkbox" checked={showRejected} onChange={(e) => setShowRejected(e.target.checked)} />
              顯示被淘汰樣本（淡紅點）
            </label>
            <div className="flex flex-wrap items-center gap-2">
              <select
                className="h-7 rounded border border-white/10 bg-slate-900 px-2 text-xs text-slate-200"
                value={xKey}
                onChange={(e) => setAxisX(e.target.value)}
              >
                {axisKeys.map((k) => (
                  <option key={k} value={k}>
                    X: {k}
                  </option>
                ))}
              </select>
              <select
                className="h-7 rounded border border-white/10 bg-slate-900 px-2 text-xs text-slate-200"
                value={yKey}
                onChange={(e) => setAxisY(e.target.value)}
              >
                {axisKeys.map((k) => (
                  <option key={k} value={k}>
                    Y: {k}
                  </option>
                ))}
              </select>
            </div>
          </div>

          <div className="relative overflow-hidden rounded-lg border border-white/[0.06] bg-[#060c19]">
            <svg viewBox={`0 0 ${W} ${H}`} className="h-[250px] w-full">
              {[0, 0.5, 1].map((t, i) => {
                const gy = padT + t * (H - padT - padB);
                const val = maxY - t * (maxY - minY);
                return (
                  <g key={i}>
                    <line x1={padL} y1={gy} x2={W - padR} y2={gy} stroke="rgba(148,163,184,0.12)" strokeDasharray="3 3" />
                    <text x={padL - 6} y={gy + 3} textAnchor="end" fill="#64748b" fontSize="11">
                      {val.toFixed(val % 1 === 0 ? 0 : 2)}
                    </text>
                  </g>
                );
              })}
              {[0, 0.5, 1].map((t, i) => {
                const gx = padL + t * (W - padL - padR);
                const val = minX + t * (maxX - minX);
                return (
                  <text key={i} x={gx} y={H - 10} textAnchor="middle" fill="#64748b" fontSize="11">
                    {val.toFixed(val % 1 === 0 ? 0 : 2)}
                  </text>
                );
              })}
              {visible.map((o) => {
                const cx = xAt(Number(o.params[xKey] ?? 0));
                const cy = yAt(Number(o.params[yKey] ?? 0));
                return (
                  <circle
                    key={o.id}
                    cx={cx}
                    cy={cy}
                    r={o.qualified ? 4 : 2.6}
                    fill={o.qualified ? "rgb(45,212,191)" : "rgb(251,113,133)"}
                    opacity={o.qualified ? 0.78 : 0.25}
                    onMouseEnter={() => setHovered(o)}
                    onMouseLeave={() => setHovered(null)}
                  />
                );
              })}
            </svg>
            {hovered && (
              <div className="pointer-events-none absolute left-3 top-3 rounded-lg border border-white/10 bg-slate-900/95 p-2.5 text-[11px] text-slate-200 shadow-xl">
                <div className="font-semibold">
                  #{hovered.id} · 世代 {hovered.generation} ·{" "}
                  <span className={hovered.qualified ? "text-emerald-300" : "text-rose-300"}>
                    {hovered.qualified ? "達標" : hovered.reject_reason || "淘汰"}
                  </span>
                </div>
                <div className="mt-1 font-mono text-slate-300">
                  {xKey}={hovered.params[xKey]} · {yKey}={hovered.params[yKey]}
                </div>
                <div className="font-mono text-slate-400">
                  評分 {hovered.score.toFixed(3)} · 訓練年化 {hovered.train_return_pct.toFixed(1)}% · 回撤{" "}
                  {hovered.train_max_dd_pct.toFixed(1)}%
                </div>
              </div>
            )}
          </div>
        </div>
      )}
    </div>
  );
}

/** 區塊 7：原始追蹤終端機（對齊舊版 TraceConsole） */
export function SearchTraceConsole({
  trace,
  mode = "summary",
  onChangeMode
}: {
  trace?: SearchTraceEvent[];
  mode?: ResonanceTraceMode;
  onChangeMode?: (next: ResonanceTraceMode) => void;
}) {
  const [open, setOpen] = useState(false);
  const [localMode, setLocalMode] = useState<ResonanceTraceMode>(mode);
  const activeMode = onChangeMode ? mode : localMode;

  const setM = (next: ResonanceTraceMode) => {
    setLocalMode(next);
    if (onChangeMode) onChangeMode(next);
    if (next !== "off") setOpen(true);
  };

  const levelRank: Record<string, number> = { summary: 1, detailed: 2, full: 3 };
  const limit = levelRank[activeMode] ?? 1;
  const visible = useMemo(() => {
    if (!trace || activeMode === "off") return [];
    return trace.filter((t) => (levelRank[t.level] ?? 1) <= limit).slice(-400);
  }, [trace, activeMode, limit]);

  return (
    <div className="rounded-xl border border-white/10 bg-slate-950/60 p-3 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <TerminalSquare className="h-4 w-4 text-teal-300" />
          <span className="font-semibold text-slate-200">原始追蹤終端機（截斷、淘汰、計算步進紀錄）</span>
          <span className="font-mono text-[11px] text-slate-500">({trace?.length ?? 0} 筆)</span>
        </div>
        <div className="flex flex-wrap items-center gap-1.5">
          {(
            [
              ["off", "關閉"],
              ["summary", "摘要"],
              ["detailed", "詳細"],
              ["full", "逐筆"]
            ] as const
          ).map(([val, label]) => (
            <button
              key={val}
              type="button"
              onClick={() => setM(val)}
              className={`rounded-md border px-2 py-1 text-[11px] transition ${
                activeMode === val
                  ? "border-teal-400/50 bg-teal-500/15 text-teal-200 font-medium"
                  : "border-white/10 bg-slate-900/70 text-slate-400 hover:text-slate-200"
              }`}
            >
              {label}
            </button>
          ))}
          <Button size="sm" variant="secondary" onClick={() => setOpen((v) => !v)}>
            {open ? "收合" : "展開"}
          </Button>
        </div>
      </div>

      {open && activeMode === "off" && (
        <div className="mt-2 text-[11px] text-slate-500">
          追蹤目前設為關閉；點選上方「摘要 / 詳細 / 逐筆」即可檢視引擎執行過程的因果紀錄。
        </div>
      )}

      {open && activeMode !== "off" && (
        <div className="mt-2.5 max-h-72 overflow-auto rounded-lg border border-white/[0.06] bg-slate-950 p-3 font-mono text-[11px] leading-relaxed text-slate-300">
          {visible.length === 0 ? (
            <div className="text-slate-500">尚無此層級的追蹤紀錄。</div>
          ) : (
            visible.map((ev) => (
              <div key={ev.id} className="border-b border-white/[0.04] py-1 last:border-0">
                <span className="text-slate-500">#{ev.id}</span>{" "}
                <span className="text-teal-300">{fmtDateTimeMs(ev.time_ms)}</span>{" "}
                <span className="text-amber-300">[{ev.source}]</span>{" "}
                <span className="text-sky-300">{ev.scope}</span> <span>{ev.message}</span>
                {ev.fields && (
                  <div className="mt-0.5 break-words pl-4 text-slate-400">
                    {Object.entries(ev.fields).map(([k, v]) => (
                      <span key={k} className="mr-3 inline-block">
                        <span className="text-slate-500">{k}=</span>
                        {typeof v === "object" ? JSON.stringify(v) : String(v)}
                      </span>
                    ))}
                  </div>
                )}
              </div>
            ))
          )}
        </div>
      )}
    </div>
  );
}

/** 區塊 8 展開抽屜：候選參數完整 JSON、Seed 與「獨立重跑驗證」按鈕 */
export function CandidateAuditDetails({
  payload,
  onVerify,
  verifyLoading = false,
  verifyResult
}: {
  payload: unknown;
  onVerify?: () => void;
  verifyLoading?: boolean;
  verifyResult?: SearchVerifyResult | null;
}) {
  return (
    <div className="mt-2 space-y-2.5 rounded-lg border border-white/10 bg-slate-950/75 p-3 text-xs">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="font-semibold text-slate-200">完整參數與稽核快照 JSON（絕不自動採用，需人工確認）</span>
        {onVerify && (
          <Button size="sm" variant="secondary" loading={verifyLoading} onClick={onVerify}>
            <CheckCircle2 className="mr-1 h-3.5 w-3.5 text-teal-300" />
            同條件獨立重跑驗證
          </Button>
        )}
      </div>

      {verifyResult && (
        <div
          className={`rounded-lg border px-3 py-2 font-mono text-[11px] ${
            verifyResult.verified
              ? "border-emerald-500/40 bg-emerald-500/10 text-emerald-200"
              : "border-rose-500/40 bg-rose-500/10 text-rose-200"
          }`}
        >
          {verifyResult.message}
          {verifyResult.test_return_pct !== undefined && (
            <span className="ml-2 text-slate-300">
              （盲測年化 {verifyResult.test_return_pct.toFixed(2)}% / 回撤{" "}
              {verifyResult.test_max_dd_pct?.toFixed(2)}% / Calmar {verifyResult.test_calmar?.toFixed(2)}）
            </span>
          )}
        </div>
      )}

      <pre className="max-h-60 overflow-auto rounded-lg border border-white/[0.06] bg-slate-950 p-2.5 font-mono text-[11px] leading-relaxed text-slate-300">
        {JSON.stringify(payload, null, 2)}
      </pre>
    </div>
  );
}
