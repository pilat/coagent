import { create } from "@bufbuild/protobuf";
import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { afterEach, expect, it } from "vitest";
import { OutputPreviewSchema, OutputType, PipelineAuthor, RunState, RunSummarySchema } from "../gen/coagent/v1/coagent_pb";
import { checkedChange } from "../test/pipeline";
import { chatChange, P } from "./pipelines";
import { chatOf, readyQuestions, shownRoute } from "./projectChat";
import { workOfProject } from "./projects";
import { listedSessions, storedRoot } from "./sessionRows";
import { S } from "./store";

const workDir = "/work/shop";
const chat = () => ({ ...storedRoot(9n), projectDir: workDir, status: "active", chat: true });

afterEach(() => {
  S.roots.clear();
  P.pipelines = [];
  localStorage.clear();
});

it("shows a chat session in its project and leaves legacy run addresses for the run page", () => {
  S.roots.set("9", chat());
  S.roots.set("8", { ...chat(), id: 8n, key: "8", chat: false });
  const tab = { page: "project", workDir, tab: "chat" };
  expect(shownRoute({ page: "run", id: "9", pane: null })).toEqual({ page: "run", id: "9", pane: null });
  const pane = { kind: "subagent", id: "12" } as const;
  expect(shownRoute({ page: "session", id: "9", pane })).toEqual({ ...tab, chatSession: "9", pane });
  expect(shownRoute({ page: "session", id: "8", pane: null })).toEqual({ page: "session", id: "8", pane: null });
});

it("keeps the chat out of the sessions, and counts it when it works or waits", () => {
  S.roots.set("9", chat());
  expect(listedSessions([], "live")).toEqual([]);
  expect(workOfProject(workDir)).toEqual({ live: 0, working: 0, needs: 0 });
  S.roots.set("9", { ...chat(), over: false });
  expect(workOfProject(workDir)).toEqual({ live: 1, working: 1, needs: 0 });
  localStorage.setItem("coagent.seen.9", "1");
  S.roots.set("9", { ...chat(), latest: create(OutputPreviewSchema, { id: 2n, type: OutputType.MESSAGE }) });
  expect(workOfProject(workDir)).toEqual({ live: 0, working: 0, needs: 1 });
});

it("does not take a chat that is being killed for the project's chat", () => {
  S.roots.set("9", chat());
  expect(chatOf(workDir)?.key).toBe("9");
  S.roots.set("9", { ...chat(), status: "terminating" });
  expect(chatOf(workDir)).toBeUndefined();
});

it("offers questions about what the project has", () => {
  expect(readyQuestions(workDir)[0]).toBe("Build a pipeline that ");
  P.pipelines = [{ ...checkedChange(), lastRun: create(RunSummarySchema, { state: RunState.FAILED }) }];
  expect(readyQuestions(workDir)).toEqual([
    "Change “Checked change” so that ",
    "Start “Checked change” with this task: ",
    "Why did the last run of “Checked change” fail?",
  ]);
});

it("names the chat's change only while no other save has followed", () => {
  const made = { ...checkedChange(), revision: 1n, savedBy: PipelineAuthor.PROJECT_CHAT, updatedAt: timestampFromMs(Date.now()) };
  expect(chatChange(made)).toEqual({ did: "Made", when: "just now" });
  expect(chatChange({ ...made, revision: 2n })?.did).toBe("Changed");
  expect(chatChange({ ...made, savedBy: PipelineAuthor.OPERATOR })).toBeNull();
});
