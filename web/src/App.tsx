import { useEffect, useState } from "react";
import { Activity, FileCode2, Layers, ListOrdered, Rss, Bot } from "lucide-react";
import { useApp } from "./state";
import Overview from "./pages/Overview";
import Policies from "./pages/Policies";
import Rules from "./pages/Rules";
import Subscriptions from "./pages/Subscriptions";
import Agents from "./pages/Agents";
import Profile from "./pages/Profile";

const pages = [
  { id: "overview", label: "Overview", icon: Activity, el: Overview },
  { id: "policies", label: "Policies", icon: Layers, el: Policies },
  { id: "rules", label: "Rules", icon: ListOrdered, el: Rules },
  { id: "subscriptions", label: "Subscriptions", icon: Rss, el: Subscriptions },
  { id: "agents", label: "Agents", icon: Bot, el: Agents },
  { id: "profile", label: "Profile", icon: FileCode2, el: Profile },
] as const;

type PageId = (typeof pages)[number]["id"];

function initialPage(): PageId {
  const h = location.hash.slice(1) as PageId;
  return pages.some((p) => p.id === h) ? h : "overview";
}

export default function App() {
  const [page, setPage] = useState<PageId>(initialPage);
  const { status, offline } = useApp();
  useEffect(() => {
    history.replaceState(null, "", `#${page}`);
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
              {offline ? "Daemon offline" : running ? "Running" : "Stopped"}
            </div>
          </div>
        </div>
        <nav className="no-drag flex flex-col gap-0.5">
          {pages.map((p) => {
            const Icon = p.icon;
            const active = p.id === page;
            return (
              <button
                key={p.id}
                onClick={() => setPage(p.id)}
                className={`flex h-8 items-center gap-2.5 rounded-md px-2 text-[13px] transition-colors ${
                  active ? "bg-accent/15 font-medium text-accent" : "text-fg/80 hover:bg-fg/5"
                }`}
              >
                <Icon size={15} strokeWidth={active ? 2.2 : 1.8} />
                {p.label}
              </button>
            );
          })}
        </nav>
        <div className="mt-auto px-2 text-[11px] text-muted">
          {status ? (
            <>
              <div>{status.listen}</div>
              <div className="opacity-70">
                {status.core} {status.core_version}
              </div>
            </>
          ) : null}
        </div>
      </aside>
      <main className="flex min-w-0 flex-1 flex-col">
        {offline ? <Offline /> : <Page />}
      </main>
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
  return (
    <div className="flex flex-1 items-center justify-center p-8">
      <div className="card max-w-sm p-6 text-center">
        <div className="text-[15px] font-semibold">Can't reach the Linker daemon</div>
        <p className="mt-2 text-muted">
          Start it with <code className="selectable rounded bg-fg/5 px-1 font-mono">linker daemon run</code>. This page reconnects by itself.
        </p>
      </div>
    </div>
  );
}
