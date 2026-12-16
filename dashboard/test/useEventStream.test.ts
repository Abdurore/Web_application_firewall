import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { backoffDelay, useEventStream } from "../src/live/useEventStream";
import { FakeSource, fakeOptions } from "./fakeEventSource";
import { makeEvent } from "./fixtures";

beforeEach(() => {
  FakeSource.reset();
  vi.useFakeTimers();
});
afterEach(() => vi.useRealTimers());

const ev = (n: number, action: "allowed" | "blocked" = "allowed") =>
  makeEvent({ id: undefined, request_id: `r${n}`, action });

describe("backoffDelay", () => {
  it("doubles from 1s and caps at 30s", () => {
    const none = () => 0;
    expect([0, 1, 2, 3, 4, 5, 6].map((a) => backoffDelay(a, none))).toEqual([1000, 2000, 4000, 8000, 16000, 30000, 30000]);
  });
  it("adds at most 20% jitter", () => {
    expect(backoffDelay(0, () => 1)).toBe(1200);
  });
});

describe("useEventStream", () => {
  it("connects to the same-origin stream URL with no credentials in it", () => {
    renderHook(() => useEventStream(fakeOptions));
    expect(FakeSource.latest().url).toBe("/api/events/stream");
  });

  it("shows events newest first and keeps at most `cap`", () => {
    const { result } = renderHook(() => useEventStream({ ...fakeOptions, cap: 3 }));
    act(() => FakeSource.latest().open());
    expect(result.current.status).toBe("live");
    act(() => [1, 2, 3, 4, 5].forEach((n) => FakeSource.latest().send(ev(n))));
    expect(result.current.events.map((e) => e.request_id)).toEqual(["r5", "r4", "r3"]);
  });

  it("caps at 200 by default", () => {
    const { result } = renderHook(() => useEventStream(fakeOptions));
    act(() => {
      for (let i = 0; i < 250; i++) FakeSource.latest().send(ev(i));
    });
    expect(result.current.events).toHaveLength(200);
    expect(result.current.events[0].request_id).toBe("r249");
  });

  it("ignores messages that are not JSON", () => {
    const { result } = renderHook(() => useEventStream(fakeOptions));
    act(() => FakeSource.latest().send("not json"));
    expect(result.current.events).toHaveLength(0);
  });

  it("pause holds new events aside and resume shows them in order", () => {
    const { result } = renderHook(() => useEventStream(fakeOptions));
    act(() => FakeSource.latest().send(ev(1)));
    act(() => result.current.pause());
    act(() => [2, 3].forEach((n) => FakeSource.latest().send(ev(n))));
    expect(result.current.events.map((e) => e.request_id)).toEqual(["r1"]);
    expect(result.current.pending).toBe(2);
    act(() => result.current.resume());
    expect(result.current.events.map((e) => e.request_id)).toEqual(["r3", "r2", "r1"]);
    expect(result.current.pending).toBe(0);
  });

  it("reconnects with backoff 1s, 2s, 4s and resets after a successful open", () => {
    const { result } = renderHook(() => useEventStream(fakeOptions));
    const first = FakeSource.latest();
    act(() => first.fail());
    expect(first.closed).toBe(true);
    expect(result.current.status).toBe("reconnecting");
    expect(FakeSource.all).toHaveLength(1);

    act(() => vi.advanceTimersByTime(999));
    expect(FakeSource.all).toHaveLength(1);
    act(() => vi.advanceTimersByTime(1));
    expect(FakeSource.all).toHaveLength(2); // retried after 1s

    act(() => FakeSource.latest().fail());
    act(() => vi.advanceTimersByTime(1999));
    expect(FakeSource.all).toHaveLength(2);
    act(() => vi.advanceTimersByTime(1));
    expect(FakeSource.all).toHaveLength(3); // then 2s

    act(() => FakeSource.latest().fail());
    act(() => vi.advanceTimersByTime(4000));
    expect(FakeSource.all).toHaveLength(4); // then 4s

    act(() => FakeSource.latest().open()); // healthy again
    expect(result.current.status).toBe("live");
    act(() => FakeSource.latest().fail());
    act(() => vi.advanceTimersByTime(1000));
    expect(FakeSource.all).toHaveLength(5); // back to 1s
  });

  it("reports offline after repeated failures but keeps retrying", () => {
    const { result } = renderHook(() => useEventStream(fakeOptions));
    for (let i = 0; i < 4; i++) {
      act(() => FakeSource.latest().fail());
      act(() => vi.advanceTimersByTime(30_000));
    }
    expect(result.current.status).not.toBe("live");
    act(() => FakeSource.latest().fail());
    expect(result.current.status).toBe("offline");
    expect(result.current.retryAt).not.toBeNull();
  });

  it("closes the connection and stops retrying on unmount", () => {
    const { unmount } = renderHook(() => useEventStream(fakeOptions));
    const s = FakeSource.latest();
    act(() => s.fail());
    unmount();
    act(() => vi.advanceTimersByTime(60_000));
    expect(FakeSource.all).toHaveLength(1);

    const second = renderHook(() => useEventStream(fakeOptions));
    const live = FakeSource.latest();
    second.unmount();
    expect(live.closed).toBe(true);
  });

  it("announces a throttled summary, not every event", () => {
    const { result } = renderHook(() => useEventStream({ ...fakeOptions, announceEveryMs: 10_000 }));
    act(() => {
      FakeSource.latest().send(ev(1));
      FakeSource.latest().send(ev(2, "blocked"));
      FakeSource.latest().send(ev(3, "blocked"));
    });
    expect(result.current.announcement).toBe("");
    act(() => vi.advanceTimersByTime(10_000));
    expect(result.current.announcement).toBe("3 new events, 2 blocked.");
    act(() => vi.advanceTimersByTime(10_000));
    expect(result.current.announcement).toBe("3 new events, 2 blocked."); // nothing new: unchanged
  });
});
