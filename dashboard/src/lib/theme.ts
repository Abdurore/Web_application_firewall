// The colour palette as data. styles.css defines the same values as Tailwind tokens, and
// charts (which need raw colours) import them from here. test/theme.test.ts checks every
// pair below against WCAG AA, so a colour change that hurts readability fails CI.

export const colors = {
  bg: "#0d1117", // page background
  panel: "#151b23", // cards, tables
  panel2: "#1d2531", // hover / raised
  border: "#303b4a",
  text: "#e6edf3",
  muted: "#9aa8b6",
  blocked: "#ff6b4a", // the one accent colour: blocked traffic, focus ring
  allowed: "#6cb8b0", // neutral slate-teal: allowed traffic
  wouldBlock: "#d9ad5b", // desaturated amber: detect-mode "would block"
  ok: "#6cc08b",
} as const;

/** Text colours and the backgrounds they appear on: must be >= 4.5:1. */
export const textPairs: [string, keyof typeof colors, keyof typeof colors][] = [
  ["body text on page", "text", "bg"],
  ["body text on panel", "text", "panel"],
  ["body text on raised panel", "text", "panel2"],
  ["muted text on page", "muted", "bg"],
  ["muted text on panel", "muted", "panel"],
  ["muted text on raised panel", "muted", "panel2"],
  ["blocked label on panel", "blocked", "panel"],
  ["blocked label on raised panel", "blocked", "panel2"],
  ["allowed label on panel", "allowed", "panel"],
  ["would-block label on panel", "wouldBlock", "panel"],
  ["ok label on panel", "ok", "panel"],
  ["ok label on page", "ok", "bg"],
  ["blocked label on page", "blocked", "bg"],
  ["would-block label on page", "wouldBlock", "bg"],
];

/** Non-text graphics (chart marks, focus ring, borders of controls): must be >= 3:1. */
export const graphicPairs: [string, keyof typeof colors, keyof typeof colors][] = [
  ["focus ring on page", "blocked", "bg"],
  ["focus ring on panel", "blocked", "panel"],
  ["allowed series on panel", "allowed", "panel"],
  ["blocked series on panel", "blocked", "panel"],
  ["would-block series on panel", "wouldBlock", "panel"],
  ["control border on panel", "muted", "panel"],
];
