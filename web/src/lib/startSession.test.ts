import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { discovery, pipelines, sessions } from "./client";
import * as send from "./send";
import { startSession, type SessionPlace } from "./startSession";
import { localMsgs, S } from "./store";
import { saveToken } from "./token";

let calls: string[];
const storageKeys = () => Array.from({ length: localStorage.length }, (_, i) => localStorage.key(i));

beforeEach(() => {
  vi.useFakeTimers();
  calls = [];
  localStorage.clear();
  saveToken("present");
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
  vi.spyOn(pipelines, "listPipelines").mockResolvedValue({ pipelines: [] } as never);
  vi.spyOn(send, "sendLocal").mockImplementation(async () => {
    calls.push("send");
  });
  vi.spyOn(sessions, "setSessionTitle").mockResolvedValue({} as never);
  vi.spyOn(sessions, "setOrchestratorMode").mockResolvedValue({} as never);
});

afterEach(() => {
  vi.clearAllTimers();
  vi.useRealTimers();
  vi.restoreAllMocks();
});

describe("starting a session", () => {
  it.each<{ name: string; place: SessionPlace; workDir: string; create?: object }>([
    { name: "a listed project", place: { kind: "project", value: "/srv/api" }, workDir: "/srv/api" },
    { name: "an existing folder", place: { kind: "folder", value: "/src/tool" }, workDir: "/src/tool" },
    { name: "a new project", place: { kind: "new", value: "tool" }, workDir: "/projects/fresh", create: { name: "tool" } },
    { name: "a temporary project", place: { kind: "temporary", value: "" }, workDir: "/projects/fresh", create: { temporary: true } },
  ])("starts in $name before listing and sending", async ({ place, workDir, create }) => {
    expect(await startSession(place, "model", "Do the work", [])).toBe("7");
    expect(sessions.createSession).toHaveBeenCalledWith({ workDir, model: "model" });
    expect(calls).toEqual([...(create ? ["project"] : []), "session", "send", "list projects", "list sessions"]);
    if (create) expect(discovery.createProject).toHaveBeenCalledWith(create);
    else expect(discovery.createProject).not.toHaveBeenCalled();
    expect(send.sendLocal).toHaveBeenCalledWith("7", 7n, "Do the work", 0n, []);
    expect(sessions.setSessionTitle).not.toHaveBeenCalled();
    expect(sessions.setOrchestratorMode).not.toHaveBeenCalled();
  });

  it("stores and sends once while the list is pending and the session is absent", async () => {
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
    const starting = startSession({ kind: "project", value: "/src/tool" }, "", "Keep this task", []);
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
    expect(await startSession({ kind: "project", value: "/src/tool" }, "", "", [file])).toBe("7");
    expect(send.sendLocal).toHaveBeenCalledWith("7", 7n, "", 0n, [file]);
    expect(sessions.setSessionTitle).not.toHaveBeenCalled();
  });

  it("rejects a refused project without creating, sending or storing a session", async () => {
    const refusal = new Error("project refused");
    vi.mocked(discovery.createProject).mockRejectedValue(refusal);
    await expect(startSession({ kind: "new", value: "tool" }, "", "Keep this task", []))
      .rejects.toBe(refusal);
    expect(sessions.createSession).not.toHaveBeenCalled();
    expect(discovery.listProjects).not.toHaveBeenCalled();
    expect(sessions.listSessions).not.toHaveBeenCalled();
    expect(send.sendLocal).not.toHaveBeenCalled();
    expect(storageKeys()).toEqual(["coagent.token"]);
  });

  it("rejects a refused session without listing, sending or storing a message", async () => {
    const refusal = new Error("folder missing");
    vi.mocked(sessions.createSession).mockRejectedValue(refusal);
    await expect(startSession({ kind: "folder", value: "/missing" }, "", "Keep this task", []))
      .rejects.toBe(refusal);
    expect(discovery.listProjects).not.toHaveBeenCalled();
    expect(sessions.listSessions).not.toHaveBeenCalled();
    expect(send.sendLocal).not.toHaveBeenCalled();
    expect(storageKeys()).toEqual(["coagent.token"]);
  });
});
