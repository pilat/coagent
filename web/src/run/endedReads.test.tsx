import { create } from "@bufbuild/protobuf";
import { useEffect, useState, type ReactNode } from "react";
import { afterEach, expect, it, vi } from "vitest";
import { ListBackgroundProcessesResponseSchema, ListSessionDetailsResponseSchema, ListSubagentsResponseSchema, SessionDetailsSchema } from "../gen/coagent/v1/coagent_pb";
import { sessions } from "../lib/client";
import { useDetails } from "../lib/sessionRows";
import { render } from "../test/render";
import { ProcessList, useProcesses } from "./ProcessList";
import { RunContext } from "./RunContext";
import { useSubagents } from "./useSubagents";

vi.mock("react", async (original) => {
  const react = await original<typeof import("react")>();
  return { ...react, useEffect: vi.fn(), useState: vi.fn(react.useState) };
});

const cleanups: (() => void)[] = [];
afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
  vi.useRealTimers();
  vi.restoreAllMocks();
});

function page() {
  const previous: (readonly unknown[] | undefined)[] = [];
  const effects: (() => void)[] = [];
  let slot = 0;
  vi.mocked(useEffect).mockImplementation((effect, deps) => {
    const index = slot++;
    if (previous[index] && deps?.every((value, i) => Object.is(value, previous[index]?.[i]))) return;
    previous[index] = deps;
    effects.push(() => {
      cleanups[index]?.();
      cleanups[index] = effect() || (() => {});
    });
  });
  return (node: ReactNode) => {
    slot = 0;
    render(node);
    effects.splice(0).forEach((effect) => effect());
  };
}

function Processes({ ended }: { ended: boolean }) {
  return <ProcessList {...useProcesses(1n, null, false, ended)} />;
}

function Subagents({ ended }: { ended: boolean }) {
  useSubagents(1n, false, false, ended);
  return null;
}

function Details({ ended }: { ended: boolean }) {
  useDetails(ended);
  return null;
}

it.each(["subagents", "processes", "details"])("reads %s once more when the stream ends, without polling", async (kind) => {
  vi.useFakeTimers();
  const read = kind === "subagents"
    ? vi.spyOn(sessions, "listSubagents").mockResolvedValue(create(ListSubagentsResponseSchema))
    : kind === "processes"
      ? vi.spyOn(sessions, "listBackgroundProcesses").mockResolvedValue(create(ListBackgroundProcessesResponseSchema))
      : vi.spyOn(sessions, "listSessionDetails").mockResolvedValue(create(ListSessionDetailsResponseSchema));
  const draw = page();
  const view = (ended: boolean) => {
    if (kind === "subagents") return <Subagents ended={ended} />;
    if (kind === "details") return <Details ended={ended} />;
    return <RunContext value={{ id: "1", live: false, subagents: [] }}><Processes ended={ended} /></RunContext>;
  };
  draw(view(false));
  await vi.advanceTimersByTimeAsync(0);
  expect(read).toHaveBeenCalledOnce();
  draw(view(true));
  await vi.advanceTimersByTimeAsync(0);
  expect(read).toHaveBeenCalledTimes(2);
  draw(view(true));
  await vi.advanceTimersByTimeAsync(30000);
  expect(read).toHaveBeenCalledTimes(2);
});

it("does not reread details because its answer says the run was killed", async () => {
  vi.useFakeTimers();
  const stored = create(SessionDetailsSchema, { id: 1n, killed: true, killedAt: { seconds: 2000n } });
  let state = { details: null as typeof stored[] | null, error: null as string | null };
  vi.mocked(useState).mockImplementation(() => [state, (next: unknown) => { state = next as typeof state; }]);
  const read = vi.spyOn(sessions, "listSessionDetails").mockResolvedValue(create(ListSessionDetailsResponseSchema, { sessions: [stored] }));
  const draw = page();
  function Stored() {
    useDetails(false);
    return null;
  }
  draw(<Stored />);
  await vi.advanceTimersByTimeAsync(0);
  draw(<Stored />);
  await vi.advanceTimersByTimeAsync(30000);
  expect(read).toHaveBeenCalledOnce();
});
