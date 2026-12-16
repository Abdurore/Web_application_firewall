// Events: searchable history from Postgres, with cursor pagination.
//
// The URL is the single source of truth for filters and the current page, e.g.
//   /events?action=blocked&category=xss&cursor=abc&prev=&prev=xyz
// so a view can be bookmarked or shared, and Back/Forward move between pages.
// `prev` is a stack of the cursors of earlier pages ("" = the first page).
import { useMemo, useState } from "react";
import { useSearchParams } from "react-router";
import { ApiError } from "../api/client";
import { useEvents, useRules } from "../api/queries";
import type { EventFilter, WafEvent } from "../api/types";
import { ActionBadge } from "../components/ActionBadge";
import { EventDetail } from "../components/EventDetail";
import { Categories, Excerpt, rowAccent } from "../components/EventRow";
import { PageTitle } from "../components/Layout";
import { Empty, ErrorState, Loading } from "../components/StateViews";
import { fmtDateTime } from "../lib/format";
import { EventFilters, LIMITS, type FilterValues } from "./EventFilters";

const FILTER_KEYS = ["action", "category", "ip", "since", "until", "q", "limit"] as const;

function readFilters(p: URLSearchParams): FilterValues {
  const limit = p.get("limit") ?? "50";
  return {
    action: p.get("action") ?? "",
    category: p.get("category") ?? "",
    ip: p.get("ip") ?? "",
    since: p.get("since") ?? "",
    until: p.get("until") ?? "",
    q: p.get("q") ?? "",
    limit: LIMITS.includes(limit) ? limit : "50",
  };
}

export function Events() {
  const [params, setParams] = useSearchParams();
  const filters = readFilters(params);
  const cursor = params.get("cursor") ?? "";
  const prev = params.getAll("prev");
  const [selected, setSelected] = useState<WafEvent | null>(null);

  const query: EventFilter = { ...filters, cursor };
  const events = useEvents(query);
  const rules = useRules();
  const categories = useMemo(
    () => [...new Set((rules.data?.rules ?? []).map((r) => r.category))].sort(),
    [rules.data],
  );

  const apply = (v: FilterValues) => {
    const next = new URLSearchParams();
    for (const k of FILTER_KEYS) {
      if (v[k] && !(k === "limit" && v[k] === "50")) next.set(k, v[k]);
    }
    setParams(next); // no cursor/prev: a new search starts at page 1
  };

  const goNext = () => {
    const nc = events.data?.next_cursor;
    if (!nc) return;
    const next = new URLSearchParams(params);
    next.append("prev", cursor);
    next.set("cursor", nc);
    setParams(next);
  };

  const goPrev = () => {
    if (prev.length === 0) return;
    const next = new URLSearchParams(params);
    const stack = [...prev];
    const back = stack.pop() ?? "";
    next.delete("prev");
    stack.forEach((c) => next.append("prev", c));
    if (back) next.set("cursor", back);
    else next.delete("cursor");
    setParams(next);
  };

  const badRequest = events.error instanceof ApiError && events.error.status === 400;
  const page = prev.length + 1;

  return (
    <>
      <PageTitle sub="Every stored decision. Filters are kept in the address bar, so you can bookmark or share a view.">
        Events
      </PageTitle>

      {/* key: re-create the form (and its draft state) when the URL filters change, e.g. on Back */}
      <EventFilters
        key={FILTER_KEYS.map((k) => filters[k]).join("|")}
        initial={filters}
        categories={categories}
        onApply={apply}
        errorId={badRequest ? "filter-error" : undefined}
      />

      {badRequest && (
        <p id="filter-error" role="alert" className="mb-4 rounded border border-blocked/50 bg-panel px-3 py-2 text-sm text-blocked">
          Invalid filter: {(events.error as ApiError).message}
        </p>
      )}

      {events.isPending ? (
        <Loading label="Loading events" />
      ) : events.isError ? (
        badRequest ? null : <ErrorState error={events.error} onRetry={() => void events.refetch()} />
      ) : events.data.events.length === 0 ? (
        <Empty
          title={page > 1 ? "No more events" : "No events match these filters"}
          hint={page > 1 ? undefined : "Try a wider time range or reset the filters."}
        />
      ) : (
        <div className="overflow-x-auto rounded-lg border border-line bg-panel" aria-busy={events.isFetching}>
          <table className="w-full text-left text-sm tabular">
            <caption className="sr-only">Events, page {page}, newest first. Activate a request to see its details.</caption>
            <thead>
              <tr className="border-b border-line text-xs text-muted">
                <th scope="col" className="px-3 py-2 font-medium">Time</th>
                <th scope="col" className="px-3 py-2 font-medium">Action</th>
                <th scope="col" className="px-3 py-2 font-medium">Request</th>
                <th scope="col" className="px-3 py-2 font-medium">Client IP</th>
                <th scope="col" className="px-3 py-2 text-right font-medium">Score</th>
                <th scope="col" className="px-3 py-2 font-medium">Categories</th>
                <th scope="col" className="px-3 py-2 font-medium">Excerpt</th>
              </tr>
            </thead>
            <tbody>
              {events.data.events.map((e) => (
                <tr key={e.id ?? e.request_id} className={`border-b border-line/50 hover:bg-panel2 ${rowAccent(e)}`}>
                  <td className="whitespace-nowrap px-3 py-1.5 text-muted">{fmtDateTime(e.time)}</td>
                  <td className="px-3 py-1.5"><ActionBadge action={e.action} /></td>
                  <td className="max-w-[24rem] px-3 py-1.5">
                    {/* The button makes the row keyboard-operable (Tab + Enter). */}
                    <button
                      type="button"
                      onClick={() => setSelected(e)}
                      className="block min-h-6 w-full truncate text-left font-mono text-xs underline decoration-line underline-offset-2 hover:decoration-ink"
                      title={`${e.method} ${e.path}`}
                      aria-label={`Details for ${e.method} ${e.path}`}
                    >
                      <span className="text-muted">{e.method}</span> {e.path}
                    </button>
                  </td>
                  <td className="px-3 py-1.5 font-mono text-xs">{e.client_ip}</td>
                  <td className="px-3 py-1.5 text-right">{e.score}</td>
                  <td className="px-3 py-1.5"><Categories list={e.categories} /></td>
                  <td className="px-3 py-1.5"><Excerpt text={e.excerpt} clamp /></td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      <nav aria-label="Pagination" className="mt-4 flex items-center gap-3">
        <button
          type="button"
          onClick={goPrev}
          disabled={prev.length === 0}
          className="min-h-9 rounded border border-line px-3 text-sm hover:bg-panel2 disabled:cursor-not-allowed disabled:opacity-50"
        >
          Previous
        </button>
        <span className="text-sm text-muted">Page {page}</span>
        <button
          type="button"
          onClick={goNext}
          disabled={!events.data?.next_cursor}
          className="min-h-9 rounded border border-line px-3 text-sm hover:bg-panel2 disabled:cursor-not-allowed disabled:opacity-50"
        >
          Next
        </button>
      </nav>

      <EventDetail event={selected} onClose={() => setSelected(null)} />
    </>
  );
}
