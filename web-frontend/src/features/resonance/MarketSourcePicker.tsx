import { useEffect, useMemo, useRef, useState } from "react";
import { ChevronDown, Search, X } from "lucide-react";
import { marketSourceKey } from "../../shared/lib/marketChartSources";
import type { MarketChartSource } from "../../shared/services/marketData";

type CategoryKey = "all" | "index" | "etf" | "stock" | "synthetic";
type RegionKey = "all" | "us" | "tw" | "crypto" | "other";

const regionLabels: { key: RegionKey; label: string }[] = [
  { key: "all", label: "全部市場" },
  { key: "us", label: "美股" },
  { key: "tw", label: "台股" },
  { key: "crypto", label: "加密貨幣" },
  { key: "other", label: "歐股/總經/其他" }
];

const categoryLabels: { key: CategoryKey; label: string }[] = [
  { key: "all", label: "全部類型" },
  { key: "index", label: "指數" },
  { key: "etf", label: "ETF" },
  { key: "stock", label: "個股" },
  { key: "synthetic", label: "合成/擾動" }
];

const intervalOrder = ["1d", "1w", "1M", "4h", "1h", "15m", "5m", "1m"];

function classifyRegion(s: MarketChartSource): Exclude<RegionKey, "all"> {
  const mkt = (s.instrument.market || "").toLowerCase();
  const sym = s.instrument.symbol.toUpperCase();
  const id = s.instrument.id.toUpperCase();
  const name = s.instrument.display_name || "";
  if (mkt.includes("crypto") || sym.endsWith("USDT") || sym.includes("BTC") || sym.includes("ETH")) {
    return "crypto";
  }
  if (
    mkt === "us" ||
    mkt === "us_equity" ||
    ["NDX", "SOX", "GSPC", "SP500TR", "DJI", "RUT", "DIA", "IWM", "XLF", "XLRE", "TQQQ", "SQQQ", "SOXL", "SOXS", "SPXL", "UPRO", "DRN", "FAS", "SPHB", "HIBL", "MU", "QQQ", "SPY", "SOXX", "EWT", "SSO", "TLT", "GLD"].includes(id) ||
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
    mkt === "tw" ||
    mkt === "tw_equity" ||
    sym.endsWith(".TW") ||
    sym.endsWith(".TWO") ||
    id === "TWII" ||
    sym === "^TWII" ||
    id === "WTX&" ||
    id.startsWith("00") ||
    /^\d{4}/.test(id) ||
    name.includes("台灣") ||
    name.includes("台股") ||
    name.includes("元大") ||
    name.includes("富邦") ||
    name.includes("國泰")
  ) {
    return "tw";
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

function classifySource(s: MarketChartSource): Exclude<CategoryKey, "all"> {
  if (s.version_id || /^(LVR|LSP|MV\d+)/i.test(s.instrument.id) || /_(2X|3X|4X)/i.test(s.instrument.id)) {
    return "synthetic";
  }
  const sym = s.instrument.symbol.toUpperCase();
  const id = s.instrument.id.toUpperCase();
  const name = s.instrument.display_name || "";
  if (sym.startsWith("^") || ["NDX", "SOX", "GSPC", "SP500TR", "DJI", "RUT", "TWII", "WTX&"].includes(id) || name.includes("指數")) {
    return "index";
  }
  if (
    /^(TQQQ|SQQQ|SOXL|SOXS|SPXL|UPRO|DRN|FAS|SPHB|HIBL|DIA|IWM|XLF|XLRE|QQQ|SPY|SOXX|EWT|SSO|TLT|GLD|XLK|XLV|XLE|XLU|00\d{2,4}L?(\.TW)?|5QQQ|QQQ5)$/i.test(id) ||
    name.includes("ETF") ||
    name.includes("正2") ||
    name.includes("正二") ||
    name.includes("台灣50") ||
    name.includes("半導體")
  ) {
    return "etf";
  }
  return "stock";
}

type InstrumentGroup = {
  groupKey: string;
  id: string;
  symbol: string;
  displayName: string;
  region: Exclude<RegionKey, "all">;
  category: Exclude<CategoryKey, "all">;
  sources: MarketChartSource[]; // one per available interval
};

export function MarketSourcePicker({
  sources,
  value,
  onChange,
  fullWidth = false
}: {
  sources: MarketChartSource[];
  value: string;
  onChange: (nextKey: string) => void;
  fullWidth?: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [query, setQuery] = useState("");
  const [region, setRegion] = useState<RegionKey>("all");
  const [category, setCategory] = useState<CategoryKey>("all");
  const containerRef = useRef<HTMLDivElement | null>(null);
  const searchInputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    if (!open) return;
    const onDocClick = (e: MouseEvent) => {
      if (containerRef.current && !containerRef.current.contains(e.target as Node)) {
        setOpen(false);
      }
    };
    document.addEventListener("mousedown", onDocClick);
    setTimeout(() => searchInputRef.current?.focus(), 20);
    return () => document.removeEventListener("mousedown", onDocClick);
  }, [open]);

  // Group sources by unique instrument (deduplicating intervals so each symbol appears ONCE!)
  const groups = useMemo(() => {
    const map = new Map<string, InstrumentGroup>();
    for (const s of sources) {
      const gKey = s.version_id ? `v:${s.version_id}` : `i:${s.instrument.id}`;
      let grp = map.get(gKey);
      if (!grp) {
        grp = {
          groupKey: gKey,
          id: s.instrument.id,
          symbol: s.instrument.symbol,
          displayName: s.instrument.display_name || s.instrument.symbol,
          region: classifyRegion(s),
          category: classifySource(s),
          sources: []
        };
        map.set(gKey, grp);
      }
      grp.sources.push(s);
    }
    const list = Array.from(map.values());
    for (const g of list) {
      g.sources.sort((a, b) => {
        const ia = intervalOrder.indexOf(a.interval);
        const ib = intervalOrder.indexOf(b.interval);
        return (ia === -1 ? 99 : ia) - (ib === -1 ? 99 : ib);
      });
    }
    list.sort((a, b) => a.displayName.localeCompare(b.displayName, "zh-Hant"));
    return list;
  }, [sources]);

  const currentSource = useMemo(
    () => sources.find((s) => marketSourceKey(s) === value),
    [sources, value]
  );

  const currentGroup = useMemo(() => {
    if (!currentSource) return undefined;
    const gKey = currentSource.version_id ? `v:${currentSource.version_id}` : `i:${currentSource.instrument.id}`;
    return groups.find((g) => g.groupKey === gKey);
  }, [currentSource, groups]);

  const filteredGroups = useMemo(() => {
    const kw = query.trim().toLowerCase();
    return groups.filter((g) => {
      if (region !== "all" && g.region !== region) return false;
      if (category !== "all" && g.category !== category) return false;
      if (!kw) return true;
      return `${g.id} ${g.symbol} ${g.displayName}`.toLowerCase().includes(kw);
    });
  }, [groups, region, category, query]);

  const handleSelectGroup = (g: InstrumentGroup) => {
    // Prefer same interval as currently selected, else "1d", else first available
    const preferredInterval = currentSource?.interval || "1d";
    const matched =
      g.sources.find((s) => s.interval === preferredInterval) ??
      g.sources.find((s) => s.interval === "1d") ??
      g.sources[0];
    if (matched) {
      onChange(marketSourceKey(matched));
    }
    setOpen(false);
    setQuery("");
  };

  return (
    <div ref={containerRef} className={`relative flex flex-nowrap items-center gap-1.5 ${fullWidth ? "w-full min-w-0" : "shrink-0"}`}>
      {/* 1) 標的選擇器（唯一標的、不重複顯示各週期、可分類＋即時搜尋） */}
      <button
        type="button"
        onClick={() => setOpen((v) => !v)}
        className={`flex h-9 items-center justify-between gap-2 rounded-lg border border-white/15 bg-slate-950/85 px-3 text-left text-xs text-slate-100 hover:border-teal-400/60 ${
          fullWidth ? "min-w-0 flex-1" : "w-[250px] shrink-0"
        }`}
        title={currentGroup ? currentGroup.displayName : "選擇行情標的"}
      >
        <span className="truncate font-medium">
          {currentGroup ? currentGroup.displayName : "選擇行情標的..."}
        </span>
        <ChevronDown className="h-3.5 w-3.5 shrink-0 text-slate-400" />
      </button>

      {/* 2) 獨立週期切換器（只顯示該標的擁有的週期） */}
      {currentGroup && currentGroup.sources.length > 0 && (
        <select
          className="h-9 shrink-0 rounded-lg border border-white/15 bg-slate-950/85 px-2 text-xs font-mono text-teal-200 outline-none focus:border-teal-400/60"
          value={value}
          onChange={(e) => onChange(e.target.value)}
          title="切換 K 線週期"
        >
          {currentGroup.sources.map((s) => (
            <option key={marketSourceKey(s)} value={marketSourceKey(s)}>
              {s.interval} ({s.bar_count}根)
            </option>
          ))}
        </select>
      )}

      {/* 彈出式分類搜尋面板 */}
      {open && (
        <div className="absolute left-0 top-10 z-50 w-[340px] sm:w-[400px] rounded-xl border border-white/15 bg-slate-900/95 p-2.5 shadow-2xl backdrop-blur">
          <div className="relative mb-2">
            <Search className="pointer-events-none absolute left-2.5 top-2.5 h-3.5 w-3.5 text-slate-400" />
            <input
              ref={searchInputRef}
              type="text"
              placeholder="輸入代號或名稱（例如 SOX、UPRO、00631L、標普）"
              className="h-8 w-full rounded-lg border border-white/10 bg-slate-950 pl-8 pr-7 text-xs text-slate-100 outline-none focus:border-teal-400/60"
              value={query}
              onChange={(e) => setQuery(e.target.value)}
            />
            {query && (
              <button
                type="button"
                className="absolute right-2 top-2 text-slate-400 hover:text-slate-200"
                onClick={() => setQuery("")}
              >
                <X className="h-3.5 w-3.5" />
              </button>
            )}
          </div>

          <div className="mb-1.5 flex flex-wrap gap-1">
            {regionLabels.map((reg) => (
              <button
                key={reg.key}
                type="button"
                onClick={() => setRegion(reg.key)}
                className={`rounded-md px-2 py-1 text-[11px] font-medium transition ${
                  region === reg.key
                    ? "bg-sky-500/25 text-sky-200 ring-1 ring-sky-400/40"
                    : "bg-slate-950/70 text-slate-400 hover:text-slate-200"
                }`}
              >
                {reg.label}
              </button>
            ))}
          </div>

          <div className="mb-2 flex flex-wrap gap-1">
            {categoryLabels.map((cat) => (
              <button
                key={cat.key}
                type="button"
                onClick={() => setCategory(cat.key)}
                className={`rounded-md px-2 py-1 text-[11px] font-medium transition ${
                  category === cat.key
                    ? "bg-teal-500/25 text-teal-200 ring-1 ring-teal-400/40"
                    : "bg-slate-950/70 text-slate-400 hover:text-slate-200"
                }`}
              >
                {cat.label}
              </button>
            ))}
          </div>

          <div className="max-h-72 overflow-y-auto divide-y divide-white/5 rounded-lg border border-white/10 bg-slate-950/60">
            {filteredGroups.length === 0 ? (
              <div className="px-3 py-6 text-center text-xs text-slate-500">找不到符合的標的</div>
            ) : (
              filteredGroups.map((g) => {
                const isActive = currentGroup?.groupKey === g.groupKey;
                const daily = g.sources.find((s) => s.interval === "1d") ?? g.sources[0];
                return (
                  <button
                    key={g.groupKey}
                    type="button"
                    onClick={() => handleSelectGroup(g)}
                    className={`flex w-full items-center justify-between gap-2 px-3 py-2 text-left text-xs transition ${
                      isActive ? "bg-teal-500/20 text-teal-200" : "text-slate-200 hover:bg-white/5"
                    }`}
                  >
                    <div className="min-w-0">
                      <div className="truncate font-medium">{g.displayName}</div>
                      <div className="font-mono text-[10px] text-slate-400">
                        {g.symbol} ・ 週期：{g.sources.map((x) => x.interval).join(" / ")}
                      </div>
                    </div>
                    <span className="shrink-0 font-mono text-[10px] text-slate-500">
                      {daily?.bar_count ?? 0} 根
                    </span>
                  </button>
                );
              })
            )}
          </div>
        </div>
      )}
    </div>
  );
}
