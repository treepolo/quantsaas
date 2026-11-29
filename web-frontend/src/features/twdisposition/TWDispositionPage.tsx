import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Download, FileUp, Play, ShieldAlert } from "lucide-react";
import {
  CartesianGrid,
  Line,
  LineChart,
  ResponsiveContainer,
  Tooltip,
  XAxis,
  YAxis
} from "recharts";
import {
  twDispositionApi,
  type TWDispositionBacktestResponse,
  type TWDispositionFilter,
  type TWDispositionGroupStats,
  type TWDispositionStrategy
} from "../../shared/services/twDisposition";
import { Button } from "../../shared/ui/Button";
import { Card, CardHeader, CardTitle } from "../../shared/ui/Card";

const inputClass =
  "min-h-9 w-full rounded-lg border border-white/10 bg-slate-950/75 px-3 text-sm text-slate-100 outline-none focus:border-teal-400/60";
const labelClass = "mb-1 block text-xs font-medium text-slate-400";

function fmtPct(v: number, signed = true) {
  if (!Number.isFinite(v)) return "-";
  return `${signed && v > 0 ? "+" : ""}${v.toFixed(2)}%`;
}

function defaultSyncRange() {
  const end = new Date();
  const start = new Date();
  start.setMonth(start.getMonth() - 6);
  return {
    start: start.toISOString().slice(0, 10),
    end: end.toISOString().slice(0, 10)
  };
}

function GroupStatsTable({ title, rows }: { title: string; rows: TWDispositionGroupStats[] }) {
  if (!rows || rows.length === 0) return null;
  return (
    <Card>
      <CardHeader className="mb-2">
        <CardTitle className="text-sm">{title}</CardTitle>
      </CardHeader>
      <div className="overflow-x-auto">
        <table className="w-full min-w-[440px] text-left text-xs">
          <thead className="border-b border-white/10 text-slate-400">
            <tr>
              <th className="py-1.5 pr-2">分組</th>
              <th className="py-1.5 pr-2">筆數</th>
              <th className="py-1.5 pr-2">勝率</th>
              <th className="py-1.5 pr-2">平均報酬</th>
              <th className="py-1.5 pr-2">中位報酬</th>
              <th className="py-1.5">P25 ～ P75</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-white/[0.05]">
            {rows.map((r) => (
              <tr key={r.group_key}>
                <td className="py-1.5 pr-2 font-medium text-slate-200">{r.group_label}</td>
                <td className="py-1.5 pr-2 font-mono">{r.trade_count}</td>
                <td className="py-1.5 pr-2 font-mono text-teal-300">{(r.win_rate * 100).toFixed(1)}%</td>
                <td
                  className={`py-1.5 pr-2 font-mono ${
                    r.mean_return_pct >= 0 ? "text-emerald-300" : "text-rose-300"
                  }`}
                >
                  {fmtPct(r.mean_return_pct)}
                </td>
                <td
                  className={`py-1.5 pr-2 font-mono ${
                    r.median_return_pct >= 0 ? "text-emerald-300" : "text-rose-300"
                  }`}
                >
                  {fmtPct(r.median_return_pct)}
                </td>
                <td className="py-1.5 font-mono text-slate-400">
                  {fmtPct(r.p25_return_pct)} ～ {fmtPct(r.p75_return_pct)}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
    </Card>
  );
}

export function TWDispositionPage() {
  const qc = useQueryClient();
  const initialRange = defaultSyncRange();

  const eventsQuery = useQuery({
    queryKey: ["tw-disposition-events"],
    queryFn: () => twDispositionApi.listEvents({ limit: 100 })
  });

  const [syncStart, setSyncStart] = useState(initialRange.start);
  const [syncEnd, setSyncEnd] = useState(initialRange.end);
  const [commonOnly, setCommonOnly] = useState(true);
  const [syncMessage, setSyncMessage] = useState<string>("");

  const [showCSV, setShowCSV] = useState(false);
  const [csvMarket, setCsvMarket] = useState<"TWSE" | "TPEx">("TWSE");
  const [csvText, setCsvText] = useState("");

  const [filter, setFilter] = useState<TWDispositionFilter>({
    market: "all",
    regime: "all",
    match_interval_minutes: 0,
    min_days: 0,
    max_days: 0,
    count_tag: "all",
    day_trade_filter: "all",
    start_date_from: "",
    start_date_to: ""
  });

  const [strategy, setStrategy] = useState<TWDispositionStrategy>({
    side: "long",
    entry_rule: "start_open",
    entry_offset: 1,
    exit_rule: "release_close",
    exit_offset: 1,
    stop_loss_pct: 0,
    fee_rate: 0.001425,
    tax_rate: 0.003
  });

  const [autoFetchKLines, setAutoFetchKLines] = useState(true);
  const [maxFetchSymbols, setMaxFetchSymbols] = useState(25);
  const [btResult, setBtResult] = useState<TWDispositionBacktestResponse | null>(null);

  const syncMutation = useMutation({
    mutationFn: () =>
      twDispositionApi.syncOfficial({
        start_date: syncStart,
        end_date: syncEnd,
        markets: ["TWSE", "TPEx"],
        common_stocks_only: commonOnly
      }),
    onSuccess: (res) => {
      const warn = res.warnings?.length ? `（提示：${res.warnings.join("；")}）` : "";
      setSyncMessage(`同步完成：抓取 ${res.fetched} 筆、寫入更新 ${res.upserted} 筆${warn}`);
      qc.invalidateQueries({ queryKey: ["tw-disposition-events"] });
    }
  });

  const csvMutation = useMutation({
    mutationFn: () =>
      twDispositionApi.importCSV({
        market: csvMarket,
        csv_content: csvText,
        common_stocks_only: commonOnly
      }),
    onSuccess: (res) => {
      setSyncMessage(`CSV 匯入完成：解析 ${res.fetched} 筆、寫入 ${res.upserted} 筆`);
      setCsvText("");
      setShowCSV(false);
      qc.invalidateQueries({ queryKey: ["tw-disposition-events"] });
    }
  });

  const backtestMutation = useMutation({
    mutationFn: () =>
      twDispositionApi.backtest({
        filter,
        strategy,
        auto_fetch_klines: autoFetchKLines,
        max_fetch_symbols: maxFetchSymbols
      }),
    onSuccess: (data) => setBtResult(data)
  });

  const overview = eventsQuery.data;

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h1 className="flex items-center gap-2 text-lg font-bold text-slate-100">
            <ShieldAlert className="h-5 w-5 text-amber-400" />
            台股處置股極簡策略研究
          </h1>
          <p className="text-xs text-slate-400">
            同步 TWSE / TPEx 官方處置公告（自動區分 2026/08 新舊制與 2/5/20 分盤），按需補抓 Yahoo 個股日 K 並測試極簡進出關策略。
          </p>
        </div>
        <Button icon={Play} loading={backtestMutation.isPending} onClick={() => backtestMutation.mutate()}>
          執行處置股回測
        </Button>
      </div>

      {/* 資料同步列 */}
      <Card>
        <div className="flex flex-wrap items-end gap-3">
          <div className="min-w-[130px]">
            <label className={labelClass}>同步起始日</label>
            <input type="date" className={inputClass} value={syncStart} onChange={(e) => setSyncStart(e.target.value)} />
          </div>
          <div className="min-w-[130px]">
            <label className={labelClass}>同步結束日</label>
            <input type="date" className={inputClass} value={syncEnd} onChange={(e) => setSyncEnd(e.target.value)} />
          </div>
          <label className="flex min-h-9 cursor-pointer items-center gap-2 text-xs text-slate-300">
            <input
              type="checkbox"
              checked={commonOnly}
              onChange={(e) => setCommonOnly(e.target.checked)}
              className="accent-teal-400"
            />
            只保留 4 碼一般個股（排除權證／ETF）
          </label>
          <Button variant="secondary" icon={Download} loading={syncMutation.isPending} onClick={() => syncMutation.mutate()}>
            從 TWSE / TPEx 同步
          </Button>
          <Button variant="ghost" icon={FileUp} onClick={() => setShowCSV((v) => !v)}>
            官方 CSV 備援匯入
          </Button>
          <div className="ml-auto text-xs text-slate-400">
            已存 <strong className="text-slate-100">{overview?.total_count ?? 0}</strong> 筆（上市{" "}
            {overview?.twse_count ?? 0} / 上櫃 {overview?.tpex_count ?? 0} ・ 舊制 {overview?.legacy_count ?? 0} / 新制{" "}
            {overview?.new_2026_count ?? 0}）
          </div>
        </div>

        {syncMessage && (
          <div className="mt-2 rounded-lg border border-teal-500/30 bg-teal-500/10 px-3 py-1.5 text-xs text-teal-200">
            {syncMessage}
          </div>
        )}
        {(syncMutation.error || csvMutation.error) && (
          <div className="mt-2 rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-1.5 text-xs text-rose-200">
            {String(
              (syncMutation.error ?? csvMutation.error) instanceof Error
                ? (syncMutation.error ?? csvMutation.error)?.message
                : syncMutation.error ?? csvMutation.error
            )}
          </div>
        )}

        {showCSV && (
          <div className="mt-3 space-y-2 border-t border-white/[0.06] pt-3">
            <div className="flex flex-wrap items-center gap-2">
              <select
                className="h-9 rounded-lg border border-white/10 bg-slate-950 px-3 text-xs text-slate-100"
                value={csvMarket}
                onChange={(e) => setCsvMarket(e.target.value as "TWSE" | "TPEx")}
              >
                <option value="TWSE">上市 (TWSE 證交所 CSV)</option>
                <option value="TPEx">上櫃 (TPEx 櫃買中心 CSV)</option>
              </select>
              <Button size="sm" loading={csvMutation.isPending} onClick={() => csvMutation.mutate()}>
                解析並匯入 CSV
              </Button>
            </div>
            <textarea
              rows={4}
              className="w-full rounded-lg border border-white/10 bg-slate-950/80 p-2 font-mono text-xs text-slate-200 outline-none focus:border-teal-400/60"
              placeholder="直接貼上證交所／櫃買中心處置有價證券頁面「另存 CSV」的文字內容..."
              value={csvText}
              onChange={(e) => setCsvText(e.target.value)}
            />
          </div>
        )}
      </Card>

      {/* 處置條件篩選 + 極簡策略規則 */}
      <Card>
        <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
          <div>
            <label className={labelClass}>市場別</label>
            <select
              className={inputClass}
              value={filter.market}
              onChange={(e) => setFilter((f) => ({ ...f, market: e.target.value }))}
            >
              <option value="all">全部（上市＋上櫃）</option>
              <option value="TWSE">上市 (TWSE)</option>
              <option value="TPEx">上櫃 (TPEx)</option>
            </select>
          </div>
          <div>
            <label className={labelClass}>制度時期</label>
            <select
              className={inputClass}
              value={filter.regime}
              onChange={(e) => setFilter((f) => ({ ...f, regime: e.target.value }))}
            >
              <option value="all">全部時期</option>
              <option value="new_202608">2026/08 新制</option>
              <option value="legacy_pre_202608">舊制 (2026/08/10 前)</option>
            </select>
          </div>
          <div>
            <label className={labelClass}>分盤分鐘數</label>
            <select
              className={inputClass}
              value={filter.match_interval_minutes}
              onChange={(e) => setFilter((f) => ({ ...f, match_interval_minutes: Number(e.target.value) }))}
            >
              <option value={0}>不限分盤</option>
              <option value={2}>2 分盤（新制）</option>
              <option value={5}>5 分盤</option>
              <option value={20}>20 分盤</option>
            </select>
          </div>
          <div>
            <label className={labelClass}>處置次數</label>
            <select
              className={inputClass}
              value={filter.count_tag}
              onChange={(e) => setFilter((f) => ({ ...f, count_tag: e.target.value }))}
            >
              <option value="all">全部</option>
              <option value="first">初次處置</option>
              <option value="repeat">再次／多次處置</option>
            </select>
          </div>
          <div>
            <label className={labelClass}>是否涉當沖過高</label>
            <select
              className={inputClass}
              value={filter.day_trade_filter}
              onChange={(e) => setFilter((f) => ({ ...f, day_trade_filter: e.target.value }))}
            >
              <option value="all">不限</option>
              <option value="yes">僅當沖觸發</option>
              <option value="no">非當沖觸發</option>
            </select>
          </div>
          <div>
            <label className={labelClass}>處置起日區間（可空）</label>
            <div className="grid grid-cols-2 gap-1">
              <input
                type="date"
                className={inputClass}
                value={filter.start_date_from}
                onChange={(e) => setFilter((f) => ({ ...f, start_date_from: e.target.value }))}
              />
              <input
                type="date"
                className={inputClass}
                value={filter.start_date_to}
                onChange={(e) => setFilter((f) => ({ ...f, start_date_to: e.target.value }))}
              />
            </div>
          </div>
        </div>

        {/* 極簡進出關策略 */}
        <div className="mt-3 grid grid-cols-2 gap-3 border-t border-white/[0.06] pt-3 sm:grid-cols-3 lg:grid-cols-6">
          <div>
            <label className={labelClass}>交易方向</label>
            <select
              className={inputClass}
              value={strategy.side}
              onChange={(e) => setStrategy((s) => ({ ...s, side: e.target.value as "long" | "short" }))}
            >
              <option value="long">做多</option>
              <option value="short">做空</option>
            </select>
          </div>
          <div>
            <label className={labelClass}>進場時點（嚴格於處置起日後）</label>
            <select
              className={inputClass}
              value={strategy.entry_rule}
              onChange={(e) =>
                setStrategy((s) => ({ ...s, entry_rule: e.target.value as TWDispositionStrategy["entry_rule"] }))
              }
            >
              <option value="start_open">進關首日開盤</option>
              <option value="start_close">進關首日收盤</option>
              <option value="day_n_close">處置第 N 日收盤</option>
              <option value="before_end_n_close">出關前 N 日收盤</option>
            </select>
          </div>
          {(strategy.entry_rule === "day_n_close" || strategy.entry_rule === "before_end_n_close") && (
            <div>
              <label className={labelClass}>進場 N（交易日）</label>
              <input
                type="number"
                min={1}
                className={inputClass}
                value={strategy.entry_offset}
                onChange={(e) => setStrategy((s) => ({ ...s, entry_offset: Math.max(1, Number(e.target.value)) }))}
              />
            </div>
          )}
          <div>
            <label className={labelClass}>出場時點</label>
            <select
              className={inputClass}
              value={strategy.exit_rule}
              onChange={(e) =>
                setStrategy((s) => ({ ...s, exit_rule: e.target.value as TWDispositionStrategy["exit_rule"] }))
              }
            >
              <option value="end_close">處置末日收盤</option>
              <option value="release_open">出關首日開盤</option>
              <option value="release_close">出關首日收盤</option>
              <option value="after_release_n_close">出關後第 N 日收盤</option>
            </select>
          </div>
          {strategy.exit_rule === "after_release_n_close" && (
            <div>
              <label className={labelClass}>出場 N（交易日）</label>
              <input
                type="number"
                min={1}
                className={inputClass}
                value={strategy.exit_offset}
                onChange={(e) => setStrategy((s) => ({ ...s, exit_offset: Math.max(1, Number(e.target.value)) }))}
              />
            </div>
          )}
          <div>
            <label className={labelClass}>固定停損 % (0=關閉)</label>
            <input
              type="number"
              min={0}
              max={90}
              step={0.5}
              className={inputClass}
              value={strategy.stop_loss_pct}
              onChange={(e) => setStrategy((s) => ({ ...s, stop_loss_pct: Math.max(0, Number(e.target.value)) }))}
            />
          </div>
          <div className="flex flex-col justify-end gap-1">
            <label className="flex cursor-pointer items-center gap-2 text-xs text-slate-300">
              <input
                type="checkbox"
                checked={autoFetchKLines}
                onChange={(e) => setAutoFetchKLines(e.target.checked)}
                className="accent-teal-400"
              />
              按需補抓 Yahoo 個股日 K
            </label>
            {autoFetchKLines && (
              <div className="flex items-center gap-1.5 text-[11px] text-slate-400">
                <span>單次上限</span>
                <input
                  type="number"
                  min={1}
                  max={200}
                  className="h-6 w-14 rounded border border-white/10 bg-slate-950 px-1.5 text-xs text-slate-100"
                  value={maxFetchSymbols}
                  onChange={(e) => setMaxFetchSymbols(Math.max(1, Number(e.target.value)))}
                />
                <span>檔</span>
              </div>
            )}
          </div>
        </div>

        {backtestMutation.error && (
          <div className="mt-3 rounded-lg border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-200">
            {String(backtestMutation.error instanceof Error ? backtestMutation.error.message : backtestMutation.error)}
          </div>
        )}
      </Card>

      {/* 回測結果 */}
      {btResult && (
        <>
          {btResult.fetch_warnings && btResult.fetch_warnings.length > 0 && (
            <div className="rounded-lg border border-amber-500/30 bg-amber-500/10 px-3 py-2 text-xs text-amber-200">
              本次補抓 {btResult.fetched_stocks} 檔日 K；提示：{btResult.fetch_warnings.slice(0, 5).join("；")}
            </div>
          )}

          <div className="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-6">
            <Card className="p-3">
              <div className="text-xs text-slate-400">有效成交 / 符合事件</div>
              <div className="mt-1 text-lg font-bold text-slate-100">
                {btResult.result.summary.executed_trades} / {btResult.result.summary.matched_events}
              </div>
              <div className="text-[11px] text-slate-500">缺行情 {btResult.result.summary.missing_price_events} 筆</div>
            </Card>
            <Card className="p-3">
              <div className="text-xs text-slate-400">勝率</div>
              <div className="mt-1 text-lg font-bold text-teal-300">
                {(btResult.result.summary.win_rate * 100).toFixed(1)}%
              </div>
              <div className="text-[11px] text-slate-500">停損 {btResult.result.summary.stop_loss_count} 筆</div>
            </Card>
            <Card className="p-3">
              <div className="text-xs text-slate-400">平均 / 中位單筆報酬</div>
              <div
                className={`mt-1 text-lg font-bold ${
                  btResult.result.summary.mean_return_pct >= 0 ? "text-emerald-300" : "text-rose-300"
                }`}
              >
                {fmtPct(btResult.result.summary.mean_return_pct)}
              </div>
              <div className="text-[11px] text-slate-500">中位 {fmtPct(btResult.result.summary.median_return_pct)}</div>
            </Card>
            <Card className="p-3">
              <div className="text-xs text-slate-400">P25 ～ P75</div>
              <div className="mt-1 text-sm font-bold text-slate-200">
                {fmtPct(btResult.result.summary.p25_return_pct)} ～ {fmtPct(btResult.result.summary.p75_return_pct)}
              </div>
              <div className="text-[11px] text-slate-500">平均持有 {btResult.result.summary.avg_hold_bars} 天</div>
            </Card>
            <Card className="p-3">
              <div className="text-xs text-slate-400">單筆極值</div>
              <div className="mt-1 text-sm font-bold text-emerald-300">
                最高 {fmtPct(btResult.result.summary.best_return_pct)}
              </div>
              <div className="text-[11px] text-rose-300">最差 {fmtPct(btResult.result.summary.worst_return_pct)}</div>
            </Card>
            <Card className="p-3">
              <div className="text-xs text-slate-400">依序複利報酬 / 回撤</div>
              <div
                className={`mt-1 text-lg font-bold ${
                  btResult.result.summary.compound_return_pct >= 0 ? "text-emerald-300" : "text-rose-300"
                }`}
              >
                {fmtPct(btResult.result.summary.compound_return_pct)}
              </div>
              <div className="text-[11px] text-rose-300">回撤 {fmtPct(btResult.result.summary.max_drawdown_pct, false)}</div>
            </Card>
          </div>

          {/* 分組比較 */}
          <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
            <GroupStatsTable title="按制度時期對照（2026/08 新制 vs 舊制）" rows={btResult.result.by_regime} />
            <GroupStatsTable title="按分盤分鐘數對照（2 / 5 / 20 分盤）" rows={btResult.result.by_interval} />
            <GroupStatsTable title="按處置次數對照（初次 vs 再次）" rows={btResult.result.by_count_tag} />
            <GroupStatsTable title="按市場別對照（上市 vs 上櫃）" rows={btResult.result.by_market} />
          </div>

          {/* 累積報酬曲線 */}
          {btResult.result.curve.length > 0 && (
            <Card>
              <CardHeader className="mb-2">
                <CardTitle className="text-sm">處置事件累加報酬曲線 (%)</CardTitle>
              </CardHeader>
              <div className="h-56 w-full">
                <ResponsiveContainer width="100%" height="100%">
                  <LineChart data={btResult.result.curve}>
                    <CartesianGrid strokeDasharray="3 3" stroke="rgba(148,163,184,0.12)" />
                    <XAxis dataKey="date" tick={{ fill: "#94a3b8", fontSize: 11 }} minTickGap={30} />
                    <YAxis tick={{ fill: "#94a3b8", fontSize: 11 }} tickFormatter={(v) => `${v}%`} />
                    <Tooltip
                      contentStyle={{ backgroundColor: "#0f172a", border: "1px solid rgba(255,255,255,0.1)" }}
                      formatter={(v: number) => `${v}%`}
                    />
                    <Line
                      type="monotone"
                      dataKey="cumulative_sum_pct"
                      name="單筆累加報酬%"
                      stroke="#2dd4bf"
                      strokeWidth={2}
                      dot={false}
                    />
                  </LineChart>
                </ResponsiveContainer>
              </div>
            </Card>
          )}

          {/* 逐筆交易明細 */}
          <Card>
            <CardHeader className="mb-2">
              <CardTitle className="text-sm">逐筆處置事件明細</CardTitle>
            </CardHeader>
            <div className="overflow-x-auto">
              <table className="w-full min-w-[780px] text-left text-xs">
                <thead className="border-b border-white/10 text-slate-400">
                  <tr>
                    <th className="py-2 pr-2">代號 / 名稱</th>
                    <th className="py-2 pr-2">市場 / 分盤</th>
                    <th className="py-2 pr-2">處置起迄</th>
                    <th className="py-2 pr-2">進場</th>
                    <th className="py-2 pr-2">出場 / 原因</th>
                    <th className="py-2 pr-2">最大浮盈 / 浮虧</th>
                    <th className="py-2 text-right">淨報酬</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-white/[0.05]">
                  {btResult.result.trades
                    .slice()
                    .reverse()
                    .map((tr, idx) => (
                      <tr key={`${tr.event_id}-${idx}`} className="hover:bg-white/[0.02]">
                        <td className="py-2 pr-2 font-medium text-slate-200">
                          {tr.stock_code} {tr.stock_name}
                        </td>
                        <td className="py-2 pr-2 text-slate-400">
                          {tr.market} ・ {tr.match_interval_minutes ? `${tr.match_interval_minutes}分` : "-"} ・{" "}
                          {tr.count_tag === "repeat" ? "再次" : "初次"}
                        </td>
                        <td className="py-2 pr-2 font-mono text-slate-300">
                          {tr.start_date} ～ {tr.end_date} ({tr.disposition_days}日)
                        </td>
                        <td className="py-2 pr-2 font-mono">
                          {tr.entry_date} @ {tr.entry_price}
                        </td>
                        <td className="py-2 pr-2 font-mono">
                          {tr.exit_date} @ {tr.exit_price} <span className="text-slate-400">({tr.exit_reason})</span>
                        </td>
                        <td className="py-2 pr-2 font-mono">
                          <span className="text-emerald-300">{fmtPct(tr.max_favorable_pct)}</span> /{" "}
                          <span className="text-rose-300">{fmtPct(tr.max_adverse_pct, false)}</span>
                        </td>
                        <td
                          className={`py-2 text-right font-mono font-semibold ${
                            tr.return_pct >= 0 ? "text-emerald-300" : "text-rose-300"
                          }`}
                        >
                          {fmtPct(tr.return_pct)}
                        </td>
                      </tr>
                    ))}
                </tbody>
              </table>
            </div>
          </Card>
        </>
      )}
    </div>
  );
}
