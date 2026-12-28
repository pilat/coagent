import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { discovery, sessions } from "./client";
import * as send from "./send";
import { startRun, type RunPlace } from "./startRun";
import { S } from "./store";

let calls: string[];

beforeEach(() => {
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
});

afterEach(() => vi.restoreAllMocks());

describe("starting a run", () => {
  it.each<{ name: string; place: RunPlace; workDir: string; create?: object }>([
    { name: "a listed project", place: { kind: "project", value: "/srv/api" }, workDir: "/srv/api" },
    { name: "an existing folder", place: { kind: "folder", value: "/src/tool" }, workDir: "/src/tool" },
    { name: "a new project", place: { kind: "new", value: "tool" }, workDir: "/projects/fresh", create: { name: "tool" } },
    { name: "a temporary project", place: { kind: "temporary", value: "" }, workDir: "/projects/fresh", create: { temporary: true } },
  ])("starts in $name before listing and sending", async ({ place, workDir, create }) => {
    expect(await startRun(place, "model", "Do the work", [])).toBe("7");
    expect(sessions.createSession).toHaveBeenCalledWith({ workDir, model: "model" });
    expect(calls).toEqual([...(create ? ["project"] : []), "session", "list projects", "list sessions", "send"]);
    if (create) expect(discovery.createProject).toHaveBeenCalledWith(create);
    else expect(discovery.createProject).not.toHaveBeenCalled();
    expect(send.sendLocal).toHaveBeenCalledWith("7", 7n, "Do the work", 0n, []);
    expect(sessions.setSessionTitle).not.toHaveBeenCalled();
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
