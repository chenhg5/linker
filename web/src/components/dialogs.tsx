import { useRef, useState } from "react";
import { FileCode2, FileUp, Loader2, Rss } from "lucide-react";
import { api, type ClashImportResult, type ImportResult, type Status } from "../api";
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

// A whole Clash config (groups or rules, not only proxies) imports best as
// a whole: offer that instead of keeping only its nodes.
export function isClashConfig(text: string): boolean {
  return /^\s*proxies\s*:/m.test(text) && (/^\s*proxy-groups\s*:/m.test(text) || /^\s*rules\s*:/m.test(text));
}

// lineName names the line a change picked: "Fastest" for an automatic
// group, else the line's nickname or name.
export function lineName(status: Status | undefined, member: string, auto: string): string {
  if (status?.groups?.some((g) => g.name === member && g.type === "url-test")) return auto;
  return status?.nicknames?.[member] || member;
}

const formats: Record<string, string> = { "uri-list": "imp.fmt.links", base64: "imp.fmt.base64", clash: "imp.fmt.clash" };

export function ImportDialog({
  onClose,
  onDone,
  onSubscribe,
  onClash,
}: {
  onClose: () => void;
  onDone: () => void;
  onSubscribe?: (url: string) => void;
  onClash?: (text: string) => void;
}) {
  const toast = useToast();
  const { t } = useT();
  const { status, refresh } = useApp();
  const [text, setText] = useState("");
  const [preview, setPreview] = useState<ImportResult>();
  const [busy, setBusy] = useState(false);
  const sub = subscriptionURL(text);
  const clash = isClashConfig(text);
  const run = async (dry: boolean) => {
    setBusy(true);
    try {
      const r = await api.importNodes(text, dry);
      if (dry) setPreview(r);
      else {
        await refresh();
        toast.ok(r.selected ? t("imp.doneSelected", { n: r.imported.length, line: lineName(status, r.selected.member, t("home.auto")) }) : t("imp.done", { n: r.imported.length }));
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
      {clash && (
        <div className="mt-3 flex items-start gap-2.5 rounded-lg bg-accent/[0.08] p-3 text-[12px]" role="status">
          <FileCode2 size={14} className="mt-0.5 shrink-0 text-accent2" />
          <div className="min-w-0 flex-1">
            <div className="font-medium">{t("imp.looksLikeClash")}</div>
            <div className="mt-0.5 text-muted">{t("imp.looksLikeClashHint")}</div>
          </div>
          {onClash && (
            <button className="btn-primary h-7 shrink-0 px-2.5 text-[12px]" onClick={() => onClash(text)}>
              {t("imp.importWhole")}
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
  const { status, refresh } = useApp();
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
      const ch = await api.addSubscription({ name: n, url: url.trim(), group, interval: "12h" });
      await refresh();
      toast.ok(ch.selected ? t("sub.addedSelected", { name: n, line: lineName(status, ch.selected.member, t("home.auto")) }) : t("sub.addedToast", { name: n }));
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

// ClashDialog imports a whole Clash or mihomo config: nodes, groups and
// rules. It previews what comes in and what it replaces (subscriptions,
// ports and DNS stay), and Linker saves a restore point before applying.
export function ClashDialog({ initialText = "", onClose, onDone }: { initialText?: string; onClose: () => void; onDone: () => void }) {
  const toast = useToast();
  const { t } = useT();
  const { status, refresh } = useApp();
  const [text, setText] = useState(initialText);
  const [file, setFile] = useState("");
  const [preview, setPreview] = useState<ClashImportResult>();
  const [error, setError] = useState<unknown>();
  const [busy, setBusy] = useState(false);
  const input = useRef<HTMLInputElement>(null);
  const check = async (yaml: string) => {
    setPreview(undefined);
    setError(undefined);
    if (!yaml.trim()) return;
    setBusy(true);
    try {
      setPreview(await api.importClash(yaml, true));
    } catch (e) {
      setError(e);
    } finally {
      setBusy(false);
    }
  };
  const pick = async (f?: File) => {
    if (!f) return;
    if (f.size > 8 * 1024 * 1024) return toast.fail(t("clash.tooLarge"));
    const body = await f.text();
    setFile(f.name);
    setText(body);
    check(body);
  };
  const apply = async () => {
    setBusy(true);
    try {
      const r = await api.importClash(text, false);
      await refresh();
      const line = r.selected ? lineName(status, r.selected.member, t("home.auto")) : "";
      toast.ok(line ? t("clash.doneSelected", { n: r.proxies, line }) : t("clash.done", { n: r.proxies }));
      onDone();
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(false);
    }
  };
  const names = (xs: string[] | undefined) => (xs ?? []).slice(0, 8).join(", ") + ((xs?.length ?? 0) > 8 ? ` +${(xs?.length ?? 0) - 8}` : "");
  return (
    <Modal
      wide
      title={t("clash.title")}
      onClose={onClose}
      footer={
        <>
          <button className="btn-ghost mr-auto" onClick={() => input.current?.click()} disabled={busy}>
            <FileUp size={13} /> {t("clash.pick")}
          </button>
          <button className="btn-ghost" onClick={onClose}>
            {t("route.cancel")}
          </button>
          <button className="btn-primary" disabled={busy || !preview} onClick={apply}>
            {busy && <Loader2 size={13} className="animate-spin" />} {t("clash.import")}
          </button>
        </>
      }
    >
      <input ref={input} type="file" accept=".yaml,.yml,.txt,text/yaml,application/yaml,text/plain" className="hidden" aria-label={t("clash.pick")} onChange={(e) => (pick(e.target.files?.[0]), (e.target.value = ""))} />
      <p className="mb-2 text-[12px] text-muted">{t("clash.body")}</p>
      <textarea
        className="field h-32 w-full resize-none py-2 font-mono text-[12px]"
        placeholder={"proxies:\n  - {name: …}\nproxy-groups:\n  …\nrules:\n  …"}
        value={text}
        aria-label={t("clash.title")}
        onChange={(e) => {
          setText(e.target.value);
          setFile("");
          setPreview(undefined);
          setError(undefined);
        }}
        onBlur={() => !preview && check(text)}
        onPaste={(e) => {
          const pasted = e.clipboardData.getData("text");
          if (pasted && !text.trim()) setTimeout(() => check(pasted), 0);
        }}
      />
      {file && <div className="mt-1 truncate text-[11.5px] text-muted">{file}</div>}
      {!preview && !error && text.trim() && (
        <button className="btn-ghost mt-2 h-7 px-2.5 text-[12px]" onClick={() => check(text)} disabled={busy}>
          {busy && <Loader2 size={12} className="animate-spin" />} {t("imp.preview")}
        </button>
      )}
      {error !== undefined && (
        <div className="mt-3 rounded-lg bg-bad/[0.07] p-3 text-[12px] text-bad" role="alert">
          {t("clash.invalid")}
          <div className="mt-0.5 text-muted">{error instanceof Error ? error.message : String(error)}</div>
        </div>
      )}
      {preview && (
        <div className="mt-3 space-y-2.5 rounded-lg bg-fg/[0.03] p-3 text-[12px]">
          <div>
            <div className="font-medium">{t("clash.brings", { p: preview.proxies, g: preview.groups, r: preview.rules })}</div>
            {!!preview.proxy_names?.length && <div className="mt-0.5 truncate text-muted">{t("clash.nodes")}: {names(preview.proxy_names)}</div>}
            {!!preview.group_names?.length && <div className="truncate text-muted">{t("clash.groups")}: {names(preview.group_names)}</div>}
          </div>
          <div>
            <div className="font-medium">{t("clash.replaces", { p: preview.replaces.proxies, g: preview.replaces.groups, r: preview.replaces.rules })}</div>
            <div className="mt-0.5 text-muted">{t("clash.keeps")}</div>
            {!!preview.subscriptions_join?.length && (
              <div className="mt-0.5 text-muted">{t("clash.subsJoin", { subs: preview.subscriptions_join.join(", "), group: preview.main_group ?? "" })}</div>
            )}
          </div>
          {!!preview.dropped?.length && (
            <div className="text-warn">
              {t("clash.dropped", { n: preview.dropped.length })}
              <div className="mt-0.5 max-h-16 overflow-y-auto text-[11.5px] text-muted">{preview.dropped.map((d) => `${d.item}: ${d.reason}`).join(" · ")}</div>
            </div>
          )}
          <div className="text-muted">{t("clash.restorePoint")}</div>
        </div>
      )}
    </Modal>
  );
}
