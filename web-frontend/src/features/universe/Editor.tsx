import { useState } from "react";
import {
  arity,
  node,
  operators,
  methods,
  roles,
  type Spec,
  type NodeDef,
} from "./model";

export function Field({
  label,
  value,
  set,
  choices,
  step,
}: {
  label: string;
  value: string | number;
  set: (v: any) => void;
  choices?: Record<string, string>;
  step?: number;
}) {
  return (
    <label>
      {label}
      {choices ? (
        <select value={value} onChange={(e) => set(e.target.value)}>
          {value === "" && !("" in choices) && (
            <option value="" disabled>
              請選擇
            </option>
          )}
          {Object.entries(choices).map(([key, v]) => (
            <option key={key} value={key}>
              {v}
            </option>
          ))}
        </select>
      ) : (
        <input
          type={typeof value === "number" ? "number" : "text"}
          step={step ?? "any"}
          value={value}
          onChange={(e) =>
            set(typeof value === "number" ? +e.target.value : e.target.value)
          }
        />
      )}
    </label>
  );
}
const list = (x: string) =>
  x
    .split(/[,，]/)
    .map((s) => s.trim())
    .filter(Boolean);
const options = (nodes: NodeDef[]) =>
  Object.fromEntries(nodes.map((n) => [n.ID, n.ID]));
function Graph({
  nodes,
  edit,
}: {
  nodes: NodeDef[];
  edit: (f: (s: Spec) => void) => void;
}) {
  const [pos, place] = useState<Record<string, number[]>>({});
  const [active, set] = useState(0);
  const [canvas, mode] = useState(false);
  const selected = nodes[active];
  const coords = (i: number) =>
    pos[nodes[i].ID] ?? [20 + (i % 3) * 194, 24 + Math.floor(i / 3) * 112];
  const change = (fn: (n: NodeDef) => void) =>
    edit((s) => fn(s.Trial.Plan.Nodes[active]));
  const updateLink = (i: number, id: string) =>
    change((n) => {
      n.Args[i] = id;
    });
  function add() {
    let i = nodes.length + 1;
    while (nodes.some((n) => n.ID === "指標" + i)) i++;
    edit((s) => s.Trial.Plan.Nodes.push(node("指標" + i, "close")));
    set(nodes.length);
  }
  return (
    <section>
      <header>
        <h3>價格條件</h3>
        <button type="button" onClick={() => mode(!canvas)}>
          {canvas ? "結構樹" : "連線畫布"}
        </button>
        <button onClick={add}>＋ 指標</button>
      </header>
      {canvas ? (
        <div className="uScroll">
          <div
            className="uGraph"
            style={{
              width: Math.max(610, ...nodes.map((_, i) => coords(i)[0] + 190)),
              height: Math.max(240, ...nodes.map((_, i) => coords(i)[1] + 105)),
            }}
            onDragOver={(e) => e.preventDefault()}
            onDrop={(e) => {
              e.preventDefault();
              const id = e.dataTransfer.getData("node");
              if (!id) return;
              const r = e.currentTarget.getBoundingClientRect();
              place({
                ...pos,
                [id]: [
                  Math.max(0, e.clientX - r.left - 70),
                  Math.max(0, e.clientY - r.top - 24),
                ],
              });
            }}
          >
            <svg width="100%" height="100%">
              {nodes.map((n, i) =>
                n.Args.map((id, j) => {
                  const k = nodes.findIndex((x) => x.ID === id);
                  if (k < 0) return null;
                  const [x, y] = coords(k),
                    [a, b] = coords(i);
                  return (
                    <path
                      key={n.ID + j}
                      d={[
                        "M",
                        x + 148,
                        y + 28,
                        "C",
                        x + 190,
                        y + 28,
                        a - 32,
                        b + 22,
                        a,
                        b + 22,
                      ].join(" ")}
                      stroke={i === active ? "#53dec3" : "#586779"}
                      fill="none"
                      strokeWidth="2"
                    />
                  );
                }),
              )}
            </svg>
            {nodes.map((n, i) => (
              <button
                className={i === active ? "chosen" : ""}
                key={n.ID}
                draggable
                onDragStart={(e) => e.dataTransfer.setData("node", n.ID)}
                style={{ left: coords(i)[0], top: coords(i)[1] }}
                onClick={() => set(i)}
              >
                {n.ID}
                <small>{operators[n.Op]}</small>
              </button>
            ))}
          </div>
        </div>
      ) : (
        <div className="uTree">
          {nodes.map((n, i) => (
            <button
              key={n.ID}
              className={active === i ? "chosen" : ""}
              onClick={() => set(i)}
            >
              {n.ID}　{operators[n.Op]} <small>{n.Args?.join(" · ")}</small>
            </button>
          ))}
        </div>
      )}
      {selected && (
        <div className="uFields">
          <Field
            label={selected.ID}
            value={selected.Op}
            choices={operators}
            set={(op: string) =>
              change((n) => {
                n.Op = op;
                n.Args = Array.from(
                  { length: arity(op) },
                  (_, i) =>
                    n.Args[i] ?? nodes.find((x) => x.ID !== n.ID)?.ID ?? "",
                );
              })
            }
          />
          {selected.Args.map((id, j) => (
            <div
              key={j}
              onDragOver={(e) => e.preventDefault()}
              onDrop={(e) => {
                const id = e.dataTransfer.getData("node");
                if (id && id !== selected.ID) updateLink(j, id);
              }}
            >
              <Field
                label={"輸入 " + (j + 1)}
                choices={options(nodes.filter((_, i) => i !== active))}
                value={id}
                set={(id) => updateLink(j, id)}
              />
            </div>
          ))}
          <Field
            label="成員條件"
            choices={{
              "": "不限制",
              ...options(nodes.filter((_, i) => i !== active)),
            }}
            value={selected.Filter ?? ""}
            set={(v) => change((n) => (n.Filter = v))}
          />
          {[
            "avg",
            "median",
            "quantile",
            "weighted",
            "count",
            "dispersion",
            "largest",
            "smallest",
            "rank",
            "pct",
            "z",
          ].includes(selected.Op) && (
            <>
              <label>
                <input
                  type="checkbox"
                  checked={!!selected.SameMarket}
                  onChange={(e) =>
                    change((n) => (n.SameMarket = e.target.checked))
                  }
                />
                同市場
              </label>
              {!["rank", "pct", "z"].includes(selected.Op) && (
                <label>
                  <input
                    type="checkbox"
                    checked={!!selected.ExcludeSelf}
                    onChange={(e) =>
                      change((n) => (n.ExcludeSelf = e.target.checked))
                    }
                  />
                  排除自身
                </label>
              )}
            </>
          )}
          {"sma ema emaFirst rsi return change slope lag sum sd peak trough drawdown percentile correlation cov beta residual then"
            .split(" ")
            .includes(selected.Op) && (
            <Field
              label="週期"
              value={selected.N}
              set={(v) => change((n) => (n.N = v))}
            />
          )}
          {["quantile", "constant"].includes(selected.Op) && (
            <Field
              label="數值"
              value={selected.Value}
              set={(v) => change((n) => (n.Value = v))}
            />
          )}
          <label>
            觀察範圍
            <input
              key={selected.ID}
              defaultValue={selected.Scope?.join(",")}
              placeholder="全部，或 TW,US"
              onBlur={(e) => change((n) => (n.Scope = list(e.target.value)))}
            />
          </label>
          <button
            onClick={() => {
              edit((s) => s.Trial.Plan.Nodes.splice(active, 1));
              set(0);
            }}
          >
            移除
          </button>
        </div>
      )}
    </section>
  );
}
export function Editor({
  spec,
  set,
  events,
}: {
  spec: Spec;
  set: (s: Spec) => void;
  events: boolean;
}) {
  const edit = (fn: (s: Spec) => void) => {
    const next = structuredClone(spec);
    fn(next);
    set(next);
  };
  const plan = spec.Trial.Plan,
    refs = options(plan.Nodes);
  const field = (
    label: string,
    path: string,
    choices?: Record<string, string>,
  ) => {
    const keys = path.split("."),
      key = keys.pop()!;
    const parent = (s: Spec) => keys.reduce((o, k) => o[k], s as any);
    return (
      <Field
        key={path}
        label={label}
        choices={choices}
        value={parent(spec)[key] ?? (choices ? "" : 0)}
        set={(v) => edit((s) => (parent(s)[key] = v))}
      />
    );
  };
  const prefix = "Trial.Plan.",
    alloc = prefix + "Allocation.",
    ev = "Trial.Event.";
  const andor = { and: "全部成立", or: "任一成立" };
  return (
    <>
      <section>
        <h3>行情與分期</h3>
        <div className="uFields">
          {["Start", "End"].map((k, i) => (
            <label key={k}>
              {i ? "結束" : "起始"}
              <input
                type="date"
                value={i ? spec.End : spec.Start}
                onChange={(e) =>
                  edit((s) => (s[k as "Start" | "End"] = e.target.value))
                }
              />
            </label>
          ))}
          {!events && field("用途", "Role", roles)}
          <label>
            交易範圍
            <input
              defaultValue={plan.Trade.join(",")}
              placeholder="全部，或 TW,US"
              onBlur={(e) =>
                edit((s) => (s.Trial.Plan.Trade = list(e.target.value)))
              }
            />
          </label>
        </div>
        <p>
          {spec.Manifests.length} 份行情　{Object.keys(spec.Members).length}{" "}
          個標的　{Object.keys(spec.Benchmark).length} 筆基準
        </p>
      </section>
      <Graph nodes={plan.Nodes} edit={edit} />
      {events ? (
        <section>
          <h3>事件定義</h3>
          <div className="uFields">
            {field("事件", ev + "Kind", {
              pivot: "高低點",
              move: "重大漲跌",
              breakout: "突破",
              reversal: "反轉",
              acceleration: "加速",
              slowdown: "減速",
              trigger: "所有觸發",
            })}
            {["breakout", "reversal", "acceleration", "slowdown"].includes(
              spec.Trial.Event.Kind,
            ) && field("回看天數", ev + "Lookback")}
            {field("觸發條件", ev + "Trigger", refs)}
            {field("離場對照", ev + "Exit", { "": "不指定", ...refs })}
            <label>
              案例觀察指標
              <select
                multiple
                value={spec.Trial.Event.Inspect ?? []}
                onChange={(e) =>
                  edit(
                    (s) =>
                      (s.Trial.Event.Inspect = Array.from(
                        e.target.selectedOptions,
                        (o) => o.value,
                      )),
                  )
                }
              >
                {plan.Nodes.map((n) => (
                  <option key={n.ID}>{n.ID}</option>
                ))}
              </select>
            </label>
            {field("方向", ev + "Direction", { up: "上漲", down: "下跌" })}
            {field("漲跌幅（1 = 100%）", ev + "Threshold")}
            {field("觀察天數", ev + "Horizon")}
            {field("命中前後天數", ev + "Radius")}
          </div>
        </section>
      ) : (
        <>
          <section>
            <header>
              <h3>策略調度</h3>
              <button
                onClick={() =>
                  edit((s) =>
                    s.Trial.Plan.Routes.push(structuredClone(plan.Routes[0])),
                  )
                }
              >
                ＋ 模型
              </button>
            </header>
            <div className="uFields">
              {field("重疊", prefix + "Overlap", {
                reject: "拒絕",
                first: "依序",
                any: "聯集",
                all: "交集",
              })}
              {field("空窗", prefix + "Gap", {
                reject: "拒絕",
                cash: "空手",
                hold: "維持",
              })}
            </div>
            {plan.Routes.map((r, i) => {
              const route = prefix + "Routes." + i + ".",
                m = route + "Model.";
              return (
                <article key={i}>
                  <header>
                    <strong>模型 {i + 1}</strong>
                    {i > 0 && (
                      <button
                        onClick={() =>
                          edit((s) => s.Trial.Plan.Routes.splice(i, 1))
                        }
                      >
                        移除模型
                      </button>
                    )}
                    <button
                      onClick={() =>
                        edit((s) =>
                          s.Trial.Plan.Routes[i].Model.Engines.push(
                            structuredClone(r.Model.Engines[0]),
                          ),
                        )
                      }
                    >
                      ＋ 引擎
                    </button>
                  </header>
                  <div className="uFields">
                    {field("啟用", route + "When", refs)}
                    {field("協作", m + "Rule", {
                      ...andor,
                      priority: "優先",
                      vote: "表決",
                      weighted: "加權",
                    })}
                    {field("資料不足", m + "Missing", {
                      skip: "略過",
                      false: "無效",
                      reject: "拒絕",
                    })}
                    {field("門檻", m + "Threshold")}
                  </div>
                  {r.Model.Engines.map((g, j) => {
                    const eg = m + "Engines." + j + ".",
                      engine = (s: Spec) =>
                        s.Trial.Plan.Routes[i].Model.Engines[j];
                    return (
                      <article key={j}>
                        <header>
                          <strong>引擎 {j + 1}</strong>
                          {j > 0 && (
                            <button
                              onClick={() =>
                                edit((s) =>
                                  s.Trial.Plan.Routes[i].Model.Engines.splice(
                                    j,
                                    1,
                                  ),
                                )
                              }
                            >
                              移除引擎
                            </button>
                          )}
                          <button
                            onClick={() =>
                              edit((s) =>
                                engine(s).Factors.push({ ...g.Factors[0] }),
                              )
                            }
                          >
                            ＋ 因子
                          </button>
                        </header>
                        <div className="uFields">
                          {field("進場集合", eg + "Entry", andor)}
                          {field("出場集合", eg + "Exit", andor)}
                          {field("決策權重", eg + "Weight")}
                        </div>
                        {g.Factors.map((_, k) => (
                          <div key={k} className="uFields">
                            <span>因子 {k + 1}</span>
                            {field(
                              "進場",
                              eg + "Factors." + k + ".Entry",
                              refs,
                            )}
                            {field("出場", eg + "Factors." + k + ".Exit", refs)}
                            {k > 0 && (
                              <button
                                onClick={() =>
                                  edit((s) => engine(s).Factors.splice(k, 1))
                                }
                              >
                                移除
                              </button>
                            )}
                          </div>
                        ))}
                      </article>
                    );
                  })}
                </article>
              );
            })}
          </section>
          <section>
            <h3>資金分配與執行</h3>
            <div className="uFields">
              {field("比較", alloc + "Compare", {
                all: "全體",
                eligible: "合資格者",
              })}
              {field("排序", alloc + "Score", refs)}
              {field("配置條件", alloc + "Filter", { "": "不限制", ...refs })}
              {field("動態檔數", alloc + "Dynamic", { "": "固定", ...refs })}
              {plan.Allocation.Dynamic && (
                <label>
                  <input
                    type="checkbox"
                    checked={plan.Allocation.Fraction}
                    onChange={(e) =>
                      edit(
                        (s) =>
                          (s.Trial.Plan.Allocation.Fraction = e.target.checked),
                      )
                    }
                  />
                  按比例取整
                </label>
              )}
              {field("相關性降權天數（0 關閉）", alloc + "CorrelationDays")}
              {field("檔數（0 為全部）", alloc + "Limit")}
              {field("權重", alloc + "Weight", refs)}
              {field("總投入", alloc + "Exposure", refs)}
              {field("不足時", alloc + "Shortage", {
                cash: "保留現金",
                redistribute: "重新分配",
              })}
              {field("調整", alloc + "Schedule", {
                daily: "每日",
                weekly: "每週",
                event: "價格事件",
                entry: "新增資格",
                exit: "失去資格",
              })}
              {plan.Allocation.Schedule === "event" &&
                field("事件", alloc + "Event", refs)}
              {field("起始資金", prefix + "Capital")}
              {field("幣別", "BaseCurrency", { USD: "美元", TWD: "新台幣" })}
              {field("共用費率（0.001 = 0.1%）", prefix + "Cost")}
              {(["TW","US"] as const).map(market => (
                <div key={market}>
                  <label>
                    <input type="checkbox" checked={!!plan.Rates?.[market]}
                      onChange={e => edit(s => {
                        const p=s.Trial.Plan;
                        p.Rates ??= {};
                        if(e.target.checked) p.Rates[market]={Buy:p.Cost,Sell:p.Cost,Tax:0};
                        else delete p.Rates[market];
                      })} />
                    {market==="TW"?"台股":"美股"}自訂費率
                  </label>
                  {plan.Rates?.[market] && <>
                    {field("買進費率", prefix+"Rates."+market+".Buy")}
                    {field("賣出費率", prefix+"Rates."+market+".Sell")}
                    {field("賣出稅率", prefix+"Rates."+market+".Tax")}
                  </>}
                </div>
              ))}
              {field("滑價率", prefix + "Slippage")}
              {field("交易單位", prefix + "Lot")}
              {field("成交", prefix + "Execution", {
                open: "下一可交易日開盤",
                close: "下一可交易日收盤",
              })}
              {field("換匯費率", prefix + "FXCost")}
              {field("歸因前 N 檔", prefix + "TopN")}
              {field("基準", prefix + "Benchmark")}
            </div>
          </section>
        </>
      )}
      <section>
        <header>
          <h3>操縱變因</h3>
          <b>{space(spec).toLocaleString()} 組</b>
          <button
            onClick={() =>
              edit((s) =>
                s.Search.Axes.push({
                  Path: "Trial.Plan.Nodes.1.N".slice(6),
                  Values: [],
                }),
              )
            }
          >
            ＋ 變因
          </button>
        </header>
        <details>
          <summary>依結構分開搜尋</summary>
          {(spec.Search.Branches ?? []).map((branch, i) => (
            <article key={i}>
              <header>
                分支 {i + 1}
                <button
                  onClick={() => edit((s) => s.Search.Branches.splice(i, 1))}
                >
                  移除分支
                </button>
              </header>
              {branch.map((axis, j) => (
                <div key={j} className="uFields">
                  <Field
                    label="變因"
                    choices={Object.fromEntries([
                      ...plan.Nodes.flatMap((n, k) => [
                        ["Plan.Nodes." + k + ".N", n.ID + " 週期"],
                        ["Plan.Nodes." + k + ".Value", n.ID + " 數值"],
                      ]),
                      ["Plan.Allocation.Schedule", "調整時機"],
                      ["Plan.Allocation.Event", "調整事件"],
                      ["Plan.Allocation.Limit", "檔數"],
                      ["Event.Kind", "事件類型"],
                      ["Event.Horizon", "觀察天數"],
                      ["Event.Lookback", "回看天數"],
                    ])}
                    value={axis.Path}
                    set={(v) => edit((s) => (s.Search.Branches[i][j].Path = v))}
                  />
                  <label>
                    候選值
                    <input
                      defaultValue={axis.Values.join(",")}
                      onBlur={(e) =>
                        edit(
                          (s) =>
                            (s.Search.Branches[i][j].Values = list(
                              e.target.value,
                            ).map((x) => (Number.isFinite(+x) ? +x : x))),
                        )
                      }
                    />
                  </label>
                  <button
                    onClick={() =>
                      edit((s) => s.Search.Branches[i].splice(j, 1))
                    }
                  >
                    移除
                  </button>
                </div>
              ))}
              <button
                onClick={() =>
                  edit((s) =>
                    s.Search.Branches[i].push({
                      Path: "Plan.Allocation.Limit",
                      Values: [],
                    }),
                  )
                }
              >
                新增變因
              </button>
            </article>
          ))}
          <button
            onClick={() => edit((s) => (s.Search.Branches ??= []).push([]))}
          >
            新增分支
          </button>
        </details>
        {spec.Search.Axes.map((a, i) => (
          <div className="uFields" key={i}>
            {field(
              "欄位",
              "Search.Axes." + i + ".Path",
              Object.fromEntries([
                ...plan.Nodes.flatMap((n, j) => [
                  ["Plan.Nodes." + j + ".N", n.ID + " 週期"],
                  ["Plan.Nodes." + j + ".Value", n.ID + " 數值"],
                ]),
                ["Plan.Allocation.Limit", "配置檔數"],
                ["Plan.Allocation.Schedule", "調整時機"],
                ["Plan.Allocation.CorrelationDays", "相關性期間"],
                ["Plan.Cost", "成本"],
                ["Event.Horizon", "事件週期"],
                ["Event.Threshold", "事件幅度"],
              ]),
            )}
            <label>
              候選值
              <input
                defaultValue={a.Values.join(",")}
                onBlur={(e) =>
                  edit(
                    (s) =>
                      (s.Search.Axes[i].Values = list(e.target.value).map(
                        (v) => (Number.isFinite(+v) ? +v : v),
                      )),
                  )
                }
              />
            </label>
            <button onClick={() => edit((s) => s.Search.Axes.splice(i, 1))}>
              移除
            </button>
          </div>
        ))}
        <div className="uFields">
          <Field
            label="搜尋方式"
            value={spec.Search.Method}
            choices={methods}
            set={(v) =>
              edit((s) => {
                s.Search.Method = v;
                s.Search.Budget = 0;
              })
            }
          />
          {["adaptive", "random", "uniform"].includes(spec.Search.Method) && (
            <>
              {field("計算組數", "Search.Budget")}
              {field("種子", "Search.Seed")}
            </>
          )}
          {spec.Search.Method === "custom" && (
            <label>
              候選編號
              <input
                defaultValue={spec.Search.Custom.join(",")}
                onBlur={(e) =>
                  edit(
                    (s) => (s.Search.Custom = list(e.target.value).map(Number)),
                  )
                }
              />
            </label>
          )}
        </div>
      </section>
    </>
  );
}

export function space(s: Spec) {
  const size = (axes: Spec["Search"]["Axes"]) =>
    axes.reduce((n, a) => n * BigInt(a.Values.length), 1n);
  const branches = s.Search.Branches;
  return (
    size(s.Search.Axes) *
    (branches?.length ? branches.reduce((n, a) => n + size(a), 0n) : 1n)
  );
}
