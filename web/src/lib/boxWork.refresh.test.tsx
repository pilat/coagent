import { create } from "@bufbuild/protobuf";
import { useEffect, useRef, useState } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ListBoxesResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { refreshBoxes, useBoxes } from "./boxes";
import { boxWork, closeBoxError, createBox, recreateBox, removeBox } from "./boxWork";
import { discovery } from "./client";
import { forgetToken, saveToken } from "./token";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useEffect: vi.fn(), useRef: vi.fn(), useState: vi.fn() }));

const cleanups: (() => void)[] = [];

beforeEach(() => {
  vi.mocked(useState).mockImplementation((initial?: unknown) => [typeof initial === "function" ? initial() : initial, () => {}] as never);
  vi.mocked(useRef).mockImplementation((initial?: unknown) => ({ current: initial }) as never);
});

const at = (workDir: string) => ({ workDir, image: "" });

afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
  for (const name of ["create", "recreate", "remove", "read-failed", "visible-error", "left-page"]) closeBoxError(`/work/${name}`);
  forgetToken();
  vi.restoreAllMocks();
});

it.each(["create", "recreate", "remove"])("keeps %s work visible until the boxes were read after the act", async (name) => {
  let answer!: (value: ReturnType<typeof create<typeof ListBoxesResponseSchema>>) => void;
  const list = vi.spyOn(discovery, "listBoxes").mockResolvedValueOnce(create(ListBoxesResponseSchema))
    .mockImplementationOnce(() => new Promise((resolve) => { answer = resolve; }));
  vi.spyOn(discovery, "createBox").mockResolvedValue({} as never);
  vi.spyOn(discovery, "removeBox").mockResolvedValue({} as never);
  mount();
  await vi.waitFor(() => expect(list).toHaveBeenCalledOnce());
  const path = `/work/${name}`;
  const pending = name === "create" ? createBox(at(path)) : name === "recreate" ? recreateBox(at(path)) : removeBox(at(path), false);
  await vi.waitFor(() => expect(list).toHaveBeenCalledTimes(2));
  expect(boxWork(path)?.word).toMatch(/Creating|Recreating|Removing/);
  answer(create(ListBoxesResponseSchema));
  await pending;
  expect(boxWork(path)).toBeUndefined();
});

it("releases box work with a refusal when its refresh fails", async () => {
  const list = vi.spyOn(discovery, "listBoxes").mockResolvedValueOnce(create(ListBoxesResponseSchema))
    .mockRejectedValueOnce(new Error("the read failed"));
  vi.spyOn(discovery, "removeBox").mockResolvedValue({} as never);
  mount();
  await vi.waitFor(() => expect(list).toHaveBeenCalledOnce());
  await removeBox(at("/work/read-failed"), false);
  expect(list).toHaveBeenCalledTimes(2);
  expect(boxWork("/work/read-failed")).toMatchObject({ word: "", error: expect.stringContaining("the read failed") });
});

it.each(["create", "recreate", "remove"])("reads the boxes after %s is refused and keeps its refusal", async (name) => {
  const list = vi.spyOn(discovery, "listBoxes").mockResolvedValue(create(ListBoxesResponseSchema));
  vi.spyOn(discovery, "createBox").mockRejectedValue(new Error("the old box is gone"));
  vi.spyOn(discovery, "removeBox").mockRejectedValue(new Error("the old box is gone"));
  mount();
  await vi.waitFor(() => expect(list).toHaveBeenCalledOnce());
  const path = `/work/${name}`;
  await (name === "create" ? createBox(at(path)) : name === "recreate" ? recreateBox(at(path)) : removeBox(at(path), false));
  expect(list).toHaveBeenCalledTimes(2);
  expect(boxWork(path)).toMatchObject({ word: "", error: expect.stringContaining("the old box is gone") });
});

it("keeps the later boxes answer when an earlier read finishes last", async () => {
  let earlier!: (value: ReturnType<typeof create<typeof ListBoxesResponseSchema>>) => void;
  let later!: (value: ReturnType<typeof create<typeof ListBoxesResponseSchema>>) => void;
  const list = vi.spyOn(discovery, "listBoxes").mockImplementationOnce(() => new Promise((resolve) => { earlier = resolve; }))
    .mockImplementationOnce(() => new Promise((resolve) => { later = resolve; }));
  const draw = reader();
  draw();
  const fresh = refreshBoxes();
  await vi.waitFor(() => expect(list).toHaveBeenCalledTimes(2));
  later(create(ListBoxesResponseSchema, { defaultBoxImage: "image:later" }));
  await fresh;
  earlier(create(ListBoxesResponseSchema, { defaultBoxImage: "image:earlier" }));
  await vi.waitFor(() => expect(draw().boxes?.defaultBoxImage).toBe("image:later"));
  await Promise.resolve();
  expect(draw().boxes?.defaultBoxImage).toBe("image:later");
});

it("applies an act's fresh read before releasing its buttons while a later poll is pending", async () => {
  let answerAct!: (value: ReturnType<typeof create<typeof ListBoxesResponseSchema>>) => void;
  let answerPoll!: (value: ReturnType<typeof create<typeof ListBoxesResponseSchema>>) => void;
  let poll!: () => void;
  const timeout = window.setTimeout;
  vi.spyOn(window, "setTimeout").mockImplementation(((handler: TimerHandler, delay?: number, ...args: unknown[]) => {
    if (delay === 4000) {
      poll = handler as () => void;
      return 123;
    }
    return timeout(handler, delay, ...args);
  }) as typeof window.setTimeout);
  const list = vi.spyOn(discovery, "listBoxes").mockResolvedValueOnce(create(ListBoxesResponseSchema, {
    boxes: [{ workDir: "/work/remove", image: "image:before" }],
  })).mockImplementationOnce(() => new Promise((resolve) => { answerAct = resolve; }))
    .mockImplementationOnce(() => new Promise((resolve) => { answerPoll = resolve; }));
  vi.spyOn(discovery, "removeBox").mockResolvedValue({} as never);
  const draw = reader();
  draw();
  await vi.waitFor(() => expect(draw().boxes?.boxes).toHaveLength(1));
  const pending = removeBox(at("/work/remove"), false);
  await vi.waitFor(() => expect(list).toHaveBeenCalledTimes(2));
  poll();
  expect(list).toHaveBeenCalledTimes(3);
  answerAct(create(ListBoxesResponseSchema));
  await pending;
  try {
    expect(draw().boxes?.boxes).toHaveLength(0);
    expect(boxWork("/work/remove")).toBeUndefined();
  } finally {
    answerPoll(create(ListBoxesResponseSchema));
  }
});

it("keeps a later good answer when an older forced read fails last", async () => {
  let refuse!: (error: Error) => void;
  const list = vi.spyOn(discovery, "listBoxes").mockResolvedValueOnce(create(ListBoxesResponseSchema))
    .mockImplementationOnce(() => new Promise((_resolve, reject) => { refuse = reject; }))
    .mockResolvedValueOnce(create(ListBoxesResponseSchema, { defaultBoxImage: "image:fresh" }));
  vi.spyOn(discovery, "removeBox").mockResolvedValue({} as never);
  const draw = reader();
  draw();
  await vi.waitFor(() => expect(list).toHaveBeenCalledOnce());
  const pending = removeBox(at("/work/read-failed"), false);
  await vi.waitFor(() => expect(list).toHaveBeenCalledTimes(2));
  await refreshBoxes();
  refuse(new Error("the older read failed"));
  await pending;
  expect(draw().boxes?.defaultBoxImage).toBe("image:fresh");
  expect(draw().error).toBe("");
  expect(boxWork("/work/read-failed")).toBeUndefined();
});

it("does not report leaving the page as a failed boxes refresh", async () => {
  const list = vi.spyOn(discovery, "listBoxes").mockResolvedValueOnce(create(ListBoxesResponseSchema))
    .mockImplementationOnce((_request, options) => new Promise((_resolve, reject) => {
      options?.signal?.addEventListener("abort", () => reject(new DOMException("page left", "AbortError")));
    }));
  vi.spyOn(discovery, "removeBox").mockResolvedValue({} as never);
  mount();
  await vi.waitFor(() => expect(list).toHaveBeenCalledOnce());
  const pending = removeBox(at("/work/left-page"), false);
  await vi.waitFor(() => expect(list).toHaveBeenCalledTimes(2));
  cleanups.splice(0).forEach((cleanup) => cleanup());
  await pending;
  expect(boxWork("/work/left-page")).toBeUndefined();
});

it("marks failed forced-refresh data stale and clears the error after a good read", async () => {
  const list = vi.spyOn(discovery, "listBoxes").mockResolvedValueOnce(create(ListBoxesResponseSchema));
  vi.spyOn(discovery, "removeBox").mockResolvedValue({} as never);
  const draw = reader();
  draw();
  await vi.waitFor(() => expect(draw().boxes).not.toBeNull());
  list.mockRejectedValueOnce(new Error("the forced read failed"));
  await removeBox(at("/work/visible-error"), false);
  expect(boxWork("/work/visible-error")?.word).toBe("");
  expect(draw().error).toBe("the forced read failed");
  list.mockResolvedValueOnce(create(ListBoxesResponseSchema, { defaultBoxImage: "image:fresh" }));
  await refreshBoxes();
  expect(draw().error).toBe("");
  expect(draw().boxes?.defaultBoxImage).toBe("image:fresh");
  expect(boxWork("/work/visible-error")).toBeUndefined();
});

it("clears a refresh note after a good boxes read while the page is closed", async () => {
  saveToken("present".repeat(4));
  const list = vi.spyOn(discovery, "listBoxes").mockResolvedValueOnce(create(ListBoxesResponseSchema))
    .mockRejectedValueOnce(new Error("the forced read failed"))
    .mockResolvedValueOnce(create(ListBoxesResponseSchema));
  vi.spyOn(discovery, "removeBox").mockResolvedValue({} as never);
  mount();
  await vi.waitFor(() => expect(list).toHaveBeenCalledOnce());
  await removeBox(at("/work/visible-error"), false);
  expect(boxWork("/work/visible-error")?.error).toContain("cannot read the boxes");
  cleanups.splice(0).forEach((cleanup) => cleanup());
  await refreshBoxes();
  expect(list).toHaveBeenCalledTimes(3);
  expect(boxWork("/work/visible-error")).toBeUndefined();
});

function Probe() {
  useBoxes();
  return null;
}

function mount() {
  const effects: (() => void | (() => void))[] = [];
  vi.mocked(useEffect).mockImplementation((effect) => { effects.push(effect); });
  renderToStaticMarkup(<Probe />);
  for (const effect of effects) {
    const cleanup = effect();
    if (cleanup) cleanups.push(cleanup);
  }
}

function reader() {
  const state: unknown[] = [];
  let mounted = false;
  return () => {
    let field = 0;
    const effects: (() => void | (() => void))[] = [];
    vi.mocked(useState).mockImplementation((initial?: unknown) => {
      const index = field++;
      if (!(index in state)) state[index] = typeof initial === "function" ? initial() : initial;
      return [state[index], (next: unknown) => { state[index] = typeof next === "function" ? next(state[index]) : next; }] as never;
    });
    vi.mocked(useRef).mockImplementation((initial?: unknown) => {
      const index = field++;
      if (!(index in state)) state[index] = { current: initial };
      return state[index] as never;
    });
    vi.mocked(useEffect).mockImplementation((effect) => { if (!mounted) effects.push(effect); });
    const read = useBoxes();
    if (!mounted) {
      mounted = true;
      for (const effect of effects) {
        const cleanup = effect();
        if (cleanup) cleanups.push(cleanup);
      }
    }
    return read;
  };
}
