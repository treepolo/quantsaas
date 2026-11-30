import { Fragment, useEffect, useMemo, useState } from "react";
import { useMutation, useQuery } from "@tanstack/react-query";
import { Activity, ArrowRight, ChevronDown, ChevronRight, GitBranch, Play, Plus, RotateCcw, Trash2 } from "lucide-react";
import { EventStateReportPanel } from "./EventStateReportPanel";
import { marketSourceKey } from "../../shared/lib/marketChartSources";
import {
  eventStudyApi,
  type DistributionStats,
  type EventBranchRule,
  type EventDirection,
  type EventNodeSummary,
  type EventOutcomeItem,
  type EventStudyResponse,
  type EventTriggerCondition,
  type EventTriggerKind
} from "../../shared/services/eventStudy";
import { marketDataApi, type MarketChartSource } from "../../shared/services/marketData";
import { Button } from "../../shared/ui/Button";
import { Card, CardDescription, CardHeader, CardTitle } from "../../shared/ui/Card";

const inputClass =
  "min-h-9 w-full rounded-lg border border-white/10 bg-slate-950/75 px-3 text-sm text-slate-100 outline-none focus:border-teal-400/60";
const labelClass = "mb-1 block text-xs font-medium text-slate-400";

function fmtPct(v: number, signed = false) {
  if (!Number.isFinite(v)) return "-";
  const prefix = signed && v > 0 ? "+" : "";
  return `${prefix}${v.toFixed(1)}%`;
}

function fmtProb(p: number) {
  if (!Number.isFinite(p)) return "-";
  return `${(p * 100).toFixed(1)}%`;
}

function fmtDate(ms: number) {
  return new Date(ms).toISOString().slice(0, 10);
}

function fmtDist(d: DistributionStats, unit: string) {
  if (!d || d.count === 0) return "無樣本";
  return `中位 ${d.median}${unit}（平均 ${d.mean}${unit} / P25–P75: ${d.p25}–${d.p75}${unit}）`;
}

function MiniSparkline({ points }: { points: NonNullable<EventOutcomeItem["mini_series"]> }) {
  if (!points.length) return null;
  const w = 360;
  const h = 92;
  const pad = 10;
  const vals = points.map((p) => p.rel_pct);
  const minV = Math.min(...vals, 0);
  const maxV = Math.max(...vals, 0);
  const span = Math.max(maxV - minV, 1);
  const x = (i: number) => pad + (i / Math.max(1, points.length - 1)) * (w - pad * 2);
  const y = (v: number) => h - pad - ((v - minV) / span) * (h - pad * 2);
  const anchorIdx = points.findIndex((p) => p.offset === 0);
  const path = points.map((p, i) => `${i === 0 ? "M" : "L"}${x(i).toFixed(1)},${y(p.rel_pct).toFixed(1)}`).join(" ");
  const zeroY = y(0);

  return (
    <svg viewBox={`0 0 ${w} ${h}`} className="h-24 w-full max-w-md rounded-lg border border-white/10 bg-slate-950/70">
      <line x1={pad} y1={zeroY} x2={w - pad} y2={zeroY} stroke="#475569" strokeDasharray="3 3" strokeWidth="1" />
      {anchorIdx >= 0 && (
        <line
          x1={x(anchorIdx)}
          y1={pad}
          x2={x(anchorIdx)}
          y2={h - pad}
          stroke="#f59e0b"
          strokeDasharray="3 3"
          strokeWidth="1"
        />
      )}
      <path d={path} fill="none" stroke="#2dd4bf" strokeWidth="2" />
      {anchorIdx >= 0 && <circle cx={x(anchorIdx)} cy={y(0)} r="3.5" fill="#f59e0b" />}
    </svg>
  );
}

function ScenarioPairCards({ summary }: { summary: EventNodeSummary }) {
  return (
    <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
      {/* 漲情境 */}
      <div className="rounded-xl border border-emerald-500/25 bg-emerald-500/[0.05] p-4">
        <div className="flex items-baseline justify-between gap-2">
          <div className="text-sm font-semibold text-emerald-300">漲情境（先觸及上漲門檻）</div>
          <div className="text-xl font-bold text-emerald-300">
            {fmtProb(summary.up.probability)}
            <span className="ml-1.5 text-xs font-normal text-slate-400">
              ({summary.up.count} / {summary.sample_count})
            </span>
          </div>
        </div>
        <div className="mt-3 space-y-1.5 text-xs text-slate-300">
          <div>
            <span className="text-slate-400">波段漲幅：</span>
            {fmtDist(summary.up.peak_gain_pct, "%")}
          </div>
          <div>
            <span className="text-slate-400">達標速度：</span>
            {fmtDist(summary.up.hit_bars, " 根")}
          </div>
          <div>
            <span className="text-slate-400">漲多久見頂：</span>
            {fmtDist(summary.up.peak_bars, " 根")}
          </div>
        </div>
      </div>

      {/* 跌情境 */}
      <div className="rounded-xl border border-rose-500/25 bg-rose-500/[0.05] p-4">
        <div className="flex items-baseline justify-between gap-2">
          <div className="text-sm font-semibold text-rose-300">跌情境（先觸及下跌門檻）</div>
          <div className="text-xl font-bold text-rose-300">
            {fmtProb(summary.down.probability)}
            <span className="ml-1.5 text-xs font-normal text-slate-400">
              ({summary.down.count} / {summary.sample_count})
            </span>
          </div>
        </div>
        <div className="mt-3 space-y-1.5 text-xs text-slate-300">
          <div>
            <span className="text-slate-400">最大續跌：</span>
            {fmtDist(summary.down.max_drop_pct, "%")}
          </div>
          <div>
            <span className="text-slate-400">跌多久見底：</span>
            {fmtDist(summary.down.trough_bars, " 根")}
          </div>
          <div>
            <span className="text-slate-400">收復觸發價：</span>
            收復率 {fmtProb(summary.down.recovered_trigger_rate)} ({summary.down.recovered_trigger_count}/
            {summary.down.count}) ・ {fmtDist(summary.down.recover_trigger_bars, " 根")}
          </div>
          <div>
            <span className="text-slate-400">收復窗口前高：</span>
            收復率 {fmtProb(summary.down.recovered_window_high_rate)} ({summary.down.recovered_window_high_count}/
            {summary.down.count}) ・ {fmtDist(summary.down.recover_window_high_bars, " 根")}
          </div>
        </div>
      </div>
    </div>
  );
}

export function EventStudyPage() {
  const sourcesQuery = useQuery({
    queryKey: ["market-chart-sources"],
    queryFn: marketDataApi.chartSources
  });
  const sources = useMemo(
    () => (sourcesQuery.data?.items ?? []).filter((s) => s.bar_count > 5),
    [sourcesQuery.data?.items]
  );

  const [activeTab, setActiveTab] = useState<"report" | "custom">("report");
  const [sourceKey, setSourceKey] = useState("");
  const [triggerKind, setTriggerKind] = useState<EventTriggerKind>("drawdown_from_high");
  const [windowBars, setWindowBars] = useState(20);
  const [direction, setDirection] = useState<EventDirection>("down");
  const [thresholdPct, setThresholdPct] = useState(20);

  const [upThresholdPct, setUpThresholdPct] = useState(15);
  const [downThresholdPct, setDownThresholdPct] = useState(10);
  const [reversalPct, setReversalPct] = useState(10);
  const [maxLookaheadBars, setMaxLookaheadBars] = useState(0);

  const [path, setPath] = useState<EventBranchRule[]>([]);
  const [branches, setBranches] = useState<EventBranchRule[]>([
    { window_bars: 15, direction: "down", threshold_pct: 10 },
    { window_bars: 15, direction: "up", threshold_pct: 10 }
  ]);
  const [expandedEventId, setExpandedEventId] = useState<number | null>(null);
  const [result, setResult] = useState<EventStudyResponse | null>(null);

  useEffect(() => {
    if (!sourceKey && sources.length > 0) {
      const preferred =
        sources.find((s) => s.artifact_kind === "source_snapshot" && s.interval === "1d") ?? sources[0];
      setSourceKey(marketSourceKey(preferred));
    }
  }, [sourceKey, sources]);

  const selectedSource: MarketChartSource | undefined = useMemo(
    () => sources.find((s) => marketSourceKey(s) === sourceKey),
    [sources, sourceKey]
  );

  const analyzeMutation = useMutation({
    mutationFn: (overridePath?: EventBranchRule[]) => {
      if (!selectedSource) {
        return Promise.reject(new Error("請先在「行情資料」匯入至少一組歷史行情"));
      }
      return eventStudyApi.analyze({
        instrument_id: selectedSource.version_id ? undefined : selectedSource.instrument.id,
        version_id: selectedSource.version_id,
        interval: selectedSource.interval,
        trigger: {
          kind: triggerKind,
          window_bars: Number(windowBars),
          direction,
          threshold_pct: Number(thresholdPct)
        },
        outcome: {
          up_threshold_pct: Number(upThresholdPct),
          down_threshold_pct: Number(downThresholdPct),
          reversal_pct: Number(reversalPct),
          max_lookahead_bars: Number(maxLookaheadBars)
        },
        path: overridePath ?? path,
        branches: branches.filter((b) => b.window_bars >= 1 && b.threshold_pct > 0)
      });
    },
    onSuccess: (data) => {
      setResult(data);
      setExpandedEventId(null);
    }
  });

  const handleDrillDown = (rule: EventBranchRule) => {
    const nextPath = [...path, rule];
    setPath(nextPath);
    analyzeMutation.mutate(nextPath);
  };

  const handleJumpPath = (depth: number) => {
    const nextPath = path.slice(0, depth);
    setPath(nextPath);
    analyzeMutation.mutate(nextPath);
  };

  const updateBranch = (idx: number, patch: Partial<EventBranchRule>) => {
    setBranches((prev) => prev.map((item, i) => (i === idx ? { ...item, ...patch } : item)));
  };

  const addBranch = () => {
    setBranches((prev) => [...prev, { window_bars: 20, direction: "down", threshold_pct: 15 }]);
  };

  const removeBranch = (idx: number) => {
    setBranches((prev) => prev.filter((_, i) => i !== idx));
  };

  const handleDrillIntoCustom = (trigger: EventTriggerCondition) => {
    setTriggerKind(trigger.kind);
    setWindowBars(trigger.window_bars);
    setDirection(trigger.direction);
    setThresholdPct(trigger.threshold_pct);
    setPath([]);
    setActiveTab("custom");
    if (selectedSource) {
      eventStudyApi
        .analyze({
          instrument_id: selectedSource.version_id ? undefined : selectedSource.instrument.id,
          version_id: selectedSource.version_id,
          interval: selectedSource.interval,
          trigger,
          outcome: {
            up_threshold_pct: upThresholdPct,
            down_threshold_pct: downThresholdPct,
            reversal_pct: reversalPct,
            max_lookahead_bars: maxLookaheadBars
          },
          path: [],
          branches
        })
        .then((res) => {
          setResult(res);
          setExpandedEventId(null);
        })
        .catch(() => {});
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="flex items-center gap-2 text-lg font-bold text-slate-100">
            <GitBranch className="h-5 w-5 text-teal-400" />
            事件條件統計與當前市場狀態報告
          </h1>
          <p className="text-xs text-slate-400">
            自動偵測當前市場真實位置並比對歷史相似事件產出狀態報告，亦可切換自訂條件做多層情境分支鑽探。
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <div className="min-w-[240px]">
            <select
              className={inputClass}
              value={sourceKey}
              onChange={(e) => {
                setSourceKey(e.target.value);
                setPath([]);
              }}
            >
              {sources.length === 0 && <option value="">尚無已匯入行情（請先至「行情資料」匯入）</option>}
              {sources.map((s) => (
                <option key={marketSourceKey(s)} value={marketSourceKey(s)}>
                  {s.instrument.display_name || s.instrument.symbol} [{s.interval}] ({s.bar_count} 根)
                </option>
              ))}
            </select>
          </div>
          {activeTab === "custom" && (
            <>
              {path.length > 0 && (
                <Button
                  variant="secondary"
                  size="sm"
                  icon={RotateCcw}
                  onClick={() => handleJumpPath(0)}
                  disabled={analyzeMutation.isPending}
                >
                  回到起始事件
                </Button>
              )}
              <Button
                icon={Play}
                loading={analyzeMutation.isPending}
                onClick={() => analyzeMutation.mutate(undefined)}
                disabled={!selectedSource}
              >
                即時計算
              </Button>
            </>
          )}
        </div>
      </div>

      {/* 主分頁切換 */}
      <div className="flex flex-wrap gap-2 border-b border-white/10 pb-2">
        <button
          type="button"
          onClick={() => setActiveTab("report")}
          className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
            activeTab === "report"
              ? "bg-teal-500/20 text-teal-200 ring-1 ring-teal-400/50"
              : "bg-slate-900/60 text-slate-400 hover:text-slate-200"
          }`}
        >
          <Activity className="h-3.5 w-3.5" />
          當前市場狀態報告
        </button>
        <button
          type="button"
          onClick={() => setActiveTab("custom")}
          className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition ${
            activeTab === "custom"
              ? "bg-teal-500/20 text-teal-200 ring-1 ring-teal-400/50"
              : "bg-slate-900/60 text-slate-400 hover:text-slate-200"
          }`}
        >
          <GitBranch className="h-3.5 w-3.5" />
          自訂條件與情境鑽探
        </button>
      </div>

      {activeTab === "report" && (
        <EventStateReportPanel
          selectedSource={selectedSource}
          sources={sources}
          outcome={{
            up_threshold_pct: upThresholdPct,
            down_threshold_pct: downThresholdPct,
            reversal_pct: reversalPct,
            max_lookahead_bars: maxLookaheadBars
          }}
          onSelectSourceKey={(k) => {
            setSourceKey(k);
            setPath([]);
          }}
          onDrillIntoCustom={handleDrillIntoCustom}
        />
      )}

      {activeTab === "custom" && (
      <>
      {/* 條件設定區 */}
      <Card>
        <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-5">
          <div className="sm:col-span-2">
            <label className={labelClass}>單一標的與週期</label>
            <select
              className={inputClass}
              value={sourceKey}
              onChange={(e) => {
                setSourceKey(e.target.value);
                setPath([]);
              }}
            >
              {sources.length === 0 && <option value="">尚無已匯入行情（請先至「行情資料」匯入）</option>}
              {sources.map((s) => (
                <option key={marketSourceKey(s)} value={marketSourceKey(s)}>
                  {s.instrument.display_name || s.instrument.symbol} [{s.interval}] ({s.bar_count} 根)
                </option>
              ))}
            </select>
          </div>
          <div>
            <label className={labelClass}>起始事件口徑</label>
            <select
              className={inputClass}
              value={triggerKind}
              onChange={(e) => {
                const k = e.target.value as EventTriggerKind;
                setTriggerKind(k);
                if (k === "drawdown_from_high") setDirection("down");
                if (k === "rebound_from_low") setDirection("up");
              }}
            >
              <option value="drawdown_from_high">自窗口高點回撤</option>
              <option value="window_return">窗口收盤累積漲跌</option>
              <option value="rebound_from_low">自窗口低點反彈</option>
            </select>
          </div>
          <div>
            <label className={labelClass}>窗口根數 (T1)</label>
            <input
              type="number"
              min={1}
              className={inputClass}
              value={windowBars}
              onChange={(e) => setWindowBars(Math.max(1, Number(e.target.value)))}
            />
          </div>
          <div className="grid grid-cols-2 gap-2">
            <div>
              <label className={labelClass}>方向</label>
              <select
                className={inputClass}
                value={direction}
                disabled={triggerKind !== "window_return"}
                onChange={(e) => setDirection(e.target.value as EventDirection)}
              >
                <option value="down">下跌</option>
                <option value="up">上漲</option>
              </select>
            </div>
            <div>
              <label className={labelClass}>幅度 (%)</label>
              <input
                type="number"
                min={0.1}
                step={0.5}
                className={inputClass}
                value={thresholdPct}
                onChange={(e) => setThresholdPct(Number(e.target.value))}
              />
            </div>
          </div>
        </div>

        {/* 後續波段門檻 */}
        <div className="mt-3 grid grid-cols-2 gap-3 border-t border-white/[0.06] pt-3 lg:grid-cols-4">
          <div>
            <label className={labelClass}>後續漲情境門檻 (+A%)</label>
            <input
              type="number"
              min={0.5}
              step={0.5}
              className={inputClass}
              value={upThresholdPct}
              onChange={(e) => setUpThresholdPct(Number(e.target.value))}
            />
          </div>
          <div>
            <label className={labelClass}>後續跌情境門檻 (-B%)</label>
            <input
              type="number"
              min={0.5}
              step={0.5}
              className={inputClass}
              value={downThresholdPct}
              onChange={(e) => setDownThresholdPct(Number(e.target.value))}
            />
          </div>
          <div>
            <label className={labelClass}>波段反轉止步門檻 (R%)</label>
            <input
              type="number"
              min={0.5}
              step={0.5}
              className={inputClass}
              value={reversalPct}
              onChange={(e) => setReversalPct(Number(e.target.value))}
            />
          </div>
          <div>
            <label className={labelClass}>最大觀察根數 (0=不限)</label>
            <input
              type="number"
              min={0}
              className={inputClass}
              value={maxLookaheadBars}
              onChange={(e) => setMaxLookaheadBars(Math.max(0, Number(e.target.value)))}
            />
          </div>
        </div>

        {/* 二階／延伸分支條件 */}
        <div className="mt-3 border-t border-white/[0.06] pt-3">
          <div className="mb-2 flex items-center justify-between">
            <span className="text-xs font-semibold text-slate-300">
              延伸假設分支（觸發後，如果接下來 T2 根內再漲／再跌 Y%）
            </span>
            <Button variant="secondary" size="sm" icon={Plus} onClick={addBranch}>
              新增分支
            </Button>
          </div>
          <div className="grid grid-cols-1 gap-2 md:grid-cols-2">
            {branches.map((br, idx) => (
              <div
                key={idx}
                className="flex flex-wrap items-center gap-2 rounded-lg border border-white/10 bg-white/[0.02] p-2"
              >
                <span className="text-xs text-slate-400">接下來</span>
                <input
                  type="number"
                  min={1}
                  className="h-8 w-16 rounded border border-white/10 bg-slate-950 px-2 text-xs text-slate-100"
                  value={br.window_bars}
                  onChange={(e) => updateBranch(idx, { window_bars: Math.max(1, Number(e.target.value)) })}
                />
                <span className="text-xs text-slate-400">根內</span>
                <select
                  className="h-8 rounded border border-white/10 bg-slate-950 px-2 text-xs text-slate-100"
                  value={br.direction}
                  onChange={(e) => updateBranch(idx, { direction: e.target.value as EventDirection })}
                >
                  <option value="down">再跌</option>
                  <option value="up">再漲</option>
                </select>
                <input
                  type="number"
                  min={0.5}
                  step={0.5}
                  className="h-8 w-16 rounded border border-white/10 bg-slate-950 px-2 text-xs text-slate-100"
                  value={br.threshold_pct}
                  onChange={(e) => updateBranch(idx, { threshold_pct: Number(e.target.value) })}
                />
                <span className="text-xs text-slate-400">%</span>
                <button
                  type="button"
                  onClick={() => removeBranch(idx)}
                  className="ml-auto rounded p-1 text-slate-500 hover:bg-white/5 hover:text-rose-400"
                  title="移除分支"
                >
                  <Trash2 className="h-4 w-4" />
                </button>
              </div>
            ))}
          </div>
        </div>

        {analyzeMutation.error && (
          <div className="mt-3 rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
            {String(analyzeMutation.error instanceof Error ? analyzeMutation.error.message : analyzeMutation.error)}
          </div>
        )}
      </Card>

      {/* 分析結果 */}
      {result && (
        <>
          {/* 條件路徑麵包屑 */}
          <Card>
            <div className="mb-3 flex flex-wrap items-center gap-1.5 text-xs">
              {result.path_labels.map((lbl, idx) => (
                <div key={idx} className="flex items-center gap-1.5">
                  {idx > 0 && <ArrowRight className="h-3.5 w-3.5 text-slate-500" />}
                  <button
                    type="button"
                    onClick={() => handleJumpPath(idx)}
                    className={`rounded-md px-2 py-1 font-medium transition ${
                      idx === result.path_labels.length - 1
                        ? "border border-teal-400/40 bg-teal-400/15 text-teal-200"
                        : "border border-white/10 bg-white/[0.04] text-slate-300 hover:bg-white/[0.08]"
                    }`}
                  >
                    {lbl}
                  </button>
                </div>
              ))}
              <span className="ml-auto text-slate-400">
                獨立事件樣本：<strong className="text-slate-100">{result.current.sample_count}</strong> 次（未定{" "}
                {result.current.pending_count} 次）
              </span>
            </div>

            {result.current.sample_count === 0 ? (
              <div className="rounded-lg border border-white/10 bg-white/[0.02] p-6 text-center text-sm text-slate-400">
                在目前歷史資料區間內，沒有符合此條件的事件樣本，請放寬門檻或增加行情資料長度。
              </div>
            ) : (
              <ScenarioPairCards summary={result.current} />
            )}
          </Card>

          {/* 延伸假設分支結果對照 */}
          {result.branches.length > 0 && result.current.sample_count > 0 && (
            <div className="space-y-3">
              <h2 className="text-sm font-semibold text-slate-200">延伸分支對照（點擊「往下鑽探」可繼續追加第三層條件）</h2>
              <div className="grid grid-cols-1 gap-3 xl:grid-cols-2">
                {result.branches.map((br, idx) => (
                  <Card key={idx}>
                    <CardHeader className="mb-3">
                      <div>
                        <CardTitle className="text-sm">{br.summary.label}</CardTitle>
                        <CardDescription className="text-xs">
                          命中 {br.summary.sample_count} / {br.summary.parent_count} 次（發生率{" "}
                          {fmtProb(br.summary.match_rate)}）
                        </CardDescription>
                      </div>
                      <Button
                        variant="secondary"
                        size="sm"
                        icon={ArrowRight}
                        disabled={br.summary.sample_count === 0 || analyzeMutation.isPending}
                        onClick={() => handleDrillDown(br.rule)}
                      >
                        往下鑽探
                      </Button>
                    </CardHeader>
                    {br.summary.sample_count > 0 ? (
                      <ScenarioPairCards summary={br.summary} />
                    ) : (
                      <div className="text-xs text-slate-500">無命中樣本</div>
                    )}
                  </Card>
                ))}
              </div>
              {result.unmatched && result.unmatched.sample_count > 0 && (
                <Card>
                  <div className="mb-2 flex items-center justify-between text-xs text-slate-300">
                    <span className="font-semibold">{result.unmatched.label}</span>
                    <span>
                      {result.unmatched.sample_count} / {result.unmatched.parent_count} 次（
                      {fmtProb(result.unmatched.match_rate)}）
                    </span>
                  </div>
                  <ScenarioPairCards summary={result.unmatched} />
                </Card>
              )}
            </div>
          )}

          {/* 逐筆事件明細 */}
          {result.events.length > 0 && (
            <Card>
              <CardHeader className="mb-2">
                <CardTitle className="text-sm">逐筆歷史事件明細（點擊展開前後走勢）</CardTitle>
              </CardHeader>
              <div className="overflow-x-auto">
                <table className="w-full min-w-[680px] text-left text-xs">
                  <thead className="border-b border-white/10 text-slate-400">
                    <tr>
                      <th className="py-2 pr-2">#</th>
                      <th className="py-2 pr-2">錨點日期</th>
                      <th className="py-2 pr-2">觸發幅度</th>
                      <th className="py-2 pr-2">後續情境</th>
                      <th className="py-2 pr-2">達標根數</th>
                      <th className="py-2 pr-2">波段極值</th>
                      <th className="py-2 pr-2">見頂/見底</th>
                      <th className="py-2">收復觸發價 / 前高</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-white/[0.05]">
                    {result.events.map((ev) => {
                      const open = expandedEventId === ev.event_id;
                      return (
                        <Fragment key={ev.event_id}>
                          <tr
                            className="cursor-pointer hover:bg-white/[0.03]"
                            onClick={() => setExpandedEventId(open ? null : ev.event_id)}
                          >
                            <td className="py-2 pr-2 text-slate-400">
                              <span className="inline-flex items-center gap-1">
                                {open ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
                                {ev.event_id}
                              </span>
                            </td>
                            <td className="py-2 pr-2 font-mono text-slate-200">{fmtDate(ev.anchor_time_ms)}</td>
                            <td className="py-2 pr-2 font-mono">{fmtPct(ev.trigger_move_pct, true)}</td>
                            <td className="py-2 pr-2">
                              {ev.scenario === "up" && <span className="text-emerald-300">漲情境</span>}
                              {ev.scenario === "down" && <span className="text-rose-300">跌情境</span>}
                              {ev.scenario === "pending" && <span className="text-slate-400">未定</span>}
                            </td>
                            <td className="py-2 pr-2 font-mono">{ev.hit_bars || "-"} 根</td>
                            <td
                              className={`py-2 pr-2 font-mono ${
                                ev.extreme_move_pct >= 0 ? "text-emerald-300" : "text-rose-300"
                              }`}
                            >
                              {ev.scenario === "pending" ? "-" : fmtPct(ev.extreme_move_pct, true)}
                            </td>
                            <td className="py-2 pr-2 font-mono">
                              {ev.scenario === "pending" ? "-" : `${ev.extreme_bars} 根`}
                            </td>
                            <td className="py-2 font-mono text-slate-300">
                              {ev.scenario === "down"
                                ? `${ev.recovered_trigger ? `${ev.recover_trigger_bars}根` : "未收復"} / ${
                                    ev.recovered_window_high ? `${ev.recover_window_high_bars}根` : "未收復"
                                  }`
                                : "-"}
                            </td>
                          </tr>
                          {open && ev.mini_series && (
                            <tr className="bg-white/[0.015]">
                              <td colSpan={8} className="p-3">
                                <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between">
                                  <MiniSparkline points={ev.mini_series} />
                                  <div className="space-y-1 text-xs text-slate-400">
                                    <div>起始觸發日：{fmtDate(ev.origin_time_ms)}</div>
                                    <div>當前錨點日：{fmtDate(ev.anchor_time_ms)}（黃線為錨點 0%）</div>
                                    <div>波段是否已反轉結束：{ev.wave_completed ? "是" : "尚未／至資料末端"}</div>
                                  </div>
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
            </Card>
          )}
        </>
      )}
      </>
      )}
    </div>
  );
}
