import { useMemo, useState } from "react";
import { Check, ClipboardPaste, FileCode2, Loader2, Pencil, RefreshCw, Rss, Search, Sparkles } from "lucide-react";
import { api } from "../api";
import { useApp } from "../state";
import { useT } from "../i18n";
import { placeOf, qualityOf, type Quality } from "../region";
import { autoMember, mainGroup } from "../simple";
import { PageHeader, Segmented, usePoll, useToast } from "../components/ui";
import { Flag } from "../components/Flag";
import { AddSubscriptionDialog, ClashDialog, ImportDialog } from "../components/dialogs";

function Bars({ q }: { q: Quality }) {
  const n = { great: 3, ok: 2, slow: 1, down: 0, unknown: 0 }[q];
  const tone = { great: "bg-good", ok: "bg-warn", slow: "bg-bad", down: "bg-bad", unknown: "bg-fg/20" }[q];
  return (
    <span className="flex items-end gap-[3px]" aria-hidden>
      {[1, 2, 3].map((i) => (
        <span key={i} className={`w-[4px] rounded-full ${i <= n ? tone : "bg-fg/15"}`} style={{ height: 5 + i * 4 }} />
      ))}
    </span>
  );
}

export default function Locations() {
  const { status, refresh, delays, runTest, testing, regions } = useApp();
  const { t, lang } = useT();
  const toast = useToast();
  const zh = lang === "zh";
  const [q, setQ] = useState("");
  const [dialog, setDialog] = useState<"import" | "sub" | "clash">();
  const [clashText, setClashText] = useState("");
  const [subURL, setSubURL] = useState("");
  const group = mainGroup(status);
  const auto = autoMember(status);
  const members = useMemo(() => (group?.members ?? []).filter((m) => m !== auto && m !== "DIRECT" && m !== "REJECT"), [group, auto]);

  const nicks = status?.nicknames ?? {};
  const [editing, setEditing] = useState<string>();
  const [draft, setDraft] = useState("");
  const rows = members
    .map((m) => ({ name: m, nick: nicks[m], ...placeOf(m, zh, regions[m]?.country, regions[m]?.city) }))
    .filter((r) => !q.trim() || `${r.place} ${r.label} ${r.nick ?? ""} ${regions[r.name]?.ip ?? ""}`.toLowerCase().includes(q.trim().toLowerCase()));

  // The field starts with the name people see, so they can edit it; saving
  // the original name (or an empty field) means "no nickname".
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
  // Group by place, by subscription or not at all; sort as listed or by
  // speed. Both are remembered on this device.
  const stored = (key: string, allowed: string[], fallback: string) => {
    try {
      const v = localStorage.getItem(key);
      return v && allowed.includes(v) ? v : fallback;
    } catch {
      return fallback;
    }
  };
  const remember = (key: string, v: string) => {
    try {
      localStorage.setItem(key, v);
    } catch {
      /* fine without it */
    }
  };
  const [by, setBy] = useState(() => stored("linker.loc.by", ["place", "sub", "none"], "place") as "place" | "sub" | "none");
  const [sort, setSort] = useState(() => stored("linker.loc.sort", ["default", "speed"], "default") as "default" | "speed");
  const [searching, setSearching] = useState(false);
  const pickBy = (v: "place" | "sub" | "none") => (setBy(v), remember("linker.loc.by", v));
  const pickSort = (v: "default" | "speed") => (setSort(v), remember("linker.loc.sort", v));
  // Speed order: fastest first, then untested, then unreachable.
  const speedOf = (name: string) => {
    const d = delays[name];
    return d?.error ? 1e9 : d?.ms ?? 1e8;
  };
  if (sort === "speed") rows.sort((a, b) => speedOf(a.name) - speedOf(b.name));
  const sources = usePoll(api.nodes, 30000).data?.nodes;
  const sourceOf = (name: string) => {
    const src = sources?.find((n) => n.name === name)?.source ?? "profile";
    return src.startsWith("subscription:") ? src.slice("subscription:".length) : t("loc.manual");
  };
  const keyOf = (r: { name: string; place: string }) => (by === "sub" ? sourceOf(r.name) : by === "place" ? r.place : "");
  const places = [...new Set(rows.map(keyOf))];
  if (by === "sub" && sort === "default") places.sort((a, b) => (a === t("loc.manual") ? 1 : b === t("loc.manual") ? -1 : a.localeCompare(b)));

  const choose = async (m: string) => {
    if (!group || group.selected === m) return;
    try {
      await api.select(group.name, m);
      refresh();
      toast.ok(t("loc.switched", { place: m === auto ? t("home.auto") : placeOf(m, zh, regions[m]?.country, regions[m]?.city).place }));
    } catch (e) {
      toast.fail(e);
    }
  };

  // A plain function, not a component: an inner component would remount on
  // every render and the nickname field would lose focus while typing.
  const row = ({ name, nick, code, place, label, measured }: { name: string; nick?: string; code: string; place: string; label: string; measured: boolean }) => {
    const d = delays[name];
    const qu = qualityOf(d?.ms, d?.error);
    const active = group?.selected === name;
    const ip = measured ? regions[name]?.ip : undefined;
    return (
      <div
        key={name}
        role="button"
        tabIndex={0}
        onClick={() => editing !== name && choose(name)}
        onKeyDown={(e) => e.key === "Enter" && editing !== name && choose(name)}
        className={`group flex w-full cursor-pointer items-center gap-4 px-5 py-3.5 text-left transition-colors ${active ? "bg-soft/20" : "hover:bg-fg/[0.03]"}`}
      >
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
            {nick && <span> · {label}</span>}
          </div>
        </div>
        {testing.has(name) ? <Loader2 size={14} className="animate-spin text-muted" /> : <Bars q={qu} />}
        <span className="w-14 text-right text-[12px] tabular-nums text-muted">{d?.error ? t("q.down") : d?.ms ? `${d.ms} ms` : ""}</span>
        <span className={`flex h-5 w-5 items-center justify-center rounded-full ${active ? "bg-accent text-bg" : ""}`}>{active && <Check size={12} strokeWidth={3} />}</span>
      </div>
    );
  };

  return (
    <>
      <PageHeader title={t("loc.title")} subtitle={t("loc.subtitle")}>
        <button className="btn-ghost" disabled={!status?.running} onClick={() => runTest(members).catch(toast.fail)}>
          <RefreshCw size={13} /> {t("loc.test")}
        </button>
        <button className="btn-ghost" onClick={() => setDialog("import")}>
          <ClipboardPaste size={13} /> {t("loc.add")}
        </button>
        <button className="btn-ghost" onClick={() => setDialog("clash")}>
          <FileCode2 size={13} /> {t("loc.clash")}
        </button>
      </PageHeader>
      <div className="flex-1 space-y-5 overflow-y-auto px-10 pb-10">
        {group?.selected === "DIRECT" && members.length > 0 && (
          <div className="card flex items-center gap-3 border-l-[3px] border-accent p-4 text-[13px]" role="status">
            <div className="min-w-0 flex-1">
              <div className="font-medium">{t("loc.directNow")}</div>
              <div className="mt-0.5 text-[12px] text-muted">{t("loc.directNowHint")}</div>
            </div>
          </div>
        )}
        {auto && (
          <button
            onClick={() => choose(auto)}
            className={`card flex w-full items-center gap-4 p-5 text-left transition-all ${group?.selected === auto ? "shadow-[0_0_0_1.5px_rgb(var(--accent))]" : "hover:shadow-[0_0_0_1px_rgb(var(--accent2)/0.4)]"}`}
          >
            <span className="flex h-10 w-10 items-center justify-center rounded-full bg-soft/30 text-accent">
              <Sparkles size={18} />
            </span>
            <div className="min-w-0 flex-1">
              <div className="text-[15px] font-semibold">{t("home.auto")}</div>
              <div className="text-[12px] text-muted">{t("loc.autoBody")}</div>
            </div>
            {group?.selected === auto && (
              <span className="flex h-5 w-5 items-center justify-center rounded-full bg-accent text-bg">
                <Check size={12} strokeWidth={3} />
              </span>
            )}
          </button>
        )}
        <div className="flex flex-wrap items-center gap-x-5 gap-y-2">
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
          <div className="ml-auto flex items-center">
            {searching || q ? (
              <div className="relative">
                <Search size={13} className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-muted" />
                <input
                  autoFocus
                  className="field h-8 w-48 pl-8 text-[13px]"
                  placeholder={t("loc.search")}
                  value={q}
                  onChange={(e) => setQ(e.target.value)}
                  onBlur={() => !q && setSearching(false)}
                  onKeyDown={(e) => e.key === "Escape" && (setQ(""), setSearching(false))}
                  aria-label={t("loc.search")}
                />
              </div>
            ) : (
              <button className="btn-ghost h-8 px-2.5" onClick={() => setSearching(true)} aria-label={t("loc.search")} title={t("loc.search")}>
                <Search size={14} />
              </button>
            )}
          </div>
        </div>
        {places.map((p) => (
          <section key={p || "all"}>
            {p && (
              <h2 className="mb-2 flex items-baseline gap-2 text-[13px] font-medium text-muted">
                {p}
                <span className="text-[12px] font-normal tabular-nums">{rows.filter((r) => keyOf(r) === p).length}</span>
              </h2>
            )}
            <div className="card divide-y divide-line/70 overflow-hidden">
              {rows.filter((r) => keyOf(r) === p).map((r) => row(r))}
            </div>
          </section>
        ))}
        {members.length === 0 && (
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
      {dialog === "import" && <ImportDialog onClose={() => setDialog(undefined)} onDone={() => (setDialog(undefined), refresh())} onSubscribe={(u) => (setSubURL(u), setDialog("sub"))} onClash={(x) => (setClashText(x), setDialog("clash"))} />}
      {dialog === "sub" && <AddSubscriptionDialog initialURL={subURL} onClose={() => (setDialog(undefined), setSubURL(""))} onDone={() => (setDialog(undefined), setSubURL(""), refresh())} />}
      {dialog === "clash" && <ClashDialog initialText={clashText} onClose={() => (setDialog(undefined), setClashText(""))} onDone={() => (setDialog(undefined), setClashText(""), refresh())} />}
    </>
  );
}
