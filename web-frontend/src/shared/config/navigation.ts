import {
  Activity,
  BarChart3,
  BrainCircuit,
  ClipboardList,
  Compass,
  Cpu,
  Database,
  Dices,
  Flame,
  FlaskConical,
  GitBranch,
  Gauge,
  Grid3X3,
  Layers3,
  LineChart,
  LucideIcon,
  Radar,
  Settings,
  ShieldAlert,
  SlidersHorizontal,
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

export type NavGroup = "technicalAnalysis" | "eventResearch" | "dataCenter" | "management" | "deprecatedOld";

export const navGroups: Array<{ id: NavGroup; labelKey: string; defaultExpanded: boolean }> = [
  { id: "technicalAnalysis", labelKey: "navGroup.technicalAnalysis", defaultExpanded: true },
  { id: "eventResearch", labelKey: "navGroup.eventResearch", defaultExpanded: true },
  { id: "dataCenter", labelKey: "navGroup.dataCenter", defaultExpanded: true },
  { id: "management", labelKey: "navGroup.management", defaultExpanded: false },
  { id: "deprecatedOld", labelKey: "已淘汰舊方法", defaultExpanded: false }
];

export const navItems: NavItem[] = [
  { to: "/", labelKey: "nav.research", icon: Telescope, feature: "dashboard", end: true },

  { to: "/resonance-swing", labelKey: "股票／ETF 共鳴波段", icon: Radar, group: "technicalAnalysis", feature: "backtesting" },
  { to: "/futures-leverage", labelKey: "期貨共鳴波段", icon: Flame, group: "technicalAnalysis", feature: "backtesting" },
  { to: "/studio", labelKey: "操縱變因搜尋", icon: FlaskConical, group: "technicalAnalysis", feature: "backtesting" },
  { to: "/universe", labelKey: "全市場個股研究", icon: Compass, group: "technicalAnalysis", feature: "backtesting" },

  { to: "/event-study", labelKey: "事件條件統計", icon: GitBranch, group: "eventResearch", feature: "backtesting" },
  { to: "/tw-disposition", labelKey: "台股處置股研究", icon: ShieldAlert, group: "eventResearch", feature: "backtesting" },

  // 資料中心（所有研究共用的行情底層）
  { to: "/data", labelKey: "nav.marketData", icon: Database, group: "dataCenter", feature: "backtesting" },
  { to: "/datasets", labelKey: "研究資料集", icon: Layers3, group: "dataCenter", feature: "backtesting" },
  { to: "/generator", labelKey: "行情產生器", icon: WandSparkles, group: "dataCenter", feature: "backtesting" },

  // 系統管理
  { to: "/tasks", labelKey: "計算任務", icon: ClipboardList, group: "management", feature: "backtesting" },
  { to: "/settings", labelKey: "nav.settings", icon: Settings, group: "management", feature: "settings" },

  // 已淘汰舊方法
  { to: "/factor-research", labelKey: "因子研究", icon: FlaskConical, group: "deprecatedOld", feature: "backtesting" },
  { to: "/engine-research", labelKey: "引擎研究", icon: Cpu, group: "deprecatedOld", feature: "backtesting" },
  { to: "/behavior-research", labelKey: "行為研究", icon: SlidersHorizontal, group: "deprecatedOld", feature: "backtesting" },
  { to: "/factor-dynamic", labelKey: "因子動態研究", icon: Compass, group: "deprecatedOld", feature: "backtesting" },
  { to: "/backtesting", labelKey: "nav.backtesting", icon: BarChart3, group: "deprecatedOld", feature: "backtesting" },
  { to: "/robustness", labelKey: "參數穩健性", icon: Grid3X3, group: "deprecatedOld", feature: "backtesting" },
  { to: "/control-analysis", labelKey: "隨機對照研究", icon: Dices, group: "deprecatedOld", feature: "backtesting" },
  { to: "/evolution", labelKey: "參數實驗室", icon: Layers3, group: "deprecatedOld", feature: "backtesting" },
  { to: "/parameter-research", labelKey: "優化實驗室", icon: Grid3X3, group: "deprecatedOld", feature: "backtesting" },
  { to: "/status", labelKey: "市場狀態", icon: Gauge, group: "deprecatedOld", feature: "backtesting" },
  { to: "/dynamic-parameters", labelKey: "預測與動態參數", icon: BrainCircuit, group: "deprecatedOld", feature: "backtesting" },
  { to: "/trend-geometry", labelKey: "走勢幾何預測", icon: BrainCircuit, group: "deprecatedOld", feature: "backtesting" },
  { to: "/kline-inverse", labelKey: "K 線樣貌反推", icon: LineChart, group: "deprecatedOld", feature: "backtesting" }
];

export const brandIcon = Activity;
