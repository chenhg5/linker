import { useState } from "react";
import { api, type NetworkAuditReport } from "../api";
import { goTo, useApp } from "../state";
import { useT } from "../i18n";
import { Modal, Switch, useToast } from "./ui";

// EnhancedSwitch turns enhanced mode (TUN) on and off. Turning it on the
// first time installs the Linker Helper, which makes macOS ask for the
// administrator password; the switch says so while it waits.
export function EnhancedSwitch() {
  const { status, refresh } = useApp();
  const { t } = useT();
  const toast = useToast();
  const [busy, setBusy] = useState<"check" | "on" | "off">();
  const [plan, setPlan] = useState<NetworkAuditReport>();
  const available = !!status?.helper;
  const apply = async (on: boolean) => {
    setBusy(on ? "on" : "off");
    try {
      await api.setTUN(on);
      toast.ok(t(on ? "tun.on" : "tun.off"));
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(undefined);
      refresh();
    }
  };
  // Before turning it on, a quick read-only check: when another tunnel or
  // Tailscale could clash, say so first; otherwise just turn it on.
  const set = async (on: boolean) => {
    if (!on) return apply(false);
    setBusy("check");
    let r: NetworkAuditReport | undefined;
    try {
      r = await api.networkAudit([], true);
    } catch {
      toast.fail(t("audit.preflightUnavailable"));
    }
    setBusy(undefined);
    if (r && !r.supported) toast.fail(t("audit.preflightUnavailable"));
    const warn = r?.findings?.some((f) => f.severity === "warning") || r?.known_software?.includes("tailscale");
    if (r && warn) setPlan(r);
    else apply(true);
  };
  return (
    <>
      <span className="flex shrink-0 items-center gap-2">
        {busy && (
          <span className="whitespace-nowrap text-[11.5px] text-muted" title={busy === "on" ? t("tun.installingHint") : undefined}>
            {t(busy === "check" ? "audit.scanning" : busy === "off" ? "tun.stopping" : "tun.installing")}
          </span>
        )}
        <Switch label={t("tun.title")} on={busy === "on" ? true : busy === "off" ? false : !!status?.tun} disabled={!available || !!busy || !!plan} onChange={set} />
      </span>
      {plan && (
        <Modal
          title={t("audit.planTitle")}
          onClose={() => setPlan(undefined)}
          footer={
            <>
              <button
                className="btn-ghost mr-auto"
                onClick={() => {
                  setPlan(undefined);
                  goTo("audit");
                }}
              >
                {t("audit.open")}
              </button>
              <button className="btn-ghost" autoFocus onClick={() => setPlan(undefined)}>
                {t("audit.cancel")}
              </button>
              <button
                className="btn-primary"
                onClick={() => {
                  setPlan(undefined);
                  apply(true);
                }}
              >
                {t("audit.continue")}
              </button>
            </>
          }
        >
          <p className="text-[13px] leading-relaxed text-muted">{t("audit.planBody")}</p>
          {plan.known_software?.includes("tailscale") && <p className="mt-3 text-[13px] text-warn">{t("audit.planLimits")}</p>}
        </Modal>
      )}
    </>
  );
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
