import { useRef, useState } from "react";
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
  const [counts, setCounts] = useState<{proxies:number;groups:number;rules:number}>();
  const file = useRef<HTMLInputElement>(null);
  const format = /^\s*\[\s*(proxy|proxy group|general|rule|host)\s*\]\s*(?:(?:#|;|\/\/).*)?$/im.test(text.replace(/^\uFEFF/, "")) ? "Surge" : /^\s*(proxy-groups|rules):/m.test(text) ? "Clash" : "nodes";
  const configuration = format !== "nodes";
  const changeText = (value:string) => {setText(value);setPreview(undefined);setCounts(undefined);};
  const [busy, setBusy] = useState(false);
  const run = async (dry: boolean) => {
    setBusy(true);
    try {
      const result = format === "Surge" ? await api.importSurge(text,dry) : format === "Clash" ? await api.importClash(text,dry) : await api.importNodes(text,dry);
      const r: ImportResult = "proxies" in result ? {...result,format,imported:[],skipped:result.dropped} : result;
      if (dry) {setPreview(r);if ("proxies" in result) setCounts(result);}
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
          <button className="btn-primary" disabled={!text.trim() || busy || (configuration && !preview)} onClick={() => run(false)}>
            {busy && <Loader2 size={13} className="animate-spin" />} {t("imp.import")}
          </button>
        </>
      }
    >
      <p className="mb-2 text-[12px] text-muted">{t("imp.body")}</p>
      <button className="btn-ghost mb-2" disabled={busy} onClick={() => file.current?.click()}>{t("imp.file")}</button>
      <input ref={file} type="file" accept=".conf,.yaml,.yml,.txt" className="hidden" aria-label={t("imp.file")} onChange={async e => {const selected=e.target.files?.[0];if(selected){if(selected.size>8*1024*1024){toast.fail(t("backup.tooLarge"));}else{try{changeText(await selected.text());}catch{toast.fail(t("backup.readFailed"));}}}e.target.value="";}}/>
      {configuration && <p className="mb-2 text-[12px] text-warn" role="status">{t("imp.replace",{format})}</p>}
      <textarea
        autoFocus
        disabled={busy}
        className="field h-40 w-full resize-none py-2 font-mono text-[12px]"
        placeholder={"vless://…#US\ntrojan://…#HK"}
        value={text}
        onChange={(e) => {
          changeText(e.target.value);
        }}
      />
      {preview && (
        <div className="mt-3 rounded-lg bg-fg/[0.03] p-3 text-[12px]">
          <div className="font-medium">{counts ? t("imp.configCounts",{nodes:counts.proxies,groups:counts.groups,rules:counts.rules}) : t("imp.found", { n: preview.imported.length, format: preview.format })}</div>
          <div className="mt-1 text-muted">{preview.imported.join(", ")}</div>
          {preview.skipped?.map((s, i) => (
            <div key={`${s.item}-${i}`} className="mt-1 text-bad">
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
  // New nodes join the group a beginner's location choice controls.
  const group = status?.groups?.find((g) => g.type === "select")?.name ?? "Proxy";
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
          <input autoFocus className="field mt-1 w-full" placeholder={t("sub.namePlaceholder")} value={name} onChange={(e) => setName(e.target.value)} />
        </label>
        <label className="block">
          <span className="label">{t("sub.url")}</span>
          <input className="field mt-1 w-full font-mono text-[12px]" placeholder="https://…" value={url} onChange={(e) => setURL(e.target.value)} />
        </label>
      </div>
    </Modal>
  );
}
