import { useState } from "react";
import { api } from "../api";
import { useApp } from "../state";
import { useT } from "../i18n";
import { Switch, useToast } from "./ui";

// EnhancedSwitch turns enhanced mode (TUN) on and off. Turning it on the
// first time installs the Linker Helper, which makes macOS ask for the
// administrator password; the switch says so while it waits.
export function EnhancedSwitch() {
  const { status, refresh } = useApp();
  const { t } = useT();
  const toast = useToast();
  // busy is the state being switched to, while the switch waits.
  const [busy, setBusy] = useState<"on" | "off">();
  const available = !!status?.helper;
  const set = async (on: boolean) => {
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
  return (
    <span className="flex shrink-0 items-center gap-2">
      {busy && (
        <span className="whitespace-nowrap text-[11.5px] text-muted" title={busy === "on" ? t("tun.installingHint") : undefined}>
          {t(busy === "on" ? "tun.installing" : "tun.stopping")}
        </span>
      )}
      <Switch label={t("tun.title")} on={busy ? busy === "on" : !!status?.tun} disabled={!available || !!busy} onChange={set} />
    </span>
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
