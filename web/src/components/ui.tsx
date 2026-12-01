import { createContext, useCallback, useContext, useEffect, useRef, useState, type ReactNode } from "react";
import { createPortal } from "react-dom";
import { X } from "lucide-react";
import { LinkerError } from "../api";
import { useT } from "../i18n";
import { humanize } from "../errors";

export function Switch({ on, onChange, disabled, label }: { on: boolean; onChange: (v: boolean) => void; disabled?: boolean; label: string }) {
  return (
    <button
      role="switch"
      aria-checked={on}
      aria-label={label}
      disabled={disabled}
      onClick={() => onChange(!on)}
      className={`relative h-[22px] w-[38px] shrink-0 rounded-full transition-colors disabled:opacity-50 ${on ? "bg-accent2" : "bg-fg/15"}`}
    >
      <span className={`absolute top-[2px] h-[18px] w-[18px] rounded-full bg-white shadow transition-all ${on ? "left-[18px]" : "left-[2px]"}`} />
    </button>
  );
}

export function Segmented<T extends string>({ value, options, onChange, compact }: { value: T; options: { value: T; label: string }[]; onChange: (v: T) => void; compact?: boolean }) {
  return (
    <div className="inline-flex rounded-lg bg-fg/[0.06] p-0.5">
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          onClick={() => onChange(o.value)}
          className={`h-7 whitespace-nowrap rounded-md ${compact ? "px-2.5" : "px-3.5"} text-[13px] font-medium transition-all ${
            value === o.value ? "bg-panel text-fg shadow-sm" : "text-muted hover:text-fg"
          }`}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}

export function latencyTone(ms?: number, error?: string) {
  if (error) return "text-bad";
  if (ms === undefined) return "text-muted";
  if (ms < 200) return "text-good";
  if (ms < 500) return "text-warn";
  return "text-bad";
}

export function Latency({ ms, error }: { ms?: number; error?: string }) {
  if (error) return <span className="font-mono text-[11px] text-bad" title={error}>timeout</span>;
  if (ms === undefined) return <span className="font-mono text-[11px] text-muted/60">—</span>;
  return <span className={`font-mono text-[11px] tabular-nums ${latencyTone(ms)}`}>{ms} ms</span>;
}

// DelayAge: how long ago a latency was measured, in secondary text so it
// does not compete with the number.
export function DelayAge({ at }: { at?: string }) {
  const { t } = useT();
  if (!at) return null;
  const min = Math.floor((Date.now() - Date.parse(at)) / 60000);
  const text = min < 1 ? t("delay.now") : t("delay.min", { n: min });
  return (
    <span className="block whitespace-nowrap text-[10px] leading-tight text-muted/70" title={new Date(at).toLocaleString()}>
      {text}
    </span>
  );
}

export function PageHeader({ title, subtitle, children }: { title: string; subtitle?: string; children?: ReactNode }) {
  return (
    <div className="drag flex shrink-0 items-end justify-between gap-4 px-10 pb-6 pt-10">
      <div className="min-w-0">
        <h1 className="truncate text-[24px] font-semibold tracking-tight">{title}</h1>
        {subtitle && <p className="mt-1 truncate text-[13px] text-muted">{subtitle}</p>}
      </div>
      <div className="no-drag flex items-center gap-2">{children}</div>
    </div>
  );
}

export function Empty({ icon, title, children }: { icon: ReactNode; title: string; children?: ReactNode }) {
  return (
    <div className="card flex flex-col items-center gap-3 px-6 py-12 text-center">
      <div className="text-muted">{icon}</div>
      <div className="text-[14px] font-semibold">{title}</div>
      {children && <div className="max-w-md text-[13px] text-muted">{children}</div>}
    </div>
  );
}

export function Modal({ title, onClose, children, footer, wide }: { title: string; onClose: () => void; children: ReactNode; footer?: ReactNode; wide?: boolean }) {
  useEffect(() => {
    const k = (e: KeyboardEvent) => e.key === "Escape" && onClose();
    window.addEventListener("keydown", k);
    return () => window.removeEventListener("keydown", k);
  }, [onClose]);
  // Rendered into <body> so a dialog never inherits the page's layout
  // (a centred welcome screen made every line in it centred).
  return createPortal(
    <div className="fixed inset-0 z-40 flex items-center justify-center bg-black/30 p-6 text-left" onMouseDown={onClose}>
      <div role="dialog" aria-modal="true" aria-label={title} className={`card flex max-h-full w-full flex-col shadow-2xl ${wide ? "max-w-2xl" : "max-w-lg"}`} onMouseDown={(e) => e.stopPropagation()}>
        <div className="flex items-center justify-between border-b border-line px-4 py-3">
          <div className="text-[14px] font-semibold">{title}</div>
          <button className="btn-icon" onClick={onClose} aria-label="Close">
            <X size={15} />
          </button>
        </div>
        <div className="min-h-0 overflow-y-auto p-4">{children}</div>
        {footer && <div className="flex justify-end gap-2 border-t border-line px-4 py-3">{footer}</div>}
      </div>
    </div>,
    document.body,
  );
}

// Toasts: short confirmations and structured API errors (message + hint).
interface Toast {
  id: number;
  kind: "ok" | "error";
  text: string;
  hint?: string;
  raw?: string; // the daemon's own message, on hover, when it was reworded
}
const ToastCtx = createContext<{ ok: (t: string) => void; fail: (e: unknown) => void }>({ ok: () => {}, fail: () => {} });

export function ToastProvider({ children }: { children: ReactNode }) {
  const [items, setItems] = useState<Toast[]>([]);
  const seq = useRef(0);
  const push = useCallback((t: Omit<Toast, "id">) => {
    const id = ++seq.current;
    setItems((xs) => [...xs, { ...t, id }]);
    setTimeout(() => setItems((xs) => xs.filter((x) => x.id !== id)), t.kind === "error" ? 6000 : 2500);
  }, []);
  const { t } = useT();
  const ok = useCallback((text: string) => push({ kind: "ok", text }), [push]);
  const fail = useCallback(
    (e: unknown) => {
      const message = e instanceof LinkerError ? e.body.message : typeof e === "string" ? e : String(e instanceof Error ? e.message : e);
      const h = humanize(message, t);
      if (h) push({ kind: "error", text: h.text, hint: h.hint, raw: h.raw });
      else if (e instanceof LinkerError) push({ kind: "error", text: e.body.message, hint: e.body.suggestion });
      else push({ kind: "error", text: message });
    },
    [push, t],
  );
  return (
    <ToastCtx.Provider value={{ ok, fail }}>
      {children}
      <div className="pointer-events-none fixed bottom-4 right-4 z-50 flex w-80 flex-col gap-2">
        {items.map((t) => (
          <div
            key={t.id}
            className={`card pointer-events-auto px-3.5 py-2.5 text-[13px] shadow-lg ${t.kind === "error" ? "border-l-[3px] border-bad" : ""}`}
            title={t.raw}
          >
            <div className={t.kind === "error" ? "font-medium text-bad" : ""}>{t.text}</div>
            {t.hint && <div className="mt-0.5 text-[12px] text-muted">{t.hint}</div>}
          </div>
        ))}
      </div>
    </ToastCtx.Provider>
  );
}

export const useToast = () => useContext(ToastCtx);

// usePoll calls fn now and every ms milliseconds while mounted and visible:
// with the window hidden (closed to the menu bar) it stops, so Linker does
// no work for a page nobody sees, and catches up as soon as it shows.
export function usePoll<T>(fn: () => Promise<T>, ms: number): { data?: T; error?: unknown; reload: () => void } {
  const [data, setData] = useState<T>();
  const [error, setError] = useState<unknown>();
  const fnRef = useRef(fn);
  fnRef.current = fn;
  const reload = useCallback(() => {
    fnRef.current().then(
      (d) => {
        setData(d);
        setError(undefined);
      },
      (e) => setError(e),
    );
  }, []);
  useEffect(() => {
    reload();
    const t = setInterval(() => document.visibilityState !== "hidden" && reload(), ms);
    const onShow = () => document.visibilityState === "visible" && reload();
    document.addEventListener("visibilitychange", onShow);
    return () => {
      clearInterval(t);
      document.removeEventListener("visibilitychange", onShow);
    };
  }, [reload, ms]);
  return { data, error, reload };
}
