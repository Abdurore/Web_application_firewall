import { http, HttpResponse } from "msw";
import { describe, expect, it } from "vitest";
import { ApiDownError, ApiError, api, toQuery } from "../src/api/client";
import { server } from "./handlers";

describe("api client", () => {
  it("returns parsed JSON", async () => {
    const h = await api.health();
    expect(h.status).toBe("ok");
  });

  it("turns the API's JSON error into an ApiError with code and message", async () => {
    server.use(
      http.get("*/api/events", () =>
        HttpResponse.json({ error: { code: "bad_request", message: "since must be RFC3339" } }, { status: 400 }),
      ),
    );
    const err = await api.events({ since: "yesterday" }).catch((e: unknown) => e);
    expect(err).toBeInstanceOf(ApiError);
    expect((err as ApiError).status).toBe(400);
    expect((err as ApiError).code).toBe("bad_request");
    expect((err as ApiError).message).toBe("since must be RFC3339");
  });

  it("reports a network failure as ApiDownError", async () => {
    server.use(http.get("*/api/health", () => HttpResponse.error()));
    await expect(api.health()).rejects.toBeInstanceOf(ApiDownError);
  });

  it("reports a 502 from the proxy (gateway stopped) as ApiDownError", async () => {
    server.use(http.get("*/api/health", () => new HttpResponse("Bad Gateway", { status: 502 })));
    await expect(api.health()).rejects.toBeInstanceOf(ApiDownError);
  });

  it("never sends an Authorization header (the proxy adds it server-side)", async () => {
    let auth: string | null = "unset";
    server.use(
      http.get("*/api/rules", ({ request }) => {
        auth = request.headers.get("authorization");
        return HttpResponse.json({ rules: [] });
      }),
    );
    await api.rules();
    expect(auth).toBeNull();
  });

  it("builds query strings from non-empty values only", () => {
    expect(toQuery({ action: "blocked", ip: "", q: undefined })).toBe("?action=blocked");
    expect(toQuery({})).toBe("");
  });
});

describe("the admin token", () => {
  // In a real build Vite only copies VITE_-prefixed variables into browser code. (Under
  // Vitest import.meta.env is the whole Node environment, so we test the config instead;
  // CI also builds with a canary token and greps dist/ for it.)
  it("cannot reach the bundle through the Vite config", async () => {
    process.env.ADMIN_TOKEN = "canary-token-for-config-test";
    const { default: factory } = await import("../vite.config");
    const cfg = typeof factory === "function" ? await factory({ mode: "production", command: "build" }) : factory;
    expect(cfg.envPrefix).toBeUndefined(); // default VITE_ prefix stays in force
    expect(JSON.stringify(cfg.define ?? {})).not.toContain("canary-token-for-config-test");
    delete process.env.ADMIN_TOKEN;
  });
});
