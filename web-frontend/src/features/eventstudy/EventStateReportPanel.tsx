import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Activity,
  ArrowRight,
  BookmarkPlus,
  ChevronDown,
  ChevronRight,
  Compass,
  FileClock,
  RefreshCw,
  Trash2
} from "lucide-react";
import {
  eventStudyApi,
  type ActiveStateScenario,
  type EventOutcomeConfig,
  type EventStateReportResponse,
  type EventStateScanItem,
  type EventStateSnapshot,
  type EventTriggerCondition
} from "../../shared/services/eventStudy";
import type { MarketChartSource } from "../../shared/services/marketData";
import { marketSourceKey } from "../../shared/lib/marketChartSources";
import { Button } from "../../shared/ui/Button";
import { Card, CardDescription, CardHeader, CardTitle } from "../../shared/ui/Card";

const inputClass =
  "min-h-9 w-full rounded-lg border border-white/10 bg-slate-950/75 px-3 text-sm text-slate-100 outline-none focus:border-teal-400/60";
const labelClass = "mb-1 block text-xs font-medium text-slate-400";

function fmtPct(v: number, signed = true) {
  if (!Number.isFinite(v)) return "-";
  return `${signed && v > 0 ? "+" : ""}${v.toFixed(1)}%`;
}

function fmtProb(p: number) {
  if (!Number.isFinite(p)) return "-";
  return `${(p * 100).toFixed(1)}%`;
}

function fmtDate(ms: number) {
  if (!ms) return "-";
  return new Date(ms).toISOString().slice(0, 10);
}

export function EventStateReportPanel({
  selectedSource,
  sources,
  outcome,
  onSelectSourceKey,
  onDrillIntoCustom
}: {
  selectedSource: MarketChartSource | undefined;
  sources: MarketChartSource[];
  outcome: EventOutcomeConfig;
  onSelectSourceKey: (key: string) => void;
  onDrillIntoCustom: (trigger: EventTriggerCondition) => void;
}) {
  const queryClient = useQueryClient();
  const [subMode, setSubMode] = useState<"single" | "scan" | "snapshots">("single");
  const [asOfDate, setAsOfDate] = useState("");
  const [minMovePct, setMinMovePct] = useState(3);
  const [nextStepBars, setNextStepBars] = useState(15);
  const [nextStepPct, setNextStepPct] = useState(10);
  const [report, setReport] = useState<EventStateReportResponse | null>(null);
  const [expandedScenarioId, setExpandedScenarioId] = useState<string | null>(null);
  const [scanItems, setScanItems] = useState<EventStateScanItem[]>([]);
  const [notice, setNotice] = useState<string | null>(null);

  const reportMutation = useMutation({
    mutationFn: (overrideSource?: MarketChartSource) => {
      const target = overrideSource ?? selectedSource;
      if (!target) throw new Error("請先選擇行情標的");
      const asOfMs = asOfDate ? new Date(`${asOfDate}T23:59:59Z`).getTime() : undefined;
      return eventStudyApi.stateReport({
        instrument_id: target.version_id ? undefined : target.instrument.id,
        version_id: target.version_id || undefined,
        interval: target.interval,
        as_of_time_ms: asOfMs,
        windows: [5, 10, 20, 60],
        outcome,
        min_move_pct: minMovePct,
        next_step_bars: nextStepBars,
        next_step_pct: nextStepPct
      });
    },
    onSuccess: (data) => {
      setReport(data);
      setExpandedScenarioId(data.diagnosis.scenario_id ?? data.active_scenarios[0]?.id ?? null);
    }
  });

  // Auto-generate current market state report whenever selectedSource changes on single mode
  useEffect(() => {
    if (selectedSource && subMode === "single") {
      reportMutation.mutate(selectedSource);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [selectedSource?.instrument.id, selectedSource?.version_id, selectedSource?.interval]);

  const scanMutation = useMutation({
    mutationFn: () => {
      const dailySources = sources
        .filter((s) => s.interval === "1d" && !s.version_id)
        .slice(0, 20);
      const targets = (dailySources.length ? dailySources : sources.slice(0, 15)).map((s) => ({
        instrument_id: s.version_id ? undefined : s.instrument.id,
        version_id: s.version_id || undefined,
        symbol_label: s.instrument.display_name || s.instrument.symbol,
        interval: s.interval
      }));
      return eventStudyApi.stateScan({
        targets,
        windows: [5, 10, 20, 60],
        outcome,
        min_move_pct: minMovePct,
        next_step_bars: nextStepBars,
        next_step_pct: nextStepPct
      });
    },
    onSuccess: (res) => setScanItems(res.items ?? [])
  });

  const snapshotsQuery = useQuery({
    queryKey: ["event-state-snapshots"],
    queryFn: eventStudyApi.listSnapshots
  });
  const snapshots = snapshotsQuery.data?.items ?? [];

  const saveSnapshotMutation = useMutation({
    mutationFn: () => {
      if (!report || !selectedSource) throw new Error("尚無可保存的狀態報告");
      const label = selectedSource.instrument.display_name || selectedSource.instrument.symbol;
      return eventStudyApi.createSnapshot({
        name: `${label} [${selectedSource.interval}] ${fmtDate(report.as_of_time_ms)} 狀態報告`,
        notes: report.diagnosis.detail,
        instrument_id: selectedSource.version_id ? undefined : selectedSource.instrument.id,
        version_id: selectedSource.version_id || undefined,
        symbol_label: label,
        interval: selectedSource.interval,
        report
      });
    },
    onSuccess: (saved) => {
      setNotice(`已保存狀態報告快照：「${saved.name}」`);
      queryClient.invalidateQueries({ queryKey: ["event-state-snapshots"] });
    }
  });

  const deleteSnapshotMutation = useMutation({
    mutationFn: (id: number) => eventStudyApi.deleteSnapshot(id),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ["event-state-snapshots"] })
  });

  const openFromScan = (item: EventStateScanItem) => {
    const matched = sources.find((s) =>
      item.version_id
        ? s.version_id === item.version_id && s.interval === item.interval
        : !s.version_id && s.instrument.id === item.instrument_id && s.interval === item.interval
    );
    if (matched) {
      onSelectSourceKey(marketSourceKey(matched));
      setSubMode("single");
      reportMutation.mutate(matched);
    }
  };

  const openSnapshot = (snap: EventStateSnapshot) => {
    if (snap.report) {
      setReport(snap.report);
      setExpandedScenarioId(snap.report.diagnosis.scenario_id ?? snap.report.active_scenarios[0]?.id ?? null);
      setSubMode("single");
    }
  };

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap gap-2">
          <button
            type="button"
            onClick={() => setSubMode("single")}
            className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium ${
              subMode === "single"
                ? "bg-teal-500/20 text-teal-200 ring-1 ring-teal-400/50"
                : "bg-slate-900/60 text-slate-400 hover:text-slate-200"
            }`}
          >
            <Activity className="h-3.5 w-3.5" />
            單標的即時狀態報告
          </button>
          <button
            type="button"
            onClick={() => {
              setSubMode("scan");
              if (scanItems.length === 0 && !scanMutation.isPending) {
                scanMutation.mutate();
              }
            }}
            className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium ${
              subMode === "scan"
                ? "bg-teal-500/20 text-teal-200 ring-1 ring-teal-400/50"
                : "bg-slate-900/60 text-slate-400 hover:text-slate-200"
            }`}
          >
            <Compass className="h-3.5 w-3.5" />
            多標的今日狀態總覽
          </button>
          <button
            type="button"
            onClick={() => setSubMode("snapshots")}
            className={`inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium ${
              subMode === "snapshots"
                ? "bg-teal-500/20 text-teal-200 ring-1 ring-teal-400/50"
                : "bg-slate-900/60 text-slate-400 hover:text-slate-200"
            }`}
          >
            <FileClock className="h-3.5 w-3.5" />
            報告快照保存庫 ({snapshots.length})
          </button>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          {subMode === "single" && (
            <>
              <Button
                size="sm"
                icon={RefreshCw}
                loading={reportMutation.isPending}
                disabled={!selectedSource}
                onClick={() => reportMutation.mutate(undefined)}
              >
                重新產生報告
              </Button>
              {report && (
                <Button
                  size="sm"
                  variant="secondary"
                  icon={BookmarkPlus}
                  loading={saveSnapshotMutation.isPending}
                  onClick={() => saveSnapshotMutation.mutate()}
                >
                  保存狀態報告
                </Button>
              )}
            </>
          )}
          {subMode === "scan" && (
            <Button
              size="sm"
              icon={RefreshCw}
              loading={scanMutation.isPending}
              onClick={() => scanMutation.mutate()}
            >
              重新掃描全部日線標的
            </Button>
          )}
        </div>
      </div>

      {notice && (
        <div className="flex items-center justify-between rounded-lg border border-teal-500/40 bg-teal-500/10 px-3 py-2 text-xs text-teal-200">
          <span>{notice}</span>
          <button type="button" className="text-teal-300 hover:underline" onClick={() => setNotice(null)}>
            關閉
          </button>
        </div>
      )}

      {subMode === "single" && (
        <>
          <Card>
            <div className="grid grid-cols-1 gap-3 sm:grid-cols-2 lg:grid-cols-4">
              <div>
                <label className={labelClass}>觀察基準日（留空＝最新一根 K 線）</label>
                <input
                  type="date"
                  className={inputClass}
                  value={asOfDate}
                  onChange={(e) => setAsOfDate(e.target.value)}
                />
              </div>
              <div>
                <label className={labelClass}>最小事件幅度門檻 (%)</label>
                <input
                  type="number"
                  min={1}
                  max={50}
                  step={0.5}
                  className={inputClass}
                  value={minMovePct}
                  onChange={(e) => setMinMovePct(Math.max(1, Number(e.target.value) || 3))}
                />
              </div>
              <div>
                <label className={labelClass}>延伸推演視窗（接下來幾根）</label>
                <input
                  type="number"
                  min={3}
                  max={120}
                  className={inputClass}
                  value={nextStepBars}
                  onChange={(e) => setNextStepBars(Math.max(3, Number(e.target.value) || 15))}
                />
              </div>
              <div>
                <label className={labelClass}>延伸推演漲跌門檻 (%)</label>
                <input
                  type="number"
                  min={1}
                  max={60}
                  step={1}
                  className={inputClass}
                  value={nextStepPct}
                  onChange={(e) => setNextStepPct(Math.max(1, Number(e.target.value) || 10))}
                />
              </div>
            </div>
          </Card>

          {reportMutation.isError && (
            <div className="rounded-lg border border-rose-500/40 bg-rose-500/10 px-4 py-3 text-sm text-rose-200">
              {(reportMutation.error as Error).message}
            </div>
          )}

          {report && (
            <>
              {/* 主診斷報告卡 */}
              <Card className="border-teal-500/30">
                <div className="flex flex-wrap items-start justify-between gap-3">
                  <div className="space-y-1.5">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="rounded-full bg-teal-500/20 px-2.5 py-0.5 text-xs font-semibold text-teal-200">
                        {report.diagnosis.regime_tag}
                      </span>
                      <span className="text-xs text-slate-400">
                        基準日 {fmtDate(report.as_of_time_ms)} ・ 收盤{" "}
                        <span className="font-mono text-slate-100">{report.as_of_close.toFixed(2)}</span> ・{" "}
                        {report.consecutive_bars > 0
                          ? `連漲 ${report.consecutive_bars} 根 (${fmtPct(report.consecutive_move_pct)})`
                          : report.consecutive_bars < 0
                            ? `連跌 ${Math.abs(report.consecutive_bars)} 根 (${fmtPct(report.consecutive_move_pct)})`
                            : "平盤"}
                      </span>
                    </div>
                    <h2 className="text-base font-bold text-slate-100">{report.diagnosis.headline}</h2>
                    <p className="text-sm leading-relaxed text-slate-300">{report.diagnosis.detail}</p>
                  </div>

                  {report.diagnosis.has_match && (
                    <div className="grid grid-cols-3 gap-2 rounded-xl border border-white/10 bg-slate-950/70 p-3 text-center">
                      <div>
                        <div className="text-[11px] text-slate-400">歷史樣本</div>
                        <div className="font-mono text-base font-bold text-slate-100">
                          {report.diagnosis.sample_count}
                        </div>
                      </div>
                      <div>
                        <div className="text-[11px] text-emerald-400">
                          先漲 +{report.outcome.up_threshold_pct}%
                        </div>
                        <div className="font-mono text-base font-bold text-emerald-300">
                          {fmtProb(report.diagnosis.up_probability)}
                        </div>
                      </div>
                      <div>
                        <div className="text-[11px] text-rose-400">
                          先跌 -{report.outcome.down_threshold_pct}%
                        </div>
                        <div className="font-mono text-base font-bold text-rose-300">
                          {fmtProb(report.diagnosis.down_probability)}
                        </div>
                      </div>
                    </div>
                  )}
                </div>

                {/* 多視窗真實狀態列 */}
                <div className="mt-4 grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-4">
                  {report.metrics.map((m) => (
                    <div key={m.window_bars} className="rounded-xl border border-white/10 bg-slate-950/60 p-3">
                      <div className="flex items-center justify-between text-xs">
                        <span className="font-semibold text-slate-200">近 {m.window_bars} 根狀態</span>
                        <span className="font-mono text-[11px] text-slate-400">
                          區間分位 {m.range_position_pct.toFixed(0)}%
                        </span>
                      </div>
                      <div className="mt-2 space-y-1 text-xs">
                        <div className="flex justify-between">
                          <span className="text-slate-400">區間漲跌</span>
                          <span
                            className={`font-mono font-semibold ${
                              m.window_return_pct >= 0 ? "text-emerald-300" : "text-rose-300"
                            }`}
                          >
                            {fmtPct(m.window_return_pct)}
                          </span>
                        </div>
                        <div className="flex justify-between">
                          <span className="text-slate-400">自高點回撤</span>
                          <span className="font-mono text-rose-300">
                            {fmtPct(m.drawdown_from_high_pct, false)} ({m.bars_since_high}根前)
                          </span>
                        </div>
                        <div className="flex justify-between">
                          <span className="text-slate-400">自低點反彈</span>
                          <span className="font-mono text-emerald-300">
                            {fmtPct(m.rebound_from_low_pct)} ({m.bars_since_low}根前)
                          </span>
                        </div>
                      </div>
                    </div>
                  ))}
                </div>
              </Card>

              {/* 歷史相似狀態比對清單 */}
              <Card>
                <CardHeader>
                  <div>
                    <CardTitle className="text-sm">
                      當前觸發之歷史相似情境對照 ({report.active_scenarios.length} 組)
                    </CardTitle>
                    <CardDescription>
                      以下全由當下真實價格狀態自動轉為歷史比對條件（嚴格排除當下尚未走完的 K 線）；點開可看延伸推演與歷史相似日期。
                    </CardDescription>
                  </div>
                </CardHeader>

                {report.active_scenarios.length === 0 ? (
                  <div className="py-8 text-center text-sm text-slate-400">
                    目前價格波動未達最小事件門檻 ({minMovePct}%)，尚無對應歷史事件。
                  </div>
                ) : (
                  <div className="space-y-3">
                    {report.active_scenarios.map((sc: ActiveStateScenario) => {
                      const isOpen = expandedScenarioId === sc.id;
                      return (
                        <div
                          key={sc.id}
                          className={`rounded-xl border transition ${
                            sc.is_primary
                              ? "border-teal-400/40 bg-teal-500/[0.04]"
                              : "border-white/10 bg-slate-950/50"
                          }`}
                        >
                          <div
                            onClick={() => setExpandedScenarioId(isOpen ? null : sc.id)}
                            className="flex cursor-pointer flex-wrap items-center justify-between gap-3 p-3.5"
                          >
                            <div className="flex items-center gap-2">
                              {isOpen ? (
                                <ChevronDown className="h-4 w-4 text-slate-400" />
                              ) : (
                                <ChevronRight className="h-4 w-4 text-slate-400" />
                              )}
                              <div>
                                <div className="flex flex-wrap items-center gap-2 text-sm font-semibold text-slate-100">
                                  <span>{sc.title}</span>
                                  {sc.is_primary && (
                                    <span className="rounded bg-teal-500/20 px-1.5 py-0.5 text-[10px] text-teal-200">
                                      主診斷
                                    </span>
                                  )}
                                </div>
                                <div className="mt-0.5 text-xs text-slate-400">
                                  歷史相似樣本 {sc.summary.sample_count} 次 ・ 跌情境中位見底{" "}
                                  {sc.summary.down.trough_bars.count ? `${sc.summary.down.trough_bars.median} 根` : "-"} ・
                                  收復現價率 {fmtProb(sc.summary.down.recovered_trigger_rate)}
                                </div>
                              </div>
                            </div>

                            <div className="flex items-center gap-4 text-xs font-mono">
                              <span className="text-emerald-300">漲 {fmtProb(sc.summary.up.probability)}</span>
                              <span className="text-rose-300">跌 {fmtProb(sc.summary.down.probability)}</span>
                              <button
                                type="button"
                                className="inline-flex items-center gap-1 rounded-md border border-white/15 bg-slate-800/80 px-2 py-1 text-[11px] font-sans text-slate-200 hover:bg-slate-700"
                                onClick={(e) => {
                                  e.stopPropagation();
                                  onDrillIntoCustom(sc.trigger);
                                }}
                              >
                                深入鑽探
                                <ArrowRight className="h-3 w-3" />
                              </button>
                            </div>
                          </div>

                          {isOpen && (
                            <div className="space-y-3 border-t border-white/10 p-4">
                              <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
                                <div className="rounded-lg border border-emerald-500/25 bg-emerald-500/[0.05] p-3 text-xs">
                                  <div className="font-semibold text-emerald-300">
                                    漲情境：{fmtProb(sc.summary.up.probability)} ({sc.summary.up.count}/
                                    {sc.summary.sample_count})
                                  </div>
                                  <div className="mt-1.5 space-y-1 text-slate-300">
                                    <div>
                                      波段漲幅中位：{fmtPct(sc.summary.up.peak_gain_pct.median)}（平均{" "}
                                      {fmtPct(sc.summary.up.peak_gain_pct.mean)}）
                                    </div>
                                    <div>
                                      達標速度中位：{sc.summary.up.hit_bars.median} 根 ・ 見頂中位：
                                      {sc.summary.up.peak_bars.median} 根
                                    </div>
                                  </div>
                                </div>
                                <div className="rounded-lg border border-rose-500/25 bg-rose-500/[0.05] p-3 text-xs">
                                  <div className="font-semibold text-rose-300">
                                    跌情境：{fmtProb(sc.summary.down.probability)} ({sc.summary.down.count}/
                                    {sc.summary.sample_count})
                                  </div>
                                  <div className="mt-1.5 space-y-1 text-slate-300">
                                    <div>
                                      最大續跌中位：{fmtPct(sc.summary.down.max_drop_pct.median, false)} ・ 見底中位：
                                      {sc.summary.down.trough_bars.median} 根
                                    </div>
                                    <div>
                                      收復現價：{fmtProb(sc.summary.down.recovered_trigger_rate)}（中位{" "}
                                      {sc.summary.down.recover_trigger_bars.median} 根） ・ 收復前高：
                                      {fmtProb(sc.summary.down.recovered_window_high_rate)}
                                    </div>
                                  </div>
                                </div>
                              </div>

                              {sc.branches.length > 0 && (
                                <div className="grid grid-cols-1 gap-2 md:grid-cols-2">
                                  {sc.branches.map((br, idx) => (
                                    <div
                                      key={idx}
                                      className="rounded-lg border border-white/10 bg-slate-900/70 p-2.5 text-xs"
                                    >
                                      <div className="font-semibold text-slate-200">
                                        延伸假設：{br.rule.label || `${br.rule.window_bars}根 ${br.rule.direction} ${br.rule.threshold_pct}%`}
                                      </div>
                                      <div className="mt-1 text-slate-400">
                                        發生率 {fmtProb(br.summary.match_rate)} ({br.summary.sample_count} 次) → 後續漲{" "}
                                        <span className="text-emerald-300">{fmtProb(br.summary.up.probability)}</span> / 跌{" "}
                                        <span className="text-rose-300">{fmtProb(br.summary.down.probability)}</span>
                                      </div>
                                    </div>
                                  ))}
                                </div>
                              )}

                              {sc.recent_events.length > 0 && (
                                <div className="overflow-x-auto">
                                  <div className="mb-1 text-[11px] text-slate-400">
                                    最近歷史相似事件（顯示最新 {sc.recent_events.length} / 共 {sc.total_events} 筆）
                                  </div>
                                  <table className="w-full text-left text-[11px]">
                                    <thead>
                                      <tr className="border-b border-white/10 text-slate-400">
                                        <th className="py-1 pr-2">觸發日期</th>
                                        <th className="py-1 pr-2">觸發價</th>
                                        <th className="py-1 pr-2">觸發幅度</th>
                                        <th className="py-1 pr-2">後續結果</th>
                                        <th className="py-1 pr-2">極值幅度 / 根數</th>
                                        <th className="py-1">收復現價</th>
                                      </tr>
                                    </thead>
                                    <tbody>
                                      {[...sc.recent_events].reverse().map((ev) => (
                                        <tr key={ev.event_id} className="border-b border-white/5">
                                          <td className="py-1 pr-2 font-mono text-slate-200">{fmtDate(ev.anchor_time_ms)}</td>
                                          <td className="py-1 pr-2 font-mono text-slate-300">{ev.anchor_price.toFixed(2)}</td>
                                          <td className="py-1 pr-2 font-mono text-slate-300">{fmtPct(ev.trigger_move_pct)}</td>
                                          <td className="py-1 pr-2">
                                            <span
                                              className={
                                                ev.scenario === "up"
                                                  ? "text-emerald-300"
                                                  : ev.scenario === "down"
                                                    ? "text-rose-300"
                                                    : "text-slate-400"
                                              }
                                            >
                                              {ev.scenario === "up" ? "漲情境" : ev.scenario === "down" ? "跌情境" : "未定"}
                                            </span>
                                          </td>
                                          <td className="py-1 pr-2 font-mono text-slate-300">
                                            {fmtPct(ev.extreme_move_pct)} / {ev.extreme_bars} 根
                                          </td>
                                          <td className="py-1 font-mono text-slate-400">
                                            {ev.scenario === "down"
                                              ? ev.recovered_trigger
                                                ? `${ev.recover_trigger_bars} 根`
                                                : "未收復"
                                              : "-"}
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
                    })}
                  </div>
                )}
              </Card>
            </>
          )}
        </>
      )}

      {subMode === "scan" && (
        <Card>
          <CardHeader>
            <div>
              <CardTitle className="text-sm">多標的今日市場狀態總覽</CardTitle>
              <CardDescription>
                自動掃描日線標的最新一根 K 線狀態與歷史相似機率，點選任一列立即展開完整診斷報告。
              </CardDescription>
            </div>
          </CardHeader>
          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs">
              <thead>
                <tr className="border-b border-white/10 text-slate-400">
                  <th className="py-2 pr-2">標的</th>
                  <th className="py-2 pr-2">最新日 / 收盤</th>
                  <th className="py-2 pr-2">狀態標籤</th>
                  <th className="py-2 pr-2">主診斷事件</th>
                  <th className="py-2 pr-2">歷史樣本</th>
                  <th className="py-2 pr-2">漲機率</th>
                  <th className="py-2 pr-2">跌機率</th>
                  <th className="py-2 text-right">操作</th>
                </tr>
              </thead>
              <tbody>
                {scanMutation.isPending ? (
                  <tr>
                    <td colSpan={8} className="py-8 text-center text-slate-400">
                      正在掃描各標的最新市場狀態...
                    </td>
                  </tr>
                ) : scanItems.length === 0 ? (
                  <tr>
                    <td colSpan={8} className="py-8 text-center text-slate-400">
                      尚無掃描結果。
                    </td>
                  </tr>
                ) : (
                  scanItems.map((item, idx) => (
                    <tr key={`${item.instrument_id}-${idx}`} className="border-b border-white/5 hover:bg-white/[0.03]">
                      <td className="py-2 pr-2 font-semibold text-slate-100">{item.symbol_label}</td>
                      <td className="py-2 pr-2 font-mono text-slate-300">
                        {item.error ? "-" : `${fmtDate(item.as_of_time_ms)} / ${item.as_of_close.toFixed(2)}`}
                      </td>
                      <td className="py-2 pr-2">
                        <span className="rounded bg-slate-800 px-2 py-0.5 text-[11px] text-teal-200">
                          {item.error ? "資料不足" : item.diagnosis.regime_tag}
                        </span>
                      </td>
                      <td className="max-w-xs truncate py-2 pr-2 text-slate-300">
                        {item.error || item.diagnosis.headline}
                      </td>
                      <td className="py-2 pr-2 font-mono text-slate-300">
                        {item.diagnosis?.has_match ? item.diagnosis.sample_count : "-"}
                      </td>
                      <td className="py-2 pr-2 font-mono text-emerald-300">
                        {item.diagnosis?.has_match ? fmtProb(item.diagnosis.up_probability) : "-"}
                      </td>
                      <td className="py-2 pr-2 font-mono text-rose-300">
                        {item.diagnosis?.has_match ? fmtProb(item.diagnosis.down_probability) : "-"}
                      </td>
                      <td className="py-2 text-right">
                        {!item.error && (
                          <button
                            type="button"
                            className="rounded-md border border-teal-400/40 bg-teal-500/10 px-2 py-1 text-[11px] text-teal-200 hover:bg-teal-500/20"
                            onClick={() => openFromScan(item)}
                          >
                            看完整報告
                          </button>
                        )}
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </Card>
      )}

      {subMode === "snapshots" && (
        <Card>
          <CardHeader>
            <div>
              <CardTitle className="text-sm">已保存的市場狀態報告快照 ({snapshots.length})</CardTitle>
              <CardDescription>隨時回看當時保存的市場狀態判斷與歷史比對機率，驗證事後走勢。</CardDescription>
            </div>
          </CardHeader>
          {snapshots.length === 0 ? (
            <div className="py-10 text-center text-sm text-slate-400">
              尚未保存任何狀態報告快照，請在單標的報告頁點擊「保存狀態報告」。
            </div>
          ) : (
            <div className="space-y-2.5">
              {snapshots.map((snap) => (
                <div
                  key={snap.id}
                  className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-white/10 bg-slate-950/60 p-3.5"
                >
                  <div>
                    <div className="text-sm font-semibold text-slate-100">{snap.name}</div>
                    <div className="mt-0.5 text-xs text-slate-400">
                      基準日 {fmtDate(snap.as_of_time_ms)} ・ 收盤 {snap.as_of_close.toFixed(2)} ・ 保存於{" "}
                      {new Date(snap.created_at).toLocaleString()}
                    </div>
                    <div className="mt-1 text-xs text-slate-300">{snap.diagnosis}</div>
                  </div>
                  <div className="flex items-center gap-2">
                    <Button size="sm" variant="secondary" onClick={() => openSnapshot(snap)}>
                      檢視報告
                    </Button>
                    <button
                      type="button"
                      className="text-slate-500 hover:text-rose-400"
                      onClick={() => deleteSnapshotMutation.mutate(snap.id)}
                    >
                      <Trash2 className="h-4 w-4" />
                    </button>
                  </div>
                </div>
              ))}
            </div>
          )}
        </Card>
      )}
    </div>
  );
}
