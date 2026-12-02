import { delayFailure } from "../errors";
import { useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { Check, ChevronDown, ClipboardPaste, Crosshair, Layers, Loader2, Pencil, RefreshCw, Rss, Search, Sparkles, X } from "lucide-react";
import { api } from "../api";
import { useApp } from "../state";
import { useT } from "../i18n";
import { countryName, placeOf, qualityOf, type Quality } from "../region";
import { autoMember, exitPath, mainGroup } from "../simple";
import { ago, delayStale, PageHeader, Segmented, usePoll, useToast } from "../components/ui";
import { Flag } from "../components/Flag";
import { AddSubscriptionDialog, ImportDialog } from "../components/dialogs";

function Bars({ q, stale }: { q: Quality; stale?: boolean }) {
  const n = { great: 3, ok: 2, slow: 1, down: 0, unknown: 0 }[q];
  const tone = stale ? "bg-fg/30" : { great: "bg-good", ok: "bg-warn", slow: "bg-bad", down: "bg-bad", unknown: "bg-fg/20" }[q];
  return (
    <span className="flex items-end gap-[3px]" aria-hidden>
      {[1, 2, 3].map((i) => (
        <span key={i} className={`w-[4px] rounded-full ${i <= n ? tone : "bg-fg/15"}`} style={{ height: 5 + i * 4 }} />
      ))}
    </span>
  );
}

// Choices on this page are remembered on this device.
function stored<T extends string>(key: string, fallback: T, ok: (v: string) => boolean = () => true): T {
  try {
    const v = localStorage.getItem(key);
    return v !== null && ok(v) ? (v as T) : fallback;
  } catch {
    return fallback;
  }
}
function remember(key: string, v: string) {
  try {
    localStorage.setItem(key, v);
  } catch {
    /* fine without it */
  }
}

type Row = {
  name: string;
  nick?: string;
  code: string;
  place: string;
  label: string;
  measured: boolean;
  region: string;
  regionLabel: string;
  source: string;
  sourceLabel: string;
  text: string;
};

const MANUAL = "manual";
const UNKNOWN = "?";

export default function Locations() {
  const { status, refresh, delays, runTest, testing, regions } = useApp();
  const { t, lang } = useT();
  const toast = useToast();
  const [dialog, setDialog] = useState<"import" | "sub">();
  const [subURL, setSubURL] = useState("");
  const group = mainGroup(status);
  const auto = autoMember(status);
  // Nested groups other than Auto are choices of their own, above the list;
  // the list, its filters and counts are the lines.
  const groupNames = useMemo(() => new Set((status?.groups ?? []).map((g) => g.name)), [status?.groups]);
  const choices = (group?.members ?? []).filter((m) => m !== auto && m !== "DIRECT" && m !== "REJECT");
  const subGroups = choices.filter((m) => groupNames.has(m));
  const members = useMemo(() => choices.filter((m) => !groupNames.has(m)), [choices.join("\n"), groupNames]); // eslint-disable-line react-hooks/exhaustive-deps
  const nicks = status?.nicknames ?? {};
  const [editing, setEditing] = useState<string>();
  const [draft, setDraft] = useState("");

  // Filters, grouping, sorting and folded groups.
  const [src, setSrc] = useState<string>(() => stored("linker.loc.src", "all"));
  const [region, setRegion] = useState<string>(() => stored("linker.loc.region", "all"));
  const [q, setQ] = useState<string>(() => stored("linker.loc.q", ""));
  const [qd, setQd] = useState(q);
  const [by, setBy] = useState(() => stored<"place" | "sub" | "none">("linker.loc.by", "place", (v) => ["place", "sub", "none"].includes(v)));
  const [sort, setSort] = useState(() => stored<"default" | "speed">("linker.loc.sort", "default", (v) => ["default", "speed"].includes(v)));
  const [folded, setFolded] = useState<Set<string>>(() => {
    try {
      return new Set(JSON.parse(stored("linker.loc.folded", "[]")) as string[]);
    } catch {
      return new Set();
    }
  });
  const [allRegions, setAllRegions] = useState(false);
  const [flash, setFlash] = useState<string>();
  useEffect(() => {
    const id = setTimeout(() => setQd(q), 150);
    remember("linker.loc.q", q);
    return () => clearTimeout(id);
  }, [q]);
  const pickSrc = (v: string) => (setSrc(v), remember("linker.loc.src", v));
  const pickRegion = (v: string) => (setRegion(v), remember("linker.loc.region", v));
  const pickBy = (v: "place" | "sub" | "none") => (setBy(v), remember("linker.loc.by", v));
  const pickSort = (v: "default" | "speed") => (setSort(v), remember("linker.loc.sort", v));
  const fold = (key: string, on: boolean) =>
    setFolded((f) => {
      const next = new Set(f);
      if (on) next.add(key);
      else next.delete(key);
      remember("linker.loc.folded", JSON.stringify([...next]));
      return next;
    });
  const clear = () => (pickSrc("all"), pickRegion("all"), setQ(""), setQd(""));

  // Every line once, with what the filters need.
  const sources = usePoll(api.nodes, 30000).data?.nodes;
  const sourceMap = useMemo(() => new Map((sources ?? []).map((n) => [n.name, n.source])), [sources]);
  const all = useMemo<Row[]>(
    () =>
      members.map((m) => {
        const p = placeOf(m, lang, regions[m]?.country, regions[m]?.city);
        const s = sourceMap.get(m) ?? "profile";
        const sub = s.startsWith("subscription:") ? s.slice("subscription:".length) : "";
        const nick = nicks[m];
        return {
          name: m,
          nick,
          ...p,
          region: p.code || UNKNOWN,
          regionLabel: p.code ? countryName(p.code, lang) : p.place,
          source: sub ? `sub:${sub}` : MANUAL,
          sourceLabel: sub || t("loc.manual"),
          text: `${m} ${nick ?? ""} ${p.place} ${p.label} ${regions[m]?.ip ?? ""}`.toLowerCase(),
        };
      }),
    // nicks is a new object each poll; its content is what matters.
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [members, lang, regions, sourceMap, JSON.stringify(nicks), t],
  );
  const needle = qd.trim().toLowerCase();
  const bySearch = useMemo(() => (needle ? all.filter((r) => r.text.includes(needle)) : all), [all, needle]);
  // Each facet counts the lines the other filters leave.
  const srcCounts = useMemo(
    () =>
      count(
        bySearch.filter((r) => region === "all" || r.region === region),
        (r) => r.source,
      ),
    [bySearch, region],
  );
  const regionCounts = useMemo(
    () =>
      count(
        bySearch.filter((r) => src === "all" || r.source === src),
        (r) => r.region,
      ),
    [bySearch, src],
  );
  const srcOptions = useMemo(() => {
    const subs = [...new Map(all.filter((r) => r.source !== MANUAL).map((r) => [r.source, r.sourceLabel])).entries()].sort((a, b) => a[1].localeCompare(b[1]));
    return [...(all.some((r) => r.source === MANUAL) ? [[MANUAL, t("loc.manual")] as [string, string]] : []), ...subs];
  }, [all, t]);
  const regionOptions = useMemo(
    () =>
      [...new Map(all.map((r) => [r.region, r.regionLabel])).entries()].sort(
        (a, b) =>
          // Lines of unknown region last; the rest by how many lines.
          (a[0] === UNKNOWN ? 1 : 0) - (b[0] === UNKNOWN ? 1 : 0) || (regionCounts.get(b[0]) ?? 0) - (regionCounts.get(a[0]) ?? 0) || a[1].localeCompare(b[1]),
      ),
    [all, regionCounts],
  );
  // A remembered filter whose subscription or region is gone shows everything.
  const srcOn = src !== "all" && srcOptions.some(([k]) => k === src) ? src : "all";
  const regionOn = region !== "all" && regionOptions.some(([k]) => k === region) ? region : "all";
  const rows = useMemo(() => {
    const out = bySearch.filter((r) => (srcOn === "all" || r.source === srcOn) && (regionOn === "all" || r.region === regionOn));
    if (sort === "speed") {
      const speedOf = (name: string) => {
        const d = delays[name];
        return d?.error ? 1e9 : (d?.ms ?? 1e8);
      };
      out.sort((a, b) => speedOf(a.name) - speedOf(b.name));
    }
    return out;
  }, [bySearch, srcOn, regionOn, sort, delays]);
  const filtered = rows.length !== all.length;
  const sections = useMemo(() => {
    const m = new Map<string, { label: string; code?: string; rows: Row[] }>();
    for (const r of rows) {
      const key = by === "sub" ? r.source : by === "place" ? r.region : "";
      const s = m.get(key) ?? {
        label: by === "sub" ? r.sourceLabel : by === "place" ? r.regionLabel : "",
        code: by === "place" ? r.code : undefined,
        rows: [],
      };
      s.rows.push(r);
      m.set(key, s);
    }
    const list = [...m.entries()];
    if (by === "sub" && sort === "default") list.sort((a, b) => (a[0] === MANUAL ? 1 : b[0] === MANUAL ? -1 : a[1].label.localeCompare(b[1].label)));
    return list;
  }, [rows, by, sort]);

  // What traffic uses now.
  const { path, exit } = exitPath(status);
  const selected = group?.selected;
  const viaGroup = path.length > 1; // the main group's choice is itself a group
  const current = exit && exit !== "DIRECT" && exit !== "REJECT" ? exit : undefined;
  const tagFor = (name: string) =>
    name !== current ? undefined : selected === name ? t("loc.current") : selected === auto ? t("loc.autoUsing") : t("loc.exitNow");

  const saveNick = async (name: string, label: string) => {
    setEditing(undefined);
    const v = draft.trim();
    const next = v === "" || v === label || v === name ? "" : v;
    if (next === (nicks[name] ?? "")) return;
    try {
      await api.setNickname(name, next);
      refresh();
    } catch (e) {
      toast.fail(e);
    }
  };
  const choose = async (m: string) => {
    if (!group || group.selected === m) return;
    try {
      await api.select(group.name, m);
      refresh();
      toast.ok(t("loc.switched", { place: m === auto ? t("home.auto") : placeOf(m, lang, regions[m]?.country, regions[m]?.city).place }));
    } catch (e) {
      toast.fail(e);
    }
  };

  // Show the current line: clear filters that hide it, open its group,
  // scroll to it and highlight it for a moment.
  const listRef = useRef<HTMLDivElement>(null);
  const locate = () => {
    if (!current) return;
    const r = all.find((x) => x.name === current);
    if (!r) return;
    if (!rows.some((x) => x.name === current)) clear();
    const key = by === "sub" ? r.source : by === "place" ? r.region : "";
    if (folded.has(`${by}:${key}`)) fold(`${by}:${key}`, false);
    setFlash(current);
    setTimeout(() => {
      listRef.current?.querySelector(`[data-line="${CSS.escape(current)}"]`)?.scrollIntoView({ block: "center", behavior: "smooth" });
    }, 60);
    setTimeout(() => setFlash(undefined), 1800);
  };

  const testNames = rows.map((r) => r.name);
  const cur = current ? all.find((r) => r.name === current) : undefined;
  const curPlace = current ? (cur ?? { ...placeOf(current, lang, regions[current]?.country, regions[current]?.city), nick: nicks[current] }) : undefined;
  const curDelay = current ? delays[current] : undefined;
  const curFail = delayFailure(curDelay, t);

  // A plain function, not a component: an inner component would remount on
  // every render and the nickname field would lose focus while typing.
  const row = ({ name, nick, code, place, label, measured, sourceLabel }: Row) => {
    const d = delays[name];
    const stale = delayStale(d?.at);
    const qu = qualityOf(d?.ms, d?.error);
    const fail = delayFailure(d, t);
    const tag = tagFor(name);
    const ip = measured ? regions[name]?.ip : undefined;
    return (
      <div
        key={name}
        data-line={name}
        role="button"
        tabIndex={0}
        aria-current={tag ? "true" : undefined}
        onClick={() => editing !== name && choose(name)}
        onKeyDown={(e) => e.key === "Enter" && editing !== name && choose(name)}
        className={`group relative flex w-full cursor-pointer items-center gap-4 px-5 py-3.5 text-left transition-colors ${
          flash === name ? "bg-accent/20" : tag ? "bg-accent/[0.08]" : "hover:bg-fg/[0.03]"
        }`}
      >
        {tag && <span className="absolute inset-y-0 left-0 w-[3px] bg-accent" aria-hidden />}
        <Flag code={code} size={26} />
        <div className="min-w-0 flex-1">
          {editing === name ? (
            <input
              autoFocus
              onFocus={(e) => e.currentTarget.setSelectionRange(e.currentTarget.value.length, e.currentTarget.value.length)}
              className="field h-7 w-full max-w-sm px-2 text-[14px]"
              value={draft}
              maxLength={40}
              placeholder={label}
              aria-label={t("loc.nickname")}
              onClick={(e) => e.stopPropagation()}
              onChange={(e) => setDraft(e.target.value)}
              onBlur={() => saveNick(name, label)}
              onKeyDown={(e) => {
                e.stopPropagation();
                if (e.key === "Enter") saveNick(name, label);
                if (e.key === "Escape") setEditing(undefined);
              }}
            />
          ) : (
            <div className="flex min-w-0 items-center gap-1.5">
              <span className="truncate text-[14px] font-medium" title={nick ? label : undefined}>
                {nick || label}
              </span>
              {tag && <span className="shrink-0 rounded-full bg-accent px-2 py-px text-[11px] font-medium text-bg">{tag}</span>}
              <button
                className="shrink-0 rounded p-0.5 text-muted opacity-0 transition-opacity hover:text-fg focus:opacity-100 group-hover:opacity-100"
                aria-label={t("loc.nickname")}
                title={t("loc.nickname")}
                onClick={(e) => {
                  e.stopPropagation();
                  setDraft(nick || label);
                  setEditing(name);
                }}
              >
                <Pencil size={12} />
              </button>
            </div>
          )}
          <div className="truncate text-[12px] text-muted">
            {place}
            {ip && <span className="font-mono"> · {ip}</span>} · {measured ? t("loc.measured") : t("loc.guessed")}
            {by !== "sub" && <span> · {sourceLabel}</span>}
            {nick && <span> · {label}</span>}
            {fail?.cause && <span className={stale ? "" : "text-bad"}> · {fail.cause}</span>}
          </div>
        </div>
        {testing.has(name) ? <Loader2 size={14} className="animate-spin text-muted" /> : <Bars q={qu} stale={stale} />}
        <span
          className={`w-20 shrink-0 text-right text-[12px] tabular-nums ${stale ? "text-muted/60" : fail ? "text-bad" : "text-muted"}`}
          title={
            d?.at
              ? `${new Date(d.at).toLocaleString()}${stale ? ` · ${t("loc.stale")}` : ""}${fail ? ` · ${fail.cause ? `${fail.cause} — ${fail.raw}` : fail.raw}` : ""}`
              : undefined
          }
        >
          {fail ? fail.label : d?.ms ? `${d.ms} ms` : ""}
          {(d?.error || d?.ms) && d.at && <span className="block whitespace-nowrap text-[10px] leading-tight text-muted/70">{ago(d.at, t)}</span>}
        </span>
        <span className={`flex h-5 w-5 items-center justify-center rounded-full ${selected === name ? "bg-accent text-bg" : ""}`}>
          {selected === name && <Check size={12} strokeWidth={3} />}
        </span>
      </div>
    );
  };

  const chip = (on: boolean, label: ReactNode, n: number | undefined, onClick: () => void, key: string) => (
    <button
      key={key}
      type="button"
      aria-pressed={on}
      onClick={onClick}
      className={`flex h-7 shrink-0 items-center gap-1.5 whitespace-nowrap rounded-full border px-3 text-[12.5px] transition-colors ${
        on ? "border-accent bg-accent/[0.12] font-medium text-fg" : "border-line text-muted hover:border-fg/20 hover:text-fg"
      }`}
    >
      {label}
      {n !== undefined && <span className="tabular-nums text-[11.5px] opacity-70">{n}</span>}
    </button>
  );
  const REGIONS_SHOWN = 8;
  const regionList = allRegions ? regionOptions : regionOptions.slice(0, REGIONS_SHOWN);
  if (!allRegions && regionOn !== "all" && !regionList.some(([k]) => k === regionOn)) regionList.push(regionOptions.find(([k]) => k === regionOn)!);

  return (
    <>
      <PageHeader title={t("loc.title")} subtitle={t("loc.subtitle")}>
        <button className="btn-ghost" disabled={!status?.running || testNames.length === 0} onClick={() => runTest(testNames).catch(toast.fail)}>
          <RefreshCw size={13} /> {filtered ? t("loc.testN", { n: testNames.length }) : t("loc.test")}
        </button>
        <button className="btn-ghost" onClick={() => setDialog("import")}>
          <ClipboardPaste size={13} /> {t("loc.add")}
        </button>
      </PageHeader>
      <div ref={listRef} className="flex-1 space-y-5 overflow-y-auto px-10 pb-10">
        {selected === "DIRECT" && members.length > 0 && (
          <div className="card flex items-center gap-3 border-l-[3px] border-accent p-4 text-[13px]" role="status">
            <div className="min-w-0 flex-1">
              <div className="font-medium">{t("loc.directNow")}</div>
              <div className="mt-0.5 text-[12px] text-muted">{t("loc.directNowHint")}</div>
            </div>
          </div>
        )}
        {current && curPlace && (
          <div className="card flex flex-wrap items-center gap-x-4 gap-y-2 border-l-[3px] border-accent px-5 py-4" data-current-card>
            <span className="shrink-0 rounded-full bg-accent px-2 py-px text-[11px] font-medium text-bg">{t("loc.current")}</span>
            <Flag code={curPlace.code} size={24} />
            <div className="min-w-0 flex-1">
              <div className="truncate text-[14px] font-semibold">
                {curPlace.place} · {curPlace.nick || curPlace.label}
              </div>
              {viaGroup && <div className="truncate text-[12px] text-muted">{t("loc.currentVia", { chain: [...path, current].join(" → ") })}</div>}
            </div>
            <div className={`shrink-0 text-right text-[12.5px] tabular-nums ${delayStale(curDelay?.at) ? "text-muted/60" : curFail ? "text-bad" : "text-fg"}`}>
              {curFail ? curFail.label : curDelay?.ms ? `${curDelay.ms} ms` : <span className="text-muted">{t("loc.notTested")}</span>}
              {curDelay?.at && (curDelay.ms || curDelay.error) && <span className="block text-[11px] text-muted/70">{ago(curDelay.at, t)}</span>}
            </div>
            {cur && (
              <button className="btn-ghost h-8 shrink-0 px-2.5 text-[12.5px]" onClick={locate}>
                <Crosshair size={13} /> {t("loc.locate")}
              </button>
            )}
          </div>
        )}
        {auto && (
          <button
            onClick={() => choose(auto)}
            className={`card flex w-full items-center gap-4 p-5 text-left transition-all ${selected === auto ? "shadow-[0_0_0_1.5px_rgb(var(--accent))]" : "hover:shadow-[0_0_0_1px_rgb(var(--accent2)/0.4)]"}`}
          >
            <span className="flex h-10 w-10 items-center justify-center rounded-full bg-soft/30 text-accent">
              <Sparkles size={18} />
            </span>
            <div className="min-w-0 flex-1">
              <div className="text-[15px] font-semibold">{t("home.auto")}</div>
              <div className="text-[12px] text-muted">{t("loc.autoBody")}</div>
            </div>
            {selected === auto && (
              <span className="flex h-5 w-5 items-center justify-center rounded-full bg-accent text-bg">
                <Check size={12} strokeWidth={3} />
              </span>
            )}
          </button>
        )}
        {subGroups.map((name) => {
          const g = status?.groups?.find((x) => x.name === name);
          const using = g?.now || g?.selected;
          const on = selected === name;
          return (
            <button
              key={name}
              data-group-choice={name}
              onClick={() => choose(name)}
              className={`card flex w-full items-center gap-4 px-5 py-3.5 text-left transition-all ${on ? "shadow-[0_0_0_1.5px_rgb(var(--accent))]" : "hover:shadow-[0_0_0_1px_rgb(var(--accent2)/0.4)]"}`}
            >
              <span className="flex h-8 w-8 items-center justify-center rounded-full bg-fg/[0.06] text-muted">
                <Layers size={15} />
              </span>
              <div className="min-w-0 flex-1">
                <div className="truncate text-[14px] font-medium">{name}</div>
                <div className="truncate text-[12px] text-muted">
                  {t("loc.groupChoice")}
                  {using && ` · ${t("loc.groupUsing", { name: nicks[using] || using })}`}
                </div>
              </div>
              {on && (
                <span className="flex h-5 w-5 items-center justify-center rounded-full bg-accent text-bg">
                  <Check size={12} strokeWidth={3} />
                </span>
              )}
            </button>
          );
        })}
        {members.length > 0 && (
          <div className="space-y-2.5" data-filters>
            <div className="relative">
              <Search size={14} className="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-muted" />
              <input
                className="field h-9 w-full pl-9 pr-9 text-[13px]"
                placeholder={t("loc.search")}
                value={q}
                onChange={(e) => setQ(e.target.value)}
                onKeyDown={(e) => e.key === "Escape" && setQ("")}
                aria-label={t("loc.search")}
              />
              {q && (
                <button
                  className="absolute right-2 top-1/2 -translate-y-1/2 rounded p-1 text-muted hover:text-fg"
                  onClick={() => setQ("")}
                  aria-label={t("loc.clearSearch")}
                >
                  <X size={13} />
                </button>
              )}
            </div>
            {srcOptions.length > 1 && (
              <div className="flex flex-wrap items-center gap-1.5" role="group" aria-label={t("loc.filterSource")}>
                <span className="w-11 shrink-0 text-[12px] text-muted">{t("loc.filterSource")}</span>
                {chip(srcOn === "all", t("loc.all"), undefined, () => pickSrc("all"), "all")}
                {srcOptions.map(([k, label]) => chip(srcOn === k, label, srcCounts.get(k) ?? 0, () => pickSrc(srcOn === k ? "all" : k), k))}
              </div>
            )}
            {regionOptions.length > 1 && (
              <div className="flex flex-wrap items-center gap-1.5" role="group" aria-label={t("loc.filterRegion")}>
                <span className="w-11 shrink-0 text-[12px] text-muted">{t("loc.filterRegion")}</span>
                {chip(regionOn === "all", t("loc.all"), undefined, () => pickRegion("all"), "all")}
                {regionList.map(([k, label]) =>
                  chip(
                    regionOn === k,
                    <>
                      {k !== UNKNOWN && <Flag code={k} size={14} />}
                      {label}
                    </>,
                    regionCounts.get(k) ?? 0,
                    () => pickRegion(regionOn === k ? "all" : k),
                    k,
                  ),
                )}
                {regionOptions.length > REGIONS_SHOWN && (
                  <button className="h-7 px-2 text-[12.5px] text-accent2 hover:underline" onClick={() => setAllRegions((v) => !v)}>
                    {allRegions ? t("loc.fewer") : t("loc.moreRegions", { n: regionOptions.length - REGIONS_SHOWN })}
                  </button>
                )}
              </div>
            )}
            <div className="flex flex-wrap items-center gap-x-5 gap-y-2 pt-1">
              <div className="flex items-center gap-2">
                <span className="text-[12px] text-muted">{t("loc.group")}</span>
                <Segmented
                  value={by}
                  options={[
                    { value: "place" as const, label: t("loc.byPlace") },
                    { value: "sub" as const, label: t("loc.bySub") },
                    { value: "none" as const, label: t("loc.noGroup") },
                  ]}
                  onChange={pickBy}
                />
              </div>
              <div className="flex items-center gap-2">
                <span className="text-[12px] text-muted">{t("loc.sort")}</span>
                <Segmented
                  value={sort}
                  options={[
                    { value: "default" as const, label: t("loc.sortDefault") },
                    { value: "speed" as const, label: t("loc.sortSpeed") },
                  ]}
                  onChange={pickSort}
                />
              </div>
              <div className="ml-auto flex items-center gap-3 text-[12px] text-muted" data-shown>
                <span className="tabular-nums">{t("loc.shown", { n: rows.length, total: all.length })}</span>
                {filtered && (
                  <button className="text-accent2 hover:underline" onClick={clear}>
                    {t("loc.clear")}
                  </button>
                )}
              </div>
            </div>
          </div>
        )}
        {members.length > 0 && rows.length === 0 && (
          <div className="card flex flex-col items-center gap-2 p-8 text-center text-[13px]">
            <p className="text-muted">{t("loc.noMatch")}</p>
            <button className="btn-ghost" onClick={clear}>
              {t("loc.clear")}
            </button>
          </div>
        )}
        {sections.map(([key, s]) => {
          const id = `${by}:${key}`;
          const closed = !!key && folded.has(id);
          return (
            // content-visibility: sections off screen are not laid out, so
            // hundreds of lines scroll and filter smoothly.
            <section key={id} style={{ contentVisibility: "auto", containIntrinsicSize: `auto ${closed ? 28 : 40 + s.rows.length * 64}px` }}>
              {key && (
                <h2 className="mb-2">
                  <button
                    className="flex items-center gap-2 text-[13px] font-medium text-muted hover:text-fg"
                    aria-expanded={!closed}
                    onClick={() => fold(id, !closed)}
                  >
                    <ChevronDown size={14} className={`transition-transform ${closed ? "-rotate-90" : ""}`} />
                    {s.code && <Flag code={s.code} size={14} />}
                    {s.label}
                    <span className="text-[12px] font-normal tabular-nums">{s.rows.length}</span>
                  </button>
                </h2>
              )}
              {!closed && <div className="card divide-y divide-line/70 overflow-hidden">{s.rows.map((r) => row(r))}</div>}
            </section>
          );
        })}
        {members.length === 0 && subGroups.length === 0 && (
          <div className="card flex flex-col items-center gap-3 p-10 text-center">
            <p className="text-muted">{t("home.welcomeBody")}</p>
            <div className="flex gap-2">
              <button className="btn-primary" onClick={() => setDialog("import")}>
                <ClipboardPaste size={13} /> {t("home.pasteLink")}
              </button>
              <button className="btn-ghost" onClick={() => setDialog("sub")}>
                <Rss size={13} /> {t("home.addSub")}
              </button>
            </div>
          </div>
        )}
      </div>
      {dialog === "import" && (
        <ImportDialog
          onClose={() => setDialog(undefined)}
          onDone={() => (setDialog(undefined), refresh())}
          onSubscribe={(u) => (setSubURL(u), setDialog("sub"))}
        />
      )}
      {dialog === "sub" && (
        <AddSubscriptionDialog
          initialURL={subURL}
          onClose={() => (setDialog(undefined), setSubURL(""))}
          onDone={() => (setDialog(undefined), setSubURL(""), refresh())}
        />
      )}
    </>
  );
}

function count<T>(list: T[], key: (x: T) => string): Map<string, number> {
  const m = new Map<string, number>();
  for (const x of list) m.set(key(x), (m.get(key(x)) ?? 0) + 1);
  return m;
}
