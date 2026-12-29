import { useContext, useEffect, useLayoutEffect, useRef } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { useAddressedCall } from "./useAddressedCall";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(),
  useContext: vi.fn(), useEffect: vi.fn(), useLayoutEffect: vi.fn(), useRef: vi.fn(),
}));

const shown = { current: "" };
let addressed = "";
let drawn: Record<string, number> = {};
const hold = vi.fn();
const loadEarlier = vi.fn();
const box = {
  scrollTop: 1000, clientHeight: 400, getBoundingClientRect: () => ({ top: 100 }),
  querySelector: (selector: string) => {
    const at = drawn[selector];
    return at === undefined ? null : { getBoundingClientRect: () => ({ top: 100 + at - box.scrollTop }) };
  },
};

beforeEach(() => {
  shown.current = "";
  drawn = {};
  box.scrollTop = 1000;
  vi.stubGlobal("CSS", { escape: (text: string) => text });
  vi.mocked(useContext).mockImplementation(() => ({ addressed }));
  vi.mocked(useRef).mockReturnValue(shown);
  vi.mocked(useLayoutEffect).mockImplementation((effect) => void effect());
  vi.mocked(useEffect).mockImplementation((effect) => void effect());
});
afterEach(() => {
  vi.unstubAllGlobals();
  vi.clearAllMocks();
});

const draw = (canLoad = true) =>
  useAddressedCall({ current: box as unknown as HTMLElement }, "7", [], hold, canLoad ? loadEarlier : null);

it("reads earlier pages until the call is drawn, then brings it into view once", () => {
  addressed = "7/make";
  draw();
  draw(false);
  expect(loadEarlier).toHaveBeenCalledOnce();
  drawn['[data-call="7/make"]'] = 200;
  draw();
  expect(loadEarlier).toHaveBeenCalledOnce();
  expect(box.scrollTop).toBe(176);
  expect(hold).toHaveBeenCalledOnce();
  box.scrollTop = 900;
  draw();
  expect(box.scrollTop).toBe(900);
});

it("does not move for a call that is in view already", () => {
  addressed = "7/make";
  drawn['[data-call="7/make"]'] = 1100;
  draw();
  expect(box.scrollTop).toBe(1000);
  expect(hold).toHaveBeenCalledOnce();
  expect(loadEarlier).not.toHaveBeenCalled();
});

it("leaves the call of another session to that session's conversation", () => {
  addressed = "77/make";
  draw();
  expect(loadEarlier).not.toHaveBeenCalled();
});
