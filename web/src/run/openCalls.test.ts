import { useMemo, useState } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { callKey, useOpenCalls } from "./openCalls";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useMemo: vi.fn(), useState: vi.fn() }));

let state: unknown;
let memo: { value: unknown; deps?: readonly unknown[] } | undefined;
beforeEach(() => {
  state = undefined;
  memo = undefined;
  vi.mocked(useMemo).mockImplementation((make, deps) => {
    if (!memo || deps!.some((value, i) => value !== memo!.deps![i])) memo = { value: make(), deps };
    return memo.value;
  });
  vi.mocked(useState).mockImplementation((initial?: unknown) => {
    state ??= (initial as () => unknown)();
    return [state, (next: unknown) => { state = typeof next === "function" ? next(state) : next; }];
  });
});
afterEach(() => vi.clearAllMocks());

const leave = vi.fn();
const open = (addressed: string) => {
  useOpenCalls(addressed, leave);
  return useOpenCalls(addressed, leave);
};

it("holds several open calls, and opens the one in the address without closing the others", () => {
  const read = callKey(7n, "read");
  open("").toggle(read);
  open("").toggle(callKey(8n, "read"));
  expect([...open("").open]).toEqual(["7/read", "8/read"]);
  expect([...open("7/make").open]).toEqual(["7/read", "8/read", "7/make"]);
  open("7/make").toggle(read);
  expect([...open("").open]).toEqual(["8/read", "7/make"]);
  expect(leave).not.toHaveBeenCalled();
});

it("is the same object while nothing opens or closes, so that no call is drawn again", () => {
  const first = open("7/make");
  expect(open("7/make")).toBe(first);
  first.toggle("7/read");
  expect(open("7/make")).not.toBe(first);
});

it("leaves the address when its call is closed, and opens the call again when the address comes back", () => {
  open("7/make").toggle("7/make");
  expect(leave).toHaveBeenCalledOnce();
  expect(open("").open.size).toBe(0);
  expect([...open("7/make").open]).toEqual(["7/make"]);
});
