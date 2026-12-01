import { useState } from "react";
import { ArrowUpCircle, Loader2 } from "lucide-react";
import { api, type UpdateInfo } from "../api";
import { goTo } from "../state";
import { useT } from "../i18n";
import { usePoll, useToast } from "./ui";

// UpdateRow is the Settings row about Linker's version and updates.
export function UpdateRow() {
  const { t, lang } = useT();
  const toast = useToast();
  const { data, reload } = usePoll(() => api.update(), 30 * 60 * 1000);
  const [info, setInfo] = useState<UpdateInfo>();
  const [busy, setBusy] = useState<"check" | "install">();
  const u = info ?? data;
  const check = async () => {
    setBusy("check");
    try {
      const r = await api.update(true);
      setInfo(r);
      if (r.error) toast.fail(new Error(r.error));
      else if (!r.newer) toast.ok(t("upd.latest", { v: r.current }));
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(undefined);
      reload();
    }
  };
  const install = async () => {
    setBusy("install");
    try {
      await api.installUpdate();
      toast.ok(t("upd.restarting"));
    } catch (e) {
      toast.fail(e);
      setBusy(undefined);
    }
  };
  // Release notes hold English, then Chinese after a **中文** line.
  const parts = (u?.notes ?? "").split(/\n?\*\*中文\*\*\n?/);
  const notes = (lang === "zh" && parts[1] ? parts[1] : parts[0])
    .split(/\n\s*\n/)
    .filter((para) => !/^\*\*(Downloads|下载)/.test(para.trim())) // file names: not for here
    .join("\n\n")
    .replace(/\*\*|`/g, "")
    .trim();
  let line = u ? t("upd.current", { v: u.current }) : "";
  if (u?.disabled) line += " · " + t("upd.disabled");
  else if (u?.newer) line = t("upd.available", { v: u.latest ?? "", cur: u.current });
  else if (u?.latest) line += " · " + t("upd.upToDate");
  return (
    <div className="border-b border-line/60 px-5 py-3.5 last:border-0">
      <div className="flex items-center justify-between gap-6">
        <div className="min-w-0">
          <div className="font-medium">{t("upd.title")}</div>
          <div className={`mt-0.5 text-[12px] ${u?.newer ? "text-accent2" : "text-muted"}`}>{line}</div>
        </div>
        <div className="flex shrink-0 items-center gap-2">
          {u?.newer && u.can_install && (
            <button className="btn-primary flex items-center gap-1.5" onClick={install} disabled={!!busy}>
              {busy === "install" ? <Loader2 size={14} className="animate-spin" /> : <ArrowUpCircle size={14} />}
              {busy === "install" ? t("upd.installing") : t("upd.install")}
            </button>
          )}
          {u?.newer && !u.can_install && u.url && (
            <a className="btn-primary" href={u.url} target="_blank" rel="noreferrer">
              {t("upd.download")}
            </a>
          )}
          {!u?.disabled && (
            <button className="btn-ghost" onClick={check} disabled={!!busy}>
              {busy === "check" ? <Loader2 size={14} className="animate-spin" /> : t("upd.check")}
            </button>
          )}
        </div>
      </div>
      {u?.newer && notes && (
        <pre className="mt-3 max-h-48 overflow-y-auto whitespace-pre-wrap rounded-lg bg-fg/[0.04] p-3 font-sans text-[12px] leading-relaxed text-fg/80">
          {notes}
        </pre>
      )}
    </div>
  );
}

// UpdateBadge is a quiet note in the sidebar when a newer Linker is out.
export function UpdateBadge() {
  const { t } = useT();
  const { data } = usePoll(() => api.update(), 30 * 60 * 1000);
  if (!data?.newer) return null;
  return (
    <button className="flex items-center gap-1.5 text-accent2 hover:underline" onClick={() => goTo("settings")}>
      <ArrowUpCircle size={12} />
      {t("upd.badge", { v: data.latest ?? "" })}
    </button>
  );
}
