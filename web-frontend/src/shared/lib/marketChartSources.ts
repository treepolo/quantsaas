import type { MarketChartSource, ResearchInstrument } from "../services/marketData";

export type InstrumentRegionKey = "all" | "us" | "tw" | "crypto" | "other";
export type InstrumentCategoryKey = "all" | "index" | "etf" | "futures" | "stock" | "synthetic";

export const instrumentRegionOptions: { key: InstrumentRegionKey; label: string }[] = [
  { key: "all", label: "全部市場" },
  { key: "us", label: "美股" },
  { key: "tw", label: "台股" },
  { key: "crypto", label: "加密貨幣" },
  { key: "other", label: "歐股/總經/其他" }
];

export const instrumentCategoryOptions: { key: InstrumentCategoryKey; label: string }[] = [
  { key: "all", label: "全部類型" },
  { key: "index", label: "指數" },
  { key: "etf", label: "ETF" },
  { key: "futures", label: "期貨" },
  { key: "stock", label: "個股" },
  { key: "synthetic", label: "合成/擾動" }
];

type ClassifiableInstrument = Pick<ResearchInstrument, "id" | "symbol" | "display_name" | "market" | "data_source">;

export function classifyInstrumentRegion(inst: ClassifiableInstrument): Exclude<InstrumentRegionKey, "all"> {
  const mkt = (inst.market || "").toLowerCase();
  const src = (inst.data_source || "").toLowerCase();
  const sym = (inst.symbol || "").toUpperCase();
  const id = (inst.id || "").toUpperCase();
  const name = inst.display_name || "";
  if (mkt.includes("crypto") || sym.endsWith("USDT") || sym.includes("BTC") || sym.includes("ETH")) {
    return "crypto";
  }
  if (
    mkt === "tw" ||
    mkt === "tw_equity" ||
    src === "taifex" ||
    sym.endsWith(".TW") ||
    sym.endsWith(".TWO") ||
    id === "TWII" ||
    sym === "^TWII" ||
    ["TX_DAY", "TX_NIGHT", "NYF_DAY", "NYF_NIGHT", "SRF_DAY", "SRF_NIGHT", "WTX&"].includes(id) ||
    id.startsWith("00") ||
    /^\d{4}/.test(id) ||
    name.includes("台灣") ||
    name.includes("台股") ||
    name.includes("台指") ||
    name.includes("0050期貨") ||
    name.includes("元大") ||
    name.includes("富邦") ||
    name.includes("國泰")
  ) {
    return "tw";
  }
  if (
    mkt === "us" ||
    mkt === "us_equity" ||
    sym.endsWith("=F") ||
    ["NDX", "SOX", "GSPC", "SP500TR", "DJI", "RUT", "DIA", "IWM", "XLE", "XLF", "XLK", "XLRE", "XLV", "XLU", "TQQQ", "SQQQ", "SOXL", "SOXS", "SPXL", "UPRO", "DRN", "FAS", "SPHB", "HIBL", "MU", "QQQ", "SPY", "SOXX", "SOXQ", "EWT", "EEM", "GDX", "IBIT", "BITO", "SLV", "DBC", "HYG", "LQD", "SHY", "UUP", "SSO", "TLT", "GLD", "GC=F", "MGC=F", "1OZ=F", "SI=F"].includes(id) ||
    sym === "^NDX" ||
    sym === "^SOX" ||
    sym === "^GSPC" ||
    sym === "^SP500TR" ||
    sym === "^DJI" ||
    sym === "^RUT"
  ) {
    return "us";
  }
  if (
    name.includes("納斯達克") ||
    name.includes("那斯達克") ||
    name.includes("費城") ||
    name.includes("標普") ||
    name.includes("道瓊") ||
    name.includes("羅素") ||
    name.includes("美國") ||
    name.includes("美股")
  ) {
    return "us";
  }
  return "other";
}

export function classifyInstrumentCategory(
  inst: ClassifiableInstrument,
  versionId?: number
): Exclude<InstrumentCategoryKey, "all"> {
  const src = (inst.data_source || "").toLowerCase();
  const mkt = (inst.market || "").toLowerCase();
  const sym = (inst.symbol || "").toUpperCase();
  const id = (inst.id || "").toUpperCase();
  const name = inst.display_name || "";
  if (versionId || src === "generated" || /^(LVR|LSP|MV\d+)/i.test(id) || /_(2X|3X|4X)/i.test(id)) {
    return "synthetic";
  }
  if (
    sym.endsWith("=F") ||
    src === "taifex" ||
    mkt === "futures" ||
    ["TX_DAY", "TX_NIGHT", "NYF_DAY", "NYF_NIGHT", "SRF_DAY", "SRF_NIGHT", "WTX&"].includes(id) ||
    ((name.includes("期貨") || name.includes("台指期")) && !name.includes("ETF"))
  ) {
    return "futures";
  }
  if (
    /^(TQQQ|SQQQ|SOXL|SOXS|SPXL|UPRO|DRN|FAS|SPHB|HIBL|DIA|IWM|XLE|XLF|XLK|XLRE|XLV|XLU|QQQ|SPY|SOXX|SOXQ|EWT|EEM|GDX|IBIT|BITO|SLV|DBC|HYG|LQD|SHY|UUP|SSO|TLT|GLD|00\d{2,4}[A-Z]?(\.TW)?|5QQQ|QQQ5)$/i.test(id) ||
    name.includes("ETF") ||
    name.includes("正2") ||
    name.includes("正二") ||
    name.includes("反1") ||
    name.includes("台灣50")
  ) {
    return "etf";
  }
  if (sym.startsWith("^") || ["NDX", "SOX", "GSPC", "SP500TR", "DJI", "RUT", "TWII"].includes(id) || name.includes("指數")) {
    return "index";
  }
  return "stock";
}

export function instrumentRegionLabel(region: Exclude<InstrumentRegionKey, "all">): string {
  switch (region) {
    case "us": return "美股";
    case "tw": return "台股";
    case "crypto": return "加密貨幣";
    default: return "歐股/總經/其他";
  }
}

export function instrumentCategoryLabel(category: Exclude<InstrumentCategoryKey, "all">): string {
  switch (category) {
    case "index": return "指數";
    case "etf": return "ETF";
    case "futures": return "期貨";
    case "synthetic": return "合成/擾動";
    default: return "個股";
  }
}

export type MarketSourceCategory = "original" | "reference" | "leverage" | "recomposition" | "perturbation" | "other";

export const marketSourceCategoryOrder: MarketSourceCategory[] = ["original", "reference", "leverage", "recomposition", "perturbation", "other"];

export const marketSourceCategoryLabels: Record<MarketSourceCategory, string> = {
  original: "原始／匯入行情",
  reference: "參考指標",
  leverage: "倍數產生行情",
  recomposition: "片段重組行情",
  perturbation: "局部擾動行情",
  other: "其他研究行情"
};

export function marketSourceCategory(source: MarketChartSource): MarketSourceCategory {
  if (source.artifact_kind === "source_snapshot") return "original";
  if (source.artifact_kind === "reference_indicator") return "reference";
  if (source.artifact_kind === "daily_leverage") return "leverage";
  if (source.artifact_kind === "segment_recomposition") return "recomposition";
  if (source.artifact_kind === "local_perturbation") return "perturbation";
  return "other";
}

export function marketSourceKey(source: MarketChartSource) {
  return source.version_id ? `version:${source.version_id}` : `live:${source.instrument.id}:${source.interval}`;
}

export function marketSourceLabel(source: MarketChartSource) {
  const suffix = source.version_id ? ` · 資料版本 #${source.version_id}` : "";
  return `${source.display_name} · ${source.interval}${suffix}`;
}

export function groupMarketSources(sources: MarketChartSource[]) {
  return marketSourceCategoryOrder.flatMap((category) => {
    const items = sources.filter((source) => marketSourceCategory(source) === category);
    return items.length ? [{ category, label: marketSourceCategoryLabels[category], items }] : [];
  });
}

export function fallbackOriginalMarketSources(instruments: ResearchInstrument[], endTimeMs = Date.now()): MarketChartSource[] {
  return instruments.flatMap((instrument) => {
    if (instrument.data_source === "generated") return [];
    return instrument.supported_intervals.flatMap((interval) => {
      const startTimeMs = instrument.available_start_ms?.[interval] ?? 0;
      if (startTimeMs <= 0) return [];
      const reference = instrument.data_source === "fred";
      return [{
        instrument,
        artifact_kind: reference ? "reference_indicator" : "source_snapshot",
        display_name: instrument.display_name,
        interval,
        start_time_ms: startTimeMs,
        end_time_ms: Math.max(startTimeMs, endTimeMs),
        bar_count: 0,
        immutable: false,
        can_backtest: !reference
      } satisfies MarketChartSource];
    });
  });
}
