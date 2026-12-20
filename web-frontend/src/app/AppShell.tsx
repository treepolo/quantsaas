import { type ReactElement, useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { NavLink, useLocation, useNavigate, useOutlet } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { ChevronDown, LogOut, Menu, X } from "lucide-react";
import { AppBackground } from "./AppBackground";
import { useAuth } from "./AuthProvider";
import { useI18n } from "../i18n/useI18n";
import { hasFeature } from "../shared/config/features";
import { brandIcon as BrandIcon, navGroups, navItems, type NavGroup } from "../shared/config/navigation";
import { cn } from "../shared/lib/cn";
import { ScrollMemoryContext } from "../shared/lib/keepAlive";
import { systemApi } from "../shared/services/system";
import { Button } from "../shared/ui/Button";
import { defaultSystemStatus, useSystemStatusStore } from "../stores/systemStatusStore";
import { PageErrorBoundary } from "./PageErrorBoundary";

function Sidebar({ mobileOpen, onCloseMobile }: { mobileOpen: boolean; onCloseMobile: () => void }) {
  const { t } = useI18n();
  const location = useLocation();
  const visibleItems = navItems.filter((item) => !item.feature || hasFeature(item.feature));
  const overviewItem = visibleItems.find((item) => !item.group);
  const activeGroup = visibleItems.find((item) => item.to !== "/" && location.pathname.startsWith(item.to))?.group;
  const [expandedGroups, setExpandedGroups] = useState<Record<NavGroup, boolean>>(() => {
    const initial = {} as Record<NavGroup, boolean>;
    for (const group of navGroups) {
      initial[group.id] = group.defaultExpanded || group.id === activeGroup;
    }
    return initial;
  });

  useEffect(() => {
    if (activeGroup) {
      setExpandedGroups((prev) => (prev[activeGroup] ? prev : { ...prev, [activeGroup]: true }));
    }
  }, [activeGroup]);

  useEffect(() => {
    onCloseMobile();
  }, [location.pathname, onCloseMobile]);

  const toggleGroup = (id: NavGroup) => {
    setExpandedGroups((prev) => ({ ...prev, [id]: !prev[id] }));
  };

  const renderItem = (item: (typeof navItems)[number]) => (
    <NavLink
      key={item.to}
      to={item.to}
      end={item.end}
      className={({ isActive }) =>
        cn(
          "group flex h-10 items-center gap-3 rounded-lg border px-3 text-sm font-medium transition duration-150",
          isActive
            ? "border-[#2dd4bf]/20 bg-[#2dd4bf]/[0.09] text-[#2dd4bf] shadow-[inset_0_0_20px_rgb(45_212_191/0.06)]"
            : "border-transparent text-slate-400 hover:bg-white/[0.04] hover:text-slate-100"
        )
      }
      title={t(item.labelKey)}
    >
      <item.icon className="h-4 w-4 shrink-0" />
      <span className="truncate">{t(item.labelKey)}</span>
    </NavLink>
  );

  const navContent = (
    <>
      <div className="flex h-16 items-center justify-between gap-3 px-1">
        <div className="flex items-center gap-3">
          <div className="flex h-9 w-9 items-center justify-center rounded-lg border border-[#ff8c6b]/25 bg-[#ff8c6b]/10 shadow-[0_0_30px_rgb(255_140_107/0.2)]">
            <BrandIcon className="h-5 w-5 text-[#ff8c6b]" />
          </div>
          <div>
            <div className="text-sm font-bold uppercase tracking-wider text-slate-100">{t("app.name")}</div>
            <div className="text-[11px] text-slate-500">{t("app.tagline")}</div>
          </div>
        </div>
        <button
          type="button"
          onClick={onCloseMobile}
          className="rounded-lg p-2 text-slate-400 hover:bg-white/[0.06] hover:text-slate-100 lg:hidden"
          aria-label="關閉選單"
        >
          <X className="h-5 w-5" />
        </button>
      </div>
      <nav className="custom-scrollbar mt-2 flex flex-1 flex-col gap-1 overflow-y-auto pb-4">
        {overviewItem && renderItem(overviewItem)}
        <div className="my-2 border-t border-white/[0.06]" />
        {navGroups.map((group) => {
          const items = visibleItems.filter((item) => item.group === group.id);
          if (items.length === 0) return null;
          const expanded = Boolean(expandedGroups[group.id]);
          return (
            <div key={group.id} className="mb-1 space-y-1">
              <button
                type="button"
                className="flex h-8 w-full items-center justify-between rounded-lg px-2.5 text-left text-xs font-semibold tracking-wide text-slate-400 transition hover:bg-white/[0.04] hover:text-slate-200"
                onClick={() => toggleGroup(group.id)}
                aria-expanded={expanded}
              >
                <span>{t(group.labelKey)}</span>
                <ChevronDown className={cn("h-3.5 w-3.5 transition-transform", expanded && "rotate-180")} />
              </button>
              {expanded && <div className="space-y-0.5 pl-1">{items.map(renderItem)}</div>}
            </div>
          );
        })}
      </nav>
    </>
  );

  return (
    <>
      {/* Desktop fixed sidebar */}
      <aside className="fixed inset-y-0 left-0 z-30 hidden h-screen w-64 flex-col border-r border-white/[0.06] bg-[#020617]/75 px-3 backdrop-blur-xl lg:flex">
        {navContent}
      </aside>
      {/* Mobile slide-over drawer */}
      {mobileOpen && (
        <div className="fixed inset-0 z-50 lg:hidden">
          <div className="absolute inset-0 bg-slate-950/75 backdrop-blur-sm" onClick={onCloseMobile} />
          <aside className="relative z-10 flex h-full w-72 max-w-[84vw] flex-col border-r border-white/10 bg-[#020617]/95 px-3 shadow-2xl">
            {navContent}
          </aside>
        </div>
      )}
    </>
  );
}

function Topbar({ onOpenMobile }: { onOpenMobile: () => void }) {
  const { t } = useI18n();
  const { user, logout } = useAuth();
  const navigate = useNavigate();
  const location = useLocation();
  const currentItem = navItems.find((item) => (item.end ? location.pathname === item.to : item.to !== "/" && location.pathname.startsWith(item.to)));

  return (
    <header className="sticky top-0 z-20 flex h-14 items-center justify-between gap-3 border-b border-white/[0.05] bg-[#020617]/70 px-3 backdrop-blur-xl lg:h-16 lg:px-6">
      <div className="flex min-w-0 items-center gap-2">
        <button
          type="button"
          onClick={onOpenMobile}
          className="inline-flex h-9 w-9 items-center justify-center rounded-lg border border-white/10 bg-white/[0.04] text-slate-200 hover:bg-white/[0.08] lg:hidden"
          aria-label="開啟導覽選單"
        >
          <Menu className="h-5 w-5" />
        </button>
        <span className="truncate text-sm font-semibold text-slate-200 lg:hidden">
          {currentItem ? t(currentItem.labelKey) : t("app.name")}
        </span>
      </div>
      <div className="flex items-center gap-2 rounded-lg border border-white/5 bg-white/[0.03] px-2 py-1">
        <button
          className="flex max-w-[140px] items-center gap-1.5 truncate px-1 text-xs text-slate-300 sm:max-w-[180px] sm:text-sm"
          onClick={() => navigate("/settings")}
        >
          <span className="truncate">{user?.email ?? t("common.unknown")}</span>
          <ChevronDown className="h-4 w-4 shrink-0 text-slate-500" />
        </button>
        <Button variant="ghost" className="h-8 min-h-8 px-2" icon={LogOut} onClick={logout} title={t("common.logout")} />
      </div>
    </header>
  );
}

export function AppShell() {
  const setStatus = useSystemStatusStore((state) => state.setStatus);
  const location = useLocation();
  const outlet = useOutlet();
  const [mobileOpen, setMobileOpen] = useState(false);

  const visitedRef = useRef<Array<{ path: string; element: ReactElement }>>([]);
  if (outlet && !visitedRef.current.some((entry) => entry.path === location.pathname)) {
    visitedRef.current.push({ path: location.pathname, element: outlet });
  }

  const [subKeys, setSubKeys] = useState<Record<string, string>>({});
  const setRouteSubKey = useCallback((routePath: string, subKey: string) => {
    setSubKeys((prev) => (prev[routePath] === subKey ? prev : { ...prev, [routePath]: subKey }));
  }, []);
  const scrollCtxValue = useMemo(() => ({ setRouteSubKey }), [setRouteSubKey]);

  const compositeScrollKey = `${location.pathname}::${subKeys[location.pathname] ?? ""}`;
  const mainRef = useRef<HTMLElement | null>(null);
  const scrollPosRef = useRef<Record<string, number>>({});
  const activeScrollKeyRef = useRef<string>(compositeScrollKey);
  const latestScrollKeyRef = useRef<string>(compositeScrollKey);
  latestScrollKeyRef.current = compositeScrollKey;

  const handleMainScroll = useCallback(() => {
    const el = mainRef.current;
    if (!el) return;
    if (activeScrollKeyRef.current === latestScrollKeyRef.current) {
      scrollPosRef.current[activeScrollKeyRef.current] = el.scrollTop;
    }
  }, []);

  useLayoutEffect(() => {
    const el = mainRef.current;
    if (el) {
      el.scrollTop = scrollPosRef.current[compositeScrollKey] ?? 0;
    }
    activeScrollKeyRef.current = compositeScrollKey;
    const raf = window.requestAnimationFrame(() => {
      window.dispatchEvent(new Event("resize"));
    });
    return () => window.cancelAnimationFrame(raf);
  }, [compositeScrollKey]);

  const { data } = useQuery({
    queryKey: ["system-status"],
    queryFn: () => systemApi.status().catch(() => defaultSystemStatus),
    refetchInterval: 30_000
  });

  useEffect(() => {
    if (data) setStatus(data);
  }, [data, setStatus]);

  return (
    <div className="relative h-screen overflow-hidden text-slate-200">
      <AppBackground />
      <Sidebar mobileOpen={mobileOpen} onCloseMobile={() => setMobileOpen(false)} />
      <div className="flex h-screen min-h-0 flex-col lg:pl-64">
        <Topbar onOpenMobile={() => setMobileOpen(true)} />
        <main
          ref={mainRef}
          onScroll={handleMainScroll}
          className="custom-scrollbar min-h-0 flex-1 overflow-y-auto p-3 sm:p-4 lg:p-6"
        >
          <ScrollMemoryContext.Provider value={scrollCtxValue}>
            <div className="mx-auto max-w-[1800px]">
              {visitedRef.current.map((entry) => {
                const isActive = entry.path === location.pathname;
                return (
                  <div
                    key={entry.path}
                    className={isActive ? "block" : "hidden"}
                    aria-hidden={!isActive}
                  >
                    <PageErrorBoundary resetKey={entry.path}>{entry.element}</PageErrorBoundary>
                  </div>
                );
              })}
            </div>
          </ScrollMemoryContext.Provider>
        </main>
      </div>
    </div>
  );
}
