import { useEffect, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { Editor, Field } from "./Editor";
import {
  initial,
  request,
  kinds,
  states,
  pct,
  link,
  roles,
  type Run,
  type Row,
  type Note,
  type Spec,
} from "./model";
import { Analysis } from "./Analysis";
import { useRouteTabScroll } from "../../shared/lib/keepAlive";
import "./universe.css";

const tabs = {
  home: "研究總覽",
  events: "價格事件探索",
  portfolio: "交易方案研究",
  method: "研究方法驗證",
  records: "研究紀錄",
  products: "邏輯成品庫",
  analysis: "回測與分析",
};
const words = (s: string) => s.split(/[,，\s]+/).filter(Boolean);
const sourceNames = {
  "finmind-tw": "台股歷史",
  "finmind-us": "美股歷史",
  twse: "上市整批",
  tpex: "上櫃整批",
  massive: "美股整批",
  alpaca: "美股備援",
};
type Summary = {
  run: Run;
  states: Record<string, number>;
  candidate?: number;
  best?: any;
  remaining: number;
};
function Performance({ s }: { s: any }) {
  const p = s?.Performance;
  if (p)
    return (
      <div className="uMetrics">
        <span>
          超額年化<strong>{pct(p.Excess, " pp")}</strong>
        </span>
        <span>
          年化<strong>{pct(p.Annual)}</strong>
        </span>
        <span>
          最大回撤<strong>{pct(p.Drawdown)}</strong>
        </span>
        <span>
          {p.Benchmark} 年化<strong>{pct(p.Reference)}</strong>
        </span>
        <span>
          成交<strong>{p.Trades}</strong>
        </span>
      </div>
    );
  if (s?.Events)
    return (
      <div className="uMetrics">
        {Object.entries({
          觸發: s.Events.Triggers,
          事件: s.Events.Opportunities,
          命中: s.Events.Hits,
          隨機命中: s.Events.RandomHits,
          窗口不足: s.Events.Incomplete,
        }).map(([k, v]) => (
          <span key={k}>
            {k}
            <strong>{String(v)}</strong>
          </span>
        ))}
      </div>
    );
  if (s?.window)
    return (
      <>
        {["train", "validation", "test"].map(
          (k, i) =>
            s[k] && (
              <article key={k}>
                {["訓練", "驗證", "測驗"][i]}　{s[k].Period}
                <Performance s={s[k]} />
              </article>
            ),
        )}
      </>
    );
  return (
    <p>
      {s?.Error ??
        s?.error ??
        (s?.reason && s?.rows === 0
          ? s.symbol + " · " + s.reason
          : s?.manifest
            ? s.source + " · " + s.rows + " 列 · " + s.gaps + " 缺口"
            : s?.symbol)}
    </p>
  );
}
function title(r: Run) {
  return (
    "#" +
    r.ID +
    "　" +
    kinds[r.Kind] +
    "　" +
    states[r.Status] +
    "　" +
    r.Done +
    " / " +
    r.Total
  );
}
export function Universe() {
  const [url, go] = useSearchParams();
  useRouteTabScroll("/universe", url.toString());
  const tab = url.get("tab") ?? "home",
    id = Number(url.get("run")),
    step = url.has("step") ? Number(url.get("step")) : undefined,
    offset = Number(url.get("offset")) || 0;
  const [axis, setAxis] = useState("");
  const [spec, setSpec] = useState(initial),
    [err, error] = useState(""),
    [busy, setBusy] = useState(false);
  const [base, setBase] = useState(0);
  const [feed, setFeed] = useState({
    Source: "finmind-tw",
    Symbol: "",
    Date: "",
    End: "",
  });
  const [dataset, choose] = useState({ Runs: "", Symbols: "", Benchmark: "" });
  const [method, windowSpec] = useState({
    Source: 0,
    Selection: "excess",
    Windows: [
      {
        TrainStart: "",
        TrainEnd: "",
        ValidationStart: "",
        ValidationEnd: "",
        TestStart: "",
        TestEnd: "",
      },
    ],
  });
  const [draft, write] = useState(""),
    [kind, tag] = useState("假設");
  const [quote, estimate] = useState<Run>();
  const [revision, refresh] = useState(0);
  const [directory, setDirectory] = useState("");
  const daily = useQuery({
    queryKey: ["universe-daily", revision],
    queryFn: () => request<{ Source: string; Enabled: boolean }[]>("/daily"),
    enabled: tab === "home",
    retry: false,
  });
  const before = url.get("before") || "";
  const history = useQuery({
    queryKey: ["universe", revision, before, tab],
    queryFn: () =>
      request<Run[]>(
        "/runs?before=" +
          before +
          "&kind=" +
          (tab === "products" ? "product" : tab === "analysis" ? "replay" : ""),
      ),
    retry: false,
  });
  const path = "/runs/" + id;
  const summary = useQuery({
    queryKey: ["u-summary", id, revision],
    queryFn: () => request<Summary>(path + "/summary"),
    enabled: id > 0,
    retry: false,
  });
  const results = useQuery({
    queryKey: ["u-rows", id, offset, step, revision],
    queryFn: () =>
      request<{ rows: Row[] }>(
        path +
          "/results?" +
          (step == null
            ? "offset=" + offset
            : "detail=1&limit=1&offset=" + step),
      ),
    enabled: id > 0,
    retry: false,
  });
  const notes = useQuery({
    queryKey: ["u-notes", id, revision],
    queryFn: () => request<Note[]>(path + "/notes"),
    enabled: id > 0,
    retry: false,
  });
  const r = summary.data?.run,
    rows = history.data ?? [];
  const params = Object.keys(results.data?.rows[0]?.summary?.Params ?? {});
  const key = params.includes(axis) ? axis : params[0];
  const plotted = (results.data?.rows ?? []).filter(
    (x) => x.summary?.Performance && x.summary?.Params?.[key] != null,
  );
  const selected = step == null ? null : results.data?.rows[0]?.summary;
  const fork = () =>
    act(async () => {
      const src = await request<{ input: Spec }>(path + "?input=1");
      const next = src.input;
      next.Search = {
        ...next.Search,
        Method: "custom",
        Custom: [selected.Index],
        Budget: 1,
      };
      setSpec(next);
      setBase(id);
      go({ tab: r!.Kind });
    });
  const useSignal = () =>
    act(async () => {
      const src = await request<{ input: Spec }>(path + "?input=1");
      const next = src.input;
      for (const [path, v] of Object.entries(selected.Params ?? {})) {
        const keys = path.split("."),
          k = keys.pop()!;
        keys.reduce((o, k) => o[k], next.Trial as any)[k] = v;
      }
      next.Search = {
        ...next.Search,
        Method: "full",
        Axes: [],
        Custom: [],
        Budget: 0,
      };
      next.Trial.Plan.Routes[0].Model.Engines[0].Factors[0].Entry =
        next.Trial.Event.Trigger;
      next.Role = "train";
      setSpec(next);
      setBase(0);
      go({ tab: "portfolio" });
    });
  useEffect(() => {
    estimate(undefined);
    error("");
  }, [tab, spec, feed, method, id, step]);
  async function act(fn: () => Promise<void>) {
    if (busy) return;
    setBusy(true);
    error("");
    try {
      await fn();
      refresh((x) => x + 1);
    } catch (e) {
      error(e instanceof Error ? e.message : String(e));
    } finally {
      setBusy(false);
    }
  }
  const preview = (name: string, input: any, parent = 0) =>
    act(async () => {
      const result = await request<Run>("/estimate", {
        Kind: name,
        Parent: parent,
        Input: input,
      });
      estimate(result);
    });
  const control = (n: number, op: string) =>
    act(async () => {
      const result = await request<Run>("/runs/" + n + "/" + op, {});
      estimate(undefined);
      go(link(result.ID));
    });
  const load = (n: number) =>
    act(async () => {
      const response = await request<{ run: Run; input: Spec }>(
        "/runs/" + n + "?input=1",
      );
      setBase(n);
      setSpec(response.input);
      go({ tab: response.run.Kind });
    });
  const nav = (k: string) => "/universe?tab=" + k;
  const warning =
    err ||
    [history, summary, results, notes].find((x) => x.error)?.error?.message;
  function listRows(items: Run[]) {
    return (
      <section>
        <header>
          <h3>{tabs[tab as keyof typeof tabs]}</h3>
          <button onClick={() => refresh((v) => v + 1)}>更新</button>
        </header>
        {items.length === 0 ? (
          <p>尚無紀錄</p>
        ) : (
          items.map((t) => (
            <Link key={t.ID} className="uRow" to={link(t.ID)}>
              <b>#{t.ID}</b>
              <span>{kinds[t.Kind]}</span>
              <span>{states[t.Status]}</span>
              <span>
                {t.Done} / {t.Total}
              </span>
              <small>{new Date(t.UpdatedAt).toLocaleString()}</small>
            </Link>
          ))
        )}
        {items.length === 50 && (
          <Link to={nav(tab) + "&before=" + items[49].ID}>下一頁</Link>
        )}
      </section>
    );
  }
  const isStudy = tab === "portfolio" || tab === "events";
  return (
    <main className="universe">
      <header>
        <h2>全市場個股研究</h2>
        <small>美股　／　台股</small>
      </header>
      <nav>
        {Object.entries(tabs).map(([k, v]) => (
          <Link key={k} className={k === tab ? "chosen" : ""} to={nav(k)}>
            {v}
          </Link>
        ))}
      </nav>
      {warning && <p role="alert">{warning}</p>}
      {tab === "home" && (
        <>
          <div className="uSky">
            <div>
              <small>研究足跡</small>
              <h2>
                {rows.filter((x) => x.Status === "completed").length} 筆已完成
              </h2>
              <p>最近 {rows.length} 筆研究</p>
              <Link to={nav("events")}>探索價格事件 →</Link>
            </div>
            <svg viewBox="-180 -100 360 200">
              {[36, 64, 92, 122, 151].map((x) => (
                <ellipse
                  key={x}
                  rx={x}
                  ry={x * 0.57}
                  stroke="#5376a6"
                  opacity=".45"
                  fill="none"
                />
              ))}
              {rows.map((t, i) => {
                const a = 2.4 * i;
                const radius = 36 + 29 * (i % 5);
                return (
                  <Link key={i} to={link(t.ID)}>
                    <circle
                      cx={Math.cos(a) * radius}
                      cy={Math.sin(a) * radius * 0.57}
                      r={4}
                      fill={t.Status === "completed" ? "#63e8c9" : "#eac288"}
                    >
                      <title>{title(t)}</title>
                    </circle>
                  </Link>
                );
              })}
            </svg>
          </div>
          <section>
            <h3>取得行情</h3>
            <div className="uActions">
              {(["twse", "tpex", "nasdaq"] as const).map((src) => (
                <button
                  disabled={busy}
                  key={src}
                  onClick={() =>
                    act(async () => {
                      const d = await request<{
                        Source: string;
                        Market: string;
                        Date: string;
                        Symbols: string[];
                        Unclassified?: string[];
                      }>("/directory/" + src);
                      setDirectory(
                        d.Source +
                          " " +
                          d.Date +
                          " 固定名冊 · " +
                          d.Symbols.length +
                          " 檔 · 待辨識 " +
                          (d.Unclassified?.length ?? 0) +
                          " 檔 · 含倖存者偏差",
                      );
                      setFeed({
                        ...feed,
                        Source: d.Market === "US" ? "finmind-us" : "finmind-tw",
                        Symbol: d.Symbols.join(","),
                      });
                      choose({
                        ...dataset,
                        Symbols: d.Symbols.map((x) => d.Market + "/" + x).join(
                          ",",
                        ),
                      });
                    })
                  }
                >
                  帶入
                  {src === "twse"
                    ? "上市"
                    : src === "tpex"
                      ? "上櫃"
                      : "美股普通股名稱匹配"}
                  名冊
                </button>
              ))}
            </div>
            {directory && <p>{directory}</p>}
            <div className="uActions">
              {(["twse", "tpex", "massive"] as const).map((source) => {
                const enabled = daily.data?.some(
                  (x) => x.Source === source && x.Enabled,
                );
                return (
                  <button
                    key={source}
                    disabled={busy || !daily.data}
                    aria-pressed={!!enabled}
                    className={enabled ? "chosen" : ""}
                    onClick={() =>
                      act(async () => {
                        await request("/daily", {
                          Source: source,
                          Enabled: !enabled,
                        });
                      })
                    }
                  >
                    {sourceNames[source]} · 每日更新{enabled ? "已開" : "已關"}
                  </button>
                );
              })}
            </div>
            <div className="uFields">
              <Field
                label="來源"
                value={feed.Source}
                choices={sourceNames}
                set={(v) => setFeed({ ...feed, Source: v })}
              />
              <label>
                交易日
                <input
                  type="date"
                  value={feed.Date}
                  onChange={(e) => setFeed({ ...feed, Date: e.target.value })}
                />
              </label>
              {["finmind-us", "finmind-tw", "alpaca"].includes(feed.Source) && (
                <>
                  <label>
                    結束
                    <input
                      type="date"
                      value={feed.End}
                      onChange={(e) =>
                        setFeed({ ...feed, End: e.target.value })
                      }
                    />
                  </label>
                  <Field
                    label="股票代號"
                    value={feed.Symbol}
                    set={(v) => setFeed({ ...feed, Symbol: v })}
                  />
                </>
              )}
              <button
                disabled={busy}
                onClick={() =>
                  preview("fetch", {
                    Directory: directory,
                    Requests: ["finmind-us", "finmind-tw", "alpaca"].includes(
                      feed.Source,
                    )
                      ? words(feed.Symbol).map((Symbol) => ({
                          ...feed,
                          Symbol,
                        }))
                      : [{ Source: feed.Source, Date: feed.Date }],
                  })
                }
              >
                預估下載
              </button>
            </div>
          </section>
          {listRows(rows)}
        </>
      )}
      {isStudy && (
        <>
          <section>
            <header>
              <h3>{base ? "沿用 #" + base : "建立研究"}</h3>
              <button
                onClick={() => {
                  setBase(0);
                  setSpec(initial());
                }}
              >
                新設定
              </button>
            </header>
            <div className="uFields">
              {(["Runs", "Symbols", "Benchmark"] as const).map((k, i) => (
                <Field
                  key={k}
                  label={
                    [
                      "行情工作編號",
                      "股票（TW/2330,US/AAPL）",
                      "基準代號（TW/0050）",
                    ][i]
                  }
                  value={dataset[k]}
                  set={(v) => choose({ ...dataset, [k]: v })}
                />
              ))}
              <button
                disabled={busy}
                onClick={() =>
                  act(async () => {
                    const data = await request<Partial<Spec>>("/dataset", {
                      Runs: words(dataset.Runs).map(Number),
                      Symbols: words(dataset.Symbols),
                      Benchmark: dataset.Benchmark,
                    });
                    const next = structuredClone(spec);
                    next.Trial.Plan.Benchmark = dataset.Benchmark;
                    setSpec({ ...next, ...data });
                  })
                }
              >
                帶入行情
              </button>
            </div>
          </section>
          <Editor
            key={base}
            spec={spec}
            set={setSpec}
            events={tab === "events"}
          />
          <footer>
            <button
              className="chosen"
              disabled={busy}
              onClick={() =>
                preview(
                  tab,
                  tab === "events" ? { ...spec, Role: "train" } : spec,
                  base,
                )
              }
            >
              預估研究
            </button>
          </footer>
        </>
      )}
      {tab === "method" && (
        <section>
          <h3>固定方法逐期重新尋優</h3>
          <div className="uFields">
            <Field
              label="訓練研究編號"
              value={method.Source}
              set={(v) => windowSpec({ ...method, Source: v })}
            />
            <Field
              label="選法"
              choices={{ excess: "超額年化", drawdown: "最大回撤" }}
              value={method.Selection}
              set={(v) => windowSpec({ ...method, Selection: v })}
            />
          </div>
          {method.Windows.map((w, i) => (
            <article key={i} className="uFields">
              {Object.entries(w).map(([k, v], j) => (
                <label key={k}>
                  {
                    [
                      "訓練始",
                      "訓練末",
                      "驗證始",
                      "驗證末",
                      "測驗始",
                      "測驗末",
                    ][j]
                  }
                  <input
                    type="date"
                    value={v}
                    onChange={(e) =>
                      windowSpec({
                        ...method,
                        Windows: method.Windows.map((x, n) =>
                          i === n ? { ...x, [k]: e.target.value } : x,
                        ),
                      })
                    }
                  />
                </label>
              ))}
              {i > 0 && (
                <button
                  onClick={() =>
                    windowSpec({
                      ...method,
                      Windows: method.Windows.filter((_, j) => i !== j),
                    })
                  }
                >
                  移除
                </button>
              )}
            </article>
          ))}
          <button
            onClick={() =>
              windowSpec({
                ...method,
                Windows: [...method.Windows, { ...method.Windows[0] }],
              })
            }
          >
            新增一期
          </button>
          <button disabled={busy} onClick={() => preview("method", method)}>
            預估驗證
          </button>
        </section>
      )}
      {["records", "products", "analysis"].includes(tab) &&
        !id &&
        listRows(rows)}
      {id > 0 && r && (
        <>
          <section>
            <header>
              <h3>{title(r)}</h3>
              <button onClick={() => refresh((v) => v + 1)}>更新</button>
            </header>
            {r.Message && <p role="alert">{r.Message}</p>}
            <div className="uActions">
              {r.Parent > 0 && (
                <Link to={link(r.Parent)}>來源 #{r.Parent}</Link>
              )}
              {["portfolio", "events"].includes(r.Kind) && (
                <button onClick={() => load(id)}>還原設定</button>
              )}
              {r.Status === "estimated" && (
                <button disabled={busy} onClick={() => control(id, "start")}>
                  開始
                </button>
              )}
              {["paused", "failed"].includes(r.Status) && (
                <button disabled={busy} onClick={() => control(id, "resume")}>
                  接續
                </button>
              )}
              {["queued", "running"].includes(r.Status) && (
                <button disabled={busy} onClick={() => control(id, "pause")}>
                  暫停
                </button>
              )}
              <button
                onClick={() =>
                  act(async () =>
                    navigator.clipboard.writeText(
                      "QuantSaaS /universe R" +
                        id +
                        (step != null ? "/C" + step : ""),
                    ),
                  )
                }
              >
                複製給 AI
              </button>
              {step != null && (
                <Link to={link(id, undefined, offset)}>返回候選</Link>
              )}
            </div>
            <p>
              {Object.entries(summary.data?.states ?? {})
                .map(([k, n]) => states[k] + " " + n)
                .join("　")}
              　未計算 {summary.data?.remaining}
            </p>
            {step == null && summary.data?.best && (
              <article>
                <Link to={link(id, summary.data.candidate)}>
                  首選 C{summary.data.candidate}
                </Link>
                <Performance s={summary.data.best} />
              </article>
            )}
            {step == null && plotted.length > 0 && (
              <article>
                <header>
                  <h3>參數地形 · 本頁超額年化</h3>
                  <select value={key} onChange={(e) => setAxis(e.target.value)}>
                    {params.map((p) => (
                      <option key={p}>{p}</option>
                    ))}
                  </select>
                </header>
                {[...plotted]
                  .sort(
                    (a, b) =>
                      Number(a.summary.Params[key]) -
                      Number(b.summary.Params[key]),
                  )
                  .map((x) => (
                    <Link
                      key={x.candidate}
                      className="uRow"
                      to={link(id, x.candidate, offset)}
                    >
                      <small>C{x.candidate}</small>
                      <span>{String(x.summary.Params[key])}</span>
                      <b>{pct(x.summary.Performance.Excess, " pp")}</b>
                      <span
                        style={{
                          alignSelf: "center",
                          height: 5,
                          width:
                            (Math.abs(x.summary.Performance.Excess) * 100) /
                              Math.max(
                                ...plotted.map((z) =>
                                  Math.abs(z.summary.Performance.Excess),
                                ),
                                1e-12,
                              ) +
                            "%",
                          background:
                            x.summary.Performance.Excess >= 0
                              ? "#5be4c4"
                              : "#ef9477",
                        }}
                      />
                    </Link>
                  ))}
              </article>
            )}
            {step != null &&
              selected &&
              ["events", "portfolio"].includes(r.Kind) && (
                <div className="uActions">
                  <button onClick={fork}>帶入這組候選</button>
                  {r.Kind === "events" && (
                    <button onClick={useSignal}>引用觸發條件作為進場</button>
                  )}
                </div>
              )}
            {results.data?.rows.map((x) => (
              <article key={x.candidate}>
                <header>
                  <Link to={link(id, x.candidate, offset)}>
                    C{x.candidate}　{states[x.status]}
                  </Link>
                  <small>
                    {x.summary?.Period}　{roles[x.summary?.Role]}
                  </small>
                </header>
                <Performance s={x.summary} />
                {step != null &&
                  x.status === "valid" &&
                  ["events", "portfolio"].includes(r.Kind) && (
                    <div className="uActions">
                      <button
                        onClick={() =>
                          preview("replay", { Run: id, Candidate: step })
                        }
                      >
                        預估重播
                      </button>
                      {r.Kind === "portfolio" && (
                        <button
                          onClick={() =>
                            preview("product", { Run: id, Candidate: step })
                          }
                        >
                          保存成品與逐筆紀錄
                        </button>
                      )}
                    </div>
                  )}
                {x.summary?.Params && (
                  <small>
                    {Object.entries(x.summary.Params)
                      .map(([k, v]) => k + " = " + String(v))
                      .join("　")}
                  </small>
                )}
                {x.detail && ["replay", "product"].includes(r.Kind) && (
                  <Analysis rows={x.detail} />
                )}
              </article>
            ))}
            {step == null && (
              <div className="uActions">
                {offset > 0 && (
                  <Link to={link(id, undefined, offset - 25)}>上一頁</Link>
                )}
                {offset + 25 < r.Done && (
                  <Link to={link(id, undefined, offset + 25)}>下一頁</Link>
                )}
              </div>
            )}
          </section>
          <section>
            <h3>研究脈絡</h3>
            {notes.data?.map((n) => (
              <article key={n.ID}>
                <small>
                  {n.Author} · {n.Kind} ·{" "}
                  {new Date(n.CreatedAt).toLocaleString()}
                </small>
                <p>{n.Body}</p>
                <small>{n.Evidence}</small>
              </article>
            ))}
            <div className="uFields">
              <Field
                label="類別"
                value={kind}
                choices={Object.fromEntries(
                  [
                    "假設",
                    "方法",
                    "觀察",
                    "反例",
                    "判斷",
                    "未解",
                    "下一步",
                  ].map((x) => [x, x]),
                )}
                set={tag}
              />
              <Field label="內容" value={draft} set={write} />
              <button
                disabled={!draft.trim() || busy}
                onClick={() =>
                  act(async () => {
                    await request(path + "/notes", {
                      Author: "human",
                      Kind: kind,
                      Body: draft,
                      Candidate: step,
                      Evidence: link(id, step),
                    });
                    write("");
                  })
                }
              >
                加入
              </button>
            </div>
          </section>
        </>
      )}
      {quote && (
        <footer>
          <b>{title(quote)}</b>
          {quote.Status === "estimated" ? (
            <button
              className="chosen"
              disabled={busy}
              onClick={() => control(quote.ID, "start")}
            >
              確認執行
            </button>
          ) : (
            <Link to={link(quote.ID)}>查看既有工作</Link>
          )}
        </footer>
      )}
    </main>
  );
}
