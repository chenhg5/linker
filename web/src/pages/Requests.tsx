import { useMemo, useState } from "react";
import { ArrowRight, Radio, Split, X } from "lucide-react";
import { api, type Connection } from "../api";
import { useApp } from "../state";
import { useT } from "../i18n";
import { age, appName, bytes } from "../format";
import { Empty, PageHeader, usePoll, useToast } from "../components/ui";
import { RouteDialog } from "../components/RouteDialog";

// A stable pastel per app name, so the same app is easy to spot in the list.
function hue(s: string) {
  let h = 0;
  for (const c of s) h = (h * 31 + c.charCodeAt(0)) % 360;
  return h;
}

export default function Requests() {
  const { status } = useApp();
  const { t } = useT();
  const toast = useToast();
  const running = !!status?.running;
  const { data, reload } = usePoll(() => (running ? api.connections() : Promise.resolve({ connections: [] })), 1000);
  const [q, setQ] = useState("");
  const [routing, setRouting] = useState<Connection>();
  const rows = useMemo(() => {
    const all = data?.connections ?? [];
    const needle = q.trim().toLowerCase();
    if (!needle) return all;
    return all.filter((c) =>
      [c.host, appName(c.process), ...c.chain].some((v) => v?.toLowerCase().includes(needle)),
    );
  }, [data, q]);

  const close = async (id?: string) => {
    try {
      toast.ok((await api.closeConnection(id)).summary);
      reload();
    } catch (e) {
      toast.fail(e);
    }
  };

  return (
    <>
      <PageHeader title={t("req.title")} subtitle={t("req.subtitle")}>
        <input className="field w-56" placeholder={t("req.filter")} value={q} onChange={(e) => setQ(e.target.value)} aria-label={t("req.filter")} />
        <button className="btn-ghost" disabled={!rows.length} onClick={() => close()}>
          {t("req.closeAll")}
        </button>
      </PageHeader>
      <div className="flex-1 overflow-y-auto px-10 pb-10">
        {rows.length === 0 ? (
          <Empty icon={<Radio size={28} />} title={t("req.empty")}>
            {running ? t("req.emptyOn") : t("req.emptyOff")}
          </Empty>
        ) : (
          <div className="card overflow-hidden">
            <table className="w-full table-fixed text-[13px]">
              <thead>
                <tr className="border-b border-line text-left">
                  <th className="label w-[34%] px-4 py-2">{t("req.host")}</th>
                  <th className="label w-[16%] px-2 py-2">{t("req.app")}</th>
                  <th className="label w-[23%] px-2 py-2">{t("req.route")}</th>
                  <th className="label w-[14%] px-2 py-2 text-right">{t("req.traffic")}</th>
                  <th className="label w-[6%] px-2 py-2 text-right">{t("req.age")}</th>
                  <th className="w-[7%]" />
                </tr>
              </thead>
              <tbody>
                {rows.map((c) => {
                  const app = appName(c.process);
                  const last = c.chain[c.chain.length - 1];
                  return (
                    <tr key={c.id} className="group border-b border-line/60 last:border-0 hover:bg-fg/[0.02]">
                      <td className="px-4 py-1.5">
                        <div className="selectable truncate font-medium">{c.host || c.dest_ip}</div>
                        <div className="truncate font-mono text-[11px] text-muted">
                          {c.network} · :{c.dest_port} · {c.rule}
                        </div>
                      </td>
                      <td className="px-2 py-1.5">
                        {app ? (
                          <span className="flex min-w-0 items-center gap-1.5" title={c.process}>
                            <span
                              className="flex h-5 w-5 shrink-0 items-center justify-center rounded text-[10px] font-bold text-white"
                              style={{ background: `hsl(${hue(app)} 22% 46%)` }}
                            >
                              {app[0].toUpperCase()}
                            </span>
                            <span className="truncate">{app}</span>
                          </span>
                        ) : (
                          <span className="text-muted">—</span>
                        )}
                      </td>
                      <td className="px-2 py-1.5">
                        <div className="flex min-w-0 items-center gap-1 truncate" title={c.chain.join(" → ")}>
                          {(c.chain.length > 2 ? [c.chain[0], "…", last] : c.chain).map((n, i) => (
                            <span key={i} className="flex min-w-0 items-center gap-1">
                              {i > 0 && <ArrowRight size={10} className="shrink-0 text-muted" />}
                              <span
                                className={`rounded px-1.5 py-px text-[12px] ${n === last ? "truncate" : "shrink-0"} ${
                                  n === last ? (n === "DIRECT" ? "bg-fg/[0.07]" : "bg-accent/15 font-medium text-accent") : "text-muted"
                                }`}
                              >
                                {n}
                              </span>
                            </span>
                          ))}
                        </div>
                      </td>
                      <td className="px-2 py-1.5 text-right font-mono text-[11px] tabular-nums text-muted">
                        <div>↑ {bytes(c.upload)}</div>
                        <div>↓ {bytes(c.download)}</div>
                      </td>
                      <td className="px-2 py-1.5 text-right font-mono text-[11px] tabular-nums text-muted">{age(c.start)}</td>
                      <td className="whitespace-nowrap px-2 py-1.5 text-right">
                        <button className="btn-icon opacity-0 group-hover:opacity-100" aria-label={t("route.title")} title={t("route.title")} onClick={() => setRouting(c)}>
                          <Split size={13} />
                        </button>
                        <button className="btn-icon opacity-0 group-hover:opacity-100" aria-label={t("req.close")} title={t("req.close")} onClick={() => close(c.id)}>
                          <X size={13} />
                        </button>
                      </td>
                    </tr>
                  );
                })}
              </tbody>
            </table>
          </div>
        )}
      </div>
      {routing && <RouteDialog conn={routing} onClose={() => setRouting(undefined)} onDone={() => (setRouting(undefined), reload())} />}
    </>
  );
}
