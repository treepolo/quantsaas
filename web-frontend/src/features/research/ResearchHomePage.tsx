import { Link } from "react-router-dom";
import {
  AreaChart,
  BrainCircuit,
  Database,
  Dices,
  FlaskConical,
  Gauge,
  GitBranch,
  Grid3X3,
  LineChart,
  Radar,
  ShieldAlert
} from "lucide-react";
import { useI18n } from "../../i18n/useI18n";
import { Card, CardDescription, CardHeader, CardTitle } from "../../shared/ui/Card";

const independentTools = [
  {
    to: "/event-study",
    icon: GitBranch,
    title: "事件條件統計與情境分支",
    body: "以動態門檻與波段觸發統計漲跌機率、幅度、耗時與收復速度，並支援多層假設分支。"
  },
  {
    to: "/resonance-swing",
    icon: Radar,
    title: "多指標共鳴波段系統",
    body: "結合 MA / RSI / MACD / KDJ / BOLL 五指標共鳴，繪製左右側訊號並以滿倉多空停損回測。"
  },
  {
    to: "/tw-disposition",
    icon: ShieldAlert,
    title: "台股處置股極簡策略研究",
    body: "同步 TWSE / TPEx 官方處置公告與 2026/08 新舊制分盤資訊，按需補抓個股日 K 回測。"
  }
];

const dataAndCoreItems = [
  { to: "/data", icon: Database, title: "行情資料", body: "匯入加密貨幣、美股與台股日線行情並檢視 K 線圖。" },
  { to: "/backtesting", icon: AreaChart, title: "核心策略回測", body: "用歷史資料檢查主策略參數表現與淨值變化。" },
  { to: "/evolution", icon: FlaskConical, title: "參數實驗室", body: "管理候選、已採用參數與歷史進化搜尋任務。" },
  { to: "/robustness", icon: Grid3X3, title: "參數穩健性", body: "用一維、二維與多尺度區域檢查參數附近是否穩定。" },
  { to: "/status", icon: Gauge, title: "市場狀態", body: "查看目前市場判斷與主策略狀態。" },
  { to: "/dynamic-parameters", icon: BrainCircuit, title: "預測與動態參數", body: "建立樣本外預測、結構狀態與每日有效參數。" },
  { to: "/control-analysis", icon: Dices, title: "隨機對照研究", body: "比較合法隨機參數、無意義規則與曝險順序打亂結果。" },
  { to: "/kline-inverse", icon: LineChart, title: "K 線樣貌反推", body: "固定參數，搜尋可跑贏基準且具多樣性的合成 K 線樣貌。" }
];

export function ResearchHomePage() {
  const { t } = useI18n();

  return (
    <section className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-slate-100">{t("research.title")}</h1>
        <p className="mt-1 text-sm text-slate-400">{t("research.subtitle")}</p>
      </div>

      <div className="space-y-2.5">
        <h2 className="text-xs font-semibold uppercase tracking-wider text-teal-300">獨立研究工具</h2>
        <div className="grid gap-3 md:grid-cols-3">
          {independentTools.map((item) => {
            const Icon = item.icon;
            return (
              <Link key={item.to} to={item.to} className="block">
                <Card className="h-full border-teal-400/20 transition hover:border-teal-400/50 hover:bg-white/[0.04]">
                  <CardHeader className="mb-0">
                    <div>
                      <CardTitle>{item.title}</CardTitle>
                      <CardDescription>{item.body}</CardDescription>
                    </div>
                    <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg border border-[#2dd4bf]/25 bg-[#2dd4bf]/10">
                      <Icon className="h-5 w-5 text-[#99f6e4]" />
                    </div>
                  </CardHeader>
                </Card>
              </Link>
            );
          })}
        </div>
      </div>

      <div className="space-y-2.5">
        <h2 className="text-xs font-semibold uppercase tracking-wider text-slate-400">資料中心與核心策略研究</h2>
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-4">
          {dataAndCoreItems.map((item) => {
            const Icon = item.icon;
            return (
              <Link key={item.to} to={item.to} className="block">
                <Card className="h-full transition hover:border-white/15">
                  <CardHeader className="mb-0">
                    <div>
                      <CardTitle className="text-sm">{item.title}</CardTitle>
                      <CardDescription className="text-xs">{item.body}</CardDescription>
                    </div>
                    <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg border border-white/10 bg-white/[0.04]">
                      <Icon className="h-4 w-4 text-slate-300" />
                    </div>
                  </CardHeader>
                </Card>
              </Link>
            );
          })}
        </div>
      </div>
    </section>
  );
}
