// Shows an event's action as icon + text, so status never depends on colour alone
// (WCAG 1.4.1).
import type { Action } from "../api/types";
import { ACTION_LABEL } from "../lib/format";
import { BlockIcon, CheckIcon, WarnIcon } from "./icons";

const style: Record<Action, string> = {
  allowed: "text-allowed border-allowed/40",
  blocked: "text-blocked border-blocked/60",
  blocked_oversize: "text-blocked border-blocked/60",
  would_block: "text-would border-would/60 border-dashed",
};

export function ActionBadge({ action }: { action: Action }) {
  const Icon = action === "allowed" ? CheckIcon : action === "would_block" ? WarnIcon : BlockIcon;
  return (
    <span
      className={`inline-flex items-center gap-1 whitespace-nowrap rounded border px-1.5 py-0.5 text-xs font-medium ${style[action] ?? "text-muted border-line"}`}
    >
      <Icon width={12} height={12} />
      {ACTION_LABEL[action] ?? action}
    </span>
  );
}

export function isBlockedAction(a: string) {
  return a === "blocked" || a === "blocked_oversize";
}
