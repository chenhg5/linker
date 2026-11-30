export function bytes(n: number): string {
  if (n >= 1 << 30) return `${(n / (1 << 30)).toFixed(1)} GB`;
  if (n >= 1 << 20) return `${(n / (1 << 20)).toFixed(1)} MB`;
  if (n >= 1 << 10) return `${(n / (1 << 10)).toFixed(n >= 10 << 10 ? 0 : 1)} KB`;
  return `${n} B`;
}

export function speed(bps: number): string {
  return `${bytes(bps)}/s`;
}

export function appName(path?: string): string {
  if (!path) return "";
  const base = path.split(/[\\/]/).pop() ?? path;
  // /Applications/Foo.app/Contents/MacOS/Foo -> Foo
  const m = path.match(/([^/]+)\.app\//);
  return m ? m[1] : base.replace(/\.exe$/i, "");
}

export function age(iso: string): string {
  const s = Math.max(0, (Date.now() - new Date(iso).getTime()) / 1000);
  if (s < 60) return `${Math.floor(s)}s`;
  if (s < 3600) return `${Math.floor(s / 60)}m`;
  return `${Math.floor(s / 3600)}h`;
}
