import { useState } from "react";
import { Check, Layers, Loader2, Plus, Trash2, Zap } from "lucide-react";
import { api, type GroupState, type ImportResult } from "../api";
import { useApp } from "../state";
import { Empty, Latency, Modal, PageHeader, usePoll, useToast } from "../components/ui";

export default function Policies() {
  const { status, refresh, delays, runTest, testing } = useApp();
  const toast = useToast();
  const { data: nodes, reload } = usePoll(api.nodes, 10000);
  const [importing, setImporting] = useState(false);
  const groups = status?.groups ?? [];
  const nodeByName = new Map((nodes?.nodes ?? []).map((n) => [n.name, n]));

  const select = async (g: GroupState, m: string) => {
    if (g.type !== "select" || g.selected === m) return;
    try {
      await api.select(g.name, m);
      refresh();
    } catch (e) {
      toast.fail(e);
    }
  };
  const testGroup = (g: GroupState) => {
    if (!status?.running) return toast.fail("Start Linker to test latency");
    runTest(g.members.filter((m) => m !== "DIRECT" && m !== "REJECT")).catch(toast.fail);
  };

  return (
    <>
      <PageHeader title="Policies" subtitle="Pick a node per group, or let url-test groups pick the fastest">
        <button className="btn-ghost" onClick={() => setImporting(true)}>
          <Plus size={14} /> Import nodes
        </button>
      </PageHeader>
      <div className="flex-1 space-y-4 overflow-y-auto px-6 pb-6">
        {groups.length === 0 && (
          <Empty icon={<Layers size={28} />} title="No policy groups yet">
            Import nodes or add a subscription to get started.
          </Empty>
        )}
        {groups.map((g) => (
          <section key={g.name} className="card p-4">
            <div className="mb-3 flex items-center justify-between gap-3">
              <div className="flex items-center gap-2">
                <h2 className="text-[14px] font-semibold">{g.name}</h2>
                <span className="rounded bg-fg/5 px-1.5 py-px text-[10px] uppercase tracking-wide text-muted">{g.type}</span>
                <span className="text-[12px] text-muted">{g.members.length} members</span>
              </div>
              <button className="btn-ghost" onClick={() => testGroup(g)}>
                <Zap size={13} /> Test
              </button>
            </div>
            <div className="grid gap-2 sm:grid-cols-2 lg:grid-cols-3 2xl:grid-cols-4">
              {g.members.map((m) => {
                const n = nodeByName.get(m);
                const active = g.selected === m;
                const d = delays[m];
                return (
                  <button
                    key={m}
                    onClick={() => select(g, m)}
                    disabled={g.type !== "select"}
                    className={`group relative flex min-w-0 items-center gap-2.5 rounded-lg border px-3 py-2 text-left transition-all disabled:cursor-default ${
                      active ? "border-accent bg-accent/[0.07] ring-1 ring-accent" : "border-line hover:border-fg/20 hover:bg-fg/[0.02]"
                    }`}
                  >
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center gap-1.5">
                        <span className="truncate font-medium">{m}</span>
                        {active && <Check size={13} className="shrink-0 text-accent" strokeWidth={3} />}
                      </div>
                      <div className="truncate text-[11px] text-muted">
                        {n ? `${n.type}${n.transport ? ` · ${n.transport.type}` : ""}${n.tls?.reality ? " · reality" : ""}` : m === "DIRECT" || m === "REJECT" ? "built-in" : "group"}
                      </div>
                    </div>
                    {testing.has(m) ? <Loader2 size={12} className="animate-spin text-muted" /> : <Latency ms={d?.ms} error={d?.error} />}
                  </button>
                );
              })}
            </div>
          </section>
        ))}

        {nodes && nodes.nodes.length > 0 && (
          <section className="card overflow-hidden">
            <div className="flex items-center justify-between border-b border-line px-4 py-2.5">
              <h2 className="text-[14px] font-semibold">All nodes</h2>
              <span className="text-[12px] text-muted">{nodes.nodes.length}</span>
            </div>
            <table className="w-full text-[13px]">
              <tbody>
                {nodes.nodes.map((n) => (
                  <tr key={n.name} className="border-b border-line/60 last:border-0">
                    <td className="px-4 py-2 font-medium">{n.name}</td>
                    <td className="px-2 py-2 text-muted">{n.type}</td>
                    <td className="selectable px-2 py-2 font-mono text-[12px] text-muted">
                      {n.server}:{n.port}
                    </td>
                    <td className="px-2 py-2 text-[12px] text-muted">{n.source}</td>
                    <td className="w-10 px-2 py-2 text-right">
                      {n.source === "profile" && (
                        <button
                          className="btn-icon"
                          aria-label={`Remove ${n.name}`}
                          onClick={async () => {
                            try {
                              toast.ok((await api.removeNodes([n.name])).summary);
                              reload();
                              refresh();
                            } catch (e) {
                              toast.fail(e);
                            }
                          }}
                        >
                          <Trash2 size={13} />
                        </button>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </section>
        )}
      </div>
      {importing && (
        <ImportDialog
          onClose={() => setImporting(false)}
          onDone={() => {
            setImporting(false);
            reload();
            refresh();
          }}
        />
      )}
    </>
  );
}

function ImportDialog({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const toast = useToast();
  const [text, setText] = useState("");
  const [preview, setPreview] = useState<ImportResult>();
  const [busy, setBusy] = useState(false);
  const run = async (dry: boolean) => {
    setBusy(true);
    try {
      const r = await api.importNodes(text, dry);
      if (dry) setPreview(r);
      else {
        toast.ok(r.summary);
        onDone();
      }
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(false);
    }
  };
  return (
    <Modal
      title="Import nodes"
      onClose={onClose}
      footer={
        <>
          <button className="btn-ghost" disabled={!text.trim() || busy} onClick={() => run(true)}>
            Preview
          </button>
          <button className="btn-primary" disabled={!text.trim() || busy} onClick={() => run(false)}>
            Import
          </button>
        </>
      }
    >
      <p className="mb-2 text-[12px] text-muted">Paste share links (vless, vmess, ss, trojan, hy2, tuic), a base64 list or Clash YAML.</p>
      <textarea
        autoFocus
        className="field h-40 w-full resize-none py-2 font-mono text-[12px]"
        placeholder={"vless://…#US\ntrojan://…#HK"}
        value={text}
        onChange={(e) => {
          setText(e.target.value);
          setPreview(undefined);
        }}
      />
      {preview && (
        <div className="mt-3 rounded-lg bg-fg/[0.03] p-3 text-[12px]">
          <div className="font-medium">
            {preview.imported.length} node{preview.imported.length === 1 ? "" : "s"} ({preview.format})
          </div>
          <div className="mt-1 text-muted">{preview.imported.join(", ")}</div>
          {preview.skipped?.map((s) => (
            <div key={s.item} className="mt-1 text-bad">
              skipped {s.item}: {s.reason}
            </div>
          ))}
        </div>
      )}
    </Modal>
  );
}
