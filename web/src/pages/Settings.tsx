import { useEffect, useState } from "react";
import { Loader2, Save } from "lucide-react";
import { api, type Settings as S } from "../api";
import { useApp } from "../state";
import { useT, type LangPref } from "../i18n";
import { PageHeader, Segmented, Switch, useToast } from "../components/ui";
import { accents, getAccent, getTheme, setAccent, setTheme, type Accent, type Theme } from "../theme";

function Row({ title, hint, children }: { title: string; hint: string; children: React.ReactNode }) {
  return (
    <div className="flex items-center justify-between gap-6 border-b border-line/60 px-5 py-3.5 last:border-0">
      <div className="min-w-0">
        <div className="font-medium">{title}</div>
        <div className="mt-0.5 text-[12px] text-muted">{hint}</div>
      </div>
      <div className="shrink-0">{children}</div>
    </div>
  );
}

export default function Settings() {
  const { refresh } = useApp();
  const { t, pref, setPref } = useT();
  const toast = useToast();
  const [orig, setOrig] = useState<S>();
  const [s, setS] = useState<S>();
  const [busy, setBusy] = useState(false);
  const [theme, setThemeState] = useState<Theme>(getTheme);
  const [accent, setAccentState] = useState<Accent>(getAccent);
  const load = () =>
    api.settings().then((x) => {
      setOrig(x);
      setS(x);
    }, toast.fail);
  useEffect(() => {
    load();
  }, []); // eslint-disable-line react-hooks/exhaustive-deps
  if (!s || !orig) return null;
  const dirty = JSON.stringify({ ...s, launch_at_login: undefined }) !== JSON.stringify({ ...orig, launch_at_login: undefined });

  const save = async (patch?: Partial<S>) => {
    setBusy(true);
    try {
      const body: S = { ...s, ...patch };
      if (!patch || !("launch_at_login" in patch)) delete body.launch_at_login;
      const ch = await api.putSettings(body);
      toast.ok(ch.summary === "settings unchanged" ? t("set.unchanged") : t("set.saved") + (ch.reloaded ? ` · ${t("prof.reloaded")}` : ""));
      ch.warnings?.forEach((w) => toast.fail(w));
      await load();
      refresh();
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(false);
    }
  };

  const list = (v: string[]) => v.join(", ");
  const parse = (v: string) => v.split(/[,\s]+/).filter(Boolean);

  return (
    <>
      <PageHeader title={t("set.title")} subtitle={t("set.subtitle")}>
        <button className="btn-primary" disabled={!dirty || busy} onClick={() => save()}>
          {busy ? <Loader2 size={13} className="animate-spin" /> : <Save size={13} />} {t("prof.save")}
        </button>
      </PageHeader>
      <div className="flex-1 space-y-4 overflow-y-auto px-10 pb-10">
        <section className="card overflow-hidden">
          <div className="label border-b border-line px-5 py-2.5">{t("set.general")}</div>
          <Row title={t("set.lang")} hint={t("set.lang.hint")}>
            <Segmented<LangPref>
              value={pref}
              options={[
                { value: "system", label: t("set.lang.system") },
                { value: "zh", label: "中文" },
                { value: "en", label: "English" },
              ]}
              onChange={setPref}
            />
          </Row>
          <Row title={t("set.theme")} hint={t("set.theme.hint")}>
            <Segmented
              value={theme}
              options={[
                { value: "system", label: t("set.theme.system") },
                { value: "light", label: t("set.theme.light") },
                { value: "dark", label: t("set.theme.dark") },
              ]}
              onChange={(v) => {
                setTheme(v);
                setThemeState(v);
              }}
            />
          </Row>
          <Row title={t("set.accent")} hint={t("set.accent.hint")}>
            <div className="flex items-center gap-2" role="radiogroup" aria-label={t("set.accent")}>
              {accents.map((a) => (
                <button
                  key={a.id}
                  role="radio"
                  aria-checked={accent === a.id}
                  aria-label={t(`set.accent.${a.id}`)}
                  title={t(`set.accent.${a.id}`)}
                  onClick={() => {
                    setAccent(a.id);
                    setAccentState(a.id);
                  }}
                  className={`h-6 w-6 rounded-full transition-shadow ${accent === a.id ? "shadow-[0_0_0_2px_rgb(var(--panel)),0_0_0_4px_rgb(var(--fg))]" : "hover:shadow-[0_0_0_2px_rgb(var(--panel)),0_0_0_4px_rgb(var(--line))]"}`}
                  style={{ background: `rgb(${a.rgb})` }}
                />
              ))}
            </div>
          </Row>
          <Row title={t("set.login")} hint={s.launch_at_login_supported ? t("set.login.hint") : t("set.login.na")}>
            <Switch
              label={t("set.login")}
              on={!!s.launch_at_login}
              disabled={!s.launch_at_login_supported || busy}
              onChange={(v) => save({ launch_at_login: v })}
            />
          </Row>
          <Row title={t("set.lan")} hint={t("set.lan.hint")}>
            <Switch label={t("set.lan")} on={s.allow_lan} onChange={(v) => setS({ ...s, allow_lan: v })} />
          </Row>
        </section>

        <section className="card overflow-hidden">
          <div className="label border-b border-line px-5 py-2.5">{t("set.network")}</div>
          <Row title={t("set.listen")} hint={t("set.listen.hint")}>
            <input className="field w-48 font-mono text-[12px]" value={s.listen} onChange={(e) => setS({ ...s, listen: e.target.value })} aria-label={t("set.listen")} />
          </Row>
          <Row title={t("set.browser")} hint={t("set.browser.hint")}>
            <input className="field w-48 font-mono text-[12px]" value={s.browser_listen} onChange={(e) => setS({ ...s, browser_listen: e.target.value })} aria-label={t("set.browser")} />
          </Row>
          <Row title={t("set.test")} hint={t("set.test.hint")}>
            <input className="field w-72 font-mono text-[12px]" value={s.test_url} onChange={(e) => setS({ ...s, test_url: e.target.value })} aria-label={t("set.test")} />
          </Row>
        </section>

        <section className="card overflow-hidden">
          <div className="label border-b border-line px-5 py-2.5">{t("set.dnsSection")}</div>
          <Row title={t("set.dnsRemote")} hint={t("set.dnsRemote.hint")}>
            <input className="field w-72 font-mono text-[12px]" defaultValue={list(s.dns_remote)} onBlur={(e) => setS({ ...s, dns_remote: parse(e.target.value) })} aria-label={t("set.dnsRemote")} />
          </Row>
          <Row title={t("set.dnsDirect")} hint={t("set.dnsDirect.hint")}>
            <input className="field w-72 font-mono text-[12px]" defaultValue={list(s.dns_direct)} onBlur={(e) => setS({ ...s, dns_direct: parse(e.target.value) })} aria-label={t("set.dnsDirect")} />
          </Row>
        </section>
      </div>
    </>
  );
}
