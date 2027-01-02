import { create } from "@bufbuild/protobuf";
import { useState, type Dispatch } from "react";
import { afterEach, expect, it, vi } from "vitest";
import {
  GetRunResponseSchema, ListRunsResponseSchema, RunSchema, RunState, RuntimeState,
} from "../gen/coagent/v1/coagent_pb";
import { pipelines } from "./client";
import { storedRoot } from "./sessionRows";
import * as store from "./store";
import * as reread from "./useReread";
import { boxAtWork, readWorkingRuns, useWorkingRuns, workInBox } from "./workingRuns";

const { S } = store;

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useState: vi.fn() }));

afterEach(() => {
  S.roots.clear();
  S.loaded = false;
  S.error = null;
  vi.restoreAllMocks();
});

it.each([
  { runs: [], working: false },
  { runs: [{ id: 21n, image: "python:example" }], working: true },
  { runs: [{ id: 22n, image: "node:22" }], working: false },
])("checks work for the selected box with runs $runs", async ({ runs, working }) => {
  S.loaded = true;
  vi.spyOn(pipelines, "listRuns").mockResolvedValue(create(ListRunsResponseSchema, { runs }));
  await expect(boxAtWork("/shop", "python:example")).resolves.toBe(working);
});

it("asks what would end when the work read fails", async () => {
  S.loaded = true;
  vi.spyOn(pipelines, "listRuns").mockRejectedValue(new Error("Run list interrupted"));
  await expect(boxAtWork("/shop", "")).resolves.toBe(true);
});

it("refreshes sessions before deciding that a box has no work", async () => {
  S.loaded = true;
  vi.spyOn(pipelines, "listRuns").mockResolvedValue(create(ListRunsResponseSchema));
  vi.spyOn(store, "loadRuns").mockImplementation(async () => {
    S.roots.set("40", { ...storedRoot(40n), state: RuntimeState.RUNNING, projectDir: "/shop" });
  });
  await expect(boxAtWork("/shop", "")).resolves.toBe(true);
});

it("asks what would end when refreshing the sessions fails", async () => {
  S.loaded = true;
  vi.spyOn(store, "loadRuns").mockImplementation(async () => { S.error = "Session list interrupted"; });
  const list = vi.spyOn(pipelines, "listRuns").mockResolvedValue(create(ListRunsResponseSchema));
  await expect(boxAtWork("/shop", "")).resolves.toBe(true);
  expect(list).not.toHaveBeenCalled();
});

it("a box's dialog names the runs of its image and no others", async () => {
  const own = create(RunSchema, { id: 21n, image: "python:example", title: "Work in Python" });
  const other = create(RunSchema, { id: 22n, title: "Work in the default box" });
  const list = vi.spyOn(pipelines, "listRuns").mockResolvedValue(create(ListRunsResponseSchema, { runs: [own, other] }));
  const signal = new AbortController().signal;
  const read = await readWorkingRuns("/shop", [], signal);
  expect(workInBox(read, "/shop", "python:example").runs).toEqual([own]);
  expect(list).toHaveBeenCalledWith(expect.objectContaining({ state: RunState.RUNNING, workDir: "/shop" }), { signal });
});

it("names a session that works in the box after its run has ended", async () => {
  S.roots.set("40", {
    ...storedRoot(40n), state: RuntimeState.RUNNING, runId: "12", projectDir: "/shop", title: "Working Fix",
  });
  vi.spyOn(pipelines, "listRuns").mockResolvedValue(create(ListRunsResponseSchema));
  const ended = create(GetRunResponseSchema, { run: { id: 12n, image: "python:example", state: RunState.SUCCEEDED } });
  const get = vi.spyOn(pipelines, "getRun").mockResolvedValue(ended);
  const signal = new AbortController().signal;
  const read = await readWorkingRuns("/shop", ["12"], signal);
  expect(get).toHaveBeenCalledWith({ runId: 12n }, { signal });
  expect(workInBox(read, "/shop", "python:example").sessions.map(({ title }) => title)).toEqual(["Working Fix"]);
  expect(workInBox(read, "/shop", "").sessions).toEqual([]);
});

it("retries the sessions list as well as the runs in a work dialog", () => {
  const next = vi.fn();
  vi.mocked(useState).mockImplementation((initial?: unknown): [unknown, Dispatch<unknown>] => [initial, next]);
  vi.spyOn(reread, "useReread").mockReturnValue("");
  const reload = vi.spyOn(store, "loadRuns").mockResolvedValue(undefined);
  S.error = "Session list interrupted";
  try {
    const work = useWorkingRuns();
    expect(work.error).toBe("Session list interrupted");
    work.retry();
    expect(reload).toHaveBeenCalledOnce();
    expect(next.mock.calls[0][0](0)).toBe(1);
  } finally {
    S.error = null;
  }
});
