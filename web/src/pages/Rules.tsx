import { useState } from "react";
import { ChevronDown, ChevronUp, GripVertical, Plus, Trash2 } from "lucide-react";
import { api } from "../api";
import { useApp } from "../state";
import { useT } from "../i18n";
import { PageHeader, usePoll, useToast } from "../components/ui";

const types = ["DOMAIN-SUFFIX", "DOMAIN", "DOMAIN-KEYWORD", "PROCESS-NAME", "IP-CIDR", "GEOSITE", "GEOIP", "DST-PORT", "IN-USER"];

// Rule types read as quiet pills; a small dot tells the families apart.
const dot: Record<string, string> = {
  MATCH: "bg-fg/40",
  "PROCESS-NAME": "bg-accent2",
  "PROCESS-PATH": "bg-accent2",
  "IN-USER": "bg-accent2",
  GEOIP: "bg-good",
  GEOSITE: "bg-good",
  "IP-CIDR": "bg-warn",
  "SRC-IP-CIDR": "bg-warn",
};

export default function Rules() {
  const { status, refresh } = useApp();
  const toast = useToast();
  const { t } = useT();
  const { data, reload } = usePoll(api.rules, 10000);
  const [type, setType] = useState(types[0]);
  const [value, setValue] = useState("");
  const policies = ["DIRECT", "REJECT", ...(status?.groups ?? []).map((g) => g.name)];
  const [policy, setPolicy] = useState("");
  const [drag, setDrag] = useState<number>();
  const [over, setOver] = useState<number>();
  const movable = (data?.rules ?? []).filter((r) => r.type !== "MATCH").length;
  const move = async (from: number, to: number) => {
    if (from === to || to < 0 || to >= movable) return;
    try {
      await api.moveRule(from, to);
      toast.ok(t("rules.moved", { n: to }));
      reload();
    } catch (e) {
      toast.fail(e);
    }
  };
  const pol = policy || policies[2] || "DIRECT";

  const add = async () => {
    if (!value.trim()) return;
    try {
      toast.ok((await api.addRule(`${type},${value.trim()},${pol}`, 0)).summary);
      setValue("");
      reload();
      refresh();
    } catch (e) {
      toast.fail(e);
    }
  };

  return (
    <>
      <PageHeader title={t("rules.title")} subtitle={t("rules.subtitle")} />
      <div className="flex-1 overflow-y-auto px-10 pb-10">
        <form
          className="card mb-4 flex flex-wrap items-center gap-2 p-3"
          onSubmit={(e) => {
            e.preventDefault();
            add();
          }}
        >
          <select className="field" value={type} onChange={(e) => setType(e.target.value)} aria-label="Rule type">
            {types.map((t) => (
              <option key={t}>{t}</option>
            ))}
          </select>
          <input
            className="field min-w-[160px] flex-1"
            placeholder={type === "PROCESS-NAME" ? "Telegram" : type === "IP-CIDR" ? "10.0.0.0/8" : "example.com"}
            value={value}
            onChange={(e) => setValue(e.target.value)}
            aria-label="Rule value"
          />
          <select className="field" value={pol} onChange={(e) => setPolicy(e.target.value)} aria-label="Policy">
            {policies.map((p) => (
              <option key={p}>{p}</option>
            ))}
          </select>
          <button className="btn-primary" type="submit">
            <Plus size={14} /> {t("rules.add")}
          </button>
        </form>

        <div className="card overflow-hidden">
          <table className="w-full text-[13px]">
            <thead>
              <tr className="border-b border-line text-left">
                <th className="label w-12 px-4 py-2">#</th>
                <th className="label px-2 py-2">{t("rules.type")}</th>
                <th className="label px-2 py-2">{t("rules.value")}</th>
                <th className="label px-2 py-2">{t("rules.policy")}</th>
                <th className="w-24" />
              </tr>
            </thead>
            <tbody>
              {data?.rules.map((r, i) => (
                <tr
                  key={`${i}-${r.line}`}
                  draggable={r.type !== "MATCH"}
                  onDragStart={(e) => {
                    setDrag(i);
                    e.dataTransfer.effectAllowed = "move";
                  }}
                  onDragOver={(e) => {
                    if (drag === undefined || r.type === "MATCH") return;
                    e.preventDefault();
                    setOver(i);
                  }}
                  onDragEnd={() => (setDrag(undefined), setOver(undefined))}
                  onDrop={(e) => {
                    e.preventDefault();
                    if (drag !== undefined) move(drag, i);
                    setDrag(undefined);
                    setOver(undefined);
                  }}
                  className={`group border-b border-line/60 last:border-0 hover:bg-fg/[0.02] ${drag === i ? "opacity-40" : ""} ${
                    over === i && drag !== i ? (drag !== undefined && drag > i ? "shadow-[inset_0_2px_0_rgb(var(--accent))]" : "shadow-[inset_0_-2px_0_rgb(var(--accent))]") : ""
                  }`}
                >
                  <td className="px-4 py-1.5 font-mono text-[11px] text-muted">
                    <span className="flex items-center gap-1">
                      {r.type !== "MATCH" ? <GripVertical size={12} className="cursor-grab text-muted/40 group-hover:text-muted" aria-hidden /> : <span className="w-3" />}
                      {i}
                    </span>
                  </td>
                  <td className="px-2 py-1.5">
                    <span className="inline-flex items-center gap-1.5 rounded-md bg-fg/[0.05] px-1.5 py-0.5 font-mono text-[10.5px] font-medium tracking-tight text-fg/75">
                      <span className={`h-1.5 w-1.5 rounded-full ${dot[r.type] ?? "bg-accent"}`} />
                      {r.type}
                    </span>
                  </td>
                  <td className="selectable px-2 py-1.5 font-mono text-[12px]">
                    {r.value ?? ""}
                    {r.no_resolve && <span className="ml-1.5 text-[10px] text-muted">no-resolve</span>}
                  </td>
                  <td className="px-2 py-1.5 font-medium">{r.policy}</td>
                  <td className="whitespace-nowrap px-2 py-1.5 text-right">
                    {r.type !== "MATCH" && (
                      <>
                        <button className="btn-icon opacity-0 group-hover:opacity-100 disabled:invisible" disabled={i === 0} aria-label={t("rules.up")} title={t("rules.up")} onClick={() => move(i, i - 1)}>
                          <ChevronUp size={13} />
                        </button>
                        <button className="btn-icon opacity-0 group-hover:opacity-100 disabled:invisible" disabled={i >= movable - 1} aria-label={t("rules.down")} title={t("rules.down")} onClick={() => move(i, i + 1)}>
                          <ChevronDown size={13} />
                        </button>
                      </>
                    )}
                    {r.type !== "MATCH" && (
                      <button
                        className="btn-icon opacity-0 group-hover:opacity-100"
                        aria-label={`${t("rules.remove")} ${r.line}`}
                        onClick={async () => {
                          try {
                            toast.ok((await api.removeRule(i)).summary);
                            reload();
                          } catch (e) {
                            toast.fail(e);
                          }
                        }}
                      >
                        <Trash2 size={13} />
                      </button>
                    )}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </>
  );
}
