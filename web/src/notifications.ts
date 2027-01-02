import { useEffect, useRef } from "react";
import { api } from "./api";
import { useToast } from "./components/ui";
import { noteText } from "./errors";
import { useT } from "./i18n";

// useNotificationToasts shows Linker's new notifications as toasts while
// this window is in front. The app shows them as system notifications
// when it is not (cmd/linker-app), so one never shows both.
export function useNotificationToasts() {
  const toast = useToast();
  const { t } = useT();
  const since = useRef<number | null>(null); // null: not looked yet
  useEffect(() => {
    let stop = false;
    const fastest = async (group: string) => {
      toast.ok(t("line.testing"), { about: "fastest" });
      try {
        const ch = await api.selectFastest(group);
        toast.ok(t("line.switched", { group, to: ch.summary_args?.member ?? "" }), { about: "fastest" });
      } catch (e) {
        toast.fail(e);
      }
    };
    const look = async () => {
      try {
        const n = await api.notifications(since.current ?? 0);
        if (stop) return;
        const first = since.current === null;
        for (const x of n.recent) {
          since.current = Math.max(since.current ?? 0, x.id);
          // Only those that come while the page is open, and in front.
          if (!first && document.hasFocus()) {
            const { title, body } = noteText(x, t);
            const group = x.code === "group.selected_down" ? x.args?.group : undefined;
            toast.info(title, body, group ? { label: t("line.fastest"), run: () => fastest(group) } : undefined);
          }
        }
        if (first && since.current === null) since.current = 0;
      } catch {
        // offline: the next look tries again
      }
    };
    look();
    const id = setInterval(look, 5000);
    return () => {
      stop = true;
      clearInterval(id);
    };
  }, [toast, t]);
}
