// Guess where a node is from its name, so people see "🇯🇵 日本" instead of
// "vless-jp-03". Providers name nodes in many ways: flags, ISO codes,
// English or Chinese place names.

interface Region {
  code: string;
  flag: string;
  zh: string;
  en: string;
  keys: RegExp;
}

const regions: Region[] = [
  { code: "HK", flag: "🇭🇰", zh: "香港", en: "Hong Kong", keys: /🇭🇰|\bhk\b|\bhkg\b|hong ?kong|香港|港/i },
  { code: "TW", flag: "🇹🇼", zh: "台湾", en: "Taiwan", keys: /🇹🇼|\btw\b|\btpe\b|taiwan|hinet|台湾|台灣|台北/i },
  { code: "JP", flag: "🇯🇵", zh: "日本", en: "Japan", keys: /🇯🇵|\bjp\b|\bnrt\b|\bhnd\b|\bkix\b|japan|tokyo|osaka|日本|东京|東京|大阪/i },
  { code: "SG", flag: "🇸🇬", zh: "新加坡", en: "Singapore", keys: /🇸🇬|\bsg\b|singapore|新加坡|狮城/i },
  { code: "KR", flag: "🇰🇷", zh: "韩国", en: "Korea", keys: /🇰🇷|\bkr\b|korea|seoul|韩国|首尔/i },
  { code: "US", flag: "🇺🇸", zh: "美国", en: "United States", keys: /🇺🇸|\bus\b|\busa\b|united states|america|los angeles|\bla\b|\blax\b|\bsjc\b|\bsea\b|\bnyc\b|san jose|seattle|new york|dallas|chicago|美国|洛杉矶|硅谷|西雅图|圣何塞/i },
  { code: "GB", flag: "🇬🇧", zh: "英国", en: "United Kingdom", keys: /🇬🇧|\buk\b|\bgb\b|united kingdom|britain|london|英国|伦敦/i },
  { code: "DE", flag: "🇩🇪", zh: "德国", en: "Germany", keys: /🇩🇪|\bde\b|germany|frankfurt|berlin|德国|法兰克福/i },
  { code: "FR", flag: "🇫🇷", zh: "法国", en: "France", keys: /🇫🇷|\bfr\b|france|paris|法国|巴黎/i },
  { code: "NL", flag: "🇳🇱", zh: "荷兰", en: "Netherlands", keys: /🇳🇱|\bnl\b|netherlands|amsterdam|荷兰/i },
  { code: "CA", flag: "🇨🇦", zh: "加拿大", en: "Canada", keys: /🇨🇦|\bca\b|canada|toronto|vancouver|加拿大/i },
  { code: "AU", flag: "🇦🇺", zh: "澳大利亚", en: "Australia", keys: /🇦🇺|\bau\b|australia|sydney|澳大利亚|澳洲|悉尼/i },
  { code: "IN", flag: "🇮🇳", zh: "印度", en: "India", keys: /🇮🇳|\bin\b|india|mumbai|印度/i },
  { code: "TR", flag: "🇹🇷", zh: "土耳其", en: "Turkey", keys: /🇹🇷|\btr\b|turkey|istanbul|土耳其/i },
  { code: "RU", flag: "🇷🇺", zh: "俄罗斯", en: "Russia", keys: /🇷🇺|\bru\b|russia|moscow|俄罗斯/i },
];

export interface Place {
  flag: string;
  place: string; // "日本" / "Japan"
  label: string; // the node name without flag emoji
}

const flagEmoji = /[\u{1F1E6}-\u{1F1FF}]{2}/gu;

function flagOf(code: string) {
  return [...code.toUpperCase()].map((c) => String.fromCodePoint(0x1f1e6 + c.charCodeAt(0) - 65)).join("");
}

function countryName(code: string, zh: boolean) {
  const known = regions.find((r) => r.code === code.toUpperCase());
  if (known) return zh ? known.zh : known.en;
  try {
    return new Intl.DisplayNames([zh ? "zh-CN" : "en"], { type: "region" }).of(code.toUpperCase()) ?? code;
  } catch {
    return code;
  }
}

// placeOf prefers the country measured through the node (country, from
// Linker's exit check) and falls back to guessing from the node's name.
export function placeOf(name: string, zh: boolean, country?: string): Place {
  const label = name.replace(flagEmoji, "").replace(/\s+/g, " ").trim() || name;
  if (country && /^[A-Za-z]{2}$/.test(country)) {
    return { flag: flagOf(country), place: countryName(country, zh), label };
  }
  const r = regions.find((x) => x.keys.test(name.replace(/[-_|·]/g, " ")));
  if (!r) return { flag: "🌐", place: zh ? "其他地区" : "Elsewhere", label };
  return { flag: r.flag, place: zh ? r.zh : r.en, label };
}

export type Quality = "great" | "ok" | "slow" | "down" | "unknown";

export function qualityOf(ms?: number, error?: string): Quality {
  if (error) return "down";
  if (ms === undefined) return "unknown";
  if (ms < 200) return "great";
  if (ms < 500) return "ok";
  return "slow";
}
