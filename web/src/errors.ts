import type { T } from "./i18n";

// humanize turns the daemon's technical error messages that people meet
// most (a bad subscription address, a busy port, no system proxy on this
// system) into plain words with a next step. Other messages are left
// alone: the daemon's own text, with its suggestion, is still accurate.
// The raw message stays available as `raw` (shown on hover).
export interface Human {
  text: string;
  hint?: string;
  raw: string;
}

export function humanize(message: string, t: T): Human | undefined {
  const raw = message;
  let m: RegExpMatchArray | null;
  if ((m = message.match(/^fetch: HTTP (\d{3})/))) {
    const code = m[1];
    return { text: t(code === "404" ? "err.sub404" : code === "401" || code === "403" ? "err.subDenied" : "err.subHttp", { code }), hint: t("err.subHttpHint"), raw };
  }
  if (/subscription is neither share links, base64 nor Clash YAML/.test(message)) return { text: t("err.subFormat"), hint: t("err.subFormatHint"), raw };
  if (/^fetch: /.test(message) && /(connection refused|no such host|i\/o timeout|deadline exceeded|network is unreachable|connection reset|tls:|x509|EOF)/i.test(message))
    return { text: t("err.subNetwork"), hint: t("err.subNetworkHint"), raw };
  if ((m = message.match(/listen tcp ([^:]+:\d+): bind: address already in use/))) return { text: t("err.portBusy", { addr: m[1] }), hint: t("err.portBusyHint"), raw };
  if (/system proxy is not supported on this platform/.test(message)) return { text: t("err.sysproxyNA"), hint: t("err.sysproxyNAHint"), raw };
  return undefined;
}
