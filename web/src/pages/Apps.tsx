import { AppWindow } from "lucide-react";
import { api, type AppInfo } from "../api";
import { useApp } from "../state";
import { useT } from "../i18n";
import { placeOf } from "../region";
import { mainGroup } from "../simple";
import { useState } from "react";
import { Empty, PageHeader, Segmented, usePoll, useToast } from "../components/ui";
import { Flag } from "../components/Flag";

type Choice = "auto" | "proxy" | "direct";

function hue(s: string) {
  let h = 0;
  for (const c of s) h = (h * 31 + c.charCodeAt(0)) % 360;
  return h;
}

// AppIcon shows the app's own icon (read by Linker from the app bundle or
// .exe), or a letter tile for programs without one.
function AppIcon({ app }: { app: AppInfo }) {
  const [failed, setFailed] = useState(false);
  if (!failed)
    return (
      <img
        src={`/v1/apps/icon?path=${encodeURIComponent(app.path)}`}
        alt=""
        draggable={false}
        onError={() => setFailed(true)}
        className="h-9 w-9 shrink-0 object-contain"
      />
    );
  return (
    <span
      className="flex h-9 w-9 shrink-0 items-center justify-center rounded-xl text-[14px] font-semibold text-bg"
      style={{ background: `hsl(${hue(app.name)} 24% 42%)` }}
    >
      {app.name[0]?.toUpperCase()}
    </span>
  );
}

export default function Apps() {
  const { status, regions } = useApp();
  const { t, lang } = useT();
  const toast = useToast();
  const zh = lang === "zh";
  const group = mainGroup(status);
  const { data, reload } = usePoll(api.apps, 4000);
  const apps = data?.apps ?? [];

  const choiceOf = (a: AppInfo): Choice => (!a.rule ? "auto" : a.rule === "DIRECT" ? "direct" : "proxy");
  const set = async (a: AppInfo, c: Choice) => {
    if (c === choiceOf(a)) return;
    try {
      // An app can run as several processes (ChatGPT and "ChatGPT Helper"):
      // its choice is one PROCESS-NAME rule per process name.
      const names = (a.matches?.length ? a.matches : [a.match]).map((m) => m.toLowerCase());
      const rules = (await api.rules()).rules;
      for (let i = rules.length - 1; i >= 0; i--) {
        if (rules[i].type === "PROCESS-NAME" && names.includes(rules[i].value?.toLowerCase() ?? "")) await api.removeRule(i);
      }
      if (c !== "auto") {
        const policy = c === "direct" ? "DIRECT" : group?.name ?? "Proxy";
        for (const m of a.matches?.length ? a.matches : [a.match]) await api.addRule(`PROCESS-NAME,${m},${policy}`, 0);
      }
      toast.ok(t(`apps.set.${c}`, { app: a.name }));
      reload();
    } catch (e) {
      toast.fail(e);
    }
  };

  const options = [
    { value: "auto" as Choice, label: t("apps.auto") },
    { value: "proxy" as Choice, label: t("apps.proxy") },
    { value: "direct" as Choice, label: t("apps.direct") },
  ];

  return (
    <>
      <PageHeader title={t("apps.title")} subtitle={t("apps.subtitle")} />
      <div className="flex-1 space-y-4 overflow-y-auto px-10 pb-10">
        {apps.length === 0 ? (
          <Empty icon={<AppWindow size={28} />} title={t("apps.empty")}>
            {status?.running ? t("apps.emptyOn") : t("apps.emptyOff")}
          </Empty>
        ) : (
          <div className="card divide-y divide-line/70 overflow-hidden">
            {apps.map((a) => {
              const p = a.via && a.via !== "DIRECT" ? placeOf(a.via, zh, regions[a.via]?.country, regions[a.via]?.city) : undefined;
              const via = a.via ? (p ? p.place : t("apps.viaDirect")) : "";
              return (
                <div key={a.path} className="flex items-center gap-4 px-5 py-3.5">
                  <AppIcon key={a.path} app={a} />
                  <div className="min-w-0 flex-1">
                    <div className="truncate text-[14px] font-medium">{a.name}</div>
                    <div className="flex items-center gap-1 truncate text-[12px] text-muted">
                      {via && t("apps.now")}
                      {p && <Flag code={p.code} size={13} />}
                      {via && ` ${via}`}
                      {a.last_host && ` · ${a.last_host}`}
                    </div>
                  </div>
                  <Segmented value={choiceOf(a)} options={options} onChange={(c) => set(a, c)} />
                </div>
              );
            })}
          </div>
        )}
        <p className="px-1 text-[12px] leading-relaxed text-muted">{t("apps.note")}</p>
      </div>
    </>
  );
}
