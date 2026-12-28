import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { discovery, sessions } from "./client";
import * as send from "./send";
import { startRun, type RunPlace } from "./startRun";
import { localMsgs, S } from "./store";

let calls: string[];

beforeEach(() => {
  vi.useFakeTimers();
  calls = [];
  localStorage.clear();
  S.projects = [];
  S.roots = new Map();
  vi.spyOn(discovery, "createProject").mockImplementation(async () => {
    calls.push("project");
    return { path: "/projects/fresh" } as never;
  });
  vi.spyOn(sessions, "createSession").mockImplementation(async () => {
    calls.push("session");
    return { sessionId: 7n } as never;
  });
  vi.spyOn(discovery, "listProjects").mockImplementation(async () => {
    calls.push("list projects");
    return { projects: [] } as never;
  });
  vi.spyOn(sessions, "listSessions").mockImplementation(async () => {
    calls.push("list sessions");
    return { sessions: [] } as never;
  });
  vi.spyOn(send, "sendLocal").mockImplementation(async () => {
    calls.push("send");
  });
  vi.spyOn(sessions, "setSessionTitle").mockResolvedValue({} as never);
  vi.spyOn(sessions, "setOrchestratorMode").mockImplementation(async () => {
    calls.push("orchestrator");
    return {} as never;
  });
  vi.spyOn(sessions, "killSession").mockResolvedValue({} as never);
});

afterEach(() => {
  vi.clearAllTimers();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe("starting a run", () => {
  it.each<{ name: string; place: RunPlace; workDir: string; create?: object }>([
    { name: "a listed project", place: { kind: "project", value: "/srv/api" }, workDir: "/srv/api" },
    { name: "an existing folder", place: { kind: "folder", value: "/src/tool" }, workDir: "/src/tool" },
    { name: "a new project", place: { kind: "new", value: "tool" }, workDir: "/projects/fresh", create: { name: "tool" } },
    { name: "a temporary project", place: { kind: "temporary", value: "" }, workDir: "/projects/fresh", create: { temporary: true } },
  ])("starts in $name before listing and sending", async ({ place, workDir, create }) => {
    expect(await startRun(place, "model", "Do the work", [])).toBe("7");
    expect(sessions.createSession).toHaveBeenCalledWith({ workDir, model: "model" });
    expect(calls).toEqual([...(create ? ["project"] : []), "session", "send", "list projects", "list sessions"]);
    if (create) expect(discovery.createProject).toHaveBeenCalledWith(create);
    else expect(discovery.createProject).not.toHaveBeenCalled();
    expect(send.sendLocal).toHaveBeenCalledWith("7", 7n, "Do the work", 0n, []);
    expect(sessions.setSessionTitle).not.toHaveBeenCalled();
    expect(sessions.setOrchestratorMode).not.toHaveBeenCalled();
  });

  it("enables orchestrator mode after creation and before sending", async () => {
    expect(await startRun({ kind: "temporary", value: "" }, "model", "Do the work", [], true)).toBe("7");
    expect(sessions.setOrchestratorMode).toHaveBeenCalledExactlyOnceWith({ sessionId: 7n, on: true });
    expect(calls).toEqual(["project", "session", "orchestrator", "send", "list projects", "list sessions"]);
    expect(send.sendLocal).toHaveBeenCalledExactlyOnceWith("7", 7n, "Do the work", 0n, []);
  });

  it("keeps the task unsent when orchestrator mode is refused", async () => {
    const refusal = new Error("orchestrator refused");
    vi.mocked(sessions.setOrchestratorMode).mockRejectedValue(refusal);
    await expect(startRun({ kind: "project", value: "/src/tool" }, "", "Keep this task", [], true))
      .rejects.toBe(refusal);
    expect(sessions.killSession).toHaveBeenCalledExactlyOnceWith({ sessionId: 7n });
    expect(send.sendLocal).not.toHaveBeenCalled();
    expect(discovery.listProjects).not.toHaveBeenCalled();
    expect(sessions.listSessions).not.toHaveBeenCalled();
    expect(localStorage.length).toBe(0);
  });

  it("keeps the original mode refusal when ending the new run fails too", async () => {
    const refusal = new Error("orchestrator refused");
    vi.mocked(sessions.setOrchestratorMode).mockRejectedValue(refusal);
    vi.mocked(sessions.killSession).mockRejectedValue(new Error("kill refused"));
    await expect(startRun({ kind: "project", value: "/src/tool" }, "", "Keep this task", [], true))
      .rejects.toBe(refusal);
    expect(sessions.killSession).toHaveBeenCalledExactlyOnceWith({ sessionId: 7n });
    expect(send.sendLocal).not.toHaveBeenCalled();
    expect(localStorage.length).toBe(0);
  });

  it("stores and sends once while the list is pending and the run is absent", async () => {
    vi.mocked(send.sendLocal).mockRestore();
    const sent = vi.spyOn(sessions, "sendInput").mockResolvedValue({} as never);
    let release!: () => void;
    let reached!: () => void;
    const pending = new Promise<void>((resolve) => { release = resolve; });
    const reading = new Promise<void>((resolve) => { reached = resolve; });
    vi.mocked(discovery.listProjects).mockImplementation(async () => {
      reached();
      await pending;
      return { projects: [] } as never;
    });
    const starting = startRun({ kind: "project", value: "/src/tool" }, "", "Keep this task", []);
    try {
      await reading;
      expect(S.roots.has("7")).toBe(false);
      expect(localMsgs("7")).toMatchObject([{ text: "Keep this task" }]);
      expect(sent).toHaveBeenCalledTimes(1);
    } finally {
      release();
      await starting;
    }
    expect(S.roots.has("7")).toBe(false);
    expect(localMsgs("7")).toMatchObject([{ text: "Keep this task", status: "sent" }]);
    expect(sent).toHaveBeenCalledTimes(1);
  });

  it("starts with files alone and leaves naming to the server", async () => {
    const file = new File(["report"], "report.txt");
    expect(await startRun({ kind: "project", value: "/src/tool" }, "", "", [file])).toBe("7");
    expect(send.sendLocal).toHaveBeenCalledWith("7", 7n, "", 0n, [file]);
    expect(sessions.setSessionTitle).not.toHaveBeenCalled();
  });

  it("rejects a refused project without creating, sending or storing a run", async () => {
    vi.mocked(discovery.createProject).mockRejectedValue(new Error("project refused"));
    await expect(startRun({ kind: "new", value: "tool" }, "", "Keep this task", []))
      .rejects.toThrow("project refused");
    expect(sessions.createSession).not.toHaveBeenCalled();
    expect(discovery.listProjects).not.toHaveBeenCalled();
    expect(sessions.listSessions).not.toHaveBeenCalled();
    expect(send.sendLocal).not.toHaveBeenCalled();
    expect(localStorage.length).toBe(0);
  });

  it("rejects a refused session without listing, sending or storing a message", async () => {
    vi.mocked(sessions.createSession).mockRejectedValue(new Error("folder missing"));
    await expect(startRun({ kind: "folder", value: "/missing" }, "", "Keep this task", []))
      .rejects.toThrow("folder missing");
    expect(discovery.listProjects).not.toHaveBeenCalled();
    expect(sessions.listSessions).not.toHaveBeenCalled();
    expect(send.sendLocal).not.toHaveBeenCalled();
    expect(localStorage.length).toBe(0);
  });
});
