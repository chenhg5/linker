import { Bot, Plug, Terminal } from "lucide-react";
import { useT } from "../i18n";
import { PageHeader } from "../components/ui";

const examples: [string, string, string][] = [
  ["See what is going on", "看看现在的状态", "linker status"],
  ["Find the fastest node", "找最快的节点", "linker node test --group Proxy"],
  ["Switch a group", "切换节点", 'linker group select --group Proxy --member "US 01"'],
  ["Route one app through a node", "让某个 App 走指定线路", 'linker rule add --rule "PROCESS-NAME,Cursor,Proxy"'],
  ["Explain a route", "解释为什么走这条线", "linker route explain --host api.openai.com --process Cursor"],
  ["See live connections", "查看实时连接", "linker conn list"],
  ["Preview any change", "先预演再执行", "linker mode set --mode global --dry-run"],
  ["Everything, as JSON", "所有命令的说明（JSON）", "linker schema"],
];

const features: [string, string][] = [
  ["JSON output whenever stdout is not a terminal", "非终端时自动输出 JSON"],
  ["Structured errors with a suggestion and retryable flag", "结构化错误：含建议和是否可重试"],
  ["Distinct exit codes (10 = dry run ok)", "每类错误有独立退出码（10 = 预演成功）"],
  ["--dry-run on every change", "每个修改都支持 --dry-run"],
  ["Profile edits locked by revision", "配置修改带版本号，防止互相覆盖"],
  ['route explain answers "why does this go there?"', "route explain 回答“为什么走这条线”"],
];

export default function Agents() {
  const { t, lang } = useT();
  const zh = lang === "zh";
  return (
    <>
      <PageHeader title={t("ag.title")} subtitle={t("ag.subtitle")} />
      <div className="flex-1 space-y-4 overflow-y-auto px-6 pb-6">
        <section className="card p-5">
          <div className="flex items-center gap-2">
            <Plug size={16} className="text-accent" />
            <h2 className="text-[14px] font-semibold">{t("ag.mcp")}</h2>
          </div>
          <p className="mt-1 text-[12px] text-muted">{t("ag.mcpBody")}</p>
          <code className="selectable mt-3 block rounded-lg bg-fg/[0.04] px-3 py-2 font-mono text-[12px]">claude mcp add linker -- linker mcp</code>
        </section>
        <section className="card p-5">
          <div className="flex items-center gap-2">
            <Bot size={16} className="text-accent" />
            <h2 className="text-[14px] font-semibold">{t("ag.built")}</h2>
          </div>
          <ul className="mt-3 grid gap-2 text-[13px] text-fg/85 sm:grid-cols-2">
            {features.map(([en, cn]) => (
              <li key={en}>• {zh ? cn : en}</li>
            ))}
          </ul>
        </section>
        <section className="card overflow-hidden">
          <div className="flex items-center gap-2 border-b border-line px-4 py-2.5">
            <Terminal size={14} className="text-muted" />
            <h2 className="text-[14px] font-semibold">{t("ag.try")}</h2>
          </div>
          <div className="divide-y divide-line/60">
            {examples.map(([en, cn, cmd]) => (
              <div key={cmd} className="flex items-center gap-4 px-4 py-2.5">
                <div className="w-56 shrink-0 text-muted">{zh ? cn : en}</div>
                <code className="selectable min-w-0 flex-1 truncate font-mono text-[12px]">{cmd}</code>
              </div>
            ))}
          </div>
        </section>
      </div>
    </>
  );
}
