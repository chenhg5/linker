import { Bot, Terminal } from "lucide-react";
import { PageHeader } from "../components/ui";

const examples = [
  ["See what is going on", "linker status"],
  ["Find the fastest node", "linker node test --group Proxy"],
  ["Switch a group", 'linker group select --group Proxy --member "US 01"'],
  ["Route one app through a node", 'linker rule add --rule "PROCESS-NAME,Cursor,Proxy"'],
  ["Explain a route", "linker route explain --host api.openai.com --process Cursor"],
  ["Preview any change", "linker mode set --mode global --dry-run"],
  ["Everything, as JSON", "linker schema"],
];

export default function Agents() {
  return (
    <>
      <PageHeader title="Agents" subtitle="Claude Code, Codex and scripts drive Linker through the CLI and local API" />
      <div className="flex-1 space-y-4 overflow-y-auto px-6 pb-6">
        <section className="card p-5">
          <div className="flex items-center gap-2">
            <Bot size={16} className="text-accent" />
            <h2 className="text-[14px] font-semibold">Built for agents</h2>
          </div>
          <ul className="mt-3 grid gap-2 text-[13px] text-fg/85 sm:grid-cols-2">
            <li>• JSON output whenever stdout is not a terminal</li>
            <li>• Structured errors with a suggestion and retryable flag</li>
            <li>• Distinct exit codes (10 = dry run ok)</li>
            <li>• <code className="font-mono">--dry-run</code> on every change</li>
            <li>• Profile edits locked by revision</li>
            <li>• <code className="font-mono">route explain</code> answers "why does this go there?"</li>
          </ul>
        </section>
        <section className="card overflow-hidden">
          <div className="flex items-center gap-2 border-b border-line px-4 py-2.5">
            <Terminal size={14} className="text-muted" />
            <h2 className="text-[14px] font-semibold">Try it</h2>
          </div>
          <div className="divide-y divide-line/60">
            {examples.map(([what, cmd]) => (
              <div key={cmd} className="flex items-center gap-4 px-4 py-2.5">
                <div className="w-56 shrink-0 text-muted">{what}</div>
                <code className="selectable min-w-0 flex-1 truncate font-mono text-[12px]">{cmd}</code>
              </div>
            ))}
          </div>
        </section>
      </div>
    </>
  );
}
