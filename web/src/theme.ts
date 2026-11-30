// Appearance: follow the system, or force light or dark. Remembered on this
// device; applied before the first paint (see main.tsx).
export type Theme = "system" | "light" | "dark";

export function getTheme(): Theme {
  try {
    const v = localStorage.getItem("linker.theme");
    if (v === "light" || v === "dark") return v;
  } catch {
    // storage unavailable
  }
  return "system";
}

export function applyTheme(t: Theme) {
  const root = document.documentElement;
  if (t === "system") root.removeAttribute("data-theme");
  else root.setAttribute("data-theme", t);
}

export function setTheme(t: Theme) {
  try {
    localStorage.setItem("linker.theme", t);
  } catch {
    // storage unavailable
  }
  applyTheme(t);
}

// Accent colour on top of the black, white and grey base.
export type Accent = "orange" | "cyan" | "lime" | "red" | "mono";
export const accents: { id: Accent; rgb: string }[] = [
  { id: "orange", rgb: "255 92 41" },
  { id: "cyan", rgb: "8 145 178" },
  { id: "lime", rgb: "101 163 13" },
  { id: "red", rgb: "220 38 38" },
  { id: "mono", rgb: "var(--fg)" },
];

export function getAccent(): Accent {
  try {
    const v = localStorage.getItem("linker.accent");
    if (accents.some((a) => a.id === v)) return v as Accent;
  } catch {
    // storage unavailable
  }
  return "orange";
}

export function applyAccent(a: Accent) {
  const root = document.documentElement;
  if (a === "orange") root.removeAttribute("data-accent");
  else root.setAttribute("data-accent", a);
}

export function setAccent(a: Accent) {
  try {
    localStorage.setItem("linker.accent", a);
  } catch {
    // storage unavailable
  }
  applyAccent(a);
}
