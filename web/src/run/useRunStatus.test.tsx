import { create } from "@bufbuild/protobuf";
import { useEffect } from "react";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { GetSessionStatusResponseSchema } from "../gen/coagent/v1/coagent_pb";
import { sessions } from "../lib/client";
import { useRunStatus } from "./RunFacts";

vi.mock("react", async (original) => ({ ...(await original<typeof import("react")>()), useEffect: vi.fn() }));

const effects: (() => void | (() => void))[] = [];
const cleanups: (() => void)[] = [];

function Probe({ sessionId, working, live }: { sessionId: bigint; working: boolean; live: boolean }) {
  return <p>{String(useRunStatus(sessionId, working, live).busy)}</p>;
}

// Effects run after the render, as in a browser: an update during a static render loops.
function open(sessionId: bigint, working: boolean, live = true) {
  const html = renderToStaticMarkup(<Probe sessionId={sessionId} working={working} live={live} />);
  for (const effect of effects.splice(0)) {
    const cleanup = effect();
    if (typeof cleanup === "function") cleanups.push(cleanup);
  }
  return html;
}

const idle = create(GetSessionStatusResponseSchema);
const withProcess = create(GetSessionStatusResponseSchema, {
  backgroundProcesses: [{ id: "bgp_01", state: "running" }],
});
const withSubagent = create(GetSessionStatusResponseSchema, { subagentsActive: 1 });

beforeEach(() => {
  vi.useFakeTimers();
  vi.mocked(useEffect).mockImplementation((effect) => void effects.push(effect));
});

afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
  vi.useRealTimers();
  vi.restoreAllMocks();
});

it.each([
  { what: "the run", working: true, status: idle },
  { what: "a subagent", working: false, status: withSubagent },
  { what: "a background process", working: false, status: withProcess },
])("re-reads Status while $what works", async ({ working, status }) => {
  const read = vi.spyOn(sessions, "getSessionStatus").mockResolvedValue(status);
  open(1n, working);
  await vi.advanceTimersByTimeAsync(0);
  expect(read).toHaveBeenCalledTimes(1);
  await vi.advanceTimersByTimeAsync(4000);
  expect(read).toHaveBeenCalledTimes(2);
});

it("stops reading after the last process ends", async () => {
  const read = vi.spyOn(sessions, "getSessionStatus").mockResolvedValueOnce(withProcess).mockResolvedValue(idle);
  open(1n, false);
  await vi.advanceTimersByTimeAsync(20000);
  expect(read).toHaveBeenCalledTimes(2);
});

it("asks nothing for an ended run", async () => {
  const read = vi.spyOn(sessions, "getSessionStatus").mockResolvedValue(idle);
  expect(open(1n, true, false)).toBe("<p>false</p>");
  await vi.advanceTimersByTimeAsync(20000);
  expect(read).not.toHaveBeenCalled();
});
