import { create } from "@bufbuild/protobuf";
import { useEffect } from "react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ListCommandsResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { discovery } from "../lib/client";
import { render } from "../test/render";
import { Composer } from "./Composer";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useEffect: vi.fn() }));

const effects: (() => void | (() => void))[] = [];
const cleanups: (() => void)[] = [];

beforeEach(() => {
  vi.useFakeTimers();
  vi.mocked(useEffect).mockImplementation((effect, deps) => {
    if (typeof deps?.[1] === "bigint") effects.push(effect);
  });
});

afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
  effects.length = 0;
  vi.clearAllTimers();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

it.each([
  { live: false, ended: false, calls: 0 },
  { live: false, ended: true, calls: 0 },
  { live: true, ended: true, calls: 0 },
  { live: true, ended: false, calls: 1 },
])("makes command calls only for a live run: $live, $ended", async ({ live, ended, calls }) => {
  const read = vi.spyOn(discovery, "listCommands").mockResolvedValue(create(ListCommandsResponseSchema));
  render(<Composer runId="700" newest={0n} live={live} ended={ended} />);
  for (const effect of effects.splice(0)) {
    const cleanup = effect();
    if (typeof cleanup === "function") cleanups.push(cleanup);
  }
  await vi.advanceTimersByTimeAsync(8000);
  expect(read).toHaveBeenCalledTimes(calls);
  if (calls) expect(read).toHaveBeenCalledWith({ sessionId: 700n }, expect.anything());
});
