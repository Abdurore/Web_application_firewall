import { act, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { http, HttpResponse } from "msw";
import { beforeEach, describe, expect, it } from "vitest";
import { Live } from "../src/pages/Live";
import { axeViolations } from "./axe";
import { FakeSource, fakeOptions } from "./fakeEventSource";
import { XSS_EXCERPT, blockedXss, health, makeEvent } from "./fixtures";
import { server } from "./handlers";
import { location, renderAt } from "./render";

/** Records every request MSW sees, so tests can check the query string. */
function recordRequests() {
  const urls: URL[] = [];
  server.events.on("request:start", ({ request }) => {
    urls.push(new URL(request.url));
  });
  return urls;
}

const down = () => HttpResponse.error();

describe("Overview", () => {
  it("shows KPI numbers and a chart summary from /api/stats", async () => {
    renderAt("/");
    await screen.findByText(/40 requests/);
    const tile = (label: string) => screen.getByText(label, { selector: "dt" }).parentElement!;
    expect(tile("Requests")).toHaveTextContent("40"); // 30 allowed + 9 blocked + 1 oversize
    expect(tile("Blocked")).toHaveTextContent("10");
    expect(tile("Block rate")).toHaveTextContent("25%");
    expect(tile("Events dropped")).toHaveTextContent("3"); // dropped 2 + failed 1
    expect(screen.getByText(/40 requests, 10 blocked \(25%\)/)).toBeInTheDocument();
    expect(screen.getByText(/SQL injection 6, Cross-site scripting 3, Path traversal 2/)).toBeInTheDocument();
  });

  it("switching the window refetches with window=7d and stores it in the URL", async () => {
    const urls = recordRequests();
    renderAt("/");
    await screen.findByText(/40 requests/);
    await userEvent.click(screen.getByRole("radio", { name: "Last 7 days" }));
    await waitFor(() =>
      expect(urls.some((u) => u.pathname === "/api/stats" && u.searchParams.get("window") === "7d")).toBe(true),
    );
    expect(location.current).toBe("/?window=7d");
    expect(screen.getByRole("radio", { name: "Last 7 days" })).toBeChecked();
  });

  it("charts have a data table alternative", async () => {
    renderAt("/");
    await screen.findByText(/40 requests/);
    const table = screen.getByRole("table", { name: "Top 10 client IPs" });
    expect(within(table).getByText("10.0.0.7")).toBeInTheDocument();
  });

  it("explains clearly when the API is down", async () => {
    server.use(http.get("*/api/stats", down), http.get("*/api/health", down));
    renderAt("/");
    expect(await screen.findByRole("alert")).toHaveTextContent("Can't reach the gateway admin API");
    expect(screen.getByRole("button", { name: "Retry" })).toBeInTheDocument();
    expect(await screen.findByText("API down")).toBeInTheDocument();
  });
});

describe("Health badge", () => {
  it.each([
    ["ok", "Healthy"],
    ["degraded", "Degraded"],
  ] as const)("shows %s as text", async (status, label) => {
    server.use(http.get("*/api/health", () => HttpResponse.json({ ...health, status })));
    renderAt("/rules");
    expect(await screen.findByText(label)).toBeInTheDocument();
  });
  it("shows down when the API is unreachable", async () => {
    server.use(http.get("*/api/health", down));
    renderAt("/rules");
    expect(await screen.findByText("API down")).toBeInTheDocument();
  });
});

describe("Events", () => {
  it("restores filters from the URL and sends them to the API", async () => {
    const urls = recordRequests();
    renderAt("/events?action=blocked&category=xss&q=script&limit=25");
    await screen.findAllByRole("button", { name: /Details for/ });
    const req = urls.find((u) => u.pathname === "/api/events")!;
    expect(Object.fromEntries(req.searchParams)).toEqual({ action: "blocked", category: "xss", q: "script", limit: "25" });
    expect(screen.getByLabelText("Action")).toHaveValue("blocked");
    expect(screen.getByLabelText("Search")).toHaveValue("script");
    expect(screen.getByLabelText("Per page")).toHaveValue("25");
  });

  it("applying filters writes them to the URL and resets the page", async () => {
    renderAt("/events?cursor=abc&prev=");
    await screen.findAllByRole("button", { name: /Details for/ });
    const user = userEvent.setup();
    await user.selectOptions(screen.getByLabelText("Action"), "blocked");
    await user.type(screen.getByLabelText("Client IP"), "10.0.0.7");
    await user.click(screen.getByRole("button", { name: "Apply" }));
    expect(location.current).toBe("/events?action=blocked&ip=10.0.0.7");
  });

  it("Next follows next_cursor and Previous goes back", async () => {
    const urls = recordRequests();
    server.use(
      http.get("*/api/events", ({ request }) => {
        const c = new URL(request.url).searchParams.get("cursor");
        if (!c) return HttpResponse.json({ events: [makeEvent({ id: 9, request_id: "page1" })], next_cursor: "c2" });
        return HttpResponse.json({ events: [makeEvent({ id: 5, request_id: "page2", path: "/second" })], next_cursor: null });
      }),
    );
    renderAt("/events");
    const user = userEvent.setup();
    await screen.findByText("Page 1");
    expect(screen.getByRole("button", { name: "Previous" })).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Next" }));
    expect(await screen.findByText("/second")).toBeInTheDocument();
    expect(screen.getByText("Page 2")).toBeInTheDocument();
    expect(location.current).toBe("/events?prev=&cursor=c2");
    expect(urls.some((u) => u.searchParams.get("cursor") === "c2")).toBe(true);
    expect(screen.getByRole("button", { name: "Next" })).toBeDisabled();
    await user.click(screen.getByRole("button", { name: "Previous" }));
    await screen.findByText("Page 1");
    expect(location.current).toBe("/events");
  });

  it("shows the API's message for an invalid filter", async () => {
    server.use(
      http.get("*/api/events", () =>
        HttpResponse.json({ error: { code: "bad_request", message: "ip is not a valid IP address" } }, { status: 400 }),
      ),
    );
    renderAt("/events?ip=nope");
    expect(await screen.findByRole("alert")).toHaveTextContent("Invalid filter: ip is not a valid IP address");
    expect(screen.getByRole("form", { name: "Filter events" })).toHaveAccessibleDescription(/ip is not a valid/);
  });

  it("shows an empty state", async () => {
    server.use(http.get("*/api/events", () => HttpResponse.json({ events: [], next_cursor: null })));
    renderAt("/events");
    expect(await screen.findByText("No events match these filters")).toBeInTheDocument();
  });

  it("explains when the API is down", async () => {
    server.use(http.get("*/api/events", down));
    renderAt("/events");
    expect(await screen.findByRole("alert")).toHaveTextContent("Can't reach the gateway admin API");
  });

  it("opens the detail dialog with rule names", async () => {
    renderAt("/events");
    const user = userEvent.setup();
    const buttons = await screen.findAllByRole("button", { name: /Details for GET \/search/ });
    await user.click(buttons[0]);
    const dialog = await screen.findByRole("dialog", { name: "Event details" });
    expect(within(dialog).getByText("req-xss")).toBeInTheDocument();
    expect(within(dialog).getByText("xss-001")).toBeInTheDocument();
    expect(await within(dialog).findByText("Script tag")).toBeInTheDocument(); // name from /api/rules
    expect(within(dialog).getByText("not forwarded")).toBeInTheDocument();
    await user.click(within(dialog).getByRole("button", { name: "Close" }));
    expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
  });
});

describe("Rules", () => {
  it("groups rules by category with status as text", async () => {
    renderAt("/rules");
    const sqli = await screen.findByRole("region", { name: /SQL injection/ });
    expect(within(sqli).getAllByRole("row")).toHaveLength(3); // header + 2
    expect(within(sqli).getByText("Disabled")).toBeInTheDocument();
    const xss = screen.getByRole("region", { name: /Cross-site scripting/ });
    expect(within(xss).getByText("query, body")).toBeInTheDocument();
  });
  it("explains when the API is down", async () => {
    server.use(http.get("*/api/rules", down));
    renderAt("/rules");
    expect(await screen.findByRole("alert")).toHaveTextContent("Can't reach the gateway admin API");
  });
});

describe("Live", () => {
  beforeEach(() => FakeSource.reset());

  it("shows status, new events, blocked marking and pause", async () => {
    renderAt("/live", <Live streamOptions={fakeOptions} />);
    expect(screen.getByRole("status")).toHaveTextContent("Connecting");
    act(() => FakeSource.latest().open());
    expect(screen.getByRole("status")).toHaveTextContent("Live");
    act(() => FakeSource.latest().send(blockedXss));
    const row = screen.getByText("Blocked").closest("tr")!;
    expect(row.className).toContain("--color-blocked");

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Pause" }));
    act(() => FakeSource.latest().send(makeEvent({ request_id: "held" })));
    expect(screen.getByText(/1 new event waiting/)).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Resume" }));
    expect(screen.getAllByRole("row")).toHaveLength(3);
  });

  it("shows the reconnecting state", () => {
    renderAt("/live", <Live streamOptions={fakeOptions} />);
    act(() => FakeSource.latest().fail());
    expect(screen.getByRole("status")).toHaveTextContent(/reconnecting/i);
    expect(screen.getByRole("status")).toHaveTextContent(/next try in 1s/);
  });
});

describe("XSS payloads render as text, never as HTML", () => {
  const assertInert = (root: HTMLElement) => {
    expect(root.querySelector("img")).toBeNull();
    expect(root.querySelector("script")).toBeNull();
    expect((window as unknown as { __pwned?: number }).__pwned).toBeUndefined();
  };

  it("in the live feed", () => {
    const { container } = renderAt("/live", <Live streamOptions={fakeOptions} />);
    act(() => FakeSource.latest().send(blockedXss));
    expect(screen.getByText(XSS_EXCERPT)).toBeInTheDocument();
    assertInert(container);
  });

  it("in the events table and the detail dialog", async () => {
    const { container } = renderAt("/events");
    expect(await screen.findByText(XSS_EXCERPT)).toBeInTheDocument();
    await userEvent.click((await screen.findAllByRole("button", { name: /Details for/ }))[0]);
    const dialog = await screen.findByRole("dialog");
    expect(within(dialog).getByText(XSS_EXCERPT)).toBeInTheDocument();
    assertInert(container);
    assertInert(document.body);
  });

  it("in the request path", async () => {
    server.use(
      http.get("*/api/events", () =>
        HttpResponse.json({ events: [makeEvent({ path: "/<svg onload=alert(1)>" })], next_cursor: null }),
      ),
    );
    const { container } = renderAt("/events");
    expect(await screen.findByText("/<svg onload=alert(1)>")).toBeInTheDocument();
    expect(container.querySelector("svg[onload]")).toBeNull();
  });
});

describe("accessibility (axe-core)", () => {
  it.each([
    ["Overview", "/", /40 requests/],
    ["Events", "/events", /Page 1/],
    ["Rules", "/rules", /Tautology/],
  ])("%s has no violations", async (_, url, ready) => {
    const { container } = renderAt(url);
    await screen.findByText(ready);
    await screen.findByText("Healthy");
    expect(await axeViolations(container)).toEqual([]);
  });

  it("Live has no violations", async () => {
    const { container } = renderAt("/live", <Live streamOptions={fakeOptions} />);
    act(() => {
      FakeSource.latest().open();
      FakeSource.latest().send(blockedXss);
      FakeSource.latest().send(makeEvent());
    });
    expect(await axeViolations(container)).toEqual([]);
  });

  it("the open detail dialog has no violations", async () => {
    renderAt("/events");
    await userEvent.click((await screen.findAllByRole("button", { name: /Details for/ }))[0]);
    const dialog = await screen.findByRole("dialog");
    await screen.findByText("Script tag");
    expect(await axeViolations(dialog)).toEqual([]);
  });
});

describe("navigation focus", () => {
  it("leaves focus alone on first load and moves it to the new heading after navigating", async () => {
    renderAt("/rules");
    await screen.findByRole("heading", { level: 1, name: "Rules" });
    expect(document.activeElement).toBe(document.body);
    await userEvent.click(screen.getByRole("link", { name: "Events" }));
    const h1 = await screen.findByRole("heading", { level: 1, name: "Events" });
    await waitFor(() => expect(document.activeElement).toBe(h1));
  });
});
