import { useMemo, useState } from "react";
import {
  Area,
  AreaChart,
  CartesianGrid,
  Line,
  LineChart,
  ReferenceLine,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis
} from "recharts";
import { Card, CardHeader, CardTitle } from "../../shared/ui/Card";
import type { ResonancePortfolioBacktestResponse } from "../../shared/services/resonance";

type Props = {
  result: ResonancePortfolioBacktestResponse;
};

const fmtDate = (ms: number) => {
  if (!ms) return "-";
  const d = new Date(ms);
  return `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, "0")}-${String(d.getUTCDate()).padStart(2, "0")}`;
};

const regimeBadgeClass = (regime: string) => {
  if (regime.includes("多頭")) return "bg-emerald-500/20 text-emerald-300 border-emerald-400/40";
  if (regime.includes("熊市")) return "bg-rose-500/20 text-rose-300 border-rose-400/40";
  if (regime.includes("對沖")) return "bg-violet-500/20 text-violet-300 border-violet-400/40";
  return "bg-amber-500/20 text-amber-200 border-amber-400/40";
};

const BUCKET_COLORS = [
  "#10b981", // emerald
  "#38bdf8", // sky
  "#a855f7", // purple
  "#f43f5e", // rose
  "#f59e0b", // amber
  "#06b6d4", // cyan
  "#64748b"  // slate
];

export function PortfolioAuditPanel({ result }: Props) {
  const [tab, setTab] = useState<"alloc" | "regime" | "trades">("alloc");
  const [symbolFilter, setSymbolFilter] = useState<string>("ALL");
  const [sideFilter, setSideFilter] = useState<string>("ALL");
  const [modelFilter, setModelFilter] = useState<string>("ALL");
  const [regimeFilter, setRegimeFilter] = useState<string>("ALL");
  const [tradePage, setTradePage] = useState(0);
  const [eventPage, setEventPage] = useState(0);

  const allocData = useMemo(() => {
    const raw = result.alloc_timeline ?? [];
    // Downsample gently if > 600 points for smooth chart interaction
    const step = raw.length > 600 ? Math.ceil(raw.length / 600) : 1;
    const out: Array<Record<string, number | string>> = [];
    for (let i = 0; i < raw.length; i += step) {
      const pt = raw[i];
      const row: Record<string, number | string> = {
        date: fmtDate(pt.time_ms),
        time_ms: pt.time_ms,
        regime: pt.regime,
        scale: pt.scale || 1,
        多頭倉位: pt.long_pct,
        做空倉位: pt.short_pct,
        避險資產: pt.safe_haven_pct,
        現金閒置: pt.cash_pct
      };
      if (pt.bucket_weights) {
        for (const [k, v] of Object.entries(pt.bucket_weights)) {
          row[`b_${k}`] = v;
        }
      }
      out.push(row);
    }
    return out;
  }, [result.alloc_timeline]);

  const bucketKeys = useMemo(() => {
    const set = new Set<string>();
    for (const pt of result.alloc_timeline ?? []) {
      if (pt.bucket_weights) {
        for (const k of Object.keys(pt.bucket_weights)) set.add(k);
      }
    }
    // Put 避險資產 at the end for consistent stacking
    const arr = Array.from(set).filter((k) => k !== "避險資產");
    if (set.has("避險資產")) arr.push("避險資產");
    return arr;
  }, [result.alloc_timeline]);

  const eventsDesc = useMemo(() => {
    const raw = [...(result.regime_events ?? [])].reverse();
    if (regimeFilter === "ALL") return raw;
    return raw.filter((e) => e.to_regime === regimeFilter);
  }, [result.regime_events, regimeFilter]);

  const trades = result.trades ?? [];
  const symbolOpts = useMemo(() => Array.from(new Set(trades.map((t) => t.symbol))).sort(), [trades]);
  const modelOpts = useMemo(
    () => Array.from(new Set(trades.map((t) => t.sleeve_label || t.model_label))).sort(),
    [trades]
  );

  const filteredTrades = useMemo(() => {
    const list = trades.filter((t) => {
      if (symbolFilter !== "ALL" && t.symbol !== symbolFilter) return false;
      if (sideFilter !== "ALL" && t.side !== sideFilter) return false;
      const mKey = t.sleeve_label || t.model_label;
      if (modelFilter !== "ALL" && mKey !== modelFilter) return false;
      return true;
    });
    return [...list].reverse(); // newest first
  }, [trades, symbolFilter, sideFilter, modelFilter]);

  const tradeStats = useMemo(() => {
    if (filteredTrades.length === 0) return { cnt: 0, winRate: 0, avgRet: 0, avgHold: 0 };
    let wins = 0;
    let sumR = 0;
    let sumH = 0;
    for (const t of filteredTrades) {
      if (t.return_pct > 0) wins++;
      sumR += t.return_pct;
      sumH += t.hold_bars;
    }
    return {
      cnt: filteredTrades.length,
      winRate: (wins / filteredTrades.length) * 100,
      avgRet: sumR / filteredTrades.length,
      avgHold: sumH / filteredTrades.length
    };
  }, [filteredTrades]);

  const PAGE_SIZE = 50;
  const pageTrades = filteredTrades.slice(tradePage * PAGE_SIZE, (tradePage + 1) * PAGE_SIZE);
  const totalTradePages = Math.max(1, Math.ceil(filteredTrades.length / PAGE_SIZE));
  const pageEvents = eventsDesc.slice(eventPage * PAGE_SIZE, (eventPage + 1) * PAGE_SIZE);
  const totalEventPages = Math.max(1, Math.ceil(eventsDesc.length / PAGE_SIZE));

  const hasAny =
    (result.alloc_timeline?.length ?? 0) > 0 ||
    (result.regime_events?.length ?? 0) > 0 ||
    trades.length > 0;
  if (!hasAny) return null;

  return (
    <Card className="border border-white/10">
      <CardHeader className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div>
          <CardTitle className="text-sm">透明化審計：資金配置、市場狀態切換與跨資產逐筆交易</CardTitle>
          <p className="mt-0.5 text-[11px] text-slate-400">
            完整拆解各資產與子引擎何時買多、何時做空、何時切入避險資產與 10 日下行波縮放倍率變化。
          </p>
        </div>
        <div className="flex flex-wrap gap-1.5 text-xs">
          <button
            type="button"
            onClick={() => setTab("alloc")}
            className={`rounded-md px-3 py-1.5 font-medium transition ${
              tab === "alloc"
                ? "bg-sky-500/25 text-sky-200 ring-1 ring-sky-400/50"
                : "bg-slate-900/70 text-slate-400 hover:text-slate-200"
            }`}
          >
            資金權重與縮放 ({result.alloc_timeline?.length ?? 0})
          </button>
          <button
            type="button"
            onClick={() => setTab("regime")}
            className={`rounded-md px-3 py-1.5 font-medium transition ${
              tab === "regime"
                ? "bg-amber-500/25 text-amber-200 ring-1 ring-amber-400/50"
                : "bg-slate-900/70 text-slate-400 hover:text-slate-200"
            }`}
          >
            市場狀態切換日誌 ({result.regime_events?.length ?? 0})
          </button>
          <button
            type="button"
            onClick={() => setTab("trades")}
            className={`rounded-md px-3 py-1.5 font-medium transition ${
              tab === "trades"
                ? "bg-emerald-500/25 text-emerald-200 ring-1 ring-emerald-400/50"
                : "bg-slate-900/70 text-slate-400 hover:text-slate-200"
            }`}
          >
            跨資產逐筆交易明細 ({trades.length})
          </button>
        </div>
      </CardHeader>

      {tab === "alloc" && (
        <div className="space-y-4">
          {/* 1. 多空與避險結構堆疊圖 */}
          <div className="rounded-lg border border-white/10 bg-slate-950/60 p-3">
            <div className="mb-2 flex flex-wrap items-center justify-between gap-2 text-xs">
              <span className="font-medium text-slate-200">
                資金配置時間軸（多頭倉位 / 熊市做空 / 避險資產 / 閒置現金 %）
              </span>
              <div className="flex flex-wrap gap-3 text-[11px]">
                <span className="text-emerald-300">■ 多頭倉位</span>
                <span className="text-rose-300">■ 做空倉位</span>
                <span className="text-amber-300">■ 避險資產</span>
                <span className="text-slate-400">■ 現金閒置</span>
              </div>
            </div>
            <div className="h-56 w-full">
              <ResponsiveContainer width="100%" height="100%">
                <AreaChart data={allocData} margin={{ top: 6, right: 12, left: 0, bottom: 0 }}>
                  <CartesianGrid strokeDasharray="3 3" stroke="rgba(148,163,184,0.12)" />
                  <XAxis dataKey="date" tick={{ fontSize: 10, fill: "#94a3b8" }} minTickGap={45} />
                  <YAxis domain={[0, 100]} tick={{ fontSize: 10, fill: "#94a3b8" }} unit="%" width={42} />
                  <Tooltip
                    contentStyle={{
                      backgroundColor: "#0f172a",
                      border: "1px solid rgba(148,163,184,0.25)",
                      fontSize: 11
                    }}
                  />
                  <Area type="monotone" dataKey="多頭倉位" stackId="1" stroke="#10b981" fill="#10b981" fillOpacity={0.55} />
                  <Area type="monotone" dataKey="做空倉位" stackId="1" stroke="#f43f5e" fill="#f43f5e" fillOpacity={0.6} />
                  <Area type="monotone" dataKey="避險資產" stackId="1" stroke="#f59e0b" fill="#f59e0b" fillOpacity={0.55} />
                  <Area type="monotone" dataKey="現金閒置" stackId="1" stroke="#475569" fill="#475569" fillOpacity={0.35} />
                </AreaChart>
              </ResponsiveContainer>
            </div>
          </div>

          {/* 2. 分層 / 子模型資金權重堆疊圖 */}
          {bucketKeys.length > 1 && (
            <div className="rounded-lg border border-white/10 bg-slate-950/60 p-3">
              <div className="mb-2 flex flex-wrap items-center justify-between gap-2 text-xs">
                <span className="font-medium text-slate-200">各分層／模型池實際資金權重分配 (%)</span>
                <div className="flex flex-wrap gap-2.5 text-[10px]">
                  {bucketKeys.map((k, idx) => (
                    <span key={k} style={{ color: BUCKET_COLORS[idx % BUCKET_COLORS.length] }}>
                      ■ {k}
                    </span>
                  ))}
                </div>
              </div>
              <div className="h-52 w-full">
                <ResponsiveContainer width="100%" height="100%">
                  <AreaChart data={allocData} margin={{ top: 6, right: 12, left: 0, bottom: 0 }}>
                    <CartesianGrid strokeDasharray="3 3" stroke="rgba(148,163,184,0.12)" />
                    <XAxis dataKey="date" tick={{ fontSize: 10, fill: "#94a3b8" }} minTickGap={45} />
                    <YAxis domain={[0, 100]} tick={{ fontSize: 10, fill: "#94a3b8" }} unit="%" width={42} />
                    <Tooltip
                      contentStyle={{
                        backgroundColor: "#0f172a",
                        border: "1px solid rgba(148,163,184,0.25)",
                        fontSize: 11
                      }}
                    />
                    {bucketKeys.map((k, idx) => (
                      <Area
                        key={k}
                        type="monotone"
                        dataKey={`b_${k}`}
                        name={k}
                        stackId="b"
                        stroke={BUCKET_COLORS[idx % BUCKET_COLORS.length]}
                        fill={BUCKET_COLORS[idx % BUCKET_COLORS.length]}
                        fillOpacity={0.5}
                      />
                    ))}
                  </AreaChart>
                </ResponsiveContainer>
              </div>
            </div>
          )}

          {/* 3. 10 日下行波縮放倍率曲線 */}
          <div className="rounded-lg border border-white/10 bg-slate-950/60 p-3">
            <div className="mb-2 flex items-center justify-between text-xs">
              <span className="font-medium text-slate-200">組合 10 日下行波動縮放倍率（總油門／緊急煞車）</span>
              <span className="text-[11px] text-slate-400">1.0x = 原始倉位；&gt;1.0x = 順風放大（扣5%息）；&lt;1.0x = 下行波急煞減倉</span>
            </div>
            <div className="h-40 w-full">
              <ResponsiveContainer width="100%" height="100%">
                <LineChart data={allocData} margin={{ top: 6, right: 12, left: 0, bottom: 0 }}>
                  <CartesianGrid strokeDasharray="3 3" stroke="rgba(148,163,184,0.12)" />
                  <XAxis dataKey="date" tick={{ fontSize: 10, fill: "#94a3b8" }} minTickGap={45} />
                  <YAxis domain={[0.3, 1.65]} tick={{ fontSize: 10, fill: "#94a3b8" }} unit="x" width={42} />
                  <ReferenceLine y={1.0} stroke="#64748b" strokeDasharray="4 4" />
                  <Tooltip
                    contentStyle={{
                      backgroundColor: "#0f172a",
                      border: "1px solid rgba(148,163,184,0.25)",
                      fontSize: 11
                    }}
                  />
                  <Line type="stepAfter" dataKey="scale" name="縮放倍率" stroke="#38bdf8" dot={false} strokeWidth={1.6} />
                </LineChart>
              </ResponsiveContainer>
            </div>
          </div>
        </div>
      )}

      {tab === "regime" && (
        <div className="space-y-2.5">
          <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
            <div className="flex flex-wrap items-center gap-1.5">
              <span className="text-slate-400">篩選狀態：</span>
              {["ALL", "多頭進攻", "多空對沖", "熊市防禦/做空", "避險休兵"].map((r) => (
                <button
                  key={r}
                  type="button"
                  onClick={() => {
                    setRegimeFilter(r);
                    setEventPage(0);
                  }}
                  className={`rounded px-2 py-0.5 text-[11px] ${
                    regimeFilter === r ? "bg-sky-500/25 text-sky-200" : "bg-slate-900 text-slate-400 hover:text-slate-200"
                  }`}
                >
                  {r === "ALL" ? `全部 (${result.regime_events?.length ?? 0})` : r}
                </button>
              ))}
            </div>
            <div className="flex items-center gap-2 text-[11px] text-slate-400">
              <button
                type="button"
                disabled={eventPage <= 0}
                onClick={() => setEventPage((p) => Math.max(0, p - 1))}
                className="rounded border border-white/10 px-2 py-0.5 disabled:opacity-40"
              >
                上一頁
              </button>
              <span>
                第 {eventPage + 1} / {totalEventPages} 頁
              </span>
              <button
                type="button"
                disabled={eventPage + 1 >= totalEventPages}
                onClick={() => setEventPage((p) => Math.min(totalEventPages - 1, p + 1))}
                className="rounded border border-white/10 px-2 py-0.5 disabled:opacity-40"
              >
                下一頁
              </button>
            </div>
          </div>

          <div className="overflow-x-auto rounded-lg border border-white/10 bg-slate-950/60">
            <table className="w-full text-left text-[11px]">
              <thead className="border-b border-white/10 bg-slate-900/70 text-slate-400">
                <tr>
                  <th className="px-2.5 py-2">日期</th>
                  <th className="px-2.5 py-2">狀態切換</th>
                  <th className="px-2.5 py-2">縮放</th>
                  <th className="px-2.5 py-2">持倉 / 避險</th>
                  <th className="px-2.5 py-2">當下主力配置</th>
                  <th className="px-2.5 py-2">觸發原因</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-white/5 font-mono">
                {pageEvents.map((ev, idx) => (
                  <tr key={`${ev.time_ms}-${idx}`} className="hover:bg-white/[0.03]">
                    <td className="whitespace-nowrap px-2.5 py-1.5 text-slate-300">{fmtDate(ev.time_ms)}</td>
                    <td className="whitespace-nowrap px-2.5 py-1.5">
                      {ev.from_regime && ev.from_regime !== ev.to_regime ? (
                        <span className="inline-flex items-center gap-1">
                          <span className="text-slate-500">{ev.from_regime}</span>
                          <span className="text-slate-600">→</span>
                          <span className={`rounded border px-1.5 py-0.5 text-[10px] ${regimeBadgeClass(ev.to_regime)}`}>
                            {ev.to_regime}
                          </span>
                        </span>
                      ) : (
                        <span className={`rounded border px-1.5 py-0.5 text-[10px] ${regimeBadgeClass(ev.to_regime)}`}>
                          {ev.to_regime}
                        </span>
                      )}
                    </td>
                    <td className="whitespace-nowrap px-2.5 py-1.5 text-sky-300">{ev.scale.toFixed(2)}x</td>
                    <td className="whitespace-nowrap px-2.5 py-1.5 text-slate-300">
                      倉 {ev.invested_pct.toFixed(0)}% / 避 {ev.safe_haven_pct.toFixed(0)}%
                      {ev.safe_haven ? <span className="ml-1 text-amber-300">[{ev.safe_haven}]</span> : null}
                    </td>
                    <td className="px-2.5 py-1.5 text-slate-300">
                      {(ev.top_holdings ?? []).join(" · ") || "-"}
                    </td>
                    <td className="px-2.5 py-1.5 font-sans text-slate-200">{ev.reason}</td>
                  </tr>
                ))}
                {pageEvents.length === 0 && (
                  <tr>
                    <td colSpan={6} className="px-3 py-6 text-center text-slate-500">
                      無符合條件的狀態切換紀錄
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </div>
      )}

      {tab === "trades" && (
        <div className="space-y-2.5">
          <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
            <div className="flex flex-wrap items-center gap-2">
              <select
                value={symbolFilter}
                onChange={(e) => {
                  setSymbolFilter(e.target.value);
                  setTradePage(0);
                }}
                className="rounded border border-white/10 bg-slate-950 px-2 py-1 text-xs text-slate-200"
              >
                <option value="ALL">全部標的 ({symbolOpts.length})</option>
                {symbolOpts.map((s) => (
                  <option key={s} value={s}>
                    {s}
                  </option>
                ))}
              </select>
              <select
                value={sideFilter}
                onChange={(e) => {
                  setSideFilter(e.target.value);
                  setTradePage(0);
                }}
                className="rounded border border-white/10 bg-slate-950 px-2 py-1 text-xs text-slate-200"
              >
                <option value="ALL">多空全部</option>
                <option value="long">只看做多</option>
                <option value="short">只看做空</option>
              </select>
              <select
                value={modelFilter}
                onChange={(e) => {
                  setModelFilter(e.target.value);
                  setTradePage(0);
                }}
                className="rounded border border-white/10 bg-slate-950 px-2 py-1 text-xs text-slate-200"
              >
                <option value="ALL">全部分層／模型 ({modelOpts.length})</option>
                {modelOpts.map((m) => (
                  <option key={m} value={m}>
                    {m}
                  </option>
                ))}
              </select>
              <span className="font-mono text-[11px] text-slate-300">
                共 <strong className="text-white">{tradeStats.cnt}</strong> 筆 · 勝率{" "}
                <strong className="text-emerald-300">{tradeStats.winRate.toFixed(1)}%</strong> · 均報{" "}
                <strong className={tradeStats.avgRet >= 0 ? "text-emerald-300" : "text-rose-300"}>
                  {tradeStats.avgRet >= 0 ? "+" : ""}
                  {tradeStats.avgRet.toFixed(2)}%
                </strong>{" "}
                · 均持 {tradeStats.avgHold.toFixed(1)} 日
              </span>
            </div>
            <div className="flex items-center gap-2 text-[11px] text-slate-400">
              <button
                type="button"
                disabled={tradePage <= 0}
                onClick={() => setTradePage((p) => Math.max(0, p - 1))}
                className="rounded border border-white/10 px-2 py-0.5 disabled:opacity-40"
              >
                上一頁
              </button>
              <span>
                第 {tradePage + 1} / {totalTradePages} 頁
              </span>
              <button
                type="button"
                disabled={tradePage + 1 >= totalTradePages}
                onClick={() => setTradePage((p) => Math.min(totalTradePages - 1, p + 1))}
                className="rounded border border-white/10 px-2 py-0.5 disabled:opacity-40"
              >
                下一頁
              </button>
            </div>
          </div>

          <div className="overflow-x-auto rounded-lg border border-white/10 bg-slate-950/60">
            <table className="w-full text-left text-[11px]">
              <thead className="border-b border-white/10 bg-slate-900/70 text-slate-400">
                <tr>
                  <th className="px-2.5 py-2">進場日</th>
                  <th className="px-2.5 py-2">出場日</th>
                  <th className="px-2.5 py-2">標的</th>
                  <th className="px-2.5 py-2">分層／模型</th>
                  <th className="px-2.5 py-2">方向</th>
                  <th className="px-2.5 py-2">進場 → 出場價</th>
                  <th className="px-2.5 py-2 text-right">天數</th>
                  <th className="px-2.5 py-2 text-right">單筆報酬</th>
                  <th className="px-2.5 py-2">進出理由</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-white/5 font-mono">
                {pageTrades.map((tr, idx) => (
                  <tr key={`${tr.symbol}-${tr.entry_time_ms}-${idx}`} className="hover:bg-white/[0.03]">
                    <td className="whitespace-nowrap px-2.5 py-1.5 text-slate-300">{fmtDate(tr.entry_time_ms)}</td>
                    <td className="whitespace-nowrap px-2.5 py-1.5 text-slate-300">{fmtDate(tr.exit_time_ms)}</td>
                    <td className="whitespace-nowrap px-2.5 py-1.5 font-semibold text-sky-200">{tr.symbol}</td>
                    <td className="px-2.5 py-1.5 font-sans text-slate-300">
                      {tr.sleeve_label ? (
                        <span>
                          <span className="text-emerald-300">{tr.sleeve_label}</span>
                          {tr.model_label && tr.model_label !== tr.sleeve_label ? (
                            <span className="ml-1 text-slate-500">({tr.model_label})</span>
                          ) : null}
                        </span>
                      ) : (
                        tr.model_label
                      )}
                    </td>
                    <td className="whitespace-nowrap px-2.5 py-1.5">
                      <span
                        className={`rounded px-1.5 py-0.5 text-[10px] font-medium ${
                          tr.side === "short"
                            ? "bg-rose-500/20 text-rose-300"
                            : "bg-emerald-500/20 text-emerald-300"
                        }`}
                      >
                        {tr.side === "short" ? `做空 ${tr.leverage}x` : `做多 ${tr.leverage}x`}
                      </span>
                    </td>
                    <td className="whitespace-nowrap px-2.5 py-1.5 text-slate-300">
                      {tr.entry_price.toFixed(2)} → {tr.exit_price.toFixed(2)}
                    </td>
                    <td className="whitespace-nowrap px-2.5 py-1.5 text-right text-slate-400">{tr.hold_bars}</td>
                    <td
                      className={`whitespace-nowrap px-2.5 py-1.5 text-right font-semibold ${
                        tr.return_pct >= 0 ? "text-emerald-300" : "text-rose-300"
                      }`}
                    >
                      {tr.return_pct >= 0 ? "+" : ""}
                      {tr.return_pct.toFixed(2)}%
                    </td>
                    <td className="px-2.5 py-1.5 font-sans text-slate-400">
                      {tr.entry_reason || "-"} → {tr.exit_reason || "-"}
                    </td>
                  </tr>
                ))}
                {pageTrades.length === 0 && (
                  <tr>
                    <td colSpan={9} className="px-3 py-6 text-center text-slate-500">
                      無符合篩選條件的交易明細
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </Card>
  );
}
