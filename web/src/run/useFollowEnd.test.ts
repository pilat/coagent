import { useEffect, useLayoutEffect, useRef, useState } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useFollowEnd } from "./useFollowEnd";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(),
  useEffect: vi.fn(), useLayoutEffect: vi.fn(), useRef: vi.fn(), useState: vi.fn(),
}));

let layout: () => void;
let effect: () => void | (() => void);
let cleanup: (() => void) | void;
let resized: (entries: { target: unknown }[]) => void;
let atEnd: boolean;
let refIndex: number;
const refs: { current: unknown }[] = [];

beforeEach(() => {
  refs.length = 0;
  atEnd = true;
  vi.mocked(useRef).mockImplementation((initial) => {
    const index = refIndex++;
    refs[index] ??= { current: initial };
    return refs[index];
  });
  vi.mocked(useState).mockImplementation(() => [atEnd, (next: unknown) => { atEnd = next as boolean; }]);
  vi.mocked(useLayoutEffect).mockImplementation((run) => { layout = run; });
  vi.mocked(useEffect).mockImplementation((run) => { effect = run; });
  vi.stubGlobal("ResizeObserver", class {
    constructor(callback: typeof resized) { resized = callback; }
    observe() {}
    disconnect() {}
  });
});

afterEach(() => {
  cleanup?.();
  cleanup = undefined;
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

function viewport() {
  let position = 0;
  const paragraph = {
    offset: 0,
    children: [],
    isConnected: true,
    getBoundingClientRect: () => ({ top: paragraph.offset - position, bottom: box.scrollHeight - position }),
  };
  const content = {
    children: [paragraph],
    childNodes: [],
    getBoundingClientRect: () => ({ top: -position, bottom: box.scrollHeight - position }),
  };
  const box = {
    scrollHeight: 1000,
    clientHeight: 400,
    children: [content],
    firstElementChild: content,
    getBoundingClientRect: () => ({ top: 0 }),
    get scrollTop() { return position; },
    set scrollTop(next: number) { position = Math.max(0, Math.min(next, box.scrollHeight - box.clientHeight)); },
  };
  const draw = (first = "first") => {
    refIndex = 0;
    const hook = useFollowEnd(first, [box.scrollHeight]);
    hook.box.current = box as unknown as HTMLDivElement;
    layout();
    if (!cleanup) cleanup = effect();
    return hook;
  };
  return { box, content, paragraph, draw };
}

it("keeps an opened fold in view and stops following new output when it leaves the end", () => {
  const view = viewport();
  const follow = view.draw();
  expect(view.box.scrollTop).toBe(600);
  view.box.scrollHeight = 1400;
  resized([{ target: view.content }]);
  expect(view.box.scrollTop).toBe(600);
  expect(atEnd).toBe(false);
  view.box.scrollHeight = 1500;
  view.draw();
  expect(view.box.scrollTop).toBe(600);
  follow.toEnd();
  expect(view.box.scrollTop).toBe(1100);
  expect(atEnd).toBe(true);
});

it("keeps following a small expansion that is still near the end", () => {
  const view = viewport();
  view.draw();
  view.box.scrollHeight += 20;
  resized([{ target: view.content }]);
  expect(view.box.scrollTop).toBe(600);
  expect(atEnd).toBe(true);
  view.box.scrollHeight += 100;
  view.draw();
  expect(view.box.scrollTop).toBe(720);
});

it("follows a scroller resize and growing drawn content at the end", () => {
  const view = viewport();
  view.draw();
  view.box.clientHeight = 300;
  resized([{ target: view.box }, { target: view.content }]);
  expect(view.box.scrollTop).toBe(700);
  view.box.scrollHeight += 100;
  view.draw();
  expect(view.box.scrollTop).toBe(800);
});

it("keeps the viewed paragraph in place across rewrapping and earlier pages", () => {
  const view = viewport();
  const follow = view.draw();
  view.box.scrollTop = 200;
  follow.onScroll();
  view.paragraph.offset += 80;
  resized([{ target: view.box }]);
  expect(view.box.scrollTop).toBe(280);
  view.box.scrollHeight += 100;
  view.draw("earlier");
  expect(view.box.scrollTop).toBe(380);
  expect(atEnd).toBe(false);
});

// Text above the view grows by 45 as it rewraps; `texts` are the block's own words, which no child element holds.
function growBlockAbove(texts: string[]) {
  const view = viewport();
  const child = { children: [], getBoundingClientRect: () => ({ top: -500, bottom: -10 }) };
  const block = {
    children: [child],
    childNodes: texts.map((nodeValue) => ({ nodeName: "#text", nodeValue })),
    isConnected: true,
    end: 210,
    getBoundingClientRect: () => ({ top: -view.box.scrollTop, bottom: block.end - view.box.scrollTop }),
  };
  view.content.children = [block] as never;
  const follow = view.draw();
  view.box.scrollTop = 200;
  follow.onScroll();
  block.end += 45;
  resized([{ target: view.box }]);
  return view.box.scrollTop;
}

it("keeps the end of a padded block in place when only the space below its text is in view", () => {
  expect(growBlockAbove([])).toBe(245);
});

it("keeps the start of a paragraph in place while its own words are in view below a bold one", () => {
  expect(growBlockAbove([" and the rest of the paragraph"])).toBe(200);
});
