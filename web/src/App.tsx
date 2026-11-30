import { useEffect, useState } from "react";
import { Activity, Bot, FileCode2, Languages, Layers, ListOrdered, Radio, Rss, Settings as Gear } from "lucide-react";
import { useApp } from "./state";
import { useT } from "./i18n";
import { speed } from "./format";
import Overview from "./pages/Overview";
import Policies from "./pages/Policies";
import Requests from "./pages/Requests";
import Rules from "./pages/Rules";
import Subscriptions from "./pages/Subscriptions";
import Agents from "./pages/Agents";
import Profile from "./pages/Profile";
import Settings from "./pages/Settings";

const pages = [
  { id: "overview", label: "nav.overview", icon: Activity, el: Overview },
  { id: "policies", label: "nav.policies", icon: Layers, el: Policies },
  { id: "requests", label: "nav.requests", icon: Radio, el: Requests },
  { id: "rules", label: "nav.rules", icon: ListOrdered, el: Rules },
  { id: "subscriptions", label: "nav.subscriptions", icon: Rss, el: Subscriptions },
  { id: "agents", label: "nav.agents", icon: Bot, el: Agents },
  { id: "profile", label: "nav.profile", icon: FileCode2, el: Profile },
  { id: "settings", label: "nav.settings", icon: Gear, el: Settings },
] as const;

export type PageId = (typeof pages)[number]["id"];

function initialPage(): PageId {
  const h = location.hash.slice(1) as PageId;
  return pages.some((p) => p.id === h) ? h : "overview";
}

export default function App() {
  const [page, setPage] = useState<PageId>(initialPage);
  const { status, offline, traffic } = useApp();
  const { t, toggle } = useT();
  useEffect(() => {
    history.replaceState(null, "", `#${page}`);
    const go = (e: Event) => setPage((e as CustomEvent<PageId>).detail);
    // ⌘1…⌘8 (Ctrl on Windows) switch pages.
    const key = (e: KeyboardEvent) => {
      if (!(e.metaKey || e.ctrlKey) || e.altKey || e.shiftKey) return;
      const i = Number(e.key) - 1;
      if (i >= 0 && i < pages.length) {
        e.preventDefault();
        setPage(pages[i].id);
      }
    };
    window.addEventListener("linker-go", go);
    window.addEventListener("keydown", key);
    return () => {
      window.removeEventListener("linker-go", go);
      window.removeEventListener("keydown", key);
    };
  }, [page]);
  const Page = pages.find((p) => p.id === page)!.el;
  const running = status?.running;

  return (
    <div className="flex h-full">
      <aside className="drag flex w-[208px] shrink-0 flex-col border-r border-line bg-sidebar/80 px-3 pb-3 pt-11 backdrop-blur-xl">
        <div className="mb-4 flex items-center gap-2.5 px-2">
          <Logo />
          <div className="min-w-0">
            <div className="text-[14px] font-semibold leading-tight">Linker</div>
            <div className="flex items-center gap-1.5 text-[11px] text-muted">
              <span className={`h-1.5 w-1.5 rounded-full ${offline ? "bg-bad" : running ? "bg-good" : "bg-muted/50"}`} />
              {offline ? t("state.offline") : running ? t("state.running") : t("state.stopped")}
            </div>
          </div>
        </div>
        <nav className="no-drag flex flex-col gap-0.5">
          {pages.map((p, i) => {
            const Icon = p.icon;
            const active = p.id === page;
            return (
              <button
                key={p.id}
                title={`${t(p.label)}  ${/Mac/.test(navigator.platform) ? "⌘" : "Ctrl+"}${i + 1}`}
                onClick={() => setPage(p.id)}
                className={`flex h-8 items-center gap-2.5 rounded-md px-2 text-[13px] transition-colors ${
                  active ? "bg-accent/15 font-medium text-accent" : "text-fg/80 hover:bg-fg/5"
                }`}
              >
                <Icon size={15} strokeWidth={active ? 2.2 : 1.8} />
                <span className="flex-1 text-left">{t(p.label)}</span>
                {p.id === "requests" && running && traffic && traffic.connections > 0 && (
                  <span className="rounded-full bg-fg/[0.07] px-1.5 text-[10px] tabular-nums text-muted">{traffic.connections}</span>
                )}
              </button>
            );
          })}
        </nav>
        <div className="no-drag mt-auto space-y-2 px-2 text-[11px] text-muted">
          {running && traffic && (
            <div className="space-y-0.5 font-mono tabular-nums">
              <div>↑ {speed(traffic.up_bps)}</div>
              <div>↓ {speed(traffic.down_bps)}</div>
            </div>
          )}
          {status && (
            <div>
              <div>{status.listen}</div>
              <div className="opacity-70">
                {status.core} {status.core_version}
              </div>
            </div>
          )}
          <button onClick={toggle} className="flex items-center gap-1 rounded px-1 py-0.5 -ml-1 hover:bg-fg/5 hover:text-fg" aria-label="Language">
            <Languages size={12} /> {t("lang")}
          </button>
        </div>
      </aside>
      <main className="flex min-w-0 flex-1 flex-col">{offline ? <Offline /> : <Page />}</main>
    </div>
  );
}

function Logo() {
  return (
    <svg width="28" height="28" viewBox="0 0 28 28" aria-hidden>
      <defs>
        <linearGradient id="lg" x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#3B82F6" />
          <stop offset="1" stopColor="#8B5CF6" />
        </linearGradient>
      </defs>
      <rect width="28" height="28" rx="7" fill="url(#lg)" />
      <path d="M9 8v12h10" stroke="white" strokeWidth="2.6" fill="none" strokeLinecap="round" strokeLinejoin="round" />
      <circle cx="19" cy="9" r="2.2" fill="white" />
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
