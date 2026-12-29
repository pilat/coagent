import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { beforeEach, describe, expect, it } from "vitest";
import { InputSender, ProjectSchema, RuntimeState } from "../gen/coagent/v1/coagent_pb";
import { projectList, runsOfProject } from "./projects";
import { S, saveLocalMsgs, type Root } from "./store";

function root(id: bigint, workDir: string, project = "tool"): Root {
  return {
    id,
    key: String(id),
    project,
    projectDir: workDir,
    title: "Task",
    scheduled: false,
    model: "model",
    effort: "",
    status: "active",
    over: true,
    orch: false,
    temp: false,
    at: 1000,
    state: RuntimeState.IDLE,
    ask: InputSender.HUMAN,
  };
}

beforeEach(() => {
  S.projects = [];
  S.roots = new Map();
});

describe("the projects offered by the client", () => {
  it("keeps listed projects and their order", () => {
    const listed = [
      create(ProjectSchema, { name: "second", workDir: "/src/second" }),
      create(ProjectSchema, { name: "first", workDir: "/src/first" }),
    ];
    S.projects = listed;
    expect(projectList()).toEqual(listed);
    expect(projectList()[0]).toBe(listed[0]);
  });

  it("shows a session's project that the list does not hold", () => {
    S.roots.set("1", root(1n, "/src/tool"));
    expect(projectList()).toMatchObject([{
      name: "tool", workDir: "/src/tool", temporary: false,
      lastActivity: timestampFromDate(new Date(1000)),
    }]);
  });

  it("adds each missing live folder once and keeps same-named folders apart", () => {
    S.projects = [create(ProjectSchema, { name: "api", workDir: "/srv/oss/api" })];
    S.roots.set("1", root(1n, "/srv/oss/api", "api"));
    S.roots.set("2", root(2n, "/srv/work/api", "api"));
    S.roots.set("3", root(3n, "/srv/work/api", "api"));
    expect(projectList().map((p) => [p.name, p.workDir])).toEqual([
      ["api", "/srv/oss/api"], ["api", "/srv/work/api"],
    ]);
  });

  it("offers a preset folder that neither source lists", () => {
    expect(projectList("/missing/api")).toMatchObject([{ name: "api", workDir: "/missing/api" }]);
    S.roots.set("1", root(1n, "/missing/api", "named project"));
    expect(projectList("/missing/api").map((p) => p.name)).toEqual(["named project"]);
  });

  it("never adds an empty preset or an empty live folder", () => {
    S.roots.set("1", root(1n, ""));
    expect(projectList("  ")).toEqual([]);
  });
});

it("counts a project's live runs and those that work or need the operator", () => {
  S.roots = new Map([
    ["1", root(1n, "/src/tool")],
    ["2", { ...root(2n, "/src/tool"), over: false }],
    ["3", root(3n, "/src/tool")],
    ["4", { ...root(4n, "/src/other"), over: false }],
  ]);
  saveLocalMsgs("3", [{ ikey: "k", text: "x", at: 0, after: "0", status: "failed" }]);
  expect(runsOfProject("/src/tool")).toEqual({ live: 3, working: 1, needs: 1 });
  expect(runsOfProject("/src/none")).toEqual({ live: 0, working: 0, needs: 0 });
  localStorage.clear();
});
