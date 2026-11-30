import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { api, type Delay, type Region, type Status, type Traffic } from "./api";
import { usePoll } from "./components/ui";

// App-wide state: daemon status and traffic (polled) and the latest latency results.
interface AppState {
  status?: Status;
  traffic?: Traffic;
  regions: Record<string, Region>;
  offline: boolean;
  refresh: () => void;
  delays: Record<string, Delay>;
  testing: Set<string>;
  runTest: (names: string[]) => Promise<void>;
}

const Ctx = createContext<AppState | null>(null);

export function AppStateProvider({ children }: { children: ReactNode }) {
  const { data: status, error, reload } = usePoll(api.status, 2000);
  const { data: traffic } = usePoll(api.traffic, 1000);
  // Measured exit countries fill in after Linker turns on; poll gently.
  const { data: regions } = usePoll(api.regions, 10000);
  const [delays, setDelays] = useState<Record<string, Delay>>({});
  const [testing, setTesting] = useState<Set<string>>(new Set());

  const runTest = useCallback(async (names: string[]) => {
    setTesting((s) => new Set([...s, ...names]));
    try {
      const res = await api.test({ names, timeout_ms: 5000 });
      setDelays((d) => {
        const next = { ...d };
        for (const r of res.results) next[r.name] = r;
        return next;
      });
    } finally {
      setTesting((s) => {
        const next = new Set(s);
        names.forEach((n) => next.delete(n));
        return next;
      });
    }
  }, []);

  // Test every node once when Linker turns on (or is already on at launch),
  // so latency badges are filled without the user asking.
  const wasRunning = useRef(false);
  useEffect(() => {
    const running = !!status?.running;
    if (running && !wasRunning.current) {
      const names = new Set<string>();
      for (const g of status?.groups ?? []) for (const m of g.members) if (m !== "DIRECT" && m !== "REJECT") names.add(m);
      if (names.size) runTest([...names]).catch(() => {});
    }
    wasRunning.current = running;
  }, [status?.running, status?.groups, runTest]);

  return (
    <Ctx.Provider value={{ status, traffic, regions: regions ?? {}, offline: !!error && !status, refresh: reload, delays, testing, runTest }}>{children}</Ctx.Provider>
  );
}

export function useApp() {
  const v = useContext(Ctx);
  if (!v) throw new Error("useApp outside provider");
  return v;
}

export function goTo(page: string) {
  window.dispatchEvent(new CustomEvent("linker-go", { detail: page }));
}
