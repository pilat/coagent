import { create } from "@bufbuild/protobuf";
import { useEffect } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  BackgroundProcessSchema,
  ListBackgroundProcessesResponseSchema,
  type BackgroundProcess,
} from "../gen/coagent/v1/coagent_pb";
import { sessions } from "../lib/client";
import { render } from "../test/render";
import { RunContext } from "./RunContext";
import {
  ProcessList,
  ProcessRows,
  processDuration,
  processName,
  processState,
  readProcesses,
  shownProcesses,
} from "./ProcessList";

vi.mock("react", async (original) => ({ ...(await original<typeof import("react")>()), useEffect: vi.fn() }));

const process = (id: string, state: string, command = "") =>
  create(BackgroundProcessSchema, {
    id,
    state,
    toolCall: command ? { id: `call-${id}`, name: "Bash", argument: command } : undefined,
  });

const page = (processes: BackgroundProcess[], hasMore = false) =>
  create(ListBackgroundProcessesResponseSchema, { processes, hasMore });

const ids = (processes: BackgroundProcess[]) => processes.map((p) => p.id);

afterEach(() => {
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe("the background processes of a run", () => {
  it("shows every running process, then the four newest ended ones", () => {
    const list = [
      process("oldest", "completed"),
      process("run-old", "running"),
      process("end-2", "failed"),
      process("end-3", "completed"),
      process("end-4", "completed"),
      process("run-new", "running"),
      process("end-new", "completed"),
    ];
    const folded = ["run-new", "run-old", "end-new", "end-4", "end-3", "end-2"];
    expect(ids(shownProcesses(list, false))).toEqual(folded);
    expect(ids(shownProcesses(list, true))).toEqual([...folded, "oldest"]);
    expect(render(<ProcessRows processes={list} hasMore={false} />)).toContain("Show all 7");
    expect(render(<ProcessRows processes={list.slice(1)} hasMore={false} />)).not.toContain("Show all");
  });

  it("names a process by its command, or by its id when the call is unknown", () => {
    vi.spyOn(Date, "now").mockReturnValue(12000);
    const named = process("bgp_named", "running", "go test ./internal/session");
    named.startedAt = { $typeName: "google.protobuf.Timestamp", seconds: 0n, nanos: 0 };
    expect(processName(named)).toBe("go test ./internal/session");
    expect(processName(process("bgp_unknown", "running"))).toBe("bgp_unknown");
    expect(processDuration(named)).toBe("12 s");
  });

  it("includes older running processes beyond the page without duplicating listed ones", async () => {
    const listed = process("bgp_04", "running");
    const read = vi
      .spyOn(sessions, "listBackgroundProcesses")
      .mockResolvedValueOnce(page([process("bgp_02", "completed"), listed], true))
      .mockResolvedValueOnce(page([process("bgp_00", "completed"), process("bgp_01", "running")]));
    const got = await readProcesses(1n, [process("bgp_01", "running"), listed]);
    expect(ids(got.processes)).toEqual(["bgp_01", "bgp_02", "bgp_04"]);
    expect(got.hasMore).toBe(true);
    expect(read).toHaveBeenCalledTimes(2);
    expect(read.mock.calls[1][0]).toEqual({ sessionId: 1n, limit: 100, beforeId: "bgp_02" });
    expect(render(<ProcessRows {...got} />)).toContain("Only the 100 newest are listed.");
  });

  it("reads only the newest page when no running process is older, even with more history", async () => {
    const listed = process("bgp_04", "running");
    const read = vi
      .spyOn(sessions, "listBackgroundProcesses")
      .mockResolvedValue(page([process("bgp_02", "completed"), listed], true));
    await readProcesses(1n, [listed]);
    expect(read).toHaveBeenCalledTimes(1);
    await readProcesses(1n, []);
    expect(read).toHaveBeenCalledTimes(2);
  });

  it("gives no partial list if reading an older page fails", async () => {
    vi.spyOn(sessions, "listBackgroundProcesses")
      .mockResolvedValueOnce(page([process("bgp_02", "running")], true))
      .mockRejectedValueOnce(new Error("the connection was lost"));
    await expect(readProcesses(1n, [process("bgp_01", "running")])).rejects.toThrow("the connection was lost");
  });

  it.each([
    ["completed", "Done"],
    ["failed", "Failed"],
    ["timed_out", "Timed out"],
    ["output_limit_exceeded", "Output limit exceeded"],
    ["output_drain_timeout", "Output drain timeout"],
    ["cancelled", "Cancelled"],
    ["interrupted", "Interrupted"],
    ["future_state", "future_state"],
  ])("draws no ended state as running: %s", (state, word) => {
    const drawn = processState(process("bgp_01", state), true);
    expect(drawn.word).toBe(word);
    expect(drawn.tone).not.toBe(processState(process("bgp_02", "running"), true).tone);
  });

  it("shows the exit code of a failed process", () => {
    const failed = process("bgp_01", "failed");
    failed.exitCode = 0;
    expect(processState(failed, true).word).toBe("Exit 0");
  });

  it("says so for a run that never had one", () => {
    const html = render(<ProcessRows processes={[]} hasMore={false} />);
    expect(html).toContain("This run has started no background processes.");
  });

  it("draws a running process row of an ended run as idle", () => {
    const html = render(
      <RunContext value={{ id: "1", live: false, subagents: [] }}>
        <ProcessRows processes={[process("process", "running")]} hasMore={false} />
      </RunContext>,
    );
    expect(html.match(/data-tone="([^"]+)"/)?.[1]).toBe("idle");
    expect(html).toContain(">Running</span>");
  });

  it("reads once for each Status reply, without a timer of its own", async () => {
    vi.useFakeTimers();
    const effects: (() => unknown)[] = [];
    vi.mocked(useEffect).mockImplementation((effect) => void effects.push(effect));
    const read = vi.spyOn(sessions, "listBackgroundProcesses").mockResolvedValue(page([process("bgp_01", "running")]));
    render(<ProcessList sessionId={1n} status={null} ended />);
    effects.forEach((effect) => effect());
    await vi.advanceTimersByTimeAsync(20000);
    expect(read).toHaveBeenCalledTimes(1);
  });
});
