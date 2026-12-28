import { create } from "@bufbuild/protobuf";
import { useEffect, useState } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { GetBackgroundProcessOutputResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { sessions } from "../lib/client";
import { useOutput } from "./ProcessOutput";

vi.mock("react", async (original) => {
  const react = await original<typeof import("react")>();
  return { ...react, useEffect: vi.fn(), useState: vi.fn(react.useState) };
});

const effects: (() => void | (() => void))[] = [];
const cleanups: (() => void)[] = [];

function Probe({ live, request }: { live: boolean; request: number }) {
  useOutput(1n, "bgp_01", live, request);
  return null;
}

// Effects run after the render, as in a browser: an update during a static render loops.
function open(live: boolean, request = 0) {
  renderToStaticMarkup(<Probe live={live} request={request} />);
  for (const effect of effects.splice(0)) {
    const cleanup = effect();
    if (typeof cleanup === "function") cleanups.push(cleanup);
  }
}

const outputOf = (state: string) =>
  create(GetBackgroundProcessOutputResponseSchema, { process: { id: "bgp_01", state } });

beforeEach(() => {
  vi.useFakeTimers();
  vi.mocked(useEffect).mockImplementation((effect) => void effects.push(effect));
});

afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
  vi.useRealTimers();
  vi.restoreAllMocks();
});

it("reads the output again until the process has ended", async () => {
  const read = vi
    .spyOn(sessions, "getBackgroundProcessOutput")
    .mockResolvedValueOnce(outputOf("running"))
    .mockResolvedValue(outputOf("completed"));
  open(true);
  await vi.advanceTimersByTimeAsync(20000);
  expect(read).toHaveBeenCalledTimes(2);
});

it("shows loading on the first live read, but not on three later polls or an error retry", async () => {
  const pending = vi.fn();
  vi.mocked(useState).mockReturnValueOnce([null, vi.fn()]).mockReturnValueOnce([false, pending]);
  const read = vi.spyOn(sessions, "getBackgroundProcessOutput")
    .mockResolvedValueOnce(outputOf("running"))
    .mockRejectedValueOnce(new Error("Sample read failed"))
    .mockResolvedValue(outputOf("running"));
  open(true);
  await vi.advanceTimersByTimeAsync(0);
  expect(pending).toHaveBeenCalledWith(true);
  pending.mockClear();
  for (let poll = 0; poll < 3; poll++) {
    await vi.advanceTimersByTimeAsync(4000);
    expect(pending).not.toHaveBeenCalledWith(true);
  }
  expect(read).toHaveBeenCalledTimes(4);
});

it("asks nothing for an ended run until told to", async () => {
  const read = vi.spyOn(sessions, "getBackgroundProcessOutput").mockResolvedValue(outputOf("completed"));
  open(false);
  await vi.advanceTimersByTimeAsync(20000);
  expect(read).not.toHaveBeenCalled();
});

it("clears a pending indicator on a non-live run without requesting output", async () => {
  const pending = vi.fn();
  vi.mocked(useState).mockReturnValueOnce([null, vi.fn()]).mockReturnValueOnce([true, pending]);
  const read = vi.spyOn(sessions, "getBackgroundProcessOutput");
  open(false);
  await vi.advanceTimersByTimeAsync(0);
  expect(pending).toHaveBeenCalledWith(false);
  expect(read).not.toHaveBeenCalled();
});

it.each(["running", "failure"])("reads an ended run once per press, even on %s", async (result) => {
  const read = vi.spyOn(sessions, "getBackgroundProcessOutput");
  if (result === "failure") read.mockRejectedValue(new Error("offline"));
  else read.mockResolvedValue(outputOf("running"));
  open(false, 1);
  await vi.advanceTimersByTimeAsync(20000);
  expect(read).toHaveBeenCalledTimes(1);
  open(false, 2);
  await vi.advanceTimersByTimeAsync(20000);
  expect(read).toHaveBeenCalledTimes(2);
});
