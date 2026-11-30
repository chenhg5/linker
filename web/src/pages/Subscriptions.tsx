import { useState } from "react";
import { Loader2, Plus, RefreshCw, Rss, Trash2 } from "lucide-react";
import { api } from "../api";
import { useApp } from "../state";
import { Empty, Modal, PageHeader, usePoll, useToast } from "../components/ui";

function ago(iso?: string) {
  if (!iso) return "never";
  const s = (Date.now() - new Date(iso).getTime()) / 1000;
  if (s < 60) return "just now";
  if (s < 3600) return `${Math.floor(s / 60)} min ago`;
  if (s < 86400) return `${Math.floor(s / 3600)} h ago`;
  return `${Math.floor(s / 86400)} d ago`;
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
  const { data, reload } = usePoll(api.subscriptions, 10000);
  const [adding, setAdding] = useState(false);
  const [updating, setUpdating] = useState<string>();

  const update = async (name?: string) => {
    setUpdating(name ?? "*");
    try {
      const res = await api.updateSubscriptions(name ? [name] : undefined);
      for (const r of res) r.error ? toast.fail(`${r.name}: ${r.error}`) : toast.ok(`${r.name}: ${r.nodes} nodes`);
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
      <PageHeader title="Subscriptions" subtitle="Node lists from your providers, refreshed automatically">
        {data && data.length > 0 && (
          <button className="btn-ghost" onClick={() => update()} disabled={!!updating}>
            <RefreshCw size={13} className={updating === "*" ? "animate-spin" : ""} /> Update all
          </button>
        )}
        <button className="btn-primary" onClick={() => setAdding(true)}>
          <Plus size={14} /> Add
        </button>
      </PageHeader>
      <div className="flex-1 space-y-3 overflow-y-auto px-6 pb-6">
        {data?.length === 0 && (
          <Empty icon={<Rss size={28} />} title="No subscriptions">
            Add your provider's subscription link. Clash, base64 and plain link lists all work.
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
                {maskURL(s.url)} · {s.nodes} nodes · updated {ago(s.updated_at)}
                {s.interval ? ` · every ${s.interval}` : ""}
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
        <AddDialog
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

function AddDialog({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const toast = useToast();
  const { status } = useApp();
  const [name, setName] = useState("");
  const [url, setURL] = useState("");
  const [group, setGroup] = useState(status?.groups?.[0]?.name ?? "Proxy");
  const [busy, setBusy] = useState(false);
  const submit = async () => {
    setBusy(true);
    try {
      toast.ok((await api.addSubscription({ name: name.trim(), url: url.trim(), group, interval: "12h" })).summary);
      onDone();
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Modal
      title="Add subscription"
      onClose={onClose}
      footer={
        <button className="btn-primary" disabled={busy || !name.trim() || !url.trim()} onClick={submit}>
          {busy && <Loader2 size={13} className="animate-spin" />} Add and update
        </button>
      }
    >
      <div className="space-y-3">
        <label className="block">
          <span className="label">Name</span>
          <input autoFocus className="field mt-1 w-full" placeholder="My airport" value={name} onChange={(e) => setName(e.target.value)} />
        </label>
        <label className="block">
          <span className="label">URL</span>
          <input className="field mt-1 w-full font-mono text-[12px]" placeholder="https://…" value={url} onChange={(e) => setURL(e.target.value)} />
        </label>
        <label className="block">
          <span className="label">Add nodes to group</span>
          <input className="field mt-1 w-full" value={group} onChange={(e) => setGroup(e.target.value)} />
        </label>
      </div>
    </Modal>
  );
}
