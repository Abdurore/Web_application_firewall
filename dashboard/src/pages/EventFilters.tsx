// The filter form for the Events page. It keeps its own draft state while you type and
// only writes to the URL when you press "Apply", so each search is one history entry.
import { useState, type FormEvent } from "react";
import { ACTIONS } from "../api/types";
import { ACTION_LABEL, categoryLabel, localToRFC3339, rfc3339ToLocal } from "../lib/format";

export interface FilterValues {
  action: string;
  category: string;
  ip: string;
  since: string; // RFC3339
  until: string; // RFC3339
  q: string;
  limit: string;
}

export const LIMITS = ["25", "50", "100", "200"];

const field = "min-h-9 w-full rounded border border-muted/60 bg-bg px-2 text-sm text-ink";

export function EventFilters({
  initial,
  categories,
  onApply,
  errorId,
}: {
  initial: FilterValues;
  categories: string[];
  onApply: (v: FilterValues) => void;
  errorId?: string;
}) {
  const [draft, setDraft] = useState({
    ...initial,
    since: rfc3339ToLocal(initial.since),
    until: rfc3339ToLocal(initial.until),
  });
  const set = (k: keyof FilterValues) => (e: { target: { value: string } }) => setDraft((d) => ({ ...d, [k]: e.target.value }));

  const submit = (e: FormEvent) => {
    e.preventDefault();
    onApply({ ...draft, since: localToRFC3339(draft.since), until: localToRFC3339(draft.until) });
  };
  const reset = () => {
    const empty = { action: "", category: "", ip: "", since: "", until: "", q: "", limit: "50" };
    setDraft(empty);
    onApply(empty);
  };

  return (
    <form
      onSubmit={submit}
      aria-label="Filter events"
      aria-describedby={errorId}
      className="mb-4 grid grid-cols-2 gap-3 rounded-lg border border-line bg-panel p-4 md:grid-cols-4 xl:grid-cols-8"
    >
      <label className="flex flex-col gap-1 text-xs text-muted">
        Action
        <select className={field} value={draft.action} onChange={set("action")}>
          <option value="">Any</option>
          {ACTIONS.map((a) => (
            <option key={a} value={a}>
              {ACTION_LABEL[a]}
            </option>
          ))}
        </select>
      </label>
      <label className="flex flex-col gap-1 text-xs text-muted">
        Category
        <select className={field} value={draft.category} onChange={set("category")}>
          <option value="">Any</option>
          {categories.map((c) => (
            <option key={c} value={c}>
              {categoryLabel(c)}
            </option>
          ))}
        </select>
      </label>
      <label className="flex flex-col gap-1 text-xs text-muted">
        Client IP
        <input className={`${field} font-mono`} value={draft.ip} onChange={set("ip")} placeholder="127.0.0.1" inputMode="decimal" />
      </label>
      <label className="flex flex-col gap-1 text-xs text-muted">
        From
        <input className={field} type="datetime-local" value={draft.since} onChange={set("since")} />
      </label>
      <label className="flex flex-col gap-1 text-xs text-muted">
        To
        <input className={field} type="datetime-local" value={draft.until} onChange={set("until")} />
      </label>
      <label className="flex flex-col gap-1 text-xs text-muted">
        Search
        <input className={field} type="search" value={draft.q} onChange={set("q")} placeholder="path, excerpt, request ID" />
      </label>
      <label className="flex flex-col gap-1 text-xs text-muted">
        Per page
        <select className={field} value={draft.limit} onChange={set("limit")}>
          {LIMITS.map((l) => (
            <option key={l}>{l}</option>
          ))}
        </select>
      </label>
      <div className="flex items-end gap-2">
        <button type="submit" className="min-h-9 flex-1 rounded border border-blocked bg-blocked px-3 text-sm font-semibold text-bg hover:brightness-110">
          Apply
        </button>
        <button type="button" onClick={reset} className="min-h-9 rounded border border-line px-3 text-sm hover:bg-panel2">
          Reset
        </button>
      </div>
    </form>
  );
}
