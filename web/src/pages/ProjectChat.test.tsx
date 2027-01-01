import { timestampFromMs } from "@bufbuild/protobuf/wkt";
import { afterEach, expect, it, vi } from "vitest";
import { create } from "@bufbuild/protobuf";
import {
  OutputKind, OutputPreviewSchema, OutputRowSchema, OutputType, PipelineAuthor, SessionDetailsSchema, SessionInputSchema,
  ToolCallSchema, ToolCallState,
} from "../gen/coagent/v1/coagent_pb";
import { useCommands } from "../lib/commands";
import { P } from "../lib/pipelines";
import type { RunPane } from "../lib/route";
import { listedSessions, storedRoot } from "../lib/sessionRows";
import { S } from "../lib/store";
import { useRunStatus } from "../run/RunFacts";
import { useLog, type Log } from "../run/useLog";
import { useReadMark } from "../run/useRunPage";
import { useSubagents } from "../run/useSubagents";
import { checkedChange } from "../test/pipeline";
import { render } from "../test/render";
import { PipelinePage } from "./PipelinePage";
import { ProjectPage } from "./ProjectPage";

vi.mock("../run/useLog", () => ({ useLog: vi.fn() }));
vi.mock("../run/useRunPage", async (original) => {
  const actual = await original<typeof import("../run/useRunPage")>();
  return { ...actual, useReadMark: vi.fn(actual.useReadMark) };
});
vi.mock("../lib/commands", async (original) => ({
  ...await original<typeof import("../lib/commands")>(),
  useCommands: vi.fn(() => ({ commands: [], skills: [] })),
}));
vi.mock("../run/useSubagents", async (original) => ({
  ...await original<typeof import("../run/useSubagents")>(),
  useSubagents: vi.fn(() => ({ subagents: [], error: "" })),
}));
vi.mock("../run/RunFacts", async (original) => ({
  ...(await original<typeof import("../run/RunFacts")>()),
  useRunStatus: vi.fn(() => ({ status: null, error: "", busy: false })),
}));

const workDir = "/work/shop";
const opened = create(OutputRowSchema, { id: 1n, sessionId: 9n, type: OutputType.SESSION_OPENED });

function open(log: Partial<Log> = {}, latest = opened, pane: RunPane | null = null) {
  S.roots.set("9", {
    ...storedRoot(9n), projectDir: workDir, status: "active", chat: true,
    latest: create(OutputPreviewSchema, {
      id: latest.id, type: latest.type, kind: latest.kind, preview: latest.content,
    }),
  });
  vi.mocked(useLog).mockReturnValue({
    rows: [opened], inputs: [], loading: false, earlier: false, loadingEarlier: false, breaks: new Set(),
    floor: -Infinity, ended: false, error: null, next: 0n, loadEarlier: vi.fn(), retry: vi.fn(), ...log,
  });
  return render(<ProjectPage workDir={workDir} tab="chat" pane={pane} chatSession="9" />);
}

const signal = create(OutputRowSchema, {
  id: 5n, sessionId: 9n, type: OutputType.MESSAGE, kind: OutputKind.NOTICE,
  content: "🔔 run #12 of Ship failed", signalRunId: 12n,
});

afterEach(() => {
  S.roots.clear();
  P.pipelines = [];
  P.ready = false;
  vi.clearAllMocks();
});

it("offers questions before the first message and leaves the agent alone", () => {
  const html = open();
  expect(html).toContain("Build a pipeline that …");
  expect(html).toContain('aria-label="Message"');
  expect(html).not.toContain('aria-label="The chat"');
  expect(useRunStatus).toHaveBeenCalledWith(9n, false, false);
  expect(useSubagents).toHaveBeenCalledWith(0n, false, false, false);
  expect(useCommands).toHaveBeenCalledWith(0n);
});

it("shows the conversation when its first input has arrived ahead of the answer", () => {
  expect(open({ inputs: [create(SessionInputSchema, { id: 1n })] })).not.toContain("Build a pipeline that …");
});

it("keeps the replacement dormant and reads the server's /clear rows", () => {
  const replaced = create(OutputRowSchema, { id: 2n, sessionId: 9n, type: OutputType.SESSION_REPLACED, kind: OutputKind.NOTICE });
  const cleared = create(OutputRowSchema, {
    id: 3n, sessionId: 9n, type: OutputType.MESSAGE, kind: OutputKind.NOTICE, content: "Session cleared.",
  });
  const html = open({ rows: [replaced, cleared] }, cleared);
  expect(html).toContain("Build a pipeline that …");
  expect(html).not.toContain('aria-label="The chat"');
  expect(useRunStatus).toHaveBeenCalledWith(9n, false, false);
  expect(useSubagents).toHaveBeenCalledWith(0n, false, false, false);
  expect(useCommands).toHaveBeenCalledWith(0n);
  expect(useReadMark).toHaveBeenCalledWith("9", 3n, false, false, true);
});

it("lists killed and cleared chats under Ended even with the last known chat flag", () => {
  const killed = create(SessionDetailsSchema, { id: 8n, killed: true, projectChat: true });
  const cleared = create(SessionDetailsSchema, { id: 7n, killed: true });
  const live = create(SessionDetailsSchema, { id: 9n, projectChat: true });
  expect(listedSessions([killed, cleared, live], "ended").map(({ id }) => id)).toEqual(["8", "7"]);
});

it("shows the conversation in the project, with its views and the runs it started", () => {
  const html = open({ rows: [signal] });
  expect(html).not.toContain("Build a pipeline that …");
  expect(html).toContain('href="#/projects/%2Fwork%2Fshop/chat"');
  expect(html).not.toContain('href="#/sessions/9');
  expect(html).toMatch(/href="#\/runs\/12"[^>]*>run #12 of Ship failed</);
  expect(useRunStatus).toHaveBeenCalledWith(9n, false, true);
});

it("waits for the first log before showing a chat or reading the box", () => {
  const html = open({ rows: [], loading: true }, signal, { kind: "process", id: "server-1" });
  expect(html).toContain("Loading the conversation…");
  expect(html).not.toContain('aria-label="Output"');
  expect(html).not.toContain('aria-label="Message"');
  expect(useRunStatus).not.toHaveBeenCalled();
  expect(useSubagents).not.toHaveBeenCalled();
  expect(useCommands).not.toHaveBeenCalled();
});

it("disregards the latest preview once the log has arrived", () => {
  const reply = create(OutputRowSchema, { id: 5n, sessionId: 9n, kind: OutputKind.ANSWER, type: OutputType.MESSAGE });
  expect(open({}, reply)).toContain("Build a pipeline that …");
});

it("opens an addressed process without waking a chat that contains only the opening row", () => {
  const html = open({}, opened, { kind: "process", id: "server-1" });
  expect(html).toContain('aria-label="Output"');
  expect(html).toContain("Read the output");
  expect(useRunStatus).toHaveBeenLastCalledWith(9n, false, false);
  expect(useSubagents).toHaveBeenLastCalledWith(0n, false, false, false);
});

it("opens an addressed subagent after reading the log", () => {
  const html = open({}, opened, { kind: "subagent", id: "14" });
  expect(html).toContain('aria-label="Above in the session"');
  expect(useSubagents).toHaveBeenLastCalledWith(0n, false, false, false);
  expect(html).not.toContain('aria-label="Tree of the chat"');
  expect(html).toContain("inert");
});

it("opens an addressed call in the first log page", () => {
  const step = create(OutputRowSchema, {
    id: 2n, sessionId: 9n, type: OutputType.MESSAGE, kind: OutputKind.STEP,
    toolCalls: [create(ToolCallSchema, { id: "read", name: "Read", state: ToolCallState.COMPLETED })],
  });
  const html = open({ rows: [opened, step] }, opened, { kind: "call", owner: "9", id: "read" });
  expect(html).toContain('data-call="9/read" data-opened="true"');
  expect(html).toContain('aria-label="Tree of the chat"');
});

it("offers a new chat in the place of one that was killed", () => {
  expect(open({ rows: [signal], ended: true })).toContain("Open a new chat");
});

it("says on a pipeline's page that the chat changed it, and offers the way back", () => {
  S.loaded = true;
  P.ready = true;
  const made = { ...checkedChange(), revision: 1n, savedBy: PipelineAuthor.PROJECT_CHAT, updatedAt: timestampFromMs(Date.now()) };
  P.pipelines = [made];
  const page = () => render(<PipelinePage workDir={workDir} id="7" />);
  expect(page()).toMatch(/Made by <a[^>]*>the project&#x27;s chat</);
  expect(page()).not.toContain("Undo: back to your last save");
  P.pipelines = [{ ...made, revision: 2n }];
  expect(page()).toMatch(/Changed by <a[^>]*>the project&#x27;s chat</);
  expect(page()).not.toContain("Undo: back to your last save");
  P.pipelines = [{ ...made, revision: 2n, previous: checkedChange() }];
  expect(page()).toContain("Undo: back to your last save");
  S.loaded = false;
});
