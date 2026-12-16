// useEventStream: subscribes to the gateway's live feed (Server-Sent Events).
//
// - Plain EventSource on our own origin: no auth header needed, the proxy adds it.
// - Newest event first, at most `cap` kept in memory.
// - Pause keeps receiving but holds new events aside (also capped) until resume.
// - On error we close the connection ourselves and reconnect with exponential backoff
//   (1s, 2s, 4s ... 30s max, plus a little random jitter). We do this instead of relying
//   on EventSource's built-in retry because the built-in one retries forever at a fixed
//   pace and gives up silently on some errors (e.g. a 401 or 502 from the proxy).
// - `announcement` is a short summary for screen readers, updated at most every
//   `announceEveryMs`, never per event.
import { useCallback, useEffect, useRef, useState } from "react";
import { STREAM_URL } from "../api/client";
import type { WafEvent } from "../api/types";

export type StreamStatus = "connecting" | "live" | "reconnecting" | "offline";

/** The subset of EventSource we use, so tests can pass a fake. */
export interface StreamSource {
  onopen: ((this: never, ev: Event) => unknown) | null;
  onmessage: ((this: never, ev: MessageEvent) => unknown) | null;
  onerror: ((this: never, ev: Event) => unknown) | null;
  close(): void;
}

export interface StreamOptions {
  cap?: number;
  announceEveryMs?: number;
  createSource?: (url: string) => StreamSource;
  random?: () => number; // for jitter; tests pass () => 0
}

export const BASE_DELAY_MS = 1000;
export const MAX_DELAY_MS = 30_000;

/** Delay before reconnect attempt n (0-based): 1s, 2s, 4s, ... capped, + up to 20% jitter. */
export function backoffDelay(attempt: number, random: () => number = Math.random): number {
  const base = Math.min(MAX_DELAY_MS, BASE_DELAY_MS * 2 ** attempt);
  return Math.round(base + base * 0.2 * random());
}

function isBlocked(e: WafEvent) {
  return e.action === "blocked" || e.action === "blocked_oversize";
}

export function useEventStream(options: StreamOptions = {}) {
  const {
    cap = 200,
    announceEveryMs = 10_000,
    createSource = (url: string) => new EventSource(url) as unknown as StreamSource,
    random = Math.random,
  } = options;

  const [events, setEvents] = useState<WafEvent[]>([]);
  const [pendingCount, setPendingCount] = useState(0);
  const [paused, setPaused] = useState(false);
  const [status, setStatus] = useState<StreamStatus>("connecting");
  const [retryAt, setRetryAt] = useState<number | null>(null);
  const [announcement, setAnnouncement] = useState("");

  // Refs hold values the long-lived EventSource callbacks need to read "right now",
  // without restarting the connection whenever they change.
  const pausedRef = useRef(false);
  const pendingRef = useRef<WafEvent[]>([]); // events held while paused, newest first
  const unannounced = useRef({ total: 0, blocked: 0 });
  const factoryRef = useRef(createSource);
  const randomRef = useRef(random);

  useEffect(() => {
    let source: StreamSource | null = null;
    let timer: ReturnType<typeof setTimeout> | undefined;
    let attempt = 0;
    let stopped = false;

    const connect = () => {
      if (stopped) return;
      setStatus(attempt === 0 ? "connecting" : "reconnecting");
      setRetryAt(null);
      source = factoryRef.current(STREAM_URL);

      source.onopen = () => {
        attempt = 0; // healthy again: the next failure starts the backoff from 1s
        setStatus("live");
      };
      source.onmessage = (msg: MessageEvent) => {
        let ev: WafEvent;
        try {
          ev = JSON.parse(String(msg.data)) as WafEvent;
        } catch {
          return; // ignore anything that is not an event
        }
        if (pausedRef.current) {
          pendingRef.current = [ev, ...pendingRef.current].slice(0, cap);
          setPendingCount(pendingRef.current.length);
          return;
        }
        unannounced.current.total += 1;
        if (isBlocked(ev)) unannounced.current.blocked += 1;
        setEvents((list) => [ev, ...list].slice(0, cap));
      };
      source.onerror = () => {
        source?.close();
        source = null;
        const delay = backoffDelay(attempt, randomRef.current);
        attempt += 1;
        setStatus(attempt >= 4 ? "offline" : "reconnecting");
        setRetryAt(Date.now() + delay);
        timer = setTimeout(connect, delay);
      };
    };

    connect();
    return () => {
      stopped = true;
      clearTimeout(timer);
      source?.close();
    };
  }, [cap]);

  // Screen-reader summary, throttled.
  useEffect(() => {
    const id = setInterval(() => {
      const { total, blocked } = unannounced.current;
      if (total === 0 || pausedRef.current) return;
      unannounced.current = { total: 0, blocked: 0 };
      setAnnouncement(
        `${total} new ${total === 1 ? "event" : "events"}, ${blocked} blocked.`,
      );
    }, announceEveryMs);
    return () => clearInterval(id);
  }, [announceEveryMs]);

  const pause = useCallback(() => {
    pausedRef.current = true;
    setPaused(true);
  }, []);

  const resume = useCallback(() => {
    pausedRef.current = false;
    setPaused(false);
    const held = pendingRef.current;
    pendingRef.current = [];
    setPendingCount(0);
    if (held.length > 0) setEvents((list) => [...held, ...list].slice(0, cap));
  }, [cap]);

  const clear = useCallback(() => {
    setEvents([]);
    pendingRef.current = [];
    setPendingCount(0);
  }, []);

  return { events, pending: pendingCount, paused, status, retryAt, announcement, pause, resume, clear };
}
