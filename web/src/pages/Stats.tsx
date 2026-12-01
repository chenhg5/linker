import { useMemo, useState } from "react";
import { BarChart3 } from "lucide-react";
import { api, type UsageDay, type UsageItem } from "../api";
import { useT } from "../i18n";
import { bytes } from "../format";
import { Empty, PageHeader, PageLoad, Segmented, usePoll } from "../components/ui";

type Range = "1" | "7" | "30" | "90";

const total = (x: { up: number; down: number }) => x.up + x.down;

// sum merges items with the same name across days, largest first.
function sum(days: UsageDay[], key: "apps" | "vias"): UsageItem[] {
  const m = new Map<string, UsageItem>();
  for (const d of days)
    for (const it of d[key]) {
      const v = m.get(it.name) ?? { name: it.name, up: 0, down: 0 };
      v.up += it.up;
      v.down += it.down;
      m.set(it.name, v);
    }
  return [...m.values()].sort((a, b) => total(b) - total(a) || a.name.localeCompare(b.name));
}

// lastDays lists the dates of the last n days (local), oldest first, so days
// without traffic still get a (zero) bar.
function lastDays(n: number): string[] {
  const out: string[] = [];
  const d = new Date();
  for (let i = n - 1; i >= 0; i--) {
    const x = new Date(d.getFullYear(), d.getMonth(), d.getDate() - i);
    out.push(`${x.getFullYear()}-${String(x.getMonth() + 1).padStart(2, "0")}-${String(x.getDate()).padStart(2, "0")}`);
  }
  return out;
}

export default function Stats() {
  const { t } = useT();
  const [range, setRange] = useState<Range>("30");
  const { data, error, reload } = usePoll(() => api.stats(Number(range)), 30000);
  const days = data?.days ?? [];
  const apps = useMemo(() => sum(days, "apps"), [days]);
  const vias = useMemo(() => sum(days, "vias"), [days]);
  const all = days.reduce((a, d) => ({ up: a.up + d.up, down: a.down + d.down }), { up: 0, down: 0 });
  const today = days.find((d) => d.date === lastDays(1)[0]);
  const month = data?.months[data.months.length - 1];

  return (
    <>
      <PageHeader title={t("stats.title")} subtitle={t("stats.subtitle")}>
        <Segmented<Range>
          value={range}
          onChange={setRange}
          options={[
            { value: "1", label: t("stats.today") },
            { value: "7", label: t("stats.days", { n: 7 }) },
            { value: "30", label: t("stats.days", { n: 30 }) },
            { value: "90", label: t("stats.days", { n: 90 }) },
          ]}
        />
      </PageHeader>
      <div className="flex-1 space-y-4 overflow-y-auto px-10 pb-10">
        {!data ? (
          <PageLoad error={error} onRetry={reload} />
        ) : data.months.length === 0 ? (
          <Empty icon={<BarChart3 size={28} />} title={t("stats.empty")}>
            {t("stats.emptyHint")}
          </Empty>
        ) : (
          <>
            <div className="grid grid-cols-3 gap-3.5">
              <Tile label={range === "1" ? t("stats.today") : t("stats.inRange", { n: range })} v={all} />
              <Tile label={t("stats.today")} v={today ?? { up: 0, down: 0 }} />
              <Tile label={t("stats.thisMonth")} v={month ?? { up: 0, down: 0 }} />
            </div>
            {range !== "1" && <DayChart days={days} n={Number(range)} />}
            <div className="grid grid-cols-2 gap-3.5 max-[1000px]:grid-cols-1">
              <Breakdown title={t("stats.byApp")} items={apps} />
              <Breakdown title={t("stats.byLine")} items={vias} />
            </div>
            {data && data.months.length > 0 && <Months months={data.months} />}
          </>
        )}
      </div>
    </>
  );
}

function Tile({ label, v }: { label: string; v: { up: number; down: number } }) {
  const { t } = useT();
  return (
    <div className="card p-4">
      <div className="text-[12px] text-muted">{label}</div>
      <div className="mt-1.5 font-mono text-[22px] font-semibold tabular-nums">{bytes(total(v))}</div>
      <div className="mt-0.5 font-mono text-[11px] tabular-nums text-muted">
        ↓ {bytes(v.down)} · ↑ {bytes(v.up)}
        <span className="sr-only"> {t("stats.downUp")}</span>
      </div>
    </div>
  );
}

// DayChart: one bar per day, download (accent) under upload (neutral grey),
// with a 2px gap between them; hover shows the day's numbers.
function DayChart({ days, n }: { days: UsageDay[]; n: number }) {
  const { t } = useT();
  const [hover, setHover] = useState<number>();
  const by = new Map(days.map((d) => [d.date, d]));
  const dates = lastDays(n);
  const rows = dates.map((date) => by.get(date) ?? { date, up: 0, down: 0, apps: [], vias: [] });
  const max = Math.max(1, ...rows.map(total));
  const H = 140;
  const h = hover !== undefined ? rows[hover] : undefined;
  return (
    <div className="card p-4">
      <div className="mb-3 flex items-center justify-between text-[12px]">
        <span className="font-medium">{t("stats.perDay")}</span>
        <span className="flex items-center gap-3 text-muted">
          <span className="flex items-center gap-1.5">
            <span className="h-2 w-2 rounded-sm bg-accent" />
            {t("ov.download")}
          </span>
          <span className="flex items-center gap-1.5">
            <span className="h-2 w-2 rounded-sm bg-fg/30" />
            {t("ov.upload")}
          </span>
        </span>
      </div>
      <div className="relative">
        <div className="flex items-end gap-[2px]" style={{ height: H }} onMouseLeave={() => setHover(undefined)}>
          {rows.map((r, i) => {
            const dh = (r.down / max) * H;
            const uh = (r.up / max) * H;
            return (
              <div
                key={r.date}
                className="flex h-full min-w-0 flex-1 flex-col justify-end"
                onMouseEnter={() => setHover(i)}
                aria-label={`${r.date}: ${bytes(total(r))}`}
              >
                <div className={`flex flex-col justify-end gap-[2px] ${hover === i ? "opacity-100" : hover === undefined ? "opacity-90" : "opacity-50"}`}>
                  {uh >= 1 && <div className="rounded-t-[3px] bg-fg/30" style={{ height: uh }} />}
                  {dh >= 1 && <div className={`bg-accent ${uh >= 1 ? "" : "rounded-t-[3px]"}`} style={{ height: dh }} />}
                </div>
              </div>
            );
          })}
        </div>
        {h && (
          <div
            className="card pointer-events-none absolute top-0 z-10 px-3 py-2 text-[12px] shadow-lg"
            style={hover! < rows.length / 2 ? { left: `${((hover! + 1) / rows.length) * 100}%` } : { right: `${((rows.length - hover!) / rows.length) * 100}%` }}
          >
            <div className="font-medium">{h.date}</div>
            <div className="font-mono tabular-nums text-muted">
              ↓ {bytes(h.down)} · ↑ {bytes(h.up)}
            </div>
            {h.apps[0] && <div className="mt-1 text-muted">{t("stats.topApp", { app: h.apps[0].name })}</div>}
          </div>
        )}
      </div>
      <div className="mt-1.5 flex justify-between border-t border-line pt-1.5 font-mono text-[10.5px] text-muted">
        <span>{dates[0].slice(5)}</span>
        <span>{dates[dates.length - 1].slice(5)}</span>
      </div>
    </div>
  );
}

function Breakdown({ title, items }: { title: string; items: UsageItem[] }) {
  const { t } = useT();
  const [all, setAll] = useState(false);
  const top = items[0] ? total(items[0]) : 1;
  const shown = all ? items : items.slice(0, 8);
  return (
    <div className="card p-4">
      <div className="mb-2 text-[12px] font-medium">{title}</div>
      {items.length === 0 ? (
        <div className="py-4 text-[12px] text-muted">{t("stats.none")}</div>
      ) : (
        <ul className="space-y-2">
          {shown.map((it) => (
            <li key={it.name} title={`↓ ${bytes(it.down)} · ↑ ${bytes(it.up)}`}>
              <div className="flex items-baseline justify-between gap-3 text-[13px]">
                <span className="truncate">{it.name}</span>
                <span className="shrink-0 font-mono text-[11.5px] tabular-nums text-muted">{bytes(total(it))}</span>
              </div>
              <div className="mt-1 h-1 rounded-full bg-fg/[0.06]">
                <div className="h-1 rounded-full bg-accent" style={{ width: `${Math.max(1, (total(it) / top) * 100)}%` }} />
              </div>
            </li>
          ))}
        </ul>
      )}
      {items.length > 8 && (
        <button className="mt-3 text-[12px] text-accent2 hover:underline" onClick={() => setAll((v) => !v)}>
          {all ? t("stats.less") : t("stats.more", { n: items.length - 8 })}
        </button>
      )}
    </div>
  );
}

function Months({ months }: { months: UsageDay[] }) {
  const { t } = useT();
  return (
    <div className="card overflow-hidden">
      <div className="px-4 pb-1 pt-4 text-[12px] font-medium">{t("stats.perMonth")}</div>
      <table className="w-full text-[13px]">
        <thead>
          <tr className="border-b border-line text-left">
            <th className="label px-4 py-2">{t("stats.month")}</th>
            <th className="label px-2 py-2 text-right">{t("ov.download")}</th>
            <th className="label px-2 py-2 text-right">{t("ov.upload")}</th>
            <th className="label px-4 py-2 text-right">{t("stats.total")}</th>
          </tr>
        </thead>
        <tbody>
          {[...months].reverse().map((m) => (
            <tr key={m.date} className="border-b border-line/60 last:border-0">
              <td className="px-4 py-1.5 font-mono">{m.date}</td>
              <td className="px-2 py-1.5 text-right font-mono tabular-nums text-muted">{bytes(m.down)}</td>
              <td className="px-2 py-1.5 text-right font-mono tabular-nums text-muted">{bytes(m.up)}</td>
              <td className="px-4 py-1.5 text-right font-mono font-medium tabular-nums">{bytes(total(m))}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
