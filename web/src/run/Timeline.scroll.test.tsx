import { create } from "@bufbuild/protobuf";
import { useEffect, useLayoutEffect, useRef } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { OutputRowSchema } from "../gen/coagent/v1/coagent_pb";
import { render } from "../test/render";
import type { Item } from "./items";
import { Timeline } from "./Timeline";
import { useFollowEnd } from "./useFollowEnd";
import type { Log } from "./useLog";

vi.mock("./useFollowEnd", async (original) => ({
  ...await original<typeof import("./useFollowEnd")>(), useFollowEnd: vi.fn(),
}));
vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(), useEffect: vi.fn(), useLayoutEffect: vi.fn(), useRef: vi.fn(),
}));

const refs: { current: unknown }[] = [];
let cursor = 0;
let items: Item[];
let reportAtEnd = vi.fn();
const layouts: (() => void)[] = [];
const effects: (() => void)[] = [];
const row = (key: string): Item => ({ k: "row", row: create(OutputRowSchema), at: "", key });
const own: Item = {
  k: "you", key: "own", at: "",
  m: { ikey: "own", text: "hello", status: "sending", at: 0, after: "0" },
};

beforeEach(() => {
  refs.length = 0;
  vi.mocked(useRef).mockImplementation((initial) => {
    const index = cursor++;
    refs[index] ??= { current: initial };
    return refs[index];
  });
  vi.mocked(useLayoutEffect).mockImplementation((effect, deps) => {
    if (deps?.[0] === items) layouts.push(effect);
  });
  vi.mocked(useEffect).mockImplementation((effect, deps) => {
    if (deps?.[0] === items || deps?.includes(reportAtEnd)) effects.push(effect);
  });
});

afterEach(() => {
  layouts.length = 0;
  effects.length = 0;
  vi.restoreAllMocks();
});

function timeline() {
  let dividerAt: number | null = null;
  const box = {
    scrollTop: 1600,
    scrollHeight: 2000,
    clientHeight: 400,
    getBoundingClientRect: () => ({ top: 100 }),
    querySelector: () => dividerAt === null ? null : {
      getBoundingClientRect: () => ({ top: 100 + dividerAt! - box.scrollTop }),
    },
  };
  const follow = {
    box: { current: box as unknown as HTMLDivElement }, atEnd: false, onScroll: vi.fn(), hold: vi.fn(), toEnd: vi.fn(),
  };
  const loadEarlier = vi.fn();
  reportAtEnd = vi.fn();
  const log: Log & { loadEarlier: () => void; retry: () => void } = {
    rows: [], inputs: [], loading: false, earlier: false, loadingEarlier: false,
    breaks: new Set(), floor: -Infinity, ended: false, next: 0n, error: null, loadEarlier, retry: vi.fn(),
  };
  vi.mocked(useFollowEnd).mockImplementation(() => follow);
  const draw = (next: Item[], covered = false) => {
    cursor = 0;
    items = next;
    const html = render(<Timeline items={items} log={log} working={false} covered={covered} onAtEnd={reportAtEnd} />);
    layouts.splice(0).forEach((effect) => effect());
    effects.splice(0).forEach((effect) => effect());
    return html;
  };
  return { box, follow, log, draw, reportAtEnd, divider: (at: number) => { dividerAt = at; } };
}

it("opens a tall unread stretch at New after the first read, even if a local send was drawn first", () => {
  const view = timeline();
  view.log.loading = true;
  view.draw([own]);
  view.log.loading = false;
  view.divider(500);
  view.draw([row("old"), { k: "new", key: "new" }, row("unread"), own]);
  expect(view.box.scrollTop).toBe(476);
  expect(view.follow.hold).toHaveBeenCalledOnce();
});

it("leaves a short unread stretch at the end", () => {
  const view = timeline();
  view.divider(1700);
  view.draw([row("old"), { k: "new", key: "new" }, row("unread")]);
  expect(view.box.scrollTop).toBe(1600);
  expect(view.follow.hold).not.toHaveBeenCalled();
});

it("does not report the loading scroller's old end after opening at New", () => {
  const view = timeline();
  view.follow.atEnd = true;
  view.log.loading = true;
  view.draw([own]);
  view.log.loading = false;
  view.divider(500);
  view.draw([row("old"), { k: "new", key: "new" }, row("unread"), own]);
  expect(view.reportAtEnd).toHaveBeenLastCalledWith(false);
});

it("goes to the end for a new own send, once", () => {
  const view = timeline();
  view.draw([row("old")]);
  view.draw([row("old"), own]);
  expect(view.follow.toEnd).toHaveBeenCalledOnce();
  view.draw([row("old"), own]);
  expect(view.follow.toEnd).toHaveBeenCalledOnce();
});

it.each([
  { error: null, loading: false, loadingEarlier: false, calls: 1 },
  { error: "try again", loading: false, loadingEarlier: false, calls: 0 },
  { error: null, loading: true, loadingEarlier: false, calls: 0 },
  { error: null, loading: false, loadingEarlier: true, calls: 0 },
])("fills a short log only while paging is available: $error, $loading, $loadingEarlier", (state) => {
  const view = timeline();
  Object.assign(view.log, { earlier: true, error: state.error, loading: state.loading, loadingEarlier: state.loadingEarlier });
  view.box.scrollHeight = 600;
  view.draw([row("old")]);
  expect(view.log.loadEarlier).toHaveBeenCalledTimes(state.calls);
});

it("counts output after leaving the end, without counting local messages or New", () => {
  const view = timeline();
  view.follow.atEnd = true;
  view.draw([row("old")]);
  view.follow.atEnd = false;
  view.box.scrollTop = 1400;
  const html = view.draw([row("old"), { k: "new", key: "new" }, own, row("answer")]);
  expect(html).toContain("1 new");
  expect(html).not.toContain("Latest");
});

it("reads nothing while something else covers the conversation, and reads the rest when it is back", () => {
  const view = timeline();
  view.follow.atEnd = true;
  view.draw([row("old")]);
  expect(view.reportAtEnd).toHaveBeenLastCalledWith(true);
  view.draw([row("old"), row("answer")], true);
  expect(view.reportAtEnd).toHaveBeenLastCalledWith(false);
  view.draw([row("old"), row("answer")]);
  expect(view.reportAtEnd).toHaveBeenLastCalledWith(true);
});
