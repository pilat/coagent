import { create } from "@bufbuild/protobuf";
import { useEffect } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { ListSubagentsResponseSchema, SubagentState } from "../gen/coagent/v1/coagent_pb";
import { sessions } from "../lib/client";
import { useSubagents } from "./useSubagents";

vi.mock("react", async (original) => ({ ...await original<typeof import("react")>(), useEffect: vi.fn() }));

const effects: (() => void | (() => void))[] = [];
const cleanups: (() => void)[] = [];

function Probe({ busy, live }: { busy: boolean; live: boolean }) {
  const { subagents } = useSubagents(7n, busy, live, !live);
  return <p>{subagents.length}</p>;
}

function open(busy: boolean, live = true) {
  renderToStaticMarkup(<Probe busy={busy} live={live} />);
  for (const effect of effects.splice(0)) {
    const cleanup = effect();
    if (typeof cleanup === "function") cleanups.push(cleanup);
  }
}

beforeEach(() => {
  vi.useFakeTimers();
  vi.mocked(useEffect).mockImplementation((effect) => { effects.push(effect); });
});

afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
  vi.useRealTimers();
  vi.restoreAllMocks();
});

it.each([
  { busy: true, state: SubagentState.COMPLETED },
  { busy: false, state: SubagentState.QUEUED },
  { busy: false, state: SubagentState.RUNNING },
])("reads again while the run or a subagent works: $busy, $state", async ({ busy, state }) => {
  const read = vi.spyOn(sessions, "listSubagents")
    .mockResolvedValue(create(ListSubagentsResponseSchema, { subagents: [{ sessionId: 8n, parentId: 7n, state }] }));
  open(busy);
  await vi.advanceTimersByTimeAsync(4000);
  expect(read).toHaveBeenCalledTimes(2);
  cleanups.splice(0).forEach((cleanup) => cleanup());
  await vi.advanceTimersByTimeAsync(8000);
  expect(read).toHaveBeenCalledTimes(2);
});

it("stops reading when the last subagent ends", async () => {
  const read = vi.spyOn(sessions, "listSubagents")
    .mockResolvedValueOnce(create(ListSubagentsResponseSchema, { subagents: [{ state: SubagentState.RUNNING }] }))
    .mockResolvedValue(create(ListSubagentsResponseSchema));
  open(false);
  await vi.advanceTimersByTimeAsync(20000);
  expect(read).toHaveBeenCalledTimes(2);
});

it.each(["running", "error"])("reads an ended run's subagents once, even on %s", async (result) => {
  const read = vi.spyOn(sessions, "listSubagents");
  if (result === "error") read.mockRejectedValue(new Error("offline"));
  else read.mockResolvedValue(create(ListSubagentsResponseSchema, { subagents: [{ state: SubagentState.RUNNING }] }));
  open(true, false);
  await vi.advanceTimersByTimeAsync(20000);
  expect(read).toHaveBeenCalledTimes(1);
});
