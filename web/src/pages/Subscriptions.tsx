import { useState } from "react";
import { Loader2, Plus, RefreshCw, Rss, Trash2 } from "lucide-react";
import { api } from "../api";
import { useApp } from "../state";
import { Empty, PageHeader, usePoll, useToast } from "../components/ui";
import { AddSubscriptionDialog } from "../components/dialogs";
import { useT, type T } from "../i18n";

function ago(t: T, iso?: string) {
  if (!iso) return t("sub.never");
  const s = (Date.now() - new Date(iso).getTime()) / 1000;
  if (s < 60) return t("sub.justNow");
  if (s < 3600) return t("sub.min", { n: Math.floor(s / 60) });
  if (s < 86400) return t("sub.hour", { n: Math.floor(s / 3600) });
  return t("sub.day", { n: Math.floor(s / 86400) });
}

function maskURL(u: string) {
  try {
    const x = new URL(u);
    return `${x.protocol}//${x.host}/…`;
  } catch {
    return "…";
  }
}

export default function Subscriptions() {
  const { refresh } = useApp();
  const toast = useToast();
  const { t } = useT();
  const { data, reload } = usePoll(api.subscriptions, 10000);
  const [adding, setAdding] = useState(false);
  const [updating, setUpdating] = useState<string>();

  const update = async (name?: string) => {
    setUpdating(name ?? "*");
    try {
      const res = await api.updateSubscriptions(name ? [name] : undefined);
      for (const r of res) r.error ? toast.fail(`${r.name}: ${r.error}`) : toast.ok(t("sub.nodesResult", { name: r.name, n: r.nodes }));
    } catch (e) {
      toast.fail(e);
    } finally {
      setUpdating(undefined);
      reload();
      refresh();
    }
  };

  return (
    <>
      <PageHeader title={t("sub.title")} subtitle={t("sub.subtitle")}>
        {data && data.length > 0 && (
          <button className="btn-ghost" onClick={() => update()} disabled={!!updating}>
            <RefreshCw size={13} className={updating === "*" ? "animate-spin" : ""} /> {t("sub.updateAll")}
          </button>
        )}
        <button className="btn-primary" onClick={() => setAdding(true)}>
          <Plus size={14} /> {t("sub.add")}
        </button>
      </PageHeader>
      <div className="flex-1 space-y-3 overflow-y-auto px-6 pb-6">
        {data?.length === 0 && (
          <Empty icon={<Rss size={28} />} title={t("sub.empty")}>
            {t("sub.emptyBody")}
          </Empty>
        )}
        {data?.map((s) => (
          <div key={s.name} className="card flex items-center gap-4 p-4">
            <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-lg bg-orange-500/10 text-orange-500">
              <Rss size={18} />
            </div>
            <div className="min-w-0 flex-1">
              <div className="font-medium">{s.name}</div>
              <div className="truncate text-[12px] text-muted">
                {maskURL(s.url)} · {t("sub.line", { nodes: s.nodes, ago: ago(t, s.updated_at) })}
                {s.interval ? ` · ${t("sub.every", { interval: s.interval })}` : ""}
                {s.filter ? ` · filter /${s.filter}/` : ""}
              </div>
              {s.last_error && <div className="mt-0.5 truncate text-[12px] text-bad">{s.last_error}</div>}
            </div>
            <button className="btn-icon" aria-label={`Update ${s.name}`} onClick={() => update(s.name)} disabled={!!updating}>
              {updating === s.name ? <Loader2 size={14} className="animate-spin" /> : <RefreshCw size={14} />}
            </button>
            <button
              className="btn-icon"
              aria-label={`Remove ${s.name}`}
              onClick={async () => {
                try {
                  toast.ok((await api.removeSubscription(s.name)).summary);
                  reload();
                  refresh();
                } catch (e) {
                  toast.fail(e);
                }
              }}
            >
              <Trash2 size={14} />
            </button>
          </div>
        ))}
      </div>
      {adding && (
        <AddSubscriptionDialog
          onClose={() => setAdding(false)}
          onDone={() => {
            setAdding(false);
            reload();
            refresh();
          }}
        />
      )}
    </>
  );
}
