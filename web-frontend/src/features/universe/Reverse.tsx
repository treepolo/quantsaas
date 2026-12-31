import { useQuery } from "@tanstack/react-query";
import { useState, type FormEvent, type ReactNode } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { request, pct, link } from "./model";
import "./reverse.css";

export type Coverage = {
  SourceRun: number;
  From: string;
  To: string;
  Stocks: number;
  Quoted: number;
  Columns: number;
  Parameters: number;
  Roles: number[];
  Fates: number[];
  Names: string[];
  Archive: string;
};
type Feature = {
  Column: number;
  Name: string;
  Family: number;
  State: string;
  N: number;
  F: number;
  L: number;
  G: number;
};
type Pivot = {
  Symbol: string;
  Step: number;
  Signal: string;
  At: string;
  Fill: string;
  Close: number;
  Anchor: number;
  Open: number | null;
  Raw: number | null;
  SignalDistance: number;
  FillDistance: number | null;
  Low: number | null;
  High: number | null;
  After: number | null;
  Uncertain: boolean;
  Gap: number;
  NextRole: number;
  Fate: number;
};
type Probe = {
  Total: number;
  Known: number;
  Full5: number;
  Hit: number[];
  Stocks: number[];
  Expected: number[];
  Same: number[];
  Late: number[];
  Early: number[];
  Years: number[][];
  Fate: number[];
};
type Point = {
  Offset: number;
  N: number;
  Positive: number;
  Mean: number;
  Other: number;
  SD: number;
  Low: number;
  High: number;
  Z: number;
};
type Column = {
  Feature: Feature;
  Role: number;
  Way: number;
  Background: Point;
  Profile: Point[];
  Probe: Probe;
  Nearby: { Feature: Feature; Hit: number; N: number; Expected: number }[];
  Cases: Pivot[];
  Counter: Pivot | null;
};
type Trace = {
  Symbol: string;
  Anchor: string;
  Step: number;
  Total: number;
  From: number;
  Events: Pivot[];
  Positions: {
    Offset: number;
    Status: string;
    Date: string;
    Value: number | null;
    Price: number | null;
    Trigger: number;
    Role: number;
  }[];
};
type Match = {
  NextKnown: boolean;
  Role: number;
  Next: number;
  Symbol: string;
  Date: string;
  Count: number[][];
  Rows: Feature[];
  Total: number;
  Step: number;
  From: number;
};
type Comparison = {
  N: number;
  Next: number;
  Hits: number[];
  Stocks: number;
  Future: number[];
  Expected: number[];
  RandomUp: number;
  RandomDown: number;
  Delayed: number;
  NoFill: number;
  Flagged: number;
  ByYear: number[][];
};
type Capture = {
  BeforeStart: number;
  BeforePeak: number;
  Seen: number;
  Paired: number;
  Clean: number;
  Median: number;
  Q1: number;
  Q3: number;
  Interrupted: number;
  Best:
    | {
        Symbol: string;
        InSignal: string;
        InAt: string;
        OutSignal: string;
        OutAt: string;
        Low: string;
        High: string;
        InDistance: number;
        OutDistance: number;
        Rise: number;
        Fraction: number;
        Against: number;
      }[]
    | null;
};
type Panel = { Counts: number[]; StockYear: number[]; Date: number[] };
type Scale = {
  shapes: string[];
  scale: {
    Period: number;
    Controls: (Panel & { Years: Panel[] })[];
    Rows: Comparison[];
    Captures: Capture[];
  };
};
type Stall = {
  Days: number;
  Level: number;
  Highs: number;
  Breakout: number;
  Stall: number;
  Unknown: number;
  Outcome: number[][];
};
type Change = Record<string, string | number | undefined>;
type To = (c: Change) => string;
const roles = ["起漲低點", "波段峰值", "停滯首日"],
  ways = ["轉為成立", "轉為不成立"];
const fates = ["先漲 10%", "先跌 10%", "皆未達", "不足"];
const modes = {
  column: "指標反查",
  match: "從日期找訊號",
  scale: "共同條件與先後",
  stalls: "停滯後續",
};
const num = (v: number | null | undefined, digits = 0) =>
  v == null
    ? "—"
    : v.toLocaleString("zh-TW", { maximumFractionDigits: digits });
const rate = (x: number, n: number) => (n ? pct(x / n) : "—");
const pp = (x: number | null) => (x == null ? "—" : pct(x));
const day = (t: number) => (t > 0 ? "+" + t : String(t));
const cr = (q: number) =>
  q === 1 ? "↑" : q === -1 ? "↓" : q === 0 ? "·" : "—";
const roleNames = (r: number) =>
  roles.filter((_, i) => r & (1 << i)).join("、") || "—";
const label = (f: Feature) =>
  f.Name + " " + (f.N || [f.F, f.L, f.G].filter(Boolean).join(" / "));
function useEvidence<T>(id: number, params: Change, enable = true) {
  const query = new URLSearchParams();
  for (const [k, v] of Object.entries(params))
    if (v != null && v !== "") query.set(k, String(v));
  const route = "/runs/" + id + "/reverse?" + query.toString();
  return useQuery({
    queryKey: ["u-reverse", route],
    queryFn: () => request<T>(route),
    enabled: enable,
    retry: false,
    staleTime: Infinity,
  });
}
function Result<T>({
  q,
  show,
}: {
  q: { isLoading: boolean; error: Error | null; data?: T };
  show: (v: T) => ReactNode;
}) {
  if (q.error) return <p role="alert">{q.error.message}</p>;
  if (q.isLoading) return <p role="status">讀取證據中…</p>;
  return q.data ? show(q.data) : null;
}
function Table({ heads, children }: { heads: string[]; children: ReactNode }) {
  return (
    <div className="rx-table">
      <table>
        <thead>
          <tr>
            {heads.map((s) => (
              <th key={s}>{s}</th>
            ))}
          </tr>
        </thead>
        <tbody>{children}</tbody>
      </table>
    </div>
  );
}
function Select({
  label,
  value,
  items,
  set,
}: {
  label: string;
  value: number;
  items: string[];
  set: (n: number) => void;
}) {
  return (
    <label>
      {label}
      <select value={value} onChange={(e) => set(+e.target.value)}>
        {items.map((s, i) => (
          <option key={i} value={i}>
            {s}
          </option>
        ))}
      </select>
    </label>
  );
}
function Page({
  from,
  n,
  to,
  keyName,
}: {
  from: number;
  n: number;
  to: To;
  keyName: string;
}) {
  return (
    <div className="uActions">
      {from > 0 && (
        <Link to={to({ [keyName]: Math.max(0, from - 25) })}>上一頁</Link>
      )}
      <small>
        {n ? num(from + 1) + "–" + num(Math.min(n, from + 25)) + " / " : ""}
        {num(n)}
      </small>
      {from + 25 < n && <Link to={to({ [keyName]: from + 25 })}>下一頁</Link>}
    </div>
  );
}
function Dates({
  sym,
  date,
  onSubmit,
}: {
  sym: string;
  date: string;
  onSubmit: (s: string, d: string) => void;
}) {
  return (
    <form
      className="uFields"
      onSubmit={(e) => {
        e.preventDefault();
        const f = new FormData(e.currentTarget);
        onSubmit(String(f.get("sym")).trim(), String(f.get("date")));
      }}
    >
      <label>
        股票代號
        <input
          name="sym"
          defaultValue={sym}
          required
          pattern="[0-9]{4}"
          placeholder="例如 2330"
        />
      </label>
      <label>
        日期
        <input
          name="date"
          type="date"
          min="2013-01-02"
          max="2017-12-29"
          required
          defaultValue={date}
        />
      </label>
      <button>查詢</button>
    </form>
  );
}
function Filter({
  id,
  to,
  coverage,
  role,
  way,
}: {
  id: number;
  to: To;
  coverage: Coverage;
  role: number;
  way: number;
}) {
  const [, go] = useSearchParams();
  const pair = id - 6459,
    i = Math.floor(pair / 480),
    part = pair % 480;
  const slow = id < 6459 ? 26 : 3 + Math.floor((Math.sqrt(8 * i + 1) - 1) / 2);
  const k =
    id < 6
      ? id
      : id < 6459
        ? ((id - 6) % 27) + 6
        : part < 2
          ? 33 + part
          : 35 + (part % 2);
  const [family, setFamily] = useState(k);
  const submit = (e: FormEvent<HTMLFormElement>) => {
    e.preventDefault();
    const data = new FormData(e.currentTarget);
    const f = Number(data.get("f")),
      l = Number(data.get("l")),
      g = Number(data.get("g")),
      n = Number(data.get("n"));
    const input = e.currentTarget.elements.namedItem(
      "l",
    ) as HTMLInputElement | null;
    if (input && l <= f) {
      input.setCustomValidity("慢線要長於快線");
      input.reportValidity();
      return;
    }
    const col =
      family < 6
        ? family
        : family < 33
          ? family + (n - 2) * 27
          : 6459 +
            (((l - 2) * (l - 3)) / 2 + f - 2) * 480 +
            family -
            33 +
            (family > 34 ? 2 * (g - 2) : 0);
    go(
      to({
        col,
        role: data.get("role")?.toString(),
        way: data.get("way")?.toString(),
        page: undefined,
      }),
    );
  };
  const field = (name: string, text: string, def: number) => (
    <label>
      {text}
      <input
        name={name}
        type="number"
        required
        min={2}
        max={240}
        defaultValue={def}
      />
    </label>
  );
  return (
    <form
      className="uFields"
      onSubmit={submit}
      onInput={(e) => {
        const l = e.currentTarget.elements.namedItem(
          "l",
        ) as HTMLInputElement | null;
        l?.setCustomValidity("");
      }}
    >
      <Select
        label="指標"
        value={family}
        items={coverage.Names}
        set={setFamily}
      />
      {family > 5 &&
        family < 33 &&
        field(
          "n",
          "週期",
          id >= 6 && id < 6459 ? Math.floor((id - 6) / 27) + 2 : 20,
        )}
      {family >= 33 && (
        <>
          {field(
            "f",
            "快線",
            id >= 6459 ? i - ((slow - 2) * (slow - 3)) / 2 + 2 : 12,
          )}
          {field("l", "慢線", slow)}
        </>
      )}
      {family >= 35 &&
        field(
          "g",
          "訊號線",
          id >= 6459 && part >= 2 ? 2 + Math.floor((part - 2) / 2) : 9,
        )}
      <label>
        事件
        <select name="role" defaultValue={role}>
          {roles.map((x, j) => (
            <option key={x} value={j}>
              {x}
            </option>
          ))}
        </select>
      </label>
      <label>
        訊號
        <select name="way" defaultValue={way}>
          {ways.map((x, j) => (
            <option key={x} value={j}>
              {x}
            </option>
          ))}
        </select>
      </label>
      <button>查看指標</button>
    </form>
  );
}
function Profile({ data }: { data: Point[] }) {
  const max = Math.max(0.001, ...data.map((p) => Math.abs(p.Z)));
  return (
    <>
      <div
        className="rx-profile"
        aria-label="事件日與其他股日的均值差，以全期標準差表示"
      >
        {data.map((p) => (
          <div
            key={p.Offset}
            data-center={p.Offset === 0}
            title={day(p.Offset) + " 日　" + num(p.Z, 4) + " σ"}
          >
            <div>
              <i
                style={{
                  height: (Math.abs(p.Z) / max) * 47 + "%",
                  bottom: (p.Z >= 0 ? 50 : 50 + (p.Z / max) * 47) + "%",
                  background: p.Z >= 0 ? "var(--cyan)" : "#f1ad77",
                }}
              />
            </div>
            <small>{day(p.Offset)}</small>
          </div>
        ))}
      </div>
      <details>
        <summary>24 個位置的數值</summary>
        <Table
          heads={[
            "相對日",
            "股日",
            "均值",
            "其他股日",
            "差異 (σ)",
            "標準差",
            "最低",
            "最高",
            "正值比",
          ]}
        >
          {data.map((p) => (
            <tr key={p.Offset}>
              <td>{day(p.Offset)}</td>
              <td>{num(p.N)}</td>
              <td>{num(p.Mean, 5)}</td>
              <td>{num(p.Other, 5)}</td>
              <td>{num(p.Z, 4)}</td>
              <td>{num(p.SD, 5)}</td>
              <td>{num(p.Low, 5)}</td>
              <td>{num(p.High, 5)}</td>
              <td>{rate(p.Positive, p.N)}</td>
            </tr>
          ))}
        </Table>
      </details>
    </>
  );
}
function Pivots({ items, to }: { items: Pivot[]; to: To }) {
  return (
    <Table
      heads={[
        "股票",
        "訊號日",
        "次日事件",
        "訊號偏差",
        "可成交日",
        "原開盤",
        "開盤偏差",
        "後 20 日最高收盤",
        "後 20 日最低收盤",
        "後 20 日末",
      ]}
    >
      {items.map((x) => (
        <tr key={x.Symbol + x.Signal}>
          <td>
            <Link
              to={to({
                sym: x.Symbol,
                date: x.At || x.Signal,
                page: undefined,
              })}
            >
              {x.Symbol}
            </Link>
          </td>
          <td>
            <Link
              to={to({
                view: "match",
                sym: x.Symbol,
                date: x.Signal,
                fam: undefined,
                page: undefined,
              })}
            >
              {x.Signal}
            </Link>
          </td>
          <td>{x.At ? roleNames(x.NextRole) : "缺報或越界"}</td>
          <td>{x.At ? pp(x.SignalDistance) : "—"}</td>
          <td>
            {x.Fill || "—"}
            {x.Uncertain ? " 待核" : ""}
          </td>
          <td>{num(x.Raw, 3)}</td>
          <td>{pp(x.FillDistance)}</td>
          <td>{pp(x.High)}</td>
          <td>{pp(x.Low)}</td>
          <td>{pp(x.After)}</td>
        </tr>
      ))}
    </Table>
  );
}
type Spread = {
  N: number;
  Mean: number;
  Min: number;
  Max: number;
  Low: number;
  High: number;
};
type Family = {
  Profile: { Name: string; Deltas: Spread[][] };
  Statistics: {
    Directions: {
      Columns: number;
      Empty: number;
      Exceeds: number[];
      Surplus: Spread[];
    }[];
  };
};
function FamilyEvidence({ id, d, to }: { id: number; d: Column; to: To }) {
  const [opened, open] = useState(false);
  const q = useEvidence<Family>(
    id,
    { view: "family", family: d.Feature.Family },
    opened,
  );
  return (
    <details onToggle={(e) => open(e.currentTarget.open)}>
      <summary>{d.Feature.Name} · 全部參數</summary>
      <Result
        q={q}
        show={(g) => {
          const stats = g.Statistics.Directions[d.Way],
            r = stats.Surplus[d.Role];
          return (
            <>
              <p>
                {num(stats.Columns)} 欄　無觸發 {num(stats.Empty)}　次日可判定{" "}
                {num(r.N)}　命中超過同頻期望 {num(stats.Exceeds[d.Role])}
              </p>
              <p>各欄的標準化差異等權平均。點極值查看該參數。</p>
              <Table heads={["相對日", "平均差異 (σ)", "最低", "最高"]}>
                {g.Profile.Deltas[d.Role].map((z, i) => (
                  <tr key={i}>
                    <td>{day(d.Profile[i].Offset)}</td>
                    <td>{num(z.Mean, 4)}</td>
                    <td>
                      <Link to={to({ col: z.Low, page: undefined })}>
                        {num(z.Min, 4)}
                      </Link>
                    </td>
                    <td>
                      <Link to={to({ col: z.High, page: undefined })}>
                        {num(z.Max, 4)}
                      </Link>
                    </td>
                  </tr>
                ))}
              </Table>
            </>
          );
        }}
      />
    </details>
  );
}
function ColumnPanel({ d, to, id }: { d: Column; to: To; id: number }) {
  const { Probe: p, Role: k, Feature: f } = d;
  return (
    <>
      <h3>
        {label(f)} · {f.State} · {ways[d.Way]}
      </h3>
      <div className="uMetrics">
        <span>
          觸發<strong>{num(p.Total)}</strong>
        </span>
        <span>
          次日為{roles[k]}
          <strong>
            {num(p.Hit[k])} / {num(p.Known)}
          </strong>
        </span>
        <span>
          同股同年等頻期望<strong>{num(p.Expected[k], 1)}</strong>
        </span>
        <span>
          命中股票<strong>{num(p.Stocks[k])}</strong>
        </span>
      </div>
      <p>
        提前 2–5 日 {num(p.Early[k])} / {num(p.Full5)}　同日 {num(p.Same[k])}
        　晚一日 {num(p.Late[k])}　次日缺報或越界 {num(p.Total - p.Known)}
      </p>
      <p>
        2013–2017 各年提前一日命中　
        {p.Years.map((y) => num(y[k])).join("　·　")}
      </p>
      {k === 2 && (
        <p>
          停滯起算 20 日　
          {p.Fate.map((n, i) => fates[i] + " " + num(n)).join("　")}
        </p>
      )}
      <article>
        <h3>{roles[k]}前後 · 指標均值差</h3>
        <small>
          相對其他股日，單位為全期標準差。零日是事件日，橫軸採固定觀察位置。
        </small>
        <Profile data={d.Profile} />
      </article>
      <FamilyEvidence id={id} d={d} to={to} />
      <details>
        <summary>相鄰參數</summary>
        {d.Nearby?.length ? (
          <Table heads={["參數", "命中", "可觀察", "同頻期望"]}>
            {d.Nearby.map((b) => (
              <tr key={b.Feature.Column}>
                <td>
                  <Link to={to({ col: b.Feature.Column, page: undefined })}>
                    {label(b.Feature)}
                  </Link>
                </td>
                <td>{num(b.Hit)}</td>
                <td>{num(b.N)}</td>
                <td>{num(b.Expected, 1)}</td>
              </tr>
            ))}
          </Table>
        ) : (
          <p>固定指標，沒有週期參數。</p>
        )}
      </details>
      <article>
        <h3>提前一天 · 跨股精準案例</h3>
        <p>
          按事件日可成交開盤與還原收盤的距離排序。點股票看前後行情，點訊號日反查其他指標。
        </p>
        {d.Cases.length ? (
          <Pivots items={d.Cases} to={to} />
        ) : (
          <p>沒有符合條件的可核對案例。</p>
        )}
        <h3>同訊號反例</h3>
        <small>
          {
            [
              "次日不是低點，往後 60 日未再漲 20%。",
              "次日不是峰值，往後 20 日未跌 5%。",
              "次日創高但未列為停滯首日，20 日內再漲 5%。",
            ][k]
          }
        </small>
        {d.Counter ? (
          <Pivots items={[d.Counter]} to={to} />
        ) : (
          <p>沒有可核對的反例。</p>
        )}
      </article>
    </>
  );
}

const status: Record<string, string> = {
  observed: "",
  gap: "缺報",
  outside: "訓練期外",
  warmup: "暖機不足",
};
function TracePanel({ d, to, way }: { d: Trace; to: To; way: number }) {
  return (
    <article>
      <header>
        <h3>
          {d.Symbol}　{d.Anchor} 前後
        </h3>
        <Link to={link(1, d.Step)}>第一階段原始波段 ↗</Link>
      </header>
      <Table
        heads={["相對日", "日期", "還原收盤", "指標值", "轉換", "當日標記"]}
      >
        {d.Positions.map((x) => (
          <tr key={x.Offset} data-center={x.Offset === 0}>
            <td>{day(x.Offset)}</td>
            <td>
              {x.Date && x.Price != null ? (
                <Link
                  to={to({
                    view: "match",
                    sym: d.Symbol,
                    date: x.Date,
                    fam: undefined,
                    page: undefined,
                  })}
                >
                  {x.Date}
                </Link>
              ) : (
                x.Date || "—"
              )}
            </td>
            <td>{num(x.Price, 4)}</td>
            <td>{num(x.Value, 5)}</td>
            <td>{cr(x.Trigger)}</td>
            <td>{status[x.Status] || roleNames(x.Role)}</td>
          </tr>
        ))}
      </Table>
      <small>↑ 轉為成立　↓ 轉為不成立　· 狀態持續　— 無法判定</small>
      <h3>
        {d.Symbol} 全期{ways[way]} · {num(d.Total)} 次
      </h3>
      <Pivots items={d.Events} to={to} />
      <Page from={d.From} n={d.Total} keyName="page" to={to} />
    </article>
  );
}
function Matches({
  d,
  to,
  way,
  coverage,
  fam,
}: {
  d: Match;
  to: To;
  way: number;
  coverage: Coverage;
  fam: number;
}) {
  const [, go] = useSearchParams();
  return (
    <>
      <header>
        <h3>
          {d.Symbol}　{d.Date}
        </h3>
        <Link to={link(1, d.Step)}>查看原始波段 ↗</Link>
      </header>
      <p>
        當日 {roleNames(d.Role)}　次日{" "}
        {d.NextKnown ? roleNames(d.Next) : "缺報或越界"}
      </p>
      <div className="uFields">
        <Select
          label="指標"
          value={fam + 1}
          items={["全部指標", ...coverage.Names]}
          set={(n) =>
            go(to({ fam: n === 0 ? undefined : n - 1, page: undefined }))
          }
        />
        <Select
          label="訊號"
          items={ways}
          value={way}
          set={(v) => go(to({ way: v, page: undefined }))}
        />
      </div>
      <details>
        <summary>各指標的狀態分布</summary>
        <Table heads={["指標", ...ways, "持續", "無法判定"]}>
          {d.Count.map((a, i) => (
            <tr key={i}>
              <td>
                <Link to={to({ fam: i, page: undefined })}>
                  {coverage.Names[i]}
                </Link>
              </td>
              {a.map((n, j) => (
                <td key={j}>{num(n)}</td>
              ))}
            </tr>
          ))}
        </Table>
      </details>
      <Page from={d.From} n={d.Total} to={to} keyName="page" />
      {d.Rows.length > 0 ? (
        <Table heads={["指標與參數", "判斷條件", "查看事件"]}>
          {d.Rows.map((f) => (
            <tr key={f.Column}>
              <td>
                <Link
                  to={to({ view: "column", col: f.Column, page: undefined })}
                >
                  {label(f)}
                </Link>
              </td>
              <td>{f.State}</td>
              <td>
                {roles.map((r, i) => (
                  <Link
                    className="rx-event"
                    key={i}
                    to={to({
                      view: "column",
                      col: f.Column,
                      role: i,
                      page: undefined,
                    })}
                  >
                    {r}
                  </Link>
                ))}
              </td>
            </tr>
          ))}
        </Table>
      ) : (
        <p>這個範圍沒有轉換訊號。</p>
      )}
    </>
  );
}
const known = (f: number[]) => f[0] + f[1] + f[2];
const pairs = ["突破前高／跌破前低", "上穿／下穿均線", "進入／離開排名上半部"];
function ScalePanel({ d, to }: { d: Scale; to: To }) {
  const t = d.scale;
  return (
    <>
      <h3>{t.Period} 日 · 60 日內先漲 20% 或先跌 10%</h3>
      <p>
        從次一可買開盤起算，收盤先達門檻即計入。比例只含能判定的股日。對照為同股同年等頻期望。
      </p>
      <Table
        heads={[
          "訊號",
          "股日",
          "可判定",
          "先漲",
          "漲幅對照",
          "先跌",
          "跌幅對照",
          "皆未達",
          "不足",
          "延後",
          "無可買日",
          "限價待核",
        ]}
      >
        {t.Rows.map((c, k) => {
          const n = known(c.Future);
          return (
            <tr key={k}>
              <td>{d.shapes[k]}</td>
              <td>{num(c.N)}</td>
              <td>{num(n)}</td>
              <td>{rate(c.Future[0], n)}</td>
              <td>{rate(c.RandomUp, n)}</td>
              <td>{rate(c.Future[1], n)}</td>
              <td>{rate(c.RandomDown, n)}</td>
              <td>{num(c.Future[2])}</td>
              <td>{num(c.Future[3])}</td>
              <td>{num(c.Delayed)}</td>
              <td>{num(c.NoFill)}</td>
              <td>{num(c.Flagged)}</td>
            </tr>
          );
        })}
      </Table>
      {t.Controls && (
        <details>
          <summary>完整 60 日 · 同股同年及同日對照</summary>
          <p>
            僅對照次日可買、限價已核對且隨後 60
            日報價完整的樣本。分別按股票與年份、訊號日期配對。兩者各自按訊號次數加權。
          </p>
          <Table
            heads={[
              "條件",
              "訊號年",
              "完整股日",
              "先漲 20%",
              "同股同年 ↑",
              "同日 ↑",
              "先跌 10%",
              "同股同年 ↓",
              "同日 ↓",
            ]}
          >
            {t.Controls.flatMap((z, k) =>
              [z, ...z.Years].map((p, i) => {
                const m = known(p.Counts);
                return (
                  <tr key={k + "-" + i} data-center={i === 0}>
                    <td>{d.shapes[k + 1]}</td>
                    <td>{i ? 2012 + i : "全期"}</td>
                    <td>{num(m)}</td>
                    {[0, 1].flatMap((j) =>
                      [p.Counts, p.StockYear, p.Date].map((a, g) => (
                        <td key={j + "-" + g}>{rate(a[j], m)}</td>
                      )),
                    )}
                  </tr>
                );
              }),
            )}
          </Table>
        </details>
      )}
      <details>
        <summary>前後次序、逐年表與次日轉折</summary>
        <p>
          先後指最近 1–5
          個市場交易日。收高指收盤在當天高低區間上半。逐年欄為先漲／先跌占可判定股日的比例。
        </p>
        <Table
          heads={[
            "條件",
            "股票",
            "次日有報價",
            ...roles.map((r) => r + "／期望"),
            "2013",
            "2014",
            "2015",
            "2016",
            "2017",
          ]}
        >
          {t.Rows.map((c, k) => (
            <tr key={k}>
              <td>{d.shapes[k]}</td>
              <td>{num(c.Stocks)}</td>
              <td>{num(c.Next)}</td>
              {c.Hits.map((j, i) => (
                <td key={i}>
                  {num(j)} / {num(c.Expected[i], 1)}
                </td>
              ))}
              {c.ByYear.map((a, i) => (
                <td key={i}>
                  {rate(a[0], known(a))} / {rate(a[1], known(a))}
                </td>
              ))}
            </tr>
          ))}
        </Table>
      </details>
      <h3>回看同一波段的兩端</h3>
      <p>
        兩端各取前 1 日到後 5
        日內的首次訊號。捕捉比例用兩次可成交開盤價差除以該波段的收盤價差。這是事後配對，未扣成本，不能當回測報酬。
      </p>
      <Table
        heads={[
          "配對",
          "總段數",
          "兩端出現",
          "低點前",
          "峰值前",
          "跨缺口",
          "可核對",
          "下四分位",
          "中位",
          "上四分位",
        ]}
      >
        {t.Captures.map((c, i) => (
          <tr key={i}>
            <td>{pairs[i]}</td>
            {[
              c.Seen,
              c.Paired,
              c.BeforeStart,
              c.BeforePeak,
              c.Interrupted,
              c.Clean,
            ].map((x, j) => (
              <td key={j}>{num(x)}</td>
            ))}
            {[c.Q1, c.Median, c.Q3].map((x, j) => (
              <td key={j}>{c.Clean ? pp(x) : "—"}</td>
            ))}
          </tr>
        ))}
      </Table>
      {t.Captures.map((c, i) =>
        c.Best?.length ? (
          <details key={i}>
            <summary>{pairs[i]} · 跨股案例</summary>
            <Table
              heads={[
                "股票",
                "低點",
                "峰值",
                "訊號一",
                "可買日",
                "開盤距低點",
                "訊號二",
                "可賣日",
                "開盤距峰值",
                "捕捉比例",
                "最深逆向",
              ]}
            >
              {c.Best.map((b) => (
                <tr key={b.Symbol}>
                  <td>{b.Symbol}</td>
                  <td>{b.Low}</td>
                  <td>{b.High}</td>
                  <td>
                    <Link
                      to={to({
                        view: "match",
                        sym: b.Symbol,
                        date: b.InSignal,
                        way: 0,
                        fam: undefined,
                        page: undefined,
                      })}
                    >
                      {b.InSignal}
                    </Link>
                  </td>
                  <td>{b.InAt}</td>
                  <td>{pp(b.InDistance)}</td>
                  <td>
                    <Link
                      to={to({
                        view: "match",
                        sym: b.Symbol,
                        date: b.OutSignal,
                        way: 1,
                        fam: undefined,
                        page: undefined,
                      })}
                    >
                      {b.OutSignal}
                    </Link>
                  </td>
                  <td>{b.OutAt}</td>
                  <td>{pp(b.OutDistance)}</td>
                  <td>{pp(b.Fraction)}</td>
                  <td>{pp(b.Against)}</td>
                </tr>
              ))}
            </Table>
          </details>
        ) : null,
      )}
    </>
  );
}

const buckets = [
  "均線上、排名上半",
  "均線上、排名下半",
  "均線下、排名上半",
  "均線下、排名下半",
  "條件不足",
];
function Stalls({
  data,
  days,
  level,
  to,
}: {
  data: Stall[];
  days: number;
  level: number;
  to: To;
}) {
  const win = data.find((x) => x.Days === days && x.Level === level);
  const [, go] = useSearchParams();
  const fields = (
    list: number[],
    name: string,
    value: number,
    key: string,
    suffix: string,
  ) => (
    <label>
      {name}
      <select value={value} onChange={(e) => go(to({ [key]: e.target.value }))}>
        {[...new Set(list)].map((x) => (
          <option key={x} value={x}>
            {x}
            {suffix}
          </option>
        ))}
      </select>
    </label>
  );
  return (
    <>
      <div className="uFields">
        {fields(
          data.map((x) => x.Days),
          "從新高起觀察",
          days,
          "days",
          " 日",
        )}
        {fields(
          data.map((x) => x.Level),
          "突破幅度",
          level,
          "level",
          "%",
        )}
      </div>
      {win ? (
        <>
          <div className="uMetrics">
            {[win.Highs, win.Breakout, win.Stall, win.Unknown].map((n, i) => (
              <span key={i}>
                {["新高股日", "突破", "確認停滯", "未能判定"][i]}
                <strong>{num(n)}</strong>
              </span>
            ))}
          </div>
          <h3>確認停滯後的 20 個交易日</h3>
          <p>確認日用 {days} 日均線與漲幅排名分組。比例分母排除後續不足。</p>
          <Table
            heads={[
              "確認日狀態",
              "可判定",
              "先漲 10%",
              "占比 ↑",
              "先跌 10%",
              "占比 ↓",
              "皆未達",
              "不足",
            ]}
          >
            {win.Outcome.map((v, i) => (
              <tr key={i}>
                <td>{buckets[i]}</td>
                <td>{num(known(v))}</td>
                <td>{num(v[0])}</td>
                <td>{rate(v[0], known(v))}</td>
                <td>{num(v[1])}</td>
                <td>{rate(v[1], known(v))}</td>
                <td>{num(v[2])}</td>
                <td>{num(v[3])}</td>
              </tr>
            ))}
          </Table>
        </>
      ) : (
        <p role="alert">沒有這個觀察期間或幅度。</p>
      )}
      <details>
        <summary>全部 63 組</summary>
        <Table heads={["觀察期", "幅度", "突破", "停滯", "不足"]}>
          {data.map((v) => (
            <tr key={v.Days + "-" + v.Level} data-center={v === win}>
              <td>
                <Link to={to({ days: v.Days, level: v.Level })}>
                  {v.Days} 日
                </Link>
              </td>
              <td>{v.Level}%</td>
              <td>{num(v.Breakout)}</td>
              <td>{num(v.Stall)}</td>
              <td>{num(v.Unknown)}</td>
            </tr>
          ))}
        </Table>
      </details>
    </>
  );
}
export function Reverse({
  id,
  coverage: c,
}: {
  id: number;
  coverage: Coverage;
}) {
  const [url, go] = useSearchParams();
  const view = url.get("view") || "column";
  const val = (k: string, v: number) => (url.has(k) ? Number(url.get(k)) : v);
  const col = val("col", 495),
    role = val("role", 0),
    way = val("way", 0),
    n = val("n", 20),
    page = val("page", 0);
  const sym = url.get("sym") || "",
    date = url.get("date") || "",
    fam = val("fam", -1);
  const to: To = (changes) => {
    const u = new URLSearchParams(url);
    u.delete("step");
    u.delete("offset");
    for (const [k, v] of Object.entries(changes))
      if (v == null) u.delete(k);
      else u.set(k, String(v));
    return "?" + u.toString();
  };
  const a = useEvidence<Column>(
    id,
    { view: "column", column: col, role, way },
    view === "column",
  );
  const b = useEvidence<Trace>(
    id,
    {
      view: "trace",
      column: col,
      role,
      way,
      symbol: sym,
      date,
      from: page,
      limit: 25,
    },
    view === "column" && !!sym && !!date,
  );
  const m = useEvidence<Match>(
    id,
    {
      view: "match",
      family: fam >= 0 ? fam : undefined,
      symbol: sym,
      date,
      way,
      from: page,
      limit: 25,
    },
    view === "match" && !!sym && !!date,
  );
  const s = useEvidence<Scale>(id, { view: "scale", n }, view === "scale");
  const h = useEvidence<Stall[]>(id, { view: "stalls" }, view === "stalls");
  return (
    <div className="rx">
      <div className="uMetrics">
        <span>
          訓練期
          <strong>
            {c.From.slice(0, 4)}–{c.To.slice(0, 4)}
          </strong>
        </span>
        <span>
          股票<strong>{num(c.Stocks)}</strong>
        </span>
        <span>
          參數組合<strong>{num(c.Parameters)}</strong>
        </span>
        <span>
          指標欄<strong>{num(c.Columns)}</strong>
        </span>
        <Link to={link(c.SourceRun)}>原始波段 #{c.SourceRun} ↗</Link>
      </div>
      <nav aria-label="反查方式">
        {Object.entries(modes).map(([key, name]) => (
          <Link
            key={key}
            to={to({ view: key, page: undefined })}
            aria-current={view === key ? "page" : undefined}
            className={view === key ? "chosen" : ""}
          >
            {name}
          </Link>
        ))}
      </nav>
      {view === "column" && (
        <Filter
          id={col}
          key={[col, role, way].join("-")}
          to={to}
          coverage={c}
          role={role}
          way={way}
        />
      )}
      {(view === "match" || view === "column") && (
        <>
          {view === "column" && <h3>個股追蹤</h3>}
          <Dates
            key={sym + date}
            sym={sym}
            date={date}
            onSubmit={(sym, date) => go(to({ sym, date, page: undefined }))}
          />
        </>
      )}
      {view === "column" && (
        <>
          {sym && date && (
            <>
              <Link
                to={to({ sym: undefined, date: undefined, page: undefined })}
              >
                收起個股
              </Link>
              <Result
                q={b}
                show={(data) => <TracePanel d={data} to={to} way={way} />}
              />
            </>
          )}
          <Result
            q={a}
            show={(data) => <ColumnPanel id={id} d={data} to={to} />}
          />
        </>
      )}
      {view === "match" && (
        <Result
          q={m}
          show={(data) => (
            <Matches d={data} to={to} fam={fam} coverage={c} way={way} />
          )}
        />
      )}
      {view === "scale" && (
        <>
          <form
            className="uFields"
            key={n}
            onSubmit={(e) => {
              e.preventDefault();
              go(to({ n: Number(new FormData(e.currentTarget).get("n")) }));
            }}
          >
            <label>
              週期
              <input
                required
                min={2}
                max={240}
                name="n"
                type="number"
                defaultValue={n}
              />
            </label>
            <button>比較條件</button>
          </form>
          <Result q={s} show={(data) => <ScalePanel d={data} to={to} />} />
        </>
      )}
      {view === "stalls" && (
        <Result
          q={h}
          show={(data) => (
            <Stalls
              data={data}
              days={val("days", 20)}
              level={val("level", 5)}
              to={to}
            />
          )}
        />
      )}
      <details>
        <summary>來源與計數</summary>
        <p>
          {c.From} 至 {c.To}　{num(c.Quoted)}{" "}
          個股日。各角色同股同日計一次，跨角色可重疊。
          {c.Roles.map((r, i) => roles[i] + " " + num(r)).join("　")}。
        </p>
        <p>
          這些轉折為事後標記。偏差與後續變化以次日還原收盤為基準，開盤只檢查最小成交量與鎖停，未模擬帳戶或扣成本。
        </p>
        <small>資料指紋　{c.Archive}</small>
      </details>
    </div>
  );
}
