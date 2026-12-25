// Checks web/src/i18n.tsx: counts take each language's plural form, and the
// system's languages pick one of ours.
// node scripts/check-i18n.mjs
import { build } from "esbuild";

const out = await build({
  entryPoints: [new URL("../src/i18n.tsx", import.meta.url).pathname],
  bundle: true, format: "esm", write: false, platform: "node", external: ["react", "react/jsx-runtime"],
  // Only the pure functions are used here; React stays out.
  plugins: [{ name: "no-react", setup(b) {
    b.onResolve({ filter: /^react/ }, (a) => ({ path: a.path, namespace: "stub" }));
    b.onLoad({ filter: /.*/, namespace: "stub" }, () => ({ contents: "const f = () => ({}); export const createContext = f, useCallback = f, useContext = f, useEffect = f, useState = f, jsx = f, jsxs = f, Fragment = f;" }));
  } }],
});
const { format, systemLang, dateLocale, isZh } = await import("data:text/javascript;base64," + Buffer.from(out.outputFiles[0].text).toString("base64"));
let bad = 0;
const same = (got, want, what) => {
  if (got === want) return;
  console.error(`${what}: ${JSON.stringify(got)}, want ${JSON.stringify(want)}`);
  bad++;
};
const ru = "{n, plural, one {# сервер} few {# сервера} many {# серверов} other {# сервера}} из {total}";
for (const [n, want] of [[0, "серверов"], [1, "сервер"], [2, "сервера"], [5, "серверов"], [11, "серверов"], [21, "сервер"], [22, "сервера"], [112, "серверов"], [1.5, "сервера"]])
  same(format(ru, { n, total: 9 }, "ru"), `${n} ${want} из 9`, `ru ${n}`);
const en = "{n, plural, one {# line} other {# lines}}";
for (const [n, want] of [[0, "0 lines"], [1, "1 line"], ["1", "1 line"], [21, "21 lines"]]) same(format(en, { n }, "en"), want, `en ${n}`);
for (const [tags, want] of [[["ru-RU", "en-US"], "ru"], [["ru"], "ru"], [["uk-UA", "ru"], "ru"], [["en-GB", "ru"], "en"], [["zh-Hant-HK"], "zh-TW"], [["zh-CN", "ru"], "zh"], [["fr", "de"], "en"], [[], "en"]])
  same(systemLang(tags), want, `system ${tags}`);
same(dateLocale("ru"), "ru-RU", "dates");
same([isZh("en"), isZh("zh"), isZh("zh-TW"), isZh("ru")].join(), "false,true,true,false", "isZh");
if (bad) process.exit(1);
console.log("ok: i18n");
