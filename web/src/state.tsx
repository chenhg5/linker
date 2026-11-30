import { createContext, useCallback, useContext, useState, type ReactNode } from "react";
import { api, type Delay, type Status, type Traffic } from "./api";
import { usePoll } from "./components/ui";

// App-wide state: daemon status and traffic (polled) and the latest latency results.
interface AppState {
  status?: Status;
  traffic?: Traffic;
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

  return (
    <Ctx.Provider value={{ status, traffic, offline: !!error && !status, refresh: reload, delays, testing, runTest }}>{children}</Ctx.Provider>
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
