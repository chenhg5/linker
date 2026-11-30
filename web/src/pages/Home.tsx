import { useCallback, useEffect, useState } from "react";
import { ArrowDown, ArrowUp, ChevronRight, ClipboardPaste, Loader2, Power, RefreshCw, Rss, Stethoscope } from "lucide-react";
import { api, type Diagnosis, type Probe } from "../api";
import { goTo, useApp } from "../state";
import { useT } from "../i18n";
import { bytes, speed } from "../format";
import { placeOf, qualityOf } from "../region";
import { autoMember, currentNode, mainGroup } from "../simple";
import { Segmented, usePoll, useToast } from "../components/ui";
import { Spark } from "../components/Spark";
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
    { value: "rule", label: t("home.mode.smart"), body: t("home.mode.smartBody") },
    { value: "global", label: t("home.mode.all"), body: t("home.mode.allBody") },
    { value: "direct", label: t("home.mode.pause"), body: t("home.mode.pauseBody") },
  ];
  const mode = modes.find((m) => m.value === status.mode) ?? modes[0];

  return (
    <div className="flex-1 overflow-y-auto">
      <div className="drag h-10" />
      <div className="mx-auto w-full max-w-[920px] space-y-4 px-10 pb-12">
        {/* Connection and live traffic */}
        <section className="card p-6">
          <div className="flex items-center gap-6">
            <button
              onClick={toggle}
              disabled={busy}
              aria-label={on ? t("home.disconnect") : t("home.connect")}
              className={`relative flex h-24 w-24 shrink-0 items-center justify-center rounded-full transition-all duration-500 active:scale-[0.97] ${
                on ? "bg-accent text-bg shadow-[0_18px_44px_-16px_rgb(var(--accent)/0.6)]" : "bg-fg/[0.05] text-accent hover:shadow-[0_0_0_1px_rgb(var(--accent2)/0.6)]"
              }`}
            >
              {on && <span className="absolute inset-[-8px] rounded-full border border-accent/15" />}
              {busy ? <Loader2 size={34} className="animate-spin" /> : <Power size={36} strokeWidth={2} />}
            </button>
            <div className="min-w-0 flex-1">
              <h1 className="text-[26px] font-semibold tracking-tight">{on ? t("home.connected") : t("home.notConnected")}</h1>
              <p className="mt-1 flex items-center gap-1.5 text-[14px] text-muted">
                {on && place && <Flag code={place.code} size={16} />}
                <span className="truncate">
                  {on
                    ? place
                      ? t("home.using", { place: isAuto ? t("home.autoPlace", { place: place.place }) : place.place })
                      : t("home.usingUnknown")
                    : t("home.tapToConnect")}
                </span>
              </p>
              {on && <p className={`mt-0.5 text-[13px] font-medium ${qualityTone}`}>{qualityText}{d?.ms ? ` · ${d.ms} ms` : ""}</p>}
            </div>
          </div>
          <div className="mt-6 grid grid-cols-[auto_auto_1fr] items-end gap-x-8 border-t border-line/70 pt-5">
            <div>
              <div className="flex items-center gap-1 text-[12px] text-muted">
                <ArrowUp size={12} /> {t("ov.upload")}
              </div>
              <div className="mt-0.5 font-mono text-[22px] font-semibold tabular-nums">{on && traffic ? speed(traffic.up_bps) : "—"}</div>
              <div className="font-mono text-[11px] tabular-nums text-muted">{traffic ? bytes(traffic.up_total) : ""}</div>
            </div>
            <div>
              <div className="flex items-center gap-1 text-[12px] text-muted">
                <ArrowDown size={12} /> {t("ov.download")}
              </div>
              <div className="mt-0.5 font-mono text-[22px] font-semibold tabular-nums">{on && traffic ? speed(traffic.down_bps) : "—"}</div>
              <div className="font-mono text-[11px] tabular-nums text-muted">{traffic ? bytes(traffic.down_total) : ""}</div>
            </div>
            <div className="min-w-0">
              <Spark history={on ? traffic?.history ?? [] : []} height={72} id="home-spark" />
              <div className="mt-1 text-right text-[11px] text-muted">{on && traffic ? t("home.conns", { n: traffic.connections }) : ""}</div>
            </div>
          </div>
        </section>

        <NetCheck on={on} />

        {/* Location and mode */}
        <div className="grid gap-4 md:grid-cols-2">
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
          <div className="card p-5">
            <div className="text-[12px] text-muted">{t("home.how")}</div>
            <div className="mt-2">
              <Segmented value={mode.value} options={modes} onChange={setMode} />
            </div>
            <p className="mt-2.5 text-[12px] leading-relaxed text-muted">{mode.body}</p>
          </div>
        </div>

        <Stats />
      </div>
    </div>
  );
}

// Stats: subscriptions, nodes, countries and apps at a glance.
function Stats() {
  const { status, regions } = useApp();
  const { t, lang } = useT();
  const zh = lang === "zh";
  const subs = usePoll(api.subscriptions, 30000).data;
  const apps = usePoll(api.apps, 10000).data?.apps.filter((a) => !a.background);
  const group = mainGroup(status);
  const nodes = (group?.members ?? []).filter((m) => m !== "DIRECT" && m !== "REJECT" && !status?.groups?.some((g) => g.name === m));
  const counts = new Map<string, number>();
  let unknown = 0;
  for (const n of nodes) {
    const c = regions[n]?.country?.toUpperCase();
    if (c) counts.set(c, (counts.get(c) ?? 0) + 1);
    else unknown++;
  }
  const countries = [...counts.entries()].sort((a, b) => b[1] - a[1]);
  const tiles = [
    { label: t("home.stat.subs"), value: subs?.length ?? "—", page: "subscriptions" },
    { label: t("home.stat.nodes"), value: status?.nodes ?? nodes.length, page: "locations" },
    { label: t("home.stat.countries"), value: countries.length, page: "locations" },
    { label: t("home.stat.apps"), value: apps?.length ?? "—", page: "apps" },
  ];
  return (
    <section className="card p-5">
      <h2 className="text-[13px] font-medium text-muted">{t("home.stats")}</h2>
      <div className="mt-3 grid grid-cols-2 gap-3 md:grid-cols-4">
        {tiles.map((x) => (
          <button key={x.label} onClick={() => goTo(x.page)} className="rounded-lg bg-fg/[0.035] px-4 py-3 text-left transition-colors hover:bg-fg/[0.06]">
            <div className="font-mono text-[24px] font-semibold tabular-nums">{x.value}</div>
            <div className="text-[12px] text-muted">{x.label}</div>
          </button>
        ))}
      </div>
      {countries.length > 0 && (
        <div className="mt-4 flex flex-wrap gap-2">
          {countries.map(([code, n]) => (
            <button
              key={code}
              onClick={() => goTo("locations")}
              className="flex items-center gap-1.5 rounded-full bg-fg/[0.04] py-1 pl-2 pr-3 text-[12px] transition-colors hover:bg-fg/[0.07]"
            >
              <Flag code={code} size={15} />
              <span>{placeOf(code, zh, code).place}</span>
              <span className="tabular-nums text-muted">{n}</span>
            </button>
          ))}
          {unknown > 0 && <span className="flex items-center rounded-full px-3 py-1 text-[12px] text-muted">{t("home.stat.unknown", { n: unknown })}</span>}
        </div>
      )}
    </section>
  );
}

// The last check survives leaving the page.
let lastCheck: Diagnosis | undefined;

// NetCheck tells whether slowness comes from this computer's own network
// (Wi-Fi, mobile data) or from the node, so people know what to change.
function NetCheck({ on }: { on: boolean }) {
  const { t } = useT();
  const [d, setD] = useState<Diagnosis | undefined>(lastCheck);
  const [busy, setBusy] = useState(false);
  const run = useCallback(async () => {
    setBusy(true);
    try {
      lastCheck = await api.diagnose();
      setD(lastCheck);
    } catch {
      /* the next run will try again */
    } finally {
      setBusy(false);
    }
  }, []);
  useEffect(() => {
    if (!on) return;
    const stale = !lastCheck || Date.now() - Date.parse(lastCheck.checked_at) > 60_000;
    if (stale) run();
    const id = setInterval(run, 90_000);
    return () => clearInterval(id);
  }, [on, run]);

  const tone = !d ? "text-muted" : d.verdict === "ok" || d.verdict === "off" ? "text-good" : d.verdict === "line" ? "text-warn" : "text-bad";
  const dot = !d ? "bg-fg/20" : d.verdict === "ok" || d.verdict === "off" ? "bg-good" : d.verdict === "line" ? "bg-warn" : "bg-bad";
  const stat = (label: string, p?: Probe) =>
    p && (
      <div className="min-w-0">
        <div className="text-[12px] text-muted">{label}</div>
        <div className={`font-mono text-[13px] tabular-nums ${p.bad ? "text-bad" : ""}`}>
          {p.avg_ms !== undefined ? `${p.avg_ms} ms` : "—"}
          <span className="text-muted"> · {t("net.jitter", { ms: p.jitter_ms ?? 0 })} · {t("net.lost", { n: p.lost, of: p.samples })}</span>
        </div>
      </div>
    );
  return (
    <section className="card flex items-start gap-3 px-5 py-4">
        <span className="mt-1 flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-soft/30 text-accent">
          <Stethoscope size={16} />
        </span>
        <div className="min-w-0 flex-1">
          <div className="flex items-center gap-2 text-[14px] font-semibold">
            <span className={`h-2 w-2 rounded-full ${dot}`} />
            <span className={tone}>{d ? t(`net.v.${d.verdict}`) : busy ? t("net.checking") : t("net.title")}</span>
            <button className="ml-1 flex items-center gap-1 whitespace-nowrap text-[12px] font-normal text-accent2 hover:underline disabled:opacity-50" onClick={run} disabled={busy}>
              <RefreshCw size={11} className={busy ? "animate-spin" : ""} /> {t("net.again")}
            </button>
          </div>
          <p className="mt-0.5 text-[12px] leading-relaxed text-muted">{d ? t(`net.vb.${d.verdict}`) : t("net.body")}</p>
          {d && (
            <div className="mt-3 flex flex-wrap gap-x-10 gap-y-2">
              {stat(t("net.local"), d.local)}
              {stat(t("net.line"), d.line)}
            </div>
          )}
        </div>
    </section>
  );
}
