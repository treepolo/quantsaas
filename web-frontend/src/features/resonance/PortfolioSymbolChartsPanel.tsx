import { useMemo, useState } from "react";
import { Card, CardHeader, CardTitle } from "../../shared/ui/Card";
import type {
  ResonancePortfolioSymbolSeries,
  ResonancePortfolioTradeRecord
} from "../../shared/services/resonance";

type Props = {
  series: ResonancePortfolioSymbolSeries[];
  trades: ResonancePortfolioTradeRecord[];
  startMs: number;
  endMs: number;
  onZoomRange: (nextStartMs: number, nextEndMs: number) => void;
};

const fmtDate = (ms: number) => {
  if (!ms) return "-";
  const d = new Date(ms);
  return `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, "0")}-${String(d.getUTCDate()).padStart(2, "0")}`;
};

const fmtPct = (v: number) => `${v >= 0 ? "+" : ""}${v.toFixed(1)}%`;

type MarkerItem = {
  barIdx: number;
  timeMs: number;
  kind: "long_entry" | "short_entry" | "exit_win" | "exit_loss";
  price: number;
  shortLabel: string;
  color: string;
  detail: string;
};

function SingleSymbolChart({
  item,
  symbolTrades,
  startMs,
  endMs,
  onZoomRange
}: {
  item: ResonancePortfolioSymbolSeries;
  symbolTrades: ResonancePortfolioTradeRecord[];
  startMs: number;
  endMs: number;
  onZoomRange: (nextStartMs: number, nextEndMs: number) => void;
}) {
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);
  const [dragStartIdx, setDragStartIdx] = useState<number | null>(null);
  const [dragCurrIdx, setDragCurrIdx] = useState<number | null>(null);

  const visibleBars = useMemo(() => {
    const out = item.bars.filter((b) => b.time_ms >= startMs && b.time_ms <= endMs);
    if (out.length <= 800) return out;
    const step = Math.ceil(out.length / 800);
    return out.filter((_, idx) => idx % step === 0 || idx === out.length - 1);
  }, [item.bars, startMs, endMs]);

  const markers = useMemo(() => {
    if (visibleBars.length === 0) return [] as MarkerItem[];
    const findNearestIdx = (tMs: number) => {
      let lo = 0;
      let hi = visibleBars.length - 1;
      while (lo < hi) {
        const mid = (lo + hi) >> 1;
        if (visibleBars[mid].time_ms < tMs) lo = mid + 1;
        else hi = mid;
      }
      if (lo > 0 && Math.abs(visibleBars[lo - 1].time_ms - tMs) < Math.abs(visibleBars[lo].time_ms - tMs)) {
        return lo - 1;
      }
      return lo;
    };

    const out: MarkerItem[] = [];
    for (const tr of symbolTrades) {
      if (tr.entry_time_ms >= startMs && tr.entry_time_ms <= endMs) {
        const bi = findNearestIdx(tr.entry_time_ms);
        const b = visibleBars[bi];
        const wtStr = tr.weight_pct && tr.weight_pct > 0 ? ` ${tr.weight_pct.toFixed(0)}%` : "";
        const isLong = tr.side === "long";
        out.push({
          barIdx: bi,
          timeMs: tr.entry_time_ms,
          kind: isLong ? "long_entry" : "short_entry",
          price: isLong ? b.low : b.high,
          shortLabel: `${isLong ? "多" : "空"}${wtStr}`,
          color: isLong ? "#10b981" : "#a855f7",
          detail: `[${tr.model_label}] ${isLong ? "做多" : "做空"}進場 ${tr.leverage}x・部位 ${tr.weight_pct ? `${tr.weight_pct.toFixed(1)}%` : "-"}・${tr.entry_reason}`
        });
      }
      if (tr.exit_time_ms >= startMs && tr.exit_time_ms <= endMs) {
        const bi = findNearestIdx(tr.exit_time_ms);
        const b = visibleBars[bi];
        const isWin = tr.return_pct >= 0;
        const isLong = tr.side === "long";
        out.push({
          barIdx: bi,
          timeMs: tr.exit_time_ms,
          kind: isWin ? "exit_win" : "exit_loss",
          price: isLong ? b.high : b.low,
          shortLabel: `${tr.return_pct >= 0 ? "+" : ""}${tr.return_pct.toFixed(0)}%`,
          color: isWin ? "#38bdf8" : "#f43f5e",
          detail: `[${tr.model_label}] 平倉（${tr.exit_reason}）・持有 ${tr.hold_bars} 根・損益 ${fmtPct(tr.return_pct)}・部位 ${tr.weight_pct ? `${tr.weight_pct.toFixed(1)}%` : "-"}`
        });
      }
    }
    return out;
  }, [visibleBars, symbolTrades, startMs, endMs]);

  const markerByBar = useMemo(() => {
    const m = new Map<number, MarkerItem[]>();
    for (const mk of markers) {
      const list = m.get(mk.barIdx) ?? [];
      list.push(mk);
      m.set(mk.barIdx, list);
    }
    return m;
  }, [markers]);

  const visibleTradeCount = useMemo(
    () => symbolTrades.filter((t) => t.exit_time_ms >= startMs && t.entry_time_ms <= endMs).length,
    [symbolTrades, startMs, endMs]
  );

  if (visibleBars.length < 2) {
    return (
      <div className="rounded-lg border border-white/10 bg-slate-950/60 p-3 text-xs text-slate-400">
        {item.label}：目前縮放區間內尚無行情資料（可能尚未上市）。
      </div>
    );
  }

  const w = 960;
  const h = 220;
  const padL = 56;
  const padR = 16;
  const padT = 18;
  const padB = 24;
  const plotW = w - padL - padR;
  const plotH = h - padT - padB;

  let minP = Infinity;
  let maxP = -Infinity;
  for (const b of visibleBars) {
    if (b.low < minP) minP = b.low;
    if (b.high > maxP) maxP = b.high;
  }
  const padP = Math.max(0.01, (maxP - minP) * 0.08);
  minP -= padP;
  maxP += padP;
  const spanP = Math.max(0.01, maxP - minP);

  const xOf = (idx: number) => padL + (idx / Math.max(1, visibleBars.length - 1)) * plotW;
  const yOf = (p: number) => padT + ((maxP - p) / spanP) * plotH;

  const isCandles = visibleBars.length <= 260;
  const candleW = Math.max(2, Math.min(8, (plotW / Math.max(1, visibleBars.length)) * 0.65));
  const closePath = !isCandles
    ? visibleBars.map((b, i) => `${i === 0 ? "M" : "L"}${xOf(i).toFixed(1)},${yOf(b.close).toFixed(1)}`).join(" ")
    : "";

  const showMarkerLabels = markers.length <= 65;
  const hoverBar = hoverIdx !== null && visibleBars[hoverIdx] ? visibleBars[hoverIdx] : null;
  const hoverMarkers = hoverIdx !== null ? markerByBar.get(hoverIdx) ?? [] : [];

  const relIdxFromMouse = (e: React.MouseEvent<SVGSVGElement>) => {
    const rect = e.currentTarget.getBoundingClientRect();
    const relX = ((e.clientX - rect.left) / rect.width) * w;
    return Math.max(0, Math.min(visibleBars.length - 1, Math.round(((relX - padL) / plotW) * (visibleBars.length - 1))));
  };

  const dragMin = dragStartIdx !== null && dragCurrIdx !== null ? Math.min(dragStartIdx, dragCurrIdx) : null;
  const dragMax = dragStartIdx !== null && dragCurrIdx !== null ? Math.max(dragStartIdx, dragCurrIdx) : null;

  return (
    <div className="rounded-lg border border-white/10 bg-slate-950/60 p-3">
      <div className="mb-1.5 flex flex-wrap items-center justify-between gap-2 text-xs">
        <div className="flex flex-wrap items-center gap-2">
          <span className="font-semibold text-slate-100">{item.label}</span>
          <span className="rounded bg-slate-800 px-1.5 py-0.5 font-mono text-[10px] text-amber-300">
            {item.leverage}x
          </span>
          <span className="text-[11px] text-slate-400">
            區間交易 {visibleTradeCount} 筆 ・ {isCandles ? "逐日 K 線" : "收盤走勢（拖曳框選可放大至逐日 K 線）"}
          </span>
        </div>
        {hoverBar ? (
          <div className="font-mono text-[11px] text-slate-200">
            {fmtDate(hoverBar.time_ms)} ・ O:{hoverBar.open.toFixed(2)} H:{hoverBar.high.toFixed(2)} L:
            {hoverBar.low.toFixed(2)} C:{hoverBar.close.toFixed(2)}
          </div>
        ) : (
          <div className="flex flex-wrap gap-2.5 text-[10px]">
            <span className="text-emerald-300">▲ 做多進場(部位%)</span>
            <span className="text-purple-300">▼ 做空進場(部位%)</span>
            <span className="text-sky-300">● 獲利平倉(+%)</span>
            <span className="text-rose-300">● 虧損/停損(-%)</span>
          </div>
        )}
      </div>

      {hoverMarkers.length > 0 && (
        <div className="mb-1.5 flex flex-wrap gap-1.5 text-[11px]">
          {hoverMarkers.map((mk, idx) => (
            <span
              key={idx}
              className="rounded border border-white/10 bg-slate-900/90 px-2 py-0.5 text-slate-200"
              style={{ borderLeftColor: mk.color, borderLeftWidth: 3 }}
            >
              {mk.detail}
            </span>
          ))}
        </div>
      )}

      <svg
        viewBox={`0 0 ${w} ${h}`}
        className="w-full cursor-crosshair select-none rounded border border-white/5 bg-slate-950/80"
        onMouseLeave={() => {
          setHoverIdx(null);
          setDragStartIdx(null);
          setDragCurrIdx(null);
        }}
        onMouseDown={(e) => {
          const idx = relIdxFromMouse(e);
          setDragStartIdx(idx);
          setDragCurrIdx(idx);
        }}
        onMouseMove={(e) => {
          const idx = relIdxFromMouse(e);
          setHoverIdx(idx);
          if (dragStartIdx !== null) setDragCurrIdx(idx);
        }}
        onMouseUp={() => {
          if (dragMin !== null && dragMax !== null && dragMax - dragMin >= 4) {
            onZoomRange(visibleBars[dragMin].time_ms, visibleBars[dragMax].time_ms);
          }
          setDragStartIdx(null);
          setDragCurrIdx(null);
        }}
      >
        {[0, 0.25, 0.5, 0.75, 1].map((f, idx) => {
          const pv = maxP - f * spanP;
          const y = yOf(pv);
          return (
            <g key={idx}>
              <line x1={padL} x2={w - padR} y1={y} y2={y} stroke="rgba(148,163,184,0.10)" />
              <text x={padL - 6} y={y + 3} textAnchor="end" fontSize="9.5" fill="#94a3b8">
                {pv.toFixed(pv >= 100 ? 0 : 1)}
              </text>
            </g>
          );
        })}

        {isCandles ? (
          visibleBars.map((b, i) => {
            const x = xOf(i);
            const up = b.close >= b.open;
            const col = up ? "#10b981" : "#f43f5e";
            const yTop = yOf(Math.max(b.open, b.close));
            const yBot = yOf(Math.min(b.open, b.close));
            return (
              <g key={i}>
                <line x1={x} x2={x} y1={yOf(b.high)} y2={yOf(b.low)} stroke={col} strokeWidth="1" opacity="0.85" />
                <rect
                  x={x - candleW / 2}
                  y={yTop}
                  width={candleW}
                  height={Math.max(1.2, yBot - yTop)}
                  fill={col}
                  opacity="0.85"
                />
              </g>
            );
          })
        ) : (
          <path d={closePath} fill="none" stroke="#94a3b8" strokeWidth="1.4" />
        )}

        {/* Buy/Sell signal markers with position size & PnL */}
        {markers.map((mk, idx) => {
          const x = xOf(mk.barIdx);
          const y = yOf(mk.price);
          const isEntryLong = mk.kind === "long_entry";
          const isEntryShort = mk.kind === "short_entry";
          return (
            <g key={idx}>
              {isEntryLong && (
                <polygon points={`${x},${y + 4} ${x - 4.5},${y + 12} ${x + 4.5},${y + 12}`} fill={mk.color} />
              )}
              {isEntryShort && (
                <polygon points={`${x},${y - 4} ${x - 4.5},${y - 12} ${x + 4.5},${y - 12}`} fill={mk.color} />
              )}
              {!isEntryLong && !isEntryShort && (
                <circle cx={x} cy={y - 5} r={3.5} fill={mk.color} stroke="#0f172a" strokeWidth="1" />
              )}
              {showMarkerLabels && (
                <text
                  x={x}
                  y={isEntryLong ? y + 21 : y - 14}
                  textAnchor="middle"
                  fontSize="8.5"
                  fontWeight="600"
                  fill={mk.color}
                >
                  {mk.shortLabel}
                </text>
              )}
            </g>
          );
        })}

        {/* Drag zoom selection overlay */}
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

        {hoverIdx !== null && (
          <line
            x1={xOf(hoverIdx)}
            x2={xOf(hoverIdx)}
            y1={padT}
            y2={h - padB}
            stroke="rgba(255,255,255,0.3)"
            strokeDasharray="2 2"
          />
        )}

        {[0, 0.25, 0.5, 0.75, 1].map((f, idx) => {
          const bi = Math.min(visibleBars.length - 1, Math.round(f * (visibleBars.length - 1)));
          return (
            <text key={idx} x={xOf(bi)} y={h - 6} textAnchor="middle" fontSize="9.5" fill="#94a3b8">
              {fmtDate(visibleBars[bi].time_ms)}
            </text>
          );
        })}
      </svg>
    </div>
  );
}

export function PortfolioSymbolChartsPanel({ series, trades, startMs, endMs, onZoomRange }: Props) {
  const [selectedSym, setSelectedSym] = useState<string>("ALL");

  const tradesBySymbol = useMemo(() => {
    const m = new Map<string, ResonancePortfolioTradeRecord[]>();
    for (const tr of trades) {
      const list = m.get(tr.symbol) ?? [];
      list.push(tr);
      m.set(tr.symbol, list);
    }
    return m;
  }, [trades]);

  if (!series || series.length === 0) return null;

  const visibleSeries = selectedSym === "ALL" ? series : series.filter((s) => s.symbol === selectedSym);

  return (
    <Card className="border border-white/10">
      <CardHeader className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div>
          <CardTitle className="text-sm">
            各成分商品行情與逐筆買賣訊號（含部位大小 % 與損益 %・全圖連動縮放）
          </CardTitle>
          <p className="mt-0.5 text-[11px] text-slate-400">
            在任一商品圖表上拖曳框選即可與上方報酬曲線、水下回撤與資金配置圖同步放大至逐日 K 線與訊號細節。
          </p>
        </div>
        <div className="flex flex-wrap gap-1 text-[11px]">
          <button
            type="button"
            onClick={() => setSelectedSym("ALL")}
            className={`rounded-md px-2.5 py-1 font-medium ${
              selectedSym === "ALL"
                ? "bg-teal-500/25 text-teal-200 ring-1 ring-teal-400/50"
                : "bg-slate-900/70 text-slate-400 hover:text-slate-200"
            }`}
          >
            全部商品 ({series.length})
          </button>
          {series.map((s) => (
            <button
              key={s.symbol}
              type="button"
              onClick={() => setSelectedSym(s.symbol)}
              className={`rounded-md px-2 py-1 font-medium ${
                selectedSym === s.symbol
                  ? "bg-sky-500/25 text-sky-200 ring-1 ring-sky-400/50"
                  : "bg-slate-900/70 text-slate-400 hover:text-slate-200"
              }`}
            >
              {s.symbol.split(" ")[0]}
            </button>
          ))}
        </div>
      </CardHeader>
      <div className="space-y-3">
        {visibleSeries.map((item) => (
          <SingleSymbolChart
            key={item.symbol}
            item={item}
            symbolTrades={tradesBySymbol.get(item.symbol) ?? []}
            startMs={startMs}
            endMs={endMs}
            onZoomRange={onZoomRange}
          />
        ))}
      </div>
    </Card>
  );
}
