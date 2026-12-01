import { useState } from "react";
import { Copy, RefreshCw, ShieldCheck } from "lucide-react";
import { api, type NetworkAuditReport, type NetworkSnapshot } from "../api";
import { useT } from "../i18n";
import { PageHeader, useToast } from "../components/ui";

export default function NetworkAudit() {
  const { t } = useT();
  const toast = useToast();
  const [report, setReport] = useState<NetworkAuditReport>();
  const [targets, setTargets] = useState("");
  const [busy, setBusy] = useState(false);
  const [exported, setExported] = useState("");
  const scan = async (redact = false) => {
    setBusy(true);
    try {
      const r = await api.networkAudit(targets.split(/[\s,]+/).filter(Boolean), redact);
      if (redact) setExported(JSON.stringify(r, null, 2));
      else { setReport(r); setExported(""); }
    } catch (e) { toast.fail(e); }
    finally { setBusy(false); }
  };
  const findingKeys = {
    multiple_tunnels: "audit.f.multiple", multiple_tunnel_defaults: "audit.f.defaults", tailscale_dns_route: "audit.f.tailDNS", overlapping_prefix: "audit.f.overlap",
    incomplete: "audit.f.incomplete", helper_journal_unavailable: "audit.noJournal", candidate_interface_remains: "audit.f.residual", incomplete_session: "audit.f.incompleteSession", dns_recovery: "audit.f.recovery", tailscale_coexistence: "audit.f.tailscale",
  } as const;
  const statusKeys = {pending:"audit.s.pending", applied:"audit.s.applied", restored:"audit.s.restored", external_change:"audit.s.external", failed:"audit.s.failed"} as const;
  const scopeKeys = {global:"audit.scope.global", supplemental:"audit.scope.supplemental", interface:"audit.scope.interface"} as const;
  const dns = report?.changes?.dns;
  const session = report?.changes?.session;
  const routeKey = (r: NetworkSnapshot["routes"][number]) => [r.family, r.destination, r.gateway, r.interface, r.flags].join("|");
  const beforeRoutes = new Set((session?.before?.routes ?? []).map(routeKey));
  const activeRoutes = new Set((session?.active?.routes ?? []).map(routeKey));
  const observedAdded = (session?.active?.routes ?? []).filter(r => !beforeRoutes.has(routeKey(r)));
  const observedRemoved = (session?.before?.routes ?? []).filter(r => !activeRoutes.has(routeKey(r)));
  const routes = report?.snapshot.routes?.filter(r => r.interface.startsWith("utun") || r.destination === "default") ?? [];
  return <>
    <PageHeader title={t("audit.title")} subtitle={t("audit.subtitle")}>
      <button className="btn-primary" disabled={busy} onClick={() => scan()}><RefreshCw size={14} className={busy ? "animate-spin" : ""} />{t(busy ? "audit.scanning" : "audit.scan")}</button>
    </PageHeader>
    <div className="flex-1 space-y-4 overflow-y-auto px-10 pb-10">
      <section className="card space-y-3 p-5">
        <div className="flex items-center gap-2 font-medium"><ShieldCheck size={17} />{t("audit.readonly")}</div>
        <p className="text-muted">{t("audit.boundary")}</p>
        <label className="block text-[13px] text-muted">{t("audit.targets")}<input className="field mt-1 w-full" value={targets} onChange={e => setTargets(e.target.value)} placeholder="1.1.1.1, 100.100.100.100" /></label>
      </section>
      {report && <>
        {!report.supported && <p role="alert" className="card p-5 text-warn">{t("audit.unsupported")}</p>}
        <section className="card p-5">
          <h2 className="font-medium">{t("audit.findings")}</h2>
          <p className="mt-2 text-[13px] text-muted">{t("audit.software")}: {report.known_software?.join(", ") || t("audit.unknown")}</p>
          <p className="mt-1 text-[12px] text-muted">{new Date(report.snapshot.at).toLocaleString()} · {t("audit.noCertificate")}</p>
          <div className="mt-4 space-y-3">{(report.findings ?? []).map((f, i) => <div key={`${f.id}-${i}`} className="border-l-2 border-line pl-3">
            <div className={f.severity === "warning" ? "font-medium text-warn" : "font-medium"}>{f.id in findingKeys ? t(findingKeys[f.id as keyof typeof findingKeys]) : f.summary}</div>
            {!!f.evidence?.length && <p className="selectable mt-1 break-all font-mono text-[12px] text-muted">{f.evidence.join(" · ")}</p>}
          </div>)}{(report.findings ?? []).length === 0 && <p className="text-muted">{t("audit.noFindings")}</p>}</div>
        </section>
        <div className="grid gap-4 lg:grid-cols-2">
          <section className="card max-h-[420px] overflow-y-auto p-5"><h2 className="mb-3 font-medium">{t("audit.interfaces")}</h2>
            <p className="mb-3 text-[12px] text-muted">{t("audit.attribution")}</p>
            {(report.snapshot.interfaces ?? []).filter(i => i.name.startsWith("utun")).map(i => <div key={i.name} className="border-t border-line/60 py-3">
              <div className="flex justify-between gap-3"><span className="font-mono">{i.name}</span><span className="text-muted">{i.owner === "unknown" ? t("audit.unknown") : i.owner} · {t(i.confidence === "inferred" ? "audit.inferred" : "audit.unknown")}</span></div>
              <p className="selectable mt-1 break-all font-mono text-[12px] text-muted">{i.addresses?.join(" · ")}</p>
            </div>)}
          </section>
          <section className="card max-h-[420px] overflow-y-auto p-5"><h2 className="mb-3 font-medium">{t("audit.lookups")}</h2><p className="mb-3 text-[12px] text-muted">{t("audit.bypass")}: {t(report.tailscale_bypass ? "audit.s.on" : "audit.s.off")}</p>
            {report.lookups?.map(q => <div key={q.target} className="flex justify-between gap-3 border-t border-line/60 py-3 font-mono text-[13px]"><span>{q.target}</span><span>{q.interface || q.error}</span></div>)}
            <details className="mt-4"><summary className="cursor-pointer text-[13px] text-muted">{t("audit.routes")} ({routes.length})</summary><div className="selectable mt-2 max-h-64 overflow-auto font-mono text-[12px]">{routes.map((r, i) => <div key={i} className="flex justify-between gap-4 py-1"><span className="break-all">{r.family} {r.destination}</span><span>{r.interface}</span></div>)}</div></details>
          </section>
          <section className="card max-h-[420px] overflow-y-auto p-5"><h2 className="mb-3 font-medium">{t("audit.dns")}</h2>
            {(report.snapshot.resolvers ?? []).map((r, i) => <div key={i} className="border-t border-line/60 py-2 text-[13px]"><span>{r.scope in scopeKeys ? t(scopeKeys[r.scope as keyof typeof scopeKeys]) : r.scope} · {r.interface || "—"}</span><p className="selectable mt-1 break-all font-mono text-[12px] text-muted">{r.domain || "*"} → {r.servers?.join(", ") || "—"}</p></div>)}
            <details className="mt-3"><summary className="cursor-pointer text-[13px] text-muted">{t("audit.serviceDNS")}</summary>{report.services?.map(s => <p key={s.service} className="selectable my-2 break-all text-[12px]">{s.service} → {s.automatic ? "DHCP" : s.servers.join(", ")}</p>)}</details>
            <p className="selectable mt-3 break-all text-[12px] text-muted">{t("audit.port53")}: {report.port53?.join(" · ") || t("audit.notVisible")}</p>
          </section>
          <section className="card max-h-[420px] overflow-y-auto p-5"><h2 className="mb-3 font-medium">{t("audit.changes")}</h2>
            <p className="mb-3 text-[12px] text-muted">{t("audit.changeBoundary")}</p>
            {!dns && !session && <p className="text-muted">{t("audit.noJournal")}</p>}
            {session && <p className="mb-3 text-[12px] text-muted">{new Date(session.started_at).toLocaleString()} → {session.stopped_at ? new Date(session.stopped_at).toLocaleString() : t("audit.active")}</p>}
            {session?.active && <details className="mb-3 text-[12px]"><summary className="cursor-pointer text-muted">{t("audit.routeChanges")} (+{observedAdded.length} / −{observedRemoved.length})</summary><div className="selectable mt-2 max-h-48 overflow-auto break-all font-mono">{observedAdded.map((r, i) => <p key={`a-${i}`}>+ {r.family} {r.destination} → {r.interface}</p>)}{observedRemoved.map((r, i) => <p key={`r-${i}`}>− {r.family} {r.destination} → {r.interface}</p>)}</div></details>}
            {dns && Object.entries(dns.services ?? {}).map(([name, e]) => <div key={name} className="border-t border-line/60 py-3 text-[13px]"><div className="flex justify-between gap-2"><span>{name}</span><span className={e.status === "failed" ? "text-bad" : "text-muted"}>{e.status in statusKeys ? t(statusKeys[e.status as keyof typeof statusKeys]) : e.status}</span></div><p className="selectable mt-1 break-all font-mono text-[12px] text-muted">{e.before?.join(", ") || "DHCP"} → {e.installed?.join(", ")}</p>{e.error && <p className="mt-1 text-[12px] text-warn">{e.error}</p>}</div>)}
          </section>
        </div>
        <section className="card p-5"><h2 className="font-medium">{t("audit.export")}</h2><p className="mt-1 text-[12px] text-muted">{t("audit.exportHint")}</p>
          <button className="btn-ghost mt-3" disabled={busy} onClick={() => scan(true)}>{t("audit.prepareExport")}</button>
          {exported && <><textarea aria-label={t("audit.export")} className="field selectable mt-3 h-48 w-full font-mono text-[12px]" value={exported} readOnly onFocus={e => e.target.select()} /><button className="btn-ghost mt-2" onClick={() => navigator.clipboard.writeText(exported).then(() => toast.ok(t("audit.copied")), toast.fail)}><Copy size={13} />{t("audit.copy")}</button></>}
          <details className="mt-3 text-[12px] text-muted"><summary className="cursor-pointer">{t("audit.limits")}</summary>{(report.limitations ?? []).map((l, i) => <p className="mt-2" key={i}>{l}</p>)}{report.snapshot.errors?.map((e, i) => <p className="mt-2 text-warn" key={i}>{e}</p>)}</details>
        </section>
      </>}
    </div>
  </>;
}
