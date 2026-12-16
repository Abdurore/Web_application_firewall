// Formatting helpers. All use the built-in Intl API, in the browser's locale.

const timeFmt = new Intl.DateTimeFormat(undefined, {
  hour: "2-digit",
  minute: "2-digit",
  second: "2-digit",
});
const dateTimeFmt = new Intl.DateTimeFormat(undefined, {
  year: "numeric",
  month: "short",
  day: "2-digit",
  hour: "2-digit",
  minute: "2-digit",
  second: "2-digit",
});
const shortFmt = new Intl.DateTimeFormat(undefined, {
  month: "short",
  day: "numeric",
  hour: "2-digit",
  minute: "2-digit",
});
const hmFmt = new Intl.DateTimeFormat(undefined, { hour: "2-digit", minute: "2-digit" });
const numFmt = new Intl.NumberFormat();

export const fmtTime = (iso: string) => timeFmt.format(new Date(iso));
export const fmtDateTime = (iso: string) => dateTimeFmt.format(new Date(iso));
export const fmtHM = (iso: string) => hmFmt.format(new Date(iso));
export const fmtShort = (iso: string) => shortFmt.format(new Date(iso));
export const fmtNum = (n: number) => numFmt.format(n);

/** "12.5%" with one decimal, or "0%" when there is nothing to divide. */
export function fmtPercent(part: number, whole: number): string {
  if (whole <= 0) return "0%";
  const p = (part / whole) * 100;
  return `${p >= 10 || p === 0 ? Math.round(p) : p.toFixed(1)}%`;
}

/** datetime-local value ("2026-12-06T10:30") -> RFC3339 UTC, or "" if empty/invalid. */
export function localToRFC3339(v: string): string {
  if (!v) return "";
  const d = new Date(v);
  return Number.isNaN(d.getTime()) ? "" : d.toISOString().replace(/\.\d{3}Z$/, "Z");
}

/** RFC3339 -> datetime-local value in the browser's timezone, or "" if invalid. */
export function rfc3339ToLocal(v: string): string {
  if (!v) return "";
  const d = new Date(v);
  if (Number.isNaN(d.getTime())) return "";
  const pad = (n: number) => String(n).padStart(2, "0");
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export const ACTION_LABEL: Record<string, string> = {
  allowed: "Allowed",
  blocked: "Blocked",
  would_block: "Would block",
  blocked_oversize: "Blocked (too large)",
};

export const CATEGORY_LABEL: Record<string, string> = {
  sqli: "SQL injection",
  xss: "Cross-site scripting",
  "path-traversal": "Path traversal",
};
export const categoryLabel = (c: string) => CATEGORY_LABEL[c] ?? c;
