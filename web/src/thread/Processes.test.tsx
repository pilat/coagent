import { create } from "@bufbuild/protobuf";
import { renderToStaticMarkup } from "react-dom/server";
import { afterEach, describe, expect, it, vi } from "vitest";
import { BackgroundProcessSchema, GetSessionStatusResponseSchema, ListBackgroundProcessesResponseSchema, type BackgroundProcess } from "../gen/coagent/v1/coagent_pb";
import { sessions } from "../lib/client";
import { BackgroundSection, loadProcesses, plainText } from "./Processes";

const process = (id: string, state: string, command = "") =>
  create(BackgroundProcessSchema, { id, state, ownerSessionId: 1n, ...(command ? { toolCall: { id: `call-${id}`, name: "Bash", argument: command } } : {}) });

async function draw(key: string, processes: BackgroundProcess[]) {
  vi.spyOn(sessions, "listBackgroundProcesses").mockResolvedValue(create(ListBackgroundProcessesResponseSchema, { processes }));
  await loadProcesses(key, 1n);
  return renderToStaticMarkup(<BackgroundSection rootKey={key} rootId={1n} />);
}

afterEach(() => vi.restoreAllMocks());

describe("the background processes in Status", () => {
  it("shows every running process, then the four newest ended ones", async () => {
    const list = [process("oldest", "completed"), process("run-old", "running"), process("end-2", "failed"),
      process("end-3", "completed"), process("end-4", "completed"), process("run-new", "running"), process("end-new", "completed")];
    const html = await draw("list", list);
    expect([...html.matchAll(/<code>(.*?)<\/code>/g)].map((m) => m[1])).toEqual(["run-new", "run-old", "end-new", "end-4", "end-3", "end-2"]);
    expect(html).toContain("Background processes");
    expect(html).toContain("2 running");
    expect(html).toContain("Show all 7");
  });

  it("names a process by its command, or by its id when the call is unknown", async () => {
    vi.spyOn(Date, "now").mockReturnValue(12000);
    const named = process("bgp_named", "running", "go test ./internal/session");
    named.startedAt = { $typeName: "google.protobuf.Timestamp", seconds: 0n, nanos: 0 };
    const html = await draw("commands", [process("bgp_unknown", "running"), named]);
    expect(html).toContain("<code>go test ./internal/session</code>");
    expect(html).toContain("<code>bgp_unknown</code>");
    expect(html).toContain("<em>12 s</em>");
  });

  it("includes older running processes beyond the page without duplicating listed ones", async () => {
    const listed = process("bgp_04", "running", "new command");
    const read = vi.spyOn(sessions, "listBackgroundProcesses")
      .mockResolvedValueOnce(create(ListBackgroundProcessesResponseSchema, {
        processes: [process("bgp_02", "completed"), listed], hasMore: true,
      }))
      .mockResolvedValueOnce(create(ListBackgroundProcessesResponseSchema, {
        processes: [process("bgp_00", "completed"), process("bgp_01", "running", "old command")],
      }));
    const status = create(GetSessionStatusResponseSchema, {
      backgroundProcesses: [process("bgp_01", "running"), process("bgp_04", "running")],
    });
    await loadProcesses("older-running", 1n, status.backgroundProcesses);
    const html = renderToStaticMarkup(<BackgroundSection rootKey="older-running" rootId={1n} status={status} />);
    expect([...html.matchAll(/<code>(.*?)<\/code>/g)].map((m) => m[1])).toEqual(["new command", "old command", "bgp_02"]);
    expect(html).toContain("2 running");
    expect(html).toContain("Show the 100 newest");
    expect(html).not.toContain("bgp_00");
    expect(read).toHaveBeenCalledTimes(2);
    expect(read).toHaveBeenNthCalledWith(2, { sessionId: 1n, limit: 100, beforeId: "bgp_02" });
  });

  it("reads only the newest page when no running process is older, even with more history", async () => {
    const listed = process("bgp_04", "running");
    const read = vi.spyOn(sessions, "listBackgroundProcesses").mockResolvedValue(create(ListBackgroundProcessesResponseSchema, {
      processes: [process("bgp_02", "completed"), listed], hasMore: true,
    }));
    await loadProcesses("no-older-running", 1n, [listed]);
    expect(read).toHaveBeenCalledTimes(1);
    read.mockClear();
    await loadProcesses("no-status-running", 1n);
    expect(read).toHaveBeenCalledTimes(1);
  });

  it("keeps cached processes if reading an older page fails", async () => {
    await draw("page-failure", [process("cached", "running", "cached command")]);
    const read = vi.mocked(sessions.listBackgroundProcesses);
    read.mockClear();
    read.mockResolvedValueOnce(create(ListBackgroundProcessesResponseSchema, {
      processes: [process("bgp_02", "running", "new command")], hasMore: true,
    })).mockRejectedValueOnce(new Error("the connection was lost"));
    await loadProcesses("page-failure", 1n, [process("bgp_01", "running")]);
    const html = renderToStaticMarkup(<BackgroundSection rootKey="page-failure" rootId={1n} />);
    expect(html).toContain("<code>cached command</code>");
    expect(html).not.toContain("new command");
    expect(read).toHaveBeenCalledTimes(2);
  });

  it("draws no ended state as running", async () => {
    for (const state of ["completed", "failed", "timed_out", "output_limit_exceeded", "output_drain_timeout", "cancelled", "interrupted", "future_state"]) {
      const html = await draw(`state-${state}`, [process(`bgp_${state}`, state)]);
      expect(html, state).not.toMatch(/class="[^"]*\bhs-run\b/);
    }
  });

  it("shows nothing for a tree that never had one", async () => {
    expect(await draw("empty", [])).toBe("");
  });
});

describe("captured output as text", () => {
  const text = (value: string, omitted = 1n) => plainText(new TextEncoder().encode(value), omitted);

  it("drops the cut first line only when earlier output is omitted", () => {
    expect(text("alf line\nnext\n")).toBe("next\n");
    expect(text("alf line\r\nnext\r\n")).toBe("next\n");
    expect(text("one endless line")).toBe("one endless line");
    expect(text("one endless line\n")).toBe("one endless line\n");
    expect(text("8%\r 9%\r10%\r100%\n")).toBe("100%\n");
    expect(text("first\nnext\n", 0n)).toBe("first\nnext\n");
    expect(text("x".repeat(128 * 1024), 0n)).toHaveLength(128 * 1024);
  });

  it("drops colour codes and progress that was overwritten", () => {
    const headers = "HTTP/1.1 200 OK\r\nA: b\r\n\r\nbody\n";
    expect(text(headers, 0n)).toBe("HTTP/1.1 200 OK\nA: b\n\nbody\n");
    expect(text("frame=1 fps=25\rframe=2 fps=25\r", 0n)).toBe("frame=2 fps=25");
    expect(text("\u001b[32mok\u001b[0m", 0n)).toBe("ok");
  });
});
