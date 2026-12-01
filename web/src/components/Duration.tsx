import { Clock } from "lucide-react";
import type { Temporary } from "../api";
import { whenText } from "../errors";
import { useT } from "../i18n";
import { Segmented } from "./ui";

// How long a route chosen on a page lasts: for good, or temporarily (a
// temporary rule ends by itself; docs/api.md).
export type Duration = "always" | "1h" | "4h" | "tonight";

// tonight is 23:59 today on this computer.
export function tonight(now = new Date()): Date {
  const d = new Date(now);
  d.setHours(23, 59, 0, 0);
  return d;
}

// temporaryFor is what the API takes for d; {} for good.
export function temporaryFor(d: Duration): Temporary {
  switch (d) {
    case "1h":
    case "4h":
      return { for: d };
    case "tonight":
      return { until: tonight().toISOString() };
  }
  return {};
}

// endOf is when a route chosen now with d would end.
function endOf(d: Duration): Date | undefined {
  if (d === "1h") return new Date(Date.now() + 3600e3);
  if (d === "4h") return new Date(Date.now() + 4 * 3600e3);
  if (d === "tonight") return tonight();
  return undefined;
}

// DurationPicker chooses how long the next route changes on a page last,
// and says when they would end.
export function DurationPicker({ value, onChange }: { value: Duration; onChange: (d: Duration) => void }) {
  const { t } = useT();
  const end = endOf(value);
  // Too late tonight for "until tonight" to be a minute long: not offered.
  const late = tonight().getTime() - Date.now() < 2 * 60e3;
  return (
    <div className="flex flex-wrap items-center gap-2" aria-label={t("dur.label")} role="group">
      <span className="flex items-center gap-1 text-[12px] text-muted">
        <Clock size={13} /> {t("dur.label")}
      </span>
      <Segmented<Duration>
        value={value}
        options={[
          { value: "always", label: t("dur.always") },
          { value: "1h", label: t("dur.1h") },
          { value: "4h", label: t("dur.4h") },
          ...(late ? [] : [{ value: "tonight" as const, label: t("dur.tonight") }]),
        ]}
        onChange={onChange}
      />
      {end && <span className="text-[12px] text-muted">{t("dur.ends", { when: whenText(end.toISOString()) })}</span>}
    </div>
  );
}
