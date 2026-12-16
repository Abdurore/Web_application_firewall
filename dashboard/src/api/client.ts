// Tiny fetch wrapper for the admin API.
//
// Notice what is NOT here: no token, no Authorization header. The browser calls its own
// origin (/api/...) and the server in front of it (Vite in dev, nginx in Docker) adds the
// token on the way to the gateway. See docs/LEARNING.md, "Keeping the admin token out of
// the browser".
import type { EventFilter, EventsPage, Health, Rule, Stats, Window } from "./types";

/** The API answered with an error (4xx/5xx). `code` comes from {"error":{"code",...}}. */
export class ApiError extends Error {
  status: number;
  code: string;
  constructor(status: number, code: string, message: string) {
    super(message);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

/** The API could not be reached at all (gateway stopped, proxy down, network error). */
export class ApiDownError extends Error {
  constructor() {
    super("Can't reach the gateway admin API.");
    this.name = "ApiDownError";
  }
}

export async function getJSON<T>(path: string, signal?: AbortSignal): Promise<T> {
  let res: Response;
  try {
    res = await fetch(path, { signal, headers: { Accept: "application/json" } });
  } catch (err) {
    if (err instanceof DOMException && err.name === "AbortError") throw err;
    throw new ApiDownError();
  }
  // A proxy with no gateway behind it answers 502/503/504 itself.
  if (res.status === 502 || res.status === 503 || res.status === 504) throw new ApiDownError();
  if (!res.ok) {
    let code = "http_" + res.status;
    let message = `Request failed (${res.status}).`;
    try {
      const body = (await res.json()) as { error?: { code?: string; message?: string } };
      if (body.error?.code) code = body.error.code;
      if (body.error?.message) message = body.error.message;
    } catch {
      // not JSON: keep the generic message
    }
    throw new ApiError(res.status, code, message);
  }
  return (await res.json()) as T;
}

/** Builds "?a=1&b=2" from the non-empty values only. */
export function toQuery(params: object): string {
  const qs = new URLSearchParams();
  for (const [k, v] of Object.entries(params)) {
    if (typeof v === "string" && v !== "") qs.set(k, v);
  }
  const s = qs.toString();
  return s ? "?" + s : "";
}

export const api = {
  health: (signal?: AbortSignal) => getJSON<Health>("/api/health", signal),
  stats: (window: Window, signal?: AbortSignal) =>
    getJSON<Stats>("/api/stats" + toQuery({ window }), signal),
  rules: (signal?: AbortSignal) => getJSON<{ rules: Rule[] }>("/api/rules", signal),
  events: (filter: EventFilter, signal?: AbortSignal) =>
    getJSON<EventsPage>("/api/events" + toQuery(filter), signal),
};

export const STREAM_URL = "/api/events/stream";
