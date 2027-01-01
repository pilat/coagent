import { afterEach, expect, it, vi } from "vitest";
import { create } from "@bufbuild/protobuf";
import { BlockState, GetRunResponseSchema, GetSessionStatusResponseSchema, OutputKind, OutputRowSchema, OutputType, RunState, RuntimeState, SessionDetailsSchema, SubagentSchema, type OutputRow } from "../gen/coagent/v1/coagent_pb";
import type { RunPane } from "../lib/route";
import { storedRoot, useDetails } from "../lib/sessionRows";
import { S, saveLocalMsgs } from "../lib/store";
import { useRun } from "../pipeline/run/useRun";
import { Composer } from "../run/Composer";
import { useRunStatus } from "../run/RunFacts";
import { useLog } from "../run/useLog";
import { useSubagents } from "../run/useSubagents";
import { SubagentView } from "../run/SubagentView";
import { render } from "../test/render";
import { SessionPage } from "./SessionPage";

vi.mock("../run/SubagentView", () => ({
  SubagentView: vi.fn(({ id }) => <div>Conversation {id}</div>),
}));
vi.mock("../lib/sessionRows", async (original) => ({
  ...await original<typeof import("../lib/sessionRows")>(), useDetails: vi.fn(() => ({ details: [], ended: [], error: null })),
}));
vi.mock("../pipeline/run/useRun", async (original) => {
  const actual = await original<typeof import("../pipeline/run/useRun")>();
  return { ...actual, useRun: vi.fn(actual.useRun) };
});
vi.mock("../run/useLog", () => ({ useLog: vi.fn() }));
vi.mock("../run/useSubagents", async (original) => ({
  ...await original<typeof import("../run/useSubagents")>(), useSubagents: vi.fn(() => ({ subagents: [], error: "" })),
}));
vi.mock("../run/Composer", async (original) => ({
  ...await original<typeof import("../run/Composer")>(), Composer: vi.fn(() => null),
}));
vi.mock("../run/RunFacts", async (original) => ({
  ...await original<typeof import("../run/RunFacts")>(), useRunStatus: vi.fn(() => ({ status: null, error: "", busy: false })),
}));

function open(ended: boolean, next = 0n, error: string | null = null, pane: RunPane | null = null, rows: OutputRow[] = [], missing = false) {
  vi.mocked(useLog).mockReturnValue({
    rows, inputs: [], loading: false, earlier: false, loadingEarlier: false, missing,
    breaks: new Set(), floor: -Infinity, ended, error, next, loadEarlier: vi.fn(), retry: vi.fn(),
  });
  return render(<SessionPage id="1" pane={pane} />);
}

it("shows a stored session that the list no longer names, and lets the operator write", () => {
  vi.mocked(useDetails).mockReturnValueOnce({
    details: [create(SessionDetailsSchema, { id: 1n, runId: 12n, title: "Stored Fix", model: "configured/effective" })],
    ended: [],
    error: null,
  });
  const html = open(false);
  expect(html).toContain("At rest; a message wakes it");
  expect(html).toContain("Stored Fix");
  expect(html).toContain("effective");
  expect(html).not.toContain("Cost");
  expect(useRunStatus).toHaveBeenCalledWith(1n, false, false);
  expect(vi.mocked(Composer).mock.lastCall?.[0]).toMatchObject({ runId: "1", live: false, ended: false });
});

it("offers Stop this AI without a session menu on a running block", () => {
  S.roots.set("1", { ...storedRoot(1n), runId: "12", state: RuntimeState.RUNNING });
  const walk = create(GetRunResponseSchema, {
    run: { id: 12n, title: "Checked change", state: RunState.RUNNING },
    executions: [{ id: 2n, block: "Implement", sessionId: 1n, state: BlockState.RUNNING }],
  });
  vi.mocked(useRun).mockReturnValueOnce({ walk, error: "", missing: false, reread: vi.fn() });
  const html = open(false);
  expect(html).toContain("Stop this AI");
  expect(html).not.toContain("Actions on the session");
});

afterEach(() => {
  S.roots.clear();
  localStorage.clear();
  vi.clearAllMocks();
});
it.each([
  { listed: false, ended: true, next: 0n, live: false },
  { listed: true, ended: false, next: 0n, live: true },
  { listed: true, ended: true, next: 2n, live: false },
])("asks the addressed run's agent only while live: $listed, $ended, $next", ({ listed, ended, next, live }) => {
  if (listed) S.roots.set("1", {
    id: 1n, key: "1", title: "Sample", project: "sample", projectDir: "/work/sample",
    model: "local", effort: "", scheduled: false, temp: false, at: 0,
    over: true, state: RuntimeState.IDLE, ask: 0, status: "active",
  });
  open(ended, next);
  expect(useRunStatus).toHaveBeenCalledWith(1n, false, live);
  expect(useSubagents).toHaveBeenCalledWith(1n, false, live, ended || !!next);
  expect(vi.mocked(Composer).mock.calls[0][0]).toMatchObject({ runId: "1", live, ended: ended || !!next });
});
it("does not label an unlisted session ended or wait on stored details for good", () => {
  vi.mocked(useDetails).mockReturnValueOnce({ details: null, ended: [], error: null });
  expect(open(false)).not.toContain("Ended");
  expect(open(true, 2n)).toContain('href="#/sessions/2"');
});

it("shows the model in use in live facts when the recorded model differs", () => {
  S.roots.set("1", { ...storedRoot(1n), model: "retired/recorded", effort: "high" });
  vi.mocked(useRunStatus).mockReturnValueOnce({
    status: create(GetSessionStatusResponseSchema, {
      environment: { model: "configured/effective", effort: "low", branch: "feature", agentType: "build" },
    }),
    error: "", busy: false,
  });
  const html = open(false);
  expect(html.includes('title="configured/effective"')).toBe(true);
  expect(html).toContain(">effective, low</");
  expect(html.indexOf(">Model<")).toBeGreaterThan(html.indexOf(">Branch<"));
  expect(html.indexOf(">Model<")).toBeLessThan(html.indexOf(">Agent<"));
});

it("shows a refused first read with no actions or further session readers", () => {
  const html = open(false, 0n, "No such session", null, [], true);
  expect(html).toContain("There is no session #1.");
  expect(html).toContain('title="No such session"');
  expect(html).toMatch(/href="#\/sessions"[^>]*>.*All sessions/);
  expect(html).not.toContain("Loading…");
  expect(html).not.toContain("Actions on the session");
  expect(Composer).not.toHaveBeenCalled();
  expect(useRunStatus).not.toHaveBeenCalled();
  expect(useSubagents).not.toHaveBeenCalled();
  expect(useDetails).not.toHaveBeenCalled();
});

it("offers Try again for a final first-read error without calling the session missing", () => {
  const html = open(false, 0n, "Deadline exceeded");
  expect(html).toContain("Cannot read the conversation: Deadline exceeded");
  expect(html).toContain("Try again");
  expect(html).not.toContain("There is no session");
});

it("keeps a listed session's head, figures, message box and local messages after a failed first read", () => {
  S.roots.set("1", { ...storedRoot(1n), title: "Listed sample" });
  saveLocalMsgs("1", [{
    ikey: "unsent", text: "Unsent local text", status: "failed", error: "Offline", after: "0", at: 0,
  }]);
  const html = open(false, 0n, "Daemon is restarting");
  expect(html).toContain("Listed sample");
  expect(html).toContain('aria-label="The session"');
  expect(html).toContain("Daemon is restarting");
  expect(html).toContain("Try again");
  expect(html).toContain("Unsent local text");
  expect(useRunStatus).toHaveBeenCalledWith(1n, false, true);
  expect(useSubagents).toHaveBeenCalledWith(1n, false, true, false);
  expect(useDetails).toHaveBeenCalled();
  expect(vi.mocked(Composer).mock.calls[0][0]).toMatchObject({ runId: "1", live: true, ended: false });
});

it("shows a listed session's refusal without offering to retry it", () => {
  S.roots.set("1", storedRoot(1n));
  const html = open(false, 0n, "No such session", null, [], true);
  expect(html).toContain("No such session");
  expect(html).not.toContain("Try again");
});

it("waits for the first log read before mounting the other readers", () => {
  vi.mocked(useLog).mockReturnValue({
    rows: [], inputs: [], loading: true, earlier: false, loadingEarlier: false,
    breaks: new Set(), floor: -Infinity, ended: false, error: null, next: 0n, loadEarlier: vi.fn(), retry: vi.fn(),
  });
  expect(render(<SessionPage id="1" />)).toContain("Loading the conversation…");
  expect(useDetails).not.toHaveBeenCalled();
  expect(useSubagents).not.toHaveBeenCalled();
  expect(useRunStatus).not.toHaveBeenCalled();
});

it("draws a listed session's head and usable box while the log is loading", () => {
  S.roots.set("1", { ...storedRoot(1n), title: "Listed while loading" });
  saveLocalMsgs("1", [{ ikey: "draft", text: "Own unsent message", status: "failed", error: "Offline", at: 0, after: "0" }]);
  vi.mocked(useLog).mockReturnValue({
    rows: [], inputs: [], loading: true, earlier: false, loadingEarlier: false,
    breaks: new Set(), floor: -Infinity, ended: false, error: null, next: 0n, loadEarlier: vi.fn(), retry: vi.fn(),
  });
  const html = render(<SessionPage id="1" />);
  expect(html).toContain("Listed while loading");
  expect(html).toContain("Loading the conversation…");
  expect(html).toContain("Own unsent message");
  expect(vi.mocked(Composer).mock.calls.at(-1)![0]).toMatchObject({ live: true, ended: false });
});

it("ends a stored killed session even when the tail refuses its replacement chain", () => {
  vi.mocked(useDetails).mockReturnValueOnce({
    details: [create(SessionDetailsSchema, { id: 1n, title: "Old run", killed: true })], ended: [], error: null,
  });
  const html = open(false, 0n, "session replacement chain too deep", { kind: "process", id: "sample-process" }, [create(OutputRowSchema, { id: 1n, sessionId: 1n })]);
  expect(html).toContain("Old run");
  expect(html).toContain("Ended");
  expect(html).toContain("Read the output");
  // Only the list of processes, asked for a moment ago.
  expect(html.split("Loading…")).toHaveLength(2);
  expect(html).toMatch(/Processes<.*Loading…/);
  expect(useRunStatus).toHaveBeenCalledWith(1n, false, false);
  expect(vi.mocked(Composer).mock.calls.at(-1)![0]).toMatchObject({ ended: true, live: false });
});

it("keeps an ended address read-only even when its replacement is listed live", () => {
  S.roots.set("2", storedRoot(2n));
  open(true, 2n);
  expect(useRunStatus).toHaveBeenCalledWith(1n, false, false);
  expect(vi.mocked(Composer).mock.calls[0][0]).toMatchObject({ runId: "1", live: false, ended: true });
});

it.each<RunPane>([
  { kind: "subagent", id: "12" },
  { kind: "process", id: "server" },
  { kind: "call", owner: "12", id: "read" },
])("keeps the run's conversation and message box mounted and inert under what covers them: $kind", (pane) => {
  const html = open(false, 0n, null, pane);
  expect(html).toMatch(/inert=""[^>]*>.*aria-label="Conversation"/);
  expect(html.match(/inert=""/g)).toHaveLength(1);
  expect(Composer).toHaveBeenCalled();
});

const step = create(OutputRowSchema, {
  id: 5n, sessionId: 1n, type: OutputType.MESSAGE, kind: OutputKind.STEP, toolCalls: [{ id: "read", name: "Read" }],
});

it("opens the call in the address inside the session's own conversation, with nothing beside it", () => {
  expect(open(false, 0n, null, null, [step])).not.toContain("data-call");
  const html = open(false, 0n, null, { kind: "call", owner: "1", id: "read" }, [step]);
  expect(html).not.toContain('inert=""');
  expect(html).not.toContain('role="dialog"');
  expect(SubagentView).not.toHaveBeenCalled();
  const log = html.slice(html.indexOf('aria-label="Conversation"'));
  expect(log).toMatch(/data-call="1\/read"[^>]*data-opened="true"/);
});

it("chooses the subagent whose call is in the address, even without a subagent list", () => {
  const html = open(false, 0n, null, { kind: "call", owner: "12", id: "read" }, [step]);
  expect(SubagentView).toHaveBeenCalledWith(expect.objectContaining({ id: "12" }), undefined);
  expect(html.match(/inert=""/g)).toHaveLength(1);
});

it.each(["/work/shop", "/work/temporary"])("offers the next step after an ended session in %s", (workDir) => {
  vi.mocked(useDetails).mockReturnValueOnce({
    details: [create(SessionDetailsSchema, { id: 1n, killed: true, workDir, projectName: "shop" })], ended: [], error: null,
  });
  const ended = open(true);
  expect(ended.match(/This session has ended\./g)).toHaveLength(1);
  expect(ended).toContain(`href="#/projects/${encodeURIComponent(workDir)}/chat"`);
  const cleared = open(true, 8n);
  expect(cleared).toContain("This session was cleared.");
  expect(cleared).toContain('href="#/sessions/8"');
  expect(cleared).not.toContain("Ask the project");
});

it.each<{ pane: RunPane | null; name: string }>([
  { pane: null, name: "Conversation" },
  { pane: { kind: "call", owner: "1", id: "read" }, name: "Conversation" },
  { pane: { kind: "subagent", id: "12" }, name: "inspect" },
  { pane: { kind: "call", owner: "12", id: "read" }, name: "inspect" },
])("marks in the tree what the address shows: $pane", ({ pane, name }) => {
  const subagents = [create(SubagentSchema, { sessionId: 12n, parentId: 1n, depth: 1, description: "inspect" })];
  vi.mocked(useSubagents).mockReturnValueOnce({ subagents, error: "" });
  const html = open(false, 0n, null, pane);
  const marked = html.match(/<a[^>]*aria-current="true"[^>]*>.*?<\/a>/g) ?? [];
  expect(marked).toHaveLength(1);
  expect(marked[0]).toContain(`>${name}<`);
});
