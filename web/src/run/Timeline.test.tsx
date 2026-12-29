import { create } from "@bufbuild/protobuf";
import { expect, it } from "vitest";
import { OutputRowSchema } from "../gen/coagent/v1/coagent_pb";
import { render } from "../test/render";
import type { Item } from "./items";
import { outputsBelow, Timeline } from "./Timeline";
import type { Log } from "./useLog";

const log = (extra: Partial<Log> = {}): Log & { loadEarlier: () => void; retry: () => void } => ({
  rows: [], inputs: [], loading: false, earlier: false, loadingEarlier: false,
  breaks: new Set(), floor: -Infinity, ended: false, next: 0n, error: null,
  loadEarlier: () => {}, retry: () => {}, ...extra,
});

it.each([
  { ended: false, next: 0n, working: true },
  { ended: true, next: 0n, working: false },
  { ended: true, next: 8n, working: false },
])("says that the run works only until it has ended: $ended, $next", ({ ended, next, working }) => {
  const html = render(<Timeline items={[]} log={log({ ended, next })} working onAtEnd={() => {}} />);
  expect(html.includes("Working…")).toBe(working);
});

it("offers to try a failed first read again instead of waiting without a word", () => {
  const html = render(<Timeline items={[]} log={log({ loading: true, error: "Cannot load it" })} working={false} onAtEnd={() => {}} />);
  expect(html).toContain("Cannot load it");
  expect(html).toContain("Try again");
  expect(html).not.toContain("Loading the conversation…");
});

it("offers Earlier after a failed page and shows the error", () => {
  const html = render(<Timeline items={[]} log={log({ earlier: true, error: "try again" })} working={false} onAtEnd={() => {}} />);
  expect(html).toContain("try again");
  expect(html).toContain(">Earlier<");
  expect(/<button[^>]*data-no-anchor="true"[^>]*>.*?Earlier/.test(html)).toBe(true);
  expect(html).not.toContain("Try again");
});

it("keeps the initial loading line out of the conversation's scroll anchor", () => {
  const html = render(<Timeline items={[]} log={log({ loading: true })} working={false} onAtEnd={() => {}} />);
  expect(/<div data-no-anchor="true">[\s\S]*?Loading the conversation…/.test(html)).toBe(true);
});

it("counts only output blocks below the last read block", () => {
  const row = create(OutputRowSchema);
  const items: Item[] = [
    { k: "row", row, at: "", key: "r1" },
    { k: "day", label: "Today", key: "day" },
    { k: "new", key: "new" },
    { k: "you", m: { ikey: "local", text: "hello", status: "sending", after: "0", at: 0 }, at: "", key: "local" },
    { k: "fold", steps: [row], key: "fold" },
    { k: "row", row, at: "", key: "r2" },
  ];
  expect(outputsBelow(items, "r1")).toBe(2);
  expect(outputsBelow(items, "fold")).toBe(1);
  expect(outputsBelow(items, "r2")).toBe(0);
  expect(outputsBelow(items, "unknown")).toBe(0);
});
