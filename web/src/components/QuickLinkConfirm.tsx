import { useCallback, useEffect, useState } from "react";
import { api, type PendingLink } from "../api";
import { useApp } from "../state";
import { useT } from "../i18n";
import { changeText } from "../errors";
import { Modal, useToast } from "./ui";

// QuickLinkConfirm asks before a linker:// link changes something. Such
// links come from other programs and web pages; the system does not say
// which, so the dialog does not name one. Only in the desktop app, which
// holds the pending link (GET /v1/app/action). Nothing is focused on
// Allow: a stray Enter must not approve what another program asked for.
export function QuickLinkConfirm() {
  const { t } = useT();
  const toast = useToast();
  const { status, refresh } = useApp();
  const [inApp, setInApp] = useState(false);
  const [pending, setPending] = useState<PendingLink>();
  const [remember, setRemember] = useState(false);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    api.appInfo().then((v) => setInApp(!!v?.app));
  }, []);
  const poll = useCallback(() => {
    api.pendingLink().then(
      (p) => setPending((old) => (p?.id === old?.id ? old : p ?? undefined)),
      () => undefined,
    );
  }, []);
  useEffect(() => {
    if (!inApp) return;
    poll();
    const tick = setInterval(() => document.visibilityState !== "hidden" && poll(), 1500);
    window.addEventListener("focus", poll);
    return () => {
      clearInterval(tick);
      window.removeEventListener("focus", poll);
    };
  }, [inApp, poll]);
  useEffect(() => setRemember(false), [pending?.id]);

  if (!pending) return null;
  const a = pending.action;
  const modeName = (m?: string) => t(m === "global" ? "home.mode.all" : m === "direct" ? "home.mode.pause" : "home.mode.smart");
  const what =
    a.kind === "mode"
      ? t("link.wantMode", { mode: modeName(a.mode) })
      : a.kind === "select"
        ? t("link.wantSelect", { group: a.group ?? "", member: status?.nicknames?.[a.member ?? ""] ?? a.member ?? "" })
        : t("link.wantOther");
  const answer = async (allow: boolean) => {
    setBusy(true);
    try {
      const r = await api.answerLink(pending.id, allow, allow && remember);
      if (allow && r.change) toast.ok(changeText(r.change, t));
      refresh();
    } catch (e) {
      toast.fail(e);
    } finally {
      setBusy(false);
      setPending(undefined);
    }
  };
  return (
    <Modal
      title={t("link.title")}
      onClose={() => !busy && answer(false)}
      footer={
        <>
          <button className="btn-ghost" disabled={busy} onClick={() => answer(false)}>
            {t("link.cancel")}
          </button>
          <button className="btn-primary" disabled={busy} onClick={() => answer(true)}>
            {t("link.allow")}
          </button>
        </>
      }
    >
      <p className="text-[12.5px] text-muted">{t("link.from")}</p>
      <p className="mt-1.5 text-[14px] font-medium">{what}</p>
      {(a.kind === "mode" || a.kind === "select") && (
        <label className="mt-4 flex items-center gap-2 text-[12.5px]">
          <input type="checkbox" checked={remember} onChange={(e) => setRemember(e.target.checked)} />
          {t(a.kind === "mode" ? "link.rememberMode" : "link.rememberSelect")}
        </label>
      )}
      <p className="mt-3 text-[11.5px] text-muted">{t("link.hint")}</p>
    </Modal>
  );
}
