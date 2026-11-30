import { useState } from "react";
import { ArrowRight, Globe2, Loader2, Power, Search, Zap } from "lucide-react";
import { api, type Explanation } from "../api";
import { useApp } from "../state";
import { Latency, PageHeader, Segmented, Switch, useToast } from "../components/ui";

const modes = [
  { value: "rule", label: "Rule" },
  { value: "global", label: "Global" },
  { value: "direct", label: "Direct" },
] as const;

export default function Overview() {
  const { status, refresh, delays, runTest, testing } = useApp();
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  if (!status) return null;
  const sp = status.system_proxy;

  const act = async (fn: () => Promise<{ summary: string; warnings?: string[] }>) => {
    setBusy(true);
    try {
      const ch = await fn();
      toast.ok(ch.summary);
      ch.warnings?.forEach((w) => toast.fail(w));
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(false);
      refresh();
    }
  };

  const groups = status.groups ?? [];
  return (
    <>
      <PageHeader title="Overview" subtitle={status.running ? `Proxy listening on ${status.listen}` : "The proxy core is stopped"} />
      <div className="flex-1 overflow-y-auto px-6 pb-6">
        <div className="grid gap-4 lg:grid-cols-[1.4fr_1fr]">
          {/* Power */}
          <section className="card relative overflow-hidden p-5">
            <div
              className={`pointer-events-none absolute -right-16 -top-16 h-56 w-56 rounded-full blur-3xl transition-colors ${
                status.running ? "bg-good/20" : "bg-fg/5"
              }`}
            />
            <div className="relative flex items-center gap-5">
              <button
                aria-label={status.running ? "Stop" : "Start"}
                disabled={busy}
                onClick={() => act(() => (status.running ? api.stop() : api.start(true)))}
                className={`flex h-16 w-16 shrink-0 items-center justify-center rounded-full transition-all ${
                  status.running
                    ? "bg-good text-white shadow-[0_8px_24px_-6px_rgb(var(--good)/0.6)]"
                    : "bg-fg/[0.07] text-muted hover:bg-fg/10 hover:text-fg"
                }`}
              >
                {busy ? <Loader2 className="animate-spin" size={26} /> : <Power size={26} strokeWidth={2.4} />}
              </button>
              <div className="min-w-0">
                <div className="text-[20px] font-semibold tracking-tight">{status.running ? "Linker is on" : "Linker is off"}</div>
                <div className="mt-0.5 text-muted">
                  {status.running ? `${status.nodes} nodes · ${groups.length} policy groups` : "Start to route traffic through your rules"}
                </div>
                {status.last_error && <div className="mt-1 text-[12px] text-bad">{status.last_error}</div>}
              </div>
            </div>
            <div className="relative mt-5 flex flex-wrap items-center justify-between gap-3 border-t border-line pt-4">
              <div className="flex items-center gap-3">
                <span className="label">Mode</span>
                <Segmented value={status.mode} options={[...modes]} onChange={(m) => act(() => api.setMode(m))} />
              </div>
              <label className="flex items-center gap-2.5">
                <span className="text-[13px]">System proxy</span>
                <Switch label="System proxy" on={!!sp?.enabled} onChange={(v) => act(() => api.systemProxy(v))} />
              </label>
            </div>
          </section>

          <RouteTester />
        </div>

        {/* Groups */}
        <div className="mb-2 mt-6 flex items-center justify-between">
          <h2 className="label">Policy groups</h2>
          {status.running && groups.length > 0 && (
            <button className="btn-ghost" onClick={() => runTest(groups.map((g) => g.name)).catch(toast.fail)}>
              <Zap size={13} /> Test all
            </button>
          )}
        </div>
        <div className="grid gap-3 sm:grid-cols-2 xl:grid-cols-3">
          {groups.map((g) => {
            const d = delays[g.name];
            return (
              <div key={g.name} className="card flex items-center gap-3 p-3.5">
                <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-lg bg-accent/10 text-accent">
                  <Globe2 size={17} />
                </div>
                <div className="min-w-0 flex-1">
                  <div className="flex items-center gap-2">
                    <span className="truncate font-medium">{g.name}</span>
                    <span className="rounded bg-fg/5 px-1.5 py-px text-[10px] uppercase tracking-wide text-muted">{g.type}</span>
                  </div>
                  <div className="mt-0.5 flex items-center gap-1 truncate text-[12px] text-muted">
                    <ArrowRight size={11} />
                    <span className="truncate">{g.now && g.now !== g.selected ? `${g.selected} → ${g.now}` : g.selected}</span>
                  </div>
                </div>
                {testing.has(g.name) ? <Loader2 size={13} className="animate-spin text-muted" /> : <Latency ms={d?.ms} error={d?.error} />}
              </div>
            );
          })}
        </div>
      </div>
    </>
  );
}

function RouteTester() {
  const toast = useToast();
  const [host, setHost] = useState("");
  const [proc, setProc] = useState("");
  const [ex, setEx] = useState<Explanation>();
  const run = async () => {
    if (!host.trim()) return;
    try {
      setEx(await api.explain(host.trim(), proc.trim()));
    } catch (e) {
      toast.fail(e);
    }
  };
  return (
    <section className="card flex flex-col p-5">
      <div className="flex items-center gap-2">
        <Search size={15} className="text-muted" />
        <h2 className="text-[14px] font-semibold">Where does it go?</h2>
      </div>
      <p className="mt-1 text-[12px] text-muted">Check which rule and node a site or app would use. Agents ask the same with <code className="font-mono">linker route explain</code>.</p>
      <form
        className="mt-3 flex gap-2"
        onSubmit={(e) => {
          e.preventDefault();
          run();
        }}
      >
        <input className="field min-w-0 flex-1" placeholder="api.openai.com" value={host} onChange={(e) => setHost(e.target.value)} />
        <input className="field w-28" placeholder="App (optional)" value={proc} onChange={(e) => setProc(e.target.value)} />
        <button className="btn-primary" type="submit">
          Check
        </button>
      </form>
      {ex && (
        <div className="mt-3 rounded-lg bg-fg/[0.03] p-3">
          <div className="flex flex-wrap items-center gap-1.5 text-[13px]">
            {(ex.chain ?? [ex.policy]).map((c, i) => (
              <span key={i} className="flex items-center gap-1.5">
                {i > 0 && <ArrowRight size={12} className="text-muted" />}
                <span className={`rounded-md px-2 py-0.5 font-medium ${i === (ex.chain?.length ?? 1) - 1 ? "bg-accent text-white" : "bg-fg/[0.06]"}`}>{c}</span>
              </span>
            ))}
          </div>
          <div className="mt-2 font-mono text-[11px] text-muted">{ex.rule ? `matched ${ex.rule}` : `${ex.mode} mode`}</div>
          {ex.uncertain && ex.uncertain.length > 0 && (
            <div className="mt-1 text-[11px] text-warn">
              {ex.uncertain.length} earlier rule{ex.uncertain.length > 1 ? "s" : ""} (GEOIP/GEOSITE/RULE-SET) can only be checked live
            </div>
          )}
        </div>
      )}
    </section>
  );
}
