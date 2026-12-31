import { apiFetch } from "../../shared/services/client";
export const request = <T>(path: string, body?: unknown) =>
  apiFetch<T>(
    "/lab/universe" + path,
    body === undefined ? {} : { method: "POST", body: JSON.stringify(body) },
  );
export type Run = {
  Space?: number;
  Method?: string;
  Changed?: string[];
  Start?: string;
  End?: string;
  Role?: string;
  Currency?: string;
  Benchmark?: string;
  Versions?: number;
  Symbols?: number;
  ID: number;
  Kind: string;
  Status: string;
  Done: number;
  Total: number;
  UpdatedAt: string;
  Message: string;
  Parent: number;
};
export type Row = {
  candidate: number;
  status: string;
  summary: any;
  detail?: any[];
};
export type Note = {
  ID: number;
  Author: string;
  Kind: string;
  Body: string;
  Evidence: string;
  CreatedAt: string;
};
export const kinds: Record<string, string> = {
  method: "研究方法驗證",
  portfolio: "交易方案研究",
  events: "價格事件探索",
  segments: "台股大漲與停滯",
  reverse: "台股大漲與停滯 · 指標反查",
  structure: "台股交易結構研究",
  product: "邏輯成品",
  replay: "獨立回測",
  inventory: "行情版本",
  fetch: "更新行情",
};
export const states: Record<string, string> = {
  estimated: "已預估",
  queued: "已排隊",
  paused: "暫停",
  failed: "失敗",
  running: "運算中",
  completed: "完成",
  valid: "有效",
  conflict: "條件衝突",
  verified: "重播一致",
  saved: "已保存",
  gaps: "有缺漏",
  gap: "缺漏",
};
export const roles: Record<string, string> = {
  train: "訓練",
  validation: "驗證",
  test: "測驗",
};
export const pct = (n?: number, unit = "%") =>
  n == null ? "—" : (n * 100).toFixed(2) + unit;
export const methods: Record<string, string> = {
  full: "完整窮舉",
  region: "區域精搜",
  random: "隨機",
  uniform: "分層均勻",
  adaptive: "自適應",
  custom: "指定候選",
};
export type NodeDef = {
  Filter?: string;
  SameMarket?: boolean;
  ExcludeSelf?: boolean;
  ID: string;
  Op: string;
  N: number;
  Value: number;
  Args: string[];
  Scope: string[];
};
export const operators: Record<string, string> = {
  close: "收盤價",
  open: "開盤價",
  high: "最高價",
  low: "最低價",
  constant: "固定值",
  sma: "均線",
  ema: "指數均線",
  emaFirst: "指數均線（首價初始化）",
  rsi: "RSI",
  return: "報酬率",
  change: "變化量",
  slope: "斜率",
  lag: "落後",
  sum: "累計",
  sd: "標準差",
  peak: "期間最高",
  trough: "期間最低",
  drawdown: "回撤",
  percentile: "歷史百分位",
  streak: "連續天數",
  since: "距上次事件",
  rank: "市場排名",
  pct: "市場百分位",
  avg: "市場平均",
  median: "中位數",
  quantile: "分位數",
  z: "標準化",
  dispersion: "市場離散度",
  largest: "最大值",
  smallest: "最小值",
  count: "成員數",
  weighted: "加權平均",
  correlation: "相關性",
  cov: "共變異數",
  beta: "Beta",
  residual: "殘差",
  then: "事件順序",
  cross: "向上穿越",
  gt: "大於",
  lt: "小於",
  ge: "不小於",
  le: "不大於",
  eq: "等於",
  and: "且",
  or: "或",
  not: "否",
  if: "條件分支",
  add: "相加",
  sub: "相減",
  mul: "相乘",
  div: "相除",
  pow: "次方",
  max: "較大值",
  min: "較小值",
  abs: "絕對值",
  neg: "負號",
  log: "對數",
  sqrt: "平方根",
  exp: "指數",
};
export function arity(op: string) {
  return ["close", "open", "high", "low", "constant"].includes(op)
    ? 0
    : op === "if"
      ? 3
      : "add sub mul div pow max min weighted correlation cov beta residual then cross gt lt ge le eq and or"
            .split(" ")
            .includes(op)
        ? 2
        : 1;
}
export function node(ID: string, Op: string, Args: string[] = []): NodeDef {
  return { ID, Op, Args, N: 20, Value: 1, Scope: [] };
}
export function initial() {
  const Nodes = [
    node("價格", "close"),
    node("均線", "ema", ["價格"]),
    node("突破", "gt", ["價格", "均線"]),
    node("跌破", "lt", ["價格", "均線"]),
    node("單位", "constant"),
  ];
  return {
    History: {},
    Calendar: {},
    References: {},
    LegacyID: 0,
    LegacyDigest: "",
    Manifests: [] as string[],
    Members: {} as Record<string, string>,
    Start: "",
    End: "",
    Role: "train",
    Benchmark: {},
    ReferenceKey: "",
    Corporate: {} as Record<string,{Source:string;First:string;Last:string;Events?:unknown[]}>,

    Actions: {},
    BaseCurrency: "TWD",
    Trial: {
      Plan: {
        Nodes,
        Trade: [] as string[],
        Capital: 1000000,
        Execution: "open",
        TopN: 10,
        FXCost: 0,
        Lots: {},
        Benchmark: "",
        Cost: 0,
        Rates: {} as Record<string,{Buy:number; Sell:number; Tax:number}>,
        Slippage: 0,
        Lot: 1,
        Overlap: "reject",
        Gap: "reject",
        Routes: [
          {
            When: "單位",
            Model: {
              Rule: "or",
              Missing: "skip",
              Threshold: 0.5,
              Engines: [
                {
                  Entry: "and",
                  Exit: "or",
                  Weight: 1,
                  Scope: [] as string[],
                  Factors: [{ Entry: "突破", Exit: "跌破" }],
                },
              ],
            },
          },
        ],
        Allocation: {
          Score: "價格",
          Filter: "",
          Dynamic: "",
          Fraction: false,
          CorrelationDays: 0,
          Weight: "單位",
          Exposure: "單位",
          Event: "突破",
          Compare: "eligible",
          Shortage: "redistribute",
          Schedule: "daily",
          Limit: 0,
        },
      },
      Event: {
        Trigger: "突破",
        Kind: "pivot",
        Lookback: 20,
        Exit: "",
        Inspect: [] as string[],
        Direction: "up",
        Threshold: 1,
        Horizon: 250,
        Radius: 5,
        Seed: 1,
      },
    },
    Search: {
      Method: "full",
      Branches: [] as { Path: string; Values: unknown[] }[][],
      Axes: [] as { Path: string; Values: unknown[] }[],
      Seed: 1,
      Budget: 0,
      Custom: [] as number[],
    },
  };
}
export type Spec = ReturnType<typeof initial>;
export function link(run: number, step?: number, offset = 0) {
  return (
    "/universe?tab=records&run=" +
    run +
    "&offset=" +
    offset +
    (step == null ? "" : "&step=" + step)
  );
}
