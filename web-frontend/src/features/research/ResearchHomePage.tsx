import { useQuery } from "@tanstack/react-query";
import { Link } from "react-router-dom";
import {
  ArrowRight,
  Compass,
  Cpu,
  Database,
  Flame,
  FlaskConical,
  Layers3,
  Radar,
  SlidersHorizontal,
  WandSparkles,
  Workflow
} from "lucide-react";
import { resonanceApi } from "../../shared/services/resonance";
import { Card } from "../../shared/ui/Card";

export function ResearchHomePage() {
  const factorCov = useQuery({ queryKey: ["factor-research-coverage"], queryFn: () => resonanceApi.factorResearchCoverage() });
  const engineCov = useQuery({ queryKey: ["engine-research-coverage"], queryFn: () => resonanceApi.engineResearchCoverage() });
  const dynamicCov = useQuery({ queryKey: ["factor-dynamic-coverage"], queryFn: () => resonanceApi.factorDynamicCoverage() });
  const behaviorCov = useQuery({ queryKey: ["behavior-research-coverage"], queryFn: () => resonanceApi.behaviorResearchCoverage() });

  return (
    <section className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold text-slate-100">量化研究架構總覽</h1>
        <p className="mt-1 text-sm text-slate-400">
          邏輯：<span className="font-semibold text-teal-300">因子</span> →{" "}
          <span className="font-semibold text-sky-300">引擎</span> →{" "}
          <span className="font-semibold text-amber-300">模型</span> →{" "}
          <span className="font-semibold text-emerald-300">策略</span>{" "}
          <span className="text-slate-600">｜</span>{" "}
          行為：<span className="font-semibold text-cyan-300">方向 / 槓桿 / 倉位 / 停損停利</span>{" "}
          <span className="text-slate-600">｜</span>{" "}
          橫切：<span className="font-semibold text-violet-300">動態</span>
        </p>
      </div>

      <div className="grid gap-4 md:grid-cols-2 xl:grid-cols-4">
        <Link to="/factor-research" className="block">
          <Card className="h-full border-teal-400/25 transition hover:border-teal-400/60">
            <div className="flex items-center justify-between gap-2">
              <span className="rounded-full bg-teal-400/15 px-2.5 py-0.5 text-[11px] font-semibold text-teal-200">
                1. 單引擎
              </span>
              <FlaskConical className="h-5 w-5 text-teal-300" />
            </div>
            <h2 className="mt-3 text-base font-bold text-slate-100">因子研究</h2>
            <p className="mt-1.5 text-xs leading-5 text-slate-400">
              單／雙／多因子以 AND 連結的參數地形，驗證後永久快取。
            </p>
            <div className="mt-4 flex items-center justify-between border-t border-white/[0.06] pt-3 text-xs">
              <span className="font-mono text-teal-300">
                {factorCov.data ? `${factorCov.data.coverage_pct}% (${factorCov.data.completed_cells}/${factorCov.data.total_cells})` : "…"}
              </span>
              <span className="inline-flex items-center gap-1 text-teal-200">
                進入 <ArrowRight className="h-3.5 w-3.5" />
              </span>
            </div>
          </Card>
        </Link>

        <Link to="/engine-research" className="block">
          <Card className="h-full border-sky-400/20 transition hover:border-sky-400/55">
            <div className="flex items-center justify-between gap-2">
              <span className="rounded-full bg-sky-400/15 px-2.5 py-0.5 text-[11px] font-semibold text-sky-200">
                2. 多引擎
              </span>
              <Cpu className="h-5 w-5 text-sky-300" />
            </div>
            <h2 className="mt-3 text-base font-bold text-slate-100">引擎研究</h2>
            <p className="mt-1.5 text-xs leading-5 text-slate-400">
              將驗證因子視為獨立引擎，研究多引擎 OR / 等權 / 多數決 / AND 接力。
            </p>
            <div className="mt-4 flex items-center justify-between border-t border-white/[0.06] pt-3 text-xs">
              <span className="font-mono text-sky-300">
                {engineCov.data ? `${engineCov.data.coverage_pct}% (${engineCov.data.completed_cells}/${engineCov.data.total_cells})` : "…"}
              </span>
              <span className="inline-flex items-center gap-1 text-sky-200">
                進入 <ArrowRight className="h-3.5 w-3.5" />
              </span>
            </div>
          </Card>
        </Link>

        <Link to="/resonance-swing" className="block">
          <Card className="h-full border-amber-400/20 transition hover:border-amber-400/55">
            <div className="flex items-center justify-between gap-2">
              <span className="rounded-full bg-amber-400/15 px-2.5 py-0.5 text-[11px] font-semibold text-amber-200">
                3. 訊號成品
              </span>
              <Radar className="h-5 w-5 text-amber-300" />
            </div>
            <h2 className="mt-3 text-base font-bold text-slate-100">模型研究</h2>
            <p className="mt-1.5 text-xs leading-5 text-slate-400">
              單顆或多顆引擎組成的交易模型與實戰回測。
            </p>
            <div className="mt-4 flex items-center justify-end border-t border-white/[0.06] pt-3 text-xs">
              <span className="inline-flex items-center gap-1 text-amber-200">
                進入 <ArrowRight className="h-3.5 w-3.5" />
              </span>
            </div>
          </Card>
        </Link>

        <Link to="/futures-leverage" className="block">
          <Card className="h-full border-emerald-400/20 transition hover:border-emerald-400/55">
            <div className="flex items-center justify-between gap-2">
              <span className="rounded-full bg-emerald-400/15 px-2.5 py-0.5 text-[11px] font-semibold text-emerald-200">
                4. 頂層調度
              </span>
              <Workflow className="h-5 w-5 text-emerald-300" />
            </div>
            <h2 className="mt-3 text-base font-bold text-slate-100">策略研究</h2>
            <p className="mt-1.5 text-xs leading-5 text-slate-400">
              同時控制與調度多個模型的跨市場配置與風控方式。
            </p>
            <div className="mt-4 flex items-center justify-end border-t border-white/[0.06] pt-3 text-xs">
              <span className="inline-flex items-center gap-1 text-emerald-200">
                進入 <ArrowRight className="h-3.5 w-3.5" />
              </span>
            </div>
          </Card>
        </Link>
      </div>

      <div className="grid gap-4 md:grid-cols-2">
        <Link to="/behavior-research" className="block">
          <Card className="h-full border-cyan-400/25 bg-cyan-400/[0.03] transition hover:border-cyan-400/55">
            <div className="flex flex-wrap items-center justify-between gap-4">
              <div className="flex items-start gap-3">
                <SlidersHorizontal className="mt-0.5 h-6 w-6 shrink-0 text-cyan-300" />
                <div>
                  <div className="flex flex-wrap items-center gap-2">
                    <h2 className="text-base font-bold text-slate-100">行為研究</h2>
                    <span className="rounded-full bg-cyan-400/15 px-2.5 py-0.5 font-mono text-[11px] text-cyan-200">
                      {behaviorCov.data ? `${behaviorCov.data.coverage_pct}% (${behaviorCov.data.completed_cells}/${behaviorCov.data.total_cells})` : "…"}
                    </span>
                  </div>
                  <p className="mt-1 text-xs leading-5 text-slate-400">
                    固定相同邏輯（因子／引擎／模型），獨立掃描方向、槓桿、倉位與停損停利對績效的關係。
                  </p>
                </div>
              </div>
              <span className="inline-flex items-center gap-1.5 rounded-lg border border-cyan-400/30 bg-cyan-400/15 px-3 py-1.5 text-xs font-semibold text-cyan-200">
                進入 <ArrowRight className="h-3.5 w-3.5" />
              </span>
            </div>
          </Card>
        </Link>

        <Link to="/factor-dynamic" className="block">
          <Card className="h-full border-violet-400/25 bg-violet-400/[0.03] transition hover:border-violet-400/55">
            <div className="flex flex-wrap items-center justify-between gap-4">
              <div className="flex items-start gap-3">
                <Compass className="mt-0.5 h-6 w-6 shrink-0 text-violet-300" />
                <div>
                  <div className="flex flex-wrap items-center gap-2">
                    <h2 className="text-base font-bold text-slate-100">動態研究</h2>
                    <span className="rounded-full bg-violet-400/15 px-2.5 py-0.5 font-mono text-[11px] text-violet-200">
                      {dynamicCov.data ? `${dynamicCov.data.coverage_pct}% (${dynamicCov.data.completed_cells}/${dynamicCov.data.total_cells})` : "…"}
                    </span>
                  </div>
                  <p className="mt-1 text-xs leading-5 text-slate-400">
                    跨因子、引擎、模型、策略四層級，驗證狀態分叉與連續時間參數漂移。
                  </p>
                </div>
              </div>
              <span className="inline-flex items-center gap-1.5 rounded-lg border border-violet-400/30 bg-violet-400/15 px-3 py-1.5 text-xs font-semibold text-violet-200">
                進入 <ArrowRight className="h-3.5 w-3.5" />
              </span>
            </div>
          </Card>
        </Link>
      </div>

      <div className="grid gap-3 md:grid-cols-2 xl:grid-cols-4">
        <Link to="/data" className="block">
          <Card className="h-full transition hover:border-white/20">
            <div className="flex items-center justify-between text-sm font-semibold text-slate-100">
              <span className="flex items-center gap-2"><Database className="h-4 w-4 text-teal-300" />行情資料</span>
              <ArrowRight className="h-3.5 w-3.5 text-slate-500" />
            </div>
          </Card>
        </Link>
        <Link to="/datasets" className="block">
          <Card className="h-full transition hover:border-white/20">
            <div className="flex items-center justify-between text-sm font-semibold text-slate-100">
              <span className="flex items-center gap-2"><Layers3 className="h-4 w-4 text-sky-300" />研究資料集</span>
              <ArrowRight className="h-3.5 w-3.5 text-slate-500" />
            </div>
          </Card>
        </Link>
        <Link to="/generator" className="block">
          <Card className="h-full transition hover:border-white/20">
            <div className="flex items-center justify-between text-sm font-semibold text-slate-100">
              <span className="flex items-center gap-2"><WandSparkles className="h-4 w-4 text-amber-300" />行情產生器</span>
              <ArrowRight className="h-3.5 w-3.5 text-slate-500" />
            </div>
          </Card>
        </Link>
        <Link to="/futures-leverage" className="block">
          <Card className="h-full transition hover:border-white/20">
            <div className="flex items-center justify-between text-sm font-semibold text-slate-100">
              <span className="flex items-center gap-2"><Flame className="h-4 w-4 text-rose-300" />期貨模型與策略庫</span>
              <ArrowRight className="h-3.5 w-3.5 text-slate-500" />
            </div>
          </Card>
        </Link>
      </div>
    </section>
  );
}
