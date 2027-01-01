import { create } from "@bufbuild/protobuf";
import { useLayoutEffect, useRef, useState } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { pipelines } from "../../lib/client";
import { StartRunResponseSchema, type StartRunResponse } from "../../gen/coagent/v1/coagent_pb";
import { checkedChange } from "../../test/pipeline";
import { useRunLaunch } from "./useRunLaunch";

vi.mock("react", async (original) => ({
  ...await original<typeof import("react")>(), useLayoutEffect: vi.fn(), useRef: vi.fn(), useState: vi.fn(),
}));

afterEach(() => vi.restoreAllMocks());

function renderLaunch() {
  const states: unknown[] = [];
  const refs: { current: unknown }[] = [];
  let cleanup: ReturnType<Parameters<typeof useLayoutEffect>[0]>;
  let index = 0;
  let ref = 0;
  const write = vi.fn();
  vi.mocked(useLayoutEffect).mockImplementation((effect) => {
    cleanup ??= effect();
  });
  vi.mocked(useRef).mockImplementation((initial) => {
    const slot = ref++;
    return refs[slot] ?? (refs[slot] = { current: initial });
  });
  vi.mocked(useState).mockImplementation((initial?: unknown) => {
    const slot = index++;
    if (!(slot in states)) states[slot] = typeof initial === "function" ? initial() : initial;
    return [states[slot], (value: unknown) => {
      write();
      states[slot] = value;
    }] as never;
  });
  const close = vi.fn();
  const draw = () => {
    index = 0;
    ref = 0;
    return useRunLaunch(close);
  };
  return { draw, close, write, unmount: () => cleanup?.() };
}

it.each(["changed", "removed"])("blocks Start after a %s pipeline until the operator acts again", async (change) => {
  const shown = checkedChange();
  const replacement = { ...shown, inputs: [], name: "Replacement", id: change === "changed" ? shown.id : 22n };
  const list = vi.spyOn(pipelines, "listPipelines").mockResolvedValue({ pipelines: [replacement] } as never);
  const start = vi.spyOn(pipelines, "startRun").mockResolvedValue({ runId: 31n } as never);
  const { draw } = renderLaunch();
  const current = draw();
  const first = current.send(shown, {});
  await current.send(replacement, {});
  await first;
  await current.send(replacement, {});
  expect(start).not.toHaveBeenCalled();
  expect(list).toHaveBeenCalledOnce();
  expect(draw().review).toBe(true);
  draw().reviewed();
  expect(draw().review).toBe(false);
  await draw().send(replacement, {});
  expect(start).toHaveBeenCalledExactlyOnceWith(expect.objectContaining({ pipelineId: replacement.id, inputs: {} }));
});

it.each(["success", "failure"])("ignores a Start %s that arrives after leaving the form", async (outcome) => {
  const shown = checkedChange();
  vi.spyOn(pipelines, "listPipelines").mockResolvedValue({ pipelines: [shown] } as never);
  let resolve!: (response: StartRunResponse) => void;
  let reject!: (reason: Error) => void;
  const answer = new Promise<StartRunResponse>((accept, refuse) => {
    resolve = accept;
    reject = refuse;
  });
  const start = vi.spyOn(pipelines, "startRun").mockReturnValue(answer);
  const { draw, close, write, unmount } = renderLaunch();
  const sending = draw().send(shown, { task: "A change" });
  await vi.waitFor(() => expect(start).toHaveBeenCalledOnce());
  location.hash = "#/projects";
  unmount();
  write.mockClear();
  if (outcome === "success") resolve(create(StartRunResponseSchema, { runId: 31n }));
  else reject(new Error("Start reply lost"));
  await sending;
  expect(location.hash).toBe("#/projects");
  expect(close).not.toHaveBeenCalled();
  expect(write).not.toHaveBeenCalled();
});
