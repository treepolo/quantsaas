import { useQuery } from "@tanstack/react-query";
import { useState, type ReactNode } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import { link, request } from "./model";
import "./structure.css";

export type StructureCoverage = {
  From: string;
  To: string;
  Stocks: number;
  Quotes: number;
  Rules: number;
  Tests: number;
  Directions: number;
  Pairs: number;
  Groups: number;
  Spans: number;
  Run: number;
  Periods: number;
  ArchiveID: string;
  Edition: string;
  Evidence: string;
  Origin: string;
};
type Finding = {
  Section: string;
  Title: string;
  Observation: string;
  Evidence: string;
};
type Group = {
  Round: string;
  Label: string;
  Parent: string;
  Notes: string;
  Coverage: StructureCoverage;
};
type Head = {
  ID: string;
  Batch: string;
  Name: string;
  Family: string;
  Signals: number;
  Entries: number;
  Conflicts: number;
  Trades: number;
  Years: number;
  Matched: number;
  Groups: number;
  Both: number;
  Tests: number;
  Mean: number;
  Time: number;
  Group: number;
  Up: number;
  Down: number;
};
type RecordRow = { candidate: number; summary: Head };
type Control = {
  N: number;
  Dates: number;
  Months: number;
  Stocks: number;
  Observed: number[];
  Expected: number[];
  NoControl: number;
  Day: number[];
  Month: number[];
  Stock: number[];
  Years: number[];
  Edges: number[][];
  Low: number[];
  High: number[];
  Blocks: number;
  Lost: number;
};
type TradeSummary = {
  Buys: number;
  Closed: number;
  Profit: number;
  Loss: number;
  Return: number;
  Days: number;
  NoFill: number;
  Deferred: number;
  Fees: number;
  Open: number;
  OpenMark: number;
  EndGap: number;
  Pending: number;
  Missing: number;
  Uncertain: number;
  Cancelled: number;
  Clean: number;
  CleanReturn: number;
  OffRally: number;
  OffLosses: number;
  Partial: number;
  OffReturn: number;
};
type Period = {
  Trades: TradeSummary;
  Observations: {
    Starts: number;
    Stops: number;
    Eligible: number;
    Unknown: number;
    Active: number;
    Resolved: number[];
    Full: number[];
  };
};
type Trade = {
  Symbol: string;
  Signal: string;
  In: string;
  End: string;
  Out: string;
  Net: number;
  Costs: number;
  Worst: number;
  Best: number;
  Missing: boolean;
  Uncertain: boolean;
};
type Hit = {
  Symbol: string;
  Start: string;
  Peak: string;
  Entry: string;
  Exit: string;
  Fraction: number;
  Rise: number;
  EntryDelta: number;
  ExitDelta: number;
};
type Profile = {
  Setting: string;
  Total: Period;
  Years: Period[];
  Trading: number;
  PositiveStocks: number;
  Catch: {
    Observed: number;
    Spans: number;
    Groups: number;
    GroupsSeen: number;
    GroupsTouched: number;
    Participated: number;
    Missed: number;
    Positive: number;
    NearEntry: number;
    NearExit: number;
    NearBoth: number;
    Median: number;
    Weighted: number;
    EqualGroups: number;
  };
  Best: Trade[] | null;
  Worst: Trade[] | null;
  Precise: Hit[] | null;
  Miss: Hit[] | null;
};
type Sheet = {
  head: Head;
  notes: Finding[];
  rule: {
    Idea: string;
    Prediction: string;
    Falsifier: string;
    Scope: string;
    Enter: string;
    Leave: string;
    Parent: string;
    Horizon: number;
    Params: Record<string, number>;
  };
  result: Profile;
  match: {
    Broad: Control;
    Joint: Control;
    Context: Control;
    UnknownRisk: number;
    UnknownBreakout: number;
    Full: number;
    TriggerDates: number;
    FirstTenN: number;
    EffectiveDays: number;
  };
  axes: {
    name: string;
    count: number;
    method: string;
    unit: string;
    parameter: string;
  }[];
};
type Pair = {
  B: string;
  Known: number;
  Both: number;
  ActiveA: number;
  ActiveB: number;
  Common: number;
  AOnly: number;
  BOnly: number;
  Enters: number;
  AtOdds: number;
  FlipAB: number;
  FlipBA: number;
};
type Point = {
  Value: number;
  Entries: number;
  Closed: number;
  Group: number;
  PnL: number;
  Matched: number;
  Up: number;
  Down: number;
};
type To = (change: Record<string, string | number | null>) => string;
const fmt = (x: number) => x.toLocaleString("zh-TW");
const percent = (x: number, n = 1) =>
  n ? ((100 * x) / n).toFixed(2) + "%" : "—";
const pp = (x: number, n = 1) =>
  n ? (x > 0 ? "+" : "") + ((100 * x) / n).toFixed(2) + " pp" : "—";
const field = (v: number, n: number) => (n ? pp(v) : "—");
function Grid({ labels, body }: { labels: string; body: ReactNode[][] }) {
  if (!body.length) return <p>沒有符合的紀錄</p>;
  return (
    <div className="stGrid" tabIndex={0}>
      <table>
        <thead>
          <tr>
            {labels.split(" ").map((x) => (
              <th key={x}>{x}</th>
            ))}
          </tr>
        </thead>
        <tbody>
          {body.map((line, i) => (
            <tr key={i}>
              {line.map((x, j) => (
                <td key={j}>{x}</td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
function Findings({ notes }: { notes: Finding[] }) {
  return (
    <>
      {notes.map((x, i) => (
        <article key={i}>
          <small>{x.Section}</small>
          <h3>{x.Title}</h3>
          <p>{x.Observation}</p>
          {x.Evidence && <small>{x.Evidence}</small>}
        </article>
      ))}
    </>
  );
}
const difference = (c: Control, i: number) =>
  pp(c.Observed[i] - c.Expected[i], c.N);
function Comparison({ data }: { data: Sheet }) {
  const x = data.match,
    c = x.Joint;
  const rows: [string, Control, number][] = [
    ["同日", x.Broad, 0],
    ["同日、波動與強度", c, x.UnknownRisk],
    ["再同突破狀態", x.Context, x.UnknownBreakout],
  ];
  return (
    <>
      <h3>觸發後 60 個交易日</h3>
      <p>
        先漲 20% 與先跌 10%
        分開計數。以次一可成交開盤為起點，固定完整觀察窗。對照股在同日可判定且沒有目標部位。
      </p>
      <Grid
        labels="配對方式 訊號 有對照日 先漲率 先漲差 先跌率 先跌差 無對手 缺分組"
        body={rows.map(([label, y, u]) => [
          label,
          fmt(y.N),
          fmt(y.Dates),
          percent(y.Observed[0], y.N),
          difference(y, 0),
          percent(y.Observed[1], y.N),
          difference(y, 1),
          fmt(y.NoControl),
          fmt(u),
        ])}
      />
      <p>
        共 {fmt(x.Full)} 個完整窗，分布在 {fmt(x.TriggerDates)}{" "}
        天。訊號最多的十天占 {percent(x.FirstTenN, x.Full)}，集中度相當於{" "}
        {x.EffectiveDays.toFixed(1)} 個等量日。
      </p>
      <details>
        <summary>日期集中度與三個月區塊重抽</summary>
        <Grid
          labels="權重 先漲差 先跌差"
          body={(
            [
              ["日", c.Day, c.Dates],
              ["月", c.Month, c.Months],
              ["個股", c.Stock, c.Stocks],
            ] as [string, number[], number][]
          ).map(([label, y, k]) => [
            label + "等權",
            field(y[0], k),
            field(y[1], k),
          ])}
        />
        <p>
          同日、波動與強度配對。{fmt(c.Blocks)} 次可計算，{fmt(c.Lost)}{" "}
          次缺資料。中間 95% 範圍僅反映本次訓練資料的變動。
        </p>
        <Grid
          labels="路徑 低界 高界"
          body={["先漲", "先跌"].map((x, i) => [
            x,
            field(c.Low[i], c.Blocks),
            field(c.High[i], c.Blocks),
          ])}
        />
      </details>
    </>
  );
}
function Episodes({ data }: { data: Sheet }) {
  const {
      head: h,
      result: v,
      match: { Joint: c },
    } = data,
    b = v.Total.Trades,
    t = v.Total.Observations,
    x = v.Catch;
  return (
    <>
      <div className="uMetrics">
        <span>
          觸發<strong>{fmt(h.Signals)}</strong>
        </span>
        <span>
          同日衝突<strong>{fmt(h.Conflicts)}</strong>
        </span>
        <span>
          新資格<strong>{fmt(h.Entries)}</strong>
        </span>
        <span>
          已平倉<strong>{fmt(h.Trades)}</strong>
        </span>
        <span>
          單次平均淨變動<strong>{percent(b.Return, b.Closed)}</strong>
        </span>
        <span>
          單位曝險日占比<strong>{percent(b.Days, t.Eligible)}</strong>
        </span>
      </div>
      <h3>按進場年份比較</h3>
      <Grid
        labels="年份 新資格 已平倉 單次平均淨變動 正值比例 未平倉 配對數 先漲差 先跌差"
        body={v.Years.map(({ Observations, Trades: y }, i) => [
          2013 + i,
          fmt(Observations.Starts),
          fmt(y.Closed),
          percent(y.Return, y.Closed),
          percent(y.Profit, y.Closed),
          fmt(y.Open),
          fmt(c.Years[i]),
          field(c.Edges[i][0], c.Years[i]),
          field(c.Edges[i][1], c.Years[i]),
        ])}
      />
      <p>
        新資格及配對按訊號年，成交按進場年。單股一股起算、含交易成本。已平倉均值不含未平倉，不能當作組合年化。
      </p>
      <details>
        <summary>未成交、未結清及資料品質</summary>
        <Grid
          labels="項目 數量"
          body={[
            ["資料不足的判斷日", fmt(t.Unknown)],
            ["符合資格的股日", fmt(t.Active)],
            ["曾經買進的標的數", fmt(v.Trading)],
            ["未能成交的股日", fmt(b.NoFill)],
            ["成交順延的股日", fmt(b.Deferred)],
            ["取消等待", fmt(b.Cancelled)],
            ["部分成交", fmt(b.Partial)],
            ["持有跨缺報次數", fmt(b.Missing)],
            ["成交條件待核", fmt(b.Uncertain)],
            ["期末尚有待執行目標", fmt(b.Pending)],
            ["未結清（末期缺報）", fmt(b.Open) + "（" + fmt(b.EndGap) + "）"],
            ["未結清平均帳面變動", percent(b.OpenMark, b.Open)],
            [
              "無缺報、無部分成交且無疑義的均值",
              percent(b.CleanReturn, b.Clean),
            ],
            ["已平倉單次平均摩擦", percent(b.Fees, b.Closed)],
            ["大漲段外進場平均淨變動", percent(b.OffReturn, b.OffRally)],
          ]}
        />
      </details>
      <h3>實際參與大漲區間</h3>
      <Grid
        labels="可觀察區間 參與 未參與 可觀察群組 涵蓋群組 群組等權擷取 進出皆近"
        body={[
          [
            fmt(x.Observed) + " / " + fmt(x.Spans),
            fmt(x.Participated),
            fmt(x.Missed),
            fmt(x.GroupsSeen) + " / " + fmt(x.Groups),
            fmt(x.GroupsTouched),
            percent(x.EqualGroups, x.GroupsSeen ? 1 : 0),
            fmt(x.NearBoth),
          ],
        ]}
      />
      <p>
        群組內先對區間取平均，再對群組等權。擷取衡量參與的調整價格變動，未參與計零。起訖接近須同筆交易在兩端各相距五個交易日以內。
      </p>
      <Comparison data={data} />
    </>
  );
}
function Examples({ v }: { v: Profile }) {
  return (
    <>
      {(
        [
          ["進出皆接近", v.Precise],
          ["錯過的大漲", v.Miss],
        ] as [string, Hit[] | null][]
      ).map(([name, rows]) => (
        <div key={name}>
          <h3>{name}</h3>
          <Grid
            labels="股票 起點 高點 進場 出場 區間漲幅 參與變動占比"
            body={(rows || []).map((a) => [
              a.Symbol,
              a.Start,
              a.Peak,
              a.Entry || "—",
              a.Exit || "—",
              percent(a.Rise),
              percent(a.Fraction),
            ])}
          />
        </div>
      ))}
      {(
        [
          ["較佳的單股路徑", v.Best],
          ["反例與不利路徑", v.Worst],
        ] as [string, Trade[] | null][]
      ).map(([name, rows]) => (
        <div key={name}>
          <h3>{name}</h3>
          <Grid
            labels="股票 訊號 買進 退出決定 賣出 淨變動 成本 缺報或待核"
            body={(rows || []).map((a) => [
              a.Symbol,
              <Link
                to={
                  link(2) + "&view=match&sym=" + a.Symbol + "&date=" + a.Signal
                }
              >
                {a.Signal}
              </Link>,
              a.In,
              a.End,
              a.Out,
              percent(a.Net),
              percent(a.Costs),
              a.Missing || a.Uncertain ? "是" : "—",
            ])}
          />
        </div>
      ))}
      <p>每組最多列出三個不同標的。點訊號日回看第二階段當天的條件。</p>
    </>
  );
}

async function collect<T>(path: string) {
  const rows: T[] = [];
  let total = 0;
  do {
    const page = await request<{ total: number; rows: T[] | null }>(
      path + "&limit=200&offset=" + rows.length,
    );
    total = page.total;
    if (!page.rows?.length && total > rows.length)
      throw new Error("missing page");
    rows.push(...(page.rows ?? []));
  } while (rows.length < total);
  return rows;
}
function RemoteRows<T>({
  url,
  show,
}: {
  url: string;
  show: (v: T[]) => ReactNode;
}) {
  const q = useQuery({
    queryKey: ["structure-data", url],
    queryFn: () => collect<T>(url),
    staleTime: Infinity,
    retry: false,
  });
  if (q.isError) return <p role="alert">目前無法取得這份紀錄。</p>;
  if (!q.data) return <p>讀取中…</p>;
  return <>{show(q.data)}</>;
}
function Curve({ rows }: { rows: Point[] }) {
  if (!rows.length) return <p>無可用的尺度</p>;
  const valid = rows.filter((x) => x.Closed);
  const min = Math.min(0, ...valid.map((x) => x.PnL)),
    max = Math.max(0, ...valid.map((x) => x.PnL));
  const top = (x: number) => 148 - ((x - min) * 134) / (max - min || 1);
  const width = 712 / rows.length;
  return (
    <>
      <svg
        viewBox="0 0 760 183"
        role="img"
        aria-label="各尺度的單次平均淨變動"
        className="stCurve"
      >
        <path d={"M24 " + top(0) + "h712"} stroke="#849ab4" />
        {rows.map((q, i) =>
          q.Closed ? (
            <rect
              key={q.Value}
              fill={q.PnL < 0 ? "#ffac82" : "#64e2c2"}
              x={24 + i * width}
              y={Math.min(top(0), top(q.PnL))}
              width={Math.max(0.2, width * 0.88)}
              height={Math.max(0.5, Math.abs(top(q.PnL) - top(0)))}
            >
              <title>
                {q.Value +
                  " · " +
                  percent(q.PnL) +
                  " · " +
                  fmt(q.Closed) +
                  " 次"}
              </title>
            </rect>
          ) : null,
        )}
        <text x={24} y={173}>
          {rows[0].Value}
        </text>
        <text x={736} y={173} textAnchor="end">
          {rows.at(-1)?.Value}
        </text>
      </svg>
      <p>
        單次平均淨變動介於{" "}
        {valid.length
          ? percent(min === 0 ? Math.min(...valid.map((x) => x.PnL)) : min)
          : "—"}{" "}
        與 {valid.length ? percent(Math.max(...valid.map((x) => x.PnL))) : "—"}
        。沒有已平倉紀錄的設定保留空白。
      </p>
      <Grid
        labels="設定 新資格 已平倉 單次平均淨變動 群組等權擷取 先漲差 先跌差"
        body={rows.map((q) => [
          q.Value,
          fmt(q.Entries),
          fmt(q.Closed),
          q.Closed ? percent(q.PnL) : "—",
          percent(q.Group),
          field(q.Up, q.Matched),
          field(q.Down, q.Matched),
        ])}
      />
    </>
  );
}
function PairTable({
  pairs,
  library,
  to,
}: {
  pairs: Pair[];
  library: RecordRow[];
  to: To;
}) {
  const [other, set] = useState("");
  const lookup = new Map(library.map((r) => [r.summary.ID, r]));
  const rows = pairs
    .map((p) => ({ p, ref: lookup.get(p.B) }))
    .filter(
      (x) =>
        !other ||
        x.ref?.summary.Name.includes(other) ||
        x.ref?.summary.ID.includes(other) ||
        x.ref?.summary.Family.includes(other),
    );
  return (
    <>
      <label>
        對照結構
        <input
          type="search"
          value={other}
          onChange={(e) => set(e.target.value)}
          placeholder="名稱、方向或編號"
        />
      </label>
      <Grid
        labels="另一結構 共同資格日 聯集重疊率 同時啟動 退出分歧 交棒／反向 只本項 共同群組 只對方"
        body={rows.map(({ p, ref }) => [
          ref ? (
            <Link to={to({ step: ref.candidate, show: null })}>
              {ref.summary.Name}
            </Link>
          ) : (
            p.B
          ),
          fmt(p.Both),
          percent(p.Both, p.ActiveA + p.ActiveB - p.Both),
          fmt(p.Enters),
          fmt(p.AtOdds),
          fmt(p.FlipAB) + " / " + fmt(p.FlipBA),
          fmt(p.AOnly),
          fmt(p.Common),
          fmt(p.BOnly),
        ])}
      />
      <p>
        重疊率只計雙方都能判斷的報價日。退出分歧指一方退出時另一方仍有資格，交棒指同一日另一方剛啟動。末三欄為實際參與的大漲群組。
      </p>
    </>
  );
}
function RuleView({
  path,
  rows,
  step,
  to,
  show,
  axis,
}: {
  path: string;
  rows: RecordRow[];
  step: number;
  to: To;
  show: string;
  axis: number;
}) {
  const navigate = useNavigate();
  const q = useQuery({
    queryKey: ["structure-rule", path],
    queryFn: () => request<Sheet>(path + "&view=report"),
    retry: false,
    staleTime: Infinity,
  });
  if (q.isError)
    return <p role="alert">無法取得規則，請核對研究與結構編號。</p>;
  const d = q.data;
  if (!d) return <p>讀取中…</p>;
  const { head: h, rule: a } = d;
  const links = {
    entry: "判斷與規則",
    paths: "成交與配對",
    examples: "個股與反例",
    nearby: "鄰近設定",
    pairs: "重疊與互補",
    scale: "尺度檢查",
  };
  const current = show in links ? show : "entry";
  const ax = d.axes[axis] ?? d.axes[0];
  return (
    <>
      <header>
        <Link to={to({ step: null, show: null, ax: null })}>
          ← 返回結構清單
        </Link>
        {step > 1 && <Link to={to({ step: step - 1, ax: null })}>上一件</Link>}
        {step < rows.length && (
          <Link to={to({ step: step + 1, ax: null })}>下一件</Link>
        )}
      </header>
      <small>
        {h.Family}　·　{h.ID}
      </small>
      <h2>{h.Name}</h2>
      <nav>
        {Object.entries(links).map(([k, v]) => (
          <Link
            key={k}
            className={current === k ? "chosen" : ""}
            to={to({ show: k, ax: null })}
          >
            {v}
          </Link>
        ))}
      </nav>
      {current === "entry" && (
        <>
          <p className="stIdea">{a.Idea}</p>
          <dl className="stDef">
            <dt>預測</dt>
            <dd>{a.Prediction}</dd>
            <dt>反證</dt>
            <dd>{a.Falsifier}</dd>
            <dt>觀察</dt>
            <dd>{a.Scope}</dd>
            <dt>來源</dt>
            <dd>
              {a.Parent} · {h.Batch}
            </dd>
          </dl>
          <Findings notes={d.notes} />
          <details>
            <summary>進出條件與參數</summary>
            <p>
              收盤後判斷，下個可成交開盤執行。離場優先，資格最長 {a.Horizon}{" "}
              個交易日，失效後須重新觸發。
            </p>
            <p>取得資格</p>
            <pre>{a.Enter}</pre>
            <p>失去資格</p>
            <pre>{a.Leave}</pre>
            <p>
              {Object.entries(a.Params ?? {})
                .map(([k, v]) => k + " = " + v)
                .join("　")}
            </p>
          </details>
          <a
            download={aFile(h.ID)}
            href={
              "data:application/json;charset=utf-8," +
              encodeURIComponent(JSON.stringify(a, null, 2))
            }
          >
            下載結構設定
          </a>
        </>
      )}
      {current === "paths" && <Episodes data={d} />}
      {current === "examples" && <Examples v={d.result} />}
      {current === "pairs" && (
        <RemoteRows<Pair>
          url={path + "&view=pairs"}
          show={(pairs) => <PairTable pairs={pairs} library={rows} to={to} />}
        />
      )}
      {current === "nearby" && (
        <RemoteRows<Profile>
          url={path + "&view=nearby"}
          show={(points) => (
            <Grid
              labels="設定 新資格 已平倉 正值比例 單次平均淨變動 參與群組 群組等權擷取"
              body={[d.result, ...points].map((x) => {
                const b = x.Total.Trades;
                return [
                  x.Setting,
                  fmt(x.Total.Observations.Starts),
                  fmt(b.Closed),
                  percent(b.Profit, b.Closed),
                  percent(b.Return, b.Closed),
                  fmt(x.Catch.GroupsTouched),
                  percent(x.Catch.EqualGroups),
                ];
              })}
            />
          )}
        />
      )}
      {current === "scale" &&
        (ax ? (
          <>
            <div className="uActions">
              {d.axes.length > 6 ? (
                <select
                  aria-label="比較尺度與先行條件"
                  value={d.axes.indexOf(ax)}
                  onChange={(e) => navigate(to({ ax: Number(e.target.value) }))}
                >
                  {d.axes.map((t, i) => (
                    <option key={i} value={i}>
                      {t.name}
                    </option>
                  ))}
                </select>
              ) : (
                d.axes.map((t, i) => (
                  <Link
                    key={i}
                    className={t === ax ? "chosen" : ""}
                    to={to({ ax: i })}
                  >
                    {t.name}
                  </Link>
                ))
              )}
            </div>
            <p>
              {ax.method}　{ax.parameter} · {ax.count} 個設定
            </p>
            <RemoteRows<Point>
              url={path + "&view=scale&axis=" + d.axes.indexOf(ax)}
              show={(points) => <Curve rows={points} />}
            />
          </>
        ) : (
          <p>這個結構沒有另外執行尺度檢查。</p>
        ))}
    </>
  );
}
function aFile(id: string) {
  return "training-structure-" + id + ".json";
}
function List({ rows, to }: { rows: RecordRow[]; to: To }) {
  const [params, go] = useSearchParams();
  const term = params.get("q") || "",
    family = params.get("family") || "",
    batch = params.get("batch") || "";
  const filter = (key: string, value: string) => {
    const p = new URLSearchParams(params);
    if (value) p.set(key, value);
    else p.delete(key);
    go(p, { replace: true, preventScrollReset: true });
  };
  const shown = rows.filter(
    ({ summary: a }) =>
      (!family || a.Family === family) &&
      (!batch || a.Batch === batch) &&
      (!term || [a.Name, a.Family, a.ID].some((x) => x.includes(term))),
  );
  const opts = (v: "Batch" | "Family") =>
    Array.from(new Set(rows.map((x) => x.summary[v]))).map((x) => (
      <option key={x}>{x}</option>
    ));
  return (
    <>
      <div className="uFields">
        <label>
          找結構
          <input
            type="search"
            value={term}
            onChange={(e) => filter("q", e.target.value)}
            placeholder="名稱、方向或編號"
          />
        </label>
        <label>
          方向
          <select
            value={family}
            onChange={(e) => filter("family", e.target.value)}
          >
            <option value="">全部方向</option>
            {opts("Family")}
          </select>
        </label>
        <label>
          研究批次
          <select
            value={batch}
            onChange={(e) => filter("batch", e.target.value)}
          >
            <option value="">全部批次</option>
            {opts("Batch")}
          </select>
        </label>
        <span>
          {fmt(shown.length)} / {fmt(rows.length)}
        </span>
      </div>
      <Grid
        labels="結構 方向 新資格 已平倉 單次平均淨變動 先漲差 先跌差 群組等權擷取 進出皆近"
        body={shown.map(({ candidate, summary: h }) => [
          <Link to={to({ step: candidate, show: null, ax: null })}>
            {h.Name}
          </Link>,
          h.Family,
          fmt(h.Entries),
          fmt(h.Trades),
          h.Trades ? percent(h.Mean) : "—",
          field(h.Up, h.Matched),
          field(h.Down, h.Matched),
          percent(h.Group),
          fmt(h.Both),
        ])}
      />
      <p>
        單股訓練路徑。先漲差與先跌差比較同日、事前波動和強度相近的無目標股票，單位為百分點。
      </p>
    </>
  );
}
export function Structure({
  id,
  coverage: c,
}: {
  id: number;
  coverage: StructureCoverage;
}) {
  const [p] = useSearchParams();
  const path = "/runs/" + id;
  const tab = p.get("st") || "library",
    step = Number(p.get("step") ?? 0),
    show = p.get("show") || "entry";
  const to: To = (changes) => {
    const q = new URLSearchParams(p);
    for (const [k, v] of Object.entries(changes)) {
      if (v === null) q.delete(k);
      else q.set(k, String(v));
    }
    return "/universe?" + q.toString();
  };
  const library = useQuery({
    queryKey: ["structure-catalog", id],
    retry: false,
    staleTime: Infinity,
    queryFn: async () => {
      const list: RecordRow[] = [];
      while (list.length < c.Rules) {
        const page = await request<{ rows: RecordRow[] }>(
          path + "/results?offset=" + (list.length + 1) + "&limit=200",
        );
        if (!page.rows.length) throw new Error("missing rule");
        list.push(...page.rows);
      }
      return list;
    },
  });
  const groups = {
    library: "結構清單",
    report: "研究判斷",
    sources: "批次與來源",
  };
  return (
    <div className="st">
      <small>
        訓練期　{c.From} 至 {c.To}　·　{fmt(c.Stocks)} 檔
      </small>
      <div className="uMetrics">
        <span>
          結構與對照<strong>{fmt(c.Rules)}</strong>
        </span>
        <span>
          研究設定<strong>{fmt(c.Tests)}</strong>
        </span>
        <span>
          交叉比較<strong>{fmt(c.Pairs)}</strong>
        </span>
      </div>
      <nav>
        {Object.entries(groups).map(([k, v]) => (
          <Link
            key={k}
            className={tab === k ? "chosen" : ""}
            to={to({ st: k, step: null, show: null, ax: null })}
          >
            {v}
          </Link>
        ))}
      </nav>
      {tab === "report" ? (
        <RemoteRows<Finding>
          url={path + "/structure?view=report"}
          show={(notes) => <Findings notes={notes} />}
        />
      ) : tab === "sources" ? (
        <>
          <p>
            <Link to={link(1)}>#1 大漲與停滯</Link>　
            <Link to={link(c.Run)}>#{c.Run} 指標反查</Link>
          </p>
          <RemoteRows<Group>
            url={path + "/structure?view=sources"}
            show={(groups) =>
              groups.map((g) => (
                <article key={g.Round}>
                  <Link
                    to={to({
                      batch: g.Round,
                      family: null,
                      q: null,
                      st: "library",
                    })}
                  >
                    {g.Label}
                  </Link>
                  <p>{g.Notes}</p>
                  <small>
                    {g.Round} · {g.Parent} · {g.Coverage.Rules} 件 ·{" "}
                    {g.Coverage.Tests} 組
                  </small>
                </article>
              ))
            }
          />
          <details>
            <summary>研究指紋</summary>
            <p>版本 {c.Edition}</p>
            <p>指標反查 {c.Origin}</p>
            <p>證據 {c.Evidence}</p>
            <p>結構庫 {c.ArchiveID}</p>
          </details>
        </>
      ) : library.isError ? (
        <p role="alert">結構清單不完整，請重新整理。</p>
      ) : !library.data ? (
        <p>讀取結構清單…</p>
      ) : step ? (
        <RuleView
          path={path + "/structure?step=" + step}
          step={step}
          to={to}
          show={show}
          rows={library.data}
          axis={Number(p.get("ax") ?? 0)}
        />
      ) : (
        <List rows={library.data} to={to} />
      )}
    </div>
  );
}
