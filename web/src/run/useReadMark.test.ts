import { useEffect, useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { markSeen, seenOf, S } from "../lib/store";
import { useReadMark } from "./useRunPage";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(), useEffect: vi.fn(), useState: vi.fn(),
}));
afterEach(() => {
  localStorage.clear();
  vi.restoreAllMocks();
});

it("opens unread output before the live list arrives and marks it only at the end", () => {
  S.roots.clear();
  markSeen("1", 8n);
  vi.mocked(useState).mockImplementation((initial?: unknown) => [typeof initial === "function" ? initial() : initial, vi.fn()]);
  vi.mocked(useEffect).mockImplementation((effect) => { effect(); });
  expect(useReadMark("1", 17n, false)).toBe(8n);
  expect(seenOf("1")).toBe(8n);
  expect(useReadMark("1", 17n, true)).toBe(8n);
  expect(seenOf("1")).toBe(17n);
});
