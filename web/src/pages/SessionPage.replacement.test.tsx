import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { useEffect, useMemo, useRef, useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { InputSender, SessionDetailsSchema, SessionInputSchema } from "../gen/coagent/v1/coagent_pb";
import { go } from "../lib/route";
import { storedRoot, useDetails } from "../lib/sessionRows";
import { localMsgs, S, saveLocalMsgs } from "../lib/store";
import { useLog, type Log } from "../run/useLog";
import { useItems } from "../run/useRunPage";
import { SessionPage } from "./SessionPage";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(),
  useEffect: vi.fn(), useMemo: vi.fn(), useRef: vi.fn(), useState: vi.fn(),
}));
vi.mock("../lib/route", async (original) => ({
  ...await original<typeof import("../lib/route")>(), go: vi.fn(),
}));
vi.mock("../lib/sessionRows", async (original) => ({
  ...await original<typeof import("../lib/sessionRows")>(), useDetails: vi.fn(() => ({ details: [], ended: [], error: null })),
}));
vi.mock("../run/RunFacts", () => ({ RunFacts: () => null, useRunStatus: () => ({ status: null, error: "", busy: false }) }));
vi.mock("../run/useSubagents", async (original) => ({
  ...await original<typeof import("../run/useSubagents")>(), useSubagents: () => ({ subagents: [], error: "" }),
}));
vi.mock("../run/useLog", () => ({ useLog: vi.fn() }));

afterEach(() => {
  S.roots.clear();
  localStorage.clear();
  vi.restoreAllMocks();
});

it.each(["replacement", "error"])("keeps shown content after list loss during loading, then handles %s", (ending) => {
  const refs: { current: unknown }[] = [];
  const effects: (() => void | (() => void))[] = [];
  let slot = 0;
  vi.mocked(useRef).mockImplementation((initial) => {
    const index = slot++;
    refs[index] ??= { current: initial };
    return refs[index];
  });
  vi.mocked(useEffect).mockImplementation((effect) => { effects.push(effect); });
  vi.mocked(useMemo).mockImplementation((value) => value());
  vi.mocked(useState).mockImplementation((initial?: unknown) => [typeof initial === "function" ? initial() : initial, vi.fn()]);
  const log: Log & { loadEarlier: () => void; retry: () => void } = {
    rows: [], inputs: [], loading: true, earlier: false, loadingEarlier: false,
    breaks: new Set(), floor: -Infinity, ended: false, error: null, next: 0n, loadEarlier: vi.fn(), retry: vi.fn(),
  };
  vi.mocked(useLog).mockReturnValue(log);
  const draw = () => {
    slot = 0;
    return SessionPage({ id: "1" });
  };
  S.roots.set("1", storedRoot(1n));
  const first = draw();
  first.type(first.props);
  effects.splice(0).forEach((effect) => effect());
  saveLocalMsgs("1", [{ ikey: "failed", text: "Keep the failed send", status: "failed", at: 0, after: "0", error: "Offline" }]);
  S.roots.delete("1");
  const waiting = draw();
  expect(waiting.type).toBe(first.type);
  waiting.type(waiting.props);
  effects.splice(0).forEach((effect) => effect());
  expect(go).not.toHaveBeenCalled();
  log.loading = false;
  if (ending === "error") {
    log.error = "Sample first read failed";
    const failed = draw();
    expect(failed.type).toBe(first.type);
    failed.type(failed.props);
    effects.splice(0).forEach((effect) => effect());
    expect(go).not.toHaveBeenCalled();
    expect(localMsgs("1")).toHaveLength(1);
    return;
  }
  log.next = 2n;
  log.ended = true;
  for (let redraw = 0; redraw < 2; redraw++) {
    const page = draw();
    page.type(page.props);
    effects.splice(0).forEach((effect) => effect());
  }
  expect(go).toHaveBeenCalledExactlyOnceWith({ page: "session", id: "2", pane: null });
  expect(localMsgs("1")).toEqual([]);
  expect(localMsgs("2")).toMatchObject([{ ikey: "failed", text: "Keep the failed send" }]);
});

it.each([false, true])("settles final inputs before carrying, even when stored killed arrives first: %s", (killedFirst) => {
  const effects: (() => void | (() => void))[] = [];
  const refs: { current: unknown }[] = [];
  let slot = 0;
  vi.mocked(useRef).mockImplementation((initial) => {
    const index = slot++;
    refs[index] ??= { current: initial };
    return refs[index];
  });
  vi.mocked(useEffect).mockImplementation((effect) => { effects.push(effect); });
  vi.mocked(useMemo).mockImplementation((value) => value());
  vi.mocked(useState).mockImplementation((initial?: unknown) => [typeof initial === "function" ? initial() : initial, vi.fn()]);
  const log: Log & { loadEarlier: () => void; retry: () => void } = {
    rows: [], inputs: [], loading: false, earlier: false, loadingEarlier: false,
    breaks: new Set(), floor: -Infinity, ended: false, error: null, next: 0n, loadEarlier: vi.fn(), retry: vi.fn(),
  };
  vi.mocked(useLog).mockImplementation(() => log);
  const draw = () => {
    slot = 0;
    const page = SessionPage({ id: "1" });
    page.type(page.props);
    effects.splice(0).forEach((effect) => effect());
  };
  const at = Date.now();
  saveLocalMsgs("1", [{
    ikey: "accepted", text: "Taken but the response was lost", status: "failed", error: "Offline", at, after: "0",
    files: [{ name: "notes.txt", size: 5, path: "/input/notes.txt" }],
  }]);
  S.roots.set("1", storedRoot(1n));
  draw();
  if (killedFirst) {
    vi.mocked(useDetails).mockReturnValueOnce({ details: [create(SessionDetailsSchema, { id: 1n, killed: true })], ended: [], error: null });
    draw();
    expect(go).not.toHaveBeenCalled();
    expect(localMsgs("1")).toHaveLength(1);
    expect(localMsgs("2")).toEqual([]);
  }
  log.inputs = [create(SessionInputSchema, {
    id: 1n, sender: InputSender.HUMAN, senderId: "browser", text: "Taken but the response was lost",
    receivedAt: timestampFromDate(new Date(at)), files: [{ path: "/input/notes.txt" }],
  })];
  log.next = 2n;
  log.ended = true;
  draw();
  expect(localMsgs("1")).toEqual([]);
  expect(localMsgs("2")).toEqual([]);
  expect(useItems("2", { ...log, inputs: [], next: 0n }, null)).toEqual([]);
  expect(go).toHaveBeenCalledExactlyOnceWith({ page: "session", id: "2", pane: null });
});
