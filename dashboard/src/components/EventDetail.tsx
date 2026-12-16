// Detail panel for one event, using the native <dialog> element: showModal() gives us a
// focus trap, Esc to close, and returns focus to the opener, all for free.
import { useEffect, useRef, useState } from "react";
import { useRules } from "../api/queries";
import type { WafEvent } from "../api/types";
import { categoryLabel, fmtDateTime } from "../lib/format";
import { ActionBadge } from "./ActionBadge";
import { Excerpt } from "./EventRow";

export function EventDetail({ event, onClose }: { event: WafEvent | null; onClose: () => void }) {
  const ref = useRef<HTMLDialogElement>(null);
  const rules = useRules();
  const [copied, setCopied] = useState(false);

  useEffect(() => {
    const d = ref.current;
    if (!d) return;
    if (event && !d.open) d.showModal();
    if (!event && d.open) d.close();
    setCopied(false);
  }, [event]);

  const ruleName = (id: string) => rules.data?.rules.find((r) => r.id === id)?.name;

  const copy = async () => {
    if (!event) return;
    try {
      await navigator.clipboard.writeText(event.request_id);
      setCopied(true);
    } catch {
      setCopied(false);
    }
  };

  return (
    <dialog
      ref={ref}
      onClose={onClose}
      aria-labelledby="event-detail-title"
      className="m-auto w-[min(42rem,calc(100vw-2rem))] rounded-lg border border-line bg-panel p-0 text-ink"
    >
      {event && (
        <div className="p-5">
          <div className="flex items-start justify-between gap-4">
            <h2 id="event-detail-title" className="text-lg font-semibold">
              Event details
            </h2>
            <button
              type="button"
              onClick={() => ref.current?.close()}
              className="min-h-8 rounded border border-line px-3 text-sm hover:bg-panel2"
            >
              Close
            </button>
          </div>
          <dl className="mt-4 grid grid-cols-[9rem_1fr] gap-x-4 gap-y-2 text-sm">
            <dt className="text-muted">Request ID</dt>
            <dd className="flex flex-wrap items-center gap-2">
              <code className="font-mono text-xs break-all">{event.request_id}</code>
              <button type="button" onClick={() => void copy()} className="min-h-6 rounded border border-line px-2 text-xs hover:bg-panel2">
                {copied ? "Copied" : "Copy"}
              </button>
            </dd>
            <dt className="text-muted">Time</dt>
            <dd className="tabular">{fmtDateTime(event.time)}</dd>
            <dt className="text-muted">Action</dt>
            <dd>
              <ActionBadge action={event.action} /> <span className="text-muted">({event.mode} mode)</span>
            </dd>
            <dt className="text-muted">Request</dt>
            <dd className="font-mono text-xs break-all">
              {event.method} {event.path}
            </dd>
            <dt className="text-muted">Client IP</dt>
            <dd className="font-mono text-xs">{event.client_ip}</dd>
            <dt className="text-muted">Score</dt>
            <dd className="tabular">{event.score}</dd>
            <dt className="text-muted">Matched rules</dt>
            <dd>
              {event.matched_rule_ids && event.matched_rule_ids.length > 0 ? (
                <ul className="flex flex-col gap-0.5">
                  {event.matched_rule_ids.map((id) => (
                    <li key={id}>
                      <code className="font-mono text-xs">{id}</code>
                      {ruleName(id) && <span className="text-muted"> {ruleName(id)}</span>}
                    </li>
                  ))}
                </ul>
              ) : (
                <span className="text-muted">None</span>
              )}
            </dd>
            <dt className="text-muted">Categories</dt>
            <dd>{event.categories?.length ? event.categories.map(categoryLabel).join(", ") : <span className="text-muted">None</span>}</dd>
            <dt className="text-muted">Excerpt</dt>
            <dd className="rounded bg-bg px-2 py-1.5">
              <Excerpt text={event.excerpt} />
            </dd>
            <dt className="text-muted">Duration</dt>
            <dd className="tabular">{event.duration_ms} ms</dd>
            <dt className="text-muted">Upstream status</dt>
            <dd className="tabular">{event.upstream_status || <span className="text-muted">not forwarded</span>}</dd>
          </dl>
        </div>
      )}
    </dialog>
  );
}
