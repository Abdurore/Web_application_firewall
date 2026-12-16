// MSW request handlers: a fake admin API at the network level. Tests override these
// per case with server.use(...).
import { http, HttpResponse } from "msw";
import { setupServer } from "msw/node";
import { blockedXss, health, makeEvent, rules, stats } from "./fixtures";

export const handlers = [
  http.get("*/api/health", () => HttpResponse.json(health)),
  http.get("*/api/stats", ({ request }) => {
    const w = new URL(request.url).searchParams.get("window") ?? "1h";
    return HttpResponse.json({ ...stats, window: w });
  }),
  http.get("*/api/rules", () => HttpResponse.json({ rules })),
  http.get("*/api/events", () =>
    HttpResponse.json({ events: [blockedXss, makeEvent()], next_cursor: null }),
  ),
];

export const server = setupServer(...handlers);
