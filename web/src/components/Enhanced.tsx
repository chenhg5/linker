import { useState } from "react";
import { api, type NetworkAuditReport } from "../api";
import { goTo, useApp } from "../state";
import { useT } from "../i18n";
import { Switch, useToast } from "./ui";

// EnhancedSwitch turns enhanced mode (TUN) on and off. Turning it on the
// first time installs the Linker Helper, which makes macOS ask for the
// administrator password; the switch says so while it waits.
export function EnhancedSwitch() {
  const { status, refresh } = useApp();
  const { t } = useT();
  const toast = useToast();
  const [busy, setBusy] = useState(false);
  const [plan, setPlan] = useState<NetworkAuditReport>();
  const available = !!status?.helper;
  const apply = async (on: boolean) => {
    setBusy(true);
    try {
      await api.setTUN(on);
      toast.ok(t(on ? "tun.on" : "tun.off"));
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(false);
      refresh();
    }
  };
  const set = async (on: boolean) => {
    if (!on) return apply(false);
    setBusy(true);
    try { setPlan(await api.networkAudit([], false)); }
    catch (e) { toast.fail(e); }
    finally { setBusy(false); }
  };
  return (<>
    <span className="flex shrink-0 items-center gap-2">
      {busy && (
        <span className="whitespace-nowrap text-[11.5px] text-muted" title={t("tun.installingHint")}>
          {t("tun.installing")}
        </span>
      )}
      <Switch label={t("tun.title")} on={!!status?.tun} disabled={!available || busy} onChange={set} />
    </span>
    {plan && <div className="no-drag fixed inset-0 z-50 flex items-center justify-center bg-black/30 p-6" onKeyDown={e => { if (e.key === "Escape") setPlan(undefined); }}>
      <section role="dialog" aria-modal="true" aria-label={t("audit.planTitle")} className="card max-h-[80vh] w-full max-w-lg overflow-auto p-6 shadow-xl">
        <h2 className="text-[18px] font-semibold">{t("audit.planTitle")}</h2>
        <p className="mt-3 text-[14px] leading-relaxed text-muted">{t("audit.planBody")}</p>
        {plan.known_software?.includes("tailscale") && <p className="mt-3 text-[13px] text-warn">{t("audit.planLimits")}</p>}
        {!!plan.snapshot.errors?.length && <p className="mt-3 text-[13px] text-warn">{t("audit.noCertificate")}</p>}
        <div className="mt-6 flex flex-wrap justify-end gap-2">
          <button className="btn-ghost" autoFocus onClick={() => setPlan(undefined)}>{t("audit.cancel")}</button>
          <button className="btn-ghost" onClick={() => { setPlan(undefined); goTo("audit"); }}>{t("audit.open")}</button>
          <button className="btn-primary" onClick={() => { setPlan(undefined); apply(true); }}>{t("audit.continue")}</button>
        </div>
      </section>
    </div>}
  </>);
}

// EnhancedState is one line about the helper under the switch.
export function EnhancedState({ busy }: { busy?: boolean }) {
  const { status } = useApp();
  const { t } = useT();
  if (busy) return <span>{t("tun.installing")}</span>;
  if (!status?.helper) return <span>{t("tun.na")}</span>;
  const key = status.helper === "ready" ? "tun.helperReady" : status.helper === "outdated" ? "tun.helperOutdated" : "tun.helperMissing";
  return <span>{t(key)}</span>;
}
