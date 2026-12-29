import { afterEach, expect, it, vi } from "vitest";

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
  vi.resetModules();
});

it.each(["getItem", "setItem", "key"] as const)("keeps working when storage refuses %s", async (method) => {
  vi.resetModules();
  const storage = {
    length: 1,
    key: vi.fn(() => "coagent.seen"),
    getItem: vi.fn(() => null),
    setItem: vi.fn(),
  };
  storage[method].mockImplementation(() => { throw new Error("storage unavailable"); });
  vi.stubGlobal("localStorage", storage);
  const marks = await import("./readMarks");
  expect(() => {
    marks.admitRun("7", 10n);
    marks.markSeen("7", 20n);
    marks.rememberList();
  }).not.toThrow();
});

it("decides the first visit before an addressed run writes its own read mark", async () => {
  localStorage.clear();
  vi.resetModules();
  const marks = await import("./readMarks");
  marks.markSeen("7", 10n);
  marks.admitRun("8", 20n);
  expect(marks.seenOf("8")).toBe(20n);
  marks.rememberList();
  marks.admitRun("9", 30n);
  expect(marks.seenOf("9")).toBe(0n);
});
