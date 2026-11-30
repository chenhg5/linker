import { useState } from "react";
import { Loader2 } from "lucide-react";
import { api, type ImportResult } from "../api";
import { useApp } from "../state";
import { useT } from "../i18n";
import { Modal, useToast } from "./ui";

export function ImportDialog({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const toast = useToast();
  const { t } = useT();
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
      title={t("imp.title")}
      onClose={onClose}
      footer={
        <>
          <button className="btn-ghost" disabled={!text.trim() || busy} onClick={() => run(true)}>
            {t("imp.preview")}
          </button>
          <button className="btn-primary" disabled={!text.trim() || busy} onClick={() => run(false)}>
            {busy && <Loader2 size={13} className="animate-spin" />} {t("imp.import")}
          </button>
        </>
      }
    >
      <p className="mb-2 text-[12px] text-muted">{t("imp.body")}</p>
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
          <div className="font-medium">{t("imp.found", { n: preview.imported.length, format: preview.format })}</div>
          <div className="mt-1 text-muted">{preview.imported.join(", ")}</div>
          {preview.skipped?.map((s) => (
            <div key={s.item} className="mt-1 text-bad">
              {t("imp.skipped", { item: s.item, reason: s.reason })}
            </div>
          ))}
        </div>
      )}
    </Modal>
  );
}

export function AddSubscriptionDialog({ onClose, onDone }: { onClose: () => void; onDone: () => void }) {
  const toast = useToast();
  const { t } = useT();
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
      title={t("sub.addTitle")}
      onClose={onClose}
      footer={
        <button className="btn-primary" disabled={busy || !name.trim() || !url.trim()} onClick={submit}>
          {busy && <Loader2 size={13} className="animate-spin" />} {t("sub.addUpdate")}
        </button>
      }
    >
      <div className="space-y-3">
        <label className="block">
          <span className="label">{t("sub.name")}</span>
          <input autoFocus className="field mt-1 w-full" placeholder="My airport" value={name} onChange={(e) => setName(e.target.value)} />
        </label>
        <label className="block">
          <span className="label">{t("sub.url")}</span>
          <input className="field mt-1 w-full font-mono text-[12px]" placeholder="https://…" value={url} onChange={(e) => setURL(e.target.value)} />
        </label>
        <label className="block">
          <span className="label">{t("sub.group")}</span>
          <input className="field mt-1 w-full" value={group} onChange={(e) => setGroup(e.target.value)} />
        </label>
      </div>
    </Modal>
  );
}
