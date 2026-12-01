import { changeText } from "../errors";
import { useEffect, useState } from "react";
import { Check, RotateCcw, Save } from "lucide-react";
import { api } from "../api";
import { useApp } from "../state";
import { useT } from "../i18n";
import { PageHeader, useToast, PageLoad } from "../components/ui";

export default function Profile() {
  const { refresh } = useApp();
  const toast = useToast();
  const { t } = useT();
  const [yaml, setYAML] = useState("");
  const [orig, setOrig] = useState("");
  const [rev, setRev] = useState("");
  const [loadError, setLoadError] = useState<unknown>();
  const load = async () => {
    try {
      const p = await api.profile();
      setYAML(p.yaml);
      setOrig(p.yaml);
      setRev(p.revision);
      setLoadError(undefined);
    } catch (e) {
      setLoadError(e);
    }
  };
  useEffect(() => {
    load();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);
  const dirty = yaml !== orig;
  const save = async (dry: boolean) => {
    try {
      const ch = await api.putProfile(yaml, rev, dry);
      toast.ok(
        dry
          ? t("prof.valid")
          : changeText(ch, t) + (ch.reloaded ? ` · ${t("prof.reloaded")}` : ""),
      );
      ch.warnings?.forEach((w) => toast.fail(w));
      if (!dry) {
        await load();
        refresh();
      }
    } catch (e) {
      toast.fail(e);
    }
  };
  return (
    <>
      <PageHeader
        title={t("prof.title")}
        subtitle={rev ? t("prof.subtitle", { rev }) : "profile.yaml"}
      >
        <button
          className="btn-ghost"
          disabled={!dirty}
          onClick={() => setYAML(orig)}
        >
          <RotateCcw size={13} /> {t("prof.revert")}
        </button>
        <button
          className="btn-ghost"
          disabled={!rev}
          onClick={() => save(true)}
        >
          <Check size={13} /> {t("prof.check")}
        </button>
        <button
          className="btn-primary"
          disabled={!dirty}
          onClick={() => save(false)}
        >
          <Save size={13} /> {t("prof.save")}
        </button>
      </PageHeader>
      <div className="flex flex-1 flex-col px-10 pb-10">
        {!rev ? (
          <PageLoad error={loadError} onRetry={load} />
        ) : (
          <textarea
            spellCheck={false}
            aria-label={t("prof.yamlLabel")}
            className="card min-h-0 flex-1 resize-none p-4 font-mono text-[12px] leading-relaxed outline-none focus:ring-2 focus:ring-accent/30"
            value={yaml}
            onChange={(e) => setYAML(e.target.value)}
          />
        )}
      </div>
    </>
  );
}
