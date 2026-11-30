import { useEffect, useState } from "react";
import {
  Activity,
  AppWindow,
  Bot,
  ChevronRight,
  FileCode2,
  Globe2,
  House,
  Languages,
  Layers,
  ListOrdered,
  Radio,
  Rss,
  Settings as Gear,
} from "lucide-react";
import { useApp } from "./state";
import { useT } from "./i18n";
import { speed } from "./format";
import Home from "./pages/Home";
import Locations from "./pages/Locations";
import Apps from "./pages/Apps";
import Overview from "./pages/Overview";
import Policies from "./pages/Policies";
import Requests from "./pages/Requests";
import Rules from "./pages/Rules";
import Subscriptions from "./pages/Subscriptions";
import Agents from "./pages/Agents";
import Profile from "./pages/Profile";
import Settings from "./pages/Settings";

// Everyday pages first; what only experts and agents need sits in Advanced.
const main = [
  { id: "home", label: "nav.home", icon: House, el: Home },
  { id: "locations", label: "nav.locations", icon: Globe2, el: Locations },
  { id: "apps", label: "nav.apps", icon: AppWindow, el: Apps },
  { id: "agents", label: "nav.ai", icon: Bot, el: Agents },
  { id: "settings", label: "nav.settings", icon: Gear, el: Settings },
] as const;
const advanced = [
  { id: "policies", label: "nav.policies", icon: Layers, el: Policies },
  { id: "requests", label: "nav.requests", icon: Radio, el: Requests },
  { id: "rules", label: "nav.rules", icon: ListOrdered, el: Rules },
  { id: "subscriptions", label: "nav.subscriptions", icon: Rss, el: Subscriptions },
  { id: "overview", label: "nav.diagnostics", icon: Activity, el: Overview },
  { id: "profile", label: "nav.profile", icon: FileCode2, el: Profile },
] as const;
const pages = [...main, ...advanced];

export type PageId = (typeof pages)[number]["id"];

function initialPage(): PageId {
  const h = location.hash.slice(1) as PageId;
  return pages.some((p) => p.id === h) ? h : "home";
}

function stored(key: string, def: boolean) {
  try {
    const v = localStorage.getItem(key);
    return v === null ? def : v === "1";
  } catch {
    return def;
  }
}

export default function App() {
  const [page, setPage] = useState<PageId>(initialPage);
  const [showAdvanced, setShowAdvanced] = useState(() => stored("linker.advanced", false) || advanced.some((p) => p.id === initialPage()));
  const { status, offline, traffic } = useApp();
  const { t, toggle } = useT();
  useEffect(() => {
    history.replaceState(null, "", `#${page}`);
    const go = (e: Event) => {
      const id = (e as CustomEvent<PageId>).detail;
      if (advanced.some((p) => p.id === id)) setShowAdvanced(true);
      setPage(id);
    };
    // ⌘1…⌘5 (Ctrl on Windows) switch the main pages.
    const key = (e: KeyboardEvent) => {
      if (!(e.metaKey || e.ctrlKey) || e.altKey || e.shiftKey) return;
      const i = Number(e.key) - 1;
      if (i >= 0 && i < main.length) {
        e.preventDefault();
        setPage(main[i].id);
      }
    };
    window.addEventListener("linker-go", go);
    window.addEventListener("keydown", key);
    return () => {
      window.removeEventListener("linker-go", go);
      window.removeEventListener("keydown", key);
    };
  }, [page]);
  useEffect(() => {
    try {
      localStorage.setItem("linker.advanced", showAdvanced ? "1" : "0");
    } catch {
      // storage unavailable
    }
  }, [showAdvanced]);
  const Page = pages.find((p) => p.id === page)!.el;
  const running = status?.running;
  const mac = /Mac/.test(navigator.platform);

  const item = (p: (typeof pages)[number], i?: number) => {
    const Icon = p.icon;
    const active = p.id === page;
    return (
      <button
        key={p.id}
        onClick={() => setPage(p.id)}
        title={i !== undefined ? `${t(p.label)}  ${mac ? "⌘" : "Ctrl+"}${i + 1}` : t(p.label)}
        className={`flex h-9 items-center gap-3 rounded-lg px-3 text-[13.5px] transition-colors ${
          active ? "bg-panel font-medium text-fg shadow-card" : "text-fg/70 hover:bg-fg/[0.04] hover:text-fg"
        }`}
      >
        <Icon size={16} strokeWidth={active ? 2.1 : 1.7} className={active ? "text-accent2" : ""} />
        <span className="flex-1 text-left">{t(p.label)}</span>
        {p.id === "requests" && running && traffic && traffic.connections > 0 && (
          <span className="rounded-full bg-fg/[0.07] px-1.5 text-[10px] tabular-nums text-muted">{traffic.connections}</span>
        )}
      </button>
    );
  };

  return (
    <div className="flex h-full">
      <aside className="drag flex w-[220px] shrink-0 flex-col bg-sidebar px-3.5 pb-4 pt-12">
        <div className="mb-6 flex items-center gap-3 px-2">
          <Logo />
          <div className="min-w-0">
            <div className="text-[15px] font-semibold leading-tight">Linker</div>
            <div className="mt-0.5 flex items-center gap-1.5 text-[11.5px] text-muted">
              <span className={`h-1.5 w-1.5 rounded-full ${offline ? "bg-bad" : running ? "bg-good" : "bg-muted/50"}`} />
              {offline ? t("state.offline") : running ? t("home.connected") : t("home.notConnected")}
            </div>
          </div>
        </div>
        <nav className="no-drag flex flex-col gap-1">{main.map((p, i) => item(p, i))}</nav>
        <button
          className="no-drag mt-6 flex items-center gap-1.5 px-3 text-[11.5px] font-medium uppercase tracking-wide text-muted hover:text-fg"
          onClick={() => setShowAdvanced((v) => !v)}
          aria-expanded={showAdvanced}
        >
          <ChevronRight size={12} className={`transition-transform ${showAdvanced ? "rotate-90" : ""}`} />
          {t("nav.advanced")}
        </button>
        {showAdvanced && <nav className="no-drag mt-1 flex flex-col gap-1">{advanced.map((p) => item(p))}</nav>}
        <div className="no-drag mt-auto space-y-2 px-3 text-[11px] text-muted">
          {running && traffic && (
            <div className="font-mono tabular-nums">
              ↓ {speed(traffic.down_bps)} · ↑ {speed(traffic.up_bps)}
            </div>
          )}
          <button onClick={toggle} className="-ml-1 flex items-center gap-1 rounded px-1 py-0.5 hover:bg-fg/5 hover:text-fg" aria-label="Language">
            <Languages size={12} /> {t("lang")}
          </button>
        </div>
      </aside>
      <main className="flex min-w-0 flex-1 flex-col bg-bg">
        <div className="mx-auto flex w-full max-w-[1080px] min-h-0 flex-1 flex-col">{offline ? <Offline /> : <Page />}</div>
      </main>
    </div>
  );
}

function Logo() {
  return (
    <svg width="30" height="30" viewBox="0 0 28 28" aria-hidden>
      <rect width="28" height="28" rx="8" fill="rgb(var(--accent))" />
      <path d="M9 8v12h10" stroke="rgb(var(--bg))" strokeWidth="2.6" fill="none" strokeLinecap="round" strokeLinejoin="round" />
      <circle cx="19" cy="9" r="2.2" fill="rgb(var(--warn))" />
    </svg>
  );
}

function Offline() {
  const { t } = useT();
  const [before, after] = t("offline.body").split("{cmd}");
  return (
    <div className="flex flex-1 items-center justify-center p-8">
      <div className="card max-w-sm p-6 text-center">
        <div className="text-[15px] font-semibold">{t("offline.title")}</div>
        <p className="mt-2 text-muted">
          {before}
          <code className="selectable rounded bg-fg/5 px-1 font-mono">linker daemon run</code>
          {after}
        </p>
      </div>
    </div>
  );
}
