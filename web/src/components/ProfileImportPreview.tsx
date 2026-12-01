import type { ProfileImportResult } from "../api";
import { useT } from "../i18n";

const names = (xs: string[]) => xs.slice(0, 8).join(", ") + (xs.length > 8 ? ` +${xs.length - 8}` : "");

// Shared result contract with the existing Surge/Clash dry-run endpoints.
// Configuration content is never needed to render a preview. Fields past
// the counts are optional: what comes in by name, what it replaces, and
// subscriptions whose lines join the new main group.
export function ProfileImportPreview({ result }: { result: ProfileImportResult }) {
  const { t } = useT();
  return <div className="mt-3 rounded-lg bg-fg/[0.03] p-3 text-[12px]" role="status">
    <div className="font-medium">{t("imp.configCounts", { nodes: result.proxies, groups: result.groups, rules: result.rules })}</div>
    {!!result.proxy_names?.length && <div className="mt-1 truncate text-muted">{t("clash.nodes")}: {names(result.proxy_names)}</div>}
    {!!result.group_names?.length && <div className="truncate text-muted">{t("clash.groups")}: {names(result.group_names)}</div>}
    {result.replaces && (
      <div className="mt-2 space-y-0.5 text-muted">
        <div className="font-medium text-fg">{t("clash.replaces", { p: result.replaces.proxies, g: result.replaces.groups, r: result.replaces.rules })}</div>
        <div>{t("clash.keeps")}</div>
        {!!result.subscriptions_join?.length && <div>{t("clash.subsJoin", { subs: result.subscriptions_join.join(", "), group: result.main_group ?? "" })}</div>}
        <div>{t("clash.restorePoint")}</div>
      </div>
    )}
    {result.dropped?.map((item, index) => <div key={index} className="mt-1 text-bad">{t("imp.skipped", item)}</div>)}
    {result.warnings?.map((warning, index) => <div key={index} className="mt-1 text-warn">{warning}</div>)}
  </div>;
}
