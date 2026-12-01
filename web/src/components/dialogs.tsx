import { useState } from "react";
import { Loader2, Rss } from "lucide-react";
import { api, type ImportResult } from "../api";
import { useApp } from "../state";
import { useT } from "../i18n";
import { Modal, useToast } from "./ui";

// A single http(s) address pasted into the link box is almost always a
// subscription, not a node: offer to add it as one.
export function subscriptionURL(text: string): string | undefined {
  const s = text.trim();
  return /^https?:\/\/\S+$/i.test(s) && !/^https?:\/\/[^/@\s]+:[^/@\s]+@/i.test(s) ? s : undefined;
}

// A short name for a subscription from its address: the host without www.
export function subscriptionName(url: string): string {
  try {
    return new URL(url).hostname.replace(/^www\./, "");
  } catch {
    return "";
  }
}

const formats: Record<string, string> = { "uri-list": "imp.fmt.links", base64: "imp.fmt.base64", clash: "imp.fmt.clash" };

export function ImportDialog({ onClose, onDone, onSubscribe }: { onClose: () => void; onDone: () => void; onSubscribe?: (url: string) => void }) {
  const toast = useToast();
  const { t } = useT();
  const [text, setText] = useState("");
  const [preview, setPreview] = useState<ImportResult>();
  const [busy, setBusy] = useState(false);
  const sub = subscriptionURL(text);
  const run = async (dry: boolean) => {
    setBusy(true);
    try {
      const r = await api.importNodes(text, dry);
      if (dry) setPreview(r);
      else {
        toast.ok(t("imp.done", { n: r.imported.length }));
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
      {sub && (
        <div className="mt-3 flex items-start gap-2.5 rounded-lg bg-accent/[0.08] p-3 text-[12px]" role="status">
          <Rss size={14} className="mt-0.5 shrink-0 text-accent2" />
          <div className="min-w-0 flex-1">
            <div className="font-medium">{t("imp.looksLikeSub")}</div>
            <div className="mt-0.5 text-muted">{t("imp.looksLikeSubHint")}</div>
          </div>
          {onSubscribe && (
            <button className="btn-primary h-7 shrink-0 px-2.5 text-[12px]" onClick={() => onSubscribe(sub)}>
              {t("imp.addAsSub")}
            </button>
          )}
        </div>
      )}
      {preview && (
        <div className="mt-3 rounded-lg bg-fg/[0.03] p-3 text-[12px]">
          <div className="font-medium">{t("imp.found", { n: preview.imported.length, format: formats[preview.format] ? t(formats[preview.format] as "imp.fmt.links") : preview.format })}</div>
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

export function AddSubscriptionDialog({ onClose, onDone, initialURL = "" }: { onClose: () => void; onDone: () => void; initialURL?: string }) {
  const toast = useToast();
  const { t } = useT();
  const { status } = useApp();
  const [name, setName] = useState("");
  const [url, setURL] = useState(initialURL);
  // The name is optional: by default the subscription is named after its host.
  const fallback = subscriptionName(url.trim()) || t("sub.defaultName");
  // New nodes join the group a beginner's location choice controls.
  const group = status?.groups?.find((g) => g.type === "select")?.name ?? "Proxy";
  const [busy, setBusy] = useState(false);
  const submit = async () => {
    setBusy(true);
    try {
      const n = name.trim() || fallback;
      await api.addSubscription({ name: n, url: url.trim(), group, interval: "12h" });
      toast.ok(t("sub.addedToast", { name: n }));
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
        <button className="btn-primary" disabled={busy || !url.trim()} onClick={submit}>
          {busy && <Loader2 size={13} className="animate-spin" />} {t("sub.addUpdate")}
        </button>
      }
    >
      <div className="space-y-3">
        <label className="block">
          <span className="label">{t("sub.url")}</span>
          <input autoFocus className="field mt-1 w-full font-mono text-[12px]" placeholder="https://…" value={url} onChange={(e) => setURL(e.target.value)} />
          <span className="mt-1 block text-[11px] text-muted">{t("sub.urlHint")}</span>
        </label>
        <label className="block">
          <span className="label">{t("sub.name")}</span>
          <input className="field mt-1 w-full" placeholder={url.trim() ? fallback : t("sub.namePlaceholder")} value={name} onChange={(e) => setName(e.target.value)} />
          <span className="mt-1 block text-[11px] text-muted">{t("sub.nameOptional")}</span>
        </label>
      </div>
    </Modal>
  );
}
