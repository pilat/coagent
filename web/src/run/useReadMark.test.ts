import { create } from "@bufbuild/protobuf";
import { useEffect, useRef } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { markSeen, seenOf } from "../lib/readMarks";
import { S } from "../lib/store";
import { useReadMark } from "./useRunPage";
import { OutputPreviewSchema, OutputRowSchema } from "../gen/coagent/v1/coagent_pb";
import { storedRoot } from "../lib/sessionRows";
import { buildItems } from "./items";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(), useEffect: vi.fn(), useRef: vi.fn(),
}));
afterEach(() => {
  localStorage.clear();
  S.roots.clear();
  vi.restoreAllMocks();
});

function page() {
  let opening: { current: unknown } | undefined;
  vi.mocked(useRef).mockImplementation((initial) => {
    opening ??= { current: initial };
    return opening;
  });
  vi.mocked(useEffect).mockImplementation((effect) => { effect(); });
  return (newest: bigint, loading = false, atEnd = false, showIntro = false) =>
    useReadMark("1", newest, atEnd, loading, showIntro);
}

const hasNew = (after: bigint | null) => buildItems(
  [create(OutputRowSchema, { id: 8n }), create(OutputRowSchema, { id: 17n })],
  [], [], new Set(), -Infinity, after,
).some((item) => item.k === "new");

it("keeps New absent for answers arriving after a fully read opening", () => {
  markSeen("1", 8n);
  const draw = page();
  expect(draw(8n)).toBeNull();
  expect(hasNew(draw(17n))).toBe(false);
});

it("decides once from the opening preview while the first log is delayed", () => {
  markSeen("1", 8n);
  S.roots.set("1", { ...storedRoot(1n), latest: create(OutputPreviewSchema, { id: 8n }) });
  const draw = page();
  expect(draw(0n, true)).toBeNull();
  S.roots.get("1")!.latest!.id = 17n;
  expect(hasNew(draw(17n))).toBe(false);
});

it("uses the opening stored mark when a delayed log first reveals unread output", () => {
  markSeen("1", 8n);
  const draw = page();
  draw(0n, true);
  markSeen("1", 14n);
  expect(draw(17n)).toBe(8n);
  expect(hasNew(draw(17n))).toBe(true);
  expect(draw(18n)).toBe(8n);
});

it("opens unread output before the live list arrives and marks it only at the end", () => {
  S.roots.clear();
  markSeen("1", 8n);
  const draw = page();
  expect(draw(17n)).toBe(8n);
  expect(seenOf("1")).toBe(8n);
  expect(draw(17n, false, true)).toBe(8n);
  expect(seenOf("1")).toBe(17n);
});

it("keeps the opening mark when both the listed preview and the log have not arrived", () => {
  S.roots.clear();
  markSeen("1", 8n);
  const draw = page();
  expect(draw(0n, true)).toBe(8n);
  expect(seenOf("1")).toBe(8n);
});

it("reads the intro's log without consuming a newer preview", () => {
  markSeen("1", 8n);
  S.roots.set("1", { ...storedRoot(1n), latest: create(OutputPreviewSchema, { id: 20n }) });
  page()(17n, false, false, true);
  expect(seenOf("1")).toBe(17n);
});
