import { useRef, useState } from "react";
import { useContainerWidth } from "../../shared/lib/useContainerWidth";
import { formatUnderwaterDuration } from "../../shared/services/resonance";

export type UnderwaterPoint = {
  time_ms: number;
  drawdown_pct: number;
};

function fmtDate(ms?: number) {
  if (!ms) return "-";
  const d = new Date(ms);
  if (Number.isNaN(d.getTime())) return "-";
  return `${d.getUTCFullYear()}-${String(d.getUTCMonth() + 1).padStart(2, "0")}-${String(d.getUTCDate()).padStart(2, "0")}`;
}

export function UnderwaterChart({
  points,
  maxUnderwaterDays,
  maxUnderwaterBars,
  maxUnderwaterStartMs,
  maxUnderwaterEndMs,
  maxUnderwaterOngoing,
  height = 175,
  activeDate,
  isLocked,
  onHoverDate,
  onToggleLockDate,
  padL = 68,
  padR = 24
}: {
  points: UnderwaterPoint[];
  maxUnderwaterDays?: number;
  maxUnderwaterBars?: number;
  maxUnderwaterStartMs?: number;
  maxUnderwaterEndMs?: number;
  maxUnderwaterOngoing?: boolean;
  height?: number;
  activeDate?: string | null;
  isLocked?: boolean;
  onHoverDate?: (d: string | null) => void;
  onToggleLockDate?: (d: string) => void;
  padL?: number;
  padR?: number;
}) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const w = useContainerWidth(containerRef, 960);
  const [hoverIdx, setHoverIdx] = useState<number | null>(null);
  if (points.length < 2) return null;

  const padT = 16;
  const padB = 26;
  const plotW = w - padL - padR;
  const plotH = height - padT - padB;

  const step = Math.max(1, Math.floor(points.length / 450));
  const sampled = points.filter((_, idx) => idx % step === 0 || idx === points.length - 1);

  const minDD = Math.min(-5, ...sampled.map((p) => p.drawdown_pct));
  const yMin = Math.floor(minDD / 10) * 10;

  const xOf = (idx: number) => padL + (idx / Math.max(1, sampled.length - 1)) * plotW;
  const yOf = (dd: number) => padT + ((0 - dd) / Math.max(1, 0 - yMin)) * plotH;

  const linePath = sampled.map((p, i) => `${i === 0 ? "M" : "L"}${xOf(i).toFixed(1)},${yOf(p.drawdown_pct).toFixed(1)}`).join(" ");
  const areaPath = `${linePath} L${xOf(sampled.length - 1).toFixed(1)},${yOf(0).toFixed(1)} L${xOf(0).toFixed(1)},${yOf(0).toFixed(1)} Z`;

  // Highlight max underwater span if timestamps match
  let uwX1: number | null = null;
  let uwX2: number | null = null;
  if (maxUnderwaterStartMs && maxUnderwaterEndMs) {
    const i1 = sampled.findIndex((p) => p.time_ms >= maxUnderwaterStartMs);
    let i2 = sampled.findIndex((p) => p.time_ms >= maxUnderwaterEndMs);
    if (i2 < 0) i2 = sampled.length - 1;
    if (i1 >= 0 && i2 > i1) {
      uwX1 = xOf(i1);
      uwX2 = xOf(i2);
    }
  }

  const hoverPt = hoverIdx !== null && sampled[hoverIdx] ? sampled[hoverIdx] : null;
  const yTicks = [0, yMin * 0.25, yMin * 0.5, yMin * 0.75, yMin];

  return (
    <div ref={containerRef} className="space-y-1.5">
      <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
        <div className="flex flex-wrap items-center gap-3 text-slate-300">
          <span>
            最長水下期：
            <strong className="ml-1 font-mono text-amber-300">
              {formatUnderwaterDuration(maxUnderwaterDays, maxUnderwaterBars, maxUnderwaterOngoing)}
            </strong>
          </span>
          {maxUnderwaterStartMs && maxUnderwaterEndMs && (
            <span className="font-mono text-[11px] text-slate-400">
              ({fmtDate(maxUnderwaterStartMs)} ~ {fmtDate(maxUnderwaterEndMs)})
            </span>
          )}
        </div>
        {hoverPt && (
          <div className="font-mono text-[11px] text-rose-300">
            {fmtDate(hoverPt.time_ms)} ・ 水下回撤 {hoverPt.drawdown_pct.toFixed(2)}%
          </div>
        )}
      </div>

      <svg
        viewBox={`0 0 ${w} ${height}`}
        className="w-full cursor-crosshair select-none rounded-lg border border-white/10 bg-slate-950/60"
        onMouseLeave={() => {
          setHoverIdx(null);
          onHoverDate?.(null);
        }}
        onMouseMove={(e) => {
          const rect = e.currentTarget.getBoundingClientRect();
          const relX = ((e.clientX - rect.left) / rect.width) * w;
          const idx = Math.round(((relX - padL) / plotW) * (sampled.length - 1));
          if (idx >= 0 && idx < sampled.length) {
            setHoverIdx(idx);
            onHoverDate?.(fmtDate(sampled[idx].time_ms));
          }
        }}
        onClick={() => {
          if (hoverIdx !== null && sampled[hoverIdx] && onToggleLockDate) {
            onToggleLockDate(fmtDate(sampled[hoverIdx].time_ms));
          }
        }}
      >
        {uwX1 !== null && uwX2 !== null && (
          <rect
            x={uwX1}
            y={padT}
            width={Math.max(2, uwX2 - uwX1)}
            height={plotH}
            fill="rgba(245, 158, 11, 0.14)"
            stroke="rgba(245, 158, 11, 0.4)"
            strokeDasharray="3 3"
          />
        )}
        {yTicks.map((tv, idx) => (
          <g key={idx}>
            <line x1={padL} x2={w - padR} y1={yOf(tv)} y2={yOf(tv)} stroke="rgba(148,163,184,0.12)" />
            <text x={padL - 6} y={yOf(tv) + 3} textAnchor="end" fontSize="10" fill="#94a3b8">
              {tv.toFixed(0)}%
            </text>
          </g>
        ))}
        <path d={areaPath} fill="rgba(244, 63, 94, 0.22)" />
        <path d={linePath} fill="none" stroke="#fb7185" strokeWidth="1.5" />
        {(() => {
          let markIdx = hoverIdx;
          let lockedMatch = false;
          if (activeDate) {
            const found = sampled.findIndex((p) => fmtDate(p.time_ms) === activeDate);
            if (found >= 0) {
              markIdx = found;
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
              markIdx = best;
              lockedMatch = Boolean(isLocked);
            }
          }
          if (markIdx === null || markIdx < 0 || !sampled[markIdx]) return null;
          return (
            <>
              <line
                x1={xOf(markIdx)}
                x2={xOf(markIdx)}
                y1={padT}
                y2={height - padB}
                stroke={lockedMatch ? "#f59e0b" : "rgba(255,255,255,0.35)"}
                strokeWidth={lockedMatch ? 1.5 : 1}
                strokeDasharray={lockedMatch ? undefined : "2 2"}
              />
              <circle cx={xOf(markIdx)} cy={yOf(sampled[markIdx].drawdown_pct)} r="3.5" fill={lockedMatch ? "#fbbf24" : "#fda4af"} />
            </>
          );
        })()}
        {[0, 0.25, 0.5, 0.75, 1].map((frac, idx) => {
          const si = Math.min(sampled.length - 1, Math.round(frac * (sampled.length - 1)));
          return (
            <text key={idx} x={xOf(si)} y={height - 7} textAnchor="middle" fontSize="10" fill="#94a3b8">
              {fmtDate(sampled[si].time_ms)}
            </text>
          );
        })}
      </svg>
    </div>
  );
}
