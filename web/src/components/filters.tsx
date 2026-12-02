import { useEffect, useState, type ReactNode } from "react";
import { Search, X } from "lucide-react";
import { type Delay } from "../api";
import { useT } from "../i18n";
import { delayFailure } from "../errors";
import { ago, delayStale } from "./ui";

// Shared by the list pages (Lines, Requests, Policy groups): the same
// search, filter chips, summary, current-item marking and latency cell.

// useStored is state remembered on this device (localStorage). ok rejects
// values that are no longer valid.
export function useStored(key: string, fallback: string, ok: (v: string) => boolean = () => true): [string, (v: string) => void] {
  const [v, setV] = useState(() => {
    try {
      const s = localStorage.getItem(key);
      return s !== null && ok(s) ? s : fallback;
    } catch {
      return fallback;
    }
  });
  const set = (next: string) => {
    setV(next);
    try {
      localStorage.setItem(key, next);
    } catch {
      /* fine without it */
    }
  };
  return [v, set];
}

// useDebounced follows value after ms of quiet, so typing does not filter
// hundreds of rows on every key.
export function useDebounced<T>(value: T, ms = 150): T {
  const [v, setV] = useState(value);
  useEffect(() => {
    const id = setTimeout(() => setV(value), ms);
    return () => clearTimeout(id);
  }, [value, ms]);
  return v;
}

// count tallies list by key.
export function count<T>(list: T[], key: (x: T) => string): Map<string, number> {
  const m = new Map<string, number>();
  for (const x of list) m.set(key(x), (m.get(key(x)) ?? 0) + 1);
  return m;
}

export function SearchField({
  value,
  onChange,
  placeholder,
  className = "",
}: {
  value: string;
  onChange: (v: string) => void;
  placeholder: string;
  className?: string;
}) {
  const { t } = useT();
  return (
    <div className={`relative ${className}`}>
      <Search size={14} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
      <input
        className="field h-9 w-full pl-9 pr-9 text-[13px]"
        placeholder={placeholder}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        onKeyDown={(e) => e.key === "Escape" && onChange("")}
        aria-label={placeholder}
      />
      {value && (
        <button
          className="absolute right-2 top-1/2 -translate-y-1/2 rounded p-1 text-muted hover:text-fg"
          onClick={() => onChange("")}
          aria-label={t("loc.clearSearch")}
        >
          <X size={13} />
        </button>
      )}
    </div>
  );
}

export interface ChipOption {
  key: string;
  label: ReactNode;
  title?: string;
  count?: number;
}

// FilterChips is one row of filter choices with "All" first; clicking the
// chosen one again goes back to all. Past max, the rest fold under "more"
// (the chosen one always shows).
export function FilterChips({
  label,
  value,
  options,
  onChange,
  max = 8,
  compact,
}: {
  label: string;
  value: string;
  options: ChipOption[];
  onChange: (v: string) => void;
  max?: number;
  compact?: boolean;
}) {
  const { t } = useT();
  const [open, setOpen] = useState(false);
  const shown = open ? options : options.slice(0, max);
  if (!open && value !== "all" && !shown.some((o) => o.key === value)) {
    const o = options.find((x) => x.key === value);
    if (o) shown.push(o);
  }
  return (
    <div className="flex flex-wrap items-center gap-1.5" role="group" aria-label={label}>
      {!compact && <span className="w-11 shrink-0 text-[12px] text-muted">{label}</span>}
      <Chip on={value === "all"} onClick={() => onChange("all")}>
        {t("loc.all")}
      </Chip>
      {shown.map((o) => (
        <Chip key={o.key} on={value === o.key} title={o.title} count={o.count} onClick={() => onChange(value === o.key ? "all" : o.key)}>
          {o.label}
        </Chip>
      ))}
      {options.length > max && (
        <button className="h-7 px-2 text-[12.5px] text-accent2 hover:underline" onClick={() => setOpen((v) => !v)}>
          {open ? t("loc.fewer") : t("loc.moreRegions", { n: options.length - max })}
        </button>
      )}
    </div>
  );
}

export function Chip({ on, onClick, count, title, children }: { on: boolean; onClick: () => void; count?: number; title?: string; children: ReactNode }) {
  return (
    <button
      type="button"
      aria-pressed={on}
      title={title}
      onClick={onClick}
      className={`flex h-7 min-w-0 max-w-[16rem] shrink-0 items-center gap-1.5 whitespace-nowrap rounded-full border px-3 text-[12.5px] transition-colors ${
        on ? "border-accent bg-accent/[0.12] font-medium text-fg" : "border-line text-muted hover:border-fg/20 hover:text-fg"
      }`}
    >
      <span className="flex min-w-0 items-center gap-1.5 truncate">{children}</span>
      {count !== undefined && <span className="shrink-0 tabular-nums text-[11.5px] opacity-70">{count}</span>}
    </button>
  );
}

// FilterSummary: "N of M" and, when something is filtered, "Clear filters".
export function FilterSummary({ shown, total, onClear, text }: { shown: number; total: number; onClear: () => void; text: string }) {
  const { t } = useT();
  return (
    <div className="flex items-center gap-3 text-[12px] text-muted" data-shown>
      <span className="tabular-nums">{text}</span>
      {shown !== total && (
        <button className="text-accent2 hover:underline" onClick={onClear}>
          {t("loc.clear")}
        </button>
      )}
    </div>
  );
}

// CurrentTag marks the item in use (the line, a group's member).
export function CurrentTag({ children }: { children: ReactNode }) {
  return <span className="shrink-0 rounded-full bg-accent px-2 py-px text-[11px] font-medium text-bg">{children}</span>;
}

// currentRow: the accent bar and tint of the item in use; add `relative`.
export const currentBar = <span className="absolute inset-y-0 left-0 w-[3px] bg-accent" aria-hidden />;
export const currentTint = "bg-accent/[0.08]";

// DelayCell is a latency (or why the test failed) with when it was
// measured; a day or older is greyed out, still shown.
export function DelayCell({ d, className = "", empty }: { d?: Delay; className?: string; empty?: ReactNode }) {
  const { t } = useT();
  const stale = delayStale(d?.at);
  const fail = delayFailure(d, t);
  const measured = !!(d && (d.ms || d.error));
  return (
    <span
      className={`text-right text-[12px] tabular-nums ${stale ? "text-muted/60" : fail ? "text-bad" : "text-muted"} ${className}`}
      title={
        d?.at
          ? `${new Date(d.at).toLocaleString()}${stale ? ` · ${t("loc.stale")}` : ""}${fail ? ` · ${fail.cause ? `${fail.cause} — ${fail.raw}` : fail.raw}` : ""}`
          : undefined
      }
      data-stale={stale || undefined}
    >
      {fail ? fail.label : d?.ms ? `${d.ms} ms` : measured ? "" : empty}
      {measured && d?.at && <span className="block whitespace-nowrap text-[10px] leading-tight text-muted/70">{ago(d.at, t)}</span>}
    </span>
  );
}
