// A controllable stand-in for EventSource: tests decide when it opens, errors, or
// delivers a message.
import type { StreamSource } from "../src/live/useEventStream";
import type { WafEvent } from "../src/api/types";

export class FakeSource implements StreamSource {
  static all: FakeSource[] = [];
  onopen: StreamSource["onopen"] = null;
  onmessage: StreamSource["onmessage"] = null;
  onerror: StreamSource["onerror"] = null;
  closed = false;
  url: string;
  constructor(url: string) {
    this.url = url;
    FakeSource.all.push(this);
  }
  static latest() {
    return FakeSource.all[FakeSource.all.length - 1];
  }
  static reset() {
    FakeSource.all = [];
  }
  open() {
    (this.onopen as ((e: Event) => void) | null)?.(new Event("open"));
  }
  fail() {
    (this.onerror as ((e: Event) => void) | null)?.(new Event("error"));
  }
  send(ev: WafEvent | string) {
    const data = typeof ev === "string" ? ev : JSON.stringify(ev);
    (this.onmessage as ((e: MessageEvent) => void) | null)?.(new MessageEvent("message", { data }));
  }
  close() {
    this.closed = true;
  }
}

export const fakeOptions = {
  createSource: (url: string) => new FakeSource(url),
  random: () => 0, // no jitter: delays are exactly 1s, 2s, 4s...
};
