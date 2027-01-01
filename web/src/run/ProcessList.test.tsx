import { create } from "@bufbuild/protobuf";
import { useEffect } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import {
  BackgroundProcessSchema,
  ListBackgroundProcessesResponseSchema,
  SubagentSchema,
  type BackgroundProcess,
} from "../gen/coagent/v1/coagent_pb";
import { sessions } from "../lib/client";
import { render } from "../test/render";
import {
  ProcessList,
  ProcessRows,
  processDuration,
  processName,
  processState,
  readProcesses,
  shownProcesses,
  useProcesses,
} from "./ProcessList";
import { RunContext } from "./RunContext";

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
    expect(processDuration(named)).toBe("12s");
  });

  it("keeps a chosen process when it ends, in age order beside the four newest ended ones", () => {
    const list = [
      process("oldest", "completed"),
      process("chosen", "running"),
      ...Array.from({ length: 4 }, (_, i) => process(`end-${i}`, "completed")),
    ];
    expect(ids(shownProcesses(list, false, "chosen"))).toEqual(["chosen", "end-3", "end-2", "end-1", "end-0"]);
    list[1].state = "completed";
    const folded = ["end-3", "end-2", "end-1", "end-0", "chosen"];
    expect(ids(shownProcesses(list, false, "chosen"))).toEqual(folded);
    expect(ids(shownProcesses(list, true, "chosen"))).toEqual([...folded, "oldest"]);
    expect(ids(shownProcesses(list, false, "chosen"))).toEqual(folded);
    expect(ids(shownProcesses(list, false, "end-2"))).toEqual(folded.slice(0, 4));
  });

  it.each([5, 6])("marks a chosen old ended process and offers Show all only for omitted nodes: %s", (count) => {
    const processes = Array.from({ length: count }, (_, i) => process(`end-${i}`, "completed"));
    const html = render(
      <RunContext value={{ id: "1", live: true, subagents: [], selected: { kind: "process", id: "end-0" } }}>
        <ProcessRows processes={processes} hasMore={false} />
      </RunContext>,
    );
    expect(/href="#\/sessions\/1\/process\/end-0"[^>]*aria-current="true"/.test(html)).toBe(true);
    expect(html.includes("Show all")).toBe(count === 6);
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
    expect(drawn).not.toEqual(processState(process("bgp_02", "running"), true));
  });

  it("shows the exit code of a failed process", () => {
    const failed = process("bgp_01", "failed");
    failed.exitCode = 0;
    expect(processState(failed, true).word).toBe("Exit 0");
  });

  it("names the subagent that started a process and leaves out the run itself", () => {
    const subagents = [create(SubagentSchema, { sessionId: 2n, parentId: 1n, description: "inspect" })];
    const list = [{ ...process("own", "completed"), ownerSessionId: 1n }, { ...process("other", "completed"), ownerSessionId: 2n }];
    const html = render(<RunContext value={{ id: "1", live: true, subagents }}><ProcessRows processes={list} hasMore={false} /></RunContext>);
    expect(html.match(/by inspect/g)).toHaveLength(1);
    expect(html).toContain('href="#/sessions/1/process/own"');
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
    const Ended = () => <ProcessList {...useProcesses(1n, null, false, true)} />;
    render(<Ended />);
    effects.forEach((effect) => effect());
    await vi.advanceTimersByTimeAsync(20000);
    expect(read).toHaveBeenCalledTimes(1);
  });
});
