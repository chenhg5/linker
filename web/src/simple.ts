import type { GroupState, Status } from "./api";

// The group a beginner's "location" choice controls: the first select
// group (usually "Proxy"). Everything else stays in Advanced.
export function mainGroup(status?: Status): GroupState | undefined {
  return status?.groups?.find((g) => g.type === "select");
}

// The node traffic actually leaves from, following nested groups.
export function currentNode(status?: Status): string | undefined {
  const g = mainGroup(status);
  return g?.now || g?.selected;
}

// The automatic member ("pick the fastest"), if the main group has one.
export function autoMember(status?: Status): string | undefined {
  const g = mainGroup(status);
  return g?.members.find((m) => status?.groups?.some((x) => x.name === m && x.type === "url-test"));
}

// exitPath follows the main group through nested groups: the groups passed
// and the node traffic leaves from ("Proxy → Auto → jp-01").
export function exitPath(status?: Status): { path: string[]; exit?: string } {
  const g = mainGroup(status);
  if (!g) return { path: [] };
  const groups = new Map((status?.groups ?? []).map((x) => [x.name, x]));
  const path = [g.name];
  let cur = g.selected;
  for (let i = 0; i < 8 && groups.has(cur); i++) {
    path.push(cur);
    const x = groups.get(cur)!;
    cur = x.selected || x.now || "";
  }
  return { path, exit: g.now || cur || undefined };
}
