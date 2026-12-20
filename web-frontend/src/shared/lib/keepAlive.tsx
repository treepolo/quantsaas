import {
  createContext,
  useContext,
  useEffect,
  useRef,
  useState,
  type ReactNode
} from "react";

export type ScrollMemoryContextValue = {
  setRouteSubKey: (routePath: string, subKey: string) => void;
};

export const ScrollMemoryContext = createContext<ScrollMemoryContextValue | null>(null);

/** Registers the active in-page tab/sub-tab key for per-(route, tab) scroll restoration. */
export function useRouteTabScroll(routePath: string, subKey: string) {
  const ctx = useContext(ScrollMemoryContext);
  const setRouteSubKey = ctx?.setRouteSubKey;
  useEffect(() => {
    if (setRouteSubKey) {
      setRouteSubKey(routePath, subKey);
    }
  }, [setRouteSubKey, routePath, subKey]);
}

/**
 * Lazily mounts children the first time `active` is true, then keeps them
 * mounted (`display: none` when inactive) so form inputs, selections, and
 * charts are preserved across tab switches.
 */
export function KeepAlivePane({
  active,
  children,
  className
}: {
  active: boolean;
  children: ReactNode;
  className?: string;
}) {
  const [mounted, setMounted] = useState(active);
  const prevActiveRef = useRef(active);

  useEffect(() => {
    if (active && !mounted) {
      setMounted(true);
    }
  }, [active, mounted]);

  useEffect(() => {
    const wasActive = prevActiveRef.current;
    prevActiveRef.current = active;
    if (active && !wasActive) {
      const raf = window.requestAnimationFrame(() => {
        window.dispatchEvent(new Event("resize"));
      });
      return () => window.cancelAnimationFrame(raf);
    }
  }, [active]);

  if (!mounted && !active) {
    return null;
  }

  return (
    <div className={active ? (className ?? "") : "hidden"} aria-hidden={!active}>
      {children}
    </div>
  );
}
