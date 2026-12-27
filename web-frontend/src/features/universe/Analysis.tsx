import { useMemo, useState } from "react";
import { pct } from "./model";
import {
  LineChart,
  Line,
  ResponsiveContainer,
  XAxis,
  YAxis,
  Tooltip,
} from "recharts";
const num = (n: number) =>
  n.toLocaleString("zh-TW", { maximumFractionDigits: 3 });
type Attribution = {
  key: string;
  net: number;
  entry: string;
  exit: string;
  first: number;
  last: number;
  max: number;
  held: number;
  qualified: number;
};
export function Analysis({
  rows,
  href,
  compare,
}: {
  rows: any[];
  href?: string;
  compare?: (date: string, symbol: string) => void;
}) {
  const anchor = new URLSearchParams(
    typeof location === "undefined" ? "" : location.hash.slice(1),
  );
  const target = anchor.get("symbol");
  const initialView = anchor.get("view");
  const ledgerLink = (id: string, v: string, date: string) =>
    (href ?? "") +
    "#" +
    new URLSearchParams({ symbol: id, view: v, date }).toString();

  const [view, show] = useState(
      initialView === "交易追蹤" || initialView === "持股演變"
        ? initialView
        : "資產走勢",
    ),
    [pos, set] = useState(() =>
      Math.max(
        0,
        rows.findIndex((x) => x.Day === anchor.get("date")),
      ),
    );
  const [focus, pick] = useState<string>(() =>
    typeof location === "undefined" ? "" : location.hash.slice(1),
  );
  const [sort, order] = useState("day");
  const events = rows[0]?.Day && !rows[0]?.Equity;
  const [page, change] = useState(0);
  const table = useMemo(() => {
    const items: Record<string, Attribution> = {};
    if (events) return [];
    for (const r of rows) {
      const eligible = new Set(r.Eligible);
      for (const [key, v] of Object.entries<number>(r.Marks ?? {})) {
        const a =
          items[key] ??
          (items[key] = {
            key,
            net: 0,
            entry: "",
            exit: "",
            first: v,
            last: v,
            max: 0,
            held: 0,
            qualified: 0,
          });
        a.net += r.Income?.[key] ?? 0;
        a.last = v;
        if (eligible.has(key)) a.qualified++;
        if (r.Held[key] > 0) {
          a.entry ||= r.Day;
          a.held++;
          a.exit = r.Day;
          a.max = Math.max(a.max, (r.Held[key] * v) / r.Equity);
        }
      }
      for (const f of r.Orders ?? [])
        items[f.Symbol].net -= f.Change * f.Price + f.Fee;
    }
    return Object.values(items).map((a) => ({
      ...a,
      net: a.net + (rows.at(-1).Held[a.key] ?? 0) * a.last,
      gain: a.last / a.first - 1,
    }));
  }, [rows, events]);
  if (!rows.length) return <p>沒有符合事件</p>;
  if (events) {
    const hit =
      rows.find((x) => encodeURIComponent(x.Symbol + "@" + x.Day) === focus) ??
      rows[0];
    const sorted = [...rows].sort((a, b) =>
      sort === "move"
        ? b.Move - a.Move
        : sort === "lag"
          ? Math.abs(a.Lag ?? Infinity) - Math.abs(b.Lag ?? Infinity)
          : a.Day.localeCompare(b.Day),
    );
    return (
      <>
        <header>
          <h3>事件對照</h3>
          <select
            value={sort}
            onChange={(e) => {
              order(e.target.value);
              change(0);
            }}
          >
            <option value="day">日期</option>
            <option value="lag">命中誤差</option>
            <option value="move">波段幅度</option>
          </select>
        </header>
        <table>
          <thead>
            <tr>
              {[
                "代號",
                "事件",
                "觸發",
                "時差",
                "價格偏差",
                "幅度",
                "反向",
                "可執行日",
                "開盤偏差",
                "捕捉比例",
                "同頻對照",
              ].map((x) => (
                <th key={x}>{x}</th>
              ))}
            </tr>
          </thead>
          <tbody>
            {sorted.slice(page, page + 50).map((x) => (
              <tr key={x.Day + x.Symbol}>
                <td>
                  <a
                    href={"#" + encodeURIComponent(x.Symbol + "@" + x.Day)}
                    onClick={() =>
                      pick(encodeURIComponent(x.Symbol + "@" + x.Day))
                    }
                  >
                    {x.Symbol}
                  </a>
                </td>
                <td>{x.Day}</td>
                <td>{x.TriggerDay || "—"}</td>
                <td>{x.Lag ?? "—"}</td>
                <td>{x.Lag == null ? "—" : pct(x.PriceError)}</td>
                <td>{pct(x.Move)}</td>
                <td>{pct(x.Adverse)}</td>
                <td>{x.ExecutionDay || "—"}</td>
                <td>{pct(x.ExecutionError)}</td>
                <td>{pct(x.Capture)}</td>
                <td>
                  {x.Control == null ? "—" : x.Control ? "命中" : "未命中"}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
        <Pager page={page} change={change} count={rows.length} />
        {hit.Path?.length > 0 && (
          <section>
            <h3>
              {hit.Symbol} · {hit.Day}
            </h3>
            <ResponsiveContainer width="100%" height={220}>
              <LineChart data={hit.Path}>
                <XAxis dataKey="Day" />
                <YAxis domain={["auto", "auto"]} />
                <Tooltip />
                <Line
                  dataKey="Price"
                  name="價格"
                  stroke="#65e1c4"
                  isAnimationActive={false}
                />
              </LineChart>
            </ResponsiveContainer>
            {hit.Path.map((v: any) => (
              <div key={v.Day} className="uRow">
                <span>{v.Day}</span>
                <b>{num(v.Price)}</b>
                <span>
                  {v.Day === hit.Day ? "事件 " : ""}
                  {v.Trigger ? "觸發 " : ""}
                  {v.Exit ? "離場 " : ""}
                  {v.Control ? "對照" : ""}
                </span>
                <small>
                  {Object.entries<number>(v.Indicators ?? {})
                    .map(([k, z]) => k + " " + num(z))
                    .join("　")}
                </small>
              </div>
            ))}
          </section>
        )}
      </>
    );
  }
  const day = rows[Math.min(pos, rows.length - 1)];
  const attr = view === "報酬歸因" || view === "強勢股捕捉";
  return (
    <div className="uScroll">
      <nav>
        {["資產走勢", "持股演變", "報酬歸因", "強勢股捕捉", "交易追蹤"].map(
          (x) => (
            <button
              key={x}
              className={view === x ? "chosen" : ""}
              onClick={() => {
                show(x);
                change(0);
              }}
            >
              {x}
            </button>
          ),
        )}
      </nav>
      {view === "資產走勢" && (
        <ResponsiveContainer width="100%" height={255}>
          <LineChart
            onClick={(state) => {
              const index = rows.findIndex((x) => x.Day === state?.activeLabel);
              if (index >= 0) {
                set(index);
                show("持股演變");
              }
            }}
            data={rows.map((x) => ({
              Day: x.Day,
              組合: x.Equity / rows[0].Equity,
              基準: x.Benchmark / rows[0].Benchmark,
            }))}
          >
            <XAxis dataKey="Day" minTickGap={80} />
            <YAxis domain={["auto", "auto"]} />
            <Tooltip contentStyle={{ background: "#152131" }} />
            <Line
              dataKey="組合"
              stroke="#4cdac0"
              dot={false}
              isAnimationActive={false}
            />
            <Line
              dataKey="基準"
              stroke="#e5b875"
              dot={false}
              isAnimationActive={false}
            />
          </LineChart>
        </ResponsiveContainer>
      )}
      {!attr && (
        <>
          <input
            aria-label="交易日"
            type="range"
            min={0}
            max={rows.length - 1}
            value={Math.min(pos, rows.length - 1)}
            onChange={(e) => set(+e.target.value)}
          />
          <p>
            {day.Day}　資產 {num(day.Equity)}　現金 {num(day.Cash)}　回撤{" "}
            {pct(day.Drawdown)}　{day.Adjust ? "調整" : "維持"}
          </p>
        </>
      )}
      {view === "持股演變" && (
        <table>
          <thead>
            <tr>
              <th>股票</th>
              <th>資格</th>
              <th>目標</th>
              <th>實際</th>
              <th>股數</th>
            </tr>
          </thead>
          <tbody>
            {Array.from(
              new Set<string>([
                ...Object.keys(day.Held),
                ...Object.keys(day.Goal),
                ...(day.Eligible ?? []),
              ]),
            ).map((id) => (
              <tr
                key={id}
                style={target === id ? { background: "#164840" } : undefined}
              >
                <td>
                  <a href={ledgerLink(id, "持股演變", day.Day)}>{id}</a>
                </td>
                <td>{day.Eligible?.includes(id) ? "有效" : "無"}</td>
                <td>{pct(day.Goal[id] ?? 0)}</td>
                <td>
                  {pct(((day.Held[id] ?? 0) * day.Marks[id]) / day.Equity)}
                </td>
                <td>
                  {num(day.Held[id] ?? 0)}
                  <details>
                    <summary>指標</summary>
                    {Object.entries<Record<string, number>>(
                      day.Signals ?? {},
                    ).map(([k, x]) =>
                      x[id] != null ? (
                        <p key={k}>
                          {k} {num(x[id])}
                        </p>
                      ) : null,
                    )}
                  </details>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {view === "交易追蹤" && (
        <table>
          <thead>
            <tr>
              <th>股票</th>
              <th>變動</th>
              <th>價格</th>
              <th>成本</th>
              <th>差額</th>
              <th>原因</th>
            </tr>
          </thead>
          <tbody>
            {day.Orders?.map((f: any) => (
              <tr
                key={f.Symbol}
                style={
                  target === f.Symbol ? { background: "#164840" } : undefined
                }
              >
                <td>
                  <a href={ledgerLink(f.Symbol, "交易追蹤", day.Day)}>
                    {f.Symbol}
                  </a>
                </td>
                <td>{num(f.Change)}</td>
                <td>{num(f.Price)}</td>
                <td>{num(f.Fee)}{f.Tax>0 && <small>（含稅 {num(f.Tax)}）</small>}</td>
                <td>{num(f.Remaining)}</td>
                <td>
                  {f.Intraday ? "盤中開板成交 " : ""}{f.Reason || (f.Intraday ? "" : "—")}{" "}
                  <button onClick={() => show("持股演變")}>查指標</button>
                  {compare && (
                    <button onClick={() => compare(day.Day, f.Symbol)}>
                      帶入比較
                    </button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {attr && (
        <>
          <table>
            <thead>
              <tr>
                {[
                  "股票",
                  "首末價變化",
                  "損益",
                  "具資格日數",
                  "首持",
                  "末持",
                  "持有日數",
                  "最高權重",
                ].map((x) => (
                  <th key={x}>{x}</th>
                ))}
              </tr>
            </thead>
            <tbody>
              {[...table]
                .sort((a, b) =>
                  view === "強勢股捕捉" ? b.gain - a.gain : b.net - a.net,
                )
                .slice(page, page + 50)
                .map((x) => (
                  <tr key={x.key}>
                    <td>
                      {x.exit ? (
                        <a
                          href={ledgerLink(x.key, "持股演變", x.exit)}
                          onClick={() => {
                            set(rows.findIndex((r) => r.Day === x.exit));
                            show("持股演變");
                          }}
                        >
                          {x.key}
                        </a>
                      ) : (
                        x.key
                      )}
                    </td>
                    <td>{pct(x.gain)}</td>
                    <td>{num(x.net)}</td>
                    <td>{x.qualified}</td>
                    <td>{x.entry || "—"}</td>
                    <td>{x.exit || "—"}</td>
                    <td>{x.held}</td>
                    <td>{pct(x.max)}</td>
                  </tr>
                ))}
            </tbody>
          </table>
          <Pager page={page} change={change} count={table.length} />
        </>
      )}
    </div>
  );
}
function Pager({
  page,
  change,
  count,
}: {
  page: number;
  change: (n: number) => void;
  count: number;
}) {
  return (
    <div>
      <button disabled={!page} onClick={() => change(page - 50)}>
        上一頁
      </button>{" "}
      {page + 1}–{Math.min(page + 50, count)} / {count}{" "}
      <button disabled={page + 50 >= count} onClick={() => change(page + 50)}>
        下一頁
      </button>
    </div>
  );
}
