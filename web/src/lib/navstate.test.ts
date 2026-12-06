import { create } from "@bufbuild/protobuf";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { InputSender, ProjectSchema, RuntimeState } from "../gen/coagent/v1/coagent_pb";
import { discovery } from "./client";
import { projectDir } from "./navstate";
import { S, type Root } from "./store";

function root(key: string, project: string, workDir: string, worktree = ""): Root {
  return {
    id: BigInt(key),
    key,
    name: "",
    project,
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
  vi.spyOn(discovery, "createProject").mockImplementation(async (req) => ({ path: `/projects/${req.name}` }) as never);
  vi.spyOn(discovery, "listSpawnFavorites").mockImplementation(async () => ({ paths: ["/fav/app", "/fav/tool"] }) as never);
  S.projects = [];
  S.roots = new Map();
});

describe("projectDir", () => {
  it("opens a listed project through CreateProject, whatever roots elsewhere share its name", async () => {
    S.projects = [create(ProjectSchema, { name: "app" })];
    S.roots = new Map([["1", root("1", "app", "/src/app")]]);
    expect(await projectDir("app")).toBe("/projects/app");
    expect(discovery.listSpawnFavorites).not.toHaveBeenCalled();
  });

  it("keeps a listed project's temporary flag", async () => {
    S.projects = [create(ProjectSchema, { name: "t1", temporary: true })];
    await projectDir("t1");
    expect(discovery.createProject).toHaveBeenCalledWith({ name: "t1", temporary: true });
  });

  it("finds an unlisted project by its plain roots' work dirs, never a worktree's", async () => {
    S.roots = new Map([
      ["1", root("1", "tool", "/src/wt/tool", "feature")],
      ["2", root("2", "tool", "/src/tool")],
    ]);
    expect(await projectDir("tool")).toBe("/src/tool");
  });

  it("falls back to a favorite named like an unlisted project with only worktree roots", async () => {
    S.roots = new Map([["1", root("1", "tool", "/src/wt/tool", "feature")]]);
    expect(await projectDir("tool")).toBe("/fav/tool");
  });
});
