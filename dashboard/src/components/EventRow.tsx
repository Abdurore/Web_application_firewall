// Shared bits for event tables (Live and Events pages).
// SECURITY: path and excerpt are attacker-controlled. They are rendered as plain React text
// children, which React escapes, so "<script>" shows up as those characters and never runs.
import type { WafEvent } from "../api/types";
import { categoryLabel } from "../lib/format";
import { isBlockedAction } from "./ActionBadge";

export function rowAccent(e: WafEvent) {
  if (isBlockedAction(e.action)) return "shadow-[inset_3px_0_0_var(--color-blocked)]";
  if (e.action === "would_block") return "shadow-[inset_3px_0_0_var(--color-would)]";
  return "";
}

export function Categories({ list }: { list: string[] | null }) {
  if (!list || list.length === 0) return <span className="text-muted">–</span>;
  return <>{list.map(categoryLabel).join(", ")}</>;
}

export function Excerpt({ text, clamp = false }: { text: string; clamp?: boolean }) {
  if (!text) return <span className="text-muted">–</span>;
  return (
    <code className={`font-mono text-xs break-all ${clamp ? "line-clamp-1 max-w-[28ch]" : "whitespace-pre-wrap"}`}>{text}</code>
  );
}
