import { create } from "@bufbuild/protobuf";
import { timestampFromDate } from "@bufbuild/protobuf/wkt";
import { beforeEach, describe, expect, it } from "vitest";
import { InputSender, OutputKind, OutputPreviewSchema, OutputType, RuntimeState, SessionDetailsSchema } from "../gen/coagent/v1/coagent_pb";
import { listedSessions } from "./sessionRows";
import { markSeen } from "./readMarks";
import { S, type Root } from "./store";

function root(key: string, change: Partial<Root> = {}): Root {
  return {
    id: BigInt(key), key, project: "api", projectDir: "/srv/api", title: "Live task",
    scheduled: false, model: "model", effort: "", status: "active",
    over: true, orch: false, temp: false, at: 1000, state: RuntimeState.IDLE,
    ask: InputSender.HUMAN, ...change,
  };
}

const at = (ms: number) => timestampFromDate(new Date(ms));
const ids = (filter: Parameters<typeof listedSessions>[1]) => listedSessions([], filter).map((run) => run.id);

beforeEach(() => {
  localStorage.clear();
  S.roots = new Map();
});

describe("session lists", () => {
  it("selects live, working and needs you from the live rows", () => {
    const reply = create(OutputPreviewSchema, { id: 2n, type: OutputType.MESSAGE, kind: OutputKind.ANSWER, preview: "Done" });
    S.roots = new Map([
      ["1", root("1")],
      ["2", root("2", { over: false })],
      ["3", root("3", { latest: reply })],
      ["4", root("4", { latest: reply, state: RuntimeState.ERROR })],
    ]);
    markSeen("3", 1n);
    markSeen("4", 1n);
    expect(ids("live")).toEqual(["4", "3", "2", "1"]);
    expect(ids("working")).toEqual(["2"]);
    expect(ids("needs")).toEqual(["4", "3"]);
    expect(ids("ended")).toEqual([]);
  });

  it("keeps same-named projects apart by their folders", () => {
    S.roots = new Map([
      ["1", root("1", { projectDir: "/srv/oss/api" })],
      ["2", root("2", { projectDir: "/srv/work/api" })],
    ]);
    expect(listedSessions([], "live", "/srv/oss/api").map((run) => run.id)).toEqual(["1"]);
    expect(listedSessions([], "live", "/srv/work/api").map((run) => run.id)).toEqual(["2"]);
    const ended = create(SessionDetailsSchema, {
      id: 3n, killed: true, projectName: "api", workDir: "/srv/oss/api",
    });
    expect(listedSessions([ended], "ended", "/srv/oss/api").map((run) => run.id)).toEqual(["3"]);
    expect(listedSessions([ended], "ended", "/srv/work/api")).toEqual([]);
  });

  it("keeps an ended session's title, project, model and dates", () => {
    const ended = create(SessionDetailsSchema, {
      id: 7n, title: "Ended task", projectName: "tool", workDir: "/src/tool", model: "old model",
      killed: true, createdAt: at(1000), killedAt: at(5000),
    });
    expect(listedSessions([ended], "ended")).toEqual([{
      id: "7", title: "Ended task", project: "tool", workDir: "/src/tool", model: "old model",
      started: new Date(1000), last: new Date(5000),
    }]);
    expect(listedSessions([ended], "live")).toEqual([]);
  });

  it("shows a terminating session under Ended before an older killed one", () => {
    const killed = create(SessionDetailsSchema, { id: 1n, killed: true, killedAt: at(5000) });
    const ending = create(SessionDetailsSchema, { id: 2n, status: "terminating", createdAt: at(1000) });
    expect(listedSessions([killed, ending], "ended").map((run) => run.id)).toEqual(["2", "1"]);
    expect(listedSessions([killed, ending], "live")).toEqual([]);
  });

  it("puts the newest activity or end first", () => {
    S.roots = new Map([
      ["1", root("1", { at: 1000 })],
      ["2", root("2", { at: 3000 })],
      ["3", root("3", { at: 2000 })],
    ]);
    expect(ids("live")).toEqual(["2", "3", "1"]);
    const ended = [1, 3, 2].map((id) => create(SessionDetailsSchema, {
      id: BigInt(id), killed: true, killedAt: at(id * 1000),
    }));
    expect(listedSessions(ended, "ended").map((run) => run.id)).toEqual(["3", "2", "1"]);
  });

  it("shows no start until stored details of a live session arrive", () => {
    S.roots.set("1", root("1"));
    expect(listedSessions([], "live")[0].started).toBeNull();
    const stored = create(SessionDetailsSchema, { id: 1n, createdAt: at(1000) });
    expect(listedSessions([stored], "live")[0].started).toEqual(new Date(1000));
  });
});
