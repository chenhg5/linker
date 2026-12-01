import { useState } from "react";
import { ArrowUpCircle, Check, ChevronRight, Loader2, X } from "lucide-react";
import { api, LinkerError, type UpdateInfo } from "../api";
import { goTo } from "../state";
import { useT } from "../i18n";
import { usePoll } from "./ui";

const DISMISSED_KEY = "linker-update-dismissed";
const CHECK_EVERY = 30 * 60 * 1000;

function dismissed(): string {
  try {
    return localStorage.getItem(DISMISSED_KEY) || "";
  } catch {
    return "";
  }
}

type Step = "idle" | "installing" | "relaunching";

// useInstall downloads, verifies and installs the update; the app then
// quits and opens again.
function useInstall() {
  const [step, setStep] = useState<Step>("idle");
  const [error, setError] = useState<unknown>();
  const install = async () => {
    setStep("installing");
    setError(undefined);
    try {
      await api.installUpdate();
      setStep("relaunching");
    } catch (e) {
      setError(e);
      setStep("idle");
    }
  };
  return { step, error, install };
}

function ErrorLine({ error }: { error: unknown }) {
  const msg = error instanceof LinkerError ? error.body.message : String(error instanceof Error ? error.message : error);
  const hint = error instanceof LinkerError ? error.body.suggestion : undefined;
  return (
    <div className="mt-1 text-[11.5px] leading-snug text-bad">
      {msg}
      {hint && <div className="text-muted">{hint}</div>}
    </div>
  );
}

// releaseNotes keeps the reader's language and drops the file list and
// markdown. Notes hold English, then Chinese after a **中文** line, and
// may add Traditional Chinese after a **繁體中文** line; without one,
// Traditional readers get the Chinese part.
function releaseNotes(notes: string | undefined, lang: string): string[] {
  const parts: Record<string, string> = {};
  let key = "en";
  for (const chunk of (notes ?? "").split(/\n?\*\*(中文|繁體中文)\*\*\n?/)) {
    if (chunk === "中文" || chunk === "繁體中文") key = chunk;
    else parts[key] = (parts[key] ?? "") + chunk;
  }
  const text = (lang === "zh-TW" && (parts["繁體中文"] || parts["中文"])) || (lang === "zh" && parts["中文"]) || parts.en || "";
  return text
    .split(/\n\s*\n/)
    .filter((p) => !/^\*\*(Downloads|下载|下載)/.test(p.trim()))
    .join("\n")
    .split("\n")
    .map((l) => l.replace(/\*\*|`/g, "").replace(/^\s*[-*]\s+/, "").trim())
    .filter((l) => l && !/^#/.test(l));
}

// UpdateRow is the Settings row about Linker's version and updates.
export function UpdateRow() {
  const { t, lang } = useT();
  const { data, reload } = usePoll(() => api.update(), CHECK_EVERY);
  const [info, setInfo] = useState<UpdateInfo>();
  const [checking, setChecking] = useState(false);
  const [checkErr, setCheckErr] = useState<unknown>();
  const [open, setOpen] = useState(false);
  const { step, error, install } = useInstall();
  const u = info ?? data;
  const check = async () => {
    setChecking(true);
    setCheckErr(undefined);
    try {
      setInfo(await api.update(true));
    } catch (e) {
      setCheckErr(e);
    } finally {
      setChecking(false);
      reload();
    }
  };
  const notes = u?.newer ? releaseNotes(u.notes, lang) : [];

  let status: React.ReactNode = null;
  if (checking) status = <span className="flex items-center gap-1.5 text-muted"><Loader2 size={12} className="animate-spin" />{t("upd.checking")}</span>;
  else if (step === "installing") status = <span className="flex items-center gap-1.5 text-muted"><Loader2 size={12} className="animate-spin" />{t("upd.downloading", { v: u?.latest ?? "" })}</span>;
  else if (step === "relaunching") status = <span className="text-good">{t("upd.relaunching", { v: u?.latest ?? "" })}</span>;
  else if (u?.disabled) status = <span className="text-muted">{t("upd.disabled")}</span>;
  else if (u?.error) status = <span className="text-bad">{t("upd.unreachable")}</span>;
  else if (u?.newer) status = <span className="font-medium text-accent2">{t("upd.newVersion", { v: u.latest ?? "" })}</span>;
  else if (u?.latest) status = <span className="flex items-center gap-1 text-good"><Check size={12} />{t("upd.upToDate")}</span>;

  return (
    <div className="border-b border-line/60 px-5 py-3.5 last:border-0">
      <div className="flex items-center justify-between gap-6">
        <div className="min-w-0">
          <div className="flex items-baseline gap-2">
            <span className="font-medium">{t("upd.title")}</span>
            {u && <span className="font-mono text-[12px] text-muted">{u.current}</span>}
          </div>
          <div className="mt-0.5 text-[12px]">{status}</div>
        </div>
        {step === "idle" && !u?.disabled && (
          <div className="flex shrink-0 items-center gap-2">
            {u?.newer && u.can_install && (
              <button className="btn-primary" onClick={install} disabled={checking}>
                {t("upd.install")}
              </button>
            )}
            {u?.newer && !u.can_install && u.url && (
              <a className="btn-primary" href={u.url} target="_blank" rel="noreferrer">
                {t("upd.download")}
              </a>
            )}
            <button className="btn-ghost" onClick={check} disabled={checking}>
              {t("upd.check")}
            </button>
          </div>
        )}
      </div>
      {(error !== undefined || checkErr !== undefined) && <ErrorLine error={error ?? checkErr} />}
      {notes.length > 0 && (
        <div className="mt-2">
          <button className="flex items-center gap-1 text-[12px] text-accent2 hover:underline" onClick={() => setOpen(!open)}>
            <ChevronRight size={12} className={`transition-transform ${open ? "rotate-90" : ""}`} />
            {t("upd.whatsNew")}
          </button>
          {open && (
            <ul className="mt-2 max-h-56 list-disc space-y-1 overflow-y-auto pl-8 pr-2 text-[12px] leading-relaxed text-fg/80">
              {notes.map((l, i) => (
                <li key={i}>{l}</li>
              ))}
            </ul>
          )}
        </div>
      )}
    </div>
  );
}

// UpdateNotice is a small card at the foot of the sidebar when a newer
// Linker is out. Closing it hides that version (a later one shows again).
export function UpdateNotice() {
  const { t } = useT();
  const { data: u } = usePoll(() => api.update(), CHECK_EVERY);
  const [hidden, setHidden] = useState(dismissed);
  const { step, error, install } = useInstall();
  if (!u?.newer || !u.latest || u.disabled || (hidden === u.latest && step === "idle")) return null;
  const dismiss = () => {
    try {
      localStorage.setItem(DISMISSED_KEY, u.latest!);
    } catch {
      /* not kept */
    }
    setHidden(u.latest!);
  };
  return (
    <div className="relative flex flex-col gap-0.5 rounded-xl bg-accent/10 px-3 py-2.5 text-[12px] text-muted ring-1 ring-inset ring-accent/30" role="status">
      <b className="flex items-center gap-1.5 pr-4 text-[12.5px] font-semibold text-fg">
        <ArrowUpCircle size={14} className="shrink-0 text-accent" />
        {step === "relaunching" ? t("upd.installed", { v: u.latest }) : t("upd.out", { v: u.latest })}
      </b>
      <span className="flex items-center gap-1.5">
        {step === "installing" && <Loader2 size={11} className="animate-spin" />}
        {step === "installing" ? t("upd.installingShort") : step === "relaunching" ? t("upd.reopening") : t("upd.youHave", { v: u.current })}
      </span>
      {error !== undefined && <ErrorLine error={error} />}
      {step === "idle" && (
        <span className="mt-1.5 flex items-center gap-2.5 whitespace-nowrap">
          {u.can_install ? (
            <>
              <button className="btn-primary h-[26px] px-3 text-[12px]" onClick={install}>
                {t("upd.update")}
              </button>
              <button className="text-accent2 hover:underline" onClick={() => goTo("settings")}>
                {t("upd.whatsNew")}
              </button>
            </>
          ) : (
            // Both would open Settings (what changed, and the download).
            <button className="btn-ghost h-[26px] px-3 text-[12px]" onClick={() => goTo("settings")}>
              {t("upd.how")}
            </button>
          )}
        </span>
      )}
      {step === "idle" && (
        <button
          className="absolute right-1.5 top-1.5 rounded p-0.5 text-muted hover:bg-fg/5 hover:text-fg"
          aria-label={t("upd.dismiss")}
          title={t("upd.dismiss")}
          onClick={dismiss}
        >
          <X size={12} />
        </button>
      )}
    </div>
  );
}
