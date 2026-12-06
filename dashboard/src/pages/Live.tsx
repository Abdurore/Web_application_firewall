// Live: every WAF decision as it happens, via Server-Sent Events.
import { useEffect, useState } from "react";
import { ActionBadge } from "../components/ActionBadge";
import { Categories, Excerpt, rowAccent } from "../components/EventRow";
import { DotIcon, PauseIcon, PlayIcon, RetryIcon, WarnIcon, DownIcon } from "../components/icons";
import { PageTitle } from "../components/Layout";
import { Empty } from "../components/StateViews";
import { fmtNum, fmtTime } from "../lib/format";
import { useEventStream, type StreamOptions, type StreamStatus } from "../live/useEventStream";

// Counts down to `at`. Rendered with key={at}, so it starts fresh for every new retry time.
function Countdown({ at }: { at: number }) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), 500);
    return () => clearInterval(id);
  }, []);
  const secs = Math.max(0, Math.ceil((at - now) / 1000));
  return <span className="font-normal text-muted">(next try in {secs}s)</span>;
}

function ConnectionStatus({ status, retryAt }: { status: StreamStatus; retryAt: number | null }) {
  const map = {
    connecting: { text: "Connecting…", cls: "text-muted", Icon: RetryIcon },
    live: { text: "Live", cls: "text-ok", Icon: DotIcon },
    reconnecting: { text: "Connection lost, reconnecting", cls: "text-would", Icon: WarnIcon },
    offline: { text: "Offline, still retrying", cls: "text-blocked", Icon: DownIcon },
  } as const;
  const v = map[status];
  return (
    // role=status: changes are announced politely, and only when the status changes.
    <p role="status" className={`inline-flex items-center gap-1.5 text-sm font-medium ${v.cls}`}>
      <v.Icon width={14} height={14} />
      {v.text}
      {retryAt !== null && status !== "live" && <Countdown key={retryAt} at={retryAt} />}
    </p>
  );
}

export function Live({ streamOptions }: { streamOptions?: StreamOptions }) {
  const s = useEventStream(streamOptions);

  return (
    <>
      <PageTitle sub="Every decision the gateway makes, newest first. Keeps the latest 200.">Live traffic</PageTitle>

      <div className="mb-4 flex flex-wrap items-center gap-x-6 gap-y-3">
        <ConnectionStatus status={s.status} retryAt={s.retryAt} />
        <button
          type="button"
          onClick={s.paused ? s.resume : s.pause}
          aria-pressed={s.paused}
          className="inline-flex min-h-9 items-center gap-1.5 rounded border border-line bg-panel px-3 text-sm hover:bg-panel2"
        >
          {s.paused ? <PlayIcon width={14} height={14} /> : <PauseIcon width={14} height={14} />}
          {s.paused ? "Resume" : "Pause"}
        </button>
        <button
          type="button"
          onClick={s.clear}
          className="inline-flex min-h-9 items-center rounded border border-line px-3 text-sm text-muted hover:bg-panel2 hover:text-ink"
        >
          Clear
        </button>
        {s.paused && (
          <p className="text-sm text-would">
            Paused. {fmtNum(s.pending)} new {s.pending === 1 ? "event" : "events"} waiting, resume to show.
          </p>
        )}
      </div>

      {/* Screen-reader summary: updated at most every 10 s, never per row. */}
      <div aria-live="polite" aria-atomic="true" className="sr-only">
        {s.announcement}
      </div>

      {s.events.length === 0 ? (
        <Empty
          title={s.status === "live" ? "Waiting for traffic" : "No events yet"}
          hint="Send some requests through the gateway, for example: scripts/generate-traffic.sh 5"
        />
      ) : (
        <div className="overflow-x-auto rounded-lg border border-line bg-panel">
          <table className="w-full text-left text-sm tabular">
            <caption className="sr-only">Live events, newest first</caption>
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
              {s.events.map((e) => (
                <tr key={e.request_id + e.time} className={`row-new border-b border-line/50 ${rowAccent(e)}`}>
                  <td className="whitespace-nowrap px-3 py-1.5 text-muted">{fmtTime(e.time)}</td>
                  <td className="px-3 py-1.5"><ActionBadge action={e.action} /></td>
                  <td className="max-w-[22rem] truncate px-3 py-1.5 font-mono text-xs" title={`${e.method} ${e.path}`}>
                    <span className="text-muted">{e.method}</span> {e.path}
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
    </>
  );
}
