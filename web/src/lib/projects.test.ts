import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { InputSender, ListRunsResponseSchema, OutputKind, OutputPreviewSchema, OutputType, ProjectSchema, RunState, RuntimeState } from "../gen/coagent/v1/coagent_pb";
import { secondRound, usedUp } from "../test/run";
import { pipelines } from "./client";
import { projectList, workOfProject } from "./projects";
import { markSeen } from "./readMarks";
import { markOpened, readRunActivity } from "./runLists";
import { S, saveLocalMsgs, type Root } from "./store";
import { forgetToken, saveToken } from "./token";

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

it("counts a project's own live sessions, running pipelines and unread failures", async () => {
  const live = { ...secondRound().run!, workDir: "/src/tool" };
  const failed = { ...usedUp().run!, workDir: "/src/tool", endedAt: timestampFromDate(new Date(10)) };
  const read = vi.spyOn(pipelines, "listRuns").mockImplementation(async ({ state }) =>
    create(ListRunsResponseSchema, { runs: [state === RunState.RUNNING ? live : failed] }),
  );
  saveToken("present");
  markSeen("runs", 1n);
  S.roots = new Map([
    ["1", root(1n, "/src/tool")],
    ["2", { ...root(2n, "/src/tool"), over: false }],
    ["3", root(3n, "/src/tool")],
    ["4", { ...root(4n, "/src/other"), over: false }],
    ["5", { ...root(5n, "/src/tool"), runId: String(live.id), over: false }],
  ]);
  saveLocalMsgs("3", [{ ikey: "k", text: "x", at: 0, after: "0", status: "failed" }]);
  try {
    await readRunActivity(new AbortController().signal);
    expect(read.mock.calls.map(([request]) => request.state)).toEqual([RunState.FAILED, RunState.RUNNING]);
    expect(workOfProject("/src/tool")).toEqual({ live: 4, working: 2, needs: 2 });
    markOpened(failed);
    expect(workOfProject("/src/tool")).toEqual({ live: 4, working: 2, needs: 1 });
    expect(workOfProject("/src/none")).toEqual({ live: 0, working: 0, needs: 0 });
  } finally {
    read.mockRestore();
    forgetToken();
    localStorage.clear();
  }
});

it("counts a run with unread block answers once in its project", () => {
  const answer = create(OutputPreviewSchema, { id: 2n, type: OutputType.MESSAGE, kind: OutputKind.ANSWER, preview: "Done" });
  for (const id of [11n, 12n]) {
    S.roots.set(String(id), { ...root(id, "/src/tool"), runId: "7", latest: answer });
    markSeen(String(id), 1n);
  }
  try {
    expect(workOfProject("/src/tool").needs).toBe(1);
    markSeen("11", 2n);
    expect(workOfProject("/src/tool").needs).toBe(1);
    markSeen("12", 2n);
    expect(workOfProject("/src/tool").needs).toBe(0);
  } finally {
    localStorage.clear();
  }
});
