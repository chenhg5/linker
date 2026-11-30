import { useState } from "react";
import { ArrowDown, ArrowUp, Check, ChevronRight, ClipboardPaste, Loader2, Power, RefreshCw, Rss, X } from "lucide-react";
import { api, type SiteResult } from "../api";
import { goTo, useApp } from "../state";
import { useT } from "../i18n";
import { bytes, speed } from "../format";
import { placeOf, qualityOf } from "../region";
import { autoMember, currentNode, mainGroup } from "../simple";
import { useToast } from "../components/ui";
import { Flag } from "../components/Flag";
import { AddSubscriptionDialog, ImportDialog } from "../components/dialogs";

export default function Home() {
  const { status, refresh, traffic, delays, regions } = useApp();
  const { t, lang } = useT();
  const toast = useToast();
  const zh = lang === "zh";
  const [busy, setBusy] = useState(false);
  const [dialog, setDialog] = useState<"import" | "sub">();
  if (!status) return null;
  const on = status.running;
  const node = currentNode(status);
  const group = mainGroup(status);
  const isAuto = group && autoMember(status) === group.selected;
  const place = node ? placeOf(node, zh, regions[node]?.country, regions[node]?.city) : undefined;
  const d = node ? delays[node] : undefined;
  const q = qualityOf(d?.ms, d?.error);

  const toggle = async () => {
    setBusy(true);
    try {
      if (on) {
        await api.stop();
        toast.ok(t("home.offToast"));
      } else {
        const ch = await api.start(true);
        const proxied = !ch.warnings?.some((w) => w.startsWith("system proxy"));
        toast.ok(proxied ? t("home.onToast") : t("ov.startedNoProxy", { addr: status.listen }));
      }
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(false);
      refresh();
    }
  };

  const setMode = async (m: string) => {
    try {
      await api.setMode(m);
      refresh();
    } catch (e) {
      toast.fail(e);
    }
  };

  if (status.nodes === 0) {
    return (
      <div className="flex flex-1 flex-col items-center justify-center px-10 pb-16 text-center">
        <div className="drag absolute inset-x-0 top-0 h-10" />
        <div className="flex h-20 w-20 items-center justify-center rounded-full bg-soft/30 text-accent">
          <Power size={34} strokeWidth={2.2} />
        </div>
        <h1 className="mt-6 text-[26px] font-semibold tracking-tight">{t("home.welcome")}</h1>
        <p className="mt-2 max-w-md text-[14px] leading-relaxed text-muted">{t("home.welcomeBody")}</p>
        <div className="mt-8 flex gap-3">
          <button className="btn-primary h-10 px-5 text-[14px]" onClick={() => setDialog("import")}>
            <ClipboardPaste size={15} /> {t("home.pasteLink")}
          </button>
          <button className="btn-ghost h-10 px-5 text-[14px]" onClick={() => setDialog("sub")}>
            <Rss size={15} /> {t("home.addSub")}
          </button>
        </div>
        <p className="mt-6 text-[12px] text-muted">{t("home.welcomeHint")}</p>
        {dialog === "import" && <ImportDialog onClose={() => setDialog(undefined)} onDone={() => (setDialog(undefined), refresh())} />}
        {dialog === "sub" && <AddSubscriptionDialog onClose={() => setDialog(undefined)} onDone={() => (setDialog(undefined), refresh())} />}
      </div>
    );
  }

  const qualityText = { great: t("q.great"), ok: t("q.ok"), slow: t("q.slow"), down: t("q.down"), unknown: t("q.unknown") }[q];
  const qualityTone = { great: "text-good", ok: "text-warn", slow: "text-bad", down: "text-bad", unknown: "text-muted" }[q];
  const modes = [
    { id: "rule", title: t("home.mode.smart"), body: t("home.mode.smartBody") },
    { id: "global", title: t("home.mode.all"), body: t("home.mode.allBody") },
    { id: "direct", title: t("home.mode.pause"), body: t("home.mode.pauseBody") },
  ];

  return (
    <div className="flex-1 overflow-y-auto">
      <div className="drag h-10" />
      <div className="mx-auto w-full max-w-[880px] px-10 pb-12">
        {/* Connect */}
        <section className="flex flex-col items-center pt-6 text-center">
          <button
            onClick={toggle}
            disabled={busy}
            aria-label={on ? t("home.disconnect") : t("home.connect")}
            className={`group relative flex h-36 w-36 items-center justify-center rounded-full transition-all duration-500 active:scale-[0.97] ${
              on ? "bg-accent text-bg shadow-[0_24px_60px_-20px_rgb(var(--accent)/0.55)]" : "bg-panel text-accent shadow-card hover:shadow-[0_0_0_1px_rgb(var(--accent2)/0.6)]"
            }`}
          >
            {on && <span className="absolute inset-[-10px] rounded-full border border-accent/15" />}
            {on && <span className="absolute inset-[-22px] rounded-full border border-accent/[0.07]" />}
            {busy ? <Loader2 size={44} className="animate-spin" /> : <Power size={46} strokeWidth={2} />}
          </button>
          <h1 className="mt-7 text-[28px] font-semibold tracking-tight">{on ? t("home.connected") : t("home.notConnected")}</h1>
          <p className="mt-1.5 flex items-center justify-center gap-1.5 text-[14px] text-muted">
            {on && place && <Flag code={place.code} size={16} />}
            {on
              ? place
                ? t("home.using", { place: isAuto ? t("home.autoPlace", { place: place.place }) : place.place })
                : t("home.usingUnknown")
              : t("home.tapToConnect")}
          </p>
          {on && <p className={`mt-1 text-[13px] font-medium ${qualityTone}`}>{qualityText}{d?.ms ? ` · ${d.ms} ms` : ""}</p>}
        </section>

        {/* Location + usage */}
        <div className="mt-10 grid gap-4 md:grid-cols-2">
          <button onClick={() => goTo("locations")} className="card flex items-center gap-4 p-5 text-left transition-shadow hover:shadow-[0_0_0_1px_rgb(var(--accent2)/0.5)]">
            <Flag code={place?.code} size={36} />
            <div className="min-w-0 flex-1">
              <div className="text-[12px] text-muted">{t("home.location")}</div>
              <div className="truncate text-[16px] font-semibold">{isAuto ? t("home.auto") : place?.place ?? "—"}</div>
              <div className="truncate text-[12px] text-muted">
                {(node && status.nicknames?.[node]) || place?.label}
                {place && !isAuto ? ` · ${place.measured ? t("loc.measured") : t("loc.guessed")}` : ""}
              </div>
            </div>
            <span className="flex items-center gap-0.5 text-[13px] text-accent2">
              {t("home.change")} <ChevronRight size={15} />
            </span>
          </button>
          <div className="card flex items-center gap-6 p-5">
            <div>
              <div className="flex items-center gap-1 text-[12px] text-muted">
                <ArrowDown size={12} /> {t("ov.download")}
              </div>
              <div className="mt-0.5 font-mono text-[18px] font-semibold tabular-nums">{on && traffic ? speed(traffic.down_bps) : "—"}</div>
            </div>
            <div>
              <div className="flex items-center gap-1 text-[12px] text-muted">
                <ArrowUp size={12} /> {t("ov.upload")}
              </div>
              <div className="mt-0.5 font-mono text-[18px] font-semibold tabular-nums">{on && traffic ? speed(traffic.up_bps) : "—"}</div>
            </div>
            <div className="ml-auto text-right">
              <div className="text-[12px] text-muted">{t("home.used")}</div>
              <div className="mt-0.5 font-mono text-[18px] font-semibold tabular-nums">{traffic ? bytes(traffic.down_total + traffic.up_total) : "—"}</div>
            </div>
          </div>
        </div>

        {/* Mode in plain words */}
        <section className="mt-8">
          <h2 className="mb-3 text-[13px] font-medium text-muted">{t("home.how")}</h2>
          <div className="grid gap-3 md:grid-cols-3">
            {modes.map((m) => {
              const active = status.mode === m.id;
              return (
                <button
                  key={m.id}
                  onClick={() => setMode(m.id)}
                  className={`card p-4 text-left transition-all ${active ? "shadow-[0_0_0_1.5px_rgb(var(--accent))]" : "hover:shadow-[0_0_0_1px_rgb(var(--accent2)/0.4)]"}`}
                >
                  <div className="flex items-center justify-between">
                    <span className="text-[14px] font-semibold">{m.title}</span>
                    {active && (
                      <span className="flex h-5 w-5 items-center justify-center rounded-full bg-accent text-bg">
                        <Check size={12} strokeWidth={3} />
                      </span>
                    )}
                  </div>
                  <p className="mt-1.5 text-[12px] leading-relaxed text-muted">{m.body}</p>
                </button>
              );
            })}
          </div>
        </section>

        <SiteCheck on={on} />
      </div>
    </div>
  );
}

function SiteCheck({ on }: { on: boolean }) {
  const { t } = useT();
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const [res, setRes] = useState<SiteResult[]>();
  const names = ["Google", "YouTube", "ChatGPT", "GitHub", "Netflix", "百度"];
  const run = async () => {
    setBusy(true);
    try {
      setRes(await api.checkSites());
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(false);
    }
  };
  return (
    <section className="mt-8">
      <div className="mb-3 flex items-center justify-between">
        <h2 className="text-[13px] font-medium text-muted">{t("home.sites")}</h2>
        <button className="btn-ghost" disabled={!on || busy} onClick={run}>
          <RefreshCw size={13} className={busy ? "animate-spin" : ""} /> {t("home.checkNow")}
        </button>
      </div>
      <div className="grid grid-cols-2 gap-3 md:grid-cols-3">
        {(res ?? names.map((n) => ({ name: n }) as Partial<SiteResult>)).map((r) => (
          <div key={r.name} className="card flex items-center gap-3 px-4 py-3">
            <span className="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg bg-soft/25 text-[13px] font-semibold text-accent">{r.name?.[0]}</span>
            <div className="min-w-0 flex-1">
              <div className="truncate text-[14px] font-medium">{r.name}</div>
              <div className="truncate text-[12px] text-muted">
                {r.ok === undefined ? (on ? t("home.notChecked") : t("home.turnOnFirst")) : r.ok ? t("home.opens", { ms: r.ms ?? 0 }) : t("home.cannotOpen")}
              </div>
            </div>
            {r.ok !== undefined &&
              (r.ok ? (
                <span className="flex h-6 w-6 items-center justify-center rounded-full bg-good/15 text-good">
                  <Check size={14} strokeWidth={3} />
                </span>
              ) : (
                <span className="flex h-6 w-6 items-center justify-center rounded-full bg-bad/15 text-bad">
                  <X size={14} strokeWidth={3} />
                </span>
              ))}
          </div>
        ))}
      </div>
    </section>
  );
}
