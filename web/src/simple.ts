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
