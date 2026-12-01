import type { ProfileImportResult } from "../api";
import { useT } from "../i18n";

// Shared result contract with the existing Surge/Clash dry-run endpoints.
// Configuration content is never needed to render a preview.
export function ProfileImportPreview({ result }: { result: ProfileImportResult }) {
  const { t } = useT();
  return <div className="mt-3 rounded-lg bg-fg/[0.03] p-3 text-[12px]" role="status">
    <div className="font-medium">{t("imp.configCounts", { nodes: result.proxies, groups: result.groups, rules: result.rules })}</div>
    {result.dropped?.map((item, index) => <div key={index} className="mt-1 text-bad">{t("imp.skipped", item)}</div>)}
    {result.warnings?.map((warning, index) => <div key={index} className="mt-1 text-warn">{warning}</div>)}
  </div>;
}
