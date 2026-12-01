import { changeText } from "../errors";
import { useEffect, useMemo, useState } from "react";
import { ArrowRight, Radio, Split, X } from "lucide-react";
import { api, type Request } from "../api";
import { useApp } from "../state";
import { useT } from "../i18n";
import { age, bytes, siteOf } from "../format";
import { Empty, PageHeader, PageLoad, Segmented, usePoll, useToast } from "../components/ui";
import { RouteDialog } from "../components/RouteDialog";
import { RouteControl, useRouteChoices, type RouteSeg } from "./Apps";

// A stable pastel per app name, so the same app is easy to spot in the list.
function hue(s: string) {
  let h = 0;
  for (const c of s) h = (h * 31 + c.charCodeAt(0)) % 360;
  return h;
}

function AppBadge({ app, size = 20 }: { app?: string; size?: number }) {
  if (!app) return <span className="shrink-0 rounded bg-fg/[0.07]" style={{ width: size, height: size }} />;
  return (
    <span
      className="flex shrink-0 items-center justify-center rounded text-[10px] font-bold text-white"
      style={{ width: size, height: size, background: `hsl(${hue(app)} 22% 46%)` }}
    >
      {app[0].toUpperCase()}
    </span>
  );
}

function clock(iso: string) {
  return new Date(iso).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false });
}

function duration(r: Request) {
  const end = r.end ? new Date(r.end).getTime() : Date.now();
  const s = Math.max(0, (end - new Date(r.start).getTime()) / 1000);
  if (s < 1) return `${Math.round(s * 1000)} ms`;
  if (s < 60) return `${s.toFixed(s < 10 ? 1 : 0)} s`;
  if (s < 3600) return `${Math.floor(s / 60)} min ${Math.floor(s % 60)} s`;
  return `${Math.floor(s / 3600)} h ${Math.floor((s % 3600) / 60)} min`;
}

const isIP = (h: string) => !h || /^[\d.]+$/.test(h) || h.includes(":");

type State = "all" | "active" | "closed";
type Via = "all" | "proxy" | "direct";

export default function Requests() {
  const { status } = useApp();
  const { t } = useT();
  const toast = useToast();
  const running = !!status?.running;
  // The history outlives the core, so it is shown even when Linker is off.
  const { data, error, reload } = usePoll(() => api.requests({ limit: 1000 }), 1500);
  const [q, setQ] = useState("");
  const [state, setState] = useState<State>("all");
  const [via, setVia] = useState<Via>("all");
  const [app, setApp] = useState("");
  const [sel, setSel] = useState<string>();
  const [routing, setRouting] = useState<Request>();

  const all = data?.requests ?? [];
  const apps = useMemo(() => [...new Set(all.map((r) => r.app).filter(Boolean) as string[])].sort((a, b) => a.localeCompare(b)), [all]);
  const rows = useMemo(() => {
    const needle = q.trim().toLowerCase();
    return all.filter((r) => {
      if (state === "active" && !r.active) return false;
      if (state === "closed" && r.active) return false;
      if (via !== "all" && r.via !== via) return false;
      if (app && r.app !== app) return false;
      if (!needle) return true;
      return [r.host, r.dest_ip, r.app, r.rule, ...r.chain].some((v) => v?.toLowerCase().includes(needle));
    });
  }, [all, q, state, via, app]);
  const selected = all.find((r) => r.id === sel);

  // Esc closes the detail panel.
  useEffect(() => {
    if (!sel) return;
    const esc = (e: KeyboardEvent) => e.key === "Escape" && setSel(undefined);
    document.addEventListener("keydown", esc);
    return () => document.removeEventListener("keydown", esc);
  }, [sel]);

  const close = async (id?: string) => {
    try {
      toast.ok(changeText(await api.closeConnection(id), t));
      reload();
    } catch (e) {
      toast.fail(e);
    }
  };
  const anyActive = all.some((r) => r.active);

  return (
    <>
      <PageHeader title={t("req.title")} subtitle={t("req.subtitle")}>
        <button className="btn-ghost whitespace-nowrap" disabled={!running || !anyActive} onClick={() => close()}>
          {t("req.closeAll")}
        </button>
      </PageHeader>
      <div className="flex shrink-0 flex-wrap items-center gap-2 px-10 pb-4">
        <input className="field w-56" placeholder={t("req.filter")} value={q} onChange={(e) => setQ(e.target.value)} aria-label={t("req.filter")} />
        <Segmented<State>
          value={state}
          onChange={setState}
          options={[
            { value: "all", label: t("req.all") },
            { value: "active", label: t("req.active") },
            { value: "closed", label: t("req.closed") },
          ]}
        />
        <Segmented<Via>
          value={via}
          onChange={setVia}
          options={[
            { value: "all", label: t("req.anyRoute") },
            { value: "proxy", label: t("req.viaProxy") },
            { value: "direct", label: t("req.viaDirect") },
          ]}
        />
        <select className="field w-40" value={app} onChange={(e) => setApp(e.target.value)} aria-label={t("req.app")}>
          <option value="">{t("req.allApps")}</option>
          {apps.map((a) => (
            <option key={a} value={a}>
              {a}
            </option>
          ))}
        </select>
        <span className="ml-auto text-[12px] tabular-nums text-muted">{t("req.count", { n: rows.length })}</span>
      </div>
      <div className="relative flex min-h-0 flex-1 gap-4 px-10 pb-10">
        <div className="min-w-0 flex-1 overflow-y-auto">
          {!data ? (
            <PageLoad error={error} onRetry={reload} />
          ) : rows.length === 0 ? (
            <Empty icon={<Radio size={28} />} title={all.length ? t("req.noMatch") : t("req.empty")}>
              {all.length ? t("req.noMatchHint") : running ? t("req.emptyOn") : t("req.emptyOff")}
            </Empty>
          ) : (
            <div className="card overflow-hidden" role="list">
              {rows.map((r) => (
                <Row key={r.id} r={r} selected={r.id === sel} onClick={() => setSel(r.id === sel ? undefined : r.id)} />
              ))}
            </div>
          )}
        </div>
        {selected && (
          <Detail
            r={selected}
            running={running}
            onClose={() => setSel(undefined)}
            onDisconnect={() => close(selected.id)}
            onMore={() => setRouting(selected)}
          />
        )}
      </div>
      {routing && <RouteDialog conn={routing} onClose={() => setRouting(undefined)} onDone={() => (setRouting(undefined), reload())} />}
    </>
  );
}

function Row({ r, selected, onClick }: { r: Request; selected: boolean; onClick: () => void }) {
  const { t } = useT();
  const last = r.chain[r.chain.length - 1];
  return (
    <button
      role="listitem"
      onClick={onClick}
      aria-current={selected || undefined}
      className={`flex w-full items-center gap-3 border-b border-line/60 px-4 py-2 text-left last:border-0 ${
        selected ? "bg-accent/[0.08]" : "hover:bg-fg/[0.02]"
      }`}
    >
      <AppBadge app={r.app} />
      <div className="min-w-0 flex-1">
        <div className="flex items-center gap-2">
          <span className="truncate text-[13px] font-medium">{r.host || r.dest_ip}</span>
          {r.active && <span className="h-1.5 w-1.5 shrink-0 rounded-full bg-good" title={t("req.active")} />}
        </div>
        <div className="flex min-w-0 items-center gap-1.5 text-[11px] text-muted">
          <span className="truncate">{r.app || t("req.unknownApp")}</span>
          <span>·</span>
          <span className={`shrink-0 rounded px-1 ${last === "DIRECT" ? "bg-fg/[0.07]" : last === "REJECT" ? "bg-bad/15 text-bad" : "bg-accent/15 text-accent"}`}>
            {last ?? "—"}
          </span>
          <span className="truncate font-mono">{r.rule}</span>
        </div>
      </div>
      <div className="shrink-0 text-right font-mono text-[11px] tabular-nums text-muted">
        <div>{bytes(r.upload + r.download)}</div>
        <div>{r.active ? age(r.start) : clock(r.start)}</div>
      </div>
    </button>
  );
}

function Detail({ r, running, onClose, onDisconnect, onMore }: { r: Request; running: boolean; onClose: () => void; onDisconnect: () => void; onMore: () => void }) {
  const { t } = useT();
  const toast = useToast();
  const { countries, lines } = useRouteChoices();
  const site = siteOf(r.host);
  const { data: sites, reload } = usePoll(api.sites, 8000);
  const route = sites?.sites.find((s) => s.domain === site)?.route ?? "off";
  const [busy, setBusy] = useState(false);
  const change = async (via: string) => {
    if (via === route || busy) return;
    setBusy(true);
    try {
      toast.ok(changeText(await api.routeSite({ domain: site, via }), t));
      reload();
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(false);
    }
  };
  const seg = (value: string, label: string): RouteSeg => ({ value, label });
  const field = (label: string, value: React.ReactNode) => (
    <div className="flex gap-3 py-1.5 text-[12px]">
      <div className="w-20 shrink-0 text-muted">{label}</div>
      <div className="selectable min-w-0 flex-1 break-words">{value}</div>
    </div>
  );
  return (
    <aside
      aria-label={t("req.details")}
      className="card w-[360px] shrink-0 overflow-y-auto p-4 max-[1000px]:absolute max-[1000px]:bottom-10 max-[1000px]:right-10 max-[1000px]:top-0 max-[1000px]:z-10 max-[1000px]:shadow-xl"
    >
      <div className="flex items-start gap-2.5">
        <AppBadge app={r.app} size={28} />
        <div className="min-w-0 flex-1">
          <div className="selectable break-all text-[14px] font-semibold">{r.host || r.dest_ip}</div>
          <div className="truncate text-[12px] text-muted" title={r.process}>
            {r.app || t("req.unknownApp")}
          </div>
        </div>
        <button className="btn-icon" aria-label={t("req.closeDetails")} title={t("req.closeDetails")} onClick={onClose}>
          <X size={14} />
        </button>
      </div>

      <div className="mt-3 flex flex-wrap items-center gap-1">
        {r.chain.map((n, i) => (
          <span key={i} className="flex items-center gap-1">
            {i > 0 && <ArrowRight size={10} className="text-muted" />}
            <span className={`rounded px-1.5 py-px text-[12px] ${i === r.chain.length - 1 ? (n === "DIRECT" ? "bg-fg/[0.07]" : "bg-accent/15 font-medium text-accent") : "text-muted"}`}>
              {n}
            </span>
          </span>
        ))}
      </div>

      <div className="mt-3 divide-y divide-line/60 border-y border-line/60">
        {field(t("req.rule"), <span className="font-mono">{r.rule}</span>)}
        {field(t("req.state"), r.active ? t("req.openFor", { d: duration(r) }) : t("req.closedAfter", { d: duration(r) }))}
        {field(t("req.started"), clock(r.start))}
        {r.end && field(t("req.ended"), clock(r.end))}
        {field(t("req.traffic"), <span className="font-mono tabular-nums">↑ {bytes(r.upload)} · ↓ {bytes(r.download)}</span>)}
        {field(t("req.target"), <span className="font-mono">{[r.dest_ip, r.dest_port].filter(Boolean).join(":") || "—"} · {r.network}</span>)}
        {r.inbound && field(t("req.inbound"), <span className="font-mono">{r.inbound}</span>)}
        {r.process && field(t("req.process"), <span className="font-mono text-[11px]">{r.process}</span>)}
        {r.error && field(t("req.error"), <span className="text-bad">{r.error}</span>)}
      </div>

      {!isIP(r.host) && (
        <div className="mt-4">
          <div className="text-[13px] font-medium">{t("req.siteFrom", { site })}</div>
          <div className="mb-2 mt-0.5 text-[11px] text-muted">{t("req.siteHint")}</div>
          <RouteControl
            route={route}
            countries={countries}
            lines={lines}
            onChange={change}
            before={[seg("off", t("sites.r.off")), seg("proxy", t("apps.follow")), { ...seg("auto", t("apps.fastest")), disabled: countries.length === 0 }]}
            after={[seg("direct", t("apps.direct"))]}
            extras={[{ value: "reject", label: t("sites.r.rejectLong") }]}
            wrap
          />
        </div>
      )}

      <div className="mt-4 flex flex-wrap gap-2">
        <button className="btn-ghost" onClick={onMore}>
          <Split size={13} />
          {t("route.title")}
        </button>
        {r.active && running && (
          <button className="btn-ghost" onClick={onDisconnect}>
            <X size={13} />
            {t("req.close")}
          </button>
        )}
      </div>
    </aside>
  );
}
