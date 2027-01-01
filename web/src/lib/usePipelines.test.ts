import { create } from "@bufbuild/protobuf";
import { useEffect, useRef, useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import {
  ListPipelinesResponseSchema,
  ListProjectsResponseSchema,
  ListSessionsResponseSchema,
  ProjectSchema,
  type ListPipelinesResponse,
} from "../gen/coagent/v1/coagent_pb";
import { discovery, pipelines, sessions } from "./client";
import { P } from "./pipelines";
import { S } from "./store";
import { getToken } from "./token";
import { usePipelines } from "./usePipelines";
import { checkedChange } from "../test/pipeline";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(),
  useState: vi.fn(),
  useRef: vi.fn(),
  useEffect: vi.fn(),
}));
vi.mock("./token", () => ({ getToken: vi.fn(() => "test") }));

let cleanup: (() => void) | undefined;

function mounted(folders = ["/work/shop"]) {
  const state: unknown[] = [];
  const refs: unknown[] = [];
  let effect!: () => void | (() => void);
  const draw = () => {
    let index = 0;
    let ref = 0;
    vi.mocked(useState).mockImplementation((initial?: unknown) => {
      const field = index++;
      if (!(field in state)) state[field] = typeof initial === "function" ? initial() : initial;
      return [state[field], (next: unknown) => {
        state[field] = typeof next === "function" ? next(state[field]) : next;
      }] as never;
    });
    vi.mocked(useRef).mockImplementation((initial?: unknown) => {
      const field = ref++;
      refs[field] ??= { current: initial };
      return refs[field] as never;
    });
    vi.mocked(useEffect).mockImplementation((next) => { effect = next; });
    return usePipelines(folders);
  };
  const restart = () => {
    cleanup?.();
    draw();
    cleanup = effect() || undefined;
  };
  restart();
  return { draw, restart };
}

function pendingRead() {
  let resolve!: (value: ListPipelinesResponse) => void;
  const promise = new Promise<ListPipelinesResponse>((answer) => { resolve = answer; });
  return { promise, resolve };
}

afterEach(() => {
  cleanup?.();
  cleanup = undefined;
  P.pipelines = [];
  P.ready = false;
  P.workDirs = [];
  Object.assign(P, { error: "" });
  S.projects = [];
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.mocked(getToken).mockReturnValue("test");
});

it("reads an unlisted project's pipelines explicitly after the global list succeeds empty", async () => {
  P.ready = true;
  const pending = pendingRead();
  const call = vi.spyOn(pipelines, "listPipelines").mockReturnValue(pending.promise);
  const view = mounted();
  expect(call).toHaveBeenCalledExactlyOnceWith({ workDir: "/work/shop" }, { signal: expect.any(AbortSignal) });
  expect(view.draw().known("/work/shop")).toBe(false);
  pending.resolve(create(ListPipelinesResponseSchema, { pipelines: [checkedChange()] }));
  await vi.waitFor(() => expect(view.draw().known("/work/shop")).toBe(true));
  expect(view.draw().pipelines.map(({ name }) => name)).toEqual(["Checked change"]);
  expect(P.pipelines).toEqual([]);
});

it("polls once per unlisted project and keeps its pipelines after a failed refresh", async () => {
  vi.useFakeTimers();
  P.ready = true;
  const call = vi.spyOn(pipelines, "listPipelines")
    .mockResolvedValueOnce(create(ListPipelinesResponseSchema, { pipelines: [checkedChange()] }))
    .mockRejectedValue(new Error("Scoped refresh refused"));
  const view = mounted(["/work/shop", "/work/shop"]);
  await vi.advanceTimersByTimeAsync(0);
  expect(call).toHaveBeenCalledOnce();
  await vi.advanceTimersByTimeAsync(4000);
  expect(call).toHaveBeenCalledTimes(2);
  expect(view.draw().known("/work/shop")).toBe(true);
  expect(view.draw().pipelines.map(({ name }) => name)).toEqual(["Checked change"]);
  expect(view.draw().error).toContain("Scoped refresh refused");
  call.mockResolvedValue(create(ListPipelinesResponseSchema, { pipelines: [] }));
  view.draw().retry();
  view.restart();
  await vi.advanceTimersByTimeAsync(0);
  expect(view.draw().pipelines).toEqual([]);
  expect(view.draw().error).toBe("");
});

it("uses a globally served project without duplicating its read", async () => {
  P.ready = true;
  P.workDirs = ["/work/shop"];
  S.projects = [create(ProjectSchema, { workDir: "/work/shop" })];
  const call = vi.spyOn(pipelines, "listPipelines");
  const view = mounted();
  expect(view.draw().known("/work/shop")).toBe(true);
  expect(call).not.toHaveBeenCalled();
});

it("rereads a globally served project's pipelines on request while the global list is healthy", async () => {
  P.ready = true;
  P.workDirs = ["/work/shop"];
  S.projects = [create(ProjectSchema, { workDir: "/work/shop" })];
  const call = vi.spyOn(pipelines, "listPipelines")
    .mockResolvedValue(create(ListPipelinesResponseSchema, { pipelines: [checkedChange()] }));
  const view = mounted();
  view.draw().retry();
  await vi.waitFor(() => expect(view.draw().pipelines).toEqual([checkedChange()]));
  expect(call).toHaveBeenCalledExactlyOnceWith({}, { signal: undefined });
});

it("keeps a global pipeline failure visible and retries it even when its project is already known", async () => {
  P.ready = true;
  P.workDirs = ["/work/shop"];
  Object.assign(P, { error: "Global pipelines refused" });
  S.projects = [create(ProjectSchema, { workDir: "/work/shop" })];
  vi.spyOn(discovery, "listProjects").mockResolvedValue(create(ListProjectsResponseSchema, { projects: S.projects }));
  vi.spyOn(sessions, "listSessions").mockResolvedValue(create(ListSessionsResponseSchema));
  const call = vi.spyOn(pipelines, "listPipelines").mockResolvedValue(create(ListPipelinesResponseSchema));
  const view = mounted();
  expect(view.draw().error).toBe("Global pipelines refused");
  view.draw().retry();
  await vi.waitFor(() => expect(view.draw().error).toBe(""));
  expect(call).toHaveBeenCalledOnce();
});

it("keeps a displayed global pipeline when its project disappears and the scoped read fails", async () => {
  vi.useFakeTimers();
  P.ready = true;
  P.pipelines = [checkedChange()];
  S.projects = [create(ProjectSchema, { workDir: "/work/shop" })];
  vi.spyOn(pipelines, "listPipelines").mockRejectedValue(new Error("Scoped refresh refused"));
  const view = mounted();
  expect(view.draw().pipelines.map(({ name }) => name)).toEqual(["Checked change"]);
  P.pipelines = [];
  S.projects = [];
  view.restart();
  await vi.advanceTimersByTimeAsync(0);
  expect(view.draw().known("/work/shop")).toBe(true);
  expect(view.draw().pipelines.map(({ name }) => name)).toEqual(["Checked change"]);
  expect(view.draw().error).toContain("Scoped refresh refused");
});

it("keeps the newest global snapshot after it replaces an earlier scoped answer", async () => {
  vi.useFakeTimers();
  P.ready = true;
  vi.spyOn(pipelines, "listPipelines")
    .mockResolvedValueOnce(create(ListPipelinesResponseSchema, { pipelines: [checkedChange()] }))
    .mockRejectedValue(new Error("Scoped refresh refused"));
  const view = mounted();
  await vi.advanceTimersByTimeAsync(0);
  expect(view.draw().pipelines.map(({ name }) => name)).toEqual(["Checked change"]);
  P.pipelines = [{ ...checkedChange(), name: "Newest change" }];
  S.projects = [create(ProjectSchema, { workDir: "/work/shop" })];
  view.restart();
  expect(view.draw().pipelines.map(({ name }) => name)).toEqual(["Newest change"]);
  P.pipelines = [];
  S.projects = [];
  view.restart();
  await vi.advanceTimersByTimeAsync(0);
  expect(view.draw().pipelines.map(({ name }) => name)).toEqual(["Newest change"]);
  expect(view.draw().error).toContain("Scoped refresh refused");
});

it("keeps each successful scope when another scope fails and when the reader returns to it", async () => {
  vi.useFakeTimers();
  P.ready = true;
  const call = vi.spyOn(pipelines, "listPipelines")
    .mockResolvedValueOnce(create(ListPipelinesResponseSchema, { pipelines: [checkedChange()] }))
    .mockRejectedValue(new Error("Other scope refused"));
  const folders = ["/work/shop"];
  const view = mounted(folders);
  await vi.advanceTimersByTimeAsync(0);
  folders[0] = "/work/other";
  view.restart();
  await vi.advanceTimersByTimeAsync(0);
  expect(view.draw().known("/work/other")).toBe(false);
  folders[0] = "/work/shop";
  view.restart();
  await vi.advanceTimersByTimeAsync(0);
  expect(view.draw().known("/work/shop")).toBe(true);
  expect(view.draw().pipelines.map(({ name }) => name)).toEqual(["Checked change"]);
  expect(call).toHaveBeenCalledTimes(3);
});

it.each(["unmount", "sign out"])("ignores a late scoped answer after %s", async (ending) => {
  P.ready = true;
  const pending = pendingRead();
  const call = vi.spyOn(pipelines, "listPipelines").mockReturnValue(pending.promise);
  const view = mounted();
  const signal = call.mock.calls[0][1]!.signal!;
  if (ending === "unmount") cleanup?.();
  else vi.mocked(getToken).mockReturnValue("");
  pending.resolve(create(ListPipelinesResponseSchema, { pipelines: [checkedChange()] }));
  await Promise.resolve();
  await Promise.resolve();
  expect(view.draw().pipelines).toEqual([]);
  expect(view.draw().known("/work/shop")).toBe(false);
  if (ending === "unmount") expect(signal.aborted).toBe(true);
});

it("reads no scoped pipelines without a token", () => {
  vi.mocked(getToken).mockReturnValue("");
  const call = vi.spyOn(pipelines, "listPipelines");
  mounted();
  expect(call).not.toHaveBeenCalled();
});

it("keeps an empty scope pending until the first global pipeline answer", () => {
  const view = mounted([]);
  expect(view.draw().ready).toBe(false);
  P.ready = true;
  expect(view.draw().ready).toBe(true);
});

it("does not treat a newly discovered folder as covered by an older global pipeline answer", () => {
  P.ready = true;
  Object.assign(P, { workDirs: ["/work/old"] });
  S.projects = [create(ProjectSchema, { workDir: "/work/new" })];
  const pending = pendingRead();
  const call = vi.spyOn(pipelines, "listPipelines").mockReturnValue(pending.promise);
  const view = mounted(["/work/new"]);
  expect(view.draw().known("/work/new")).toBe(false);
  expect(call).toHaveBeenCalledExactlyOnceWith({ workDir: "/work/new" }, { signal: expect.any(AbortSignal) });
});

it("stops scoped polling when the token disappears before the next redraw", async () => {
  vi.useFakeTimers();
  P.ready = true;
  const call = vi.spyOn(pipelines, "listPipelines").mockResolvedValue(create(ListPipelinesResponseSchema));
  mounted();
  await vi.advanceTimersByTimeAsync(0);
  vi.mocked(getToken).mockReturnValue("");
  await vi.advanceTimersByTimeAsync(4000);
  expect(call).toHaveBeenCalledOnce();
});
