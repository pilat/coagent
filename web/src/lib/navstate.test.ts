import { create } from "@bufbuild/protobuf";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { InputSender, ProjectSchema, RuntimeState } from "../gen/coagent/v1/coagent_pb";
import { discovery, sessions } from "./client";
import { N, openStart, orderedRoots, projectNodes, searchHits, startTask } from "./navstate";
import * as send from "./send";
import { S, type Root } from "./store";

function root(key: string, project: string, workDir: string, worktree = ""): Root {
  return {
    id: BigInt(key),
    key,
    name: "",
    project,
    projectDir: worktree ? "/srv/oss/api" : workDir,
    title: "",
    scheduled: false,
    workDir,
    model: "",
    effort: "",
    status: "active",
    over: true,
    orch: false,
    temp: false,
    worktree,
    at: 0,
    state: RuntimeState.IDLE,
    ctx: 0,
    win: 0,
    ask: InputSender.HUMAN,
    askFrom: 0n,
  };
}

beforeEach(() => {
  vi.restoreAllMocks();
  vi.stubGlobal("document", { querySelector: () => null });
  vi.spyOn(discovery, "createProject").mockResolvedValue({ path: "/projects/.temporary/fresh" } as never);
  vi.spyOn(discovery, "listProjects").mockResolvedValue({ projects: [] } as never);
  vi.spyOn(sessions, "listSessions").mockResolvedValue({ sessions: [] } as never);
  vi.spyOn(sessions, "createSession").mockResolvedValue({ sessionId: 7n } as never);
  vi.spyOn(sessions, "setSessionTitle").mockResolvedValue({} as never);
  vi.spyOn(send, "sendLocal").mockResolvedValue();
  N.start = null;
  S.projects = [];
  S.roots = new Map();
});

describe("the project tree", () => {
  it("keeps same-named projects apart, each with its own sessions", () => {
    S.projects = ["/srv/oss/api", "/srv/work/api"].map((workDir) => create(ProjectSchema, { name: "api", workDir }));
    S.roots = new Map([
      ["1", root("1", "api", "/worktrees/api-123/fix", "fix")],
      ["2", root("2", "api", "/srv/work/api")],
    ]);
    expect(projectNodes().map((p) => [p.dir, p.label])).toEqual([
      ["/srv/oss/api", "oss/api"], ["/srv/work/api", "work/api"],
    ]);
    expect(orderedRoots("/srv/oss/api").map((r) => r.key)).toEqual(["1"]);
    expect(orderedRoots("/srv/work/api").map((r) => r.key)).toEqual(["2"]);
    const hits = searchHits("api").filter((h) => h.sec === "Projects");
    expect(hits.map((h) => [h.key, h.name, h.right])).toEqual([
      ["Projects/srv/oss/api", "oss/api", "1 session"], ["Projects/srv/work/api", "work/api", "1 session"],
    ]);
    hits[0].run();
    expect(S.proj).toBe("/srv/oss/api");
  });

  it("shows a session's project that the list does not hold", () => {
    S.roots = new Map([["1", root("1", "tool", "/src/tool")]]);
    expect(projectNodes().map((p) => [p.dir, p.name, p.label])).toEqual([["/src/tool", "tool", "tool"]]);
    expect(orderedRoots("/src/tool").map((r) => r.key)).toEqual(["1"]);
  });
});

describe("startTask", () => {
  it.each([
    ["a listed project's own directory", "/srv/oss/api", "", "/srv/oss/api"],
    ["the typed folder trimmed", "folder", "  /src/tool  ", "/src/tool"],
    ["a new temporary project", "temp", "", "/projects/.temporary/fresh"],
  ])("starts in %s", async (_name, proj, path, workDir) => {
    S.projects = [create(ProjectSchema, { name: "api", workDir: "/srv/oss/api" })];
    openStart(proj);
    Object.assign(N.start!, { path, text: "Do the work", model: "model" });
    await startTask();
    expect(sessions.createSession).toHaveBeenCalledWith({ workDir, model: "model" });
    expect(sessions.setSessionTitle).toHaveBeenCalledWith({ sessionId: 7n, title: "Do the work" });
    expect(discovery.createProject).toHaveBeenCalledTimes(proj === "temp" ? 1 : 0);
    if (proj === "temp") expect(discovery.createProject).toHaveBeenCalledWith({ temporary: true });
    expect(send.sendLocal).toHaveBeenCalledWith("7", 7n, "Do the work", 0n, []);
    expect(N.start).toBeNull();
  });

  it("needs a path for another folder", async () => {
    openStart("folder");
    Object.assign(N.start!, { path: "  ", text: "Do the work" });
    await startTask();
    expect(sessions.createSession).not.toHaveBeenCalled();
    expect(discovery.createProject).not.toHaveBeenCalled();
  });

  it("starts with only a file and leaves its stored name to the daemon's title rule", async () => {
    openStart("/src/tool");
    const file = new File(["report"], "report.pdf");
    N.start!.files = [file];
    await startTask();
    expect(sessions.setSessionTitle).not.toHaveBeenCalled();
    expect(send.sendLocal).toHaveBeenCalledWith("7", 7n, "", 0n, [file]);
    expect(N.start).toBeNull();
  });

  it("keeps the draft and shows the refusal", async () => {
    openStart("folder");
    Object.assign(N.start!, { path: "/missing", text: "Do the work" });
    vi.spyOn(sessions, "createSession").mockRejectedValue(new Error('directory "/missing" does not exist'));
    await startTask();
    expect(sessions.createSession).toHaveBeenCalledWith({ workDir: "/missing", model: "" });
    expect(N.start).toMatchObject({ path: "/missing", text: "Do the work", busy: false, err: 'directory "/missing" does not exist' });
  });
});
