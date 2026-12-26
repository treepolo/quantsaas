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
export function Analysis({ rows }: { rows: any[] }) {
  const [view, show] = useState("資產走勢"),
    [pos, set] = useState(0);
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
              {["代號", "事件", "觸發", "時差", "價格偏差", "幅度", "反向"].map(
                (x) => (
                  <th key={x}>{x}</th>
                ),
              )}
            </tr>
          </thead>
          <tbody>
            {sorted.slice(page, page + 50).map((x) => (
              <tr key={x.Day + x.Symbol}>
                <td>{x.Symbol}</td>
                <td>{x.Day}</td>
                <td>{x.TriggerDay || "—"}</td>
                <td>{x.Lag ?? "—"}</td>
                <td>{x.Lag == null ? "—" : pct(x.PriceError)}</td>
                <td>{pct(x.Move)}</td>
                <td>{pct(x.Adverse)}</td>
              </tr>
            ))}
          </tbody>
        </table>
        <Pager page={page} change={change} count={rows.length} />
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
            value={pos}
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
              <tr key={id}>
                <td>{id}</td>
                <td>{day.Eligible?.includes(id) ? "有效" : "無"}</td>
                <td>{pct(day.Goal[id] ?? 0)}</td>
                <td>
                  {pct(((day.Held[id] ?? 0) * day.Marks[id]) / day.Equity)}
                </td>
                <td>{num(day.Held[id] ?? 0)}</td>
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
            </tr>
          </thead>
          <tbody>
            {day.Orders?.map((f: any) => (
              <tr key={f.Symbol}>
                <td>{f.Symbol}</td>
                <td>{num(f.Change)}</td>
                <td>{num(f.Price)}</td>
                <td>{num(f.Fee)}</td>
                <td>{num(f.Remaining)}</td>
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
                    <td>{x.key}</td>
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
