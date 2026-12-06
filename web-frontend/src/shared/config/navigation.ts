import {
  Activity,
  BarChart3,
  BrainCircuit,
  ClipboardList,
  Database,
  Dices,
  Flame,
  GitBranch,
  Gauge,
  Grid3X3,
  Layers3,
  LineChart,
  LucideIcon,
  Radar,
  Settings,
  ShieldAlert,
  Telescope,
  WandSparkles
} from "lucide-react";
import type { AppFeature } from "./features";

export type NavItem = {
  to: string;
  labelKey: string;
  icon: LucideIcon;
  group?: NavGroup;
  feature?: AppFeature;
  end?: boolean;
};

export type NavGroup = "independentResearch" | "dataCenter" | "coreStrategy" | "management";

export const navGroups: Array<{ id: NavGroup; labelKey: string; defaultExpanded: boolean }> = [
  { id: "independentResearch", labelKey: "navGroup.independentResearch", defaultExpanded: true },
  { id: "dataCenter", labelKey: "navGroup.dataCenter", defaultExpanded: true },
  { id: "coreStrategy", labelKey: "navGroup.coreStrategy", defaultExpanded: false },
  { id: "management", labelKey: "navGroup.management", defaultExpanded: false }
];

export const navItems: NavItem[] = [
  { to: "/", labelKey: "nav.research", icon: Telescope, feature: "dashboard", end: true },

  // 1. 獨立研究工具（各自獨立、零負擔、不跟舊策略混在一起）
  { to: "/event-study", labelKey: "事件條件統計", icon: GitBranch, group: "independentResearch", feature: "backtesting" },
  { to: "/resonance-swing", labelKey: "多指標共鳴波段（股票／ETF）", icon: Radar, group: "independentResearch", feature: "backtesting" },
  { to: "/futures-leverage", labelKey: "多指標共鳴波段（期貨）", icon: Flame, group: "independentResearch", feature: "backtesting" },
  { to: "/tw-disposition", labelKey: "台股處置股研究", icon: ShieldAlert, group: "independentResearch", feature: "backtesting" },

  // 2. 資料中心（所有研究共用的行情底層）
  { to: "/data", labelKey: "nav.marketData", icon: Database, group: "dataCenter", feature: "backtesting" },
  { to: "/datasets", labelKey: "研究資料集", icon: Layers3, group: "dataCenter", feature: "backtesting" },
  { to: "/generator", labelKey: "行情產生器", icon: WandSparkles, group: "dataCenter", feature: "backtesting" },

  // 3. 核心策略研究（既有主策略相關的 9 個專屬頁面統一收攏）
  { to: "/backtesting", labelKey: "nav.backtesting", icon: BarChart3, group: "coreStrategy", feature: "backtesting" },
  { to: "/evolution", labelKey: "參數實驗室", icon: Layers3, group: "coreStrategy", feature: "backtesting" },
  { to: "/parameter-research", labelKey: "優化實驗室", icon: Grid3X3, group: "coreStrategy", feature: "backtesting" },
  { to: "/robustness", labelKey: "參數穩健性", icon: Grid3X3, group: "coreStrategy", feature: "backtesting" },
  { to: "/status", labelKey: "市場狀態", icon: Gauge, group: "coreStrategy", feature: "backtesting" },
  { to: "/dynamic-parameters", labelKey: "預測與動態參數", icon: BrainCircuit, group: "coreStrategy", feature: "backtesting" },
  { to: "/trend-geometry", labelKey: "走勢幾何預測", icon: BrainCircuit, group: "coreStrategy", feature: "backtesting" },
  { to: "/control-analysis", labelKey: "隨機對照研究", icon: Dices, group: "coreStrategy", feature: "backtesting" },
  { to: "/kline-inverse", labelKey: "K 線樣貌反推", icon: LineChart, group: "coreStrategy", feature: "backtesting" },

  // 4. 系統管理
  { to: "/tasks", labelKey: "計算任務", icon: ClipboardList, group: "management", feature: "backtesting" },
  { to: "/settings", labelKey: "nav.settings", icon: Settings, group: "management", feature: "settings" }
];

export const brandIcon = Activity;
